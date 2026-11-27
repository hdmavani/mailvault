import path from 'path';

/** @type {import('next').NextConfig} */
const nextConfig = {
  env: {
    // An explicitly empty value means "same origin" (see lib/api.ts)
    NEXT_PUBLIC_API_URL: process.env.NEXT_PUBLIC_API_URL ?? 'http://localhost:9876',
  },
  // Release builds set NEXT_OUTPUT=standalone to get a self-contained
  // server.js that needs only Node at runtime (no npm install on the server).
  output: process.env.NEXT_OUTPUT === 'standalone' ? 'standalone' : undefined,
  // Pin the workspace root to this app. Otherwise a package-lock.json in any
  // parent directory makes Turbopack watch that whole tree.
  turbopack: {
    root: path.join(__dirname),
  },
};

export default nextConfig;
