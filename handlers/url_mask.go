package handlers

import (
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strings"
)

// URLPasswordMask replaces the password of a URL's userinfo in tool output.
const URLPasswordMask = "****"

// MaskURLPassword returns s with the password of its userinfo replaced by
// URLPasswordMask, as in https://user:****@host/path. A URL without a
// password is returned unchanged.
func MaskURLPassword(s string) string {
	prefix, user, _, rest, ok := cutUserinfo(s)
	if !ok {
		return s
	}
	return prefix + user + ":" + URLPasswordMask + "@" + rest
}

var urlScheme = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9+.-]*://`)

// cutUserinfo splits a URL around its password: from the first : after a
// leading scheme:// to the last @. url.Parse misses or cuts short a password
// with an unescaped / ? # @ or space, and a URL without a scheme. prefix is
// the scheme with its "://". A : and @ outside the userinfo, as in a port and
// a path, mask too much rather than too little.
func cutUserinfo(s string) (prefix, user, password, rest string, ok bool) {
	prefix = urlScheme.FindString(s)
	after := s[len(prefix):]
	at := strings.LastIndex(after, "@")
	if at < 0 {
		return "", "", "", "", false
	}
	user, password, found := strings.Cut(after[:at], ":")
	if !found {
		return "", "", "", "", false
	}
	return prefix, user, password, after[at+1:], true
}

// urlPasswordForms returns the forms in which the password of URL s can
// appear in backend text: as written and decoded. It returns nil when s
// carries no password.
func urlPasswordForms(s string) []string {
	var forms []string
	add := func(f string) {
		if f != "" && f != URLPasswordMask && !slices.Contains(forms, f) {
			forms = append(forms, f)
		}
	}
	if u, err := url.Parse(s); err == nil && u.User != nil {
		if pw, ok := u.User.Password(); ok {
			add(pw)
			if _, enc, found := strings.Cut(url.UserPassword("", pw).String(), ":"); found {
				add(enc)
			}
		}
	}
	if _, _, raw, _, ok := cutUserinfo(s); ok {
		add(raw)
		if dec, err := url.PathUnescape(raw); err == nil {
			add(dec)
		}
	}
	return forms
}

// refuseMaskedURL returns an error when the URL of a key in keys, at any
// depth of v, carries URLPasswordMask as its password: the mask copied from
// tool output would replace the real password.
func refuseMaskedURL(v any, keys []string) error {
	for _, s := range urlValues(v, lowerSet(keys), nil) {
		// An @ in the path of a URL without a masked password moves the cut,
		// so the parsed password is checked too.
		_, _, pw, _, _ := cutUserinfo(s)
		if u, err := url.Parse(s); err == nil && u.User != nil && pw != URLPasswordMask {
			pw, _ = u.User.Password()
		}
		if pw == URLPasswordMask {
			return fmt.Errorf("the password in %s is the mask tool output shows, not a password; send the URL with the real password, or leave the URL out to keep the stored one", s)
		}
	}
	return nil
}

// maskURLKeys masks the URL password of every string value of a key in keys,
// at any depth. keys holds lower-cased key names.
func maskURLKeys(v any, keys map[string]bool) {
	switch t := v.(type) {
	case map[string]any:
		for k, e := range t {
			if s, ok := e.(string); ok && keys[strings.ToLower(k)] {
				t[k] = MaskURLPassword(s)
				continue
			}
			maskURLKeys(e, keys)
		}
	case []any:
		for _, e := range t {
			maskURLKeys(e, keys)
		}
	}
}

// urlValues appends every string value of a key in keys, at any depth.
func urlValues(v any, keys map[string]bool, acc []string) []string {
	switch t := v.(type) {
	case map[string]any:
		for k, e := range t {
			if s, ok := e.(string); ok && keys[strings.ToLower(k)] {
				acc = append(acc, s)
				continue
			}
			acc = urlValues(e, keys, acc)
		}
	case []any:
		for _, e := range t {
			acc = urlValues(e, keys, acc)
		}
	}
	return acc
}

func lowerSet(keys []string) map[string]bool {
	set := make(map[string]bool, len(keys))
	for _, k := range keys {
		set[strings.ToLower(k)] = true
	}
	return set
}
