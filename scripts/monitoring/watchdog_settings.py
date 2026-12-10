"""Leitura da configuracao canonica do painel com ultimo valor valido em SQLite."""

import json
import re
from zoneinfo import ZoneInfo

import watchdog_io as io


def defaults():
    return {"enabled": True, "morning": "07:00", "evening": "22:00", "timezone": "America/Maceio",
            "weeklyEnabled": True, "weekday": 1, "weeklyTime": "08:00", "recipients": []}


def validate(value):
    expected = defaults()
    if set(value) != set(expected):
        raise ValueError("contrato de agendamento invalido")
    for key in ("morning", "evening", "weeklyTime"):
        if not isinstance(value[key], str) or not re.fullmatch(r"(?:[01][0-9]|2[0-3]):[0-5][0-9]", value[key]):
            raise ValueError("horario invalido")
    if value["morning"] >= value["evening"]:
        raise ValueError("ordem de horarios invalida")
    if type(value["weekday"]) is not int or not 0 <= value["weekday"] <= 6:
        raise ValueError("dia invalido")
    if type(value["enabled"]) is not bool or type(value["weeklyEnabled"]) is not bool:
        raise ValueError("ativacao invalida")
    if not isinstance(value["recipients"], list) or len(value["recipients"]) > 20:
        raise ValueError("destinatarios invalidos")
    if any(not isinstance(email, str) or "@" not in email or "\n" in email or "\r" in email for email in value["recipients"]):
        raise ValueError("destinatarios invalidos")
    ZoneInfo(value["timezone"])
    return value


def read(container):
    # Apenas a chave publica de agendamento; nunca imprimir envs/credenciais do banco.
    sql = "select value from obs.settings where key = 'vpsReports'"
    shell = 'exec psql -X -A -t -v ON_ERROR_STOP=1 -U "$POSTGRES_USER" -d "$POSTGRES_DB" -c "' + sql + '"'
    raw = io.command(["docker", "exec", "--env", "PGOPTIONS=-c statement_timeout=3000",
                      container, "sh", "-c", shell], timeout=6).strip()
    return validate(json.loads(raw) if raw else defaults())


def effective(history, config, now):
    cfg = config.get("reports", {})
    container = cfg.get("settings_container")
    if not container:
        return cfg, None
    cache = history.meta("panel_schedule")
    attempt = history.meta("panel_schedule_attempt")
    error = history.meta("panel_schedule_error")
    if attempt is None or now - attempt >= 60 or now < attempt:
        try:
            cache = read(container)
            error = None
        except Exception:
            error = "Agendamento do painel indisponivel; usando ultima configuracao valida, se houver"
        with history.db:
            if cache is not None:
                history.put_meta("panel_schedule", cache)
            history.put_meta("panel_schedule_attempt", now)
            history.put_meta("panel_schedule_error", error)
    if cache is None:
        return {**cfg, "enabled": False}, error
    validate(cache)
    # O host usa segunda=0, enquanto o contrato do painel/Go usa domingo=0.
    result = {**cfg, "enabled": cache["enabled"], "timezone": cache["timezone"],
              "daily": [cache["morning"], cache["evening"]], "recipients": cache["recipients"],
              "weekly": {"weekday": (cache["weekday"] - 1) % 7, "time": cache["weeklyTime"],
                         "enabled": cache["weeklyEnabled"]}}
    return result, error
