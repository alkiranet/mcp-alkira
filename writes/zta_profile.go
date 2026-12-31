package writes

import (
	ak "github.com/alkiranet/client-go/tenant"
	"github.com/alkiranet/mcp-alkira/handlers"
)

// ZtaProfile is the zero trust access profile write family (user-manager
// /zero-trust-access-profiles): tenant level, UUID ids, deployed on save.
var ZtaProfile = handlers.WriteFamily[ak.ZtaProfileConfig]{
	Name:       "zta_profile",
	Effects:    handlers.AllInternal,
	Noun:       "zero trust access profile",
	Descriptor: ak.ZtaProfileDescriptor(),
	UUIDID:     true,
	Volatile:   []string{"updatedAt", "deployedAt", "deployedVersion"},
	AtOnce:     handlers.InternalWrite,
	CreateNote: "Profiles belong to the tenant, not to a network. The backend deploys the profile at once: nothing is saved as pending and no provision is needed. " +
		"matchCriteria is a boolean expression: operator AND, OR or NOT, and constraints, each either {\"constraintType\":\"CATEGORY\",\"name\":...} naming an existing zero trust access constraint, " +
		"{\"constraintType\":\"PROFILE\",\"name\":...} naming another profile, or a nested {\"constraintType\":\"EXPRESSION\",\"operator\":...,\"constraints\":[...]}. " +
		"At most three levels and 100 entries in all; no entry may repeat at one level, and a profile cannot name itself. The tenant has a profile limit. Needs the tenant feature ZTNA-PHASE-1.",
	UpdateNote: "A patch on matchCriteria replaces the whole expression; send every constraint to keep. The backend saves a new version and deploys it at once, and deploys again every profile that names this one.",
	DeleteNote: "Refused by the backend while a user group, another profile's matchCriteria or a network entity such as a traffic policy (ztaProfileIds) uses the profile. " +
		"The delete takes the profile off the network at once.",
}
