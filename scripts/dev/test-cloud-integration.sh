#!/usr/bin/env bash
# Teste de integracao da troca de API do WhatsApp (Evolution <-> Cloud oficial) contra o schema real.
# Cria um banco DESCARTAVEL (omni_cloud_test_1) no Postgres local do Docker, aplica as
# migrations reais e roda a troca de API com uma Graph API falsa (nenhuma mensagem sai). Nao toca no banco omni.
# Uso: scripts/dev/test-cloud-integration.sh
set -euo pipefail
cd "$(dirname "$0")/../.."
PG_CONTAINER="${PG_CONTAINER:-omni-postgres-1}"
PG_USER="${PG_USER:-omni}"
TEST_DB="omni_cloud_test_1"

docker exec "$PG_CONTAINER" psql -q -U "$PG_USER" -d postgres \
  -c "drop database if exists $TEST_DB" -c "create database $TEST_DB" >/dev/null

docker run --rm --cpus=2 --network "container:$PG_CONTAINER" \
  -e OMNI_CLOUD_TEST_DATABASE_URL="postgres://$PG_USER@127.0.0.1:5432/$TEST_DB?sslmode=disable" \
  -v "$PWD/back:/src" -v omni_gomodcache:/go/pkg/mod -v omni_gocache:/root/.cache/go-build -w /src \
  golang:1.26.11-bookworm \
  go test ./internal/modules/omnichannel -run 'TestCloudProviderSwitchIntegration' -count=1 -race -v \
  && status=0 || status=$?

docker exec "$PG_CONTAINER" psql -q -U "$PG_USER" -d postgres -c "drop database if exists $TEST_DB" >/dev/null
exit $status
