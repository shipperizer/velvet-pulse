#!/usr/bin/env bash
set -euo pipefail

BASE_URL="${BASE_URL:-http://localhost:18080}"
TOKEN="${TOKEN:-}"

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

if [ -z "${TOKEN}" ]; then
  echo ""
  echo "No TOKEN provided. Open ${BASE_URL}/auth/login in your browser (login: foo@bar.com / foobar),"
  echo "copy the returned access_token, and re-run:"
  echo "  TOKEN='<access_token>' $0"
  exit 0
fi

AUTH_HEADER="Authorization: Bearer ${TOKEN}"

echo "==> 2. Checking /auth/me"
http --print=b GET "${BASE_URL}/auth/me" "${AUTH_HEADER}" | jq .

echo "==> 3. Creating project"
PROJ_JSON=$(http --print=b POST "${BASE_URL}/v1/projects" "${AUTH_HEADER}" name="smoke-project")
echo "${PROJ_JSON}" | jq .
PROJ_ID=$(echo "${PROJ_JSON}" | jq -r '.id')

echo "==> 4. Listing projects"
http --print=b GET "${BASE_URL}/v1/projects" "${AUTH_HEADER}" | jq .

echo "==> 5. Creating 5 sandboxes (free plan quota = 5)"
FIRST_SB_ID=""
for i in 1 2 3 4 5; do
  SB_JSON=$(http --print=b POST "${BASE_URL}/v1/projects/${PROJ_ID}/sandboxes" "${AUTH_HEADER}")
  SB_ID=$(echo "${SB_JSON}" | jq -r '.id')
  [ -z "${FIRST_SB_ID}" ] && FIRST_SB_ID="${SB_ID}"
  echo "   created sandbox ${i}: ${SB_ID}"
done

echo "==> 6. Verifying 6th sandbox hits 429 quota exceeded"
QUOTA_CODE=$(http --print=h --ignore-stdin POST "${BASE_URL}/v1/projects/${PROJ_ID}/sandboxes" "${AUTH_HEADER}" 2>/dev/null | awk 'NR==1 {print $2}')
echo "   6th sandbox HTTP status: ${QUOTA_CODE} (expected 429)"
[ "${QUOTA_CODE}" = "429" ]

echo "==> 7. Listing project sandboxes"
http --print=b GET "${BASE_URL}/v1/projects/${PROJ_ID}/sandboxes?limit=10" "${AUTH_HEADER}" | jq .

echo "==> 8. Stopping first sandbox (${FIRST_SB_ID})"
http --print=b DELETE "${BASE_URL}/v1/sandboxes/${FIRST_SB_ID}" "${AUTH_HEADER}" | jq .

echo "==> Smoke test passed!"
