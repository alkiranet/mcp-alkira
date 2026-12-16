package handlers

import (
	"slices"
	"strings"
	"testing"
)

func TestMaskURLPassword(t *testing.T) {
	for in, want := range map[string]string{
		"https://user:pw@host/path":                     "https://user:****@host/path",
		"https://user:pw@host:8443/path?q=1#f":          "https://user:****@host:8443/path?q=1#f",
		"https://user@host/path":                        "https://user@host/path",
		"https://host/path":                             "https://host/path",
		"https://:pw@host/path":                         "https://:****@host/path",
		"https://user:p%40ss%2Fw%3Ard@host/path":        "https://user:****@host/path",
		"https://user:p@ss w%zz@host/path":              "https://user:****@host/path",
		"https://user:p@ss@host/path":                   "https://user:****@host/path",
		"http://user:pa$$:w*rd&!@host/health":           "http://user:****@host/health",
		"not a url at all":                              "not a url at all",
		"%zz":                                           "%zz",
		"":                                              "",
		"https://user:secret@host/p@th%zz":              "https://user:****@th%zz",
		"https://u:12#w@h/p":                            "https://u:****@h/p",
		"https://user:p@ss/word99@host":                 "https://user:****@host",
		"https://user:p@ss?word99@host/p":               "https://user:****@host/p",
		"u:pw@h/p":                                      "u:****@h/p",
		"host:8443/path":                                "host:8443/path",
		"mailto me: a@b":                                "mailto me:****@b",
		"https://me@corp.com:12/34ss@host":              "https://me@corp.com:****@host",
		"u:pa ss@host/p":                                "u:****@host/p",
		"u:pa://ss@host":                                "u:****@host",
		"https://user@host.example/path":                "https://user@host.example/path",
		"ssh://git@host:22/p":                           "ssh://git@host:22/p",
		"https://user:pw@[2001:db8::1]:443/health?x=yz": "https://user:****@[2001:db8::1]:443/health?x=yz",
	} {
		if got := MaskURLPassword(in); got != want {
			t.Errorf("MaskURLPassword(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestMaskReadURL(t *testing.T) {
	body := `{"data":[{"parameters":{"uri":"https://u:pw@h/p","headers":{"Authorization":"t"}}},{"parameters":{"URI":"https://h/p"}},{"parameters":{"uri":null}}]}`
	want := `{"data":[{"parameters":{"headers":"***","uri":"https://u:****@h/p"}},{"parameters":{"URI":"https://h/p"}},{"parameters":{"uri":null}}]}`
	if got := maskRead(body, []string{"headers"}, []string{"uri"}); got != want {
		t.Fatalf("got  %s\nwant %s", got, want)
	}
	if got := maskRead("not json https://u:pw@h", nil, []string{"uri"}); got != unreadable {
		t.Fatalf("got %s", got)
	}
}

// Backend text can echo the URL as sent, its password alone, or either one
// escaped inside a JSON string.
func TestRedactionURL(t *testing.T) {
	const uri = `https://probe:p%40ss&"w<rd@host/path`
	var r redaction
	r = r.addURL(uri)
	r = r.addURL("https://host/no-password")
	r = r.addURL("https://user@host/no-password")
	for in, want := range map[string]string{
		"bad uri " + uri:                                           "bad uri https://probe:****@host/path",
		"bad uri " + jsonEscaped(uri, true):                        "bad uri " + jsonEscaped("https://probe:****@host/path", true),
		"bad uri " + jsonEscaped(uri, false):                       "bad uri " + jsonEscaped("https://probe:****@host/path", false),
		`password p@ss&"w<rd refused`:                              "password **** refused",
		`password p%40ss&"w<rd refused`:                            "password **** refused",
		"password " + jsonEscaped(`p@ss&"w<rd`, true) + " refused": "password **** refused",
		"https://user@host/no-password is down":                    "https://user@host/no-password is down",
	} {
		if got := r.mask(in); got != want {
			t.Errorf("mask(%q) = %q, want %q", in, got, want)
		}
	}
	for _, s := range r.subs {
		if strings.Contains(s[0], "no-password") {
			t.Errorf("substitution for a URL with no password: %v", s)
		}
	}
}

// A password url.Parse does not see is redacted from backend text and refused
// as a mask like any other.
func TestURLPasswordUnparsed(t *testing.T) {
	for _, c := range [][3]string{{"https://u:12#w@h/p", "12#w", "https://u:****@h/p"}, {"u:pw1@h/p", "pw1", "u:****@h/p"},
		{"https://u:p@ss/word99@h", "p@ss/word99", "https://u:****@h"}, {"https://u:pw1@h/p", "pw1", "https://u:****@h/p@q"},
		{"https://me@corp.com:12/34ss@host", "12/34ss", "https://me@corp.com:****@host"}, {"u:pa ss@host/p", "pa ss", "u:****@host/p"},
		{"u:pa://ss@host", "pa://ss", "u:****@host"}} {
		if got := urlPasswordForms(c[0]); !slices.Contains(got, c[1]) {
			t.Errorf("urlPasswordForms(%q) = %q, want %q", c[0], got, c[1])
		}
		if err := refuseMaskedURL(map[string]any{"uri": c[2]}, []string{"uri"}); err == nil {
			t.Errorf("mask in %q accepted", c[2])
		}
	}
	for _, s := range []string{"https://user@host.example/path", "ssh://git@host:22/p"} {
		if got := urlPasswordForms(s); got != nil {
			t.Errorf("urlPasswordForms(%q) = %q, want none", s, got)
		}
		if err := refuseMaskedURL(map[string]any{"uri": s}, []string{"uri"}); err != nil {
			t.Errorf("%q refused: %v", s, err)
		}
	}
}
