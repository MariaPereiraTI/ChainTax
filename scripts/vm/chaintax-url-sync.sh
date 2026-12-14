#!/usr/bin/env bash
# Keeps the app pointed at the API when the public address of the tunnel changes.
#
#   chaintax-url-sync.sh [url]       # the URL, or the first line of $URL_FILE
#
# 1. checks that the address answers (GET <url>/v1/health);
# 2. sets the GitHub Actions variable EXPO_PUBLIC_CHAINTAX_API_URL to it, when it differs;
# 3. starts the Release workflow with "publish", which rebuilds the APK with that address and replaces
#    the release (the landing page then offers the new one).
#
# It does nothing when the variable already holds the address and a build was already asked for it, so
# running it on a timer is safe. A named tunnel never changes address and makes this a no-op.
#
# Settings come from ~/.config/chaintax/url-sync.env (mode 600), see url-sync.env.example. The GitHub
# token is only ever sent to the GitHub API and is never printed. Exit codes: 0 done or nothing to do,
# 2 bad address or settings, 3 the address does not answer (yet), 4 GitHub refused.

set -euo pipefail
umask 077

ENV_FILE="${CHAINTAX_URL_SYNC_ENV:-$HOME/.config/chaintax/url-sync.env}"
if [ -f "$ENV_FILE" ]; then
  mode="$(stat -c %a "$ENV_FILE")"
  if [ $(( 8#$mode & 8#077 )) -ne 0 ]; then
    echo "refusing to read $ENV_FILE: it holds a token and must not be readable by others (chmod 600)." >&2
    exit 2
  fi
  # shellcheck disable=SC1090
  . "$ENV_FILE"
fi

: "${GITHUB_TOKEN:?GITHUB_TOKEN is not set (see url-sync.env.example)}"
REPO="${GITHUB_REPO:-MariaPereiraTI/ChainTax}"
VAR_NAME="${VAR_NAME:-EXPO_PUBLIC_CHAINTAX_API_URL}"
WORKFLOW_FILE="${WORKFLOW_FILE:-release.yml}"
WORKFLOW_REF="${WORKFLOW_REF:-main}"
URL_FILE="${URL_FILE:-$HOME/apis/run/chaintax.url}"
STATE_DIR="${STATE_DIR:-$HOME/.local/state/chaintax-url-sync}"
API="${GITHUB_API:-https://api.github.com}"
HEALTH_TRIES="${HEALTH_TRIES:-12}"
HEALTH_WAIT="${HEALTH_WAIT:-5}"
DRY_RUN="${DRY_RUN:-0}"

log() { printf '%s chaintax-url-sync: %s\n' "$(date -u +%FT%TZ)" "$*"; }

url="${1:-}"
if [ -z "$url" ]; then
  [ -r "$URL_FILE" ] || { log "no address given and $URL_FILE is not readable"; exit 2; }
  url="$(head -n 1 "$URL_FILE" | tr -d '[:space:]')"
fi
url="${url%/}"

# https only (a tunnel always is), no path: the app appends /v1/... itself. The test suite is the only
# thing that sets the variable below, to talk to a server on localhost.
scheme='https'
[ "${CHAINTAX_URL_SYNC_ALLOW_HTTP:-0}" = "1" ] && scheme='https?'
if [[ ! "$url" =~ ^${scheme}://[A-Za-z0-9.-]+(:[0-9]+)?$ ]]; then
  log "not an API address: $url"
  exit 2
fi

mkdir -p "$STATE_DIR"
exec 9> "$STATE_DIR/lock"
if ! flock -n 9; then
  log "another run is in progress; it will see the same address"
  exit 0
fi

# GitHub API call: prints the HTTP status, leaves the body in $STATE_DIR/response.
# The token goes in through stdin (curl --config -), never on the command line where `ps` would show it.
github() {
  local method="$1" path="$2" body="${3:-}"
  local args=(--silent --show-error --max-time 30 --output "$STATE_DIR/response" --write-out '%{http_code}'
    --request "$method" --header 'Accept: application/vnd.github+json' --header 'X-GitHub-Api-Version: 2022-11-28')
  [ -n "$body" ] && args+=(--header 'Content-Type: application/json' --data "$body")
  printf 'header = "Authorization: Bearer %s"\n' "$GITHUB_TOKEN" | curl --config - "${args[@]}" "$API$path"
}

# 1. The address must answer. The tunnel prints its address a few seconds before it carries traffic.
answered=0
for ((i = 1; i <= HEALTH_TRIES; i++)); do
  code="$(curl --silent --output /dev/null --max-time 10 --write-out '%{http_code}' "$url/v1/health" || true)"
  if [ "$code" = "200" ]; then answered=1; break; fi
  [ "$i" -lt "$HEALTH_TRIES" ] && sleep "$HEALTH_WAIT"
done
if [ "$answered" != "1" ]; then
  log "$url does not answer /v1/health yet (last status ${code:-none}); nothing changed"
  exit 3
fi

# 2. The variable.
status="$(github GET "/repos/$REPO/actions/variables/$VAR_NAME" || true)"
current=""
case "$status" in
  200) current="$(sed -n 's/.*"value" *: *"\([^"]*\)".*/\1/p' "$STATE_DIR/response" | head -n 1)" ;;
  404) ;;
  *) log "GitHub answered $status reading $VAR_NAME (is the token allowed to read variables?)"; exit 4 ;;
esac
dispatched="$(cat "$STATE_DIR/dispatched" 2>/dev/null || true)"

if [ "$current" = "$url" ] && [ "$dispatched" = "$url" ]; then
  log "unchanged: $VAR_NAME is already $url and its build was asked for"
  exit 0
fi

if [ "$DRY_RUN" = "1" ]; then
  [ "$current" = "$url" ] || log "dry run: would set $VAR_NAME to $url (now: ${current:-unset})"
  log "dry run: would start $WORKFLOW_FILE on $WORKFLOW_REF with publish=true"
  exit 0
fi

if [ "$current" != "$url" ]; then
  if [ "$status" = "200" ]; then
    status="$(github PATCH "/repos/$REPO/actions/variables/$VAR_NAME" "{\"name\":\"$VAR_NAME\",\"value\":\"$url\"}" || true)"; want=204
  else
    status="$(github POST "/repos/$REPO/actions/variables" "{\"name\":\"$VAR_NAME\",\"value\":\"$url\"}" || true)"; want=201
  fi
  if [ "$status" != "$want" ]; then
    log "GitHub answered $status writing $VAR_NAME (is the token allowed to write variables?)"
    exit 4
  fi
  log "$VAR_NAME is now $url (was: ${current:-unset})"
fi

# 3. The rebuild. Written down only once GitHub accepted it, so a failure is retried on the next run.
status="$(github POST "/repos/$REPO/actions/workflows/$WORKFLOW_FILE/dispatches" "{\"ref\":\"$WORKFLOW_REF\",\"inputs\":{\"publish\":\"true\"}}" || true)"
if [ "$status" != "204" ]; then
  log "GitHub answered $status starting $WORKFLOW_FILE (is the token allowed to run workflows? is $WORKFLOW_REF the right branch?)"
  exit 4
fi
printf '%s\n' "$url" > "$STATE_DIR/dispatched"
log "rebuild started: $WORKFLOW_FILE on $WORKFLOW_REF with publish=true"
