// Package i18n holds the interface languages of the pages NetGATE renders
// itself: the login page and the "permission denied" page.
//
// The embedded admin UI (the YAML editor) ships as a prebuilt bundle and keeps
// its own English strings; everything a visitor sees before they are
// authenticated is translated here.
package i18n

import (
	"net/http"
	"sort"
	"strconv"
	"strings"
)

// Lang is an interface language code.
type Lang string

const (
	EN Lang = "en"
	DE Lang = "de"
	BN Lang = "bn"
)

// CookieName remembers the visitor's choice between requests.
const CookieName = "netgate_lang"

// Supported lists the languages in the order the switcher shows them.
var Supported = []Lang{EN, DE, BN}

var names = map[Lang]string{EN: "English", DE: "Deutsch", BN: "বাংলা"}

// Name returns the language's own name.
func (l Lang) Name() string { return names[l] }

// Normalize maps anything that looks like a language tag onto a supported one.
func Normalize(tag string) (Lang, bool) {
	tag = strings.ToLower(strings.TrimSpace(tag))
	if i := strings.IndexAny(tag, "-_"); i > 0 {
		tag = tag[:i]
	}
	switch tag {
	case "en":
		return EN, true
	case "de":
		return DE, true
	case "bn":
		return BN, true
	}
	return "", false
}

// Negotiate picks the language for a request: an explicit ?lang= wins, then the
// remembered cookie, then the browser's Accept-Language header, then English.
func Negotiate(r *http.Request) Lang {
	if r == nil {
		return EN
	}
	if l, ok := Normalize(r.URL.Query().Get("lang")); ok {
		return l
	}
	if c, err := r.Cookie(CookieName); err == nil {
		if l, ok := Normalize(c.Value); ok {
			return l
		}
	}
	return FromAcceptLanguage(r.Header.Get("Accept-Language"))
}

// FromAcceptLanguage parses a header such as "de-AT,de;q=0.9,en;q=0.8" and
// returns the best supported language.
func FromAcceptLanguage(header string) Lang {
	type pref struct {
		lang Lang
		q    float64
		pos  int
	}
	var prefs []pref
	for i, part := range strings.Split(header, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		tag := part
		q := 1.0
		if semi := strings.Index(part, ";"); semi >= 0 {
			tag = strings.TrimSpace(part[:semi])
			for _, param := range strings.Split(part[semi+1:], ";") {
				param = strings.TrimSpace(param)
				if strings.HasPrefix(param, "q=") {
					if v, err := parseQ(param[2:]); err == nil {
						q = v
					}
				}
			}
		}
		if l, ok := Normalize(tag); ok {
			prefs = append(prefs, pref{lang: l, q: q, pos: i})
		}
	}
	if len(prefs) == 0 {
		return EN
	}
	sort.SliceStable(prefs, func(a, b int) bool {
		if prefs[a].q != prefs[b].q {
			return prefs[a].q > prefs[b].q
		}
		return prefs[a].pos < prefs[b].pos
	})
	return prefs[0].lang
}

func parseQ(s string) (float64, error) { return strconv.ParseFloat(s, 64) }

// Strings returns the translation table for one language.
func Strings(l Lang) map[string]string {
	if s, ok := tables[l]; ok {
		return s
	}
	return tables[EN]
}

var tables = map[Lang]map[string]string{
	EN: {
		"title_login":          "NetGATE Login",
		"username":             "Username",
		"password":             "Password",
		"placeholder_username": "Username",
		"placeholder_password": "Password",
		"login":                "Login",
		"refresh":              "Refresh",
		"logout":               "Logout",
		"denied_title":         "Permission Denied",
		"denied_body":          "You do not have the permission to continue this request",
		"language":             "Language",
	},
	DE: {
		"title_login":          "NetGATE Anmeldung",
		"username":             "Benutzername",
		"password":             "Passwort",
		"placeholder_username": "Benutzername",
		"placeholder_password": "Passwort",
		"login":                "Anmelden",
		"refresh":              "Neu laden",
		"logout":               "Abmelden",
		"denied_title":         "Zugriff verweigert",
		"denied_body":          "Sie haben keine Berechtigung, diese Anfrage fortzusetzen",
		"language":             "Sprache",
	},
	BN: {
		"title_login":          "NetGATE লগইন",
		"username":             "ব্যবহারকারীর নাম",
		"password":             "পাসওয়ার্ড",
		"placeholder_username": "ব্যবহারকারীর নাম",
		"placeholder_password": "পাসওয়ার্ড",
		"login":                "প্রবেশ করুন",
		"refresh":              "রিফ্রেশ",
		"logout":               "লগ আউট",
		"denied_title":         "অনুমতি নেই",
		"denied_body":          "এই অনুরোধটি চালিয়ে যাওয়ার অনুমতি আপনার নেই",
		"language":             "ভাষা",
	},
}
