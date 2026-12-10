"""Testes sem Docker, rede, SMTP ou acesso a producao."""

import copy
import json
import os
from pathlib import Path
import tempfile
import subprocess
import time
import unittest
from unittest.mock import patch

import watchdog
import watchdog_io


def container(status="running", health="healthy"):
    return {"Name": "/web", "Id": "abc", "State": {"Status": status,
            "ExitCode": 0, "StartedAt": "2026-01-01T00:00:00Z",
            "Health": {"Status": health}, "Error": ""},
            "Config": {"Labels": {"com.docker.compose.project": "app",
                                  "com.docker.compose.service": "web"}},
            "HostConfig": {"RestartPolicy": {"Name": "unless-stopped"}}}


def event(action):
    return {"Actor": {"ID": "abc"}, "Action": action}


class RecoveryTests(unittest.TestCase):
    def setUp(self):
        self.state = {"cursor": int(time.time()) - 30}
        self.persisted = []
        self.w = watchdog.Watchdog({"recover": {"web": {}}}, self.state,
                                  lambda: self.persisted.append(copy.deepcopy(self.state)), True)
        self.w.now = time.time()
        self.docker = patch.object(watchdog.io, "docker").start()
        self.inspect = patch.object(watchdog.io, "inspect").start()
        patch.object(watchdog.io, "events", return_value=[]).start()
        self.addCleanup(patch.stopall)

    def fail_cycles(self, c, events=None):
        self.inspect.return_value = c
        for i in range(3):
            self.w.container(c, events if i == 0 and events else [], True)

    def test_unexpected_exit_recovers_only_target_after_three_samples(self):
        self.w.container(container(), [], True)
        self.fail_cycles(container("exited"), [event("die")])
        self.docker.assert_called_once_with("start", "abc")
        self.assertEqual(len(self.persisted[-1]["containers"]["web"]["attempts"]), 1)

    def test_manual_stop_even_nonzero_exit_is_not_recovered(self):
        c = container("exited")
        c["State"]["ExitCode"] = 137
        self.fail_cycles(c, [event("kill"), event("die"), event("stop")])
        self.docker.assert_not_called()

    def test_unknown_existing_exit_is_alert_only(self):
        self.fail_cycles(container("exited"))
        self.docker.assert_not_called()
        self.assertIn("container:web", self.state["incidents"])

    def test_maintenance_blocks_unhealthy_restart(self):
        self.w.config["maintenance"] = ["web"]
        self.fail_cycles(container(health="unhealthy"))
        self.docker.assert_not_called()

    def test_missing_history_blocks_action(self):
        for _ in range(4):
            self.w.container(container(health="unhealthy"), [], False)
        self.docker.assert_not_called()

    def test_unhealthy_restarts_only_this_container(self):
        self.fail_cycles(container(health="unhealthy"))
        self.docker.assert_called_once_with("restart", "--time", "10", "abc")

    def test_startup_grace(self):
        from datetime import datetime, timezone
        c = container(health="unhealthy")
        c["State"]["StartedAt"] = datetime.now(timezone.utc).isoformat()
        self.fail_cycles(c)
        self.docker.assert_not_called()

    def test_budget_survives_recreation_and_limits_three_per_hour(self):
        c = container(health="unhealthy")
        self.fail_cycles(c)
        record = self.state["containers"]["web"]
        record["id"] = "old-id"
        record["attempts"] = [self.w.now - 1000, self.w.now - 800, self.w.now - 600]
        self.docker.reset_mock()
        self.fail_cycles(c)
        self.docker.assert_not_called()

    def test_concurrent_manual_stop_blocks_action(self):
        watchdog.io.events.return_value = [event("stop")]
        self.fail_cycles(container(health="unhealthy"))
        self.docker.assert_not_called()

    def test_observe_mode_never_mutates(self):
        self.w.apply = False
        self.fail_cycles(container(health="unhealthy"))
        self.docker.assert_not_called()

    def test_network_recipe_has_no_dependencies_build_pull_or_volumes_removal(self):
        c = container("exited")
        c["State"]["Error"] = "network old not found"
        recipe = {"compose": {"project": "app", "service": "web",
                              "directory": "/srv/app", "file": "/srv/app/compose.yml"}}
        with patch.object(watchdog.io, "command") as command:
            self.w.recreate(c, recipe)
            args = command.call_args.args[0]
            self.assertIn("--no-deps", args)
            self.assertIn("--no-build", args)
            self.assertEqual(args[-1], "web")
            self.assertEqual(args[args.index("--pull") + 1], "never")
            self.assertNotIn("down", args)

    def test_recipe_cannot_recreate_wrong_project(self):
        c = container("exited")
        c["State"]["Error"] = "network old not found"
        with patch.object(watchdog.io, "command") as command:
            with self.assertRaises(RuntimeError):
                self.w.recreate(c, {"compose": {"project": "other", "service": "web"}})
            command.assert_not_called()

    def test_starting_is_not_confirmed_recovery(self):
        self.w.incident("container:web", "Container indisponivel: web")
        self.w.container(container(health="starting"), [], True)
        self.assertIn("container:web", self.state["incidents"])
        self.w.container(container(), [], True)
        self.assertNotIn("container:web", self.state["incidents"])

    def test_attempt_cooldown(self):
        self.fail_cycles(container(health="unhealthy"))
        self.fail_cycles(container(health="unhealthy"))
        self.assertEqual(self.docker.call_count, 1)

    def test_history_gap_invalidates_previous_crash_evidence(self):
        c = container("exited")
        self.w.container(c, [event("die")], True)
        self.w.container(c, [], False)
        self.fail_cycles(c)
        self.docker.assert_not_called()

    def test_restart_loop_exhaustion_keeps_unexpected_crash_evidence(self):
        self.w.container(container("restarting"), [event("die")], True)
        self.fail_cycles(container("exited"))
        self.docker.assert_called_once_with("start", "abc")

    def test_failed_start_uses_network_recipe_only(self):
        self.w.config["recover"]["web"] = {"compose": {
            "project": "app", "service": "web", "directory": "/srv/app", "file": "/srv/app/compose.yml"}}
        c = container("exited")
        c["State"]["Error"] = "network old not found"
        self.docker.side_effect = RuntimeError()
        with patch.object(watchdog.io, "command") as command:
            self.fail_cycles(c, [event("die")])
            command.assert_called_once()


