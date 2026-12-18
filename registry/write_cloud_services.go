package registry

import (
	ak "github.com/alkiranet/client-go/tenant"
	"github.com/alkiranet/mcp-alkira/handlers"
	"github.com/alkiranet/mcp-alkira/tools"
	"github.com/alkiranet/mcp-alkira/writes"
	"github.com/mark3labs/mcp-go/server"
)

func init() {
	writeFamilies = append(writeFamilies,
		family(writes.ConnectorAzureVhub),
		family(writes.ConnectorAzureVnetThirdParty),
		family(writes.PeeringGatewayCxp),
		family(writes.PeeringGatewayCxpAttachment),
		family(writes.ServiceBluecat),
		family(writes.ServiceF5VServerEndpoint),
	)
	readToolSets = append(readToolSets, func(srv *server.MCPServer, get handlers.ClientProvider, _ []handlers.WriteOption) error {
		gateway := func(h func(*ak.AlkiraClient) handlers.ToolHandler) func(*ak.AlkiraClient) handlers.ToolHandler {
			return handlers.FlagGated("CXP peering gateway", ak.PeeringGatewayCxpDescriptor(), h)
		}
		attachment := func(h func(*ak.AlkiraClient) handlers.ToolHandler) func(*ak.AlkiraClient) handlers.ToolHandler {
			return handlers.FlagGated("CXP peering gateway attachment", ak.PeeringGatewayCxpAttachmentDescriptor(), h)
		}
		srv.AddTool(tools.ConnectorAzureVhubGetAll(), perCall(get, handlers.ConnectorAzureVhubGetAll))
		srv.AddTool(tools.ConnectorAzureVhubGetById(), perCall(get, handlers.ConnectorAzureVhubGetById))
		srv.AddTool(tools.ConnectorAzureVhubGetByName(), perCall(get, handlers.ConnectorAzureVhubGetByName))
		srv.AddTool(tools.ConnectorAzureVnetThirdPartyGetAll(), perCall(get, handlers.ConnectorAzureVnetThirdPartyGetAll))
		srv.AddTool(tools.ConnectorAzureVnetThirdPartyGetById(), perCall(get, handlers.ConnectorAzureVnetThirdPartyGetById))
		srv.AddTool(tools.ConnectorAzureVnetThirdPartyGetByName(), perCall(get, handlers.ConnectorAzureVnetThirdPartyGetByName))
		srv.AddTool(tools.PeeringGatewayCxpGetAll(), perCall(get, gateway(handlers.PeeringGatewayCxpGetAll)))
		srv.AddTool(tools.PeeringGatewayCxpGetById(), perCall(get, gateway(handlers.PeeringGatewayCxpGetById)))
		srv.AddTool(tools.PeeringGatewayCxpGetByName(), perCall(get, gateway(handlers.PeeringGatewayCxpGetByName)))
		srv.AddTool(tools.PeeringGatewayCxpAttachmentGetAll(), perCall(get, attachment(handlers.PeeringGatewayCxpAttachmentGetAll)))
		srv.AddTool(tools.PeeringGatewayCxpAttachmentGetById(), perCall(get, attachment(handlers.PeeringGatewayCxpAttachmentGetById)))
		srv.AddTool(tools.PeeringGatewayCxpAttachmentGetByName(), perCall(get, attachment(handlers.PeeringGatewayCxpAttachmentGetByName)))
		srv.AddTool(tools.ServiceBluecatGetAll(), perCall(get, handlers.ServiceBluecatGetAll))
		srv.AddTool(tools.ServiceBluecatGetById(), perCall(get, handlers.ServiceBluecatGetById))
		srv.AddTool(tools.ServiceBluecatGetByName(), perCall(get, handlers.ServiceBluecatGetByName))
		srv.AddTool(tools.ServiceF5VServerEndpointGetAll(), perCall(get, handlers.ServiceF5VServerEndpointGetAll))
		srv.AddTool(tools.ServiceF5VServerEndpointGetById(), perCall(get, handlers.ServiceF5VServerEndpointGetById))
		srv.AddTool(tools.ServiceF5VServerEndpointGetByName(), perCall(get, handlers.ServiceF5VServerEndpointGetByName))
		return nil
	})
}
