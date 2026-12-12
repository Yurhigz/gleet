#!/usr/bin/env bash
set -euo pipefail

ES_HOST="${GLEET_TEST_HOST:-http://localhost:9200}"
ES_USER="${GLEET_TEST_USER:-elastic}"
ES_PASS="${ELASTIC_PASSWORD:-changeme}"
COMPOSE_FILE="deploy/docker/docker-compose.yml"

echo "[integration] Checking if Elasticsearch is already up at ${ES_HOST}..."
if curl -fsS -u "${ES_USER}:${ES_PASS}" "${ES_HOST}/_cluster/health" >/dev/null 2>&1; then
  echo "[integration] Cluster is already up. Skipping docker compose up."
else
  echo "[integration] Cluster not reachable. Starting Docker stack..."
  docker compose -f "${COMPOSE_FILE}" up -d --wait
fi

echo "[integration] Waiting for Fleet agents to enroll in .fleet-agents..."
for i in $(seq 1 30); do
  COUNT=$(curl -fsS -u "${ES_USER}:${ES_PASS}" "${ES_HOST}/.fleet-agents/_count" 2>/dev/null | grep -o '"count":[0-9]*' | cut -d: -f2 || echo "0")
  if [ "${COUNT:-0}" -ge 1 ]; then
    echo "[integration] Found ${COUNT} document(s) in .fleet-agents."
    break
  fi
  sleep 2
done

echo "[integration] Running integration tests..."
GLEET_TEST_HOST="${ES_HOST}" GLEET_TEST_USER="${ES_USER}" GLEET_TEST_PASS="${ES_PASS}" \
  go test -tags=integration -race -v ./...

echo "[integration] Done. Docker containers are left running for manual inspection."
