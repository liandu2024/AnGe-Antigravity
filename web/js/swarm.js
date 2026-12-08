// web/js/swarm.js — Antigravity Onyx Full-Page Swarm Manager for MultiGravity Web PWA

const SwarmManager = (() => {
  let activeCascadeId = null;
  let swarmBrief = null;
  let swarmSnapshot = null;
  let activeTab = "overview";
  let graphSubView = "hive"; // "hive" (default, parity with desktop) | "mentions"
  let hiveSelectedCellId = null;
  let graphHideInactive = false;
  let selectedTopoNode = null;
  let activeEntryTitle = "";
  let isOpen = false;
  let pushedHistoryState = false;
  let closeAnimTimer = null;
  let pollTimer = null;
  let fetchingSnapshot = false;
  let consecutiveFailures = 0;
  let lastETag = "";
  let loadingEarlier = false;
  let hasInitialBoardScroll = false;

  const SWARM_PAGE_SIZE = 80;
  const SWARM_MAX_MESSAGES = 600;

  const SVG_SWARM_NODES = `<svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><circle cx="12" cy="5" r="2.25"></circle><circle cx="5.5" cy="17.5" r="2.25"></circle><circle cx="18.5" cy="17.5" r="2.25"></circle><line x1="10.8" y1="7" x2="6.7" y2="15.5"></line><line x1="13.2" y1="7" x2="17.3" y2="15.5"></line><line x1="7.75" y1="17.5" x2="16.25" y2="17.5"></line></svg>`;
  const SVG_BACK = `<svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.1" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><polyline points="15 18 9 12 15 6"></polyline></svg>`;
  const SVG_CHEVRON_RIGHT = `<svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.1" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><polyline points="9 18 15 12 9 6"></polyline></svg>`;
  const SVG_ARROW_UP = `<svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><line x1="12" y1="19" x2="12" y2="5"></line><polyline points="5 12 12 5 19 12"></polyline></svg>`;
  const SVG_ARROW_DOWN = `<svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.1" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><line x1="12" y1="5" x2="12" y2="19"></line><polyline points="19 12 12 19 5 12"></polyline></svg>`;
  const SVG_ALERT_CIRCLE = `<svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><circle cx="12" cy="12" r="9.5"></circle><line x1="12" y1="8" x2="12" y2="12.5"></line><line x1="12" y1="16" x2="12.01" y2="16"></line></svg>`;
  const SVG_BELL = `<svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M18 8A6 6 0 0 0 6 8c0 7-3 9-3 9h18s-3-2-3-9"></path><path d="M13.73 21a2 2 0 0 1-3.46 0"></path></svg>`;
  const SVG_TERMINAL = `<svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><polyline points="4 17 10 11 4 5"></polyline><line x1="12" y1="19" x2="20" y2="19"></line></svg>`;
  const SVG_HEXAGON = `<svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><polygon points="12 2.5 20.5 7.25 20.5 16.75 12 21.5 3.5 16.75 3.5 7.25"></polygon></svg>`;
  const SVG_GRAPH_LINKS = `<svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><circle cx="12" cy="5.5" r="2.2"></circle><circle cx="5.5" cy="17.5" r="2.2"></circle><circle cx="18.5" cy="17.5" r="2.2"></circle><line x1="10.7" y1="7.4" x2="6.7" y2="15.5"></line><line x1="13.3" y1="7.4" x2="17.3" y2="15.5"></line><line x1="7.8" y1="17.5" x2="16.2" y2="17.5"></line></svg>`;

  function tr(key) {
    return typeof t === "function" ? t(key) : key;
  }

  function notifyToast(msg, duration = 2600) {
    if (typeof showToast === "function") {
      showToast(msg, duration);
      return;
    }
    if (typeof window !== "undefined" && typeof window.showToast === "function") {
      window.showToast(msg, duration);
    }
  }

  function prefersReducedMotion() {
    try {
      return Boolean(window.matchMedia && window.matchMedia("(prefers-reduced-motion: reduce)").matches);
    } catch (_) {
      return false;
    }
  }

  function init() {
    createSwarmUI();
    window.addEventListener("hashchange", () => {
      if (isOpen) {
        closeSwarmPage({ skipHistoryBack: true, instant: true });
      }
    });
    window.addEventListener("popstate", () => {
      if (isOpen && !(history.state && history.state.agySwarmOpen)) {
        pushedHistoryState = false;
        closeSwarmPage({ fromPopState: true });
      }
    });
    document.addEventListener("keydown", (e) => {
      if (e.key === "Escape" && isOpen) {
        e.preventDefault();
        toggleSwarmModal(false);
      }
    });
    document.addEventListener("visibilitychange", () => {
      if (document.visibilityState === "visible" && isOpen) {
        fetchSnapshot(true);
      }
    });
    // Fallback click delegation for Swarm entry cards if phase3.js has not intercepted
    document.addEventListener("click", (e) => {
      if (e.defaultPrevented) return;
      const target = e.target && typeof e.target.closest === "function"
        ? e.target.closest('a.swarm-entry-card, a[data-swarm-entry="1"], a[href^="sidecar://swarm"]')
        : null;
      if (!target) return;
      e.preventDefault();
      const entryTitle = String(
        target.querySelector?.(".swarm-entry-title")?.textContent || target.textContent || ""
      ).trim();
      toggleSwarmModal(true, entryTitle ? { entryTitle } : {});
    });
  }

  function createSwarmUI() {
    // 1. Swarm Header Pill (inside chat header / mobile collapsible secondary action tray)
    if (!document.getElementById("swarm-header-pill")) {
      const headerRight =
        document.getElementById("agy-chat-tray-swarm") ||
        document.querySelector(".agy-chat-header-right") ||
        document.querySelector(".chat-header-actions") ||
        document.querySelector(".header-right") ||
        document.querySelector("#agy-chat-header");
      if (headerRight) {
        const pill = document.createElement("button");
        pill.id = "swarm-header-pill";
        pill.type = "button";
        pill.className = "swarm-header-pill hidden";
        pill.innerHTML = `
          <span class="swarm-pill-icon" aria-hidden="true">${SVG_SWARM_NODES}</span>
          <span class="swarm-dot" aria-hidden="true"></span>
          <span class="swarm-pill-title">${escapeHtml(tr("蜂群协作"))}</span>
          <span class="swarm-pill-badge tabular-nums" id="swarm-pill-badge">0</span>
        `;
        pill.onclick = () => toggleSwarmModal(true);
        headerRight.prepend(pill);
      }
    }

    // 2. Push-in Full-Page Swarm System View (mounted inside #view-chat so desktop sidebar stays visible)
    if (!document.getElementById("swarm-modal")) {
      const modal = document.createElement("div");
      modal.id = "swarm-modal";
      modal.className = "swarm-modal-overlay swarm-page-overlay hidden";
      modal.setAttribute("role", "region");
      modal.setAttribute("aria-label", tr("蜂群协作"));
      modal.setAttribute("aria-hidden", "true");
      modal.innerHTML = `
        <div class="swarm-page-shell">
          <header class="swarm-page-header">
            <div class="swarm-header-bar">
              <button type="button" class="swarm-close-btn swarm-back-btn" id="swarm-close-btn" aria-label="${escapeHtml(tr("返回"))}" title="${escapeHtml(tr("返回"))}">
                ${SVG_BACK}
              </button>
              <h1 class="swarm-page-title" id="swarm-modal-title">${escapeHtml(tr("蜂群协作"))}</h1>
              <div class="swarm-phase-tag" id="swarm-phase-tag">
                <span class="swarm-phase-dot" aria-hidden="true"></span>
                <span class="swarm-phase-label" id="swarm-phase-label">${escapeHtml(tr("待命中"))}</span>
              </div>
              <button type="button" class="agy-icon-btn agy-sheet-fullscreen-btn" data-agy-fullscreen-toggle="1" aria-label="${escapeHtml(tr("全屏展开"))}" title="${escapeHtml(tr("全屏展开"))}" aria-pressed="false">
                <svg class="agy-fs-icon-expand" width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><polyline points="15 3 21 3 21 9"></polyline><polyline points="9 21 3 21 3 15"></polyline><line x1="21" y1="3" x2="14" y2="10"></line><line x1="3" y1="21" x2="10" y2="14"></line></svg>
                <svg class="agy-fs-icon-exit hidden" width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><polyline points="4 14 10 14 10 20"></polyline><polyline points="20 10 14 10 14 4"></polyline><line x1="14" y1="10" x2="21" y2="3"></line><line x1="3" y1="21" x2="10" y2="14"></line></svg>
              </button>
            </div>
            <nav class="swarm-tabs-nav" role="tablist" aria-label="${escapeHtml(tr("蜂群视图切换"))}">
              <button type="button" class="swarm-tab-btn active" role="tab" aria-selected="true" data-tab="overview">${escapeHtml(tr("综述"))}</button>
              <button type="button" class="swarm-tab-btn" role="tab" aria-selected="false" data-tab="board"><span>${escapeHtml(tr("消息板"))}</span><span class="swarm-tab-count tabular-nums" id="swarm-tab-board-count"></span></button>
              <button type="button" class="swarm-tab-btn" role="tab" aria-selected="false" data-tab="members"><span>${escapeHtml(tr("成员"))}</span><span class="swarm-tab-count tabular-nums" id="swarm-tab-member-count"></span></button>
              <button type="button" class="swarm-tab-btn" role="tab" aria-selected="false" data-tab="graph">${escapeHtml(tr("协作图"))}</button>
            </nav>
          </header>
          <div class="swarm-modal-body" id="swarm-modal-content">
            <div class="swarm-loading">${escapeHtml(tr("正在读取蜂群状态..."))}</div>
          </div>
          <div class="swarm-feedback-dock" id="swarm-feedback-dock">
            <form class="swarm-feedback-form" id="swarm-feedback-form">
              <input type="text" id="swarm-feedback-input" class="swarm-feedback-input" placeholder="${escapeHtml(tr("向协调员发送纠偏或补充指令..."))}" autocomplete="off" />
              <button type="submit" id="swarm-feedback-submit-btn" class="swarm-feedback-send-btn" aria-label="${escapeHtml(tr("发送"))}" title="${escapeHtml(tr("发送"))}">
                ${SVG_ARROW_UP}
              </button>
            </form>
          </div>
          <button
            type="button"
            class="swarm-board-scroll-bottom-btn hidden"
            id="swarm-board-scroll-bottom-btn"
            aria-label="${escapeHtml(tr("直达底部"))}"
            title="${escapeHtml(tr("直达底部"))}"
          >
            ${SVG_ARROW_DOWN}
          </button>
        </div>
      `;

      const host = document.getElementById("view-chat") || document.body;
      host.appendChild(modal);

      const closeBtn = modal.querySelector("#swarm-close-btn");
      if (closeBtn) closeBtn.onclick = () => toggleSwarmModal(false);

      const modalBody = modal.querySelector("#swarm-modal-content");
      const scrollBottomBtn = modal.querySelector("#swarm-board-scroll-bottom-btn");
      if (modalBody && scrollBottomBtn) {
        scrollBottomBtn.onclick = () => {
          modalBody.scrollTo({ top: modalBody.scrollHeight, behavior: prefersReducedMotion() ? "auto" : "smooth" });
        };
        modalBody.addEventListener("scroll", updateBoardScrollBottomBtn, { passive: true });
      }

      const feedbackForm = modal.querySelector("#swarm-feedback-form");
      if (feedbackForm) {
        feedbackForm.addEventListener("submit", handleFeedbackSubmit);
      }

      const tabs = modal.querySelectorAll(".swarm-tab-btn");
      tabs.forEach((btn) => {
        btn.onclick = () => {
          const nextTab = btn.getAttribute("data-tab") || "overview";
          switchTab(nextTab);
        };
      });
    }
  }

  function switchTab(nextTab) {
    const modal = document.getElementById("swarm-modal");
    if (!modal) return;
    activeTab = nextTab;
    const tabs = modal.querySelectorAll(".swarm-tab-btn");
    tabs.forEach((btn) => {
      const isMatch = btn.getAttribute("data-tab") === activeTab;
      btn.classList.toggle("active", isMatch);
      btn.setAttribute("aria-selected", isMatch ? "true" : "false");
    });
    const dock = document.getElementById("swarm-feedback-dock");
    if (dock) {
      dock.classList.toggle("hidden", activeTab !== "overview");
    }
    const content = document.getElementById("swarm-modal-content");
    if (content) {
      content.classList.toggle("is-board-tab", activeTab === "board");
      if (activeTab !== "board") {
        content.scrollTop = 0;
      }
    }
    if (activeTab === "board") {
      hasInitialBoardScroll = false;
    }
    renderCurrentTab();
  }

  function setGraphSubView(nextMode) {
    const normalized = nextMode === "mentions" ? "mentions" : "hive";
    if (graphSubView === normalized) return;
    graphSubView = normalized;
    if (activeTab === "graph") {
      renderCurrentTab();
    }
  }

  async function handleFeedbackSubmit(e) {
    e.preventDefault();
    const inputEl = document.getElementById("swarm-feedback-input");
    const sendBtn = document.getElementById("swarm-feedback-submit-btn");
    if (!inputEl || !sendBtn) return;
    const text = inputEl.value.trim();
    if (!text) return;
    if (!activeCascadeId) {
      notifyToast(tr("发送失败，请稍后再试"));
      return;
    }
    sendBtn.disabled = true;
    sendBtn.classList.add("is-sending");
    try {
      const res = await fetch("/gateway/swarm/feedback", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          cascadeId: activeCascadeId,
          coordinatorId: swarmSnapshot?.coordinatorId || swarmSnapshot?.coordinatorID || swarmBrief?.coordinatorId || activeCascadeId,
          feedback: text,
        }),
      });
      if (res.ok) {
        inputEl.value = "";
        notifyToast(tr("已向协调员发送纠偏指令"));
        fetchSnapshot(true);
      } else {
        notifyToast(tr("发送失败，请稍后再试"));
      }
    } catch (err) {
      notifyToast(`${tr("发送失败")}: ${err?.message || ""}`);
    } finally {
      sendBtn.disabled = false;
      sendBtn.classList.remove("is-sending");
    }
  }

  function updateBoardScrollBottomBtn() {
    const btn = document.getElementById("swarm-board-scroll-bottom-btn");
    const content = document.getElementById("swarm-modal-content");
    if (!btn || !content) return;
    const hasBoardMsgs = isOpen && activeTab === "board" && Boolean(swarmSnapshot?.messages?.length);
    if (!hasBoardMsgs) {
      btn.classList.add("hidden");
      return;
    }
    const overflow = content.scrollHeight - content.clientHeight;
    const distanceFromBottom = overflow - content.scrollTop;
    const shouldShow = overflow > 40 && distanceFromBottom > 80;
    btn.classList.toggle("hidden", !shouldShow);
  }

  function isRoleWorkerMember(name, member) {
    if (member && member.roleWorker) return true;
    const role = String(member?.role || "").trim().toLowerCase();
    if (role && role !== "worker" && role !== "coordinator") return true;
    return /^(?:narrator|monitor)(?:-\d+)?$/i.test(String(name || "").trim());
  }

  function isDonePostText(text) {
    return /^(?:@[A-Za-z0-9_-]+[\s,:–—-]*)*(?:\*\*|\*|`|_)?\[done\]/i.test(String(text || "").trim());
  }

  function isSwarmFinished(snapshot, brief, hasDoneByAgent) {
    const members = Array.isArray(snapshot?.members) ? snapshot.members : [];
    const teamMembers = members.filter((m) => !isRoleWorkerMember(m.name, m));
    const teamWorkingCount = teamMembers.length > 0
      ? teamMembers.filter((m) => !m.killed && m.status === "working").length
      : Number(brief?.workingCount || 0);
    const teamErrorCount = teamMembers.filter((m) => !m.killed && (m.status === "error" || m.status === "stuck")).length;
    if (teamWorkingCount > 0 || teamErrorCount > 0) return false;

    if (snapshot?.finished || brief?.finished) return true;

    const rawPhase = String(brief?.phase || snapshot?.view?.phase?.label || "").trim().toLowerCase();
    if (/done|complete|finish|已完成|完成|结束/.test(rawPhase)) return true;

    const leadMember = teamMembers.find((m) => m.role === "coordinator" || m.name === "coordinator");
    const leadName = String(leadMember?.name || "coordinator").toLowerCase();
    const msgs = Array.isArray(snapshot?.messages) ? snapshot.messages : [];
    for (let i = msgs.length - 1; i >= 0; i--) {
      const m = msgs[i];
      const text = String(m?.text || "");
      if (text.startsWith("[channel]")) continue;
      const sender = String(m?.agent || "").trim();
      if (!sender) continue;
      const senderMember = members.find((x) => String(x.name || "").toLowerCase() === sender.toLowerCase());
      if (isRoleWorkerMember(sender, senderMember)) continue;
      if ((sender.toLowerCase() === leadName || sender.toLowerCase() === "coordinator") && isDonePostText(text)) {
        return true;
      }
      break;
    }

    const nonCoordTeam = teamMembers.filter((m) => m.role !== "coordinator" && String(m.name || "").toLowerCase() !== leadName);
    const hasActivity = Number(snapshot?.totalMessages || brief?.latestSeq || msgs.length || 0) > 0;
    if (
      nonCoordTeam.length > 0 &&
      nonCoordTeam.every((m) => m.killed || (hasActivity && (m.hasDone || (hasDoneByAgent && hasDoneByAgent.has(m.name)))))
    ) {
      return true;
    }

    return false;
  }

  function deriveSwarmStatus() {
    const brief = swarmSnapshot?.brief || swarmBrief;
    const members = Array.isArray(swarmSnapshot?.members) ? swarmSnapshot.members : [];
    const { hasDoneByAgent } = buildAgentPostIndex(swarmSnapshot?.messages, members);
    const rawPhase = String(brief?.phase || swarmSnapshot?.view?.phase?.label || "").trim();
    const lowerPhase = rawPhase.toLowerCase();
    const attentionCount = Number(
      swarmSnapshot?.view?.attention?.length ?? brief?.attentionCount ?? 0
    );
    const teamMembers = members.filter((m) => !isRoleWorkerMember(m.name, m));
    const workingCount = teamMembers.length > 0
      ? teamMembers.filter((m) => !m.killed && m.status === "working").length
      : Number(brief?.workingCount || 0);
    const totalMembers = Number(brief?.totalMembers || members.length || 0);
    const activeMembers = members.length > 0
      ? members.filter((m) => !m.killed).length
      : totalMembers;

    const finished = isSwarmFinished(swarmSnapshot, brief, hasDoneByAgent);
    const phaseLooksRunning = /exec|run|work|active|progress|执行|进行/.test(lowerPhase);
    const phaseLooksPlanning = /plan|init|queue|wait|规划|待命/.test(lowerPhase);
    const latestSeq = Number(swarmSnapshot?.totalMessages || brief?.latestSeq || swarmSnapshot?.messages?.length || 0);

    if (!finished && attentionCount > 0) {
      return {
        tone: "attention",
        label: tr("待处理"),
        badgeText: `${tr("待处理")} · ${attentionCount}`,
        workingCount,
        totalMembers,
        activeMembers,
        attentionCount,
        finished: false,
      };
    }

    if (workingCount > 0 || (phaseLooksRunning && !finished)) {
      const denom = totalMembers > 0 ? totalMembers : Math.max(workingCount, activeMembers);
      return {
        tone: "running",
        label: tr("执行中"),
        badgeText: denom > 0 ? `${tr("执行中")} · ${workingCount}/${denom}` : tr("执行中"),
        workingCount,
        totalMembers,
        activeMembers,
        attentionCount,
        finished: false,
      };
    }

    if (finished) {
      return {
        tone: "done",
        label: tr("已完成"),
        badgeText: tr("已完成"),
        workingCount,
        totalMembers,
        activeMembers,
        attentionCount: 0,
        finished: true,
      };
    }

    if (rawPhase && !phaseLooksPlanning) {
      return {
        tone: "idle",
        label: rawPhase,
        badgeText: rawPhase,
        workingCount,
        totalMembers,
        activeMembers,
        attentionCount,
        finished: false,
      };
    }

    if (latestSeq > 0 && !phaseLooksPlanning) {
      return {
        tone: "idle",
        label: tr("待命中"),
        badgeText: totalMembers > 0 ? `${tr("待命中")} · ${activeMembers}` : tr("待命中"),
        workingCount,
        totalMembers,
        activeMembers,
        attentionCount,
        finished: false,
      };
    }

    return {
      tone: "idle",
      label: tr("规划中"),
      badgeText: totalMembers > 0 ? `${tr("规划中")} · ${activeMembers}` : tr("规划中"),
      workingCount,
      totalMembers,
      activeMembers,
      attentionCount,
      finished: false,
    };
  }

  function getEntryBadgeData() {
    const brief = swarmSnapshot?.brief || swarmBrief;
    if (!brief || !brief.active) {
      return { visible: false, tone: "idle", text: "" };
    }
    const status = deriveSwarmStatus();
    return {
      visible: true,
      tone: status.tone,
      text: status.badgeText,
    };
  }

  function syncEntryCards(root = document) {
    if (!root || typeof root.querySelectorAll !== "function") return;
    const cards = root.querySelectorAll('.swarm-entry-card, [data-swarm-entry="1"]');
    if (!cards || cards.length === 0) return;
    const badge = getEntryBadgeData();
    cards.forEach((card) => {
      const statusEl = card.querySelector('[data-swarm-entry-status="1"]');
      if (!statusEl) return;
      statusEl.classList.remove("is-running", "is-done", "is-attention", "is-idle", "is-reconnecting");
      if (!badge.visible || !badge.text) {
        statusEl.classList.add("hidden");
        return;
      }
      statusEl.classList.remove("hidden");
      statusEl.classList.add(`is-${badge.tone || "idle"}`);
      const textEl = statusEl.querySelector(".swarm-entry-status-text");
      if (textEl) {
        textEl.textContent = badge.text;
      }
    });
  }

  function sync(data) {
    if (!data) return;
    if (activeCascadeId !== data.cascadeId) {
      activeCascadeId = data.cascadeId;
      activeEntryTitle = "";
      swarmSnapshot = null;
      lastETag = "";
      hasInitialBoardScroll = false;
    }
    if (data.swarm && data.swarm.active) {
      swarmBrief = data.swarm;
      updateHeaderPill(true);
      syncEntryCards(document);
      if (isOpen) {
        fetchSnapshot(true);
      }
    } else {
      swarmBrief = null;
      updateHeaderPill(false);
      syncEntryCards(document);
    }
  }

  function updateHeaderPill(visible) {
    const pill = document.getElementById("swarm-header-pill");
    if (!pill) return;
    if (!visible || !swarmBrief) {
      pill.classList.add("hidden");
      pill.removeAttribute("data-has-attention");
      window.AgyShell?.syncHeaderTrayIndicator?.();
      return;
    }
    pill.classList.remove("hidden");
    const status = deriveSwarmStatus();
    pill.setAttribute("data-swarm-tone", status.tone);
    const titleSpan = pill.querySelector(".swarm-pill-title");
    const badgeSpan = document.getElementById("swarm-pill-badge");
    if (titleSpan) {
      titleSpan.textContent = status.label;
    }
    if (badgeSpan) {
      if (status.attentionCount > 0) {
        badgeSpan.textContent = `!${status.attentionCount}`;
        badgeSpan.classList.remove("hidden");
        pill.setAttribute("data-has-attention", "1");
      } else if (status.finished) {
        badgeSpan.textContent = "";
        badgeSpan.classList.add("hidden");
        pill.removeAttribute("data-has-attention");
      } else {
        badgeSpan.textContent = `${status.workingCount}/${status.totalMembers}`;
        badgeSpan.classList.remove("hidden");
        pill.removeAttribute("data-has-attention");
      }
    }
    window.AgyShell?.syncHeaderTrayIndicator?.();
  }

  function scheduleNextPoll() {
    if (pollTimer) {
      clearTimeout(pollTimer);
      pollTimer = null;
    }
    if (!isOpen) return;
    const baseDelayMs = deriveSwarmStatus().finished ? 15000 : 2500;
    const delayMs = consecutiveFailures > 0
      ? Math.min(30000, baseDelayMs * Math.pow(2, Math.min(consecutiveFailures, 3)))
      : baseDelayMs;
    pollTimer = setTimeout(async () => {
      pollTimer = null;
      await fetchSnapshot(true);
      scheduleNextPoll();
    }, delayMs);
  }

  function closeSwarmPage(options = {}) {
    const modal = document.getElementById("swarm-modal");
    isOpen = false;
    activeEntryTitle = "";
    if (pollTimer) {
      clearTimeout(pollTimer);
      pollTimer = null;
    }
    document.getElementById("swarm-board-scroll-bottom-btn")?.classList.add("hidden");

    if (pushedHistoryState && !options.fromPopState && !options.skipHistoryBack) {
      pushedHistoryState = false;
      try {
        if (history.state && history.state.agySwarmOpen) {
          history.back();
        }
      } catch (_) {}
    } else if (options.skipHistoryBack) {
      pushedHistoryState = false;
    }

    if (!modal) return;
    modal.classList.remove("is-open");
    modal.setAttribute("aria-hidden", "true");

    if (closeAnimTimer) {
      clearTimeout(closeAnimTimer);
      closeAnimTimer = null;
    }

    const immediate = Boolean(options.instant) || prefersReducedMotion() || typeof window.getComputedStyle !== "function";
    if (immediate) {
      modal.classList.add("hidden");
    } else {
      closeAnimTimer = setTimeout(() => {
        closeAnimTimer = null;
        if (!isOpen) {
          modal.classList.add("hidden");
        }
      }, 240);
    }
  }

  function toggleSwarmModal(open, options = {}) {
    createSwarmUI();
    const modal = document.getElementById("swarm-modal");
    if (!modal) return;
    if (open) {
      // Ensure modal is mounted inside #view-chat if available
      const chatHost = document.getElementById("view-chat");
      if (chatHost && modal.parentNode !== chatHost) {
        chatHost.appendChild(modal);
      }
      if (closeAnimTimer) {
        clearTimeout(closeAnimTimer);
        closeAnimTimer = null;
      }
      isOpen = true;
      activeEntryTitle = String(options?.entryTitle || "").trim();
      modal.classList.remove("hidden");
      modal.setAttribute("aria-hidden", "false");
      window.AgyShell?.syncFullscreenButtons?.();

      // Sync active tab chrome & feedback dock visibility
      const dock = document.getElementById("swarm-feedback-dock");
      if (dock) dock.classList.toggle("hidden", activeTab !== "overview");
      const content = document.getElementById("swarm-modal-content");
      if (content) content.classList.toggle("is-board-tab", activeTab === "board");

      if (prefersReducedMotion() || typeof requestAnimationFrame !== "function") {
        modal.classList.add("is-open");
      } else {
        requestAnimationFrame(() => {
          if (isOpen) modal.classList.add("is-open");
        });
      }

      if (!pushedHistoryState && typeof history !== "undefined" && typeof history.pushState === "function") {
        try {
          if (!(history.state && history.state.agySwarmOpen)) {
            history.pushState({ ...(history.state || {}), agySwarmOpen: true }, "", window.location?.href);
            pushedHistoryState = true;
          }
        } catch (_) {}
      }

      // Infer activeCascadeId from URL hash or global state if sync hasn't fired yet
      if (!activeCascadeId) {
        try {
          const m = String(window.location?.hash || "").match(/^#c=([A-Za-z0-9_-]+)/);
          if (m && m[1]) activeCascadeId = m[1];
        } catch (_) {}
      }

      consecutiveFailures = 0;
      updateModalHeader();
      if (swarmSnapshot) {
        renderCurrentTab();
      }
      fetchSnapshot(false).finally(() => scheduleNextPoll());
    } else {
      closeSwarmPage(options);
    }
  }

  function mergeSwarmMessages(existing, incoming) {
    const bySeq = new Map();
    for (const m of (existing || [])) bySeq.set(m.seq, m);
    for (const m of (incoming || [])) bySeq.set(m.seq, m);
    const sorted = Array.from(bySeq.values()).sort((a, b) => a.seq - b.seq);
    const trimmed = sorted.length > SWARM_MAX_MESSAGES;
    const messages = trimmed ? sorted.slice(sorted.length - SWARM_MAX_MESSAGES) : sorted;
    return { messages, trimmed, totalMerged: sorted.length };
  }

  async function fetchSnapshot(incremental = false) {
    if (!activeCascadeId || (typeof document !== "undefined" && document.visibilityState === "hidden")) return;
    if (fetchingSnapshot) return;
    fetchingSnapshot = true;
    try {
      const params = new URLSearchParams({ cascadeId: activeCascadeId });
      const hasSnapshot = Boolean(incremental && swarmSnapshot);
      const existingMsgs = hasSnapshot && Array.isArray(swarmSnapshot.messages) ? swarmSnapshot.messages : [];
      const latestSeq = existingMsgs.length > 0 ? (existingMsgs[existingMsgs.length - 1]?.seq || 0) : 0;
      if (hasSnapshot && latestSeq > 0) {
        params.set("afterSeq", String(latestSeq));
      } else {
        params.set("limit", String(SWARM_PAGE_SIZE));
      }
      const headers = {};
      if (hasSnapshot && lastETag) headers["If-None-Match"] = lastETag;
      const res = await fetch(`/gateway/swarm?${params.toString()}`, { headers });
      if (res.status === 304) {
        consecutiveFailures = 0;
        updateModalHeader();
        return;
      }
      if (res.ok) {
        consecutiveFailures = 0;
        const incoming = await res.json();
        lastETag = res.headers?.get?.("ETag") || incoming.etag || lastETag;
        if (hasSnapshot && latestSeq > 0) {
          const { messages: mergedMsgs, trimmed, totalMerged } = mergeSwarmMessages(existingMsgs, incoming.messages);
          swarmSnapshot = {
            ...incoming,
            messages: mergedMsgs,
            hasMoreBefore: Boolean(trimmed || swarmSnapshot.hasMoreBefore),
            oldestSeq: mergedMsgs[0]?.seq || swarmSnapshot.oldestSeq || 0,
            totalMessages: Math.max(incoming.totalMessages || 0, totalMerged),
          };
        } else {
          swarmSnapshot = incoming;
        }
        if (swarmSnapshot?.brief?.active) {
          swarmBrief = swarmSnapshot.brief;
          updateHeaderPill(true);
        }
        syncEntryCards(document);
        updateModalHeader();
        renderCurrentTab();
      } else {
        consecutiveFailures++;
        updateModalHeader();
      }
    } catch (err) {
      consecutiveFailures++;
      updateModalHeader();
      console.warn("[Swarm] Failed to fetch snapshot:", err);
    } finally {
      fetchingSnapshot = false;
    }
  }

  async function loadEarlierMessages() {
    if (!activeCascadeId || !swarmSnapshot || loadingEarlier || !swarmSnapshot.hasMoreBefore) return;
    const oldest = swarmSnapshot.oldestSeq || (swarmSnapshot.messages?.[0]?.seq || 0);
    if (!oldest) return;
    const contentEl = document.getElementById("swarm-modal-content");
    const prevScrollHeight = contentEl ? contentEl.scrollHeight : 0;
    const prevScrollTop = contentEl ? contentEl.scrollTop : 0;
    loadingEarlier = true;
    renderCurrentTab();
    try {
      const params = new URLSearchParams({
        cascadeId: activeCascadeId,
        beforeSeq: String(oldest),
        limit: String(SWARM_PAGE_SIZE),
      });
      const res = await fetch(`/gateway/swarm?${params.toString()}`);
      if (res.ok) {
        const older = await res.json();
        const { messages: mergedMsgs, trimmed, totalMerged } = mergeSwarmMessages(older.messages, swarmSnapshot.messages);
        swarmSnapshot = {
          ...swarmSnapshot,
          messages: mergedMsgs,
          hasMoreBefore: Boolean(trimmed || older.hasMoreBefore),
          oldestSeq: mergedMsgs[0]?.seq || older.oldestSeq || 0,
          totalMessages: Math.max(older.totalMessages || 0, totalMerged),
        };
      }
    } catch (err) {
      console.warn("[Swarm] Failed to load earlier messages:", err);
    } finally {
      loadingEarlier = false;
      updateModalHeader();
      renderCurrentTab({ preserveScrollFromTop: { prevScrollHeight, prevScrollTop } });
    }
  }

  function updateModalHeader() {
    const titleEl = document.getElementById("swarm-modal-title");
    const phaseEl = document.getElementById("swarm-phase-tag");
    const phaseLabelEl = document.getElementById("swarm-phase-label");
    const boardCountEl = document.getElementById("swarm-tab-board-count");
    const memberCountEl = document.getElementById("swarm-tab-member-count");

    const title = activeEntryTitle || swarmSnapshot?.title || swarmBrief?.title || tr("蜂群协作");
    if (titleEl) titleEl.textContent = title;

    const status = deriveSwarmStatus();
    if (phaseEl && phaseLabelEl) {
      phaseEl.classList.remove("is-running", "is-done", "is-attention", "is-idle", "is-reconnecting");
      const showReconnecting = consecutiveFailures >= 2 && !(status.finished && swarmSnapshot);
      if (showReconnecting) {
        phaseEl.classList.add("is-reconnecting");
        phaseLabelEl.textContent = tr("重连中");
      } else {
        phaseEl.classList.add(`is-${status.tone}`);
        phaseLabelEl.textContent = status.label;
      }
    }

    if (boardCountEl) {
      const msgCount = Number(
        swarmSnapshot?.totalMessages || swarmSnapshot?.brief?.latestSeq || swarmSnapshot?.messages?.length || swarmBrief?.latestSeq || 0
      );
      boardCountEl.textContent = msgCount > 0 ? String(msgCount) : "";
    }

    if (memberCountEl) {
      const members = Array.isArray(swarmSnapshot?.members) ? swarmSnapshot.members : [];
      const activeCount = members.filter((m) => !m.killed).length;
      const count = activeCount > 0 ? activeCount : (members.length || Number(swarmBrief?.totalMembers || 0));
      memberCountEl.textContent = count > 0 ? String(count) : "";
    }
  }

  function renderCurrentTab(renderOpts = {}) {
    const content = document.getElementById("swarm-modal-content");
    if (!content) return;
    if (!swarmSnapshot) {
      content.innerHTML = `<div class="swarm-loading">${escapeHtml(tr(fetchingSnapshot ? "正在读取蜂群状态..." : "暂无活跃蜂群数据"))}</div>`;
      updateBoardScrollBottomBtn();
      return;
    }

    switch (activeTab) {
      case "overview":
        renderOverviewTab(content);
        break;
      case "board":
        renderBoardTab(content, renderOpts);
        break;
      case "members":
        renderMembersTab(content);
        break;
      case "graph":
        renderGraphTab(content);
        break;
    }
    if (activeTab === "board") {
      if (typeof requestAnimationFrame === "function") {
        requestAnimationFrame(updateBoardScrollBottomBtn);
      } else {
        updateBoardScrollBottomBtn();
      }
    } else {
      updateBoardScrollBottomBtn();
    }
  }

  function isWorkstreamDoneState(state) {
    const s = String(state || "").toLowerCase();
    return s === "done" || s === "completed" || s === "finished";
  }

  function normalizeWorkstreamState(state) {
    const s = String(state || "").toLowerCase();
    if (s === "done" || s === "completed" || s === "finished") return { cls: "done", label: tr("已完成") };
    if (s === "active" || s === "working" || s === "running" || s === "in_progress") return { cls: "active", label: tr("进行中") };
    if (s === "review") return { cls: "review", label: tr("待复核") };
    if (s === "blocked" || s === "failed" || s === "error" || s === "stuck") return { cls: "blocked", label: tr("受阻") };
    return { cls: "queued", label: tr("待命") };
  }

  function buildAgentPostIndex(messages, members = []) {
    const lastTimeByAgent = new Map();
    const hasDoneByAgent = new Set();
    for (const m of (members || [])) {
      const name = String(m?.name || "").trim();
      if (name && m?.hasDone) {
        hasDoneByAgent.add(name);
      }
    }
    for (const m of (messages || [])) {
      const name = String(m.agent || "").trim();
      if (!name) continue;
      if (m.time) lastTimeByAgent.set(name, m.time);
      if (/\[done\]/i.test(String(m.text || ""))) {
        hasDoneByAgent.add(name);
      }
    }
    return { lastTimeByAgent, hasDoneByAgent };
  }

  function deriveOverviewWorkstreams(snapshot, hasDoneByAgent, finished = false) {
    const members = Array.isArray(snapshot?.members) ? snapshot.members : [];
    const memberByName = new Map(members.map((m) => [m.name, m]));
    const view = snapshot?.view;
    if (Array.isArray(view?.workstreams) && view.workstreams.length > 0) {
      return view.workstreams.map((ws) => {
        const rawState = String(ws.state || "active").toLowerCase();
        const effState = (finished && rawState !== "failed") ? "done" : (ws.state || "active");
        const owners = (Array.isArray(ws.owners) ? ws.owners : []).filter((o) => !isRoleWorkerMember(o, memberByName.get(o)));
        return {
          id: ws.id || "",
          title: ws.title || ws.id || "",
          state: effState,
          owners,
          note: ws.note || "",
          screenshots: Array.isArray(ws.screenshots) ? ws.screenshots : (ws.screenshot ? [ws.screenshot] : (ws.image ? [ws.image] : [])),
        };
      });
    }

    const plan = snapshot?.plan;

    if (plan?.tasks && typeof plan.tasks === "object") {
      const entries = Object.entries(plan.tasks).filter(([ownerName]) => !isRoleWorkerMember(ownerName, memberByName.get(ownerName)));
      if (entries.length > 0) {
        return entries.map(([ownerName, desc]) => {
          const m = memberByName.get(ownerName);
          let state = "queued";
          if (finished) {
            state = "done";
          } else if (m) {
            if (m.killed || m.hasDone || hasDoneByAgent.has(ownerName)) state = "done";
            else if (m.status === "working") state = "active";
            else if (m.status === "error" || m.status === "stuck") state = "blocked";
          } else if (hasDoneByAgent.has(ownerName)) {
            state = "done";
          }
          return {
            id: ownerName,
            title: String(desc || ownerName),
            state,
            owners: [ownerName],
            note: m?.lastActivity || "",
            screenshots: [],
          };
        });
      }
    }

    if (Array.isArray(plan?.threads) && plan.threads.length > 0) {
      const threadItems = [];
      for (const th of plan.threads) {
        const owners = (Array.isArray(th.tasks) ? th.tasks : []).filter((n) => !isRoleWorkerMember(n, memberByName.get(n)));
        if (owners.length === 0) continue;
        const matched = owners.map((n) => memberByName.get(n)).filter(Boolean);
        let state = "queued";
        if (finished) {
          state = "done";
        } else if (matched.length > 0 && matched.every((m) => m.killed || m.hasDone || hasDoneByAgent.has(m.name))) {
          state = "done";
        } else if (matched.some((m) => m.status === "working")) {
          state = "active";
        } else if (matched.some((m) => m.status === "error" || m.status === "stuck")) {
          state = "blocked";
        }
        threadItems.push({
          id: th.id || "",
          title: th.title || th.id || "",
          state,
          owners,
          note: th.goal || "",
          screenshots: [],
        });
      }
      if (threadItems.length > 0) return threadItems;
    }

    const workers = members.filter((m) => m.role !== "coordinator" && !isRoleWorkerMember(m.name, m));
    if (workers.length > 0) {
      return workers.slice(0, 8).map((m) => ({
        id: m.name,
        title: m.name,
        state: (finished || m.killed || m.hasDone || hasDoneByAgent.has(m.name)) ? "done" : (m.status === "working" ? "active" : (m.status === "error" || m.status === "stuck" ? "blocked" : "queued")),
        owners: [m.name],
        note: m.lastActivity || "",
        screenshots: [],
      }));
    }

    return [];
  }

  function deriveOverviewProgress(snapshot, workstreams, hasDoneByAgent, finished = false) {
    if (workstreams.length > 0) {
      const done = workstreams.filter((ws) => isWorkstreamDoneState(ws.state)).length;
      return { done, total: workstreams.length };
    }
    const members = Array.isArray(snapshot?.members) ? snapshot.members : [];
    const workers = members.filter((m) => m.role !== "coordinator" && !isRoleWorkerMember(m.name, m));
    if (workers.length > 0) {
      const done = workers.filter((m) => finished || m.killed || m.hasDone || hasDoneByAgent.has(m.name)).length;
      return { done, total: workers.length };
    }
    return { done: 0, total: 0 };
  }

  function resolveSnapshotThumbUrl(rawPath) {
    if (!rawPath) return "";
    if (typeof resolveMediaRawUrl === "function") {
      return resolveMediaRawUrl(rawPath);
    }
    return `/api/v1/files/raw?uri=${encodeURIComponent(String(rawPath))}&preview=1`;
  }

  function renderOverviewTab(container) {
    const view = swarmSnapshot.view;
    const plan = swarmSnapshot.plan;
    const { hasDoneByAgent } = buildAgentPostIndex(swarmSnapshot.messages, swarmSnapshot.members);
    const finished = isSwarmFinished(swarmSnapshot, swarmSnapshot.brief || swarmBrief, hasDoneByAgent);
    const workstreams = deriveOverviewWorkstreams(swarmSnapshot, hasDoneByAgent, finished);
    const progress = deriveOverviewProgress(swarmSnapshot, workstreams, hasDoneByAgent, finished);

    const goalTitle =
      view?.goal?.title ||
      plan?.goal?.title ||
      view?.headline ||
      swarmSnapshot.brief?.headline ||
      swarmSnapshot.title ||
      tr("蜂群协作");
    const goalSubtitle =
      view?.goal?.line ||
      plan?.goal?.line ||
      view?.running_summary ||
      (view?.headline && view.headline !== goalTitle ? view.headline : "");

    const pct = progress.total > 0 ? Math.min(100, Math.round((progress.done / progress.total) * 100)) : 0;
    const progressBarHtml = progress.total > 0
      ? `
        <div class="swarm-progress-block">
          <div class="swarm-progress-meta">
            <span class="swarm-progress-label">${escapeHtml(tr("整体进度"))}</span>
            <span class="swarm-progress-count tabular-nums">${progress.done} / ${progress.total} ${escapeHtml(tr("项已完成"))}</span>
          </div>
          <div class="swarm-progress-track">
            <div class="swarm-progress-fill${pct >= 100 ? " is-complete" : ""}" style="width: ${pct}%;"></div>
          </div>
        </div>
      `
      : "";

    const goalCardHtml = `
      <section class="swarm-card swarm-goal-card">
        <div class="swarm-goal-head">
          <h2 class="swarm-goal-title">${escapeHtml(goalTitle)}</h2>
          ${goalSubtitle ? `<p class="swarm-goal-desc">${escapeHtml(goalSubtitle)}</p>` : ""}
        </div>
        ${progressBarHtml}
      </section>
    `;

    let attentionHtml = "";
    const attentionList = !finished && Array.isArray(view?.attention) ? view.attention : [];
    if (attentionList.length > 0) {
      attentionHtml = `
        <section class="swarm-attention-section">
          ${attentionList.map((att, idx) => {
            const sev = escapeHtml(att.severity || "med");
            const desc = att.why ? `${att.title} · ${att.why}` : att.title;
            return `
              <div class="swarm-card swarm-attention-card severity-${sev}">
                <div class="swarm-attention-accent" aria-hidden="true"></div>
                <div class="swarm-attention-main">
                  <span class="swarm-attention-icon" aria-hidden="true">${SVG_ALERT_CIRCLE}</span>
                  <div class="swarm-attention-copy">
                    <div class="swarm-attention-title">${escapeHtml(desc || tr("待确认事项"))}</div>
                    ${att.kind ? `<div class="swarm-attention-kind">${escapeHtml(att.kind)}</div>` : ""}
                  </div>
                </div>
                <button type="button" class="swarm-attention-action-btn" data-attention-idx="${idx}">${escapeHtml(tr("去处理"))}</button>
              </div>
            `;
          }).join("")}
        </section>
      `;
    }

    let workstreamsHtml = "";
    if (workstreams.length > 0) {
      workstreamsHtml = `
        <section class="swarm-section">
          <div class="swarm-section-header">
            <h3 class="swarm-section-title">${escapeHtml(tr("工作流推进"))} <span class="swarm-section-count tabular-nums">${workstreams.length}</span></h3>
          </div>
          <div class="swarm-workstreams-list">
            ${workstreams.map((ws) => {
              const st = normalizeWorkstreamState(ws.state);
              const owners = Array.isArray(ws.owners) ? ws.owners.filter(Boolean) : [];
              const shots = Array.isArray(ws.screenshots) ? ws.screenshots.filter(Boolean) : [];
              const shotsHtml = shots.length > 0
                ? `<div class="swarm-ws-shots">${shots.map((src) => {
                    const url = resolveSnapshotThumbUrl(src);
                    return `<a class="swarm-ws-shot-thumb" href="${escapeHtml(url)}" target="_blank" rel="noopener noreferrer"><img src="${escapeHtml(url)}" loading="lazy" alt="" /></a>`;
                  }).join("")}</div>`
                : "";
              return `
                <div class="swarm-card swarm-ws-item state-${st.cls}">
                  <div class="swarm-ws-header">
                    <span class="swarm-ws-title">${escapeHtml(ws.title)}</span>
                    <span class="swarm-ws-status state-${st.cls}">
                      <span class="swarm-ws-dot" aria-hidden="true"></span>
                      <span class="swarm-ws-status-label">${escapeHtml(st.label)}</span>
                    </span>
                  </div>
                  ${ws.note ? `<div class="swarm-ws-note">${escapeHtml(ws.note)}</div>` : ""}
                  ${owners.length > 0 ? `
                    <div class="swarm-ws-owners">
                      ${owners.map((owner) => `<span class="swarm-owner-pill">${SVG_TERMINAL}<span>${escapeHtml(owner)}</span></span>`).join("")}
                    </div>
                  ` : ""}
                  ${shotsHtml}
                </div>
              `;
            }).join("")}
          </div>
        </section>
      `;
    }

    container.innerHTML = `
      <div class="swarm-overview-container">
        ${goalCardHtml}
        ${attentionHtml}
        ${workstreamsHtml}
      </div>
    `;

    container.querySelectorAll(".swarm-attention-action-btn").forEach((btn) => {
      btn.onclick = () => {
        const idx = Number(btn.getAttribute("data-attention-idx"));
        const att = attentionList[idx];
        const inputEl = document.getElementById("swarm-feedback-input");
        if (inputEl) {
          if (att?.title && !inputEl.value.trim()) {
            inputEl.placeholder = `${tr("回复")}：${att.title}`;
          }
          inputEl.focus();
        }
      };
    });
  }

  function extractBoardTargets(m) {
    const sender = String(m.agent || "").toLowerCase();
    const seen = new Set();
    const out = [];
    for (const target of (m.mentions || [])) {
      const key = String(target || "").toLowerCase();
      if (!key || key === sender || seen.has(key)) continue;
      seen.add(key);
      out.push(target);
    }
    return out;
  }

  function stripLeadingMentions(text) {
    const raw = String(text || "");
    const trimmed = raw.trim();
    if (!trimmed.startsWith("@")) return raw;
    const stripped = trimmed.replace(/^(?:\s*@[A-Za-z0-9_\-\.]+[,:]?)+\s*/, "");
    return stripped.trim() ? stripped : raw;
  }

  function highlightSwarmTokensInHtml(html) {
    if (!html || (!html.includes("@") && !html.includes("["))) return html;
    const parts = html.split(/(<[^>]+>)/g);
    let skipDepth = 0;
    for (let i = 0; i < parts.length; i++) {
      const part = parts[i];
      if (i % 2 === 1) {
        const lower = part.toLowerCase();
        if (/^<(?:code|pre|a|script|style)\b/i.test(lower) && !/\/>$/.test(lower)) {
          skipDepth++;
        } else if (/^<\/(?:code|pre|a|script|style)\b/i.test(lower)) {
          skipDepth = Math.max(0, skipDepth - 1);
        }
        continue;
      }
      if (skipDepth > 0) continue;
      let seg = part;
      if (seg.includes("[")) {
        seg = seg.replace(
          /\[(done|web-ready|ios-ready|android-ready|ready|verified|fixed|passed|landed)\]/gi,
          '<span class="swarm-status-badge is-solid">[$1]</span>'
        );
        seg = seg.replace(
          /\[(stall|blocked|error|quota|warn|warning|urgent)\]/gi,
          '<span class="swarm-status-badge is-warn">[$1]</span>'
        );
      }
      if (seg.includes("@")) {
        seg = seg.replace(
          /(^|[\s（(\[【>])@([a-zA-Z0-9_\-]+)/g,
          '$1<span class="swarm-mention-pill">@$2</span>'
        );
      }
      parts[i] = seg;
    }
    return parts.join("");
  }

  function renderBoardMessageHtml(rawText) {
    const text = String(rawText || "");
    if (typeof renderMarkdown === "function") {
      return highlightSwarmTokensInHtml(renderMarkdown(text));
    }
    return highlightSwarmTokensInHtml(escapeHtml(text).replace(/\n/g, "<br/>"));
  }

  function renderBoardTab(container, renderOpts = {}) {
    const msgs = swarmSnapshot.messages || [];
    if (msgs.length === 0) {
      container.innerHTML = `<div class="swarm-empty">${escapeHtml(tr("消息板暂无内容"))}</div>`;
      return;
    }

    const wasNearBottom = (container.scrollHeight - container.clientHeight - container.scrollTop) < 80;
    const validNames = new Set((swarmSnapshot.members || []).map((m) => String(m.name || "").toLowerCase()));
    validNames.add("all");
    validNames.add("coordinator");

    const loadMoreHtml = swarmSnapshot.hasMoreBefore
      ? `<div class="swarm-board-load-more"><button type="button" id="swarm-load-earlier-btn" class="swarm-load-earlier-btn" ${loadingEarlier ? "disabled" : ""}>${escapeHtml(tr(loadingEarlier ? "正在加载更早消息..." : "加载更早消息"))}</button></div>`
      : "";

    container.innerHTML = `
      <div class="swarm-board-container">
        ${loadMoreHtml}
        ${msgs.map((m) => {
          const targets = extractBoardTargets(m).filter((tgt) => validNames.has(String(tgt).toLowerCase()));
          const bodyText = targets.length > 0 ? stripLeadingMentions(m.text || "") : (m.text || "");
          const bodyHtml = renderBoardMessageHtml(bodyText);
          const targetsHtml = targets.length > 0
            ? `<span class="swarm-msg-arrow" aria-hidden="true">→</span><span class="swarm-msg-targets">${targets.slice(0, 3).map((tgt) => `<span class="swarm-target-pill">@${escapeHtml(tgt)}</span>`).join("")}</span>`
            : "";
          const shortTime = m.time ? formatShortTime(m.time) : "";
          const fullTime = m.time ? formatFullTime(m.time) : "";
          return `
            <article class="swarm-board-msg">
              <div class="swarm-msg-meta">
                <div class="swarm-msg-route">
                  <span class="swarm-msg-agent">@${escapeHtml(m.agent)}</span>
                  ${targetsHtml}
                </div>
                <div class="swarm-msg-stamp tabular-nums">
                  <span class="swarm-msg-seq">#${m.seq}</span>
                  ${shortTime ? `<span class="swarm-msg-time" title="${escapeHtml(fullTime)}">${escapeHtml(shortTime)}</span>` : ""}
                </div>
              </div>
              <div class="swarm-msg-text swarm-markdown markdown-body">${bodyHtml}</div>
            </article>
          `;
        }).join("")}
      </div>
    `;

    const earlierBtn = document.getElementById("swarm-load-earlier-btn");
    if (earlierBtn) {
      earlierBtn.onclick = () => loadEarlierMessages();
    }

    if (renderOpts.preserveScrollFromTop) {
      const { prevScrollHeight, prevScrollTop } = renderOpts.preserveScrollFromTop;
      const delta = container.scrollHeight - prevScrollHeight;
      container.scrollTop = Math.max(0, prevScrollTop + delta);
    } else if (!hasInitialBoardScroll || wasNearBottom) {
      hasInitialBoardScroll = true;
      container.scrollTop = container.scrollHeight;
    }
  }

  function memberSortRank(m) {
    if (m.role === "coordinator") return 0;
    if (!m.killed && m.status === "working") return 1;
    if (!m.killed && (m.status === "error" || m.status === "stuck")) return 2;
    if (!m.killed) return 3;
    return 4;
  }

  function renderMembersTab(container) {
    const rawMembers = swarmSnapshot.members || [];
    if (rawMembers.length === 0) {
      container.innerHTML = `<div class="swarm-empty">${escapeHtml(tr("暂无成员信息"))}</div>`;
      return;
    }

    const { lastTimeByAgent, hasDoneByAgent } = buildAgentPostIndex(swarmSnapshot.messages, rawMembers);
    const finished = isSwarmFinished(swarmSnapshot, swarmSnapshot.brief || swarmBrief, hasDoneByAgent);
    const members = [...rawMembers].sort((a, b) => {
      const diff = memberSortRank(a) - memberSortRank(b);
      if (diff !== 0) return diff;
      return (b.lastPostSeq || 0) - (a.lastPostSeq || 0);
    });

    const activeCount = members.filter((m) => !m.killed).length;
    const workingCount = members.filter((m) => !m.killed && m.status === "working").length;
    const errorCount = members.filter((m) => !m.killed && (m.status === "error" || m.status === "stuck")).length;
    const waitingCount = members.filter((m) => !m.killed && m.status !== "working" && m.status !== "error" && m.status !== "stuck").length;
    const endedCount = members.filter((m) => m.killed).length;

    const summaryParts = [];
    summaryParts.push(`${workingCount} ${tr("工作中")}`);
    summaryParts.push(`${waitingCount} ${tr("等待")}`);
    if (errorCount > 0) summaryParts.push(`${errorCount} ${tr("异常")}`);
    summaryParts.push(`${endedCount} ${tr("已结束")}`);

    container.innerHTML = `
      <div class="swarm-members-container">
        <div class="swarm-section-header">
          <h2 class="swarm-section-title tabular-nums">${escapeHtml(tr(activeCount > 0 ? "活跃成员" : "全部成员"))} ${activeCount > 0 ? activeCount : members.length}</h2>
          <span class="swarm-section-meta tabular-nums">${escapeHtml(summaryParts.join(" · "))}</span>
        </div>
        <div class="swarm-members-list">
          ${members.map((m) => {
            const isError = !m.killed && (m.status === "error" || m.status === "stuck");
            const isWorking = !m.killed && m.status === "working";
            const isDone = (m.killed && (m.hasDone || hasDoneByAgent.has(m.name))) ||
              (!m.killed && !isWorking && !isError && m.role !== "coordinator" && (finished || m.hasDone || hasDoneByAgent.has(m.name)));
            const statusClass = m.killed
              ? (isDone ? "status-done" : "status-killed")
              : isError
                ? "status-error"
                : isWorking
                  ? "status-working"
                  : isDone
                    ? "status-done"
                    : "status-waiting";
            const statusLabel = m.killed
              ? tr(isDone ? "已完成" : "已结束")
              : isError
                ? tr("异常")
                : isWorking
                  ? tr("工作中")
                  : isDone
                    ? tr("已完成")
                    : tr("等待中");
            const roleLabel = m.role === "coordinator" ? tr("协调员") : tr("执行员");
            const convId = m.conversationId || m.conversationID || "";
            const modelText = m.model || tr("默认");
            const activityText = m.lastActivity || statusLabel;
            const lastTimeRaw = lastTimeByAgent.get(m.name) || "";
            const shortTime = lastTimeRaw ? formatShortTime(lastTimeRaw) : "";
            const fullTime = lastTimeRaw ? formatFullTime(lastTimeRaw) : "";
            return `
              <div class="swarm-card swarm-member-card${m.isCurrent ? " is-current" : ""}${m.killed ? " is-ended" : ""}">
                <div class="swarm-member-header">
                  <div class="swarm-member-name-row">
                    <span class="swarm-member-status-dot ${statusClass}" title="${escapeHtml(statusLabel)}"></span>
                    <span class="swarm-member-name">${escapeHtml(m.name)}</span>
                    <span class="swarm-role-tag">${escapeHtml(roleLabel)}</span>
                    ${m.isCurrent ? `<span class="swarm-current-tag">${escapeHtml(tr("当前"))}</span>` : ""}
                  </div>
                  <div class="swarm-member-actions">
                    ${!m.killed ? `<button type="button" class="swarm-action-btn swarm-nudge-btn" data-worker="${escapeHtml(m.name)}" title="${escapeHtml(tr("催促 / 唤醒该智能体"))}">${SVG_BELL}<span>${escapeHtml(tr("唤醒"))}</span></button>` : ""}
                    ${convId && !m.isCurrent ? `<button type="button" class="swarm-action-btn swarm-jump-btn" data-conv="${escapeHtml(convId)}"><span>${escapeHtml(tr("查看"))}</span>${SVG_CHEVRON_RIGHT}</button>` : ""}
                  </div>
                </div>
                <div class="swarm-member-subrow">
                  <p class="swarm-member-desc">${escapeHtml(modelText)} · ${escapeHtml(activityText)}</p>
                  ${shortTime ? `<span class="swarm-member-time tabular-nums" title="${escapeHtml(fullTime)}">${escapeHtml(shortTime)}</span>` : ""}
                </div>
              </div>
            `;
          }).join("")}
        </div>
      </div>
    `;

    // Bind wake/nudge buttons
    container.querySelectorAll(".swarm-nudge-btn").forEach((btn) => {
      btn.onclick = async () => {
        const worker = btn.getAttribute("data-worker");
        if (!worker || btn.disabled) return;
        const labelSpan = btn.querySelector("span:last-child");
        btn.disabled = true;
        btn.classList.add("is-nudged");
        if (labelSpan) labelSpan.textContent = tr("已唤醒");
        try {
          const res = await fetch("/gateway/swarm/nudge", {
            method: "POST",
            headers: { "Content-Type": "application/json" },
            body: JSON.stringify({
              cascadeId: activeCascadeId,
              coordinatorId: swarmSnapshot.coordinatorId || swarmSnapshot.coordinatorID,
              workerName: worker,
            }),
          });
          if (res.ok) {
            notifyToast(`${tr("已唤醒")} @${worker}`);
          } else {
            notifyToast(tr("唤醒请求失败，请稍后重试"));
          }
        } catch (err) {
          console.warn("[Swarm] Nudge error:", err);
          notifyToast(tr("唤醒请求失败，请稍后重试"));
        } finally {
          setTimeout(() => {
            btn.disabled = false;
            btn.classList.remove("is-nudged");
            if (labelSpan) labelSpan.textContent = tr("唤醒");
          }, 2200);
        }
      };
    });

    // Bind jump buttons
    container.querySelectorAll(".swarm-jump-btn").forEach((btn) => {
      btn.onclick = () => {
        const cid = btn.getAttribute("data-conv");
        if (!cid) return;
        closeSwarmPage({ skipHistoryBack: true, instant: true });
        if (typeof navigateTo === "function") {
          navigateTo("#c=" + cid);
        } else if (typeof window.selectCascadeConversation === "function") {
          window.selectCascadeConversation(cid);
        } else {
          window.location.hash = "#c=" + cid;
        }
      };
    });
  }

  function truncateNodeLabel(name, maxLen = 13) {
    const s = String(name || "");
    if (s.length <= maxLen) return s;
    return s.slice(0, maxLen - 1) + "…";
  }

  function clipHiveText(str, maxLen) {
    const s = String(str || "").trim();
    if (!s) return "";
    // CJK characters are roughly 1.8x wider than Latin chars
    let units = 0;
    let out = "";
    for (const ch of s) {
      const w = /[\u3000-\u9fff\uff00-\uffef]/.test(ch) ? 1.8 : 1;
      if (units + w > maxLen) {
        return out.replace(/\s+$/, "") + "…";
      }
      out += ch;
      units += w;
    }
    return out;
  }

  function jumpToSwarmConversation(convId) {
    if (!convId) return;
    closeSwarmPage({ skipHistoryBack: true, instant: true });
    if (typeof navigateTo === "function") {
      navigateTo("#c=" + convId);
    } else if (typeof window.selectCascadeConversation === "function") {
      window.selectCascadeConversation(convId);
    } else {
      window.location.hash = "#c=" + convId;
    }
  }

  // --- Hive Honeycomb Engine (Parity with Desktop swarm_board/hive.js) ---
  const HIVE_RING = [[0, -1], [1, -1], [1, 0], [0, 1], [-1, 1], [-1, 0]];
  const HIVE_FEW = {
    1: [0],
    2: [5, 1],
    3: [0, 2, 4],
    4: [5, 1, 4, 2],
    5: [5, 0, 1, 4, 2],
  };

  function hiveSlots(n) {
    if (n <= 0) return [];
    if (HIVE_FEW[n]) return HIVE_FEW[n].map((k) => HIVE_RING[k]);
    const out = [];
    const dirs = [[1, 0], [0, 1], [-1, 1], [-1, 0], [0, -1], [1, -1]];
    for (let ring = 1; out.length < n; ring++) {
      let q = 0;
      let r = -ring;
      for (const [dq, dr] of dirs) {
        for (let j = 0; j < ring; j++) {
          out.push([q, r]);
          q += dq;
          r += dr;
        }
      }
    }
    return out.slice(0, n);
  }

  function hexPathD(cx, cy, radius, startDeg = 0) {
    let d = "";
    for (let k = 0; k < 6; k++) {
      const a = ((startDeg + 60 * k) * Math.PI) / 180;
      const px = (cx + radius * Math.cos(a)).toFixed(1);
      const py = (cy + radius * Math.sin(a)).toFixed(1);
      d += (k ? "L" : "M") + px + " " + py;
    }
    return d + "Z";
  }

  function looksLikeSwarmQuestion(text) {
    return /\?|could you|can you|please|ping me|waiting on|请|能否|确认一下|是否/i.test(String(text || ""));
  }

  function parseSwarmTimeMs(raw) {
    if (!raw) return 0;
    const str = String(raw).trim();
    if (!str) return 0;
    const d = new Date(str.includes("T") ? str : str.replace(" ", "T"));
    const ms = d.getTime();
    return Number.isFinite(ms) ? ms : 0;
  }

  function buildHiveModel(snapshot) {
    const members = Array.isArray(snapshot?.members) ? snapshot.members : [];
    const msgs = Array.isArray(snapshot?.messages) ? snapshot.messages : [];
    const { hasDoneByAgent, lastTimeByAgent } = buildAgentPostIndex(msgs, members);

    const leadMember = members.find((m) => m.role === "coordinator" || m.name === "coordinator");
    const leadName = leadMember?.name || "coordinator";
    const norm = (n) => {
      const s = String(n || "").trim();
      if (!s) return "";
      return s === leadName || s.toLowerCase() === "coordinator" ? "coordinator" : s;
    };

    const rawMemberByName = new Map();
    const memberByName = new Map();
    const allNames = new Set(["coordinator"]);
    members.forEach((m) => {
      const k = norm(m.name);
      if (!k) return;
      if (!rawMemberByName.has(k)) rawMemberByName.set(k, m);
      if (isRoleWorkerMember(m.name, m)) return;
      allNames.add(k);
      if (!memberByName.has(k)) memberByName.set(k, m);
    });

    const isRoleName = (name) => {
      const k = norm(name);
      if (!k || k === "coordinator") return false;
      return isRoleWorkerMember(k, rawMemberByName.get(k));
    };

    const teamMsgs = msgs.filter((m) => {
      if (String(m.text || "").startsWith("[channel]")) return false;
      const sender = norm(m.agent);
      return !isRoleName(sender);
    });
    const lastPostByAgent = new Map();
    const lastPostIdxByAgent = new Map();
    teamMsgs.forEach((m, idx) => {
      const sender = norm(m.agent);
      if (!sender || sender === "all" || isRoleName(sender)) return;
      allNames.add(sender);
      lastPostByAgent.set(sender, m);
      lastPostIdxByAgent.set(sender, idx);
      if (Array.isArray(m.mentions)) {
        m.mentions.forEach((rawT) => {
          const tName = norm(rawT);
          if (!tName || tName === "all" || /^\d+x$/i.test(tName) || isRoleName(tName)) return;
          if (memberByName.has(tName) || teamMsgs.some((mm) => norm(mm.agent) === tName)) {
            allNames.add(tName);
          }
        });
      }
    });

    const finished = isSwarmFinished(snapshot, snapshot?.brief || swarmBrief, hasDoneByAgent);
    const workstreams = deriveOverviewWorkstreams(snapshot, hasDoneByAgent, finished);
    const overviewProgress = deriveOverviewProgress(snapshot, workstreams, hasDoneByAgent, finished);
    const attentionCount = !finished && Array.isArray(snapshot?.view?.attention) ? snapshot.view.attention.length : 0;

    // Compute per-bee live state (parity with desktop swarm_board/hive.js)
    const beeStates = new Map();
    const beeWaitingOn = new Map();
    for (const name of allNames) {
      const m = memberByName.get(name);
      const lastPost = lastPostByAgent.get(name);
      const lastIdx = lastPostIdxByAgent.get(name) ?? -1;
      const owned = workstreams.filter((ws) => Array.isArray(ws.owners) && ws.owners.map(norm).includes(name));
      const agentDone = Boolean(m?.hasDone || hasDoneByAgent.has(name));

      let st = "idle";
      if (m) {
        if (m.killed) {
          st = agentDone ? "done" : "retired";
        } else if (finished) {
          st = name === "coordinator" ? "idle" : "done";
        } else if (m.status === "error" || m.status === "stuck") {
          st = "issue";
        } else if (m.status === "working") {
          st = "working";
        } else if (lastPost && Array.isArray(lastPost.mentions) && looksLikeSwarmQuestion(lastPost.text)) {
          const directTarget = lastPost.mentions.map(norm).find((tName) => tName && tName !== "all" && tName !== name && allNames.has(tName));
          if (directTarget && (lastPostIdxByAgent.get(directTarget) ?? -1) <= lastIdx) {
            st = "wait";
            beeWaitingOn.set(name, directTarget);
          } else if (name !== "coordinator" && (agentDone || (owned.length > 0 && owned.every((ws) => isWorkstreamDoneState(ws.state))))) {
            st = "done";
          } else {
            st = "idle";
          }
        } else if (name !== "coordinator" && (agentDone || (owned.length > 0 && owned.every((ws) => isWorkstreamDoneState(ws.state))))) {
          st = "done";
        }
      } else {
        // Historical participant no longer in active roster
        st = (finished || agentDone) ? "done" : "retired";
      }

      beeStates.set(name, st);
    }

    if (!finished && attentionCount > 0 && beeStates.get("coordinator") !== "retired") {
      beeStates.set("coordinator", "needs");
    }

    // Build thread-based or status-based cells
    const workers = Array.from(allNames).filter((n) => n !== "coordinator").sort();
    const viewThreads = Array.isArray(snapshot?.view?.threads) ? snapshot.view.threads : [];
    const planThreads = Array.isArray(snapshot?.plan?.threads) ? snapshot.plan.threads : [];
    const rawThreads = viewThreads.length > 0
      ? viewThreads.map((th, i) => ({
          id: String(th.id || `vt-${i}`),
          title: String(th.title || th.id || tr("工作线")),
          goal: String(th.goal || ""),
          taskIds: (Array.isArray(th.workstreams) ? th.workstreams : []).map(norm).filter((tid) => tid && !isRoleName(tid)),
        }))
      : planThreads.map((th, i) => ({
          id: String(th.id || `pt-${i}`),
          title: String(th.title || th.id || tr("工作线")),
          goal: String(th.goal || ""),
          taskIds: (Array.isArray(th.tasks) ? th.tasks : []).map(norm).filter((tid) => tid && !isRoleName(tid)),
        }));

    const wsByKey = new Map();
    workstreams.forEach((ws) => {
      const keys = [ws.id, ws.title, ...(Array.isArray(ws.owners) ? ws.owners : [])].filter(Boolean);
      keys.forEach((k) => {
        const nk = norm(k);
        if (nk && !wsByKey.has(nk)) wsByKey.set(nk, ws);
      });
    });

    const cells = [];
    if (rawThreads.length > 0) {
      for (const th of rawThreads) {
        const matchedWs = [];
        const seenWs = new Set();
        th.taskIds.forEach((tid) => {
          const w = wsByKey.get(tid);
          if (w && !seenWs.has(w)) {
            seenWs.add(w);
            matchedWs.push(w);
          }
        });
        // Skip system-only threads (e.g. a thread listing only @monitor) that have zero team tasks
        if (matchedWs.length === 0 && th.taskIds.length === 0) {
          continue;
        }
        const total = matchedWs.length || th.taskIds.length;
        const done = matchedWs.length > 0
          ? matchedWs.filter((w) => isWorkstreamDoneState(w.state)).length
          : th.taskIds.filter((tid) => {
              const st = beeStates.get(tid);
              return finished || st === "done" || st === "retired";
            }).length;
        cells.push({
          id: th.id,
          title: th.title,
          goal: th.goal,
          taskIds: th.taskIds,
          workstreams: matchedWs,
          bees: [],
          done,
          total,
          countOnly: null,
        });
      }

      const homed = new Set();
      for (const w of workers) {
        const matching = cells.filter((c) =>
          c.taskIds.includes(w) ||
          c.workstreams.some((ws) => Array.isArray(ws.owners) && ws.owners.map(norm).includes(w))
        );
        if (matching.length === 0) continue;
        const chosen = matching.find((c) =>
          c.workstreams.some((ws) => Array.isArray(ws.owners) && ws.owners.map(norm).includes(w) && !isWorkstreamDoneState(ws.state))
        ) || matching[0];
        chosen.bees.push(w);
        homed.add(w);
      }

      // Distribute unhomed members cleanly (active/guardian vs historical archived)
      const rest = workers.filter((w) => !homed.has(w));
      if (rest.length > 0) {
        const activeRest = rest.filter((w) => {
          const st = beeStates.get(w);
          return st === "working" || st === "wait" || st === "issue" || st === "idle";
        });
        const archiveRest = rest.filter((w) => !activeRest.includes(w));
        if (activeRest.length > 0) {
          cells.push({
            id: "_active_other",
            title: tr("协作护航"),
            goal: tr("实时待命与监控成员"),
            taskIds: [],
            workstreams: [],
            bees: activeRest,
            done: 0,
            total: activeRest.length,
            countOnly: activeRest.length,
          });
        }
        if (archiveRest.length > 0) {
          cells.push({
            id: "_archive_other",
            title: tr("已完成协作"),
            goal: tr("本轮及近期已完成并归档的工作成员"),
            taskIds: [],
            workstreams: [],
            bees: archiveRest,
            done: archiveRest.length,
            total: archiveRest.length,
            countOnly: archiveRest.length,
          });
        }
      }
    } else {
      const buckets = [
        { id: "_working", title: tr("工作中"), states: ["working"] },
        { id: "_waiting", title: tr("等待中"), states: ["wait", "issue"] },
        { id: "_resting", title: tr("待命中"), states: ["idle"] },
        { id: "_done", title: tr("已完成"), states: ["done", "retired"] },
      ];
      buckets.forEach((b) => {
        const matched = workers.filter((w) => b.states.includes(beeStates.get(w) || "idle"));
        if (matched.length > 0) {
          cells.push({
            id: b.id,
            title: b.title,
            goal: "",
            taskIds: [],
            workstreams: [],
            bees: matched,
            done: b.id === "_done" ? matched.length : 0,
            total: matched.length,
            countOnly: matched.length,
          });
        }
      });
    }

    const slots = hiveSlots(cells.length);
    const placedCells = cells.map((c, idx) => ({
      ...c,
      q: slots[idx][0],
      r: slots[idx][1],
    }));

    // Wait links and recent message beam
    const waitLinks = [];
    for (const [from, to] of beeWaitingOn.entries()) {
      if (beeStates.get(from) === "wait" && beeStates.has(to)) {
        waitLinks.push({ from, to });
      }
    }

    let beam = null;
    const latestMsg = teamMsgs.length > 0 ? teamMsgs[teamMsgs.length - 1] : null;
    if (latestMsg) {
      const ageMs = Date.now() - parseSwarmTimeMs(latestMsg.time);
      const isRecent = !parseSwarmTimeMs(latestMsg.time) || ageMs < 180000;
      if (isRecent) {
        const from = norm(latestMsg.agent);
        const mentions = Array.isArray(latestMsg.mentions) ? latestMsg.mentions.map(norm) : [];
        const isBroadcast = mentions.includes("all");
        const targets = isBroadcast
          ? []
          : mentions.filter((tName) => tName && tName !== from && beeStates.has(tName));
        if (from && beeStates.has(from) && targets.length > 0) {
          beam = { seq: latestMsg.seq, from, targets };
        }
      }
    }

    const allDone = overviewProgress.total > 0
      ? overviewProgress.done
      : placedCells.reduce((acc, c) => acc + c.done, 0);
    const allTotal = overviewProgress.total > 0
      ? overviewProgress.total
      : Math.max(1, placedCells.reduce((acc, c) => acc + c.total, 0));

    return {
      cells: placedCells,
      beeStates,
      beeWaitingOn,
      memberByName,
      lastPostByAgent,
      lastTimeByAgent,
      allDone,
      allTotal,
      coordinatorNeedsYou: beeStates.get("coordinator") === "needs",
      waitLinks,
      beam,
      totalWorkers: workers.length,
      coordinatorId: snapshot?.coordinatorId || snapshot?.coordinatorID || activeCascadeId || "",
    };
  }

  function beePoseForHiveState(st) {
    if (st === "working") return "working";
    if (st === "idle") return "asleep";
    return "landed";
  }

  function hiveStateMeta(st) {
    switch (st) {
      case "working": return { label: tr("工作中"), dotClass: "is-working", dotColor: "var(--agy-primary)" };
      case "wait": return { label: tr("等待中"), dotClass: "is-wait", dotColor: "var(--agy-warning)" };
      case "issue": return { label: tr("异常"), dotClass: "is-issue", dotColor: "var(--agy-error)" };
      case "needs": return { label: tr("待确认"), dotClass: "is-wait", dotColor: "var(--agy-warning)" };
      case "done": return { label: tr("已完成"), dotClass: "is-done", dotColor: "var(--agy-success)" };
      case "retired": return { label: tr("已归档"), dotClass: "is-retired", dotColor: "var(--agy-fg-muted)" };
      default: return { label: tr("待命中"), dotClass: "is-idle", dotColor: "var(--agy-fg-muted)" };
    }
  }

  function renderHiveBeeHtml(name, st, xPct, yPct, sizeMode) {
    const pose = beePoseForHiveState(st);
    const spriteUrl = getPixelBeeSpriteURL(name, pose);
    const meta = hiveStateMeta(st);
    const showDot = st === "wait" || st === "issue" || st === "done" || st === "needs";
    const isWorking = pose === "working";
    const isTilted = st === "wait";
    const isRetired = st === "retired";
    const cls = [
      "swarm-hive-bee",
      `size-${sizeMode}`,
      isWorking ? "is-working" : "",
      isTilted ? "is-tilted" : "",
      isRetired ? "is-retired" : "",
    ].filter(Boolean).join(" ");
    const spriteStyle = spriteUrl
      ? `background-image:url('${spriteUrl}')`
      : `background-color:${getBeeFallbackColor(name)}`;
    return `
      <div class="${cls}" style="left:${xPct.toFixed(3)}%;top:${yPct.toFixed(3)}%;" title="${escapeHtml(name)} · ${escapeHtml(meta.label)}" aria-label="${escapeHtml(name)}">
        <span class="swarm-hive-bee-sprite${spriteUrl ? "" : " is-fallback"}" style="${spriteStyle}"></span>
        ${showDot ? `<span class="swarm-hive-bee-dot ${meta.dotClass}"></span>` : ""}
      </div>
    `;
  }

  function renderHiveSubView(hive) {
    const cells = hive.cells;
    const K = Math.sqrt(3) / 2;
    const ux = (q) => 1.5 * q;
    const uy = (q, r) => 2 * K * (r + q / 2);

    const xs = [0, ...cells.map((c) => ux(c.q))];
    const ys = [0, ...cells.map((c) => uy(c.q, c.r))];
    const minX = Math.min(...xs);
    const maxX = Math.max(...xs);
    const minY = Math.min(...ys);
    const maxY = Math.max(...ys);
    const spanX = maxX - minX + 2;
    const spanY = maxY - minY + 2 * K;

    const stageW = 340;
    const gap = cells.length > 6 ? 4 : 7;
    const R = Math.max(30, Math.min(72, Math.floor((stageW - 12) / spanX - gap / 2)));
    const G = R + gap / 2;
    const mode = R >= 60 ? "full" : R >= 42 ? "mid" : "tiny";
    const CW = Math.max(stageW, Math.ceil(spanX * G + 14));
    const H = Math.max(196, Math.ceil(spanY * G + 14));
    const ox = CW / 2 - ((maxX + minX) / 2) * G;
    const oy = 7 + K * R - minY * G;

    const selectedCell = hiveSelectedCellId === "_coordinator"
      ? {
          id: "_coordinator",
          title: tr("协调员"),
          goal: tr("统筹蜂群目标、分配任务与汇总进度"),
          bees: ["coordinator"],
          done: hive.allDone,
          total: hive.allTotal,
          countOnly: null,
        }
      : (cells.find((c) => c.id === hiveSelectedCellId) || null);
    if (hiveSelectedCellId && !selectedCell) {
      hiveSelectedCellId = null;
    }

    const beeCoords = new Map();
    const beeNodesHtml = [];
    let cellSvg = "";
    let textSvg = "";
    let selSvg = "";

    const pushHexCell = (cx, cy, frac, extraCls, tip, cellId, isSelected) => {
      const f = Math.max(0, Math.min(1, Number(frac) || 0));
      const fullCls = f >= 1 && !/is-busy|is-warn|is-bad/.test(extraCls) ? " is-full" : "";
      const selCls = isSelected ? " is-selected" : "";
      cellSvg += `<path class="swarm-hive-cell${fullCls}${extraCls ? " " + extraCls : ""}${selCls}" data-hive-cell="${escapeHtml(cellId)}" d="${hexPathD(cx, cy, R, 0)}"><title>${escapeHtml(tip)}</title></path>`;
      if (f > 0) {
        cellSvg += `<path class="swarm-hive-prog" pathLength="1" stroke-dasharray="${f.toFixed(3)} 1" d="${hexPathD(cx, cy, R - 2.2, -120)}"></path>`;
      }
      if (isSelected) {
        selSvg = `<path class="swarm-hive-selring" d="${hexPathD(cx, cy, R + 1.8, 0)}"></path>`;
      }
    };

    // 1. Center Coordinator Hexagon
    const coordFrac = hive.allTotal > 0 ? hive.allDone / hive.allTotal : 0;
    const coordTip = `${tr("协调员")} · ${hive.allDone}/${hive.allTotal} ${tr("已完成")}`;
    pushHexCell(ox, oy, coordFrac, "is-hub", coordTip, "_coordinator", hiveSelectedCellId === "_coordinator");

    const coordY = mode === "full" ? oy - R * 0.14 : oy - 7;
    beeCoords.set("coordinator", { x: ox, y: coordY });
    beeNodesHtml.push(
      renderHiveBeeHtml(
        "coordinator",
        hive.beeStates.get("coordinator") || "idle",
        (ox / CW) * 100,
        (coordY / H) * 100,
        mode === "full" ? "q" : "m"
      )
    );
    if (mode === "full") {
      textSvg += `<text class="swarm-hive-title is-hub" x="${ox.toFixed(1)}" y="${(oy + R * 0.42).toFixed(1)}">${escapeHtml(tr("协调员"))}</text>`;
      textSvg += `<text class="swarm-hive-sub${hive.coordinatorNeedsYou ? " is-warn" : ""}" x="${ox.toFixed(1)}" y="${(oy + R * 0.42 + 13).toFixed(1)}">${escapeHtml(hive.coordinatorNeedsYou ? tr("待确认") : `${hive.allDone}/${hive.allTotal} ${tr("完成")}`)}</text>`;
    } else {
      textSvg += `<text class="swarm-hive-sub is-sm${hive.coordinatorNeedsYou ? " is-warn" : ""}" x="${ox.toFixed(1)}" y="${(oy + R * 0.56).toFixed(1)}">${escapeHtml(hive.coordinatorNeedsYou ? tr("待确认") : `${hive.allDone}/${hive.allTotal}`)}</text>`;
    }

    // 2. Surrounding Workstream / Status Hexagons
    const stateRank = (name) => {
      const st = hive.beeStates.get(name) || "idle";
      return { issue: 0, wait: 1, working: 2, idle: 3, done: 4, retired: 5 }[st] ?? 6;
    };

    cells.forEach((c) => {
      const cx = ox + ux(c.q) * G;
      const cy = oy + uy(c.q, c.r) * G;
      const frac = c.total > 0 ? c.done / c.total : 0;
      const states = c.bees.map((n) => hive.beeStates.get(n) || "idle");
      const aggCls = states.includes("issue")
        ? "is-bad"
        : states.includes("wait")
          ? "is-warn"
          : states.includes("working")
            ? "is-busy"
            : "";
      const countText = c.countOnly != null ? `${c.countOnly} ${tr("位")}` : `${c.done}/${c.total}`;
      const tip = `${c.title} · ${countText}`;
      pushHexCell(cx, cy, frac, aggCls, tip, c.id, hiveSelectedCellId === c.id);

      const orderedBees = [...c.bees].sort((a, b) => stateRank(a) - stateRank(b) || a.localeCompare(b));
      const titleY = cy - K * R + (mode === "full" ? 23 : 18);
      const maxTitleUnits = Math.max(6, Math.floor((R * 1.26) / 7));
      textSvg += `<text class="swarm-hive-title${mode === "full" ? "" : " is-sm"}" x="${cx.toFixed(1)}" y="${titleY.toFixed(1)}">${escapeHtml(clipHiveText(c.title, maxTitleUnits))}</text>`;
      textSvg += `<text class="swarm-hive-sub is-sm" x="${cx.toFixed(1)}" y="${(titleY + 12).toFixed(1)}">${escapeHtml(countText)}</text>`;

      const maxVisible = mode === "full" ? 3 : mode === "mid" ? 2 : 1;
      const shown = orderedBees.length > maxVisible ? orderedBees.slice(0, Math.max(1, maxVisible - 1)) : orderedBees;
      const overflowCount = orderedBees.length - shown.length;
      const beeSize = mode === "full" ? "s" : "xs";
      const totalSlots = shown.length + (overflowCount > 0 ? 1 : 0);
      const spacing = mode === "full" ? (totalSlots >= 3 ? 23 : 26) : 20;
      const beeRowY = cy + R * 0.24;

      shown.forEach((name, idx) => {
        const bx = cx + (idx - (totalSlots - 1) / 2) * spacing;
        const by = beeRowY;
        beeCoords.set(name, { x: bx, y: by });
        beeNodesHtml.push(
          renderHiveBeeHtml(name, hive.beeStates.get(name) || "idle", (bx / CW) * 100, (by / H) * 100, beeSize)
        );
      });

      orderedBees.slice(shown.length).forEach((hiddenName) => {
        beeCoords.set(hiddenName, { x: cx, y: beeRowY });
      });

      if (overflowCount > 0) {
        const badgeX = cx + (shown.length - (totalSlots - 1) / 2) * spacing;
        textSvg += `<text class="swarm-hive-more" x="${badgeX.toFixed(1)}" y="${(beeRowY + 4).toFixed(1)}">+${overflowCount}</text>`;
      }
    });

    // 3. Wait links (dashed amber arrows) & recent message beam (blue pulse)
    let linkSvg = "";
    hive.waitLinks.forEach(({ from, to }) => {
      const p1 = beeCoords.get(from);
      const p2 = beeCoords.get(to);
      if (!p1 || !p2) return;
      const mx = (p1.x + p2.x) / 2;
      const my = (p1.y + p2.y) / 2 - 14;
      linkSvg += `<path class="swarm-hive-wait-link" d="M ${p1.x.toFixed(1)} ${p1.y.toFixed(1)} Q ${mx.toFixed(1)} ${my.toFixed(1)} ${p2.x.toFixed(1)} ${p2.y.toFixed(1)}" marker-end="url(#swarm-hive-arrow)"></path>`;
    });

    if (hive.beam) {
      const pFrom = beeCoords.get(hive.beam.from);
      if (pFrom) {
        hive.beam.targets.forEach((tName) => {
          const pTo = beeCoords.get(tName);
          if (!pTo) return;
          const mx = (pFrom.x + pTo.x) / 2;
          const my = (pFrom.y + pTo.y) / 2 - 12;
          linkSvg += `<path class="swarm-hive-beam-link" d="M ${pFrom.x.toFixed(1)} ${pFrom.y.toFixed(1)} Q ${mx.toFixed(1)} ${my.toFixed(1)} ${pTo.x.toFixed(1)} ${pTo.y.toFixed(1)}"></path>`;
          linkSvg += `<circle class="swarm-hive-beam-dot" cx="${((pFrom.x + 2 * mx + pTo.x) / 4).toFixed(1)}" cy="${((pFrom.y + 2 * my + pTo.y) / 4).toFixed(1)}" r="3.2"></circle>`;
        });
      }
    }

    // 4. Selected Cell Detail Card (or helpful tap hint)
    let detailHtml = "";
    if (selectedCell) {
      const detailMembersHtml = selectedCell.bees.length > 0
        ? selectedCell.bees.map((name) => {
            const st = hive.beeStates.get(name) || "idle";
            const meta = hiveStateMeta(st);
            const info = hive.memberByName.get(name);
            const convId = info?.conversationId || info?.conversationID || (name === "coordinator" ? hive.coordinatorId : "");
            const lastPost = hive.lastPostByAgent.get(name);
            const snippet = info?.lastActivity || (lastPost ? String(lastPost.text || "").replace(/\s+/g, " ").trim().slice(0, 72) : meta.label);
            const spriteUrl = getPixelBeeSpriteURL(name, beePoseForHiveState(st));
            const avatarStyle = spriteUrl
              ? `background-image:url('${spriteUrl}')`
              : `background-color:${getBeeFallbackColor(name)}`;
            return `
              <div class="swarm-hive-member-row">
                <span class="swarm-hive-member-bee${beePoseForHiveState(st) === "working" ? " is-working" : ""}${st === "retired" ? " is-retired" : ""}" style="${avatarStyle}"></span>
                <div class="swarm-hive-member-info">
                  <div class="swarm-hive-member-top">
                    <span class="swarm-hive-member-name">${escapeHtml(name)}</span>
                    <span class="swarm-hive-member-badge ${meta.dotClass}">${escapeHtml(meta.label)}</span>
                  </div>
                  ${snippet ? `<div class="swarm-hive-member-note">${escapeHtml(snippet)}</div>` : ""}
                </div>
                ${convId && !info?.isCurrent ? `<button type="button" class="swarm-action-btn swarm-jump-btn" data-conv="${escapeHtml(convId)}"><span>${escapeHtml(tr("查看"))}</span>${SVG_CHEVRON_RIGHT}</button>` : ""}
              </div>
            `;
          }).join("")
        : `<div class="swarm-empty swarm-empty-inline">${escapeHtml(tr("该工作线暂未分配成员"))}</div>`;

      detailHtml = `
        <div class="swarm-hive-detail">
          <div class="swarm-hive-detail-head">
            <div class="swarm-hive-detail-titles">
              <div class="swarm-hive-detail-title">${escapeHtml(selectedCell.title)}</div>
              ${selectedCell.goal ? `<div class="swarm-hive-detail-goal">${escapeHtml(selectedCell.goal)}</div>` : ""}
            </div>
            <button type="button" class="swarm-hive-detail-close" data-hive-close="1" aria-label="${escapeHtml(tr("收起"))}">${escapeHtml(tr("收起"))}</button>
          </div>
          <div class="swarm-hive-detail-list">${detailMembersHtml}</div>
        </div>
      `;
    } else {
      detailHtml = `<div class="swarm-hive-hint">${escapeHtml(tr("点击任意六边形蜂房，查看对应工作线与成员动态"))}</div>`;
    }

    const aspectPct = ((H / CW) * 100).toFixed(3);
    return `
      <div class="swarm-card swarm-graph-card swarm-hive-card">
        <div class="swarm-hive-stage" style="padding-bottom:${aspectPct}%;">
          <svg class="swarm-hive-svg" viewBox="0 0 ${CW} ${H}" role="img" aria-label="${escapeHtml(tr("蜂群蜂巢工作图"))}">
            <defs>
              <marker id="swarm-hive-arrow" viewBox="0 0 8 8" refX="6" refY="4" markerWidth="6" markerHeight="6" orient="auto">
                <path d="M0 1 L7 4 L0 7 Z" class="swarm-hive-arrow-head"></path>
              </marker>
            </defs>
            ${cellSvg}
            ${selSvg}
            ${linkSvg}
            ${textSvg}
          </svg>
          <div class="swarm-hive-bee-layer" aria-hidden="true">
            ${beeNodesHtml.join("")}
          </div>
        </div>
        <div class="swarm-hive-legend">
          <span class="swarm-hive-legend-item"><span class="swarm-hive-legend-dot is-working"></span>${escapeHtml(tr("工作中"))}</span>
          <span class="swarm-hive-legend-item"><span class="swarm-hive-legend-dot is-wait"></span>${escapeHtml(tr("等待中"))}</span>
          <span class="swarm-hive-legend-item"><span class="swarm-hive-legend-dot is-done"></span>${escapeHtml(tr("已完成"))}</span>
          <span class="swarm-hive-legend-item"><span class="swarm-hive-legend-dot is-retired"></span>${escapeHtml(tr("待命/归档"))}</span>
        </div>
        <div class="swarm-graph-divider"></div>
        ${detailHtml}
      </div>
    `;
  }

  function buildTopologySvg(members, directedEdges, hasDoneByAgent, options = {}) {
    const hideInactive = Boolean(options.hideInactive);
    const selectedNode = options.selectedNode || null;
    const memberByName = new Map(members.map((m) => [m.name, m]));
    const degree = new Map();
    const undirectedMap = new Map();

    const isActiveMember = (name) => {
      if (name === "coordinator") return true;
      const m = memberByName.get(name);
      return Boolean(m && !m.killed);
    };

    const effectiveDirected = hideInactive
      ? directedEdges.filter((e) => isActiveMember(e.from) && (e.to === "all" || isActiveMember(e.to)))
      : directedEdges;

    for (const edge of effectiveDirected) {
      degree.set(edge.from, (degree.get(edge.from) || 0) + edge.count);
      degree.set(edge.to, (degree.get(edge.to) || 0) + edge.count);
      const pairKey = edge.from < edge.to ? `${edge.from}|||${edge.to}` : `${edge.to}|||${edge.from}`;
      const existing = undirectedMap.get(pairKey);
      if (existing) {
        existing.count += edge.count;
      } else {
        undirectedMap.set(pairKey, { a: edge.from, b: edge.to, count: edge.count });
      }
    }

    const hubName = memberByName.has("coordinator") || degree.has("coordinator")
      ? "coordinator"
      : (Array.from(degree.entries()).sort((a, b) => b[1] - a[1])[0]?.[0] || members[0]?.name || "coordinator");

    // Include ALL participants (both members with interactions and active members) — no 6-node hard truncation!
    const peerSet = new Set();
    for (const n of degree.keys()) {
      if (n !== hubName && n !== "all") peerSet.add(n);
    }
    members.forEach((m) => {
      if (!m.name || m.name === hubName) return;
      if (hideInactive && m.killed) return;
      peerSet.add(m.name);
    });

    let peerNodes = Array.from(peerSet).sort((a, b) => {
      const diff = (degree.get(b) || 0) - (degree.get(a) || 0);
      if (diff !== 0) return diff;
      const aAlive = isActiveMember(a) ? 0 : 1;
      const bAlive = isActiveMember(b) ? 0 : 1;
      if (aAlive !== bAlive) return aAlive - bAlive;
      return a.localeCompare(b);
    });
    if (peerNodes.length === 0 && degree.has("all")) {
      peerNodes = ["all"];
    }

    const W = 360;
    const nodeH = 28;
    const positions = new Map();

    const calcNodeWidth = (name, isHub) => {
      const disp = truncateNodeLabel(name, isHub ? 14 : 11);
      return Math.max(76, Math.min(108, Math.round(disp.length * 6.8 + 26)));
    };

    const placeRow = (rowNodes, y, rowTag) => {
      const n = rowNodes.length;
      if (n === 0) return;
      const slotW = (W - 16) / n;
      rowNodes.forEach((name, idx) => {
        const w = Math.min(calcNodeWidth(name, false), Math.floor(slotW - 8));
        const x = 8 + slotW * (idx + 0.5);
        positions.set(name, { name, x, y, w, h: nodeH, isHub: false, row: rowTag });
      });
    };

    let H = 168;
    if (peerNodes.length === 0) {
      H = 72;
      positions.set(hubName, { name: hubName, x: W / 2, y: 36, w: calcNodeWidth(hubName, true), h: nodeH, isHub: true, row: "hub" });
    } else if (peerNodes.length <= 3) {
      H = 168;
      positions.set(hubName, { name: hubName, x: W / 2, y: 28, w: calcNodeWidth(hubName, true), h: nodeH, isHub: true, row: "hub" });
      placeRow(peerNodes, 134, "bot");
    } else {
      // Dynamic multi-row symmetric layout: split peers evenly into top rows & bottom rows around center hub
      const perRow = 3;
      const topTotal = Math.ceil(peerNodes.length / 2);
      const topList = peerNodes.slice(0, topTotal);
      const botList = peerNodes.slice(topTotal);
      const topRows = [];
      for (let i = 0; i < topList.length; i += perRow) topRows.push(topList.slice(i, i + perRow));
      const botRows = [];
      for (let i = 0; i < botList.length; i += perRow) botRows.push(botList.slice(i, i + perRow));

      const rowGap = 62;
      const hubGap = 86;
      const padY = 30;
      let curY = padY;
      topRows.forEach((row, idx) => {
        placeRow(row, curY, `top-${idx}`);
        if (idx < topRows.length - 1) curY += rowGap;
      });
      const hubY = curY + hubGap;
      positions.set(hubName, { name: hubName, x: W / 2, y: hubY, w: calcNodeWidth(hubName, true), h: nodeH, isHub: true, row: "hub" });
      curY = hubY + hubGap;
      botRows.forEach((row, idx) => {
        placeRow(row, curY, `bot-${idx}`);
        if (idx < botRows.length - 1) curY += rowGap;
      });
      H = curY + padY;
    }

    const finished = Boolean(options.finished);
    const getDotFill = (name) => {
      const m = memberByName.get(name);
      if (!m) return (finished || hasDoneByAgent.has(name)) ? "var(--agy-success)" : "var(--agy-fg-muted)";
      if (m.killed) return (finished || m.hasDone || hasDoneByAgent.has(name)) ? "var(--agy-success)" : "var(--agy-fg-muted)";
      if (m.status === "working") return "var(--agy-primary)";
      if (m.status === "error" || m.status === "stuck") return "var(--agy-error)";
      if (finished || m.hasDone || hasDoneByAgent.has(name)) return "var(--agy-success)";
      return "var(--agy-fg-muted)";
    };

    const visibleEdges = Array.from(undirectedMap.values())
      .filter((e) => positions.has(e.a) && positions.has(e.b))
      .sort((a, b) => b.count - a.count);

    const nodeBoxes = Array.from(positions.values()).map((n) => ({
      x1: n.x - n.w / 2 - 4,
      x2: n.x + n.w / 2 + 4,
      y1: n.y - n.h / 2 - 4,
      y2: n.y + n.h / 2 + 4,
    }));

    const overlapsAnyNode = (cx, cy, bw) => {
      const rx1 = cx - bw / 2;
      const rx2 = cx + bw / 2;
      const ry1 = cy - 9;
      const ry2 = cy + 9;
      return nodeBoxes.some((b) => rx1 < b.x2 && rx2 > b.x1 && ry1 < b.y2 && ry2 > b.y1);
    };

    const edgeLines = [];
    const edgeLabels = [];
    const placedLabels = [];
    const countUnit = tr("次");
    // When there are many edges (> 12) and no node is selected, keep the canvas uncluttered
    // by showing clean lines only; tapping any node reveals crisp count badges on its edges.
    const showAllBadges = Boolean(selectedNode) || visibleEdges.length <= 12;

    visibleEdges.forEach((edge) => {
      const p1 = positions.get(edge.a);
      const p2 = positions.get(edge.b);
      if (!p1 || !p2) return;

      const isEdgeHighlighted = !selectedNode || edge.a === selectedNode || edge.b === selectedNode;
      const edgeCls = `swarm-topo-edge${selectedNode ? (isEdgeHighlighted ? " is-highlighted" : " is-dimmed") : (visibleEdges.length > 12 ? " is-dense" : "")}`;
      const badgeCls = `swarm-topo-badge${selectedNode && !isEdgeHighlighted ? " is-dimmed" : ""}`;

      const sameRow = Math.abs(p1.y - p2.y) < 4;
      const crossesHubRow = !sameRow && !p1.isHub && !p2.isHub;
      let pathD = "";
      let lx = (p1.x + p2.x) / 2;
      let ly = (p1.y + p2.y) / 2;

      if (sameRow) {
        const left = p1.x < p2.x ? p1 : p2;
        const right = p1.x < p2.x ? p2 : p1;
        const x1 = left.x + left.w / 2;
        const x2 = right.x - right.w / 2;
        const span = Math.abs(right.x - left.x);
        if (span > 160) {
          const bendDir = String(left.row).startsWith("top") ? -1 : 1;
          const ctrlY = left.y + bendDir * 38;
          pathD = `M ${left.x} ${left.y + bendDir * (left.h / 2)} Q ${(left.x + right.x) / 2} ${ctrlY} ${right.x} ${right.y + bendDir * (right.h / 2)}`;
          lx = (left.x + right.x) / 2;
          ly = left.y + bendDir * 26;
        } else {
          pathD = `M ${x1} ${left.y} L ${x2} ${right.y}`;
          lx = (x1 + x2) / 2;
          ly = String(left.row).startsWith("top") ? left.y + 18 : left.y - 18;
        }
      } else if (crossesHubRow) {
        const top = p1.y < p2.y ? p1 : p2;
        const bot = p1.y < p2.y ? p2 : p1;
        const avgX = (top.x + bot.x) / 2;
        const laneX = avgX >= W / 2 ? W - 14 : 14;
        const y1 = top.y + top.h / 2;
        const y2 = bot.y - bot.h / 2;
        pathD = `M ${top.x} ${y1} Q ${laneX} ${(y1 + y2) / 2} ${bot.x} ${y2}`;
        lx = (top.x + 2 * laneX + bot.x) / 4;
        ly = (y1 + y2) / 2;
      } else {
        const top = p1.y < p2.y ? p1 : p2;
        const bot = p1.y < p2.y ? p2 : p1;
        const y1 = top.y + top.h / 2;
        const y2 = bot.y - bot.h / 2;
        const dy = y2 - y1;
        if (dy > 110) {
          const sideSign = (top.isHub ? bot.x : top.x) >= W / 2 ? 1 : -1;
          const ctrlX = (top.x + bot.x) / 2 + sideSign * 34;
          pathD = `M ${top.x} ${y1} Q ${ctrlX.toFixed(1)} ${((y1 + y2) / 2).toFixed(1)} ${bot.x} ${y2}`;
          lx = (top.x + 2 * ctrlX + bot.x) / 4;
          ly = (y1 + y2) / 2;
        } else {
          pathD = `M ${top.x} ${y1} L ${bot.x} ${y2}`;
          lx = (top.x + bot.x) / 2;
          ly = (y1 + y2) / 2;
        }
      }

      edgeLines.push(`<path class="${edgeCls}" d="${pathD}" fill="none" stroke-width="${isEdgeHighlighted && selectedNode ? "1.75" : "1.15"}"></path>`);

      const shouldDrawBadge = selectedNode ? isEdgeHighlighted : showAllBadges;
      if (!shouldDrawBadge) return;

      const badgeLabel = `${edge.count}${countUnit}`;
      const bw = Math.max(30, badgeLabel.length * 7 + 12);

      let placed = false;
      for (let attempt = 0; attempt < 8; attempt++) {
        const hitLabel = placedLabels.some((prev) => Math.abs(prev.x - lx) < 34 && Math.abs(prev.y - ly) < 19);
        const hitNode = overlapsAnyNode(lx, ly, bw);
        if (!hitLabel && !hitNode) {
          placed = true;
          break;
        }
        ly += attempt % 2 === 0 ? 18 : -20;
      }
      if (!placed && visibleEdges.length > 12) return;
      ly = Math.max(12, Math.min(H - 12, ly));
      lx = Math.max(bw / 2 + 4, Math.min(W - bw / 2 - 4, lx));
      placedLabels.push({ x: lx, y: ly });

      edgeLabels.push(`
        <g class="${badgeCls}">
          <rect x="${(lx - bw / 2).toFixed(1)}" y="${(ly - 9).toFixed(1)}" width="${bw}" height="18" rx="9"></rect>
          <text x="${lx.toFixed(1)}" y="${(ly + 3.5).toFixed(1)}" text-anchor="middle">${escapeHtml(badgeLabel)}</text>
        </g>
      `);
    });

    const linkedToSelected = new Set();
    if (selectedNode) {
      linkedToSelected.add(selectedNode);
      visibleEdges.forEach((e) => {
        if (e.a === selectedNode) linkedToSelected.add(e.b);
        if (e.b === selectedNode) linkedToSelected.add(e.a);
      });
    }

    const nodeEls = Array.from(positions.values()).map((n) => {
      const disp = truncateNodeLabel(n.name, n.isHub ? 14 : 11);
      const rx = (n.x - n.w / 2).toFixed(1);
      const ry = (n.y - n.h / 2).toFixed(1);
      const dotX = (n.x - n.w / 2 + 12).toFixed(1);
      const textX = (n.x + 5).toFixed(1);
      const dotFill = getDotFill(n.name);
      const isSelected = selectedNode === n.name;
      const isDimmed = Boolean(selectedNode && !linkedToSelected.has(n.name));
      return `
        <g class="swarm-topo-node${n.isHub ? " is-hub" : ""}${isSelected ? " is-selected" : ""}${isDimmed ? " is-dimmed" : ""}" data-topo-node="${escapeHtml(n.name)}">
          <title>${escapeHtml(n.name)}</title>
          <rect x="${rx}" y="${ry}" width="${n.w}" height="${n.h}" rx="8"></rect>
          <circle cx="${dotX}" cy="${n.y}" r="3" fill="${dotFill}"></circle>
          <text x="${textX}" y="${n.y + 4}" text-anchor="middle">${escapeHtml(disp)}</text>
        </g>
      `;
    });

    return `
      <svg class="swarm-topo-svg" viewBox="0 0 ${W} ${H}" role="img" aria-label="${escapeHtml(tr("协作关系拓扑"))}">
        ${edgeLines.join("")}
        ${nodeEls.join("")}
        ${edgeLabels.join("")}
      </svg>
    `;
  }

  function renderGraphTab(container) {
    const members = Array.isArray(swarmSnapshot.members) ? swarmSnapshot.members : [];
    const msgs = Array.isArray(swarmSnapshot.messages) ? swarmSnapshot.messages : [];
    const { hasDoneByAgent } = buildAgentPostIndex(msgs, members);
    const finished = isSwarmFinished(swarmSnapshot, swarmSnapshot.brief || swarmBrief, hasDoneByAgent);

    // Whitelist valid mention targets to avoid false positives like "@2x"
    const validTargets = new Set();
    members.forEach((m) => { if (m.name) validTargets.add(String(m.name)); });
    msgs.forEach((m) => { if (m.agent) validTargets.add(String(m.agent)); });
    validTargets.add("all");

    const mentionCounts = new Map();
    let totalInteractions = 0;
    msgs.forEach((m) => {
      const from = String(m.agent || "").trim();
      if (!from || !Array.isArray(m.mentions)) return;
      const dedup = new Set();
      m.mentions.forEach((rawTarget) => {
        const target = String(rawTarget || "").trim();
        if (!target || target === from || !validTargets.has(target) || dedup.has(target)) return;
        dedup.add(target);
        const key = `${from}|||${target}`;
        mentionCounts.set(key, (mentionCounts.get(key) || 0) + 1);
        totalInteractions++;
      });
    });

    const directedEdges = Array.from(mentionCounts.entries())
      .map(([key, count]) => {
        const [from, to] = key.split("|||");
        return { from, to, count };
      })
      .sort((a, b) => b.count - a.count || a.from.localeCompare(b.from));

    if (directedEdges.length === 0 && members.length === 0) {
      container.innerHTML = `<div class="swarm-empty">${escapeHtml(tr("暂无协作关系数据"))}</div>`;
      return;
    }

    const isHive = graphSubView !== "mentions";
    const hive = isHive ? buildHiveModel(swarmSnapshot) : null;
    const rightMetaHtml = isHive
      ? `<span class="swarm-section-meta tabular-nums">${hive.cells.length + 1} ${escapeHtml(tr("蜂房"))} · ${hive.totalWorkers + 1} ${escapeHtml(tr("成员"))}</span>`
      : `
        <div class="swarm-graph-meta-actions">
          <button type="button" class="swarm-graph-filter-btn${graphHideInactive ? " is-active" : ""}" data-graph-filter="inactive" aria-pressed="${graphHideInactive ? "true" : "false"}">${escapeHtml(tr("仅活跃"))}</button>
          <span class="swarm-section-meta tabular-nums">${totalInteractions} ${escapeHtml(tr("次交互"))}</span>
        </div>
      `;

    const toolbarHtml = `
      <div class="swarm-graph-toolbar">
        <div class="swarm-graph-seg" role="group" aria-label="${escapeHtml(tr("协作图视图切换"))}">
          <button type="button" class="swarm-graph-seg-btn${isHive ? " active" : ""}" data-graph-view="hive" aria-pressed="${isHive ? "true" : "false"}">${SVG_HEXAGON}<span>${escapeHtml(tr("蜂巢"))}</span></button>
          <button type="button" class="swarm-graph-seg-btn${!isHive ? " active" : ""}" data-graph-view="mentions" aria-pressed="${!isHive ? "true" : "false"}">${SVG_GRAPH_LINKS}<span>${escapeHtml(tr("关系图"))}</span></button>
        </div>
        ${rightMetaHtml}
      </div>
    `;

    let bodyHtml = "";
    if (isHive) {
      bodyHtml = renderHiveSubView(hive);
    } else {
      const svgHtml = buildTopologySvg(members, directedEdges, hasDoneByAgent, {
        hideInactive: graphHideInactive,
        selectedNode: selectedTopoNode,
        finished,
      });
      const memberByName = new Map(members.map((m) => [m.name, m]));
      const filteredEdges = selectedTopoNode
        ? directedEdges.filter((edge) => edge.from === selectedTopoNode || edge.to === selectedTopoNode)
        : directedEdges;
      const selInfo = selectedTopoNode ? memberByName.get(selectedTopoNode) : null;
      const selConvId = selInfo?.conversationId || selInfo?.conversationID || (selectedTopoNode === "coordinator" ? (swarmSnapshot.coordinatorId || swarmSnapshot.coordinatorID || "") : "");
      const selectedBarHtml = selectedTopoNode
        ? `
          <div class="swarm-topo-selected-bar">
            <span class="swarm-topo-selected-name">@${escapeHtml(selectedTopoNode)}</span>
            <div class="swarm-topo-selected-actions">
              <button type="button" class="swarm-topo-clear-btn" data-topo-clear="1">${escapeHtml(tr("清除筛选"))}</button>
              ${selConvId && !selInfo?.isCurrent ? `<button type="button" class="swarm-action-btn swarm-jump-btn" data-conv="${escapeHtml(selConvId)}"><span>${escapeHtml(tr("查看"))}</span>${SVG_CHEVRON_RIGHT}</button>` : ""}
            </div>
          </div>
        `
        : "";
      const edgesHtml = filteredEdges.length > 0
        ? filteredEdges.map((edge) => `
            <div class="swarm-edge-row">
              <span class="swarm-edge-label">${escapeHtml(edge.from)} <span class="swarm-edge-arrow" aria-hidden="true">→</span> ${escapeHtml(edge.to)}</span>
              <span class="swarm-edge-count tabular-nums">${edge.count} ${escapeHtml(tr("次"))}</span>
            </div>
          `).join("")
        : `<div class="swarm-empty swarm-empty-inline">${escapeHtml(tr("暂无提及记录"))}</div>`;

      bodyHtml = `
        <div class="swarm-card swarm-graph-card">
          <div class="swarm-topo-wrap">
            ${svgHtml}
          </div>
          ${selectedBarHtml}
          <div class="swarm-graph-divider"></div>
          <div class="swarm-edges-list">
            ${edgesHtml}
          </div>
        </div>
      `;
    }

    container.innerHTML = `
      <div class="swarm-graph-container">
        ${toolbarHtml}
        ${bodyHtml}
      </div>
    `;

    // Bind segmented view switcher
    container.querySelectorAll(".swarm-graph-seg-btn").forEach((btn) => {
      btn.onclick = () => {
        const mode = btn.getAttribute("data-graph-view");
        if (mode) setGraphSubView(mode);
      };
    });

    // Bind active-only toggle in Mentions view
    const filterBtn = container.querySelector('[data-graph-filter="inactive"]');
    if (filterBtn) {
      filterBtn.onclick = () => {
        graphHideInactive = !graphHideInactive;
        selectedTopoNode = null;
        renderGraphTab(container);
      };
    }

    // Bind hexagon cell tap in Hive view
    container.querySelectorAll("[data-hive-cell]").forEach((el) => {
      el.onclick = () => {
        const cid = el.getAttribute("data-hive-cell");
        if (!cid) return;
        hiveSelectedCellId = hiveSelectedCellId === cid ? null : cid;
        renderGraphTab(container);
      };
    });

    const closeDetailBtn = container.querySelector('[data-hive-close="1"]');
    if (closeDetailBtn) {
      closeDetailBtn.onclick = () => {
        hiveSelectedCellId = null;
        renderGraphTab(container);
      };
    }

    // Bind node tap & clear filter in Mentions view
    container.querySelectorAll("[data-topo-node]").forEach((el) => {
      el.onclick = () => {
        const name = el.getAttribute("data-topo-node");
        if (!name) return;
        selectedTopoNode = selectedTopoNode === name ? null : name;
        renderGraphTab(container);
      };
    });

    const clearTopoBtn = container.querySelector('[data-topo-clear="1"]');
    if (clearTopoBtn) {
      clearTopoBtn.onclick = () => {
        selectedTopoNode = null;
        renderGraphTab(container);
      };
    }

    // Bind conversation jump buttons inside Hive detail / Topology bar
    container.querySelectorAll(".swarm-jump-btn").forEach((btn) => {
      btn.onclick = () => jumpToSwarmConversation(btn.getAttribute("data-conv"));
    });
  }

  function formatShortTime(isoStr) {
    try {
      const str = String(isoStr || "").trim();
      if (!str) return "";
      // Fast-path for "YYYY-MM-DD HH:mm:ss" local timestamps from board.jsonl
      const plainMatch = str.match(/\b(\d{2}:\d{2})(?::\d{2})?$/);
      if (plainMatch) return plainMatch[1];
      const d = new Date(str);
      if (isNaN(d.getTime())) return str;
      return d.toLocaleTimeString([], { hour: "2-digit", minute: "2-digit", hour12: false });
    } catch (_) {
      return String(isoStr || "");
    }
  }

  function formatFullTime(isoStr) {
    try {
      const d = new Date(isoStr);
      if (isNaN(d.getTime())) return String(isoStr || "");
      return d.toLocaleTimeString([], { hour: "2-digit", minute: "2-digit", second: "2-digit", hour12: false });
    } catch (_) {
      return String(isoStr || "");
    }
  }

  function escapeHtml(str) {
    if (!str && str !== 0) return "";
    return String(str)
      .replace(/&/g, "&amp;")
      .replace(/</g, "&lt;")
      .replace(/>/g, "&gt;")
      .replace(/"/g, "&quot;")
      .replace(/'/g, "&#039;");
  }

  // Pixel bee sprite engine (ported from desktop swarm_board/hive.js; used by Hive map & conversation sidebar badge)
  const pixelBeeCache = new Map();
  const BEE_HUE_PALETTE = [34, 152, 198, 12, 86, 174, 212, 26, 122, 42, 186, 6];

  function beeHueForName(name) {
    const clean = String(name || "").trim().toLowerCase();
    if (!clean || clean === "coordinator") return 46;
    let h = 2166136261;
    for (let i = 0; i < clean.length; i++) {
      h ^= clean.charCodeAt(i);
      h = Math.imul(h, 16777619);
    }
    return BEE_HUE_PALETTE[Math.abs(h) % BEE_HUE_PALETTE.length];
  }

  function getBeeFallbackColor(name) {
    const hue = beeHueForName(name);
    return `hsl(${hue}, 74%, 56%)`;
  }

  function shiftHue(h, target, amount) {
    const d = (((target - h + 540) % 360) + 360) % 360 - 180;
    return h + d * amount;
  }

  function hslToRGBA(rawH, rawS, rawL, a = 255) {
    const h = ((rawH % 360) + 360) % 360;
    const s = rawS / 100;
    const l = rawL / 100;
    const amp = s * Math.min(l, 1 - l);
    const comp = (n) => {
      const k = (n + h / 30) % 12;
      const v = l - amp * Math.max(-1, Math.min(k - 3, 9 - k, 1));
      return Math.max(0, Math.min(255, Math.round(v * 255)));
    };
    return [comp(0), comp(8), comp(4), a];
  }

  function drawPixelBeeFrame(ctx, offsetX, name, pose, frame) {
    const w = 22, h = 18;
    const img = ctx.createImageData(w, h);
    const data = img.data;
    const setPixel = (x, y, col) => {
      if (x < 0 || y < 0 || x >= w || y >= h) return;
      const idx = (y * w + x) * 4;
      const sa = col[3] / 255;
      if (col[3] === 255) {
        data[idx] = col[0];
        data[idx + 1] = col[1];
        data[idx + 2] = col[2];
        data[idx + 3] = 255;
      } else if (col[3] > 0) {
        const da = data[idx + 3] / 255;
        const outA = sa + da * (1 - sa);
        if (outA <= 0) return;
        data[idx] = Math.round((col[0] * sa + data[idx] * da * (1 - sa)) / outA);
        data[idx + 1] = Math.round((col[1] * sa + data[idx + 1] * da * (1 - sa)) / outA);
        data[idx + 2] = Math.round((col[2] * sa + data[idx + 2] * da * (1 - sa)) / outA);
        data[idx + 3] = Math.round(outA * 255);
      }
    };

    const isQueen = String(name || "").trim().toLowerCase() === "coordinator";
    const hue = beeHueForName(name);
    const r = {
      spec: hslToRGBA(shiftHue(hue, 55, 0.28), 96, 90),
      hi: hslToRGBA(shiftHue(hue, 55, 0.18), 90, 74),
      mid: hslToRGBA(hue, 78, 60),
      sh: hslToRGBA(shiftHue(hue, 220, 0.22), 58, 44),
      ol: hslToRGBA(shiftHue(hue, 220, 0.35), 42, 19),
      skh: hslToRGBA(shiftHue(hue, 220, 0.15), 20, 30),
      sk: hslToRGBA(shiftHue(hue, 220, 0.30), 24, 18),
      skd: hslToRGBA(shiftHue(hue, 220, 0.45), 32, 10),
    };

    const cx = 11.0, cy = 10.5, rx = 7.3, ry = 4.8;
    const inside = (x, y) => {
      const nx = (x + 0.5 - cx) / rx;
      const ny = (y + 0.5 - cy) / ry;
      return nx * nx + ny * ny <= 1.0;
    };
    const lenL = Math.hypot(-0.42, -0.62, 0.66);
    const lx = -0.42 / lenL, ly = -0.62 / lenL, lz = 0.66 / lenL;
    const n4 = [[1, 0], [-1, 0], [0, 1], [0, -1]];
    const rows = (spec) => {
      const pts = [];
      for (const [rowY, x0, x1] of spec) {
        for (let x = x0; x <= x1; x++) pts.push([x, rowY]);
      }
      return pts;
    };
    const drawWing = (pts, glint) => {
      const set = new Set(pts.map(([x, y]) => `${x},${y}`));
      const edgeCol = [140, 160, 192, 230];
      const fillCol = [255, 255, 255, 184];
      for (const [x, y] of pts) {
        const isEdge = n4.some(([dx, dy]) => !set.has(`${x + dx},${y + dy}`));
        setPixel(x, y, isEdge ? edgeCol : fillCol);
      }
      if (glint) {
        const interior = pts
          .filter(([x, y]) => !n4.some(([dx, dy]) => !set.has(`${x + dx},${y + dy}`)))
          .sort((a, b) => a[1] - b[1] || a[0] - b[0]);
        if (interior.length) setPixel(interior[0][0], interior[0][1], [255, 255, 255, 255]);
      }
    };

    const landed = pose !== "working";
    let backWing = null, frontWing;
    if (landed) {
      frontWing = rows([[5, 14, 17], [6, 13, 18]]);
    } else if (frame === 0) {
      backWing = rows([[1, 16, 17], [2, 16, 18], [3, 15, 18], [4, 15, 17], [5, 15, 16]]);
      frontWing = rows([[0, 13, 14], [1, 12, 15], [2, 11, 15], [3, 11, 14], [4, 11, 13], [5, 11, 12]]);
    } else {
      backWing = rows([[3, 16, 18], [4, 15, 19], [5, 16, 18]]);
      frontWing = rows([[3, 13, 16], [4, 12, 17], [5, 12, 17], [6, 13, 15]]);
    }
    if (backWing) drawWing(backWing, false);

    const stripe = (x, y) => {
      const ny = (y + 0.5 - cy) / ry;
      const u = x + 0.5 + 1.15 * ny * ny;
      return (u > 10.6 && u < 12.5) || (u > 14.3 && u < 16.1) || u > 17.9;
    };

    for (let y = 0; y < h; y++) {
      for (let x = 0; x < w; x++) {
        if (!inside(x, y)) continue;
        const nx = (x + 0.5 - cx) / rx;
        const ny = (y + 0.5 - cy) / ry;
        const nz = Math.sqrt(Math.max(0, 1 - Math.min(1, nx * nx + ny * ny)));
        const intensity = nx * lx + ny * ly + nz * lz;
        if (stripe(x, y)) {
          setPixel(x, y, intensity > 0.80 ? r.skh : intensity > 0.30 ? r.sk : r.skd);
        } else {
          setPixel(x, y, intensity > 0.965 ? r.spec : intensity > 0.78 ? r.hi : intensity > 0.26 ? r.mid : r.sh);
        }
      }
    }

    for (let y = 0; y < h; y++) {
      for (let x = 0; x < w; x++) {
        if (inside(x, y)) continue;
        const nbs = n4.filter(([dx, dy]) => inside(x + dx, y + dy));
        if (!nbs.length) continue;
        const nx = (x + 0.5 - cx) / rx;
        const ny = (y + 0.5 - cy) / ry;
        const n = Math.hypot(nx, ny);
        const d = (nx / n) * lx + (ny / n) * ly;
        const nextToStripe = nbs.some(([dx, dy]) => stripe(x + dx, y + dy));
        setPixel(x, y, d > 0.5 && !nextToStripe ? r.sh : r.ol);
      }
    }

    setPixel(19, 10, r.ol);
    setPixel(20, 10, r.ol);
    if (pose === "asleep") {
      // Closed sleeping eyes
      setPixel(6, 10, r.skd);
      setPixel(7, 10, r.skd);
      setPixel(8, 10, r.skd);
    } else {
      setPixel(6, 9, [255, 255, 255, 255]);
      setPixel(7, 9, r.skd);
      setPixel(6, 10, r.skd);
      setPixel(7, 10, r.skd);
    }
    setPixel(5, 11, [245, 132, 96, 140]);
    setPixel(4, 11, [245, 132, 96, 90]);

    if (isQueen) {
      const g1 = [247, 206, 91, 255], g2 = [255, 233, 166, 255], g3 = [201, 138, 43, 255], gem = [228, 100, 62, 255];
      for (const [cx2, cy2] of [[5, 5], [6, 5], [7, 5], [8, 5], [9, 5]]) setPixel(cx2, cy2, g1);
      setPixel(5, 4, g2);
      setPixel(7, 4, g2);
      setPixel(9, 4, g2);
      setPixel(7, 3, g2);
      setPixel(5, 5, g3);
      setPixel(9, 5, g3);
      setPixel(7, 5, gem);
    }

    drawWing(frontWing, true);
    ctx.putImageData(img, offsetX, 0);
  }

  function getPixelBeeSpriteURL(name, pose = "landed") {
    const isQueen = String(name || "").trim().toLowerCase() === "coordinator";
    const hue = beeHueForName(name);
    const key = `${isQueen ? "q" : hue}|${pose}`;
    if (pixelBeeCache.has(key)) return pixelBeeCache.get(key);
    if (typeof document === "undefined") return "";
    try {
      const canvas = document.createElement("canvas");
      if (!canvas || typeof canvas.getContext !== "function") return "";
      const isWorking = pose === "working";
      canvas.width = isWorking ? 44 : 22;
      canvas.height = 18;
      const ctx = canvas.getContext("2d");
      if (!ctx || typeof ctx.createImageData !== "function") return "";
      if (isWorking) {
        drawPixelBeeFrame(ctx, 0, name, "working", 0);
        drawPixelBeeFrame(ctx, 22, name, "working", 1);
      } else {
        drawPixelBeeFrame(ctx, 0, name, pose, 0);
      }
      const url = canvas.toDataURL("image/png");
      pixelBeeCache.set(key, url);
      return url;
    } catch (_) {
      return "";
    }
  }

  function getQueenBeeSpriteSheetURL(isWorking) {
    return getPixelBeeSpriteURL("coordinator", isWorking ? "working" : "landed");
  }

  function renderListBeeBadge(isWorking) {
    const url = getQueenBeeSpriteSheetURL(Boolean(isWorking));
    if (!url) return "";
    const label = tr("蜂群会话");
    return `<span class="conv-swarm-bee${isWorking ? " is-working" : ""}" style="background-image:url('${url}')" title="${escapeHtml(label)}" aria-label="${escapeHtml(label)}"></span>`;
  }

  return {
    init,
    sync,
    toggleSwarmModal,
    switchTab,
    setGraphSubView,
    getEntryBadgeData,
    syncEntryCards,
    renderListBeeBadge,
  };
})();

if (typeof window !== "undefined") {
  window.SwarmManager = SwarmManager;
}

if (typeof document !== "undefined") {
  if (document.readyState === "loading") {
    document.addEventListener("DOMContentLoaded", SwarmManager.init);
  } else {
    SwarmManager.init();
  }
}
