package i18n

import "net/http"

// langCookie builds a cookie of the package's name with the given value.
func langCookie(v string) *http.Cookie {
	return &http.Cookie{Name: CookieName, Value: v}
}
