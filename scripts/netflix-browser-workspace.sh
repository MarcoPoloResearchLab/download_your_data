#!/usr/bin/env bash
set -euo pipefail

readonly base_url="${DOWNLOAD_YOUR_DATA_BROWSER_BASE_URL:?DOWNLOAD_YOUR_DATA_BROWSER_BASE_URL is required}"
readonly viewing_csv="${DOWNLOAD_YOUR_DATA_BROWSER_CSV:?DOWNLOAD_YOUR_DATA_BROWSER_CSV is required}"
readonly session_cookie="${DOWNLOAD_YOUR_DATA_BROWSER_SESSION_COOKIE:?DOWNLOAD_YOUR_DATA_BROWSER_SESSION_COOKIE is required}"
readonly session_token="${DOWNLOAD_YOUR_DATA_BROWSER_SESSION_TOKEN:?DOWNLOAD_YOUR_DATA_BROWSER_SESSION_TOKEN is required}"
readonly playwright_version="${PLAYWRIGHT_CLI_VERSION:?PLAYWRIGHT_CLI_VERSION is required}"
readonly session_name="download-your-data-netflix-$$"
readonly script_directory="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
readonly playwright_directory="$(mktemp -d -t download-your-data-playwright.XXXXXX)"

run_playwright() {
  (
    cd "${playwright_directory}"
    npx --yes --package "@playwright/cli@${playwright_version}" \
      playwright-cli "-s=${session_name}" "$@"
  )
}

cleanup() {
  run_playwright close >/dev/null 2>&1 || true
  rm -rf "${playwright_directory}"
}
trap cleanup EXIT

curl --fail --silent --show-error "${base_url}/api/health" >/dev/null

scenario="$(<"${script_directory}/netflix-browser-workspace.playwright.js")"
scenario="${scenario/__BASE_URL__/${base_url}}"
scenario="${scenario//__VIEWING_CSV__/${viewing_csv}}"
scenario="${scenario/__SESSION_COOKIE__/${session_cookie}}"
scenario="${scenario/__SESSION_TOKEN__/${session_token}}"

run_playwright open about:blank >/dev/null
candidate_boundary="$(node "${script_directory}/render-shared-ui-boundary.mjs" "${base_url}")"
scenario="${scenario/async page => \{/async page => \{${candidate_boundary}}"
printf '%s' "${scenario}" > "${playwright_directory}/scenario.js"
scenario_output="$(run_playwright run-code --filename "${playwright_directory}/scenario.js")"
if ! printf '%s' "${scenario_output}" | python3 -c '
import json
import re
import sys

output = sys.stdin.read()
result = re.search(r"(?ms)^### Result\n(.*?)(?=^### |\Z)", output)
try:
    completed = result is not None and json.loads(result.group(1).strip()) == "netflix-browser-contract-complete"
except (ValueError, TypeError):
    completed = False
sys.exit(0 if completed else 1)
'; then
  printf '%s\n' "${scenario_output//${session_token}/fixture-session}" >&2
  exit 1
fi

echo "Deterministic Netflix browser lifecycle passed at ${base_url}"
