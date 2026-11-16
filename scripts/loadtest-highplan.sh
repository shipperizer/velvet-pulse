#!/usr/bin/env bash
set -euo pipefail

BASE_URL="${BASE_URL:-http://localhost:18080}"
TOKEN="${TOKEN:-}"
TARGET_USER_ID="${TARGET_USER_ID:-}"
PROJECT_ID="${PROJECT_ID:-}"
REQUESTS="${REQUESTS:-11000}"
CONCURRENCY="${CONCURRENCY:-50}"

if ! command -v hey >/dev/null 2>&1; then
  echo "hey is required: go install github.com/rakyll/hey@latest" >&2
  exit 1
fi

if ! command -v http >/dev/null 2>&1; then
  echo "httpie is required for scripts/loadtest-highplan.sh" >&2
  exit 1
fi

if [ -z "${TOKEN}" ]; then
  echo "Usage: TOKEN='<jwt>' [TARGET_USER_ID='<uuid>'] [PROJECT_ID='<uuid>'] $0"
  echo "Tip: Start the stack with 10000 req/min limits first:"
  echo "  RATE_LIMIT_USER_PER_MIN=10000 RATE_LIMIT_PROJECT_PER_MIN=10000 make up"
  exit 1
fi

AUTH_HEADER="Authorization: Bearer ${TOKEN}"

if [ -z "${PROJECT_ID}" ]; then
  PROJ_JSON=$(http --print=b POST "${BASE_URL}/v1/projects" "${AUTH_HEADER}" name="highplan-10k-proj")
  PROJECT_ID=$(echo "${PROJ_JSON}" | jq -r '.id')
  echo "==> Created project ${PROJECT_ID}"
fi

if [ -n "${TARGET_USER_ID}" ]; then
  http POST "${BASE_URL}/v1/projects/${PROJECT_ID}/members" "${AUTH_HEADER}" user_id="${TARGET_USER_ID}" | jq .
  echo "==> Added user ${TARGET_USER_ID} to project ${PROJECT_ID}"
fi

TARGET="${BASE_URL}/v1/projects/${PROJECT_ID}/sandboxes"
echo "==> Load testing ${TARGET} (n=${REQUESTS}, c=${CONCURRENCY}, expected 10000/min cap)"
hey -n "${REQUESTS}" -c "${CONCURRENCY}" -H "${AUTH_HEADER}" "${TARGET}"
