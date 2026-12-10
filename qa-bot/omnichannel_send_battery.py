"""Bateria de envio do inbox do Omnichannel, pelo navegador, como um operador.

Para cada tipo (texto, foto, imagem, video, audio, documentos, video como documento e
figurinha) o robo: abre a conversa de teste, usa o "+" do composer com o item de menu certo,
escolhe o arquivo de qa-bot/fixtures/envio, envia e anota erros de tela, console e HTTP.
No fim espera o status real de cada mensagem no banco local (SENT/DELIVERED/READ/FAILED +
motivo do outbox) e imprime um relatorio.

ENVIA DE VERDADE ao WhatsApp: use SOMENTE com uma conversa de teste, pelo nome exato.

  python omnichannel_send_battery.py --send-to "Maico 😎😎"

Credenciais: OMNI_QA_EMAIL / OMNI_QA_PASSWORD no ambiente ou em qa-bot/.env (ignorado pelo git).
O banco e lido pelo container local omni-postgres-1 (so leitura).
"""

from __future__ import annotations

import argparse
import json
import os
import subprocess
import sys
import time
from dataclasses import dataclass, field
from pathlib import Path

from playwright.sync_api import Page, sync_playwright

from perf_audit import login

ROOT = Path(__file__).resolve().parent
FIXTURES = ROOT / "fixtures" / "envio"
FINAL_STATUSES = {"SENT", "DELIVERED", "READ", "FAILED"}


@dataclass
class Case:
  label: str
  menu: str | None  # item do menu "+"; None = texto puro
  file: str | None
  caption: str = ""
  reply: bool = False  # cita a ultima mensagem recebida (ou a ultima com id do WhatsApp)
  problems: list[str] = field(default_factory=list)
  message_id: str | None = None


CASES = [
  Case("texto", None, None, "Bateria Omni: texto"),
  Case("resposta citada", None, None, "Bateria Omni: resposta citada", reply=True),
  Case("foto JPG com legenda", "Fotos e videos", "foto.jpg", "Bateria Omni: foto"),
  Case("imagem PNG", "Fotos e videos", "imagem.png"),
  Case("video MP4 com legenda", "Fotos e videos", "video.mp4", "Bateria Omni: video"),
  Case("audio MP3", "Audio", "audio.mp3"),
  Case("audio OGG (voz)", "Audio", "voz.ogg"),
  Case("PDF", "Documento (sem compressao)", "documento.pdf", "Bateria Omni: PDF"),
  Case("DOCX", "Documento (sem compressao)", "documento.docx"),
  Case("CSV", "Documento (sem compressao)", "planilha.csv"),
  Case("TXT", "Documento (sem compressao)", "texto.txt"),
  Case("video como documento", "Documento (sem compressao)", "video.mp4"),
  Case("figurinha WebP", "Figurinha", "figurinha.webp"),
]


def log(msg: str) -> None:
  print(f"[envio] {msg}", flush=True)


def load_dotenv() -> None:
  env_file = ROOT / ".env"
  if not env_file.exists():
    return
  for line in env_file.read_text(encoding="utf-8").splitlines():
    key, sep, value = line.strip().partition("=")
    if sep and key and not key.startswith("#") and key not in os.environ:
      os.environ[key] = value.strip().strip('"').strip("'")


def sql(query: str) -> list[dict]:
  """Consulta so-leitura no Postgres local; devolve linhas como dict (json_agg)."""
  wrapped = f"select coalesce(json_agg(t), '[]') from ({query}) t"
  out = subprocess.run(
    ["docker", "exec", "omni-postgres-1", "sh", "-c",
     'psql -U "$POSTGRES_USER" -d "$POSTGRES_DB" -At -v ON_ERROR_STOP=1 -c "$0"', wrapped],
    capture_output=True, text=True, check=True,
  )
  return json.loads(out.stdout.strip() or "[]")


def quote(value: str) -> str:
  return "'" + value.replace("'", "''") + "'"


def find_conversation(name: str) -> str:
  rows = sql(f"select id::text from messaging.conversations where contact_name = {quote(name)}")
  if len(rows) != 1:
    raise SystemExit(f"Conversa de teste '{name}' nao encontrada (ou ambigua): {len(rows)} resultado(s).")
  return rows[0]["id"]


