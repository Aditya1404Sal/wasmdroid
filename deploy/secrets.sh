#!/bin/bash
# Puts the Worker's two secrets through stdin (never printed): TURNSTILE_SECRET from ~/.config/wasmdroid/cloudflare.env,
# and COOKIE_KEY = 32 fresh random bytes as hex (kept nowhere else: losing it only means everyone signs in again).
#   secrets.sh <wrangler config, e.g. wrangler.jsonc>
set -euo pipefail
cfg=${1:?config}
D=$(cd "$(dirname "$0")" && pwd)
F=$HOME/.config/wasmdroid/cloudflare.env
grep -q '^TURNSTILE_SECRET=.' "$F" || { echo "secrets.sh: no TURNSTILE_SECRET line in the env file" >&2; exit 1; }
sed -n 's/^TURNSTILE_SECRET=//p' "$F" | head -1 | tr -d '[:space:]' | "$D/wr.sh" secret put TURNSTILE_SECRET --config "$cfg" >/dev/null
openssl rand -hex 32 | tr -d '\n' | "$D/wr.sh" secret put COOKIE_KEY --config "$cfg" >/dev/null
echo "secrets.sh: TURNSTILE_SECRET and COOKIE_KEY set for $cfg"
