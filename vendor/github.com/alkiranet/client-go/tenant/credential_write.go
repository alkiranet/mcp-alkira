// Copyright (C) 2026 Alkira Inc. All Rights Reserved.

package tenant

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"time"
)

// Tenant credentials live in the credentials service (credentials-java
// CredentialController.java), routed under /api/credentials. The service has
// no GET of a stored credential body: GET /credentials/{type}/{id} answers
// 405, and the metadata read /credentials/{type}/meta/{id} carries name,
// description and expiry only. A PUT stores its body whole in the vault
// (AbstractBaseCredentialService.java:233-291), so an update cannot keep a
// stored secret: every update sends the complete credential.

// ErrUpdateUnsupported refuses, before any request, an update of a
// credential type the backend does not update.
var ErrUpdateUnsupported = errors.New("the backend does not update this credential type")

// CredentialKind is one credential type of the credentials service.
type CredentialKind struct {
	// Type is the path segment and the type name, as Defaults.CredentialType
	// spells it (Defaults.java:63-101).
	Type string
	// Enum is the credentialType GET /credentials returns for the type.
	Enum string
	// Noun names the type in tool output.
	Noun string
	// Update reports that the backend accepts a PUT for the type. The
	// services of chkpfw, chkpfw-instance, chkpfw-management-server,
	// ciscosdwan, arubaedgeconnect and meraki-sdwan-connector-instance answer
	// 403 (isUpdateSupported false); a keypair PUT that carries a public key
	// is refused (KeyPairCredentialService.java:137-141).
	Update bool
	// SingleUse types are deleted only once nothing references them: a
	// DELETE of one still in use answers 200 and deletes nothing
	// (AbstractBaseCredentialService.java:542-561, Defaults.java:106-123).
	// A DELETE of any other type in use answers 409.
	SingleUse bool
	// Aliases are other path segments the service maps to Type
	// (CredentialServiceHelper.java:44-56).
	Aliases []string

	model reflect.Type
	check func(m map[string]any) error
}

// Rules returns the field rules of the type's credentials object.
func (k CredentialKind) Rules() ([]FieldRule, error) { return rulesOf(k.model) }

// Model returns the Go type of the type's credentials object.
func (k CredentialKind) Model() reflect.Type { return k.model }

// ExpiresRequired reports whether a write of the type needs an expiry
// (PANMasterKeyCredentialService.java:38-57).
func (k CredentialKind) ExpiresRequired() bool { return k.Type == "pan-masterkey" }

func kind[T any](typ, enum, noun string, update, singleUse bool, check func(map[string]any) error, aliases ...string) CredentialKind {
	return CredentialKind{Type: typ, Enum: enum, Noun: noun, Update: update, SingleUse: singleUse, Aliases: aliases, model: reflect.TypeFor[T](), check: check}
}

// credentialKinds lists the types alkira-client-go writes (alkira/credentials.go:13-44).
var credentialKinds = []CredentialKind{
	kind[CredentialInputAkamaiProlexic]("akamai-prolexic", "AKAMAI_PROLEXIC", "Akamai Prolexic BGP key", true, false, nil),
	kind[CredentialInputApiKey]("api-key", "API_KEY", "API key", true, false, nil),
	kind[CredentialInputArubaEdgeConnect]("arubaedgeconnect", "ARUBA_EDGE_CONNECT", "Aruba EdgeConnect instance", false, true, nil, "aruba-edge-connector-instances"),
	kind[CredentialInputAwsVpc]("awsvpc", "AWSVPC", "AWS", true, false, checkAwsVpcCredential),
	kind[CredentialInputAzureVnet]("azurevnet", "AZUREVNET", "Azure", true, false, nil),
	kind[CredentialInputBluecatBddsLicense]("bluecat-bdds-instance-license", "BLUECAT_BDDS_INSTANCE_LICENSE", "BlueCat BDDS instance license", true, true, nil),
	kind[CredentialInputBluecatEdge]("bluecat-edge-instance", "BLUECAT_EDGE_INSTANCE", "BlueCat Edge instance", true, true, nil),
	kind[CredentialInputCheckPointFw]("chkpfw", "CHKPFW", "Check Point firewall", false, true, nil, "chkp-fw"),
	kind[CredentialInputCheckPointFwInstance]("chkpfw-instance", "CHKPFW_INSTANCE", "Check Point firewall instance", false, true, nil, "chkp-fw-instance"),
	kind[CredentialInputCheckPointFwManagement]("chkpfw-management-server", "CHKPFW_MANAGEMENT_SERVER", "Check Point management server", false, true, nil, "chkp-fw-management-server"),
	kind[CredentialInputCiscoFtdv]("cisco-ftdv-fw", "CISCO_FTDV_FW", "Cisco FTDv firewall", true, true, nil),
	kind[CredentialInputCiscoFtdvInstance]("cisco-ftdv-fw-instance", "CISCO_FTDV_FW_INSTANCE", "Cisco FTDv firewall instance", true, true, nil),
	kind[CredentialInputCiscoSdwan]("ciscosdwan", "CISCOSDWAN", "Cisco SD-WAN instance", false, true, nil),
	kind[CredentialInputF5Instance]("f5-lb-instance", "F5_LB_INSTANCE", "F5 load balancer instance", true, true, nil),
	kind[CredentialInputF5Registration]("f5-lb-registration", "F5_LB_REGISTRATION", "F5 load balancer registration", true, true, nil),
	kind[CredentialInputFortinetSdwanInstance]("ftnt-sdwan-connector-instance", "FTNT_SDWAN_CONNECTOR_INSTANCE", "Fortinet SD-WAN instance", true, true, checkFortinetSdwanCredential),
	kind[CredentialInputFortinetFw]("ftntfw", "FTNTFW", "Fortinet firewall", true, true, nil),
	kind[CredentialInputFortinetFwInstance]("ftntfw-instance", "FTNTFW_INSTANCE", "Fortinet firewall instance", true, true, checkFortinetInstanceCredential),
	kind[CredentialInputGcpVpc]("gcpvpc", "GCPVPC", "Google Cloud", true, false, nil),
	kind[CredentialInputInfoblox]("infoblox", "INFOBLOX", "Infoblox shared secret", true, true, nil),
	kind[CredentialInputInfobloxGridMaster]("infoblox-grid-master", "INFOBLOX_GRID_MASTER", "Infoblox grid master", true, true, nil),
	kind[CredentialInputInfobloxInstance]("infoblox-instance", "INFOBLOX_INSTANCE", "Infoblox instance", true, true, nil),
	kind[CredentialInputInfobloxJoinToken]("infoblox-join-token", "INFOBLOX_JOIN_TOKEN", "Infoblox join token", true, true, nil),
	kind[CredentialInputKeyPair]("keypair", "KEYPAIR", "SSH key pair", false, false, nil),
	kind[CredentialInputLdap]("ldap", "LDAP", "LDAP", true, true, nil),
	kind[CredentialInputMerakiSdwanInstance]("meraki-sdwan-connector-instance", "MERAKI_SDWAN_CONNECTOR_INSTANCE", "Meraki SD-WAN instance", false, true, nil),
	kind[CredentialInputOciVcn]("ocivcn", "OCIVCN", "Oracle Cloud", true, false, nil),
	kind[CredentialInputPan]("pan", "PAN", "Palo Alto firewall", true, true, nil),
	kind[CredentialInputPanInstance]("paninstance", "PANINSTANCE", "Palo Alto firewall instance", true, true, nil),
	kind[CredentialInputPanMasterKey]("pan-masterkey", "PAN_MASTERKEY", "Palo Alto master key", true, true, nil),
	kind[CredentialInputPanRegistration]("pan-registration", "PAN_REGISTRATION", "Palo Alto registration", true, true, nil),
	kind[CredentialInputPrismaSdwanInstance]("prisma-sdwan-connector-instance", "PRISMA_SDWAN_CONNECTOR_INSTANCE", "Prisma SD-WAN instance", true, true, nil),
	kind[CredentialInputVmwareSdwanInstance]("vmware-sdwan-connector-instance", "VMWARE_SDWAN_CONNECTOR_INSTANCE", "VMware SD-WAN instance", true, false, nil),
}

