#!/usr/bin/env bash
set -euo pipefail

[[ $# -eq 2 ]] || {
  echo "usage: scripts/test-local-lifecycle.sh <lifecycle-script> <absolute-binary-path>" >&2
  exit 2
}

readonly lifecycle_script="$1"
readonly binary_path="$2"
readonly repository_root="$(cd "$(dirname "${lifecycle_script}")/.." && pwd)"
readonly working_directory="$(cd "$(mktemp -d -t download-your-data-lifecycle.XXXXXX)" && pwd -P)"
readonly state_directory="${working_directory}/state"
readonly data_directory="${working_directory}/data"
readonly server_log="${working_directory}/server.log"
readonly state_file="${state_directory}/download-your-data-server.state"
readonly local_environment="${working_directory}/.env"
readonly port_pair="$(python3 - <<'PY'
import socket

with socket.socket(socket.AF_INET, socket.SOCK_STREAM) as application_listener:
    with socket.socket(socket.AF_INET, socket.SOCK_STREAM) as gateway_listener:
        application_listener.bind(("127.0.0.1", 0))
        gateway_listener.bind(("127.0.0.1", 0))
        print(
            application_listener.getsockname()[1],
            gateway_listener.getsockname()[1],
        )
PY
)"
readonly application_port="${port_pair%% *}"
readonly gateway_port="${port_pair##* }"
readonly address="127.0.0.1:${application_port}"
readonly application_origin="http://${address}"
readonly gateway_address="127.0.0.1:${gateway_port}"
readonly base_url="http://${gateway_address}"
readonly environment_execution_sentinel="${working_directory}/environment-executed"
readonly signing_key_marker="GENERATE_ON_FIRST_MAKE_UP"
readonly docker_log="${working_directory}/docker.log"
readonly gateway_log="${working_directory}/gateway.log"
readonly gateway_pid_file="${working_directory}/gateway.pid"
readonly tauth_root="${working_directory}/managed-tauth"
readonly tauth_runtime="${tauth_root}/.cache/tauth-local"
readonly tauth_health_file="${working_directory}/tauth.healthy"
readonly tauth_start_log="${working_directory}/tauth-start.log"
readonly signing_key="synthetic-local-tauth-signing-key-at-least-32-bytes"
readonly session_cookie="app_session_dyd_test"
readonly refresh_cookie="app_refresh_dyd_test"
readonly real_curl="$(command -v curl)"

export PATH="${repository_root}/scripts/test-fixtures/local-stack:${PATH}"
export DOWNLOAD_YOUR_DATA_TEST_DOCKER_LOG="${docker_log}"
export DOWNLOAD_YOUR_DATA_TEST_GATEWAY_ADDRESS="${gateway_address}"
export DOWNLOAD_YOUR_DATA_TEST_GATEWAY_LOG="${gateway_log}"
export DOWNLOAD_YOUR_DATA_TEST_GATEWAY_PID_FILE="${gateway_pid_file}"
export DOWNLOAD_YOUR_DATA_TEST_GATEWAY_SCRIPT="${repository_root}/scripts/test-fixtures/local-stack/gateway.py"
export DOWNLOAD_YOUR_DATA_TEST_APP_ORIGIN="${application_origin}"
export DOWNLOAD_YOUR_DATA_TEST_TAUTH_HEALTHY_FILE="${tauth_health_file}"
export DOWNLOAD_YOUR_DATA_TEST_TAUTH_START_LOG="${tauth_start_log}"
export DOWNLOAD_YOUR_DATA_TEST_TAUTH_EXPECTED_ROOT="${tauth_root}"
export DOWNLOAD_YOUR_DATA_TEST_TAUTH_EXPECTED_ORIGIN="${base_url}"
export DOWNLOAD_YOUR_DATA_TEST_TAUTH_EXPECTED_TENANT="download-your-data-test"
export DOWNLOAD_YOUR_DATA_TEST_TAUTH_SIGNING_KEY="${signing_key}"
export DOWNLOAD_YOUR_DATA_TEST_TAUTH_SESSION_COOKIE="${session_cookie}"
export DOWNLOAD_YOUR_DATA_TEST_TAUTH_REFRESH_COOKIE="${refresh_cookie}"
export DOWNLOAD_YOUR_DATA_TEST_REAL_CURL="${real_curl}"

