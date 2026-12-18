package handlers

import (
	"context"
	"fmt"

	ak "github.com/alkiranet/client-go/tenant"
	"github.com/mark3labs/mcp-go/mcp"
)

// FlagGated refuses calls to a read tool of the family of d, before any
// other request, unless the tenant has the features the family's writes
// need. what names the family in the refusal. It reads the flags with
// EnabledFeatures, so reads keep working while MCP writes are disabled for
// the tenant.
func FlagGated(what string, d ak.Descriptor, build func(*ak.AlkiraClient) ToolHandler) func(*ak.AlkiraClient) ToolHandler {
	return func(client *ak.AlkiraClient) ToolHandler {
		next := build(client)
		return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			flags, err := client.EnabledFeatures(ctx)
			if err != nil {
				return refuse("flags_unavailable", fmt.Sprintf("Cannot check whether %s is enabled for this tenant; try again. Nothing was sent.", what)), nil
			}
			if needs := missingFeature(d, flags); needs != "" {
				return notEnabled(what, needs), nil
			}
			return next(ctx, request)
		}
	}
}
