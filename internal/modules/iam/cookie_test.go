package iam

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestBrowserCookie(t *testing.T) {
	r := httptest.NewRequest("POST", "https://example.org/api/v1/auth/login", nil)
	r.Header.Set("X-Rukuno-Web", "1")
	r.Header.Set("Sec-Fetch-Site", "cross-site")
	if browserRequest(r) {
		t.Fatal("cross-site cookie request")
	}
	r.Header.Set("Sec-Fetch-Site", "same-origin")
	w := httptest.NewRecorder()
	writePair(w, r, &TokenPair{RefreshToken: "test-marker"})
	cs := w.Result().Cookies()
	if len(cs) != 1 || !cs[0].HttpOnly || !cs[0].Secure || cs[0].SameSite != http.SameSiteStrictMode || cs[0].Value != "test-marker" || strings.Contains(w.Body.String(), "test-marker") {
		t.Fatal("incorrect browser cookie")
	}
}