// CredentialKinds returns every credential type the write functions accept, sorted by Type.
func CredentialKinds() []CredentialKind {
	out := slices.Clone(credentialKinds)
	slices.SortFunc(out, func(a, b CredentialKind) int { return strings.Compare(a.Type, b.Type) })
	return out
}

// CredentialKindOf returns the kind of type name t, an alias included.
func CredentialKindOf(t string) (CredentialKind, bool) {
	for _, k := range credentialKinds {
		if k.Type == t || slices.Contains(k.Aliases, t) {
			return k, true
		}
	}
	return CredentialKind{}, false
}

// credentialKindByEnum returns the kind whose GET /credentials credentialType is e.
func credentialKindByEnum(e string) (CredentialKind, bool) {
	for _, k := range credentialKinds {
		if k.Enum == e {
			return k, true
		}
	}
	return CredentialKind{}, false
}

// Credential bodies, one per type (credentials-java model/credentials).
// Every secret is tagged masked: an update sends the whole body, so a secret
// is an input of every write, and output and DEBUG logs mask its value.
// Fields the service generates (ec2ExternalId, akAdminPassword,
// akTelemetryPassword, the key pair type) are not inputs.

type CredentialInputAkamaiProlexic struct {
	BgpAuthenticationKey *string `json:"bgpAuthenticationKey,omitempty" ak:"masked,trimmed,src=AkamaiProlexicCredentials.java:20-22"`
}

type CredentialInputApiKey struct {
	ApiKey string `json:"apiKey" ak:"required,masked,maxlen=512,trimmed,src=APIKeyCredentials.java:20-23"`
}

type CredentialInputArubaEdgeConnect struct {
	AccountKey string `json:"accountKey" ak:"required,masked,maxlen=256,trimmed,src=ArubaEdgeConnectorInstanceCredentials.java:23-26"`
}

type CredentialInputAwsVpc struct {
	Type         *string `json:"type,omitempty" ak:"default=ACCESS_KEY,enum=ACCESS_KEY|ROLE,src=AWSVPCCredentials.java:33-34"`
	Ec2AccessKey *string `json:"ec2AccessKey,omitempty" ak:"masked,maxlen=64,trimmed,src=AWSVPCCredentials.java:36-41"`
	Ec2SecretKey *string `json:"ec2SecretKey,omitempty" ak:"masked,maxlen=64,trimmed,src=AWSVPCCredentials.java:43-46"`
	Ec2RoleArn   *string `json:"ec2RoleArn,omitempty" ak:"masked,maxlen=2048,trimmed,src=AWSVPCCredentials.java:47-56"`
}

type CredentialInputAzureVnet struct {
	SubscriptionId *string `json:"subscriptionId,omitempty" ak:"masked"`
	TenantId       string  `json:"tenantId" ak:"required,masked"`
	ApplicationId  string  `json:"applicationId" ak:"required,masked"`
	SecretKey      string  `json:"secretKey" ak:"required,masked,maxlen=64,trimmed,src=AzureVNETCredentials.java:39-42"`
	Environment    *string `json:"environment,omitempty" ak:"default=AZURE,enum=AZURE|AZURE_CHINA|AZURE_US_GOVERNMENT,src=AzureVNETCredentials.java:44-46|AzureEnvironment.java:13-15"`
}

