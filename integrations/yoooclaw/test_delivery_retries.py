"""Offline tests for one application message across gateway, direct and Hermes routes."""
import asyncio
import threading
import unittest
from concurrent.futures import ThreadPoolExecutor
from unittest.mock import AsyncMock, patch
from urllib.error import HTTPError

from test_antigravity_bridge import _FakeMsg, _MockHTTPResp, antigravity_bridge as bridge


class TestDeliveryRetries(unittest.TestCase):
    def setUp(self):
        self.b = bridge.AntigravityBridge()
        for obj, name, value in (
            (bridge, "_bridge", self.b),
            (bridge, "get_admin_token", lambda: ""),
            (bridge, "get_default_model", lambda: "fixture"),
            (bridge, "get_hermes_session_title", lambda _: "Antigravity"),
            (bridge, "notify_gateway_cascade_touch", lambda _: None),
            (self.b, "get_upstream_info", lambda: None),
            (self.b, "set_pinned_cascade", lambda *_: None),
            (self.b, "feedback_error", lambda *_: None),
            (self.b, "resolve_active_cascade", lambda: ("c1", "title")),
        ):
            self.enterContext(patch.object(obj, name, value))
        self.net = self.enterContext(patch.object(bridge.urllib.request, "urlopen"))
        self.gateway = self.enterContext(patch.object(self.b, "is_gateway_available", return_value=True))
        self.lookup = self.enterContext(patch.object(self.b, "_query_gateway_delivery_receipt", return_value="unknown"))

    def send(self, mid="id", cid="c1", text="hello"):
        return self.b.send_message_with_outcome(45001, "dummy", cid, text, mid)

    def create(self, mid="id"):
        return self.b.create_new_cascade_with_outcome(45001, "dummy", "hello", mid)

    def test_gateway_unknown_blocks_offline_dispatch_and_changed_cursor(self):
        self.net.side_effect = HTTPError("https://example.invalid", 503, "mock", {}, None)
        probe = AsyncMock(side_effect=[True, False])
        with patch.object(self.b, "async_is_gateway_available", new=probe):
            msg = _FakeMsg("hello", message_id="id")
            self.assertTrue(asyncio.run(bridge.dispatch_to_antigravity(msg)))
            self.assertTrue(asyncio.run(bridge.dispatch_to_antigravity(msg)))
            self.assertEqual(self.send(cid="other"), bridge.DELIVERY_UNKNOWN)
            self.assertEqual(self.create()[-1], bridge.DELIVERY_UNKNOWN)
            self.assertFalse(asyncio.run(bridge.dispatch_to_antigravity(_FakeMsg("hello", message_id="fresh"))))
        self.assertEqual(self.net.call_count, 1)
        self.lookup.return_value = "delivered"
        self.assertEqual(self.send(), bridge.DELIVERY_DELIVERED)
        self.assertEqual(self.send(), bridge.DELIVERY_DELIVERED)
        self.assertEqual(self.net.call_count, 1)

    def test_gateway_receipt_cannot_clear_direct_timeout(self):
        self.net.side_effect = TimeoutError("after write")
        self.gateway.return_value = False
        self.assertEqual(self.send(), bridge.DELIVERY_UNKNOWN)
        self.gateway.return_value = True
        self.lookup.return_value = "not_forwarded"
        self.assertEqual(self.send(), bridge.DELIVERY_UNKNOWN)
        self.lookup.assert_not_called()
        self.assertEqual(self.net.call_count, 1)

    def test_start_timeout_or_malformed_ack_never_recreates(self):
        for i, response in enumerate((TimeoutError(), _MockHTTPResp(200, b"{}"),
                                      _MockHTTPResp(200, b'{"ok":false,"cascadeId":"c1"}'))):
            for gateway in (True, False):
                mid = f"id-{i}-{gateway}"
                self.net.reset_mock()
                self.net.side_effect = [response]
                self.gateway.return_value = gateway
                self.assertEqual(self.create(mid)[-1], bridge.DELIVERY_UNKNOWN)
                self.gateway.return_value = not gateway
                self.assertEqual(self.create(mid)[-1], bridge.DELIVERY_UNKNOWN)
                self.assertEqual(self.net.call_count, 1)
                self.assertEqual(self.net.call_args.args[0].get_header("X-client-message-id"), mid)

    def test_created_session_survives_initial_prompt_timeout(self):
        for gateway in (True, False):
            mid = f"created-{gateway}"
            self.gateway.return_value = gateway
            self.net.reset_mock()
            self.net.side_effect = [_MockHTTPResp(200, b'{"cascadeId":"cid"}'), _MockHTTPResp(200), TimeoutError()]
            result = self.create(mid)
            self.assertEqual(result, ("cid", "hello", bridge.DELIVERY_UNKNOWN))
            self.assertEqual(self.create(mid), result)
            self.assertEqual([c.args[0].get_header("X-client-message-id")
                              for c in self.net.call_args_list], [mid, None, mid])

    def test_rpc_errors_override_success_fields(self):
        for via in (True, False):
            self.gateway.return_value = via
            for n, raw in enumerate((b"null", b"{}{}", b"<html>", b'{"unexpected":42}',
                                     b'{"ok":false,"code":13,"messageId":"issued"}',
                                     b'{"ok":true,"end":{"error":"rejected"}}')):
                self.net.return_value = _MockHTTPResp(200, raw, {"X-Mgy-Send-Status": "accepted"})
                mid = f"bad-{via}-{n}"
                self.assertEqual(self.send(mid), bridge.DELIVERY_UNKNOWN)
                self.assertEqual(self.send(mid), bridge.DELIVERY_UNKNOWN)
        self.assertEqual(self.net.call_count, 12)

    def test_concurrent_duplicate_does_not_block_or_submit_twice(self):
        started, release = threading.Event(), threading.Event()

        def post(*args, **kwargs):
            started.set()
            release.wait(timeout=3)
            return _MockHTTPResp(200, b'{"ok":true}')

        self.net.side_effect = post
        with ThreadPoolExecutor(max_workers=1) as pool:
            result = pool.submit(self.send)
            try:
                self.assertTrue(started.wait(timeout=2))
                self.assertEqual(self.send(), bridge.DELIVERY_UNKNOWN)
            finally:
                release.set()
            self.assertEqual(result.result(timeout=2), bridge.DELIVERY_DELIVERED)
        self.assertEqual(self.net.call_count, 1)
