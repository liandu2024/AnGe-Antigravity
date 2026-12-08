// Git 提交面板：网关直接调用本机 git（状态 / 提交 / 推送），不再消耗一轮 Agent 对话。
// 接口：POST /gateway/git/status | /gateway/git/commit | /gateway/git/push（都带 cascadeId，网关据此定位仓库）。

const gitState = {
  status: null,
  result: null,
  loading: false,
  working: false,
  error: "",
  actionError: "",
  unchecked: new Set(),
  message: "",
  edited: false,
  draftPr: false,
};

// 默认提交信息：只列文件名，让用户在此基础上改写
function suggestCommitMessage(files) {
  if (!files || !files.length) return "";
  const names = files.map((f) => String(f.path).split("/").pop());
  return names.length <= 3 ? "update " + names.join(", ") : `update ${names.length} files`;
}

function gitStatusLabel(status) {
  switch (status) {
    case "ADDED": return ["A", "add"];
    case "UNTRACKED": return ["U", "add"];
    case "DELETED": return ["D", "del"];
    case "RENAMED": return ["R", "ren"];
    case "CONFLICT": return ["!", "del"];
    default: return ["M", "mod"];
  }
}

function gitNotice(text, tone) {
  return `<div class="sheet-state ${tone || ""}"><p>${escapeHtml(text)}</p></div>`;
}

