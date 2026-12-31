package writes

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	ak "github.com/alkiranet/client-go/tenant"
	"github.com/alkiranet/mcp-alkira/handlers"
)

// UserGroup is the user group write family (user-manager /user-groups).
var UserGroup = handlers.WriteFamily[ak.UserGroupConfig]{
	Name:       "user_group",
	Effects:    handlers.AllInternal,
	Noun:       "user group",
	Descriptor: ak.UserGroupDescriptor(),
	UUIDID:     true,
	AtOnce:     handlers.InternalWrite,
	CreateNote: "A user group is tenant-wide and saved at once. Its name must not be taken by any group of the tenant (connector, segment resource and other groups included). type (REGULAR or DEVICE) is kept only while the tenant feature RELEASE-ZTNA-ALWAYS-ON is on. " +
		"Members are added in the Alkira portal; no tool here adds or removes users.",
	UpdateNote: "Changes apply at once. A rename also renames the group that policies and remote access templates use. type cannot change.",
	DeleteNote: "The backend refuses the delete while a remote access template uses the group. The delete removes the group's memberships and zero trust access profile associations; the users stay.",
	InUse:      userGroupInUse,
}

// userGroupInUse names the external references user-manager counts.
func userGroupInUse(raw []byte) string {
	var g struct {
		RefCount int `json:"refCount"`
	}
	if json.Unmarshal(raw, &g) == nil && g.RefCount > 0 {
		return fmt.Sprintf("%d remote access template reference(s)", g.RefCount)
	}
	return ""
}

// ZtaConstraint is the zero trust access constraint write family
// (user-manager /zero-trust-access-constraints).
var ZtaConstraint = handlers.WriteFamily[ak.ZtaConstraintConfig]{
	Name:       "zta_constraint",
	Effects:    handlers.AllInternal,
	Noun:       "zero trust access constraint",
	Descriptor: ak.ZtaConstraintDescriptor(),
	UUIDID:     true,
	AtOnce:     handlers.InternalWrite,
	CreateNote: "Saved at once, tenant-wide. category names a zero trust access category, and each condition names an attribute definition of that category by name and category; the backend checks that the attribute exists, that the mandatory attributes of the category are present, and each value against the attribute's rules. EQ, NOT_EQ, GT, GTE, LT and LTE take exactly one value. Needs the tenant feature ZTNA-PHASE-1.",
	UpdateNote: "Applies at once. A change other than the description writes a new version of the constraint and of every zero trust access profile that uses it. The name cannot change while a profile uses the constraint.",
	DeleteNote: "The backend refuses the delete while a zero trust access profile uses the constraint.",
}

// IPReservation is the IP reservation write family (TPS /ip-reservations).
var IPReservation = handlers.WriteFamily[ak.IPReservationConfig]{
	Name:       "ip_reservation",
	Effects:    handlers.AllInternal,
	Noun:       "IP reservation",
	Descriptor: ak.IPReservationDescriptor(),
	UUIDID:     true,
	AtOnce:     ipReservationAtOnce,
	CreateNote: "The create reserves the address block from IPAM at once; the network must have been provisioned at least once. Give prefix (a /30 or /32) or prefixLen (30 or 32) to have a free block picked; a /30 also needs firstIpAssignedTo and nodeId. A SEGMENT prefix must lie in the segment's IP blocks. " +
		"scaleGroupId and nodeId are UUIDs of the CXP's scale group and node. Needs the tenant feature ADVANCED-IPSEC-CONNECTOR.",
	UpdateNote:    "Applies at once. Only name and segment can change.",
	DeleteNote:    "The backend refuses the delete while an advanced IPsec connector tunnel uses the reservation.",
	DeleteNow:     "releases the reservation at once, unless it is public or a deployed tunnel still holds it: such a reservation is only marked for deletion and released at the next provision.",
	ProvisionNote: "releases the reservation if the delete only marked it for deletion; otherwise no effect.",
}

