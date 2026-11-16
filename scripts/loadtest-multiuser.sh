#!/usr/bin/env bash
set -euo pipefail

BASE_URL="${BASE_URL:-http://localhost:18080}"
TOKEN_A="${TOKEN_A:-}"
TOKEN_B="${TOKEN_B:-}"
USER_B_ID="${USER_B_ID:-}"
PROJECT_ID="${PROJECT_ID:-}"
REQUESTS="${REQUESTS:-200}"
CONCURRENCY="${CONCURRENCY:-15}"

if ! command -v hey >/dev/null 2>&1; then
  echo "hey is required: go install github.com/rakyll/hey@latest" >&2
  exit 1
fi

if ! command -v http >/dev/null 2>&1; then
  echo "httpie is required for scripts/loadtest-multiuser.sh" >&2
  exit 1
fi

if [ -z "${TOKEN_A}" ] || [ -z "${TOKEN_B}" ]; then
  echo "Usage: TOKEN_A='<jwt1>' TOKEN_B='<jwt2>' [USER_B_ID='<uuid>'] [PROJECT_ID='<uuid>'] $0"
  echo "Provisions users, creates a shared project if PROJECT_ID is omitted, adds User B, and runs concurrent hey load tests."
  exit 1
fi

# Provision User A via /v1/projects
http --print=b GET "${BASE_URL}/v1/projects" "Authorization: Bearer ${TOKEN_A}" >/dev/null

# Provision User B and discover its internal user_id if USER_B_ID is not provided
if [ -z "${USER_B_ID}" ]; then
  TMP_PROJ=$(http --print=b POST "${BASE_URL}/v1/projects" "Authorization: Bearer ${TOKEN_B}" name="user-b-bootstrap" | jq -r '.id')
  TMP_SB_JSON=$(http --print=b POST "${BASE_URL}/v1/projects/${TMP_PROJ}/sandboxes" "Authorization: Bearer ${TOKEN_B}")
  TMP_SB=$(echo "${TMP_SB_JSON}" | jq -r '.id')
  USER_B_ID=$(echo "${TMP_SB_JSON}" | jq -r '.created_by')
  http --print=b DELETE "${BASE_URL}/v1/sandboxes/${TMP_SB}" "Authorization: Bearer ${TOKEN_B}" >/dev/null
  echo "==> Provisioned User B: ${USER_B_ID}"
fi

if [ -z "${PROJECT_ID}" ]; then
  PROJ_JSON=$(http --print=b POST "${BASE_URL}/v1/projects" "Authorization: Bearer ${TOKEN_A}" name="multiuser-loadtest-proj")
  PROJECT_ID=$(echo "${PROJ_JSON}" | jq -r '.id')
  echo "==> Created shared project ${PROJECT_ID}"

  http POST "${BASE_URL}/v1/projects/${PROJECT_ID}/members" "Authorization: Bearer ${TOKEN_A}" user_id="${USER_B_ID}" | jq .
  echo "==> Added User B (${USER_B_ID}) to project ${PROJECT_ID}"
fi

TARGET="${BASE_URL}/v1/projects/${PROJECT_ID}/sandboxes"
echo "==> Concurrent multi-user spam against ${TARGET} (2 x ${REQUESTS} requests)"

hey -n "${REQUESTS}" -c "${CONCURRENCY}" -H "Authorization: Bearer ${TOKEN_A}" "${TARGET}" &
PID_A=$!

hey -n "${REQUESTS}" -c "${CONCURRENCY}" -H "Authorization: Bearer ${TOKEN_B}" "${TARGET}" &
PID_B=$!

wait "${PID_A}" "${PID_B}"
