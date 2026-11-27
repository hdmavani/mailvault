# Security Policy

MailService receives and stores real email, so security reports are taken seriously.

## Reporting a vulnerability

Please **do not open a public issue** for security problems.

Report privately through GitHub: **Security → Report a vulnerability** on this repository
(GitHub private vulnerability reporting). Include:

- what an attacker can do, and what they need first (network position, an account, a domain secret)
- steps or a request that reproduces it
- the commit or release you tested

You should get a first reply within a week. Please give a reasonable window for a fix before
disclosing publicly.

## Scope

Especially in scope:

- the inbound path: Cloudflare IP check (`security.HopIP`), HMAC signature and timestamp checks,
  payload limits (`POST /api/inbound/email`)
- mailbox isolation: one user reading, sending as, or claiming another user's mail or addresses
- authentication, sessions, login rate limiting, and client-address handling (`security.ClientIP`)
- rendering of untrusted email HTML in the dashboard

Out of scope: spam filtering, and issues that require an already-compromised server or admin account.

## Operating it safely

- Generate each domain's HMAC secret with `scripts/generate-hmac-secret.sh` and never commit it.
- Keep `backend/configs/maild.yaml` and `frontend/.env.production` out of version control.
- Expose `maild` only behind an HTTPS reverse proxy; list that proxy in `security.trusted_proxies`.
