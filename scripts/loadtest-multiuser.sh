#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
ROOT_DIR="$(cd "${SCRIPT_DIR}/.." && pwd)"
CLI_BIN="${ROOT_DIR}/bin/sandbox-cli"

BASE_URL="${BASE_URL:-http://localhost:18080}"
TOKEN_A="${TOKEN_A:-}"
TOKEN_B="${TOKEN_B:-}"
USER_B_ID="${USER_B_ID:-}"
USER_B_EMAIL="${USER_B_EMAIL:-}"
PROJECT_ID="${PROJECT_ID:-}"
REQUESTS="${REQUESTS:-200}"
CONCURRENCY="${CONCURRENCY:-15}"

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

if ! command -v hey >/dev/null 2>&1; then
  echo "hey is required: go install github.com/rakyll/hey@latest" >&2
  exit 1
fi

if ! command -v http >/dev/null 2>&1; then
  echo "httpie is required for scripts/loadtest-multiuser.sh" >&2
  exit 1
fi

if [ -z "${TOKEN_A}" ] || [ -z "${TOKEN_B}" ]; then
  echo "Usage: TOKEN_A='<jwt1>' TOKEN_B='<jwt2>' [USER_B_ID='<uuid>' | USER_B_EMAIL='<email>'] [PROJECT_ID='<uuid>'] $0"
  echo "Tip: Generate a dev token for testing with: bin/sandbox-cli token issue --dev --subject user-b@example.com"
  exit 1
fi

# Provision User A via /v1/projects
http --ignore-stdin --print=b GET "${BASE_URL}/v1/projects" "Authorization: Bearer ${TOKEN_A}" >/dev/null

# Provision User B via CLI if USER_B_EMAIL is given, otherwise discover via HTTP
if [ -z "${USER_B_ID}" ] && [ -n "${USER_B_EMAIL}" ]; then
  discover_db_url
  USER_B_ID=$(run_cli user create "${USER_B_EMAIL}")
  echo "==> Provisioned User B via CLI: ${USER_B_ID}"
elif [ -z "${USER_B_ID}" ]; then
  TMP_PROJ=$(http --ignore-stdin --print=b POST "${BASE_URL}/v1/projects" "Authorization: Bearer ${TOKEN_B}" name="user-b-bootstrap" | jq -r '.id')
  TMP_SB_JSON=$(http --ignore-stdin --print=b POST "${BASE_URL}/v1/projects/${TMP_PROJ}/sandboxes" "Authorization: Bearer ${TOKEN_B}")
  TMP_SB=$(echo "${TMP_SB_JSON}" | jq -r '.id')
  USER_B_ID=$(echo "${TMP_SB_JSON}" | jq -r '.created_by')
  http --ignore-stdin --print=b DELETE "${BASE_URL}/v1/sandboxes/${TMP_SB}" "Authorization: Bearer ${TOKEN_B}" >/dev/null
  echo "==> Provisioned User B: ${USER_B_ID}"
fi

if [ -z "${PROJECT_ID}" ]; then
  PROJ_JSON=$(http --ignore-stdin --print=b POST "${BASE_URL}/v1/projects" "Authorization: Bearer ${TOKEN_A}" name="multiuser-loadtest-proj")
  PROJECT_ID=$(echo "${PROJ_JSON}" | jq -r '.id')
  echo "==> Created shared project ${PROJECT_ID}"

  http --ignore-stdin POST "${BASE_URL}/v1/projects/${PROJECT_ID}/members" "Authorization: Bearer ${TOKEN_A}" user_id="${USER_B_ID}" | jq .
  echo "==> Added User B (${USER_B_ID}) to project ${PROJECT_ID}"
fi

TARGET="${BASE_URL}/v1/projects/${PROJECT_ID}/sandboxes"
echo "==> Concurrent multi-user spam against ${TARGET} (2 x ${REQUESTS} requests)"

hey -n "${REQUESTS}" -c "${CONCURRENCY}" -H "Authorization: Bearer ${TOKEN_A}" "${TARGET}" &
PID_A=$!

hey -n "${REQUESTS}" -c "${CONCURRENCY}" -H "Authorization: Bearer ${TOKEN_B}" "${TARGET}" &
PID_B=$!

wait "${PID_A}" "${PID_B}"
