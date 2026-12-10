"""Envio de relatorios grandes sem rede nem credenciais reais."""

import os
import unittest
from unittest.mock import MagicMock, patch

import watchdog_io


class DeliveryTests(unittest.TestCase):
    def test_long_utf8_report_is_delivered_without_truncation(self):
        response = MagicMock()
        response.__enter__.return_value.status = 200
        message = "Relatório: situação, requisições e horários.\n" * 500
        with patch.dict(os.environ, {"ALERT_NTFY_URL": "https://example.com/topic"}, clear=True), \
                patch("watchdog_io.urllib.request.urlopen", return_value=response) as send:
            self.assertTrue(watchdog_io.notify(message))
        chunks = [call.args[0].data for call in send.call_args_list]
        self.assertTrue(all(len(chunk) <= 3000 for chunk in chunks))
        self.assertEqual("".join(chunk.decode() for chunk in chunks), message)

    def test_partial_delivery_keeps_report_pending(self):
        response = MagicMock()
        response.__enter__.return_value.status = 200
        with patch.dict(os.environ, {"ALERT_NTFY_URL": "https://example.com/topic"}, clear=True), \
                patch("watchdog_io.urllib.request.urlopen", side_effect=[response, OSError()]):
            self.assertFalse(watchdog_io.notify("a" * 6000))


if __name__ == "__main__":
    unittest.main()