def outbound_since(conversation_id: str, since_iso: str) -> list[dict]:
  return sql(
    "select m.id::text id, m.message_type, m.media_file_name, m.status, m.provider_error_code,"
    " m.external_message_id,"
    " (select o.status || coalesce(' / ' || nullif(o.last_error, ''), '') from messaging.outbox o"
    "   where o.payload->>'messageId' = m.id::text order by o.created_at desc limit 1) outbox"
    " from messaging.messages m"
    f" where m.conversation_id = {quote(conversation_id)}::uuid and m.direction = 'OUTBOUND'"
    f" and m.origin = 'human' and m.created_at >= {quote(since_iso)}::timestamptz"
    " order by m.created_at"
  )


def open_conversation(page: Page, base_url: str, name: str, timeout_ms: int) -> None:
  page.goto(f"{base_url}/omnichannel", wait_until="networkidle", timeout=120000)
  page.get_by_placeholder("Buscar por nome, telefone ou mensagem").wait_for(timeout=timeout_ms)
  # A aba mostra "Grupos 11" (com contagem); grupo de WhatsApp so aparece nela.
  page.locator(".chat-page__audience-option", has_text="Grupos").first.click(timeout=timeout_ms)
  page.get_by_placeholder("Buscar por nome, telefone ou mensagem").fill(name.split(" ")[0])
  page.get_by_text(name.split(" ")[0], exact=False).locator("visible=true").first.click(timeout=timeout_ms)
  page.get_by_placeholder("Digite uma mensagem").wait_for(timeout=timeout_ms)
  page.wait_for_timeout(1500)


def send_case(page: Page, case: Case, timeout_ms: int) -> None:
  box = page.get_by_placeholder("Digite uma mensagem")
  if case.reply:
    rows = page.locator(".chat-message-row[data-message-external-id]")
    inbound = rows.filter(has=page.locator(".chat-message:not(.chat-message--out)"))
    # Grupo de teste pode so ter mensagens proprias: cita a ultima enviada (fromMe tambem
    # precisa da key completa para o WhatsApp mostrar a citacao).
    row = (inbound if inbound.count() else rows).last
    row.hover(timeout=timeout_ms)
    row.get_by_label("Mais ações da mensagem").click(timeout=timeout_ms)
    page.get_by_role("menuitem", name="Responder").click(timeout=timeout_ms)
  if case.file:
    page.get_by_label("Adicionar anexo").click(timeout=timeout_ms)
    with page.expect_file_chooser(timeout=timeout_ms) as chooser:
      page.get_by_role("menuitem", name=case.menu).click(timeout=timeout_ms)
    chooser.value.set_files(str(FIXTURES / case.file))
    page.wait_for_timeout(800)
  if case.caption:
    box.fill(case.caption)
  page.get_by_label("Enviar", exact=True).click(timeout=timeout_ms)


def evolution_quote(external_id: str) -> dict | None:
  """contextInfo com que a mensagem saiu, lido do banco da propria Evolution (so leitura).
  Prova que o WhatsApp recebeu a citacao: sem participant o app descarta o quote."""
  query = (
    "select coalesce(\"contextInfo\", message->'extendedTextMessage'->'contextInfo') "
    f"from \"Message\" where key->>'id' = {quote(external_id)} limit 1"
  )
  out = subprocess.run(
    ["docker", "exec", "omni-evolution-db-1", "sh", "-c",
     'psql -U "$POSTGRES_USER" -d "${POSTGRES_DB:-evolution}" -At -c "$0"', query],
    capture_output=True, text=True, check=False,
  )
  text = out.stdout.strip()
  return json.loads(text) if text else None


def wait_new_message(conversation_id: str, since_iso: str, known: int, timeout_s: float) -> list[dict]:
  end = time.time() + timeout_s
  rows = outbound_since(conversation_id, since_iso)
  while len(rows) <= known and time.time() < end:
    time.sleep(1)
    rows = outbound_since(conversation_id, since_iso)
  return rows


