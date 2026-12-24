package auth

import (
	"bytes"
	"html/template"
	"strings"
	"testing"

	"github.com/mrhaoxx/OpenNG/i18n"
)

// renderPage executes a template the way policybase does, so the tests catch a
// missing field or a broken translation table.
func renderPage(t *testing.T, tmpl *template.Template, data any) string {
	t.Helper()
	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, data); err != nil {
		t.Fatalf("render: %v", err)
	}
	return buf.String()
}

func TestLoginPageFollowsTheLanguage(t *testing.T) {
	cases := []struct {
		lang i18n.Lang
		want []string
	}{
		{i18n.EN, []string{"Username", "Password", "Login", `lang="en"`, "NetGATE Login"}},
		{i18n.DE, []string{"Benutzername", "Passwort", "Anmelden", `lang="de"`, "NetGATE Anmeldung"}},
		{i18n.BN, []string{"ব্যবহারকারীর নাম", "পাসওয়ার্ড", "প্রবেশ করুন", `lang="bn"`}},
	}
	for _, c := range cases {
		html := renderPage(t, userlogin, struct {
			R        string
			UTC      string
			DO       string
			TAR      string
			RIP      string
			Lang     string
			L        map[string]string
			Switcher template.HTML
		}{R: "/admin", TAR: "example.com/admin", Lang: string(c.lang), L: i18n.Strings(c.lang),
			Switcher: langSwitcher("/admin", c.lang)})
		for _, want := range c.want {
			if !strings.Contains(html, want) {
				t.Errorf("%s: rendered page is missing %q", c.lang, want)
			}
		}
		// the switcher always offers all three languages and keeps the target
		for _, l := range i18n.Supported {
			if !strings.Contains(html, "?lang="+string(l)+"&r=%2Fadmin") {
				t.Errorf("%s: switcher is missing the link for %s", c.lang, l)
			}
		}
	}
}

func TestPermissionDeniedPageFollowsTheLanguage(t *testing.T) {
	html := renderPage(t, permission_denied, struct {
		R        string
		User     string
		Lang     string
		L        map[string]string
		Switcher template.HTML
	}{R: "/", User: "rintu", Lang: string(i18n.DE), L: i18n.Strings(i18n.DE),
		Switcher: langSwitcher("/", i18n.DE)})

	for _, want := range []string{"Zugriff verweigert", "Sie haben keine Berechtigung", "rintu", "Abmelden"} {
		if !strings.Contains(html, want) {
			t.Errorf("german denied page is missing %q", want)
		}
	}
}

func TestLangSwitcherMarksTheCurrentLanguage(t *testing.T) {
	html := string(langSwitcher("/x", i18n.DE))
	if !strings.Contains(html, "Deutsch") || !strings.Contains(html, "বাংলা") || !strings.Contains(html, "English") {
		t.Errorf("switcher misses a language: %s", html)
	}
	if strings.Count(html, "font-weight:700") != 1 {
		t.Errorf("exactly one language should be highlighted: %s", html)
	}
}
