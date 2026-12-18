package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	ak "github.com/alkiranet/client-go/tenant"
	"github.com/alkiranet/mcp-alkira/internal/confirm"
	"github.com/mark3labs/mcp-go/mcp"
)

// CreateConfirm describes the two-step create of a family whose create acts
// outside Alkira at once, such as a build request sent to AWS or an order
// placed with Lumen.
//
// Without confirmCode the create sends no write: it validates the body,
// checks the tenant feature and returns a preview with a confirmation code.
// With the code it sends the create. The code is signed as a delete code is,
// over the tenant, the family's create tool, the object's name and a hash of
// the request body, so a code is refused when the body changed since the
// preview. With Resolve set, the hash also covers the values Resolve read
// outside the body; they are read again before the create is sent, so a code
// is refused when any of them changed too.
//
// No server state is kept, so a code stays valid until it expires. A second
// create with the same code is refused by the duplicate-name check that runs
// before every POST, since the first create saved the name.
type CreateConfirm struct {
	// Preview holds the family lines of the preview.
	Preview []string
	// System names the external system the create acts on, such as AWS; a
	// failed create tells the caller to look there too.
	System string
	// Resolve, when set, returns preview lines read outside the validated
	// create body, such as the account an order bills to, and the values
	// they resolved. An error refuses the preview, and the create, with
	// nothing sent.
	Resolve func(ctx context.Context, client *ak.AlkiraClient, body []byte) (lines []string, resolved string, err error)
	// Created, when set, returns a sentence about the created object, read
	// from the response body, for the create result; "" adds none.
	Created func(body []byte) string
	// Lost, when set, is the text of a create whose response was lost, for a
	// family whose descriptor sends the create once (CreateOnce); %[1]q is
	// the object's name.
	Lost string
}

// CreateConfirmNote is the description sentence of a two-step create.
const CreateConfirmNote = "Two steps: without confirmCode nothing is sent and the call returns a preview and a confirmCode valid for about 5 minutes; call again with the same body and that confirmCode to create it."

// createTool names the create tool a create code is bound to, so a delete
// code of the same family and name is never taken for it.
func (w writeCall[T]) createTool() string { return w.f.Name + "_create" }

// createCode handles the confirmCode argument of a two-step create. Without a
// code it returns the preview as the result; with one it checks the
// signature and returns the code. Families without CreateConfirm get "", nil.
func (w writeCall[T]) createCode(ctx context.Context, client *ak.AlkiraClient, args map[string]any, raw []byte) (string, *mcp.CallToolResult) {
	if w.f.CreateConfirm == nil {
		return "", nil
	}
	code, res := confirmCodeArg(args)
	if res != nil {
		return "", res
	}
	if w.p.confirm == nil {
		return "", refuse(RefusalConfirmUnavailable, fmt.Sprintf("Creates of %ss are unavailable: no confirmation key is configured, so no confirmation code can be issued or checked; nothing was sent.", w.f.Noun))
	}
	name := w.nameOf(raw)
	if code == "" {
		if cc := w.f.Descriptor.CrossCheck; cc != nil {
			var m map[string]any
			if err := json.Unmarshal(raw, &m); err != nil {
				return "", invalidArgs(err)
			}
			if err := cc(m); err != nil {
				return "", invalidArgs(err)
			}
		}
		ctx, cancel := context.WithTimeout(ctx, w.p.timeout)
		defer cancel()
		if res := w.typeAvailable(ctx, client); res != nil {
			return "", res
		}
		return "", w.createPreview(ctx, client, raw, name)
	}
	if err := w.p.confirm.CheckSignature(code, tenantOf(client), w.createTool(), name); err != nil {
		return "", w.createConfirmRefusal(err)
	}
	return code, nil
}

// confirmCodeArg returns the optional confirmCode argument.
func confirmCodeArg(args map[string]any) (string, *mcp.CallToolResult) {
	code, isString := args["confirmCode"].(string)
	if _, set := args["confirmCode"]; set && (!isString || code == "") {
		return "", invalidArgs(errors.New("confirmCode must be a non-empty string"))
	}
	return code, nil
}

// resolve runs CreateConfirm.Resolve, when set.
func (w writeCall[T]) resolve(ctx context.Context, client *ak.AlkiraClient, raw []byte) ([]string, string, error) {
	if w.f.CreateConfirm.Resolve == nil {
		return nil, "", nil
	}
	return w.f.CreateConfirm.Resolve(ctx, client, raw)
}

// createState hashes the create body, together with the values Resolve read
// when the family has one.
func (w writeCall[T]) createState(raw []byte, resolved string) ([32]byte, error) {
	if w.f.CreateConfirm.Resolve == nil {
		return confirm.StateHash(raw, nil)
	}
	b, err := json.Marshal(map[string]any{"body": json.RawMessage(raw), "resolved": resolved})
	if err != nil {
		return [32]byte{}, err
	}
	return confirm.StateHash(b, nil)
}

