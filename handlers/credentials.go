package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"

	ak "github.com/alkiranet/client-go/tenant"
	"github.com/alkiranet/mcp-alkira/internal/confirm"
	"github.com/alkiranet/mcp-alkira/internal/schemagen"
	"github.com/mark3labs/mcp-go/mcp"
)

// Credentials are tenant-level objects of the credentials service. Their
// tools project every read to id, name, type, subtype, description and
// expiry, never echo a credential body, and mask every value of a
// credential body in backend text.

// CredentialFamily binds credential delete codes and write locks.
const CredentialFamily = "credential"

// credentialID matches the ids of the credentials service (UUIDs).
var credentialID = regexp.MustCompile(`^[A-Za-z0-9-]{1,64}$`)

// AwsRoleWarning is the ExternalId warning of the AWS credential tools.
const AwsRoleWarning = "Replacing an AWS role credential (awsvpc with type ROLE), by update or by delete and create, sets its ExternalId again from the tenant: when that differs from the ExternalId in the trust policy of the customer's IAM role, the role can no longer be assumed and the connectors that use the credential fail until the customer updates the trust policy."

func credentialCall(p *WritePipeline) writeCall[ak.Credential] {
	return writeCall[ak.Credential]{p: p, f: WriteFamily[ak.Credential]{Name: CredentialFamily, Noun: "credential",
		Descriptor: ak.Descriptor{Uniqueness: ak.Uniqueness{Key: "name", Scope: ak.ScopeCollection}}}}
}

func credentialText(v any) string {
	b, _ := json.MarshalIndent(v, "", "  ")
	return string(b) + "\n"
}

// CredentialGetAll returns the credential_get_all handler.
func CredentialGetAll(client *ak.AlkiraClient) ToolHandler {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		typ := req.GetString("type", "")
		k, known := ak.CredentialKindOf(typ)
		if typ != "" && !known {
			var types []string
			for _, k := range ak.CredentialKinds() {
				types = append(types, k.Type)
			}
			return invalidArgs(fmt.Errorf("type %q is not one this tool filters by; use one of %s, or leave type out to list every credential", typ, strings.Join(types, ", "))), nil
		}
		all, err := client.CredentialList(ctx)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		if typ != "" {
			all = slices.DeleteFunc(all, func(c ak.Credential) bool { return c.Type != k.Type })
		}
		return mcp.NewToolResultText(credentialText(all)), nil
	}
}

// CredentialGetById returns the credential_get_by_id handler. With a type it
// reads GET /credentials/{type}/meta/{id}; without one it finds the id in the
// tenant's credential list.
func CredentialGetById(client *ak.AlkiraClient) ToolHandler {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		id, err := req.RequireString("id")
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		var c *ak.Credential
		if typ := req.GetString("type", ""); typ != "" {
			c, err = client.CredentialMeta(ctx, typ, id)
		} else {
			c, err = client.CredentialFind(ctx, id)
		}
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		return mcp.NewToolResultText(credentialText(c)), nil
	}
}

// CredentialGetByName returns the credential_get_by_name handler. Names are
// unique per type only, so it returns every credential with the name.
func CredentialGetByName(client *ak.AlkiraClient) ToolHandler {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		name, err := req.RequireString("name")
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		all, err := client.CredentialList(ctx)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		all = slices.DeleteFunc(all, func(c ak.Credential) bool { return c.Name != name })
		if len(all) == 0 {
			return mcp.NewToolResultError(fmt.Sprintf("no credential named %q", name)), nil
		}
		return mcp.NewToolResultText(credentialText(all)), nil
	}
}

// credentialArg returns the type and raw body of the credential argument, an
// object with exactly one key, the credential type.
func credentialArg(args map[string]any) (ak.CredentialKind, json.RawMessage, error) {
	m, ok := args["credential"].(map[string]any)
	if !ok || len(m) != 1 {
		return ak.CredentialKind{}, nil, errors.New("credential must be an object with exactly one key, the credential type")
	}
	for t, v := range m {
		k, ok := ak.CredentialKindOf(t)
		if !ok || k.Type != t {
			return ak.CredentialKind{}, nil, fmt.Errorf("unknown credential type %s", t)
		}
		raw, _ := json.Marshal(v)
		return k, raw, nil
	}
	return ak.CredentialKind{}, nil, nil
}

