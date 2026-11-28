package cloudflare

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
)

// fakeCloudflare answers the few endpoints Connect uses and records what it was sent
type fakeCloudflare struct {
	t *testing.T

	mu             sync.Mutex
	zones          []map[string]any
	routingEnabled bool
	enableStatus   string // what enabling reports; "" means "ready"
	catchAll       map[string]any
	denyWorkers    bool

	calls        []string
	workerMeta   map[string]any
	workerScript string
	catchAllPut  map[string]any
}

func (f *fakeCloudflare) handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		if r.Header.Get("Authorization") != "Bearer test-token" {
			writeEnvelope(w, http.StatusUnauthorized, nil, 9109, "Invalid access token")
			return
		}
		path := strings.TrimPrefix(r.URL.Path, "/client/v4")
		f.calls = append(f.calls, r.Method+" "+path)

		switch {
		case r.Method == http.MethodGet && path == "/zones":
			var out []map[string]any
			for _, z := range f.zones {
				if z["name"] == r.URL.Query().Get("name") {
					out = append(out, z)
				}
			}
			writeEnvelope(w, http.StatusOK, out, 0, "")

		case r.Method == http.MethodPut && path == "/accounts/acc1/workers/scripts/mailservice-inbound-example-com":
			if f.denyWorkers {
				writeEnvelope(w, http.StatusForbidden, nil, 10000, "Authentication error")
				return
			}
			if err := r.ParseMultipartForm(1 << 20); err != nil {
				f.t.Errorf("worker upload is not multipart: %v", err)
			}
			if err := json.Unmarshal([]byte(r.FormValue("metadata")), &f.workerMeta); err != nil {
				f.t.Errorf("metadata: %v", err)
			}
			file, header, err := r.FormFile("index.js")
			if err != nil {
				f.t.Fatalf("index.js part: %v", err)
			}
			if ct := header.Header.Get("Content-Type"); ct != "application/javascript+module" {
				f.t.Errorf("index.js content type = %q", ct)
			}
			b, _ := io.ReadAll(file)
			f.workerScript = string(b)
			writeEnvelope(w, http.StatusOK, map[string]any{"id": "mailservice-inbound-example-com"}, 0, "")

		case r.Method == http.MethodGet && path == "/zones/zone1/email/routing":
			writeEnvelope(w, http.StatusOK, map[string]any{"enabled": f.routingEnabled, "status": "ready"}, 0, "")

		case r.Method == http.MethodPost && path == "/zones/zone1/email/routing/dns":
			status := f.enableStatus
			if status == "" {
				status = "ready"
				f.routingEnabled = true
			}
			writeEnvelope(w, http.StatusOK, map[string]any{"enabled": f.routingEnabled, "status": status}, 0, "")

		case r.Method == http.MethodGet && path == "/zones/zone1/email/routing/rules/catch_all":
			writeEnvelope(w, http.StatusOK, f.catchAll, 0, "")

		case r.Method == http.MethodPut && path == "/zones/zone1/email/routing/rules/catch_all":
			json.NewDecoder(r.Body).Decode(&f.catchAllPut)
			f.catchAll = f.catchAllPut
			writeEnvelope(w, http.StatusOK, f.catchAll, 0, "")

		default:
			writeEnvelope(w, http.StatusNotFound, nil, 7003, "No route for that URI")
		}
	})
}

func writeEnvelope(w http.ResponseWriter, status int, result any, code int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	env := map[string]any{"success": status < 300, "result": result, "errors": []any{}}
	if code != 0 {
		env["errors"] = []map[string]any{{"code": code, "message": msg}}
	}
	json.NewEncoder(w).Encode(env)
}

func newFake(t *testing.T) (*fakeCloudflare, *Client) {
	f := &fakeCloudflare{
		t:     t,
		zones: []map[string]any{{"id": "zone1", "name": "example.com", "status": "active", "account": map[string]any{"id": "acc1"}}},
		catchAll: map[string]any{
			"enabled": true,
			"actions": []map[string]any{{"type": "forward", "value": []string{"me@elsewhere.test"}}},
		},
	}
	srv := httptest.NewServer(f.handler())
	t.Cleanup(srv.Close)
	return f, NewClient(srv.URL+"/client/v4", "test-token")
}

var setup = Setup{Domain: "example.com", HMACSecret: "s3cret", InboundURL: "https://mail.example.com/api/inbound/email"}

