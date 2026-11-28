package http

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/hdmavani/mailvault/internal/cloudflare"
)

// cloudflareAPI is where setup calls go; tests point it at a fake
var cloudflareAPI = cloudflare.DefaultBaseURL

// inboundPath is the route the Worker posts mail to
const inboundPath = "/api/inbound/email"

// connectCloudflareTimeout bounds one setup run: four Cloudflare calls, each
// with its own shorter timeout
const connectCloudflareTimeout = 80 * time.Second

type connectCloudflareRequest struct {
	// A Cloudflare API token, used for this request only: never stored or logged
	APIToken string `json:"api_token"`
	// Where the Worker posts mail: this server's public origin + /api/inbound/email
	InboundURL string `json:"inbound_url"`
}

type connectCloudflareResponse struct {
	OK     bool              `json:"ok"`
	Worker string            `json:"worker"`
	Steps  []cloudflare.Step `json:"steps"`
}

// validInboundURL reports whether s is an https URL of this server's inbound
// route, with nothing else that a Worker would mishandle
func validInboundURL(s string) bool {
	u, err := url.Parse(s)
	return err == nil && u.Scheme == "https" && u.Host != "" && u.Hostname() != "" &&
		u.User == nil && u.RawQuery == "" && u.Fragment == "" && u.Path == inboundPath
}

// handleConnectCloudflare sets up a domain's inbound path in Cloudflare with
// a token the admin pastes once: it deploys the Email Worker with the
// domain's secret, turns on Email Routing and sends the catch-all to the
// Worker. Cloudflare failures come back as a failed step with 200, so the
// dashboard can show how far it got.
func (s *Server) handleConnectCloudflare(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	actor, ok := s.currentUser(w, r)
	if !ok {
		return
	}
	d, ok := s.domainFromURL(w, r)
	if !ok {
		return
	}

	var req connectCloudflareRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	req.APIToken = strings.TrimSpace(req.APIToken)
	if req.APIToken == "" || len(req.APIToken) > 256 || strings.ContainsAny(req.APIToken, " \t\r\n") {
		http.Error(w, "Paste a Cloudflare API token", http.StatusBadRequest)
		return
	}
	req.InboundURL = strings.TrimSpace(req.InboundURL)
	if !validInboundURL(req.InboundURL) {
		http.Error(w, "The inbound URL must be https://<your mail host>"+inboundPath, http.StatusBadRequest)
		return
	}
	worker, err := cloudflare.WorkerName(d.Name)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	allowTime(w, connectCloudflareTimeout+10*time.Second)
	runCtx, cancel := context.WithTimeout(ctx, connectCloudflareTimeout)
	defer cancel()

	steps, ok := cloudflare.Connect(runCtx, cloudflare.NewClient(cloudflareAPI, req.APIToken), cloudflare.Setup{
		Domain:     d.Name,
		HMACSecret: d.HMACSecret,
		InboundURL: req.InboundURL,
	})

	action := "domain.cloudflare_connect"
	if !ok {
		action += "_failed"
	}
	s.logger.AuditAdmin(ctx, action, actor.ID, d.ID)

	respondJSON(w, http.StatusOK, connectCloudflareResponse{OK: ok, Worker: worker, Steps: steps})
}