class MonitoringTests(unittest.TestCase):
    def test_docker_failure_does_not_skip_https(self):
        w = watchdog.Watchdog({"sites": [{"url": "https://example.com/"}]}, {}, lambda: None)
        with patch.object(watchdog.io, "events", side_effect=RuntimeError()), \
                patch.object(watchdog.io, "http_status", return_value=200) as http, \
                patch.object(watchdog.io, "notify", return_value=False):
            w.cycle()
            http.assert_called_once()
            self.assertIn("docker", w.state["incidents"])

    def test_cycle_uses_full_ids_to_detect_manual_events(self):
        ident = "abc" * 21 + "d"
        c = container("exited")
        c["Id"] = ident
        stop = {"Actor": {"ID": ident}, "Action": "stop"}
        w = watchdog.Watchdog({}, {"cursor": int(time.time()) - 30}, lambda: None)
        with patch.object(watchdog.io, "events", return_value=[stop]), \
                patch.object(watchdog.io, "docker", return_value=ident) as docker, \
                patch.object(watchdog.io, "inspect", return_value=c), \
                patch.object(watchdog.io, "notify", return_value=False):
            w.cycle()
            docker.assert_called_once_with("ps", "-aq", "--no-trunc")
            self.assertTrue(w.state["containers"]["web"]["manual"])

    def test_failed_notification_is_retried_and_recovery_is_queued(self):
        state = {"cursor": int(time.time()) - 30}
        w = watchdog.Watchdog({"sites": [{"url": "https://example.com/"}]}, state, lambda: None)
        with patch.object(watchdog.io, "events", return_value=[]), \
                patch.object(watchdog.io, "docker", return_value=""), \
                patch.object(watchdog.io, "http_status", side_effect=[503, 200]), \
                patch.object(watchdog.io, "notify", side_effect=[False, True]) as notify:
            w.cycle()
            self.assertTrue(state["outbox"])
            w.cycle()
            self.assertIn("RECUPERADO", notify.call_args.args[0])
            self.assertEqual(state["outbox"], [])

    def test_caddy_discovery_includes_all_hosts_and_uses_cache_on_failure(self):
        config = {"caddy": {"container": "proxy", "config": "/etc/caddy/Caddyfile"}}
        w = watchdog.Watchdog(config, {}, lambda: None)
        with patch.object(watchdog.io, "public_hosts", side_effect=[["a.example.com", "b.example.com"], RuntimeError()]), \
                patch.object(watchdog.io, "http_status", return_value=200) as http:
            w.sites()
            w.sites()
            self.assertEqual(http.call_count, 4)
            self.assertIn("discovery", w.state["incidents"])

    def test_tls_dns_timeout_are_incidents(self):
        w = watchdog.Watchdog({"sites": [{"url": "https://example.com/"}]}, {}, lambda: None)
        with patch.object(watchdog.io, "http_status", side_effect=RuntimeError()):
            w.sites()
        self.assertIn("site:https://example.com/", w.state["incidents"])

    def test_caddy_adapter_collects_nested_hosts(self):
        raw = {"apps": {"http": {"servers": {"s": {"routes": [
            {"match": [{"host": ["a.example.com", "b.example.com"]}]}]}}}}}
        with patch.object(watchdog_io, "docker", return_value=json.dumps(raw)):
            self.assertEqual(watchdog_io.public_hosts("proxy", "/caddy"),
                             ["a.example.com", "b.example.com"])

    def test_corrupt_state_does_not_reset_attempts(self):
        with tempfile.TemporaryDirectory() as directory:
            path = Path(directory) / "state.json"
            path.write_text("broken")
            with self.assertRaises(ValueError):
                watchdog.load(path, {})

    def test_legacy_alert_does_not_cooldown_failed_delivery(self):
        script = (Path(__file__).parent / "check-vps.sh").read_text().split("# 1) Disco")[0]
        with tempfile.TemporaryDirectory() as directory:
            env = {**os.environ, "STATE_DIR": directory, "OMNI_MONITORING_ENV": "/nonexistent",
                   "ALERT_NTFY_URL": "https://example.com", "ALERT_TELEGRAM_BOT_TOKEN": "",
                   "ALERT_COOLDOWN_SECONDS": "3600"}
            for exit_code in (22, 0):
                body = script + f'\ncurl() {{ return {exit_code}; }}\nsend_alert test message\n'
                subprocess.run(["bash"], input=body, text=True, env=env, check=True, capture_output=True)
                self.assertEqual((Path(directory) / "test.last").exists(), exit_code == 0)


if __name__ == "__main__":
    unittest.main()
