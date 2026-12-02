package handlers

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"

	ak "github.com/alkiranet/client-go/tenant"
	"github.com/mark3labs/mcp-go/mcp"
)

func PeeringGatewayAwsTgwGetAll(client *ak.AlkiraClient) func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		offset, limit, err := pagingArgs(request, "0", "50")
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		data, err := ak.NewPeeringGatewayAwsTgw(client).GetAll(offset, limit)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		return mcp.NewToolResultText(data), nil
	}
}

func PeeringGatewayAwsTgwGetById(client *ak.AlkiraClient) func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		id, err := request.RequireString("peeringGatewayId")
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		data, err := ak.NewPeeringGatewayAwsTgw(client).GetById(id)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		return mcp.NewToolResultText(data), nil
	}
}

// PeeringGatewayAwsTgwAttachmentGetAll lists attachments; TPS takes filters
// but no paging on this collection and answers a plain list.
func PeeringGatewayAwsTgwAttachmentGetAll(client *ak.AlkiraClient) func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		q := url.Values{}
		gwID, name := request.GetString("peeringGatewayId", ""), request.GetString("name", "")
		if gwID != "" {
			q.Set("peeringGatewayId", gwID)
		}
		if name != "" {
			q.Set("name", name)
		}
		api := ak.NewPeeringGatewayAwsTgwAttachment(client)
		api.Pagination = ak.PaginationOff
		if len(q) > 0 {
			api.Uri += "?" + q.Encode()
		}
		data, err := api.GetAll("", "")
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		// With a name, TPS looks the attachments up by name and ignores
		// peeringGatewayId (TransitGatewayAttachmentController.java:57-60).
		if name != "" && gwID != "" {
			if data, err = attachmentsOfGateway(data, gwID); err != nil {
				return mcp.NewToolResultError(err.Error()), nil
			}
		}
		return mcp.NewToolResultText(data), nil
	}
}

// attachmentsOfGateway keeps the attachments of list whose awsTgwId is gwID.
func attachmentsOfGateway(list, gwID string) (string, error) {
	dec := json.NewDecoder(strings.NewReader(list))
	dec.UseNumber()
	var rows []map[string]any
	if err := dec.Decode(&rows); err != nil {
		return "", fmt.Errorf("peering attachments: %w", err)
	}
	kept := []map[string]any{}
	for _, r := range rows {
		if fmt.Sprint(r["awsTgwId"]) == gwID {
			kept = append(kept, r)
		}
	}
	b, err := json.Marshal(kept)
	return string(b), err
}

func PeeringGatewayAwsTgwAttachmentGetById(client *ak.AlkiraClient) func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		id, err := request.RequireString("attachmentId")
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		data, err := ak.NewPeeringGatewayAwsTgwAttachment(client).GetById(id)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		return mcp.NewToolResultText(data), nil
	}
}
