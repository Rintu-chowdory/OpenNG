package auth

import (
	"embed"
	"fmt"
	"html/template"
	"net/url"
	"strings"

	"github.com/mrhaoxx/OpenNG/i18n"
)

//go:embed html
var raw_htmls embed.FS

var userlogin *template.Template
var permission_denied *template.Template

func init() {
	var err error
	userlogin, err = template.ParseFS(raw_htmls, "html/login.html")
	if err != nil {
		panic(err)
	}
	permission_denied, err = template.ParseFS(raw_htmls, "html/login_layout.html", "html/login_permission_denied.html")
	if err != nil {
		panic(err)
	}
}

// langSwitcher renders the EN · DE · BN links for the pages NetGATE serves
// itself, keeping the redirect target so a visitor does not lose their place.
func langSwitcher(target string, current i18n.Lang) template.HTML {
	var b strings.Builder
	for i, l := range i18n.Supported {
		if i > 0 {
			b.WriteString(`<span style="opacity:.35">&nbsp;·&nbsp;</span>`)
		}
		style := "color:#777;text-decoration:none;font-size:13px"
		if l == current {
			style = "color:#6a7dfe;font-weight:700;text-decoration:none;font-size:13px"
		}
		fmt.Fprintf(&b, `<a href="?lang=%s&r=%s" style="%s" hreflang="%s" lang="%s">%s</a>`,
			l, url.QueryEscape(target), style, l, l, l.Name())
	}
	return template.HTML(b.String())
}
