"""Third-review Batch 3B regression tests for Y01 YoooClaw bridge exact send-status verification & gateway+bridge end-to-end safety."""

from __future__ import annotations

import asyncio
import contextlib
import email.message
import io
import json
import sqlite3
import sys
import tempfile
import types
import unittest
import urllib.error
import urllib.parse
from dataclasses import dataclass
from pathlib import Path
from typing import Any, Optional
from unittest import mock


def _ensure_stub_yoooclaw_deps() -> None:
    if "yoooclaw_hermes" not in sys.modules:
        pkg = types.ModuleType("yoooclaw_hermes")
        cli_pkg = types.ModuleType("yoooclaw_hermes.cli")
        runner_mod = types.ModuleType("yoooclaw_hermes.cli.runner")

        class DummyCliRunner:
            def run_json(self, *args: Any, **kwargs: Any) -> Any:
                return None

        runner_mod.CliRunner = DummyCliRunner  # type: ignore[attr-defined]
        sys.modules["yoooclaw_hermes"] = pkg
        sys.modules["yoooclaw_hermes.cli"] = cli_pkg
        sys.modules["yoooclaw_hermes.cli.runner"] = runner_mod


_ensure_stub_yoooclaw_deps()

INTEGRATION_DIR = Path(__file__).resolve().parent
if str(INTEGRATION_DIR) not in sys.path:
    sys.path.insert(0, str(INTEGRATION_DIR))

import antigravity_bridge  # noqa: E402


class _MockHTTPResp:
    def __init__(self, status: int, body: bytes = b"{}", headers: Optional[dict[str, str]] = None) -> None:
        self.status = status
        self._body = body
        self.headers = headers or {}

    def read(self) -> bytes:
        return self._body

    def __enter__(self) -> "_MockHTTPResp":
        return self

    def __exit__(self, exc_type: Any, exc: Any, tb: Any) -> None:
        return None


@dataclass
class _FakeMsg:
    text: str
    chat_id: str = "chat-r3"
    target_session_id: Optional[str] = "sess-ag-r3"
    message_id: Optional[str] = "msg-r3-1"


class _FakeAdapter:
    def __init__(self) -> None:
        self.sent: list[tuple[str, str]] = []
        self.events: list[tuple[str, str, str, dict[str, Any]]] = []

    async def send(self, chat_id: str, content: str) -> None:
        self.sent.append((chat_id, content))

    async def _send_event(self, chat_id: str, name: str, status: str, payload: dict[str, Any]) -> None:
        self.events.append((chat_id, name, status, payload))


