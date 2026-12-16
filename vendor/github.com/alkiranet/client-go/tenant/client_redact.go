// Copyright (C) 2026 Alkira Inc. All Rights Reserved.

package tenant

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"html"
	"log/slog"
	"maps"
	"net/url"
	"os"
	"regexp"
	"slices"
	"strings"
	"sync"
)

const redacted = "[REDACTED]"

// redactAuthorization keeps the scheme of an Authorization value and hides the credential.
func redactAuthorization(v string) string {
	if v == "" {
		return ""
	}
	if scheme, _, ok := strings.Cut(v, " "); ok {
		return scheme + " " + redacted
	}
	return redacted
}

func redactSecret(v string) string {
	if v == "" {
		return ""
	}
	return redacted
}

// String formats the client with Authorization and ApiKey redacted. The value
// receiver makes fmt redact both AlkiraClient and *AlkiraClient.
func (ac AlkiraClient) String() string {
	return fmt.Sprintf("AlkiraClient{URI:%s TenantNetworkId:%s HostHeader:%s Authorization:%s ApiKey:%s MaxToken:%d Compression:%s}",
		ac.URI, ac.TenantNetworkId, ac.HostHeader, redactAuthorization(ac.Authorization), redactSecret(ac.ApiKey),
		ac.MaxToken, ac.Compression)
}

// GoString implements fmt.GoStringer so %#v is redacted as well.
func (ac AlkiraClient) GoString() string {
	return fmt.Sprintf("tenant.AlkiraClient{URI:%q, TenantNetworkId:%q, HostHeader:%q, Authorization:%q, ApiKey:%q, MaxToken:%d, Compression:%q}",
		ac.URI, ac.TenantNetworkId, ac.HostHeader, redactAuthorization(ac.Authorization), redactSecret(ac.ApiKey),
		ac.MaxToken, ac.Compression)
}

// LogValue implements slog.LogValuer with Authorization and ApiKey redacted.
func (ac AlkiraClient) LogValue() slog.Value {
	return slog.GroupValue(
		slog.String("uri", ac.URI),
		slog.String("tenantNetworkId", ac.TenantNetworkId),
		slog.String("hostHeader", ac.HostHeader),
		slog.String("authorization", redactAuthorization(ac.Authorization)),
		slog.String("apiKey", redactSecret(ac.ApiKey)),
		slog.Int("maxToken", ac.MaxToken),
		slog.String("compression", ac.Compression),
	)
}

// secretKeys holds, lower-cased, the JSON keys whose values DEBUG logs
// replace, matched without regard to case (TPS spells presharedKey both
// ways): the
// credential and inline secret fields of the write API, plus every field
// tagged ak:"secret" or ak:"masked" on a type passed to FieldRules, except
// plainIdentifiers.
var secretKeys sync.Map

// plainIdentifiers are the masked credential fields, lower-cased, that hold an
// account identifier and no secret (@PlainText in AWSVPCCredentials,
// AzureVNETCredentials, GCPCredentials and BluecatBddsInstanceLicenseCredentials
// of credentials-java). DEBUG logs show them: tenantId is also the Alkira
// tenant id of most bodies.
var plainIdentifiers = map[string]bool{
	"subscriptionid": true, "tenantid": true, "applicationid": true,
	"clientid": true, "client_id": true, "project_id": true, "ec2rolearn": true,
}

func init() {
	for _, k := range []string{
		// Credential payloads.
		"ec2SecretKey", "ec2ExternalId", "secretKey", "private_key", "private_key_id", "key",
		"adminPassword", "sicKey", "password", "fmcRegistrationKey", "alkiraAdminPassword",
		"licenseKey", "ionToken", "ionSecret", "authToken", "sharedSecret", "joinToken",
		"activationKey", "configData", "privateKey", "bindPassword", "authKey", "authCode",
		"registrationKey", "masterKey", "registrationPinValue", "activationCode",
		"bgpAuthenticationKey", "accountKey", "apiKey", "plainTextAttributes",
		// Secrets carried inline in resource bodies.
		"presharedKeys", "preSharedKey", "localAuthValue", "remoteAuthValue",
		"bgpAuthKeyAlkira", "bgpAuthKey", "localPublicSharedKey", "remotePublicSharedKey",
		"awsBgpAuthKey", "underlayBgpAuthKey", "customerSecret", "gcpBgpAuthKey", "akAdminPassword",
	} {
		secretKeys.Store(strings.ToLower(k), true)
	}
}

