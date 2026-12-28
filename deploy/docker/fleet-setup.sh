#!/bin/sh
set -eu

KIBANA_URL="http://kibana:5601"
AUTH="elastic:${ELASTIC_PASSWORD}"
TOKEN_FILE="/fleet-tokens/tokens.env"
RESP_FILE="/tmp/fleet-setup-resp.json"

api_post() {
  label="$1"
  url="$2"
  body="${3:-}"

  if [ -n "${body}" ]; then
    code=$(curl -sS -o "${RESP_FILE}" -w "%{http_code}" \
      -X POST -u "${AUTH}" \
      -H "kbn-xsrf: true" \
      -H "Content-Type: application/json" \
      -d "${body}" \
      "${url}")
  else
    code=$(curl -sS -o "${RESP_FILE}" -w "%{http_code}" \
      -X POST -u "${AUTH}" \
      -H "kbn-xsrf: true" \
      "${url}")
  fi

  case "${code}" in
    200|201|204)
      ;;
    409)
      echo "[fleet-setup] ${label}: already exists (HTTP 409), skipping."
      ;;
    *)
      echo "[fleet-setup] ERROR: ${label} failed (HTTP ${code}):" >&2
      cat "${RESP_FILE}" >&2
      echo "" >&2
      exit 1
      ;;
  esac
}

echo "[fleet-setup] Waiting for Kibana at ${KIBANA_URL}..."
until curl -fsS -u "${AUTH}" "${KIBANA_URL}/api/status" >/dev/null 2>&1; do
  sleep 3
done

echo "[fleet-setup] Initializing Fleet..."
api_post "Fleet setup" "${KIBANA_URL}/api/fleet/setup"

echo "[fleet-setup] Ensuring Fleet Server agent policy (fleet-server-policy)..."
FLEET_POLICY_CODE=$(curl -sS -o /dev/null -w "%{http_code}" -u "${AUTH}" \
  -H "kbn-xsrf: true" "${KIBANA_URL}/api/fleet/agent_policies/fleet-server-policy")
if [ "${FLEET_POLICY_CODE}" != "200" ]; then
  api_post "Create fleet-server-policy" "${KIBANA_URL}/api/fleet/agent_policies" '{
    "id": "fleet-server-policy",
    "name": "Fleet Server Policy",
    "namespace": "default",
    "monitoring_enabled": ["logs", "metrics"]
  }'
else
  echo "[fleet-setup] fleet-server-policy already exists."
fi

echo "[fleet-setup] Ensuring fleet_server integration on fleet-server-policy..."
PKG_POLICIES_JSON=$(curl -fsS -u "${AUTH}" -H "kbn-xsrf: true" \
  "${KIBANA_URL}/api/fleet/package_policies?perPage=100")
HAS_FLEET_SERVER_PKG=$(echo "${PKG_POLICIES_JSON}" | jq -r '
  [.items[]? | select(.policy_id == "fleet-server-policy" and .package.name == "fleet_server")] | length')

if [ "${HAS_FLEET_SERVER_PKG}" -eq 0 ]; then
  FLEET_PKG_VERSION=$(curl -fsS -u "${AUTH}" -H "kbn-xsrf: true" \
    "${KIBANA_URL}/api/fleet/epm/packages/fleet_server" | jq -r '.item.version // empty')
  if [ -z "${FLEET_PKG_VERSION}" ]; then
    echo "[fleet-setup] Installing fleet_server package..."
    api_post "Install fleet_server package" "${KIBANA_URL}/api/fleet/epm/packages/fleet_server/latest"
    FLEET_PKG_VERSION=$(curl -fsS -u "${AUTH}" -H "kbn-xsrf: true" \
      "${KIBANA_URL}/api/fleet/epm/packages/fleet_server" | jq -r '.item.version // empty')
  fi
  if [ -z "${FLEET_PKG_VERSION}" ]; then
    echo "[fleet-setup] ERROR: could not determine fleet_server package version." >&2
    exit 1
  fi

  api_post "Create fleet_server package policy" "${KIBANA_URL}/api/fleet/package_policies" "{
    \"name\": \"fleet_server-1\",
    \"namespace\": \"default\",
    \"policy_id\": \"fleet-server-policy\",
    \"package\": {
      \"name\": \"fleet_server\",
      \"version\": \"${FLEET_PKG_VERSION}\"
    }
  }"
else
  echo "[fleet-setup] fleet_server integration already attached to fleet-server-policy."
fi

echo "[fleet-setup] Generating Fleet Server service token..."
SERVICE_TOKEN_JSON=$(curl -fsS -X POST -u "${AUTH}" -H "kbn-xsrf: true" \
  "${KIBANA_URL}/api/fleet/service-tokens")
FLEET_SERVER_SERVICE_TOKEN=$(echo "${SERVICE_TOKEN_JSON}" | jq -r '.value // empty')
if [ -z "${FLEET_SERVER_SERVICE_TOKEN}" ]; then
  echo "[fleet-setup] ERROR: failed to obtain Fleet Server service token: ${SERVICE_TOKEN_JSON}" >&2
  exit 1
fi

echo "[fleet-setup] Creating Logstash output..."
api_post "Create Logstash output" "${KIBANA_URL}/api/fleet/outputs" '{
  "id": "gleet-logstash-output",
  "name": "gleet-logstash-output",
  "type": "logstash",
  "hosts": ["logstash:5044"],
  "is_default": false,
  "is_default_monitoring": false
}'

echo "[fleet-setup] Creating agent policies (default elasticsearch + logstash)..."
api_post "Create gleet-policy-es" "${KIBANA_URL}/api/fleet/agent_policies" '{
  "id": "gleet-policy-es",
  "name": "gleet-policy-es",
  "namespace": "default",
  "monitoring_enabled": ["logs", "metrics"]
}'

api_post "Create gleet-policy-logstash" "${KIBANA_URL}/api/fleet/agent_policies" '{
  "id": "gleet-policy-logstash",
  "name": "gleet-policy-logstash",
  "namespace": "default",
  "data_output_id": "gleet-logstash-output",
  "monitoring_enabled": ["logs", "metrics"]
}'

echo "[fleet-setup] Fetching enrollment tokens..."
TOKENS_JSON=$(curl -fsS -u "${AUTH}" -H "kbn-xsrf: true" "${KIBANA_URL}/api/fleet/enrollment_api_keys")
ENROLL_ES=$(echo "${TOKENS_JSON}" | jq -r '.list[]? | select(.policy_id=="gleet-policy-es") | .api_key' | head -n 1)
ENROLL_LOGSTASH=$(echo "${TOKENS_JSON}" | jq -r '.list[]? | select(.policy_id=="gleet-policy-logstash") | .api_key' | head -n 1)

if [ -z "${ENROLL_ES}" ] || [ -z "${ENROLL_LOGSTASH}" ]; then
  echo "[fleet-setup] ERROR: missing enrollment tokens in response: ${TOKENS_JSON}" >&2
  exit 1
fi

cat <<EOF > "${TOKEN_FILE}"
FLEET_SERVER_SERVICE_TOKEN=${FLEET_SERVER_SERVICE_TOKEN}
ENROLL_TOKEN_ES=${ENROLL_ES}
ENROLL_TOKEN_LOGSTASH=${ENROLL_LOGSTASH}
EOF

echo "[fleet-setup] Tokens written to ${TOKEN_FILE}."
