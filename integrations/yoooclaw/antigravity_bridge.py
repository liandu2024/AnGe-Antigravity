"""YoooClaw 物理硬件直连 Antigravity 智能体网桥模块.

功能:
1. 关键词判定: 识别 "新建对话/新对话/开个新对话" 等前置词；
2. 会话解析: 新建独立纯净会话 或 锁定当前活跃查看的会话；
3. 模型绑定: 自动从 antigravity_state.pbtxt 读取用户模型配置，防止 executor 报错；
4. 消息注入: 优先走 Antigravity Mobile Gateway (http://127.0.0.1:58900)，带 Admin Token 鉴权，
   自动实现 CSRF 补全、模型覆盖、SSE 缓存失效推送；若 Gateway 连接前明确未投递（或回执明确声明 not_forwarded）则安全回退 language_server 直连，
   若请求已发出后读超时/连接中断/502/503（结果未知 UNKNOWN）则仅通过只读 GET /gateway/delivery-receipt 查询回执，绝不盲目二次 POST 或切换直连；
5. 硬件感知: 触发对应 RGB 灯效，并在手机/设备通知栏显式回显目标会话标题；
6. 客户端闭环: 拦截成功后向 YoooClaw App 回显投递状态并触发 run.complete，杜绝界面无限 pending；
7. 全异步非阻塞: 异步入口所有 SQLite、文件、urlopen 与 ps/lsof 子进程 I/O 均卸载至有界线程池，并对网关探活做短 TTL 单飞合并。
"""

from __future__ import annotations

import asyncio
import collections
import concurrent.futures
import contextlib
import copy
import errno
import glob
import hashlib
import http.client
import json
import logging
import os
import re
import socket
import sqlite3
import ssl
import threading
import time
import urllib.error
import urllib.parse
import urllib.request
import uuid
from datetime import datetime, timezone
from pathlib import Path
from typing import Any, Callable, Optional, Tuple, TypeVar

try:
    from yoooclaw_hermes.cli.runner import CliRunner
except ImportError:  # Keep source-only unit tests independent of Hermes installation.
    class CliRunner:  # type: ignore[no-redef]
        def run_json(self, *args: Any, **kwargs: Any) -> Any:
            del args, kwargs
            return None

logger = logging.getLogger(__name__)

_T = TypeVar("_T")

# 有界线程池：隔离所有文件/SQLite/HTTP/子进程同步 I/O，确保 asyncio 事件循环零阻塞
BRIDGE_EXECUTOR_MAX_WORKERS = 6
GATEWAY_STATUS_CACHE_TTL_SEC = 1.5

_BRIDGE_EXECUTOR = concurrent.futures.ThreadPoolExecutor(
    max_workers=BRIDGE_EXECUTOR_MAX_WORKERS,
    thread_name_prefix="agy-bridge",
)


async def _run_bridge_io(func: Callable[..., _T], *args: Any) -> _T:
    """在有界 agy-bridge 线程池中执行同步阻塞 I/O，避免占用 asyncio 事件循环线程."""
    loop = asyncio.get_running_loop()
    return await loop.run_in_executor(_BRIDGE_EXECUTOR, func, *args)


# 匹配“新建会话/对话/规划/任务”及语音识别(ASR)常见谐音词与口语表达
_PREFIX = r"(?:(?:开|建|起|重开|搞|弄|整|做)(?:一个|个)?新?|新建(?:一个|个)?|创建(?:一个|个)?|建立(?:一个|个)?|新开(?:一个|个)?|新起(?:一个|个)?|开启(?:一个)?新?|发起(?:一个)?新?|来(?:一个|个)?新?|全新|新|最近|最新|先进|新进|星舰|信件)"
_NOUN = r"(?:对话|会话|聊天|任务|规划|计划|主题|窗口|绘画|汇话|回话|对画|鬼话|案子|课题|讨论)"
_STANDALONE = r"(?:新开一个|新建一个|创建新会话|重新开始|重开一个|重新开一个|换个话题|另起一个|另起会话|另开一个)"

NEW_CASCADE_PATTERN = re.compile(
    rf"^(?:(?:{_PREFIX}{_NOUN})|{_STANDALONE})[，,：:\s]*(.*)$",
    re.IGNORECASE,
)

STATE_FILE = Path.home() / ".yoooclaw" / "routing_state.json"
ANNOTATIONS_DIR = Path.home() / ".gemini" / "antigravity" / "annotations"
BRAIN_DIR = Path.home() / ".gemini" / "antigravity" / "brain"
STATE_PBTXT = Path.home() / ".gemini" / "antigravity" / "antigravity_state.pbtxt"
HERMES_STATE_DB = Path.home() / ".hermes" / "state.db"
ADMIN_TOKEN_FILE = Path.home() / ".multigravity" / "admin_token"
LEGACY_ADMIN_TOKEN_FILE = Path.home() / ".antigravity-mobile" / "admin_token"

GATEWAY_BASE_URL = "http://127.0.0.1:58900"
GATEWAY_STATUS_URL = f"{GATEWAY_BASE_URL}/gateway/status"
GATEWAY_TOUCH_URL = f"{GATEWAY_BASE_URL}/gateway/cascade/touch"
GATEWAY_DELIVERY_RECEIPT_URL = f"{GATEWAY_BASE_URL}/gateway/delivery-receipt"
GATEWAY_API_URL = f"{GATEWAY_BASE_URL}/api/exa.language_server_pb.LanguageServerService"

# 网关投递状态凭据
DELIVERY_DELIVERED = "delivered"
DELIVERY_NOT_DELIVERED = "not_delivered"
DELIVERY_UNKNOWN = "unknown"
DELIVERY_SUPERSEDED = "superseded"

SEND_STATUS_HEADER = "X-Mgy-Send-Status"
PENDING_UNKNOWN_DELIVERIES_MAX = 256

# 网关读超时/断连进入 UNKNOWN 态后的只读回执确认轮询退避间隔（秒）
GATEWAY_CONFIRM_BACKOFFS: Tuple[float, ...] = (0.3, 0.8, 1.5)

_CLIENT_MSG_ID_RE = re.compile(r"^[A-Za-z0-9_-]{1,64}$")
_NOT_DELIVERED_ERRNOS = frozenset(
    code
    for code in (
        getattr(errno, "ECONNREFUSED", None),
        getattr(errno, "ENETUNREACH", None),
        getattr(errno, "EHOSTUNREACH", None),
        getattr(errno, "EHOSTDOWN", None),
        getattr(errno, "EADDRNOTAVAIL", None),
        getattr(errno, "ENETDOWN", None),
    )
    if code is not None
)
# 502 / 503 可能发生于网关已向上游转发字节而回包中断之后，严禁在无明确 X-Mgy-Send-Status: not_forwarded 时归为 NOT_DELIVERED
_DEFINITE_NOT_DELIVERED_HTTP_CODES = frozenset({400, 401, 403, 404, 405, 413, 422})


class AntigravityDeliveryUnknownError(RuntimeError):
    """Raised or tracked when a gateway request was already sent and its final outcome is UNKNOWN."""


def normalize_or_create_client_msg_id(client_msg_id: Optional[str]) -> str:
    """规范化或生成符合网关正则 (^[A-Za-z0-9_-]{1,64}$) 的稳定幂等消息 ID."""
    if client_msg_id is not None:
        raw = str(client_msg_id).strip()
        if raw:
            if _CLIENT_MSG_ID_RE.match(raw):
                return raw
            digest = hashlib.sha256(raw.encode("utf-8")).hexdigest()[:32]
            return f"yc-{digest}"
    return f"yc-{uuid.uuid4().hex[:24]}"


def _extract_send_status_from_headers(headers: Any) -> str:
    """从 HTTPError/响应 headers（兼容 dict、email.message.Message 或 None）读取归一化 X-Mgy-Send-Status."""
    if headers is None:
        return ""
    target_lower = SEND_STATUS_HEADER.lower()
    raw_val: Any = None
    if isinstance(headers, dict):
        for k, v in headers.items():
            if str(k).strip().lower() == target_lower:
                raw_val = v
                break
    else:
        getter = getattr(headers, "get", None)
        if callable(getter):
            raw_val = getter(SEND_STATUS_HEADER)
            if raw_val is None:
                raw_val = getter(target_lower)
        if raw_val is None and hasattr(headers, "items"):
            try:
                for k, v in headers.items():
                    if str(k).strip().lower() == target_lower:
                        raw_val = v
                        break
            except Exception:
                raw_val = None
    if raw_val is None:
        return ""
    return str(raw_val).strip().lower()


