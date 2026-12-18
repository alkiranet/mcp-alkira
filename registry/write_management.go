package registry

import (
	"context"

	ak "github.com/alkiranet/client-go/tenant"
	"github.com/alkiranet/mcp-alkira/handlers"
	"github.com/alkiranet/mcp-alkira/tools"
	"github.com/alkiranet/mcp-alkira/writes"
	"github.com/mark3labs/mcp-go/server"
)

// managementRead is one management family's read tools.
type managementRead struct {
	name, noun, plural, note, idForm string
	read                             handlers.ManagementRead
}

func getRaw[T any](get func(*ak.AlkiraClient, context.Context, string) (*T, []byte, error)) func(context.Context, *ak.AlkiraClient, string) ([]byte, error) {
	return func(ctx context.Context, c *ak.AlkiraClient, id string) ([]byte, error) {
		_, raw, err := get(c, ctx, id)
		return raw, err
	}
}

const (
	uuidForm    = "a UUID"
	numericForm = "a string of digits"
)

var managementReads = []managementRead{
	{"user_group", "user group", "user groups of the tenant", " Members are not listed; refCount counts the remote access templates that use a group.", uuidForm,
		handlers.ManagementRead{Path: "/user-groups", ByName: true, Get: getRaw((*ak.AlkiraClient).GetUserGroup)}},
	{"zta_constraint", "zero trust access constraint", "zero trust access constraints of the tenant", " A zero trust access profile names constraints.", uuidForm,
		handlers.ManagementRead{Path: "/zero-trust-access-constraints", Paged: true, ByName: true, NamePattern: true, Get: getRaw((*ak.AlkiraClient).GetZtaConstraint)}},
	{"ip_reservation", "IP reservation", "IP reservations of the tenant network", " The whole list is returned whatever offset and limit say.", uuidForm,
		handlers.ManagementRead{Path: "%s/ip-reservations", Paged: true, Get: getRaw((*ak.AlkiraClient).GetIPReservation)}},
	{"group_direct_inter_connector", "direct inter-connector communication group", "direct inter-connector communication groups of the tenant network", "", numericForm,
		handlers.ManagementRead{Path: "%s/inter-connector-communication-groups", Paged: true, ByName: true, Get: getRaw((*ak.AlkiraClient).GetInterConnectorGroup)}},
	{"flow_collector", "flow collector", "flow collectors of the tenant network", " Rows marked for deletion are listed too (docState MARKED_FOR_DELETION).", numericForm,
		handlers.ManagementRead{Path: "%s/flow-collectors", Paged: true, ByName: true, Get: getRaw((*ak.AlkiraClient).GetFlowCollector)}},
	{"health_probe", "health probe", "health probes of the tenant network", " HTTP headers and the password in parameters.uri are masked.", uuidForm,
		handlers.ManagementRead{Path: "%s/probes", Paged: true, Get: getRaw((*ak.AlkiraClient).GetHealthProbe), Mask: []string{"headers"}, MaskURL: []string{"uri"}}},
	{"policy_inter_cxp_route", "inter-CXP route policy", "inter-CXP route policies of the tenant network", " Rows marked for deletion are listed too (docState MARKED_FOR_DELETION).", numericForm,
		handlers.ManagementRead{Path: "%s/intercxp-route-policies", Paged: true, ByName: true, Get: getRaw((*ak.AlkiraClient).GetInterCxpRoutePolicy)}},
	{"azure_vnm", "Azure virtual network manager", "Azure virtual network managers of the tenant network", " avnmState is the state stored at the last sync with Azure.", numericForm,
		handlers.ManagementRead{Path: "%s/azure-virtual-network-managers", Paged: true, ByName: true, Get: getRaw((*ak.AlkiraClient).GetAzureVnm)}},
}

func init() {
	writeFamilies = append(writeFamilies,
		family(writes.UserGroup),
		family(writes.ZtaConstraint),
		family(writes.IPReservation),
		family(writes.InterConnectorGroup),
		family(writes.FlowCollector),
		family(writes.HealthProbe),
		family(writes.InterCxpRoutePolicy),
		family(writes.AzureVnm),
	)
	readToolSets = append(readToolSets, func(srv *server.MCPServer, get handlers.ClientProvider, _ []handlers.WriteOption) error {
		for _, r := range managementReads {
			srv.AddTool(tools.ManagementGetAll(r.name, r.plural, r.note, r.read.Paged), perCall(get, handlers.ManagementGetAll(r.read)))
			srv.AddTool(tools.ManagementGetById(r.name, r.noun, r.idForm), perCall(get, handlers.ManagementGetById(r.read)))
			if r.read.ByName {
				srv.AddTool(tools.ManagementGetByName(r.name, r.noun), perCall(get, handlers.ManagementGetByName(r.read)))
			}
		}
		return nil
	})
}
