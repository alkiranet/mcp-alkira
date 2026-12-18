package tools

import (
	"github.com/mark3labs/mcp-go/mcp"
)

const lumenFlagNote = " Needs the tenant feature RELEASE-CONNECTOR-LUMEN-INTELLIGENT-GATEWAY-IN-AWS-CXPS."

func LumenIntelligentGatewayGetAll() mcp.Tool {
	return mcp.NewTool("lumen_intelligent_gateway_get_all",
		mcp.WithDescription("Get all Lumen Intelligent Gateways: name, tier, state, billing account, Lumen native id and the ids of the connectors that use each."+lumenFlagNote),
		mcp.WithString("offset",
			mcp.Description("Pagination offset"),
			mcp.DefaultString("0"),
		),
		mcp.WithString("limit",
			mcp.Description("Pagination limit, at most 100"),
			mcp.DefaultString("50"),
		),
		mcp.WithReadOnlyHintAnnotation(true),
		mcp.WithDestructiveHintAnnotation(false),
	)
}

func LumenIntelligentGatewayGetById() mcp.Tool {
	return mcp.NewTool("lumen_intelligent_gateway_get_by_id",
		mcp.WithDescription("Get one Lumen Intelligent Gateway by its ID."+lumenFlagNote),
		mcp.WithString("lumenIntelligentGatewayId",
			mcp.Required(),
			mcp.Description("Lumen Intelligent Gateway ID."),
		),
		mcp.WithReadOnlyHintAnnotation(true),
		mcp.WithDestructiveHintAnnotation(false),
	)
}

func LumenIntelligentGatewayGetByName() mcp.Tool {
	return mcp.NewTool("lumen_intelligent_gateway_get_by_name",
		mcp.WithDescription("Get the Lumen Intelligent Gateway with this exact name, as a list of zero or one gateway. "+
			"Use it after a lost create response: a gateway in state PENDING is still being confirmed with Lumen."+lumenFlagNote),
		mcp.WithString("lumenIntelligentGatewayName",
			mcp.Required(),
			mcp.Description("Lumen Intelligent Gateway name."),
		),
		mcp.WithReadOnlyHintAnnotation(true),
		mcp.WithDestructiveHintAnnotation(false),
	)
}

func LumenIntelligentGatewayGetTotal() mcp.Tool {
	return mcp.NewTool("lumen_intelligent_gateway_get_total",
		mcp.WithDescription("Get the number of Lumen Intelligent Gateways."+lumenFlagNote),
		mcp.WithReadOnlyHintAnnotation(true),
		mcp.WithDestructiveHintAnnotation(false),
	)
}

func LumenIntelligentGatewayOnRampRegions() mcp.Tool {
	return mcp.NewTool("lumen_intelligent_gateway_on_ramp_regions",
		mcp.WithDescription("List the Lumen on-ramp regions of an AWS CXP: the values a Lumen Intelligent Gateway connector instance takes as onRampRegion. "+
			"The backend reads them from Lumen on each call; it answers 424 when Lumen fails or does not answer, and 400 for a CXP that is not on AWS."+lumenFlagNote),
		mcp.WithString("cxp",
			mcp.Required(),
			mcp.Description("CXP name, such as US-WEST."),
		),
		mcp.WithString("offset",
			mcp.Description("Pagination offset, 0 when left out"),
		),
		mcp.WithString("limit",
			mcp.Description("Pagination limit, at most 100; 100 when left out"),
		),
		mcp.WithReadOnlyHintAnnotation(true),
		mcp.WithDestructiveHintAnnotation(false),
	)
}

func LumenIntelligentGatewayBillingAccounts() mcp.Tool {
	return mcp.NewTool("lumen_intelligent_gateway_billing_accounts",
		mcp.WithDescription("List the tenant's Lumen billing accounts: the values a Lumen Intelligent Gateway takes as billingAccountNumber. "+
			"The backend reads them from Lumen on each call."+lumenFlagNote),
		mcp.WithString("search",
			mcp.Description("Case-insensitive part of the billing account number or name; all accounts when left out"),
		),
		mcp.WithString("offset",
			mcp.Description("Pagination offset, 0 when left out"),
		),
		mcp.WithString("limit",
			mcp.Description("Pagination limit, 100 when left out"),
		),
		mcp.WithReadOnlyHintAnnotation(true),
		mcp.WithDestructiveHintAnnotation(false),
	)
}

func LumenIntelligentGatewayLoopbackSubnets() mcp.Tool {
	return mcp.NewTool("lumen_intelligent_gateway_loopback_subnets",
		mcp.WithDescription("List the free /26 loopback subnets a new Lumen Intelligent Gateway connector can take as loopbackPrefix."+lumenFlagNote),
		mcp.WithReadOnlyHintAnnotation(true),
		mcp.WithDestructiveHintAnnotation(false),
	)
}

func ConnectorLumenIntelligentGatewayGetAll() mcp.Tool {
	return mcp.NewTool("connector_lumen_intelligent_gateway_get_all",
		mcp.WithDescription("Get all Lumen Intelligent Gateway connectors."+lumenFlagNote),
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

func ConnectorLumenIntelligentGatewayGetById() mcp.Tool {
	return mcp.NewTool("connector_lumen_intelligent_gateway_get_by_id",
		mcp.WithDescription("Get one Lumen Intelligent Gateway connector by its ID."+lumenFlagNote),
		mcp.WithString("connectorId",
			mcp.Required(),
			mcp.Description("Connector ID."),
		),
		mcp.WithReadOnlyHintAnnotation(true),
		mcp.WithDestructiveHintAnnotation(false),
	)
}

func ConnectorLumenIntelligentGatewayGetByName() mcp.Tool {
	return mcp.NewTool("connector_lumen_intelligent_gateway_get_by_name",
		mcp.WithDescription("Get one Lumen Intelligent Gateway connector by its name."+lumenFlagNote),
		mcp.WithString("connectorName",
			mcp.Required(),
			mcp.Description("Connector Name."),
		),
		mcp.WithReadOnlyHintAnnotation(true),
		mcp.WithDestructiveHintAnnotation(false),
	)
}

func ConnectorLumenIntelligentGatewayGetTotal() mcp.Tool {
	return mcp.NewTool("connector_lumen_intelligent_gateway_get_total",
		mcp.WithDescription("Get the number of Lumen Intelligent Gateway connectors."+lumenFlagNote),
		mcp.WithReadOnlyHintAnnotation(true),
		mcp.WithDestructiveHintAnnotation(false),
	)
}
