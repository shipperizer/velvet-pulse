#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
ROOT_DIR="$(cd "${SCRIPT_DIR}/.." && pwd)"
CLI_BIN="${ROOT_DIR}/bin/sandbox-cli"

BASE_URL="${BASE_URL:-http://localhost:18080}"
TOKEN="${TOKEN:-}"
TARGET_USER_ID="${TARGET_USER_ID:-}"
TARGET_USER_EMAIL="${TARGET_USER_EMAIL:-}"
PROJECT_ID="${PROJECT_ID:-}"
REQUESTS="${REQUESTS:-10000}"
CONCURRENCY="${CONCURRENCY:-200}"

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
  echo "httpie is required for scripts/loadtest-highplan.sh" >&2
  exit 1
fi

if [ -z "${TOKEN}" ]; then
  echo "Usage: TOKEN='<jwt>' [TARGET_USER_ID='<uuid>' | TARGET_USER_EMAIL='<email>'] [PROJECT_ID='<uuid>'] $0"
  echo "Tip: Start the stack with 10000 req/min limits first:"
  echo "  RATE_LIMIT_USER_PER_MIN=10000 RATE_LIMIT_PROJECT_PER_MIN=10000 make up"
  exit 1
fi

AUTH_HEADER="Authorization: Bearer ${TOKEN}"

if [ -z "${PROJECT_ID}" ]; then
  PROJ_JSON=$(http --ignore-stdin --print=b POST "${BASE_URL}/v1/projects" "${AUTH_HEADER}" name="highplan-10k-proj")
  PROJECT_ID=$(echo "${PROJ_JSON}" | jq -r '.id')
  echo "==> Created project ${PROJECT_ID}"

  http --ignore-stdin --print=b PATCH "${BASE_URL}/v1/projects/${PROJECT_ID}/plan" "${AUTH_HEADER}" plan="pro" >/dev/null
  echo "==> Upgraded project ${PROJECT_ID} to pro plan (10000 req/min)"
fi

if [ -z "${TARGET_USER_ID}" ] && [ -n "${TARGET_USER_EMAIL}" ]; then
  discover_db_url
  TARGET_USER_ID=$(run_cli user create "${TARGET_USER_EMAIL}")
  echo "==> Provisioned user ${TARGET_USER_EMAIL} via CLI: ${TARGET_USER_ID}"
fi

if [ -n "${TARGET_USER_ID}" ]; then
  http --ignore-stdin POST "${BASE_URL}/v1/projects/${PROJECT_ID}/members" "${AUTH_HEADER}" user_id="${TARGET_USER_ID}" | jq .
  echo "==> Added user ${TARGET_USER_ID} to project ${PROJECT_ID}"
fi

TARGET="${BASE_URL}/v1/projects/${PROJECT_ID}/sandboxes"
echo "==> Load testing ${TARGET} (n=${REQUESTS}, c=${CONCURRENCY}, expected 10000/min cap)"
hey -n "${REQUESTS}" -c "${CONCURRENCY}" -H "${AUTH_HEADER}" "${TARGET}"