// redactBody returns body for logging with the value of every secret key
// replaced, at any depth, and every occurrence of secrets, the values of
// submittedSecrets, which a response can repeat under any key or in a message.
// A body that is not JSON is replaced whole when it mentions a secret key. It
// returns "" unless AK_LOG is DEBUG, the only level that logs bodies, so other
// levels skip the parse.
func redactBody(body []byte, secrets ...string) string {
	if len(body) == 0 || os.Getenv("AK_LOG") != "DEBUG" {
		return ""
	}
	pairs := make([]string, 0, 2*len(secrets))
	for _, secret := range secrets {
		if len(secret) >= minScrubLen {
			pairs = append(pairs, secret, redacted)
		}
	}
	hide := strings.NewReplacer(pairs...)
	var out string
	var v any
	if err := json.Unmarshal(body, &v); err != nil {
		found := false
		lower := bytes.ToLower(body)
		secretKeys.Range(func(k, _ any) bool {
			found = bytes.Contains(lower, []byte(k.(string)))
			return !found
		})
		if found {
			return redacted
		}
		out = maskURLPassword(hide.Replace(string(body)))
	} else {
		b, err := json.Marshal(redactValue(v, hide))
		if err != nil {
			return redacted
		}
		out = hide.Replace(string(b))
	}
	for _, secret := range secrets {
		if len(secret) < minScrubLen && strings.Contains(out, secret) {
			return redacted
		}
	}
	return out
}

// minScrubLen is the shortest secret replaced in place. A response that
// contains a shorter one is withheld whole: replacing every "a" would both
// garble the log and show what the secret is.
const minScrubLen = 4

// submittedSecrets returns the secret values of a request body, the passwords
// of its URLs included, in the forms a response can repeat them: as sent,
// trimmed, without the scheme of an Authorization value, and URL, HTML or JSON
// escaped. The longest comes first, so that a form inside another is not
// replaced alone. It returns nil unless AK_LOG is DEBUG.
func submittedSecrets(body []byte) []string {
	var v any
	if os.Getenv("AK_LOG") != "DEBUG" || json.Unmarshal(body, &v) != nil {
		return nil
	}
	seen := map[string]bool{}
	add := func(s string) {
		forms := []string{s, strings.TrimSpace(s), url.QueryEscape(s), url.PathEscape(s), html.EscapeString(s)}
		if _, credential, ok := strings.Cut(s, " "); ok && len(credential) >= minScrubLen {
			forms = append(forms, credential)
		}
		if decoded, err := url.PathUnescape(s); err == nil {
			forms = append(forms, decoded)
		}
		// Twice: a message can quote a JSON body, which the response escapes again.
		for range 2 {
			for _, f := range slices.Clone(forms) {
				forms = append(forms, jsonEscape(f, true), jsonEscape(f, false))
			}
		}
		for _, f := range forms {
			if f != "" {
				seen[f] = true
			}
		}
	}
	var walk func(v any, secret bool)
	walk = func(v any, secret bool) {
		switch t := v.(type) {
		case map[string]any:
			for k, e := range t {
				_, ok := secretKeys.Load(strings.ToLower(k))
				walk(e, secret || ok)
			}
		case []any:
			for _, e := range t {
				walk(e, secret)
			}
		case string:
			if secret {
				add(t)
			} else if from, to, ok := urlPassword(t); ok {
				add(t[from:to])
			}
		}
	}
	walk(v, false)
	return slices.SortedFunc(maps.Keys(seen), func(a, b string) int { return len(b) - len(a) })
}

// jsonEscape returns s as it stands between the quotes of a JSON string.
func jsonEscape(s string, escapeHTML bool) string {
	var b strings.Builder
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(escapeHTML)
	_ = enc.Encode(s)
	return strings.TrimSuffix(b.String()[1:], "\"\n")
}

type submittedSecretsKey struct{}

// withSubmittedSecrets makes the GETs under ctx hide the secrets of body in DEBUG logs.
func withSubmittedSecrets(ctx context.Context, body []byte) context.Context {
	return context.WithValue(ctx, submittedSecretsKey{}, submittedSecrets(body))
}

func secretsFrom(ctx context.Context) []string {
	secrets, _ := ctx.Value(submittedSecretsKey{}).([]string)
	return secrets
}

// redactValue hides secrets in each string before the URL mask, which would
// otherwise cut a secret holding a : and an @ and leave its ends.
func redactValue(v any, hide *strings.Replacer) any {
	switch t := v.(type) {
	case map[string]any:
		for k, e := range t {
			if _, ok := secretKeys.Load(strings.ToLower(k)); ok && e != nil {
				t[k] = redacted
				continue
			}
			t[k] = redactValue(e, hide)
		}
	case []any:
		for i, e := range t {
			t[i] = redactValue(e, hide)
		}
	case string:
		return maskURLPassword(hide.Replace(t))
	}
	return v
}

var urlScheme = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9+.-]*://`)

// maskURLPassword returns s with the password of a URL userinfo shown as
// "****". Values such as a health probe uri carry the credential inside the
// URL, under a key that is not secret.
func maskURLPassword(s string) string {
	from, to, ok := urlPassword(s)
	if !ok {
		return s
	}
	return s[:from] + "****" + s[to:]
}

// urlPassword returns the bounds of the password in s: from the first : after
// a leading scheme:// to the last @. url.Parse ends the userinfo at an
// unescaped / ? or #, so a password holding one would show. A : and @ outside
// the userinfo, as in a port and a path, mask too much rather than too little.
func urlPassword(s string) (from, to int, ok bool) {
	start := len(urlScheme.FindString(s))
	to = strings.LastIndex(s, "@")
	if to < start {
		return 0, 0, false
	}
	colon := strings.Index(s[start:to], ":")
	return start + colon + 1, to, colon >= 0
}
