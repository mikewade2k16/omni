"""Projecao minima para o painel, sem fabricar frescor das medicoes."""

import base64
import json
import unittest
from unittest.mock import patch

from watchdog_history import History
from watchdog_snapshot import publish


class SnapshotTests(unittest.TestCase):
    def test_projection_preserves_staleness_and_binds_json(self):
        history = History(":memory:")
        self.addCleanup(history.db.close)
        state = {"site_targets": ["https://example.com/"], "site_observations": {
            "https://example.com/": {"url": "https://example.com/", "online": True, "checkedAt": 10}},
            "containers": {}, "observed_containers": [], "last_docker_scan": 20}
        config = {"reports": {"settings_container": "postgres"}, "recover": {"web": {}}}
        with patch("watchdog_snapshot.io.command") as command:
            publish(history, config, state, 500)
            args = command.call_args.args[0]
            data = json.loads(base64.b64decode(args[-1]))
            self.assertEqual(data["sites"][0]["checkedAt"], 10)
            self.assertEqual(data["containers"][0]["checkedAt"], 20)
            self.assertEqual(data["containers"][0]["state"], "missing")
            self.assertIn(":'snapshot'", command.call_args.kwargs["input_text"])
            publish(history, config, state, 530)
            command.assert_called_once()
