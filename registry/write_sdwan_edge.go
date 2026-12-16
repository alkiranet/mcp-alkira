package registry

import (
	ak "github.com/alkiranet/client-go/tenant"
	"github.com/alkiranet/mcp-alkira/handlers"
	"github.com/alkiranet/mcp-alkira/tools"
	"github.com/alkiranet/mcp-alkira/writes"
	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

// The Juniper SD-WAN, Meraki SD-WAN, Prisma SD-WAN and Akamai Prolexic
// connector families: read tools in Register, write tools in RegisterWrite.
func init() {
	readToolSets = append(readToolSets, func(srv *server.MCPServer, get handlers.ClientProvider, _ []handlers.WriteOption) error {
		addReads(srv, get, tools.ConnectorJuniperSdwanReads(), handlers.ConnectorReads(ak.NewConnectorJuniperSdwan))
		addReads(srv, get, tools.ConnectorMerakiSdwanReads(), handlers.ConnectorReads(ak.NewConnectorMerakiSdwan))
		addReads(srv, get, tools.ConnectorPrismaSdwanReads(), handlers.ConnectorReads(ak.NewConnectorPrismaSdwan))
		addReads(srv, get, tools.ConnectorAkamaiProlexicReads(), handlers.ConnectorReads(ak.NewConnectorAkamaiProlexic))
		return nil
	})
	writeFamilies = append(writeFamilies,
		family(writes.ConnectorJuniperSdwan),
		family(writes.ConnectorMerakiSdwan),
		family(writes.ConnectorPrismaSdwan),
		family(writes.ConnectorAkamaiProlexic),
	)
}

// addReads registers each tool with the handler at the same index.
func addReads(srv *server.MCPServer, get handlers.ClientProvider, ts []mcp.Tool, hs []func(*ak.AlkiraClient) handlers.ToolHandler) {
	for i, t := range ts {
		srv.AddTool(t, perCall(get, hs[i]))
	}
}
