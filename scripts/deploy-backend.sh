#!/bin/bash
set -e  # Exit on any error
export PATH="/usr/local/go/bin:$PATH"

echo "🚀 Deploying Mail Service Backend..."
echo ""

# Change to project directory
PROJECT_DIR="${PROJECT_DIR:-$(cd "$(dirname "$0")/.." && pwd)}"
cd "$PROJECT_DIR"
echo "✓ Changed to $PROJECT_DIR"

# Pull latest code
echo "📥 Pulling latest code from GitHub..."
git pull origin main
echo "✓ Code updated"

# Build binary
echo "🔨 Building Go binary..."
cd backend
go build -o bin/maild ./cmd/maild
cd ..
echo "✓ Binary built"

# Restart service
echo "🔄 Restarting maild service..."
sudo systemctl restart maild

# Wait a moment for service to start
sleep 2

# Show status
echo ""
echo "📊 Service Status:"
sudo systemctl status maild --no-pager -l

echo ""
echo "✅ Deployment complete!"
echo ""
echo "View logs with: sudo journalctl -u maild -f"
