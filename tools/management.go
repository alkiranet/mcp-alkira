package tools

import (
	"fmt"

	"github.com/mark3labs/mcp-go/mcp"
)

// ManagementGetAll is {name}_get_all for a management family. paged adds
// the offset and limit arguments.
func ManagementGetAll(name, plural, note string, paged bool) mcp.Tool {
	opts := []mcp.ToolOption{
		mcp.WithDescription(fmt.Sprintf("Get all %s.%s", plural, note)),
	}
	if paged {
		opts = append(opts,
			mcp.WithString("offset", mcp.Description("Pagination offset"), mcp.DefaultString("0")),
			mcp.WithString("limit", mcp.Description("Pagination limit, at most 100"), mcp.DefaultString("50")),
		)
	}
	opts = append(opts, mcp.WithReadOnlyHintAnnotation(true), mcp.WithDestructiveHintAnnotation(false))
	return mcp.NewTool(name+"_get_all", opts...)
}

// ManagementGetById is {name}_get_by_id for a management family.
func ManagementGetById(name, noun, idForm string) mcp.Tool {
	return mcp.NewTool(name+"_get_by_id",
		mcp.WithDescription(fmt.Sprintf("Get details of one %s by its ID (%s).", noun, idForm)),
		mcp.WithString("id", mcp.Required(), mcp.Description(fmt.Sprintf("Id of the %s (%s).", noun, idForm))),
		mcp.WithReadOnlyHintAnnotation(true),
		mcp.WithDestructiveHintAnnotation(false),
	)
}

// ManagementGetByName is {name}_get_by_name for a management family.
func ManagementGetByName(name, noun string) mcp.Tool {
	return mcp.NewTool(name+"_get_by_name",
		mcp.WithDescription(fmt.Sprintf("Get details of one %s by its name; a name that does not exist answers an empty list.", noun)),
		mcp.WithString("name", mcp.Required(), mcp.Description(fmt.Sprintf("Name of the %s.", noun))),
		mcp.WithReadOnlyHintAnnotation(true),
		mcp.WithDestructiveHintAnnotation(false),
	)
}
