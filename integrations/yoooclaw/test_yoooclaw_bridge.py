"""Regression tests for Y01 & Y02: YoooClaw gateway timeout/502/503 idempotency, read-only receipt confirmation, bounded pending unknown tracking & async non-blocking I/O."""

from __future__ import annotations

import asyncio
import contextlib
import email.message
import http.client
import io
import json
import sqlite3
import sys
import tempfile
import threading
import time
import types
import unittest
import urllib.error
import urllib.parse
from dataclasses import dataclass
from pathlib import Path
from typing import Any, Optional
from unittest import mock


def _ensure_stub_yoooclaw_deps() -> None:
    """Allow running unit tests cleanly even on machines without yoooclaw_hermes installed."""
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


@dataclass
class FakeAppMessage:
    text: str
    chat_id: str = "chat-1"
    target_session_id: Optional[str] = "sess-ag-1"
    user_id: str = "user-1"
    message_id: Optional[str] = "msg-y01-1001"


class FakeAdapter:
    def __init__(self) -> None:
        self.sent_messages: list[tuple[str, str]] = []
        self.sent_events: list[tuple[str, str, str, dict[str, Any]]] = []

    async def send(self, chat_id: str, content: str) -> None:
        self.sent_messages.append((chat_id, content))

    async def _send_event(self, chat_id: str, name: str, status: str, payload: dict[str, Any]) -> None:
        self.sent_events.append((chat_id, name, status, payload))


class _InMemoryHTTPResponse:
    def __init__(self, status: int, body: bytes, headers: Optional[dict[str, str]] = None) -> None:
        self.status = status
        self._body = body
        self.headers = headers or {}

    def read(self) -> bytes:
        return self._body

    def __enter__(self) -> "_InMemoryHTTPResponse":
        return self

    def __exit__(self, exc_type: Any, exc: Any, tb: Any) -> None:
        return None


class CooperativeGatewaySimulation:
    """In-memory simulation of Go gateway detached upstream execution + read-only /gateway/delivery-receipt.

    Avoids TCP socket binding so unit tests run inside offline sandboxes without network-bind privileges.
    Models the exact 6.0s client read timeout (or post-commit 502) vs 7.0s detached gateway completion timeline.
    """

    def __init__(
        self,
        upstream_delay_sec: float = 0.25,
        client_read_timeout_sec: float = 0.08,
        post_fault_code: Optional[int] = None,
    ) -> None:
        self.upstream_delay_sec = upstream_delay_sec
        self.client_read_timeout_sec = client_read_timeout_sec
        self.post_fault_code = post_fault_code
        self.lock = threading.Lock()
        self.upstream_deliveries: list[dict[str, Any]] = []
        self.gateway_post_attempts: list[Optional[str]] = []
        self.receipt_get_attempts: list[tuple[str, str, str]] = []
        self.direct_post_attempts: list[dict[str, Any]] = []
        self.entries: dict[tuple[str, str], dict[str, Any]] = {}

    def urlopen(self, cascade_id: str, req: Any, *args: Any, **kwargs: Any) -> _InMemoryHTTPResponse:
        url = req.full_url if hasattr(req, "full_url") else str(req)
        method = getattr(req, "get_method", lambda: "GET")()

        if "/gateway/status" in url:
            body = json.dumps({
                "status": "connected",
                "unified_cursor": {
                    "cascade_id": cascade_id,
                    "title": "测试活跃会话",
                    "source": "mobile",
                },
            }).encode("utf-8")
            return _InMemoryHTTPResponse(200, body)

        if "/gateway/cascade/touch" in url:
            return _InMemoryHTTPResponse(200, b'{"status":"ok"}')

        if "/gateway/delivery-receipt" in url:
            parsed = urllib.parse.urlparse(url)
            qs = urllib.parse.parse_qs(parsed.query)
            q_cid = (qs.get("cascadeId") or [""])[0]
            q_mid = (qs.get("clientMsgId") or [""])[0]
            with self.lock:
                self.receipt_get_attempts.append((method, q_cid, q_mid))
                existing = self.entries.get((q_cid, q_mid))
                if existing is None:
                    doc = {"known": False, "state": "unknown"}
                elif existing["event"].is_set():
                    doc = {"known": True, "state": existing.get("final_state", "delivered")}
                else:
                    doc = {"known": True, "state": "in_flight"}
            return _InMemoryHTTPResponse(200, json.dumps(doc).encode("utf-8"))

        headers_lower = {k.lower(): v for k, v in getattr(req, "header_items", lambda: [])()}
        payload = json.loads((req.data or b"{}").decode("utf-8"))

        if ":61234/" in url and url.endswith("/SendUserCascadeMessage"):
            with self.lock:
                self.direct_post_attempts.append(payload)
                self.upstream_deliveries.append(payload)
            return _InMemoryHTTPResponse(200, b"{}")

        if url.endswith("/SendUserCascadeMessage"):
            cid = payload.get("cascadeId", "")
            msg_id = headers_lower.get("x-client-message-id")
            effective_timeout = self.client_read_timeout_sec

            with self.lock:
                self.gateway_post_attempts.append(msg_id)
                key = (cid, msg_id or "")
                existing = self.entries.get(key) if msg_id else None
                if existing is not None:
                    evt: threading.Event = existing["event"]
                else:
                    evt = threading.Event()
                    entry = {"event": evt, "final_state": "delivered"}
                    if msg_id:
                        self.entries[key] = entry

                    def run_detached_upstream() -> None:
                        time.sleep(self.upstream_delay_sec)
                        with self.lock:
                            self.upstream_deliveries.append(payload)
                        evt.set()

                    threading.Thread(target=run_detached_upstream, daemon=True).start()

            if self.post_fault_code is not None:
                evt.wait(timeout=self.upstream_delay_sec + 0.1)
                raise urllib.error.HTTPError(url, self.post_fault_code, "Bad Gateway after upstream commit", {}, None)  # type: ignore[arg-type]

            if not evt.wait(timeout=effective_timeout):
                raise TimeoutError("timed out reading response from gateway after 6.0s")
            return _InMemoryHTTPResponse(200, b'{"ok":true}')

        raise AssertionError(f"Unexpected URL in CooperativeGatewaySimulation: {url}")


