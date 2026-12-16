package handlers

import (
	"context"
	"encoding/json"
	"net/url"

	ak "github.com/alkiranet/client-go/tenant"
	"github.com/mark3labs/mcp-go/mcp"
)

// reader is the read side of ak.AlkiraApi.
type reader interface {
	GetAll(offset, limit string) (string, error)
	GetById(id string) (string, error)
	GetByName(name string) (string, error)
	GetCount() (string, error)
}

// cloudGetAll answers a paged get_all from the reader api returns.
func cloudGetAll(api func(*ak.AlkiraClient) reader) func(*ak.AlkiraClient) ToolHandler {
	return func(client *ak.AlkiraClient) ToolHandler {
		return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			offset, limit, err := pagingArgs(request, "0", "50")
			if err != nil {
				return mcp.NewToolResultError(err.Error()), nil
			}
			return readResult(api(client).GetAll(offset, limit))
		}
	}
}

// cloudGetByID answers a get_by_id with the id in arg.
func cloudGetByID(api func(*ak.AlkiraClient) reader, arg string) func(*ak.AlkiraClient) ToolHandler {
	return func(client *ak.AlkiraClient) ToolHandler {
		return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			id, err := request.RequireString(arg)
			if err != nil {
				return mcp.NewToolResultError(err.Error()), nil
			}
			return readResult(api(client).GetById(id))
		}
	}
}

// cloudGetByName answers a get_by_name with the name in arg.
func cloudGetByName(api func(*ak.AlkiraClient) reader, arg string) func(*ak.AlkiraClient) ToolHandler {
	return func(client *ak.AlkiraClient) ToolHandler {
		return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			name, err := request.RequireString(arg)
			if err != nil {
				return mcp.NewToolResultError(err.Error()), nil
			}
			return readResult(api(client).GetByName(name))
		}
	}
}

// getTotal answers a get_total.
func getTotal(api func(*ak.AlkiraClient) reader) func(*ak.AlkiraClient) ToolHandler {
	return func(client *ak.AlkiraClient) ToolHandler {
		return func(context.Context, mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			return readResult(api(client).GetCount())
		}
	}
}

func readResult(data string, err error) (*mcp.CallToolResult, error) {
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	return mcp.NewToolResultText(data), nil
}

func vhubAPI(c *ak.AlkiraClient) reader      { return ak.NewConnectorAzureVhub(c) }
func vnet3pAPI(c *ak.AlkiraClient) reader    { return ak.NewConnectorAzureVnetThirdParty(c) }
func cpgAPI(c *ak.AlkiraClient) reader       { return ak.NewPeeringGatewayCxp(c) }
func cpgAttachAPI(c *ak.AlkiraClient) reader { return ak.NewPeeringGatewayCxpAttachment(c) }
func bluecatAPI(c *ak.AlkiraClient) reader   { return ak.NewServiceBluecat(c) }
func f5VServerAPI(c *ak.AlkiraClient) reader { return ak.NewF5vServerEndpoint(c) }

var (
	ConnectorAzureVhubGetAll              = cloudGetAll(vhubAPI)
	ConnectorAzureVhubGetById             = cloudGetByID(vhubAPI, "connectorId")
	ConnectorAzureVnetThirdPartyGetAll    = cloudGetAll(vnet3pAPI)
	ConnectorAzureVnetThirdPartyGetById   = cloudGetByID(vnet3pAPI, "connectorId")
	PeeringGatewayCxpGetAll               = cloudGetAll(cpgAPI)
	PeeringGatewayCxpGetById              = cloudGetByID(cpgAPI, "peeringGatewayId")
	PeeringGatewayCxpAttachmentGetById    = cloudGetByID(cpgAttachAPI, "attachmentId")
	ServiceBluecatGetAll                  = cloudGetAll(bluecatAPI)
	ServiceBluecatGetById                 = cloudGetByID(bluecatAPI, "serviceId")
	ConnectorAzureVhubGetByName           = cloudGetByName(vhubAPI, "connectorName")
	ConnectorAzureVnetThirdPartyGetByName = cloudGetByName(vnet3pAPI, "connectorName")
	PeeringGatewayCxpGetByName            = cloudGetByName(cpgAPI, "peeringGatewayName")
	PeeringGatewayCxpAttachmentGetByName  = cloudGetByName(cpgAttachAPI, "attachmentName")
	ServiceBluecatGetByName               = cloudGetByName(bluecatAPI, "serviceName")
	ServiceF5VServerEndpointGetAll        = cloudGetAll(f5VServerAPI)
	ServiceF5VServerEndpointGetById       = cloudGetByID(f5VServerAPI, "endpointId")
)

// PeeringGatewayCxpAttachmentGetAll lists attachments, optionally of one
// gateway; TPS does not page this collection.
func PeeringGatewayCxpAttachmentGetAll(client *ak.AlkiraClient) ToolHandler {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		api := ak.NewPeeringGatewayCxpAttachment(client)
		if gw := request.GetString("peeringGatewayId", ""); gw != "" {
			api.Uri += "?" + url.Values{"peeringGatewayId": {gw}}.Encode()
		}
		return readResult(api.GetAll("", ""))
	}
}

// ServiceF5VServerEndpointGetByName returns the endpoint of a name. The
// collection refuses paginated=false (F5vServerEndPointServiceController.java:72),
// which GetByName sends, so the name is matched in the whole list.
func ServiceF5VServerEndpointGetByName(client *ak.AlkiraClient) ToolHandler {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		name, err := request.RequireString("endpointName")
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		api := ak.NewF5vServerEndpoint(client)
		api.Pagination = ak.PaginationOff
		data, err := api.GetAll("", "")
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		var rows []json.RawMessage
		if err := json.Unmarshal([]byte(data), &rows); err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		return readResult(exactName(rows, name))
	}
}
