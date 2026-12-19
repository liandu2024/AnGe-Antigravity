(() => {
  "use strict";
  if (window.__MGY_SWARM_AI_TRANSLATE__) return;
  window.__MGY_SWARM_AI_TRANSLATE__ = true;

  const PREFS_URL = "/gateway/ai-assist/prefs";
  const TRANSLATE_URL = "/gateway/ai-assist/translate";
  const MAX_BATCH_ITEMS = 12;
  const MAX_BATCH_RUNES = 5600;
  const MAX_ITEM_RUNES = 2200;
  const MAX_CONCURRENCY = 3;
  const FAIL_BACKOFF_MS = 60 * 1000;
  const PREFS_REFRESH_MS = 15 * 1000;

  const RE_PLACEHOLDER_TOKEN = /\[\[MGY_(\d+)\]\]/g;
  const RE_PLACEHOLDER_SPLIT = /(\[\[MGY_\d+\]\])/g;

  const SKIP_TAGS = {
    SCRIPT: 1, STYLE: 1, NOSCRIPT: 1, TEXTAREA: 1, INPUT: 1, SELECT: 1, OPTION: 1,
    CODE: 1, PRE: 1, KBD: 1, SAMP: 1, VAR: 1, SVG: 1, CANVAS: 1, IFRAME: 1, AUDIO: 1, VIDEO: 1
  };
  const FORMAT_INLINE_TAGS = {
    STRONG: 1, B: 1, EM: 1, I: 1, U: 1, S: 1, DEL: 1, INS: 1, MARK: 1, SMALL: 1, SPAN: 1
  };
  const BLOCK_CHILD_SELECTOR = "p, div, ul, ol, li, pre, blockquote, table, thead, tbody, tr, h1, h2, h3, h4, h5, h6, hr, section, article, form";

  const UI_LABELS = {
    zh: { tr: "翻译", orig: "原文", busy: "翻译中…", tipOrig: "切回原文", tipTr: "翻译当前面板", tipNone: "当前面板无需翻译" },
    "zh-hant": { tr: "翻譯", orig: "原文", busy: "翻譯中…", tipOrig: "切回原文", tipTr: "翻譯目前面板", tipNone: "目前面板無需翻譯" },
    ja: { tr: "翻訳", orig: "原文", busy: "翻訳中…", tipOrig: "原文に戻す", tipTr: "現在のパネルを翻訳", tipNone: "翻訳対象のテキストはありません" },
    ko: { tr: "번역", orig: "원문", busy: "번역 중…", tipOrig: "원문 보기", tipTr: "현재 패널 번역", tipNone: "번역할 내용이 없습니다" },
    tr: { tr: "Çevir", orig: "Orijinal", busy: "Çevriliyor…", tipOrig: "Orijinale dön", tipTr: "Paneli çevir", tipNone: "Çevrilecek metin yok" },
    en: { tr: "Translate", orig: "Original", busy: "Translating…", tipOrig: "Show original", tipTr: "Translate panel", tipNone: "Nothing to translate" }
  };

  const ART_TRANSLATE_ICON_SVG = '<svg width="13.5" height="13.5" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="m5 8 6 6"/><path d="m4 14 6-6 2-3"/><path d="M2 5h12"/><path d="M7 2h1"/><path d="m22 22-5-10-5 10"/><path d="M14 18h6"/></svg>';

  const state = {
    loaded: false,
    available: false,
    enabled: false,
    targetLang: "",
    resolvedLang: "",
    showOriginal: false,
    lastPrefsFetchAt: 0,
    activeRequests: 0,
    scanTimer: null,
    flushTimer: null,
    microScanPending: false,
    mutating: false,
    observer: null,
    // Memory caches keyed by `${kind}|${lang}|${text}`
    cache: new Map(),
    failedUntil: new Map(),
    inFlightKeys: new Set(),
    // Queues keyed by `${kind}` -> Map<origText, Set<entry>>
    textQueues: new Map(),
    blockQueues: new Map(),
    // Applied DOM maps for instant restore when toggled OFF or switching Original/Translated
    textOrigMap: new WeakMap(),
    translatedTextNodes: new Set(),
    blockOrigMap: new WeakMap(),
    translatedBlocks: new Set(),
    // Blocks whose placeholder hydration failed once -> fall back to leaf text nodes
    blockFallbackSet: new WeakSet()
  };

  function normalizeBaseLang(lang) {
    const s = String(lang || "").trim().toLowerCase().replace(/_/g, "-");
    if (!s || s === "auto") return "";
    if (s === "zh-hant" || s === "zh-tw" || s === "zh-hk" || s === "zh-mo") return "zh-hant";
    if (s.startsWith("zh")) return "zh";
    if (s.startsWith("ja")) return "ja";
    if (s.startsWith("tr")) return "tr";
    if (s.startsWith("ko")) return "ko";
    if (s.startsWith("en")) return "en";
    const dash = s.indexOf("-");
    return dash > 0 ? s.slice(0, dash) : s;
  }

  function isEnglishLang(lang) {
    const base = normalizeBaseLang(lang);
    return !base || base === "en";
  }

  function effectiveTargetLang() {
    const explicit = String(state.targetLang || "").trim();
    if (explicit && explicit.toLowerCase() !== "auto") return explicit;
    if (state.resolvedLang) return state.resolvedLang;
    const htmlLang = (document.documentElement && document.documentElement.getAttribute("lang")) || "";
    return htmlLang || "";
  }

  function isActive() {
    return !!(state.available && state.enabled && !state.showOriginal && effectiveTargetLang());
  }

  function getLabels() {
    const base = normalizeBaseLang(effectiveTargetLang() || (document.documentElement && document.documentElement.getAttribute("lang")) || "zh");
    return UI_LABELS[base] || UI_LABELS.en;
  }

  function getCascadeId() {
    try {
      if (window.sidecar && typeof window.sidecar.conversationId === "string" && window.sidecar.conversationId) {
        return window.sidecar.conversationId;
      }
    } catch (_) {}
    try {
      const raw = (typeof window.__ANTIGRAVITY_SIDECAR_SEARCH__ === "string" && window.__ANTIGRAVITY_SIDECAR_SEARCH__) || location.search || "";
      const cid = new URLSearchParams(raw).get("conversationId");
      if (cid) return cid;
    } catch (_) {}
    return "";
  }

  function cacheKey(kind, lang, text) {
    return kind + "|" + String(lang || "").toLowerCase() + "|" + text;
  }

  // ---------- Instant 0ms local tool-activity fast path ----------
  function translateToolActivityFast(raw, targetLang) {
    const t = String(raw || "").trim();
    if (!t) return null;
    const base = normalizeBaseLang(targetLang);
    if (!base || base === "en") return null;

    const exactMap = {
      "Waiting for posts": { zh: "等待新消息", "zh-hant": "等待新訊息", ja: "投稿を待機中", ko: "새 메시지 대기 중", tr: "Yeni mesaj bekleniyor" },
      "Reading the board": { zh: "查看协作板", "zh-hant": "查看協作板", ja: "ボードを確認中", ko: "협업 보드 읽는 중", tr: "Pano okunuyor" },
      "Posting to the board": { zh: "发送协作板消息", "zh-hant": "發送協作板訊息", ja: "ボードに投稿中", ko: "협업 보드에 게시 중", tr: "Panoya yazılıyor" },
      "Replying…": { zh: "正在回复…", "zh-hant": "正在回覆…", ja: "返信中…", ko: "답변 중…", tr: "Yanıtlanıyor…" },
      "Replying...": { zh: "正在回复…", "zh-hant": "正在回覆…", ja: "返信中…", ko: "답변 중…", tr: "Yanıtlanıyor…" },
      "Thinking…": { zh: "思考中…", "zh-hant": "思考中…", ja: "思考中…", ko: "생각 중…", tr: "Düşünüyor…" },
      "Thinking...": { zh: "思考中…", "zh-hant": "思考中…", ja: "思考中…", ko: "생각 중…", tr: "Düşünüyor…" },
      "Working…": { zh: "处理中…", "zh-hant": "處理中…", ja: "作業中…", ko: "작업 중…", tr: "Çalışıyor…" },
      "Working...": { zh: "处理中…", "zh-hant": "處理中…", ja: "作業中…", ko: "작업 중…", tr: "Çalışıyor…" }
    };
    if (Object.prototype.hasOwnProperty.call(exactMap, t) && exactMap[t][base]) {
      return exactMap[t][base];
    }

    const prefixRules = [
      ["Reading ", { zh: "正在读取 ", "zh-hant": "正在讀取 ", ja: "読み込み中: ", ko: "읽는 중: ", tr: "Okunuyor: " }],
      ["Read ", { zh: "读取 ", "zh-hant": "讀取 ", ja: "読み込み: ", ko: "읽기: ", tr: "Okundu: " }],
      ["Editing ", { zh: "正在编辑 ", "zh-hant": "正在編輯 ", ja: "編集中: ", ko: "편집 중: ", tr: "Düzenleniyor: " }],
      ["Edit ", { zh: "编辑 ", "zh-hant": "編輯 ", ja: "編集: ", ko: "편집: ", tr: "Düzenlendi: " }],
      ["Writing ", { zh: "正在写入 ", "zh-hant": "正在寫入 ", ja: "書き込み中: ", ko: "작성 중: ", tr: "Yazılıyor: " }],
      ["Write ", { zh: "写入 ", "zh-hant": "寫入 ", ja: "書き込み: ", ko: "쓰기: ", tr: "Yazıldı: " }],
      ["Searching ", { zh: "正在搜索 ", "zh-hant": "正在搜尋 ", ja: "検索中: ", ko: "검색 중: ", tr: "Aranıyor: " }],
      ["Search ", { zh: "搜索 ", "zh-hant": "搜尋 ", ja: "検索: ", ko: "검색: ", tr: "Arama: " }],
      ["Running ", { zh: "正在运行 ", "zh-hant": "正在執行 ", ja: "実行中: ", ko: "실행 중: ", tr: "Çalıştırılıyor: " }],
      ["Viewing ", { zh: "正在查看 ", "zh-hant": "正在檢視 ", ja: "表示中: ", ko: "보는 중: ", tr: "Görüntüleniyor: " }],
      ["Checking ", { zh: "正在检查 ", "zh-hant": "正在檢查 ", ja: "確認中: ", ko: "확인 중: ", tr: "Kontrol ediliyor: " }],
      ["Creating ", { zh: "正在创建 ", "zh-hant": "正在建立 ", ja: "作成中: ", ko: "생성 중: ", tr: "Oluşturuluyor: " }]
    ];
    for (let i = 0; i < prefixRules.length; i++) {
      const pref = prefixRules[i][0];
      const map = prefixRules[i][1];
      if (t.startsWith(pref) && map[base]) {
        const rest = t.slice(pref.length).trim();
        if (rest && rest.length <= 120 && !/\s{2,}/.test(rest)) {
          // Only fast-path when rest looks like a filename/path/command/short target
          if (/^[^\s]+(?:\.[a-zA-Z0-9_-]{1,12}|\/[^\s]*)$/.test(rest) || /^[`'"][^`'"]+[`'"]$/.test(rest)) {
            return map[base] + rest;
          }
        }
      }
    }
    return null;
  }

  // ---------- Script & non-prose detection (mirrors Go stepDetailNeedsTranslation) ----------
  function stripNonProse(raw) {
    return String(raw || "")
      .replace(/\[\[MGY_\d+\]\]/g, " ")
      .replace(/`[^`]*`/g, " ")
      .replace(/\]\((?:https?:|file:|\/)[^)\s]*\)/g, "]")
      .replace(/\b(?:https?|file):\/\/[^\s<>)"']+/gi, " ")
      .replace(/(?:^|[\s(,])(?:\/[\w.+\-]+){2,}/g, " ")
      .replace(/(?:^|[\s(,])(?:[\w.+\-]+\/){2,}[\w.+\-]*\/?/g, " ")
      .replace(/\b[\w.+\-]+\.(?:tsx?|jsx?|go|swift|py|rs|md|json|ya?ml|css|scss|html|sh|sql|proto|pb|toml|lock|mjs|cjs|vue|svelte|kt|java|c|cpp|h|hpp|plist|gradle|kts)\b/gi, " ")
      .replace(/@#?[a-zA-Z0-9_\-]+/g, " ")
      .replace(/#[1-9]\d{0,8}\b/g, " ")
      .replace(/\b(?:[a-z]+[A-Z]\w*|\w+_\w+)\b/g, " ")
      .trim();
  }

  function looksLikePurePathOrTokenList(t) {
    const tokens = t.split(/[\s,;()[\]{}]+/).filter(Boolean);
    if (!tokens.length) return true;
    let proseWords = 0;
    for (let i = 0; i < tokens.length; i++) {
      const tok = tokens[i].replace(/^['"`]+|['"`.,:!?]+$/g, "");
      if (!tok) continue;
      if (tok.includes("/") || tok.includes("\\") || tok.startsWith("@") || tok.startsWith("#") || tok.startsWith("--")) continue;
      if (/^[A-Za-z0-9_.-]+\.[a-zA-Z0-9]{1,8}$/.test(tok)) continue;
      if (/^[A-Z0-9]+-\d+$/.test(tok)) continue; // e.g. P1-02
      if (/^\d+(?:[.:/-]\d+)*$/.test(tok)) continue;
      if (/[a-z][A-Z]/.test(tok) || tok.includes("_")) continue;
      if (/^[A-Za-z]{2,}$/.test(tok)) proseWords++;
    }
    return proseWords === 0;
  }

  function countScripts(s) {
    let han = 0, kana = 0, hangul = 0, latin = 0, cyrillic = 0, arabic = 0;
    for (let i = 0; i < s.length; i++) {
      const cp = s.charCodeAt(i);
      if ((cp >= 0x4e00 && cp <= 0x9fff) || (cp >= 0x3400 && cp <= 0x4dbf)) han++;
      else if ((cp >= 0x3040 && cp <= 0x30ff) || (cp >= 0x31f0 && cp <= 0x31ff)) kana++;
      else if (cp >= 0xac00 && cp <= 0xd7af) hangul++;
      else if ((cp >= 0x41 && cp <= 0x5a) || (cp >= 0x61 && cp <= 0x7a)) latin++;
      else if (cp >= 0x0400 && cp <= 0x04ff) cyrillic++;
      else if (cp >= 0x0600 && cp <= 0x06ff) arabic++;
    }
    return { han, kana, hangul, latin, cyrillic, arabic };
  }

  function hasEnglishGlueWord(s) {
    return /\b(the|and|for|with|from|into|that|this|are|is|was|were|will|should|must|only|edit|fix|fixing|add|update|check|run|verify|files?|tests?|tasks?|work|done|waiting|blocked|error|failed|ready|summary|goal|thread|ownership|boundaries)\b/i.test(s);
  }

  function needsTranslation(raw, targetLang) {
    const t = String(raw || "").trim();
    if (!t || t.length < 3 || t.length > MAX_ITEM_RUNES) return false;
    if ((t.startsWith("{") && t.endsWith("}")) || (t.startsWith("[") && t.endsWith("]"))) return false;
    if (/^(?:\d+[smhd]|\d+:\d+|#\d+|@[\w-]+|\d+\/\d+|v?\d+\.\d+[\w.-]*)$/i.test(t)) return false;

    const base = normalizeBaseLang(targetLang);
    if (!base) return false;

    const prose = stripNonProse(t);
    if (!prose) return false;
    const c = countScripts(prose);

    if (base === "en") {
      const nonLatin = c.han + c.kana + c.hangul + c.cyrillic + c.arabic;
      if (nonLatin === 0) return false;
      if (c.latin > 0 && nonLatin * 4 < (c.latin + nonLatin)) return false;
      return true;
    }

    if (base === "zh" || base === "zh-hant") {
      if (c.kana >= 2 || c.hangul >= 2 || c.cyrillic >= 3 || c.arabic >= 3) return true;
      if (c.han >= 2 && (c.han * 3 >= (c.han + c.latin) || !hasEnglishGlueWord(prose))) return false;
      if (c.latin < 4) return false;
      if (looksLikePurePathOrTokenList(t)) return false;
      return true;
    }
    if (base === "ja") {
      if (c.hangul >= 2 || c.cyrillic >= 3 || c.arabic >= 3) return true;
      if (c.kana >= 2 && (c.kana + c.han) * 3 >= (c.kana + c.han + c.latin)) return false;
      if (c.latin < 4 && c.han < 2) return false;
      if (c.han === 0 && looksLikePurePathOrTokenList(t)) return false;
      return true;
    }
    if (base === "ko") {
      if (c.kana >= 2 || c.cyrillic >= 3 || c.arabic >= 3) return true;
      if (c.hangul >= 2 && c.hangul * 3 >= (c.hangul + c.latin)) return false;
      return c.latin >= 4 || c.han >= 2;
    }
    return c.latin >= 4 || c.han >= 2 || c.kana >= 2 || c.hangul >= 2;
  }

  // ---------- Protected elements & DOM helpers ----------
  function isProtectedNode(el) {
    let cur = el;
    while (cur && cur.nodeType === 1) {
      const tn = cur.tagName ? String(cur.tagName).toUpperCase() : "";
      if (SKIP_TAGS[tn]) return true;
      if (cur.id === "tab-raw" || cur.id === "raw" || cur.id === "raw-meta" || cur.id === "mgy-swarm-tr-toggle") return true;
      if (cur.getAttribute && cur.getAttribute("data-no-ai-translate") === "1") return true;
      const cls = typeof cur.className === "string" ? cur.className : "";
      if (
        cls && (
          /\b(?:mention|seq-ref|msg-agent|msg-to|msg-seq|msg-time|ov-who|o2-mauth|o2-mts|o2-mtag|o2-wchip|o2-glbl|o2-thc|hv-nm|hv-n)\b/.test(cls)
        )
      ) {
        return true;
      }
      cur = cur.parentElement;
    }
    return false;
  }

  function isElementInActiveTab(el) {
    if (!el || !el.isConnected) return false;
    const tab = el.closest ? el.closest(".tab-body") : null;
    if (tab && !tab.classList.contains("active")) return false;
    return true;
  }

  function isElementVisible(el, clipRect) {
    if (!el || !el.isConnected || !isElementInActiveTab(el)) return false;
    try {
      const r = el.getBoundingClientRect();
      if (r.width <= 0 || r.height <= 0) return false;
      const vh = window.innerHeight || 900;
      if (r.bottom < -160 || r.top > vh + 240) return false;
      if (clipRect && r.top >= clipRect.bottom + 8) return false;
      return true;
    } catch (_) {
      return false;
    }
  }

  function collectLeafTextNodes(root) {
    const out = [];
    if (!root || root.nodeType !== 1) return out;
    const tw = document.createTreeWalker(root, NodeFilter.SHOW_TEXT, null);
    let n;
    while ((n = tw.nextNode())) {
      if (!n.nodeValue || !n.nodeValue.trim()) continue;
      if (!n.parentElement || isProtectedNode(n.parentElement)) continue;
      out.push(n);
    }
    return out;
  }

  // ---------- Apply & Restore ----------
  function applyTextNodeTranslation(node, origTrimmed, tr, kind) {
    if (!node || !node.isConnected || !isActive()) return false;
    const raw = node.nodeValue || "";
    const prevRec = state.textOrigMap.get(node);
    const baseRaw = prevRec ? prevRec.origRaw : raw;
    const leading = (baseRaw.match(/^\s*/) || [""])[0];
    const trailing = (baseRaw.match(/\s*$/) || [""])[0];
    const finalVal = leading + tr + trailing;

    state.textOrigMap.set(node, {
      orig: origTrimmed,
      origRaw: baseRaw,
      tr: finalVal,
      kind: kind
    });
    state.translatedTextNodes.add(node);

    if (node.nodeValue !== finalVal) {
      state.mutating = true;
      try {
        node.nodeValue = finalVal;
      } finally {
        state.mutating = false;
      }
    }
    return true;
  }

  function applyBlockTranslation(entry, tr) {
    const blk = entry && entry.blk;
    if (!blk || !blk.isConnected || !isActive()) return false;
    if (!entry.origNodes || !entry.origNodes.length) return false;

    for (let i = 0; i < entry.origNodes.length; i++) {
      if (entry.origNodes[i].parentNode !== blk) return false;
    }

    const expectedCount = entry.inlineNodes.length;
    const seen = new Set();
    let totalMatches = 0;
    let m;
    RE_PLACEHOLDER_TOKEN.lastIndex = 0;
    while ((m = RE_PLACEHOLDER_TOKEN.exec(tr)) !== null) {
      const idx = Number(m[1]);
      if (!Number.isInteger(idx) || idx < 0 || idx >= expectedCount || seen.has(idx)) {
        return false;
      }
      seen.add(idx);
      totalMatches++;
    }
    if (totalMatches !== expectedCount) return false;

    const frag = document.createDocumentFragment();
    if (entry.leading) frag.appendChild(document.createTextNode(entry.leading));
    const parts = tr.split(RE_PLACEHOLDER_SPLIT);
    for (let i = 0; i < parts.length; i++) {
      const part = parts[i];
      if (!part) continue;
      const pm = /^\[\[MGY_(\d+)\]\]$/.exec(part);
      if (pm) {
        const inlineNode = entry.inlineNodes[Number(pm[1])];
        if (inlineNode) frag.appendChild(inlineNode);
      } else {
        frag.appendChild(document.createTextNode(part));
      }
    }
    if (entry.trailing) frag.appendChild(document.createTextNode(entry.trailing));

    state.mutating = true;
    try {
      while (blk.firstChild) blk.removeChild(blk.firstChild);
      blk.appendChild(frag);
    } finally {
      state.mutating = false;
    }

    state.blockOrigMap.set(blk, {
      origNodes: entry.origNodes,
      origSerialized: entry.origSerialized,
      tr: tr,
      kind: entry.kind,
      appliedTextContent: blk.textContent
    });
    state.translatedBlocks.add(blk);
    return true;
  }

  function restoreAllTranslations() {
    state.mutating = true;
    try {
      state.translatedBlocks.forEach((blk) => {
        if (!blk || !blk.isConnected) return;
        const rec = state.blockOrigMap.get(blk);
        if (!rec || !rec.origNodes) return;
        while (blk.firstChild) blk.removeChild(blk.firstChild);
        const frag = document.createDocumentFragment();
        for (let i = 0; i < rec.origNodes.length; i++) {
          frag.appendChild(rec.origNodes[i]);
        }
        blk.appendChild(frag);
      });
      state.translatedBlocks.clear();

      state.translatedTextNodes.forEach((node) => {
        if (!node || !node.isConnected) return;
        const rec = state.textOrigMap.get(node);
        if (rec && typeof rec.origRaw === "string" && node.nodeValue !== rec.origRaw) {
          node.nodeValue = rec.origRaw;
        }
      });
      state.translatedTextNodes.clear();
    } finally {
      state.mutating = false;
    }
    state.textQueues.clear();
    state.blockQueues.clear();
  }

  // ---------- Queueing ----------
  function queueTextNode(node, kind, priority) {
    if (!node || !node.isConnected || !isActive()) return;
    const parent = node.parentElement;
    if (!parent || isProtectedNode(parent)) return;

    const raw = node.nodeValue || "";
    const trimmed = raw.trim();
    if (!trimmed) return;

    const prevRec = state.textOrigMap.get(node);
    if (prevRec && raw === prevRec.tr) return;

    const lang = effectiveTargetLang();
    if (kind === "swarm") {
      const fast = translateToolActivityFast(trimmed, lang);
      if (fast && fast !== trimmed) {
        applyTextNodeTranslation(node, trimmed, fast, kind);
        return;
      }
    }

    if (!needsTranslation(trimmed, lang)) return;

    const ck = cacheKey(kind, lang, trimmed);
    if (state.cache.has(ck)) {
      applyTextNodeTranslation(node, trimmed, state.cache.get(ck), kind);
      return;
    }
    const failUntil = state.failedUntil.get(ck) || 0;
    if (Date.now() < failUntil) return;

    let bucket = state.textQueues.get(kind);
    if (!bucket) {
      bucket = new Map();
      state.textQueues.set(kind, bucket);
    }
    let set = bucket.get(trimmed);
    if (!set) {
      set = new Set();
      bucket.set(trimmed, set);
    }
    set.add({ node, orig: trimmed, kind, priority: priority || 0 });
    scheduleFlush();
  }

  function queueProseBlock(blk, kind, priority) {
    if (!blk || !blk.isConnected || !isActive() || isProtectedNode(blk)) return;

    const prevRec = state.blockOrigMap.get(blk);
    if (prevRec && blk.textContent === prevRec.appliedTextContent) return;

    if (state.blockFallbackSet.has(blk)) {
      collectLeafTextNodes(blk).forEach((tn) => queueTextNode(tn, kind, priority));
      return;
    }

    if (blk.querySelector && blk.querySelector(BLOCK_CHILD_SELECTOR)) {
      for (let i = 0; i < blk.childNodes.length; i++) {
        const ch = blk.childNodes[i];
        if (ch.nodeType === 3 && ch.nodeValue && ch.nodeValue.trim()) {
          queueTextNode(ch, kind, priority);
        }
      }
      return;
    }

    const origNodes = Array.from(blk.childNodes);
    const inlineNodes = [];
    const translatableInlineWrappers = [];
    let serialized = "";
    let directText = "";

    for (let i = 0; i < origNodes.length; i++) {
      const ch = origNodes[i];
      if (ch.nodeType === 3) {
        const v = ch.nodeValue || "";
        serialized += v;
        directText += v;
      } else if (ch.nodeType === 1) {
        serialized += "[[MGY_" + inlineNodes.length + "]]";
        inlineNodes.push(ch);
        const tn = ch.tagName ? String(ch.tagName).toUpperCase() : "";
        if (FORMAT_INLINE_TAGS[tn] && !isProtectedNode(ch)) {
          translatableInlineWrappers.push(ch);
        }
      }
    }

    if (inlineNodes.length === 0) {
      collectLeafTextNodes(blk).forEach((tn) => queueTextNode(tn, kind, priority));
      return;
    }

    // Also translate prose inside non-protected inline formatting wrappers (e.g. <strong>STRICT BOUNDARIES:</strong>)
    for (let w = 0; w < translatableInlineWrappers.length; w++) {
      collectLeafTextNodes(translatableInlineWrappers[w]).forEach((tn) => queueTextNode(tn, kind, priority));
    }

    const leading = (serialized.match(/^\s*/) || [""])[0];
    const trailing = (serialized.match(/\s*$/) || [""])[0];
    const serializedTrimmed = serialized.trim();
    const lang = effectiveTargetLang();

    if (!directText.trim() || !needsTranslation(serializedTrimmed, lang)) {
      return;
    }

    const entry = {
      blk,
      origNodes,
      inlineNodes,
      origSerialized: serializedTrimmed,
      leading,
      trailing,
      kind,
      priority: priority || 0
    };

    const ck = cacheKey(kind, lang, serializedTrimmed);
    if (state.cache.has(ck)) {
      if (!applyBlockTranslation(entry, state.cache.get(ck))) {
        state.blockFallbackSet.add(blk);
        collectLeafTextNodes(blk).forEach((tn) => queueTextNode(tn, kind, priority));
      }
      return;
    }
    const failUntil = state.failedUntil.get(ck) || 0;
    if (Date.now() < failUntil) return;

    let bucket = state.blockQueues.get(kind);
    if (!bucket) {
      bucket = new Map();
      state.blockQueues.set(kind, bucket);
    }
    let set = bucket.get(serializedTrimmed);
    if (!set) {
      set = new Set();
      bucket.set(serializedTrimmed, set);
    }
    set.add(entry);
    scheduleFlush();
  }

  // ---------- DOM Scanning ----------
  const SHORT_SWARM_SELECTORS = [
    "#swarm-title",
    "#ov-plain .o2-goal > b",
    "#ov-plain .o2-goal > p",
    "#ov-plain .o2-sttxt",
    "#ov-plain .o2-runsum",
    "#ov-plain .o2-runt",
    "#ov-plain .o2-runnote",
    "#ov-plain .o2-donem > b",
    "#ov-plain .o2-donem > span",
    "#ov-plain .o2-tht > b",
    "#ov-plain .o2-thg",
    "#ov-plain .o2-thn",
    "#ov-plain .o2-tt",
    "#ov-plain .o2-askb > b",
    "#ov-plain .o2-askl",
    "#ov-plain .o2-rcap",
    "#ov-system .ov-sys-text",
    "#ov-ack",
    "#members .o2-mrole",
    "#members .o2-mstat",
    "#members .o2-mnow",
    "#hive .hv-cht > b",
    "#hive .hv-cht > span",
    "#hive .hv-rh > i",
    "#hive .hv-rl"
  ].join(", ");

  function scanSwarmDOM() {
    ensureHeaderToggle();
    if (!isActive()) return;

    // 1. Short Swarm dashboard fields (kind = "swarm") — only active tab + header title
    const shortNodes = document.querySelectorAll(SHORT_SWARM_SELECTORS);
    for (let i = 0; i < shortNodes.length; i++) {
      const el = shortNodes[i];
      if (!el || !el.isConnected || isProtectedNode(el) || !isElementInActiveTab(el)) continue;
      const vis = el.id === "swarm-title" || isElementVisible(el);
      if (!vis) continue;
      const prio = el.id === "swarm-title" ? 50 : 25;
      // Elements like .o2-thn or .o2-tt or .ov-sys-text may have a child chrome badge <span> + direct text node
      const leafNodes = collectLeafTextNodes(el);
      for (let j = 0; j < leafNodes.length; j++) {
        queueTextNode(leafNodes[j], "swarm", prio);
      }
    }

    // 2. Board & Replay post bodies (kind = "swarm_board") — only visible, unclipped blocks in active tab
    const bodies = document.querySelectorAll("#feed .msg-body, #replay-caption .msg-body");
    // Traverse newest-first (bottom of feed is newest and visible by default)
    for (let i = bodies.length - 1; i >= 0; i--) {
      const body = bodies[i];
      if (!body || !body.isConnected || isProtectedNode(body) || !isElementVisible(body)) continue;
      const isClamped = !body.classList.contains("open");
      const clipRect = isClamped ? body.getBoundingClientRect() : null;
      const blocks = body.querySelectorAll("p, li, h1, h2, h3, h4, h5, h6, blockquote");
      if (blocks.length > 0) {
        for (let b = 0; b < blocks.length; b++) {
          const blk = blocks[b];
          if (!isElementVisible(blk, clipRect)) continue;
          queueProseBlock(blk, "swarm_board", 20);
        }
      } else {
        queueProseBlock(body, "swarm_board", 20);
      }
    }
    updateHeaderToggleState();
  }

  function scheduleScan(immediate) {
    if (!isActive()) {
      ensureHeaderToggle();
      return;
    }
    if (immediate) {
      if (state.scanTimer) {
        clearTimeout(state.scanTimer);
        state.scanTimer = null;
      }
      scanSwarmDOM();
      return;
    }
    if (state.scanTimer) return;
    state.scanTimer = setTimeout(() => {
      state.scanTimer = null;
      scanSwarmDOM();
    }, 60);
  }

  // ---------- Batch Flush & Network ----------
  function scheduleFlush() {
    if (state.flushTimer) return;
    state.flushTimer = setTimeout(() => {
      state.flushTimer = null;
      flushQueues();
    }, 120);
  }

  function hasQueuedWork() {
    for (const m of state.textQueues.values()) {
      if (m.size > 0) return true;
    }
    for (const m of state.blockQueues.values()) {
      if (m.size > 0) return true;
    }
    return false;
  }

  function buildNextBatch() {
    const lang = effectiveTargetLang();
    const candidates = [];

    for (const [kind, map] of state.textQueues.entries()) {
      for (const [text, entries] of map.entries()) {
        const live = Array.from(entries).filter((e) => e.node && e.node.isConnected && isElementInActiveTab(e.node.parentElement));
        if (!live.length) {
          map.delete(text);
          continue;
        }
        const ck = cacheKey(kind, lang, text);
        if (state.cache.has(ck)) {
          const tr = state.cache.get(ck);
          live.forEach((e) => applyTextNodeTranslation(e.node, e.orig, tr, kind));
          map.delete(text);
          continue;
        }
        if (state.inFlightKeys.has(ck)) continue;
        let maxPrio = 0;
        live.forEach((e) => { if (e.priority > maxPrio) maxPrio = e.priority; });
        candidates.push({ type: "text", kind, text, ck, entries: live, priority: maxPrio });
      }
    }

    for (const [kind, map] of state.blockQueues.entries()) {
      for (const [text, entries] of map.entries()) {
        const live = Array.from(entries).filter((e) => e.blk && e.blk.isConnected && isElementInActiveTab(e.blk));
        if (!live.length) {
          map.delete(text);
          continue;
        }
        const ck = cacheKey(kind, lang, text);
        if (state.cache.has(ck)) {
          const tr = state.cache.get(ck);
          live.forEach((e) => {
            if (!applyBlockTranslation(e, tr)) {
              state.blockFallbackSet.add(e.blk);
              collectLeafTextNodes(e.blk).forEach((tn) => queueTextNode(tn, kind, e.priority));
            }
          });
          map.delete(text);
          continue;
        }
        if (state.inFlightKeys.has(ck)) continue;
        let maxPrio = 0;
        live.forEach((e) => { if (e.priority > maxPrio) maxPrio = e.priority; });
        candidates.push({ type: "block", kind, text, ck, entries: live, priority: maxPrio });
      }
    }

    if (!candidates.length) return null;
    candidates.sort((a, b) => b.priority - a.priority);

    // Group by the highest-priority item's kind so short swarm labels & board paragraphs batch cleanly
    const chosenKind = candidates[0].kind;
    const batch = [];
    let runes = 0;
    for (let i = 0; i < candidates.length && batch.length < MAX_BATCH_ITEMS; i++) {
      const c = candidates[i];
      if (c.kind !== chosenKind) continue;
      if (batch.length > 0 && runes + c.text.length > MAX_BATCH_RUNES) continue;
      batch.push(c);
      runes += c.text.length;
    }
    return batch.length ? { kind: chosenKind, lang, items: batch } : null;
  }

  async function flushQueues() {
    if (!isActive()) return;
    while (state.activeRequests < MAX_CONCURRENCY) {
      const batch = buildNextBatch();
      if (!batch) break;
      runBatch(batch);
    }
  }

  async function runBatch(batch) {
    state.activeRequests++;
    updateHeaderToggleState();

    const payloadItems = [];
    const byId = new Map();
    for (let i = 0; i < batch.items.length; i++) {
      const item = batch.items[i];
      const id = "sw_" + i;
      state.inFlightKeys.add(item.ck);
      if (item.type === "text") {
        const m = state.textQueues.get(item.kind);
        if (m) m.delete(item.text);
      } else {
        const m = state.blockQueues.get(item.kind);
        if (m) m.delete(item.text);
      }
      payloadItems.push({ id, kind: item.kind, text: item.text });
      byId.set(id, item);
    }

    try {
      const res = await fetch(TRANSLATE_URL, {
        method: "POST",
        credentials: "same-origin",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          client: "desktop",
          sourceModule: "desktop.swarm_board",
          cascadeId: getCascadeId(),
          targetLang: batch.lang,
          items: payloadItems
        })
      });
      if (!res.ok) throw new Error("HTTP " + res.status);
      const data = await res.json();
      const translations = (data && data.translations && typeof data.translations === "object") ? data.translations : {};
      const now = Date.now();

      for (const [id, item] of byId.entries()) {
        let tr = typeof translations[id] === "string" ? translations[id].trim() : "";
        if (tr && !/&(?:gt|lt|amp|quot);/.test(item.text)) {
          tr = tr.replace(/&gt;/g, ">").replace(/&lt;/g, "<").replace(/&amp;/g, "&").replace(/&quot;/g, '"');
        }
        if (!tr || tr === item.text) {
          state.failedUntil.set(item.ck, now + FAIL_BACKOFF_MS);
          continue;
        }
        state.cache.set(item.ck, tr);
        if (!isActive() || effectiveTargetLang() !== batch.lang) continue;

        if (item.type === "text") {
          item.entries.forEach((e) => applyTextNodeTranslation(e.node, e.orig, tr, item.kind));
        } else {
          item.entries.forEach((e) => {
            if (!applyBlockTranslation(e, tr)) {
              state.blockFallbackSet.add(e.blk);
              collectLeafTextNodes(e.blk).forEach((tn) => queueTextNode(tn, item.kind, e.priority));
            }
          });
        }
      }
    } catch (_) {
      const until = Date.now() + FAIL_BACKOFF_MS;
      for (const item of batch.items) {
        state.failedUntil.set(item.ck, until);
      }
    } finally {
      for (const item of batch.items) {
        state.inFlightKeys.delete(item.ck);
      }
      state.activeRequests = Math.max(0, state.activeRequests - 1);
      updateHeaderToggleState();
      if (isActive() && hasQueuedWork()) {
        scheduleFlush();
      }
    }
  }

  // ---------- Header Toggle Button (exact canonical .mgy-art-tr-btn style) ----------
  function ensureToggleStyles() {
    if (document.getElementById("mgy-desktop-art-tr-css")) return;
    const style = document.createElement("style");
    style.id = "mgy-desktop-art-tr-css";
    style.textContent =
      "@keyframes mgyArtTrSpin{from{transform:rotate(0deg);}to{transform:rotate(360deg);}}" +
      ".mgy-art-tr-btn{" +
      "position:relative;z-index:2;display:inline-flex;align-items:center;justify-content:center;gap:5px;" +
      "height:calc(26px * var(--app-font-scale,1));padding:0 9px;margin-right:4px;" +
      "border-radius:var(--agy-radius-field,18px);border:1px solid transparent;background:transparent;" +
      "color:var(--muted-foreground,var(--muted,#71717a));font-family:inherit;" +
      "font-size:var(--text-xs,calc(0.75rem * var(--app-font-scale,1)));font-weight:500;line-height:1;" +
      "white-space:nowrap;flex:0 0 auto;cursor:pointer;user-select:none;touch-action:manipulation;" +
      "transition:background-color 150ms cubic-bezier(0.16,1,0.3,1),color 150ms cubic-bezier(0.16,1,0.3,1),border-color 150ms cubic-bezier(0.16,1,0.3,1),transform 180ms cubic-bezier(0.34,1.32,0.64,1);" +
      "}" +
      ".mgy-art-tr-btn>*{pointer-events:none;}" +
      ".mgy-art-tr-ico{display:inline-flex;align-items:center;justify-content:center;flex:0 0 auto;}" +
      ".mgy-art-tr-btn:hover:not(:disabled):not(.is-disabled){background:var(--secondary,rgba(148,163,184,0.14));color:var(--foreground,inherit);}" +
      ".mgy-art-tr-btn:active:not(:disabled):not(.is-disabled){transform:scale(0.96);}" +
      ".mgy-art-tr-btn:disabled,.mgy-art-tr-btn.is-disabled{opacity:0.42;color:var(--muted-foreground,var(--muted,#a1a1aa));background:transparent;border-color:transparent;cursor:not-allowed;transform:none;}" +
      ".mgy-art-tr-btn.is-active{color:var(--foreground,inherit);border-color:transparent;background:transparent;}" +
      ".mgy-art-tr-btn.is-loading{color:var(--foreground,inherit);border-color:transparent;background:transparent;}" +
      ".mgy-art-tr-spin{width:12px;height:12px;border-radius:999px;border:1.6px solid currentColor;border-top-color:transparent;display:inline-block;flex:0 0 auto;animation:mgyArtTrSpin 680ms linear infinite;}" +
      "@media (prefers-reduced-motion:reduce){.mgy-art-tr-spin{animation:none !important;}.mgy-art-tr-btn{transition:none !important;}}";
    (document.head || document.documentElement).appendChild(style);
  }

  function ensureToggleChildren(btn) {
    if (!btn) return null;
    if (btn._mgyArtParts && btn._mgyArtParts.ico && btn._mgyArtParts.spin && btn._mgyArtParts.lbl && btn.contains(btn._mgyArtParts.lbl)) {
      return btn._mgyArtParts;
    }
    const ico = document.createElement("span");
    ico.className = "mgy-art-tr-ico";
    ico.setAttribute("aria-hidden", "true");
    ico.innerHTML = ART_TRANSLATE_ICON_SVG;
    const spin = document.createElement("span");
    spin.className = "mgy-art-tr-spin";
    spin.setAttribute("aria-hidden", "true");
    spin.style.display = "none";
    const lbl = document.createElement("span");
    lbl.className = "mgy-art-tr-lbl";
    while (btn.firstChild) btn.removeChild(btn.firstChild);
    btn.appendChild(ico);
    btn.appendChild(spin);
    btn.appendChild(lbl);
    btn._mgyArtParts = { ico, spin, lbl };
    return btn._mgyArtParts;
  }

  function ensureHeaderToggle() {
    const canShow = !!(state.available && state.enabled && effectiveTargetLang());
    let btn = document.getElementById("mgy-swarm-tr-toggle");
    if (!canShow) {
      if (btn) btn.remove();
      return;
    }
    const headerRow = document.querySelector(".header-row");
    const liveEl = document.getElementById("live");
    if (!headerRow || !liveEl) return;

    ensureToggleStyles();
    if (!btn) {
      btn = document.createElement("button");
      btn.id = "mgy-swarm-tr-toggle";
      btn.className = "mgy-art-tr-btn";
      btn.type = "button";
      btn.setAttribute("data-no-i18n", "1");
      btn.setAttribute("data-no-ai-translate", "1");
      btn.addEventListener("click", () => {
        if (btn.disabled) return;
        state.showOriginal = !state.showOriginal;
        if (state.showOriginal) {
          restoreAllTranslations();
        } else {
          scheduleScan(true);
        }
        updateHeaderToggleState();
      });
      headerRow.insertBefore(btn, liveEl);
    }
    updateHeaderToggleState();
  }

  function updateHeaderToggleState() {
    const btn = document.getElementById("mgy-swarm-tr-toggle");
    if (!btn) return;
    const L = getLabels();
    const isLoading = !state.showOriginal && state.activeRequests > 0;
    const hasAnyTranslated = state.translatedTextNodes.size > 0 || state.translatedBlocks.size > 0;
    const isTranslated = !state.showOriginal && hasAnyTranslated;
    const isDisabled = !isLoading && !isTranslated && !state.showOriginal && state.cache.size === 0 && !hasQueuedWork();

    btn.disabled = isDisabled;
    btn.classList.toggle("is-disabled", isDisabled);
    btn.classList.toggle("is-loading", isLoading);
    btn.classList.toggle("is-active", isTranslated);
    btn.setAttribute("data-state", isTranslated ? "translated" : "original");
    btn.setAttribute("aria-pressed", isTranslated ? "true" : "false");
    const tipText = isDisabled ? L.tipNone : (isTranslated ? L.tipOrig : L.tipTr);
    btn.title = tipText;
    btn.setAttribute("aria-label", tipText);

    const parts = ensureToggleChildren(btn);
    if (!parts) return;
    const labelText = isLoading ? L.busy : (isTranslated ? L.orig : L.tr);
    const icoDisp = isLoading ? "none" : "inline-flex";
    const spinDisp = isLoading ? "inline-block" : "none";
    state.mutating = true;
    try {
      if (parts.ico.style.display !== icoDisp) parts.ico.style.display = icoDisp;
      if (parts.spin.style.display !== spinDisp) parts.spin.style.display = spinDisp;
      if (parts.lbl.textContent !== labelText) parts.lbl.textContent = labelText;
    } finally {
      state.mutating = false;
    }
  }

  // ---------- Prefs loading & live sync ----------
  function applyPrefsData(data) {
    if (!data || typeof data !== "object") return;
    const prevActive = isActive();
    const prevLang = effectiveTargetLang();

    if (typeof data.available === "boolean") state.available = data.available;
    if (typeof data.resolvedLang === "string") state.resolvedLang = data.resolvedLang;
    const prefs = (data.prefs && typeof data.prefs === "object") ? data.prefs : data;
    if (typeof prefs.swarmTranslateEnabled === "boolean") {
      state.enabled = prefs.swarmTranslateEnabled;
    }
    if (typeof prefs.titleTranslateLang === "string") {
      state.targetLang = prefs.titleTranslateLang;
    }
    state.loaded = true;

    const nextActive = isActive();
    const nextLang = effectiveTargetLang();
    if (!nextActive || (prevActive && prevLang !== nextLang)) {
      restoreAllTranslations();
      if (prevLang !== nextLang) state.failedUntil.clear();
    }
    ensureHeaderToggle();
    syncObserver();
    if (nextActive) {
      scheduleScan(true);
    }
  }

  async function loadPrefs(force) {
    const now = Date.now();
    if (!force && now - state.lastPrefsFetchAt < PREFS_REFRESH_MS) return;
    state.lastPrefsFetchAt = now;
    try {
      const res = await fetch(PREFS_URL, { credentials: "same-origin" });
      if (!res.ok) return;
      const data = await res.json();
      applyPrefsData(data);
    } catch (_) {}
  }

  // ---------- Observer ----------
  function syncObserver() {
    const want = isActive();
    if (!want) {
      if (state.observer) {
        state.observer.disconnect();
        state.observer = null;
      }
      return;
    }
    if (state.observer || typeof MutationObserver === "undefined" || !document.body) return;
    state.observer = new MutationObserver((muts) => {
      if (state.mutating || !isActive()) return;
      let relevant = false;
      for (let i = 0; i < muts.length; i++) {
        const m = muts[i];
        const t = m.target;
        if (!t) continue;
        const el = t.nodeType === 1 ? t : t.parentElement;
        if (el && (el.id === "mgy-swarm-tr-toggle" || el.closest("#tab-raw"))) continue;
        relevant = true;
        break;
      }
      if (relevant && !state.microScanPending) {
        state.microScanPending = true;
        // Coalesce bursty MutationObserver deliveries into a single microtask scan
        Promise.resolve().then(() => {
          state.microScanPending = false;
          if (!state.mutating && isActive()) scanSwarmDOM();
        });
      }
    });
    state.observer.observe(document.body, {
      childList: true,
      subtree: true,
      characterData: true
    });
  }

  function bindEvents() {
    // Same-origin parent workbench prefs event (instant toggle without reload)
    try {
      if (window.parent && window.parent !== window) {
        window.parent.addEventListener("mgy-ai-prefs-updated", (ev) => {
          if (ev && ev.detail && typeof ev.detail === "object") {
            applyPrefsData(ev.detail);
          }
          loadPrefs(true);
        });
      }
    } catch (_) {}

    // Cross-tab BroadcastChannel sync
    try {
      if (typeof BroadcastChannel === "function") {
        const bc = new BroadcastChannel("mgy-ai-prefs");
        bc.onmessage = (ev) => {
          if (ev && ev.data && ev.data.prefs) {
            applyPrefsData(ev.data.prefs);
          }
          loadPrefs(true);
        };
      }
    } catch (_) {}

    document.addEventListener("visibilitychange", () => {
      if (!document.hidden) {
        loadPrefs(false);
        if (isActive()) scheduleScan(false);
      }
    });

    // Re-scan when switching tabs or scrolling feed into view
    document.addEventListener("click", (ev) => {
      const t = ev && ev.target && ev.target.closest ? ev.target.closest(".tab, [data-o2t], [data-o2], .hv-cell, .msg-more") : null;
      if (t && isActive()) {
        setTimeout(() => scheduleScan(false), 80);
      }
    }, true);

    // Defer heavy feed scans until scrolling rests (`scrollend`), with trailing debounce fallback for Safari < 26.2
    let scrollTimer = null;
    if (typeof window !== "undefined" && "onscrollend" in window) {
      window.addEventListener("scrollend", () => {
        if (!isActive()) return;
        scheduleScan(false);
      }, { capture: true, passive: true });
    } else {
      window.addEventListener("scroll", () => {
        if (!isActive()) return;
        if (scrollTimer) clearTimeout(scrollTimer);
        scrollTimer = setTimeout(() => {
          scrollTimer = null;
          if (isActive()) scheduleScan(false);
        }, 160);
      }, { capture: true, passive: true });
    }
  }

  function boot() {
    bindEvents();
    loadPrefs(true);
  }

  if (document.readyState === "loading") {
    document.addEventListener("DOMContentLoaded", boot, { once: true });
  } else {
    boot();
  }
})();
