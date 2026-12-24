package i18n

import (
	"net/http/httptest"
	"testing"
)

func TestNormalize(t *testing.T) {
	cases := map[string]Lang{
		"de": DE, "de-AT": DE, "DE_de": DE,
		"bn": BN, "bn-BD": BN,
		"en": EN, "en-GB": EN,
	}
	for in, want := range cases {
		got, ok := Normalize(in)
		if !ok || got != want {
			t.Errorf("Normalize(%q) = %q, %v; want %q", in, got, ok, want)
		}
	}
	if _, ok := Normalize("fr"); ok {
		t.Error("fr should not be supported")
	}
}

func TestNegotiatePrecedence(t *testing.T) {
	// query wins over cookie and header
	r := httptest.NewRequest("GET", "/login?lang=bn", nil)
	r.Header.Set("Accept-Language", "de-DE,de;q=0.9")
	r.AddCookie(langCookie("de"))
	if got := Negotiate(r); got != BN {
		t.Errorf("query should win, got %q", got)
	}

	// cookie wins over header
	r = httptest.NewRequest("GET", "/login", nil)
	r.Header.Set("Accept-Language", "de-DE,de;q=0.9")
	r.AddCookie(langCookie("bn"))
	if got := Negotiate(r); got != BN {
		t.Errorf("cookie should win, got %q", got)
	}

	// header fallback
	r = httptest.NewRequest("GET", "/login", nil)
	r.Header.Set("Accept-Language", "de-DE,de;q=0.9,en;q=0.8")
	if got := Negotiate(r); got != DE {
		t.Errorf("header should win, got %q", got)
	}

	// nothing at all
	if got := Negotiate(httptest.NewRequest("GET", "/login", nil)); got != EN {
		t.Errorf("default should be en, got %q", got)
	}
}

func TestFromAcceptLanguageQuality(t *testing.T) {
	if got := FromAcceptLanguage("en;q=0.4,de;q=0.9"); got != DE {
		t.Errorf("higher q should win, got %q", got)
	}
	if got := FromAcceptLanguage("fr-FR,es;q=0.8"); got != EN {
		t.Errorf("unsupported should fall back to en, got %q", got)
	}
	if got := FromAcceptLanguage(""); got != EN {
		t.Errorf("empty header should fall back to en, got %q", got)
	}
}

func TestTablesAreComplete(t *testing.T) {
	ref := Strings(EN)
	if len(ref) == 0 {
		t.Fatal("english table is empty")
	}
	for _, l := range Supported {
		table := Strings(l)
		if len(table) != len(ref) {
			t.Errorf("%s has %d keys, english has %d", l, len(table), len(ref))
		}
		for k := range ref {
			if table[k] == "" {
				t.Errorf("%s is missing the key %q", l, k)
			}
		}
	}
}
