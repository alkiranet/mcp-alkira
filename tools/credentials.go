package tools

import (
	"github.com/mark3labs/mcp-go/mcp"
)

// TranscriptWarning is the warning every credential tool carries.
const TranscriptWarning = "Secret values passed to credential_create or credential_update are visible in the conversation transcript and to the model provider, although no tool output shows them; create and replace long-lived cloud secrets in the Alkira portal instead."

// credentialReadNote says what the credential read tools leave out.
const credentialReadNote = " Each credential shows only id, name, type, subType, description and expires: secret values, and the plain-text attributes the backend keeps with some types (AWS access key ids and role ARNs, Google Cloud project and client ids, Azure ids), are never returned. " + TranscriptWarning

func CredentialGetAll() mcp.Tool {
	return mcp.NewTool("credential_get_all",
		mcp.WithDescription("Get the tenant's credentials, which connectors and services reference by id."+credentialReadNote),
		mcp.WithString("type",
			mcp.Description("Only credentials of this type, such as awsvpc or f5-lb-instance."),
		),
		mcp.WithReadOnlyHintAnnotation(true),
		mcp.WithDestructiveHintAnnotation(false),
	)
}

func CredentialGetById() mcp.Tool {
	return mcp.NewTool("credential_get_by_id",
		mcp.WithDescription("Get one credential by its id."+credentialReadNote),
		mcp.WithString("id",
			mcp.Required(),
			mcp.Description("Credential id."),
		),
		mcp.WithString("type",
			mcp.Description("Credential type, such as awsvpc. With it the credential is read by type and id; without it the id is looked up in the tenant's credential list."),
		),
		mcp.WithReadOnlyHintAnnotation(true),
		mcp.WithDestructiveHintAnnotation(false),
	)
}

func CredentialGetByName() mcp.Tool {
	return mcp.NewTool("credential_get_by_name",
		mcp.WithDescription("Get the credentials with a name. Names are unique per type only, so more than one credential can match."+credentialReadNote),
		mcp.WithString("name",
			mcp.Required(),
			mcp.Description("Credential name."),
		),
		mcp.WithReadOnlyHintAnnotation(true),
		mcp.WithDestructiveHintAnnotation(false),
	)
}