type CredentialInputBluecatBddsLicense struct {
	ClientId      string `json:"clientId" ak:"required,masked,maxlen=64,charset=alnum,trimmed,src=BluecatBddsInstanceLicenseCredentials.java:22-27"`
	ActivationKey string `json:"activationKey" ak:"required,masked,maxlen=512,trimmed,src=BluecatBddsInstanceLicenseCredentials.java:29-32"`
}

type CredentialInputBluecatEdge struct {
	ConfigData string `json:"configData" ak:"required,masked,trimmed,src=BluecatEdgeInstanceCredentials.java:20-23"`
}

type CredentialInputCheckPointFw struct {
	AdminPassword string `json:"adminPassword" ak:"required,masked,maxlen=64,trimmed,src=ChkpFWCredentials.java:24-28"`
}

type CredentialInputCheckPointFwInstance struct {
	SicKey string `json:"sicKey" ak:"required,masked,maxlen=64,trimmed,src=ChkpFWInstanceCredentials.java:24-28"`
}

type CredentialInputCheckPointFwManagement struct {
	Password string `json:"password" ak:"required,masked,maxlen=64,trimmed,src=ChkpFWManagementServerCredentials.java:24-27"`
}

type CredentialInputCiscoFtdv struct {
	UserName string `json:"userName" ak:"required,maxlen=256,src=CiscoFTDvFWCredentials.java:20-22"`
	Password string `json:"password" ak:"required,masked,maxlen=256,src=CiscoFTDvFWCredentials.java:24-27"`
}

type CredentialInputCiscoFtdvInstance struct {
	AdminPassword      string  `json:"adminPassword" ak:"required,masked,maxlen=256,trimmed,src=CiscoFTDvFWInstanceCredentials.java:23-29"`
	FmcRegistrationKey string  `json:"fmcRegistrationKey" ak:"required,masked,maxlen=37,charset=hyphen,src=CiscoFTDvFWInstanceCredentials.java:31-36"`
	FtdvNatId          *string `json:"ftdvNatId,omitempty" ak:"masked,maxlen=37,charset=alnum,src=CiscoFTDvFWInstanceCredentials.java:38-40"`
}

type CredentialInputCiscoSdwan struct {
	UserName string `json:"userName" ak:"required,maxlen=128,trimmed,src=CiscoSDWANInstanceCredentials.java:24-29"`
	Password string `json:"password" ak:"required,masked,maxlen=256,trimmed,src=CiscoSDWANInstanceCredentials.java:31-34"`
}

type CredentialInputF5Instance struct {
	UserName string `json:"userName" ak:"required,enum=admin|akadmin,src=F5LBInstanceCredentials.java:25-29"`
	Password string `json:"password" ak:"required,masked,maxlen=72,trimmed,src=F5LBInstanceCredentials.java:31-38"`
}

type CredentialInputF5Registration struct {
	RegistrationKey string `json:"registrationKey" ak:"required,masked,maxlen=256,trimmed,src=F5LBRegistrationCredentials.java:20-23"`
}

type CredentialInputFortinetSdwanInstance struct {
	UserName    string  `json:"userName" ak:"required,enum=admin,src=FtntSDWANConnectorInstanceCredentials.java:25-28|FtntSDWANConnectorInstanceCredentialsValidator.java:14"`
	Password    string  `json:"password" ak:"required,masked,maxlen=256,trimmed,src=FtntSDWANConnectorInstanceCredentials.java:30-34"`
	LicenseType string  `json:"licenseType" ak:"required,enum=BRING_YOUR_OWN|PAY_AS_YOU_GO,src=FtntSDWANConnectorInstanceCredentials.java:36-37|Defaults.java:229-232"`
	LicenseKey  *string `json:"licenseKey,omitempty" ak:"masked,maxlen=16384,src=FtntSDWANConnectorInstanceCredentials.java:39-40"`
}

type CredentialInputFortinetFw struct {
	UserName            string  `json:"userName" ak:"required,maxlen=256,trimmed,src=FtntFWCredentials.java:25-28"`
	Password            string  `json:"password" ak:"required,masked,maxlen=128,src=FtntFWCredentials.java:30-38"`
	AlkiraAdminPassword *string `json:"alkiraAdminPassword,omitempty" ak:"masked,maxlen=128,src=FtntFWCredentials.java:52-57"`
}

type CredentialInputFortinetFwInstance struct {
	LicenseType string  `json:"licenseType" ak:"required,enum=BRING_YOUR_OWN|PAY_AS_YOU_GO,src=FtntFWInstanceCredentials.java:25-26|Defaults.java:229-232"`
	LicenseKey  *string `json:"licenseKey,omitempty" ak:"masked,maxlen=16384,src=FtntFWInstanceCredentials.java:28-29"`
	FlexToken   *string `json:"flexToken,omitempty" ak:"masked,maxlen=1024,src=FtntFWInstanceCredentials.java:31-32"`
	Scheme      *string `json:"scheme,omitempty" ak:"default=TERM_BASED,enum=TERM_BASED|POINT_BASED,src=FtntFWInstanceCredentials.java:34-35"`
}

