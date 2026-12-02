package tools

import (
	"github.com/mark3labs/mcp-go/mcp"
)

func ServiceZscalerGetAll() mcp.Tool {
	return mcp.NewTool("service_zscaler_get_all",
		mcp.WithDescription("Get all Zscaler security services. Pre-shared keys are masked."),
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

func ServiceZscalerGetById() mcp.Tool {
	return mcp.NewTool("service_zscaler_get_by_id",
		mcp.WithDescription("Get details of one Zscaler security service " +
			"by its ID. Pre-shared keys are masked."),
		mcp.WithString("serviceId",
			mcp.Required(),
			mcp.Description("Service ID."),
		),
		mcp.WithReadOnlyHintAnnotation(true),
		mcp.WithDestructiveHintAnnotation(false),
	)
}

func ServiceZscalerGetByName() mcp.Tool {
	return mcp.NewTool("service_zscaler_get_by_name",
		mcp.WithDescription("Get details of one Zscaler security service " +
			"by its name. Pre-shared keys are masked."),
		mcp.WithString("serviceName",
			mcp.Required(),
			mcp.Description("Service Name."),
		),
		mcp.WithReadOnlyHintAnnotation(true),
		mcp.WithDestructiveHintAnnotation(false),
	)
}

func ServiceZscalerGetTotal() mcp.Tool {
	return mcp.NewTool("service_zscaler_get_total",
		mcp.WithDescription("Get total number of Zscaler security services"),
		mcp.WithReadOnlyHintAnnotation(true),
		mcp.WithDestructiveHintAnnotation(false),
	)
}
