# Frontend Deployment with aaPanel

This guide shows how to deploy the Next.js frontend using aaPanel's Node.js manager.

## Prerequisites

- aaPanel installed on your VPS
- Node.js 18+ installed via aaPanel
- Project cloned to `/www/wwwroot/mailservice`

## Initial Setup

### 1. Create Node.js Project in aaPanel

1. Log into aaPanel web interface
2. Go to **Website** → **Node Project**
3. Click **Add Node Project**
4. Configure:
   - **Project Name**: `mailservice-dashboard`
   - **Project Directory**: `/www/wwwroot/mailservice/frontend`
   - **Startup File**: `npm`
   - **Run Parameters**: `start`
   - **Port**: `9877`
   - **Node Version**: Select Node.js 18+ or 20+
   - **Run Mode**: `Production`
5. Click **Submit**

### 2. Configure Environment

1. In the Node Project settings, click **Environment Variables**
2. Add:
   ```
   NODE_ENV=production
   ```
3. Save changes

### 3. Initial Build

```bash
cd /www/wwwroot/mailservice/frontend
npm install
npm run build
```

### 4. Start Application

In aaPanel Node Project manager:
1. Find `mailservice-dashboard`
2. Click **Start**
3. Verify status shows "Running"

## Deployment Updates

When you update the code, use the deployment script:

```bash
cd /www/wwwroot/mailservice
./scripts/deploy-frontend.sh
```

This script will:
- Pull latest code from Git
- Install dependencies
- Build production bundle

**After the script completes:**
1. Go to aaPanel → Website → Node Project
2. Find `mailservice-dashboard`
3. Click **Restart**

## Manual Deployment

If you prefer to deploy manually:

```bash
# 1. Navigate to project
cd /www/wwwroot/mailservice

# 2. Pull latest code
git pull origin main

# 3. Install dependencies
cd frontend
npm install

# 4. Build for production
npm run build

# 5. Restart in aaPanel
# Go to: Website → Node Project → mailservice-dashboard → Restart
```

## Nginx Configuration

aaPanel manages nginx for you, but ensure the proxy is configured:

### Option 1: Use aaPanel Reverse Proxy

1. Go to **Website** → Your domain → **Reverse Proxy**
2. Add proxy rules:
   - **Proxy Name**: `Frontend`
   - **Target URL**: `http://127.0.0.1:9877`
   - **Path**: `/` (or specific paths)
3. Save

### Option 2: Manual Nginx Config

Edit site configuration:

> **Put the `/api` block in the site's rewrite include**
> (`/www/server/panel/vhost/rewrite/node_MailService.conf`, the "URL rewrite" tab),
> not in the main configuration file. aaPanel regenerates the main file when the
> Node project's settings change and drops custom blocks, which sends every
> `/api/*` request, inbound mail included, to the frontend as a 404.

```nginx
# Backend API
location /api {
    proxy_pass http://127.0.0.1:9876;
    proxy_set_header Host $host;
    proxy_set_header X-Real-IP $remote_addr;
    proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
    proxy_set_header X-Forwarded-Proto $scheme;
    client_max_body_size 50M;
}

# Frontend
location / {
    proxy_pass http://127.0.0.1:9877;
    proxy_http_version 1.1;
    proxy_set_header Upgrade $http_upgrade;
    proxy_set_header Connection 'upgrade';
    proxy_set_header Host $host;
    proxy_cache_bypass $http_upgrade;
}
```

## Monitoring

### Check Application Status

**In aaPanel:**
- Website → Node Project → View `mailservice-dashboard` status
- Should show "Running" with green indicator

### View Logs

**In aaPanel:**
1. Website → Node Project → `mailservice-dashboard`
2. Click **Log** button to view application logs

**Or via command line:**
```bash
# Application logs (aaPanel stores them)
tail -f /www/server/nodejs/vhost/logs/mailservice-dashboard.log

# Or use aaPanel's log viewer in the web interface
```

## Troubleshooting

### Application Not Starting

**Check:**
1. Port 9877 is not already in use:
   ```bash
   sudo netstat -tlnp | grep 9877
   ```
2. Node.js version is compatible (18+)
3. Dependencies installed:
   ```bash
   cd /www/wwwroot/mailservice/frontend
   npm install
   ```
4. Build completed successfully:
   ```bash
   ls -lh .next/
   # Should see built files
   ```

### Port Conflicts

If port 9877 is in use:
1. Find what's using it:
   ```bash
   sudo lsof -i :9877
   ```
2. Either stop that service or change frontend port in:
   - `frontend/package.json` (start script)
   - aaPanel Node Project settings
   - Nginx configuration

### Application Crashes

**Check logs in aaPanel or:**
```bash
# View recent errors
cd /www/wwwroot/mailservice/frontend
npm start
# Watch for error messages
```

Common issues:
- Missing `.env.production` file
- Incorrect `NEXT_PUBLIC_API_URL`
- Port already in use
- Insufficient memory

## Auto-Start on Boot

aaPanel handles this automatically. To verify:

1. Website → Node Project → `mailservice-dashboard`
2. Ensure **Auto Start** is enabled (toggle should be green)

## Performance Tuning

### Enable Next.js Compression

Already enabled by default in production build.

### Adjust Memory Limit

In aaPanel Node Project settings:
1. Click **Edit** on `mailservice-dashboard`
2. Add to **Run Parameters**:
   ```
   --max-old-space-size=2048
   ```
   (Adjust MB as needed)

## Backup

Important directories to backup:
- `/www/wwwroot/mailservice/frontend/.env.production`
- Built files are regenerated, no need to backup `.next/`

## Security

1. **Ensure frontend only listens on localhost:**
   - Port 9877 should only be accessible via nginx
   - Verify firewall blocks direct access to 9877

2. **Keep dependencies updated:**
   ```bash
   cd /www/wwwroot/mailservice/frontend
   npm outdated
   npm update
   ```

3. **Monitor aaPanel security logs**

## Quick Reference

| Action | Method |
|--------|--------|
| **Deploy** | `./scripts/deploy-frontend.sh` then restart in aaPanel |
| **Start** | aaPanel → Node Project → Start |
| **Stop** | aaPanel → Node Project → Stop |
| **Restart** | aaPanel → Node Project → Restart |
| **Logs** | aaPanel → Node Project → Log |
| **Status** | aaPanel → Node Project → Check status |

## Related Documentation

- [SETUP.md](./SETUP.md) - Full deployment guide
- [Backend configs](../backend/configs/) - Nginx and backend configs