def _read_rpc_success(resp: Any, *, start: bool = False) -> dict[str, Any]:
    """A transport success alone is not a delivery receipt. Parse exactly one RPC response."""
    headers = getattr(resp, "headers", None) or getattr(resp, "hdrs", None) or {}
    content_type = headers.get("Content-Type", "").split(";", 1)[0].strip().lower()
    if (resp.status != 200 or str(headers.get("Grpc-Status", "0")) != "0"
            or (content_type and content_type not in ("application/json", "text/plain")
                and not content_type.endswith("+json"))):
        raise AntigravityDeliveryUnknownError("unexpected RPC response")
    raw = resp.read()
    data = json.loads(raw)
    if not isinstance(data, dict):
        raise AntigravityDeliveryUnknownError("invalid RPC response")
    accepted = not data  # Connect encodes a successful Empty response as {}.
    for part in (data, data.get("result"), data.get("end")):
        if not isinstance(part, dict):
            continue
        status = part.get("status")
        if (part.get("error") or part.get("errors") or part.get("code") not in (None, 0, "0", "OK")
                or any(part.get(flag) is False for flag in ("ok", "accepted", "success"))
                or (isinstance(status, (int, float)) and status >= 300)
                or (isinstance(status, str) and status.isdecimal() and int(status) >= 300)
                or str(status).lower() in ("failed", "error", "rejected", "unknown")):
            raise AntigravityDeliveryUnknownError("RPC returned an error")
        accepted |= any(part.get(flag) is True for flag in ("ok", "accepted", "success"))
        accepted |= any(isinstance(part.get(k), str) and bool(part[k].strip()) for k in (
            "messageId", "stepId", "trajectoryId", "queuedMessageId", "turnId",
        ))
    if start:
        cid = data.get("cascadeId")
        accepted = isinstance(cid, str) and bool(cid.strip())
    if not accepted:
        raise AntigravityDeliveryUnknownError("missing RPC acknowledgement")
    return data


def classify_gateway_delivery_error(err: BaseException) -> str:
    """区分连接前明确未投递 (NOT_DELIVERED)、网关已确认投递 (DELIVERED)、已被取代 (SUPERSEDED) 与结果未知 (UNKNOWN)."""
    if isinstance(err, urllib.error.HTTPError):
        hdrs = getattr(err, "headers", None)
        if hdrs is None:
            hdrs = getattr(err, "hdrs", None)
        explicit_status = _extract_send_status_from_headers(hdrs)
        if explicit_status == "not_forwarded":
            return DELIVERY_NOT_DELIVERED
        if explicit_status in ("accepted", "replayed_accepted", "delivered"):
            return DELIVERY_DELIVERED
        if explicit_status == "superseded":
            return DELIVERY_SUPERSEDED
        if explicit_status in ("dedup_skipped", "unknown", "in_flight", "inflight"):
            return DELIVERY_UNKNOWN

        if err.code in _DEFINITE_NOT_DELIVERED_HTTP_CODES:
            return DELIVERY_NOT_DELIVERED
        return DELIVERY_UNKNOWN

    target: Any = err
    if isinstance(err, urllib.error.URLError) and getattr(err, "reason", None) is not None:
        target = err.reason

    # 注意: Python 3.10+ 中 socket.timeout 是 TimeoutError 的别名，且 TimeoutError 继承自 OSError，
    # 必须先于通用 OSError 判断！
    if isinstance(
        target,
        (
            TimeoutError,
            socket.timeout,
            http.client.IncompleteRead,
            http.client.RemoteDisconnected,
            ConnectionResetError,
            ConnectionAbortedError,
            BrokenPipeError,
            EOFError,
        ),
    ):
        return DELIVERY_UNKNOWN

    if isinstance(target, (ConnectionRefusedError, socket.gaierror)):
        return DELIVERY_NOT_DELIVERED

    if isinstance(target, OSError):
        err_no = getattr(target, "errno", None)
        if err_no in _NOT_DELIVERED_ERRNOS:
            return DELIVERY_NOT_DELIVERED
        msg_lower = str(target).lower()
        if "timed out" in msg_lower or "timeout" in msg_lower:
            return DELIVERY_UNKNOWN
        if (
            "connection refused" in msg_lower
            or "network is unreachable" in msg_lower
            or "no route to host" in msg_lower
        ):
            return DELIVERY_NOT_DELIVERED
        return DELIVERY_UNKNOWN

    if isinstance(target, str):
        lower = target.lower()
        if (
            "connection refused" in lower
            or "network is unreachable" in lower
            or "no route to host" in lower
            or "name or service not known" in lower
        ):
            return DELIVERY_NOT_DELIVERED
        return DELIVERY_UNKNOWN

    return DELIVERY_UNKNOWN


def get_admin_token() -> str:
    """读取 Mobile Gateway 本地 Admin 访问令牌 (优先 ~/.multigravity，兼容旧版目录)."""
    for candidate in (ADMIN_TOKEN_FILE, LEGACY_ADMIN_TOKEN_FILE):
        if candidate.exists():
            try:
                tok = candidate.read_text(encoding="utf-8").strip()
                if tok:
                    return tok
            except Exception:
                pass
    return ""


def notify_gateway_cascade_touch(cascade_id: str) -> None:
    """通知 Mobile Gateway 立即清除该会话的本地缓存，促使活跃流即刻向手机推送最新内容."""
    if not cascade_id:
        return
    try:
        url = f"{GATEWAY_TOUCH_URL}?cascadeId={urllib.parse.quote(cascade_id)}"
        req = urllib.request.Request(url, headers={"Accept": "application/json"}, method="POST")
        with urllib.request.urlopen(req, timeout=1.5):
            pass
    except Exception as e:
        logger.debug("Failed to touch gateway cascade cache: %s", e)


def _create_ssl_context() -> ssl.SSLContext:
    ctx = ssl.create_default_context()
    ctx.check_hostname = False
    ctx.verify_mode = ssl.CERT_NONE
    return ctx


_ssl_ctx = _create_ssl_context()

# 硬件插件注入默认模型: Gemini 3.8 Flash
DEFAULT_HARDWARE_MODEL = "MODEL_PLACEHOLDER_M318"


def get_default_model() -> str:
    """获取硬件插件注入专用的模型枚举，默认走 Gemini 3.8 Flash (MODEL_PLACEHOLDER_M318)."""
    env_model = os.environ.get("ANTIGRAVITY_HARDWARE_MODEL")
    if env_model:
        return env_model.strip()

    if STATE_FILE.exists():
        try:
            with open(STATE_FILE, "r", encoding="utf-8") as f:
                cfg = json.load(f)
            if "default_model" in cfg and cfg["default_model"]:
                return str(cfg["default_model"]).strip()
        except Exception:
            pass

    return DEFAULT_HARDWARE_MODEL


