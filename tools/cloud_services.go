package tools

import (
	"github.com/mark3labs/mcp-go/mcp"
)

// cloudGetAll returns a paged get_all read tool.
func cloudGetAll(name, desc string) mcp.Tool {
	return mcp.NewTool(name,
		mcp.WithDescription(desc),
		mcp.WithString("offset", mcp.Description("Pagination offset"), mcp.DefaultString("0")),
		mcp.WithString("limit", mcp.Description("Pagination limit"), mcp.DefaultString("50")),
		mcp.WithReadOnlyHintAnnotation(true),
		mcp.WithDestructiveHintAnnotation(false),
	)
}

// cloudGetByID returns a get_by_id or get_by_name read tool taking the id or
// name in arg.
func cloudGetByID(name, desc, arg, argDesc string) mcp.Tool {
	return mcp.NewTool(name,
		mcp.WithDescription(desc),
		mcp.WithString(arg, mcp.Required(), mcp.Description(argDesc)),
		mcp.WithReadOnlyHintAnnotation(true),
		mcp.WithDestructiveHintAnnotation(false),
	)
}

func ConnectorAzureVhubGetAll() mcp.Tool {
	return cloudGetAll("connector_azure_vhub_get_all", "Get all Azure vHub connectors of the tenant network, with their CXP, Virtual Hub, size, segment and routing.")
}

func ConnectorAzureVhubGetById() mcp.Tool {
	return cloudGetByID("connector_azure_vhub_get_by_id", "Get details of one Azure vHub connector by its ID.", "connectorId", "Connector ID.")
}

func ConnectorAzureVnetThirdPartyGetAll() mcp.Tool {
	return cloudGetAll("connector_azure_vnet_third_party_get_all", "Get all Azure VNet third-party connectors of the tenant network, with their CXP peering gateway attachment, VNet, segment and static routes.")
}

func ConnectorAzureVnetThirdPartyGetById() mcp.Tool {
	return cloudGetByID("connector_azure_vnet_third_party_get_by_id", "Get details of one Azure VNet third-party connector by its ID.", "connectorId", "Connector ID.")
}

func PeeringGatewayCxpGetAll() mcp.Tool {
	return cloudGetAll("peering_gateway_cxp_get_all", "Get all CXP peering gateways of the tenant network, with their CXP, cloud provider and region, segment and state.")
}

func PeeringGatewayCxpGetById() mcp.Tool {
	return cloudGetByID("peering_gateway_cxp_get_by_id", "Get details of one CXP peering gateway by its ID; a missing ID answers a not found error.", "peeringGatewayId", "Peering gateway ID.")
}

func PeeringGatewayCxpAttachmentGetAll() mcp.Tool {
	return mcp.NewTool("peering_gateway_cxp_attachment_get_all",
		mcp.WithDescription("Get all CXP peering gateway attachments (customer Azure VNets peered with a CXP peering gateway) of the tenant network; the backend returns the whole list in one response, without paging. An Azure VNet third-party connector uses one ACTIVE attachment by its id."),
		mcp.WithString("peeringGatewayId", mcp.Description("Only attachments of this CXP peering gateway ID.")),
		mcp.WithReadOnlyHintAnnotation(true),
		mcp.WithDestructiveHintAnnotation(false),
	)
}

func PeeringGatewayCxpAttachmentGetById() mcp.Tool {
	return cloudGetByID("peering_gateway_cxp_attachment_get_by_id", "Get details of one CXP peering gateway attachment by its ID; a missing ID answers a not found error.", "attachmentId", "Attachment ID.")
}

func ServiceBluecatGetAll() mcp.Tool {
	return cloudGetAll("service_bluecat_get_all", "Get all BlueCat services of the tenant network, with their CXP, segment, anycast settings and BDDS and Edge instances.")
}

func ServiceBluecatGetById() mcp.Tool {
	return cloudGetByID("service_bluecat_get_by_id", "Get details of one BlueCat service by its ID.", "serviceId", "Service ID.")
}

func ServiceF5VServerEndpointGetAll() mcp.Tool {
	return cloudGetAll("service_f5_vserver_endpoint_get_all", "Get all F5 vServer endpoints of the tenant network, with their F5 service, instances, type, segment, protocol and ports.")
}

func ServiceF5VServerEndpointGetById() mcp.Tool {
	return cloudGetByID("service_f5_vserver_endpoint_get_by_id", "Get details of one F5 vServer endpoint by its ID.", "endpointId", "Endpoint ID.")
}

func ConnectorAzureVhubGetByName() mcp.Tool {
	return cloudGetByID("connector_azure_vhub_get_by_name", "Get details of one Azure vHub connector by its name; a name that does not exist answers an empty list.", "connectorName", "Connector name.")
}

func ConnectorAzureVnetThirdPartyGetByName() mcp.Tool {
	return cloudGetByID("connector_azure_vnet_third_party_get_by_name", "Get details of one Azure VNet third-party connector by its name; a name that does not exist answers an empty list.", "connectorName", "Connector name.")
}

func PeeringGatewayCxpGetByName() mcp.Tool {
	return cloudGetByID("peering_gateway_cxp_get_by_name", "Get details of one CXP peering gateway by its name; a name that does not exist answers an empty list.", "peeringGatewayName", "Peering gateway name.")
}

func PeeringGatewayCxpAttachmentGetByName() mcp.Tool {
	return cloudGetByID("peering_gateway_cxp_attachment_get_by_name", "Get details of one CXP peering gateway attachment by its name; a name that does not exist answers an empty list.", "attachmentName", "Attachment name.")
}

func ServiceBluecatGetByName() mcp.Tool {
	return cloudGetByID("service_bluecat_get_by_name", "Get details of one BlueCat service by its name; a name that does not exist answers an empty list.", "serviceName", "Service name.")
}

func ServiceF5VServerEndpointGetByName() mcp.Tool {
	return cloudGetByID("service_f5_vserver_endpoint_get_by_name", "Get details of one F5 vServer endpoint by its name; a name that does not exist answers an empty list.", "endpointName", "Endpoint name.")
}