// ipReservationAtOnce adds to a delete that resource-manager only marks for
// deletion a public reservation and one a deployed tunnel holds
// (IPReservationServiceImpl.java:216-222).
func ipReservationAtOnce(verb string, stored []byte) string {
	if verb != "delete" {
		return handlers.InternalWrite(verb, stored)
	}
	return handlers.InternalWrite(verb, stored) + " A public reservation, or one a deployed tunnel still holds, is only marked for deletion; the next provision releases it."
}

// InterConnectorGroup is the direct inter-connector communication group
// write family (TPS /inter-connector-communication-groups).
var InterConnectorGroup = handlers.WriteFamily[ak.InterConnectorGroupConfig]{
	Name:       "group_direct_inter_connector",
	Noun:       "direct inter-connector communication group",
	Descriptor: ak.InterConnectorGroupDescriptor(),
	CreateNote: "AWS_VPC groups need cxp and connectorProviderRegion; AZURE_VNET groups may name an ACTIVE Azure virtual network manager in azureVirtualNetworkManagerId. Connectors join the group through their own directInterVPCCommunicationGroup or directInterVnetCommunicationGroup field. Needs the tenant feature DIRECT-INTER-VPC-COMM-GROUP.",
	UpdateNote: "azureVirtualNetworkManagerId cannot change. The backend refuses a new name once the group has been provisioned.",
	DeleteNote: "The backend refuses the delete while connectors are in the group.",
	InUse:      interConnectorGroupInUse,
}

// interConnectorGroupInUse names the connectors the stored group lists.
func interConnectorGroupInUse(raw []byte) string {
	var g struct {
		Connectors []json.Number `json:"connectors"`
	}
	if json.Unmarshal(raw, &g) != nil || len(g.Connectors) == 0 {
		return ""
	}
	ids := make([]string, len(g.Connectors))
	for i, c := range g.Connectors {
		ids[i] = c.String()
	}
	return "connectors " + strings.Join(ids, ", ")
}

// FlowCollector is the flow collector write family (TPS /flow-collectors).
var FlowCollector = handlers.WriteFamily[ak.FlowCollectorConfig]{
	Name:       "flow_collector",
	Noun:       "flow collector",
	Descriptor: ak.FlowCollectorDescriptor(),
	CreateNote: "Exactly one of destinationIp and destinationFqdn; segment only with destinationIp. Each CXP in cxps must have connectors or services (in segment, when set) by the time the network is provisioned. Billable once provisioned.",
	UpdateNote: "Refused with no request while the collector is FAILED, SCHEDULED or IN_PROGRESS, or while the network is FAILED and the collector was provisioned before.",
	DeleteNote: "The backend refuses the delete while a policy or rule uses the collector.",
}

// HealthProbe is the health probe write family (TPS /probes).
var HealthProbe = handlers.WriteFamily[ak.HealthProbeConfig]{
	Name:       "health_probe",
	Effects:    handlers.AllInternal,
	Noun:       "health probe",
	Descriptor: ak.HealthProbeDescriptor(),
	UUIDID:     true,
	URLKeys:    []string{"uri"},
	AtOnce:     handlers.InternalWrite,
	CreateNote: "Probes an internet application (networkEntity.id is its id, as a string); the probe takes effect and billing starts at once. TCP takes parameters.port; HTTP and HTTPS take parameters.uri, whose port must be one of the application's target ports, and HTTPS also serverName, disableCertValidation and caCertificate. " +
		"HTTP headers are not set through this tool. timeoutSeconds must not exceed periodSeconds.",
	UpdateNote: "Applies at once. networkEntity cannot change. Stored HTTP headers are kept and masked. Output shows a password in parameters.uri as ****; a patch that sets uri must carry the real password, and one that carries **** is refused.",
	DeleteNote: "Stops the probe and its billing at once.",
}

