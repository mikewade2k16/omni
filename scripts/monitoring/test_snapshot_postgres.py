"""Integracao opt-in: projecao do host em PostgreSQL descartavel, sem portas."""

import json
import os
import subprocess
import time
import unittest
import uuid

from watchdog_history import History
from watchdog_snapshot import publish


@unittest.skipUnless(os.environ.get("WATCHDOG_POSTGRES_INTEGRATION") == "1", "integracao PostgreSQL opt-in")
class SnapshotPostgresTests(unittest.TestCase):
    def test_psql_projection_escapes_payload_and_preserves_observation_time(self):
        name = "omni-watchdog-pg-test-" + uuid.uuid4().hex[:10]
        def run(args):
            return subprocess.check_output(args, text=True, stderr=subprocess.STDOUT, timeout=30)
        history = History(":memory:")
        self.addCleanup(history.db.close)
        try:
            run(["docker", "run", "--rm", "-d", "--name", name,
                 "--tmpfs", "/var/lib/postgresql/data", "-e", "POSTGRES_HOST_AUTH_METHOD=trust",
                 "-e", "POSTGRES_USER=postgres", "-e", "POSTGRES_DB=postgres", "postgres:16-alpine"])
            for attempt in range(40):
                try:
                    run(["docker", "exec", name, "pg_isready", "-h", "127.0.0.1", "-U", "postgres"])
                    break
                except subprocess.CalledProcessError:
                    if attempt == 39:
                        raise
                    time.sleep(0.2)
            run(["docker", "exec", name, "psql", "-U", "postgres", "-c",
                 "create schema obs; create table obs.settings(key text primary key,value jsonb,updated_by text,updated_at timestamptz)"])
            url = "https://example.com/path'with'quotes"
            state = {"site_targets": [url], "site_observations": {url: {"url": url, "checkedAt": 10, "online": True}}}
            publish(history, {"reports": {"settings_container": name}}, state, 100)
            raw = run(["docker", "exec", name, "psql", "-U", "postgres", "-Atc", "select value from obs.settings where key='vpsRuntime'"])
            value = json.loads(raw)
            self.assertEqual(value["sites"][0]["url"], url)
            self.assertEqual(value["sites"][0]["checkedAt"], 10)
        finally:
            subprocess.run(["docker", "rm", "-f", "-v", name], capture_output=True, timeout=20)


if __name__ == "__main__":
    unittest.main()