class AntigravityBridge:
    """管理与 Antigravity 本地实例的交互与硬件反馈."""

    def __init__(self) -> None:
        self.cli_runner = CliRunner()
        self.gateway_confirm_backoffs: Tuple[float, ...] = GATEWAY_CONFIRM_BACKOFFS
        self.gateway_status_ttl_sec: float = GATEWAY_STATUS_CACHE_TTL_SEC
        self._status_cond = threading.Condition()
        self._status_inflight = False
        self._status_inflight_key: Optional[tuple[str, int]] = None
        self._status_gen = 0
        self._status_cache_key: Optional[tuple[str, int]] = None
        self._status_cache_expires_at: float = 0.0
        self._status_cache_value: Optional[dict[str, Any]] = None
        self._async_probe_tasks: dict[tuple[int, str, int], asyncio.Task[bool]] = {}
        self._pending_unknown_lock = threading.Lock()
        self.pending_unknown_deliveries: collections.OrderedDict[tuple[str, str, str], dict[str, Any]] = (
            collections.OrderedDict()
        )

        # Reserve before probing either channel. An initial prompt belongs to its
        # StartCascade operation, so a retry can never create a second session.
        self._inflight: set[tuple[str, str]] = set()
        self._completed: collections.OrderedDict[
            tuple[str, str], tuple[bytes, tuple[Optional[str], str, str]]
        ] = collections.OrderedDict()

    def _pending_for_id_locked(self, message_id: str) -> Optional[dict[str, Any]]:
        return next((entry for (_, _, mid), entry in self.pending_unknown_deliveries.items()
                     if mid == message_id and entry["gateway_base_url"] == GATEWAY_BASE_URL), None)

    def _already_handled(self, message_id: str) -> bool:
        key = (GATEWAY_BASE_URL, message_id)
        with self._pending_unknown_lock:
            return (key in self._inflight or key in self._completed
                    or self._pending_for_id_locked(message_id) is not None)

    def _submit_once(
        self, message_id: str, target: str, text: str,
        submit: Callable[[], Tuple[Optional[str], str, str]],
    ) -> Tuple[Optional[str], str, str]:
        key = (GATEWAY_BASE_URL, message_id)
        fingerprint = hashlib.sha256((target + "\0" + text).encode()).digest()
        unknown = (None, "", DELIVERY_UNKNOWN)
        scope = self._resolve_target_scope()
        with self._pending_unknown_lock:
            if key in self._inflight:
                return unknown
            prior = self._completed.get(key)
            if prior:
                return prior[1] if prior[0] == fingerprint else unknown
            pending = self._pending_for_id_locked(message_id)
            if pending and (pending["cascade_id"] != target or pending.get("direct")
                            or pending.get("fingerprint", fingerprint) != fingerprint
                            or pending["target_scope"] != scope or target == "__start_cascade__"):
                # A gateway receipt cannot prove that a direct RPC was never sent.
                return unknown
            self._inflight.add(key)
        try:
            result = submit()
            if result[2] == DELIVERY_UNKNOWN:
                with self._pending_unknown_lock:
                    pending = self._pending_for_id_locked(message_id)
                    if pending:
                        pending["fingerprint"] = fingerprint
                        pending["target_scope"] = scope
            if result[2] in (DELIVERY_DELIVERED, DELIVERY_SUPERSEDED) or (
                    target == "__start_cascade__" and result[0]):
                with self._pending_unknown_lock:
                    self._completed[key] = (fingerprint, result)
                    while len(self._completed) > PENDING_UNKNOWN_DELIVERIES_MAX:
                        self._completed.popitem(last=False)
            return result
        finally:
            with self._pending_unknown_lock:
                self._inflight.discard(key)

    def _resolve_target_scope(self, target_node: str = "") -> str:
        base = GATEWAY_BASE_URL.rstrip("/")
        node = target_node.strip()
        if not node:
            with self._status_cond:
                cached = self._status_cache_value
                if isinstance(cached, dict):
                    cursor = cached.get("unified_cursor")
                    if isinstance(cursor, dict):
                        node = str(cursor.get("node_id") or cursor.get("nodeId") or "").strip()
                    if not node:
                        node = str(cached.get("node_id") or cached.get("nodeId") or "").strip()
        if node:
            return f"{base}|node={node}"
        return base

    def _record_pending_unknown_delivery(
        self,
        cascade_id: str,
        effective_msg_id: str,
        reason: str,
        target_node: str = "",
        *, direct: bool = False,
    ) -> None:
        scope = self._resolve_target_scope(target_node)
        key = (scope, cascade_id, effective_msg_id)
        entry = {
            "target_scope": scope,
            "gateway_base_url": GATEWAY_BASE_URL,
            "node_id": target_node.strip(),
            "cascade_id": cascade_id,
            "client_msg_id": effective_msg_id,
            "reason": reason,
            "direct": direct,
            "recorded_at": time.time(),
        }
        with self._pending_unknown_lock:
            if key in self.pending_unknown_deliveries:
                self.pending_unknown_deliveries.move_to_end(key)
            self.pending_unknown_deliveries[key] = entry
            while len(self.pending_unknown_deliveries) > PENDING_UNKNOWN_DELIVERIES_MAX:
                self.pending_unknown_deliveries.popitem(last=False)

    def _has_pending_unknown_delivery(
        self,
        cascade_id: str,
        effective_msg_id: str,
        target_node: str = "",
    ) -> bool:
        if not cascade_id or not effective_msg_id:
            return False
        scope = self._resolve_target_scope(target_node)
        exact_key = (scope, cascade_id, effective_msg_id)
        norm_node = target_node.strip()
        with self._pending_unknown_lock:
            if exact_key in self.pending_unknown_deliveries:
                return True
            for (k_scope, k_cid, k_mid), entry in self.pending_unknown_deliveries.items():
                if k_cid != cascade_id or k_mid != effective_msg_id:
                    continue
                if entry.get("gateway_base_url") != GATEWAY_BASE_URL:
                    continue
                entry_node = str(entry.get("node_id") or "").strip()
                if not norm_node or not entry_node or norm_node == entry_node:
                    return True
        return False

    def _clear_pending_unknown_delivery(
        self,
        cascade_id: str,
        effective_msg_id: str,
        target_node: str = "",
    ) -> None:
        scope = self._resolve_target_scope(target_node)
        key = (scope, cascade_id, effective_msg_id)
        norm_node = target_node.strip()
        with self._pending_unknown_lock:
            self.pending_unknown_deliveries.pop(key, None)
            stale_keys = [
                k for k, entry in self.pending_unknown_deliveries.items()
                if k[1] == cascade_id
                and k[2] == effective_msg_id
                and entry.get("gateway_base_url") == GATEWAY_BASE_URL
                and (not norm_node or not str(entry.get("node_id") or "").strip() or norm_node == str(entry.get("node_id") or "").strip())
            ]
            for k in stale_keys:
                self.pending_unknown_deliveries.pop(k, None)

    def _query_gateway_delivery_receipt(
        self,
        cascade_id: str,
        effective_msg_id: str,
        admin_tok: str,
    ) -> str:
        """只读查询网关投递回执（绝不触发二次 POST 发送）.

        返回归一化状态:
        - "delivered": 网关确认已投递/已受理 (delivered | accepted | replayed_accepted)
        - "not_forwarded": 网关明确声明未向上游转发任何字节
        - "in_flight": 网关仍在后台等待上游完成，可继续退避轮询只读回执
        - "unknown": 未知（含跨重启 known=False、404 旧网关无回执接口或查询本身异常），应立即停止盲试
        """
        receipt_base = f"{GATEWAY_BASE_URL.rstrip('/')}/gateway/delivery-receipt"
        receipt_url = (
            f"{receipt_base}?cascadeId={urllib.parse.quote(cascade_id)}"
            f"&clientMsgId={urllib.parse.quote(effective_msg_id)}"
        )
        headers = {"Accept": "application/json"}
        if admin_tok:
            headers["Authorization"] = f"Bearer {admin_tok}"
        req = urllib.request.Request(receipt_url, headers=headers, method="GET")
        try:
            with urllib.request.urlopen(req, timeout=3.0) as resp:
                if resp.status != 200:
                    return "unknown"
                raw_body = resp.read().decode("utf-8")
                doc = json.loads(raw_body) if raw_body.strip() else {}
                if not isinstance(doc, dict):
                    return "unknown"
                known = doc.get("known")
                raw_state = str(
                    doc.get("state") or doc.get("status") or doc.get("sendStatus") or ""
                ).strip().lower()
                if not raw_state:
                    raw_state = _extract_send_status_from_headers(getattr(resp, "headers", None))
                if (known is not True or doc.get("error") or doc.get("ok") is False
                        or doc.get("cascadeId", cascade_id) != cascade_id
                        or doc.get("clientMsgId", effective_msg_id) != effective_msg_id):
                    return "unknown"
                if raw_state in ("delivered", "accepted", "replayed_accepted"):
                    return "delivered"
                if raw_state == "superseded":
                    return "superseded"
                if raw_state == "not_forwarded":
                    return "not_forwarded"
                if raw_state in ("in_flight", "inflight", "pending", "processing"):
                    return "in_flight"
                return "unknown"
        except Exception as receipt_err:
            logger.debug(
                "[AntigravityBridge] Read-only delivery receipt query unavailable for cascade=%s client_msg_id=%s: %s",
                cascade_id,
                effective_msg_id,
                receipt_err,
            )
            return "unknown"

    def _resolve_via_delivery_receipt(
        self,
        cascade_id: str,
        effective_msg_id: str,
        admin_tok: str,
        reason: str,
    ) -> str:
        """通过只读 /gateway/delivery-receipt 追溯真实投递状态（支持 in_flight 退避轮询）."""
        receipt_state = self._query_gateway_delivery_receipt(
            cascade_id, effective_msg_id, admin_tok
        )
        attempt_idx = 0
        while receipt_state == "in_flight" and attempt_idx < len(self.gateway_confirm_backoffs):
            backoff_s = self.gateway_confirm_backoffs[attempt_idx]
            attempt_idx += 1
            if backoff_s > 0:
                time.sleep(backoff_s)
            receipt_state = self._query_gateway_delivery_receipt(
                cascade_id, effective_msg_id, admin_tok
            )

        if receipt_state == "delivered":
            self._clear_pending_unknown_delivery(cascade_id, effective_msg_id)
            notify_gateway_cascade_touch(cascade_id)
            logger.info(
                "[AntigravityBridge] Confirmed delivery to %s via read-only delivery receipt (client_msg_id=%s)",
                cascade_id,
                effective_msg_id,
            )
            return DELIVERY_DELIVERED

        if receipt_state == "superseded":
            self._clear_pending_unknown_delivery(cascade_id, effective_msg_id)
            logger.info(
                "[AntigravityBridge] Delivery receipt confirmed superseded for %s (client_msg_id=%s); skipping direct fallback.",
                cascade_id,
                effective_msg_id,
            )
            return DELIVERY_SUPERSEDED

        if receipt_state == "not_forwarded":
            self._clear_pending_unknown_delivery(cascade_id, effective_msg_id)
            logger.warning(
                "[AntigravityBridge] Gateway delivery receipt explicitly certified not_forwarded for %s (client_msg_id=%s); "
                "allowing safe direct fallback.",
                cascade_id,
                effective_msg_id,
            )
            return DELIVERY_NOT_DELIVERED

        self._record_pending_unknown_delivery(cascade_id, effective_msg_id, reason)
        logger.error(
            "[AntigravityBridge] Gateway delivery remains UNKNOWN (receipt=%s, cascade=%s, client_msg_id=%s); "
            "recorded pending verification entry and blocking direct/Hermes fallback.",
            receipt_state,
            cascade_id,
            effective_msg_id,
        )
        return DELIVERY_UNKNOWN

    def invalidate_gateway_status_cache(self) -> None:
        """主动使网关状态短 TTL 缓存失效（在投递异常后触发，确保下次立即实时重探）."""
        with self._status_cond:
            self._status_gen += 1
            self._status_cache_key = None
            self._status_cache_expires_at = 0.0
            self._status_cache_value = None

    def _fetch_gateway_status_uncached(self) -> Optional[dict[str, Any]]:
        try:
            headers = {"Accept": "application/json"}
            admin_tok = get_admin_token()
            if admin_tok:
                headers["Authorization"] = f"Bearer {admin_tok}"
            req = urllib.request.Request(GATEWAY_STATUS_URL, headers=headers)
            with urllib.request.urlopen(req, timeout=2.0) as resp:
                if resp.status == 200:
                    return json.loads(resp.read().decode("utf-8"))
        except Exception as e:
            logger.debug("Failed to query gateway status: %s", e)
        return None

    def get_gateway_status(self, *, force_refresh: bool = False) -> Optional[dict]:
        """从 Mobile Gateway /gateway/status 获取完整状态字典（带 1.5s TTL 与并发单飞合并）."""
        cur_key = (GATEWAY_STATUS_URL, id(urllib.request.urlopen))
        ttl = self.gateway_status_ttl_sec

        with self._status_cond:
            now = time.monotonic()
            if (
                not force_refresh
                and ttl > 0
                and self._status_cache_key == cur_key
                and now < self._status_cache_expires_at
            ):
                return copy.deepcopy(self._status_cache_value)

            while self._status_inflight and self._status_inflight_key == cur_key:
                self._status_cond.wait()
                now = time.monotonic()
                if (
                    not force_refresh
                    and ttl > 0
                    and self._status_cache_key == cur_key
                    and now < self._status_cache_expires_at
                ):
                    return copy.deepcopy(self._status_cache_value)

            self._status_inflight = True
            self._status_inflight_key = cur_key
            start_gen = self._status_gen

        result: Optional[dict[str, Any]] = None
        try:
            result = self._fetch_gateway_status_uncached()
            return copy.deepcopy(result)
        finally:
            with self._status_cond:
                self._status_inflight = False
                self._status_inflight_key = None
                if ttl > 0 and self._status_gen == start_gen:
                    self._status_cache_key = cur_key
                    self._status_cache_value = copy.deepcopy(result)
                    self._status_cache_expires_at = time.monotonic() + ttl
                self._status_cond.notify_all()

    def is_gateway_available(self) -> bool:
        """检查 Mobile Gateway 是否正常运行并连接了 language_server."""
        status = self.get_gateway_status()
        if status and status.get("status") == "connected":
            return True
        return False

    async def async_is_gateway_available(self) -> bool:
        """异步单飞探活：突发并发协程共享同一次后台线程健康探测，仅占用 1 个工作线程槽位."""
        loop = asyncio.get_running_loop()
        task_key = (id(loop), GATEWAY_STATUS_URL, id(urllib.request.urlopen))
        existing = self._async_probe_tasks.get(task_key)
        if existing is not None and not existing.done():
            return await asyncio.shield(existing)

        async def _probe() -> bool:
            try:
                return await _run_bridge_io(self.is_gateway_available)
            finally:
                if self._async_probe_tasks.get(task_key) is task:
                    self._async_probe_tasks.pop(task_key, None)

        task = loop.create_task(_probe())
        self._async_probe_tasks[task_key] = task
        return await asyncio.shield(task)

    def _verify_upstream_port(self, port: int, token: str) -> bool:
        """健康检查候选端口，必须是真正的 language_server HTTPS ConnectRPC 端口."""
        try:
            url = f"https://127.0.0.1:{port}/exa.language_server_pb.LanguageServerService/GetStatus"
            req = urllib.request.Request(
                url,
                data=b"{}",
                headers={
                    "Content-Type": "application/json",
                    "Connect-Protocol-Version": "1",
                    "x-codeium-csrf-token": token,
                },
                method="POST",
            )
            with urllib.request.urlopen(req, context=_ssl_ctx, timeout=1.0) as resp:
                return resp.status == 200
        except Exception:
            return False

    def get_upstream_info(self) -> Optional[Tuple[int, str]]:
        """探针获取当前活跃的 language_server port 和 csrf_token (直连兜底使用)."""
        import subprocess

        try:
            out = subprocess.check_output(["ps", "-eo", "pid,command"], text=True, timeout=2.0)
            for line in out.splitlines():
                if "language_server" in line and "--csrf_token" in line and "--standalone" in line:
                    m_csrf = re.search(r"--csrf_token\s+([0-9a-fA-F-]+)", line)
                    parts = line.strip().split()
                    if m_csrf and len(parts) >= 2:
                        pid = parts[0]
                        csrf_tok = m_csrf.group(1)
                        # 注意: macOS lsof 必须加 -a，否则 -p 与 -iTCP 为 OR 逻辑导致误匹配全系统的监听端口
                        lsof_out = subprocess.check_output(
                            ["lsof", "-nP", "-a", "-p", pid, "-iTCP", "-sTCP:LISTEN"],
                            text=True,
                            timeout=2.0,
                        )
                        candidate_ports = []
                        for l_line in lsof_out.splitlines():
                            m_port = re.search(r":(\d+)\s+\(LISTEN\)", l_line)
                            if m_port:
                                p_int = int(m_port.group(1))
                                if p_int not in candidate_ports:
                                    candidate_ports.append(p_int)
                        # 逐个探测 GetStatus，杜绝选错非 HTTPS 端口
                        for p_cand in candidate_ports:
                            if self._verify_upstream_port(p_cand, csrf_tok):
                                return p_cand, csrf_tok
        except Exception as e:
            logger.debug("Failed to inspect process for upstream info: %s", e)

        return None

    def get_pinned_cascade(self) -> Optional[Tuple[str, str, float]]:
        """读取最近通过语音显式新建并置顶的会话及其时间戳."""
        if not STATE_FILE.exists():
            return None
        try:
            with open(STATE_FILE, "r", encoding="utf-8") as f:
                state = json.load(f)
            cid = state.get("pinned_cascade_id")
            title = state.get("pinned_title") or "新会话"
            pinned_at = float(state.get("pinned_at", 0))
            if cid and (time.time() - pinned_at < 7200):
                return cid, title, pinned_at
        except Exception as e:
            logger.debug("Failed to read routing state: %s", e)
        return None

    def set_pinned_cascade(self, cascade_id: str, title: str) -> None:
        """保存当前置顶的新建会话."""
        try:
            STATE_FILE.parent.mkdir(parents=True, exist_ok=True)
            state = {
                "pinned_cascade_id": cascade_id,
                "pinned_title": title,
                "pinned_at": time.time(),
                "updated_at": datetime.now(timezone.utc).isoformat(),
            }
            with open(STATE_FILE, "w", encoding="utf-8") as f:
                json.dump(state, f, ensure_ascii=False, indent=2)
        except Exception as e:
            logger.warning("Failed to save routing state: %s", e)

    def resolve_active_cascade(self) -> Tuple[Optional[str], str]:
        """按照多级仲裁顺序解析当前应注入的活跃会话:

        1. 最高优先级（Follow-Me 跨端统一游标）:
           - 优先命中手机端活跃屏幕或息屏 30 分钟粘性保持；
           - 手机端未聚焦时命中桌面 IDE 最新聚焦会话；
        2. 第二优先级: 手机当前活跃流 (active_stream_cascade_id)；
        3. 第三优先级（时间戳仲裁）: 比对本地 annotations 的最后查看时间与语音置顶时间；
        4. 回退策略: 扫描 annotations 最新的有效会话。
        """
        # 1. 优先采用 Mobile Gateway 统一游标 (Follow-Me 跨端仲裁)
        gw_status = self.get_gateway_status()
        if gw_status:
            cursor = gw_status.get("unified_cursor")
            if cursor and isinstance(cursor, dict):
                cursor_cid = cursor.get("cascade_id")
                if cursor_cid and (BRAIN_DIR / cursor_cid).exists():
                    cursor_title = cursor.get("title") or "当前活跃会话"
                    cursor_src = cursor.get("source") or "gateway"
                    is_sticky = cursor.get("is_sticky", False)
                    logger.info(
                        "[AntigravityBridge] Unified cursor hit: %s (%s, source=%s, sticky=%s)",
                        cursor_cid,
                        cursor_title,
                        cursor_src,
                        is_sticky,
                    )
                    return cursor_cid, cursor_title

            active_stream_id = gw_status.get("active_stream_cascade_id")
            if active_stream_id and (BRAIN_DIR / active_stream_id).exists():
                active_stream_title = gw_status.get("active_stream_title") or "当前屏幕会话"
                logger.info(
                    "[AntigravityBridge] Highest priority hit: Mobile active screen (%s, title: %s)",
                    active_stream_id,
                    active_stream_title,
                )
                return active_stream_id, active_stream_title

        # 2. 收集本地会话查看时间记录 (过滤未命名幽灵会话，必须有真实标题且 brain 存在)
        pbtxt_files = glob.glob(str(ANNOTATIONS_DIR / "*.pbtxt"))
        candidates = []
        for p in pbtxt_files:
            cid = Path(p).stem
            try:
                with open(p, "r", encoding="utf-8", errors="ignore") as f:
                    content = f.read()
                m_time = re.search(r"last_user_view_time:\s*\{seconds:\s*(\d+)", content)
                m_title = re.search(r'title:\s*"([^"]+)"', content)
                if m_time and m_title and m_title.group(1).strip():
                    if (BRAIN_DIR / cid).exists():
                        candidates.append((
                            int(m_time.group(1)),
                            cid,
                            m_title.group(1).strip(),
                        ))
            except Exception:
                continue

        if candidates:
            candidates.sort(key=lambda x: x[0], reverse=True)

        # 3. 动态时间戳仲裁 (View Time vs Pinned Time)
        pinned = self.get_pinned_cascade()
        if pinned:
            pinned_cid, pinned_title, pinned_at = pinned
            if (BRAIN_DIR / pinned_cid).exists():
                if candidates:
                    newest_view_time, newest_cid, newest_title = candidates[0]
                    if newest_view_time > pinned_at + 2:
                        logger.info(
                            "[AntigravityBridge] Attention switched: viewed %s (t=%d) > pinned %s (t=%d)",
                            newest_cid,
                            newest_view_time,
                            pinned_cid,
                            pinned_at,
                        )
                        return newest_cid, newest_title
                return pinned_cid, pinned_title

        if candidates:
            return candidates[0][1], candidates[0][2]

        return None, "未命名会话"

    def create_new_cascade(
        self,
        port: Optional[int] = None,
        token: Optional[str] = None,
        initial_prompt: Optional[str] = None,
        client_msg_id: Optional[str] = None,
    ) -> Tuple[Optional[str], str]:
        """在 Antigravity 中创建一个无工作区的纯净新 Chat，并附带有效模型.

        优先通过 Mobile Gateway (58900) 代理创建，若网关连接前明确不可用则回退至直连 language_server.
        """
        cid, title, _ = self.create_new_cascade_with_outcome(port, token, initial_prompt, client_msg_id)
        return cid, title

    def create_new_cascade_with_outcome(
        self,
        port: Optional[int] = None,
        token: Optional[str] = None,
        initial_prompt: Optional[str] = None,
        client_msg_id: Optional[str] = None,
    ) -> Tuple[Optional[str], str, str]:
        """创建新会话并返回 (cascade_id, title, delivery_outcome)."""
        mid = normalize_or_create_client_msg_id(client_msg_id)
        return self._submit_once(
            mid, "__start_cascade__", initial_prompt or "",
            lambda: self._start_cascade_once(port, token, initial_prompt, mid),
        )

    def _start_cascade_once(
        self, port: Optional[int], token: Optional[str], initial_prompt: Optional[str], effective_msg_id: str,
    ) -> Tuple[Optional[str], str, str]:
        model_enum = get_default_model()
        title = "新对话"
        has_prompt = bool(initial_prompt and initial_prompt.strip())
        if has_prompt and initial_prompt is not None:
            clean_first = initial_prompt.strip().splitlines()[0]
            title = clean_first[:18] + ("..." if len(clean_first) > 18 else "")

        start_payload = {
            "source": "CORTEX_TRAJECTORY_SOURCE_CASCADE_CLIENT",
            "workspaceUris": [],
            "projectEnvConfig": {
                "projectId": "outside-of-project",
                "defaultProjectEnvironment": {},
            },
            "requestedModel": model_enum,
        }
        now_iso = datetime.now(timezone.utc).strftime("%Y-%m-%dT%H:%M:%S.%fZ")

        # 方案 A: 优先通过 Mobile Gateway 代理创建
        if self.is_gateway_available():
            try:
                admin_tok = get_admin_token()
                gw_headers = {
                    "Content-Type": "application/json",
                    "Connect-Protocol-Version": "1",
                }
                if admin_tok:
                    gw_headers["Authorization"] = f"Bearer {admin_tok}"

                start_url = f"{GATEWAY_API_URL}/StartCascade"
                req = urllib.request.Request(
                    start_url,
                    data=json.dumps(start_payload).encode("utf-8"),
                    headers={**gw_headers, "X-Client-Message-Id": effective_msg_id},
                    method="POST",
                )
                with urllib.request.urlopen(req, timeout=5.0) as resp:
                    cascade_id = _read_rpc_success(resp, start=True)["cascadeId"]
                # 更新标题（即使标题更新偶发超时，也不得回退再建第二个会话）
                try:
                    ann_url = f"{GATEWAY_API_URL}/UpdateConversationAnnotations"
                    ann_payload = {
                        "cascadeId": cascade_id,
                        "annotations": {
                            "title": title,
                            "lastUserViewTime": now_iso,
                        },
                    }
                    ann_req = urllib.request.Request(
                        ann_url,
                        data=json.dumps(ann_payload).encode("utf-8"),
                        headers=gw_headers,
                        method="POST",
                    )
                    with urllib.request.urlopen(ann_req, timeout=4.0):
                        pass
                except Exception as ann_err:
                    logger.warning(
                        "[AntigravityBridge] UpdateConversationAnnotations warning for %s: %s",
                        cascade_id,
                        ann_err,
                    )

                outcome = DELIVERY_DELIVERED
                if has_prompt and initial_prompt is not None:
                    outcome = self._send_message_once(
                        None, None, cascade_id, initial_prompt, effective_msg_id
                    )
                else:
                    notify_gateway_cascade_touch(cascade_id)

                self.set_pinned_cascade(cascade_id, title)
                logger.info(
                    "[AntigravityBridge] Created new cascade via Gateway: %s (%s, outcome=%s)",
                    cascade_id,
                    title,
                    outcome,
                )
                return cascade_id, title, outcome
            except Exception as gw_err:
                self.invalidate_gateway_status_cache()
                err_state = classify_gateway_delivery_error(gw_err)
                if err_state != DELIVERY_NOT_DELIVERED:
                    self._record_pending_unknown_delivery("__start_cascade__", effective_msg_id, str(gw_err))
                    logger.warning(
                        "[AntigravityBridge] Gateway StartCascade outcome UNKNOWN (%s); suppressing direct/Hermes fallback to avoid duplicate session.",
                        gw_err,
                    )
                    return None, title, DELIVERY_UNKNOWN
                logger.warning(
                    "[AntigravityBridge] Gateway StartCascade definitely not delivered (%s), trying direct fallback.",
                    gw_err,
                )

        # 方案 B: 直连 language_server 兜底（仅当网关未开启或明确连接前未投递时才允许执行）
        if not port or not token:
            upstream = self.get_upstream_info()
            if upstream:
                port, token = upstream

        if not port or not token:
            logger.error("[AntigravityBridge] No available upstream connection for StartCascade")
            return None, "", DELIVERY_NOT_DELIVERED

        try:
            direct_url = f"https://127.0.0.1:{port}/exa.language_server_pb.LanguageServerService/StartCascade"
            headers = {
                "Content-Type": "application/json",
                "Connect-Protocol-Version": "1",
                "x-codeium-csrf-token": token,
            }
            req = urllib.request.Request(
                direct_url,
                data=json.dumps(start_payload).encode("utf-8"),
                headers={**headers, "X-Client-Message-Id": effective_msg_id},
                method="POST",
            )
            with urllib.request.urlopen(req, context=_ssl_ctx, timeout=6.0) as resp:
                cascade_id = _read_rpc_success(resp, start=True)["cascadeId"]

            try:
                ann_url = f"https://127.0.0.1:{port}/exa.language_server_pb.LanguageServerService/UpdateConversationAnnotations"
                ann_payload = {
                    "cascadeId": cascade_id,
                    "annotations": {
                        "title": title,
                        "lastUserViewTime": now_iso,
                    },
                }
                ann_req = urllib.request.Request(
                    ann_url,
                    data=json.dumps(ann_payload).encode("utf-8"),
                    headers=headers,
                    method="POST",
                )
                with urllib.request.urlopen(ann_req, context=_ssl_ctx, timeout=3.0):
                    pass
            except Exception as ann_err:
                logger.debug("Direct UpdateConversationAnnotations warning: %s", ann_err)

            outcome = DELIVERY_DELIVERED
            if has_prompt and initial_prompt is not None:
                outcome = self._send_message_direct(port, token, cascade_id, initial_prompt, effective_msg_id)
            else:
                notify_gateway_cascade_touch(cascade_id)

            self.set_pinned_cascade(cascade_id, title)
            logger.info("[AntigravityBridge] Created new cascade via Direct upstream: %s (%s)", cascade_id, title)
            return cascade_id, title, outcome
        except Exception as direct_err:
            state = classify_gateway_delivery_error(direct_err)
            if state != DELIVERY_NOT_DELIVERED:
                state = DELIVERY_UNKNOWN
                self._record_pending_unknown_delivery("__start_cascade__", effective_msg_id, str(direct_err), direct=True)
            logger.error("[AntigravityBridge] Direct StartCascade failed (state=%s): %s", state, direct_err)
            return None, "", state

    def _build_message_payload(self, cascade_id: str, text: str) -> bytes:
        model_enum = get_default_model()
        payload = {
            "cascadeId": cascade_id,
            "items": [{"text": text}],
            "cascadeConfig": {
                "plannerConfig": {
                    "planModel": model_enum,
                    "requestedModel": {
                        "model": model_enum,
                    },
                }
            },
        }
        return json.dumps(payload).encode("utf-8")

    def _send_message_direct(
        self,
        port: Optional[int],
        token: Optional[str],
        cascade_id: str,
        text: str,
        effective_msg_id: str,
    ) -> str:
        if not port or not token:
            upstream = self.get_upstream_info()
            if upstream:
                port, token = upstream

        if not port or not token:
            logger.error("[AntigravityBridge] No available upstream connection for SendUserCascadeMessage")
            return DELIVERY_NOT_DELIVERED

        url = f"https://127.0.0.1:{port}/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage"
        headers = {
            "Content-Type": "application/json",
            "Connect-Protocol-Version": "1",
            "x-codeium-csrf-token": token,
            "X-Client-Message-Id": effective_msg_id,
        }
        req = urllib.request.Request(
            url,
            data=self._build_message_payload(cascade_id, text),
            headers=headers,
            method="POST",
        )
        try:
            with urllib.request.urlopen(req, context=_ssl_ctx, timeout=6.0) as resp:
                _read_rpc_success(resp)
            notify_gateway_cascade_touch(cascade_id)
            logger.info("[AntigravityBridge] Sent message to %s via Direct upstream", cascade_id)
            return DELIVERY_DELIVERED
        except Exception as e:
            state = classify_gateway_delivery_error(e)
            if state == DELIVERY_UNKNOWN:
                self._record_pending_unknown_delivery(cascade_id, effective_msg_id, str(e), direct=True)
            logger.error(
                "Failed to send message to cascade %s via Direct upstream (state=%s): %s",
                cascade_id,
                state,
                e,
            )
            return state

    def send_message_with_outcome(
        self,
        port: Optional[int] = None,
        token: Optional[str] = None,
        cascade_id: str = "",
        text: str = "",
        client_msg_id: Optional[str] = None,
    ) -> str:
        """发送消息到指定的 Cascade 会话并返回三态投递结果:
        - DELIVERY_DELIVERED: 网关（含只读回执确认）或（网关明确未转发时的）直连已确认成功；
        - DELIVERY_UNKNOWN: 请求已发往网关但结果未知（严禁二次 POST 或换通道直连/退回 Hermes，保留有界待核记录）；
        - DELIVERY_NOT_DELIVERED: 连接前明确拒绝或网关明确声明 not_forwarded，且直连兜底也未能投递（安全放行 Hermes）。
        """
        if not cascade_id or not text.strip():
            return DELIVERY_NOT_DELIVERED

        mid = normalize_or_create_client_msg_id(client_msg_id)
        result = self._submit_once(
            mid, cascade_id, text,
            lambda: (cascade_id, "", self._send_message_once(port, token, cascade_id, text, mid)),
        )
        return result[2]

    def _send_message_once(
        self, port: Optional[int], token: Optional[str], cascade_id: str, text: str, effective_msg_id: str,
    ) -> str:
        # F07: 发包前先检查本地未决表（完整目标 + client_msg_id）。
        # 若已有未知投递记录：网关可达时仅做只读回执查询（绝不重发 POST），网关不可达或回执仍未知时保留记录并阻断直连！
        if self._has_pending_unknown_delivery(cascade_id, effective_msg_id):
            if self.is_gateway_available():
                admin_tok = get_admin_token()
                resolved = self._resolve_via_delivery_receipt(
                    cascade_id, effective_msg_id, admin_tok, "pending_unknown_recheck"
                )
                if resolved != DELIVERY_NOT_DELIVERED:
                    return resolved
            else:
                logger.error(
                    "[AntigravityBridge] Pending unknown delivery exists for cascade=%s client_msg_id=%s while gateway is unavailable; "
                    "preserving pending record and blocking direct fallback.",
                    cascade_id,
                    effective_msg_id,
                )
                return DELIVERY_UNKNOWN

        payload_bytes = self._build_message_payload(cascade_id, text)

        # 方案 A: 优先通过 Mobile Gateway 发送（携带稳定 X-Client-Message-Id，每次提交最多发起 1 次 POST）
        if self.is_gateway_available():
            admin_tok = get_admin_token()
            gw_headers = {
                "Content-Type": "application/json",
                "Connect-Protocol-Version": "1",
                "X-Client-Message-Id": effective_msg_id,
            }
            if admin_tok:
                gw_headers["Authorization"] = f"Bearer {admin_tok}"

            gw_url = f"{GATEWAY_API_URL}/SendUserCascadeMessage"

            def post_to_gateway() -> Tuple[int, str]:
                req = urllib.request.Request(
                    gw_url,
                    data=payload_bytes,
                    headers=gw_headers,
                    method="POST",
                )
                with urllib.request.urlopen(req, timeout=6.0) as resp:
                    hdrs = getattr(resp, "headers", None)
                    if hdrs is None:
                        hdrs = getattr(resp, "hdrs", None)
                    send_status = _extract_send_status_from_headers(hdrs)
                    if send_status in ("accepted", "replayed_accepted", "delivered", ""):
                        _read_rpc_success(resp)
                    return int(resp.status), send_status

            try:
                http_status, resp_send_status = post_to_gateway()
                if 200 <= http_status < 300:
                    if resp_send_status in ("accepted", "replayed_accepted", "delivered", ""):
                        self._clear_pending_unknown_delivery(cascade_id, effective_msg_id)
                        notify_gateway_cascade_touch(cascade_id)
                        logger.info(
                            "[AntigravityBridge] Sent message to %s via Gateway (client_msg_id=%s, send_status=%s)",
                            cascade_id,
                            effective_msg_id,
                            resp_send_status or "2xx",
                        )
                        return DELIVERY_DELIVERED

                    if resp_send_status == "superseded":
                        self._clear_pending_unknown_delivery(cascade_id, effective_msg_id)
                        logger.info(
                            "[AntigravityBridge] Gateway certified message %s for %s as superseded; "
                            "not reporting delivered and skipping direct fallback.",
                            effective_msg_id,
                            cascade_id,
                        )
                        return DELIVERY_SUPERSEDED

                    if resp_send_status == "not_forwarded":
                        self._clear_pending_unknown_delivery(cascade_id, effective_msg_id)
                        logger.warning(
                            "[AntigravityBridge] Gateway 2xx response explicitly marked not_forwarded for %s (client_msg_id=%s); "
                            "allowing safe direct fallback.",
                            cascade_id,
                            effective_msg_id,
                        )
                    else:
                        logger.warning(
                            "[AntigravityBridge] Gateway 2xx carried non-final X-Mgy-Send-Status=%r for cascade=%s client_msg_id=%s; "
                            "tracing read-only /gateway/delivery-receipt.",
                            resp_send_status,
                            cascade_id,
                            effective_msg_id,
                        )
                        resolved = self._resolve_via_delivery_receipt(
                            cascade_id,
                            effective_msg_id,
                            admin_tok,
                            f"HTTP {http_status} X-Mgy-Send-Status={resp_send_status}",
                        )
                        if resolved != DELIVERY_NOT_DELIVERED:
                            return resolved
            except Exception as gw_err:
                self.invalidate_gateway_status_cache()
                state = classify_gateway_delivery_error(gw_err)
                if state == DELIVERY_DELIVERED:
                    self._clear_pending_unknown_delivery(cascade_id, effective_msg_id)
                    notify_gateway_cascade_touch(cascade_id)
                    logger.info(
                        "[AntigravityBridge] Gateway response header confirmed delivery for %s (client_msg_id=%s)",
                        cascade_id,
                        effective_msg_id,
                    )
                    return DELIVERY_DELIVERED

                if state == DELIVERY_SUPERSEDED:
                    self._clear_pending_unknown_delivery(cascade_id, effective_msg_id)
                    logger.info(
                        "[AntigravityBridge] Gateway error response certified superseded for %s (client_msg_id=%s); skipping direct fallback.",
                        cascade_id,
                        effective_msg_id,
                    )
                    return DELIVERY_SUPERSEDED

                if state == DELIVERY_UNKNOWN:
                    logger.warning(
                        "[AntigravityBridge] Gateway SendUserCascadeMessage outcome UNKNOWN (%s) for cascade=%s client_msg_id=%s; "
                        "querying read-only /gateway/delivery-receipt without re-POSTing (direct/Hermes fallback suppressed).",
                        gw_err,
                        cascade_id,
                        effective_msg_id,
                    )
                    resolved = self._resolve_via_delivery_receipt(
                        cascade_id, effective_msg_id, admin_tok, str(gw_err)
                    )
                    if resolved != DELIVERY_NOT_DELIVERED:
                        return resolved
                else:
                    logger.warning(
                        "[AntigravityBridge] Gateway SendUserCascadeMessage definitely not delivered (%s), trying direct fallback.",
                        gw_err,
                    )

        # 方案 B: 直连 language_server 兜底（仅在网关不可用、连接前明确未投递或网关回执明确声明 not_forwarded 时执行）
        return self._send_message_direct(port, token, cascade_id, text, effective_msg_id)

    def send_message(
        self,
        port: Optional[int] = None,
        token: Optional[str] = None,
        cascade_id: str = "",
        text: str = "",
        client_msg_id: Optional[str] = None,
    ) -> bool:
        """发送消息到指定的 Cascade 会话（布尔兼容封装）."""
        return self.send_message_with_outcome(port, token, cascade_id, text, client_msg_id) == DELIVERY_DELIVERED

    def feedback_new_cascade(self, title: str) -> None:
        """新建对话硬件反馈: 4 色交织流光 (2.0s) + 显式通知回显."""
        payload = {
            "segments": [
                {"mode": "color_flow", "duration_s": 0.5, "interval_ms": 60, "brightness": 255, "direction": "ltr", "window": 2, "color": {"r": 255, "g": 210, "b": 0}, "background": {"r": 255, "g": 20, "b": 20, "brightness": 180}},
                {"mode": "color_flow", "duration_s": 0.5, "interval_ms": 60, "brightness": 255, "direction": "ltr", "window": 2, "color": {"r": 0, "g": 220, "b": 60}, "background": {"r": 255, "g": 210, "b": 0, "brightness": 180}},
                {"mode": "color_flow", "duration_s": 0.5, "interval_ms": 60, "brightness": 255, "direction": "ltr", "window": 2, "color": {"r": 0, "g": 100, "b": 255}, "background": {"r": 0, "g": 220, "b": 60, "brightness": 180}},
                {"mode": "color_flow", "duration_s": 0.5, "interval_ms": 60, "brightness": 255, "direction": "ltr", "window": 2, "color": {"r": 255, "g": 20, "b": 20}, "background": {"r": 0, "g": 100, "b": 255, "brightness": 180}},
            ],
            "title": "Antigravity",
            "reason": f"✨ 新对话已开启: {title}",
            "repeat": False,
            "repeat_times": 1,
        }
        self._send_light(payload)

    def feedback_sent_to_cascade(self, title: str) -> None:
        """普通对讲发送反馈: 科技蔚蓝波浪 (1.0s) + 显式通知回显."""
        payload = {
            "segments": [
                {"mode": "wave", "duration_s": 1.0, "interval_ms": 70, "brightness": 255, "color": {"r": 0, "g": 130, "b": 255}, "background": {"r": 0, "g": 20, "b": 60, "brightness": 120}},
            ],
            "title": "Antigravity",
            "reason": f"📌 已发送至: {title}",
            "repeat": False,
            "repeat_times": 1,
        }
        self._send_light(payload)

    def feedback_error(self, message: str) -> None:
        """异常报警反馈: 红色爆闪 3 次."""
        payload = {
            "segments": [
                {"mode": "strobe", "duration_s": 1.0, "interval_ms": 100, "brightness": 255, "color": {"r": 255, "g": 0, "b": 0}},
            ],
            "title": "Antigravity",
            "reason": f"❌ {message}",
            "repeat": False,
            "repeat_times": 1,
        }
        self._send_light(payload)

    def _send_light(self, payload: dict[str, Any]) -> None:
        try:
            self.cli_runner.run_json(
                ["light", "+gateway", "light.send"],
                input_text=json.dumps(payload, ensure_ascii=False),
                timeout_seconds=5,
            )
        except Exception as e:
            logger.debug("Failed to send light feedback: %s", e)