function renderGitSheet() {
  const body = document.getElementById("git-body");
  const footer = document.getElementById("git-sheet-footer");
  if (!body) return;
  const refreshBtn = document.getElementById("btn-git-refresh");
  if (refreshBtn) refreshBtn.disabled = gitState.loading || gitState.working;
  const setFooterHtml = (html) => {
    if (!footer) return;
    if (html) {
      footer.innerHTML = html;
      footer.classList.remove("hidden");
    } else {
      footer.replaceChildren();
      footer.classList.add("hidden");
    }
  };

  if (gitState.result && gitState.result.committed) {
    const r = gitState.result;
    let line = "已提交";
    if (r.commitId) line += " " + r.commitId;
    if (r.pushed) line += "，已推送";
    const failure = r.pushError || gitState.actionError;
    body.innerHTML = `${gitNotice(line, "ok")}
      ${failure ? `${gitNotice("推送失败：" + failure, "warn")}<button type="button" class="git-btn onyx-btn-secondary" data-git="retry-push" ${gitState.working ? "disabled" : ""}>${gitState.working ? "推送中…" : "重试推送"}</button>` : ""}`;
    setFooterHtml(`<button type="button" class="git-btn primary onyx-btn-primary" data-git="done">完成</button>`);
    return;
  }
  if (gitState.loading && !gitState.status) {
    body.innerHTML = '<div class="sheet-state"><div class="ios-spinner"></div><p>正在读取 Git 状态…</p></div>';
    setFooterHtml("");
    return;
  }
  if (gitState.error && !gitState.status) {
    body.innerHTML = `${gitNotice(gitState.error, "warn")}<button type="button" class="git-btn onyx-btn-secondary" data-git="delegate">改为让 Agent 提交</button>`;
    setFooterHtml("");
    return;
  }
  const st = gitState.status;
  if (!st) {
    setFooterHtml("");
    return;
  }

  const branchSvg = `<svg class="onyx-row-ico" width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><line x1="6" y1="3" x2="6" y2="15"></line><circle cx="18" cy="6" r="3"></circle><circle cx="6" cy="18" r="3"></circle><path d="M18 9a9 9 0 0 1-9 9"></path></svg>`;
  const chevronDownSvg = `<svg class="onyx-btn-chevron" width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><polyline points="6 9 12 15 18 9"></polyline></svg>`;
  const syncSvg = `<svg class="onyx-btn-ico" width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M21 12a9 9 0 0 0-9-9 9.75 9.75 0 0 0-6.74 2.74L3 8"></path><path d="M3 3v5h5"></path><path d="M3 12a9 9 0 0 0 9 9 9.75 9.75 0 0 0 6.74-2.74L21 16"></path><path d="M16 16h5v5"></path></svg>`;
  const sparkleSvg = `<svg class="onyx-btn-ico" width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="m12 3-1.912 5.813a2 2 0 0 1-1.275 1.275L3 12l5.813 1.912a2 2 0 0 1 1.275 1.275L12 21l1.912-5.813a2 2 0 0 1 1.275-1.275L21 12l-5.813-1.912a2 2 0 0 1-1.275-1.275L12 3Z"></path></svg>`;
  const undoSvg = `<svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M3 7v6h6"></path><path d="M21 17a9 9 0 0 0-9-9 9 9 0 0 0-6 2.3L3 13"></path></svg>`;

  const repoDisplay = st.githubTarget && st.githubTarget.owner && st.githubTarget.repo
    ? `${st.githubTarget.owner}/${st.githubTarget.repo}`
    : (st.repoName || "");
  const syncCounts = `<span class="onyx-git-sync-counts tabular-nums">↑${Number(st.ahead) || 0} ↓${Number(st.behind) || 0}</span>`;
  const head = `<div class="git-branch-row onyx-git-branch-bar onyx-card">
    <div class="onyx-git-branch-info">
      ${branchSvg}
      <span class="onyx-git-branch-name monospaced" title="${escapeHtml(repoDisplay)}">${escapeHtml(st.branch || "HEAD")}</span>
      ${syncCounts}
      ${!st.upstream && !st.detached ? '<span class="git-noup onyx-badge-muted">未设上游</span>' : ""}
    </div>
    <div class="onyx-git-branch-actions">
      <button type="button" class="p3-git-branch-btn onyx-btn-secondary onyx-btn-xs" data-git="branches" title="切换或新建分支"><span>切分支</span>${chevronDownSvg}</button>
      <button type="button" class="onyx-btn-secondary onyx-btn-xs" data-git="refresh" ${gitState.loading || gitState.working ? "disabled" : ""}>${syncSvg}<span>拉取</span></button>
    </div>
  </div>`;

  const prs = Array.isArray(st.pullRequests) ? st.pullRequests : [];
  const prBlock = prs.length > 0
    ? `<div class="git-section-title onyx-sec-head"><span>GitHub Pull Requests</span></div>
       <div class="git-pr-list onyx-card">${prs.map((pr) => {
         const state = String(pr.state || "OPEN").toUpperCase();
         const stateTone = state === "MERGED" ? "merged" : state === "DRAFT" ? "draft" : state === "CLOSED" ? "closed" : "open";
         const refMeta = pr.headRefName && pr.baseRefName ? `${pr.headRefName} → ${pr.baseRefName}` : "";
         const safePrUrl = pr.url && typeof isSafeURL === "function" && isSafeURL(pr.url) ? pr.url : "";
         const href = safePrUrl ? ` href="${escapeHtml(safePrUrl)}" target="_blank" rel="noopener noreferrer"` : "";
         const tag = safePrUrl ? "a" : "div";
         return `<${tag} class="git-pr-item"${href}>
           <span class="git-pr-badge ${stateTone}">${escapeHtml(state)}</span>
           <span class="git-pr-main">
             <span class="git-pr-title"><span class="git-pr-num tabular-nums">#${Number(pr.number) || ""}</span> ${escapeHtml(pr.title || "")}</span>
             ${refMeta ? `<span class="git-pr-meta monospaced">${escapeHtml(refMeta)}</span>` : ""}
           </span>
           ${safePrUrl ? '<span class="git-pr-ext" aria-hidden="true">↗</span>' : ""}
         </${tag}>`;
       }).join("")}</div>`
    : "";

  const worktreePrBtn = st.isWorktree
    ? `<button type="button" class="git-btn onyx-btn-secondary onyx-btn-block" data-git="worktree-pr">创建 / 更新 Worktree PR</button>`
    : "";

  if (st.clean) {
    const canPush = st.ahead > 0 && st.upstream;
    body.innerHTML = `${head}${prBlock}${worktreePrBtn}${gitNotice("工作区没有可提交的改动", "ok")}
      ${gitState.actionError ? `<div class="git-error">${escapeHtml(gitState.actionError)}</div>` : ""}`;
    setFooterHtml(
      canPush
        ? `<button type="button" class="git-btn primary onyx-btn-primary" data-git="retry-push" ${gitState.working ? "disabled" : ""}>${gitState.working ? "推送中…" : `推送 ${st.ahead} 个未推送的提交`}</button>`
        : ""
    );
    return;
  }

  const selected = st.files.filter((f) => !gitState.unchecked.has(f.path));
  const allSelected = selected.length === st.files.length && st.files.length > 0;
  if (!gitState.edited) gitState.message = suggestCommitMessage(selected);
  const canCommit = !gitState.working && selected.length > 0 && gitState.message.trim().length > 0;

  const rows = st.files
    .map((f) => {
      const on = !gitState.unchecked.has(f.path);
      const [label, tone] = gitStatusLabel(f.status);
      const parts = String(f.path).split("/");
      const name = parts.pop();
      const dir = parts.join("/");
      return `<div class="p3-row onyx-git-file-row">
        <button type="button" class="git-file" data-path="${escapeHtml(f.path)}">
          <span class="git-check${on ? " on" : ""}" aria-hidden="true"></span>
          <span class="git-file-main"><span class="git-file-name">${escapeHtml(name)}</span>${dir ? `<span class="git-file-dir monospaced">${escapeHtml(dir)}</span>` : ""}</span>
          <span class="git-flag onyx-diff-flag is-${tone}">${label}</span>
        </button>
        <button type="button" class="p3-discard-btn onyx-icon-ghost-btn" data-git="discard" data-discard-path="${escapeHtml(f.path)}" title="放弃改动" aria-label="放弃改动">${undoSvg}</button>
      </div>`;
    })
    .join("");

  body.innerHTML = `${head}${prBlock}${worktreePrBtn}
    <div class="onyx-git-composer onyx-card">
      <div class="onyx-git-composer-head">
        <label class="onyx-git-composer-label" for="git-message">提交信息</label>
        <button type="button" class="onyx-btn-secondary onyx-btn-xs" data-git="delegate" ${gitState.working ? "disabled" : ""}>${sparkleSvg}<span>AI 生成</span></button>
      </div>
      <textarea id="git-message" class="git-message" rows="3" placeholder="输入提交信息…">${escapeHtml(gitState.message)}</textarea>
      <label class="onyx-git-draft-row" for="git-draft-pr">
        <span>标记为草稿 PR (Draft)</span>
        <input type="checkbox" id="git-draft-pr" class="ios-switch-input" ${gitState.draftPr ? "checked" : ""} />
      </label>
    </div>
    ${gitState.actionError ? `<div class="git-error">${escapeHtml(gitState.actionError)}</div>` : ""}
    <div class="git-section-title onyx-sec-head">
      <span class="tabular-nums">待提交改动 (${selected.length}/${st.files.length})</span>
      <button type="button" class="onyx-btn-ghost" data-git="toggle-all">${allSelected ? "取消全选" : "全选"}</button>
    </div>
    <div class="git-files onyx-git-files onyx-card">${rows}</div>`;

  setFooterHtml(`
    <button type="button" class="git-btn onyx-btn-secondary" data-git="commit" ${canCommit ? "" : "disabled"}>仅提交</button>
    <button type="button" class="git-btn primary onyx-btn-primary" data-git="commit-push" ${canCommit ? "" : "disabled"}>${gitState.working ? "处理中…" : "提交并推送"}</button>
  `);
}

