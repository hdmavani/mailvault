#!/bin/bash
# Diagnostic script for Mail Service API connectivity

echo "🔍 Mail Service API Diagnostic Tool"
echo "===================================="
echo ""

# Colors for output
GREEN='\033[0;32m'
RED='\033[0;31m'
YELLOW='\033[1;33m'
NC='\033[0m' # No Color

# Usage: ./scripts/diagnose-api.sh https://mail.example.com
PUBLIC_URL="${1:-${PUBLIC_URL:-}}"
if [ -z "$PUBLIC_URL" ]; then
    echo "Usage: $0 <public URL, e.g. https://mail.example.com>"
    exit 1
fi
PROJECT_DIR="${PROJECT_DIR:-$(cd "$(dirname "$0")/.." && pwd)}"

# Test 1: Backend service status
echo "1️⃣  Checking backend service status..."
if systemctl is-active --quiet maild; then
    echo -e "${GREEN}✓ Backend service is running${NC}"
    systemctl status maild --no-pager | grep "Active:"
else
    echo -e "${RED}✗ Backend service is NOT running${NC}"
    echo "   Run: sudo systemctl start maild"
    exit 1
fi
echo ""

# Test 2: Backend listening on port 9876
echo "2️⃣  Checking if backend is listening on port 9876..."
if sudo netstat -tlnp | grep -q ":9876"; then
    echo -e "${GREEN}✓ Backend is listening on port 9876${NC}"
    sudo netstat -tlnp | grep ":9876"
else
    echo -e "${RED}✗ Nothing listening on port 9876${NC}"
    echo "   Check backend logs: sudo journalctl -u maild -n 50"
    exit 1
fi
echo ""

# Test 3: Direct backend API call (localhost)
echo "3️⃣  Testing backend API directly (localhost:9876)..."
RESPONSE=$(curl -s -o /dev/null -w "%{http_code}" http://localhost:9876/api/emails 2>/dev/null)
if [ "$RESPONSE" = "200" ]; then
    echo -e "${GREEN}✓ Backend API responds: HTTP $RESPONSE${NC}"
    echo "   Sample response:"
    curl -s http://localhost:9876/api/emails | jq '.' || curl -s http://localhost:9876/api/emails
elif [ "$RESPONSE" = "401" ]; then
    echo -e "${GREEN}✓ Backend API responds: HTTP $RESPONSE (Protected)${NC}"
    echo "   Service is running and authentication is enforcing."
else
    echo -e "${RED}✗ Backend API failed: HTTP $RESPONSE${NC}"
    echo "   Check backend logs: sudo journalctl -u maild -n 50"
    exit 1
fi
echo ""

# Test 4: Nginx configuration check
echo "4️⃣  Checking nginx configuration..."
if sudo nginx -t 2>&1 | grep -q "syntax is ok"; then
    echo -e "${GREEN}✓ Nginx configuration is valid${NC}"
else
    echo -e "${RED}✗ Nginx configuration has errors${NC}"
    sudo nginx -t
    exit 1
fi
echo ""

# Test 5: Check if nginx is running
echo "5️⃣  Checking if nginx is running..."
if systemctl is-active --quiet nginx; then
    echo -e "${GREEN}✓ Nginx is running${NC}"
else
    echo -e "${RED}✗ Nginx is NOT running${NC}"
    echo "   Run: sudo systemctl start nginx"
    exit 1
fi
echo ""

# Test 6: Backend through nginx (HTTPS)
echo "6️⃣  Testing backend API through nginx (HTTPS)..."
RESPONSE=$(curl -k -s -o /dev/null -w "%{http_code}" $PUBLIC_URL/api/emails 2>/dev/null)
if [ "$RESPONSE" = "200" ]; then
    echo -e "${GREEN}✓ Backend accessible through nginx: HTTP $RESPONSE${NC}"
    echo "   Sample response:"
    curl -k -s $PUBLIC_URL/api/emails | jq '.' || curl -k -s $PUBLIC_URL/api/emails
elif [ "$RESPONSE" = "401" ]; then
    echo -e "${GREEN}✓ Backend accessible through nginx: HTTP $RESPONSE (Protected)${NC}"
    echo "   Service is accessible and authentication is working."
else
    echo -e "${RED}✗ Backend NOT accessible through nginx: HTTP $RESPONSE${NC}"
    echo ""
    echo -e "${YELLOW}   This is likely the problem!${NC}"
    echo "   Possible causes:"
    echo "   - Nginx not configured to proxy /api to port 9876"
    echo "   - Nginx config needs to be updated and reloaded"
    echo ""
    echo "   For aaPanel users:"
    echo "   1. Go to aaPanel → Website → your site → Settings"
    echo "   2. Click 'Configuration File' tab"
    echo "   3. Add location block for /api proxying to port 9876"
    echo "   4. Save (aaPanel will reload nginx automatically)"
fi
echo ""

# Test 7: Frontend status
echo "7️⃣  Checking frontend status..."
if curl -k -s -o /dev/null -w "%{http_code}" $PUBLIC_URL/ | grep -q "200"; then
    echo -e "${GREEN}✓ Frontend is accessible${NC}"
else
    echo -e "${YELLOW}⚠ Frontend may not be accessible${NC}"
fi
echo ""

# Test 8: Check if frontend has correct environment
echo "8️⃣  Checking frontend environment configuration..."
if [ -f "$PROJECT_DIR/frontend/.env.production" ]; then
    echo -e "${GREEN}✓ .env.production file exists${NC}"
    echo "   Content:"
    cat $PROJECT_DIR/frontend/.env.production
    echo ""
    echo -e "${YELLOW}   ⚠ Remember: Next.js bakes environment variables at BUILD time${NC}"
    echo "   If you just created .env.production, you MUST rebuild:"
    echo "   cd $PROJECT_DIR/frontend"
    echo "   npm run build"
    echo "   Then restart in aaPanel: Website → Node Project → Restart"
else
    echo -e "${RED}✗ .env.production file missing${NC}"
    echo "   Create it with:"
    echo "   echo NEXT_PUBLIC_API_URL=$PUBLIC_URL > $PROJECT_DIR/frontend/.env.production"
    echo "   Then rebuild and restart"
fi
echo ""

# Summary
echo "=================================="
echo "📊 Summary"
echo "=================================="
echo ""
echo "Common issues and fixes:"
echo ""
echo "1. If backend API fails through nginx (test 6):"
echo "   → Update nginx config in aaPanel to proxy /api to localhost:9876"
echo "   → See: backend/configs/nginx.conf.example for reference"
echo ""
echo "2. If frontend shows old API URL in browser Network tab:"
echo "   → Rebuild frontend: npm run build"
echo "   → Restart in aaPanel"
echo ""
echo "3. If CORS errors appear:"
echo "   → Should not happen with same-domain setup"
echo "   → Verify NEXT_PUBLIC_API_URL uses same domain (not localhost)"
echo ""
