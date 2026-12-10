"""Relatorios com disponibilidade amostrada e lacunas explicitamente desconhecidas."""

from datetime import datetime, timedelta
from html import escape
import json
from zoneinfo import ZoneInfo


def span(seconds):
    minutes = max(0, round(seconds / 60))
    return f"{minutes // 60}h {minutes % 60:02d}min"


def coverage(windows, start, end):
    """Uniao de janelas, evitando somar sobreposicoes e ultrapassar o periodo."""
    total, cursor = 0, start
    for left, right in sorted(windows):
        left, right = max(left, cursor, start), min(right, end)
        if right > left:
            total += right - left
            cursor = right
    return total


def availability(rows, start, end, max_gap=90):
    online = offline = 0
    outages = []
    last_online = None
    last = None
    for index, (at, up, code) in enumerate(rows):
        next_at = rows[index + 1][0] if index + 1 < len(rows) else end
        left, right = max(at, start), min(next_at, at + max_gap, end)
        if at <= end and end - at <= max_gap:
            last = (bool(up), at)
        if up and start <= at < end:
            last_online = at
        if right <= left:
            continue
        if up:
            online += right - left
        else:
            offline += right - left
            if outages and outages[-1][1] == left:
                outages[-1][1] = right
                outages[-1][2].add(code)
            else:
                outages.append([left, right, {code}])
    return {"online": online, "offline": offline,
            "unknown": max(0, end - start - online - offline),
            "outages": outages, "last_online": last_online, "last": last}


def scheduled(cfg, now):
    zone = ZoneInfo(cfg.get("timezone", "America/Maceio"))
    local = datetime.fromtimestamp(now, zone)
    hours = sorted(cfg.get("daily", ["07:00", "22:00"]))
    result = []
    for day in (local.date() - timedelta(days=1), local.date()):
        for index, clock in enumerate(hours):
            hour, minute = map(int, clock.split(":"))
            due = datetime(day.year, day.month, day.day, hour, minute, tzinfo=zone)
            before = hours[index - 1]
            ph, pm = map(int, before.split(":"))
            previous_day = day if index else day - timedelta(days=1)
            start = datetime(previous_day.year, previous_day.month, previous_day.day, ph, pm, tzinfo=zone)
            if 0 <= now - due.timestamp() < 86400:
                result.append(("diario", start.timestamp(), due.timestamp()))
    weekly = cfg.get("weekly", {"weekday": 0, "time": "08:00"})
    day = local.date() - timedelta(days=(local.weekday() - weekly["weekday"]) % 7)
    hour, minute = map(int, weekly["time"].split(":"))
    due = datetime(day.year, day.month, day.day, hour, minute, tzinfo=zone)
    if weekly.get("enabled", True) and 0 <= now - due.timestamp() < 86400:
        result.append(("semanal", (due - timedelta(days=7)).timestamp(), due.timestamp()))
    return sorted(result, key=lambda item: item[2])