_bridge = AntigravityBridge()


def get_hermes_session_title(session_id: Optional[str]) -> Optional[str]:
    """从 Hermes SQLite (state.db) 读取指定 session_id 的会话标题."""
    if not session_id:
        return None
    if not HERMES_STATE_DB.exists():
        return None
    try:
        with contextlib.closing(
            sqlite3.connect(f"file:{HERMES_STATE_DB}?mode=ro", uri=True, timeout=1.5)
        ) as conn:
            cursor = conn.cursor()
            cursor.execute(
                "SELECT title FROM sessions WHERE id = ? AND title IS NOT NULL AND title != ''",
                (session_id,),
            )
            row = cursor.fetchone()
            if row and row[0]:
                return str(row[0]).strip()

            cursor.execute(
                "SELECT title FROM sessions WHERE parent_session_id = ? AND title IS NOT NULL AND title != '' ORDER BY started_at DESC LIMIT 1",
                (session_id,),
            )
            row = cursor.fetchone()
            if row and row[0]:
                return str(row[0]).strip()
    except Exception as e:
        logger.debug("[AntigravityBridge] Failed to query session title for %s: %s", session_id, e)
    return None


def is_antigravity_session(title: Optional[str]) -> bool:
    """判定会话标题是否为用户指定的 Antigravity 专属通道 (标题包含'反重力'或'antigravity')."""
    if not title:
        return False
    normalized = title.strip().lower()
    return "反重力" in normalized or "antigravity" in normalized