func (w writeCall[T]) createPreview(ctx context.Context, client *ak.AlkiraClient, raw []byte, name string) *mcp.CallToolResult {
	lines, resolved, err := w.resolve(ctx, client, raw)
	if err != nil {
		return refuse("not_sent", fmt.Sprintf("No create preview for %s%s, nothing was sent: %v", w.f.Noun, quoted(name), err))
	}
	state, err := w.createState(raw, resolved)
	if err != nil {
		return invalidArgs(err)
	}
	code, exp := w.p.confirm.Issue(tenantOf(client), w.createTool(), name, state)
	var out strings.Builder
	fmt.Fprintf(&out, "Create preview for %s%s. Nothing was sent.\n", w.f.Noun, quoted(name))
	for _, l := range append(lines, w.f.CreateConfirm.Preview...) {
		out.WriteString(l + "\n")
	}
	fmt.Fprintf(&out, "To create it, call %s with the same body and confirmCode %s before %s.\n",
		w.createTool(), code, exp.UTC().Format(time.RFC3339))
	fmt.Fprintf(&out, "confirmCode: %s\nexpires: %s\n", code, exp.UTC().Format(time.RFC3339))
	out.WriteString("Request body:\n")
	shown, err := ak.WithDefaults(w.rules, raw)
	if err != nil {
		return invalidArgs(err)
	}
	out.WriteString(w.render(shown))
	return mcp.NewToolResultText(out.String())
}

// checkCreateCode reads the Resolve values again and checks code against
// them and the body; nil means the create may be sent.
func (w writeCall[T]) checkCreateCode(ctx context.Context, client *ak.AlkiraClient, code string, raw []byte) *mcp.CallToolResult {
	_, resolved, err := w.resolve(ctx, client, raw)
	if err != nil {
		return refuse("not_sent", fmt.Sprintf("The create of %s%s was not sent, nothing changed: %v", w.f.Noun, quoted(w.nameOf(raw)), err))
	}
	state, err := w.createState(raw, resolved)
	if err != nil {
		return invalidArgs(err)
	}
	if err := w.p.confirm.Check(code, tenantOf(client), w.createTool(), w.nameOf(raw), state); err != nil {
		return w.createConfirmRefusal(err)
	}
	return nil
}

func (w writeCall[T]) createConfirmRefusal(err error) *mcp.CallToolResult {
	again := fmt.Sprintf("call %s again with the body and no confirmCode for a new preview; nothing was sent", w.createTool())
	switch {
	case errors.Is(err, confirm.ErrExpired):
		return refuse(RefusalConfirmExpired, "confirmation code expired; "+again)
	case errors.Is(err, confirm.ErrStale):
		return refuse(RefusalConfirmStale, "The confirmation code does not match this request: the body, or a value the preview showed, changed since the preview; review the new preview: "+again+".")
	}
	return refuse(RefusalConfirmMismatch, "The confirmation code does not match this request (it was issued for another body, name, tool or tenant); "+again+".")
}

// checkSystem adds to a failed create what to look at before another one,
// when the POST got a 5xx or its response was lost: the backend can have
// reached the external system before it failed.
func (w writeCall[T]) checkSystem(res *mcp.CallToolResult, err error) *mcp.CallToolResult {
	cc := w.f.CreateConfirm
	if cc == nil || cc.System == "" || !res.IsError {
		return res
	}
	var oe *ak.OutcomeError
	var ae *ak.APIError
	if !errors.As(err, &oe) && (!errors.As(err, &ae) || ae.Method != "POST" || ae.Status < 500) {
		return res
	}
	return addNote(res, fmt.Sprintf("The backend may have acted before it failed. Check %s_get_all and %s for it before creating it again.", w.f.Name, cc.System))
}

// createLost reports a create whose response was lost, for a family with
// CreateConfirm.Lost: client-go sent it once and did not look it up, so the
// outcome stays unknown.
func (w writeCall[T]) createLost(oe *ak.OutcomeError, name string) *mcp.CallToolResult {
	text := fmt.Sprintf(w.f.CreateConfirm.Lost, name)
	if oe.Err != nil {
		text += fmt.Sprintf(" (%v)", oe.Err)
	}
	return refuse("outcome_unknown", text)
}

// createdNote is the CreateConfirm.Created sentence of a create result, or "".
func (w writeCall[T]) createdNote(body []byte) string {
	cc := w.f.CreateConfirm
	if cc == nil || cc.Created == nil {
		return ""
	}
	if note := cc.Created(body); note != "" {
		return " " + note
	}
	return ""
}
