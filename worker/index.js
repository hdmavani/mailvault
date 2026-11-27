export default {
  async email(message, env, ctx) {
    const timestamp = Math.floor(Date.now() / 1000);
    const mailbox = message.to;
    const domain = message.to.split('@')[1];

    try {
      // message.raw is a ReadableStream, convert to Uint8Array
      const reader = message.raw.getReader();
      const chunks = [];
      let totalLength = 0;

      while (true) {
        const { done, value } = await reader.read();
        if (done) break;
        chunks.push(value);
        totalLength += value.length;
      }

      // Combine all chunks into a single Uint8Array
      const emailBody = new Uint8Array(totalLength);
      let offset = 0;
      for (const chunk of chunks) {
        emailBody.set(chunk, offset);
        offset += chunk.length;
      }

      // Build HMAC message: timestamp + '\n' + emailBody
      const timestampBytes = new TextEncoder().encode(timestamp + '\n');
      const hmacMessage = new Uint8Array(timestampBytes.length + emailBody.length);
      hmacMessage.set(timestampBytes, 0);
      hmacMessage.set(emailBody, timestampBytes.length);

      // Import HMAC secret as CryptoKey (treat as UTF-8 string, same as backend)
      const keyData = new TextEncoder().encode(env.HMAC_KEY);
      const cryptoKey = await crypto.subtle.importKey(
        'raw',
        keyData,
        { name: 'HMAC', hash: 'SHA-256' },
        false,
        ['sign']
      );

      // Compute HMAC-SHA256 signature
      const sig = await crypto.subtle.sign(
        'HMAC',
        cryptoKey,
        hmacMessage
      );

      // Convert signature to hex (matching backend's hex encoding)
      const sigHex = Array.from(new Uint8Array(sig))
        .map(b => b.toString(16).padStart(2, '0'))
        .join('');

      // Forward to backend API with comprehensive error handling
      const response = await fetch(env.INBOUND_API, {
        method: 'POST',
        headers: {
          'Content-Type': 'message/rfc822',
          'X-Mail-Domain': domain,
          'X-Mailbox': mailbox,
          'X-Mail-Timestamp': timestamp.toString(),
          'X-Mail-Signature': sigHex
        },
        body: emailBody
      });

      // Check response status
      if (!response.ok) {
        const errorText = await response.text().catch(() => 'Unable to read error response');

        // Log comprehensive error details
        console.error('Backend rejected email', {
          status: response.status,
          statusText: response.statusText,
          mailbox: mailbox,
          domain: domain,
          timestamp: timestamp,
          size: emailBody.length,
          errorBody: errorText,
          from: message.from,
          headers: Object.fromEntries(response.headers)
        });

        // Throw error to trigger Cloudflare's email delivery failure
        throw new Error(`Backend returned ${response.status}: ${errorText}`);
      }

      // Parse success response
      const result = await response.json();
      console.log('Email forwarded successfully', {
        mailbox: mailbox,
        domain: domain,
        id: result.id,
        size: emailBody.length,
        from: message.from
      });

    } catch (error) {
      // Log detailed error for debugging
      console.error('Failed to forward email to backend', {
        error: error.message,
        stack: error.stack,
        mailbox: mailbox,
        domain: domain,
        from: message.from,
        timestamp: timestamp
      });

      // Re-throw to signal failure to Cloudflare
      // This ensures the email isn't marked as delivered
      throw error;
    }
  }
};