async function refreshGitStatus() {
  if (!activeCascadeId) return;
  const id = activeCascadeId;
  gitState.loading = true;
  gitState.error = "";
  renderGitSheet();
  try {
    const st = await postGatewayJson("/gateway/git/status", { cascadeId: id });
    if (id !== activeCascadeId) return;
    gitState.status = st;
    // 刷新后丢弃已不存在的文件的取消勾选状态
    const paths = new Set((st.files || []).map((f) => f.path));
    gitState.unchecked = new Set([...gitState.unchecked].filter((p) => paths.has(p)));
  } catch (err) {
    gitState.error = err.message || "读取 Git 状态失败";
  }
  gitState.loading = false;
  renderGitSheet();
}

function openGitSheet() {
  if (!activeCascadeId) {
    showToast("新会话还没有关联的工作区");
    return;
  }
  const sheet = document.getElementById("sheet-git");
  if (!sheet) return;
  Object.assign(gitState, { status: null, result: null, error: "", actionError: "", unchecked: new Set(), message: "", edited: false, working: false });
  renderGitSheet();
  if (window.AgySheet) {
    window.AgySheet.open(sheet);
  } else {
    sheet.classList.remove("hidden");
  }
  refreshGitStatus();
}

function closeGitSheet() {
  if (window.AgySheet) {
    window.AgySheet.close("sheet-git");
  } else {
    document.getElementById("sheet-git")?.classList.add("hidden");
  }
}

// 保留原有行为：把「Commit and Push」放进输入框，让 Agent 来写提交信息并提交
function delegateCommitToAgent() {
  closeGitSheet();
  const input = document.getElementById("chat-input");
  if (!input) return;
  const text = "Commit and Push";
  input.value = input.value.trim() ? input.value + "\n" + text : text;
  input.dispatchEvent(new Event("input", { bubbles: true }));
  input.focus();
  if (activeCascadeId) DraftManager.set(activeCascadeId, input.value);
}