type CredentialInputGcpVpc struct {
	Type                    string `json:"type" ak:"required,maxlen=256,trimmed,src=GCPCredentials.java:27-30"`
	ProjectId               string `json:"project_id" ak:"required,masked,maxlen=256,trimmed,src=GCPCredentials.java:32-37"`
	PrivateKeyId            string `json:"private_key_id" ak:"required,masked,maxlen=1024,trimmed,src=GCPCredentials.java:39-43"`
	PrivateKey              string `json:"private_key" ak:"required,masked,maxlen=4096,src=GCPCredentials.java:45-49"`
	ClientEmail             string `json:"client_email" ak:"required,maxlen=256,trimmed,src=GCPCredentials.java:52-58"`
	ClientId                string `json:"client_id" ak:"required,masked,maxlen=256,trimmed,src=GCPCredentials.java:60-65"`
	AuthUri                 string `json:"auth_uri" ak:"required,maxlen=256,trimmed,src=GCPCredentials.java:67-72"`
	TokenUri                string `json:"token_uri" ak:"required,maxlen=256,trimmed,src=GCPCredentials.java:74-79"`
	AuthProviderX509CertUrl string `json:"auth_provider_x509_cert_url" ak:"required,maxlen=256,trimmed,src=GCPCredentials.java:81-86"`
	ClientX509CertUrl       string `json:"client_x509_cert_url" ak:"required,maxlen=256,trimmed,src=GCPCredentials.java:89-94"`
}

type CredentialInputInfoblox struct {
	SharedSecret string `json:"sharedSecret" ak:"required,masked,maxlen=64,trimmed,src=InfobloxCredentials.java:25-28"`
}

type CredentialInputInfobloxGridMaster struct {
	UserName string `json:"userName" ak:"required,maxlen=128,trimmed,src=InfobloxGridMasterCredentials.java:25-29"`
	Password string `json:"password" ak:"required,masked,maxlen=256,trimmed,src=InfobloxGridMasterCredentials.java:31-35"`
}

type CredentialInputInfobloxInstance struct {
	Password string `json:"password" ak:"required,masked,maxlen=256,trimmed,src=InfobloxInstanceCredentials.java:25-29"`
}

type CredentialInputInfobloxJoinToken struct {
	JoinToken string `json:"joinToken" ak:"required,masked,maxlen=4096,trimmed,src=InfobloxJoinTokenCredentials.java:25-29"`
}

// CredentialInputKeyPair imports a public key. Without one the service
// generates a key pair and returns its private key in the create response
// (KeyPairCredentialService.java:56-82), which would put the private key in
// tool output, so the public key is required here.
type CredentialInputKeyPair struct {
	PublicKey string `json:"publicKey" ak:"required,maxlen=1024,src=KeyPairCredentials.java:25-26"`
}

type CredentialInputLdap struct {
	BindPassword   string `json:"bindPassword" ak:"required,masked,maxlen=64,trimmed,src=LDAPCredentials.java:20-23"`
	TlsCertificate string `json:"tlsCertificate" ak:"required,maxlen=4096,trimmed,src=LDAPCredentials.java:25-28"`
}

type CredentialInputMerakiSdwanInstance struct {
	AuthToken string `json:"authToken" ak:"required,masked,maxlen=256,trimmed,src=MerakiSDWANConnectorInstanceCredentials.java:22-25"`
}

type CredentialInputOciVcn struct {
	UserId      *string `json:"userId,omitempty" ak:"maxlen=256,trimmed,src=OCIVCNCredentials.java:20-22"`
	FingerPrint *string `json:"fingerPrint,omitempty" ak:"maxlen=256,trimmed,src=OCIVCNCredentials.java:24-26"`
	Key         *string `json:"key,omitempty" ak:"masked,maxlen=4096,src=OCIVCNCredentials.java:28-31"`
	PassPhrase  *string `json:"passPhrase,omitempty" ak:"masked"`
	TenantId    *string `json:"tenantId,omitempty" ak:"maxlen=256,trimmed,src=OCIVCNCredentials.java:36-39"`
}

type CredentialInputPan struct {
	LicenseKey *string `json:"licenseKey,omitempty" ak:"masked,maxlen=1024,trimmed,src=PANCredentials.java:28-31"`
	UserName   string  `json:"userName" ak:"required,enum=admin|akadmin,src=PANCredentials.java:33-37"`
	Password   string  `json:"password" ak:"required,masked,maxlen=256,trimmed,src=PANCredentials.java:39-45"`
}

type CredentialInputPanInstance struct {
	AuthKey  *string `json:"authKey,omitempty" ak:"masked,maxlen=256,trimmed,src=PANInstanceCredentials.java:23-27"`
	AuthCode *string `json:"authCode,omitempty" ak:"masked,maxlen=256,trimmed,src=PANInstanceCredentials.java:29-33"`
}

type CredentialInputPanMasterKey struct {
	MasterKey string `json:"masterKey" ak:"required,masked,maxlen=16,trimmed,src=PANMasterKeyCredentials.java:25-30"`
}

type CredentialInputPanRegistration struct {
	RegistrationPinId    *string `json:"registrationPinId,omitempty" ak:"maxlen=256,trimmed,src=PANRegistrationCredentials.java:19-22"`
	RegistrationPinValue *string `json:"registrationPinValue,omitempty" ak:"masked,maxlen=256,trimmed,src=PANRegistrationCredentials.java:24-27"`
}

type CredentialInputPrismaSdwanInstance struct {
	IonToken  string `json:"ionToken" ak:"required,masked,maxlen=256,src=PrismaSDWANConnectorInstanceCredentials.java:21-23"`
	IonSecret string `json:"ionSecret" ak:"required,masked,maxlen=256,src=PrismaSDWANConnectorInstanceCredentials.java:25-27"`
}

