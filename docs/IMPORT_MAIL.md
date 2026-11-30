# Importing old mail

## From the dashboard

Admins import under **Settings → Import mail**. Pick the inbox to import into, then either:

- **Resend:** paste a Resend API key with full access and choose **Find messages**. The page lists
  what Resend still has for that address, marks messages the inbox already holds, and imports the
  ones you tick, showing progress. The key is sent with each request and never saved.
- **.eml files:** drop the files on the page and choose **Import**.

Each message keeps the time it was first received: Resend's receive time, or the message's Date
header for files (a date in the future is capped at now). Messages the inbox already has (same
Message-ID) are skipped. The dashboard calls `POST /api/admin/import/resend/list`,
`/api/admin/import/resend/email` and `/api/admin/import/eml?address=`, one message per request
(admin and dashboard session only).

## From the command line

`import-eml` copies `.eml` files into one mailbox on this server. It stores
them the same way inbound mail is stored: the file goes into the mailstore
first, then its headers go into the database. The mail then shows up in the
dashboard like anything Cloudflare delivered. It works for any source that
gives you raw `.eml` files: Resend, a backup, an export from another provider.

It runs on the server with maild's own config. It never calls
`/api/inbound/email`, so that endpoint's Cloudflare IP and HMAC checks stay
unchanged.

## From Resend

Resend keeps received mail only for your plan's retention window. Mail older
than that can't be downloaded, so export soon.

1. Create a Resend API key (Resend dashboard → API Keys). Full access is
   needed to read received mail.
2. Download the raw messages for each address, on any machine with `curl` and `jq`:

   ```bash
   RESEND_API_KEY=re_xxx scripts/resend-export.sh info@example.com ./resend-export
   ```

   This writes `./resend-export/info@example.com/<resend-id>.eml` (attachments
   included). Run it again to pick up anything that failed. Resend matches the
   address exactly and case-sensitively.
3. Copy the folder to the server, then check what would be imported:

   ```bash
   sudo -u mailservice /opt/mailservice/current/bin/import-eml \
     -config /etc/mailservice/maild.yaml \
     -mailbox info@example.com -dry-run ./resend-export/info@example.com
   ```

4. Run it again without `-dry-run`.

Run it as the user maild runs as, so the files it writes are readable by maild.

## Rules

- The address's domain must already be configured (Settings → Domains).
- The mail goes to whoever holds the address now. If no one holds it, only
  admins can read it, and it moves to the account that is assigned the address later.
- A message whose `Message-ID` is already in that mailbox is skipped, so an
  import can be run more than once.
- Files over `storage.max_size_bytes` are skipped and listed.
- Each stored message is written to the audit log like inbound mail.
- The tool exits with status 1 if any file failed. Files that were skipped do not count as failures.
