#!/bin/sh
set -eu

ES_URL="http://elasticsearch:9200"
KIBANA_URL="http://kibana:5601"
AUTH="elastic:${ELASTIC_PASSWORD}"
TOKEN_FILE="/fleet-tokens/tokens.env"

echo "[fleet-setup] Waiting for Kibana at ${KIBANA_URL}..."
until curl -fsS -u "${AUTH}" "${KIBANA_URL}/api/status" >/dev/null 2>&1; do
  sleep 3
done

echo "[fleet-setup] Initializing Fleet..."
curl -fsS -X POST -u "${AUTH}" -H "kbn-xsrf: true" "${KIBANA_URL}/api/fleet/setup" >/dev/null || true

echo "[fleet-setup] Generating Fleet Server service token..."
SERVICE_TOKEN_JSON=$(curl -fsS -X POST -u "${AUTH}" -H "kbn-xsrf: true" \
  "${KIBANA_URL}/api/fleet/service-tokens")
FLEET_SERVER_SERVICE_TOKEN=$(echo "${SERVICE_TOKEN_JSON}" | jq -r '.value')

echo "[fleet-setup] Creating Logstash output..."
curl -fsS -X POST -u "${AUTH}" -H "kbn-xsrf: true" -H "Content-Type: application/json" \
  -d '{
    "id": "gleet-logstash-output",
    "name": "gleet-logstash-output",
    "type": "logstash",
    "hosts": ["logstash:5044"],
    "is_default": false,
    "is_default_monitoring": false
  }' \
  "${KIBANA_URL}/api/fleet/outputs" >/dev/null || true

echo "[fleet-setup] Creating agent policies (default elasticsearch + logstash)..."
curl -fsS -X POST -u "${AUTH}" -H "kbn-xsrf: true" -H "Content-Type: application/json" \
  -d '{
    "id": "gleet-policy-es",
    "name": "gleet-policy-es",
    "namespace": "default",
    "monitoring_enabled": ["logs", "metrics"]
  }' \
  "${KIBANA_URL}/api/fleet/agent_policies" >/dev/null || true

curl -fsS -X POST -u "${AUTH}" -H "kbn-xsrf: true" -H "Content-Type: application/json" \
  -d '{
    "id": "gleet-policy-logstash",
    "name": "gleet-policy-logstash",
    "namespace": "default",
    "data_output_id": "gleet-logstash-output",
    "monitoring_enabled": ["logs", "metrics"]
  }' \
  "${KIBANA_URL}/api/fleet/agent_policies" >/dev/null || true

echo "[fleet-setup] Fetching enrollment tokens..."
TOKENS_JSON=$(curl -fsS -u "${AUTH}" -H "kbn-xsrf: true" "${KIBANA_URL}/api/fleet/enrollment_api_keys")
ENROLL_ES=$(echo "${TOKENS_JSON}" | jq -r '.list[] | select(.policy_id=="gleet-policy-es") | .api_key' | head -n 1)
ENROLL_LOGSTASH=$(echo "${TOKENS_JSON}" | jq -r '.list[] | select(.policy_id=="gleet-policy-logstash") | .api_key' | head -n 1)

cat <<EOF > "${TOKEN_FILE}"
FLEET_SERVER_SERVICE_TOKEN=${FLEET_SERVER_SERVICE_TOKEN}
ENROLL_TOKEN_ES=${ENROLL_ES}
ENROLL_TOKEN_LOGSTASH=${ENROLL_LOGSTASH}
EOF

echo "[fleet-setup] Tokens written to ${TOKEN_FILE}."
