# Mail Service Setup Guide

> **To deploy, follow [DEPLOY.md](./DEPLOY.md).** It is the maintained, step-by-step runbook
> (release downloads, systemd, nginx, upgrades, rollback). This guide explains the pieces in
> more depth; where the two differ, DEPLOY.md is right.

This guide walks you through setting up the self-hosted email management system from scratch.

## Prerequisites

- **Go** (the version in `backend/go.mod`), only if building from source
- **Cloudflare account** with Email Routing configured
- A **domain** pointing to Cloudflare nameservers
- A **VPS** (DigitalOcean, Linode, Hetzner, etc.) running Linux

## Part 1: Generate HMAC Secrets

Each domain needs a unique HMAC secret for security. Generate one using:

```bash
# Generate a 32-byte hex secret
openssl rand -hex 32
```

Save this output - you'll need it for both the backend config and Cloudflare Worker.

## Part 2: Configure Backend

### 1. Copy the Example Config

```bash
cp configs/maild.example.yaml configs/maild.yaml
```

### 2. Edit `configs/maild.yaml`

Update the following fields:

```yaml
# Server configuration
server:
  host: "0.0.0.0"  # Listen on all interfaces
  port: 9876        # HTTP port (use reverse proxy for HTTPS)

# Storage
storage:
  root: "./mailstore"       # Where .eml files will be stored
  max_size_bytes: 52428800  # 50MB limit

# Database (SQLite for MVP)
database:
  type: "sqlite"
  dsn: "file:./mail.db?mode=rwc&_journal_mode=WAL"

# Security - these Cloudflare IP ranges are current as of 2025
# Verify at: https://www.cloudflare.com/ips/
security:
  cloudflare_ips:
    - "173.245.48.0/20"
    - "103.21.244.0/22"
    # ... (keep all ranges from example file)

# Login tokens (required): openssl rand -hex 32
auth:
  jwt_secret: "YOUR_GENERATED_SECRET"

# Domains are not set here: add them in the dashboard (Settings > Domains),
# which generates each domain's HMAC secret for the Worker.

# Logger
logger:
  level: "INFO"  # Use "DEBUG" for troubleshooting
```

**Important**: Never commit `maild.yaml` to Git - it's already in `.gitignore`.

## Part 3: Build the Backend

```bash
# Build the binary
go build -o bin/maild ./cmd/maild

# The binary will be at ./bin/maild
```

## Part 4: Deploy Cloudflare Worker

### 1. Install Wrangler (Cloudflare CLI)

```bash
npm install -g wrangler
```

### 2. Authenticate with Cloudflare

```bash
wrangler login
```

### 3. Configure Worker Secrets

The worker serves all your domains. It needs one signing secret per domain, plus the inbound URL:

```bash
# Each domain's HMAC secret (Settings > Domains in the dashboard), named after the
# domain: HMAC_KEY_ + the domain in capitals, "-" as "__" and "." as "_"
wrangler secret put HMAC_KEY_EXAMPLE_COM

# Your backend API endpoint (e.g., https://mail.yourdomain.com/api/inbound/email)
wrangler secret put INBOUND_API
```

When prompted, paste:
- **HMAC_KEY_EXAMPLE_COM** (one per domain): the domain's secret from Settings > Domains
- **INBOUND_API**: `https://mail.example.com/api/inbound/email` (or your-domain.com)

### 4. Deploy the Worker

```bash
cd worker
wrangler deploy
```

Note the worker URL (e.g., `your-worker.workers.dev`).

## Part 5: Configure Cloudflare Email Routing

### 1. Enable Email Routing

1. In the Cloudflare dashboard, go to **Compute → Email Service → Email Routing**
2. Select **Onboard Domain**, pick your domain and select **Done**
3. Cloudflare adds and locks the MX, SPF and DKIM records. If it stops with error 2008, delete the
   old provider's MX records under **DNS → Records** and onboard again

### 2. Route the domain's mail to the Worker

1. In **Email Routing**, select your domain and open **Routing Rules**
2. Turn on the **Catch-all rule** so it shows as **Active**
3. **Action**: **Send to a Worker**, and select the worker you just deployed
4. Select **Save**

To take only some addresses, use **Create routing rule** for each one with the same action. Or add
`addresses = ["*@yourdomain.com"]` to `wrangler.toml` and `wrangler deploy` sets the catch-all for you.

The dashboard's **Settings → Domains → Setup guide → Connect automatically** does all of Part 5
and the worker deploy with one Cloudflare API token.

## Part 6: Run the Backend

### Option A: Direct Execution (Testing)

```bash
# Create storage directory
mkdir -p mailstore

# Run the server
./bin/maild

# Check health
curl http://localhost:9876/health
# Expected: {"status":"ok"}
```

### Option B: Systemd Service (Production)

Create `/etc/systemd/system/maild.service`:

```ini
[Unit]
Description=Mail Service Daemon
After=network.target

[Service]
Type=simple
User=root
WorkingDirectory=/opt/mailservice
ExecStart=/opt/mailservice/bin/maild
Restart=on-failure
RestartSec=5s

# Environment
Environment="CONFIG_PATH=/opt/mailservice/configs/maild.yaml"

[Install]
WantedBy=multi-user.target
```

Enable and start:

