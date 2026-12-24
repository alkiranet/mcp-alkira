package handlers

import (
	"context"
	"net/url"

	ak "github.com/alkiranet/client-go/tenant"
	"github.com/mark3labs/mcp-go/mcp"
)

// The Lumen Intelligent Gateway and connector bodies hold no secret field
// (TPS LumenIntelligentGateway.java, LumenIntelligentGatewayConnector.java),
// so the read tools return them as the backend sends them.

func lumenGatewayAPI(c *ak.AlkiraClient) reader { return ak.NewLumenIntelligentGateway(c) }

var (
	LumenIntelligentGatewayGetAll   = cloudGetAll(lumenGatewayAPI)
	LumenIntelligentGatewayGetById  = cloudGetByID(lumenGatewayAPI, "lumenIntelligentGatewayId")
	LumenIntelligentGatewayGetTotal = getTotal(lumenGatewayAPI)
)

func LumenIntelligentGatewayGetByName(client *ak.AlkiraClient) ToolHandler {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		name, err := request.RequireString("lumenIntelligentGatewayName")
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		return readResult(client.LumenIntelligentGatewayByName(name))
	}
}

func LumenIntelligentGatewayOnRampRegions(client *ak.AlkiraClient) ToolHandler {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		cxp, err := request.RequireString("cxp")
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		offset, limit, err := pagingArgs(request, "0", "100")
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		return readResult(client.LumenOnRampRegions(cxp, offset, limit))
	}
}

// LumenIntelligentGatewayBillingAccounts reads tenant-billing GET
// /billing-accounts, as the portal gateway form does (karrawa
// views/multiCloudGateways/SelectLumenBillingAccount.js).
func LumenIntelligentGatewayBillingAccounts(client *ak.AlkiraClient) ToolHandler {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		offset, limit, err := pagingArgs(request, "0", "100")
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		q := url.Values{"offset": {offset}, "limit": {limit}}
		if s := request.GetString("search", ""); s != "" {
			q.Set("search", s)
		}
		data, err := client.Get(client.URI + "/billing-accounts?" + q.Encode())
		return readResult(string(data), err)
	}
}

func LumenIntelligentGatewayLoopbackSubnets(client *ak.AlkiraClient) ToolHandler {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return readResult(client.LumenLoopbackSubnets())
	}
}
