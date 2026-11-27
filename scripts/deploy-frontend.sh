#!/bin/bash
set -e  # Exit on any error

echo "🚀 Deploying Mail Service Frontend..."
echo ""

# Change to project directory
PROJECT_DIR="${PROJECT_DIR:-$(cd "$(dirname "$0")/.." && pwd)}"
cd "$PROJECT_DIR/frontend"
echo "✓ Changed to $PROJECT_DIR"

# Pull latest code (if not already pulled by backend script)
echo "📥 Ensuring latest code..."
cd "$PROJECT_DIR"
git pull origin main
cd frontend
echo "✓ Code updated"

# Install dependencies
echo "📦 Installing dependencies..."
npm install
echo "✓ Dependencies installed"

# Build for production
echo "🔨 Building production bundle..."
npm run build
echo "✓ Build complete"

rm -rf /www/server/nginx/proxy_cache_dir/*
service nginx reload
systemctl reload nginx

printf "MailService\n" | bt 34

echo ""
echo "✅ Frontend build complete!"
echo ""
echo "📝 Next steps for aaPanel:"
echo "1. Go to aaPanel → Website → Your site → Node Project"
echo "2. Update startup file path if needed"
echo "3. Set port to 9877"
echo "4. Click 'Restart' to apply changes"
echo ""
echo "Or manually restart your Node.js application in aaPanel"
