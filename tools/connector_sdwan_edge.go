package tools

import (
	"github.com/mark3labs/mcp-go/mcp"
)

// connectorReadTools returns the get_all, get_by_id, get_by_name and
// get_total tools of the connector family stem, described with plural and
// singular nouns.
func connectorReadTools(stem, plural, singular string) []mcp.Tool {
	return []mcp.Tool{
		mcp.NewTool(stem+"_get_all",
			mcp.WithDescription("Get all "+plural),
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
		),
		mcp.NewTool(stem+"_get_by_id",
			mcp.WithDescription("Get details of one "+singular+" by its ID."),
			mcp.WithString("connectorId",
				mcp.Required(),
				mcp.Description("Connector ID."),
			),
			mcp.WithReadOnlyHintAnnotation(true),
			mcp.WithDestructiveHintAnnotation(false),
		),
		mcp.NewTool(stem+"_get_by_name",
			mcp.WithDescription("Get details of one "+singular+" by its name."),
			mcp.WithString("connectorName",
				mcp.Required(),
				mcp.Description("Connector Name."),
			),
			mcp.WithReadOnlyHintAnnotation(true),
			mcp.WithDestructiveHintAnnotation(false),
		),
		mcp.NewTool(stem+"_get_total",
			mcp.WithDescription("Get total numbers of "+plural+"."),
			mcp.WithReadOnlyHintAnnotation(true),
			mcp.WithDestructiveHintAnnotation(false),
		),
	}
}

// ConnectorJuniperSdwanReads returns the Juniper SD-WAN connector read tools.
func ConnectorJuniperSdwanReads() []mcp.Tool {
	return connectorReadTools("connector_juniper_sdwan", "Juniper SD-WAN (SSR) connectors", "Juniper SD-WAN (SSR) connector")
}

// ConnectorMerakiSdwanReads returns the Cisco Meraki SD-WAN connector read tools.
func ConnectorMerakiSdwanReads() []mcp.Tool {
	return connectorReadTools("connector_meraki_sdwan", "Cisco Meraki SD-WAN connectors", "Cisco Meraki SD-WAN connector")
}

// ConnectorPrismaSdwanReads returns the Prisma SD-WAN connector read tools.
func ConnectorPrismaSdwanReads() []mcp.Tool {
	return connectorReadTools("connector_prisma_sdwan", "Prisma SD-WAN connectors", "Prisma SD-WAN connector")
}

// ConnectorAkamaiProlexicReads returns the Akamai Prolexic connector read tools.
func ConnectorAkamaiProlexicReads() []mcp.Tool {
	return connectorReadTools("connector_akamai_prolexic", "Akamai Prolexic connectors", "Akamai Prolexic connector")
}