curl() {
  local argument
  local endpoint=""
  local origin_matches="false"
  local tenant_matches="false"
  local expect_header="false"
  for argument in "$@"; do
    if [[ "${expect_header}" == "true" ]]; then
      [[ "${argument}" != "Origin: ${DOWNLOAD_YOUR_DATA_TEST_TAUTH_EXPECTED_ORIGIN}" ]] ||
        origin_matches="true"
      [[ "${argument}" != "X-TAuth-Tenant: ${DOWNLOAD_YOUR_DATA_TEST_TAUTH_EXPECTED_TENANT}" ]] ||
        tenant_matches="true"
      expect_header="false"
      continue
    fi
    if [[ "${argument}" == "--header" ]]; then
      expect_header="true"
    elif [[ "${argument}" == "http://localhost:8082/auth/session" ||
      "${argument}" == "http://localhost:8082/me" ]]; then
      endpoint="${argument}"
    fi
  done
  if [[ -n "${endpoint}" ]]; then
    if [[ "${origin_matches}" != "true" || "${tenant_matches}" != "true" ]]; then
      printf '%s' "400"
    elif [[ "${endpoint}" == */auth/session ]]; then
      printf '%s' "204"
    else
      printf '%s' "401"
    fi
    return 0
  fi
  "${DOWNLOAD_YOUR_DATA_TEST_REAL_CURL}" "$@"
}
export -f curl

mkdir -p "${tauth_root}/local" "${tauth_runtime}"
grep -F "tauth-local_default" \
  "${repository_root}/configs/docker-compose.local.yml" >/dev/null
grep -F "external: true" \
  "${repository_root}/configs/docker-compose.local.yml" >/dev/null
local_services="$(
  awk '
    /^services:$/ { in_services = 1; next }
    in_services && /^[^[:space:]]/ { in_services = 0 }
    in_services && /^  [a-zA-Z0-9_-]+:/ { print $1 }
  ' "${repository_root}/configs/docker-compose.local.yml"
)"
[[ "${local_services}" == "gateway:" ]]
[[ ! -e "${repository_root}/configs/tauth.local.yml" ]]
printf '%s\n' 'services: {}' >"${tauth_root}/local/compose.yml"
printf '%s\n' 'tenants: []' >"${tauth_root}/local/service.yaml"
printf '%s\n' \
  "TAUTH_LOCAL_OAUTH_SIGNING_KEY_BASE64=$(printf '%s' "${signing_key}" | openssl base64 -A)" \
  >"${tauth_runtime}/runtime.env"
grep -F "image: ghcr.io/tyemirov/ghttp:latest" \
  "${repository_root}/configs/docker-compose.local.yml" >/dev/null
grep -F "/auth=http://tauth:8080" \
  "${repository_root}/configs/docker-compose.local.yml" >/dev/null
grep -F "/=\${DOWNLOAD_YOUR_DATA_LOCAL_APP_UPSTREAM-}" \
  "${repository_root}/configs/docker-compose.local.yml" >/dev/null
{
  printf '%s\n' \
    "DOWNLOAD_YOUR_DATA_ADDRESS=${address}" \
    "DOWNLOAD_YOUR_DATA_LOCAL_APP_UPSTREAM=http://host.docker.internal:${application_port}" \
    "DOWNLOAD_YOUR_DATA_DATA_DIR=${data_directory}" \
    "DOWNLOAD_YOUR_DATA_PUBLIC_ORIGIN=${base_url}" \
    "DOWNLOAD_YOUR_DATA_API_ORIGIN=${base_url}" \
    "DOWNLOAD_YOUR_DATA_TAUTH_URL=${base_url}" \
    "DOWNLOAD_YOUR_DATA_TAUTH_TENANT_ID=download-your-data-test" \
    "DOWNLOAD_YOUR_DATA_TAUTH_JWT_SIGNING_KEY=${signing_key}" \
    "DOWNLOAD_YOUR_DATA_LOCAL_TAUTH_ROOT=${tauth_root}" \
    "DOWNLOAD_YOUR_DATA_TAUTH_SESSION_COOKIE_NAME=${session_cookie}" \
    "DOWNLOAD_YOUR_DATA_TAUTH_REFRESH_COOKIE_NAME=${refresh_cookie}" \
    "DOWNLOAD_YOUR_DATA_GOOGLE_CLIENT_ID=\$(touch ${environment_execution_sentinel}).apps.googleusercontent.com" \
    "DOWNLOAD_YOUR_DATA_LLM_PROXY_URL=https://schema-advisor.example.invalid" \
    "DOWNLOAD_YOUR_DATA_LLM_PROXY_TENANT_KEY=synthetic-local-advisor-key" \
    "DOWNLOAD_YOUR_DATA_LLM_PROXY_JEV_MODEL=jev-local-test" \
    "DOWNLOAD_YOUR_DATA_LLM_PROXY_REQUEST_TIMEOUT_SECONDS=3"
} >"${local_environment}"