func TestConnectSetsUpEverything(t *testing.T) {
	f, c := newFake(t)
	steps, ok := Connect(context.Background(), c, setup)
	if !ok || len(steps) != 4 {
		t.Fatalf("ok=%v steps=%+v", ok, steps)
	}

	// The Worker goes up as a module with both secrets
	if f.workerScript != WorkerScript {
		t.Error("uploaded script differs from the embedded Worker")
	}
	if f.workerMeta["main_module"] != "index.js" || f.workerMeta["compatibility_date"] != CompatibilityDate {
		t.Errorf("metadata = %v", f.workerMeta)
	}
	secrets := map[string]string{}
	for _, b := range f.workerMeta["bindings"].([]any) {
		m := b.(map[string]any)
		if m["type"] != "secret_text" {
			t.Errorf("binding %v is not a secret", m)
		}
		secrets[m["name"].(string)] = m["text"].(string)
	}
	if secrets["HMAC_KEY"] != "s3cret" || secrets["INBOUND_API"] != setup.InboundURL {
		t.Errorf("secrets = %v", secrets)
	}

	if !f.routingEnabled {
		t.Error("Email Routing was not enabled")
	}

	// The catch-all now hands every message to the Worker
	actions, _ := json.Marshal(f.catchAllPut["actions"])
	if string(actions) != `[{"type":"worker","value":["mailservice-inbound-example-com"]}]` || f.catchAllPut["enabled"] != true {
		t.Errorf("catch-all = %v", f.catchAllPut)
	}
	if !strings.Contains(steps[3].Detail, "me@elsewhere.test") {
		t.Errorf("replaced rule not reported: %q", steps[3].Detail)
	}
}

func TestConnectIsSafeToRepeat(t *testing.T) {
	f, c := newFake(t)
	if _, ok := Connect(context.Background(), c, setup); !ok {
		t.Fatal("first run failed")
	}
	f.calls = nil
	steps, ok := Connect(context.Background(), c, setup)
	if !ok {
		t.Fatalf("second run failed: %+v", steps)
	}
	for _, call := range f.calls {
		if strings.HasSuffix(call, "/email/routing/dns") || call == "PUT /zones/zone1/email/routing/rules/catch_all" {
			t.Errorf("second run repeated %s", call)
		}
	}
}

func TestConnectStopsAtFirstFailure(t *testing.T) {
	t.Run("zone not visible", func(t *testing.T) {
		f, c := newFake(t)
		f.zones = nil
		steps, ok := Connect(context.Background(), c, setup)
		if ok || len(steps) != 1 || steps[0].OK || !strings.Contains(steps[0].Detail, "isn't in a Cloudflare account") {
			t.Fatalf("ok=%v steps=%+v", ok, steps)
		}
	})

	t.Run("token lacks Workers permission", func(t *testing.T) {
		f, c := newFake(t)
		f.denyWorkers = true
		steps, ok := Connect(context.Background(), c, setup)
		if ok || len(steps) != 2 || !strings.Contains(steps[1].Detail, PermWorkers) {
			t.Fatalf("ok=%v steps=%+v", ok, steps)
		}
		if f.routingEnabled || f.catchAllPut != nil {
			t.Error("kept going after a failed step")
		}
	})

	t.Run("routing misconfigured", func(t *testing.T) {
		f, c := newFake(t)
		f.enableStatus = "misconfigured"
		steps, ok := Connect(context.Background(), c, setup)
		if ok || len(steps) != 3 || !strings.Contains(steps[2].Detail, "misconfigured") || f.catchAllPut != nil {
			t.Fatalf("ok=%v steps=%+v", ok, steps)
		}
	})

	t.Run("wrong token", func(t *testing.T) {
		_, c := newFake(t)
		c.token = "nope"
		steps, ok := Connect(context.Background(), c, setup)
		if ok || !strings.Contains(steps[0].Detail, PermZoneRead) {
			t.Fatalf("ok=%v steps=%+v", ok, steps)
		}
	})
}

func TestWorkerName(t *testing.T) {
	if n, err := WorkerName("mail.Example.com"); err != nil || n != "mailservice-inbound-mail-example-com" {
		t.Fatalf("got %q, %v", n, err)
	}
	if _, err := WorkerName(strings.Repeat("a", 50) + ".com"); err == nil {
		t.Fatal("over-long name accepted")
	}
}

// The embedded copy must be the Worker the repository ships
func TestEmbeddedWorkerMatchesRepository(t *testing.T) {
	want, err := os.ReadFile("../../../worker/index.js")
	if err != nil {
		t.Skipf("worker/index.js not found: %v", err)
	}
	if string(want) != WorkerScript {
		t.Fatal("backend/internal/cloudflare/worker.js differs from worker/index.js; copy it over")
	}
}
