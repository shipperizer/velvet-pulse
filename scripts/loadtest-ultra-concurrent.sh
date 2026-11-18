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

PLAN_NAME="${PLAN_NAME:-ultra-20k}"
MAX_SANDBOXES="${MAX_SANDBOXES:-10000}"
PROJECT_RATE_LIMIT="${PROJECT_RATE_LIMIT:-25000}"
USER_RATE_LIMIT="${USER_RATE_LIMIT:-15000}"

REQUESTS="${REQUESTS:-20000}"
CONCURRENCY="${CONCURRENCY:-200}"
QPS_PER_USER="${QPS_PER_USER:-0}" # 0 = unthrottled (or set >0 to cap per-worker QPS)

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

for bin in hey http jq; do
  if ! command -v "${bin}" >/dev/null 2>&1; then
    echo "${bin} is required for scripts/loadtest-ultra-concurrent.sh" >&2
    exit 1
  fi
done

if [ -z "${TOKEN_A}" ]; then
  echo "==> Fetching User A token via scripts/get-token.sh"
  TOKEN_A=$(BASE_URL="${BASE_URL}" "${SCRIPT_DIR}/get-token.sh")
fi

if [ -z "${TOKEN_B}" ]; then
  echo "==> TOKEN_B not provided; fetching a second Hydra token via scripts/get-token.sh (pass TOKEN_B='<jwt2>' for a distinct user)"
  TOKEN_B=$(BASE_URL="${BASE_URL}" "${SCRIPT_DIR}/get-token.sh")
fi

discover_db_url
if [ -z "${DATABASE_URL:-}" ]; then
  echo "DATABASE_URL is required to create plan '${PLAN_NAME}' (max_sandboxes=${MAX_SANDBOXES}, rpm=${PROJECT_RATE_LIMIT})" >&2
  exit 1
fi

echo "==> Ensuring high-throughput plan '${PLAN_NAME}' (max_sandboxes=${MAX_SANDBOXES}, project_rpm=${PROJECT_RATE_LIMIT}, user_rpm=${USER_RATE_LIMIT})"
run_cli plan create "${PLAN_NAME}" \
  --max-sandboxes "${MAX_SANDBOXES}" \
  --project-rate-limit "${PROJECT_RATE_LIMIT}" \
  --user-rate-limit "${USER_RATE_LIMIT}"

# Provision User A
http --ignore-stdin --print=b GET "${BASE_URL}/v1/projects" "Authorization: Bearer ${TOKEN_A}" >/dev/null

# Provision User B
if [ -z "${USER_B_ID}" ] && [ -n "${USER_B_EMAIL}" ]; then
  USER_B_ID=$(run_cli user create "${USER_B_EMAIL}")
  echo "==> Provisioned User B via CLI: ${USER_B_ID}"
elif [ -z "${USER_B_ID}" ]; then
  TMP_PROJ=$(http --ignore-stdin --print=b POST "${BASE_URL}/v1/projects" "Authorization: Bearer ${TOKEN_B}" name="ultra-user-b-bootstrap" | jq -r '.id')
  TMP_SB_JSON=$(http --ignore-stdin --print=b POST "${BASE_URL}/v1/projects/${TMP_PROJ}/sandboxes" "Authorization: Bearer ${TOKEN_B}")
  TMP_SB=$(echo "${TMP_SB_JSON}" | jq -r '.id')
  USER_B_ID=$(echo "${TMP_SB_JSON}" | jq -r '.created_by')
  if [ -z "${USER_B_ID}" ] || [ "${USER_B_ID}" = "null" ]; then
    echo "Failed to resolve User B ID from sandbox response: ${TMP_SB_JSON}" >&2
    exit 1
  fi
  http --ignore-stdin --print=b DELETE "${BASE_URL}/v1/sandboxes/${TMP_SB}" "Authorization: Bearer ${TOKEN_B}" >/dev/null
  echo "==> Provisioned User B: ${USER_B_ID}"
fi

if [ -z "${PROJECT_ID}" ]; then
  PROJ_JSON=$(http --ignore-stdin --print=b POST "${BASE_URL}/v1/projects" "Authorization: Bearer ${TOKEN_A}" name="ultra-20k-shared-proj")
  PROJECT_ID=$(echo "${PROJ_JSON}" | jq -r '.id')
  echo "==> Created shared project ${PROJECT_ID}"

  http --ignore-stdin --print=b PATCH "${BASE_URL}/v1/projects/${PROJECT_ID}/plan" "Authorization: Bearer ${TOKEN_A}" plan="${PLAN_NAME}" >/dev/null
  echo "==> Upgraded project ${PROJECT_ID} to plan '${PLAN_NAME}'"

  http --ignore-stdin POST "${BASE_URL}/v1/projects/${PROJECT_ID}/members" "Authorization: Bearer ${TOKEN_A}" user_id="${USER_B_ID}" | jq .
  echo "==> Added User B (${USER_B_ID}) to project ${PROJECT_ID}"
fi

TARGET="${BASE_URL}/v1/projects/${PROJECT_ID}/sandboxes"
echo "==> Concurrent high-throughput load test against ${TARGET}"
echo "    2 users x ${REQUESTS} requests (concurrency=${CONCURRENCY}/user, plan=${PLAN_NAME}, project_rpm=${PROJECT_RATE_LIMIT}, user_rpm=${USER_RATE_LIMIT})"

QPS_ARGS=()
if [ "${QPS_PER_USER}" -gt 0 ] 2>/dev/null; then
  QPS_ARGS=(-q "${QPS_PER_USER}")
fi

OUT_A=$(mktemp)
OUT_B=$(mktemp)
trap 'rm -f "${OUT_A}" "${OUT_B}"' EXIT

hey -n "${REQUESTS}" -c "${CONCURRENCY}" "${QPS_ARGS[@]}" -H "Authorization: Bearer ${TOKEN_A}" "${TARGET}" >"${OUT_A}" 2>&1 &
PID_A=$!

hey -n "${REQUESTS}" -c "${CONCURRENCY}" "${QPS_ARGS[@]}" -H "Authorization: Bearer ${TOKEN_B}" "${TARGET}" >"${OUT_B}" 2>&1 &
PID_B=$!

wait "${PID_A}"
wait "${PID_B}"

echo "=== User A ==="
cat "${OUT_A}"
echo "=== User B ==="
cat "${OUT_B}"