server_wrapper_pid=""
unrelated_pid=""

assert_environment_rejected() {
  local environment_path="$1"
  local expected_error="$2"
  local rejection_log="${environment_path}.log"

  if "${lifecycle_script}" up "${binary_path}" "${state_directory}" \
    "${environment_path}" >"${rejection_log}" 2>&1; then
    echo "local server unexpectedly accepted ${environment_path}" >&2
    exit 1
  fi
  if ! grep -F "${expected_error}" "${rejection_log}" >/dev/null; then
    sed -n '1,120p' "${rejection_log}" >&2
    exit 1
  fi
  [[ ! -e "${state_file}" ]]
}

cleanup() {
  "${lifecycle_script}" down "${binary_path}" "${state_directory}" >/dev/null 2>&1 || true
  if [[ -n "${server_wrapper_pid}" ]]; then
    kill "${server_wrapper_pid}" >/dev/null 2>&1 || true
    wait "${server_wrapper_pid}" >/dev/null 2>&1 || true
  fi
  if [[ -n "${unrelated_pid}" ]]; then
    kill "${unrelated_pid}" >/dev/null 2>&1 || true
    wait "${unrelated_pid}" >/dev/null 2>&1 || true
  fi
  rm -rf "${working_directory}"
}
trap cleanup EXIT

assert_environment_rejected \
  "${working_directory}/missing.env" \
  "missing private local environment"

grep -v '^DOWNLOAD_YOUR_DATA_GOOGLE_CLIENT_ID=' \
  "${local_environment}" >"${working_directory}/missing-required.env"
assert_environment_rejected \
  "${working_directory}/missing-required.env" \
  "must define DOWNLOAD_YOUR_DATA_GOOGLE_CLIENT_ID"

grep -v '^DOWNLOAD_YOUR_DATA_LOCAL_APP_UPSTREAM=' \
  "${local_environment}" >"${working_directory}/missing-upstream.env"
assert_environment_rejected \
  "${working_directory}/missing-upstream.env" \
  "must define DOWNLOAD_YOUR_DATA_LOCAL_APP_UPSTREAM"

sed "s#^DOWNLOAD_YOUR_DATA_API_ORIGIN=.*#DOWNLOAD_YOUR_DATA_API_ORIGIN=http://127.0.0.1:1#" \
  "${local_environment}" >"${working_directory}/split-origin.env"
assert_environment_rejected \
  "${working_directory}/split-origin.env" \
  "must use one same-origin front door"

cp "${local_environment}" "${working_directory}/duplicate.env"
printf '%s\n' "DOWNLOAD_YOUR_DATA_API_ORIGIN=${base_url}" \
  >>"${working_directory}/duplicate.env"
assert_environment_rejected \
  "${working_directory}/duplicate.env" \
  "duplicates DOWNLOAD_YOUR_DATA_API_ORIGIN"

cp "${local_environment}" "${working_directory}/unsupported.env"
printf '%s\n' "UNRELATED_APPLICATION_VALUE=not-allowed" \
  >>"${working_directory}/unsupported.env"