// InterCxpRoutePolicy is the inter-CXP route policy write family (TPS
// /intercxp-route-policies).
var InterCxpRoutePolicy = handlers.WriteFamily[ak.InterCxpRoutePolicyConfig]{
	Name:       "policy_inter_cxp_route",
	Noun:       "inter-CXP route policy",
	Descriptor: ak.InterCxpRoutePolicyDescriptor(),
	CreateNote: "segment and the CXPs are names; each source and destination CXP must carry the segment. Only one policy may cover a segment, direction and source/destination CXP pair. Each rule matches all routes or at least one list; serviceGroupIds and set.resetLocalPrefToDefault need the tenant feature RELEASE-INTER-CXP-ROUTE-POLICY-SERVICE-GROUP-SUPPORT. A DENY rule takes no set.",
	UpdateNote: "segment, sourceCxps and direction cannot change. rules replaces the whole rule list; rules apply in list order.",
}

// AzureVnm is the Azure Virtual Network Manager write family (TPS
// /azure-virtual-network-managers).
var AzureVnm = handlers.WriteFamily[ak.AzureVnmConfig]{
	Name:          "azure_vnm",
	Effects:       handlers.AllLive,
	Noun:          "Azure virtual network manager",
	Descriptor:    ak.AzureVnmDescriptor(),
	AtOnce:        handlers.LiveWrite("Azure"),
	CreateNote:    "Creates the virtual network manager in the customer's Azure subscription at once. credentialId names an Azure credential that can see every subscription in subscriptionsInScope; subscription ids are lowercase UUIDs. The CXP must have provisioned connectors or services. A network holds one manager unless its limit was raised.",
	UpdateNote:    "Only description and subscriptionsInScope can change; the change is sent to Azure at once. A description change is one call; a patch that changes subscriptionsInScope takes two steps, and its preview lists the subscriptions added and removed. Refused with no request while the manager is being deleted.",
	DeleteNote:    "Deletes the manager in Azure; it shows avnmState DELETING until Azure reports it gone. The backend refuses the delete while a direct inter-connector communication group names the manager.",
	ProvisionNote: "no effect; the manager is created and deleted in Azure directly.",
	CreateConfirm: &handlers.CreateConfirm{System: "Azure", Preview: []string{
		"External system: Azure. The create requests the virtual network manager in the customer's Azure subscription at once, with every subscription in subscriptionsInScope in its scope; it takes effect with no provision step, and nothing is saved as pending.",
		"Undo: delete the manager with azure_vnm_delete, which deletes it in Azure.",
	}},
	UpdateConfirm: vnmScopeChange,
	UpdateCheck: func([]byte) func(stored []byte) error {
		return func(stored []byte) error {
			var m struct {
				State string `json:"avnmState"`
			}
			if json.Unmarshal(stored, &m) == nil && (m.State == "DELETING" || m.State == "DELETED") {
				return fmt.Errorf("the Azure virtual network manager is %s; nothing was sent", m.State)
			}
			return nil
		}
	},
}

// vnmScopeChange returns the preview lines of a patch that changes the
// subscriptionsInScope of a stored manager, or nil for any other patch.
func vnmScopeChange(patch, stored []byte) ([]string, error) {
	type scope struct {
		Subscriptions []string `json:"subscriptionsInScope"`
	}
	var p map[string]json.RawMessage
	var old, next scope
	if err := json.Unmarshal(patch, &p); err != nil {
		return nil, err
	}
	if _, set := p["subscriptionsInScope"]; !set {
		return nil, nil
	}
	if err := json.Unmarshal(patch, &next); err != nil {
		return nil, err
	}
	if err := json.Unmarshal(stored, &old); err != nil {
		return nil, err
	}
	if slices.Equal(old.Subscriptions, next.Subscriptions) {
		return nil, nil
	}
	return []string{
		"External system: Azure. The update sends the new subscription scope of the virtual network manager to Azure at once; it takes effect with no provision step.",
		"Subscriptions added: " + listOrNone(setMinus(next.Subscriptions, old.Subscriptions)) + ".",
		"Subscriptions removed: " + listOrNone(setMinus(old.Subscriptions, next.Subscriptions)) + ".",
	}, nil
}