// credentialHeader validates name, description and expires of args.
func (p *WritePipeline) credentialHeader(args map[string]any, mode schemagen.Mode) (ak.CredentialHeader, error) {
	var h ak.CredentialHeader
	head := map[string]any{}
	for _, k := range []string{"name", "description"} {
		if v, ok := args[k]; ok {
			head[k] = v
		}
	}
	raw, _ := json.Marshal(head)
	rules, err := ak.FieldRules[ak.CredentialHeader]()
	if err != nil {
		return h, err
	}
	if err := p.schema.Validate(rules, raw, mode); err != nil {
		return h, err
	}
	_ = json.Unmarshal(raw, &h)
	if v, ok := args["expires"]; ok && v != nil {
		n, ok := v.(float64)
		if !ok || n != float64(int64(n)) {
			return h, errors.New("expires must be a whole number of epoch seconds")
		}
		if int64(n) <= p.now().Unix() {
			return h, errors.New("expires must lie in the future")
		}
		e := int64(n)
		h.Expires = &e
	}
	return h, nil
}

// credentialKept names, per type, the secret the backend copies from the
// stored credential when an update leaves it out (AK-78990 AC-G1.3).
var credentialKept = map[string]string{"ftntfw": "alkiraAdminPassword", "pan": "licenseKey", "paninstance": "authCode"}

// credentialMaskAdvice says what an update of type typ sends in place of the mask.
func credentialMaskAdvice(typ string) func(maskedSecret) string {
	return func(m maskedSecret) string {
		if m.path == credentialKept[typ] {
			return "omit it to keep the stored value, or send the real secret"
		}
		return "send the real secret: an update replaces the whole credential, and the stored secret cannot be read back"
	}
}

// credentialRedaction holds every string value of a credential body, secret
// or not, so backend text never echoes any of them. The validators of
// credentials-java quote a part of a refused password, so an error on a
// masked field shows its code only.
func credentialRedaction(rules []ak.FieldRule, raw []byte) redaction {
	v, err := decodeNumbers(raw)
	if err != nil {
		return redaction{withheld: true}
	}
	r := redaction{values: secretValues([]ak.FieldRule{{Name: "credential", Secret: true}}, map[string]any{"credential": v}, nil)}
	for _, f := range rules {
		if f.Secret || f.Masked {
			r.fields = append(r.fields, f.Name)
		}
	}
	return r
}

func credentialSummary(out *strings.Builder, c *ak.Credential) {
	out.WriteString("Credential:\n")
	out.WriteString(credentialText(c))
}

// CredentialCreate returns the credential_create handler.
func CredentialCreate(p *WritePipeline) func(*ak.AlkiraClient) ToolHandler {
	w := credentialCall(p)
	return func(client *ak.AlkiraClient) ToolHandler {
		return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			args, res := toolArgs(req, []string{"name", "description", "expires", "credential"}, []string{"name", "credential"})
			if res != nil {
				return res, nil
			}
			k, raw, err := credentialArg(args)
			if err != nil {
				return invalidArgs(err), nil
			}
			head, err := p.credentialHeader(args, schemagen.Create)
			if err != nil {
				return invalidArgs(err), nil
			}
			rules, err := k.Rules()
			if err != nil {
				return mcp.NewToolResultError(err.Error()), nil
			}
			if err := p.validateInput(rules, raw, schemagen.Create, nil, func(maskedSecret) string { return "send the real secret" }); err != nil {
				return invalidArgs(fmt.Errorf("credential.%s: %w", k.Type, err)), nil
			}
			ctx, done, err := w.lockedWrite(ctx, client, "create\x00"+k.Type+"\x00"+head.Name)
			if err != nil {
				return w.errorResult("create", "", head.Name, err, redaction{}), nil
			}
			defer done()
			wr, err := client.CredentialCreate(ctx, k.Type, ak.CredentialWrite{CredentialHeader: head, Credentials: raw})
			var oe *ak.OutcomeError
			if errors.As(err, &oe) {
				return w.outcomeResult(oe, head.Name, credentialRedaction(rules, raw)), nil
			}
			if err != nil {
				return w.errorResult("create", "", head.Name, err, credentialRedaction(rules, raw)), nil
			}
			var out strings.Builder
			fmt.Fprintf(&out, "Created %s credential %q (type %s) with id %s. "+internalWrite+" Secret values are not shown.\n",
				k.Noun, head.Name, k.Type, orUnknown(wr.ID))
			c := &ak.Credential{ID: wr.ID, Name: head.Name, Type: k.Type, Expires: head.Expires}
			if head.Description != nil {
				c.Description = *head.Description
			}
			credentialSummary(&out, c)
			return mcp.NewToolResultText(out.String()), nil
		}
	}
}