type CredentialInputVmwareSdwanInstance struct {
	ActivationCode string `json:"activationCode" ak:"required,masked,maxlen=40,charset=hyphen,src=VMWareSDWANConnectorInstanceCredentials.java:21-27"`
}

// checkAwsVpcCredential holds AWSVPCCredentialService.validateAwsCredentials
// (AWSVPCCredentialService.java:84-111): the fields of the other mode are
// refused, so a role credential never carries an access key.
func checkAwsVpcCredential(m map[string]any) error {
	set := func(k string) bool { s, _ := m[k].(string); return strings.TrimSpace(s) != "" }
	if m["type"] == "ROLE" {
		switch {
		case !set("ec2RoleArn"):
			return errors.New("ec2RoleArn is required when type is ROLE")
		case m["ec2AccessKey"] != nil || m["ec2SecretKey"] != nil:
			return errors.New("ec2AccessKey and ec2SecretKey are not accepted when type is ROLE")
		}
		return nil
	}
	switch {
	case !set("ec2AccessKey") || !set("ec2SecretKey"):
		return errors.New("ec2AccessKey and ec2SecretKey are required when type is ACCESS_KEY")
	case m["ec2RoleArn"] != nil:
		return errors.New("ec2RoleArn is not accepted when type is ACCESS_KEY")
	}
	return nil
}

// checkFortinetInstanceCredential holds FtntFWInstanceCredentialsValidator.java:22-41.
func checkFortinetInstanceCredential(m map[string]any) error {
	if m["licenseType"] != "BRING_YOUR_OWN" {
		return nil
	}
	if m["scheme"] == "POINT_BASED" {
		if s, _ := m["flexToken"].(string); s == "" {
			return errors.New("flexToken is required when licenseType is BRING_YOUR_OWN and scheme is POINT_BASED")
		}
		return nil
	}
	if s, _ := m["licenseKey"].(string); s == "" {
		return errors.New("licenseKey is required when licenseType is BRING_YOUR_OWN and scheme is TERM_BASED")
	}
	return nil
}

// checkFortinetSdwanCredential holds FtntSDWANConnectorInstanceCredentialsValidator.java:31-36.
func checkFortinetSdwanCredential(m map[string]any) error {
	if s, _ := m["licenseKey"].(string); m["licenseType"] == "BRING_YOUR_OWN" && s == "" {
		return errors.New("licenseKey is required when licenseType is BRING_YOUR_OWN")
	}
	return nil
}

// CredentialHeader holds the fields of a credential create or update next
// to the credentials object (NamedCredentials.java:27-50). Expires is in
// epoch seconds and must lie in the future (TimeExpiryValidator.java).
type CredentialHeader struct {
	Name        string  `json:"name" ak:"required,maxlen=256,charset=name,trimmed,src=NamedCredentials.java:29-33"`
	Description *string `json:"description,omitempty" ak:"maxlen=512,charset=name,trimmed,src=NamedCredentials.java:45-48"`
	Expires     *int64  `json:"expires,omitempty"`
}

// CredentialWrite is the request of a credential create or update.
// Credentials is the JSON object of the type's CredentialInput struct.
type CredentialWrite struct {
	CredentialHeader
	Credentials json.RawMessage `json:"credentials"`
}

// Credential is the projection of a stored credential that leaves the
// client: plainTextAttributes, which carry AWS access key ids and role ARNs,
// Google Cloud project and client ids and Azure ids, are never decoded.
type Credential struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// Type is the CredentialKind type, or the service's own type name for a
	// type the write functions do not accept.
	Type        string `json:"type"`
	SubType     string `json:"subType,omitempty"`
	Description string `json:"description,omitempty"`
	Expires     *int64 `json:"expires,omitempty"`
	// CreatedAt is set by the metadata reads only, in epoch milliseconds. The
	// service sets it again on every update (AbstractBaseCredentialService.java:252-254),
	// so it tells a credential whose secret was replaced from the earlier one.
	CreatedAt int64 `json:"-"`
}

// CredentialUse is one object of the tenant network that references a credential.
type CredentialUse struct {
	Name       string `json:"name"`
	EntityType string `json:"entityType,omitempty"`
	Cxp        string `json:"cxp,omitempty"`
	Segments   string `json:"segments,omitempty"`
	Group      string `json:"groupName,omitempty"`
}

// credentialNotFound is the service's NotFoundException (404 AK000003).
var credentialNotFound = []Signature{{Status: 404, Code: "AK000003"}}

// classifyCredential sets the kind of a credentials service error.
func classifyCredential(method string, err error) error {
	var ae *APIError
	if !errors.As(err, &ae) || ae.kind != nil {
		return err
	}
	switch {
	case ae.matches(credentialNotFound):
		ae.kind = ErrNotFound
	case method == "DELETE" && ae.Status == 409:
		// "Credential '<name>' with id '<id>' is still being used"
		// (AbstractBaseCredentialService.java:550-553).
		ae.kind = ErrInUse
	case (method == "POST" || method == "PUT") && ae.Status == 400 && ae.hasFieldError("constraint.notunique", ""):
		ae.kind = ErrDuplicate
	}
	return err
}

func (ac *AlkiraClient) credentialsURI(parts ...string) string {
	uri := ac.URI + "/credentials"
	for _, p := range parts {
		uri += "/" + pathSegment(p)
	}
	return uri
}

func credentialType(enum string) string {
	if k, ok := credentialKindByEnum(enum); ok {
		return k.Type
	}
	// The other types spell the path as the enum name in lower case with
	// hyphens (SPLUNK_HEC_TOKEN is splunk-hec-token).
	return strings.ReplaceAll(strings.ToLower(enum), "_", "-")
}

