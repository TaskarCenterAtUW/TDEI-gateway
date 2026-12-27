package utility

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRelaySSORedirectSendsBrowserToKeycloak(t *testing.T) {
	auth := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/sso-redirect" {
			t.Errorf("unexpected auth path: %s", r.URL.Path)
		}
		if r.URL.Query().Get("redirect_uri") != "https://portal.tdei.us/login" {
			t.Errorf("redirect_uri was not forwarded")
		}
		w.Header().Set("Location", "https://keycloak.example/realms/tdei/protocol/openid-connect/auth?state=abc")
		w.WriteHeader(http.StatusFound)
	}))
	defer auth.Close()

	req := httptest.NewRequest(http.MethodGet, "/api/v1/sso-redirect?redirect_uri=https://portal.tdei.us/login", nil)
	rec := httptest.NewRecorder()

	if err := RelaySSORedirect(rec, req, auth.URL); err != nil {
		t.Fatalf("RelaySSORedirect returned error: %v", err)
	}

	res := rec.Result()
	defer res.Body.Close()

	if res.StatusCode != http.StatusFound {
		t.Fatalf("expected 302, got %d", res.StatusCode)
	}
	location := res.Header.Get("Location")
	if location != "https://keycloak.example/realms/tdei/protocol/openid-connect/auth?state=abc" {
		t.Fatalf("expected Keycloak Location, got %s", location)
	}
	if strings.Contains(location, auth.URL) {
		t.Fatalf("browser was redirected to auth host: %s", location)
	}
}

func TestRelaySSORedirectForwardsAuthErrors(t *testing.T) {
	auth := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"message":"Invalid SSO request"}`))
	}))
	defer auth.Close()

	req := httptest.NewRequest(http.MethodGet, "/api/v1/sso-logout?redirect_uri=bad", nil)
	rec := httptest.NewRecorder()

	if err := RelaySSORedirect(rec, req, auth.URL); err != nil {
		t.Fatalf("RelaySSORedirect returned error: %v", err)
	}

	res := rec.Result()
	defer res.Body.Close()
	body, _ := io.ReadAll(res.Body)

	if res.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", res.StatusCode)
	}
	if !strings.Contains(string(body), "Invalid SSO request") {
		t.Fatalf("expected auth error body, got %s", body)
	}
}

func TestRelaySSORedirectRejectsNonGet(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/api/v1/sso-redirect", nil)
	rec := httptest.NewRecorder()

	if err := RelaySSORedirect(rec, req, "https://auth.example"); err != nil {
		t.Fatalf("RelaySSORedirect returned error: %v", err)
	}

	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("expected 405, got %d", rec.Code)
	}
}
