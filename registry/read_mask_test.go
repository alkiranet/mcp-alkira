package registry

import (
	"context"
	"strings"
	"testing"

	ak "github.com/alkiranet/client-go/tenant"
	"github.com/alkiranet/mcp-alkira/handlers"
	"github.com/mark3labs/mcp-go/mcp"
)

// readHandler is the shape of a read tool handler.
type readHandler func(*ak.AlkiraClient) func(context.Context, mcp.CallToolRequest) (*mcp.CallToolResult, error)

// checkReadMasked calls each read handler against p, which holds stored,
// and fails when a stored key value reaches the output or the masked
// marker does not. args are the tool arguments of each call.
func checkReadMasked(t *testing.T, p *writePortal, keys []string, calls map[string]struct {
	h    readHandler
	args map[string]any
}) {
	t.Helper()
	for name, c := range calls {
		req := mcp.CallToolRequest{}
		req.Params.Name = name
		req.Params.Arguments = c.args
		res, err := c.h(p.client())(context.Background(), req)
		if err != nil || res.IsError {
			t.Fatalf("%s: %v %+v", name, err, res)
		}
		text := res.Content[0].(mcp.TextContent).Text
		for _, k := range keys {
			if strings.Contains(text, k) {
				t.Errorf("%s shows key %q: %s", name, k, text)
			}
		}
		if !strings.Contains(text, `"`+handlers.Masked+`"`) {
			t.Errorf("%s: no masked value: %s", name, text)
		}
	}
}

// The IPsec read tools mask the site pre-shared keys (D20) and the BGP key.
func TestReadMasked_IPsec(t *testing.T) {
	p := newWritePortal(t, "ipsecconnectors")
	o := ipsecStored()
	o["routingOptions"].(map[string]any)["dynamicRouting"] = map[string]any{"customerGwAsn": "65001", "bgpAuthKeyAlkira": "stored-bgp", "availability": "IPSEC_INTERFACE_PING"}
	p.put(7, o)
	checkReadMasked(t, p, []string{"stored-k1", "stored-k2", "stored-bgp"}, map[string]struct {
		h    readHandler
		args map[string]any
	}{
		"connector_ipsec_get_by_id":   {handlers.ConnectorIPSecGetById, map[string]any{"connectorId": "7"}},
		"connector_ipsec_get_by_name": {handlers.ConnectorIPSecGetByName, map[string]any{"connectorName": "ipsec7"}},
	})
}