assert_environment_rejected \
  "${working_directory}/unsupported.env" \
  "defines unsupported variable UNRELATED_APPLICATION_VALUE"

cp "${local_environment}" "${working_directory}/malformed.env"
printf '%s\n' "DOWNLOAD_YOUR_DATA_MALFORMED" \
  >>"${working_directory}/malformed.env"
assert_environment_rejected \
  "${working_directory}/malformed.env" \
  "must use NAME=VALUE"

sed 's/^DOWNLOAD_YOUR_DATA_GOOGLE_CLIENT_ID=.*/DOWNLOAD_YOUR_DATA_GOOGLE_CLIENT_ID=/' \
  "${local_environment}" >"${working_directory}/empty.env"
assert_environment_rejected \
  "${working_directory}/empty.env" \
  "leaves DOWNLOAD_YOUR_DATA_GOOGLE_CLIENT_ID empty"

sed "s/^DOWNLOAD_YOUR_DATA_TAUTH_JWT_SIGNING_KEY=.*/DOWNLOAD_YOUR_DATA_TAUTH_JWT_SIGNING_KEY=${signing_key_marker}/" \
  "${local_environment}" >"${working_directory}/bootstrap-marker.env"
assert_environment_rejected \
  "${working_directory}/bootstrap-marker.env" \
  "GENERATE_ON_FIRST_MAKE_UP"
grep -F "DOWNLOAD_YOUR_DATA_TAUTH_JWT_SIGNING_KEY=${signing_key_marker}" \
  "${working_directory}/bootstrap-marker.env" >/dev/null

grep -v '^DOWNLOAD_YOUR_DATA_LOCAL_TAUTH_ROOT=' \
  "${local_environment}" >"${working_directory}/missing-tauth-root.env"
assert_environment_rejected \
  "${working_directory}/missing-tauth-root.env" \
  "DOWNLOAD_YOUR_DATA_LOCAL_TAUTH_ROOT"

sed "s#^DOWNLOAD_YOUR_DATA_LOCAL_TAUTH_ROOT=.*#DOWNLOAD_YOUR_DATA_LOCAL_TAUTH_ROOT=relative/path#" \
  "${local_environment}" >"${working_directory}/relative-tauth-root.env"
assert_environment_rejected \
  "${working_directory}/relative-tauth-root.env" \
  "absolute"

sed "s#^DOWNLOAD_YOUR_DATA_LOCAL_TAUTH_ROOT=.*#DOWNLOAD_YOUR_DATA_LOCAL_TAUTH_ROOT=${working_directory}/missing-tauth#" \
  "${local_environment}" >"${working_directory}/absent-tauth-root.env"
assert_environment_rejected \
  "${working_directory}/absent-tauth-root.env" \
  "compose.yml"

mv "${tauth_runtime}/runtime.env" "${tauth_runtime}/runtime.env.pending"
assert_environment_rejected "${local_environment}" "runtime.env"
mv "${tauth_runtime}/runtime.env.pending" "${tauth_runtime}/runtime.env"

cp "${tauth_runtime}/runtime.env" "${tauth_runtime}/runtime.env.original"
printf '%s\n' 'TAUTH_LOCAL_OTHER=synthetic' >"${tauth_runtime}/runtime.env"
assert_environment_rejected "${local_environment}" "TAUTH_LOCAL_OAUTH_SIGNING_KEY_BASE64"
mv "${tauth_runtime}/runtime.env.original" "${tauth_runtime}/runtime.env"

store_failure_status=0
DOWNLOAD_YOUR_DATA_TEST_TAUTH_STORE_MISSING=1 \
  "${lifecycle_script}" up "${binary_path}" "${state_directory}" \
  "${local_environment}" >"${working_directory}/missing-store.log" 2>&1 ||
  store_failure_status="$?"
[[ "${store_failure_status}" != 0 ]]
grep -F "tauth-local_tauth_data" "${working_directory}/missing-store.log" >/dev/null
[[ ! -e "${state_file}" && ! -e "${tauth_health_file}" ]]

