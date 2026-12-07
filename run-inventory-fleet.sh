#!/usr/bin/env bash
# run-inventory-fleet.sh — run inventory-machine.sh on each Linux host, from VxAir.
#
# For each host it:
#   1. Checks key-based SSH works (no password prompts in the loop).
#   2. Runs inventory-machine.sh remotely, with sudo when passwordless sudo
#      is available, otherwise as the login user (reduced detail — the
#      report says so). Never hangs waiting for a password.
#   3. Saves the text report as inventory/<host>.txt and fetches the JSON
#      the remote run wrote as inventory/<host>.json.
#
# Usage (on VxAir, from this folder):
#   ./run-inventory-fleet.sh
# Override the SSH user:  SSH_USER=jon ./run-inventory-fleet.sh
#
# A failure on one host never stops the others; failures are listed in the
# summary and the script exits non-zero.

set -u
# NOTE: no `set -e` on purpose — per-host failures are collected, not fatal.

SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
INV="$SCRIPT_DIR/inventory-machine.sh"
OUT="$SCRIPT_DIR/inventory"
HOSTS="brain lab n7oob thinker mini"
SSH_USER="${SSH_USER:-$(id -un)}"   # $USER is not set in every shell; id -un always works

FAILED=""
SUCCEEDED=""
NO_SUDO=""

say()   { printf '\n==> %s\n' "$*"; }
ok()    { printf '  [ok] %s\n' "$*"; }
warn()  { printf '  [!!] %s\n' "$*"; }
note()  { printf '  %s\n' "$*"; }

[ -f "$INV" ] || { echo "inventory script not found: $INV" >&2; exit 2; }
mkdir -p "$OUT" || { echo "Cannot create $OUT" >&2; exit 1; }

for host in $HOSTS; do
  say "$host"

  # 1. Key-based SSH reachable?
  if ! ssh -o BatchMode=yes -o ConnectTimeout=10 "$SSH_USER@$host" true 2>/dev/null; then
    warn "cannot ssh to $host (key auth failed or host down) — skipped"
    FAILED="$FAILED $host"
    continue
  fi

  # 2. Prefer sudo (non-interactive). If it needs a password, run as the
  #    login user instead and say so — the loop never blocks on a prompt.
  if ssh -o BatchMode=yes "$SSH_USER@$host" 'sudo -n true' 2>/dev/null; then
    SUDO="sudo -n"
  else
    note "passwordless sudo is not available on $host (needs a password or a tty) — running without sudo (reduced detail)"
    note "for the full report, run on that host: ssh -t $host 'sudo ./inventory-machine.sh'"
    SUDO=""
    NO_SUDO="$NO_SUDO $host"
  fi

  # 3. Run the inventory remotely; the script prints its text report to
  #    stdout, which lands in the per-machine file. It also writes its
  #    .txt/.json into the remote home directory.
  ssh -o BatchMode=yes "$SSH_USER@$host" "$SUDO bash -s" < "$INV" > "$OUT/$host.txt" 2>&1
  rc=$?
  if [ "$rc" -ne 0 ]; then
    warn "inventory run failed on $host (exit $rc) — see $OUT/$host.txt"
    FAILED="$FAILED $host"
    continue
  fi
  ok "text report -> $OUT/$host.txt"

  # 4. Fetch the JSON the remote run wrote (newest match; the remote
  #    filename carries the remote hostname and a timestamp).
  JSON_REMOTE="$(ssh -o BatchMode=yes "$SSH_USER@$host" 'ls -t ~/inventory-*.json 2>/dev/null | head -1')"
  if [ -n "$JSON_REMOTE" ]; then
    if scp -q -o BatchMode=yes "$SSH_USER@$host:$JSON_REMOTE" "$OUT/$host.json" 2>/dev/null; then
      ok "JSON report  -> $OUT/$host.json"
    else
      warn "could not fetch $host JSON ($JSON_REMOTE)"
    fi
  else
    note "no JSON file found on $host (text report still saved)"
  fi
  SUCCEEDED="$SUCCEEDED $host"
done

printf '\n===== Summary =====\n'
[ -n "$SUCCEEDED" ] && printf 'Inventoried:%s\n' "$SUCCEEDED"
[ -n "$NO_SUDO" ] && printf 'Ran without sudo (reduced detail):%s\n' "$NO_SUDO"
[ -n "$FAILED" ] && printf 'Failed/skipped:%s\n' "$FAILED"
printf 'Output directory: %s\n' "$OUT"

[ -z "$FAILED" ]

