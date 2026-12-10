"""Contrato compartilhado Go/TS/host e cache da configuracao salva no painel."""

import json
from pathlib import Path
import unittest
from unittest.mock import patch

from watchdog_history import History
from watchdog_settings import defaults, effective, validate


class PanelSettingsTests(unittest.TestCase):
    def setUp(self):
        self.history = History(":memory:")
        self.addCleanup(self.history.db.close)
        self.cfg = {"reports": {"settings_container": "postgres"}}

    def test_shared_contract_and_aracaju_defaults(self):
        fixture = Path(__file__).resolve().parents[2] / "back/internal/modules/observability/testdata/settings_contract.json"
        value = json.loads(fixture.read_text())["vpsReports"]
        self.assertEqual(validate(value), defaults())

    def test_panel_wins_over_host_and_converts_weekday(self):
        value = {**defaults(), "morning": "06:30", "evening": "23:00", "weekday": 0}
        self.cfg["reports"]["daily"] = ["08:00", "20:00"]
        with patch("watchdog_settings.read", return_value=value):
            report, error = effective(self.history, self.cfg, 100)
        self.assertIsNone(error)
        self.assertEqual(report["daily"], ["06:30", "23:00"])
        self.assertEqual(report["weekly"]["weekday"], 6)

    def test_api_database_unavailable_uses_last_valid_schedule(self):
        value = {**defaults(), "enabled": False}
        with patch("watchdog_settings.read", side_effect=[value, RuntimeError()]):
            effective(self.history, self.cfg, 100)
            report, error = effective(self.history, self.cfg, 161)
        self.assertFalse(report["enabled"])
        self.assertIsNotNone(error)

    def test_no_cache_no_reports_until_first_authoritative_read(self):
        with patch("watchdog_settings.read", side_effect=RuntimeError()):
            report, error = effective(self.history, self.cfg, 100)
        self.assertFalse(report["enabled"])
        self.assertIsNotNone(error)

    def test_cache_is_read_at_most_once_per_minute(self):
        with patch("watchdog_settings.read", return_value=defaults()) as read:
            effective(self.history, self.cfg, 100)
            effective(self.history, self.cfg, 130)
        read.assert_called_once()

    def test_invalid_saved_schedule_is_rejected(self):
        for fields in ({"morning": "25:00"}, {"evening": "05:00"}, {"weekday": 7},
                       {"timezone": "not/a/zone"}, {"recipients": ["secret\n@x.com"]}):
            with self.subTest(fields=fields), self.assertRaises((ValueError, KeyError)):
                validate({**defaults(), **fields})


if __name__ == "__main__":
    unittest.main()