def build(history, cfg, kind, start, end):
    zone = ZoneInfo(cfg.get("timezone", "America/Maceio"))
    stamp = lambda at: datetime.fromtimestamp(at, zone).strftime("%d/%m %H:%M")
    db = history.db
    urls = [row[0] for row in db.execute("select distinct target from samples where at>=? and at<=?",
                                        (start - 90, end))]
    # Inclui alvos conhecidos sem medicao recente: nao desaparecer do relatorio.
    urls = sorted(set(urls) | set(cfg.get("targets", [])))
    title = f"VPS — relatorio {kind}: {stamp(start)} a {stamp(end)} ({zone.key})"
    lines = [title, "Disponibilidade estimada por sondas; lacunas nao contam como online."]
    table, detail, structured = [], [], []
    for url in urls:
        rows = db.execute("select at,online,code from samples where target=? and at>=? and at<=? order by at",
                          (url, start - 90, end)).fetchall()
        metrics = availability(rows, start, end)
        measured = metrics["online"] + metrics["offline"]
        percentage = f"{100 * metrics['online'] / measured:.2f}%" if measured else "sem medicao"
        measured_pct = 100 * measured / (end - start)
        status = "SEM MEDICAO RECENTE"
        if metrics["last"]:
            status = "ONLINE" if metrics["last"][0] else "OFFLINE"
        last = stamp(metrics["last_online"]) if metrics["last_online"] else "sem confirmacao no periodo"
        summary = (f"{url}: {status}; disponibilidade {percentage} das medicoes; cobertura {measured_pct:.1f}%; "
                   f"online {span(metrics['online'])}; offline {span(metrics['offline'])}; "
                   f"sem medicao {span(metrics['unknown'])}; ultima confirmacao online: {last}")
        lines.append(summary)
        table.append([url, status, percentage, f"{measured_pct:.1f}%", span(metrics["online"]),
                      span(metrics["offline"]), span(metrics["unknown"]), last])
        for left, right, codes in metrics["outages"][:20]:
            detail.append(f"{url}: falha observada {stamp(left)}–{stamp(right)}, {span(right-left)}, HTTP {sorted(codes)}; causa raiz nao determinada pela sonda")
        if len(metrics["outages"]) > 20:
            detail.append(f"{url}: mais {len(metrics['outages'])-20} intervalos no historico SQLite")
        structured.append({"url": url, "online_seconds": metrics["online"],
                           "offline_seconds": metrics["offline"], "unknown_seconds": metrics["unknown"],
                           "outage_count": len(metrics["outages"]), "status": status})
    lines.append("Incidentes e evidencias (correlacao temporal nao comprova causa do site):")
    evidence = db.execute("""select target,state,reason,count(*),min(at),max(at) from evidence
        where at>=? and at<? and (state not like 'running%' or state like '%unhealthy%')
        group by target,state,reason order by target limit 30""", (start, end)).fetchall()
    detail.extend(f"{target}: {state}; {reason} ({count} observacoes, {stamp(first)}–{stamp(last)})"
                  for target, state, reason, count, first, last in evidence)
    events = db.execute("select message,count(*) from events where at>=? and at<? group by message limit 30",
                        (start, end)).fetchall()
    detail.extend(f"{message} ({count} registros)" for message, count in events)
    lines.extend(detail or ["Nenhum incidente registrado; consultar cobertura antes de concluir ausencia de falhas."])
    lines.append("Acessos: requisicoes HTTP (incluem assets/bots; nao visitantes unicos). Sondas do supervisor excluidas no proxy.")
    windows = db.execute("select start,end from traffic_windows where complete=1 and end>? and start<?",
                         (start, end)).fetchall()
    complete = coverage(windows, start, end)
    lines.append(f"Cobertura da leitura do log de acessos: {100*complete/(end-start):.1f}%. Dados parciais se <100%.")
    traffic = db.execute("""select host,sum(requests),sum(case when status>=500 then requests else 0 end)
        from traffic where bucket>=? and bucket<? group by host order by sum(requests) desc""", (start, end)).fetchall()
    lines.extend(f"{host}: {count} requisicoes, {errors} respostas 5xx" for host, count, errors in traffic)
    if not traffic:
        lines.append("Sem acessos coletados" if complete else "Acessos indisponiveis: coleta nao configurada ou sem cobertura")
    headers = ["Site", "No fechamento", "Disponibilidade*", "Cobertura", "Online", "Offline", "Sem medicao", "Ultima confirmacao online"]
    tr = lambda values: "<tr>" + "".join("<td>" + escape(str(v)) + "</td>" for v in values) + "</tr>"
    healthy = sum(row["status"] == "ONLINE" for row in structured)
    down = sum(row["status"] == "OFFLINE" for row in structured)
    unknown = len(structured) - healthy - down
    html = ("<!doctype html><html lang='pt-BR'><meta charset='utf-8'><body style='font:14px Arial;color:#172033;background:#f5f7fb;padding:24px'>"
            "<h1>" + escape(title) + "</h1><p style='background:#fff;padding:16px;border-left:4px solid #4560cc'>"
            f"<strong>{healthy} online · {down} offline · {unknown} sem medicao recente</strong></p>"
            "<p>*Percentual sobre tempo medido, com limite de 90 s por sonda. Tempos estimados, nao auditoria continua.</p>"
            "<table border='1' cellpadding='8' cellspacing='0'>" + tr(headers) + "".join(map(tr, table)) + "</table>"
            "<h2>Incidentes, evidencias e trafego</h2><pre style='white-space:pre-wrap'>" +
            escape("\n".join(lines[len(table)+2:])) + "</pre></body></html>")
    return "\n".join(lines), html, structured


def tick(history, config, state, now, notify):
    history.prune(now)
    cfg = config.get("reports", {})
    if not cfg.get("enabled", False):
        return
    cfg = {**cfg, "targets": sorted(set(state.get("site_targets", [])) |
                                    {site["url"] for site in config.get("sites", [])})}
    for kind, start, end in scheduled(cfg, now):
        slot = f"{kind}:{int(end)}"
        if history.db.execute("select 1 from reports where slot=?", (slot,)).fetchone():
            continue
        text, html, data = build(history, cfg, kind, start, end)
        with history.db:
            history.db.execute("insert into reports(slot,at,text,html,data) values (?,?,?,?,?)",
                               (slot, end, text, html, json.dumps(data)))
    pending = history.db.execute("""select slot,text,html from reports where sent=0
        and (attempted is null or attempted<=?) and (? or slot not like 'semanal:%') order by at limit 1""",
                                 (now - 300, int(cfg.get("weekly", {}).get("enabled", True)))).fetchone()
    if pending:
        slot, text, html = pending
        with history.db:
            history.db.execute("update reports set attempted=? where slot=?", (now, slot))
        if notify(text, subject="[Omni VPS] " + text.splitlines()[0], html=html, recipients=cfg.get("recipients")):
            with history.db:
                history.db.execute("update reports set sent=1 where slot=?", (slot,))
