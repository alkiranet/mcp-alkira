package tools

import (
	"github.com/mark3labs/mcp-go/mcp"
)

func ConnectorIPSecGetAll() mcp.Tool {
	return mcp.NewTool("connector_ipsec_get_all",
		mcp.WithDescription("Get all IPSec connectors. By default, 50 " +
			"connectors will be returned once. limit will indicate the number " +
			"of resouces that will returned once. Offset could be used to get " +
			"the next batch of the resource. Hits will tell the total number of" +
			"the resources."),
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

func ConnectorIPSecGetById() mcp.Tool {
	return mcp.NewTool("connector_ipsec_get_by_id",
		mcp.WithDescription("Get details of one IPSec connector by its ID. Pre-shared keys and the BGP key are masked."),
		mcp.WithString("connectorId",
			mcp.Required(),
			mcp.Description("Connector ID."),
		),
		mcp.WithReadOnlyHintAnnotation(true),
		mcp.WithDestructiveHintAnnotation(false),
	)
}

func ConnectorIPSecGetByName() mcp.Tool {
	return mcp.NewTool("connector_ipsec_get_by_name",
		mcp.WithDescription("Get details of one IPSec connector by its name. Pre-shared keys and the BGP key are masked."),
		mcp.WithString("connectorName",
			mcp.Required(),
			mcp.Description("Connector Name."),
		),
		mcp.WithReadOnlyHintAnnotation(true),
		mcp.WithDestructiveHintAnnotation(false),
	)
}

func ConnectorIPSecGetTotal() mcp.Tool {
	return mcp.NewTool("connector_ipsec_get_total",
		mcp.WithDescription("Get total numbers of IPSec connectors."),
		mcp.WithReadOnlyHintAnnotation(true),
		mcp.WithDestructiveHintAnnotation(false),
	)
}

func ConnectorIPSecAdvGetAll() mcp.Tool {
	return mcp.NewTool("connector_ipsec_adv_get_all",
		mcp.WithDescription("Get all Advanced IPSec connectors. Pre-shared keys and the BGP key are masked."),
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

func ConnectorIPSecAdvGetById() mcp.Tool {
	return mcp.NewTool("connector_ipsec_adv_get_by_id",
		mcp.WithDescription("Get details of one Advanced IPSec connector by its ID. Pre-shared keys and the BGP key are masked."),
		mcp.WithString("connectorId",
			mcp.Required(),
			mcp.Description("Connector ID."),
		),
		mcp.WithReadOnlyHintAnnotation(true),
		mcp.WithDestructiveHintAnnotation(false),
	)
}

func ConnectorIPSecAdvGetByName() mcp.Tool {
	return mcp.NewTool("connector_ipsec_adv_get_by_name",
		mcp.WithDescription("Get details of one Advanced IPSec connector by its name. Pre-shared keys and the BGP key are masked."),
		mcp.WithString("connectorName",
			mcp.Required(),
			mcp.Description("Connector Name."),
		),
		mcp.WithReadOnlyHintAnnotation(true),
		mcp.WithDestructiveHintAnnotation(false),
	)
}

func ConnectorIPSecAdvGetTotal() mcp.Tool {
	return mcp.NewTool("connector_ipsec_adv_get_total",
		mcp.WithDescription("Get total numbers of Advanced IPSec connectors."),
		mcp.WithReadOnlyHintAnnotation(true),
		mcp.WithDestructiveHintAnnotation(false),
	)
}

func ConnectorIPSecTunnelProfileGetAll() mcp.Tool {
	return mcp.NewTool("connector_ipsec_tunnel_profile_get_all",
		mcp.WithDescription("Get all IPSec Tunnel Profiles"),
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

func ConnectorIPSecTunnelProfileGetById() mcp.Tool {
	return mcp.NewTool("connector_ipsec_tunnel_profile_get_by_id",
		mcp.WithDescription("Get details of one IPSec Tunnel Profile by its ID."),
		mcp.WithString("profileId",
			mcp.Required(),
			mcp.Description("IPSec Tunnel Profile ID."),
		),
		mcp.WithReadOnlyHintAnnotation(true),
		mcp.WithDestructiveHintAnnotation(false),
	)
}

func ConnectorIPSecTunnelProfileGetByName() mcp.Tool {
	return mcp.NewTool("connector_ipsec_tunnel_profile_get_by_name",
		mcp.WithDescription("Get every IPSec Tunnel Profile with the given name, as a JSON array."),
		mcp.WithString("profileName",
			mcp.Required(),
			mcp.Description("IPSec Tunnel Profile name."),
		),
		mcp.WithReadOnlyHintAnnotation(true),
		mcp.WithDestructiveHintAnnotation(false),
	)
}
