"""I/O limitado do supervisor: Docker, HTTPS e notificacoes fora da API Omni."""

import json
import os
import smtplib
import ssl
import subprocess
import urllib.request
from email.message import EmailMessage


def command(args, timeout=20, input_text=None):
    result = subprocess.run(args, capture_output=True, text=True, timeout=timeout,
                            check=False, input=input_text)
    if result.returncode:
        # stderr pode conter credenciais do Compose; nao persistir nem imprimir.
        raise RuntimeError(f"comando {args[0]} falhou (exit {result.returncode})")
    return result.stdout


def docker(*args):
    return command(["docker", *args])


def inspect(target):
    return json.loads(docker("inspect", "--type", "container", target))[0]


def events(since, until):
    raw = docker("events", "--since", str(int(since)), "--until", str(int(until)),
                 "--filter", "type=container", "--format", "{{json .}}")
    return [json.loads(line) for line in raw.splitlines() if line]


def public_hosts(container, path):
    """Usa a configuracao real do proxy, sem persistir conteudo ou segredos."""
    config = json.loads(docker("exec", container, "caddy", "adapt", "--config", path))
    hosts = set()

    def walk(value):
        if isinstance(value, dict):
            for host in value.get("host", []):
                if isinstance(host, str) and "." in host and "*" not in host:
                    hosts.add(host)
            for child in value.values():
                walk(child)
        elif isinstance(value, list):
            for child in value:
                walk(child)

    walk(config.get("apps", {}).get("http", {}))
    if not hosts:
        raise RuntimeError("nenhum dominio publico encontrado no Caddy")
    return sorted(hosts)


def http_status(url):
    # GET real, TLS validado e redirects limitados; nunca baixar a pagina no log.
    return int(command(["curl", "--silent", "--show-error", "--location",
                        "--max-redirs", "5", "--user-agent", "Omni-VPS-Watchdog/1.0", "--proto", "=https",
                        "--proto-redir", "=https", "--connect-timeout", "4",
                        "--max-time", "8", "--output", "/dev/null",
                        "--write-out", "%{http_code}", url], timeout=10))


def notify(message, subject=None, html=None, recipients=None):
    """Retorna sucesso somente apos entrega a pelo menos um canal independente."""
    ok = False
    url = os.environ.get("ALERT_NTFY_URL")
    if url:
        try:
            remaining, delivered = message, True
            while remaining:
                chunk = remaining.encode()[:3000].decode("utf-8", errors="ignore")
                remaining = remaining[len(chunk):]
                request = urllib.request.Request(url, data=chunk.encode(), method="POST")
                with urllib.request.urlopen(request, timeout=10) as response:
                    delivered = (200 <= response.status < 300) and delivered
            ok = delivered
        except Exception:
            print("[watchdog] entrega ntfy falhou", flush=True)
    token = os.environ.get("ALERT_TELEGRAM_BOT_TOKEN")
    chat = os.environ.get("ALERT_TELEGRAM_CHAT_ID")
    if token and chat:
        try:
            delivered = True
            for start in range(0, len(message), 3500):
                request = urllib.request.Request(
                    f"https://api.telegram.org/bot{token}/sendMessage",
                    data=json.dumps({"chat_id": chat, "text": message[start:start+3500]}).encode(),
                    headers={"Content-Type": "application/json"})
                with urllib.request.urlopen(request, timeout=10) as response:
                    delivered = bool(json.load(response).get("ok")) and delivered
            ok = delivered or ok
        except Exception:
            print("[watchdog] entrega telegram falhou", flush=True)
    recipients = recipients or os.environ.get("OBS_ALERT_EMAILS", "").split(",")
    if os.environ.get("SMTP_HOST") and any(recipients):
        try:
            mail = EmailMessage()
            mail["From"] = os.environ["SMTP_FROM_EMAIL"]
            mail["To"] = ",".join(recipients)
            mail["Subject"] = subject or "[Omni VPS] Supervisor de disponibilidade"
            mail.set_content(message)
            if html:
                mail.add_alternative(html, subtype="html")
            port = int(os.environ.get("SMTP_PORT", "587"))
            if port == 465:
                transport = smtplib.SMTP_SSL(os.environ["SMTP_HOST"], port, timeout=10,
                                            context=ssl.create_default_context())
            else:
                transport = smtplib.SMTP(os.environ["SMTP_HOST"], port, timeout=10)
            with transport as smtp:
                if port != 465:
                    smtp.starttls(context=ssl.create_default_context())
                if os.environ.get("SMTP_USERNAME"):
                    smtp.login(os.environ["SMTP_USERNAME"], os.environ["SMTP_PASSWORD"])
                smtp.send_message(mail)
            ok = True
        except Exception:
            print("[watchdog] entrega SMTP falhou", flush=True)
    if not ok:
        print("[watchdog] aviso pendente: nenhum canal confirmou entrega", flush=True)
    return ok