def run(args: argparse.Namespace) -> int:
  load_dotenv()
  email = os.environ.get("OMNI_QA_EMAIL", "")
  password = os.environ.get("OMNI_QA_PASSWORD", "")
  if not email or not password:
    log("ERRO: defina OMNI_QA_EMAIL e OMNI_QA_PASSWORD (ambiente ou qa-bot/.env).")
    return 2
  if not args.send_to:
    log("ERRO: --send-to com o nome EXATO da conversa de teste e obrigatorio (envia de verdade).")
    return 2

  conversation_id = find_conversation(args.send_to)
  since_iso = sql("select now()::text as now")[0]["now"]
  cases = [case for case in CASES if not args.only or case.label in args.only]
  page_problems: list[str] = []
  current: dict[str, Case | None] = {"case": None}

  def note(problem: str) -> None:
    target = current["case"]
    (target.problems if target else page_problems).append(problem)

  with sync_playwright() as pw:
    browser = pw.chromium.launch(headless=not args.headed)
    page = browser.new_context(viewport={"width": 1440, "height": 900}).new_page()
    page.on("pageerror", lambda err: note(f"erro de pagina: {err}"))
    page.on("console", lambda msg: note(f"console: {msg.text[:160]}") if msg.type == "error" else None)
    page.on(
      "response",
      lambda res: note(f"HTTP {res.status} {res.request.method} {res.url.split('/v1/')[-1][:90]}")
      if res.status >= 400 and "/v1/" in res.url else None,
    )

    login(page, args.base_url, email, password, args.timeout_ms)
    open_conversation(page, args.base_url, args.send_to, args.timeout_ms)

    known = 0
    for index, case in enumerate(cases, 1):
      current["case"] = case
      log(f"{index}/{len(cases)} enviando {case.label}...")
      try:
        send_case(page, case, args.timeout_ms)
      except Exception as exc:  # noqa: BLE001 - registra e segue para o proximo tipo
        case.problems.append(f"nao conseguiu enviar pela tela: {str(exc).splitlines()[0][:160]}")
        page.keyboard.press("Escape")
        continue
      rows = wait_new_message(conversation_id, since_iso, known, args.create_timeout)
      if len(rows) > known:
        case.message_id = rows[known]["id"]
        known = len(rows)
      else:
        alert = page.locator("[role='alert']").all_inner_texts()
        case.problems.append("mensagem nao chegou ao servidor" + (f" (tela: {' | '.join(alert)[:160]})" if alert else ""))
      page.wait_for_timeout(args.gap_ms)
    current["case"] = None

    log(f"Aguardando o status final no WhatsApp (ate {args.settle_timeout}s)...")
    end = time.time() + args.settle_timeout
    rows = outbound_since(conversation_id, since_iso)
    while time.time() < end and any(row["status"] not in FINAL_STATUSES for row in rows):
      time.sleep(2)
      rows = outbound_since(conversation_id, since_iso)
    browser.close()

  by_id = {row["id"]: row for row in rows}
  failures = 0
  log("")
  log("RESULTADO")
  for case in cases:
    row = by_id.get(case.message_id or "")
    status = row["status"] if row else "NAO CRIADA"
    ok = row is not None and status in {"SENT", "DELIVERED", "READ"}
    failures += 0 if ok else 1
    detail = ""
    if ok and case.reply:
      context = evolution_quote(row.get("external_message_id") or "")
      if not context or not context.get("stanzaId") or not context.get("participant"):
        ok, failures = False, failures + 1
        detail = f" mas SEM citacao no WhatsApp (contextInfo={context})"
      else:
        detail = " com citacao (stanzaId + participant)"
    if row and status == "FAILED":
      detail = f" codigo={row['provider_error_code'] or '-'} outbox={row['outbox'] or '-'}"
    elif row and status == "PENDING":
      detail = f" (ainda pendente) outbox={row['outbox'] or '-'}"
    log(f"  [{'OK ' if ok else 'ERRO'}] {case.label:<24} {status}{detail}")
    for problem in dict.fromkeys(case.problems):
      log(f"         - {problem}")
  for problem in dict.fromkeys(page_problems):
    log(f"  pagina: {problem}")
  log(f"{len(cases) - failures}/{len(cases)} tipos enviados com sucesso.")
  return 1 if failures else 0


def main() -> None:
  parser = argparse.ArgumentParser(description="Bateria de envio do inbox (envia de verdade)")
  parser.add_argument("--base-url", default=os.environ.get("OMNI_QA_BASE_URL", "http://localhost:3003"))
  parser.add_argument("--send-to", default="", help="nome EXATO da conversa de teste")
  parser.add_argument("--only", nargs="*", default=[], help="rotulos dos casos (padrao: todos)")
  parser.add_argument("--timeout-ms", type=int, default=30000)
  parser.add_argument("--create-timeout", type=float, default=60, help="segundos para a mensagem aparecer no banco")
  parser.add_argument("--settle-timeout", type=float, default=120, help="segundos para o status final")
  parser.add_argument("--gap-ms", type=int, default=1500, help="pausa entre envios")
  parser.add_argument("--headed", action="store_true")
  sys.exit(run(parser.parse_args()))


if __name__ == "__main__":
  main()
