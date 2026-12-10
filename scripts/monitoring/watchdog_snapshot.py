"""Publica uma projecao minima do host para o painel; SQLite continua autoritativo."""

import base64
import json

import watchdog_io as io


def publish(history, config, state, now):
    container = config.get("reports", {}).get("settings_container")
    if not container:
        return
    previous = history.meta("snapshot_attempt")
    if previous is not None and 0 <= now - previous < 60:
        return
    with history.db:
        history.put_meta("snapshot_attempt", now)
    last_report = history.db.execute("select max(attempted) from reports where sent=1").fetchone()[0]
    report_pending = history.db.execute("select count(*) from reports where sent=0").fetchone()[0]
    observations = state.get("site_observations", {})
    payload = {"checkedAt": now, "sites": [observations[url] for url in state.get("site_targets", []) if url in observations],
               "containers": [{"name": name, "state": row.get("status"), "health": row.get("health"),
                               "checkedAt": row.get("checkedAt"), "manual": row.get("manual", False),
                               "maintenance": name in config.get("maintenance", []),
                               "expected": row.get("expected", False)}
                              for name, row in state.get("containers", {}).items()],
               "pendingNotifications": len(state.get("outbox", [])), "pendingReports": report_pending,
               "lastDeliveryAt": max(state.get("last_delivery", 0), last_report or 0)}
    for name in config.get("recover", {}):
        if name not in state.get("observed_containers", []) and name not in config.get("maintenance", []):
            payload["containers"] = [row for row in payload["containers"] if row["name"] != name]
            payload["containers"].append({"name": name, "state": "missing", "health": "",
                                          "checkedAt": state.get("last_docker_scan", 0), "expected": True, "manual": False, "maintenance": False})
    encoded = base64.b64encode(json.dumps(payload).encode()).decode()
    sql = """begin;
set local statement_timeout = '3s';
insert into obs.settings(key,value,updated_by,updated_at)
values ('vpsRuntime',convert_from(decode(:'snapshot','base64'),'UTF8')::jsonb,'watchdog',now())
on conflict(key) do update set value=excluded.value,updated_by=excluded.updated_by,updated_at=excluded.updated_at;
commit;
"""
    shell = 'exec psql -X -q -v ON_ERROR_STOP=1 -U "$POSTGRES_USER" -d "$POSTGRES_DB" --set="snapshot=$1" -f -'
    io.command(["docker", "exec", "-i", container, "sh", "-c", shell, "watchdog", encoded],
               timeout=6, input_text=sql)
    return True
