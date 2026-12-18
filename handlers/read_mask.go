package handlers

import (
	"bytes"
	"encoding/json"
	"strings"
)

// PreSharedKeys lists the JSON keys of the pre-shared keys that read tool
// output masks: IPsec site keys, advanced IPsec tunnel keys, the Versa
// SD-WAN shared keys and the Zscaler key. Keys match without regard to case.
var PreSharedKeys = []string{"presharedKeys", "preSharedKey", "localPublicSharedKey", "remotePublicSharedKey"}

// BGPAuthKeys lists the JSON keys of the BGP passwords that read tool output
// masks: the IPsec, advanced IPsec, Direct Connect and GCP Interconnect BGP
// keys.
var BGPAuthKeys = []string{"bgpAuthKey", "bgpAuthKeyAlkira"}

// unreadable replaces a read body that cannot be decoded as JSON, so a key
// in it cannot reach the output unmasked.
const unreadable = "(the response could not be read as JSON, so it is not shown: it may hold pre-shared keys)"

// payloadTooLarge is the text client-go returns in place of a read body over
// its size limit.
const payloadTooLarge = "{Payload too large. Please try other APIs}"

// MaskRead returns the JSON body of a read tool with the value of every key
// in keys replaced by Masked, at any depth. A null value stays null. A body
// that is not JSON is replaced whole, except payloadTooLarge.
func MaskRead(body string, keys ...string) string {
	return maskRead(body, keys, nil)
}

// maskRead is MaskRead that also masks the URL password of every string
// value of a key in urlKeys.
func maskRead(body string, keys, urlKeys []string) string {
	if body == payloadTooLarge {
		return body
	}
	dec := json.NewDecoder(strings.NewReader(body))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil || dec.More() {
		return unreadable
	}
	maskKeys(v, lowerSet(keys))
	maskURLKeys(v, lowerSet(urlKeys))
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return unreadable
	}
	return strings.TrimSuffix(buf.String(), "\n")
}

func maskKeys(v any, keys map[string]bool) {
	switch t := v.(type) {
	case map[string]any:
		for k, e := range t {
			if e != nil && keys[strings.ToLower(k)] {
				t[k] = Masked
				continue
			}
			maskKeys(e, keys)
		}
	case []any:
		for _, e := range t {
			maskKeys(e, keys)
		}
	}
}
