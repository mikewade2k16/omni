"""Historico operacional autoritativo em SQLite, independente do banco do Omni."""

import json
import os
from pathlib import Path
import sqlite3


class History:
    def __init__(self, path):
        self.db = sqlite3.connect(path)
        self.db.executescript("""
            pragma journal_mode=WAL;
            create table if not exists samples (
                target text not null, at real not null, online integer not null,
                code integer not null, primary key(target,at));
            create index if not exists samples_at on samples(at);
            create table if not exists evidence (
                target text not null, at real not null, state text not null,
                reason text not null, primary key(target,at));
            create index if not exists evidence_at on evidence(at);
            create table if not exists events (
                at real not null, message text not null);
            create index if not exists events_at on events(at);
            create table if not exists traffic (
                host text not null, bucket integer not null, status integer not null,
                requests integer not null, primary key(host,bucket,status));
            create index if not exists traffic_bucket on traffic(bucket);
            create table if not exists traffic_windows (
                start real not null, end real not null, complete integer not null);
            create index if not exists traffic_windows_end on traffic_windows(end);
            create table if not exists metadata (key text primary key, value text not null);
            create table if not exists reports (
                slot text primary key, at real not null, text text not null,
                html text not null, sent integer not null default 0,
                attempted real, data text not null default '[]');
            create index if not exists reports_pending on reports(sent,at);
        """)

    def sample(self, url, at, online, code):
        with self.db:
            self.db.execute("insert or replace into samples values (?,?,?,?)",
                            (url, at, int(online), code))

    def container(self, c, at, manual):
        state = c["State"]
        reason = "causa nao determinada"
        if state.get("OOMKilled"):
            reason = "Docker confirmou falta de memoria (OOM)"
        elif "network" in state.get("Error", "") and "not found" in state.get("Error", ""):
            reason = "Docker confirmou rede ausente"
        elif manual:
            reason = "parada solicitada/manutencao; autoria nao determinada"
        elif state.get("Health", {}).get("Status") == "unhealthy":
            reason = "healthcheck unhealthy; causa raiz nao determinada"
        status = state["Status"]
        if state.get("Health"):
            status += "/" + state["Health"]["Status"]
        if state["Status"] != "running":
            status += f" (exit={state.get('ExitCode')})"
        target = c["Name"].lstrip("/")
        previous = self.db.execute("select at,state,reason from evidence where target=? order by at desc limit 1",
                                   (target,)).fetchone()
        if previous and previous[1:] == (status, reason) and at - previous[0] < 300:
            return
        with self.db:
            self.db.execute("insert or replace into evidence values (?,?,?,?)",
                            (target, at, status, reason))

    def event(self, at, message):
        with self.db:
            self.db.execute("insert into events values (?,?)", (at, message))

    def meta(self, key):
        row = self.db.execute("select value from metadata where key=?", (key,)).fetchone()
        return json.loads(row[0]) if row else None

    def put_meta(self, key, value):
        self.db.execute("insert or replace into metadata values (?,?)", (key, json.dumps(value)))

    def ingest(self, filename, now):
        """Cursor transacional. Arquivo rotacionado/truncado marca cobertura parcial."""
        path = Path(filename)
        previous = self.meta("access_cursor")
        start = previous["at"] if previous else now
        try:
            with path.open("rb") as source:
                stat = os.fstat(source.fileno())
                identity = [stat.st_dev, stat.st_ino]
                same = previous and previous["id"] == identity and stat.st_size >= previous["offset"]
                offset = previous["offset"] if same else 0
                source.seek(offset)
                # Limite por ciclo. Backlog acima disso e explicito, nunca vira zero acessos.
                data = source.read(16 * 1024 * 1024)
                end = data.rfind(b"\n") + 1
                lines = data[:end].splitlines()
                valid = True
                counts = {}
                for line in lines:
                    try:
                        entry = json.loads(line)
                        host, at, status = entry["site_host"], float(entry["ts"]), int(entry["status"])
                        if not isinstance(host, str) or not host or len(host) > 253 or not 100 <= status <= 599:
                            raise ValueError("registro invalido")
                        key = (host.lower(), int(at // 60) * 60, status)
                        counts[key] = counts.get(key, 0) + 1
                    except (ValueError, KeyError, TypeError):
                        valid = False
                complete = bool(same and valid and offset + end >= stat.st_size)
                with self.db:
                    for key, count in counts.items():
                        self.db.execute("""insert into traffic values (?,?,?,?)
                            on conflict(host,bucket,status) do update set requests=requests+excluded.requests""",
                                        (*key, count))
                    self.put_meta("access_cursor", {"id": identity, "offset": offset + end, "at": now})
                    self.db.execute("insert into traffic_windows values (?,?,?)", (start, now, int(complete)))
                return complete
        except OSError:
            with self.db:
                self.db.execute("insert into traffic_windows values (?,?,0)", (start, now))
            return False

    def prune(self, now):
        if now - (self.meta("last_prune") or 0) < 86400:
            return
        cutoff = now - 90 * 86400
        with self.db:
            for table, column in (("samples", "at"), ("evidence", "at"), ("events", "at"),
                                  ("traffic", "bucket"), ("traffic_windows", "end")):
                self.db.execute(f"delete from {table} where {column} < ?", (cutoff,))
            self.db.execute("delete from reports where at < ? and sent=1", (cutoff,))
            self.put_meta("last_prune", now)