if DOWNLOAD_YOUR_DATA_TEST_TAUTH_WRONG_MOUNT=1 \
    "${lifecycle_script}" up "${binary_path}" "${state_directory}" \
    "${local_environment}" >"${working_directory}/wrong-mount.log" 2>&1; then
    echo "local startup accepted a foreign managed TAuth volume" >&2
    exit 1
fi
[[ ! -e "${state_file}" && ! -e "${tauth_health_file}" ]]

cp "${local_environment}" "${working_directory}/gateway-failure.env"
for missing_container in 0 1; do
  rm -f "${tauth_health_file}"
  gateway_failure_status=0
  DOWNLOAD_YOUR_DATA_TEST_TAUTH_CONTAINER_MISSING="${missing_container}" \
    DOWNLOAD_YOUR_DATA_TEST_GATEWAY_START_EXIT=41 \
    "${lifecycle_script}" up "${binary_path}" "${state_directory}" \
    "${working_directory}/gateway-failure.env" \
    >"${working_directory}/gateway-failure.log" 2>&1 || gateway_failure_status="$?"
  if [[ "${gateway_failure_status}" != 41 ]] ||
    grep -F 'unbound variable' "${working_directory}/gateway-failure.log" >/dev/null; then
    sed -n '1,120p' "${working_directory}/gateway-failure.log" >&2
    echo "local startup did not preserve the gateway exit status" >&2
    exit 1
  fi
  grep -F 'fixture gateway startup failure' "${working_directory}/gateway-failure.log" >/dev/null
  grep -F 'down --remove-orphans' "${docker_log}" >/dev/null
  [[ ! -e "${state_file}" && ! -e "${gateway_pid_file}" ]]
  [[ -f "${tauth_health_file}" ]]
  if curl --fail --silent "${application_origin}/api/health" >/dev/null 2>&1; then
    echo "failed gateway startup retained the application process" >&2
    exit 1
  fi
done
[[ "$(wc -l <"${tauth_start_log}" | tr -d '[:space:]')" == 2 ]]

DOWNLOAD_YOUR_DATA_ADDRESS="127.0.0.1:1" \
  "${lifecycle_script}" up "${binary_path}" "${state_directory}" \
  "${local_environment}" \
  >"${server_log}" 2>&1 &
server_wrapper_pid="$!"

for _ in $(seq 1 100); do
  if curl --fail --silent "${base_url}/api/health" >/dev/null 2>&1 &&
    grep -q "Local stack ready at ${base_url}" "${server_log}"; then
    break
  fi
  if ! kill -0 "${server_wrapper_pid}" >/dev/null 2>&1; then
    sed -n '1,160p' "${server_log}" >&2
    exit 1
  fi
  sleep 0.1
done

health="$(curl --fail --silent --show-error "${base_url}/api/health")"
grep -q '"status":"ready"' <<<"${health}"
grep -q "Local stack ready at ${base_url}" "${server_log}"
[[ -f "${state_file}" ]]
[[ ! -e "${environment_execution_sentinel}" ]]
retained_signing_key="$(
  sed -n 's/^DOWNLOAD_YOUR_DATA_TAUTH_JWT_SIGNING_KEY=//p' \
    "${local_environment}"
)"
[[ "${retained_signing_key}" == "${signing_key}" ]]
grep -F "config --quiet" "${docker_log}" >/dev/null
grep -F "volume inspect tauth-local_tauth_data" "${docker_log}" >/dev/null
grep -F "label=com.docker.compose.project=tauth-local" "${docker_log}" >/dev/null
grep -F "label=com.docker.compose.service=tauth" "${docker_log}" >/dev/null
grep -F "label=com.docker.compose.oneoff=False" "${docker_log}" >/dev/null
grep -F "container inspect" "${docker_log}" >/dev/null
grep -F "up --detach --no-deps gateway" "${docker_log}" >/dev/null
[[ "$(wc -l <"${tauth_start_log}" | tr -d '[:space:]')" == 2 ]]

[[ "$(curl --silent --output /dev/null --write-out '%{http_code}' \
  --header "Origin: ${base_url}" \
  --header "X-TAuth-Tenant: download-your-data-test" \
  "${base_url}/auth/session")" == 204 ]]
