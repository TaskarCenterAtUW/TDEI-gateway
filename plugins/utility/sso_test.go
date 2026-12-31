package utility

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

const (
	ssoRedirectPath = "/api/v1/sso-redirect"
	ssoLogoutPath   = "/api/v1/sso-logout"
	portalReturn    = "/login"
	idpLocation     = "/realms/tdei/protocol/openid-connect/auth?state=abc"
)

func TestRelaySSORedirectSendsBrowserToIdentityProvider(t *testing.T) {
	auth := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != ssoRedirectPath {
			t.Error("unexpected auth path")
		}
		if r.URL.Query().Get("redirect_uri") != portalReturn {
			t.Error("redirect_uri was not forwarded")
		}
		w.Header().Set("Location", idpLocation)
		w.WriteHeader(http.StatusFound)
	}))
	defer auth.Close()

	req := httptest.NewRequest(http.MethodGet, ssoRedirectPath+"?redirect_uri="+url.QueryEscape(portalReturn), nil)
	rec := httptest.NewRecorder()

	if err := RelaySSORedirect(rec, req, auth.URL); err != nil {
		t.Fatal("RelaySSORedirect returned an error")
	}

	res := rec.Result()
	defer res.Body.Close()
	body, _ := io.ReadAll(res.Body)

	if res.StatusCode != http.StatusFound {
		t.Fatalf("expected 302, got %d", res.StatusCode)
	}
	location := res.Header.Get("Location")
	if location != idpLocation {
		t.Fatal("expected identity provider Location")
	}
	if responseExposesHost(location, string(body), auth.URL) {
		t.Fatal("browser response exposed the auth host")
	}
}

func TestRelaySSORedirectForwardsAuthErrors(t *testing.T) {
	auth := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"message":"Invalid SSO request"}`))
	}))
	defer auth.Close()

	req := httptest.NewRequest(http.MethodGet, ssoLogoutPath+"?redirect_uri=bad", nil)
	rec := httptest.NewRecorder()

	if err := RelaySSORedirect(rec, req, auth.URL); err != nil {
		t.Fatal("RelaySSORedirect returned an error")
	}

	res := rec.Result()
	defer res.Body.Close()
	body, _ := io.ReadAll(res.Body)

	if res.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", res.StatusCode)
	}
	if !strings.Contains(string(body), "Invalid SSO request") {
		t.Fatal("expected auth error body")
	}
	if responseExposesHost(res.Header.Get("Location"), string(body), auth.URL) {
		t.Fatal("browser response exposed the auth host")
	}
}

func TestRelaySSORedirectRejectsNonGet(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, ssoRedirectPath, nil)
	rec := httptest.NewRecorder()

	if err := RelaySSORedirect(rec, req, "auth-server"); err != nil {
		t.Fatal("RelaySSORedirect returned an error")
	}

	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("expected 405, got %d", rec.Code)
	}
}

func responseExposesHost(location, body, authServer string) bool {
	parsed, err := url.Parse(authServer)
	if err != nil {
		return strings.Contains(location, authServer) || strings.Contains(body, authServer)
	}
	host := parsed.Host
	if host == "" {
		host = authServer
	}
	return strings.Contains(location, host) || strings.Contains(body, host)
}
