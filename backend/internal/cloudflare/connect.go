package cloudflare

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"regexp"
	"strings"
)

// WorkerScript is the Email Worker (worker/index.js; a test keeps this copy
// identical to it)
//
//go:embed worker.js
var WorkerScript string

// CompatibilityDate matches worker/wrangler.toml
const CompatibilityDate = "2025-01-01"

// WorkerPrefix starts every Worker name; the domain follows with dots as dashes
const WorkerPrefix = "mailservice-inbound-"

// maxWorkerName is Cloudflare's limit on a Worker's name
const maxWorkerName = 63

var workerNamePattern = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]*[a-z0-9])?$`)

// WorkerName is the Worker that serves domain, one per domain because each
// Worker holds one domain's signing secret
func WorkerName(domain string) (string, error) {
	name := WorkerPrefix + strings.ReplaceAll(strings.ToLower(domain), ".", "-")
	if len(name) > maxWorkerName || !workerNamePattern.MatchString(name) {
		return "", fmt.Errorf("%q is too long or unusual for a Worker name; set this domain up by hand", domain)
	}
	return name, nil
}

// Permissions the setup token needs, as Cloudflare's token editor names them
const (
	PermZoneRead     = "Zone › Zone › Read"
	PermZoneSettings = "Zone › Zone Settings › Edit"
	PermRoutingRules = "Zone › Email Routing Rules › Edit"
	PermWorkers      = "Account › Workers Scripts › Edit"
)

// Step is the outcome of one setup step
type Step struct {
	ID     string `json:"id"`
	Title  string `json:"title"`
	OK     bool   `json:"ok"`
	Detail string `json:"detail"`
}

// Setup is what a domain's inbound path needs
type Setup struct {
	Domain     string // the zone's name, e.g. example.com
	HMACSecret string // the domain's signing secret, becomes HMAC_KEY
	InboundURL string // https://<host>/api/inbound/email, becomes INBOUND_API
}

// Connect sets up Cloudflare for one domain: find its zone, upload the
// Worker with its secrets, turn on Email Routing and send the catch-all to
// the Worker. Each step is safe to repeat. It stops at the first failure and
// returns the steps it ran.
func Connect(ctx context.Context, c *Client, s Setup) ([]Step, bool) {
	var steps []Step
	fail := func(id, title string, err error, perm string) ([]Step, bool) {
		steps = append(steps, Step{ID: id, Title: title, Detail: explain(err, perm)})
		return steps, false
	}
	pass := func(id, title, detail string) {
		steps = append(steps, Step{ID: id, Title: title, OK: true, Detail: detail})
	}

	// 1. The zone, and the account that holds it
	const zoneTitle = "Find the domain on Cloudflare"
	worker, err := WorkerName(s.Domain)
	if err != nil {
		return fail("zone", zoneTitle, err, "")
	}
	zone, err := c.FindZone(ctx, s.Domain)
	if err != nil {
		return fail("zone", zoneTitle, err, PermZoneRead)
	}
	if zone == nil {
		return fail("zone", zoneTitle, fmt.Errorf(
			"%s isn't in a Cloudflare account this token can see. Add it to Cloudflare first, or include it in the token's zone resources", s.Domain), "")
	}
	detail := "Found " + zone.Name
	if zone.Status != "" && zone.Status != "active" {
		detail += fmt.Sprintf(" (status %q: mail arrives only once its nameservers point at Cloudflare)", zone.Status)
	}
	pass("zone", zoneTitle, detail)

	// 2. The Worker, with HMAC_KEY and INBOUND_API
	const workerTitle = "Deploy the Email Worker"
	err = c.UploadWorker(ctx, zone.AccountID, worker, WorkerScript, map[string]string{
		"HMAC_KEY":    s.HMACSecret,
		"INBOUND_API": s.InboundURL,
	})
	if err != nil {
		return fail("worker", workerTitle, err, PermWorkers)
	}
	pass("worker", workerTitle, fmt.Sprintf("Deployed %s with this domain's signing secret, posting to %s", worker, s.InboundURL))

	// 3. Email Routing, which adds the MX and SPF records
	const routingTitle = "Turn on Email Routing"
	settings, err := c.EmailRouting(ctx, zone.ID)
	if err != nil && !isNotFound(err) {
		return fail("routing", routingTitle, err, PermZoneSettings)
	}
	if settings != nil && settings.Enabled {
		pass("routing", routingTitle, "Already on")
	} else {
		settings, err = c.EnableEmailRouting(ctx, zone.ID)
		if err != nil {
			return fail("routing", routingTitle, err, PermZoneSettings)
		}
		if !settings.Enabled {
			return fail("routing", routingTitle, fmt.Errorf(
				"Cloudflare reports Email Routing as %q. Open Email › Email Routing for %s in Cloudflare to fix its DNS records (often MX records from a previous provider), then run this again",
				settings.Status, zone.Name), "")
		}
		pass("routing", routingTitle, "Turned on; Cloudflare added its MX and SPF records")
	}

	// 4. The catch-all rule
	const ruleTitle = "Send every address to the Worker"
	current, err := c.CatchAllRule(ctx, zone.ID)
	if err != nil && !isNotFound(err) {
		return fail("catch_all", ruleTitle, err, PermRoutingRules)
	}
	if sendsTo(current, worker) {
		pass("catch_all", ruleTitle, "Already sends to "+worker)
		return steps, true
	}
	if err := c.SendCatchAllToWorker(ctx, zone.ID, worker); err != nil {
		return fail("catch_all", ruleTitle, err, PermRoutingRules)
	}
	detail = "Catch-all now sends to " + worker
	if prev := describe(current); prev != "" {
		detail += " (it used to " + prev + ")"
	}
	pass("catch_all", ruleTitle, detail)
	return steps, true
}

// sendsTo reports whether rule is enabled and hands mail to worker
func sendsTo(rule *CatchAll, worker string) bool {
	if rule == nil || !rule.Enabled || len(rule.Actions) != 1 {
		return false
	}
	a := rule.Actions[0]
	return a.Type == "worker" && len(a.Value) == 1 && a.Value[0] == worker
}

// describe says what an enabled catch-all rule did, for the record
func describe(rule *CatchAll) string {
	if rule == nil || !rule.Enabled || len(rule.Actions) == 0 {
		return ""
	}
	a := rule.Actions[0]
	switch a.Type {
	case "forward":
		return "forward to " + strings.Join(a.Value, ", ")
	case "worker":
		return "send to Worker " + strings.Join(a.Value, ", ")
	case "drop":
		return "drop mail"
	}
	return a.Type
}

func isNotFound(err error) bool {
	var apiErr *APIError
	return errors.As(err, &apiErr) && apiErr.NotFound
}

// explain turns err into a message for the operator, naming the permission
// the token lacks when Cloudflare refused it
func explain(err error, perm string) string {
	msg := err.Error()
	if perm != "" && IsDenied(err) {
		msg += ". Check that the token has " + perm + " for this domain or account"
	}
	return msg
}
