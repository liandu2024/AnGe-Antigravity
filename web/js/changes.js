// 「本会话改动」：Agent 在当前会话里累计改动了哪些文件，点开可看正向 diff。
// 数据来自网关 POST /gateway/cascade/changes（基于 GetRevertPreview 反转得到）。

const changesState = { data: null, viewing: null, loading: false, error: "", tab: "diff" };
const DIFF_MAX_LINES = 4000;

function changesActionBadge(action) {
  const a = String(action || "").toUpperCase();
  if (a === "CREATE" || a === "ADD" || a === "ADDED") return '<span class="diff-badge create onyx-diff-flag is-add">A</span>';
  if (a === "DELETE" || a === "DELETED") return '<span class="diff-badge delete onyx-diff-flag is-del">D</span>';
  if (a === "RENAME" || a === "RENAMED") return '<span class="diff-badge rename onyx-diff-flag is-ren">R</span>';
  return '<span class="diff-badge modify onyx-diff-flag is-mod">M</span>';
}

function changesFileTypeIconSvg(fileName) {
  const lower = String(fileName || "").toLowerCase();
  const ext = lower.includes(".") ? lower.split(".").pop() : "";
  if (ext === "md" || ext === "markdown" || ext === "txt" || ext === "rst" || ext === "adoc") {
    return `<svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M14 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8z"></path><polyline points="14 2 14 8 20 8"></polyline><line x1="8" y1="13" x2="16" y2="13"></line><line x1="8" y1="17" x2="13" y2="17"></line></svg>`;
  }
  if (ext === "json" || ext === "yaml" || ext === "yml" || ext === "toml" || ext === "xml" || ext === "env") {
    return `<svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M8 3H7a2 2 0 0 0-2 2v5a2 2 0 0 1-2 2 2 2 0 0 1 2 2v5c0 1.1.9 2 2 2h1"></path><path d="M16 21h1a2 2 0 0 0 2-2v-5c0-1.1.9-2 2-2a2 2 0 0 1-2-2V5a2 2 0 0 0-2-2h-1"></path></svg>`;
  }
  return `<svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><polyline points="16 18 22 12 16 6"></polyline><polyline points="8 6 2 12 8 18"></polyline></svg>`;
}

