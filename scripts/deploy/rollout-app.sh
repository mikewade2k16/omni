#!/usr/bin/env bash
set -euo pipefail
cd @REMOTE_PATH@
compose=(docker compose --env-file @ENV_FILE@ -f docker-compose.prod.yml)
release=@RELEASE_DIR@
rollback() {
  local status=$?
  trap - ERR
  echo 'Falha na atualizacao; restaurando Compose e IMAGE_TAG anteriores.' >&2
  cp "$release/env.before" @ENV_FILE@
  cp "$release/compose.before.yml" docker-compose.prod.yml
  "${compose[@]}" up -d --no-deps --no-build --pull never --wait --wait-timeout 180 api web || true
  exit "$status"
}
trap rollback ERR
@REGISTRY_AUTH@
omni_timed_step remote.images.pull bash -c @IMAGE_PULL_QUOTED@
omni_timed_step remote.containers.health "${compose[@]}" up -d --no-deps --no-build --pull never --wait --wait-timeout 180 @FORCE_RECREATE@ api web
"${compose[@]}" ps api web
# Healthy nao basta: api e web precisam rodar a tag deste deploy. Sem isto, um IMAGE_TAG nao
# gravado sobe a imagem antiga e todos os smoke tests passam (deploy 2026-12-10).
verify_release_images() {
  local svc cid image
  for svc in api web; do
    cid=$("${compose[@]}" ps -q "$svc")
    image=$(docker inspect --format '{{.Config.Image}}' "$cid")
    if [[ "$image" != *:@TAG@ ]]; then
      echo "ERRO: $svc roda $image; esperado a tag @TAG@." >&2
      return 1
    fi
  done
}
omni_timed_step remote.images.verify verify_release_images
omni_timed_step remote.http.health curl --fail --silent --show-error --retry 5 --retry-delay 3 --retry-all-errors --output /dev/null @PUBLIC_URL@/healthz
omni_timed_step remote.http.web curl --fail --silent --show-error --retry 5 --retry-delay 3 --retry-all-errors --output /dev/null @PUBLIC_URL@/
# Agente de observabilidade (mesma imagem da API): opcional, nunca bloqueia nem
# reverte o deploy de api/web.
"${compose[@]}" up -d --no-deps --no-build --pull never obs-agent \
  || echo 'Aviso: obs-agent nao subiu; api/web seguem no ar.' >&2
docker ps --format '{{.Names}} {{.Image}}' > "$release/images.after.txt"
touch "$release/app.success"
trap - ERR
# WAHA e n8n: recriados SO quando a imagem pedida pelo compose difere da que roda. Sem
# mudanca, nada e baixado nem reiniciado. Roda depois do sucesso de api/web e fora do trap:
# falha aqui nunca reverte o app. Container ausente nao e criado (o alerta de imagem
# defasada avisa). Caso real: WAHA ficou na imagem de julho e a WhatsApp recusou o cliente.
refresh_infra_service() {
  local svc=$1 cid running wanted
  wanted=$("${compose[@]}" config --format json "$svc" | jq -r --arg s "$svc" '.services[$s].image // empty') || return 0
  cid=$("${compose[@]}" ps -q "$svc") || return 0
  [[ -n "$wanted" && -n "$cid" ]] || return 0
  running=$(docker inspect --format '{{.Config.Image}}' "$cid") || return 0
  [[ "$running" == "$wanted" ]] && return 0
  echo "Atualizando $svc: $running -> $wanted"
  if ! "${compose[@]}" pull "$svc"; then
    echo "Aviso: pull de $svc falhou; segue em $running." >&2
    return 0
  fi
  if ! "${compose[@]}" up -d --no-deps --no-build --pull never --wait --wait-timeout 240 "$svc"; then
    echo "ERRO: $svc nao ficou saudavel em $wanted; voltando para $running." >&2
    docker compose --env-file @ENV_FILE@ -f "$release/compose.before.yml" --project-directory . \
      up -d --no-deps --no-build --pull never "$svc" || echo "ERRO: $svc nao voltou; conferir na VPS." >&2
  fi
  return 0
}
refresh_infra() {
  local svc
  for svc in waha n8n; do refresh_infra_service "$svc"; done
}
omni_timed_step remote.infra.refresh refresh_infra || true
docker ps --format '{{.Names}} {{.Image}}' > "$release/images.after.txt"
