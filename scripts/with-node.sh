#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"

if [ -s "${NVM_DIR:-$HOME/.nvm}/nvm.sh" ]; then
  export NVM_DIR="${NVM_DIR:-$HOME/.nvm}"
  # shellcheck disable=SC1091
  . "$NVM_DIR/nvm.sh"
  if [ -f "$ROOT/.nvmrc" ]; then
    nvm use --silent "$(cat "$ROOT/.nvmrc")" >/dev/null 2>&1 || true
  fi
fi

node_path="$(command -v node 2>/dev/null || true)"
case "$node_path" in
  ""|/mnt/*)
    echo "error: WSL Node.js not found. Run: source ~/.nvm/nvm.sh && nvm use $(cat "$ROOT/.nvmrc" 2>/dev/null || echo 24)" >&2
    exit 1
    ;;
esac

exec "$@"
