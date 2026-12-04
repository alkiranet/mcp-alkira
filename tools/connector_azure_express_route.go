package tools

import (
	"github.com/mark3labs/mcp-go/mcp"
)

func ConnectorAzureExpressRouteGetAll() mcp.Tool {
	return mcp.NewTool("connector_azure_express_route_get_all",
		mcp.WithDescription("Get all Azure ExpressRoute connectors. Tunnel pre-shared keys are masked."),
		mcp.WithString("offset",
			mcp.Description("Pagination offset"),
			mcp.DefaultString("0"),
		),
		mcp.WithString("limit",
			mcp.Description("Pagination limit"),
			mcp.DefaultString("50"),
		),
		mcp.WithReadOnlyHintAnnotation(true),
		mcp.WithDestructiveHintAnnotation(false),
	)
}

func ConnectorAzureExpressRouteGetById() mcp.Tool {
	return mcp.NewTool("connector_azure_express_route_get_by_id",
		mcp.WithDescription("Get details of one Azure ExpressRoute connector by its ID. Tunnel pre-shared keys are masked."),
		mcp.WithString("connectorId",
			mcp.Required(),
			mcp.Description("Connector ID."),
		),
		mcp.WithReadOnlyHintAnnotation(true),
		mcp.WithDestructiveHintAnnotation(false),
	)
}

func ConnectorAzureExpressRouteGetByName() mcp.Tool {
	return mcp.NewTool("connector_azure_express_route_get_by_name",
		mcp.WithDescription("Get details of one Azure ExpressRoute connector by its name. Tunnel pre-shared keys are masked."),
		mcp.WithString("connectorName",
			mcp.Required(),
			mcp.Description("Connector Name."),
		),
		mcp.WithReadOnlyHintAnnotation(true),
		mcp.WithDestructiveHintAnnotation(false),
	)
}

func ConnectorAzureExpressRouteGetTotal() mcp.Tool {
	return mcp.NewTool("connector_azure_express_route_get_total",
		mcp.WithDescription("Get total numbers of Azure ExpressRoute connectors."),
		mcp.WithReadOnlyHintAnnotation(true),
		mcp.WithDestructiveHintAnnotation(false),
	)
}