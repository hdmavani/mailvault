# Cloudflare-Based Mail Service

A self-hosted, Cloudflare-fronted email management system with web dashboard.

## 📬 How mail flows

| | How | What you need |
|---|---|---|
| **Receiving** | Cloudflare Email Routing → a small Email Worker → your server | A domain on Cloudflare (free plan). No mail ports are opened on your server |
| **Sending** | Your server → **your SMTP provider** → the recipient | SMTP credentials from a provider such as Resend, Brevo, Amazon SES, Mailgun or Postmark |
| **Between colleagues** | Delivered straight into the recipient's inbox on the same server | Nothing: works without any SMTP provider |

MailService doesn't send mail to the internet by itself, and Cloudflare Email Routing only
receives. To reach outside addresses, an admin adds an SMTP **host, port, username and
password** for each domain under **Settings → Domains → Sending**. Verify the domain with that
provider and add the DNS records it gives you (SPF, DKIM), keeping a **single SPF record**:
add the provider's `include:` to the one Email Routing created. Until a domain has SMTP set up,
its users can still mail each other, and messages to outside addresses are refused with a clear error.

[![CI](https://github.com/hdmavani/mailvault/actions/workflows/ci.yml/badge.svg)](https://github.com/hdmavani/mailvault/actions/workflows/ci.yml)

## 🚀 Deploy

On a Linux server with systemd, install with one command:

```bash
curl -fsSL https://github.com/hdmavani/mailvault/releases/latest/download/install.sh | sudo sh
```

It downloads the latest release, checks its checksum, creates the `mailservice` user, a config with
a new signing secret and the `maild` service, starts it and prints the first admin's password once.
Then put nginx and TLS in front (DEPLOY.md Step 5) and add your domain in the dashboard.

Upgrade later with one command. It backs up the database and config first and goes back to the
previous version if the new one doesn't start:

```bash
sudo mailservice-update
```

**Using an AI agent?** Give it [docs/AGENT_INSTALL.md](./docs/AGENT_INSTALL.md). It has a prompt to paste
into Claude Code, Codex or any agent with shell access, and walks the agent through installing,
putting nginx and TLS in front, checking each step and handing the Cloudflare and SMTP parts to you.

To set it up by hand instead, download a build from **[Releases](https://github.com/hdmavani/mailvault/releases)**
(one static `maild` for linux amd64/arm64 that serves the API and the dashboard on one port) and follow
**[docs/DEPLOY.md](./docs/DEPLOY.md)**: install, upgrade and rollback, written so a person or an
AI agent can run it step by step.

Maintainers publish a release by pushing a version tag: `git tag v1.2.3 && git push origin v1.2.3`.

## 📚 Documentation

- **[Project Overview](./cloudflare_based_mail_service_full_stack_project_overview.md)** - Complete architecture & design
- **[Agent Install](./docs/AGENT_INSTALL.md)** - Deploy with an AI agent, step by step
- **[Deploy Runbook](./docs/DEPLOY.md)** - Install, upgrade, rollback (start here)
- **[Setup Guide](./docs/SETUP.md)** - Background on each component
- **[Agent Access](./docs/AGENT_ACCESS.md)** - Connect Claude Code or any MCP client to a mailbox with scoped tokens
- **[Mobile Apps](./mobile/README.md)** - Native Android and iOS apps: build, run and what they do
- **[CLAUDE.md](./CLAUDE.md)** - Project guidelines for AI assistants
- **[AGENTS.md](./AGENTS.md)** - Agent roles and responsibilities

## ✨ Features

✅ **MVP Complete**
- ✉️ Receive emails via Cloudflare Email Routing
- 🔒 3-layer security (Cloudflare IP → HMAC → Timestamp)
- 💾 Store emails as `.eml` files with SQLite metadata
- 📖 Web dashboard for viewing emails
- 🌐 Multi-domain support
- 📥 Download raw `.eml` files
- 🧭 Step-by-step Cloudflare setup guide for each domain, with its worker script and secrets
- 📝 Message templates, inserted from the compose window
- ⭐ Favorites and tags, to find a message again; each reader's own
- 👤 Contacts: save the people you write to and pick them by name in To, Cc and Bcc
- 🏢 Company mail: everyone gets their own addresses; admins read every mailbox
- 📱 Native Android (Kotlin, Jetpack Compose) and iOS (SwiftUI) apps that sign in to your server: read, search, reply, forward, star, tag, file and send with attachments
- 🤖 Agent access: a built-in MCP endpoint and scoped, expiring, revocable tokens let AI agents read, draft or send mail for a user
- 📨 Mail between colleagues on hosted domains is delivered straight to their inbox, with no relay and no paid service. Sending to outside addresses uses your own SMTP credentials, set per domain

## 🛠️ Tech Stack

- **Backend**: Go (version in `backend/go.mod`) with SQLite (pure Go, no CGO)
- **Edge**: Cloudflare Workers (JavaScript)
- **Frontend**: Next.js 16 with TypeScript & Tailwind CSS
- **Mobile**: Kotlin with Jetpack Compose (Android), Swift with SwiftUI (iOS)
- **Storage**: Local `.eml` files (source of truth)

## 📦 Structure

```
mail-service/
├── backend/            # Go Backend
│   ├── cmd/maild/      # Binary entrypoint
│   ├── internal/       # Backend application code
│   ├── pkg/            # Reusable utilities
│   ├── configs/        # Configuration files
│   ├── go.mod
│   └── go.sum
├── frontend/           # Next.js Dashboard
├── mobile/             # Native apps: android/ (Kotlin) and ios/ (Swift)
├── worker/             # Cloudflare Email Worker
├── scripts/            # build.sh (one binary) and deployment scripts
└── docs/               # Documentation
```

## 🔧 Development

maild serves the API and the dashboard on **one port** (9876). The dashboard is built as static
files and embedded in the binary, and calls `/api` on its own origin, so there is no frontend
service and no API URL to configure.

### Build (one binary)
```bash
scripts/build.sh       # builds the dashboard, embeds it, builds backend/bin/maild and create-admin
```

### Run
```bash
cd backend
cp configs/maild.example.yaml configs/maild.yaml   # then edit it
./bin/maild                                        # API and dashboard on http://localhost:9876
```

A plain `go build ./cmd/maild` works too, but serves only the API (maild logs a warning).

### Frontend development
```bash
cd frontend
npm install
npm run dev            # http://localhost:3000, proxies /api to maild on :9876 (MAILD_URL to change)
```

### User Management
Create the first admin from the command line; everything after that happens in the dashboard: domains under **Settings → Domains**, accounts and their addresses under **Settings → Accounts**.
```bash
cd backend/
go build -o create-admin ./cmd/create-admin
./create-admin -config ./configs/maild.yaml -username admin1 -password "<a strong password>"
```

Each account is given one or more addresses (`alice@example.com`, `sales@example.com`) and reads and sends only as those. Several people can share a domain. Admins read every mailbox and can send as any address on a configured domain. Mail for an address no one holds is still stored; admins see it, and it moves to whoever is given that address first. Removing an address, or deleting an account, never hands that person's existing mail to someone else.

### Cloudflare Worker
The dashboard walks through this for each domain (**Settings → Domains → Setup guide**): DNS records, the worker script, its two secrets and the routing rule. Each domain has its own signing secret, so each gets its own worker.

**Connect automatically:** on the same page an admin follows a link that opens Cloudflare's Create Token form already filled in (an account policy with Workers: Edit, and a zone policy for the domain with Zone: Read, Zone Settings: Edit and Email Routing Rules: Edit), creates the token and pastes it back. maild then deploys the Worker with the domain's secrets, turns on Email Routing and points the catch-all and every enabled address rule at the Worker, so no address bypasses MailService. By default the token is used for that one request and not kept. With `cloudflare.token_key` set (the installer sets it), the admin can save the token, encrypted, so other domains in the same Cloudflare account connect in one click; the dashboard offers a saved token when one can see the domain, and otherwise asks for a new one. A saved token is a standing credential on the server: keep its zones and permissions narrow, give it an expiry, and delete it under Settings → Domains when it's no longer needed.

From the command line:
```bash
cd worker

# Configure secrets
wrangler secret put HMAC_KEY_EXAMPLE_COM   # one per domain: HMAC_KEY_ + domain, "-" as "__", "." as "_"
wrangler secret put INBOUND_API

# Deploy
wrangler deploy
```

## 🔐 Security

- HMAC secrets are randomly generated (32+ bytes)
- Unique secrets per domain for isolation
- Config files excluded from Git
- Backend behind HTTPS reverse proxy
- CORS configured for frontend access

## 🌟 Getting Started

See **[docs/DEPLOY.md](./docs/DEPLOY.md)** to deploy, and **[docs/SETUP.md](./docs/SETUP.md)** for background on each component.

## 📄 License

MIT
