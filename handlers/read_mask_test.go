package handlers

import "testing"

func TestMaskRead(t *testing.T) {
	for in, want := range map[string]string{
		`{"id":1,"sites":[{"presharedKeys":["a","b"],"name":"s"}]}`:       `{"id":1,"sites":[{"name":"s","presharedKeys":"***"}]}`,
		`[{"ipsecConfiguration":{"PreSharedKey":"k"}},{"x":null}]`:        `[{"ipsecConfiguration":{"PreSharedKey":"***"}},{"x":null}]`,
		`{"preSharedKey":null,"remoteAuthValue":"r","id":12345678901234}`: `{"id":12345678901234,"preSharedKey":null,"remoteAuthValue":"r"}`,
		`data[1]{id}: 1`:  unreadable,
		`{"a":1} {"b":2}`: unreadable,
		"{Payload too large. Please try other APIs}": "{Payload too large. Please try other APIs}",
	} {
		if got := MaskRead(in, PreSharedKeys...); got != want {
			t.Errorf("%s:\n got %s\nwant %s", in, got, want)
		}
	}
}