function extractChangesFileDisplay(f) {
  const rawPath = String(f.relativePath || f.path || f.fileUri || "").replace(/^file:\/\//i, "");
  let rel = rawPath;
  const wsUri = (typeof currentTrajectories === "object" && typeof activeCascadeId === "string" && activeCascadeId && currentTrajectories[activeCascadeId]?.workspaceUris?.[0]) || "";
  const wsPath = String(wsUri).replace(/^file:\/\//i, "").replace(/\/+$/, "");
  if (wsPath && rel.startsWith(wsPath + "/")) {
    rel = rel.slice(wsPath.length + 1);
  }
  const parts = rel.split("/").filter(Boolean);
  const name = f.fileName || (parts.length ? parts[parts.length - 1] : rel);
  let dir = parts.length > 1 ? parts.slice(0, -1).join("/") : "";
  if (dir.length > 44) {
    const segs = dir.split("/");
    if (segs.length > 3) {
      dir = `${segs[0]}/…/${segs.slice(-2).join("/")}`;
    }
  }
  return { name, dir, fullPath: rawPath };
}

function tokenizeDiffText(text) {
  if (!text) return [" "];
  const tokens = [];
  const re = /[a-zA-Z0-9_]+|\s+|[^\s\w]/g;
  let m;
  while ((m = re.exec(text)) !== null) {
    tokens.push(m[0]);
  }
  return tokens.length ? tokens : [text];
}

function computeTokenDiff(oldText, newText) {
  const tokensA = tokenizeDiffText(oldText || " ");
  const tokensB = tokenizeDiffText(newText || " ");
  const m = tokensA.length;
  const n = tokensB.length;
  if (m > 400 || n > 400 || m * n > 90000) {
    return [
      [{ text: oldText || " ", isChanged: true }],
      [{ text: newText || " ", isChanged: true }],
    ];
  }
  const dp = Array.from({ length: m + 1 }, () => new Uint16Array(n + 1));
  for (let i = 1; i <= m; i++) {
    for (let j = 1; j <= n; j++) {
      if (tokensA[i - 1] === tokensB[j - 1]) {
        dp[i][j] = dp[i - 1][j - 1] + 1;
      } else {
        dp[i][j] = Math.max(dp[i - 1][j], dp[i][j - 1]);
      }
    }
  }
  const commonA = new Set();
  const commonB = new Set();
  let i = m, j = n;
  while (i > 0 && j > 0) {
    if (tokensA[i - 1] === tokensB[j - 1]) {
      commonA.add(i - 1);
      commonB.add(j - 1);
      i--; j--;
    } else if (dp[i - 1][j] >= dp[i][j - 1]) {
      i--;
    } else {
      j--;
    }
  }
  const spansA = tokensA.map((t, idx) => ({ text: t, isChanged: !commonA.has(idx) }));
  const spansB = tokensB.map((t, idx) => ({ text: t, isChanged: !commonB.has(idx) }));
  return [spansA, spansB];
}

function processDiffLines(lines) {
  const result = [];
  let i = 0;
  const n = lines.length;
  while (i < n) {
    const type = String(lines[i].type || "").toUpperCase();
    if (type === "DELETE") {
      let delEnd = i;
      while (delEnd < n && String(lines[delEnd].type || "").toUpperCase() === "DELETE") delEnd++;
      let insEnd = delEnd;
      while (insEnd < n && String(lines[insEnd].type || "").toUpperCase() === "INSERT") insEnd++;
      const delCount = delEnd - i;
      const insCount = insEnd - delEnd;
      if (insCount > 0) {
        const pairCount = Math.min(delCount, insCount);
        const pairDiffs = new Array(pairCount);
        for (let k = 0; k < pairCount; k++) {
          const [delSpans, insSpans] = computeTokenDiff(lines[i + k].text, lines[delEnd + k].text);
          pairDiffs[k] = insSpans;
          result.push({ line: lines[i + k], spans: delSpans });
        }
        for (let k = pairCount; k < delCount; k++) {
          result.push({ line: lines[i + k], spans: [{ text: lines[i + k].text || " ", isChanged: false }] });
        }
        for (let k = 0; k < pairCount; k++) {
          result.push({ line: lines[delEnd + k], spans: pairDiffs[k] });
        }
        for (let k = pairCount; k < insCount; k++) {
          result.push({ line: lines[delEnd + k], spans: [{ text: lines[delEnd + k].text || " ", isChanged: false }] });
        }
        i = insEnd;
        continue;
      }
    }
    result.push({ line: lines[i], spans: [{ text: lines[i].text || " ", isChanged: false }] });
    i++;
  }
  return result;
}

function renderChangesSheet() {
  const body = document.getElementById("changes-body");
  const title = document.getElementById("changes-title");
  const backBtn = document.getElementById("btn-changes-back");
  const closeBtn = document.getElementById("btn-changes-close");
  if (!body) return;

  const segBar = document.getElementById("changes-seg-bar");
  if (segBar) {
    segBar.classList.toggle("hidden", !!changesState.viewing);
    segBar.querySelectorAll("[data-changes-tab]").forEach((b) => {
      b.classList.toggle("active", b.getAttribute("data-changes-tab") === (changesState.tab || "diff"));
    });
  }

  // 单文件 diff
  if (changesState.viewing) {
    const f = changesState.viewing;
    title.textContent = f.fileName || "改动详情";
    backBtn.classList.remove("hidden");
    closeBtn.classList.add("hidden");
    const lines = Array.isArray(f.diffLines) ? f.diffLines : [];
    const shown = lines.slice(0, DIFF_MAX_LINES);
    const processed = processDiffLines(shown);
    let oldLineNo = 0;
    let newLineNo = 0;
    const rows = processed
      .map(({ line: l, spans }) => {
        const t = String(l.type || "").toUpperCase();
        const cls = t === "INSERT" ? "ins" : t === "DELETE" ? "del" : "ctx";
        const sign = t === "INSERT" ? "+" : t === "DELETE" ? "−" : " ";
        let lineNo = "";
        if (t === "INSERT") {
          newLineNo += 1;
          lineNo = String(newLineNo);
        } else if (t === "DELETE") {
          oldLineNo += 1;
          lineNo = String(oldLineNo);
        } else {
          oldLineNo += 1;
          newLineNo += 1;
          lineNo = String(newLineNo);
        }
        const spanHtml = spans.map(s => {
          const escaped = escapeHtml(s.text);
          if (!s.isChanged) return escaped;
          const tokenCls = t === "INSERT" ? "diff-token-ins" : "diff-token-del";
          return `<span class="${tokenCls}">${escaped}</span>`;
        }).join("");
        return `<div class="diff-line ${cls}"><span class="diff-gutter">${lineNo}</span><span class="diff-sign">${sign}</span><span class="diff-text">${spanHtml || "&nbsp;"}</span></div>`;
      })
      .join("");
    const truncated = lines.length > shown.length ? `<div class="diff-truncated">仅显示前 ${DIFF_MAX_LINES} 行，共 ${lines.length} 行</div>` : "";
    body.innerHTML = `
      <div class="diff-file-head onyx-card">${changesActionBadge(f.actionType)}
        <span class="diff-count add tabular-nums">+${f.additions || 0}</span><span class="diff-count del tabular-nums">−${f.deletions || 0}</span>
        <span class="diff-path monospaced" title="${escapeHtml(f.fileUri || "")}">${escapeHtml((f.fileUri || "").replace(/^file:\/\//, ""))}</span></div>
      <div class="diff-view onyx-card">${rows || '<div class="diff-empty">没有可显示的差异</div>'}</div>${truncated}`;
    return;
  }

  title.textContent = "本会话改动";
  backBtn.classList.add("hidden");
  closeBtn.classList.remove("hidden");

  if (changesState.tab === "code" || changesState.tab === "files") {
    window.Phase4?.renderWorkspaceSearchTab?.(body, activeCascadeId, changesState.tab);
    return;
  }

  if (changesState.loading) {
    body.innerHTML = '<div class="sheet-state"><div class="ios-spinner"></div><p>正在汇总代码改动…</p></div>';
    return;
  }
  if (changesState.error) {
    body.innerHTML = `<div class="sheet-state warn"><p>${escapeHtml(changesState.error)}</p></div>`;
    return;
  }
  const data = changesState.data;
  if (!data || !data.hasChanges || !(data.files || []).length) {
    body.innerHTML = '<div class="sheet-state ok"><p>本会话没有产生文件改动</p></div>';
    return;
  }
  const chevronSvg = `<svg class="onyx-chevron" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><polyline points="9 18 15 12 9 6"></polyline></svg>`;
  const rowsHtml = data.files
    .map((f, i) => {
      const info = extractChangesFileDisplay(f);
      const addStr = f.additions > 0 ? `<span class="diff-count add">+${f.additions}</span>` : "";
      const delStr = f.deletions > 0 ? `<span class="diff-count del">−${f.deletions}</span>` : "";
      return `<button type="button" class="changes-file changes-file-row" data-index="${i}">
        <span class="onyx-file-ico" aria-hidden="true">${changesFileTypeIconSvg(info.name)}</span>
        <span class="changes-file-meta">
          <span class="changes-file-name">${escapeHtml(info.name)}</span>
          ${info.dir ? `<span class="changes-file-dir monospaced">${escapeHtml(info.dir)}</span>` : ""}
        </span>
        <span class="changes-file-right">
          ${changesActionBadge(f.actionType)}
          <span class="changes-file-counts tabular-nums">${addStr}${delStr}</span>
          ${chevronSvg}
        </span>
      </button>`;
    })
    .join("");
  body.innerHTML =
    `<div class="changes-summary changes-summary-bar">
      <span class="changes-summary-files tabular-nums">${data.files.length} 个文件</span>
      <span class="changes-summary-stats tabular-nums"><span class="diff-count add">+${data.additions || 0}</span><span class="diff-count del">−${data.deletions || 0}</span></span>
    </div>
    <div class="changes-file-list onyx-card">${rowsHtml}</div>`;
}

async function openChangesSheet() {
  if (!activeCascadeId) {
    showToast("新会话还没有任何改动");
    return;
  }
  const sheet = document.getElementById("sheet-changes");
  if (!sheet) return;
  changesState.viewing = null;
  changesState.error = "";
  changesState.data = null;
  changesState.tab = "diff";
  changesState.loading = true;
  renderChangesSheet();
  if (window.AgySheet) {
    window.AgySheet.open(sheet, { onClose: () => { changesState.viewing = null; } });
  } else {
    sheet.classList.remove("hidden");
  }
  const id = activeCascadeId;
  try {
    const data = await postGatewayJson("/gateway/cascade/changes", { cascadeId: id });
    if (id !== activeCascadeId) return;
    changesState.data = data;
  } catch (err) {
    changesState.error = err.message || "读取改动失败";
  }
  changesState.loading = false;
  renderChangesSheet();
}

function closeChangesSheet() {
  if (window.AgySheet) {
    window.AgySheet.close("sheet-changes", { silent: true });
  } else {
    document.getElementById("sheet-changes")?.classList.add("hidden");
  }
  changesState.viewing = null;
}

function initChangesSheet() {
  document.getElementById("btn-changes")?.addEventListener("click", openChangesSheet);
  document.getElementById("btn-changes-close")?.addEventListener("click", closeChangesSheet);
  document.getElementById("btn-changes-back")?.addEventListener("click", () => {
    changesState.viewing = null;
    renderChangesSheet();
  });
  document.getElementById("changes-seg-bar")?.addEventListener("click", (e) => {
    const btn = e.target.closest("[data-changes-tab]");
    if (!btn) return;
    changesState.tab = btn.getAttribute("data-changes-tab") || "diff";
    changesState.viewing = null;
    renderChangesSheet();
  });
  const sheet = document.getElementById("sheet-changes");
  window.AgySheet?.bind(sheet, { onClose: () => { changesState.viewing = null; } });
  document.getElementById("changes-body")?.addEventListener("click", (e) => {
    const card = e.target.closest(".changes-file");
    if (!card || !changesState.data) return;
    const f = (changesState.data.files || [])[Number(card.getAttribute("data-index"))];
    if (!f) return;
    changesState.viewing = f;
    renderChangesSheet();
    document.getElementById("changes-body").scrollTop = 0;
  });
}
