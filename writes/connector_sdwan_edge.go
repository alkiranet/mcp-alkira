package writes

import (
	"encoding/json"
	"fmt"
	"reflect"
	"strings"

	ak "github.com/alkiranet/client-go/tenant"
	"github.com/alkiranet/mcp-alkira/handlers"
)

// credentialInFormNote is the create fact of the families whose instance
// credential type the portal Credentials page does not offer: the portal
// creates the credential inside the connector form only.
const credentialInFormNote = " The portal creates this credential only inside the connector form; credential_create creates one here, and credential_get_all lists credentials."

// sdwanArraysNote is the update fact of the segment and VRF mapping arrays,
// whose entries have no id to merge by.
const sdwanArraysNote = " A patch on a segment or VRF mapping array replaces the whole array; send every entry to keep."

// ConnectorJuniperSdwan is the Juniper SD-WAN (SSR) connector write family (TPS /juniper-sdwan-connectors).
var ConnectorJuniperSdwan = handlers.WriteFamily[ak.ConnectorJuniperSdwanConfig]{
	Name:       "connector_juniper_sdwan",
	Noun:       "Juniper SD-WAN connector",
	Descriptor: ak.ConnectorJuniperSdwanDescriptor(),
	Implicit:   sdwanImplicit,
	// lastEnabled moves without a user edit.
	Volatile: []string{"lastEnabled"},
	CreateNote: sdwanCreateNote + sdwanVersionNote + " The connector has exactly one instance and one juniperSsrVrfMappings entry. " +
		"The instance registrationKeyCredentialId names an API key credential holding the SSR registration key; create it first, on the Credentials page of the Alkira portal or with credential_create (credential_get_all lists credentials). " +
		"tunnelProtocol is GRE, juniperSsrVrfName is default and juniperSsrBgpAsn is 65000, the only values the backend takes; availabilityZone is 0 or 1, default 1.",
	UpdateNote: sdwanUpdateNote("instances") + sdwanArraysNote + " After the connector is provisioned its segment, availabilityZone and size cannot change, nor the instance hostName. " +
		"The registrationKeyCredentialId of a stored instance never changes.",
	DeleteNote: sdwanDeleteNote,
}

// ConnectorMerakiSdwan is the Cisco Meraki SD-WAN connector write family (TPS /meraki-sdwan-connectors).
var ConnectorMerakiSdwan = handlers.WriteFamily[ak.ConnectorMerakiSdwanConfig]{
	Name:       "connector_meraki_sdwan",
	Noun:       "Meraki SD-WAN connector",
	Descriptor: ak.ConnectorMerakiSdwanDescriptor(),
	Implicit:   sdwanImplicit,
	CreateNote: sdwanCreateNote + " The backend takes an Azure CXP only. segmentOptions holds exactly one segment; tunnelProtocol is IPSEC. " +
		"version is the Azure Marketplace plan version; left out, the backend picks the CXP's image for the size. " +
		"Each instance credentialId names a Meraki SD-WAN instance credential holding a single-use auth token, so no two instances share one." + credentialInFormNote +
		" Every write needs the tenant feature RELEASE-CONNECTOR-CISCO-MERAKI-SDWAN; billingTags is sent only while BILLING-TAGS is on.",
	UpdateNote: sdwanUpdateNote("instances") + sdwanArraysNote + " After the connector is provisioned its cxp, version, tunnelProtocol and segment cannot change, nor the hostName of a provisioned instance. " +
		"A new credentialId on an instance replaces its auth token.",
	DeleteNote: sdwanDeleteNote,
}

// ConnectorPrismaSdwan is the Prisma SD-WAN connector write family (TPS /prisma-sdwan-connectors).
var ConnectorPrismaSdwan = handlers.WriteFamily[ak.ConnectorPrismaSdwanConfig]{
	Name:       "connector_prisma_sdwan",
	Noun:       "Prisma SD-WAN connector",
	Descriptor: ak.ConnectorPrismaSdwanDescriptor(),
	Implicit:   sdwanImplicit,
	CreateNote: sdwanCreateNote + sdwanInstanceVersionNote + " The name is at most 32 letters, digits and hyphens. The connector has one or two instances; each ionModel and version must name an image of the CXP and size. " +
		"Every prismaSDWANVRFMappings entry names a different segment and carries the same gatewayBgpAsn. GRE is refused on an Azure CXP. " +
		"Each instance credentialId names a Prisma SD-WAN instance credential holding the ION token and secret." + credentialInFormNote +
		" scaleGroupId is sent only while SCALE-GROUPS-FOR-USER-AND-SITES is on, and allowList only while RELEASE-CONNECTOR-PRISMA-SDWAN-ALLOW-LIST is on.",
	UpdateNote: sdwanUpdateNote("instances") + sdwanArraysNote + " After the connector is provisioned tunnelProtocol and scaleGroupId cannot change; after an instance is provisioned its ionModel, version, hostName and credentialId cannot change.",
	DeleteNote: sdwanDeleteNote,
}

