package utility

import (
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

const ssoAuthTimeout = 30 * time.Second

// RelaySSORedirect calls the auth service for SSO entrypoints and returns auth's
// redirect to the browser. KrakenD Community Edition follows backend 30x
// responses, so the gateway must perform this hop itself. The browser is sent
// to Keycloak, not to the auth App Service host.
func RelaySSORedirect(w http.ResponseWriter, req *http.Request, authServer string) error {
	if req.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return nil
	}

	authURL := strings.TrimRight(authServer, "/") + req.URL.RequestURI()
	authReq, err := http.NewRequestWithContext(req.Context(), http.MethodGet, authURL, nil)
	if err != nil {
		return fmt.Errorf("creating SSO request to auth service: %w", err)
	}

	client := http.Client{
		Timeout: ssoAuthTimeout,
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}

	res, err := client.Do(authReq)
	if err != nil {
		return fmt.Errorf("calling auth service for SSO redirect: %w", err)
	}
	defer res.Body.Close()

	location := res.Header.Get("Location")
	if res.StatusCode >= 300 && res.StatusCode < 400 && location != "" {
		http.Redirect(w, req, location, res.StatusCode)
		return nil
	}

	body, err := io.ReadAll(res.Body)
	if err != nil {
		return fmt.Errorf("reading auth SSO response: %w", err)
	}

	if contentType := res.Header.Get("Content-Type"); contentType != "" {
		w.Header().Set("Content-Type", contentType)
	}
	w.WriteHeader(res.StatusCode)
	_, _ = w.Write(body)
	return nil
}
