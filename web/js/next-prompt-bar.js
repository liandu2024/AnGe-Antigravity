(function (global) {
  "use strict";

  var STYLE_ID = "mgy-next-prompt-bar-style";
  var REPLY_ICON_SVG =
    '<svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">' +
    '<polyline points="9 10 4 15 9 20"/><path d="M20 4v7a4 4 0 0 1-4 4H4"/></svg>';
  var CLOSE_ICON_SVG =
    '<svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">' +
    '<path d="M18 6 6 18"/><path d="m6 6 12 12"/></svg>';

  var LABELS = {
    "zh-Hans": { label: "建议下一步", dismissTip: "收起本轮建议" },
    "zh-Hant": { label: "後續建議", dismissTip: "收起建議" },
    en: { label: "Follow-up", dismissTip: "Dismiss suggestions" },
    ja: { label: "次の提案", dismissTip: "閉じる" },
    tr: { label: "Takip Önerisi", dismissTip: "Önerileri kapat" },
  };

  function getDoc() {
    return typeof document !== "undefined" && document ? document : null;
  }

  function escapeHTML(str) {
    return String(str == null ? "" : str)
      .replace(/&/g, "&amp;")
      .replace(/</g, "&lt;")
      .replace(/>/g, "&gt;")
      .replace(/"/g, "&quot;")
      .replace(/'/g, "&#39;");
  }

  function normalizeText(raw) {
    return String(raw == null ? "" : raw)
      .replace(/\u200b/g, "")
      .replace(/\r\n/g, "\n")
      .trim();
  }

  function resolveLabels(lang) {
    var l = String(lang || "").trim().toLowerCase();
    if (l.startsWith("en")) return LABELS.en;
    if (l.startsWith("ja")) return LABELS.ja;
    if (l.startsWith("tr")) return LABELS.tr;
    if (l === "zh-hant" || l === "zh-tw" || l === "zh-hk" || l === "zh-mo") return LABELS["zh-Hant"];
    return LABELS["zh-Hans"];
  }

  function dedupeSuggestions(list, maxCount) {
    var cap = typeof maxCount === "number" && maxCount > 0 ? maxCount : 3;
    if (!Array.isArray(list) || list.length === 0) return [];
    var out = [];
    var seen = new Set();
    for (var i = 0; i < list.length; i++) {
      var s = normalizeText(list[i]);
      if (!s) continue;
      var k = s.toLowerCase();
      if (seen.has(k)) continue;
      seen.add(k);
      out.push(s);
      if (out.length >= cap) break;
    }
    return out;
  }

  function ensureStyles() {
    var doc = getDoc();
    if (!doc || typeof doc.createElement !== "function") return;
    if (typeof doc.getElementById === "function" && doc.getElementById(STYLE_ID)) return;

    var style = doc.createElement("style");
    style.id = STYLE_ID;
    style.textContent = [
      ".mgy-next-prompt-bar {",
      "  width: 100%;",
      "  display: none;",
      "  align-items: center;",
      "  gap: 8px;",
      "  flex-wrap: wrap;",
      "  padding: 0 0 8px 0;",
      "  user-select: none;",
      "  -webkit-user-select: none;",
      "  font-family: var(--agy-font-sans, inherit);",
      "}",
      ".mgy-next-prompt-bar.mgy-np-centered {",
      "  max-width: max(30vw, var(--max-conversation-width, 48rem));",
      "  margin: 0 auto;",
      "}",
      ".mgy-next-prompt-label {",
      "  font-size: var(--mgy-fs-xs, calc(12px * var(--app-font-scale, 1)));",
      "  color: var(--mgy-ink-3, var(--muted-foreground, #71717a));",
      "  margin-right: 2px;",
      "  white-space: nowrap;",
      "}",
      ".mgy-sug-chip {",
      "  display: inline-flex;",
      "  align-items: center;",
      "  max-width: 100%;",
      "  min-height: calc(26px * var(--app-font-scale, 1));",
      "  border-radius: var(--agy-radius-field, 18px);",
      "  border: 1px solid var(--mgy-border, var(--border, #e4e4e7));",
      "  background: var(--mgy-surface, var(--card, #ffffff));",
      "  color: var(--mgy-ink-2, var(--secondary-foreground, #3f3f46));",
      "  font-family: inherit;",
      "  font-size: var(--mgy-fs-sm, calc(13px * var(--app-font-scale, 1)));",
      "  overflow: hidden;",
      "  transition: background-color 120ms ease, color 120ms ease, border-color 120ms ease;",
      "}",
      ".mgy-sug-chip:hover {",
      "  background: var(--mgy-surface-hover, var(--sidebar-muted, rgba(24, 24, 27, 0.045)));",
      "  color: var(--mgy-ink, var(--foreground, #18181b));",
      "  border-color: color-mix(in srgb, var(--mgy-accent, var(--primary, #0f766e)) 40%, transparent);",
      "}",
      ".mgy-sug-send {",
      "  display: inline-flex;",
      "  align-items: center;",
      "  gap: 6px;",
      "  height: 100%;",
      "  padding: calc(3px * var(--app-font-scale, 1)) 10px;",
      "  background: transparent;",
      "  border: none;",
      "  color: inherit;",
      "  font-family: inherit;",
      "  font-size: inherit;",
      "  cursor: pointer;",
      "  max-width: 310px;",
      "}",
      ".mgy-sug-text {",
      "  overflow: hidden;",
      "  text-overflow: ellipsis;",
      "  white-space: nowrap;",
      "}",
      ".mgy-sug-ico {",
      "  display: inline-flex;",
      "  align-items: center;",
      "  justify-content: center;",
      "  flex-shrink: 0;",
      "}",
      ".mgy-sug-send svg {",
      "  flex-shrink: 0;",
      "  opacity: 0.72;",
      "  transition: opacity 120ms ease;",
      "}",
      ".mgy-sug-chip:hover .mgy-sug-send svg {",
      "  opacity: 1;",
      "}",
      ".mgy-sug-dismiss {",
      "  margin-left: auto;",
      "  background: transparent;",
      "  border: none;",
      "  border-radius: var(--agy-radius-field, 18px);",
      "  color: var(--mgy-ink-3, var(--muted-foreground, #71717a));",
      "  cursor: pointer;",
      "  padding: 3px;",
      "  display: inline-flex;",
      "  align-items: center;",
      "  justify-content: center;",
      "  transition: background-color 120ms ease, color 120ms ease;",
      "}",
      ".mgy-sug-dismiss:hover {",
      "  background: var(--mgy-surface-hover, var(--sidebar-muted, rgba(24, 24, 27, 0.045)));",
      "  color: var(--mgy-ink, var(--foreground, #18181b));",
      "}",
      "@media (max-width: 640px) {",
      "  .mgy-sug-send { max-width: 240px; }",
      "}",
    ].join("\n");
    var parent = doc.head || doc.documentElement || doc.body;
    if (parent && typeof parent.appendChild === "function") {
      parent.appendChild(style);
    }
  }

  function placeCaretAtEnd(el) {
    if (!el) return;
    try {
      if (el.tagName === "TEXTAREA" || el.tagName === "INPUT") {
        var len = String(el.value || "").length;
        if (typeof el.setSelectionRange === "function") {
          el.setSelectionRange(len, len);
        }
        return;
      }
      var sel = typeof global.getSelection === "function" ? global.getSelection() : null;
      var doc = getDoc();
      if (!sel || !doc || typeof doc.createRange !== "function") return;
      var range = doc.createRange();
      range.selectNodeContents(el);
      range.collapse(false);
      sel.removeAllRanges();
      sel.addRange(range);
    } catch (_) {}
  }

  function applyToTextarea(textarea, text) {
    if (!textarea) return false;
    var desired = normalizeText(text);
    if (!desired) return false;
    var current = normalizeText(textarea.value);
    if (current === desired) {
      try { textarea.focus({ preventScroll: true }); } catch (_) { try { textarea.focus(); } catch (__) {} }
      placeCaretAtEnd(textarea);
      return true;
    }
    try {
      var proto = typeof HTMLTextAreaElement !== "undefined" ? HTMLTextAreaElement.prototype : null;
      var desc = proto ? Object.getOwnPropertyDescriptor(proto, "value") : null;
      if (desc && typeof desc.set === "function") {
        desc.set.call(textarea, desired);
      } else {
        textarea.value = desired;
      }
    } catch (_) {
      textarea.value = desired;
    }
    try { textarea.focus({ preventScroll: true }); } catch (_) { try { textarea.focus(); } catch (__) {} }
    placeCaretAtEnd(textarea);
    try {
      var ev = typeof Event === "function" ? new Event("input", { bubbles: true }) : { type: "input", bubbles: true };
      if (typeof textarea.dispatchEvent === "function") {
        textarea.dispatchEvent(ev);
      }
    } catch (_) {}
    return true;
  }

  function selectAllEditable(editor) {
    var doc = getDoc();
    if (!editor || !doc) return;
    try {
      var sel = typeof global.getSelection === "function" ? global.getSelection() : null;
      if (sel && typeof doc.createRange === "function") {
        var range = doc.createRange();
        range.selectNodeContents(editor);
        sel.removeAllRanges();
        sel.addRange(range);
      }
    } catch (_) {}
    try {
      if (typeof doc.execCommand === "function") doc.execCommand("selectAll", false);
    } catch (_) {}
  }

  function applyToContentEditable(editor, text) {
    if (!editor) return false;
    var desired = normalizeText(text);
    if (!desired) return false;
    if (editor.tagName === "TEXTAREA" || editor.tagName === "INPUT") {
      return applyToTextarea(editor, desired);
    }

    // Idempotent guard: if editor already holds the exact same suggestion, only focus & place caret at end.
    var cur = normalizeText(editor.textContent);
    if (cur === desired) {
      try { editor.focus({ preventScroll: true }); } catch (_) { try { editor.focus(); } catch (__) {} }
      placeCaretAtEnd(editor);
      return true;
    }

    // Preferred path: reuse single-source Lexical atomic replacement from desktop_drafts_sync.js.
    if (typeof global.__mgySetComposerText === "function") {
      try {
        var applied = global.__mgySetComposerText(desired, { userInitiated: true, keepFocus: true, caretAtEnd: true });
        if (applied) {
          placeCaretAtEnd(editor);
          return true;
        }
      } catch (_) {}
    }

    // Single-path fallback (NEVER chain execCommand("insertText") with ClipboardEvent("paste")!):
    // Lexical handles beforeinput asynchronously and calls preventDefault(), making execCommand return false
    // even when Lexical ALREADY queued the insert. Chaining paste after execCommand causes double insertion.
    var doc = getDoc();
    try { editor.focus({ preventScroll: true }); } catch (_) { try { editor.focus(); } catch (__) {} }
    if (cur.length > 0) {
      selectAllEditable(editor);
      try {
        if (doc && typeof doc.execCommand === "function") doc.execCommand("delete", false);
      } catch (_) {}
      if (normalizeText(editor.textContent).length > 0) {
        selectAllEditable(editor);
      }
    }

    if (desired.includes("\n") && typeof DataTransfer !== "undefined" && typeof ClipboardEvent !== "undefined") {
      try {
        var dt = new DataTransfer();
        dt.setData("text/plain", desired);
        editor.dispatchEvent(
          new ClipboardEvent("paste", {
            clipboardData: dt,
            bubbles: true,
            cancelable: true,
          })
        );
        return true;
      } catch (_) {}
    }

    var sawBeforeInput = false;
    var onBeforeInput = function () {
      sawBeforeInput = true;
    };
    if (typeof editor.addEventListener === "function") {
      editor.addEventListener("beforeinput", onBeforeInput, true);
    }
    var ok = false;
    try {
      if (doc && typeof doc.execCommand === "function") {
        ok = Boolean(doc.execCommand("insertText", false, desired));
      }
    } catch (_) {
    } finally {
      if (typeof editor.removeEventListener === "function") {
        editor.removeEventListener("beforeinput", onBeforeInput, true);
      }
    }

    // Only fall back to a single beforeinput event if the browser/test harness did NOT fire beforeinput at all.
    if (!ok && !sawBeforeInput && normalizeText(editor.textContent) !== desired) {
      if (typeof InputEvent !== "undefined" && typeof editor.dispatchEvent === "function") {
        try {
          editor.dispatchEvent(
            new InputEvent("beforeinput", {
              inputType: "insertText",
              data: desired,
              bubbles: true,
              cancelable: true,
            })
          );
        } catch (_) {}
      } else if (typeof DataTransfer !== "undefined" && typeof ClipboardEvent !== "undefined" && typeof editor.dispatchEvent === "function") {
        try {
          var dt2 = new DataTransfer();
          dt2.setData("text/plain", desired);
          editor.dispatchEvent(
            new ClipboardEvent("paste", {
              clipboardData: dt2,
              bubbles: true,
              cancelable: true,
            })
          );
        } catch (_) {}
      }
    }
    return true;
  }

  function hide(barOrId) {
    var doc = getDoc();
    var bar = typeof barOrId === "string" ? (doc && typeof doc.getElementById === "function" ? doc.getElementById(barOrId) : null) : barOrId;
    if (!bar) return;
    if (bar.style) bar.style.display = "none";
    bar.textContent = "";
    if (bar.dataset) {
      bar.dataset.sugKey = "";
    } else if (typeof bar.setAttribute === "function") {
      bar.setAttribute("data-sug-key", "");
    }
  }

  function render(opts) {
    var cfg = opts || {};
    var doc = getDoc();
    if (!doc) return null;
    var mountParent = cfg.mountParent || null;
    var insertBefore = cfg.insertBefore || null;
    var barId = String(cfg.barId || "mgy-next-prompt-bar");
    if (!mountParent) return null;

    ensureStyles();

    var bar = typeof doc.getElementById === "function" ? doc.getElementById(barId) : null;
    if (!bar) {
      bar = doc.createElement("div");
      bar.id = barId;
      bar.className = "mgy-next-prompt-bar" + (cfg.centered ? " mgy-np-centered" : "");
      bar.setAttribute("data-mgy-ai-ui", "1");
      if (insertBefore && insertBefore.parentElement === mountParent) {
        mountParent.insertBefore(bar, insertBefore);
      } else {
        mountParent.appendChild(bar);
      }
    } else {
      if (bar.classList) {
        bar.classList.add("mgy-next-prompt-bar");
        bar.classList.toggle("mgy-np-centered", Boolean(cfg.centered));
      }
      if (insertBefore && insertBefore.parentElement === mountParent) {
        if (bar.parentElement !== mountParent || bar.nextElementSibling !== insertBefore) {
          mountParent.insertBefore(bar, insertBefore);
        }
      } else if (bar.parentElement !== mountParent) {
        mountParent.appendChild(bar);
      }
    }

    var sugs = dedupeSuggestions(cfg.suggestions, cfg.maxCount || 3);
    var scopeKey = String(cfg.scopeKey || "");
    var sugKey = scopeKey + "::" + sugs.join("|");
    var visible = cfg.visible !== false && sugs.length > 0 && cfg.dismissedKey !== sugKey;

    if (!visible) {
      var prevKey = (bar.dataset && bar.dataset.sugKey) || (typeof bar.getAttribute === "function" ? bar.getAttribute("data-sug-key") : "") || "";
      if ((bar.style && bar.style.display !== "none") || prevKey) {
        hide(bar);
      }
      return bar;
    }

    var labels = resolveLabels(cfg.lang);
    var labelText = String(cfg.labelText || labels.label);
    var dismissTip = String(cfg.dismissTip || labels.dismissTip);
    var renderKey = sugKey + "::" + labelText + "::" + dismissTip;

    var curRenderKey = (bar.dataset && bar.dataset.sugKey) || (typeof bar.getAttribute === "function" ? bar.getAttribute("data-sug-key") : "") || "";
    bar.__mgyOnSelect = typeof cfg.onSelect === "function" ? cfg.onSelect : null;
    bar.__mgyOnDismiss = typeof cfg.onDismiss === "function" ? cfg.onDismiss : null;
    bar.__mgySuggestions = sugs;
    bar.__mgySugKey = sugKey;

    if (curRenderKey === renderKey && bar.style && bar.style.display === "flex") {
      return bar;
    }

    if (bar.dataset) {
      bar.dataset.sugKey = renderKey;
    } else if (typeof bar.setAttribute === "function") {
      bar.setAttribute("data-sug-key", renderKey);
    }
    if (bar.style) bar.style.display = "flex";

    while (bar.firstChild) {
      bar.removeChild(bar.firstChild);
    }
    if (Array.isArray(bar.children) && bar.children.length > 0) {
      bar.children.length = 0;
    }

    var labelEl = doc.createElement("span");
    labelEl.className = "mgy-next-prompt-label";
    labelEl.textContent = labelText;
    bar.appendChild(labelEl);

    var lastPickAt = 0;
    var lastPickText = "";
    for (var i = 0; i < sugs.length; i++) {
      (function (idx, textItem) {
        var chip = doc.createElement("span");
        chip.className = "mgy-sug-chip";

        var btn = doc.createElement("button");
        btn.type = "button";
        btn.className = "mgy-sug-send";
        btn.setAttribute("data-sug-insert", String(idx));
        btn.setAttribute("data-mgy-tip", textItem);
        btn.setAttribute("aria-label", textItem);

        var textSpan = doc.createElement("span");
        textSpan.className = "mgy-sug-text";
        textSpan.textContent = textItem;

        var icoSpan = doc.createElement("span");
        icoSpan.className = "mgy-sug-ico";
        icoSpan.setAttribute("aria-hidden", "true");
        icoSpan.innerHTML = REPLY_ICON_SVG;

        btn.appendChild(textSpan);
        btn.appendChild(icoSpan);
        btn.addEventListener("click", function (ev) {
          if (ev && typeof ev.preventDefault === "function") ev.preventDefault();
          if (ev && typeof ev.stopPropagation === "function") ev.stopPropagation();
          var list = Array.isArray(bar.__mgySuggestions) ? bar.__mgySuggestions : sugs;
          var chosen = list[idx];
          if (!chosen) return;
          var now = Date.now();
          if (chosen === lastPickText && now - lastPickAt < 250) return;
          lastPickText = chosen;
          lastPickAt = now;
          if (typeof bar.__mgyOnSelect === "function") {
            bar.__mgyOnSelect(chosen);
          }
        });

        chip.appendChild(btn);
        bar.appendChild(chip);
      })(i, sugs[i]);
    }

    var dis = doc.createElement("button");
    dis.type = "button";
    dis.className = "mgy-sug-dismiss";
    dis.setAttribute("data-sug-dismiss", "");
    dis.setAttribute("data-mgy-tip", dismissTip);
    dis.setAttribute("aria-label", dismissTip);
    dis.innerHTML = CLOSE_ICON_SVG;
    dis.addEventListener("click", function (ev) {
      if (ev && typeof ev.preventDefault === "function") ev.preventDefault();
      if (ev && typeof ev.stopPropagation === "function") ev.stopPropagation();
      if (typeof bar.__mgyOnDismiss === "function") {
        bar.__mgyOnDismiss(bar.__mgySugKey || sugKey);
      }
    });
    bar.appendChild(dis);

    return bar;
  }

  global.AgyNextPromptBar = {
    STYLE_ID: STYLE_ID,
    REPLY_ICON_SVG: REPLY_ICON_SVG,
    CLOSE_ICON_SVG: CLOSE_ICON_SVG,
    dedupeSuggestions: dedupeSuggestions,
    resolveLabels: resolveLabels,
    ensureStyles: ensureStyles,
    render: render,
    hide: hide,
    applyToTextarea: applyToTextarea,
    applyToContentEditable: applyToContentEditable,
  };
})(typeof window !== "undefined" ? window : globalThis);