class TestY01YoooClawBridgeIdempotency(unittest.TestCase):
    def setUp(self) -> None:
        self._tmpdir = tempfile.TemporaryDirectory()
        self.tmp = Path(self._tmpdir.name)
        self.brain_dir = self.tmp / "brain"
        self.cascade_id = "cascade-active-001"
        (self.brain_dir / self.cascade_id).mkdir(parents=True, exist_ok=True)

        self.hermes_db = self.tmp / "state.db"
        with contextlib.closing(sqlite3.connect(self.hermes_db)) as conn:
            conn.execute("CREATE TABLE sessions (id TEXT PRIMARY KEY, parent_session_id TEXT, title TEXT, started_at INTEGER)")
            conn.execute(
                "INSERT INTO sessions (id, parent_session_id, title, started_at) VALUES (?, ?, ?, ?)",
                ("sess-ag-1", None, "Antigravity 反重力主通道", 1700000000),
            )
            conn.commit()

        self.admin_token_file = self.tmp / "admin_token"
        self.admin_token_file.write_text("test-admin-token", encoding="utf-8")
        self.state_file = self.tmp / "routing_state.json"
        if hasattr(antigravity_bridge._bridge, "pending_unknown_deliveries"):
            antigravity_bridge._bridge.pending_unknown_deliveries.clear()

    def tearDown(self) -> None:
        self._tmpdir.cleanup()

    def test_review23_y01_classify_http_codes_and_send_status_header(self) -> None:
        """502/503/500/504/408/429 without explicit X-Mgy-Send-Status must classify as UNKNOWN;
        explicit X-Mgy-Send-Status headers override status code across dict, Message, and None.
        """
        for code in (500, 502, 503, 504, 408, 429):
            err = urllib.error.HTTPError("http://example.invalid", code, "err", {}, None)  # type: ignore[arg-type]
            self.assertEqual(
                antigravity_bridge.classify_gateway_delivery_error(err),
                antigravity_bridge.DELIVERY_UNKNOWN,
                f"HTTP {code} without X-Mgy-Send-Status must be DELIVERY_UNKNOWN",
            )

        for code in (400, 401, 403, 404, 405, 413, 422):
            err = urllib.error.HTTPError("http://example.invalid", code, "err", None, None)  # type: ignore[arg-type]
            self.assertEqual(
                antigravity_bridge.classify_gateway_delivery_error(err),
                antigravity_bridge.DELIVERY_NOT_DELIVERED,
                f"HTTP {code} without X-Mgy-Send-Status must be DELIVERY_NOT_DELIVERED",
            )

        # Explicit X-Mgy-Send-Status in dict and email.message.Message
        msg_hdr = email.message.Message()
        msg_hdr["X-Mgy-Send-Status"] = "not_forwarded"
        err_not_fwd = urllib.error.HTTPError("http://example.invalid", 503, "down", msg_hdr, None)
        self.assertEqual(
            antigravity_bridge.classify_gateway_delivery_error(err_not_fwd),
            antigravity_bridge.DELIVERY_NOT_DELIVERED,
        )

        err_dict_unknown = urllib.error.HTTPError(
            "http://example.invalid", 404, "ambiguous", {"x-mgy-send-status": "unknown"}, None  # type: ignore[arg-type]
        )
        self.assertEqual(
            antigravity_bridge.classify_gateway_delivery_error(err_dict_unknown),
            antigravity_bridge.DELIVERY_UNKNOWN,
        )

        for accepted_val in ("accepted", "replayed_accepted"):
            hdr = email.message.Message()
            hdr["X-Mgy-Send-Status"] = accepted_val
            err_acc = urllib.error.HTTPError("http://example.invalid", 502, "late drop", hdr, None)
            self.assertEqual(
                antigravity_bridge.classify_gateway_delivery_error(err_acc),
                antigravity_bridge.DELIVERY_DELIVERED,
            )

    def test_y01_gateway_timeout_then_7s_completion_polls_readonly_receipt_without_second_post(self) -> None:
        """Simulates gateway completing at 7s after client 6s read-timeout (scaled to 0.25s vs 0.08s):
        gateway POST must be strictly 1, confirmation must use read-only GET /gateway/delivery-receipt,
        upstream must receive ONLY 1 message, direct LS fallback 0, Hermes fallback 0.
        """
        sim = CooperativeGatewaySimulation(upstream_delay_sec=0.25, client_read_timeout_sec=0.08)
        direct_lookup_calls = 0

        def fake_get_upstream_info() -> tuple[int, str]:
            nonlocal direct_lookup_calls
            direct_lookup_calls += 1
            return (61234, "fake-csrf")

        adapter = FakeAdapter()
        msg = FakeAppMessage(text="帮我检查一下当前服务状态", message_id=None)

        with mock.patch.multiple(
            antigravity_bridge,
            BRAIN_DIR=self.brain_dir,
            HERMES_STATE_DB=self.hermes_db,
            ADMIN_TOKEN_FILE=self.admin_token_file,
            STATE_FILE=self.state_file,
        ), mock.patch.object(
            antigravity_bridge._bridge, "get_upstream_info", side_effect=fake_get_upstream_info
        ), mock.patch.object(
            antigravity_bridge._bridge, "_send_light", return_value=None
        ), mock.patch.object(
            antigravity_bridge.urllib.request,
            "urlopen",
            side_effect=lambda req, *a, **kw: sim.urlopen(self.cascade_id, req, *a, **kw),
        ):
            intercepted = asyncio.run(antigravity_bridge.dispatch_to_antigravity(msg, adapter=adapter))

        time.sleep(0.05)

        self.assertTrue(intercepted, "dispatch_to_antigravity must return True so Hermes does NOT re-handle")
        self.assertEqual(direct_lookup_calls, 0, "must NEVER probe/fall back to direct language_server on read timeout")
        self.assertEqual(len(sim.direct_post_attempts), 0, "direct language_server must receive 0 requests")
        self.assertEqual(len(sim.upstream_deliveries), 1, "upstream must receive the message exactly ONCE")
        self.assertEqual(len(sim.gateway_post_attempts), 1, "must NEVER re-POST /SendUserCascadeMessage on UNKNOWN")
        self.assertGreaterEqual(len(sim.receipt_get_attempts), 2, "must poll in_flight -> delivered via GET receipt")
        first_id = sim.gateway_post_attempts[0]
        self.assertTrue(first_id, "bridge must attach a non-empty X-Client-Message-Id even when message_id is None")
        for method, q_cid, q_mid in sim.receipt_get_attempts:
            self.assertEqual(method, "GET")
            self.assertEqual(q_cid, self.cascade_id)
            self.assertEqual(q_mid, first_id)

    def test_review23_y01_502_503_500_after_upstream_commit_executes_once_and_records_bounded_unknown(self) -> None:
        """Covers:
        1. Upstream already executed, response lost as 502, receipt confirms accepted -> 1 POST, 1 upstream, 0 direct, delivered.
        2. 502/503/500/404 receipt unavailable or unknown (known=False after restart) -> 1 POST, 0 direct, outcome=unknown,
           recorded in bounded pending_unknown_deliveries (maxlen=256).
        3. Receipt explicitly returns state='not_forwarded' -> safely falls back to direct language_server once.
        """
        # Case 1: Upstream executed, POST returned 502, GET /gateway/delivery-receipt confirms delivered
        sim_502 = CooperativeGatewaySimulation(upstream_delay_sec=0.01, client_read_timeout_sec=0.5, post_fault_code=502)
        bridge = antigravity_bridge.AntigravityBridge()
        bridge.gateway_confirm_backoffs = (0.01, 0.01)
        with mock.patch.multiple(
            antigravity_bridge,
            ADMIN_TOKEN_FILE=self.admin_token_file,
            STATE_FILE=self.state_file,
        ), mock.patch.object(
            bridge, "is_gateway_available", return_value=True
        ), mock.patch.object(
            bridge, "_send_message_direct", return_value=antigravity_bridge.DELIVERY_DELIVERED
        ) as direct_mock, mock.patch.object(
            antigravity_bridge.urllib.request,
            "urlopen",
            side_effect=lambda req, *a, **kw: sim_502.urlopen(self.cascade_id, req, *a, **kw),
        ):
            out = bridge.send_message_with_outcome(cascade_id=self.cascade_id, text="502落地确认", client_msg_id="m-502-ok")
        self.assertEqual(out, antigravity_bridge.DELIVERY_DELIVERED)
        self.assertEqual(len(sim_502.gateway_post_attempts), 1)
        self.assertEqual(len(sim_502.upstream_deliveries), 1)
        self.assertEqual(direct_mock.call_count, 0)

        # Case 2: 502 / 503 / 500 where receipt endpoint also fails (or returns 404 / known=False after restart)
        for code in (502, 503, 500):
            b2 = antigravity_bridge.AntigravityBridge()
            b2.gateway_confirm_backoffs = (0, 0, 0)
            post_calls = 0
            get_calls = 0

            def fault_urlopen(req: Any, *a: Any, **kw: Any) -> Any:
                nonlocal post_calls, get_calls
                url = req.full_url if hasattr(req, "full_url") else str(req)
                if url.endswith("/SendUserCascadeMessage"):
                    post_calls += 1
                    raise urllib.error.HTTPError(url, code, "gateway fault", {}, None)  # type: ignore[arg-type]
                if "/gateway/delivery-receipt" in url:
                    get_calls += 1
                    raise urllib.error.HTTPError(url, 404 if code == 502 else code, "no receipt", {}, None)  # type: ignore[arg-type]
                raise AssertionError(f"Unexpected URL: {url}")

            with mock.patch.object(b2, "is_gateway_available", return_value=True), mock.patch.object(
                antigravity_bridge, "get_admin_token", return_value="tok"
            ), mock.patch.object(
                b2, "_send_message_direct", return_value=antigravity_bridge.DELIVERY_DELIVERED
            ) as direct2, mock.patch.object(
                antigravity_bridge.urllib.request, "urlopen", side_effect=fault_urlopen
            ):
                res = b2.send_message_with_outcome(cascade_id="demo", text="test", client_msg_id=f"id-{code}")

            self.assertEqual(res, antigravity_bridge.DELIVERY_UNKNOWN)
            self.assertEqual(post_calls, 1, f"HTTP {code} must perform strictly 1 POST")
            self.assertEqual(get_calls, 1, f"HTTP {code} with failing receipt must stop immediately after 1 GET")
            self.assertEqual(direct2.call_count, 0, f"HTTP {code} must NEVER fall back to direct")
            self.assertEqual(len(b2.pending_unknown_deliveries), 1)

        # Restart lost receipt (200 {"known": false, "state": "unknown"}) + bounded cap at 256 entries
        b_cap = antigravity_bridge.AntigravityBridge()
        b_cap.gateway_confirm_backoffs = (0, 0)

        def unknown_receipt_urlopen(req: Any, *a: Any, **kw: Any) -> Any:
            url = req.full_url if hasattr(req, "full_url") else str(req)
            if url.endswith("/SendUserCascadeMessage"):
                raise urllib.error.HTTPError(url, 503, "restart", {}, None)  # type: ignore[arg-type]
            if "/gateway/delivery-receipt" in url:
                return _InMemoryHTTPResponse(200, b'{"known":false,"state":"unknown"}')
            raise AssertionError(f"Unexpected URL: {url}")

        with mock.patch.object(b_cap, "is_gateway_available", return_value=True), mock.patch.object(
            antigravity_bridge, "get_admin_token", return_value=""
        ), mock.patch.object(
            b_cap, "_send_message_direct", return_value=antigravity_bridge.DELIVERY_DELIVERED
        ) as direct_cap, mock.patch.object(
            antigravity_bridge.urllib.request, "urlopen", side_effect=unknown_receipt_urlopen
        ):
            for idx in range(300):
                r = b_cap.send_message_with_outcome(
                    cascade_id="cas-cap", text="cap", client_msg_id=f"cap-{idx}"
                )
                self.assertEqual(r, antigravity_bridge.DELIVERY_UNKNOWN)

        self.assertEqual(direct_cap.call_count, 0)
        self.assertEqual(len(b_cap.pending_unknown_deliveries), 256)

        # Case 3: POST returns 503 (ambiguous), GET /gateway/delivery-receipt returns 200 {"state": "not_forwarded"}
        # -> bridge safely falls back to _send_message_direct once!
        b_nf = antigravity_bridge.AntigravityBridge()
        b_nf.gateway_confirm_backoffs = (0, 0)

        def not_forwarded_receipt_urlopen(req: Any, *a: Any, **kw: Any) -> Any:
            url = req.full_url if hasattr(req, "full_url") else str(req)
            if url.endswith("/SendUserCascadeMessage"):
                raise urllib.error.HTTPError(url, 503, "pre-forward reject", {}, None)  # type: ignore[arg-type]
            if "/gateway/delivery-receipt" in url:
                return _InMemoryHTTPResponse(200, b'{"known":true,"state":"not_forwarded"}')
            raise AssertionError(f"Unexpected URL: {url}")

        with mock.patch.object(b_nf, "is_gateway_available", return_value=True), mock.patch.object(
            antigravity_bridge, "get_admin_token", return_value=""
        ), mock.patch.object(
            b_nf, "_send_message_direct", return_value=antigravity_bridge.DELIVERY_DELIVERED
        ) as direct_nf, mock.patch.object(
            antigravity_bridge.urllib.request, "urlopen", side_effect=not_forwarded_receipt_urlopen
        ):
            res_nf = b_nf.send_message_with_outcome(cascade_id="cas-nf", text="safe retry", client_msg_id="id-nf")

        self.assertEqual(res_nf, antigravity_bridge.DELIVERY_DELIVERED)
        self.assertEqual(direct_nf.call_count, 1)
        self.assertEqual(len(b_nf.pending_unknown_deliveries), 0)

    def test_y01_persistent_unknown_outcome_blocks_direct_and_hermes_fallback(self) -> None:
        """Even if confirmation to Gateway remains UNKNOWN (e.g. RemoteDisconnected),
        it must NOT fall back to direct language_server and must return True to block Hermes duplicate replies.
        """
        direct_calls = 0
        post_calls = 0

        def fake_get_upstream_info() -> tuple[int, str]:
            nonlocal direct_calls
            direct_calls += 1
            return (59999, "fake-csrf")

        def disconnect_on_send(req: Any, *args: Any, **kwargs: Any) -> Any:
            nonlocal post_calls
            url = req.full_url if hasattr(req, "full_url") else str(req)
            if "/gateway/status" in url:
                return _InMemoryHTTPResponse(
                    200,
                    json.dumps({
                        "status": "connected",
                        "unified_cursor": {"cascade_id": self.cascade_id, "title": "活跃会话"},
                    }).encode("utf-8"),
                )
            if url.endswith("/SendUserCascadeMessage"):
                post_calls += 1
                raise http.client.RemoteDisconnected("Remote end closed connection without response")
            if "/gateway/delivery-receipt" in url:
                raise http.client.RemoteDisconnected("Gateway still unreachable")
            raise AssertionError(f"Unexpected URL called: {url}")

        adapter = FakeAdapter()
        msg = FakeAppMessage(text="执行长耗时架构重构", message_id="msg-unknown-stay")

        with mock.patch.multiple(
            antigravity_bridge,
            BRAIN_DIR=self.brain_dir,
            HERMES_STATE_DB=self.hermes_db,
            ADMIN_TOKEN_FILE=self.admin_token_file,
            STATE_FILE=self.state_file,
        ), mock.patch.object(
            antigravity_bridge._bridge, "get_upstream_info", side_effect=fake_get_upstream_info
        ), mock.patch.object(
            antigravity_bridge._bridge, "_send_light", return_value=None
        ), mock.patch.object(
            antigravity_bridge.urllib.request, "urlopen", side_effect=disconnect_on_send
        ), mock.patch("time.sleep", return_value=None):
            intercepted = asyncio.run(antigravity_bridge.dispatch_to_antigravity(msg, adapter=adapter))

        self.assertEqual(post_calls, 1, "must only POST once on RemoteDisconnected")
        self.assertEqual(direct_calls, 0, "UNKNOWN outcome must NEVER fall back to bare direct language_server")
        self.assertTrue(intercepted, "persistent UNKNOWN outcome must still intercept (return True) to prevent Hermes duplicate")

    def test_y01_definite_pre_delivery_failure_falls_back_normally(self) -> None:
        """ConnectionRefusedError or HTTP 503 with explicit X-Mgy-Send-Status: not_forwarded falls back safely."""
        for fail_mode in ("conn_refused", "http_503_explicit_not_forwarded"):
            with self.subTest(fail_mode=fail_mode):
                direct_urls: list[str] = []

                def gateway_fail_ok_direct(req: Any, *args: Any, **kwargs: Any) -> Any:
                    url = req.full_url if hasattr(req, "full_url") else str(req)
                    if "127.0.0.1:58900/gateway/status" in url:
                        return _InMemoryHTTPResponse(
                            200,
                            json.dumps({
                                "status": "connected",
                                "unified_cursor": {"cascade_id": self.cascade_id, "title": "活跃会话"},
                            }).encode("utf-8"),
                        )
                    if "127.0.0.1:58900" in url and url.endswith("/SendUserCascadeMessage"):
                        if fail_mode == "conn_refused":
                            raise urllib.error.URLError(ConnectionRefusedError(61, "Connection refused"))
                        hdrs = email.message.Message()
                        hdrs["X-Mgy-Send-Status"] = "not_forwarded"
                        raise urllib.error.HTTPError(
                            url, 503, "Service Unavailable", hdrs=hdrs, fp=io.BytesIO(b'{"code":"upstream_not_connected"}')
                        )
                    if "127.0.0.1:61234" in url and url.endswith("/SendUserCascadeMessage"):
                        direct_urls.append(url)
                        return _InMemoryHTTPResponse(200, b"{}")
                    if "/gateway/cascade/touch" in url:
                        raise ConnectionRefusedError(61, "Connection refused")
                    raise AssertionError(f"Unexpected URL: {url}")

                adapter = FakeAdapter()
                msg = FakeAppMessage(text="网关刚重启，测试直连兜底", message_id=f"msg-{fail_mode}")

                with mock.patch.multiple(
                    antigravity_bridge,
                    BRAIN_DIR=self.brain_dir,
                    HERMES_STATE_DB=self.hermes_db,
                    ADMIN_TOKEN_FILE=self.admin_token_file,
                    STATE_FILE=self.state_file,
                ), mock.patch.object(
                    antigravity_bridge._bridge, "get_upstream_info", return_value=(61234, "direct-csrf")
                ), mock.patch.object(
                    antigravity_bridge._bridge, "_send_light", return_value=None
                ), mock.patch.object(
                    antigravity_bridge.urllib.request, "urlopen", side_effect=gateway_fail_ok_direct
                ):
                    intercepted = asyncio.run(antigravity_bridge.dispatch_to_antigravity(msg, adapter=adapter))

                self.assertTrue(intercepted, f"{fail_mode} should fall back to direct language_server and succeed")
                self.assertEqual(len(direct_urls), 1, f"{fail_mode} should call direct language_server once")

        # And if direct language_server is ALSO unavailable on ConnectionRefusedError, return False to fall back to Hermes.
        def both_down(req: Any, *args: Any, **kwargs: Any) -> Any:
            url = req.full_url if hasattr(req, "full_url") else str(req)
            if "127.0.0.1:58900/gateway/status" in url:
                return _InMemoryHTTPResponse(
                    200,
                    json.dumps({
                        "status": "connected",
                        "unified_cursor": {"cascade_id": self.cascade_id, "title": "活跃会话"},
                    }).encode("utf-8"),
                )
            raise urllib.error.URLError(ConnectionRefusedError(61, "Connection refused"))

        adapter = FakeAdapter()
        msg = FakeAppMessage(text="双通道均离线退回 Hermes", message_id="msg-both-down")
        with mock.patch.multiple(
            antigravity_bridge,
            BRAIN_DIR=self.brain_dir,
            HERMES_STATE_DB=self.hermes_db,
            ADMIN_TOKEN_FILE=self.admin_token_file,
            STATE_FILE=self.state_file,
        ), mock.patch.object(
            antigravity_bridge._bridge, "get_upstream_info", return_value=None
        ), mock.patch.object(
            antigravity_bridge._bridge, "_send_light", return_value=None
        ), mock.patch.object(
            antigravity_bridge.urllib.request, "urlopen", side_effect=both_down
        ):
            intercepted_hermes = asyncio.run(antigravity_bridge.dispatch_to_antigravity(msg, adapter=adapter))

        self.assertFalse(intercepted_hermes, "definite NOT_DELIVERED with no direct LS must fall back to Hermes (False)")


