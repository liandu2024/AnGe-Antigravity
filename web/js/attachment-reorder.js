// AnGe-Gravity Shared — Attachment Drag-and-Drop Reordering Engine
// Single source of truth shared by AntiGravity Desktop Web ([data-mgy-att-group] /
// #mgy-draft-attachments-bar) and ChatGPT Workbench (#cx-attachments-bar [data-mgy-att-group]).
// - Mouse: drag starts immediately after 6px pointer travel OR 220ms press-and-hold.
// - Touch / Pen: 220ms long-press triggers drag (moving >8px before 220ms yields to native scrolling).
(() => {
  if (window.__MGY_DESKTOP_ATT_REORDER_INIT__) return;
  window.__MGY_DESKTOP_ATT_REORDER_INIT__ = true;

  const LONG_PRESS_MS = 220;
  const MOUSE_DRAG_START_PX = 6;
  const MOVE_CANCEL_PX = 8;
  const SWAP_COOLDOWN_MS = 75;
  const REMOVE_BTN_SELECTOR = [
    '[data-testid="input-attachment-remove"]',
    "[data-dr-rm-att]",
    ".mgy-dr-att-img-rm",
    ".mgy-dr-att-file-rm",
    ".cx-att-remove",
    'button[aria-label^="Remove "]',
    'button[aria-label*="移除"]',
    'button[aria-label*="删除"]',
    'button[aria-label*="刪除"]',
    'button[aria-label*="削除"]'
  ].join(", ");

  const groupRegistry = new Map(); // groupId -> { media, setSelectedMedia }

  function registerGroup(groupId, media, setSelectedMedia) {
    if (!groupId || typeof setSelectedMedia !== "function") return;
    groupRegistry.set(String(groupId), { media, setSelectedMedia });
  }

  function unregisterGroup(groupId, setSelectedMedia) {
    const key = String(groupId || "");
    const cur = groupRegistry.get(key);
    if (cur && (!setSelectedMedia || cur.setSelectedMedia === setSelectedMedia)) {
      groupRegistry.delete(key);
    }
  }

  window.__mgyRegisterAttachmentReorder = registerGroup;
  window.__mgyUnregisterAttachmentReorder = unregisterGroup;

  if (window.__mgyAttReorderPending instanceof Map) {
    for (const [gid, entry] of window.__mgyAttReorderPending.entries()) {
      if (entry) registerGroup(gid, entry.media, entry.setSelectedMedia);
    }
    window.__mgyAttReorderPending.clear();
  }

  function reorderNativeGroup(groupId, fromIdx, toIdx) {
    const entry = groupRegistry.get(String(groupId || ""));
    if (!entry || typeof entry.setSelectedMedia !== "function") return false;
    if (fromIdx === toIdx || fromIdx < 0 || toIdx < 0) return false;
    let moved = false;
    entry.setSelectedMedia((prev) => {
      const base = Array.isArray(prev) ? prev : (Array.isArray(entry.media) ? entry.media : null);
      if (!base || fromIdx >= base.length || toIdx >= base.length) return prev;
      const next = base.slice();
      const [item] = next.splice(fromIdx, 1);
      next.splice(toIdx, 0, item);
      moved = true;
      return next;
    });
    return moved;
  }

  function prefersReducedMotion() {
    return typeof window.matchMedia === "function" && window.matchMedia("(prefers-reduced-motion: reduce)").matches;
  }

  function ensureStyles() {
    if (document.getElementById("mgy-att-reorder-style")) return;
    const style = document.createElement("style");
    style.id = "mgy-att-reorder-style";
    style.textContent = `
      [data-mgy-att-group],
      .mgy-dr-att-strip [data-dr-att-id] {
        -webkit-touch-callout: none;
        user-select: none;
        -webkit-user-select: none;
        touch-action: manipulation;
      }
      .mgy-att-pressing {
        transform: scale(0.96) !important;
        transition: transform 120ms cubic-bezier(0.23, 1, 0.32, 1) !important;
      }
      [data-mgy-att-placeholder="1"] {
        opacity: 0.24 !important;
        transform: scale(0.94) !important;
        transition: opacity 140ms ease-out, transform 160ms cubic-bezier(0.23, 1, 0.32, 1) !important;
      }
      html.mgy-att-dragging,
      html.mgy-att-dragging * {
        cursor: grabbing !important;
        user-select: none !important;
        -webkit-user-select: none !important;
        -webkit-touch-callout: none !important;
      }
      .mgy-att-drag-ghost {
        position: fixed;
        left: 0;
        top: 0;
        margin: 0 !important;
        pointer-events: none !important;
        z-index: 2147483000;
        will-change: transform;
        box-shadow: 0 12px 28px rgba(0, 0, 0, 0.22), 0 2px 6px rgba(0, 0, 0, 0.12) !important;
        filter: saturate(1.04);
      }
      .mgy-att-drag-ghost button {
        pointer-events: none !important;
      }
      @media (prefers-reduced-motion: reduce) {
        .mgy-att-pressing,
        [data-mgy-att-placeholder="1"] {
          transition: opacity 120ms ease !important;
          transform: none !important;
        }
      }
    `;
    (document.head || document.documentElement).appendChild(style);
  }

  function queryGroupItems(mode, groupId, stripEl) {
    if (mode === "native") {
      const selector = `[data-mgy-att-group="${typeof CSS !== "undefined" && CSS && CSS.escape ? CSS.escape(groupId) : groupId.replace(/"/g, '\\"')}"]`;
      return Array.from(document.querySelectorAll(selector))
        .filter((el) => el.isConnected !== false && !(typeof el.closest === "function" && el.closest(".mgy-att-drag-ghost")))
        .sort((a, b) => Number(a.getAttribute("data-mgy-att-idx") || 0) - Number(b.getAttribute("data-mgy-att-idx") || 0));
    }
    const bar = (stripEl && stripEl.isConnected !== false) ? stripEl : document.querySelector("#mgy-draft-attachments-bar .mgy-dr-att-strip");
    if (!bar) return [];
    return Array.from(bar.querySelectorAll("[data-dr-att-id]"))
      .filter((el) => el.isConnected !== false && !(typeof el.closest === "function" && el.closest(".mgy-att-drag-ghost")));
  }

  function resolveItemTarget(target) {
    if (!target || typeof target.closest !== "function") return null;
    if (target.closest(REMOVE_BTN_SELECTOR)) return null;
    if (target.closest(".mgy-att-drag-ghost")) return null;

    const nativeItem = target.closest("[data-mgy-att-group]");
    if (nativeItem) {
      const groupId = nativeItem.getAttribute("data-mgy-att-group") || "";
      const idx = Number(nativeItem.getAttribute("data-mgy-att-idx"));
      if (groupId && Number.isInteger(idx) && idx >= 0 && groupRegistry.has(groupId)) {
        return { mode: "native", groupId, el: nativeItem, index: idx, stripEl: nativeItem.parentElement };
      }
    }

    const roamingItem = target.closest("#mgy-draft-attachments-bar .mgy-dr-att-strip [data-dr-att-id]");
    if (roamingItem && typeof window.__mgyReorderDraftAttachments === "function") {
      const attId = String(roamingItem.getAttribute("data-dr-att-id") || "").toLowerCase();
      const stripEl = roamingItem.closest(".mgy-dr-att-strip");
      const siblings = queryGroupItems("roaming", "", stripEl);
      const idx = siblings.indexOf(roamingItem);
      if (attId && idx >= 0) {
        return { mode: "roaming", groupId: "", attId, el: roamingItem, index: idx, stripEl };
      }
    }
    return null;
  }

  // Maps new index -> old index after splice(fromIdx, 1) + splice(toIdx, 0, moved)
  function mapNewIndexToOld(newIdx, fromIdx, toIdx) {
    if (newIdx === toIdx) return fromIdx;
    if (fromIdx < toIdx) {
      if (newIdx >= fromIdx && newIdx < toIdx) return newIdx + 1;
      return newIdx;
    }
    if (newIdx > toIdx && newIdx <= fromIdx) return newIdx - 1;
    return newIdx;
  }

  function findDropTargetIndex(items, currentIdx, clientX, clientY) {
    if (!items.length) return currentIdx;
    const rects = items.map((el) => el.getBoundingClientRect());

    // 1. Direct 2D hit test inside another item's bounding box (with center-cross hysteresis)
    for (let i = 0; i < rects.length; i++) {
      if (i === currentIdx) continue;
      const r = rects[i];
      if (clientX >= r.left - 3 && clientX <= r.right + 3 && clientY >= r.top - 4 && clientY <= r.bottom + 4) {
        const cx = r.left + r.width / 2;
        const curR = rects[currentIdx];
        const sameRow = curR && Math.abs((curR.top + curR.height / 2) - (r.top + r.height / 2)) < Math.max(curR.height, r.height) * 0.6;
        if (!sameRow) return i;
        if (i > currentIdx && clientX >= cx - Math.min(8, r.width * 0.15)) return i;
        if (i < currentIdx && clientX <= cx + Math.min(8, r.width * 0.15)) return i;
        return currentIdx;
      }
    }

    // 2. Fallback: nearest item on the row matching clientY (handles gaps and leading/trailing edges)
    let bestRowIdx = -1;
    let bestRowDistY = Infinity;
    for (let i = 0; i < rects.length; i++) {
      const r = rects[i];
      const cy = r.top + r.height / 2;
      const dy = Math.abs(clientY - cy);
      if (dy <= Math.max(r.height * 0.75, 24) && dy < bestRowDistY) {
        bestRowDistY = dy;
        bestRowIdx = i;
      }
    }
    if (bestRowIdx === -1) return currentIdx;

    const rowAnchorY = rects[bestRowIdx].top + rects[bestRowIdx].height / 2;
    const rowIndices = [];
    for (let i = 0; i < rects.length; i++) {
      const r = rects[i];
      if (Math.abs((r.top + r.height / 2) - rowAnchorY) <= Math.max(r.height * 0.65, 20)) {
        rowIndices.push(i);
      }
    }
    if (!rowIndices.length) return currentIdx;

    const firstIdx = rowIndices[0];
    const lastIdx = rowIndices[rowIndices.length - 1];
    if (clientX < rects[firstIdx].left) return firstIdx;
    if (clientX > rects[lastIdx].right) return lastIdx;

    let closest = currentIdx;
    let minDx = Infinity;
    for (const i of rowIndices) {
      const cx = rects[i].left + rects[i].width / 2;
      const dx = Math.abs(clientX - cx);
      if (dx < minDx) {
        minDx = dx;
        closest = i;
      }
    }
    return closest;
  }

  let pending = null; // { pointerId, pointerType, timer, startX, startY, curX, curY, info }
  let activeDrag = null; // { pointerId, mode, groupId, stripEl, origIdx, currentIdx, ghost, grabOffsetX, grabOffsetY, lastSwapAt, curX, curY }
  let suppressClickUntil = 0;

  function clearPending(keepTouchMove) {
    if (!pending) {
      if (!keepTouchMove && !activeDrag) unbindDragTouchMove();
      return;
    }
    if (pending.timer) clearTimeout(pending.timer);
    if (pending.info && pending.info.el && pending.info.el.classList) {
      pending.info.el.classList.remove("mgy-att-pressing");
    }
    pending = null;
    if (!keepTouchMove && !activeDrag) {
      unbindDragTouchMove();
    }
  }

  function applyPlaceholder(items, idx) {
    for (let i = 0; i < items.length; i++) {
      if (i === idx) {
        items[i].setAttribute("data-mgy-att-placeholder", "1");
      } else if (items[i].getAttribute("data-mgy-att-placeholder") === "1") {
        items[i].removeAttribute("data-mgy-att-placeholder");
      }
    }
  }

  function clearAllPlaceholders() {
    document.querySelectorAll('[data-mgy-att-placeholder="1"]').forEach((el) => {
      el.removeAttribute("data-mgy-att-placeholder");
    });
  }

  function animateFlip(items, beforeRects, fromIdx, toIdx) {
    if (prefersReducedMotion()) return;
    for (let newIdx = 0; newIdx < items.length; newIdx++) {
      if (newIdx === toIdx) continue;
      const oldIdx = mapNewIndexToOld(newIdx, fromIdx, toIdx);
      const before = beforeRects[oldIdx];
      if (!before) continue;
      const el = items[newIdx];
      const after = el.getBoundingClientRect();
      const dx = before.left - after.left;
      const dy = before.top - after.top;
      if (Math.abs(dx) < 0.5 && Math.abs(dy) < 0.5) continue;
      el.style.transition = "none";
      el.style.transform = `translate3d(${dx}px, ${dy}px, 0)`;
      void el.getBoundingClientRect();
      el.style.transition = "transform 180ms cubic-bezier(0.23, 1, 0.32, 1)";
      el.style.transform = "translate3d(0, 0, 0)";
      setTimeout(() => {
        if (el.isConnected !== false && el.getAttribute("data-mgy-att-placeholder") !== "1") {
          el.style.transition = "";
          el.style.transform = "";
        }
      }, 200);
    }
  }

  function updateGhostPosition(drag) {
    if (!drag || !drag.ghost) return;
    const x = drag.curX - drag.grabOffsetX;
    const y = drag.curY - drag.grabOffsetY;
    const scale = prefersReducedMotion() ? 1 : 1.07;
    drag.ghost.style.transform = `translate3d(${x}px, ${y}px, 0) scale(${scale})`;
  }

  let dragTouchMoveBound = false;

  function onActiveDragTouchMove(ev) {
    if (activeDrag) {
      if (ev.cancelable !== false) ev.preventDefault();
    } else if (!pending) {
      unbindDragTouchMove();
    }
  }

  // Bind non-passive touchmove only while touching an eligible attachment chip (pending or activeDrag)
  // so normal scrolling outside attachment thumbnails stays 100% compositor-driven while iOS WKWebView
  // still sees the listener before the long-press timer fires.
  function bindDragTouchMove() {
    if (dragTouchMoveBound) return;
    dragTouchMoveBound = true;
    document.addEventListener("touchmove", onActiveDragTouchMove, { passive: false, capture: true });
  }

  function unbindDragTouchMove() {
    if (!dragTouchMoveBound) return;
    dragTouchMoveBound = false;
    if (typeof document.removeEventListener === "function") {
      document.removeEventListener("touchmove", onActiveDragTouchMove, true);
    }
  }

  function startDragFromPending() {
    if (!pending) return;
    const { pointerId, curX, curY, info } = pending;
    const items = queryGroupItems(info.mode, info.groupId, info.stripEl);
    if (items.length < 2 || info.el.isConnected === false) {
      clearPending();
      return;
    }
    const currentIdx = items.indexOf(info.el);
    if (currentIdx < 0) {
      clearPending();
      return;
    }
    clearPending(true);
    ensureStyles();

    const rect = info.el.getBoundingClientRect();
    let ghost = null;
    if (typeof info.el.cloneNode === "function") {
      ghost = info.el.cloneNode(true);
      if (ghost.classList) {
        ghost.classList.remove("mgy-att-pressing");
        ghost.classList.add("mgy-att-drag-ghost");
      }
      if (typeof ghost.removeAttribute === "function") {
        ghost.removeAttribute("data-mgy-att-group");
        ghost.removeAttribute("data-mgy-att-idx");
        ghost.removeAttribute("data-dr-att-id");
        ghost.removeAttribute("data-testid");
      }
      if (typeof ghost.setAttribute === "function") {
        ghost.setAttribute("data-mgy-ai-ui", "1");
      }
      if (ghost.style) {
        ghost.style.width = `${rect.width}px`;
        ghost.style.height = `${rect.height}px`;
        ghost.style.transition = prefersReducedMotion() ? "none" : "box-shadow 140ms ease-out";
      }
      (document.body || document.documentElement).appendChild(ghost);
    }

    document.documentElement.classList.add("mgy-att-dragging");
    applyPlaceholder(items, currentIdx);

    activeDrag = {
      pointerId,
      mode: info.mode,
      groupId: info.groupId,
      stripEl: info.stripEl,
      origIdx: currentIdx,
      currentIdx,
      ghost,
      grabOffsetX: curX - rect.left,
      grabOffsetY: curY - rect.top,
      curX,
      curY,
      lastSwapAt: 0
    };
    bindDragTouchMove();
    updateGhostPosition(activeDrag);

    try {
      if (typeof navigator !== "undefined" && typeof navigator.vibrate === "function") {
        navigator.vibrate(10);
      }
    } catch (_) {}
  }

  function commitLiveSwap(drag, targetIdx) {
    const itemsBefore = queryGroupItems(drag.mode, drag.groupId, drag.stripEl);
    if (targetIdx < 0 || targetIdx >= itemsBefore.length || targetIdx === drag.currentIdx) return;
    const beforeRects = itemsBefore.map((el) => el.getBoundingClientRect());
    const fromIdx = drag.currentIdx;

    let ok = false;
    if (drag.mode === "native") {
      ok = reorderNativeGroup(drag.groupId, fromIdx, targetIdx);
    } else if (drag.mode === "roaming" && typeof window.__mgyReorderDraftAttachments === "function") {
      const fromId = String(itemsBefore[fromIdx].getAttribute("data-dr-att-id") || "").toLowerCase();
      const toId = String(itemsBefore[targetIdx].getAttribute("data-dr-att-id") || "").toLowerCase();
      if (fromId && toId && fromId !== toId) {
        ok = !!window.__mgyReorderDraftAttachments(fromId, toId);
      }
    }
    if (!ok) return;

    drag.currentIdx = targetIdx;
    drag.lastSwapAt = Date.now();

    try {
      if (typeof navigator !== "undefined" && typeof navigator.vibrate === "function") {
        navigator.vibrate(6);
      }
    } catch (_) {}

    const raf = typeof requestAnimationFrame === "function" ? requestAnimationFrame : (cb) => setTimeout(cb, 0);
    raf(() => {
      if (!activeDrag || activeDrag !== drag) return;
      const itemsAfter = queryGroupItems(drag.mode, drag.groupId, drag.stripEl);
      applyPlaceholder(itemsAfter, drag.currentIdx);
      animateFlip(itemsAfter, beforeRects, fromIdx, targetIdx);
    });
  }

  function finishDrag(revert) {
    if (!activeDrag) {
      unbindDragTouchMove();
      return;
    }
    const drag = activeDrag;
    activeDrag = null;
    unbindDragTouchMove();
    suppressClickUntil = Date.now() + 300;

    if (revert && drag.currentIdx !== drag.origIdx) {
      if (drag.mode === "native") {
        reorderNativeGroup(drag.groupId, drag.currentIdx, drag.origIdx);
      } else if (drag.mode === "roaming" && typeof window.__mgyReorderDraftAttachments === "function") {
        const items = queryGroupItems(drag.mode, drag.groupId, drag.stripEl);
        const curEl = items[drag.currentIdx];
        const origEl = items[drag.origIdx];
        if (curEl && origEl) {
          window.__mgyReorderDraftAttachments(
            String(curEl.getAttribute("data-dr-att-id") || "").toLowerCase(),
            String(origEl.getAttribute("data-dr-att-id") || "").toLowerCase()
          );
        }
      }
      drag.currentIdx = drag.origIdx;
    }

    document.documentElement.classList.remove("mgy-att-dragging");

    const settledIdx = drag.currentIdx;
    const settledChanged = !revert && drag.currentIdx !== drag.origIdx;
    const ghost = drag.ghost;

    const cleanupGhost = () => {
      if (ghost && ghost.parentNode) ghost.remove();
      clearAllPlaceholders();
    };

    const itemsNow = queryGroupItems(drag.mode, drag.groupId, drag.stripEl);
    const targetEl = itemsNow[settledIdx];
    if (ghost && targetEl && targetEl.isConnected !== false && !prefersReducedMotion()) {
      const targetRect = targetEl.getBoundingClientRect();
      ghost.style.transition = "transform 160ms cubic-bezier(0.23, 1, 0.32, 1), box-shadow 160ms ease-out";
      ghost.style.boxShadow = "0 1px 4px rgba(0, 0, 0, 0.1)";
      ghost.style.transform = `translate3d(${targetRect.left}px, ${targetRect.top}px, 0) scale(1)`;
      setTimeout(cleanupGhost, 170);
    } else {
      cleanupGhost();
    }

    if (settledChanged && drag.mode === "native") {
      const raf = typeof requestAnimationFrame === "function" ? requestAnimationFrame : (cb) => setTimeout(cb, 0);
      raf(() => {
        try {
          if (typeof CustomEvent === "function" && typeof window.dispatchEvent === "function") {
            window.dispatchEvent(new CustomEvent("mgy:native-attachments-reordered", {
              detail: { groupId: drag.groupId, fromIdx: drag.origIdx, toIdx: settledIdx }
            }));
          }
        } catch (_) {}
      });
    }
  }

  document.addEventListener("pointerdown", (ev) => {
    if (!ev || ev.isPrimary === false) return;
    if (ev.pointerType === "mouse" && ev.button !== 0) return;
    if (activeDrag) return;
    const info = resolveItemTarget(ev.target);
    if (!info) return;
    const items = queryGroupItems(info.mode, info.groupId, info.stripEl);
    if (items.length < 2) return;

    ensureStyles();
    clearPending();
    if (info.el && info.el.classList) info.el.classList.add("mgy-att-pressing");
    pending = {
      pointerId: ev.pointerId,
      pointerType: ev.pointerType || "mouse",
      startX: ev.clientX,
      startY: ev.clientY,
      curX: ev.clientX,
      curY: ev.clientY,
      info,
      timer: setTimeout(startDragFromPending, LONG_PRESS_MS)
    };
    bindDragTouchMove();
  }, true);

  window.addEventListener("pointermove", (ev) => {
    if (pending && ev.pointerId === pending.pointerId) {
      pending.curX = ev.clientX;
      pending.curY = ev.clientY;
      const dist = Math.hypot(ev.clientX - pending.startX, ev.clientY - pending.startY);
      if (pending.pointerType === "mouse") {
        if (dist >= MOUSE_DRAG_START_PX) {
          startDragFromPending();
        }
      } else if (dist > MOVE_CANCEL_PX) {
        clearPending();
      }
      return;
    }
    if (!activeDrag || ev.pointerId !== activeDrag.pointerId) return;
    activeDrag.curX = ev.clientX;
    activeDrag.curY = ev.clientY;
    updateGhostPosition(activeDrag);

    if (Date.now() - activeDrag.lastSwapAt < SWAP_COOLDOWN_MS) return;
    const items = queryGroupItems(activeDrag.mode, activeDrag.groupId, activeDrag.stripEl);
    if (items.length < 2) return;
    const targetIdx = findDropTargetIndex(items, activeDrag.currentIdx, ev.clientX, ev.clientY);
    if (targetIdx !== activeDrag.currentIdx) {
      commitLiveSwap(activeDrag, targetIdx);
    }
  }, true);

  window.addEventListener("pointerup", (ev) => {
    if (pending && ev.pointerId === pending.pointerId) {
      clearPending();
      return;
    }
    if (activeDrag && ev.pointerId === activeDrag.pointerId) {
      finishDrag(false);
    }
  }, true);

  window.addEventListener("pointercancel", (ev) => {
    if (pending && ev.pointerId === pending.pointerId) {
      clearPending();
      return;
    }
    if (activeDrag && ev.pointerId === activeDrag.pointerId) {
      finishDrag(false);
    }
  }, true);

  window.addEventListener("blur", () => {
    clearPending();
    if (activeDrag) finishDrag(false);
    else unbindDragTouchMove();
  });

  window.addEventListener("pagehide", () => {
    clearPending();
    if (activeDrag) finishDrag(false);
    else unbindDragTouchMove();
  });

  window.addEventListener("keydown", (ev) => {
    if (ev && ev.key === "Escape" && activeDrag) {
      ev.preventDefault();
      ev.stopPropagation();
      finishDrag(true);
    }
  }, true);

  // Suppress native HTML5 image dragstart & mobile long-press contextmenu on reorderable attachment chips
  document.addEventListener("dragstart", (ev) => {
    if (activeDrag || pending || (ev.target && ev.target.closest && (ev.target.closest("[data-mgy-att-group]") || ev.target.closest("#mgy-draft-attachments-bar .mgy-dr-att-strip [data-dr-att-id]")))) {
      ev.preventDefault();
    }
  }, true);

  document.addEventListener("contextmenu", (ev) => {
    if (activeDrag || pending) {
      ev.preventDefault();
      ev.stopPropagation();
    }
  }, true);

  // Suppress synthetic click immediately after a completed drag so lightbox preview doesn't accidentally open
  document.addEventListener("click", (ev) => {
    if (Date.now() < suppressClickUntil) {
      ev.preventDefault();
      ev.stopPropagation();
      if (typeof ev.stopImmediatePropagation === "function") {
        ev.stopImmediatePropagation();
      }
    }
  }, true);

  // Expose pure helpers for behavioral unit tests
  window.__MGY_ATT_REORDER_TEST_API__ = {
    registerGroup,
    unregisterGroup,
    reorderNativeGroup,
    findDropTargetIndex,
    mapNewIndexToOld
  };
})();