async def _emit_adapter_completion(adapter: Any, message: Any, reply_text: str) -> None:
    if not adapter or not getattr(message, "chat_id", None):
        return
    try:
        await adapter.send(message.chat_id, reply_text)
        msg_id = getattr(message, "message_id", None)
        await adapter._send_event(
            message.chat_id,
            "run.complete",
            "success",
            {"messageId": msg_id, "runId": msg_id, "outcome": "success"},
        )
    except Exception as resp_err:
        logger.debug("Failed to emit adapter confirmation: %s", resp_err)


async def dispatch_to_antigravity(message: Any, adapter: Any = None) -> bool:
    """尝试将 YoooClaw 消息拦截并直连注入 Antigravity（事件循环零同步阻塞 I/O）.

    返回值:
    - True: 命中反重力专属会话并已投递或处于网关已受理 UNKNOWN 状态（阻断 Hermes 重复处理）；
    - False: 未命中反重力会话，或连接前明确未投递，安全放行给 Hermes 兜底。
    """
    client_msg_id = normalize_or_create_client_msg_id(getattr(message, "message_id", None))
    # Before title lookup, availability probes, cursor selection and Hermes fallback.
    # These can all change between two deliveries of the same app message.
    if _bridge._already_handled(client_msg_id):
        await _emit_adapter_completion(adapter, message, "该消息已处理或仍在确认中，未重复投递。")
        return True
    try:
        handled = await _dispatch_once(message, adapter, client_msg_id)
    except Exception as err:
        if _bridge._already_handled(client_msg_id):
            raise AntigravityDeliveryUnknownError("delivery already started") from err
        raise
    return handled or _bridge._already_handled(client_msg_id)


