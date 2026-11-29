#!/usr/bin/env bash
set -euo pipefail
readonly base_url="${DOWNLOAD_YOUR_DATA_BROWSER_BASE_URL:?}"
readonly viewing_csv="${DOWNLOAD_YOUR_DATA_BROWSER_CSV:?}"
readonly prime_zip="${DOWNLOAD_YOUR_DATA_BROWSER_PRIME:?}"
readonly crunchyroll_csv="${DOWNLOAD_YOUR_DATA_BROWSER_CRUNCHYROLL:-}"
readonly youtube_zip="${DOWNLOAD_YOUR_DATA_BROWSER_YOUTUBE:-}"
readonly generic_prime_zip="${DOWNLOAD_YOUR_DATA_BROWSER_GENERIC_PRIME:-}"
readonly generic_crunchyroll_csv="${DOWNLOAD_YOUR_DATA_BROWSER_GENERIC_CRUNCHYROLL:-}"
readonly generic_youtube_zip="${DOWNLOAD_YOUR_DATA_BROWSER_GENERIC_YOUTUBE:-}"
readonly session_cookie="${DOWNLOAD_YOUR_DATA_BROWSER_SESSION_COOKIE:?}"
readonly session_token="${DOWNLOAD_YOUR_DATA_BROWSER_SESSION_TOKEN:?}"
readonly playwright_version="${PLAYWRIGHT_CLI_VERSION:?}"
readonly session_name="download-your-data-media-$$"
readonly script_directory="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
readonly playwright_directory="$(mktemp -d -t download-your-data-media.XXXXXX)"
readonly screenshot_root="${script_directory}/../output/playwright"
mkdir -p "${screenshot_root}"
run_playwright() {
  (cd "${playwright_directory}"; npx --yes --package "@playwright/cli@${playwright_version}" playwright-cli "-s=${session_name}" "$@")
}
cleanup() {
  run_playwright close >/dev/null 2>&1 || true
  rm -rf "${playwright_directory}"
}
trap cleanup EXIT
scenario="$(<"${1:-${script_directory}/media-browser-workspace.playwright.js}")"
scenario="${scenario/__REGRESSION__/${DOWNLOAD_YOUR_DATA_BROWSER_REGRESSION:-}}"
scenario="${scenario/__BASE_URL__/${base_url}}"
scenario="${scenario//__VIEWING_CSV__/${viewing_csv}}"
scenario="${scenario//__PRIME_ZIP__/${prime_zip}}"
scenario="${scenario//__CRUNCHYROLL_CSV__/${crunchyroll_csv}}"
scenario="${scenario//__YOUTUBE_ZIP__/${youtube_zip}}"
scenario="${scenario//__GENERIC_PRIME_ZIP__/${generic_prime_zip}}"
scenario="${scenario//__GENERIC_CRUNCHYROLL_CSV__/${generic_crunchyroll_csv}}"
scenario="${scenario//__GENERIC_YOUTUBE_ZIP__/${generic_youtube_zip}}"
scenario="${scenario/__SESSION_COOKIE__/${session_cookie}}"
scenario="${scenario/__SESSION_TOKEN__/${session_token}}"
scenario="${scenario//__SCREENSHOT_ROOT__/${screenshot_root}}"
boundary="$(node "${script_directory}/render-shared-ui-boundary.mjs" "${base_url}")"
scenario="${scenario/async page => \{/async page => \{${boundary}}"
run_playwright open about:blank >/dev/null
printf '%s' "${scenario}" > "${playwright_directory}/scenario.js"
output="$(run_playwright run-code --filename "${playwright_directory}/scenario.js")"
if ! printf '%s' "${output}" | python3 -c '
import json
import re
import sys

output = sys.stdin.read()
result = re.search(r"(?ms)^### Result\n(.*?)(?=^### |\Z)", output)
try:
    completed = result is not None and json.loads(result.group(1).strip()) == "media-browser-contract-complete"
except (ValueError, TypeError):
    completed = False
sys.exit(0 if completed else 1)
'; then
  printf '%s\n' "${output//${session_token}/fixture-session}" >&2
  exit 1
fi
echo "Shared viewing history browser contract passed"
