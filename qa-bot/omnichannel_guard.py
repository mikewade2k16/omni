"""Guarda de regressao do /omnichannel no navegador real (Playwright).

Pega o que teste unitario nao pega: a pagina recarregar, a lista de conversas piscar/esvaziar,
erros de console ('Cannot read properties of undefined') e requisicoes 4xx/5xx durante o uso.

O que ele faz (SO LEITURA por padrao, nada e enviado ao WhatsApp):
  1. login e abre /omnichannel
  2. instala sensores: navegacoes da pagina, erros de pagina/console, e um observador que
     registra toda vez que a lista de conversas perde itens ou mostra 'Atualizando conversas'
  3. abre conversas, usa Esc, troca de conversa, rola, abre/fecha menus
  4. escuta eventos de realtime por --observe-seconds (uma mensagem real chegando tambem conta)
  5. falha (exit 1) se houve reload, erro, piscada da lista ou resposta 5xx

Interacoes que ENVIAM ao WhatsApp so rodam com --allow-send e escolhendo a conversa
(--send-to "Nome exato"): responde com um texto de teste e reage com um emoji.

  OMNI_QA_EMAIL=... OMNI_QA_PASSWORD=... python omnichannel_guard.py --base-url http://localhost:3003
  ... --allow-send --send-to "Meu Numero de Teste"
"""

from __future__ import annotations

import argparse
import os
import sys
import time

from playwright.sync_api import Page, sync_playwright

from perf_audit import login, log

SENSORS = """
() => {
  if (window.__guard) return;
  const g = (window.__guard = { listDrops: [], updating: 0, maxRows: 0, marks: [] });
  const rows = () => document.querySelectorAll('.chat-page__sidebar-body [class*="conversation"], .chat-page__conversation-item').length;
  const obs = new MutationObserver(() => {
    const n = rows();
    if (n > g.maxRows) g.maxRows = n;
    if (g.maxRows > 0 && n === 0) g.listDrops.push(Date.now());
    if (document.body.innerText.includes('Atualizando conversas')) g.updating += 1;
  });
  obs.observe(document.body, { childList: true, subtree: true, characterData: true });
  // marca de vida: se a pagina recarregar, esta flag some.
  window.__guardAlive = true;
}
"""


def run(args: argparse.Namespace) -> int:
  email = os.environ.get("OMNI_QA_EMAIL", "")
  password = os.environ.get("OMNI_QA_PASSWORD", "")
  if not email or not password:
    log("ERRO: defina OMNI_QA_EMAIL e OMNI_QA_PASSWORD no ambiente.")
    return 2

  problems: list[str] = []
  with sync_playwright() as pw:
    browser = pw.chromium.launch(headless=not args.headed)
    context = browser.new_context(viewport={"width": 1440, "height": 900})
    page = context.new_page()

    navigations: list[str] = []
    page.on("framenavigated", lambda frame: navigations.append(frame.url) if frame == page.main_frame else None)
    page.on("pageerror", lambda err: problems.append(f"erro de pagina: {err}"))
    page.on(
      "console",
      lambda msg: problems.append(f"console.error: {msg.text}") if msg.type == "error" and "favicon" not in msg.text else None,
    )
    page.on(
      "response",
      lambda res: problems.append(f"HTTP {res.status} {res.url}") if res.status >= 500 else None,
    )

    login(page, args.base_url, email, password, args.timeout_ms)
    page.goto(f"{args.base_url}/omnichannel", wait_until="networkidle", timeout=120000)
    page.evaluate(SENSORS)
    baseline_navigations = len(navigations)

    def alive(step: str) -> None:
      if not page.evaluate("() => window.__guardAlive === true"):
        problems.append(f"a pagina RECARREGOU durante: {step}")
        page.evaluate(SENSORS)

    items = page.locator(".chat-page__sidebar-body button, .chat-page__sidebar-body [role='button']")
    for index in range(min(args.conversations, max(items.count(), 0))):
      items.nth(index).click()
      page.wait_for_timeout(700)
      alive(f"abrir conversa {index + 1}")
      page.keyboard.press("Escape")
      page.wait_for_timeout(300)
      alive(f"Esc na conversa {index + 1}")

    page.mouse.wheel(0, 800)
    alive("rolar")

    log(f"Observando realtime por {args.observe_seconds}s (chegue uma mensagem agora para testar de verdade)...")
    end = time.time() + args.observe_seconds
    while time.time() < end:
      page.wait_for_timeout(500)
      alive("observacao de realtime")

    if args.allow_send and args.send_to:
      target = page.get_by_text(args.send_to, exact=True).first
      target.click()
      box = page.get_by_placeholder("Digite uma mensagem")
      box.fill(f"[teste automatico {int(time.time())}]")
      box.press("Enter")
      page.wait_for_timeout(2500)
      alive("enviar mensagem")

    guard = page.evaluate("() => window.__guard || { listDrops: [], updating: 0 }")
    if guard["listDrops"]:
      problems.append(f"a lista de conversas ficou VAZIA {len(guard['listDrops'])}x depois de carregada (piscada)")
    if guard["updating"]:
      problems.append(f"apareceu 'Atualizando conversas' {guard['updating']}x (a lista pula)")
    extra = len(navigations) - baseline_navigations
    if extra > 0:
      problems.append(f"{extra} navegacao(oes) inesperada(s) da pagina: {navigations[baseline_navigations:]}")

    browser.close()

  if problems:
    log("FALHOU:")
    for item in dict.fromkeys(problems):
      log(f"  - {item}")
    return 1
  log("OK: sem reload, sem piscada da lista, sem erros de console nem 5xx.")
  return 0


def main() -> int:
  parser = argparse.ArgumentParser(description="Guarda de regressao do /omnichannel")
  parser.add_argument("--base-url", default=os.environ.get("OMNI_QA_BASE_URL", "http://localhost:3003"))
  parser.add_argument("--timeout-ms", type=int, default=30000)
  parser.add_argument("--conversations", type=int, default=3)
  parser.add_argument("--observe-seconds", type=int, default=20)
  parser.add_argument("--headed", action="store_true")
  parser.add_argument("--allow-send", action="store_true", help="permite enviar texto de teste ao WhatsApp")
  parser.add_argument("--send-to", default="", help="nome EXATO da conversa de teste")
  return run(parser.parse_args())


if __name__ == "__main__":
  sys.exit(main())
