package writes

import (
	"context"
	"fmt"
	"strings"

	ak "github.com/alkiranet/client-go/tenant"
	"github.com/alkiranet/mcp-alkira/handlers"
)

// ServiceF5VServerEndpoint is the F5 vServer endpoint write family (TPS /f5-vserver-endpoints).
var ServiceF5VServerEndpoint = handlers.WriteFamily[ak.F5VServerEndpointConfig]{
	Name:       "service_f5_vserver_endpoint",
	Noun:       "F5 vServer endpoint",
	Descriptor: ak.F5VServerEndpointDescriptor(),
	CreateNote: "f5ServiceId names an F5 load balancer service (service_f5_lb_get_all) and f5ServiceInstanceIds one or two of its instance ids; segment is one of the service's segments. Names are unique in the network and hold letters, digits and - only. " +
		"type is ELB or ILB: ELB needs a unique fqdnPrefix; ILB takes no fqdnPrefix and needs a tenant feature (RELEASE-SERVICE-F5LB-ILB, or RELEASE-SERVICE-F5LB-AWS-VXLAN-ELB-ILB-SNAT on an AWS CXP). " +
		"snat NONE needs RELEASE-SERVICE-F5LB-BGP and a segment with BGP on the service; an ILB endpoint with snat NONE needs destinationEndpoints, one with AUTOMAP takes neither destinationEndpoints nor portRanges.",
	UpdateNote: "type, segment, fqdnPrefix, f5ServiceId and snat cannot change. The change is applied to the F5 service at the next provision.",
	DeleteNote: "The backend removes the endpoint at once; a deployed endpoint stays on the F5 instances until the next provision of the F5 service.",
}

// f5VServerEndpointUsers names the vServer endpoints of F5 service id; TPS
// refuses the service delete while any references it.
func f5VServerEndpointUsers(ctx context.Context, client *ak.AlkiraClient, id string) (string, error) {
	eps, err := client.ListF5VServerEndpointsPaged(ctx)
	if err != nil {
		return "", err
	}
	var users []string
	for _, e := range eps {
		if e.F5ServiceID != nil && fmt.Sprint(*e.F5ServiceID) == id {
			users = append(users, fmt.Sprintf("vServer endpoint %q (id %s)", e.Name, e.ID))
		}
	}
	return strings.Join(users, ", "), nil
}
