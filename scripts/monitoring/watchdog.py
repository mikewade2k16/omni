#!/usr/bin/env python3
"""Supervisor do host. Observa por padrao; --apply habilita acoes permitidas."""

import argparse
from concurrent.futures import ThreadPoolExecutor
from datetime import datetime
import fcntl
import json
import os
from pathlib import Path
import time
from urllib.parse import urlsplit

import watchdog_io as io
from watchdog_history import History
import watchdog_reports
import watchdog_settings
import watchdog_snapshot


def save(path, value):
    temporary = path.with_suffix(".tmp")
    with temporary.open("w") as output:
        json.dump(value, output)
        output.flush()
        os.fsync(output.fileno())
    temporary.replace(path)


def load(path, default):
    # JSON corrompido deve interromper o supervisor, nunca apagar limites/manutencao.
    return json.loads(path.read_text()) if path.exists() else default


def manual_event(event):
    return event.get("Action", event.get("status")) in ("stop", "kill", "pause", "destroy")


class Watchdog:
    def __init__(self, config, state, persist, apply=False, history=None):
        self.config, self.state, self.persist, self.apply = config, state, persist, apply
        self.history = history
        for key in ("containers", "incidents"):
            state.setdefault(key, {})
        state.setdefault("outbox", [])
        self.now = time.time()

    def incident(self, key, message):
        previous = self.state["incidents"].get(key)
        if not previous or previous["message"] != message or self.now - previous["at"] >= 3600:
            self.queue(message)
            self.state["incidents"][key] = {"message": message, "at": self.now}

    def queue(self, message):
        print("[watchdog] " + message, flush=True)
        if len(self.state["outbox"]) >= 1000:
            raise RuntimeError("fila de avisos cheia; verificar canais antes de recuperar")
        self.state["outbox"].append(message)
        if self.history:
            self.history.event(self.now, message)

    def resolve(self, key):
        if key in self.state["incidents"]:
            self.queue("RECUPERADO: " + self.state["incidents"].pop(key)["message"])

    def cycle(self):
        self.now = time.time()
        try:
            self.containers()
            self.resolve("docker")
        except Exception:
            self.incident("docker", "Falha ao consultar Docker; recuperacao suspensa, HTTPS continua sendo verificado")
        self.sites()
        if self.history:
            access_log = self.config.get("reports", {}).get("access_log")
            if access_log:
                if self.history.ingest(access_log, time.time()):
                    self.resolve("access-log")
                else:
                    self.incident("access-log", "Coleta de acessos sem cobertura completa; relatorio sinalizara dados parciais")
            try:
                report_config, settings_error = watchdog_settings.effective(self.history, self.config, time.time())
                if settings_error:
                    self.incident("report-settings", settings_error)
                else:
                    self.resolve("report-settings")
                watchdog_reports.tick(self.history, {**self.config, "reports": report_config}, self.state, time.time(), io.notify)
                self.resolve("reports")
            except Exception:
                self.incident("reports", "Falha ao preparar/enviar relatorio; historico e envio pendente preservados")
        self.resolve("supervisor")
        self.persist()
        if self.state["outbox"]:
            batch = self.state["outbox"][:5]
            if io.notify("\n".join(batch)):
                del self.state["outbox"][:len(batch)]
                self.state["last_delivery"] = time.time()
        if self.history:
            try:
                if watchdog_snapshot.publish(self.history, self.config, self.state, time.time()):
                    self.resolve("panel-sync")
            except Exception:
                self.incident("panel-sync", "Painel sem sincronizacao do supervisor; observacao local continua")
        self.persist()

    def containers(self):
        until = int(self.now) - 1
        since = self.state.get("cursor", until - 30)
        history = io.events(since, until)
        # Docker retém só os últimos 256 eventos. Lacunas bloqueiam recuperacao.
        reliable = ("cursor" in self.state and until - since <= 120 and len(history) < 256)
        if not reliable:
            self.incident("history", "Historico Docker incompleto: recuperacao de parados bloqueada neste ciclo")
        else:
            self.resolve("history")
        self.events_until = until
        by_id = {}
        for event in history:
            actor = event.get("Actor", {}).get("ID", event.get("id", ""))
            by_id.setdefault(actor, []).append(event)
        ids = io.docker("ps", "-aq", "--no-trunc").split()
        for record in self.state["containers"].values():
            if any(manual_event(e) for e in by_id.get(record.get("id"), [])):
                record["manual"] = True
        observed = set()
        for ident in ids:
            try:
                container = io.inspect(ident)
            except Exception:
                self.incident("inspect:" + ident[:12], "Falha ao inspecionar container " + ident[:12])
                continue
            self.resolve("inspect:" + ident[:12])
            name = container["Name"].lstrip("/")
            observed.add(name)
            self.container(container, by_id.get(ident, []), reliable)
        for name in self.config.get("recover", {}):
            if name not in observed:
                self.incident("container:" + name, f"Container esperado ausente: {name}; requer revisao")
        self.state["cursor"] = until
        self.state["observed_containers"] = sorted(observed)
        self.state["last_docker_scan"] = self.now

    def container(self, c, events, reliable):
        name, ident = c["Name"].lstrip("/"), c["Id"]
        current = c["State"]
        status = current["Status"]
        record = self.state["containers"].setdefault(name, {})
        previous = record.get("status")
        if record.get("id") != ident:
            # A recriacao nao pode zerar o orcamento de tentativas do servico.
            record.update(id=ident, manual=False, failures=0)
        if any(manual_event(e) for e in events):
            record["manual"] = True
        if any(e.get("Action") == "start" for e in events) and status == "running":
            record["manual"] = False
        record["status"] = status
        if not reliable:
            # Uma parada manual pode ter ocorrido na lacuna; nao reutilizar prova antiga.
            record["unexpected"] = False
        if self.history:
            self.history.container(c, self.now, record.get("manual", False) or
                                   name in self.config.get("maintenance", []))
        key = "container:" + name
        unhealthy = current.get("Health", {}).get("Status") == "unhealthy"
        policy = c["HostConfig"].get("RestartPolicy", {}).get("Name")
        expected = policy in ("always", "unless-stopped", "on-failure") or name in self.config.get("recover", {})
        record.update(health=current.get("Health", {}).get("Status", ""), checkedAt=self.now, expected=expected)
        if status == "running" and current.get("Health", {}).get("Status") == "starting":
            record["failures"] = 0
            return
        if status == "running" and not unhealthy:
            record["failures"] = 0
            record["unexpected"] = False
            self.resolve(key)
            return
        if not expected:
            return
        if record.get("manual") or name in self.config.get("maintenance", []):
            record["unexpected"] = False
            self.incident(key, f"Container {name}: parada manual/manutencao; recuperacao bloqueada")
            return
        record["failures"] = record.get("failures", 0) + 1
        reason = "unhealthy" if unhealthy else status
        self.incident(key, f"Container indisponivel: {name} ({reason}, exit={current.get('ExitCode')})")
        rule = self.config.get("recover", {}).get(name)
        actions = {e.get("Action") for e in events}
        if reliable and status in ("exited", "dead", "restarting") and (previous == "running" or "die" in actions):
            record["unexpected"] = True
        if not self.apply or rule is None or record["failures"] < 3:
            return
        # Nunca disputar com o restart manager nem despausar uma parada intencional.
        if status not in ("running", "exited", "dead") or not reliable:
            return
        if status != "running":
            if not record.get("unexpected"):
                return
        else:
            started = datetime.fromisoformat(current["StartedAt"].replace("Z", "+00:00"))
            if self.now - started.timestamp() < 120:
                return
        attempts = [at for at in record.get("attempts", []) if self.now - at < 3600]
        if len(attempts) >= 3 or (attempts and self.now - attempts[-1] < 300):
            return
        # Revalidar imediatamente antes da mutacao: protege parada manual concorrente.
        recent = io.events(getattr(self, "events_until", self.state["cursor"]), int(time.time()))
        if len(recent) >= 256 or any(manual_event(e) and e.get("Actor", {}).get("ID") == ident for e in recent):
            record["manual"] = True
            return
        fresh = io.inspect(ident)
        if fresh["State"]["Status"] != status:
            return
        if status == "running" and fresh["State"].get("Health", {}).get("Status") != "unhealthy":
            return
        # Contabilizar ANTES da tentativa, inclusive se o processo for interrompido.
        record["attempts"] = attempts + [self.now]
        self.queue(f"Tentativa de recuperacao de {name}: {len(attempts) + 1}/3 por hora")
        self.persist()
        try:
            if status == "running":
                io.docker("restart", "--time", "10", ident)
            else:
                try:
                    io.docker("start", ident)
                except Exception:
                    failed = io.inspect(ident)
                    self.recreate(failed, rule)
            # Sucesso exige observacao saudavel em ciclo posterior, nao so exit 0.
        except Exception:
            self.queue(f"Recuperacao falhou: {name}; diagnostico necessario")

    def recreate(self, c, rule):
        # Somente receita explicita para a assinatura conhecida; nao recriar bancos.
        error = c["State"].get("Error", "")
        if "network" not in error or "not found" not in error or not rule.get("compose"):
            raise RuntimeError("sem receita de recuperacao")
        recipe = rule["compose"]
        labels = c["Config"].get("Labels", {})
        if (labels.get("com.docker.compose.project") != recipe["project"] or
                labels.get("com.docker.compose.service") != recipe["service"]):
            raise RuntimeError("receita nao corresponde ao container")
        io.command(["docker", "compose", "--project-directory", recipe["directory"],
                    "-p", recipe["project"], "-f", recipe["file"], "up", "-d",
                    "--no-deps", "--no-build", "--pull", "never", "--force-recreate",
                    recipe["service"]], timeout=60)

    def sites(self):
        sites = {site["url"]: site.get("codes", list(range(200, 400)))
                 for site in self.config.get("sites", [])}
        proxy = self.config.get("caddy")
        if proxy:
            try:
                hosts = io.public_hosts(proxy["container"], proxy["config"])
                self.state["hosts"] = hosts
                self.resolve("discovery")
            except Exception:
                hosts = self.state.get("hosts", [])
                self.incident("discovery", "Falha na descoberta de dominios Caddy; usando ultima lista conhecida")
            for host in hosts:
                sites.setdefault("https://" + host + "/", list(range(200, 400)))
        if not sites:
            self.incident("sites-empty", "Nenhum site configurado para monitoramento HTTPS")
        def check(item):
            url, codes = item
            parsed = urlsplit(url)
            if parsed.scheme != "https" or not parsed.hostname or parsed.username or parsed.password:
                raise ValueError("site deve ser HTTPS sem credenciais")
            try:
                code = io.http_status(url)
            except Exception:
                code = 0
            return url, code, codes

        with ThreadPoolExecutor(max_workers=4) as pool:
            results = list(pool.map(check, sites.items()))
        self.state["site_targets"] = sorted(sites)
        for url, code, codes in results:
            self.state.setdefault("site_observations", {})[url] = {
                "url": url, "online": code in codes, "code": code, "checkedAt": time.time()}
            if self.history:
                self.history.sample(url, time.time(), code in codes, code)
            key = "site:" + url
            if code in codes:
                self.resolve(key)
            else:
                self.incident(key, f"Site indisponivel: {url} (HTTP {code}; 0=DNS/TLS/conexao/timeout)")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--config", required=True, type=Path)
    parser.add_argument("--state-dir", required=True, type=Path)
    parser.add_argument("--apply", action="store_true")
    parser.add_argument("--once", action="store_true")
    args = parser.parse_args()
    os.umask(0o077)
    args.state_dir.mkdir(parents=True, exist_ok=True)
    with (args.state_dir / "lock").open("w") as lock:
        fcntl.flock(lock, fcntl.LOCK_EX | fcntl.LOCK_NB)
        path = args.state_dir / "state.json"
        state = load(path, {})
        history = History(args.state_dir / "history.sqlite3")
        watchdog = Watchdog({}, state, lambda: save(path, state), args.apply, history)
        while True:
            watchdog.config = load(args.config, {})
            try:
                watchdog.cycle()
            except Exception as error:
                # Nao incluir payloads, comandos, configs ou credenciais na mensagem.
                watchdog.incident("supervisor", "Supervisor falhou: " + type(error).__name__)
                watchdog.persist()
                batch = state["outbox"][:5]
                if batch and io.notify("\n".join(batch)):
                    del state["outbox"][:len(batch)]
                    watchdog.persist()
            if args.once:
                break
            time.sleep(30)


if __name__ == "__main__":
    main()