async def _dispatch_once(message: Any, adapter: Any, client_msg_id: str) -> bool:
    raw_text = getattr(message, "text", "") or ""
    text = raw_text.strip()
    if not text:
        return False

    session_id = getattr(message, "target_session_id", None) or getattr(message, "chat_id", None)
    session_title = await _run_bridge_io(get_hermes_session_title, session_id)

    # 核心分流开关: 只有会话标题明确包含 "反重力" 或 "antigravity" 时才执行截流！
    if not is_antigravity_session(session_title):
        logger.info(
            "[AntigravityBridge] Bypass: session '%s' (title: %r) is not an Antigravity channel. Letting Hermes handle it.",
            session_id,
            session_title,
        )
        return False

    logger.info(
        "[AntigravityBridge] Intercepting message for Antigravity session '%s' (title: %r, chars=%d)",
        session_id,
        session_title,
        len(text),
    )

    # 检查通路是否就绪 (优先 Gateway 单飞探活，离线时线程池兜底探测 Direct upstream)
    gateway_ok = await _bridge.async_is_gateway_available()
    if not gateway_ok:
        upstream_info = await _run_bridge_io(_bridge.get_upstream_info)
        if not upstream_info:
            logger.warning("[AntigravityBridge] Neither Antigravity gateway nor language_server is available, falling back to Hermes.")
            await _run_bridge_io(_bridge.feedback_error, "反重力服务未连接")
            return False

    # 关键词判定: 是否为“新建对话”
    match = NEW_CASCADE_PATTERN.match(text)
    if match:
        prompt = match.group(1).strip()
        logger.info("[AntigravityBridge] Detected NEW cascade command in Antigravity session. prompt_len=%d", len(prompt))

        cascade_id, title, outcome = await _run_bridge_io(
            _bridge.create_new_cascade_with_outcome, None, None, prompt, client_msg_id
        )
        if cascade_id and outcome == DELIVERY_DELIVERED:
            await _run_bridge_io(_bridge.feedback_new_cascade, title)
            logger.info("[AntigravityBridge] Successfully created cascade %s (title: %s)", cascade_id, title)
            await _emit_adapter_completion(
                adapter,
                message,
                f"✨ 已为您开启新反重力会话【{title}】\n\n已在后台开始执行，您可在反重力客户端查看实时进度。",
            )
            return True
        if outcome == DELIVERY_SUPERSEDED:
            logger.info(
                "[AntigravityBridge] New cascade initial prompt superseded (client_msg_id=%s); intercepting without Hermes fallback.",
                client_msg_id,
            )
            await _emit_adapter_completion(
                adapter,
                message,
                f"ℹ️ 新反重力会话【{title}】该条消息已被后续更新取代，无需重复投递。",
            )
            return True
        if outcome == DELIVERY_UNKNOWN:
            logger.warning(
                "[AntigravityBridge] New cascade delivery outcome UNKNOWN (client_msg_id=%s); intercepting to prevent Hermes duplicate.",
                client_msg_id,
            )
            await _emit_adapter_completion(
                adapter,
                message,
                f"⏳ 新反重力会话【{title}】请求已发出，网关仍在后台处理中（已拦截重复投递，请在反重力客户端确认进度）。",
            )
            return True

        await _run_bridge_io(_bridge.feedback_error, "新建反重力会话失败")
        return False

    # 普通发话: 路由到当前活跃的有效会话 (Follow-Me 跨端统一游标仲裁，线程池执行并复用短 TTL 状态缓存)
    cascade_id, title = await _run_bridge_io(_bridge.resolve_active_cascade)

    if not cascade_id:
        logger.info("[AntigravityBridge] No active cascade found, creating one on the fly.")
        cascade_id, title, outcome = await _run_bridge_io(
            _bridge.create_new_cascade_with_outcome, None, None, text, client_msg_id
        )
        if cascade_id and outcome == DELIVERY_DELIVERED:
            await _run_bridge_io(_bridge.feedback_new_cascade, title)
            await _emit_adapter_completion(
                adapter,
                message,
                f"✨ 已为您开启新反重力会话【{title}】\n\n已在后台开始执行，您可在反重力客户端查看实时进度。",
            )
            return True
        if outcome == DELIVERY_SUPERSEDED:
            await _emit_adapter_completion(
                adapter,
                message,
                f"ℹ️ 反重力会话【{title}】该条消息已被后续更新取代，无需重复投递。",
            )
            return True
        if outcome == DELIVERY_UNKNOWN:
            logger.warning(
                "[AntigravityBridge] On-the-fly cascade outcome UNKNOWN (client_msg_id=%s); intercepting to prevent Hermes duplicate.",
                client_msg_id,
            )
            await _emit_adapter_completion(
                adapter,
                message,
                f"⏳ 反重力会话【{title}】请求已提交网关后台处理，为避免重复回答已停止回退。",
            )
            return True
        return False

    logger.info("[AntigravityBridge] Routing to active cascade %s (title: %s)", cascade_id, title)
    outcome = await _run_bridge_io(
        _bridge.send_message_with_outcome, None, None, cascade_id, text, client_msg_id
    )
    if outcome == DELIVERY_DELIVERED:
        await _run_bridge_io(_bridge.feedback_sent_to_cascade, title)
        logger.info("[AntigravityBridge] Message delivered to cascade %s (%s)", cascade_id, title)
        await _emit_adapter_completion(
            adapter,
            message,
            f"📌 已投递至反重力会话【{title}】\n\n已在后台开始执行，您可在反重力客户端查看实时进度。",
        )
        return True

    if outcome == DELIVERY_SUPERSEDED:
        logger.info(
            "[AntigravityBridge] Message to cascade %s (%s) was superseded (client_msg_id=%s); intercepting without fallback.",
            cascade_id,
            title,
            client_msg_id,
        )
        await _emit_adapter_completion(
            adapter,
            message,
            f"ℹ️ 发往反重力会话【{title}】的该条消息已被更新提交取代，未重复投递。",
        )
        return True

    if outcome == DELIVERY_UNKNOWN:
        logger.warning(
            "[AntigravityBridge] Delivery to cascade %s (%s) remains UNKNOWN (client_msg_id=%s); "
            "intercepting without Hermes fallback to avoid duplicate answers.",
            cascade_id,
            title,
            client_msg_id,
        )
        await _emit_adapter_completion(
            adapter,
            message,
            f"⏳ 消息已提交至反重力会话【{title}】，网关响应超时仍在后台确认中；为防止重复投递已拦截备用通道。",
        )
        return True

    await _run_bridge_io(_bridge.feedback_error, "发送到反重力失败")
    logger.error("[AntigravityBridge] Definite delivery failure (NOT_DELIVERED), falling back to Hermes.")
    return False