```bash
sudo systemctl daemon-reload
sudo systemctl enable maild
sudo systemctl start maild
sudo systemctl status maild
```

View logs:

```bash
sudo journalctl -u maild -f
```

## Part 7: Test Inbound Email

### 1. Send a Test Email

Send an email to `test@yourdomain.com` from Gmail or any email provider.

### 2. Check Server Logs

You should see log entries like:

```json
{
  "time": "2025-01-10T10:30:00Z",
  "level": "INFO",
  "msg": "inbound email received",
  "event": "email.inbound",
  "email_id": "550e8400-e29b-41d4-a716-446655440000",
  "domain": "yourdomain.com",
  "mailbox": "test@yourdomain.com",
  "sender": "user@gmail.com",
  "size_bytes": 2048
}
```

### 3. Verify Storage

Check that the `.eml` file was created:

```bash
ls -lh mailstore/yourdomain.com/test@yourdomain.com/2025/01/
# You should see a UUID.eml file
```

### 4. Query Database

```bash
sqlite3 mail.db
> SELECT id, subject, sender, received_at FROM emails ORDER BY received_at DESC LIMIT 5;
> .exit
```

### 5. Test Read API

```bash
# List all emails
curl http://localhost:9876/api/emails

# Get specific email
curl http://localhost:9876/api/emails/{email-id-from-above}

# Download raw .eml
curl http://localhost:9876/api/emails/{email-id}/raw -o email.eml
```

## Part 8: Add Reverse Proxy (Optional but Recommended)

Use Nginx or Caddy to add HTTPS:

### Nginx Example

```nginx
server {
    listen 443 ssl http2;
    server_name mail.yourdomain.com;

    ssl_certificate /etc/letsencrypt/live/mail.yourdomain.com/fullchain.pem;
    ssl_certificate_key /etc/letsencrypt/live/mail.yourdomain.com/privkey.pem;

    location / {
        proxy_pass http://127.0.0.1:9876;
        proxy_set_header Host $host;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;
    }
}
```

### Caddy Example (Simpler)

```
mail.yourdomain.com {
    reverse_proxy localhost:9876
}
```

Then update Cloudflare Worker's `INBOUND_API` secret to use HTTPS:

```bash
wrangler secret put INBOUND_API
# Enter: https://mail.yourdomain.com/api/inbound/email
```

## Troubleshooting

### Email Not Received

1. **Check Cloudflare Email Routing**: Dashboard → Compute → Email Service → Email Routing → your domain
2. **Check Worker Logs**: `wrangler tail` in the `worker/` directory
3. **Check Backend Logs**: `journalctl -u maild -f`
4. **Verify HMAC Secret**: Must match exactly between worker and backend

### HMAC Signature Errors

```json
{"event": "security.violation", "violation_type": "hmac_failure"}
```

**Causes**:
- HMAC secrets don't match between worker and backend
- Clock skew between Cloudflare and VPS (check with `date`)
- Worker not updated after code changes (redeploy with `wrangler deploy`)

### Cloudflare IP Rejected

```json
{"event": "security.violation", "violation_type": "invalid_source_ip"}
```

**Causes**:
- Cloudflare IP ranges outdated (update in `maild.yaml`)
- Request not going through Cloudflare (check worker deployment)
- Reverse proxy not forwarding `X-Forwarded-For` header

### Database Locked (SQLite)

```
database is locked
```

**Solution**: SQLite is configured with `SetMaxOpenConns(1)`. This error shouldn't occur unless you're running multiple instances pointing to the same DB file.

## Security Checklist

- [ ] HMAC secrets are randomly generated (32+ bytes)
- [ ] HMAC secrets are unique per domain
- [ ] `maild.yaml` is NOT committed to Git
- [ ] Backend is behind HTTPS (reverse proxy)
- [ ] Cloudflare IP ranges are up to date
- [ ] File permissions on `maild.yaml` are restrictive (`chmod 600`)
- [ ] Server firewall only allows ports 22 (SSH), 80/443 (HTTP/S)

## Next Steps

- Set up automated backups of `mail.db` and `mailstore/`
- Add log rotation for JSON logs
- Monitor disk space (`.eml` files add up quickly)
- Consider migrating to PostgreSQL for production
- Build a frontend dashboard (React/Next.js)
- Add full-text search (Meilisearch/OpenSearch)

## Production Recommendations

1. **Backups**: Daily backups of both `mail.db` and `mailstore/` directory
2. **Monitoring**: Set up alerts for disk space, HMAC failures, and server errors
3. **Log Rotation**: Use `logrotate` or similar to prevent disk fill
4. **Database Migrations**: For production, implement proper migration versioning
5. **Horizontal Scaling**: When needed, move to PostgreSQL and S3-compatible storage

## Part 9: User Management

To create an admin user for the dashboard, use the `create-admin` tool included in the backend:

```bash
cd backend/

# Build the tool
go build -o create-admin ./cmd/create-admin

# Create a user (replace credentials as needed)
./create-admin -config ./configs/maild.yaml -username admin1 -password "Test@123"
```

## Getting Help

- Review logs: `journalctl -u maild -f`
- Enable debug logging: Set `logger.level: "DEBUG"` in `maild.yaml`
- Check architecture: See `cloudflare_based_mail_service_full_stack_project_overview.md`
- GitHub Issues: https://github.com/hdmavani/mailvault/issues
