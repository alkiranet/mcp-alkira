package registry

import (
	"github.com/alkiranet/mcp-alkira/handlers"
	"github.com/alkiranet/mcp-alkira/tools"
	"github.com/alkiranet/mcp-alkira/writes"
	"github.com/mark3labs/mcp-go/server"
)

// The credential tools. The write tools serve every credential type and are
// not a write family: credentials have no GET of a stored body to merge a
// patch into. WithWriteFamilies selects them as "credential".
func init() {
	readToolSets = append(readToolSets, func(srv *server.MCPServer, get handlers.ClientProvider, _ []handlers.WriteOption) error {
		srv.AddTool(tools.CredentialGetAll(), perCall(get, handlers.CredentialGetAll))
		srv.AddTool(tools.CredentialGetById(), perCall(get, handlers.CredentialGetById))
		srv.AddTool(tools.CredentialGetByName(), perCall(get, handlers.CredentialGetByName))
		return nil
	})
	toolSetFamilies = append(toolSetFamilies, handlers.CredentialFamily)
	writeToolSets = append(writeToolSets, func(srv *server.MCPServer, get handlers.ClientProvider, p *handlers.WritePipeline) {
		if p.Serves(handlers.CredentialFamily) {
			writes.RegisterCredentials(srv, get, p)
		}
	})
}
