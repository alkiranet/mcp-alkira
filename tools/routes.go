package tools

import (
	"github.com/mark3labs/mcp-go/mcp"
)

func GetRoutes() mcp.Tool {
	return mcp.NewTool("route_get",
		mcp.WithDescription("Retrieve detailed route information from the routes cache. Examples: Get received routes for segment 'Seg1', Find routes for connector ID 60, Search routes containing 'customer'. Returns route objects with connector details, BGP attributes, segment assignments, and inter-CXP relationships. Requires pagination for large datasets (use limit=100). For advertised routes, specify segmentName or cxp. Common combinations: type+segmentName, type+connectorId+segmentName, type+cxp."),
		mcp.WithNumber("offset", mcp.Description("Starting offset for route retrieval (pagination required for large datasets). Minimum 0, the default")),
		mcp.WithNumber("limit", mcp.Description("Number of routes to return per page. Minimum 0, maximum 1000, default 100; 0 and values above 1000 use 100")),

		mcp.WithString("type", mcp.Required(), mcp.Description("Routes type cache to pull: 'received' (routes learned by Alkira) or 'advertised' (routes Alkira advertises to connectors)")),
		mcp.WithString("segmentName", mcp.Description("Filter by network segment - isolated routing domains that provide security boundaries and traffic control (e.g., 'Corporate', 'DMZ')")),
		mcp.WithString("segmentNames", mcp.Description("Comma-separated list of segment names to match against (e.g., 'seg1,seg2')")),
		mcp.WithString("cxp", mcp.Description("Filter by CXP (Cloud Exchange Point) - Alkira's PoPs in different cloud regions where connectors terminate (e.g., 'US-WEST', 'EU-CENTRAL')")),
		mcp.WithString("connectorId", mcp.Description("Filter by connector ID - connectors link customer networks (AWS VPCs, Azure VNets, on-premises) to Alkira (e.g., 60)")),
		mcp.WithString("search", mcp.Description("Search across all fields, returns routes matching the term (e.g., 'Ipsec', 'customer')")),
		mcp.WithString("prefixType", mcp.Description("Filter by route scope: 'LOCAL' (segment-only), 'SHARED' (cross-segment via segment resource shares)")),
		mcp.WithString("segmentId", mcp.Description("Filter by segment ID (numeric identifier like 12)")),
		mcp.WithString("overlapType", mcp.Description("Filter to overlapping routes (conflicting prefixes): 'ALL_OVERLAP' for every overlap type, or one overlap type: 'OVERLAP' (overlaps a cloud connector), 'STATIC_OVERLAP', 'OVERLAP_INVALIDATED', 'REMOTE_CXP_OVERLAP_INVALIDATED', 'SEGSHARE_OVERLAP', 'SEGIPBLOCK_OVERLAP', 'TRANSLATED_OVERLAP', 'NAT_PRE_TRANSLATED_OVERLAP', 'IFA_SNAT_OVERLAP', 'GLOBALCIDR_OVERLAP'")),
		mcp.WithString("sourceCXP", mcp.Description("Filter by source CXP for inter-CXP routes - routes redistributed between different Alkira regions")),
		mcp.WithString("entityInstance", mcp.Description("Exact match for entity instance name (e.g., 'Site1', 'Joshua-VPC-1')")),
		mcp.WithString("entityType", mcp.Description("Filter by entity type: 'IP-SEC', 'VPC', etc.")),
		mcp.WithString("group", mcp.Description("Filter by group routes belong to (e.g., 'routes-group1')")),
		mcp.WithString("segmentResourceShare", mcp.Description("Filter by segment resource share - allows selective route sharing between network segments (e.g., 'corp-dmz-share')")),
		mcp.WithString("routeRecvType", mcp.Description("Filter by route state: 'HIGH_CHURN' (suppressed/flapping routes) or 'OVERLAP' (every overlapping route, same as overlapType 'ALL_OVERLAP'). Other values are refused")),
		mcp.WithString("prefix", mcp.Description("Exact match prefix filter, as a plain CIDR (e.g., '10.1.1.0/24')")),
		mcp.WithString("lpmPrefix", mcp.Description("Longest Prefix Match search for IP address. If connectorId provided, searches on that connector; otherwise searches across segments (e.g., '0.0.0.0', '10.1.0.0')")),
		// Enhanced filtering options
		mcp.WithString("outputFormat", mcp.Description("Output format: json, table, csv, summary (default: json)")),
		mcp.WithString("prefixRange", mcp.Description("Filter by IP prefix range (e.g., '10.0.0.0/8', '192.168.0.0/16')")),
		mcp.WithString("connectorTypes", mcp.Description("Comma-separated list of connector types (e.g., 'AWS_VPC,AZURE_VNET,IP_SEC')")),
		mcp.WithBoolean("includeSharedRoutes", mcp.Description("Include segment resource shared routes (default: true)")),
		mcp.WithBoolean("includeTranslatedRoutes", mcp.Description("Include NAT translated routes (default: true)")),
		mcp.WithString("routeStatus", mcp.Description("Filter by route status: 'suppressed' (same as routeRecvType 'HIGH_CHURN') or 'overlap' (same as overlapType 'ALL_OVERLAP'). Other values are refused")),
		mcp.WithReadOnlyHintAnnotation(true),
		mcp.WithDestructiveHintAnnotation(false),
	)
}