// CredentialUpdate returns the credential_update handler.
func CredentialUpdate(p *WritePipeline) func(*ak.AlkiraClient) ToolHandler {
	w := credentialCall(p)
	return func(client *ak.AlkiraClient) ToolHandler {
		return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			args, res := toolArgs(req, []string{"id", "name", "description", "expires", "credential"}, []string{"id", "credential"})
			if res != nil {
				return res, nil
			}
			id, res := credentialIDArg(args)
			if res != nil {
				return res, nil
			}
			k, raw, err := credentialArg(args)
			if err != nil {
				return invalidArgs(err), nil
			}
			if !k.Update {
				return refuse("update_refused", fmt.Sprintf("The backend does not update %s credentials (type %s); nothing was sent. Create a new credential, point its users at it, then delete this one.", k.Noun, k.Type)), nil
			}
			head, err := p.credentialHeader(args, schemagen.Patch)
			if err != nil {
				return invalidArgs(err), nil
			}
			if d, set := args["description"]; set && d == nil {
				// client-go resends the stored description for a nil one.
				head.Description = new(string)
			}
			if e, set := args["expires"]; set && e == nil {
				return invalidArgs(errors.New("expires cannot be cleared by this tool: omit it to keep the stored expiry, or send a new one in epoch seconds")), nil
			}
			rules, err := k.Rules()
			if err != nil {
				return mcp.NewToolResultError(err.Error()), nil
			}
			if err := p.validateInput(rules, raw, schemagen.Create, nil, credentialMaskAdvice(k.Type)); err != nil {
				return invalidArgs(fmt.Errorf("credential.%s: %w", k.Type, err)), nil
			}
			ctx, done, err := w.lockedWrite(ctx, client, "id\x00"+id)
			if err != nil {
				return w.errorResult("update", id, head.Name, err, redaction{}), nil
			}
			defer done()
			wr, err := client.CredentialUpdate(ctx, k.Type, id, ak.CredentialWrite{CredentialHeader: head, Credentials: raw})
			var oe *ak.OutcomeError
			if errors.As(err, &oe) {
				return w.outcomeResult(oe, head.Name, credentialRedaction(rules, raw)), nil
			}
			if errors.Is(err, ak.ErrUpdateUnsupported) {
				return refuse("update_refused", fmt.Sprintf("The backend does not update %s credentials; nothing was sent.", k.Noun)), nil
			}
			if err != nil {
				return w.errorResult("update", id, head.Name, err, credentialRedaction(rules, raw)), nil
			}
			var prev ak.Credential
			_ = json.Unmarshal(wr.Previous, &prev)
			name := head.Name
			if name == "" {
				name = prev.Name
			}
			var out strings.Builder
			fmt.Fprintf(&out, "Updated %s credential %q (id %s, type %s): the stored credential was replaced with the values sent. "+internalWrite+" Secret values are not shown.\n", k.Noun, name, id, k.Type)
			if k.Type == "awsvpc" && credentialMode(raw) == "ROLE" {
				out.WriteString(AwsRoleWarning + "\n")
			}
			c := prev
			c.Name = name
			if head.Description != nil {
				c.Description = *head.Description
			}
			if head.Expires != nil {
				c.Expires = head.Expires
			}
			credentialSummary(&out, &c)
			out.WriteString("Previous metadata:\n")
			out.WriteString(credentialText(prev))
			return mcp.NewToolResultText(out.String()), nil
		}
	}
}

// credentialMode returns the type field of an awsvpc credential body; unset is ACCESS_KEY.
func credentialMode(raw []byte) string {
	var m struct {
		Type string `json:"type"`
	}
	_ = json.Unmarshal(raw, &m)
	if m.Type == "" {
		return "ACCESS_KEY"
	}
	return m.Type
}

