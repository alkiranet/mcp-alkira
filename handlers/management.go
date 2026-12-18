package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strconv"

	ak "github.com/alkiranet/client-go/tenant"
	"github.com/mark3labs/mcp-go/mcp"
)

// ManagementRead describes the read tools of one management family.
type ManagementRead struct {
	// Path is the collection below the API root, with %s for the tenant
	// network id when the collection is network level.
	Path string
	// Paged: the collection takes paginated, offset and limit.
	Paged bool
	// ByName: the collection filters by name.
	ByName bool
	// NamePattern: the name filter is an SQL LIKE pattern, so get_by_name
	// matches the exact name in the whole paged list instead.
	NamePattern bool
	// Get reads one object by id with the family check of its write core.
	Get func(ctx context.Context, client *ak.AlkiraClient, id string) ([]byte, error)
	// Mask lists the JSON keys every output masks.
	Mask []string
	// MaskURL lists the JSON keys of URLs whose userinfo password every
	// output masks.
	MaskURL []string
}

func (r ManagementRead) uri(client *ak.AlkiraClient) string {
	if len(r.Path) > 2 && r.Path[:2] == "%s" {
		return client.URI + "/tenantnetworks/" + client.TenantNetworkId + r.Path[2:]
	}
	return client.URI + r.Path
}

// ManagementGetAll returns the {family}_get_all handler.
func ManagementGetAll(r ManagementRead) func(*ak.AlkiraClient) ToolHandler {
	return func(client *ak.AlkiraClient) ToolHandler {
		return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			offset, limit := "", ""
			if r.Paged {
				var err error
				if offset, limit, err = pagingArgs(request, "0", "50"); err != nil {
					return mcp.NewToolResultError(err.Error()), nil
				}
			}
			api := &ak.AlkiraApi[struct{}]{Client: client, Uri: r.uri(client), Pagination: r.Paged}
			data, err := api.GetAll(offset, limit)
			if err != nil {
				return mcp.NewToolResultError(err.Error()), nil
			}
			return mcp.NewToolResultText(maskRead(data, r.Mask, r.MaskURL)), nil
		}
	}
}

// ManagementGetById returns the {family}_get_by_id handler.
func ManagementGetById(r ManagementRead) func(*ak.AlkiraClient) ToolHandler {
	return func(client *ak.AlkiraClient) ToolHandler {
		return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			id, err := request.RequireString("id")
			if err != nil {
				return mcp.NewToolResultError(err.Error()), nil
			}
			if id == "" {
				return mcp.NewToolResultError("id is required"), nil
			}
			raw, err := r.Get(ctx, client, id)
			if errors.Is(err, ak.ErrNotFound) {
				return mcp.NewToolResultError("not found: no object with id " + id), nil
			}
			if err != nil {
				return mcp.NewToolResultError(err.Error()), nil
			}
			return mcp.NewToolResultText(maskRead(string(raw), r.Mask, r.MaskURL)), nil
		}
	}
}

// ManagementGetByName returns the {family}_get_by_name handler; the API answers
// a list with the objects of that name.
func ManagementGetByName(r ManagementRead) func(*ak.AlkiraClient) ToolHandler {
	return func(client *ak.AlkiraClient) ToolHandler {
		return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			name, err := request.RequireString("name")
			if err != nil {
				return mcp.NewToolResultError(err.Error()), nil
			}
			api := &ak.AlkiraApi[struct{}]{Client: client, Uri: r.uri(client), Pagination: r.NamePattern}
			get := api.GetByName
			if r.NamePattern {
				get = func(name string) (string, error) { return pagedByName(api, name) }
			}
			data, err := get(name)
			if err != nil {
				return mcp.NewToolResultError(err.Error()), nil
			}
			return mcp.NewToolResultText(maskRead(data, r.Mask, r.MaskURL)), nil
		}
	}
}

// pagedByName returns the rows named name of a paged collection, as a JSON
// list.
func pagedByName(api reader, name string) (string, error) {
	rows := []json.RawMessage{}
	for offset := 0; ; {
		data, err := api.GetAll(strconv.Itoa(offset), "100")
		if err != nil {
			return "", err
		}
		if data == payloadTooLarge {
			return "", errors.New("the list is too large to search by name; find the id with get_all and a smaller limit")
		}
		var page struct {
			Data       []json.RawMessage
			Pagination struct{ Hits int }
		}
		if err := json.Unmarshal([]byte(data), &page); err != nil {
			return "", err
		}
		rows = append(rows, page.Data...)
		offset += len(page.Data)
		if len(page.Data) == 0 || offset >= page.Pagination.Hits {
			return exactName(rows, name)
		}
	}
}

// exactName returns the rows named name, as a JSON list.
func exactName(rows []json.RawMessage, name string) (string, error) {
	out, err := json.Marshal(slices.DeleteFunc(rows, func(row json.RawMessage) bool {
		var o struct{ Name string }
		return json.Unmarshal(row, &o) != nil || o.Name != name
	}))
	return string(out), err
}