async function gitCommit(push) {
  const st = gitState.status;
  if (!st || gitState.working) return;
  const selected = st.files.map((f) => f.path).filter((p) => !gitState.unchecked.has(p));
  // 全选时传空数组 = 提交全部（含之后新出现的），部分选择才传明确路径
  const paths = selected.length === st.files.length ? [] : selected;
  gitState.working = true;
  gitState.actionError = "";
  renderGitSheet();
  try {
    gitState.result = await postGatewayJson("/gateway/git/commit", {
      cascadeId: activeCascadeId,
      message: gitState.message,
      paths,
      push,
    });
  } catch (err) {
    gitState.actionError = err.message || "提交失败";
  }
  gitState.working = false;
  renderGitSheet();
}

// 提交已成功但推送失败时单独重试；工作区干净但有未推送提交时也走这里
async function retryGitPush() {
  if (gitState.working) return;
  gitState.working = true;
  gitState.actionError = "";
  renderGitSheet();
  try {
    await postGatewayJson("/gateway/git/push", { cascadeId: activeCascadeId });
    if (gitState.result) {
      gitState.result = { ...gitState.result, pushed: true, pushError: "" };
    } else {
      gitState.result = null;
    }
    gitState.working = false;
    if (!gitState.result) {
      await refreshGitStatus(); // 干净工作区直接推送：刷新状态，ahead 会归零
      return;
    }
  } catch (err) {
    gitState.actionError = err.message || "推送失败";
    gitState.working = false;
  }
  renderGitSheet();
}

function initGitSheet() {
  document.getElementById("btn-commit-push")?.addEventListener("click", openGitSheet);
  document.getElementById("btn-git-close")?.addEventListener("click", closeGitSheet);
  document.getElementById("btn-git-refresh")?.addEventListener("click", refreshGitStatus);
  const sheet = document.getElementById("sheet-git");
  window.AgySheet?.bind(sheet);
  const body = document.getElementById("git-body");
  const footer = document.getElementById("git-sheet-footer");
  const handleGitActionClick = (e) => {
    const fileBtn = e.target.closest(".git-file");
    if (fileBtn) {
      const path = fileBtn.getAttribute("data-path");
      if (gitState.unchecked.has(path)) gitState.unchecked.delete(path);
      else gitState.unchecked.add(path);
      renderGitSheet();
      return;
    }
    const actionBtn = e.target.closest("[data-git]");
    const action = actionBtn?.getAttribute("data-git");
    if (action === "commit") gitCommit(false);
    else if (action === "commit-push") gitCommit(true);
    else if (action === "retry-push") retryGitPush();
    else if (action === "delegate") delegateCommitToAgent();
    else if (action === "done") closeGitSheet();
    else if (action === "branches") openGitBranchPicker();
    else if (action === "refresh") refreshGitStatus();
    else if (action === "discard") discardGitFile(actionBtn?.getAttribute("data-discard-path"));
    else if (action === "worktree-pr") window.Phase4?.openWorktreePrDialog?.(activeCascadeId, refreshGitStatus);
    else if (action === "toggle-all" && gitState.status?.files) {
      const allOn = gitState.status.files.every((f) => !gitState.unchecked.has(f.path));
      if (allOn) {
        gitState.status.files.forEach((f) => gitState.unchecked.add(f.path));
      } else {
        gitState.unchecked.clear();
      }
      renderGitSheet();
    }
  };
  body?.addEventListener("click", handleGitActionClick);
  footer?.addEventListener("click", handleGitActionClick);
  body?.addEventListener("change", (e) => {
    if (e.target.id === "git-draft-pr") {
      gitState.draftPr = Boolean(e.target.checked);
    }
  });
  body?.addEventListener("input", (e) => {
    if (e.target.id !== "git-message") return;
    gitState.message = e.target.value;
    gitState.edited = true;
    // 只刷新按钮可用状态，不重绘（否则输入框会失焦）
    const hasSelected = !!gitState.status && gitState.status.files.some((f) => !gitState.unchecked.has(f.path));
    const ok = !gitState.working && hasSelected && gitState.message.trim().length > 0;
    (sheet || body).querySelectorAll('[data-git="commit"],[data-git="commit-push"]').forEach((b) => {
      b.disabled = !ok;
    });
  });
}