func credentialIDArg(args map[string]any) (string, *mcp.CallToolResult) {
	id, ok := args["id"].(string)
	if !ok || !credentialID.MatchString(id) {
		return "", invalidArgs(errors.New("id must be a credential id: letters, digits and hyphens"))
	}
	return id, nil
}

// credentialTarget resolves the kind and stored metadata of a delete target.
func credentialTarget(ctx context.Context, client *ak.AlkiraClient, typ, id string) (ak.CredentialKind, *ak.Credential, error) {
	if typ == "" {
		found, err := client.CredentialFind(ctx, id)
		if err != nil {
			return ak.CredentialKind{}, nil, err
		}
		typ = found.Type
	}
	k, ok := ak.CredentialKindOf(typ)
	if !ok {
		return k, nil, fmt.Errorf("%w: credential id %s has type %s, which these tools do not change", ak.ErrInvalidInput, id, typ)
	}
	c, err := client.CredentialMeta(ctx, k.Type, id)
	return k, c, err
}

// credentialState is the state a delete code binds: the stored metadata and
// its createdAt, which changes when the secret is replaced.
func credentialState(c *ak.Credential) ([32]byte, error) {
	b, _ := json.Marshal(map[string]any{"credential": c, "createdAt": c.CreatedAt})
	return confirm.StateHash(b, nil)
}

// credentialUsers names the objects of the tenant network that reference id.
func credentialUsers(uses []ak.CredentialUse) string {
	var names []string
	for _, u := range uses {
		s := u.Name
		var where []string
		if u.EntityType != "" {
			where = append(where, strings.ToLower(u.EntityType))
		}
		if u.Cxp != "" {
			where = append(where, "CXP "+u.Cxp)
		}
		if where != nil {
			s += " (" + strings.Join(where, ", ") + ")"
		}
		names = append(names, s)
	}
	sort.Strings(names)
	return strings.Join(slices.Compact(names), "; ")
}

// CredentialDelete returns the credential_delete handler: a preview with a
// code, then the DELETE with the code.
func CredentialDelete(p *WritePipeline) func(*ak.AlkiraClient) ToolHandler {
	w := credentialCall(p)
	return func(client *ak.AlkiraClient) ToolHandler {
		return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			args, res := toolArgs(req, []string{"id", "type", "confirmCode"}, []string{"id"})
			if res != nil {
				return res, nil
			}
			id, res := credentialIDArg(args)
			if res != nil {
				return res, nil
			}
			typ, _ := args["type"].(string)
			if _, set := args["type"]; set {
				if k, ok := ak.CredentialKindOf(typ); !ok || k.Type != typ {
					return invalidArgs(fmt.Errorf("unknown credential type %v", args["type"])), nil
				}
			}
			code, res := confirmCodeArg(args)
			if res != nil {
				return res, nil
			}
			if p.confirm == nil {
				return refuse(RefusalConfirmUnavailable, "Deletes are unavailable: no confirmation key is configured, so no confirmation code can be issued or checked; nothing was sent."), nil
			}
			tenant := tenantOf(client)
			if code == "" {
				ctx, cancel := context.WithTimeout(ctx, p.timeout)
				defer cancel()
				return credentialPreview(ctx, w, client, tenant, typ, id), nil
			}
			if err := p.confirm.CheckSignature(code, tenant, CredentialFamily, id); err != nil {
				return w.confirmRefusal(err, id), nil
			}
			ctx, done, err := w.lockedWrite(ctx, client, "id\x00"+id)
			if err != nil {
				return w.errorResult("delete", id, "", err, redaction{}), nil
			}
			defer done()
			k, stored, err := credentialTarget(ctx, client, typ, id)
			if err != nil {
				return w.errorResult("delete", id, "", err, redaction{}), nil
			}
			state, err := credentialState(stored)
			if err != nil {
				return w.errorResult("delete", id, stored.Name, err, redaction{}), nil
			}
			if err := p.confirm.Check(code, tenant, CredentialFamily, id, state); err != nil {
				return w.confirmRefusal(err, id), nil
			}
			wr, err := client.CredentialDelete(ctx, k.Type, id)
			var oe *ak.OutcomeError
			if errors.As(err, &oe) {
				if ae := (*ak.APIError)(nil); oe.Current != nil && errors.As(oe.Err, &ae) {
					return refuse("backend_error", fmt.Sprintf("Not deleted: the backend answered the DELETE of credential %q (id %s) with status %d, and the credential still exists. Retry the delete later.%s", stored.Name, id, ae.Status, ids(ae))), nil
				}
				return w.outcomeResult(oe, stored.Name, redaction{}), nil
			}
			if err != nil {
				return w.errorResult("delete", id, stored.Name, err, redaction{}), nil
			}
			var out strings.Builder
			switch {
			case wr.Status >= 400 && wr.Unchanged:
				fmt.Fprintf(&out, "Not deleted: the backend answered the DELETE of %s credential %q (id %s) with not found (status %d), but the credential still exists. This tenant does not own it: Alkira shares it with every tenant, and no tenant can delete it.\n", k.Noun, stored.Name, id, wr.Status)
			case wr.Status >= 400:
				fmt.Fprintf(&out, "%s credential %q (id %s) was already deleted: the backend answered the DELETE with not found (status %d).\n", k.Noun, stored.Name, id, wr.Status)
			case wr.Unchanged:
				fmt.Fprintf(&out, "Not deleted: the backend answered the DELETE of %s credential %q (id %s) with success, but the credential still exists. A %s credential is single-use: the backend keeps it while a connector or service still uses it.\n", k.Noun, stored.Name, id, k.Type)
				if uses, err := client.CredentialUses(ctx); err == nil && len(uses[id]) > 0 {
					fmt.Fprintf(&out, "Used by: %s.\n", credentialUsers(uses[id]))
				}
			default:
				fmt.Fprintf(&out, "Deleted %s credential %q (id %s, type %s). "+internalWrite+"\n", k.Noun, stored.Name, id, k.Type)
			}
			out.WriteString("Previous metadata:\n")
			out.WriteString(credentialText(stored))
			return mcp.NewToolResultText(out.String()), nil
		}
	}
}

