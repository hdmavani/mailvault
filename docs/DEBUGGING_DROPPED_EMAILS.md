# Debugging Dropped Emails

This guide helps you identify why emails are being dropped between Cloudflare Email Routing and your backend server.

## Architecture Overview

```
Email Flow:
Internet → Cloudflare MX → Cloudflare Worker → Backend API → Disk + DB
                           ↑
                           Potential drop points
```

## Common Drop Reasons

### 1. **Cloudflare IP Validation Failure** (403 Forbidden)
**Symptom**: Backend rejects with "Forbidden: Request not from Cloudflare IP"

**Causes**:
- Backend IP allowlist is outdated or incomplete
- Request coming through proxy/load balancer with wrong IP
- Cloudflare IP ranges changed

**Check**:
```bash
# View backend logs for IP rejections
grep "Forbidden: Request not from Cloudflare IP" /path/to/logs

# Check current Cloudflare IPs: https://www.cloudflare.com/ips/
```

**Fix**:
- Update `backend/configs/maild.yaml` with current Cloudflare IP ranges
- If behind proxy, ensure `X-Forwarded-For` header is preserved

---

### 2. **HMAC Signature Mismatch** (403 Forbidden)
**Symptom**: Backend rejects with "Invalid signature"

**Causes**:
- Worker and backend have different HMAC secrets
- Clock skew between Cloudflare and backend (>300s)
- Encoding mismatch (UTF-8 vs other)

**Check Backend Logs**:
```bash
grep "rejected: HMAC verification failed" /path/to/logs
```

**Fix**:
- Verify the Worker's secret for the domain (`HMAC_KEY_EXAMPLE_COM` for example.com; `HMAC_KEY` on older one-domain Workers) matches the domain's HMAC secret in the backend database
- Check server time synchronization (use NTP)
- Ensure both worker and backend use UTF-8 encoding for secrets

---

### 3. **Unknown Domain** (403 Forbidden)
**Symptom**: Backend rejects with "Domain not configured"

**Causes**:
- Domain not registered in backend database
- Typo in domain name
- Database connection issue

**Check Backend Logs**:
```bash
grep "rejected: unknown domain" /path/to/logs
```

**Fix**:
- Add domain via backend API or database
- Verify domain spelling matches email routing configuration

---

### 4. **Missing Headers** (400 Bad Request)
**Symptom**: Backend rejects with "Missing required headers"

**Causes**:
- Worker not sending all required headers
- Header names case-sensitive mismatch
- Cloudflare Email Worker configuration issue

**Required Headers**:
- `Content-Type: message/rfc822`
- `X-Mail-Domain`
- `X-Mailbox`
- `X-Mail-Signature`
- `X-Mail-Timestamp`

**Check Backend Logs**:
```bash
grep "rejected: missing headers" /path/to/logs
```

---

### 5. **Email Too Large** (413 Request Entity Too Large)
**Symptom**: Backend rejects with "Email too large"

**Causes**:
- Email exceeds configured size limit (default: check config)

**Check Backend Logs**:
```bash
grep "rejected: email too large" /path/to/logs
```

**Fix**:
- Increase `storage.max_size_bytes` in `backend/configs/maild.yaml`
- Consider if large emails should be rejected (spam prevention)

---

### 6. **Storage Failure** (500 Internal Server Error)
**Symptom**: Email accepted but not stored

**Causes**:
- Disk full
- Permission issues on mailstore directory
- File system errors

**Check Backend Logs**:
```bash
grep "failed to store email" /path/to/logs
```

**Fix**:
- Check disk space: `df -h`
- Verify mailstore directory permissions
- Check file system integrity

---

### 7. **Database Insertion Failure** (500 Internal Server Error)
**Symptom**: Email stored on disk but not in database

**Causes**:
- Database connection lost
- Constraint violations
- Database full

**Check Backend Logs**:
```bash
grep "failed to insert email metadata" /path/to/logs
```

**Fix**:
- Check database connectivity
- Verify database schema is up to date
- Check database storage limits

---

## Diagnostic Steps

### Step 1: Check Cloudflare Worker Logs

1. Go to Cloudflare Dashboard → Workers & Pages → Your Worker
2. Click "Logs" or "Real-time Logs"
3. Look for errors in the worker execution