// 与 iOS 对齐：Commit / Changes 两个快捷按钮只在有内容时出现（探测失败一律当作没有）。
let actionProbeSeq = 0;
async function refreshActionAvailability() {
  const commitBtn = document.getElementById("btn-commit-push");
  const changesBtn = document.getElementById("btn-changes");
  const id = activeCascadeId;
  const seq = ++actionProbeSeq;
  const isDraft = !id || id.startsWith("local_draft_") || id.startsWith("draft_");
  if (isDraft) {
    commitBtn?.classList.add("hidden");
    changesBtn?.classList.add("hidden");
    return;
  }
  const [git, changes] = await Promise.all([
    postGatewayJson("/gateway/git/status", { cascadeId: id }).catch(() => null),
    postGatewayJson("/gateway/cascade/changes", { cascadeId: id }).catch(() => null),
  ]);
  if (seq !== actionProbeSeq || id !== activeCascadeId) return;
  const hasGitFiles = !!(git && (git.files || []).length > 0);
  const hasGitPRs = !!(git && (git.pullRequests || []).length > 0);
  commitBtn?.classList.toggle("hidden", !(hasGitFiles || hasGitPRs));
  if (commitBtn) {
    const labelSpan = commitBtn.querySelector("span");
    if (labelSpan) {
      const firstPR = hasGitPRs ? git.pullRequests[0] : null;
      const prSuffix = firstPR && firstPR.number ? ` · #${firstPR.number}` : "";
      labelSpan.textContent = hasGitFiles ? `Commit${prSuffix}` : (firstPR && firstPR.number ? `PR #${firstPR.number}` : "Commit");
    }
  }
  changesBtn?.classList.toggle("hidden", !(changes && changes.hasChanges));
  window.AgyShell?.updateGitContext?.(git, changes);
}

async function openGitBranchPicker() {
  if (!activeCascadeId || gitState.working) return;
  const targetCascadeId = activeCascadeId;
  let didCheckout = false;
  try {
    const data = await postGatewayJson("/gateway/git/branches", { cascadeId: targetCascadeId });
    const branches = Array.isArray(data.branches) ? data.branches : [];
    const cur = data.current || gitState.status?.branch || "";
    const tr = (s) => (typeof t === "function" ? t(s) : s);
    const branchOptions = branches.map((b) => ({
      id: `branch:${b}`,
      label: b === cur ? `${b} (${tr("当前")})` : b,
    }));
    const choice = await window.AgyModal.choice({
      title: tr("切换或新建分支"),
      badge: cur || "HEAD",
      icon: "branch",
      showInput: true,
      label: tr("输入新分支名并创建（或从下方列表点击已有分支）"),
      placeholder: tr("例如: feat/my-change"),
      options: branchOptions,
      actions: [
        { id: "", label: tr("取消"), variant: "ghost" },
        { id: "create", label: tr("新建并切换"), variant: "primary" },
      ],
    });
    if (!choice) return;
    let create = false;
    let target = "";
    if (choice.action === "create") {
      const raw = (choice.value || "").trim().replace(/^\+/, "").trim();
      if (!raw) return;
      create = true;
      target = raw;
    } else if (choice.action.startsWith("branch:")) {
      target = choice.action.slice("branch:".length);
      if (target === cur) return;
    }
    if (!target) return;
    gitState.working = true;
    gitState.actionError = "";
    renderGitSheet();
    didCheckout = true;
    await postGatewayJson("/gateway/git/checkout", { cascadeId: targetCascadeId, branch: target, create });
    showToast?.(`已切换至分支 ${target}`);
  } catch (err) {
    gitState.actionError = err.message || "切换分支失败";
    renderGitSheet();
  } finally {
    gitState.working = false;
    if (didCheckout && activeCascadeId === targetCascadeId) {
      await refreshGitStatus();
    } else {
      renderGitSheet();
    }
  }
}

async function discardGitFile(path) {
  if (!activeCascadeId || !path || gitState.working) return;
  const targetCascadeId = activeCascadeId;
  const ok = await window.AgyModal.confirm({
    title: typeof t === "function" ? t("丢弃文件修改？") : "丢弃文件修改？",
    message: typeof t === "function" ? t(`确定丢弃对「${path}」的所有未提交修改？此操作不可撤销。`) : `确定丢弃对「${path}」的所有未提交修改？此操作不可撤销。`,
    confirmLabel: typeof t === "function" ? t("确认丢弃") : "确认丢弃",
    cancelLabel: typeof t === "function" ? t("保留修改") : "保留修改",
    danger: true,
  });
  if (!ok) return;
  gitState.working = true;
  gitState.actionError = "";
  renderGitSheet();
  try {
    await postGatewayJson("/gateway/git/discard", { cascadeId: targetCascadeId, path });
    gitState.unchecked.delete(path);
    showToast?.("已丢弃文件修改");
    if (typeof refreshActionAvailability === "function") refreshActionAvailability();
  } catch (err) {
    gitState.actionError = err.message || "丢弃失败";
  } finally {
    gitState.working = false;
    if (activeCascadeId === targetCascadeId) {
      await refreshGitStatus();
    } else {
      renderGitSheet();
    }
  }
}
