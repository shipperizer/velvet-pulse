#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
BASE_URL="${BASE_URL:-http://localhost:18080}"
TOKEN="${TOKEN:-}"
REQUESTS="${REQUESTS:-200}"
CONCURRENCY="${CONCURRENCY:-20}"

if ! command -v hey >/dev/null 2>&1; then
  echo "hey is required: go install github.com/rakyll/hey@latest" >&2
  exit 1
fi

if ! command -v http >/dev/null 2>&1; then
  echo "httpie is required for scripts/loadtest.sh" >&2
  exit 1
fi

echo "==> 1. Load testing GET ${BASE_URL}/status (n=${REQUESTS}, c=${CONCURRENCY})"
hey -n "${REQUESTS}" -c "${CONCURRENCY}" "${BASE_URL}/status"

if [ -z "${TOKEN}" ]; then
  echo "==> Fetching Hydra token via scripts/get-token.sh"
  TOKEN=$(BASE_URL="${BASE_URL}" "${SCRIPT_DIR}/get-token.sh" || true)
fi

if [ -z "${TOKEN}" ]; then
  echo ""
  echo "Set TOKEN='<access_token>' (from ./scripts/get-token.sh) to also load-test /v1/projects and rate limiting."
  exit 0
fi

echo "==> 2. Load testing GET ${BASE_URL}/v1/projects (triggers 2-bucket sliding-window 429s)"
hey -n "${REQUESTS}" -c "${CONCURRENCY}" \
  -H "Authorization: Bearer ${TOKEN}" \
  "${BASE_URL}/v1/projects"
