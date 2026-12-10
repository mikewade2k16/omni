"""Integracao opt-in com Caddy descartavel local, sem portas publicadas."""

import json
import os
from pathlib import Path
import subprocess
import tempfile
import time
import unittest
import uuid


@unittest.skipUnless(os.environ.get("WATCHDOG_CADDY_INTEGRATION") == "1", "integracao Docker opt-in")
class CaddyMetricsTests(unittest.TestCase):
    def test_access_counts_redact_sensitive_fields_and_skip_probes(self):
        root = Path(__file__).resolve().parents[2]
        source = (root / "deploy/caddy/Caddyfile").read_text()
        snippet = "(access_metrics)" + source.split("(access_metrics)", 1)[1].split("(secure_headers)", 1)[0]
        name = "omni-watchdog-test-" + uuid.uuid4().hex[:10]
        run = lambda args: subprocess.check_output(args, text=True, stderr=subprocess.STDOUT, timeout=30)
        with tempfile.TemporaryDirectory() as directory:
            config = Path(directory) / "Caddyfile"
            config.write_text(snippet + '\n:8080 {\n import access_metrics\n respond "ok"\n}\n')
            try:
                run(["docker", "run", "--detach", "--name", name, "--tmpfs", "/data", "--tmpfs", "/config",
                     "--volume", f"{config}:/etc/caddy/Caddyfile:ro", "caddy:2.11.2-alpine"])
                for attempt in range(20):
                    try:
                        run(["docker", "exec", name, "wget", "-q", "-O", "/dev/null",
                             "--header", "Authorization: Bearer TEST_SECRET", "--header", "Cookie: session=TEST_SECRET",
                             "http://127.0.0.1:8080/private?token=TEST_SECRET"])
                        break
                    except subprocess.CalledProcessError:
                        if attempt == 19:
                            raise
                        time.sleep(0.1)
                run(["docker", "exec", name, "wget", "-q", "-O", "/dev/null",
                     "--header", "User-Agent: Omni-VPS-Watchdog/1.0", "http://127.0.0.1:8080/"])
                raw = run(["docker", "exec", name, "cat", "/data/metrics/access.json"])
                rows = [json.loads(line) for line in raw.splitlines()]
                self.assertEqual(len(rows), 1)
                self.assertEqual(rows[0]["status"], 200)
                self.assertIn("site_host", rows[0])
                self.assertNotIn("request", rows[0])
                self.assertNotIn("TEST_SECRET", raw)
                self.assertNotIn("/private", raw)
                self.assertNotIn("resp_headers", rows[0])
            finally:
                subprocess.run(["docker", "rm", "--force", "--volumes", name], capture_output=True, timeout=20)


if __name__ == "__main__":
    unittest.main()