// CredentialList reads GET /credentials, every credential of the tenant
// the caller may list, projected to Credential.
func (ac *AlkiraClient) CredentialList(ctx context.Context) ([]Credential, error) {
	ctx, cancel := withWriteDeadline(ctx)
	defer cancel()
	raw, err := ac.doGet(ctx, ac.credentialsURI())
	if err != nil {
		return nil, err
	}
	var rows []struct {
		ID          string `json:"credentialId"`
		Name        string `json:"name"`
		Type        string `json:"credentialType"`
		SubType     string `json:"subType"`
		Description string `json:"description"`
		Expires     *int64 `json:"expires"`
	}
	if err := json.Unmarshal(raw, &rows); err != nil {
		return nil, fmt.Errorf("GET %s: %w", ac.credentialsURI(), err)
	}
	out := make([]Credential, 0, len(rows))
	for _, r := range rows {
		out = append(out, Credential{ID: r.ID, Name: r.Name, Type: credentialType(r.Type), SubType: r.SubType, Description: r.Description, Expires: r.Expires})
	}
	return out, nil
}

// CredentialFind returns the listed credential with id, or ErrNotFound.
func (ac *AlkiraClient) CredentialFind(ctx context.Context, id string) (*Credential, error) {
	all, err := ac.CredentialList(ctx)
	if err != nil {
		return nil, err
	}
	for i := range all {
		if all[i].ID == id {
			return &all[i], nil
		}
	}
	return nil, fmt.Errorf("credential id %s: %w", id, ErrNotFound)
}

// CredentialMeta reads GET /credentials/{type}/meta/{id}. An id of another
// type answers ErrNotFound.
func (ac *AlkiraClient) CredentialMeta(ctx context.Context, ctype, id string) (*Credential, error) {
	k, ok := CredentialKindOf(ctype)
	if !ok {
		return nil, fmt.Errorf("%w: unknown credential type %q", ErrInvalidInput, ctype)
	}
	ctx, cancel := withWriteDeadline(ctx)
	defer cancel()
	raw, err := ac.doGet(ctx, ac.credentialsURI(k.Type, "meta", id))
	if err != nil {
		return nil, classifyCredential("GET", err)
	}
	return decodeMeta(raw, k.Type)
}

// decodeMeta reads a Metadata body (Metadata.java:24-34) without its
// plainTextAttributes.
func decodeMeta(raw []byte, ctype string) (*Credential, error) {
	var m struct {
		ID          string `json:"id"`
		Name        string `json:"name"`
		Type        string `json:"type"`
		Description string `json:"description"`
		Expires     *int64 `json:"expires"`
		CreatedAt   int64  `json:"createdAt"`
	}
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, fmt.Errorf("credential metadata: %w", err)
	}
	// Metadata.type is the subtype where the service sets it (toMetadata).
	return &Credential{ID: m.ID, Name: m.Name, Type: ctype, SubType: m.Type, Description: m.Description, Expires: m.Expires, CreatedAt: m.CreatedAt}, nil
}

// CredentialUses reads GET /tenantnetworks/{id}/credentials: per credential
// id, the connectors, services and other objects of the tenant network that
// reference it. TPS serves it from a cache of the network, so a change made
// moments ago may not show yet.
func (ac *AlkiraClient) CredentialUses(ctx context.Context) (map[string][]CredentialUse, error) {
	ctx, cancel := withWriteDeadline(ctx)
	defer cancel()
	raw, err := ac.doGet(ctx, ac.URI+"/tenantnetworks/"+pathSegment(ac.TenantNetworkId)+"/credentials")
	if err != nil {
		return nil, err
	}
	var rows []struct {
		ID       string          `json:"credentialId"`
		Instance []CredentialUse `json:"instance"`
	}
	if err := json.Unmarshal(raw, &rows); err != nil {
		return nil, fmt.Errorf("credential uses: %w", err)
	}
	out := map[string][]CredentialUse{}
	for _, r := range rows {
		out[r.ID] = append(out[r.ID], r.Instance...)
	}
	return out, nil
}

// credentialBody validates w for kind k and returns the request body. The
// credentials object is decoded into the type's struct, checked against its
// tags and cross-field rule, and sent with its defaults applied.
func credentialBody(k CredentialKind, w CredentialWrite) ([]byte, error) {
	if err := validateValue(mustRules[CredentialHeader](), reflect.ValueOf(w.CredentialHeader), false, ""); err != nil {
		return nil, err
	}
	if k.ExpiresRequired() && w.Expires == nil {
		return nil, fmt.Errorf("%w: expires is required for credential type %s", ErrInvalidInput, k.Type)
	}
	if len(bytes.TrimSpace(w.Credentials)) == 0 || bytes.Equal(bytes.TrimSpace(w.Credentials), []byte("null")) {
		return nil, fmt.Errorf("%w: credentials is required", ErrInvalidInput)
	}
	rules, err := k.Rules()
	if err != nil {
		return nil, err
	}
	obj := reflect.New(k.model)
	dec := json.NewDecoder(bytes.NewReader(w.Credentials))
	dec.DisallowUnknownFields()
	if err := dec.Decode(obj.Interface()); err != nil {
		return nil, fmt.Errorf("%w: credentials of type %s: %v", ErrInvalidInput, k.Type, err)
	}
	if err := validateValue(rules, obj, false, "credentials."); err != nil {
		return nil, err
	}
	typed, err := json.Marshal(obj.Interface())
	if err != nil {
		return nil, err
	}
	m, err := decodeObject(typed)
	if err != nil {
		return nil, err
	}
	fillDefaults(rules, m, nil)
	if k.check != nil {
		if err := k.check(m); err != nil {
			return nil, fmt.Errorf("%w: credentials: %v", ErrInvalidInput, err)
		}
	}
	body := map[string]any{"name": w.Name, "credentials": m}
	if w.Description != nil {
		body["description"] = *w.Description
	}
	if w.Expires != nil {
		body["expires"] = *w.Expires
	}
	return json.Marshal(body)
}

