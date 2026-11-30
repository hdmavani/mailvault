package http

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/hdmavani/mailvault/internal/apitoken"
	"github.com/hdmavani/mailvault/internal/importer"
	"github.com/hdmavani/mailvault/internal/user"
)

const importSample = "From: Alice <alice@sender.test>\r\n" +
	"To: info@example.com\r\n" +
	"Subject: Old invoice\r\n" +
	"Date: Mon, 03 Mar 2025 10:00:00 +0000\r\n" +
	"Message-ID: <old-1@sender.test>\r\n" +
	"\r\n" +
	"Hello\r\n"

// upload posts one raw message to the .eml import, as the dashboard does
func (e *testEnv) upload(token, address, raw string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, "/api/admin/import/eml?address="+address, strings.NewReader(raw))
	req.Header.Set("Content-Type", "message/rfc822")
	req.Header.Set("Authorization", "Bearer "+token)
	rec := httptest.NewRecorder()
	e.handler.ServeHTTP(rec, req)
	return rec
}

func TestImportEMLUpload(t *testing.T) {
	e := newTestEnv(t)
	admin, _ := e.account("admin", user.RoleAdmin)
	alice, aliceUser := e.account("alice", user.RoleUser)
	e.addDomain(admin, "example.com")
	e.assign(admin, aliceUser, "info@example.com")

	var res importer.Result
	e.expect(e.upload(admin, "info@example.com", importSample), http.StatusOK, &res)
	if res.Duplicate || res.ID == "" || res.Subject != "Old invoice" {
		t.Fatalf("result = %+v", res)
	}
	e.expect(e.upload(admin, "info@example.com", importSample), http.StatusOK, &res)
	if !res.Duplicate {
		t.Fatalf("second upload = %+v, want duplicate", res)
	}

	// The mail belongs to the address's holder, dated by its Date header
	got := e.list(alice, "")
	if len(got) != 1 || got[0].Subject != "Old invoice" || got[0].ReceivedAt.Year() != 2025 {
		t.Fatalf("alice's inbox = %+v", got)
	}

	if rec := e.upload(admin, "info@nowhere.test", importSample); rec.Code != http.StatusBadRequest {
		t.Errorf("unknown domain = %d", rec.Code)
	}
	if rec := e.upload(admin, "info@example.com", strings.Repeat("x", 2<<20)); rec.Code != http.StatusRequestEntityTooLarge {
		t.Errorf("oversize = %d", rec.Code)
	}
}

func TestImportAdminSessionOnly(t *testing.T) {
	e := newTestEnv(t)
	admin, _ := e.account("admin", user.RoleAdmin)
	alice, _ := e.account("alice", user.RoleUser)
	e.addDomain(admin, "example.com")

	if rec := e.upload(alice, "info@example.com", importSample); rec.Code != http.StatusForbidden {
		t.Errorf("user upload = %d, want 403", rec.Code)
	}
	agent := e.newToken(admin, apitoken.ScopeRead, apitoken.ScopeModify, apitoken.ScopeSend, apitoken.ScopeDraft)
	if rec := e.upload(agent, "info@example.com", importSample); rec.Code != http.StatusForbidden {
		t.Errorf("agent token upload = %d, want 403", rec.Code)
	}
	if rec := e.do(http.MethodPost, "/api/admin/import/resend/list", alice, map[string]string{"api_key": "k", "address": "info@example.com"}); rec.Code != http.StatusForbidden {
		t.Errorf("user resend list = %d, want 403", rec.Code)
	}
}

func TestImportFromResend(t *testing.T) {
	e := newTestEnv(t)
	admin, _ := e.account("admin", user.RoleAdmin)
	e.addDomain(admin, "example.com")

	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/raw/re_1" {
			io.WriteString(w, importSample)
			return
		}
		if r.Header.Get("Authorization") != "Bearer re_good" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch r.URL.Path {
		case "/emails/receiving":
			io.WriteString(w, `{"has_more":true,"data":[{"id":"re_1","from":"Alice <alice@sender.test>","subject":"Old invoice","message_id":"<old-1@sender.test>","created_at":"2025-03-03 10:05:00+00"}]}`)
		case "/emails/receiving/re_1":
			fmt.Fprintf(w, `{"id":"re_1","created_at":"2025-03-03 10:05:00+00","raw":{"download_url":"%s/raw/re_1"}}`, srv.URL)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	e.srv.newResend = func(key string) *importer.Resend {
		return &importer.Resend{Key: key, Base: srv.URL, HTTP: srv.Client(), AllowHTTP: true}
	}

	list := func() (out struct {
		Emails []struct {
			ID       string `json:"id"`
			Imported bool   `json:"imported"`
		} `json:"emails"`
		Next string `json:"next"`
	}) {
		e.expect(e.do(http.MethodPost, "/api/admin/import/resend/list", admin, map[string]string{"api_key": "re_good", "address": "info@example.com"}), http.StatusOK, &out)
		return out
	}
	page := list()
	if len(page.Emails) != 1 || page.Emails[0].Imported || page.Next != "re_1" {
		t.Fatalf("list = %+v", page)
	}

	var res importer.Result
	e.expect(e.do(http.MethodPost, "/api/admin/import/resend/email", admin, map[string]string{"api_key": "re_good", "address": "info@example.com", "id": "re_1"}), http.StatusOK, &res)
	if res.Duplicate || res.ID == "" {
		t.Fatalf("import = %+v", res)
	}
	if page := list(); !page.Emails[0].Imported {
		t.Error("listed message not marked imported after import")
	}

	rec := e.do(http.MethodPost, "/api/admin/import/resend/list", admin, map[string]string{"api_key": "re_bad", "address": "info@example.com"})
	if rec.Code != http.StatusBadGateway || !strings.Contains(rec.Body.String(), "API key") || strings.Contains(rec.Body.String(), "re_bad") {
		t.Errorf("bad key = %d %q", rec.Code, rec.Body.String())
	}
}
