# API Connection Troubleshooting

## Problem: Frontend Working But No Email List

**Symptom**: Frontend loads at `https://mail.example.com` but doesn't show emails.

**Root Cause**: Frontend can't communicate with backend API.

## Quick Diagnosis

Run the diagnostic script on your server:

```bash
cd /www/wwwroot/mailservice
./scripts/diagnose-api.sh
```

This will test all connection points and identify the exact issue.

## Common Issues and Fixes

### Issue 1: Nginx Not Configured in aaPanel (Most Common)

**Problem**: Nginx doesn't have `/api` location block to proxy to backend.

**Fix for aaPanel Users**:

1. Log into **aaPanel web interface**

2. Go to **Website** → Find your domain → Click **Settings** (gear icon)

3. Click **Configuration File** tab

4. Add this BEFORE the `location /` block:
   ```nginx
   # Backend API (Go service on port 9876)
   location /api {
       proxy_pass http://127.0.0.1:9876;
       proxy_set_header Host $host;
       proxy_set_header X-Real-IP $remote_addr;
       proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
       proxy_set_header X-Forwarded-Proto $scheme;
       client_max_body_size 50M;
       proxy_buffering off;
   }

   # Health check endpoint
   location /health {
       proxy_pass http://127.0.0.1:9876;
       access_log off;
   }
   ```

5. Update the `location /` block to use port **9877**:
   ```nginx
   location / {
       proxy_pass http://127.0.0.1:9877;
       proxy_http_version 1.1;
       proxy_set_header Upgrade $http_upgrade;
       proxy_set_header Connection 'upgrade';
       proxy_set_header Host $host;
       proxy_cache_bypass $http_upgrade;
   }
   ```

6. Click **Save** (aaPanel auto-reloads nginx)

7. Test:
   ```bash
   curl https://mail.example.com/api/emails
   ```

### Issue 2: Frontend Not Rebuilt

**Problem**: `.env.production` created but Next.js hasn't been rebuilt.

**Why**: Next.js bakes `NEXT_PUBLIC_*` variables at **build time**, not runtime.

**Fix**:

1. Verify environment file exists:
   ```bash
   cat /www/wwwroot/mailservice/frontend/.env.production
   ```

   Should show:
   ```
   NEXT_PUBLIC_API_URL=https://mail.example.com
   ```

2. Rebuild frontend:
   ```bash
   cd /www/wwwroot/mailservice/frontend
   npm run build
   ```

3. Restart in aaPanel:
   - Go to: **Website → Node Project**
   - Find: `mailservice-dashboard`
   - Click: **Restart**

### Issue 3: Backend Not Accessible

**Problem**: Backend service not running or not listening on port 9876.

**Fix**:

1. Check service status:
   ```bash
   sudo systemctl status maild
   ```

2. Check port:
   ```bash
   sudo netstat -tlnp | grep 9876
   ```

3. Test direct access:
   ```bash
   curl http://localhost:9876/api/emails
   ```

4. Check logs if issues:
   ```bash
   sudo journalctl -u maild -n 50
   ```

## Step-by-Step Resolution

### Step 1: Run Diagnostic

```bash
cd /www/wwwroot/mailservice
./scripts/diagnose-api.sh
```

Watch for **RED ✗** markers - these indicate problems.

### Step 2: Fix Nginx (If Test 6 Fails)

The diagnostic will show if nginx is not proxying correctly.

**For aaPanel**: Follow "Issue 1" instructions above to update nginx config via web interface.

**For Manual nginx**: Edit `/etc/nginx/sites-available/yoursite` using the template in `backend/configs/nginx.conf.example`.

### Step 3: Rebuild Frontend (If .env.production Changed)

```bash
cd /www/wwwroot/mailservice/frontend
npm run build
```

Then restart in aaPanel.

### Step 4: Verify Connection

```bash
# Test backend through nginx
curl https://mail.example.com/api/emails

# Should return:
{"emails":[...],"total":N,"limit":50,"offset":0}
```

### Step 5: Test in Browser

1. Open: `https://mail.example.com`
2. Open DevTools (F12) → **Network** tab
3. Refresh page
4. Look for API calls to `/api/emails`

**Success**: Status 200, response with email data
**Failure**: Status 502/504 (nginx can't reach backend) or 404 (nginx not configured)

## Browser Console Checks

Open browser console (F12) and check for errors:

### Good Signs:
```
✓ No CORS errors
✓ API calls to https://mail.example.com/api/emails
✓ Status 200 responses
```

### Bad Signs:
```
✗ CORS errors (means wrong API URL in frontend)
✗ 404 errors (nginx not configured for /api)
✗ 502/504 errors (backend not accessible)
✗ Calls to http://localhost:9876 (frontend not rebuilt)
```

## Quick Reference

| Issue | Symptom | Fix |
|-------|---------|-----|
| **Nginx not updated** | 404 or 502 on /api calls | Update nginx in aaPanel, save |
| **Frontend not rebuilt** | Calls to localhost:9876 | `npm run build`, restart aaPanel |
| **Backend down** | No response from localhost:9876 | `systemctl start maild` |
| **Wrong ports** | Connection refused | Check nginx: 9876 (backend), 9877 (frontend) |

## Complete Fix Workflow (aaPanel)

```bash
# 1. Update nginx via aaPanel web interface
# Website → Domain → Settings → Configuration File
# Add /api location block (see Issue 1 above)
# Save

# 2. Rebuild frontend
cd /www/wwwroot/mailservice/frontend
npm run build

# 3. Restart frontend in aaPanel
# Website → Node Project → mailservice-dashboard → Restart

# 4. Verify
curl https://mail.example.com/api/emails
# Should return JSON with email list

# 5. Test in browser
# Visit https://mail.example.com
# Check Network tab for API calls
```

## Still Not Working?

Check logs for clues:

```bash
# Backend logs
sudo journalctl -u maild -f

# Nginx access logs (aaPanel location)
tail -f /www/wwwlogs/mail.example.com.log

# Nginx error logs
tail -f /www/wwwlogs/mail.example.com.error.log
```

## Success Checklist

- [x] Backend running: `systemctl status maild` shows active
- [x] Port 9876 listening: `netstat -tlnp | grep 9876`
- [x] Backend responds locally: `curl http://localhost:9876/api/emails` returns JSON
- [x] Backend responds via nginx: `curl https://mail.example.com/api/emails` returns JSON
- [x] Frontend loads: `https://mail.example.com` accessible
- [x] Emails display in dashboard
- [ ] No errors in browser console

## Next Steps After Fix

1. **Update Cloudflare Worker** (if receiving emails):
   ```bash
   wrangler secret put INBOUND_API
   # Enter: https://mail.example.com/api/inbound/email
   ```

2. **Test email reception** by sending test email to your domain

3. **Monitor logs** for 24 hours to ensure stability
