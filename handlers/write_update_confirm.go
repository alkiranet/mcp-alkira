package handlers

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/alkiranet/mcp-alkira/internal/confirm"
	"github.com/mark3labs/mcp-go/mcp"
)

// UpdateConfirmNote is the description sentence of an update that can take
// two steps.
const UpdateConfirmNote = "Without confirmCode such an update sends nothing and returns a preview and a confirmCode valid for about 5 minutes; call again with the same id and patch and that confirmCode to apply it. The code is refused if the object changed since the preview."

// updateTool names the update tool an update code is bound to, so a delete
// code of the same object is never taken for it.
func (w writeCall[T]) updateTool() string { return w.f.Name + "_update" }

// updateState hashes the stored object, without its volatile fields,
// together with the patch: a code is void once either differs.
func (w writeCall[T]) updateState(stored, patch []byte) ([32]byte, error) {
	s, err := confirm.StateHash(stored, w.f.Volatile)
	if err != nil {
		return [32]byte{}, err
	}
	p, err := confirm.StateHash(patch, nil)
	if err != nil {
		return [32]byte{}, err
	}
	return sha256.Sum256(append(s[:], p[:]...)), nil
}

// updateConfirm decides the confirmation step of an update on the stored
// object, under the object's write lock. It returns nil when the update may
// be sent: a valid code was given, or the patch needs no confirmation step.
// Otherwise it returns the preview or the refusal; nothing is sent.
func (w writeCall[T]) updateConfirm(tenant, id, code string, patch, stored []byte) *mcp.CallToolResult {
	if code != "" {
		state, err := w.updateState(stored, patch)
		if err != nil {
			return invalidArgs(err)
		}
		if err := w.p.confirm.Check(code, tenant, w.updateTool(), id, state); err != nil {
			return w.updateConfirmRefusal(err, id)
		}
		return nil
	}
	lines, err := w.f.UpdateConfirm(patch, stored)
	if err != nil {
		return refuse("update_refused", err.Error())
	}
	if lines == nil {
		return nil
	}
	if w.p.confirm == nil {
		return w.updateUnconfirmable()
	}
	state, err := w.updateState(stored, patch)
	if err != nil {
		return invalidArgs(err)
	}
	c, exp := w.p.confirm.Issue(tenant, w.updateTool(), id, state)
	var out strings.Builder
	fmt.Fprintf(&out, "Update preview for %s%s (id %s). Nothing was sent.\n", w.f.Noun, quoted(w.nameOf(stored)), id)
	for _, l := range lines {
		out.WriteString(l + "\n")
	}
	fmt.Fprintf(&out, "To apply it, call %s with the same id and patch and confirmCode %s before %s.\n",
		w.updateTool(), c, exp.UTC().Format(time.RFC3339))
	fmt.Fprintf(&out, "confirmCode: %s\nexpires: %s\n", c, exp.UTC().Format(time.RFC3339))
	out.WriteString("Object:\n")
	out.WriteString(w.render(stored))
	return mcp.NewToolResultText(out.String())
}

// updateUnconfirmable refuses an update that needs a confirmation code on a
// pipeline without a signing key.
func (w writeCall[T]) updateUnconfirmable() *mcp.CallToolResult {
	return refuse(RefusalConfirmUnavailable, fmt.Sprintf("This update of the %s needs a confirmation code and is unavailable: no confirmation key is configured, so no code can be issued or checked; nothing was sent.", w.f.Noun))
}

func (w writeCall[T]) updateConfirmRefusal(err error, id string) *mcp.CallToolResult {
	again := fmt.Sprintf("call %s again with id %s, the patch and no confirmCode for a new preview; nothing was sent", w.updateTool(), id)
	switch {
	case errors.Is(err, confirm.ErrExpired):
		return refuse(RefusalConfirmExpired, "confirmation code expired; "+again)
	case errors.Is(err, confirm.ErrStale):
		return refuse(RefusalConfirmStale, "The object or the patch changed since the preview; review the new preview: "+again+".")
	}
	return refuse(RefusalConfirmMismatch, "The confirmation code does not match this request (it was issued for another object, tool or tenant); "+again+".")
}