[[ "$(curl --silent --output /dev/null --write-out '%{http_code}' \
  --header "Origin: http://127.0.0.1:1" \
  --header "X-TAuth-Tenant: download-your-data-test" \
  "${base_url}/auth/session")" == 400 ]]
[[ "$(curl --silent --output /dev/null --write-out '%{http_code}' \
  --header "Origin: ${base_url}" \
  --header "X-TAuth-Tenant: wrong-tenant" \
  "${base_url}/me")" == 400 ]]

if "${lifecycle_script}" up "${binary_path}" "${state_directory}" \
  "${local_environment}" \
  >"${working_directory}/duplicate.log" 2>&1; then
  echo "duplicate local server start unexpectedly succeeded" >&2
  exit 1
fi
grep -q 'already running' "${working_directory}/duplicate.log"

"${lifecycle_script}" down "${binary_path}" "${state_directory}"
if ! wait "${server_wrapper_pid}"; then
  sed -n '1,160p' "${server_log}" >&2
  exit 1
fi
server_wrapper_pid=""

[[ ! -e "${state_file}" ]]
[[ ! -e "${gateway_pid_file}" ]]
[[ -f "${tauth_health_file}" ]]
grep -F "down --remove-orphans" "${docker_log}" >/dev/null
if curl --fail --silent "${base_url}/api/health" >/dev/null 2>&1; then
  echo "local server remained reachable after down" >&2
  exit 1
fi

for variable in JWT_SIGNING_KEY SESSION_COOKIE_NAME REFRESH_COOKIE_NAME; do
  mismatched_environment="${working_directory}/mismatched-${variable}.env"
  sed "s/^DOWNLOAD_YOUR_DATA_TAUTH_${variable}=.*/DOWNLOAD_YOUR_DATA_TAUTH_${variable}=stale_configuration_value_at_least_32_bytes/" \
    "${local_environment}" >"${mismatched_environment}"
  "${lifecycle_script}" up "${binary_path}" "${state_directory}" \
    "${mismatched_environment}" >"${server_log}" 2>&1 &
  server_wrapper_pid="$!"
  for _ in $(seq 1 100); do
    if grep -Fq 'Local stack ready at' "${server_log}"; then
      echo "local startup reported readiness with a mismatched TAuth ${variable}" >&2
      exit 1
    fi
    if ! kill -0 "${server_wrapper_pid}" >/dev/null 2>&1; then break; fi
    sleep 0.1
  done
  if kill -0 "${server_wrapper_pid}" >/dev/null 2>&1 || wait "${server_wrapper_pid}"; then
    echo "local startup did not reject a mismatched TAuth ${variable}" >&2
    exit 1
  fi
  server_wrapper_pid=""
  grep -Fq 'session signing key and cookie names' "${server_log}"
  [[ ! -e "${state_file}" && ! -e "${gateway_pid_file}" ]]
  [[ -f "${tauth_health_file}" ]]
done

rm -f "${local_environment}"
"${lifecycle_script}" down "${binary_path}" "${state_directory}" \
  "${local_environment}" \
  >"${working_directory}/already-down.log"
grep -q 'not running' "${working_directory}/already-down.log"
[[ -f "${tauth_health_file}" ]]

mkdir -p "${state_directory}"
sleep 30 &
unrelated_pid="$!"
unrelated_start="$(
  LC_ALL=C ps -p "${unrelated_pid}" -o lstart= |
    sed -e 's/^[[:space:]]*//' -e 's/[[:space:]]*$//'
)"
printf '%s\n%s\n' "${unrelated_pid}" "${unrelated_start}" >"${state_file}"

if "${lifecycle_script}" down "${binary_path}" "${state_directory}" \
  >"${working_directory}/ownership-mismatch.log" 2>&1; then
  echo "down unexpectedly accepted an unrelated process" >&2
  exit 1
fi
grep -q 'no process was stopped' "${working_directory}/ownership-mismatch.log"
kill -0 "${unrelated_pid}"

kill "${unrelated_pid}"
wait "${unrelated_pid}" >/dev/null 2>&1 || true
unrelated_pid=""
rm -f "${state_file}"

echo "Local server lifecycle test passed."
