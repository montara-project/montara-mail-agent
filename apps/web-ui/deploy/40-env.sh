#!/bin/sh
set -eu

# Write runtime env for the SPA into /tmp/env.js (writable by the unprivileged
# nginx user and served at /env.js with Cache-Control: no-store).
api_url=$(printf '%s' "${API_URL:-}" | tr -d '\r\n' | sed 's/\\/\\\\/g; s/"/\\"/g')
printf 'window.__ENV__ = { API_URL: "%s" };\n' "$api_url" > /tmp/env.js
