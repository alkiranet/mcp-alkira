package writes

import (
	"fmt"
	"strings"

	ak "github.com/alkiranet/client-go/tenant"
	"github.com/alkiranet/mcp-alkira/handlers"
	"github.com/alkiranet/mcp-alkira/internal/schemagen"
	"github.com/alkiranet/mcp-alkira/tools"
	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

// The credential tools serve every credential type through one tool per
// verb. The credential argument is an object with exactly one key, the
// type, whose value has that type's exact schema, so each type keeps its
// own required fields and additionalProperties false without a oneOf.

// secretNote describes a masked credential field.
const secretNote = "Secret: never shown in any output, but visible in the conversation transcript."

// RegisterCredentials adds credential_create, credential_update and
// credential_delete to srv.
func RegisterCredentials(srv *server.MCPServer, get handlers.ClientProvider, p *handlers.WritePipeline) {
	for _, t := range CredentialTools(p.Schema()) {
		var h func(*ak.AlkiraClient) handlers.ToolHandler
		switch t.Name {
		case "credential_create":
			h = handlers.CredentialCreate(p)
		case "credential_update":
			h = handlers.CredentialUpdate(p)
		default:
			h = handlers.CredentialDelete(p)
		}
		srv.AddTool(t, handlers.PerCall(get, h))
	}
}

// secretFormats holds the backend's format rules of secret fields
// (credentials-java model/credentials and FtntSDWANConnectorInstanceCredentialService).
// A backend error about a secret field shows its code only, since the message
// can repeat the value, so the rule has to be known before the call.
var secretFormats = map[string]string{
	"bluecat-bdds-instance-license": "clientId has at least 8 characters, activationKey at least 16.",
	"chkpfw":                        "adminPassword has at least 6 characters.",
	"chkpfw-instance":               "sicKey has at least 8 characters.",
	"cisco-ftdv-fw-instance":        "adminPassword has at least 8 letters, digits and characters of @#*_+!-, with an upper-case letter, a lower-case letter, a digit and one of those special characters.",
	"f5-lb-instance":                "password has at least 12 letters and digits, with an upper-case letter, a lower-case letter and a digit; no special characters.",
	"ftnt-sdwan-connector-instance": "password has 12 to 128 characters, with an upper-case letter, a lower-case letter, a digit and a special character.",
	"ftntfw":                        "password and alkiraAdminPassword have 12 to 128 characters, with an upper-case letter, a lower-case letter, a digit and a special character; no white space or quotes.",
	"pan":                           "password has at least 8 letters and digits, with an upper-case letter, a lower-case letter and a digit; no special characters.",
	"pan-masterkey":                 "masterKey has exactly 16 characters.",
}

// credentialSchema returns the schema of one type's credentials object, for
// an update with its own facts.
func credentialSchema(g schemagen.Generator, k ak.CredentialKind, update bool) map[string]any {
	rules, err := k.Rules()
	if err != nil {
		panic(fmt.Sprintf("credential type %s: %v", k.Type, err))
	}
	s := g.Object(rules, schemagen.Create)
	props := s["properties"].(map[string]any)
	for _, r := range rules {
		f, ok := props[r.Name].(map[string]any)
		if !ok {
			continue
		}
		if r.Masked {
			if d, _ := f["description"].(string); d != "" {
				f["description"] = secretNote + " " + d
			} else {
				f["description"] = secretNote
			}
		}
		if !update {
			continue
		}
		// A client that fills in a default, or sends null for the field, would
		// replace the stored value with the default.
		delete(f, "default")
		if !r.Required && !r.HasDefault {
			f["type"] = []any{f["type"], "null"}
		}
	}
	desc := k.Noun + " credential."
	if !k.Update {
		desc += " The backend does not update this type."
	}
	if k.SingleUse {
		desc += " Single-use: a delete while a connector or service uses it deletes nothing."
	}
	switch k.Type {
	case "awsvpc":
		desc += " type ACCESS_KEY takes ec2AccessKey and ec2SecretKey; type ROLE takes ec2RoleArn. The backend sets the ExternalId."
	case "keypair":
		desc += " Imports publicKey; key pair generation is left to the portal, since it returns the private key."
	case "ftntfw-instance":
		desc += " licenseType BRING_YOUR_OWN needs licenseKey with scheme TERM_BASED and flexToken with scheme POINT_BASED."
	case "ftnt-sdwan-connector-instance":
		desc += " licenseType BRING_YOUR_OWN needs licenseKey."
	}
	if n := secretFormats[k.Type]; n != "" {
		desc += " " + n
	}
	if k.ExpiresRequired() {
		desc += " Needs expires, next to credential."
	}
	if update {
		// PANCredentialService.java:61-62, FtntFWCredentialService.java:82-83,
		// PANInstanceCredentialService.java:46-52.
		switch k.Type {
		case "pan", "ftntfw":
			desc += " userName cannot change: send the stored one."
		case "paninstance":
			desc += " authCode cannot change: leave it out to keep the stored one."
		}
	}
	s["description"] = desc
	return s
}

// credentialArg returns the schema of the credential argument over kinds.
func credentialArg(g schemagen.Generator, kinds []ak.CredentialKind, update bool, what string) map[string]any {
	props := map[string]any{}
	for _, k := range kinds {
		props[k.Type] = credentialSchema(g, k, update)
	}
	return map[string]any{
		"type": "object", "properties": props, "additionalProperties": false, "minProperties": 1, "maxProperties": 1,
		"description": "Exactly one key: the credential type. Its value holds the fields of that type" + what + ".",
	}
}

// CredentialTools returns the three credential write tools, with schemas built by g.
func CredentialTools(g schemagen.Generator) []mcp.Tool {
	headRules, err := ak.FieldRules[ak.CredentialHeader]()
	if err != nil {
		panic(err)
	}
	head := g.Object(headRules, schemagen.Create)["properties"].(map[string]any)
	expires := map[string]any{"type": "integer", "description": "Expiry in epoch seconds; must lie in the future."}

	all := ak.CredentialKinds()
	var fixed []string
	var updKinds []ak.CredentialKind
	for _, k := range all {
		if k.Update {
			updKinds = append(updKinds, k)
		} else {
			fixed = append(fixed, k.Type)
		}
	}
	types := make([]string, len(all))
	for i, k := range all {
		types[i] = k.Type
	}

	immediate := " Credentials apply at once: there is no provision step, and connectors and services that use the credential use the new value."
	transcript := " " + tools.TranscriptWarning

	createProps := map[string]any{
		"name": head["name"], "description": head["description"], "expires": expires,
		"credential": credentialArg(g, all, false, ", secrets included"),
	}
	create := tool("credential_create",
		"Create a tenant credential that connectors and services reference by id. Names are unique per type; a name the type already holds is refused with no request."+
			immediate+transcript+" "+handlers.AwsRoleWarning+" The result shows the new id and metadata, never the credential values."+dataNotInstructions,
		createProps, []string{"name", "credential"}, tools.CreateAnnotations)

	updName := cloneSchema(head["name"])
	updName["description"] = "New name; omitted keeps the stored name."
	updDesc := cloneSchema(head["description"])
	updDesc["description"] = "New description; omitted keeps the stored description, an empty string clears it."
	updExp := cloneSchema(expires)
	updExp["description"] = "New expiry in epoch seconds; omitted keeps the stored expiry. A stored expiry cannot be cleared: null is refused."
	updateProps := map[string]any{
		"id": credentialIDSchema(), "name": updName, "description": updDesc, "expires": updExp,
		"credential": credentialArg(g, updKinds, true, ", secrets included: the stored values cannot be read back, so every field is sent again"),
	}
	update := tool("credential_update",
		"Replace the values of a tenant credential. The backend stores the request whole and the stored secrets cannot be read back, so credential carries every field of the type, secrets included: an optional field left out is refused when the backend would erase its stored value, so send the value, or null when the credential has none. A field with a default takes no null, which would reset it: send its value. Its key must be the credential's stored type as credential_get_by_id shows it. "+
			"Name, description and expiry keep their stored values when omitted. Refused with no request for the types the backend does not update ("+strings.Join(fixed, ", ")+"): create a new credential instead."+
			immediate+transcript+" "+handlers.AwsRoleWarning+terraform+dataNotInstructions,
		updateProps, []string{"id", "credential"}, tools.UpdateAnnotations)

	del := tool("credential_delete",
		"Delete a tenant credential in two steps. Without confirmCode nothing is deleted: the call returns a preview (the credential's metadata, the objects of this tenant network that use it, and how the backend treats a credential in use) and a confirmCode valid for about 5 minutes. Call again with that confirmCode to delete; the code is refused if the credential changed since the preview. "+
			"A credential in use is not deleted: most types are refused, and the single-use types (F5 and Fortinet instance credentials among them) answer success while deleting nothing, which the result reports. The delete takes effect at once; nothing needs provisioning."+
			transcript+" "+handlers.AwsRoleWarning+terraform+dataNotInstructions,
		map[string]any{
			"id":          credentialIDSchema(),
			"type":        map[string]any{"type": "string", "enum": types, "description": "Credential type; omitted, it is looked up from the id."},
			"confirmCode": map[string]any{"type": "string", "description": "Code from the preview of this delete."},
		}, []string{"id"}, tools.DeleteAnnotations)
	return []mcp.Tool{create, update, del}
}

func credentialIDSchema() map[string]any {
	return map[string]any{"type": "string", "pattern": "^[A-Za-z0-9-]{1,64}$",
		"description": "Credential id, as credential_get_all, credential_get_by_name and credential_create return it."}
}

func cloneSchema(v any) map[string]any {
	out := map[string]any{}
	if m, ok := v.(map[string]any); ok {
		for k, e := range m {
			out[k] = e
		}
	}
	return out
}