func credentialPreview(ctx context.Context, w writeCall[ak.Credential], client *ak.AlkiraClient, tenant, typ, id string) *mcp.CallToolResult {
	k, c, err := credentialTarget(ctx, client, typ, id)
	if err != nil {
		return w.errorResult(verbPreview, id, "", err, redaction{})
	}
	state, err := credentialState(c)
	if err != nil {
		return w.errorResult("delete", id, c.Name, err, redaction{})
	}
	code, exp := w.p.confirm.Issue(tenant, CredentialFamily, id, state)

	var out strings.Builder
	fmt.Fprintf(&out, "Delete preview for %s credential %q (id %s, type %s). Nothing was deleted.\n", k.Noun, c.Name, id, k.Type)
	out.WriteString("Deployed: not applicable; credentials are not provisioned. The delete takes effect at once.\n")
	uses, uerr := client.CredentialUses(ctx)
	switch {
	case uerr != nil:
		out.WriteString("In use: unknown; the references of this tenant network could not be read.\n")
	case len(uses[id]) > 0:
		fmt.Fprintf(&out, "In use by (this tenant network): %s.\n", credentialUsers(uses[id]))
	default:
		out.WriteString("In use: no object of this tenant network is listed as using it. The list comes from a cache of the network and can lag a change made moments ago; other tenant networks are not listed.\n")
	}
	if k.SingleUse {
		out.WriteString("Single-use type: while a connector or service still uses it, the backend answers the delete with success and deletes nothing, and deletes it once nothing uses it. The confirmed delete then reports that the credential still exists.\n")
	} else {
		out.WriteString("While anything uses it, the backend refuses the delete and nothing is deleted.\n")
	}
	// An AWS credential the service reports no subtype for may be a role.
	if k.Type == "awsvpc" && c.SubType != "ACCESS_KEY" {
		out.WriteString(AwsRoleWarning + "\n")
	}
	fmt.Fprintf(&out, "To delete it, call %s_delete with id %s and confirmCode %s before %s.\n", CredentialFamily, id, code, exp.UTC().Format(time.RFC3339))
	fmt.Fprintf(&out, "confirmCode: %s\nexpires: %s\n", code, exp.UTC().Format(time.RFC3339))
	credentialSummary(&out, c)
	return mcp.NewToolResultText(out.String())
}