func GetRouteCount() mcp.Tool {
	return mcp.NewTool("route_get_count",
		mcp.WithDescription("Get the number of received routes matching specified criteria. More efficient than route_get_all for count-only queries. Useful for: checking route table sizes before pagination, monitoring route growth, validating filter effectiveness before full data retrieval. Counts received routes only; for advertised routes use route_get_all with type 'advertised'."),
		mcp.WithString("type", mcp.Description("Routes to count: only 'received' (the default) can be counted")),
		mcp.WithString("routeRecvType", mcp.Description("Which received routes to count: 'received' (all received routes, the default), 'ALL_OVERLAP' (routes with conflicting prefixes), 'HIGH_CHURN' (suppressed/flapping routes)")),
		mcp.WithString("segmentName", mcp.Description("Filter by network segment - isolated routing domains that provide security boundaries and traffic control (e.g., 'Corporate', 'DMZ')")),
		mcp.WithString("segmentNames", mcp.Description("Comma-separated list of segment names to match against (e.g., 'seg1,seg2')")),
		mcp.WithString("cxp", mcp.Description("Filter by CXP (Cloud Exchange Point) - Alkira's PoPs in different cloud regions where connectors terminate (e.g., 'US-WEST', 'EU-CENTRAL')")),
		mcp.WithString("connectorId", mcp.Description("Filter by connector ID - connectors link customer networks (AWS VPCs, Azure VNets, on-premises) to Alkira (e.g., 60). Applied only when cxp and segmentName are also set, or when one of search, prefix, lpmPrefix, prefixType, overlapType, sourceCXP, entityInstance, entityType, group or segmentResourceShare is set; otherwise the count is not filtered by connector")),
		mcp.WithString("segmentId", mcp.Description("Segment ID (numeric identifier like 12). Validated but not applied: the count is not filtered by it; use segmentName to filter by segment")),
		mcp.WithString("overlapType", mcp.Description("Filter to overlapping routes (conflicting prefixes): 'ALL_OVERLAP' for every overlap type, or one overlap type: 'OVERLAP' (overlaps a cloud connector), 'STATIC_OVERLAP', 'OVERLAP_INVALIDATED', 'REMOTE_CXP_OVERLAP_INVALIDATED', 'SEGSHARE_OVERLAP', 'SEGIPBLOCK_OVERLAP', 'TRANSLATED_OVERLAP', 'NAT_PRE_TRANSLATED_OVERLAP', 'IFA_SNAT_OVERLAP', 'GLOBALCIDR_OVERLAP'")),
		mcp.WithString("sourceCXP", mcp.Description("Filter by source CXP for inter-CXP routes - routes redistributed between different Alkira regions")),
		mcp.WithString("entityInstance", mcp.Description("Exact match for entity instance name (e.g., 'Site1', 'Joshua-VPC-1')")),
		mcp.WithString("entityType", mcp.Description("Filter by entity type: 'IP-SEC', 'VPC', etc.")),
		mcp.WithString("group", mcp.Description("Filter by group routes belong to (e.g., 'routes-group1')")),
		mcp.WithString("segmentResourceShare", mcp.Description("Filter by segment resource share - allows selective route sharing between network segments (e.g., 'corp-dmz-share')")),
		mcp.WithString("search", mcp.Description("Search across all fields, returns routes matching the term (e.g., 'Ipsec', 'customer')")),
		mcp.WithString("prefix", mcp.Description("Exact match prefix filter, as a plain CIDR (e.g., '10.1.1.0/24')")),
		mcp.WithString("lpmPrefix", mcp.Description("Longest Prefix Match search for IP address (e.g., '0.0.0.0', '10.1.0.0')")),
		mcp.WithString("prefixType", mcp.Description("Filter by route scope: 'LOCAL' (segment-only), 'SHARED' (cross-segment via segment resource shares)")),
		mcp.WithReadOnlyHintAnnotation(true),
		mcp.WithDestructiveHintAnnotation(false),
	)
}

