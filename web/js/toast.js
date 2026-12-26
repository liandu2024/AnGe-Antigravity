(function (global) {
  "use strict";

  const DURATION_MS = 3000;
  const EXIT_MS = 180;

  function resolveContainer(containerOrId) {
    if (!containerOrId) return null;
    if (typeof containerOrId === "string") {
      return typeof document !== "undefined" ? document.getElementById(containerOrId) : null;
    }
    return containerOrId;
  }

  function isErrorLevel(levelOrBool) {
    return levelOrBool === true || levelOrBool === "error";
  }

  function show(containerOrId, msg, levelOrBool, options) {
    const box = resolveContainer(containerOrId);
    if (!box || !msg) return null;

    const opts = options || {};
    const errFlag = isErrorLevel(levelOrBool);
    const baseClass = opts.baseClass || "toast";
    const successClass = opts.successClass || "toast-success";
    const errorClass = opts.errorClass || "toast-error";
    const leavingClass = opts.leavingClass || "is-leaving";
    const durationMs = DURATION_MS;
    const exitMs = typeof opts.exitMs === "number" && opts.exitMs >= 0 ? opts.exitMs : EXIT_MS;

    const el = document.createElement("div");
    el.className = baseClass + " " + (errFlag ? errorClass : successClass);
    if (typeof el.setAttribute === "function") {
      el.setAttribute("role", errFlag ? "alert" : "status");
    }
    el.textContent = String(msg);

    let dismissed = false;
    let timerId = null;
    const dismiss = function () {
      if (dismissed) return;
      dismissed = true;
      if (timerId !== null) {
        clearTimeout(timerId);
        timerId = null;
      }
      if (el.classList && typeof el.classList.add === "function") {
        el.classList.add(leavingClass);
      }
      setTimeout(function () {
        if (typeof el.remove === "function") {
          el.remove();
        } else if (el.parentNode && typeof el.parentNode.removeChild === "function") {
          el.parentNode.removeChild(el);
        }
      }, exitMs);
    };

    if (typeof el.addEventListener === "function") {
      el.addEventListener("click", dismiss);
    }
    box.appendChild(el);
    timerId = setTimeout(dismiss, durationMs);

    return {
      element: el,
      dismiss: dismiss,
      durationMs: durationMs,
    };
  }

  global.AgyToast = {
    DURATION_MS: DURATION_MS,
    EXIT_MS: EXIT_MS,
    show: show,
    isErrorLevel: isErrorLevel,
  };
})(typeof window !== "undefined" ? window : globalThis);
