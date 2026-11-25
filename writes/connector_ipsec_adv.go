package writes

import (
	"errors"
	"fmt"

	ak "github.com/alkiranet/client-go/tenant"
	"github.com/alkiranet/mcp-alkira/handlers"
)

// ConnectorIPsecAdv is the advanced IPsec connector write family (TPS
// /adv-ipsec-connectors). Tunnel pre-shared keys are write-only create
// arguments; the BGP key is not a create argument (D7, D20). Both are masked
// in every write tool output.
var ConnectorIPsecAdv = handlers.WriteFamily[ak.ConnectorIPsecAdvConfig]{
	Name:       "connector_ipsec_adv",
	Noun:       "advanced IPsec connector",
	Descriptor: ipsecAdvDescriptor(),
	// TPS creates a connector's implicit group under the connector's name
	// and removes it with the connector.
	Implicit: func(name string) []string { return []string{name} },
	// Async validation rewrites both after a save.
	Volatile:       []string{"lastEnabled", "validationState"},
	SecretOnCreate: []string{"routingOptions.dynamicRouting.bgpAuthKeyAlkira"},
	CreateNote: "Connector names are unique across every connector type and group, connectors marked for deletion included, and must not start with ALK-. segment is one segment name. " +
		"Each gateway lists exactly tunnelsPerGateway tunnels, as the portal form requires; a gateway without tunnels is refused. Every tunnel carries cxpEnd (public and overlay IP reservation ids) and customerEnd. " +
		"IP reservations are created in the Alkira portal; no tool lists or creates them, so take the reservation ids from the portal. " +
		"Each tunnel may set preSharedKey, as the portal's optional key field does; a tunnel without a key gets one the backend generates. Keys are write-only and masked in every tool output, the read tools included; a generated key shows only in the Alkira portal. " +
		"The BGP key routingOptions.dynamicRouting.bgpAuthKeyAlkira is not taken here; without one BGP runs without authentication. A tunnel with advanced needs profileId (an IPsec tunnel profile id) and advanced.ikeVersion, remoteAuthType and remoteAuthValue. At least one gateway is ACTIVE (unset haMode means ACTIVE) and at most one STANDBY. " +
		"vpnMode is ROUTE_BASED only; routingOptions holds staticRouting (with prefixListId), dynamicRouting (with customerGwAsn) or both. " +
		"enabled is sent only while the tenant feature CXP-FAILOVER-REGION is on, scaleGroupId only while SCALE-GROUPS-FOR-USER-AND-SITES is on. " +
		"routingOptions.dynamicRouting.localAsn takes effect only while the tenant feature RELEASE-EXPLICIT-LOCAL-ASN-FOR-BRANCH-CONNECTOR is on; with it off the backend drops the value, and the result lists it as not kept.",
	UpdateNote: "Refused with no request while the connector is FAILED, SCHEDULED or IN_PROGRESS, or while the network is FAILED and the connector was provisioned before. An id of another connector type is refused. " +
		"Tunnel pre-shared keys and the BGP key cannot be set here; every stored key is resent unchanged, so the tunnels keep their keys. " +
		"A gateways patch must list the id of every stored gateway, and each gateway's tunnels the id of every stored tunnel; an unknown id is refused. A gateway or tunnel without an id is added as new, and the backend generates a key for each new tunnel. " +
		"Every gateway lists tunnelsPerGateway tunnels; a gateway added without tunnels is refused. Every tunnel carries both cxpEnd and customerEnd, or none does. A tunnel with advanced needs profileId (an IPsec tunnel profile id) and advanced.ikeVersion, remoteAuthType and remoteAuthValue. At least one gateway is ACTIVE (unset haMode means ACTIVE) and at most one STANDBY. " +
		"vpnMode is ROUTE_BASED only; routingOptions holds staticRouting (with prefixListId), dynamicRouting (with customerGwAsn) or both. Setting routingOptions.dynamicRouting to null drops the stored BGP key, which cannot be set again here. " +
		"scaleGroupId cannot change once set. enabled is sent only while the tenant feature CXP-FAILOVER-REGION is on, scaleGroupId only while SCALE-GROUPS-FOR-USER-AND-SITES is on. " +
		"routingOptions.dynamicRouting.localAsn takes effect only while the tenant feature RELEASE-EXPLICIT-LOCAL-ASN-FOR-BRANCH-CONNECTOR is on; with it off the backend drops the value, and the result lists it as not kept.",
	DeleteNote: "A connector used by segment resources, NAT policies or other objects is refused as in use. The backend removes the connector's implicit group, named after the connector, with it.",
}

// ipsecAdvDescriptor adds to the client-go cross check a refusal of a
// gateway without tunnels. TPS fills such a gateway with tunnelsPerGateway
// tunnels that have no cxpEnd or customerEnd
// (AdvancedIPSecConnectorValidator.java:79-85); the provision of such a
// connector fails in resource-manager, and the portal form refuses empty
// tunnels (karrawa ipsecConfig/utils.js:966-973).
func ipsecAdvDescriptor() ak.Descriptor {
	d := ak.ConnectorIPsecAdvDescriptor()
	base := d.CrossCheck
	d.CrossCheck = func(m map[string]any) error {
		var errs []error
		if base != nil {
			errs = append(errs, base(m))
		}
		gateways, _ := m["gateways"].([]any)
		for i, g := range gateways {
			gw, _ := g.(map[string]any)
			if tunnels, _ := gw["tunnels"].([]any); len(tunnels) == 0 {
				errs = append(errs, fmt.Errorf("gateways[%d] needs tunnels: list tunnelsPerGateway tunnels, each with cxpEnd and customerEnd", i))
			}
		}
		return errors.Join(errs...)
	}
	return d
}
