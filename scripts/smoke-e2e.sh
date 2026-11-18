#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
ROOT_DIR="$(cd "${SCRIPT_DIR}/.." && pwd)"
CLI_BIN="${ROOT_DIR}/bin/sandbox-cli"

BASE_URL="${BASE_URL:-http://localhost:18080}"
TOKEN="${TOKEN:-}"

run_cli() {
  if [ -x "${CLI_BIN}" ]; then
    "${CLI_BIN}" "$@"
  else
    (cd "${ROOT_DIR}" && go run ./cmd/cli "$@")
  fi
}

discover_db_url() {
  if [ -n "${DATABASE_URL:-}" ]; then
    return
  fi
  if command -v docker >/dev/null 2>&1; then
    local pg_port
    pg_port=$(DOCKER_HOST="${DOCKER_HOST:-unix://${XDG_RUNTIME_DIR:-/run/user/$(id -u)}/podman/podman.sock}" \
      docker compose -f "${ROOT_DIR}/docker-compose.yml" port postgres 5432 2>/dev/null | awk -F: '{print $NF}' || true)
    if [ -n "${pg_port}" ]; then
      export DATABASE_URL="postgres://sandbox:sandbox@127.0.0.1:${pg_port}/sandbox?sslmode=disable"
      return
    fi
  fi
  if (echo >/dev/tcp/127.0.0.1/15432) >/dev/null 2>&1; then
    export DATABASE_URL="postgres://sandbox:sandbox@127.0.0.1:15432/sandbox?sslmode=disable"
  fi
}

if ! command -v jq >/dev/null 2>&1; then
  echo "jq is required for scripts/smoke-e2e.sh" >&2
  exit 1
fi

if ! command -v http >/dev/null 2>&1; then
  echo "httpie is required for scripts/smoke-e2e.sh" >&2
  exit 1
fi

echo "==> 1. Checking /status and /metrics on ${BASE_URL}"
http --print=b GET "${BASE_URL}/status" | jq .
http --print=b GET "${BASE_URL}/metrics" | grep -E "^(go_goroutines|process_cpu_seconds_total)" | head -n 4

discover_db_url
if [ -n "${DATABASE_URL:-}" ]; then
  echo "==> 1b. Verifying CLI user management (create -> list -> delete)"
  SMOKE_CLI_EMAIL="smoke-cli-$(date +%s)@example.com"
  CLI_USER_ID=$(run_cli user create "${SMOKE_CLI_EMAIL}")
  echo "   created CLI user ${CLI_USER_ID} (${SMOKE_CLI_EMAIL})"
  run_cli user list | grep -F "${CLI_USER_ID}" >/dev/null
  run_cli user delete "${CLI_USER_ID}" >/dev/null
  echo "   deleted CLI user ${CLI_USER_ID}"
fi

if [ -z "${TOKEN}" ]; then
  echo "==> Fetching Hydra token via scripts/get-token.sh"
  TOKEN=$(BASE_URL="${BASE_URL}" "${SCRIPT_DIR}/get-token.sh")
fi

AUTH_HEADER="Authorization: Bearer ${TOKEN}"

echo "==> 2. Checking /auth/me"
http --ignore-stdin --print=b GET "${BASE_URL}/auth/me" "${AUTH_HEADER}" | jq .

echo "==> 3. Creating project"
PROJ_JSON=$(http --ignore-stdin --print=b POST "${BASE_URL}/v1/projects" "${AUTH_HEADER}" name="smoke-project")
echo "${PROJ_JSON}" | jq .
PROJ_ID=$(echo "${PROJ_JSON}" | jq -r '.id')

echo "==> 4. Listing projects"
http --ignore-stdin --print=b GET "${BASE_URL}/v1/projects" "${AUTH_HEADER}" | jq .

echo "==> 5. Creating 5 sandboxes (free plan quota = 5)"
FIRST_SB_ID=""
for i in 1 2 3 4 5; do
  SB_JSON=$(http --ignore-stdin --print=b POST "${BASE_URL}/v1/projects/${PROJ_ID}/sandboxes" "${AUTH_HEADER}")
  SB_ID=$(echo "${SB_JSON}" | jq -r '.id')
  [ -z "${FIRST_SB_ID}" ] && FIRST_SB_ID="${SB_ID}"
  echo "   created sandbox ${i}: ${SB_ID}"
done

echo "==> 6. Verifying 6th sandbox hits 429 quota exceeded"
QUOTA_CODE=$(http --print=h --ignore-stdin POST "${BASE_URL}/v1/projects/${PROJ_ID}/sandboxes" "${AUTH_HEADER}" 2>/dev/null | awk 'NR==1 {print $2}')
echo "   6th sandbox HTTP status: ${QUOTA_CODE} (expected 429)"
[ "${QUOTA_CODE}" = "429" ]

echo "==> 7. Listing project sandboxes"
http --ignore-stdin --print=b GET "${BASE_URL}/v1/projects/${PROJ_ID}/sandboxes?limit=10" "${AUTH_HEADER}" | jq .

echo "==> 8. Stopping first sandbox (${FIRST_SB_ID})"
http --ignore-stdin --print=b DELETE "${BASE_URL}/v1/sandboxes/${FIRST_SB_ID}" "${AUTH_HEADER}" | jq .

echo "==> Smoke test passed!"