func mustRules[T any]() []FieldRule {
	r, err := FieldRules[T]()
	if err != nil {
		panic(err)
	}
	return r
}

// credentialByName returns the credential of type k named name, or nil. The
// metadata list also holds the credentials Alkira shares with every tenant
// and does not say who owns a row, so a name Alkira uses counts as taken,
// although the service would accept it.
func (ac *AlkiraClient) credentialByName(ctx context.Context, k CredentialKind, name string) (*Credential, error) {
	raw, err := ac.doGet(ctx, ac.credentialsURI(k.Type, "meta"))
	if err != nil {
		return nil, err
	}
	var rows []json.RawMessage
	if err := json.Unmarshal(raw, &rows); err != nil {
		return nil, fmt.Errorf("credential metadata: %w", err)
	}
	for _, r := range rows {
		c, err := decodeMeta(r, k.Type)
		if err == nil && c.Name == name {
			return c, nil
		}
	}
	return nil, nil
}

// CredentialCreate stores a new credential of type ctype. It refuses, with
// no write request, a name the type already holds (names are unique per
// type, AbstractBaseCredentialService.java:132-137). The credential takes
// effect at once; nothing is provisioned. On a lost response the name lookup
// settles the outcome (*OutcomeError).
func (ac *AlkiraClient) CredentialCreate(ctx context.Context, ctype string, w CredentialWrite) (*WriteResult, error) {
	start := time.Now()
	k, ok := CredentialKindOf(ctype)
	if !ok {
		return nil, fmt.Errorf("%w: unknown credential type %q", ErrInvalidInput, ctype)
	}
	body, err := credentialBody(k, w)
	if err != nil {
		return nil, err
	}
	ctx, cancel := withWriteDeadline(ctx)
	defer cancel()
	if _, err := ac.WriteFeatures(ctx); err != nil {
		return nil, err
	}
	dup, err := ac.credentialByName(ctx, k, w.Name)
	if err != nil {
		return nil, fmt.Errorf("duplicate check: %w", err)
	}
	if dup != nil {
		return nil, &DuplicateError{Key: "name", Value: w.Name, ID: dup.ID}
	}
	if err := checkBudget(ctx, start); err != nil {
		return nil, err
	}
	res, err := ac.doWrite(ctx, "POST", ac.credentialsURI(k.Type), body)
	if err != nil {
		if !lostResponse(err, "POST") {
			return nil, classifyCredential("POST", err)
		}
		oe := &OutcomeError{Method: "POST", Outcome: OutcomeMayStillBeCreated, Err: err}
		cctx, ccancel := confirmContext(ctx)
		defer ccancel()
		if c, lerr := ac.credentialByName(cctx, k, w.Name); lerr != nil {
			oe.Outcome = OutcomeUnknown
		} else if c != nil {
			oe.Outcome, oe.ID = OutcomeCreated, c.ID
			return &WriteResult{ID: c.ID, RequestID: requestIdOf(err), Saved: true}, oe
		}
		return nil, oe
	}
	res.Saved = true
	res.ID = idOf(res.Body)
	return res, nil
}

// credentialOptional lists, per type, the optional fields an update may leave
// out: those the service copies from the stored credential
// (PANCredentialService, PANInstanceCredentialService, FtntFWCredentialService),
// and those of a mode, which the type's check enforces.
var credentialOptional = map[string][]string{
	"awsvpc":                        {"type", "ec2AccessKey", "ec2SecretKey", "ec2RoleArn"},
	"ftnt-sdwan-connector-instance": {"licenseKey"},
	"ftntfw":                        {"alkiraAdminPassword"},
	"ftntfw-instance":               {"licenseKey", "flexToken", "scheme"},
	"pan":                           {"licenseKey"},
	"paninstance":                   {"authCode"},
}

// refuseOmitted refuses update credentials that leave out an optional field:
// the service would erase its stored value, or reset it to the default, and
// no read shows it. An explicit null says the credential has none, except for
// a field with a default, which null resets as well.
func refuseOmitted(k CredentialKind, creds json.RawMessage) error {
	rules, err := k.Rules()
	if err != nil {
		return err
	}
	m, err := decodeObject(creds)
	if err != nil {
		return fmt.Errorf("%w: credentials: %v", ErrInvalidInput, err)
	}
	var missing, resets []string
	for _, r := range rules {
		if v, set := m[r.Name]; r.Required || slices.Contains(credentialOptional[k.Type], r.Name) || set && (v != nil || !r.HasDefault) {
			continue
		}
		missing = append(missing, r.Name)
		if r.HasDefault {
			resets = append(resets, fmt.Sprintf("null resets %s to %s", r.Name, r.Default))
		}
	}
	if missing == nil {
		return nil
	}
	send := "send the value"
	if len(missing) > len(resets) {
		send += ", or null when the credential has none"
	}
	if resets != nil {
		send += " (" + strings.Join(resets, ", ") + ")"
	}
	return fmt.Errorf("%w: credentials: an update replaces the stored credential whole, so leaving out %s would erase or reset any stored value; %s",
		ErrInvalidInput, strings.Join(missing, ", "), send)
}