// GetRouteSummary provides aggregated route statistics
func GetRouteSummary() mcp.Tool {
	return mcp.NewTool("route_get_summary",
		mcp.WithDescription("Get aggregated route analytics grouped by connector type, segment, or CXP. Provides route distribution insights, connector utilization, and network topology understanding. Use includeDetails for per-connector breakdowns. Reads at most 10,000 routes; above that the answer is marked partial and totalRoutes gives the real total."),
		mcp.WithString("type", mcp.Required(), mcp.Description("Route type: 'received', 'advertised', or 'overlap' (required)")),
		mcp.WithString("groupBy", mcp.Description("Group routes by: connectorType, segment, cxp, connectorName, prefixRange (default: connectorType)")),
		mcp.WithBoolean("includeDetails", mcp.Description("Include detailed breakdown (default: false)")),
		mcp.WithBoolean("includePrefixAnalysis", mcp.Description("Include IP prefix range analysis (default: false)")),
		mcp.WithReadOnlyHintAnnotation(true),
		mcp.WithDestructiveHintAnnotation(false),
	)
}

// GetAllRoutes provides automatic pagination for large result sets
func GetAllRoutes() mcp.Tool {
	return mcp.NewTool("route_get_all",
		mcp.WithDescription("Get all routes with automatic pagination. One call reads at most 10,000 routes; above that the answer is marked partial and gives the real total."),
		mcp.WithString("type", mcp.Required(), mcp.Description("Route type: 'received', 'advertised', or 'overlap' (required)")),
		mcp.WithNumber("batchSize", mcp.Description("Routes per batch. Minimum 0, maximum 100, default 50; 0 uses 50 and values above 100 use 100. The batch size does not change which routes are returned")),
		mcp.WithString("outputFormat", mcp.Description("Output format: json, summary, count (default: json)")),
		// Filtering options
		mcp.WithString("segmentName", mcp.Description("Filter by segment name")),
		mcp.WithString("connectorType", mcp.Description("Filter by connector type (SAAS, REMOTE_ACCESS, AWS_VPC, etc.)")),
		mcp.WithString("cxp", mcp.Description("Filter by Cloud Exchange Point")),
		mcp.WithReadOnlyHintAnnotation(true),
		mcp.WithDestructiveHintAnnotation(false),
	)
}

// Note: GetRoutesByConnectorType functionality merged into getRoutes with connectorTypes parameter
