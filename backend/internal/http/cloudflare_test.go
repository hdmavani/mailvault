package http

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/hdmavani/mailvault/internal/apitoken"
	"github.com/hdmavani/mailvault/internal/user"
)

// fakeCloudflareAPI accepts every setup call and keeps the secrets the Worker
// was deployed with
func fakeCloudflareAPI(t *testing.T) (secrets map[string]string, tokens *[]string) {
	t.Helper()
	var mu sync.Mutex
	secrets = map[string]string{}
	tokens = &[]string{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		*tokens = append(*tokens, strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "))
		var result any = map[string]any{}
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/zones":
			result = []map[string]any{{"id": "z1", "name": r.URL.Query().Get("name"), "status": "active", "account": map[string]string{"id": "a1"}}}
		case r.Method == http.MethodPut && strings.HasPrefix(r.URL.Path, "/accounts/a1/workers/scripts/"):
			r.ParseMultipartForm(1 << 20)
			var meta struct {
				Bindings []struct{ Name, Text string }
			}
			json.Unmarshal([]byte(r.FormValue("metadata")), &meta)
			for _, b := range meta.Bindings {
				secrets[b.Name] = b.Text
			}
		case strings.HasSuffix(r.URL.Path, "/email/routing"), strings.HasSuffix(r.URL.Path, "/email/routing/dns"):
			result = map[string]any{"enabled": true, "status": "ready"}
		}
		json.NewEncoder(w).Encode(map[string]any{"success": true, "result": result})
	}))
	t.Cleanup(srv.Close)

	old := cloudflareAPI
	cloudflareAPI = srv.URL
	t.Cleanup(func() { cloudflareAPI = old })
	return secrets, tokens
}

func TestConnectCloudflare(t *testing.T) {
	e := newTestEnv(t)
	admin, _ := e.account("admin", user.RoleAdmin)
	alice, _ := e.account("alice", user.RoleUser)
	d := e.addDomain(admin, "example.com")
	secrets, tokens := fakeCloudflareAPI(t)

	path := "/api/domains/" + d.ID + "/cloudflare"
	body := map[string]string{"api_token": "cf-token", "inbound_url": "https://mail.example.com/api/inbound/email"}

	// Admins only, and never through an agent token
	e.expect(e.do(http.MethodPost, path, alice, body), http.StatusForbidden, nil)
	adminAgent := e.newToken(admin, apitoken.ScopeRead, apitoken.ScopeModify)
	e.expect(e.do(http.MethodPost, path, adminAgent, body), http.StatusForbidden, nil)

	// The inbound URL must be this server's https inbound route
	for _, bad := range []string{
		"http://mail.example.com/api/inbound/email",
		"https://mail.example.com/somewhere",
		"https://user:pw@mail.example.com/api/inbound/email",
		"https://mail.example.com/api/inbound/email?x=1",
	} {
		e.expect(e.do(http.MethodPost, path, admin, map[string]string{"api_token": "cf-token", "inbound_url": bad}), http.StatusBadRequest, nil)
	}
	e.expect(e.do(http.MethodPost, path, admin, map[string]string{"api_token": "", "inbound_url": body["inbound_url"]}), http.StatusBadRequest, nil)
	if len(*tokens) != 0 {
		t.Fatal("Cloudflare was called for a refused request")
	}

	var res connectCloudflareResponse
	e.expect(e.do(http.MethodPost, path, admin, body), http.StatusOK, &res)
	if !res.OK || len(res.Steps) != 4 || res.Worker != "mailservice-inbound-example-com" {
		t.Fatalf("response = %+v", res)
	}
	if secrets["HMAC_KEY"] != d.HMACSecret || secrets["INBOUND_API"] != body["inbound_url"] {
		t.Fatalf("worker secrets = %v", secrets)
	}
	for _, tok := range *tokens {
		if tok != "cf-token" {
			t.Fatalf("Cloudflare got token %q", tok)
		}
	}

	// The token is used, not kept: it appears in no response
	rec := e.do(http.MethodGet, "/api/domains", admin, nil)
	if strings.Contains(rec.Body.String(), "cf-token") {
		t.Fatal("the Cloudflare token was stored")
	}
}
