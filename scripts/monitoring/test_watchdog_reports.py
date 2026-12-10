"""Disponibilidade, trafego e agendamento sem acesso a servicos reais."""

from datetime import datetime
import json
from pathlib import Path
import tempfile
import unittest
from unittest.mock import Mock
from zoneinfo import ZoneInfo

from watchdog_history import History
from watchdog_reports import availability, build, coverage, scheduled, tick


def local(value):
    return datetime.fromisoformat(value).replace(tzinfo=ZoneInfo("America/Maceio")).timestamp()


class AvailabilityTests(unittest.TestCase):
    def test_gap_never_counts_as_online(self):
        result = availability([(0, 1, 200), (30, 0, 503), (60, 1, 200), (300, 1, 200)], 0, 330)
        self.assertEqual(result["online"], 150)
        self.assertEqual(result["offline"], 30)
        self.assertEqual(result["unknown"], 150)
        self.assertEqual(len(result["outages"]), 1)

    def test_offline_gap_splits_incidents(self):
        result = availability([(0, 0, 503), (300, 0, 0)], 0, 400)
        self.assertEqual(result["offline"], 180)
        self.assertEqual(result["unknown"], 220)
        self.assertEqual(len(result["outages"]), 2)
        self.assertIsNone(result["last"])

    def test_clip_to_report_period_and_do_not_extrapolate(self):
        result = availability([(0, 1, 200), (30, 0, 503), (60, 1, 200)], 15, 75)
        self.assertEqual((result["online"], result["offline"], result["unknown"]), (30, 30, 0))
        self.assertEqual(result["last_online"], 60)

    def test_no_data_is_unknown(self):
        result = availability([], 0, 3600)
        self.assertEqual(result["unknown"], 3600)
        self.assertEqual(result["online"], 0)

    def test_overlapping_traffic_windows_are_not_double_counted(self):
        self.assertEqual(coverage([(0, 20), (10, 40), (60, 100)], 10, 80), 50)

    def test_schedule_uses_maceio_not_execution_host(self):
        due = scheduled({}, local("2026-12-07T08:01:00"))
        morning = [item for item in due if item[0] == "diario" and item[2] == local("2026-12-07T07:00:00")]
        self.assertEqual(morning[0][1], local("2026-12-06T22:00:00"))
        weekly = next(item for item in due if item[0] == "semanal")
        self.assertEqual(weekly[2] - weekly[1], 7 * 86400)

    def test_custom_schedule(self):
        due = scheduled({"daily": ["07:00", "22:00"]}, local("2026-12-03T22:10:00"))
        self.assertTrue(any(end == local("2026-12-03T22:00:00") for _, _, end in due))