class TestReview23R3AntigravityBridgeDeliveryCredentials(unittest.TestCase):
    def setUp(self) -> None:
        self._tmpdir = tempfile.TemporaryDirectory()
        self.tmp = Path(self._tmpdir.name)
        self.brain_dir = self.tmp / "brain"
        self.cascade_id = "audit3-cas"
        (self.brain_dir / self.cascade_id).mkdir(parents=True, exist_ok=True)
        self.state_file = self.tmp / "routing_state.json"
        self.admin_token_file = self.tmp / "admin_token"
        self.admin_token_file.write_text("r3-tok", encoding="utf-8")

        self.hermes_db = self.tmp / "state.db"
        with contextlib.closing(sqlite3.connect(self.hermes_db)) as conn:
            conn.execute("CREATE TABLE sessions (id TEXT PRIMARY KEY, parent_session_id TEXT, title TEXT, started_at INTEGER)")
            conn.execute(
                "INSERT INTO sessions (id, parent_session_id, title, started_at) VALUES (?, ?, ?, ?)",
                ("sess-ag-r3", None, "Antigravity 反重力通道", 1700000000),
            )
            conn.commit()

        if hasattr(antigravity_bridge._bridge, "pending_unknown_deliveries"):
            antigravity_bridge._bridge.pending_unknown_deliveries.clear()

    def tearDown(self) -> None:
        self._tmpdir.cleanup()

    def test_r3_b3_superseded_200_never_fakes_delivered_and_never_falls_back_direct(self) -> None:
        """HTTP 200 with X-Mgy-Send-Status: superseded must return 'superseded' (not 'delivered') and 0 direct sends."""
        bridge = antigravity_bridge.AntigravityBridge()
        touch_calls = 0

        def fake_urlopen(req: Any, *args: Any, **kwargs: Any) -> _MockHTTPResp:
            url = req.full_url if hasattr(req, "full_url") else str(req)
            if url.endswith("/SendUserCascadeMessage"):
                return _MockHTTPResp(200, b"{}", {"X-Mgy-Send-Status": "superseded"})
            raise AssertionError(f"Unexpected URL on superseded response: {url}")

        def fake_touch(cid: str) -> None:
            nonlocal touch_calls
            touch_calls += 1

        with mock.patch.object(bridge, "is_gateway_available", return_value=True), mock.patch.object(
            antigravity_bridge, "get_admin_token", return_value="r3-tok"
        ), mock.patch.object(
            antigravity_bridge, "get_default_model", return_value="MODEL_PLACEHOLDER_M318"
        ), mock.patch.object(
            antigravity_bridge, "notify_gateway_cascade_touch", side_effect=fake_touch
        ), mock.patch.object(
            antigravity_bridge.urllib.request, "urlopen", side_effect=fake_urlopen
        ), mock.patch.object(
            bridge, "_send_message_direct", return_value=antigravity_bridge.DELIVERY_DELIVERED
        ) as direct_mock:
            outcome = bridge.send_message_with_outcome(
                cascade_id=self.cascade_id,
                text="superseded voice turn",
                client_msg_id="r3-sup-1",
            )
            bool_ok = bridge.send_message(
                cascade_id=self.cascade_id,
                text="superseded voice turn",
                client_msg_id="r3-sup-1",
            )

        self.assertEqual(outcome, "superseded")
        self.assertFalse(bool_ok, "send_message() boolean wrapper must only return True on DELIVERY_DELIVERED")
        self.assertEqual(direct_mock.call_count, 0, "superseded message must NEVER trigger direct fallback")
        self.assertEqual(touch_calls, 0, "superseded no-op response must not fake a delivered touch")
        self.assertEqual(len(bridge.pending_unknown_deliveries), 0)

        # Also verify dispatch_to_antigravity intercepts superseded without falling back to Hermes.
        def dispatch_urlopen(req: Any, *args: Any, **kwargs: Any) -> _MockHTTPResp:
            url = req.full_url if hasattr(req, "full_url") else str(req)
            if "/gateway/status" in url:
                return _MockHTTPResp(
                    200,
                    json.dumps({
                        "status": "connected",
                        "unified_cursor": {"cascade_id": self.cascade_id, "title": "反重力会话"},
                    }).encode("utf-8"),
                )
            if url.endswith("/SendUserCascadeMessage"):
                return _MockHTTPResp(200, b"{}", {"X-Mgy-Send-Status": "superseded"})
            raise AssertionError(f"Unexpected URL: {url}")

        adapter = _FakeAdapter()
        with mock.patch.multiple(
            antigravity_bridge,
            BRAIN_DIR=self.brain_dir,
            HERMES_STATE_DB=self.hermes_db,
            ADMIN_TOKEN_FILE=self.admin_token_file,
            STATE_FILE=self.state_file,
        ), mock.patch.object(
            antigravity_bridge._bridge, "_send_light", return_value=None
        ), mock.patch.object(
            antigravity_bridge._bridge, "_send_message_direct", return_value=antigravity_bridge.DELIVERY_DELIVERED
        ) as dispatch_direct, mock.patch.object(
            antigravity_bridge.urllib.request, "urlopen", side_effect=dispatch_urlopen
        ):
            intercepted = asyncio.run(
                antigravity_bridge.dispatch_to_antigravity(_FakeMsg(text="已被取代的旧语音"), adapter=adapter)
            )
        self.assertTrue(intercepted, "superseded message must still intercept to block Hermes duplicate")
        self.assertEqual(dispatch_direct.call_count, 0)

    def test_r3_b3_dedup_skipped_200_traces_readonly_receipt(self) -> None:
        """HTTP 200 with X-Mgy-Send-Status: dedup_skipped must trace GET /gateway/delivery-receipt:
        - receipt 'delivered' (or 'in_flight' -> 'delivered') => 'delivered', direct sends == 0
        - receipt missing / known=False / 'unknown' => 'unknown', direct sends == 0
        - receipt 'not_forwarded' => safe direct fallback once ('delivered', direct sends == 1)
        """
        # Case A: Original receipt transitions in_flight -> delivered
        bridge_ok = antigravity_bridge.AntigravityBridge()
        bridge_ok.gateway_confirm_backoffs = (0.0,)
        receipt_seq = iter([
            {"known": True, "state": "in_flight"},
            {"known": True, "state": "delivered"},
        ])
        receipt_queries_ok = 0

        def urlopen_delivered(req: Any, *args: Any, **kwargs: Any) -> _MockHTTPResp:
            nonlocal receipt_queries_ok
            url = req.full_url if hasattr(req, "full_url") else str(req)
            if url.endswith("/SendUserCascadeMessage"):
                return _MockHTTPResp(200, b"{}", {"X-Mgy-Send-Status": "dedup_skipped"})
            if "/gateway/delivery-receipt" in url:
                receipt_queries_ok += 1
                return _MockHTTPResp(200, json.dumps(next(receipt_seq)).encode("utf-8"))
            if "/gateway/cascade/touch" in url:
                return _MockHTTPResp(200, b"{}")
            raise AssertionError(f"Unexpected URL: {url}")

        with mock.patch.object(bridge_ok, "is_gateway_available", return_value=True), mock.patch.object(
            antigravity_bridge, "get_admin_token", return_value="r3-tok"
        ), mock.patch.object(
            antigravity_bridge, "get_default_model", return_value="MODEL_PLACEHOLDER_M318"
        ), mock.patch.object(
            antigravity_bridge.urllib.request, "urlopen", side_effect=urlopen_delivered
        ), mock.patch.object(
            bridge_ok, "_send_message_direct", return_value=antigravity_bridge.DELIVERY_DELIVERED
        ) as direct_ok:
            res_ok = bridge_ok.send_message_with_outcome(
                cascade_id=self.cascade_id,
                text="hello dedup",
                client_msg_id="r3-dedup-ok",
            )

        self.assertEqual(res_ok, antigravity_bridge.DELIVERY_DELIVERED)
        self.assertEqual(receipt_queries_ok, 2)
        self.assertEqual(direct_ok.call_count, 0)
        self.assertEqual(len(bridge_ok.pending_unknown_deliveries), 0)

        # Case B: Original receipt missing / unrecorded (known=False, state=unknown) -> MUST return 'unknown', 0 direct sends
        bridge_unk = antigravity_bridge.AntigravityBridge()
        bridge_unk.gateway_confirm_backoffs = (0.0,)
        receipt_queries_unk = 0

        def urlopen_unknown(req: Any, *args: Any, **kwargs: Any) -> _MockHTTPResp:
            nonlocal receipt_queries_unk
            url = req.full_url if hasattr(req, "full_url") else str(req)
            if url.endswith("/SendUserCascadeMessage"):
                return _MockHTTPResp(200, b"{}", {"X-Mgy-Send-Status": "dedup_skipped"})
            if "/gateway/delivery-receipt" in url:
                receipt_queries_unk += 1
                return _MockHTTPResp(200, b'{"known":false,"state":"unknown"}')
            raise AssertionError(f"Unexpected URL: {url}")

        with mock.patch.object(bridge_unk, "is_gateway_available", return_value=True), mock.patch.object(
            antigravity_bridge, "get_admin_token", return_value="r3-tok"
        ), mock.patch.object(
            antigravity_bridge, "get_default_model", return_value="MODEL_PLACEHOLDER_M318"
        ), mock.patch.object(
            antigravity_bridge.urllib.request, "urlopen", side_effect=urlopen_unknown
        ), mock.patch.object(
            bridge_unk, "_send_message_direct", return_value=antigravity_bridge.DELIVERY_DELIVERED
        ) as direct_unk:
            res_unk = bridge_unk.send_message_with_outcome(
                cascade_id=self.cascade_id,
                text="hello dedup unknown",
                client_msg_id="r3-dedup-unk",
            )

        self.assertEqual(res_unk, antigravity_bridge.DELIVERY_UNKNOWN)
        self.assertEqual(receipt_queries_unk, 1)
        self.assertEqual(direct_unk.call_count, 0, "unconfirmed dedup_skipped must NEVER fall back to direct")
        self.assertEqual(len(bridge_unk.pending_unknown_deliveries), 1)

        # Case C: Original receipt explicitly 'not_forwarded' -> safely falls back to direct once
        bridge_nf = antigravity_bridge.AntigravityBridge()
        bridge_nf.gateway_confirm_backoffs = (0.0,)

        def urlopen_nf(req: Any, *args: Any, **kwargs: Any) -> _MockHTTPResp:
            url = req.full_url if hasattr(req, "full_url") else str(req)
            if url.endswith("/SendUserCascadeMessage"):
                return _MockHTTPResp(200, b"{}", {"X-Mgy-Send-Status": "dedup_skipped"})
            if "/gateway/delivery-receipt" in url:
                return _MockHTTPResp(200, b'{"known":true,"state":"not_forwarded"}')
            raise AssertionError(f"Unexpected URL: {url}")

        with mock.patch.object(bridge_nf, "is_gateway_available", return_value=True), mock.patch.object(
            antigravity_bridge, "get_admin_token", return_value="r3-tok"
        ), mock.patch.object(
            antigravity_bridge, "get_default_model", return_value="MODEL_PLACEHOLDER_M318"
        ), mock.patch.object(
            antigravity_bridge.urllib.request, "urlopen", side_effect=urlopen_nf
        ), mock.patch.object(
            bridge_nf, "_send_message_direct", return_value=antigravity_bridge.DELIVERY_DELIVERED
        ) as direct_nf:
            res_nf = bridge_nf.send_message_with_outcome(
                cascade_id=self.cascade_id,
                text="hello dedup not_forwarded",
                client_msg_id="r3-dedup-nf",
            )

        self.assertEqual(res_nf, antigravity_bridge.DELIVERY_DELIVERED)
        self.assertEqual(direct_nf.call_count, 1)

    def test_r3_b3_end_to_end_gateway_and_bridge_upstream_commit_then_503_vs_preconnect_fail(self) -> None:
        """End-to-end gateway + bridge contract test (TASKS.md §3.2):
        1. Upstream reads body & commits side_effects += 1, then returns HTTP 503; gateway returns HTTP 503 with
           X-Mgy-Send-Status: unknown and records receipt state='unknown' -> total side_effects == 1, direct == 0, outcome == 'unknown'.
        2. Pre-connect failure at gateway (0 upstream bytes read, gateway returns HTTP 503 + X-Mgy-Send-Status: not_forwarded) ->
           bridge safely executes direct fallback once -> gateway side_effects == 0 + direct == 1 => total side_effects == 1, outcome == 'delivered'.
        """
        class SimulatedGatewayAndUpstream:
            def __init__(self, mode: str) -> None:
                self.mode = mode
                self.side_effects = 0
                self.gateway_posts = 0
                self.receipt_gets = 0
                self.direct_posts = 0
                self.ledger: dict[tuple[str, str], str] = {}

            def urlopen(self, req: Any, *args: Any, **kwargs: Any) -> _MockHTTPResp:
                url = req.full_url if hasattr(req, "full_url") else str(req)
                headers_lower = {k.lower(): v for k, v in getattr(req, "header_items", lambda: [])()}

                if "/gateway/status" in url:
                    return _MockHTTPResp(200, b'{"status":"connected"}')
                if "/gateway/cascade/touch" in url:
                    return _MockHTTPResp(200, b'{"status":"ok"}')
                if "/gateway/delivery-receipt" in url:
                    self.receipt_gets += 1
                    qs = urllib.parse.parse_qs(urllib.parse.urlparse(url).query)
                    cid = (qs.get("cascadeId") or [""])[0]
                    mid = (qs.get("clientMsgId") or [""])[0]
                    state = self.ledger.get((cid, mid))
                    if state is None:
                        return _MockHTTPResp(200, b'{"known":false,"state":"unknown"}')
                    return _MockHTTPResp(200, json.dumps({"known": True, "state": state}).encode("utf-8"))

                # Direct language_server endpoint on port 61234
                if ":61234/" in url and url.endswith("/SendUserCascadeMessage"):
                    self.direct_posts += 1
                    body_bytes = req.data or b""
                    if b"hello e2e" in body_bytes:
                        self.side_effects += 1
                    return _MockHTTPResp(200, b"{}")

                # Gateway SendUserCascadeMessage endpoint implementing fixed 3.1 contract
                if url.endswith("/SendUserCascadeMessage"):
                    self.gateway_posts += 1
                    payload_raw = req.data or b"{}"
                    doc = json.loads(payload_raw.decode("utf-8"))
                    cid = doc.get("cascadeId", "")
                    mid = headers_lower.get("x-client-message-id", "")

                    if self.mode == "preconnect_refused":
                        self.ledger[(cid, mid)] = "not_forwarded"
                        hdr = email.message.Message()
                        hdr["X-Mgy-Send-Status"] = "not_forwarded"
                        raise urllib.error.HTTPError(
                            url, 503, "Service Unavailable", hdr, io.BytesIO(b'{"state":"not_forwarded"}')
                        )

                    # Mode: upstream_committed_then_503 -> upstream reads body, commits side effect, then throws 503!
                    if len(payload_raw) > 0:
                        self.side_effects += 1
                    # Fixed gateway contract: body was dispatched & read by upstream before 503 => state MUST be 'unknown'!
                    self.ledger[(cid, mid)] = "unknown"
                    hdr = email.message.Message()
                    hdr["X-Mgy-Send-Status"] = "unknown"
                    raise urllib.error.HTTPError(
                        url, 503, "Service Unavailable", hdr, io.BytesIO(b'{"error":"upstream 503 after commit"}')
                    )

                raise AssertionError(f"Unexpected URL: {url}")

        # Scenario 1: Upstream already landed side effect (+1) before returning 503 -> 0 direct sends, total side_effects == 1!
        sim_committed = SimulatedGatewayAndUpstream(mode="upstream_committed_then_503")
        bridge1 = antigravity_bridge.AntigravityBridge()
        bridge1.gateway_confirm_backoffs = (0.0,)
        with mock.patch.object(
            antigravity_bridge, "get_admin_token", return_value="r3-tok"
        ), mock.patch.object(
            antigravity_bridge, "get_default_model", return_value="MODEL_PLACEHOLDER_M318"
        ), mock.patch.object(
            antigravity_bridge.urllib.request, "urlopen", side_effect=sim_committed.urlopen
        ):
            out1 = bridge1.send_message_with_outcome(
                port=61234,
                token="direct-csrf",
                cascade_id=self.cascade_id,
                text="hello e2e",
                client_msg_id="e2e-503-committed",
            )

        self.assertEqual(out1, antigravity_bridge.DELIVERY_UNKNOWN)
        self.assertEqual(sim_committed.gateway_posts, 1)
        self.assertEqual(sim_committed.direct_posts, 0, "must NEVER trigger direct fallback when gateway reports unknown")
        self.assertEqual(sim_committed.side_effects, 1, "upstream side effects must execute strictly ONCE (never twice!)")
        self.assertEqual(sim_committed.receipt_gets, 1)

        # Scenario 2 (Control): Pre-connect failure at gateway (0 gateway side effects, X-Mgy-Send-Status: not_forwarded) -> safe direct fallback!
        sim_preconnect = SimulatedGatewayAndUpstream(mode="preconnect_refused")
        bridge2 = antigravity_bridge.AntigravityBridge()
        bridge2.gateway_confirm_backoffs = (0.0,)
        with mock.patch.object(
            antigravity_bridge, "get_admin_token", return_value="r3-tok"
        ), mock.patch.object(
            antigravity_bridge, "get_default_model", return_value="MODEL_PLACEHOLDER_M318"
        ), mock.patch.object(
            antigravity_bridge.urllib.request, "urlopen", side_effect=sim_preconnect.urlopen
        ):
            out2 = bridge2.send_message_with_outcome(
                port=61234,
                token="direct-csrf",
                cascade_id=self.cascade_id,
                text="hello e2e",
                client_msg_id="e2e-503-preconnect",
            )

        self.assertEqual(out2, antigravity_bridge.DELIVERY_DELIVERED)
        self.assertEqual(sim_preconnect.gateway_posts, 1)
        self.assertEqual(sim_preconnect.direct_posts, 1, "provable not_forwarded must allow 1 safe direct fallback")
        self.assertEqual(sim_preconnect.side_effects, 1, "0 gateway + 1 direct = 1 total upstream execution")

    def test_r4_f07_pending_unknown_blocks_direct_fallback_when_gateway_becomes_unavailable(self):
        bridge = antigravity_bridge.AntigravityBridge()
        bridge.gateway_confirm_backoffs = (0.0,)

        def post_503_unknown(req, *args, **kwargs):
            self.assertEqual(req.get_method(), "POST")
            raise urllib.error.HTTPError(
                "https://example.invalid",
                503,
                "mock",
                {"X-Mgy-Send-Status": "unknown"},
                None,
            )

        with mock.patch.object(
            bridge, "is_gateway_available", side_effect=[True, False]
        ), mock.patch.object(
            antigravity_bridge, "get_admin_token", return_value=""
        ), mock.patch.object(
            antigravity_bridge, "get_default_model", return_value="fixture"
        ), mock.patch.object(
            antigravity_bridge, "notify_gateway_cascade_touch"
        ), mock.patch.object(
            antigravity_bridge.urllib.request, "urlopen", side_effect=post_503_unknown
        ) as gw_post, mock.patch.object(
            bridge, "_query_gateway_delivery_receipt", return_value="unknown"
        ) as receipt_q, mock.patch.object(
            bridge, "_send_message_direct", return_value=antigravity_bridge.DELIVERY_DELIVERED
        ) as direct_send:
            out1 = bridge.send_message_with_outcome(
                cascade_id="fixture", text="one message", client_msg_id="id-17"
            )
            out2 = bridge.send_message_with_outcome(
                cascade_id="fixture", text="one message", client_msg_id="id-17"
            )

        self.assertEqual([out1, out2], [antigravity_bridge.DELIVERY_UNKNOWN, antigravity_bridge.DELIVERY_UNKNOWN])
        self.assertEqual(gw_post.call_count, 1, "must not re-POST once pending unknown is recorded")
        self.assertEqual(receipt_q.call_count, 1)
        self.assertEqual(direct_send.call_count, 0, "pending unknown MUST block direct fallback even when gateway is down")
        self.assertEqual(len(bridge.pending_unknown_deliveries), 1)

        # Control: provably not_forwarded (e.g. pre-connect refusal) never stays in pending table and allows 1 direct send.
        bridge_ctrl = antigravity_bridge.AntigravityBridge()
        bridge_ctrl.gateway_confirm_backoffs = (0.0,)

        def post_not_forwarded(req, *args, **kwargs):
            raise urllib.error.HTTPError(
                "https://example.invalid",
                502,
                "preconnect refused",
                {"X-Mgy-Send-Status": "not_forwarded"},
                None,
            )

        with mock.patch.object(
            bridge_ctrl, "is_gateway_available", return_value=True
        ), mock.patch.object(
            antigravity_bridge, "get_admin_token", return_value=""
        ), mock.patch.object(
            antigravity_bridge, "get_default_model", return_value="fixture"
        ), mock.patch.object(
            antigravity_bridge.urllib.request, "urlopen", side_effect=post_not_forwarded
        ), mock.patch.object(
            bridge_ctrl, "_send_message_direct", return_value=antigravity_bridge.DELIVERY_DELIVERED
        ) as direct_ctrl:
            out_ctrl = bridge_ctrl.send_message_with_outcome(
                cascade_id="fixture", text="one message", client_msg_id="id-ctrl-not-fwd"
            )

        self.assertEqual(out_ctrl, antigravity_bridge.DELIVERY_DELIVERED)
        self.assertEqual(direct_ctrl.call_count, 1)
        self.assertEqual(len(bridge_ctrl.pending_unknown_deliveries), 0)


if __name__ == "__main__":
    unittest.main()