class TestY02AsyncEventLoopNonBlockingAndProbeCoalescing(unittest.TestCase):
    def setUp(self) -> None:
        self._tmpdir = tempfile.TemporaryDirectory()
        self.tmp = Path(self._tmpdir.name)
        self.brain_dir = self.tmp / "brain"
        self.cascade_id = "cascade-y02-001"
        (self.brain_dir / self.cascade_id).mkdir(parents=True, exist_ok=True)
        self.annotations_dir = self.tmp / "annotations"
        self.annotations_dir.mkdir(parents=True, exist_ok=True)

        self.hermes_db = self.tmp / "state.db"
        with contextlib.closing(sqlite3.connect(self.hermes_db)) as conn:
            conn.execute("CREATE TABLE sessions (id TEXT PRIMARY KEY, parent_session_id TEXT, title TEXT, started_at INTEGER)")
            conn.execute(
                "INSERT INTO sessions (id, parent_session_id, title, started_at) VALUES (?, ?, ?, ?)",
                ("sess-ag-1", None, "Antigravity 反重力主通道", 1700000000),
            )
            conn.execute(
                "INSERT INTO sessions (id, parent_session_id, title, started_at) VALUES (?, ?, ?, ?)",
                ("sess-normal-1", None, "普通日常备忘会话", 1700000001),
            )
            conn.commit()

        self.admin_token_file = self.tmp / "admin_token"
        self.admin_token_file.write_text("test-admin-token", encoding="utf-8")
        self.state_file = self.tmp / "routing_state.json"

    def tearDown(self) -> None:
        self._tmpdir.cleanup()

    def test_y02_slow_gateway_2s_does_not_block_event_loop_and_coalesces_concurrent_probes(self) -> None:
        """Injects a 2.0s slow /gateway/status response (via mock time.sleep(2.0), zero TCP sockets)
        while running a 20ms asyncio heartbeat coroutine, a concurrent fast task, a concurrent
        non-Antigravity session, and 2 concurrent Antigravity burst messages.
        """
        lock = threading.Lock()
        status_probe_calls = 0
        send_calls = 0

        def slow_gateway_urlopen(req: Any, *args: Any, **kwargs: Any) -> _InMemoryHTTPResponse:
            nonlocal status_probe_calls, send_calls
            url = req.full_url if hasattr(req, "full_url") else str(req)
            if "/gateway/status" in url:
                with lock:
                    status_probe_calls += 1
                time.sleep(2.0)
                body = json.dumps({
                    "status": "connected",
                    "unified_cursor": {
                        "cascade_id": self.cascade_id,
                        "title": "Y02慢网关压测会话",
                        "source": "mobile",
                    },
                }).encode("utf-8")
                return _InMemoryHTTPResponse(200, body)
            if url.endswith("/SendUserCascadeMessage"):
                with lock:
                    send_calls += 1
                return _InMemoryHTTPResponse(200, b'{"ok":true}')
            if "/gateway/cascade/touch" in url:
                return _InMemoryHTTPResponse(200, b'{"status":"ok"}')
            raise AssertionError(f"Unexpected URL in Y02 test: {url}")

        async def run_scenario() -> dict[str, Any]:
            stop_heartbeat = False
            tick_intervals_ms: list[float] = []
            tick_excess_ms: list[float] = []

            async def heartbeat_20ms() -> None:
                last = time.perf_counter()
                while not stop_heartbeat:
                    await asyncio.sleep(0.02)
                    now = time.perf_counter()
                    dt_ms = (now - last) * 1000.0
                    tick_intervals_ms.append(dt_ms)
                    tick_excess_ms.append(max(0.0, dt_ms - 20.0))
                    last = now

            async def concurrent_fast_coroutine() -> float:
                await asyncio.sleep(0.04)
                t0 = time.perf_counter()
                await asyncio.sleep(0.01)
                return (time.perf_counter() - t0 - 0.01) * 1000.0

            async def concurrent_other_session() -> tuple[bool, float]:
                await asyncio.sleep(0.04)
                t0 = time.perf_counter()
                other_msg = FakeAppMessage(
                    text="普通备忘查询",
                    chat_id="chat-normal",
                    target_session_id="sess-normal-1",
                    message_id="msg-y02-normal",
                )
                res = await antigravity_bridge.dispatch_to_antigravity(other_msg, adapter=FakeAdapter())
                return res, (time.perf_counter() - t0) * 1000.0

            hb_task = asyncio.create_task(heartbeat_20ms())
            await asyncio.sleep(0.03)

            burst_tasks = [
                asyncio.create_task(
                    antigravity_bridge.dispatch_to_antigravity(
                        FakeAppMessage(
                            text=f"并发反重力请求 #{idx}",
                            chat_id=f"chat-ag-{idx}",
                            target_session_id="sess-ag-1",
                            message_id=f"msg-y02-ag-{idx}",
                        ),
                        adapter=FakeAdapter(),
                    )
                )
                for idx in range(2)
            ]
            fast_task = asyncio.create_task(concurrent_fast_coroutine())
            other_sess_task = asyncio.create_task(concurrent_other_session())

            burst_results = await asyncio.gather(*burst_tasks)
            fast_jitter_ms = await fast_task
            other_intercepted, other_elapsed_ms = await other_sess_task

            stop_heartbeat = True
            await hb_task

            return {
                "max_tick_interval_ms": round(max(tick_intervals_ms) if tick_intervals_ms else 0.0, 2),
                "max_tick_excess_ms": round(max(tick_excess_ms) if tick_excess_ms else 0.0, 2),
                "fast_task_jitter_ms": round(fast_jitter_ms, 2),
                "other_session_intercepted": other_intercepted,
                "other_session_elapsed_ms": round(other_elapsed_ms, 2),
                "status_probe_calls": status_probe_calls,
                "send_calls": send_calls,
                "burst_results": burst_results,
            }

        with mock.patch.multiple(
            antigravity_bridge,
            BRAIN_DIR=self.brain_dir,
            ANNOTATIONS_DIR=self.annotations_dir,
            HERMES_STATE_DB=self.hermes_db,
            ADMIN_TOKEN_FILE=self.admin_token_file,
            STATE_FILE=self.state_file,
        ), mock.patch.object(
            antigravity_bridge._bridge, "_send_light", return_value=None
        ), mock.patch.object(
            antigravity_bridge.urllib.request, "urlopen", side_effect=slow_gateway_urlopen
        ):
            metrics = asyncio.run(run_scenario())

        print(f"\n[Y02 Metrics] {json.dumps(metrics, ensure_ascii=False)}", file=sys.stderr)

        self.assertEqual(metrics["burst_results"], [True, True])
        self.assertEqual(metrics["send_calls"], 2)
        self.assertFalse(metrics["other_session_intercepted"])
        self.assertLess(
            metrics["max_tick_excess_ms"],
            50.0,
            f"Event loop blocked! max 20ms heartbeat tick excess was {metrics['max_tick_excess_ms']} ms (want < 50 ms)",
        )
        self.assertLess(
            metrics["other_session_elapsed_ms"],
            150.0,
            f"Concurrent non-Antigravity session stalled for {metrics['other_session_elapsed_ms']} ms",
        )
        self.assertEqual(
            metrics["status_probe_calls"],
            1,
            f"Expected concurrent burst messages to share 1 /gateway/status probe, got {metrics['status_probe_calls']}",
        )

    def test_y02_subprocess_upstream_inspection_does_not_block_event_loop(self) -> None:
        """Verifies ps/lsof subprocess fallback when gateway is offline also runs off the asyncio event loop."""
        import subprocess as std_subprocess

        def gateway_down(req: Any, *args: Any, **kwargs: Any) -> Any:
            raise urllib.error.URLError(ConnectionRefusedError(61, "Connection refused"))

        def slow_check_output(cmd: list[str], *args: Any, **kwargs: Any) -> str:
            time.sleep(0.35)
            return "PID COMMAND\n100 /sbin/launchd\n"

        async def run_subproc_probe() -> float:
            stop_hb = False
            max_excess_ms = 0.0

            async def hb() -> None:
                nonlocal max_excess_ms
                last = time.perf_counter()
                while not stop_hb:
                    await asyncio.sleep(0.02)
                    now = time.perf_counter()
                    max_excess_ms = max(max_excess_ms, (now - last) * 1000.0 - 20.0)
                    last = now

            hb_task = asyncio.create_task(hb())
            await asyncio.sleep(0.03)
            res = await antigravity_bridge.dispatch_to_antigravity(
                FakeAppMessage(text="网关离线探测子进程非阻塞", message_id="msg-y02-subproc"),
                adapter=FakeAdapter(),
            )
            self.assertFalse(res)
            stop_hb = True
            await hb_task
            return round(max_excess_ms, 2)

        with mock.patch.multiple(
            antigravity_bridge,
            BRAIN_DIR=self.brain_dir,
            ANNOTATIONS_DIR=self.annotations_dir,
            HERMES_STATE_DB=self.hermes_db,
            ADMIN_TOKEN_FILE=self.admin_token_file,
            STATE_FILE=self.state_file,
        ), mock.patch.object(
            antigravity_bridge._bridge, "_send_light", return_value=None
        ), mock.patch.object(
            antigravity_bridge.urllib.request, "urlopen", side_effect=gateway_down
        ), mock.patch.object(
            std_subprocess, "check_output", side_effect=slow_check_output
        ):
            max_excess_ms = asyncio.run(run_subproc_probe())

        self.assertLess(
            max_excess_ms,
            50.0,
            f"subprocess ps/lsof blocked event loop for {max_excess_ms} ms (want < 50 ms)",
        )


if __name__ == "__main__":
    unittest.main()
