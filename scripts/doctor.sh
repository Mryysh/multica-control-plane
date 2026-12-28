#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

fail=0
info() { printf '  %-10s %s\n' "$1" "$2"; }
need() {
  if ! command -v "$1" >/dev/null 2>&1; then
    echo "missing: $1 ($2)" >&2
    fail=1
  fi
}

echo "Multica Control Plane · doctor"
need go "Go 1.25+"
need make "GNU make"
need git "git"
need docker "Docker Engine"
need ss "iproute2 (ss)"
if command -v go >/dev/null 2>&1; then info go "$(go version)"; fi
if command -v make >/dev/null 2>&1; then info make "$(make --version | head -1)"; fi
if command -v docker >/dev/null 2>&1; then
  info docker "$(docker --version)"
  if docker compose version >/dev/null 2>&1; then info compose "$(docker compose version | head -1)"; else echo "missing: docker compose plugin" >&2; fail=1; fi
fi
if [ -x ./scripts/with-node.sh ] && ./scripts/with-node.sh node -v >/dev/null 2>&1; then
  info node "$(./scripts/with-node.sh node -v) (npm $(./scripts/with-node.sh npm -v))"
else
  echo "warning: WSL Node.js unavailable (source nvm or install Node $(cat .nvmrc 2>/dev/null || echo 24)); frontend commands will fail" >&2
fi

for port in 5434 8091; do
  if ss -ltn 2>/dev/null | grep -q ":$port "; then info port ":$port already listening (ok if it is this project)"; else info port ":$port free"; fi
done

if [ "$fail" -ne 0 ]; then
  echo "doctor: FAILED" >&2
  exit 1
fi
echo "doctor: OK"
