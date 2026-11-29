# 🔍 Email Drop Quick Reference Card

## ⚡ Quick Diagnosis Commands

### 1. Check Cloudflare Worker Logs
```bash
npx wrangler tail --format=pretty
```
**Or:** Cloudflare Dashboard → Workers & Pages → [Your Worker] → Logs

### 2. Check Backend Logs
```bash
./scripts/check-email-drops.sh /path/to/backend/logs/maild.log
```
**Or:**
```bash
tail -f /var/log/maild/maild.log | grep -E 'rejected:|failed to'
```

### 3. Validate Configuration
```bash
./scripts/validate-config.sh
```

## 📊 Error Code Cheat Sheet

| Code | Meaning | Check This |
|------|---------|-----------|
| **403** | Forbidden | IP validation, HMAC mismatch, or unknown domain |
| **400** | Bad Request | Missing headers or invalid content-type |
| **413** | Too Large | Email exceeds size limit in config |
| **500** | Server Error | Disk full, DB error, or permission issues |

## 🎯 Top 5 Drop Causes

### 1️⃣ HMAC Secret Mismatch
**Symptom:** Backend logs show `rejected: HMAC verification failed`

**Quick Fix:**
```bash
# Verify worker env matches domain secret in backend DB
# Update in Cloudflare: Workers → mailservice-inbound → Settings → Variables → HMAC_KEY_<DOMAIN>
```

### 2️⃣ Cloudflare IP Not Allowed
**Symptom:** Backend logs show `Forbidden: Request not from Cloudflare IP`

**Quick Fix:**
```bash
# Update backend/configs/maild.yaml with latest IPs from:
# https://www.cloudflare.com/ips/
```

### 3️⃣ Unknown Domain
**Symptom:** Backend logs show `rejected: unknown domain`

**Quick Fix:**
```bash
# Add domain to backend database via API or SQL
```

### 4️⃣ Timestamp Skew
**Symptom:** Backend logs show `timestamp outside allowed skew`

**Quick Fix:**
```bash
# Sync server time
sudo ntpdate -s time.nist.gov
```

### 5️⃣ Disk Full
**Symptom:** Backend logs show `failed to store email`

**Quick Fix:**
```bash
# Check disk space
df -h /path/to/mailstore

# Clean up old emails or add more storage
```

## 🔧 Common Fixes

### Update Cloudflare IP Ranges
```yaml
# backend/configs/maild.yaml
security:
  cloudflare_ip_ranges:
    - "173.245.48.0/20"
    - "103.21.244.0/22"
    # ... get full list from cloudflare.com/ips
```

### Update HMAC Secret
```bash
# 1. Generate new secret
openssl rand -hex 32

# 2. Update in Cloudflare Worker env variables
# 3. Update in backend database for the domain
```

### Increase Email Size Limit
```yaml
# backend/configs/maild.yaml
storage:
  max_size_bytes: 52428800  # 50MB
```

## 📝 Log Patterns to Search For

### Success
```bash
grep "Email forwarded successfully" cloudflare-worker.log
grep "audit_inbound" backend.log
```

### Rejections
```bash
grep "rejected:" backend.log
grep "Backend rejected email" cloudflare-worker.log
```

### Errors
```bash
grep "failed to store" backend.log
grep "failed to insert" backend.log
grep "Failed to forward email" cloudflare-worker.log
```

## 🚀 After Fixing Issues

### 1. Deploy Changes
```bash
# Worker
cd worker && npx wrangler publish

# Backend
cd backend && go build -o bin/maild ./cmd/maild
# Restart service
```

### 2. Test
```bash
# Send test email
echo "Test $(date)" | mail -s "Test Email" test@yourdomain.com

# Watch logs
tail -f /var/log/maild/maild.log
```

### 3. Monitor
```bash
# Real-time monitoring
tail -f /var/log/maild/maild.log | grep --line-buffered -E 'rejected:|failed to|audit_inbound'
```

## 📚 Documentation Files

- **DEBUGGING_DROPPED_EMAILS.md** - Comprehensive debugging guide
- **scripts/check-email-drops.sh** - Automated log analysis
- **scripts/validate-config.sh** - Configuration validator

## 🆘 Still Having Issues?

1. ✅ Run configuration validator: `./scripts/validate-config.sh`
2. ✅ Check both Cloudflare and backend logs simultaneously
3. ✅ Verify time synchronization between systems
4. ✅ Test with a simple test email
5. ✅ Check network connectivity between Cloudflare and backend
6. ✅ Review DNS/MX records configuration

## 📊 Monitoring Setup

### Recommended Alerts
- ❌ Error rate > 1% in worker logs
- ❌ Rejection count > 5 in 5 minutes
- ❌ No successful emails in 1 hour (if expecting traffic)
- ❌ Disk space < 20%
- ❌ Database connection failures

### Health Check
```bash
# Daily
./scripts/check-email-drops.sh /var/log/maild/maild.log | mail -s "Daily Email Health" admin@yourdomain.com

# Real-time
watch -n 60 './scripts/check-email-drops.sh /var/log/maild/maild.log'
```

---

**Remember:** Your worker now validates responses and logs errors. Check Cloudflare logs first for immediate feedback on what's failing.