// akamaiFrozen are the fields TPS keeps from the stored connector once it
// is provisioned, dropping the update's values with no error
// (AkamaiProlexicConnectorServiceImpl.java:119-136).
var akamaiFrozen = []string{"segments", "size", "billingTags", "credentialId", "akamaiBgpAsn", "overlayConfiguration"}

// ConnectorAkamaiProlexic is the Akamai Prolexic connector write family (TPS /akamai-prolexic-connectors).
var ConnectorAkamaiProlexic = handlers.WriteFamily[ak.ConnectorAkamaiProlexicConfig]{
	Name:       "connector_akamai_prolexic",
	Noun:       "Akamai Prolexic connector",
	Descriptor: ak.ConnectorAkamaiProlexicDescriptor(),
	Implicit:   sdwanImplicit,
	CreateNote: "Connector names are unique across every connector type and group, connectors marked for deletion included, and must not start with ALK-. Provisioning it is billable. " +
		"The backend puts the connector in the group ALK-INB-INT-GROUP, and needs the tenant feature AKAMAI-PRO-PHASE-1 on for the tenant and for this CXP. " +
		"segments names exactly one segment, which no other Akamai Prolexic connector uses. byoipOptions names 1 to 10 BYOIP prefixes; overlayConfiguration holds one or two overlays of exactly three tunnels, every address an IP address. " +
		"credentialId names an Akamai Prolexic credential holding the BGP authentication key." + credentialInFormNote,
	UpdateNote: "Refused with no request while the connector is FAILED, SCHEDULED or IN_PROGRESS, or while the network is FAILED and the connector was provisioned before. " +
		"An id of another connector type is refused. The backend keeps the stored description and cxp, and once the connector is provisioned also the stored " + strings.Join(akamaiFrozen, ", ") +
		", answering success without the change; a patch that changes one of them is refused before any request. name, enabled and byoipOptions can change.",
	UpdateCheck: akamaiKeptFields,
	DeleteNote:  sdwanDeleteNote,
}

// akamaiKeptFields refuses a patch that changes a field TPS would keep
// from the stored connector: description always, and the akamaiFrozen
// fields while the connector is provisioned (state and previousState both
// past PENDING, Defaults.java:559-561).
func akamaiKeptFields(patch []byte) func(stored []byte) error {
	var p map[string]any
	if json.Unmarshal(patch, &p) != nil {
		return nil
	}
	watched := append([]string{"description"}, akamaiFrozen...)
	set := false
	for _, k := range watched {
		if _, ok := p[k]; ok {
			set = true
		}
	}
	if !set {
		return nil
	}
	return func(stored []byte) error {
		var s map[string]any
		if err := json.Unmarshal(stored, &s); err != nil {
			return nil
		}
		changed := func(k string) bool {
			v, ok := p[k]
			if !ok {
				return false
			}
			if k == "description" {
				pd, _ := v.(string)
				sd, _ := s[k].(string)
				return pd != sd
			}
			return !reflect.DeepEqual(v, s[k])
		}
		if changed("description") {
			return fmt.Errorf("description cannot change: the backend keeps the stored description on update")
		}
		state, _ := s["state"].(string)
		prev, _ := s["previousState"].(string)
		if state == "PENDING" || prev == "PENDING" || state == "" {
			return nil
		}
		var refused []string
		for _, k := range akamaiFrozen {
			if changed(k) {
				refused = append(refused, k)
			}
		}
		if len(refused) > 0 {
			return fmt.Errorf("%s cannot change on a provisioned Akamai Prolexic connector: the backend keeps the stored values; delete the connector and create it again to change them", strings.Join(refused, ", "))
		}
		return nil
	}
}
