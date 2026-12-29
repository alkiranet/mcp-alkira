package registry

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	ak "github.com/alkiranet/client-go/tenant"
	"github.com/hashicorp/go-retryablehttp"
)

func TestRegister_UnknownPeeringGatewayIsAnError(t *testing.T) {
	for tool, c := range map[string]struct{ arg, collection, noun string }{
		"peering_gateway_cxp_get_by_id":                {"peeringGatewayId", "cxp-peering-gateways", "peering gateway"},
		"peering_gateway_cxp_attachment_get_by_id":     {"attachmentId", "azure-vnet-third-party-connector-attachments", "peering gateway attachment"},
		"peering_gateway_aws_tgw_get_by_id":            {"peeringGatewayId", "aws-tgws", "peering gateway"},
		"peering_gateway_aws_tgw_attachment_get_by_id": {"attachmentId", "aws-tgw-peering-attachments", "peering gateway attachment"},
	} {
		t.Run(tool, func(t *testing.T) {
			path := "/api/tenantnetworks/7/" + c.collection + "/999"
			args := map[string]any{c.arg: "999"}

			client, seen := fakePortal(t, map[string]string{path: ""})
			res := callTool(t, newServer(providerFor(client)), tool, args)
			want := "not found: GET id 999 in " + c.collection + " answered an empty body"
			if !res.IsError || res.Content[0].Text != want {
				t.Errorf("empty body: isError=%v text=%q", res.IsError, res.Content[0].Text)
			}
			if got := seen.get(); len(got) != 1 || got[0] != path {
				t.Errorf("requests = %v", got)
			}

			body := `{"code":"AK000003","message":"Could not find ` + c.noun + ` with id = '999'"}`
			res = callTool(t, newServer(providerFor(errorPortal(t, http.StatusNotFound, body))), tool, args)
			if !res.IsError || !strings.Contains(res.Content[0].Text, ": 404 ") || !strings.Contains(res.Content[0].Text, "id = '999'") {
				t.Errorf("404: isError=%v text=%q", res.IsError, res.Content[0].Text)
			}
		})
	}
}

func TestRegister_AlertsReturnsBackendError(t *testing.T) {
	const body = `{"message":"Invalid priority. Supported values: CRITICAL, WARNING"}`
	client := errorPortal(t, http.StatusBadRequest, body)

	res := callTool(t, newServer(providerFor(client)), "notification_alerts", map[string]any{"priority": "HIGH"})
	if !res.IsError || !strings.Contains(res.Content[0].Text, ": 400 "+body) {
		t.Errorf("isError=%v text=%q", res.IsError, res.Content[0].Text)
	}
}

// errorPortal answers the tenant feature read with gatedReadFlags and every
// other request with status and body.
func errorPortal(t *testing.T, status int, body string) *ak.AlkiraClient {
	t.Helper()
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/tenantenabledfeatures" {
			_, _ = fmt.Fprint(w, gatedReadFlags)
			return
		}
		w.WriteHeader(status)
		_, _ = fmt.Fprint(w, body)
	}))
	t.Cleanup(ts.Close)
	httpClient := retryablehttp.NewClient()
	httpClient.RetryMax = 0
	httpClient.Logger = nil
	return &ak.AlkiraClient{Client: httpClient, URI: ts.URL + "/api", HostHeader: uniqueHost(), TenantNetworkId: "7", Authorization: "api-key test"}
}