// CredentialUpdate replaces credential id of type ctype with w. The service
// stores the PUT body whole, so w carries every field of the credential,
// secrets included: an optional field left out is refused unless the service
// keeps its stored value. An empty name, and a nil description or expiry, are
// sent with the stored values. It refuses, before any request, a type the
// backend does not update (ErrUpdateUnsupported). WriteResult.Previous holds
// the stored metadata as JSON.
func (ac *AlkiraClient) CredentialUpdate(ctx context.Context, ctype, id string, w CredentialWrite) (*WriteResult, error) {
	start := time.Now()
	k, ok := CredentialKindOf(ctype)
	if !ok {
		return nil, fmt.Errorf("%w: unknown credential type %q", ErrInvalidInput, ctype)
	}
	if !k.Update {
		return nil, fmt.Errorf("%w: %s", ErrUpdateUnsupported, k.Type)
	}
	ctx, cancel := withWriteDeadline(ctx)
	defer cancel()
	if _, err := ac.WriteFeatures(ctx); err != nil {
		return nil, err
	}
	raw, err := ac.doGet(ctx, ac.credentialsURI(k.Type, "meta", id))
	if err != nil {
		return nil, classifyCredential("GET", err)
	}
	stored, err := decodeMeta(raw, k.Type)
	if err != nil {
		return nil, err
	}
	if w.Name == "" {
		w.Name = stored.Name
	}
	if w.Description == nil && stored.Description != "" {
		w.Description = &stored.Description
	}
	if w.Expires == nil {
		// The service refuses an expiry in the past (TimeExpiryValidator.java:18-27).
		if stored.Expires != nil && *stored.Expires <= time.Now().Unix() {
			return nil, fmt.Errorf("%w: the stored expires, %s, has passed, and the backend refuses a past expiry: send a new expires",
				ErrInvalidInput, time.Unix(*stored.Expires, 0).UTC().Format(time.RFC3339))
		}
		w.Expires = stored.Expires
	}
	body, err := credentialBody(k, w)
	if err != nil {
		return nil, err
	}
	if err := refuseOmitted(k, w.Credentials); err != nil {
		return nil, err
	}
	if w.Name != stored.Name {
		dup, err := ac.credentialByName(ctx, k, w.Name)
		if err != nil {
			return nil, fmt.Errorf("duplicate check: %w", err)
		}
		if dup != nil && dup.ID != id {
			return nil, &DuplicateError{Key: "name", Value: w.Name, ID: dup.ID}
		}
	}
	prev, _ := json.Marshal(stored)
	if err := checkBudget(ctx, start); err != nil {
		return nil, err
	}
	res, err := ac.doWrite(ctx, "PUT", ac.credentialsURI(k.Type, id), body)
	if err != nil {
		if lostResponse(err, "PUT") {
			return nil, &OutcomeError{Method: "PUT", ID: id, Outcome: OutcomeUnknown, Previous: prev, Err: err}
		}
		return nil, classifyCredential("PUT", err)
	}
	res.Saved = true
	res.ID = id
	res.Previous = prev
	return res, nil
}

// CredentialDelete deletes credential id of type ctype. The service answers
// 409 (ErrInUse) for a type that is not single-use while anything
// references it; a single-use type answers 200 and keeps the credential, so
// the result is confirmed by a metadata read: WriteResult.Unchanged reports
// a credential that still exists after the DELETE, and a read that fails
// leaves the outcome unknown (*OutcomeError). A DELETE answered with not
// found is a result with that status, confirmed in the same way: the service
// answers it for a credential Alkira shares with every tenant, which the
// reads return and no tenant can delete.
func (ac *AlkiraClient) CredentialDelete(ctx context.Context, ctype, id string) (*WriteResult, error) {
	k, ok := CredentialKindOf(ctype)
	if !ok {
		return nil, fmt.Errorf("%w: unknown credential type %q", ErrInvalidInput, ctype)
	}
	ctx, cancel := withWriteDeadline(ctx)
	defer cancel()
	if _, err := ac.WriteFeatures(ctx); err != nil {
		return nil, err
	}
	res, err := ac.doWrite(ctx, "DELETE", ac.credentialsURI(k.Type, id), nil)
	if err != nil {
		err = classifyCredential("DELETE", err)
		if lostResponse(err, "DELETE") {
			oe := &OutcomeError{Method: "DELETE", ID: id, Outcome: OutcomeUnknown, Err: err}
			cctx, ccancel := confirmContext(ctx)
			defer ccancel()
			if c, gerr := ac.CredentialMeta(cctx, k.Type, id); errors.Is(gerr, ErrNotFound) {
				oe.Outcome = OutcomeDeleted
			} else if gerr == nil {
				oe.Current, _ = json.Marshal(c)
			}
			return nil, oe
		}
		var ae *APIError
		if !errors.Is(err, ErrNotFound) || !errors.As(err, &ae) {
			return nil, err
		}
		res = &WriteResult{Status: ae.Status, RequestID: ae.RequestID}
	}
	cctx, ccancel := confirmContext(ctx)
	defer ccancel()
	switch _, gerr := ac.CredentialMeta(cctx, k.Type, id); {
	case gerr == nil:
		res.Unchanged = true
	case !errors.Is(gerr, ErrNotFound):
		return nil, &OutcomeError{Method: "DELETE", ID: id, Outcome: OutcomeUnknown, Err: fmt.Errorf("the DELETE was answered with status %d, but the read that confirms it failed: %w", res.Status, gerr)}
	}
	return res, nil
}
