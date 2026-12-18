package registry

import (
	ak "github.com/alkiranet/client-go/tenant"
	"github.com/alkiranet/mcp-alkira/handlers"
	"github.com/alkiranet/mcp-alkira/tools"
	"github.com/alkiranet/mcp-alkira/writes"
	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

// The Lumen Intelligent Gateway and connector read and write tools. The
// gateway create places a billable Lumen order and takes two steps
// (handlers.CreateConfirm).
func init() {
	readToolSets = append(readToolSets, func(srv *server.MCPServer, get handlers.ClientProvider, _ []handlers.WriteOption) error {
		gated := func(h func(*ak.AlkiraClient) handlers.ToolHandler) func(*ak.AlkiraClient) handlers.ToolHandler {
			return handlers.FlagGated("Lumen Intelligent Gateway", ak.ConnectorLumenIntelligentGatewayDescriptor(), h)
		}
		srv.AddTool(tools.LumenIntelligentGatewayGetAll(), perCall(get, gated(handlers.LumenIntelligentGatewayGetAll)))
		srv.AddTool(tools.LumenIntelligentGatewayGetById(), perCall(get, gated(handlers.LumenIntelligentGatewayGetById)))
		srv.AddTool(tools.LumenIntelligentGatewayGetByName(), perCall(get, gated(handlers.LumenIntelligentGatewayGetByName)))
		srv.AddTool(tools.LumenIntelligentGatewayGetTotal(), perCall(get, gated(handlers.LumenIntelligentGatewayGetTotal)))
		srv.AddTool(tools.LumenIntelligentGatewayOnRampRegions(), perCall(get, gated(handlers.LumenIntelligentGatewayOnRampRegions)))
		srv.AddTool(tools.LumenIntelligentGatewayBillingAccounts(), perCall(get, gated(handlers.LumenIntelligentGatewayBillingAccounts)))
		srv.AddTool(tools.LumenIntelligentGatewayLoopbackSubnets(), perCall(get, gated(handlers.LumenIntelligentGatewayLoopbackSubnets)))
		connectorTools := []mcp.Tool{
			tools.ConnectorLumenIntelligentGatewayGetAll(),
			tools.ConnectorLumenIntelligentGatewayGetById(),
			tools.ConnectorLumenIntelligentGatewayGetByName(),
			tools.ConnectorLumenIntelligentGatewayGetTotal(),
		}
		for i, h := range handlers.ConnectorReads(ak.NewLumenIntelligentGatewayConnector) {
			srv.AddTool(connectorTools[i], perCall(get, gated(h)))
		}
		return nil
	})
	writeFamilies = append(writeFamilies,
		family(writes.LumenIntelligentGateway),
		family(writes.ConnectorLumenIntelligentGateway),
	)
}
