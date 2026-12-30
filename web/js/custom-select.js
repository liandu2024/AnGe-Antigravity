(function (global) {
  "use strict";

  var STYLE_ID = "mgy-custom-select-style";
  var POPOVER_ID = "mgy-sc-select-popover";
  var SUBPOPOVER_ID = "mgy-sc-select-subpopover";
  var HOVER_BRIDGE_ID = "mgy-sc-select-hover-bridge";
  var SVG_NS = "http://www.w3.org/2000/svg";
  var GAP_PX = 6;
  var PAD_PX = 8;
  var CASCADE_MIN_VW = 640;
  var SUB_HIDE_DELAY_MS = 120;

  var activeState = null;

  function getDoc() {
    return typeof document !== "undefined" && document ? document : null;
  }

  function createSvgIcon(size, pathD, cls, strokeWidth) {
    var doc = getDoc();
    if (!doc) return null;
    var svg = typeof doc.createElementNS === "function"
      ? doc.createElementNS(SVG_NS, "svg")
      : doc.createElement("svg");
    svg.setAttribute("xmlns", SVG_NS);
    svg.setAttribute("width", String(size));
    svg.setAttribute("height", String(size));
    svg.setAttribute("viewBox", "0 0 24 24");
    svg.setAttribute("fill", "none");
    svg.setAttribute("stroke", "currentColor");
    svg.setAttribute("stroke-width", strokeWidth || "1.7");
    svg.setAttribute("stroke-linecap", "round");
    svg.setAttribute("stroke-linejoin", "round");
    svg.setAttribute("aria-hidden", "true");
    if (cls) svg.setAttribute("class", cls);
    var p = typeof doc.createElementNS === "function"
      ? doc.createElementNS(SVG_NS, "path")
      : doc.createElement("path");
    p.setAttribute("d", pathD);
    svg.appendChild(p);
    return svg;
  }

  function createSearchSvgIcon(size, cls) {
    var doc = getDoc();
    if (!doc) return null;
    var svg = typeof doc.createElementNS === "function"
      ? doc.createElementNS(SVG_NS, "svg")
      : doc.createElement("svg");
    svg.setAttribute("xmlns", SVG_NS);
    svg.setAttribute("width", String(size || 14));
    svg.setAttribute("height", String(size || 14));
    svg.setAttribute("viewBox", "0 0 24 24");
    svg.setAttribute("fill", "none");
    svg.setAttribute("stroke", "currentColor");
    svg.setAttribute("stroke-width", "1.75");
    svg.setAttribute("stroke-linecap", "round");
    svg.setAttribute("stroke-linejoin", "round");
    svg.setAttribute("aria-hidden", "true");
    if (cls) svg.setAttribute("class", cls);
    var circle = typeof doc.createElementNS === "function"
      ? doc.createElementNS(SVG_NS, "circle")
      : doc.createElement("circle");
    circle.setAttribute("cx", "11");
    circle.setAttribute("cy", "11");
    circle.setAttribute("r", "7");
    svg.appendChild(circle);
    var line = typeof doc.createElementNS === "function"
      ? doc.createElementNS(SVG_NS, "path")
      : doc.createElement("path");
    line.setAttribute("d", "M20 20l-3.8-3.8");
    svg.appendChild(line);
    return svg;
  }

  function ensureStyles() {
    var doc = getDoc();
    if (!doc || typeof doc.createElement !== "function") return;
    if (typeof doc.getElementById === "function" && doc.getElementById(STYLE_ID)) return;

    var style = doc.createElement("style");
    style.id = STYLE_ID;
    style.textContent = [
      "@keyframes mgySelectPopIn {",
      "  from { opacity: 0; transform: translateY(4px) scale(0.98); }",
      "  to { opacity: 1; transform: translateY(0) scale(1); }",
      "}",
      ".mgy-sc-select-trigger {",
      "  appearance: none;",
      "  -webkit-appearance: none;",
      "  min-height: 32px;",
      "  min-width: 96px;",
      "  padding: 5px 10px;",
      "  border-radius: var(--agy-radius-field, 18px);",
      "  border: 1px solid transparent;",
      "  background: var(--secondary, rgba(24, 24, 27, 0.045));",
      "  color: var(--secondary-foreground, #3f3f46);",
      "  font-family: var(--agy-font-sans, -apple-system, BlinkMacSystemFont, \"SF Pro Text\", \"PingFang SC\", \"Noto Sans SC\", sans-serif);",
      "  font-size: 13px;",
      "  line-height: 1.25;",
      "  font-weight: 500;",
      "  cursor: pointer;",
      "  box-sizing: border-box;",
      "  display: inline-flex;",
      "  align-items: center;",
      "  justify-content: space-between;",
      "  gap: 6px;",
      "  flex-shrink: 0;",
      "  transition: border-color 150ms cubic-bezier(0.16, 1, 0.3, 1), background-color 150ms cubic-bezier(0.16, 1, 0.3, 1), color 150ms cubic-bezier(0.16, 1, 0.3, 1), box-shadow 150ms cubic-bezier(0.16, 1, 0.3, 1);",
      "}",
      ".mgy-sc-select-trigger:hover:not(:disabled),",
      ".mgy-sc-select-trigger.is-open {",
      "  background: var(--sidebar-secondary, rgba(24, 24, 27, 0.068));",
      "  color: var(--foreground, #18181b);",
      "  border-color: var(--border, #e4e4e7);",
      "}",
      ".mgy-sc-select-trigger:disabled {",
      "  opacity: 0.44;",
      "  cursor: not-allowed;",
      "}",
      ".mgy-sc-select-label {",
      "  flex: 1 1 auto;",
      "  min-width: 0;",
      "  text-align: left;",
      "  white-space: nowrap;",
      "  overflow: hidden;",
      "  text-overflow: ellipsis;",
      "}",
      ".mgy-sc-select-label-suffix {",
      "  opacity: 0.68;",
      "  font-weight: 400;",
      "}",
      ".mgy-sc-select-chevron {",
      "  flex: 0 0 auto;",
      "  opacity: 0.72;",
      "  transition: transform 160ms cubic-bezier(0.16, 1, 0.3, 1);",
      "}",
      ".mgy-sc-select-trigger.is-open .mgy-sc-select-chevron {",
      "  transform: rotate(180deg);",
      "}",
      "#mgy-sc-select-popover,",
      "#mgy-sc-select-subpopover,",
      ".mgy-sc-select-panel {",
      "  position: fixed;",
      "  z-index: 100010;",
      "  box-sizing: border-box;",
      "  font-family: var(--agy-font-sans, -apple-system, BlinkMacSystemFont, \"SF Pro Text\", \"PingFang SC\", \"Noto Sans SC\", sans-serif);",
      "  background: var(--card, #ffffff);",
      "  color: var(--foreground, #18181b);",
      "  border: 1px solid var(--border, #e4e4e7);",
      "  border-radius: var(--agy-radius-card, 19px);",
      "  box-shadow: 0 12px 32px -8px rgba(0, 0, 0, 0.18), 0 4px 12px -4px rgba(0, 0, 0, 0.08);",
      "  padding: 8px;",
      "  min-width: 160px;",
      "  max-width: min(320px, calc(100vw - 16px));",
      "  max-height: calc(100dvh - 24px);",
      "  overflow: hidden;",
      "  display: flex;",
      "  flex-direction: column;",
      "  gap: 4px;",
      "  outline: none;",
      "  animation: mgySelectPopIn 140ms cubic-bezier(0.16, 1, 0.3, 1);",
      "}",
      "#mgy-sc-select-hover-bridge {",
      "  position: fixed;",
      "  z-index: 100010;",
      "  background: transparent;",
      "  pointer-events: auto;",
      "}",
      ".mgy-sc-select-options {",
      "  flex: 1 1 auto;",
      "  min-height: 0;",
      "  overflow-y: auto;",
      "  overflow-x: hidden;",
      "  -webkit-overflow-scrolling: touch;",
      "  scrollbar-width: thin !important;",
      "  scrollbar-color: rgba(24, 24, 27, 0.22) transparent !important;",
      "  display: flex;",
      "  flex-direction: column;",
      "  gap: 2px;",
      "}",
      ":root:has(> body.dark) .mgy-sc-select-options,",
      "html.dark .mgy-sc-select-options,",
      "html.dark-theme .mgy-sc-select-options,",
      "html.theme-dark .mgy-sc-select-options,",
      "body.dark .mgy-sc-select-options,",
      "body.dark-theme .mgy-sc-select-options,",
      "body.theme-dark .mgy-sc-select-options,",
      "html[style*=\"color-scheme: dark\"] .mgy-sc-select-options,",
      "html[style*=\"color-scheme:dark\"] .mgy-sc-select-options,",
      "[data-theme=\"dark\"] .mgy-sc-select-options {",
      "  scrollbar-color: rgba(148, 179, 218, 0.28) transparent !important;",
      "}",
      ".mgy-sc-select-options::-webkit-scrollbar {",
      "  display: block;",
      "  width: 6px;",
      "  height: 6px;",
      "}",
      ".mgy-sc-select-options::-webkit-scrollbar-track {",
      "  background: transparent;",
      "}",
      ".mgy-sc-select-options::-webkit-scrollbar-thumb {",
      "  background-color: rgba(24, 24, 27, 0.22);",
      "  border-radius: 9999px;",
      "}",
      ".mgy-sc-select-options::-webkit-scrollbar-thumb:hover {",
      "  background-color: rgba(24, 24, 27, 0.36);",
      "}",
      ":root:has(> body.dark) .mgy-sc-select-options::-webkit-scrollbar-thumb,",
      "html.dark .mgy-sc-select-options::-webkit-scrollbar-thumb,",
      "html.dark-theme .mgy-sc-select-options::-webkit-scrollbar-thumb,",
      "html.theme-dark .mgy-sc-select-options::-webkit-scrollbar-thumb,",
      "body.dark .mgy-sc-select-options::-webkit-scrollbar-thumb,",
      "body.dark-theme .mgy-sc-select-options::-webkit-scrollbar-thumb,",
      "body.theme-dark .mgy-sc-select-options::-webkit-scrollbar-thumb,",
      "html[style*=\"color-scheme: dark\"] .mgy-sc-select-options::-webkit-scrollbar-thumb,",
      "html[style*=\"color-scheme:dark\"] .mgy-sc-select-options::-webkit-scrollbar-thumb,",
      "[data-theme=\"dark\"] .mgy-sc-select-options::-webkit-scrollbar-thumb {",
      "  background-color: rgba(148, 179, 218, 0.28);",
      "}",
      ":root:has(> body.dark) .mgy-sc-select-options::-webkit-scrollbar-thumb:hover,",
      "html.dark .mgy-sc-select-options::-webkit-scrollbar-thumb:hover,",
      "html.dark-theme .mgy-sc-select-options::-webkit-scrollbar-thumb:hover,",
      "html.theme-dark .mgy-sc-select-options::-webkit-scrollbar-thumb:hover,",
      "body.dark .mgy-sc-select-options::-webkit-scrollbar-thumb:hover,",
      "body.dark-theme .mgy-sc-select-options::-webkit-scrollbar-thumb:hover,",
      "body.theme-dark .mgy-sc-select-options::-webkit-scrollbar-thumb:hover,",
      "html[style*=\"color-scheme: dark\"] .mgy-sc-select-options::-webkit-scrollbar-thumb:hover,",
      "html[style*=\"color-scheme:dark\"] .mgy-sc-select-options::-webkit-scrollbar-thumb:hover,",
      "[data-theme=\"dark\"] .mgy-sc-select-options::-webkit-scrollbar-thumb:hover {",
      "  background-color: rgba(148, 179, 218, 0.44);",
      "}",
      ".mgy-sc-select-search {",
      "  flex: 0 0 auto;",
      "  display: flex;",
      "  align-items: center;",
      "  gap: 8px;",
      "  padding: 4px 10px 8px;",
      "  border-bottom: 1px solid var(--border, #e4e4e7);",
      "  margin-bottom: 2px;",
      "}",
      ".mgy-sc-select-search-icon {",
      "  flex: 0 0 auto;",
      "  color: var(--muted-foreground, #5c5c66);",
      "}",
      "#mgy-sc-select-popover .mgy-sc-select-search-input,",
      ".mgy-sc-select-search-input {",
      "  appearance: none;",
      "  -webkit-appearance: none;",
      "  border: 0 !important;",
      "  outline: 0 !important;",
      "  outline-width: 0 !important;",
      "  outline-color: transparent !important;",
      "  box-shadow: none !important;",
      "  background: transparent !important;",
      "  color: inherit;",
      "  font-family: inherit;",
      "  font-size: 13px;",
      "  line-height: 1.35;",
      "  padding: 0;",
      "  margin: 0;",
      "  width: 100%;",
      "  min-width: 0;",
      "}",
      ".mgy-sc-select-search-input::placeholder {",
      "  color: var(--muted-foreground, #71717a);",
      "  opacity: 0.88;",
      "}",
      "#mgy-sc-select-popover .mgy-sc-select-search-input:focus,",
      "#mgy-sc-select-popover .mgy-sc-select-search-input:focus-visible,",
      ".mgy-sc-select-search-input:focus,",
      ".mgy-sc-select-search-input:focus-visible {",
      "  outline: 0 !important;",
      "  outline-width: 0 !important;",
      "  outline-color: transparent !important;",
      "  box-shadow: none !important;",
      "  border: 0 !important;",
      "}",
      "@media (pointer: coarse) {",
      "  .mgy-sc-select-panel .mgy-sc-select-search-input {",
      "    font-size: 16px;",
      "  }",
      "}",
      ".mgy-sc-select-empty {",
      "  padding: 12px 10px;",
      "  font-size: 12.5px;",
      "  color: var(--muted-foreground, #5c5c66);",
      "  text-align: center;",
      "  user-select: none;",
      "}",
      ".mgy-sc-select-header {",
      "  flex: 0 0 auto;",
      "  padding: 4px 10px 6px;",
      "  font-size: 12px;",
      "  font-weight: 600;",
      "  color: var(--muted-foreground, #5c5c66);",
      "  border-bottom: 1px solid var(--border, #e4e4e7);",
      "  margin-bottom: 2px;",
      "}",
      ".mgy-sc-select-header-row {",
      "  display: flex;",
      "  align-items: center;",
      "  gap: 6px;",
      "  min-width: 0;",
      "}",
      ".mgy-sc-select-back-btn {",
      "  appearance: none;",
      "  -webkit-appearance: none;",
      "  border: none;",
      "  margin: -2px 0 -2px -6px;",
      "  padding: 3px 7px;",
      "  border-radius: var(--agy-radius-field, 18px);",
      "  background: transparent;",
      "  color: var(--secondary-foreground, #3f3f46);",
      "  font-family: inherit;",
      "  font-size: 12px;",
      "  font-weight: 600;",
      "  line-height: 1.25;",
      "  cursor: pointer;",
      "  display: inline-flex;",
      "  align-items: center;",
      "  gap: 4px;",
      "  flex: 0 0 auto;",
      "  transition: background-color 120ms ease, color 120ms ease;",
      "}",
      ".mgy-sc-select-back-btn:hover,",
      ".mgy-sc-select-back-btn:focus-visible {",
      "  background: var(--sidebar-muted, rgba(24, 24, 27, 0.045));",
      "  color: var(--foreground, #18181b);",
      "  outline: none;",
      "}",
      ".mgy-sc-select-header-title {",
      "  flex: 1 1 auto;",
      "  min-width: 0;",
      "  overflow: hidden;",
      "  text-overflow: ellipsis;",
      "  white-space: nowrap;",
      "  font-size: 12px;",
      "  font-weight: 600;",
      "  color: var(--foreground, #18181b);",
      "}",
      ".mgy-sc-select-header-title.is-muted {",
      "  color: var(--muted-foreground, #5c5c66);",
      "}",
      ".mgy-sc-select-group {",
      "  padding: 6px 10px 2px;",
      "  font-size: 11.5px;",
      "  font-weight: 600;",
      "  letter-spacing: 0.01em;",
      "  color: var(--muted-foreground, #5c5c66);",
      "  user-select: none;",
      "}",
      ".mgy-sc-select-option {",
      "  appearance: none;",
      "  -webkit-appearance: none;",
      "  border: none;",
      "  margin: 0;",
      "  width: 100%;",
      "  min-height: 32px;",
      "  padding: 6px 10px;",
      "  border-radius: var(--agy-radius-field, 18px);",
      "  background: transparent;",
      "  color: inherit;",
      "  font-family: inherit;",
      "  font-size: 13px;",
      "  line-height: 1.3;",
      "  font-weight: 400;",
      "  text-align: left;",
      "  cursor: pointer;",
      "  box-sizing: border-box;",
      "  display: flex;",
      "  align-items: center;",
      "  justify-content: space-between;",
      "  gap: 8px;",
      "  transition: background-color 120ms ease, color 120ms ease;",
      "}",
      ".mgy-sc-select-option:hover:not(:disabled),",
      ".mgy-sc-select-option:focus-visible:not(:disabled),",
      ".mgy-sc-select-option.is-active:not(:disabled),",
      ".mgy-sc-select-option.is-submenu-open:not(:disabled) {",
      "  background: var(--sidebar-muted, rgba(24, 24, 27, 0.045));",
      "  outline: none;",
      "}",
      ".mgy-sc-select-option.is-selected {",
      "  background: var(--sidebar-secondary, rgba(24, 24, 27, 0.068));",
      "  color: var(--foreground, #18181b);",
      "  font-weight: 500;",
      "}",
      ".mgy-sc-select-option:disabled {",
      "  opacity: 0.45;",
      "  cursor: not-allowed;",
      "}",
      ".mgy-sc-select-opt-main {",
      "  flex: 1 1 auto;",
      "  min-width: 0;",
      "  display: flex;",
      "  flex-direction: column;",
      "  gap: 2px;",
      "}",
      ".mgy-sc-select-opt-row {",
      "  display: flex;",
      "  align-items: center;",
      "  gap: 6px;",
      "  min-width: 0;",
      "}",
      ".mgy-sc-select-opt-title {",
      "  overflow: hidden;",
      "  text-overflow: ellipsis;",
      "  white-space: nowrap;",
      "}",
      ".mgy-sc-select-subtitle {",
      "  font-size: 11.5px;",
      "  line-height: 1.3;",
      "  color: var(--muted-foreground, #5c5c66);",
      "  overflow: hidden;",
      "  text-overflow: ellipsis;",
      "  white-space: nowrap;",
      "}",
      ".mgy-sc-select-badge {",
      "  flex: 0 0 auto;",
      "  padding: 1px 6px;",
      "  border-radius: var(--agy-radius-micro, 8px);",
      "  background: rgba(15, 118, 110, 0.09);",
      "  color: var(--primary, #0f766e);",
      "  font-size: 11px;",
      "  font-weight: 500;",
      "  line-height: 1.35;",
      "}",
      ".mgy-sc-select-leading {",
      "  display: inline-flex;",
      "  align-items: center;",
      "  justify-content: center;",
      "  flex: 0 0 auto;",
      "  color: var(--muted-foreground, #5c5c66);",
      "}",
      ".mgy-sc-select-option.is-selected .mgy-sc-select-leading,",
      ".mgy-sc-select-option.is-submenu-open:not(:disabled) .mgy-sc-select-leading,",
      ".mgy-sc-select-option:hover:not(:disabled) .mgy-sc-select-leading {",
      "  color: inherit;",
      "}",
      ".mgy-sc-select-trailing {",
      "  display: inline-flex;",
      "  align-items: center;",
      "  gap: 6px;",
      "  flex: 0 0 auto;",
      "}",
      ".mgy-sc-select-footer {",
      "  flex: 0 0 auto;",
      "  margin-top: 2px;",
      "  padding-top: 4px;",
      "  border-top: 1px solid var(--border, #e4e4e7);",
      "  display: flex;",
      "  flex-direction: column;",
      "  gap: 2px;",
      "}",
      ".mgy-sc-select-footer-divider {",
      "  height: 1px;",
      "  margin: 3px 2px;",
      "  background: var(--border, #e4e4e7);",
      "  flex: 0 0 auto;",
      "}",
      ".mgy-sc-select-footer-btn {",
      "  appearance: none;",
      "  -webkit-appearance: none;",
      "  border: none;",
      "  margin: 0;",
      "  width: 100%;",
      "  min-height: 32px;",
      "  padding: 6px 10px;",
      "  border-radius: var(--agy-radius-field, 18px);",
      "  background: transparent;",
      "  color: var(--secondary-foreground, #3f3f46);",
      "  font-family: inherit;",
      "  font-size: 13px;",
      "  line-height: 1.3;",
      "  font-weight: 400;",
      "  text-align: left;",
      "  cursor: pointer;",
      "  box-sizing: border-box;",
      "  display: flex;",
      "  align-items: center;",
      "  justify-content: space-between;",
      "  gap: 8px;",
      "  transition: background-color 120ms ease, color 120ms ease;",
      "}",
      ".mgy-sc-select-footer-btn:hover,",
      ".mgy-sc-select-footer-btn:focus-visible {",
      "  background: var(--sidebar-muted, rgba(24, 24, 27, 0.045));",
      "  color: var(--foreground, #18181b);",
      "  outline: none;",
      "}",
      ".mgy-sc-select-footer-btn.is-selected {",
      "  background: var(--sidebar-secondary, rgba(24, 24, 27, 0.068));",
      "  color: var(--foreground, #18181b);",
      "  font-weight: 500;",
      "}",
      ".mgy-sc-select-footer-btn.is-selected .mgy-sc-select-leading,",
      ".mgy-sc-select-footer-btn:hover .mgy-sc-select-leading {",
      "  color: inherit;",
      "}",
      ":root:has(> body.dark) .mgy-sc-select-trigger,",
      "body.dark .mgy-sc-select-trigger,",
      "body.theme-dark .mgy-sc-select-trigger,",
      "html.dark .mgy-sc-select-trigger,",
      "[data-theme=\"dark\"] .mgy-sc-select-trigger {",
      "  background: var(--secondary, rgba(148, 179, 218, 0.10));",
      "  color: var(--secondary-foreground, #cbd5e1);",
      "}",
      ":root:has(> body.dark) .mgy-sc-select-trigger:hover:not(:disabled),",
      ":root:has(> body.dark) .mgy-sc-select-trigger.is-open,",
      "body.dark .mgy-sc-select-trigger:hover:not(:disabled),",
      "body.dark .mgy-sc-select-trigger.is-open,",
      "body.theme-dark .mgy-sc-select-trigger:hover:not(:disabled),",
      "body.theme-dark .mgy-sc-select-trigger.is-open,",
      "html.dark .mgy-sc-select-trigger:hover:not(:disabled),",
      "html.dark .mgy-sc-select-trigger.is-open,",
      "[data-theme=\"dark\"] .mgy-sc-select-trigger:hover:not(:disabled),",
      "[data-theme=\"dark\"] .mgy-sc-select-trigger.is-open {",
      "  background: var(--sidebar-secondary, rgba(74, 93, 128, 0.34));",
      "  color: var(--foreground, #edf2f7);",
      "  border-color: rgba(148, 179, 218, 0.28);",
      "}",
      ":root:has(> body.dark) .mgy-sc-select-panel,",
      ":root:has(> body.dark-theme) .mgy-sc-select-panel,",
      ":root:has(> body.theme-dark) .mgy-sc-select-panel,",
      "body.dark .mgy-sc-select-panel,",
      "body.dark-theme .mgy-sc-select-panel,",
      "body.theme-dark .mgy-sc-select-panel,",
      "html.dark .mgy-sc-select-panel,",
      "html.dark-theme .mgy-sc-select-panel,",
      "html.theme-dark .mgy-sc-select-panel,",
      "html[style*=\"color-scheme: dark\"] .mgy-sc-select-panel,",
      "html[style*=\"color-scheme:dark\"] .mgy-sc-select-panel,",
      "[data-theme=\"dark\"] .mgy-sc-select-panel {",
      "  background: var(--popover, #2b3b52);",
      "  color: var(--popover-foreground, #edf2f7);",
      "  border-color: rgba(148, 179, 218, 0.38);",
      "  box-shadow: 0 24px 60px rgba(4, 10, 22, 0.72), 0 0 0 1px rgba(148, 179, 218, 0.22), inset 0 1px 0 rgba(255, 255, 255, 0.08);",
      "}",
      "html.dark .mgy-sc-select-panel .mgy-sc-select-option:hover:not(:disabled),",
      "html.dark .mgy-sc-select-panel .mgy-sc-select-option:focus-visible:not(:disabled),",
      "html.dark .mgy-sc-select-panel .mgy-sc-select-option.is-active:not(:disabled),",
      "html.dark .mgy-sc-select-panel .mgy-sc-select-option.is-submenu-open:not(:disabled),",
      "html.dark .mgy-sc-select-panel .mgy-sc-select-footer-btn:hover,",
      "html.dark .mgy-sc-select-panel .mgy-sc-select-footer-btn:focus-visible,",
      "body.dark .mgy-sc-select-panel .mgy-sc-select-option:hover:not(:disabled),",
      "body.dark .mgy-sc-select-panel .mgy-sc-select-option.is-active:not(:disabled),",
      "body.dark .mgy-sc-select-panel .mgy-sc-select-option.is-submenu-open:not(:disabled),",
      "body.dark .mgy-sc-select-panel .mgy-sc-select-footer-btn:hover,",
      "body.theme-dark .mgy-sc-select-panel .mgy-sc-select-option:hover:not(:disabled),",
      "body.theme-dark .mgy-sc-select-panel .mgy-sc-select-option.is-active:not(:disabled),",
      "body.theme-dark .mgy-sc-select-panel .mgy-sc-select-option.is-submenu-open:not(:disabled),",
      "body.theme-dark .mgy-sc-select-panel .mgy-sc-select-footer-btn:hover,",
      "html[style*=\"color-scheme: dark\"] .mgy-sc-select-panel .mgy-sc-select-option:hover:not(:disabled),",
      "html[style*=\"color-scheme: dark\"] .mgy-sc-select-panel .mgy-sc-select-option:focus-visible:not(:disabled),",
      "html[style*=\"color-scheme: dark\"] .mgy-sc-select-panel .mgy-sc-select-option.is-active:not(:disabled),",
      "html[style*=\"color-scheme: dark\"] .mgy-sc-select-panel .mgy-sc-select-option.is-submenu-open:not(:disabled),",
      "html[style*=\"color-scheme: dark\"] .mgy-sc-select-panel .mgy-sc-select-footer-btn:hover,",
      "html[style*=\"color-scheme: dark\"] .mgy-sc-select-panel .mgy-sc-select-footer-btn:focus-visible,",
      "html[style*=\"color-scheme:dark\"] .mgy-sc-select-panel .mgy-sc-select-option:hover:not(:disabled),",
      "html[style*=\"color-scheme:dark\"] .mgy-sc-select-panel .mgy-sc-select-option.is-active:not(:disabled),",
      "html[style*=\"color-scheme:dark\"] .mgy-sc-select-panel .mgy-sc-select-footer-btn:hover,",
      "[data-theme=\"dark\"] .mgy-sc-select-panel .mgy-sc-select-option:hover:not(:disabled),",
      "[data-theme=\"dark\"] .mgy-sc-select-panel .mgy-sc-select-option:focus-visible:not(:disabled),",
      "[data-theme=\"dark\"] .mgy-sc-select-panel .mgy-sc-select-option.is-active:not(:disabled),",
      "[data-theme=\"dark\"] .mgy-sc-select-panel .mgy-sc-select-option.is-submenu-open:not(:disabled),",
      "[data-theme=\"dark\"] .mgy-sc-select-panel .mgy-sc-select-footer-btn:hover,",
      "[data-theme=\"dark\"] .mgy-sc-select-panel .mgy-sc-select-footer-btn:focus-visible {",
      "  background: rgba(148, 179, 218, 0.10);",
      "  color: #edf2f7;",
      "}",
      "html.dark .mgy-sc-select-panel .mgy-sc-select-option.is-selected,",
      "html.dark .mgy-sc-select-panel .mgy-sc-select-footer-btn.is-selected,",
      "body.dark .mgy-sc-select-panel .mgy-sc-select-option.is-selected,",
      "body.dark .mgy-sc-select-panel .mgy-sc-select-footer-btn.is-selected,",
      "body.theme-dark .mgy-sc-select-panel .mgy-sc-select-option.is-selected,",
      "body.theme-dark .mgy-sc-select-panel .mgy-sc-select-footer-btn.is-selected,",
      "html[style*=\"color-scheme: dark\"] .mgy-sc-select-panel .mgy-sc-select-option.is-selected,",
      "html[style*=\"color-scheme: dark\"] .mgy-sc-select-panel .mgy-sc-select-footer-btn.is-selected,",
      "html[style*=\"color-scheme:dark\"] .mgy-sc-select-panel .mgy-sc-select-option.is-selected,",
      "html[style*=\"color-scheme:dark\"] .mgy-sc-select-panel .mgy-sc-select-footer-btn.is-selected,",
      "[data-theme=\"dark\"] .mgy-sc-select-panel .mgy-sc-select-option.is-selected,",
      "[data-theme=\"dark\"] .mgy-sc-select-panel .mgy-sc-select-footer-btn.is-selected {",
      "  background: rgba(74, 93, 128, 0.38);",
      "  color: #edf2f7;",
      "}",
      "html.dark .mgy-sc-select-panel .mgy-sc-select-footer-btn,",
      "body.dark .mgy-sc-select-panel .mgy-sc-select-footer-btn,",
      "body.theme-dark .mgy-sc-select-panel .mgy-sc-select-footer-btn,",
      "html[style*=\"color-scheme: dark\"] .mgy-sc-select-panel .mgy-sc-select-footer-btn,",
      "html[style*=\"color-scheme:dark\"] .mgy-sc-select-panel .mgy-sc-select-footer-btn,",
      "[data-theme=\"dark\"] .mgy-sc-select-panel .mgy-sc-select-footer-btn {",
      "  color: #cbd5e1;",
      "}",
      "html.dark .mgy-sc-select-panel .mgy-sc-select-header,",
      "html.dark .mgy-sc-select-panel .mgy-sc-select-search,",
      "html.dark .mgy-sc-select-panel .mgy-sc-select-footer,",
      "body.dark .mgy-sc-select-panel .mgy-sc-select-header,",
      "body.dark .mgy-sc-select-panel .mgy-sc-select-search,",
      "body.dark .mgy-sc-select-panel .mgy-sc-select-footer,",
      "body.theme-dark .mgy-sc-select-panel .mgy-sc-select-header,",
      "body.theme-dark .mgy-sc-select-panel .mgy-sc-select-search,",
      "body.theme-dark .mgy-sc-select-panel .mgy-sc-select-footer,",
      "html[style*=\"color-scheme: dark\"] .mgy-sc-select-panel .mgy-sc-select-header,",
      "html[style*=\"color-scheme: dark\"] .mgy-sc-select-panel .mgy-sc-select-search,",
      "html[style*=\"color-scheme: dark\"] .mgy-sc-select-panel .mgy-sc-select-footer,",
      "html[style*=\"color-scheme:dark\"] .mgy-sc-select-panel .mgy-sc-select-header,",
      "html[style*=\"color-scheme:dark\"] .mgy-sc-select-panel .mgy-sc-select-search,",
      "html[style*=\"color-scheme:dark\"] .mgy-sc-select-panel .mgy-sc-select-footer,",
      "[data-theme=\"dark\"] .mgy-sc-select-panel .mgy-sc-select-header,",
      "[data-theme=\"dark\"] .mgy-sc-select-panel .mgy-sc-select-search,",
      "[data-theme=\"dark\"] .mgy-sc-select-panel .mgy-sc-select-footer {",
      "  border-color: rgba(148, 179, 218, 0.24);",
      "}",
      "html.dark .mgy-sc-select-panel .mgy-sc-select-footer-divider,",
      "body.dark .mgy-sc-select-panel .mgy-sc-select-footer-divider,",
      "body.theme-dark .mgy-sc-select-panel .mgy-sc-select-footer-divider,",
      "html[style*=\"color-scheme: dark\"] .mgy-sc-select-panel .mgy-sc-select-footer-divider,",
      "html[style*=\"color-scheme:dark\"] .mgy-sc-select-panel .mgy-sc-select-footer-divider,",
      "[data-theme=\"dark\"] .mgy-sc-select-panel .mgy-sc-select-footer-divider {",
      "  background: rgba(148, 179, 218, 0.24);",
      "}",
      "html.dark .mgy-sc-select-panel .mgy-sc-select-badge,",
      "body.dark .mgy-sc-select-panel .mgy-sc-select-badge,",
      "body.theme-dark .mgy-sc-select-panel .mgy-sc-select-badge,",
      "html[style*=\"color-scheme: dark\"] .mgy-sc-select-panel .mgy-sc-select-badge,",
      "html[style*=\"color-scheme:dark\"] .mgy-sc-select-panel .mgy-sc-select-badge,",
      "[data-theme=\"dark\"] .mgy-sc-select-panel .mgy-sc-select-badge {",
      "  background: rgba(45, 212, 191, 0.16);",
      "  color: #2dd4bf;",
      "}",
      "html.dark .mgy-sc-select-panel .mgy-sc-select-back-btn,",
      "body.dark .mgy-sc-select-panel .mgy-sc-select-back-btn,",
      "body.theme-dark .mgy-sc-select-panel .mgy-sc-select-back-btn,",
      "html[style*=\"color-scheme: dark\"] .mgy-sc-select-panel .mgy-sc-select-back-btn,",
      "html[style*=\"color-scheme:dark\"] .mgy-sc-select-panel .mgy-sc-select-back-btn,",
      "[data-theme=\"dark\"] .mgy-sc-select-panel .mgy-sc-select-back-btn {",
      "  color: #cbd5e1;",
      "}",
      "html.dark .mgy-sc-select-panel .mgy-sc-select-back-btn:hover,",
      "html.dark .mgy-sc-select-panel .mgy-sc-select-back-btn:focus-visible,",
      "body.dark .mgy-sc-select-panel .mgy-sc-select-back-btn:hover,",
      "body.theme-dark .mgy-sc-select-panel .mgy-sc-select-back-btn:hover,",
      "html[style*=\"color-scheme: dark\"] .mgy-sc-select-panel .mgy-sc-select-back-btn:hover,",
      "html[style*=\"color-scheme: dark\"] .mgy-sc-select-panel .mgy-sc-select-back-btn:focus-visible,",
      "html[style*=\"color-scheme:dark\"] .mgy-sc-select-panel .mgy-sc-select-back-btn:hover,",
      "[data-theme=\"dark\"] .mgy-sc-select-panel .mgy-sc-select-back-btn:hover,",
      "[data-theme=\"dark\"] .mgy-sc-select-panel .mgy-sc-select-back-btn:focus-visible {",
      "  background: rgba(148, 179, 218, 0.10);",
      "  color: #edf2f7;",
      "}",
      "html.dark .mgy-sc-select-panel .mgy-sc-select-header-title,",
      "body.dark .mgy-sc-select-panel .mgy-sc-select-header-title,",
      "body.theme-dark .mgy-sc-select-panel .mgy-sc-select-header-title,",
      "html[style*=\"color-scheme: dark\"] .mgy-sc-select-panel .mgy-sc-select-header-title,",
      "html[style*=\"color-scheme:dark\"] .mgy-sc-select-panel .mgy-sc-select-header-title,",
      "[data-theme=\"dark\"] .mgy-sc-select-panel .mgy-sc-select-header-title {",
      "  color: #edf2f7;",
      "}",
      "@media (prefers-color-scheme: dark) {",
      "  html:not([data-theme=\"light\"]):not([style*=\"color-scheme: light\"]) .mgy-sc-select-options {",
      "    scrollbar-color: rgba(148, 179, 218, 0.28) transparent !important;",
      "  }",
      "  html:not([data-theme=\"light\"]):not([style*=\"color-scheme: light\"]) .mgy-sc-select-options::-webkit-scrollbar-thumb {",
      "    background-color: rgba(148, 179, 218, 0.28);",
      "  }",
      "  html:not([data-theme=\"light\"]):not([style*=\"color-scheme: light\"]) .mgy-sc-select-panel {",
      "    background: var(--popover, #2b3b52);",
      "    color: var(--popover-foreground, #edf2f7);",
      "    border-color: rgba(148, 179, 218, 0.38);",
      "    box-shadow: 0 24px 60px rgba(4, 10, 22, 0.72), 0 0 0 1px rgba(148, 179, 218, 0.22), inset 0 1px 0 rgba(255, 255, 255, 0.08);",
      "  }",
      "  html:not([data-theme=\"light\"]):not([style*=\"color-scheme: light\"]) .mgy-sc-select-panel .mgy-sc-select-option:hover:not(:disabled),",
      "  html:not([data-theme=\"light\"]):not([style*=\"color-scheme: light\"]) .mgy-sc-select-panel .mgy-sc-select-option:focus-visible:not(:disabled),",
      "  html:not([data-theme=\"light\"]):not([style*=\"color-scheme: light\"]) .mgy-sc-select-panel .mgy-sc-select-option.is-active:not(:disabled),",
      "  html:not([data-theme=\"light\"]):not([style*=\"color-scheme: light\"]) .mgy-sc-select-panel .mgy-sc-select-option.is-submenu-open:not(:disabled),",
      "  html:not([data-theme=\"light\"]):not([style*=\"color-scheme: light\"]) .mgy-sc-select-panel .mgy-sc-select-footer-btn:hover {",
      "    background: rgba(148, 179, 218, 0.10);",
      "  }",
      "  html:not([data-theme=\"light\"]):not([style*=\"color-scheme: light\"]) .mgy-sc-select-panel .mgy-sc-select-option.is-selected,",
      "  html:not([data-theme=\"light\"]):not([style*=\"color-scheme: light\"]) .mgy-sc-select-panel .mgy-sc-select-footer-btn.is-selected {",
      "    background: rgba(74, 93, 128, 0.38);",
      "    color: #edf2f7;",
      "  }",
      "}",
    ].join("\n");

    var mountNode = doc.head || doc.documentElement || doc.body;
    if (mountNode && typeof mountNode.appendChild === "function") {
      mountNode.appendChild(style);
    }
  }

  function safeRemove(el) {
    if (!el) return;
    if (typeof el.remove === "function") {
      el.remove();
      return;
    }
    var p = el.parentNode || el.parentElement;
    if (p && typeof p.removeChild === "function") {
      p.removeChild(el);
    }
  }

  function nodeContains(root, target) {
    if (!root || !target) return false;
    if (root === target) return true;
    if (typeof root.contains === "function") {
      try {
        if (root.contains(target)) return true;
      } catch (_) {}
    }
    var cur = target.parentNode || target.parentElement;
    var depth = 0;
    while (cur && depth < 24) {
      if (cur === root) return true;
      cur = cur.parentNode || cur.parentElement;
      depth++;
    }
    return false;
  }

  function scrollTargetAffectsTrigger(target, trigger, doc, win) {
    if (!trigger) return true;
    if (!target || target === win || target === doc) return true;
    if (doc && (target === doc.documentElement || target === doc.body)) return true;
    return nodeContains(target, trigger);
  }

  function normalizeItem(raw) {
    if (raw == null) return null;
    if (typeof raw === "string" || typeof raw === "number") {
      var s = String(raw);
      return {
        type: "option",
        value: s,
        label: s,
        text: s,
        textContent: s,
        subtitle: "",
        badge: "",
        group: "",
        disabled: false,
        submenu: null,
      };
    }
    if (raw.type === "group" || raw.isGroup) {
      return {
        type: "group",
        label: String(raw.label || raw.title || raw.group || ""),
      };
    }
    var val = raw.value !== undefined ? String(raw.value) : String(raw.id !== undefined ? raw.id : "");
    var lbl = String(raw.label !== undefined ? raw.label : (raw.text !== undefined ? raw.text : (raw.textContent !== undefined ? raw.textContent : val)));
    var subSpec = null;
    if (typeof raw.submenu === "function" || (raw.submenu && typeof raw.submenu === "object")) {
      subSpec = raw.submenu;
    } else if (typeof raw.getSubmenu === "function") {
      subSpec = raw.getSubmenu;
    }
    return {
      type: "option",
      value: val,
      label: lbl,
      text: lbl,
      textContent: lbl,
      subtitle: raw.subtitle ? String(raw.subtitle) : (raw.description ? String(raw.description) : ""),
      badge: raw.badge ? String(raw.badge) : "",
      group: raw.group ? String(raw.group) : "",
      searchText: raw.searchText ? String(raw.searchText) : "",
      testId: raw.testId ? String(raw.testId) : "",
      disabled: Boolean(raw.disabled),
      leadingIcon: raw.leadingIcon || null,
      trailingIcon: raw.trailingIcon || raw.icon || null,
      hideCheck: Boolean(raw.hideCheck),
      keepOpen: Boolean(raw.keepOpen),
      submenu: subSpec,
      raw: raw,
    };
  }

  function resolveSubmenuConfig(entry) {
    if (!entry || entry.type !== "option" || entry.disabled || !entry.submenu) return null;
    var rawSub = typeof entry.submenu === "function" ? entry.submenu(entry.raw || entry) : entry.submenu;
    if (!rawSub || typeof rawSub !== "object") return null;
    var srcList = Array.isArray(rawSub.items)
      ? rawSub.items
      : (Array.isArray(rawSub.options) ? rawSub.options : []);
    var normList = [];
    var optCount = 0;
    for (var i = 0; i < srcList.length; i++) {
      var ni = normalizeItem(srcList[i]);
      if (ni) {
        normList.push(ni);
        if (ni.type === "option") optCount++;
      }
    }
    if (optCount === 0) return null;
    return {
      header: rawSub.header || "",
      ariaLabel: rawSub.ariaLabel ? String(rawSub.ariaLabel) : "",
      value: rawSub.value !== undefined && rawSub.value !== null ? String(rawSub.value) : "",
      hasExplicitValue: rawSub.value !== undefined,
      minWidth: typeof rawSub.minWidth === "number" && rawSub.minWidth > 0 ? rawSub.minWidth : 232,
      maxWidth: typeof rawSub.maxWidth === "number" && rawSub.maxWidth > 0 ? rawSub.maxWidth : 304,
      maxHeight: typeof rawSub.maxHeight === "number" && rawSub.maxHeight > 0 ? rawSub.maxHeight : 0,
      items: normList,
      onSelect: typeof rawSub.onSelect === "function" ? rawSub.onSelect : null,
      raw: rawSub,
    };
  }

  function close(options) {
    var opts = options || {};
    var doc = getDoc();
    if (!activeState) {
      if (doc && typeof doc.getElementById === "function") {
        var strayMain = doc.getElementById(POPOVER_ID);
        if (strayMain) safeRemove(strayMain);
        var straySub = doc.getElementById(SUBPOPOVER_ID);
        if (straySub) safeRemove(straySub);
        var strayBridge = doc.getElementById(HOVER_BRIDGE_ID);
        if (strayBridge) safeRemove(strayBridge);
      }
      return;
    }
    var st = activeState;
    activeState = null;

    if (st.cleanup) {
      try { st.cleanup(); } catch (_) {}
    }
    if (st.subPopover) {
      safeRemove(st.subPopover);
    }
    if (st.hoverBridge) {
      safeRemove(st.hoverBridge);
    }
    if (st.popover) {
      safeRemove(st.popover);
    }
    if (doc && typeof doc.getElementById === "function") {
      var extraSub = doc.getElementById(SUBPOPOVER_ID);
      if (extraSub) safeRemove(extraSub);
      var extraBridge = doc.getElementById(HOVER_BRIDGE_ID);
      if (extraBridge) safeRemove(extraBridge);
    }
    if (st.trigger) {
      if (st.trigger.classList && typeof st.trigger.classList.remove === "function") {
        st.trigger.classList.remove("is-open");
      }
      if (typeof st.trigger.setAttribute === "function") {
        st.trigger.setAttribute("aria-expanded", "false");
      }
      if (opts.restoreFocus && typeof st.trigger.focus === "function") {
        try {
          st.trigger.focus({ preventScroll: true });
        } catch (_) {
          try { st.trigger.focus(); } catch (__) {}
        }
      }
    }
    if (!opts.silent && typeof st.onClose === "function") {
      try { st.onClose(); } catch (_) {}
    }
  }

  function positionPopover(pop, trigger, cfg, optionCount) {
    var trRect = trigger && typeof trigger.getBoundingClientRect === "function"
      ? trigger.getBoundingClientRect()
      : { left: 16, top: 40, right: 176, bottom: 72, width: 160, height: 32 };
    var vw = (global && global.innerWidth) || 1280;
    var vh = (global && global.innerHeight) || 800;

    var minW = typeof cfg.minWidth === "number" && cfg.minWidth > 0
      ? cfg.minWidth
      : Math.max(160, Math.round(trRect.width || 160));
    pop.style.minWidth = minW + "px";
    if (typeof cfg.maxWidth === "number" && cfg.maxWidth > 0) {
      pop.style.maxWidth = Math.min(cfg.maxWidth, Math.max(160, vw - PAD_PX * 2)) + "px";
    }

    var vhCap = Math.max(160, Math.floor(vh - 24));
    pop.style.maxHeight = vhCap + "px";

    var preRect = typeof pop.getBoundingClientRect === "function"
      ? pop.getBoundingClientRect()
      : { width: 0, height: 0 };
    var estRows = Math.max(1, optionCount || 1);
    var estNaturalH = estRows * 36 + (cfg.header ? 36 : 0) + (cfg.searchable ? 40 : 0) + (cfg.footer ? 44 : 0) + 20;
    var naturalH = preRect.height > 0
      ? Math.max(preRect.height, Number(pop.scrollHeight) || 0)
      : Math.min(vhCap, estNaturalH);

    var spaceBelow = vh - trRect.bottom - GAP_PX - PAD_PX;
    var spaceAbove = trRect.top - GAP_PX - PAD_PX;
    var preferTop = cfg.preferPlacement === "top";
    var placeTop = false;

    if (preferTop) {
      placeTop = spaceAbove >= naturalH || spaceAbove >= spaceBelow;
    } else if (naturalH > spaceBelow && spaceAbove > spaceBelow) {
      placeTop = true;
    }

    var availH = placeTop
      ? Math.max(240, Math.floor(trRect.top - 16))
      : Math.max(240, Math.floor(vh - trRect.bottom - 16));
    var dynamicMaxH = Math.min(vhCap, availH);
    if (typeof cfg.maxHeight === "number" && cfg.maxHeight > 0) {
      dynamicMaxH = Math.min(dynamicMaxH, cfg.maxHeight);
    }
    dynamicMaxH = Math.max(160, dynamicMaxH);
    pop.style.maxHeight = dynamicMaxH + "px";

    var popRect = typeof pop.getBoundingClientRect === "function"
      ? pop.getBoundingClientRect()
      : { width: 0, height: 0 };
    var popW = popRect.width > 0 ? popRect.width : minW;
    var popH = popRect.height > 0 ? Math.min(popRect.height, dynamicMaxH) : Math.min(naturalH, dynamicMaxH);

    var edgePadY = vh >= 320 ? 12 : PAD_PX;
    var topPos = placeTop ? (trRect.top - GAP_PX - popH) : (trRect.bottom + GAP_PX);
    topPos = Math.max(edgePadY, Math.min(Math.max(edgePadY, vh - popH - edgePadY), topPos));

    var alignEnd = cfg.align === "end" || cfg.align === "right";
    var leftPos = alignEnd ? (trRect.right - popW) : trRect.left;
    if (!alignEnd && leftPos + popW > vw - PAD_PX) {
      leftPos = Math.max(PAD_PX, trRect.right - popW);
    }
    leftPos = Math.max(PAD_PX, Math.min(Math.max(PAD_PX, vw - popW - PAD_PX), leftPos));

    pop.style.left = Math.round(leftPos) + "px";
    pop.style.top = Math.round(topPos) + "px";
    if (typeof pop.setAttribute === "function") {
      pop.setAttribute("data-placement", placeTop ? "top" : "bottom");
    }
    return {
      left: Math.round(leftPos),
      top: Math.round(topPos),
      width: Math.round(Math.max(popW, minW)),
      height: Math.round(popH),
      maxHeight: Math.round(dynamicMaxH),
      placement: placeTop ? "top" : "bottom",
    };
  }

  function canCascadeSubmenu(pop, cfg, subMinW) {
    if (cfg && cfg.cascadeSubmenu === false) return false;
    var vw = (global && global.innerWidth) || 1280;
    if (vw < CASCADE_MIN_VW) return false;
    var minMainW = typeof cfg.minWidth === "number" && cfg.minWidth > 0 ? cfg.minWidth : 160;
    var popRect = pop && typeof pop.getBoundingClientRect === "function"
      ? pop.getBoundingClientRect()
      : { width: 0 };
    var mainW = Math.max(popRect.width || 0, minMainW);
    var reqSubW = typeof subMinW === "number" && subMinW > 0 ? subMinW : 220;
    return (mainW + GAP_PX + reqSubW + PAD_PX * 2) <= vw;
  }

  function positionSubpopover(subPop, bridgeEl, mainPop, anchorBtn, mainCfg, subCfg, mainOptionCount, anchorIdx) {
    var vw = (global && global.innerWidth) || 1280;
    var vh = (global && global.innerHeight) || 800;

    var subVhCap = Math.max(160, Math.floor(vh - 24));
    var effSubMaxH = (typeof subCfg.maxHeight === "number" && subCfg.maxHeight > 0)
      ? Math.min(subCfg.maxHeight, subVhCap)
      : subVhCap;

    subPop.style.minWidth = subCfg.minWidth + "px";
    subPop.style.maxWidth = Math.min(subCfg.maxWidth, Math.max(160, vw - PAD_PX * 2)) + "px";
    subPop.style.maxHeight = effSubMaxH + "px";

    var popRect = typeof mainPop.getBoundingClientRect === "function"
      ? mainPop.getBoundingClientRect()
      : { left: 0, top: 0, width: 0, height: 0 };
    var styleLeft = parseFloat(mainPop.style && mainPop.style.left);
    var styleTop = parseFloat(mainPop.style && mainPop.style.top);
    var styleMaxH = parseFloat(mainPop.style && mainPop.style.maxHeight);
    var minMainW = typeof mainCfg.minWidth === "number" && mainCfg.minWidth > 0 ? mainCfg.minWidth : 160;
    var hasRealLayout = isFinite(styleLeft) && Math.abs((popRect.left || 0) - styleLeft) <= 2 && popRect.width > 0;

    var mainLeft = isFinite(styleLeft) ? styleLeft : (popRect.left || PAD_PX);
    var mainTop = isFinite(styleTop) ? styleTop : (popRect.top || 12);
    var mainW = Math.max(popRect.width || 0, minMainW);
    var mainCapH = isFinite(styleMaxH) && styleMaxH > 0 ? styleMaxH : subVhCap;
    var estMainH = Math.min(
      mainCapH,
      Math.max(1, mainOptionCount || 1) * 36 + (mainCfg.header ? 36 : 0) + (mainCfg.footer ? 44 : 0) + 20
    );
    var mainH = hasRealLayout && popRect.height > 64 ? popRect.height : estMainH;
    var mainRight = mainLeft + mainW;
    var mainBottom = mainTop + mainH;
    var mainPlacement = typeof mainPop.getAttribute === "function" ? mainPop.getAttribute("data-placement") : "";

    var subRect = typeof subPop.getBoundingClientRect === "function"
      ? subPop.getBoundingClientRect()
      : { width: 0, height: 0 };
    var subW = Math.max(subRect.width || 0, subCfg.minWidth);
    var estSubH = Math.min(
      effSubMaxH,
      Math.max(1, subCfg.items.length) * 46 + (subCfg.header ? 42 : 18)
    );
    var subH = hasRealLayout && subRect.height > 64 ? Math.min(subRect.height, effSubMaxH) : estSubH;

    var subSide = "right";
    var subLeft = mainRight + GAP_PX;
    if (subLeft + subW > vw - PAD_PX && mainLeft - GAP_PX - subW >= PAD_PX) {
      subLeft = mainLeft - GAP_PX - subW;
      subSide = "left";
    }
    subLeft = Math.max(PAD_PX, Math.min(Math.max(PAD_PX, vw - subW - PAD_PX), subLeft));

    var desiredTop = mainTop;
    if (anchorBtn && typeof anchorBtn.getBoundingClientRect === "function") {
      var anchorRect = anchorBtn.getBoundingClientRect();
      if (hasRealLayout && anchorRect && anchorRect.height > 0) {
        desiredTop = anchorRect.top - 8;
      } else if (typeof anchorIdx === "number" && anchorIdx >= 0) {
        desiredTop = mainTop + (mainCfg.header ? 34 : 0) + anchorIdx * 36;
      }
    } else if (typeof anchorIdx === "number" && anchorIdx >= 0) {
      desiredTop = mainTop + (mainCfg.header ? 34 : 0) + anchorIdx * 36;
    }

    var edgePadY = vh >= 320 ? 12 : PAD_PX;
    var maxSubTop = Math.max(edgePadY, vh - subH - edgePadY);
    if (mainPlacement === "top") {
      var mainAlignedMaxTop = mainBottom + 4 - subH;
      if (mainAlignedMaxTop >= edgePadY) {
        maxSubTop = Math.min(maxSubTop, mainAlignedMaxTop);
      }
    }
    var subTop = Math.max(edgePadY, Math.min(maxSubTop, desiredTop));

    subPop.style.left = Math.round(subLeft) + "px";
    subPop.style.top = Math.round(subTop) + "px";
    if (typeof subPop.setAttribute === "function") {
      subPop.setAttribute("data-side", subSide);
    }

    if (bridgeEl) {
      var bTop = Math.min(mainTop, subTop);
      var bBottom = Math.max(mainBottom, subTop + subH);
      var bLeft = subSide === "right" ? (mainRight - 3) : (subLeft + subW - 3);
      var bWidth = subSide === "right"
        ? Math.max(GAP_PX + 6, subLeft - mainRight + 6)
        : Math.max(GAP_PX + 6, mainLeft - (subLeft + subW) + 6);
      bridgeEl.style.left = Math.round(bLeft) + "px";
      bridgeEl.style.top = Math.round(bTop) + "px";
      bridgeEl.style.width = Math.round(bWidth) + "px";
      bridgeEl.style.height = Math.round(Math.max(32, bBottom - bTop)) + "px";
    }

    return {
      left: Math.round(subLeft),
      top: Math.round(subTop),
      width: Math.round(subW),
      height: Math.round(subH),
      maxHeight: Math.round(effSubMaxH),
      side: subSide,
    };
  }

  function open(config) {
    var cfg = config || {};
    var doc = getDoc();
    if (!doc || typeof doc.createElement !== "function") return null;

    var trigger = cfg.trigger || null;
    if (trigger && trigger.disabled) return null;

    if (!cfg.replaceOpen && activeState && trigger && activeState.trigger === trigger) {
      close({ restoreFocus: true });
      return null;
    }

    if (global.AgyTooltip && typeof global.AgyTooltip.hide === "function") {
      global.AgyTooltip.hide();
    } else if (typeof global.__mgyHideGlobalTooltip === "function") {
      global.__mgyHideGlobalTooltip();
    }

    close({ restoreFocus: false, silent: true });
    ensureStyles();

    var currentValue = cfg.value !== undefined && cfg.value !== null ? String(cfg.value) : "";
    var rawItems = Array.isArray(cfg.items) ? cfg.items : [];
    var normalized = [];
    var hasAnySubmenu = false;
    var maxSubMinWidth = 232;
    for (var i = 0; i < rawItems.length; i++) {
      var ni = normalizeItem(rawItems[i]);
      if (ni) {
        normalized.push(ni);
        if (ni.type === "option" && ni.submenu) {
          hasAnySubmenu = true;
          if (typeof ni.submenu === "object" && typeof ni.submenu.minWidth === "number" && ni.submenu.minWidth > maxSubMinWidth) {
            maxSubMinWidth = ni.submenu.minWidth;
          }
        }
      }
    }

    var pop = doc.createElement("div");
    pop.id = POPOVER_ID;
    pop.className = "mgy-sc-select-panel";
    pop.setAttribute("role", "listbox");
    pop.setAttribute("data-mgy-ai-ui", "1");
    if (cfg.ariaLabel) {
      pop.setAttribute("aria-label", String(cfg.ariaLabel));
    }

    if (cfg.header) {
      var headerEl = doc.createElement("div");
      headerEl.className = "mgy-sc-select-header";
      if (typeof cfg.header === "string") {
        headerEl.textContent = cfg.header;
      } else if (cfg.header && typeof cfg.header === "object" && cfg.header.nodeType) {
        headerEl.appendChild(cfg.header);
      } else if (cfg.header && typeof cfg.header === "object" && typeof cfg.header.onBack === "function") {
        var hRow = doc.createElement("div");
        hRow.className = "mgy-sc-select-header-row";
        var backBtn = doc.createElement("button");
        backBtn.type = "button";
        backBtn.className = "mgy-sc-select-back-btn";
        backBtn.setAttribute("data-testid", String(cfg.header.backTestId || "model-selector-mode-back"));
        var backIcon = createSvgIcon(13, "M15 18l-6-6 6-6", "mgy-sc-select-back-icon", "1.85");
        if (backIcon) backBtn.appendChild(backIcon);
        var backSpan = doc.createElement("span");
        backSpan.textContent = String(cfg.header.backLabel || "返回");
        backBtn.appendChild(backSpan);
        backBtn.addEventListener("click", function (ev) {
          if (ev && typeof ev.preventDefault === "function") ev.preventDefault();
          if (ev && typeof ev.stopPropagation === "function") ev.stopPropagation();
          cfg.header.onBack();
        });
        hRow.appendChild(backBtn);
        if (typeof cfg.header.title === "string" && cfg.header.title) {
          var hTitle = doc.createElement("span");
          hTitle.className = "mgy-sc-select-header-title";
          hTitle.textContent = cfg.header.title;
          hRow.appendChild(hTitle);
        }
        if (cfg.header.trailing && typeof cfg.header.trailing === "object" && cfg.header.trailing.nodeType) {
          hRow.appendChild(cfg.header.trailing);
        }
        headerEl.appendChild(hRow);
      } else if (cfg.header && typeof cfg.header.title === "string") {
        if (cfg.header.trailing && typeof cfg.header.trailing === "object" && cfg.header.trailing.nodeType) {
          var tRow = doc.createElement("div");
          tRow.className = "mgy-sc-select-header-row";
          var tTitle = doc.createElement("span");
          tTitle.className = "mgy-sc-select-header-title is-muted";
          tTitle.textContent = cfg.header.title;
          tRow.appendChild(tTitle);
          tRow.appendChild(cfg.header.trailing);
          headerEl.appendChild(tRow);
        } else {
          headerEl.textContent = cfg.header.title;
        }
      }
      pop.appendChild(headerEl);
    }

    var searchInput = null;
    if (cfg.searchable) {
      var searchRow = doc.createElement("div");
      searchRow.className = "mgy-sc-select-search";
      var searchIcon = createSearchSvgIcon(14, "mgy-sc-select-search-icon");
      if (searchIcon) searchRow.appendChild(searchIcon);
      searchInput = doc.createElement("input");
      searchInput.type = "text";
      searchInput.className = "mgy-sc-select-search-input";
      searchInput.value = cfg.initialSearch ? String(cfg.initialSearch) : "";
      searchInput.setAttribute("autocomplete", "off");
      searchInput.setAttribute("autocorrect", "off");
      searchInput.setAttribute("autocapitalize", "off");
      searchInput.setAttribute("spellcheck", "false");
      var searchPh = cfg.searchPlaceholder ? String(cfg.searchPlaceholder) : "搜索…";
      searchInput.placeholder = searchPh;
      searchInput.setAttribute("placeholder", searchPh);
      searchInput.setAttribute("aria-label", searchPh);
      if (cfg.searchTestId) {
        searchInput.setAttribute("data-testid", String(cfg.searchTestId));
      }
      searchRow.appendChild(searchInput);
      pop.appendChild(searchRow);
    }

    var optionsBox = doc.createElement("div");
    optionsBox.className = "mgy-sc-select-options";
    optionsBox.setAttribute("data-native-scrollbar", "");
    pop.appendChild(optionsBox);

    var optionButtons = [];
    var optionEntries = [];
    var focusIndex = -1;
    var activeIdx = -1;

    var cascadeEnabled = false;
    var subPopover = null;
    var hoverBridge = null;
    var subParentIdx = -1;
    var subParentValue = "";
    var subOptionButtons = [];
    var subOptionEntries = [];
    var subActiveIdx = -1;
    var activeSubCfg = null;
    var focusInSubmenu = false;
    var subHideTimer = null;

    function clearSubHideTimer() {
      if (subHideTimer !== null && global && typeof global.clearTimeout === "function") {
        global.clearTimeout(subHideTimer);
      }
      subHideTimer = null;
    }

    function clearNodeChildren(el) {
      if (!el) return;
      while (el.children && el.children.length > 0) {
        safeRemove(el.children[0]);
      }
      el.textContent = "";
    }

    function appendIconNode(container, iconVal) {
      if (!container || !iconVal) return;
      if (typeof iconVal === "object" && iconVal.nodeType) {
        container.appendChild(typeof iconVal.cloneNode === "function" ? iconVal.cloneNode(true) : iconVal);
      } else if (typeof iconVal === "string") {
        container.innerHTML = iconVal;
      }
    }

    function syncSubmenuParentHighlight() {
      for (var bi = 0; bi < optionButtons.length; bi++) {
        var b = optionButtons[bi];
        if (!b || !b.classList) continue;
        var isOpenParent = Boolean(subPopover && bi === subParentIdx);
        if (isOpenParent) {
          b.classList.add("is-submenu-open");
          if (typeof b.setAttribute === "function") b.setAttribute("aria-expanded", "true");
        } else {
          b.classList.remove("is-submenu-open");
          var e = optionEntries[bi];
          if (e && e.submenu && cascadeEnabled && typeof b.setAttribute === "function") {
            b.setAttribute("aria-expanded", "false");
          }
        }
      }
    }

    function syncActiveHighlight() {
      for (var bi = 0; bi < optionButtons.length; bi++) {
        var b = optionButtons[bi];
        if (!b || !b.classList) continue;
        if (bi === activeIdx && (cfg.searchable || !focusInSubmenu)) {
          if (cfg.searchable) b.classList.add("is-active");
        } else {
          b.classList.remove("is-active");
        }
      }
    }

    function syncSubActiveHighlight() {
      for (var si = 0; si < subOptionButtons.length; si++) {
        var sb = subOptionButtons[si];
        if (!sb || !sb.classList) continue;
        if (si === subActiveIdx && focusInSubmenu) {
          sb.classList.add("is-active");
        } else {
          sb.classList.remove("is-active");
        }
      }
    }

    function closeSubpopover() {
      clearSubHideTimer();
      if (subPopover) {
        safeRemove(subPopover);
        subPopover = null;
      }
      if (hoverBridge) {
        safeRemove(hoverBridge);
        hoverBridge = null;
      }
      subParentIdx = -1;
      subParentValue = "";
      subOptionButtons = [];
      subOptionEntries = [];
      subActiveIdx = -1;
      activeSubCfg = null;
      focusInSubmenu = false;
      syncSubmenuParentHighlight();
      if (activeState && activeState.popover === pop) {
        activeState.subPopover = null;
        activeState.hoverBridge = null;
      }
    }

    function scheduleCloseSubpopover() {
      clearSubHideTimer();
      if (!subPopover) return;
      if (global && typeof global.setTimeout === "function") {
        subHideTimer = global.setTimeout(function () {
          subHideTimer = null;
          closeSubpopover();
        }, SUB_HIDE_DELAY_MS);
      } else {
        closeSubpopover();
      }
    }

    function focusSubAt(sIdx) {
      if (sIdx < 0 || sIdx >= subOptionButtons.length) return;
      subActiveIdx = sIdx;
      focusInSubmenu = true;
      syncSubActiveHighlight();
      var sBtn = subOptionButtons[sIdx];
      if (sBtn && typeof sBtn.scrollIntoView === "function") {
        try { sBtn.scrollIntoView({ block: "nearest" }); } catch (_) {}
      }
      if (sBtn && typeof sBtn.focus === "function") {
        try {
          sBtn.focus({ preventScroll: true });
        } catch (_) {
          try { sBtn.focus(); } catch (__) {}
        }
      }
    }

    function commitSubOption(subEntry) {
      if (!subEntry || subEntry.disabled || !activeSubCfg) return;
      var parentEntry = subParentIdx >= 0 ? optionEntries[subParentIdx] : null;
      var onSubSelect = activeSubCfg.onSelect;
      close({ restoreFocus: true });
      if (typeof onSubSelect === "function") {
        onSubSelect(subEntry.value, subEntry.raw || subEntry, parentEntry ? (parentEntry.raw || parentEntry) : null);
      }
    }

    function openSubpopoverForIndex(parentIdx, openOpts) {
      var oOpts = openOpts || {};
      clearSubHideTimer();
      if (!cascadeEnabled || parentIdx < 0 || parentIdx >= optionEntries.length) {
        closeSubpopover();
        return null;
      }
      var parentEntry = optionEntries[parentIdx];
      var subCfg = resolveSubmenuConfig(parentEntry);
      if (!subCfg) {
        closeSubpopover();
        return null;
      }

      if (!oOpts.forceRebuild && subPopover && subParentIdx === parentIdx && subParentValue === parentEntry.value) {
        if (oOpts.focusSubmenu) {
          var targetIdx = subActiveIdx >= 0 ? subActiveIdx : 0;
          focusSubAt(targetIdx);
        }
        return subPopover;
      }

      if (subPopover) safeRemove(subPopover);
      if (hoverBridge) safeRemove(hoverBridge);

      var sPop = doc.createElement("div");
      sPop.id = SUBPOPOVER_ID;
      sPop.className = "mgy-sc-select-panel";
      sPop.setAttribute("role", "listbox");
      sPop.setAttribute("data-mgy-ai-ui", "1");
      sPop.setAttribute("data-parent-value", parentEntry.value);
      if (subCfg.ariaLabel) {
        sPop.setAttribute("aria-label", subCfg.ariaLabel);
      }

      if (subCfg.header) {
        var sHeader = doc.createElement("div");
        sHeader.className = "mgy-sc-select-header";
        if (typeof subCfg.header === "string") {
          sHeader.textContent = subCfg.header;
        } else if (subCfg.header && typeof subCfg.header === "object" && subCfg.header.nodeType) {
          sHeader.appendChild(subCfg.header);
        } else if (subCfg.header && typeof subCfg.header.title === "string") {
          sHeader.textContent = subCfg.header.title;
        }
        sPop.appendChild(sHeader);
      }

      var sOptsBox = doc.createElement("div");
      sOptsBox.className = "mgy-sc-select-options";
      sPop.appendChild(sOptsBox);

      subOptionButtons = [];
      subOptionEntries = [];
      var subSelectedFocusIdx = -1;
      var pendingGroup = "";
      var lastGroup = "";

      subCfg.items.forEach(function (sEntry) {
        if (sEntry.type === "group") {
          pendingGroup = sEntry.label || "";
          if (pendingGroup) {
            var sGrp = doc.createElement("div");
            sGrp.className = "mgy-sc-select-group";
            sGrp.setAttribute("role", "presentation");
            sGrp.textContent = pendingGroup;
            sOptsBox.appendChild(sGrp);
            lastGroup = pendingGroup;
          }
          return;
        }
        var effGrp = sEntry.group || pendingGroup;
        if (effGrp && effGrp !== lastGroup) {
          var sAutoGrp = doc.createElement("div");
          sAutoGrp.className = "mgy-sc-select-group";
          sAutoGrp.setAttribute("role", "presentation");
          sAutoGrp.textContent = effGrp;
          sOptsBox.appendChild(sAutoGrp);
          lastGroup = effGrp;
        }

        var isSubSelected = sEntry.value === subCfg.value && subCfg.value !== "";
        if (!isSubSelected && subCfg.value === "" && sEntry.value === "" && subCfg.hasExplicitValue) {
          isSubSelected = true;
        }

        var sBtn = doc.createElement("button");
        sBtn.type = "button";
        sBtn.className = "mgy-sc-select-option" + (isSubSelected ? " is-selected" : "");
        sBtn.setAttribute("role", "option");
        sBtn.setAttribute("aria-selected", isSubSelected ? "true" : "false");
        sBtn.setAttribute("data-value", sEntry.value);
        if (sEntry.testId) {
          sBtn.setAttribute("data-testid", sEntry.testId);
        }
        sBtn.disabled = Boolean(sEntry.disabled);

        if (sEntry.leadingIcon) {
          var sLead = doc.createElement("span");
          sLead.className = "mgy-sc-select-leading";
          appendIconNode(sLead, sEntry.leadingIcon);
          sBtn.appendChild(sLead);
        }

        var sMain = doc.createElement("span");
        sMain.className = "mgy-sc-select-opt-main";

        var sRow = doc.createElement("span");
        sRow.className = "mgy-sc-select-opt-row";

        var sTitle = doc.createElement("span");
        sTitle.className = "mgy-sc-select-opt-title";
        sTitle.textContent = sEntry.label;
        sRow.appendChild(sTitle);

        if (sEntry.badge) {
          var sBadge = doc.createElement("span");
          sBadge.className = "mgy-sc-select-badge";
          sBadge.textContent = sEntry.badge;
          sRow.appendChild(sBadge);
        }

        sMain.appendChild(sRow);

        if (sEntry.subtitle) {
          var sSub = doc.createElement("span");
          sSub.className = "mgy-sc-select-subtitle";
          sSub.textContent = sEntry.subtitle;
          sMain.appendChild(sSub);
        }

        sBtn.appendChild(sMain);

        if (sEntry.trailingIcon || (isSubSelected && !sEntry.hideCheck)) {
          var sTrail = doc.createElement("span");
          sTrail.className = "mgy-sc-select-trailing";
          if (sEntry.trailingIcon) {
            appendIconNode(sTrail, sEntry.trailingIcon);
          }
          if (isSubSelected && !sEntry.hideCheck) {
            var sChk = createSvgIcon(14, "M20 6L9 17l-5-5", "mgy-sc-select-check", "1.8");
            if (sChk) sTrail.appendChild(sChk);
          }
          sBtn.appendChild(sTrail);
        }

        var capturedSubIdx = subOptionButtons.length;
        sBtn.addEventListener("mouseenter", function () {
          clearSubHideTimer();
          if (!sEntry.disabled) {
            subActiveIdx = capturedSubIdx;
            focusInSubmenu = true;
            syncSubActiveHighlight();
            if (!(searchInput && doc.activeElement === searchInput) && typeof sBtn.focus === "function") {
              try {
                sBtn.focus({ preventScroll: true });
              } catch (_) {
                try { sBtn.focus(); } catch (__) {}
              }
            }
          }
        });
        sBtn.addEventListener("click", function (ev) {
          if (ev && typeof ev.preventDefault === "function") ev.preventDefault();
          if (ev && typeof ev.stopPropagation === "function") ev.stopPropagation();
          if (sEntry.disabled) return;
          commitSubOption(sEntry);
        });

        sOptsBox.appendChild(sBtn);
        if (!sEntry.disabled) {
          if (isSubSelected && subSelectedFocusIdx < 0) {
            subSelectedFocusIdx = subOptionButtons.length;
          }
          subOptionButtons.push(sBtn);
          subOptionEntries.push(sEntry);
        }
      });

      sPop.addEventListener("mouseenter", clearSubHideTimer);
      sPop.addEventListener("pointerenter", clearSubHideTimer);

      var bridge = doc.createElement("div");
      bridge.id = HOVER_BRIDGE_ID;
      bridge.setAttribute("aria-hidden", "true");
      bridge.setAttribute("data-mgy-ai-ui", "1");
      bridge.addEventListener("mouseenter", clearSubHideTimer);
      bridge.addEventListener("pointerenter", clearSubHideTimer);

      var mountHost = doc.body || doc.documentElement;
      if (mountHost && typeof mountHost.appendChild === "function") {
        mountHost.appendChild(bridge);
        mountHost.appendChild(sPop);
      }

      subPopover = sPop;
      hoverBridge = bridge;
      subParentIdx = parentIdx;
      subParentValue = parentEntry.value;
      activeSubCfg = subCfg;
      subActiveIdx = subSelectedFocusIdx >= 0 ? subSelectedFocusIdx : (subOptionButtons.length > 0 ? 0 : -1);

      positionSubpopover(
        sPop,
        bridge,
        pop,
        optionButtons[parentIdx] || null,
        cfg,
        subCfg,
        optionButtons.length,
        parentIdx
      );
      syncSubmenuParentHighlight();

      if (activeState && activeState.popover === pop) {
        activeState.subPopover = subPopover;
        activeState.hoverBridge = hoverBridge;
      }

      if (oOpts.focusSubmenu && subActiveIdx >= 0) {
        focusSubAt(subActiveIdx);
      } else {
        focusInSubmenu = false;
        syncSubActiveHighlight();
      }
      return sPop;
    }

    function renderOptionsList(filterQuery) {
      var q = String(filterQuery == null ? "" : filterQuery).trim().toLowerCase();
      closeSubpopover();
      clearNodeChildren(optionsBox);
      optionButtons = [];
      optionEntries = [];
      focusIndex = -1;

      var pendingGroupLabel = "";
      var lastRenderedGroup = "";
      var visibleCount = 0;

      normalized.forEach(function (entry) {
        if (entry.type === "group") {
          pendingGroupLabel = entry.label || "";
          if (!q && pendingGroupLabel) {
            var grpEl = doc.createElement("div");
            grpEl.className = "mgy-sc-select-group";
            grpEl.setAttribute("role", "presentation");
            grpEl.textContent = pendingGroupLabel;
            optionsBox.appendChild(grpEl);
            lastRenderedGroup = pendingGroupLabel;
          }
          return;
        }

        if (q) {
          var hay = (
            (entry.label || "") + "\n" +
            (entry.subtitle || "") + "\n" +
            (entry.value || "") + "\n" +
            (entry.searchText || "")
          ).toLowerCase();
          if (hay.indexOf(q) < 0) return;
        }

        var effGroup = entry.group || pendingGroupLabel;
        if (effGroup && effGroup !== lastRenderedGroup) {
          var autoGrpEl = doc.createElement("div");
          autoGrpEl.className = "mgy-sc-select-group";
          autoGrpEl.setAttribute("role", "presentation");
          autoGrpEl.textContent = effGroup;
          optionsBox.appendChild(autoGrpEl);
          lastRenderedGroup = effGroup;
        }

        visibleCount++;
        var isSelected = entry.value === currentValue && currentValue !== "";
        if (!isSelected && currentValue === "" && entry.value === "" && cfg.value !== undefined) {
          isSelected = true;
        }

        var btn = doc.createElement("button");
        btn.type = "button";
        btn.className = "mgy-sc-select-option" + (isSelected ? " is-selected" : "");
        btn.setAttribute("role", "option");
        btn.setAttribute("aria-selected", isSelected ? "true" : "false");
        btn.setAttribute("data-value", entry.value);
        if (entry.submenu) {
          btn.setAttribute("aria-haspopup", "listbox");
        }
        if (entry.testId) {
          btn.setAttribute("data-testid", entry.testId);
        }
        btn.disabled = Boolean(entry.disabled);

        if (entry.leadingIcon) {
          var lead = doc.createElement("span");
          lead.className = "mgy-sc-select-leading";
          appendIconNode(lead, entry.leadingIcon);
          btn.appendChild(lead);
        }

        var mainCol = doc.createElement("span");
        mainCol.className = "mgy-sc-select-opt-main";

        var topRow = doc.createElement("span");
        topRow.className = "mgy-sc-select-opt-row";

        var titleSpan = doc.createElement("span");
        titleSpan.className = "mgy-sc-select-opt-title";
        titleSpan.textContent = entry.label;
        topRow.appendChild(titleSpan);

        if (entry.badge) {
          var badgeSpan = doc.createElement("span");
          badgeSpan.className = "mgy-sc-select-badge";
          badgeSpan.textContent = entry.badge;
          topRow.appendChild(badgeSpan);
        }

        mainCol.appendChild(topRow);

        if (entry.subtitle) {
          var subSpan = doc.createElement("span");
          subSpan.className = "mgy-sc-select-subtitle";
          subSpan.textContent = entry.subtitle;
          mainCol.appendChild(subSpan);
        }

        btn.appendChild(mainCol);

        var hasSubChevron = Boolean(entry.submenu && !entry.trailingIcon);
        if (entry.trailingIcon || hasSubChevron || (isSelected && !entry.hideCheck)) {
          var trail = doc.createElement("span");
          trail.className = "mgy-sc-select-trailing";
          if (isSelected && !entry.hideCheck) {
            var chk = createSvgIcon(14, "M20 6L9 17l-5-5", "mgy-sc-select-check", "1.8");
            if (chk) trail.appendChild(chk);
          }
          if (entry.trailingIcon) {
            if (typeof entry.trailingIcon === "object" && entry.trailingIcon.nodeType) {
              trail.appendChild(typeof entry.trailingIcon.cloneNode === "function" ? entry.trailingIcon.cloneNode(true) : entry.trailingIcon);
            } else if (typeof entry.trailingIcon === "string") {
              var iconHolder = doc.createElement("span");
              iconHolder.innerHTML = entry.trailingIcon;
              trail.appendChild(iconHolder);
            }
          } else if (hasSubChevron) {
            var autoSubChev = createSvgIcon(13, "M9 6l6 6-6 6", "mgy-sc-select-sub-chevron", "1.75");
            if (autoSubChev) trail.appendChild(autoSubChev);
          }
          btn.appendChild(trail);
        }

        var btnIdx = optionButtons.length;
        var handleOptionHover = function () {
          if (entry.disabled || !cascadeEnabled) return;
          activeIdx = btnIdx;
          focusInSubmenu = false;
          syncSubActiveHighlight();
          if (!(searchInput && doc.activeElement === searchInput) && typeof btn.focus === "function") {
            try {
              btn.focus({ preventScroll: true });
            } catch (_) {
              try { btn.focus(); } catch (__) {}
            }
          }
          if (entry.submenu) {
            openSubpopoverForIndex(btnIdx, { focusSubmenu: false });
          } else {
            scheduleCloseSubpopover();
          }
        };

        btn.addEventListener("mouseenter", handleOptionHover);
        btn.addEventListener("pointerenter", handleOptionHover);

        btn.addEventListener("click", function (ev) {
          if (ev && typeof ev.preventDefault === "function") ev.preventDefault();
          if (ev && typeof ev.stopPropagation === "function") ev.stopPropagation();
          if (entry.disabled) return;
          if (cascadeEnabled && entry.submenu && resolveSubmenuConfig(entry)) {
            activeIdx = btnIdx;
            openSubpopoverForIndex(btnIdx, { focusSubmenu: true, forceRebuild: true });
            return;
          }
          if (entry.keepOpen) {
            if (typeof cfg.onSelect === "function") {
              cfg.onSelect(entry.value, entry.raw || entry);
            }
            return;
          }
          close({ restoreFocus: true });
          if (typeof cfg.onSelect === "function") {
            cfg.onSelect(entry.value, entry.raw || entry);
          }
        });

        optionsBox.appendChild(btn);
        if (!entry.disabled) {
          if (isSelected && focusIndex < 0) {
            focusIndex = optionButtons.length;
          }
          optionButtons.push(btn);
          optionEntries.push(entry);
        }
      });

      if (visibleCount === 0 && (q || cfg.emptyText)) {
        var emptyEl = doc.createElement("div");
        emptyEl.className = "mgy-sc-select-empty";
        emptyEl.textContent = cfg.emptyText ? String(cfg.emptyText) : "无匹配项目";
        optionsBox.appendChild(emptyEl);
      }

      activeIdx = focusIndex >= 0 ? focusIndex : (optionButtons.length > 0 ? 0 : -1);
      if (cfg.searchable) {
        syncActiveHighlight();
      }
      if (activeState && activeState.popover === pop) {
        activeState.optionButtons = optionButtons;
      }
    }

    renderOptionsList(searchInput ? searchInput.value : "");

    if (searchInput) {
      searchInput.addEventListener("input", function () {
        renderOptionsList(searchInput.value);
      });
    }

    var footerButtons = [];
    if (cfg.footer) {
      var footerWrap = doc.createElement("div");
      footerWrap.className = "mgy-sc-select-footer";
      if (cfg.footer && typeof cfg.footer === "object" && cfg.footer.nodeType) {
        footerWrap.appendChild(cfg.footer);
      } else {
        var rawFooters = Array.isArray(cfg.footer) ? cfg.footer : [cfg.footer];
        var isMultiFooter = Array.isArray(cfg.footer);
        rawFooters.forEach(function (fRaw, fIdx) {
          if (!fRaw) return;
          if (typeof fRaw === "object" && fRaw.type === "divider") {
            var explicitDiv = doc.createElement("div");
            explicitDiv.className = "mgy-sc-select-footer-divider";
            explicitDiv.setAttribute("role", "separator");
            footerWrap.appendChild(explicitDiv);
            return;
          }
          var fObj = typeof fRaw === "string" ? { label: fRaw } : fRaw;
          if (fObj.divider && fIdx > 0) {
            var divEl = doc.createElement("div");
            divEl.className = "mgy-sc-select-footer-divider";
            divEl.setAttribute("role", "separator");
            footerWrap.appendChild(divEl);
          }
          var fSelected = Boolean(fObj.selected);
          var fBtn = doc.createElement("button");
          fBtn.type = "button";
          fBtn.className = "mgy-sc-select-footer-btn" + (fSelected ? " is-selected" : "");
          if (fObj.testId) {
            fBtn.setAttribute("data-testid", String(fObj.testId));
          }
          if (fObj.value !== undefined) {
            fBtn.setAttribute("data-value", String(fObj.value));
          }
          if (fObj.selected !== undefined) {
            fBtn.setAttribute("aria-selected", fSelected ? "true" : "false");
          }

          if (fObj.leadingIcon) {
            var fLead = doc.createElement("span");
            fLead.className = "mgy-sc-select-leading";
            appendIconNode(fLead, fObj.leadingIcon);
            fBtn.appendChild(fLead);
          }

          var fMain = doc.createElement("span");
          fMain.className = "mgy-sc-select-opt-main";
          var fRow = doc.createElement("span");
          fRow.className = "mgy-sc-select-opt-row";
          var fSpan = doc.createElement("span");
          fSpan.className = "mgy-sc-select-opt-title";
          fSpan.textContent = String(fObj.label || "");
          fRow.appendChild(fSpan);
          fMain.appendChild(fRow);
          fBtn.appendChild(fMain);

          var showLegacyArrow = !isMultiFooter && !fObj.hideArrow && !fObj.leadingIcon && !fSelected;
          var showExplicitArrow = Boolean(fObj.showArrow) && !fSelected;
          if (fSelected || fObj.trailingIcon || showLegacyArrow || showExplicitArrow) {
            var fTrail = doc.createElement("span");
            fTrail.className = "mgy-sc-select-trailing";
            if (fObj.trailingIcon) {
              appendIconNode(fTrail, fObj.trailingIcon);
            }
            if (fSelected && !fObj.hideCheck) {
              var fChk = createSvgIcon(14, "M20 6L9 17l-5-5", "mgy-sc-select-check", "1.8");
              if (fChk) fTrail.appendChild(fChk);
            } else if (showLegacyArrow || showExplicitArrow) {
              var chevRight = createSvgIcon(13, "M9 6l6 6-6 6", "mgy-sc-select-footer-arrow", "1.7");
              if (chevRight) fTrail.appendChild(chevRight);
            }
            fBtn.appendChild(fTrail);
          }

          fBtn.addEventListener("mouseenter", function () {
            if (cascadeEnabled) scheduleCloseSubpopover();
          });

          fBtn.addEventListener("click", function (ev) {
            if (ev && typeof ev.preventDefault === "function") ev.preventDefault();
            if (ev && typeof ev.stopPropagation === "function") ev.stopPropagation();
            close({ restoreFocus: true });
            if (typeof fObj.onClick === "function") {
              fObj.onClick(fObj);
            }
          });
          footerWrap.appendChild(fBtn);
          footerButtons.push(fBtn);
        });
      }
      pop.appendChild(footerWrap);
    }

    var host = doc.body || doc.documentElement;
    if (host && typeof host.appendChild === "function") {
      host.appendChild(pop);
    }

    var placementInfo = positionPopover(pop, trigger, cfg, normalized.length);
    cascadeEnabled = hasAnySubmenu && canCascadeSubmenu(pop, cfg, maxSubMinWidth);

    if (trigger) {
      if (trigger.classList && typeof trigger.classList.add === "function") {
        trigger.classList.add("is-open");
      }
      if (typeof trigger.setAttribute === "function") {
        trigger.setAttribute("aria-expanded", "true");
      }
    }

    var focusAt = function (idx, keepSearchFocus) {
      if (idx < 0 || idx >= optionButtons.length) return;
      activeIdx = idx;
      focusInSubmenu = false;
      syncActiveHighlight();
      syncSubActiveHighlight();
      var targetBtn = optionButtons[idx];
      if (targetBtn && typeof targetBtn.scrollIntoView === "function") {
        try { targetBtn.scrollIntoView({ block: "nearest" }); } catch (_) {}
      }
      if (cascadeEnabled) {
        var focusedEntry = optionEntries[idx];
        if (focusedEntry && focusedEntry.submenu) {
          openSubpopoverForIndex(idx, { focusSubmenu: false });
        } else {
          closeSubpopover();
        }
      }
      if (keepSearchFocus && searchInput) {
        return;
      }
      if (targetBtn && typeof targetBtn.focus === "function") {
        try {
          targetBtn.focus({ preventScroll: true });
        } catch (_) {
          try { targetBtn.focus(); } catch (__) {}
        }
      }
    };

    var onDocPointerDown = function (ev) {
      var t = ev && ev.target;
      if (
        t &&
        (nodeContains(pop, t) ||
          (subPopover && nodeContains(subPopover, t)) ||
          (hoverBridge && nodeContains(hoverBridge, t)) ||
          (trigger && nodeContains(trigger, t)))
      ) {
        return;
      }
      close({ restoreFocus: false });
    };

    var onWinScroll = function (ev) {
      var t = ev && ev.target;
      if (
        t &&
        (nodeContains(pop, t) ||
          (subPopover && nodeContains(subPopover, t)) ||
          (hoverBridge && nodeContains(hoverBridge, t)))
      ) {
        return;
      }
      if (!scrollTargetAffectsTrigger(t, trigger, doc, global)) return;
      close({ restoreFocus: false });
    };

    var onWinResize = function () {
      close({ restoreFocus: false });
    };

    var onDocKeyDown = function (ev) {
      if (!ev || !activeState || activeState.popover !== pop) return;
      var key = ev.key;
      var isTypingInSearch = Boolean(searchInput && doc.activeElement === searchInput);
      if (key === "Escape") {
        if (typeof ev.preventDefault === "function") ev.preventDefault();
        if (typeof ev.stopPropagation === "function") ev.stopPropagation();
        if (typeof cfg.onEscape === "function" && cfg.onEscape() === true) {
          return;
        }
        close({ restoreFocus: true });
        return;
      }
      if (key === "Tab") {
        close({ restoreFocus: false });
        return;
      }

      var curFocus = doc.activeElement;
      if (subPopover && subOptionButtons.indexOf(curFocus) >= 0) {
        focusInSubmenu = true;
        subActiveIdx = subOptionButtons.indexOf(curFocus);
      } else if (optionButtons.indexOf(curFocus) >= 0) {
        focusInSubmenu = false;
        activeIdx = optionButtons.indexOf(curFocus);
      }

      if (focusInSubmenu && subPopover && subOptionButtons.length > 0) {
        if (key === "ArrowLeft") {
          if (typeof ev.preventDefault === "function") ev.preventDefault();
          if (typeof ev.stopPropagation === "function") ev.stopPropagation();
          focusInSubmenu = false;
          syncSubActiveHighlight();
          var parentBtn = subParentIdx >= 0 ? optionButtons[subParentIdx] : null;
          if (parentBtn && typeof parentBtn.focus === "function") {
            try {
              parentBtn.focus({ preventScroll: true });
            } catch (_) {
              try { parentBtn.focus(); } catch (__) {}
            }
          }
          return;
        }
        if (key === "ArrowDown") {
          if (typeof ev.preventDefault === "function") ev.preventDefault();
          if (typeof ev.stopPropagation === "function") ev.stopPropagation();
          var nextSub = subActiveIdx < 0 ? 0 : (subActiveIdx + 1) % subOptionButtons.length;
          focusSubAt(nextSub);
          return;
        }
        if (key === "ArrowUp") {
          if (typeof ev.preventDefault === "function") ev.preventDefault();
          if (typeof ev.stopPropagation === "function") ev.stopPropagation();
          var prevSub = subActiveIdx < 0
            ? subOptionButtons.length - 1
            : (subActiveIdx - 1 + subOptionButtons.length) % subOptionButtons.length;
          focusSubAt(prevSub);
          return;
        }
        if (key === "Home") {
          if (typeof ev.preventDefault === "function") ev.preventDefault();
          if (typeof ev.stopPropagation === "function") ev.stopPropagation();
          focusSubAt(0);
          return;
        }
        if (key === "End") {
          if (typeof ev.preventDefault === "function") ev.preventDefault();
          if (typeof ev.stopPropagation === "function") ev.stopPropagation();
          focusSubAt(subOptionButtons.length - 1);
          return;
        }
        if (key === "Enter" || key === " ") {
          var subPickIdx = subActiveIdx >= 0 ? subActiveIdx : 0;
          var subPicked = subOptionEntries[subPickIdx];
          if (subPicked && !subPicked.disabled) {
            if (typeof ev.preventDefault === "function") ev.preventDefault();
            if (typeof ev.stopPropagation === "function") ev.stopPropagation();
            commitSubOption(subPicked);
          }
          return;
        }
      }

      if (footerButtons.indexOf(curFocus) >= 0 && (key === "Enter" || key === " ")) {
        if (typeof ev.preventDefault === "function") ev.preventDefault();
        if (typeof ev.stopPropagation === "function") ev.stopPropagation();
        curFocus.click();
        return;
      }

      if (!optionButtons.length) return;

      if (key === "ArrowRight" && !isTypingInSearch && cascadeEnabled) {
        var rightIdx = activeIdx >= 0 ? activeIdx : 0;
        var rightEntry = optionEntries[rightIdx];
        if (rightEntry && !rightEntry.disabled && rightEntry.submenu && resolveSubmenuConfig(rightEntry)) {
          if (typeof ev.preventDefault === "function") ev.preventDefault();
          if (typeof ev.stopPropagation === "function") ev.stopPropagation();
          openSubpopoverForIndex(rightIdx, { focusSubmenu: true });
        }
        return;
      }

      if (key === "ArrowDown") {
        if (typeof ev.preventDefault === "function") ev.preventDefault();
        if (typeof ev.stopPropagation === "function") ev.stopPropagation();
        var nextIdx = activeIdx < 0 ? 0 : (activeIdx + 1) % optionButtons.length;
        focusAt(nextIdx, isTypingInSearch);
      } else if (key === "ArrowUp") {
        if (typeof ev.preventDefault === "function") ev.preventDefault();
        if (typeof ev.stopPropagation === "function") ev.stopPropagation();
        var prevIdx = activeIdx < 0 ? optionButtons.length - 1 : (activeIdx - 1 + optionButtons.length) % optionButtons.length;
        focusAt(prevIdx, isTypingInSearch);
      } else if (key === "Home" && !isTypingInSearch) {
        if (typeof ev.preventDefault === "function") ev.preventDefault();
        if (typeof ev.stopPropagation === "function") ev.stopPropagation();
        focusAt(0, false);
      } else if (key === "End" && !isTypingInSearch) {
        if (typeof ev.preventDefault === "function") ev.preventDefault();
        if (typeof ev.stopPropagation === "function") ev.stopPropagation();
        focusAt(optionButtons.length - 1, false);
      } else if (key === "Enter" || (key === " " && !isTypingInSearch)) {
        var pickIdx = activeIdx >= 0 ? activeIdx : 0;
        var entry = optionEntries[pickIdx];
        if (entry && !entry.disabled) {
          if (typeof ev.preventDefault === "function") ev.preventDefault();
          if (typeof ev.stopPropagation === "function") ev.stopPropagation();
          if (cascadeEnabled && entry.submenu && resolveSubmenuConfig(entry)) {
            openSubpopoverForIndex(pickIdx, { focusSubmenu: true, forceRebuild: true });
            return;
          }
          if (entry.keepOpen) {
            if (typeof cfg.onSelect === "function") {
              cfg.onSelect(entry.value, entry.raw || entry);
            }
            return;
          }
          close({ restoreFocus: true });
          if (typeof cfg.onSelect === "function") {
            cfg.onSelect(entry.value, entry.raw || entry);
          }
        }
      }
    };

    if (typeof doc.addEventListener === "function") {
      doc.addEventListener("pointerdown", onDocPointerDown, true);
      doc.addEventListener("keydown", onDocKeyDown, true);
    }
    if (global && typeof global.addEventListener === "function") {
      global.addEventListener("scroll", onWinScroll, true);
      global.addEventListener("resize", onWinResize, { passive: true });
    }

    var cleanup = function () {
      clearSubHideTimer();
      if (typeof doc.removeEventListener === "function") {
        doc.removeEventListener("pointerdown", onDocPointerDown, true);
        doc.removeEventListener("keydown", onDocKeyDown, true);
      }
      if (global && typeof global.removeEventListener === "function") {
        global.removeEventListener("scroll", onWinScroll, true);
        global.removeEventListener("resize", onWinResize);
      }
    };

    activeState = {
      popover: pop,
      subPopover: null,
      hoverBridge: null,
      trigger: trigger,
      searchInput: searchInput,
      optionButtons: optionButtons,
      footerButtons: footerButtons,
      focusAt: focusAt,
      onClose: cfg.onClose || null,
      cleanup: cleanup,
      placement: placementInfo,
      cascadeEnabled: cascadeEnabled,
    };

    if (cascadeEnabled && cfg.autoOpenSubmenu !== false && focusIndex >= 0) {
      var initSelEntry = optionEntries[focusIndex];
      if (initSelEntry && initSelEntry.submenu) {
        openSubpopoverForIndex(focusIndex, { focusSubmenu: false });
      }
    } else {
      syncSubmenuParentHighlight();
    }

    if (cfg.autoFocus !== false) {
      var isCoarsePointer = false;
      try {
        if (global && typeof global.matchMedia === "function") {
          var mq = global.matchMedia("(pointer: coarse)");
          isCoarsePointer = Boolean(mq && mq.matches);
        }
      } catch (_) {}
      if (searchInput) {
        if (!isCoarsePointer && typeof searchInput.focus === "function") {
          try {
            searchInput.focus({ preventScroll: true });
          } catch (_) {
            try { searchInput.focus(); } catch (__) {}
          }
        }
      } else if (activeIdx >= 0) {
        var initBtn = optionButtons[activeIdx];
        if (initBtn && typeof initBtn.focus === "function") {
          try {
            initBtn.focus({ preventScroll: true });
          } catch (_) {
            try { initBtn.focus(); } catch (__) {}
          }
        }
      }
    }

    return {
      popover: pop,
      get subPopover() { return subPopover; },
      searchInput: searchInput,
      placement: placementInfo,
      cascadeEnabled: cascadeEnabled,
      focusOption: focusAt,
      openSubmenuAt: function (idx, focusSub) {
        return openSubpopoverForIndex(idx, { focusSubmenu: Boolean(focusSub), forceRebuild: true });
      },
      close: function () { close({ restoreFocus: true }); },
    };
  }

  function emitTriggerEvents(triggerEl, value, option) {
    if (!triggerEl || typeof triggerEl.dispatchEvent !== "function") return;
    var makeEv = function (type) {
      if (typeof global.CustomEvent === "function") {
        try {
          return new global.CustomEvent(type, {
            bubbles: true,
            detail: { value: value, option: option },
          });
        } catch (_) {}
      }
      if (typeof global.Event === "function") {
        try {
          return new global.Event(type, { bubbles: true });
        } catch (_) {}
      }
      return { type: type, target: triggerEl, detail: { value: value, option: option } };
    };
    triggerEl.dispatchEvent(makeEv("input"));
    triggerEl.dispatchEvent(makeEv("change"));
  }

  function mount(triggerEl, options) {
    if (!triggerEl) return null;
    ensureStyles();
    var doc = getDoc();
    var opts = options || {};

    if (!triggerEl.type && triggerEl.tagName && String(triggerEl.tagName).toUpperCase() === "BUTTON") {
      triggerEl.type = "button";
    }
    if (triggerEl.classList && typeof triggerEl.classList.add === "function") {
      triggerEl.classList.add("mgy-sc-select-trigger");
    } else {
      var curCls = String(triggerEl.className || "");
      if (curCls.indexOf("mgy-sc-select-trigger") < 0) {
        triggerEl.className = (curCls ? curCls + " " : "") + "mgy-sc-select-trigger";
      }
    }
    if (typeof triggerEl.setAttribute === "function") {
      triggerEl.setAttribute("aria-haspopup", "listbox");
      triggerEl.setAttribute("aria-expanded", "false");
    }

    var labelEl = typeof triggerEl.querySelector === "function"
      ? triggerEl.querySelector(".mgy-sc-select-label")
      : null;
    if (!labelEl && doc && typeof doc.createElement === "function" && typeof triggerEl.appendChild === "function") {
      triggerEl.textContent = "";
      labelEl = doc.createElement("span");
      labelEl.className = "mgy-sc-select-label";
      triggerEl.appendChild(labelEl);
      var chev = createSvgIcon(12, "M6 9l6 6 6-6", "mgy-sc-select-chevron", "1.7");
      if (chev) triggerEl.appendChild(chev);
    }

    var itemsList = [];
    var optionList = [];
    var currentValue = "";
    var destroyed = false;

    function rebuildOptions(nextRaw) {
      var arr = Array.isArray(nextRaw) ? nextRaw : [];
      itemsList = [];
      optionList = [];
      for (var i = 0; i < arr.length; i++) {
        var norm = normalizeItem(arr[i]);
        if (!norm) continue;
        itemsList.push(norm);
        if (norm.type === "option") {
          optionList.push({
            value: norm.value,
            label: norm.label,
            text: norm.label,
            textContent: norm.label,
            subtitle: norm.subtitle,
            badge: norm.badge,
            group: norm.group,
            disabled: norm.disabled,
            selected: false,
          });
        }
      }
      triggerEl.options = optionList;
    }

    function syncVisualState() {
      var matched = null;
      var matchedIdx = -1;
      for (var i = 0; i < optionList.length; i++) {
        var isMatch = optionList[i].value === currentValue;
        optionList[i].selected = isMatch;
        if (isMatch && matchedIdx < 0) {
          matched = optionList[i];
          matchedIdx = i;
        }
      }
      triggerEl.selectedIndex = matchedIdx;
      if (!triggerEl.dataset) triggerEl.dataset = {};
      triggerEl.dataset.value = currentValue;
      if (typeof triggerEl.setAttribute === "function") {
        triggerEl.setAttribute("data-value", currentValue);
      }
      var display = matched ? matched.label : (opts.placeholder || "");
      if (typeof opts.formatTriggerLabel === "function") {
        display = opts.formatTriggerLabel(matched, currentValue);
      }
      var targetLabelEl = labelEl || triggerEl;
      while (targetLabelEl.children && targetLabelEl.children.length > 0) {
        if (targetLabelEl === triggerEl && targetLabelEl.children[0].classList && targetLabelEl.children[0].classList.contains("mgy-sc-select-chevron")) {
          break;
        }
        safeRemove(targetLabelEl.children[0]);
      }
      if (display && typeof display === "object" && display.nodeType) {
        targetLabelEl.textContent = "";
        if (typeof targetLabelEl.appendChild === "function") {
          targetLabelEl.appendChild(display);
        }
      } else if (display && typeof display === "object" && ("primary" in display) && doc && typeof doc.createElement === "function" && typeof targetLabelEl.appendChild === "function") {
        targetLabelEl.textContent = "";
        var primarySpan = doc.createElement("span");
        primarySpan.className = display.primaryClass ? String(display.primaryClass) : "mgy-sc-select-label-primary";
        primarySpan.textContent = String(display.primary == null ? "" : display.primary);
        targetLabelEl.appendChild(primarySpan);
        var suffixText = display.suffix == null ? "" : String(display.suffix).trim();
        if (suffixText) {
          var suffixSpan = doc.createElement("span");
          suffixSpan.className = display.suffixClass ? String(display.suffixClass) : "mgy-sc-select-label-suffix";
          suffixSpan.textContent = " " + suffixText;
          targetLabelEl.appendChild(suffixSpan);
        }
      } else {
        targetLabelEl.textContent = String(display == null ? "" : display);
      }
    }

    function applyValueInternal(val, setOpts) {
      var sOpts = setOpts || {};
      var nextVal = val == null ? "" : String(val);
      if (nextVal === "" && optionList.length > 0 && !optionList.some(function (o) { return o.value === ""; }) && sOpts.fallbackFirst) {
        nextVal = optionList[0].value;
      }
      var prevVal = currentValue;
      currentValue = nextVal;
      syncVisualState();
      if (sOpts.emit && prevVal !== currentValue) {
        var selOpt = optionList[triggerEl.selectedIndex] || null;
        emitTriggerEvents(triggerEl, currentValue, selOpt);
        if (typeof opts.onChange === "function") {
          opts.onChange(currentValue, selOpt);
        }
      }
      return currentValue;
    }

    try {
      Object.defineProperty(triggerEl, "value", {
        configurable: true,
        enumerable: true,
        get: function () { return currentValue; },
        set: function (v) { applyValueInternal(v, { emit: false }); },
      });
    } catch (_) {
      triggerEl.value = currentValue;
    }

    var initialRaw = opts.options || opts.items || triggerEl.options || [];
    var initialVal = opts.value !== undefined
      ? opts.value
      : (triggerEl.getAttribute && triggerEl.getAttribute("data-value")) || "";
    rebuildOptions(initialRaw);
    applyValueInternal(initialVal, { emit: false, fallbackFirst: opts.fallbackFirst !== false && initialVal === "" });

    function openControllerPopover() {
      if (destroyed || triggerEl.disabled) return null;
      if (typeof opts.customOpen === "function") {
        return opts.customOpen();
      }
      return open({
        trigger: triggerEl,
        items: itemsList,
        value: currentValue,
        header: typeof opts.header === "function" ? opts.header() : opts.header,
        footer: typeof opts.footer === "function" ? opts.footer() : opts.footer,
        align: opts.align,
        preferPlacement: opts.preferPlacement,
        minWidth: opts.minWidth,
        maxWidth: opts.maxWidth,
        ariaLabel: opts.ariaLabel || (triggerEl.getAttribute && triggerEl.getAttribute("aria-label")),
        onSelect: function (pickedVal) {
          applyValueInternal(pickedVal, { emit: true });
        },
        onClose: opts.onClose,
      });
    }

    var onTriggerClick = function (ev) {
      if (destroyed || triggerEl.disabled) return;
      if (ev && typeof ev.preventDefault === "function") ev.preventDefault();
      if (ev && typeof ev.stopPropagation === "function") ev.stopPropagation();
      if (activeState && activeState.trigger === triggerEl) {
        close({ restoreFocus: true });
      } else {
        openControllerPopover();
      }
    };

    var onTriggerKeyDown = function (ev) {
      if (destroyed || triggerEl.disabled || !ev) return;
      if (ev.key === "ArrowDown" || ev.key === "ArrowUp" || ev.key === "Enter" || ev.key === " ") {
        if (typeof ev.preventDefault === "function") ev.preventDefault();
        if (typeof ev.stopPropagation === "function") ev.stopPropagation();
        if (!activeState || activeState.trigger !== triggerEl) {
          var handle = openControllerPopover();
          if (handle && ev.key === "ArrowUp" && activeState && activeState.optionButtons.length > 0 && triggerEl.selectedIndex < 0) {
            handle.focusOption(activeState.optionButtons.length - 1);
          }
        }
      } else if (ev.key === "Escape" && activeState && activeState.trigger === triggerEl) {
        if (typeof ev.preventDefault === "function") ev.preventDefault();
        if (typeof ev.stopPropagation === "function") ev.stopPropagation();
        close({ restoreFocus: true });
      }
    };

    if (typeof triggerEl.addEventListener === "function") {
      triggerEl.addEventListener("click", onTriggerClick);
      triggerEl.addEventListener("keydown", onTriggerKeyDown);
    }

    return {
      element: triggerEl,
      setOptions: function (nextOptions, nextValue) {
        rebuildOptions(nextOptions);
        var targetVal = nextValue !== undefined ? nextValue : currentValue;
        var hasTarget = optionList.some(function (o) { return o.value === String(targetVal == null ? "" : targetVal); });
        if (!hasTarget && optionList.length > 0 && opts.fallbackFirst !== false) {
          targetVal = optionList[0].value;
        }
        applyValueInternal(targetVal, { emit: false });
      },
      setValue: function (val, setOpts) {
        return applyValueInternal(val, setOpts);
      },
      getValue: function () {
        return currentValue;
      },
      refreshLabel: function () {
        syncVisualState();
      },
      open: openControllerPopover,
      close: function () {
        if (activeState && activeState.trigger === triggerEl) {
          close({ restoreFocus: true });
        }
      },
      destroy: function () {
        destroyed = true;
        if (activeState && activeState.trigger === triggerEl) {
          close({ restoreFocus: false });
        }
        if (typeof triggerEl.removeEventListener === "function") {
          triggerEl.removeEventListener("click", onTriggerClick);
          triggerEl.removeEventListener("keydown", onTriggerKeyDown);
        }
      },
    };
  }

  global.AgySelect = {
    POPOVER_ID: POPOVER_ID,
    SUBPOPOVER_ID: SUBPOPOVER_ID,
    HOVER_BRIDGE_ID: HOVER_BRIDGE_ID,
    GAP_PX: GAP_PX,
    CASCADE_MIN_VW: CASCADE_MIN_VW,
    open: open,
    close: close,
    mount: mount,
    isOpen: function () { return Boolean(activeState); },
    isOpenFor: function (triggerEl) { return Boolean(activeState && triggerEl && activeState.trigger === triggerEl); },
  };
})(typeof window !== "undefined" ? window : globalThis);