**What to look for**:
```javascript
// Success log
"Email forwarded successfully"

// Failure logs
"Backend rejected email" - Backend returned non-200 status
"Failed to forward email to backend" - Network or exception error
```

### Step 2: Check Backend Application Logs

```bash
# View recent logs
tail -f /path/to/backend/logs/maild.log

# Search for rejections
grep "rejected:" /path/to/backend/logs/maild.log

# Search for HMAC failures
grep "hmac_failure" /path/to/backend/logs/maild.log

# Search for storage errors
grep "failed to store" /path/to/backend/logs/maild.log
```

### Step 3: Test End-to-End Flow

Send a test email and trace it through the system:

```bash
# Send test email
echo "Test email body" | mail -s "Test Subject" test@yourdomain.com

# Watch logs in real-time
tail -f /path/to/backend/logs/maild.log
```

### Step 4: Verify Configuration

**Worker Environment Variables**:
```bash
# In Cloudflare Dashboard → Workers → Settings → Variables
INBOUND_API = https://your-backend.com/api/inbound/email
HMAC_KEY_EXAMPLE_COM = example.com's signing secret (one per domain)
```

**Backend Configuration** (`backend/configs/maild.yaml`):
```yaml
security:
  cloudflare_ip_ranges:
    - "173.245.48.0/20"
    - "103.21.244.0/22"
    # ... etc (get from https://www.cloudflare.com/ips/)

storage:
  max_size_bytes: 26214400  # 25MB
```

---

## Monitoring & Alerting

### Key Metrics to Monitor

1. **Worker Success Rate**
   - Check Cloudflare Analytics for worker execution failures
   - Alert if success rate < 99%

2. **Backend Error Rate**
   - Monitor 4xx/5xx response rates
   - Alert if error rate > 1%

3. **Storage Usage**
   - Monitor disk space
   - Alert if > 80% full

4. **Database Performance**
   - Monitor query times
   - Alert if insertion latency > 1s

### Automated Alerts

Create alerts for:
- Worker errors in Cloudflare (use Logpush or Workers Analytics)
- Backend log patterns (e.g., "rejected:", "failed to store")
- Disk space < 20% free
- Database connection failures

---

## Recovery Procedures

### If Emails Are Being Dropped

1. **Immediate**: Check Cloudflare Email Routing status in dashboard
2. **Review**: Worker logs for error patterns
3. **Review**: Backend logs for rejection reasons
4. **Fix**: Address root cause (see sections above)
5. **Test**: Send test email to verify fix
6. **Monitor**: Watch logs for 24-48 hours to ensure stability

### If Storage Is Full

1. Archive old emails to backup storage
2. Implement retention policy (delete emails > X days)
3. Increase disk space
4. Optimize storage (compress archived emails)

---

## Enhanced Logging (After Recent Updates)

### Worker Logs Now Include:

**Success**:
```json
{
  "message": "Email forwarded successfully",
  "mailbox": "user@domain.com",
  "domain": "domain.com",
  "id": "uuid",
  "size": 12345,
  "from": "sender@example.com"
}
```

**Rejection**:
```json
{
  "message": "Backend rejected email",
  "status": 403,
  "statusText": "Forbidden",
  "mailbox": "user@domain.com",
  "domain": "domain.com",
  "timestamp": 1234567890,
  "size": 12345,
  "errorBody": "Invalid signature\nReason: HMAC verification failed",
  "from": "sender@example.com"
}
```

### Backend Logs Now Include:

- IP validation rejections with client IP
- Missing header details (which headers are missing)
- HMAC failure reasons (timestamp skew, invalid signature)
- Unknown domain attempts
- Size limit violations
- Storage and database errors

---

## Quick Reference

| Error Code | Meaning | Most Likely Cause |
|------------|---------|-------------------|
| 400 | Bad Request | Missing headers or invalid Content-Type |
| 403 | Forbidden | IP validation, HMAC failure, or unknown domain |
| 413 | Too Large | Email exceeds size limit |
| 500 | Server Error | Storage failure or database error |

## Support

If you continue to experience dropped emails after following this guide:

1. Enable DEBUG logging in backend
2. Capture full request/response cycle
3. Check for network issues between Cloudflare and backend
4. Verify DNS configuration for your domain
5. Review Cloudflare Email Routing rules

---

**Last Updated**: Based on codebase as of latest commit