class HistoryTests(unittest.TestCase):
    def setUp(self):
        self.directory = tempfile.TemporaryDirectory()
        self.addCleanup(self.directory.cleanup)
        self.path = Path(self.directory.name)
        self.history = History(self.path / "history.sqlite3")
        self.addCleanup(self.history.db.close)

    def log(self, **extra):
        return json.dumps({"ts": 120, "site_host": "example.com", "status": 200, **extra}) + "\n"

    def test_log_cursor_is_persistent_and_does_not_duplicate(self):
        path = self.path / "access.json"
        path.write_text(self.log())
        self.assertFalse(self.history.ingest(path, 150))
        self.assertTrue(self.history.ingest(path, 180))
        with path.open("a") as out:
            out.write(self.log(ts=190, status=503))
        self.history.ingest(path, 210)
        self.assertEqual(self.history.db.execute("select sum(requests) from traffic").fetchone()[0], 2)
        self.assertEqual(self.history.meta("access_cursor")["offset"], path.stat().st_size)

    def test_rotation_marks_partial_and_preserves_existing_totals(self):
        path = self.path / "access.json"
        path.write_text(self.log())
        self.history.ingest(path, 150)
        path.rename(self.path / "rotated")
        path.write_text(self.log(ts=180))
        self.assertFalse(self.history.ingest(path, 210))
        self.assertEqual(self.history.db.execute("select sum(requests) from traffic").fetchone()[0], 2)

    def test_partial_line_is_not_lost(self):
        path = self.path / "access.json"
        text = self.log()
        path.write_text(text[:10])
        self.history.ingest(path, 150)
        with path.open("a") as out:
            out.write(text[10:])
        self.history.ingest(path, 180)
        self.assertEqual(self.history.db.execute("select sum(requests) from traffic").fetchone()[0], 1)

    def test_missing_access_log_is_not_zero_accesses(self):
        self.assertFalse(self.history.ingest(self.path / "missing", 150))
        text, _, _ = build(self.history, {"targets": ["https://example.com/"]}, "semanal", 0, 300)
        self.assertIn("Acessos indisponiveis", text)
        self.assertIn("SEM MEDICAO RECENTE", text)

    def test_html_escapes_names_and_keeps_unknown_visible(self):
        url = "https://example.com/<script>"
        self.history.sample(url, 120, True, 200)
        text, html, data = build(self.history, {}, "diario", 0, 300)
        self.assertIn("&lt;script&gt;", html)
        self.assertNotIn("<script>", html)
        self.assertEqual(data[0]["unknown_seconds"], 210)
        self.assertIn("sem medicao", text)

    def test_delivery_retry_and_dedup_survive_worker_restart(self):
        config = {"reports": {"enabled": True, "daily": ["08:00"]}}
        now = local("2026-12-03T08:01:00")
        notify = Mock(return_value=False)
        tick(self.history, config, {}, now, notify)
        count = self.history.db.execute("select count(*) from reports").fetchone()[0]
        tick(self.history, config, {}, now + 30, notify)
        # Outro slot pode estar pendente, mas o mesmo relatorio nao e duplicado.
        self.assertEqual(self.history.db.execute("select count(*) from reports").fetchone()[0], count)
        self.history.db.execute("update reports set sent=1 where attempted is null")
        self.history.db.commit()
        notify.reset_mock()
        tick(self.history, config, {}, now + 60, notify)
        notify.assert_not_called()
        notify.return_value = True
        tick(self.history, config, {}, now + 301, notify)
        notify.assert_called_once()
        self.assertIn("html", notify.call_args.kwargs)
        self.assertEqual(self.history.db.execute("select count(*) from reports where sent=0").fetchone()[0], 0)
        self.history.db.close()
        self.history = History(self.path / "history.sqlite3")
        self.addCleanup(self.history.db.close)
        notify.reset_mock()
        tick(self.history, config, {}, now + 330, notify)
        notify.assert_not_called()

    def test_evidence_only_claims_known_causes(self):
        c = {"Name": "/web", "State": {"Status": "exited", "ExitCode": 255,
                                        "Error": "network old not found"}}
        self.history.container(c, 120, False)
        c["State"]["Error"] = ""
        self.history.container(c, 180, False)
        text, _, _ = build(self.history, {}, "diario", 0, 300)
        self.assertIn("Docker confirmou rede ausente", text)
        self.assertIn("causa nao determinada", text)

    def test_unchanged_container_evidence_is_sampled_every_five_minutes(self):
        c = {"Name": "/web", "State": {"Status": "running"}}
        for at in (0, 30, 60, 300):
            self.history.container(c, at, False)
        self.assertEqual(self.history.db.execute("select count(*) from evidence").fetchone()[0], 2)

    def test_disabling_reports_still_prunes_old_raw_samples(self):
        self.history.sample("https://example.com/", 1, True, 200)
        notify = Mock()
        tick(self.history, {"reports": {"enabled": False}}, {}, 100 * 86400, notify)
        self.assertEqual(self.history.db.execute("select count(*) from samples").fetchone()[0], 0)
        notify.assert_not_called()

    def test_weekly_toggle_holds_pending_weekly_delivery(self):
        self.history.db.execute("insert into reports(slot,at,text,html) values ('semanal:100',100,'report','html')")
        self.history.db.commit()
        cfg = {"reports": {"enabled": True, "daily": [], "weekly": {"weekday": 0, "time": "08:00", "enabled": False}}}
        notify = Mock()
        tick(self.history, cfg, {}, local("2026-12-03T08:01:00"), notify)
        notify.assert_not_called()


if __name__ == "__main__":
    unittest.main()
