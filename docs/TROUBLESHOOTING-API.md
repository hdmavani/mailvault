# Dashboard and API Troubleshooting

maild serves the dashboard and the API on **one port** (9876 by default). nginx (or aaPanel's
reverse proxy) sends every path to it; the dashboard calls `/api` on its own origin. There is no
separate frontend service, no port 9877 and no `NEXT_PUBLIC_API_URL` to set.

```
Browser ──HTTPS──► nginx ──► maild 127.0.0.1:9876 ─┬─ /api/*, /health → API
                                                    └─ everything else → dashboard
```

## Quick diagnosis

```bash
./scripts/diagnose-api.sh https://mail.example.com
```

It checks the service, the port, the API and the dashboard, locally and through nginx. Watch for
**red ✗** markers.

## Common problems

### The page says "The dashboard is not included in this build of maild"

The binary was built with plain `go build`, which embeds no dashboard. Build with
`scripts/build.sh` (it builds the dashboard, then maild), or install a GitHub Release, whose
binaries include it. maild also logs `this build has no dashboard` at startup.

To serve a dashboard you built separately (`cd frontend && npm run build`), point `web.root` in
`maild.yaml` (or `MAIL_WEB_ROOT`) at its `out/` directory.

### The dashboard loads but the API gives 404 or 502

nginx doesn't send `/api` to maild. Use the single `location /` block from
`backend/configs/nginx.conf.example`:

```nginx
location / {
    proxy_pass http://127.0.0.1:9876;
    proxy_http_version 1.1;
    proxy_set_header Host $host;
    proxy_set_header X-Real-IP $remote_addr;
    proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
    proxy_set_header X-Forwarded-Proto $scheme;
    client_max_body_size 50M;
    proxy_buffering off;
    proxy_read_timeout 180s;    # sending can wait on the SMTP relay
    proxy_send_timeout 180s;
}
```

Then `sudo nginx -t && sudo systemctl reload nginx`.

**aaPanel:** Website → your site → Settings → **Reverse proxy**: target URL
`http://127.0.0.1:9876`, send domain `$host`. Remove any older `/api` location and any Node project
for the dashboard (`mailservice-dashboard` on port 9877): it is no longer needed.

### Upgraded maild but still see an old dashboard

An older nginx config that sends `/` to port 9877 still reaches the old Node dashboard. Point it
at 9876 as above, then stop the old service (see "Upgrading from a release with a separate
dashboard service" in [DEPLOY.md](./DEPLOY.md)). Browsers revalidate pages on every load, so a
normal reload picks up the new dashboard.

### Nothing answers

```bash
sudo systemctl status maild
sudo ss -tlnp | grep 9876
curl -s -o /dev/null -w '%{http_code}\n' http://127.0.0.1:9876/api/me    # 401: API up
curl -s -o /dev/null -w '%{http_code}\n' http://127.0.0.1:9876/login     # 200: dashboard up
sudo journalctl -u maild -n 50
```

## Browser checks

Open DevTools (F12) → **Network** and reload:

- API calls go to `https://mail.example.com/api/...` (same origin). Calls to any other host
  mean an old dashboard build is still being served.
- `401` on every call: the session ended, sign in again.
- `404` on `/api/...`: nginx isn't sending `/api` to maild.
- `502`/`504`: nginx can't reach maild; check the service.

The API sends no CORS headers: only the dashboard served by maild itself can call it from a
browser. A dashboard hosted on another origin is refused by design.

## After a fix

If mail should be arriving, make sure the Worker posts to the same host:

```bash
printf '%s' "https://mail.example.com/api/inbound/email" | npx wrangler secret put INBOUND_API
```

and send a test message to the domain. See [DEBUGGING_DROPPED_EMAILS.md](./DEBUGGING_DROPPED_EMAILS.md)
if it doesn't show up.
