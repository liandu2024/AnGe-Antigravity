(() => {
  if (window.__MGY_DESKTOP_DRAFTS_SYNC_LOADED__) return;
  window.__MGY_DESKTOP_DRAFTS_SYNC_LOADED__ = true;

  const UI_LANG = String(window.__MGY_DESKTOP_LANG__ || "zh").toLowerCase();
  const IS_ZH = UI_LANG === "zh" || UI_LANG === "zh-hans";
  const IS_ZH_HANT = UI_LANG === "zh-hant";
  const IS_JA = UI_LANG === "ja";
  const IS_TR = UI_LANG === "tr";
  const IS_EN = !IS_ZH && !IS_ZH_HANT && !IS_JA && !IS_TR;

  const STORAGE_KEY = "conversation-input-drafts";
  const DEVICE_ID_KEY = "mgy_draft_device_id";
  const REVS_KEY = "mgy_draft_revs";
  const GLOBAL_REV_KEY = "mgy_draft_global_rev";
  const RECOVERABLE_SENDS_KEY = "mgy_recoverable_failed_sends_v1";
  const MAX_RECOVERABLE_SENDS = 20;
  const DEVICE_LABEL = "Desktop Web";
  const DRAFTS_ENDPOINT = "/gateway/drafts";
  const ATTACHMENTS_ENDPOINT = "/api/v1/attachments";
  const DEBOUNCE_MS = 800;
  const KEEPALIVE_MAX_BYTES = 56000;
  const MAX_RICH_TEXT_BYTES = 480000;
  const MAX_ATTACHMENTS_PER_MSG = 24;
  const CONFLICT_MERGE_DIVIDER = "\n\n---\n\n";
  const MAX_WS_SCAN_BYTES = 65536;

  const T = IS_EN ? {
    inboxBtn: "Cross-Device Drafts",
    inboxTitle: "Cross-Device Drafts",
    inboxEmpty: "No cross-device drafts",
    inboxCount: (n) => `${n}`,
    refresh: "Refresh",
    close: "Close",
    resumeBtn: "Load into Composer",
    copyHereBtn: "Copy Here",
    openConvBtn: "Open Chat",
    deleteBtn: "Delete",
    deleteFailed: "Could not delete draft",
    unlinkSession: "Unlink remote draft",
    resumedPrefix: "Linked Draft",
    scopeSession: "Multi-Draft",
    scopeNew: "New Chat",
    scopeConv: "Conversation",
    scopeFailedCopy: "Failed send copy",
    scopePendingCopy: "Unconfirmed send",
    attachmentsOnly: "(Attachments only)",
    attachmentsCount: (n) => `${n} attachment${n > 1 ? "s" : ""}`,
    syncedHint: "Synced across devices · Auto-attached on send",
    localUploadedHint: "Uploaded to host · Auto-attached on send",
    removeAttTip: "Remove attachment",
    previewAttTip: "Preview full image",
    conflictTitle: (dev) => `Draft updated from ${dev || "another device"}`,
    conflictCleared: (dev) => `Draft cleared on ${dev || "another device"}`,
    useRemoteBtn: "Use Remote",
    keepLocalBtn: "Keep Local & Overwrite",
    mergeBothBtn: "Merge Both",
    justNow: "just now",
    minsAgo: (m) => `${m}m ago`,
    hoursAgo: (h) => `${h}h ago`,
    daysAgo: (d) => `${d}d ago`,
    otherDevice: "another device",
    sentCleared: "Draft sent on another device",
    uploadingAtt: "Syncing attachment...",
    uploadPendingSendWarn: "Attachment upload in progress — please wait or cancel before sending",
    uploadErrPrefix: "Attachment upload failed",
    uploadErrTooLarge: "File exceeds gateway size limit",
    uploadErrStorageFull: "Gateway attachment storage is full",
    uploadErrGeneric: (code) => `Upload failed (${code})`,
  } : IS_TR ? {
    inboxBtn: "Cihazlar Arası Taslaklar",
    inboxTitle: "Cihazlar Arası Taslaklar",
    inboxEmpty: "Eşitlenmiş taslak yok",
    inboxCount: (n) => `${n}`,
    refresh: "Yenile",
    close: "Kapat",
    resumeBtn: "Giriş Kutusuna Yükle",
    copyHereBtn: "Buraya Kopyala",
    openConvBtn: "Sohbeti Aç",
    deleteBtn: "Sil",
    deleteFailed: "Taslak silinemedi",
    unlinkSession: "Uzak taslak bağlantısını kaldır",
    resumedPrefix: "Bağlı Taslak",
    scopeSession: "Çoklu Taslak",
    scopeNew: "Yeni Sohbet",
    scopeConv: "Sohbet",
    scopeFailedCopy: "Başarısız gönderim kopyası",
    scopePendingCopy: "Onay bekleyen gönderim",
    attachmentsOnly: "(Yalnızca ekler)",
    attachmentsCount: (n) => `${n} ek`,
    syncedHint: "Cihazlar arasında eşitlendi · Gönderirken otomatik eklenir",
    localUploadedHint: "Ana bilgisayara yüklendi · Gönderirken otomatik eklenir",
    removeAttTip: "Eki kaldır",
    previewAttTip: "Tam görseli önizle",
    conflictTitle: (dev) => `${dev || "başka bir cihaz"} üzerinden taslak güncellendi`,
    conflictCleared: (dev) => `Taslak ${dev || "başka bir cihaz"} üzerinde temizlendi`,
    useRemoteBtn: "Uzak Sürümü Kullan",
    keepLocalBtn: "Yereli Koru ve Üzerine Yaz",
    mergeBothBtn: "İkisini Birleştir",
    justNow: "az önce",
    minsAgo: (m) => `${m}dk önce`,
    hoursAgo: (h) => `${h}sa önce`,
    daysAgo: (d) => `${d}g önce`,
    otherDevice: "başka bir cihaz",
    sentCleared: "Taslak başka bir cihazdan gönderildi",
    uploadingAtt: "Ek eşitleniyor...",
    uploadPendingSendWarn: "Ek yükleniyor — göndermeden önce lütfen bekleyin veya iptal edin",
    uploadErrPrefix: "Ek yüklenemedi",
    uploadErrTooLarge: "Dosya ağ geçidi boyut sınırını aşıyor",
    uploadErrStorageFull: "Ağ geçidi ek depolama alanı dolu",
    uploadErrGeneric: (code) => `Yükleme başarısız (${code})`,
  } : IS_JA ? {
    inboxBtn: "クロスデバイス下書き",
    inboxTitle: "クロスデバイス下書き",
    inboxEmpty: "同期された下書きはありません",
    inboxCount: (n) => `${n}`,
    refresh: "更新",
    close: "閉じる",
    resumeBtn: "入力欄に読み込む",
    copyHereBtn: "ここにコピー",
    openConvBtn: "会話を開く",
    deleteBtn: "削除",
    deleteFailed: "下書きを削除できませんでした",
    unlinkSession: "下書きの連携を解除",
    resumedPrefix: "連携中の下書き",
    scopeSession: "下書きセッション",
    scopeNew: "新規チャット",
    scopeConv: "会話下書き",
    scopeFailedCopy: "送信失敗の控え",
    scopePendingCopy: "送信確認待ち",
    attachmentsOnly: "（添付ファイルのみ）",
    attachmentsCount: (n) => `添付 ${n} 件`,
    syncedHint: "クロスデバイス同期済み・送信時に自動添付",
    localUploadedHint: "ホストにアップロード済み・送信時に自動添付",
    removeAttTip: "添付を削除",
    previewAttTip: "画像を拡大表示",
    conflictTitle: (dev) => `${dev || "別の端末"} からの下書き更新を検出`,
    conflictCleared: (dev) => `${dev || "別の端末"} で下書きがクリアされました`,
    useRemoteBtn: "リモート版を使用",
    keepLocalBtn: "現在を保持して上書き",
    mergeBothBtn: "両方をマージ",
    justNow: "たった今",
    minsAgo: (m) => `${m}分前`,
    hoursAgo: (h) => `${h}時間前`,
    daysAgo: (d) => `${d}日前`,
    otherDevice: "別の端末",
    sentCleared: "別の端末で送信されました",
    uploadingAtt: "添付ファイルを同期中...",
    uploadPendingSendWarn: "添付ファイルをアップロード中です — 完了を待つかキャンセルしてから送信してください",
    uploadErrPrefix: "添付ファイルのアップロードに失敗しました",
    uploadErrTooLarge: "ファイルサイズが上限を超えています",
    uploadErrStorageFull: "ゲートウェイの添付ストレージ容量が上限です",
    uploadErrGeneric: (code) => `アップロード失敗 (${code})`,
  } : IS_ZH_HANT ? {
    inboxBtn: "跨端草稿箱",
    inboxTitle: "跨端草稿箱",
    inboxEmpty: "暫無跨端草稿",
    inboxCount: (n) => `${n}`,
    refresh: "重新整理",
    close: "關閉",
    resumeBtn: "載入輸入框",
    copyHereBtn: "複製到此處",
    openConvBtn: "前往對話",
    deleteBtn: "刪除",
    deleteFailed: "刪除草稿失敗",
    unlinkSession: "解除跨端草稿關聯",
    resumedPrefix: "已載入跨端草稿",
    scopeSession: "多草稿工作階段",
    scopeNew: "新建對話",
    scopeConv: "對話草稿",
    scopeFailedCopy: "發送失敗副本",
    scopePendingCopy: "待確認發送",
    attachmentsOnly: "（僅含附件）",
    attachmentsCount: (n) => `${n} 個附件`,
    syncedHint: "已跨端同步 · 傳送時自動附帶",
    localUploadedHint: "已上傳至本機 · 傳送時自動附帶",
    removeAttTip: "移除此附件",
    previewAttTip: "檢視原圖",
    conflictTitle: (dev) => `偵測到來自 ${dev || "其他裝置"} 的草稿更新`,
    conflictCleared: (dev) => `偵測到 ${dev || "其他裝置"} 已清空此草稿`,
    useRemoteBtn: "使用遠端版本",
    keepLocalBtn: "保留目前並覆蓋",
    mergeBothBtn: "合併兩版",
    justNow: "剛剛",
    minsAgo: (m) => `${m}分鐘前`,
    hoursAgo: (h) => `${h}小時前`,
    daysAgo: (d) => `${d}天前`,
    otherDevice: "其他裝置",
    sentCleared: "已在其他裝置傳送",
    uploadingAtt: "正在同步附件...",
    uploadPendingSendWarn: "附件仍在同步上傳中，請等待完成或取消後再傳送",
    uploadErrPrefix: "附件上傳失敗",
    uploadErrTooLarge: "檔案超過閘道大小上限",
    uploadErrStorageFull: "閘道附件儲存空間已滿",
    uploadErrGeneric: (code) => `上傳失敗 (${code})`,
  } : {
    inboxBtn: "跨端草稿箱",
    inboxTitle: "跨端草稿箱",
    inboxEmpty: "暂无跨端草稿",
    inboxCount: (n) => `${n}`,
    refresh: "刷新",
    close: "关闭",
    resumeBtn: "载入输入框",
    copyHereBtn: "复制到此处",
    openConvBtn: "前往对话",
    deleteBtn: "删除",
    deleteFailed: "删除草稿失败",
    unlinkSession: "解除跨端草稿关联",
    resumedPrefix: "已载入跨端草稿",
    scopeSession: "多草稿会话",
    scopeNew: "新建对话",
    scopeConv: "对话草稿",
    scopeFailedCopy: "发送失败副本",
    scopePendingCopy: "待确认发送",
    attachmentsOnly: "（仅含附件）",
    attachmentsCount: (n) => `${n} 个附件`,
    syncedHint: "已跨端同步 · 发送时自动附带",
    localUploadedHint: "已上传至本机 · 发送时自动附带",
    removeAttTip: "移除此附件",
    previewAttTip: "查看大图",
    conflictTitle: (dev) => `检测到来自 ${dev || "其他设备"} 的草稿更新`,
    conflictCleared: (dev) => `检测到 ${dev || "其他设备"} 已清空此草稿`,
    useRemoteBtn: "使用远端版本",
    keepLocalBtn: "保留当前并覆盖",
    mergeBothBtn: "合并两版",
    justNow: "刚刚",
    minsAgo: (m) => `${m}分钟前`,
    hoursAgo: (h) => `${h}小时前`,
    daysAgo: (d) => `${d}天前`,
    otherDevice: "其他设备",
    sentCleared: "草稿已在其他设备发送",
    uploadingAtt: "正在同步附件...",
    uploadPendingSendWarn: "附件仍在同步上传中，请等待完成或取消后再发送",
    uploadErrPrefix: "附件上传失败",
    uploadErrTooLarge: "文件超过网关大小上限",
    uploadErrStorageFull: "网关附件存储空间已满",
    uploadErrGeneric: (code) => `上传失败 (${code})`,
  };

  // Monochrome stroke SVGs matching Antigravity Desktop Web icon weight
  const ICONS = {
    inbox: `<svg width="13.5" height="13.5" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round"><path d="M12 3H5a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h14a2 2 0 0 0 2-2v-7"/><path d="M18.375 2.625a1 1 0 0 1 3 3l-9.013 9.014a2 2 0 0 1-.853.505l-2.873.84a.5.5 0 0 1-.62-.62l.84-2.873a2 2 0 0 1 .506-.852z"/></svg>`,
    cloud: `<svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M17.5 19H9a7 7 0 1 1 6.71-9h1.79a4.5 4.5 0 1 1 0 9Z"/></svg>`,
    paperclip: `<svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="m21.44 11.05-9.19 9.19a6 6 0 0 1-8.49-8.49l8.57-8.57A4 4 0 1 1 18 8.84l-8.59 8.57a2 2 0 0 1-2.83-2.83l8.49-8.48"/></svg>`,
    file: `<svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round"><path d="M15 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V7Z"/><path d="M14 2v4a2 2 0 0 0 2 2h4"/></svg>`,
    image: `<svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round"><rect width="18" height="18" x="3" y="3" rx="2" ry="2"/><circle cx="9" cy="9" r="2"/><path d="m21 15-3.086-3.086a2 2 0 0 0-2.828 0L6 21"/></svg>`,
    alert: `<svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="m21.73 18-8-14a2 2 0 0 0-3.48 0l-8 14A2 2 0 0 0 4 21h16a2 2 0 0 0 1.73-3Z"/><path d="M12 9v4"/><path d="M12 17h.01"/></svg>`,
    close: `<svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round"><path d="M18 6 6 18"/><path d="m6 6 12 12"/></svg>`,
    trash: `<svg width="12.5" height="12.5" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round"><path d="M3 6h18"/><path d="M19 6v14c0 1-1 2-2 2H7c-1 0-2-1-2-2V6"/><path d="M8 6V4c0-1 1-2 2-2h4c1 0 2 1 2 2v2"/></svg>`,
    refresh: `<svg width="12.5" height="12.5" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M21 12a9 9 0 1 1-9-9c2.52 0 4.93 1 6.74 2.74L21 8"/><path d="M21 3v5h-5"/></svg>`,
    arrowDownLeft: `<svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M12 3v12"/><path d="m8 11 4 4 4-4"/><path d="M4 19h16"/></svg>`,
    external: `<svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M15 3h6v6"/><path d="M10 14 21 3"/><path d="M18 13v6a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V8a2 2 0 0 1 2-2h6"/></svg>`,
  };

  // ---- Synchronous Pure-JS SHA-256 (works on LAN HTTP and synchronous pagehide keepalive) ----

  const SHA256_K = new Uint32Array([
    0x428a2f98, 0x71374491, 0xb5c0fbcf, 0xe9b5dba5, 0x3956c25b, 0x59f111f1, 0x923f82a4, 0xab1c5ed5,
    0xd807aa98, 0x12835b01, 0x243185be, 0x550c7dc3, 0x72be5d74, 0x80deb1fe, 0x9bdc06a7, 0xc19bf174,
    0xe49b69c1, 0xefbe4786, 0x0fc19dc6, 0x240ca1cc, 0x2de92c6f, 0x4a7484aa, 0x5cb0a9dc, 0x76f988da,
    0x983e5152, 0xa831c66d, 0xb00327c8, 0xbf597fc7, 0xc6e00bf3, 0xd5a79147, 0x06ca6351, 0x14292967,
    0x27b70a85, 0x2e1b2138, 0x4d2c6dfc, 0x53380d13, 0x650a7354, 0x766a0abb, 0x81c2c92e, 0x92722c85,
    0xa2bfe8a1, 0xa81a664b, 0xc24b8b70, 0xc76c51a3, 0xd192e819, 0xd6990624, 0xf40e3585, 0x106aa070,
    0x19a4c116, 0x1e376c08, 0x2748774c, 0x34b0bcb5, 0x391c0cb3, 0x4ed8aa4a, 0x5b9cca4f, 0x682e6ff3,
    0x748f82ee, 0x78a5636f, 0x84c87814, 0x8cc70208, 0x90befffa, 0xa4506ceb, 0xbef9a3f7, 0xc67178f2,
  ]);
  const textEncoder = typeof TextEncoder !== "undefined" ? new TextEncoder() : null;

  function utf8Bytes(str) {
    const s = String(str == null ? "" : str);
    if (textEncoder) return textEncoder.encode(s);
    const out = [];
    for (let i = 0; i < s.length; i++) {
      let c = s.charCodeAt(i);
      if (c < 0x80) out.push(c);
      else if (c < 0x800) out.push(0xc0 | (c >> 6), 0x80 | (c & 0x3f));
      else if (c >= 0xd800 && c <= 0xdbff && i + 1 < s.length) {
        const c2 = s.charCodeAt(++i);
        const cp = ((c - 0xd800) << 10) + (c2 - 0xdc00) + 0x10000;
        out.push(0xf0 | (cp >> 18), 0x80 | ((cp >> 12) & 0x3f), 0x80 | ((cp >> 6) & 0x3f), 0x80 | (cp & 0x3f));
      } else out.push(0xe0 | (c >> 12), 0x80 | ((c >> 6) & 0x3f), 0x80 | (c & 0x3f));
    }
    return new Uint8Array(out);
  }

  function sha256Hex(bytes) {
    const data = bytes instanceof Uint8Array ? bytes : new Uint8Array(bytes || 0);
    const bitLenHi = Math.floor(data.length / 0x20000000);
    const bitLenLo = (data.length << 3) >>> 0;
    const paddedLen = (((data.length + 9 + 63) >> 6) << 6);
    const buf = new Uint8Array(paddedLen);
    buf.set(data);
    buf[data.length] = 0x80;
    const view = new DataView(buf.buffer);
    view.setUint32(paddedLen - 8, bitLenHi, false);
    view.setUint32(paddedLen - 4, bitLenLo, false);

    let h0 = 0x6a09e667, h1 = 0xbb67ae85, h2 = 0x3c6ef372, h3 = 0xa54ff53a;
    let h4 = 0x510e527f, h5 = 0x9b05688c, h6 = 0x1f83d9ab, h7 = 0x5be0cd19;
    const w = new Uint32Array(64);

    for (let off = 0; off < paddedLen; off += 64) {
      for (let i = 0; i < 16; i++) w[i] = view.getUint32(off + i * 4, false);
      for (let i = 16; i < 64; i++) {
        const x = w[i - 15];
        const s0 = ((x >>> 7) | (x << 25)) ^ ((x >>> 18) | (x << 14)) ^ (x >>> 3);
        const y = w[i - 2];
        const s1 = ((y >>> 17) | (y << 15)) ^ ((y >>> 19) | (y << 13)) ^ (y >>> 10);
        w[i] = (w[i - 16] + s0 + w[i - 7] + s1) >>> 0;
      }
      let a = h0, b = h1, c = h2, d = h3, e = h4, f = h5, g = h6, h = h7;
      for (let i = 0; i < 64; i++) {
        const S1 = ((e >>> 6) | (e << 26)) ^ ((e >>> 11) | (e << 21)) ^ ((e >>> 25) | (e << 7));
        const ch = (e & f) ^ (~e & g);
        const t1 = (h + S1 + ch + SHA256_K[i] + w[i]) >>> 0;
        const S0 = ((a >>> 2) | (a << 30)) ^ ((a >>> 13) | (a << 19)) ^ ((a >>> 22) | (a << 10));
        const maj = (a & b) ^ (a & c) ^ (b & c);
        const t2 = (S0 + maj) >>> 0;
        h = g; g = f; f = e; e = (d + t1) >>> 0;
        d = c; c = b; b = a; a = (t1 + t2) >>> 0;
      }
      h0 = (h0 + a) >>> 0; h1 = (h1 + b) >>> 0; h2 = (h2 + c) >>> 0; h3 = (h3 + d) >>> 0;
      h4 = (h4 + e) >>> 0; h5 = (h5 + f) >>> 0; h6 = (h6 + g) >>> 0; h7 = (h7 + h) >>> 0;
    }
    const words = [h0, h1, h2, h3, h4, h5, h6, h7];
    let hex = "";
    for (let i = 0; i < 8; i++) hex += words[i].toString(16).padStart(8, "0");
    return hex;
  }

  // Matches Go hashDraftText(text): hex.EncodeToString(sha256.Sum256([]byte(text))[:16]) -> 32 hex chars
  function sha256TextPrefix(str) {
    return sha256Hex(utf8Bytes(str)).slice(0, 32);
  }

  // ---- Generic Helpers ----

  function esc(s) {
    return String(s == null ? "" : s)
      .replace(/&/g, "&amp;")
      .replace(/</g, "&lt;")
      .replace(/>/g, "&gt;")
      .replace(/"/g, "&quot;");
  }

  function isPlainObject(v) {
    return v !== null && typeof v === "object" && !Array.isArray(v);
  }

  function humanSize(bytes) {
    const n = Number(bytes || 0);
    if (!Number.isFinite(n) || n <= 0) return "";
    if (n >= 1048576) return (n / 1048576).toFixed(1) + " MB";
    if (n >= 1024) return Math.round(n / 1024) + " KB";
    return n + " B";
  }

  function fmtRelTime(tsMs) {
    const ts = Number(tsMs || 0);
    if (!Number.isFinite(ts) || ts <= 0) return "";
    const now = typeof window.__mgyServerNow === "function" ? window.__mgyServerNow() : Date.now();
    const diffSec = Math.max(0, Math.floor((now - ts) / 1000));
    if (diffSec < 45) return T.justNow;
    const mins = Math.floor(diffSec / 60);
    if (mins < 60) return T.minsAgo(mins);
    const hrs = Math.floor(mins / 60);
    if (hrs < 24) return T.hoursAgo(hrs);
    return T.daysAgo(Math.floor(hrs / 24));
  }

  function isImageAttachment(att) {
    if (!att) return false;
    if (String(att.kind || "").toLowerCase() === "image") return true;
    if (String(att.mimeType || "").toLowerCase().startsWith("image/")) return true;
    return /\.(png|jpe?g|gif|webp|bmp|heic|heif|avif|svg)$/i.test(String(att.filename || ""));
  }

  function extFromMime(mime) {
    const m = String(mime || "").toLowerCase().split(";")[0].trim();
    const map = {
      "image/png": "png",
      "image/jpeg": "jpg",
      "image/jpg": "jpg",
      "image/webp": "webp",
      "image/gif": "gif",
      "image/bmp": "bmp",
      "image/heic": "heic",
      "image/avif": "avif",
      "image/svg+xml": "svg",
      "application/pdf": "pdf",
      "text/plain": "txt",
      "text/markdown": "md",
      "application/json": "json",
      "audio/mpeg": "mp3",
      "audio/wav": "wav",
      "audio/mp4": "m4a",
      "video/mp4": "mp4",
      "video/quicktime": "mov",
      "video/webm": "webm",
    };
    return map[m] || "bin";
  }

  function decodeBase64ToBytes(b64) {
    let raw = String(b64 || "").trim();
    if (!raw) return null;
    if (raw.startsWith("data:")) {
      const comma = raw.indexOf(",");
      if (comma >= 0) raw = raw.slice(comma + 1);
    }
    raw = raw.replace(/\s+/g, "").replace(/-/g, "+").replace(/_/g, "/");
    while (raw.length % 4 !== 0) raw += "=";
    try {
      const bin = atob(raw);
      const out = new Uint8Array(bin.length);
      for (let i = 0; i < bin.length; i++) out[i] = bin.charCodeAt(i);
      return out;
    } catch (_) {
      return null;
    }
  }

  function getOrCreateDeviceId() {
    try {
      const store = typeof sessionStorage !== "undefined" ? sessionStorage : null;
      if (store && typeof store.getItem === "function") {
        const existing = store.getItem(DEVICE_ID_KEY);
        if (existing && existing.trim() && existing.trim().startsWith("desk-")) {
          return existing.trim();
        }
      }
      const id = "desk-" + (
        (typeof crypto !== "undefined" && typeof crypto.randomUUID === "function")
          ? crypto.randomUUID()
          : (Date.now().toString(36) + "-" + Math.random().toString(36).slice(2, 10))
      );
      if (store && typeof store.setItem === "function") {
        store.setItem(DEVICE_ID_KEY, id);
      }
      return id;
    } catch (_) {
      return "desk-" + Date.now().toString(36) + "-" + Math.random().toString(36).slice(2, 8);
    }
  }

  // ---- Raw localStorage references captured BEFORE we wrap Storage.prototype ----

  const origStorageSetItem = (typeof Storage !== "undefined" && Storage.prototype) ? Storage.prototype.setItem : null;
  const origStorageRemoveItem = (typeof Storage !== "undefined" && Storage.prototype) ? Storage.prototype.removeItem : null;
  const origStorageGetItem = (typeof Storage !== "undefined" && Storage.prototype) ? Storage.prototype.getItem : null;

  function rawGetItem(k) {
    try {
      if (origStorageGetItem) return origStorageGetItem.call(window.localStorage, k);
      return window.localStorage.getItem(k);
    } catch (_) {
      return null;
    }
  }

  function rawSetItem(k, v) {
    try {
      if (origStorageSetItem) origStorageSetItem.call(window.localStorage, k, v);
      else window.localStorage.setItem(k, v);
    } catch (_) {}
  }

  function rawRemoveItem(k) {
    try {
      if (origStorageRemoveItem) origStorageRemoveItem.call(window.localStorage, k);
      else window.localStorage.removeItem(k);
    } catch (_) {}
  }

  let writerInstanceSeq = 0;
  function createWriterSessionId() {
    let randHex = "";
    try {
      if (typeof crypto !== "undefined" && typeof crypto.getRandomValues === "function") {
        const bytes = new Uint8Array(8);
        crypto.getRandomValues(bytes);
        randHex = Array.from(bytes, (b) => b.toString(16).padStart(2, "0")).join("");
      }
    } catch (_) {}
    const mathPart = Math.random().toString(36).slice(2, 10);
    writerInstanceSeq += 1;
    return `w-${Date.now().toString(36)}-${writerInstanceSeq.toString(36)}-${mathPart}${randHex ? "-" + randHex.slice(0, 8) : ""}`;
  }

  const DEVICE_ID = getOrCreateDeviceId();
  const WRITER_ID = createWriterSessionId();

  // ---- Lexical EditorState <-> Canonical Plain Text ----

  function isValidLexicalEditorState(obj) {
    return isPlainObject(obj) && isPlainObject(obj.root) && Array.isArray(obj.root.children);
  }

  function isSlashCommandMentionData(nodeData) {
    if (!isPlainObject(nodeData)) return false;
    if (nodeData.slashCommand) return true;
    if (typeof nodeData.type === "string" && nodeData.type.toUpperCase().includes("SLASH_COMMAND")) {
      return true;
    }
    if (typeof nodeData.data === "string" && nodeData.data.includes("slashCommand")) {
      try {
        const inner = JSON.parse(nodeData.data);
        if (isPlainObject(inner) && inner.slashCommand) return true;
      } catch (_) {}
    } else if (isPlainObject(nodeData.data) && nodeData.data.slashCommand) {
      return true;
    }
    return false;
  }

  function extractNodeText(node) {
    if (!node || typeof node !== "object") return "";
    const t = String(node.type || "");
    if (t === "ghost-text" || t === "typeahead" || t === "autocomplete") return "";
    if (t === "linebreak") return "\n";
    if (t === "tab") return "\t";
    if (typeof node.text === "string" && !Array.isArray(node.children)) {
      return node.text;
    }
    if (isPlainObject(node.data) && typeof node.data.mentionText === "string" && node.data.mentionText.trim()) {
      const mText = node.data.mentionText;
      if (isSlashCommandMentionData(node.data)) {
        return mText.startsWith("/") ? mText : ("/" + mText);
      }
      const rawVal = typeof node.value === "string" ? node.value : "";
      if (!rawVal || rawVal === "contextScopeItemMention" || rawVal === t) {
        const trig = (typeof node.trigger === "string" && node.trigger) ? node.trigger : "@";
        return mText.startsWith(trig) ? mText : (trig + mText);
      }
    }
    if (typeof node.trigger === "string") {
      const rawVal = typeof node.value === "string" ? node.value : "";
      const cleanVal = (rawVal && rawVal !== "contextScopeItemMention" && rawVal !== t) ? rawVal : "";
      const val = cleanVal ||
        (isPlainObject(node.data) && typeof node.data.mentionText === "string" && node.data.mentionText) ||
        node.mentionName || node.mentionText || node.name || "";
      if (typeof val === "string" && val) {
        return val.startsWith(node.trigger) ? val : (node.trigger + val);
      }
    }
    if (typeof node.mentionText === "string" && node.mentionText) return node.mentionText;
    if (typeof node.mentionName === "string" && node.mentionName) return node.mentionName;
    if (Array.isArray(node.children)) {
      if (t === "root" || t === "list") {
        return node.children.map(extractNodeText).join("\n");
      }
      return node.children.map(extractNodeText).join("");
    }
    if (typeof node.text === "string") return node.text;
    return "";
  }

  function extractPlainTextFromLexical(editorStateJson) {
    let parsed = editorStateJson;
    if (typeof parsed === "string") {
      try { parsed = JSON.parse(parsed); } catch (_) { return ""; }
    }
    if (!isValidLexicalEditorState(parsed)) return "";
    const rootChildren = parsed.root.children;
    if (rootChildren.length === 0) return "";
    return rootChildren.map(extractNodeText).join("\n").replace(/\r\n/g, "\n");
  }

  function buildLexicalEditorStateFromText(plainText) {
    const str = String(plainText == null ? "" : plainText).replace(/\r\n/g, "\n");
    const lines = str.length === 0 ? [""] : str.split("\n");
    const children = lines.map((line) => ({
      children: line.length > 0 ? [{
        detail: 0,
        format: 0,
        mode: "normal",
        style: "",
        text: line,
        type: "text",
        version: 1,
      }] : [],
      direction: line.length > 0 ? "ltr" : null,
      format: "",
      indent: 0,
      type: "paragraph",
      version: 1,
      textFormat: 0,
      textStyle: "",
    }));
    return {
      root: {
        children,
        direction: str.length > 0 ? "ltr" : null,
        format: "",
        indent: 0,
        type: "root",
        version: 1,
      },
    };
  }

  function buildRichTextSidecar(editorStateObj, canonicalText) {
    if (!isValidLexicalEditorState(editorStateObj)) return null;
    try {
      const payloadJson = JSON.stringify(editorStateObj);
      if (!payloadJson || payloadJson.length > MAX_RICH_TEXT_BYTES) return null;
      return {
        format: "lexical-v1",
        baseTextHash: sha256TextPrefix(canonicalText),
        payloadJson,
      };
    } catch (_) {
      return null;
    }
  }

  function resolveEditorStateFromDraft(draft) {
    if (draft && draft.richText && draft.richText.format === "lexical-v1" && draft.richText.payloadJson) {
      const wantHash = draft.textHash || sha256TextPrefix(draft.text || "");
      if (draft.richText.baseTextHash && draft.richText.baseTextHash === wantHash) {
        try {
          const parsed = JSON.parse(draft.richText.payloadJson);
          if (isValidLexicalEditorState(parsed)) return parsed;
        } catch (_) {}
      }
    }
    return buildLexicalEditorStateFromText(draft ? (draft.text || "") : "");
  }

  // ---- Scope Mapping ----

  function getActiveCascadeId() {
    const m = location.pathname.match(/\/c\/([0-9a-fA-F-]{8,})/);
    return m ? m[1] : "";
  }

  function getActiveProjectId() {
    try {
      return (new URLSearchParams(location.search).get("project") || "").trim();
    } catch (_) {
      return "";
    }
  }

  function getActiveLocalKey() {
    return getActiveCascadeId() || "__home__";
  }

  function mapLocalKeyToScopeKey(localKey, projectIdOverride) {
    const key = String(localKey || "").trim();
    if (!key) return "";
    if (key.startsWith("conv:") || key.startsWith("new:") || key.startsWith("session:")) return key;
    if (key === "__home__") {
      const pid = projectIdOverride !== undefined ? String(projectIdOverride || "").trim() : getActiveProjectId();
      return pid ? ("new:project:" + pid) : "new:home";
    }
    if (key.startsWith("__")) return "";
    return "conv:" + key;
  }

  function mapScopeKeyToLocalKey(scopeKey) {
    const k = String(scopeKey || "").trim();
    if (k.startsWith("conv:") && k.length > 5) return k.slice(5);
    if (k === "new:home") return getActiveProjectId() ? null : "__home__";
    if (k.startsWith("new:project:") && k.length > 12) {
      return getActiveProjectId() === k.slice(12) ? "__home__" : null;
    }
    return null;
  }

  // ---- Attachment Helpers (OR-Set) ----

  function attachmentDedupKey(a) {
    if (!a) return "";
    const sha = String(a.sha256 || "").trim().toLowerCase();
    if (sha) return "sha:" + sha;
    return "id:" + String(a.attachmentId || "").trim().toLowerCase();
  }

  function getActiveTargetNodeId() {
    try {
      const q = new URLSearchParams(String((location && location.search) || ""));
      return String(q.get("mgy_node") || q.get("node") || "").trim();
    } catch (_) {
      return "";
    }
  }

  function draftPartition(node = getActiveTargetNodeId()) {
    const q = typeof URLSearchParams === "function" ? new URLSearchParams(location.search || "") : null;
    const gw = String(q?.get("gw") || q?.get("gateway_id") || q?.get("gatewayId") ||
      window.__MGY_GATEWAY_ID__ || window.__AGY_GATEWAY_ID__ || "").trim();
    // Use the immutable identity of this HTML response, even during a tab switch.
    const account = window.__MGY_DESKTOP_ACCOUNT_SCOPE__;
    if (Array.isArray(account)) return ":" + JSON.stringify([account, gw, node]);
    // Standalone pages without account authentication retain their existing keys.
    return gw || node ? ":" + JSON.stringify([gw, node]) : "";
  }

  function draftStorageKey(key, partition = draftPartition()) {
    return key + partition;
  }

  function newSubmitId() {
    const suffix = (typeof crypto !== "undefined" && typeof crypto.randomUUID === "function")
      ? crypto.randomUUID() : Date.now().toString(36) + "-" + Math.random().toString(36).slice(2);
    return "cmsg-" + suffix + "-" + (++submitIntentSeq).toString(36);
  }

  function extractTargetNodeFromUrl(rawUrl) {
    try {
      const u = new URL(String(rawUrl || ""), String((location && location.href) || "http://127.0.0.1:58900/"));
      const n = String(u.searchParams.get("mgy_node") || u.searchParams.get("node") || "").trim();
      if (n) return n;
    } catch (_) {}
    return getActiveTargetNodeId();
  }

  function normalizeAttachmentList(list, fallbackNodeId = "") {
    if (!Array.isArray(list)) return [];
    const seen = new Set();
    const out = [];
    const fbNode = String(fallbackNodeId || "").trim();
    for (const raw of list) {
      if (!raw || typeof raw !== "object") continue;
      const id = String(raw.attachmentId || raw.id || "").trim().toLowerCase();
      if (!/^[0-9a-f]{16}$/.test(id)) continue;
      const itemNodeId = String(raw.nodeId || fbNode || "").trim();
      const item = {
        attachmentId: id,
        nodeId: itemNodeId,
        kind: String(raw.kind || "").trim().toLowerCase() || (String(raw.mimeType || raw.mime || "").startsWith("image/") ? "image" : "file"),
        filename: String(raw.filename || raw.name || id).trim(),
        mimeType: String(raw.mimeType || raw.mime || "").trim(),
        sizeBytes: Number(raw.sizeBytes || raw.size || 0) || 0,
        sha256: String(raw.sha256 || "").trim().toLowerCase(),
        gatewayPath: String(raw.gatewayPath || raw.path || "").trim(),
        estimatedTokens: Number(raw.estimatedTokens || 0) || 0,
        addedAtMs: Number(raw.addedAtMs || 0) || Date.now(),
        addedByDeviceId: String(raw.addedByDeviceId || "").trim(),
      };
      const dk = attachmentDedupKey(item);
      if (seen.has(dk)) continue;
      seen.add(dk);
      out.push(item);
    }
    return out;
  }

  function mergeAttachmentsORSet(serverAtts, serverRemoved, clientAtts, clientRemoved) {
    const cRem = new Set((clientRemoved || []).map((x) => String(x || "").toLowerCase()));
    const sRem = new Set((serverRemoved || []).map((x) => String(x || "").toLowerCase()));
    const seen = new Set();
    const merged = [];
    const addIfAllowed = (a, blocked) => {
      const id = String(a.attachmentId || "").toLowerCase();
      if (!id || blocked.has(id)) return;
      const dk = attachmentDedupKey(a);
      if (seen.has(dk)) return;
      seen.add(dk);
      merged.push(a);
    };
    for (const a of normalizeAttachmentList(serverAtts)) addIfAllowed(a, cRem);
    for (const a of normalizeAttachmentList(clientAtts)) addIfAllowed(a, sRem);
    return merged.slice(0, MAX_ATTACHMENTS_PER_MSG);
  }

  function attachmentsSignature(list) {
    return normalizeAttachmentList(list).map((a) => `${a.attachmentId}:${a.sha256}:${a.filename}`).join("|");
  }

  // ---- LocalStorage Draft Map Helpers ----

  function readLocalDraftsMap() {
    const raw = rawGetItem(draftStorageKey(STORAGE_KEY));
    if (!raw) return {};
    try {
      const parsed = JSON.parse(raw);
      return isPlainObject(parsed) ? parsed : {};
    } catch (_) {
      return {};
    }
  }

  let applyingRemoteStorage = false;
  let isProgrammaticHydrating = false;
  let lastLocalStorageSnapshot = readLocalDraftsMap();

  function writeLocalDraftEntry(localKey, entryOrNull) {
    if (!localKey) return false;
    const prevRaw = rawGetItem(draftStorageKey(STORAGE_KEY));
    const map = readLocalDraftsMap();
    const prevEntryStr = map[localKey] ? JSON.stringify(map[localKey]) : null;
    if (entryOrNull === null) {
      if (!Object.prototype.hasOwnProperty.call(map, localKey)) return false;
      delete map[localKey];
    } else {
      const nextEntry = {
        editorStateJson: entryOrNull.editorStateJson,
        media: Array.isArray(entryOrNull.media) ? entryOrNull.media : [],
      };
      const nextEntryStr = JSON.stringify(nextEntry);
      if (prevEntryStr === nextEntryStr) return false;
      map[localKey] = nextEntry;
    }
    const nextRaw = JSON.stringify(map);
    if (nextRaw === prevRaw) return false;
    applyingRemoteStorage = true;
    try {
      rawSetItem(draftStorageKey(STORAGE_KEY), nextRaw);
      lastLocalStorageSnapshot = map;
      window.dispatchEvent(new StorageEvent("storage", {
        key: draftStorageKey(STORAGE_KEY),
        oldValue: prevRaw,
        newValue: nextRaw,
        storageArea: window.localStorage,
      }));
    } catch (_) {
    } finally {
      applyingRemoteStorage = false;
    }
    return true;
  }

  // ---- Persisted Rev Metadata ----

  function loadPersistedRevs() {
    try {
      const raw = rawGetItem(draftStorageKey(REVS_KEY));
      if (!raw) return {};
      const parsed = JSON.parse(raw);
      return isPlainObject(parsed) ? parsed : {};
    } catch (_) {
      return {};
    }
  }

  let persistedRevs = loadPersistedRevs();
  let lastGlobalRev = Number(rawGetItem(draftStorageKey(GLOBAL_REV_KEY)) || 0) || 0;

  function savePersistedMeta() {
    try {
      const entries = Object.entries(persistedRevs).slice(-2000);
      persistedRevs = Object.fromEntries(entries);
      rawSetItem(draftStorageKey(REVS_KEY), JSON.stringify(persistedRevs));
      rawSetItem(draftStorageKey(GLOBAL_REV_KEY), String(lastGlobalRev || 0));
    } catch (_) {}
  }

  // ---- In-Memory Scope State ----

  const scopeStates = new Map(); // scopeKey -> state
  const pushTimers = new Map(); // scopeKey -> timeoutId
  const resumedScopeByLocalKey = new Map(); // localKey -> remoteScopeKey (e.g., "session:...")
  const nativeDisplayedIdsByScope = new Map(); // scopeKey -> Set<attachmentId>
  const nativeGraceUntilById = new Map(); // attachmentId -> timestampMs (grace before DOM mounts)
  const dataUrlShaCache = new Map(); // dataUrlPrefix+len -> sha256
  const uploadedBySha256 = new Map(); // nodePartition::sha256 -> DraftAttachment
  const uploadingBySha256 = new Map(); // nodePartition::sha256 -> Promise<DraftAttachment | null>
  const uploadingByFileObj = typeof WeakMap !== "undefined" ? new WeakMap() : null; // File -> Map<coalesceKey, sharedTask>
  const activeAttachmentUploads = new Map(); // uploadId -> { id, controller, scopeKey, batchId, cleanupCoalesce }
  const activeAttachmentBatches = new Map(); // batchId -> { id, scopeKey, canceled, controller }
  let attachmentUploadSeq = 0;
  let attachmentBatchSeq = 0;
  const scopeOpQueues = new Map(); // scopeKey -> Promise
  const scopeOpQueueKinds = new Map(); // scopeKey -> "put" | "delete"
  const inFlightHttpSendsByScope = new Map(); // scopeKey -> count
  let pendingSubmitIntent = null; // frozen snapshot captured on Enter/Send before SendUserCascadeMessage
  let submitIntentSeq = 0;
  const pendingLiveApplyByScope = new Map(); // scopeKey -> { text, editorStateJson }
  const pendingWsSendByScope = new Map(); // scopeKey -> expiresAtMs
  const linkedWsSourceScopeByConv = new Map(); // "conv:<cid>" -> { sourceScope, activeLk, resumedScope, isSendingFromHome, frozenCtx, at }
  const recentNewToConvByConv = new Map(); // "conv:<cid>" -> { sourceScope, activeLk, submitted, at }
  const RECENT_NEW_TO_CONV_TTL_MS = 20000;
  const queuedEditGuardByScope = new Map(); // scopeKey -> { at, serverAt, textHash, baselineRev }
  const localSentMetaByScope = new Map(); // scopeKey -> { at, serverAt, prevRev }
  const QUEUED_EDIT_GUARD_TTL_MS = 15000;
  const SUBMIT_SUPPRESS_TTL_MS = 15000;
  let globalClientSeq = 0;
  const inFlightPutsByScope = new Map(); // scopeKey -> Set<{ seq, controller }>
  const invalidatedPutSeqByScope = new Map(); // scopeKey -> highestInvalidatedSeq
  const submitSuppressionByScope = new Map(); // scopeKey -> { at, serverAt, textHash, normText, until }
  let pendingSendButtonPress = null; // { scopes, activeLk, resumedScope, naturalScope, text, textHash, normText, until }
  let pendingStartCascadeIntent = null; // { sourceScope, activeLk, resumedScope, textHash, normText, at, until }
  let pendingHomeWsSend = null; // { sourceScope, activeLk, resumedScope, frozenCtx, at, until }
  const activeSendContextsByScope = new Map(); // scopeKey -> Set<sendCtx>

  // Strict tab-local confirmed base revision: NEVER reads shared localStorage diskRevs written by other tabs.
  function getConfirmedScopeBaseRev(scopeKey) {
    if (!scopeKey) return 0;
    const st = scopeStates.get(scopeKey);
    if (st && Number(st.rev || 0) > 0) {
      return Number(st.rev || 0);
    }
    return Number((persistedRevs[scopeKey] && persistedRevs[scopeKey].rev) || 0);
  }

  function getLatestKnownRev(scopeKey) {
    if (!scopeKey) return 0;
    const st = scopeStates.get(scopeKey);
    let rev = Math.max(Number((st && st.rev) || 0), Number((persistedRevs[scopeKey] && persistedRevs[scopeKey].rev) || 0));
    try {
      const diskRevs = loadPersistedRevs();
      if (diskRevs && diskRevs[scopeKey]) {
        const diskRev = Number(diskRevs[scopeKey].rev || 0);
        if (diskRev > rev) rev = diskRev;
      }
    } catch (_) {}
    return rev;
  }

  function trackActiveSendContext(ctx) {
    if (!ctx || !Array.isArray(ctx.scopes)) return;
    for (const sk of ctx.scopes) {
      if (!sk) continue;
      let set = activeSendContextsByScope.get(sk);
      if (!set) {
        set = new Set();
        activeSendContextsByScope.set(sk, set);
      }
      set.add(ctx);
    }
  }

  function untrackActiveSendContext(ctx) {
    if (!ctx || !Array.isArray(ctx.scopes)) return;
    for (const sk of ctx.scopes) {
      const set = activeSendContextsByScope.get(sk);
      if (!set) continue;
      set.delete(ctx);
      if (set.size === 0) activeSendContextsByScope.delete(sk);
    }
  }

  function hasNewerEditThanInFlightSend(scopeKey) {
    const st = scopeStates.get(scopeKey);
    if (!st) return false;
    const curVer = Number(st.editVersion || 0);
    const set = activeSendContextsByScope.get(scopeKey);
    if (!set || set.size === 0) return false;
    for (const ctx of set) {
      const snap = ctx && ctx.byScope ? ctx.byScope.get(scopeKey) : null;
      const frozenVer = snap ? Number(snap.editVersion || 0) : 0;
      if (curVer > frozenVer) return true;
    }
    return false;
  }

  function loadRecoverableSubmissions(partition = draftPartition()) {
    try {
      const raw = rawGetItem(draftStorageKey(RECOVERABLE_SENDS_KEY, partition));
      if (!raw) return [];
      const parsed = JSON.parse(raw);
      if (!Array.isArray(parsed)) return [];
      return parsed.filter((item) => isPlainObject(item) && typeof item.clientMsgId === "string" && item.clientMsgId);
    } catch (_) {
      return [];
    }
  }

  function saveRecoverableSubmissions(list, partition = draftPartition()) {
    try {
      const key = draftStorageKey(RECOVERABLE_SENDS_KEY, partition);
      const clean = Array.isArray(list) ? list.slice(-MAX_RECOVERABLE_SENDS) : [];
      if (clean.length === 0) {
        rawRemoveItem(key);
      } else {
        const serialized = JSON.stringify(clean);
        rawSetItem(key, serialized);
        return rawGetItem(key) === serialized;
      }
      return rawGetItem(key) === null;
    } catch (_) { return false; }
  }

  const LOCAL_RESTORED_ATTS_KEY = "mgy_local_draft_atts_v1";
  const pendingSubmitQueue = [];

  function readLocalPersistedAttachmentsMap() {
    const raw = rawGetItem(draftStorageKey(LOCAL_RESTORED_ATTS_KEY));
    if (!raw) return {};
    try {
      const parsed = JSON.parse(raw);
      return isPlainObject(parsed) ? parsed : {};
    } catch (_) {
      return {};
    }
  }

  function writeLocalPersistedAttachments(scopeKey, atts) {
    if (!scopeKey) return;
    try {
      const map = readLocalPersistedAttachmentsMap();
      const clean = normalizeAttachmentList(atts || []);
      if (clean.length === 0) {
        delete map[scopeKey];
      } else {
        map[scopeKey] = clean;
      }
      const keys = Object.keys(map);
      if (keys.length === 0) {
        rawRemoveItem(draftStorageKey(LOCAL_RESTORED_ATTS_KEY));
      } else {
        rawSetItem(draftStorageKey(LOCAL_RESTORED_ATTS_KEY), JSON.stringify(map));
      }
    } catch (_) {}
  }

  function stagePreSubmitSnapshot(snap) {
    if (!snap || !snap.id) return;
    const sk = snap.primaryScope || snap.effectiveScope || "";
    if (!sk) return;
    const text = String((snap.textByScope && snap.textByScope[sk] !== undefined) ? snap.textByScope[sk] : (snap.text || ""));
    const rawAtts = (snap.attachmentsByScope && Array.isArray(snap.attachmentsByScope[sk])) ? snap.attachmentsByScope[sk] : [];
    const atts = cloneAttachmentsList(rawAtts);
    if (text.trim() === "" && atts.length === 0) return;
    const activeNode = snap.targetNodeId || "";
    const baseRev = Number((snap.baseRevByScope && snap.baseRevByScope[sk]) || 0);
    const originWriterId = String((snap.originWriterByScope && snap.originWriterByScope[sk]) || WRITER_ID);
    const edState = (snap.editorStateByScope && isValidLexicalEditorState(snap.editorStateByScope[sk]))
      ? snap.editorStateByScope[sk]
      : (isValidLexicalEditorState(snap.editorStateJson) ? snap.editorStateJson : null);
    const list = loadRecoverableSubmissions().filter((x) => x.clientMsgId !== snap.id);
    list.push({
      clientMsgId: snap.id,
      scopeKey: sk,
      nodeId: activeNode,
      targetCid: String(getActiveCascadeId() || ""),
      text,
      editorStateJson: edState,
      attachments: atts,
      baseRev,
      originWriterId,
      writerId: WRITER_ID,
      status: "staged",
      createdAtMs: Number(snap.at || Date.now()),
      updatedAtMs: Date.now(),
    });
    return saveRecoverableSubmissions(list);
  }

  function stageRecoverableSubmission(ctx, stagedId) {
    if (!ctx || !ctx.clientMsgId || !ctx.primaryDraftScope || !ctx.byScope) return;
    if (ctx.isExternalOrReplay) return;
    const snap = ctx.byScope.get(ctx.primaryDraftScope);
    if (!snap) return;
    const text = String(snap.text || "");
    const atts = Array.isArray(snap.attachments) ? cloneAttachmentsList(snap.attachments) : [];
    if (text.trim() === "" && atts.length === 0) return;
    // Replace the provisional Enter ID when the host supplies its native ID.
    const list = loadRecoverableSubmissions(ctx.partition).filter((x) =>
      x.clientMsgId !== ctx.clientMsgId && !(x.status === "staged" && x.clientMsgId === stagedId)
    );
    list.push({
      clientMsgId: ctx.clientMsgId,
      scopeKey: ctx.primaryDraftScope,
      nodeId: String(ctx.targetNodeId || getActiveTargetNodeId() || ""),
      targetCid: String(ctx.targetCid || ""),
      text,
      editorStateJson: isValidLexicalEditorState(snap.editorStateJson) ? snap.editorStateJson : null,
      attachments: atts,
      baseRev: Number(snap.baseRev || 0),
      originWriterId: String(snap.originWriterId || WRITER_ID),
      writerId: WRITER_ID,
      status: "in_flight",
      createdAtMs: Number(ctx.at || Date.now()),
      updatedAtMs: Date.now(),
    });
    saveRecoverableSubmissions(list, ctx.partition);
  }

  function removeRecoverableSubmissionById(clientMsgId) {
    const id = String(clientMsgId || "").trim();
    if (!id) return;
    const next = loadRecoverableSubmissions().filter((x) => x.clientMsgId !== id);
    saveRecoverableSubmissions(next);
  }

  const STAGED_CONFIRM_WINDOW_MS = 45000;

  function clearRecoverableSubmissionOnAccept(ctx) {
    if (!ctx || ctx.isExternalOrReplay) return;
    const scopeSet = new Set(Array.isArray(ctx.scopes) ? ctx.scopes.filter(Boolean) : []);
    const targetNode = String(ctx.targetNodeId || "");
    const list = loadRecoverableSubmissions(ctx.partition).filter((x) => {
      if (!x || x.clientMsgId === ctx.clientMsgId) return false;
      // A retry may replace a failed copy under a fresh ID. Other outstanding
      // deliveries still need their own receipts, even if the text is identical.
      if (x.status !== "failed_recoverable" || !scopeSet.has(x.scopeKey) ||
          String(x.nodeId || "") !== targetNode || (x.targetCid && x.targetCid !== ctx.targetCid)) return true;
      const snap = ctx.byScope?.get(x.scopeKey);
      if (!snap || (!snap.text && !snap.attachments?.length)) return true;
      return String(x.text || "") !== String(snap.text || "") ||
        attachmentsSignature(x.attachments) !== attachmentsSignature(snap.attachments);
    });
    saveRecoverableSubmissions(list, ctx.partition);
  }

  function isRecoverableSupersededByServerDraft(rec, draft) {
    if (!rec || !draft || !draft.deleted) return false;
    const reason = String(draft.deletedReason || "");
    if (reason !== "sent" && reason !== "deleted") return false;
    if (String(draft.scopeKey || "") !== String(rec.scopeKey || "")) return false;
    if (String(draft.nodeId || "").trim() !== String(rec.nodeId || "").trim()) return false;
    // A scope tombstone has no message ID. It can retire old, unaddressed
    // composer records, but cannot prove delivery of a specific submission.
    if (rec.targetCid || rec.writerId || rec.attachments?.length) return false;
    const serverRev = Number(draft.rev || 0);
    const recBaseRev = Number(rec.baseRev || 0);
    const serverUpdatedAt = Number(draft.updatedAtMs || 0);
    const recCreatedAt = Number(rec.createdAtMs || rec.updatedAtMs || 0);
    const revAdvanced = serverRev > 0 && (recBaseRev <= 0 || serverRev > recBaseRev);
    const timeCovered = serverUpdatedAt > 0 && recCreatedAt > 0 && serverUpdatedAt >= (recCreatedAt - 5000);
    if (reason === "sent") {
      if (rec.status === "in_flight" || rec.status === "staged") {
        return revAdvanced || timeCovered;
      }
      // For failed_recoverable: clear when a newer authoritative sent tombstone supersedes this scope
      return revAdvanced && (timeCovered || serverUpdatedAt === 0 || recCreatedAt === 0);
    }
    // reason === "deleted": user explicitly deleted this scope's draft
    return revAdvanced && (timeCovered || serverUpdatedAt === 0 || recCreatedAt === 0);
  }

  function pruneRecoverableSubmissionsForAuthoritativeDraft(draft, partition = draftPartition()) {
    if (!draft || !draft.deleted) return false;
    const rawList = loadRecoverableSubmissions(partition);
    if (!rawList.length) return false;
    let changed = false;
    const kept = rawList.filter((rec) => {
      if (isRecoverableSupersededByServerDraft(rec, draft)) {
        changed = true;
        return false;
      }
      return true;
    });
    if (changed) {
      saveRecoverableSubmissions(kept, partition);
    }
    return changed;
  }

  function pruneStaleStagedRecoverableSubmissions(partition = draftPartition()) {
    const rawList = loadRecoverableSubmissions(partition);
    if (!rawList.length) return rawList;
    const now = Date.now();
    const activeScope = getActiveEffectiveScopeKey();
    const activeNode = getActiveTargetNodeId();
    let changed = false;
    const kept = rawList.filter((rec) => {
      if (!rec) { changed = true; return false; }
      const st = scopeStates.get(rec.scopeKey);
      if (st && st.serverDraft && isRecoverableSupersededByServerDraft(rec, st.serverDraft)) {
        changed = true;
        return false;
      }
      if (
        (rec.status === "staged" || (rec.status === "in_flight" && !rec.targetCid)) &&
        rec.scopeKey === activeScope &&
        String(rec.nodeId || "") === activeNode &&
        typeof activeScope === "string" &&
        activeScope.startsWith("conv:") &&
        !isScopeAwaitingSendConfirmation(rec.scopeKey, now) &&
        String(rec.text || "").trim() !== "" &&
        findMatchingRenderedUserMessageForDraft(activeScope, rec.text, rec.attachments || [])
      ) {
        changed = true;
        return false;
      }
      if (rec.status !== "staged") return true;
      const age = now - Number(rec.updatedAtMs || rec.createdAtMs || 0);
      if (age > STAGED_CONFIRM_WINDOW_MS && !isScopeAwaitingSendConfirmation(rec.scopeKey, now)) {
        changed = true;
        return false;
      }
      return true;
    });
    if (changed) {
      saveRecoverableSubmissions(kept, partition);
    }
    return kept;
  }

  async function checkSubmissionReceipt(rec, partition) {
    if (rec.status !== "in_flight" || !rec.targetCid || partition !== draftPartition()) return "unknown";
    const q = new URLSearchParams({ cascadeId: rec.targetCid, clientMsgId: rec.clientMsgId });
    if (rec.nodeId) q.set("mgy_node", rec.nodeId);
    try {
      const res = await nativeFetch("/gateway/delivery-receipt?" + q.toString(), { credentials: "same-origin", cache: "no-store" });
      if (!res.ok) return "unknown";
      const receipt = await res.json();
      if (!receipt || receipt.known !== true) return "unknown";
      if (receipt.state === "delivered") {
        const remaining = loadRecoverableSubmissions(partition).filter((x) =>
          x.clientMsgId !== rec.clientMsgId || x.status !== "in_flight" || x.updatedAtMs !== rec.updatedAtMs
        );
        saveRecoverableSubmissions(remaining, partition);
        if (partition === draftPartition()) renderInboxBadgeAndPopover();
      }
      return receipt.state;
    } catch (_) { return "unknown"; } // A missed receipt never triggers a POST.
  }

  async function checkUnresolvedSubmissions() {
    const partition = draftPartition();
    for (const rec of pruneStaleStagedRecoverableSubmissions(partition)) {
      if (partition !== draftPartition()) return;
      if (rec.status === "in_flight") await checkSubmissionReceipt(rec, partition);
    }
  }

  function markRecoverableSubmissionFailed(ctx) {
    if (!ctx || !ctx.clientMsgId || ctx.isExternalOrReplay) return;
    const list = loadRecoverableSubmissions(ctx.partition);
    let found = false;
    for (const item of list) {
      if (item.clientMsgId === ctx.clientMsgId) {
        item.status = "failed_recoverable";
        item.updatedAtMs = Date.now();
        found = true;
      }
    }
    if (!found && ctx.primaryDraftScope && ctx.byScope) {
      const snap = ctx.byScope.get(ctx.primaryDraftScope);
      if (snap && (String(snap.text || "").trim() !== "" || (Array.isArray(snap.attachments) && snap.attachments.length > 0))) {
        list.push({
          clientMsgId: ctx.clientMsgId,
          scopeKey: ctx.primaryDraftScope,
          nodeId: String(ctx.targetNodeId || getActiveTargetNodeId() || ""),
          targetCid: String(ctx.targetCid || ""),
          text: String(snap.text || ""),
          editorStateJson: isValidLexicalEditorState(snap.editorStateJson) ? snap.editorStateJson : null,
          attachments: cloneAttachmentsList(snap.attachments || []),
          baseRev: Number(snap.baseRev || 0),
          originWriterId: String(snap.originWriterId || WRITER_ID),
          writerId: WRITER_ID,
          status: "failed_recoverable",
          createdAtMs: Number(ctx.at || Date.now()),
          updatedAtMs: Date.now(),
        });
      }
    }
    saveRecoverableSubmissions(list, ctx.partition);
  }

  function getRecoverableSubmissions(scopeKey) {
    const filter = scopeKey ? String(scopeKey) : "";
    const activeNode = getActiveTargetNodeId();
    return pruneStaleStagedRecoverableSubmissions()
      .filter((x) => {
        if (filter && x.scopeKey !== filter) return false;
        if (String(x.nodeId || "") !== activeNode) return false;
        return true;
      })
      .map((x) => ({
        ...x,
        attachments: Array.isArray(x.attachments) ? cloneAttachmentsList(x.attachments) : [],
      }));
  }

  function restoreFailedSubmission(clientMsgId) {
    const partition = draftPartition();
    const rec = loadRecoverableSubmissions(partition).find(x => x.clientMsgId === clientMsgId);
    if (rec?.status === "in_flight" && rec.targetCid) {
      return checkSubmissionReceipt(rec, partition).then(state => {
        if (partition !== draftPartition() || state === "delivered" || state === "in_flight") return false;
        return restoreSubmissionCopy(clientMsgId, rec.updatedAtMs);
      });
    }
    return restoreSubmissionCopy(clientMsgId);
  }

  function restoreSubmissionCopy(clientMsgId, checkedAt) {
    const id = String(clientMsgId || "").trim();
    if (!id) return false;
    const list = loadRecoverableSubmissions();
    const idx = list.findIndex((x) => x.clientMsgId === id);
    if (idx < 0) return false;
    const entry = list[idx];
    if (checkedAt !== undefined && entry.updatedAtMs !== checkedAt) return false;
    const partition = draftPartition();
    if (String(entry.nodeId || "") !== getActiveTargetNodeId()) return false;
    const sk = String(entry.scopeKey || getActiveEffectiveScopeKey() || "").trim();
    if (!sk) return false;
    const st = getScopeState(sk);
    const restoredText = String(entry.text || "");
    const restoredAtts = Array.isArray(entry.attachments) ? normalizeAttachmentList(entry.attachments) : [];
    if (restoredText.trim() === "" && restoredAtts.length === 0) return false;

    // A recovered submission replaces the composer only once the displaced
    // edit has an independent, durable copy. Do not merge its files into A.
    const live = sk === getActiveEffectiveScopeKey() ? readLiveEditorSnapshot() : null;
    const currentText = String((live && live.text) || st.text || "");
    const currentAtts = cloneAttachmentsList(st.attachments || []);
    if (!st.deleted && (currentText.trim() || currentAtts.length) &&
        (currentText !== restoredText || attachmentsSignature(currentAtts) !== attachmentsSignature(restoredAtts))) {
      const backup = {
        clientMsgId: newSubmitId(), scopeKey: sk, nodeId: getActiveTargetNodeId(),
        targetCid: sk.startsWith("conv:") ? sk.slice(5) : "", writerId: WRITER_ID,
        baseRev: st.rev, text: currentText, attachments: currentAtts,
        editorStateJson: (live && live.editorStateJson) || st.editorStateJson,
        status: "failed_recoverable", createdAtMs: Date.now(), updatedAtMs: Date.now(),
      };
      if (list.length >= MAX_RECOVERABLE_SENDS || !saveRecoverableSubmissions([...list, backup])) {
        showDraftToast(IS_EN ? "Could not save the current draft" : "无法保留当前草稿", true);
        return false;
      }
    }
    st.deleted = false;
    st.deletedReason = "";
    st.text = restoredText;
    st.editorStateJson = isValidLexicalEditorState(entry.editorStateJson)
      ? entry.editorStateJson
      : buildLexicalEditorStateFromText(st.text);
    st.attachments = restoredAtts;
    st.removedAttachmentIds = currentAtts.map(a => a.attachmentId).filter(id => !restoredAtts.some(a => a.attachmentId === id));
    st.editVersion = Number(st.editVersion || 0) + 1;
    st.dirty = true;

    const lk = mapScopeKeyToLocalKey(sk) || (sk === getActiveEffectiveScopeKey() ? getActiveLocalKey() : null);
    if (lk) {
      writeLocalDraftEntry(lk, { editorStateJson: st.editorStateJson, media: [] });
    }
    writeLocalPersistedAttachments(sk, st.attachments);

    if (sk === getActiveEffectiveScopeKey()) {
      applyTextToLiveEditor(st.text, { editorStateJson: st.editorStateJson, userInitiated: true, keepFocus: true });
    }
    renderAllUI();

    const restoreVersion = st.editVersion;
    const seenRev = st.rev;
    Promise.resolve(flushScopeNow(sk, { keepalive: false, requireSavedDraft: true })).then((saved) => {
      if (partition === draftPartition() && saved && !saved.deleted && saved.scopeKey === sk &&
          String(saved.nodeId || "") === getActiveTargetNodeId() &&
          st.editVersion === restoreVersion && Number(saved.rev) > Number(seenRev) &&
          saved.text === restoredText && attachmentsSignature(saved.attachments) === attachmentsSignature(restoredAtts)) {
        removeRecoverableSubmissionById(id);
        renderAllUI();
      }
    }).catch(() => {});
    return true;
  }

  function enqueueScopeNetworkOp(scopeKey, taskFn, opOpts = {}) {
    if (!scopeKey) {
      try {
        return Promise.resolve(taskFn());
      } catch (err) {
        return Promise.reject(err);
      }
    }
    const kind = (opOpts && opOpts.kind) || "put";
    const immediateKeepalive = Boolean(opOpts && opOpts.immediateKeepalive);
    const prev = scopeOpQueues.get(scopeKey);
    const prevKind = scopeOpQueueKinds.get(scopeKey);
    let next;
    if (!prev || (immediateKeepalive && prevKind === "put")) {
      try {
        next = Promise.resolve(taskFn());
      } catch (err) {
        next = Promise.reject(err);
      }
    } else {
      next = prev.then(taskFn, taskFn);
    }
    const tracked = next.finally(() => {
      if (scopeOpQueues.get(scopeKey) === tracked) {
        scopeOpQueues.delete(scopeKey);
        scopeOpQueueKinds.delete(scopeKey);
      }
    });
    scopeOpQueues.set(scopeKey, tracked);
    scopeOpQueueKinds.set(scopeKey, kind);
    return tracked;
  }

  function isScopeAwaitingSendConfirmation(scopeKey, nowMs = Date.now()) {
    if (!scopeKey) return false;
    if ((inFlightHttpSendsByScope.get(scopeKey) || 0) > 0) return true;
    if ((pendingWsSendByScope.get(scopeKey) || 0) > nowMs) return true;
    if (pendingSubmitIntent && nowMs <= pendingSubmitIntent.until &&
        Array.isArray(pendingSubmitIntent.scopes) && pendingSubmitIntent.scopes.includes(scopeKey)) {
      const curVer = Number((scopeStates.get(scopeKey) && scopeStates.get(scopeKey).editVersion) || 0);
      const frozenVer = Number((pendingSubmitIntent.editVersionByScope && pendingSubmitIntent.editVersionByScope[scopeKey]) || 0);
      if (curVer === frozenVer) return true;
    }
    return false;
  }

  const SEND_TRIGGER_SELECTOR = [
    '[data-testid="send-button"]',
    '[data-testid="chat-composer-send-wrapper"] button',
    'button.agy-send-button',
    '.agy-send-button',
    '[data-testid="chat-composer-stop-and-send"]',
    'button.agy-stop-and-send-button',
    '.agy-stop-and-send-button',
    '[data-testid="voice-dock-send"]'
  ].join(", ");

  function normalizeSubmitText(s) {
    return String(s == null ? "" : s).replace(/\r\n/g, "\n").replace(/\s+/g, " ").trim();
  }

  function abortInFlightPuts(scopeKey) {
    if (!scopeKey) return;
    invalidatedPutSeqByScope.set(scopeKey, ++globalClientSeq);
    if (scopeOpQueueKinds.get(scopeKey) === "put") {
      scopeOpQueues.delete(scopeKey);
      scopeOpQueueKinds.delete(scopeKey);
    }
    const set = inFlightPutsByScope.get(scopeKey);
    if (!set || set.size === 0) return;
    for (const item of Array.from(set)) {
      if (item && item.controller && typeof item.controller.abort === "function") {
        try { item.controller.abort(); } catch (_) {}
      }
    }
    set.clear();
  }

  function isScopeSubmitSuppressed(scopeKey, candidateText) {
    if (!scopeKey) return false;
    const now = Date.now();
    if (pendingSendButtonPress && now <= pendingSendButtonPress.until && pendingSendButtonPress.scopes.includes(scopeKey)) {
      if (candidateText === undefined) return true;
      const candNorm = normalizeSubmitText(candidateText);
      if (!candNorm || candNorm === pendingSendButtonPress.normText) return true;
    }
    const sup = submitSuppressionByScope.get(scopeKey);
    if (!sup) return false;
    if (now > sup.until) {
      submitSuppressionByScope.delete(scopeKey);
      return false;
    }
    if (candidateText === undefined) return true;
    const candNorm = normalizeSubmitText(candidateText);
    if (candNorm === "") return true;
    if (candNorm === sup.normText || sha256TextPrefix(String(candidateText).replace(/\r\n/g, "\n")) === sup.textHash) {
      return true;
    }
    // User started typing genuinely different non-empty text after submission -> lift suppression.
    submitSuppressionByScope.delete(scopeKey);
    return false;
  }

  function isNewComposerScope(sk) {
    return sk === "new:home" || (typeof sk === "string" && sk.startsWith("new:project:"));
  }

  function pruneRecentNewToConv(now = Date.now()) {
    for (const [k, v] of recentNewToConvByConv.entries()) {
      if (!v || (now - v.at) > RECENT_NEW_TO_CONV_TTL_MS) {
        recentNewToConvByConv.delete(k);
      }
    }
  }

  function consumeRecentNewSourceForConv(convScope) {
    if (typeof convScope !== "string" || !convScope.startsWith("conv:")) return null;
    const now = Date.now();
    pruneRecentNewToConv(now);
    const entry = recentNewToConvByConv.get(convScope);
    if (!entry) return null;
    // Anti-false-positive guard: if user manually navigated to an existing old conversation (not a
    // submit transition) and typed a message there, NEVER clear the home draft.
    if (!entry.submitted && userEditedCurrentRoute) {
      recentNewToConvByConv.delete(convScope);
      return null;
    }
    recentNewToConvByConv.delete(convScope);
    if (entry.sourceScope) {
      cancelPushScope(entry.sourceScope);
      abortInFlightPuts(entry.sourceScope);
    }
    return entry;
  }
  const attachedLexicalEditors = typeof WeakSet !== "undefined" ? new WeakSet() : null;
  let trackedNativeAttachments = []; // [{ el, attId, scopeKey, comp }]
  let suppressNativeRemovalSync = false;
  const DRAFT_TOAST_DURATION_MS = 3000;
  const DRAFT_TOAST_EXIT_MS = 180;
  let uploadingCount = 0;
  let uploadErrorMsg = "";
  let uploadToastIsError = true;
  let uploadErrorTimer = null;
  let uploadToastExitTimer = null;
  let inboxPopoverOpen = false;
  let lightboxAtt = null;
  let routeStorageGraceUntil = 0;
  let userEditedCurrentRoute = false;
  let initialBootPullDone = false;
  let activeRouteEpoch = 1;
  let lastRealUserInputAt = 0;
  let lastRealUserInputEpoch = 0;
  let staleRouteResidual = null; // { fromScope, toScope, text, textHash, epoch, at }
  const reconciledRenderedRevByScope = new Map(); // scopeKey -> rev
  let routeHydrationTimers = [];
  let lastLiveEditorSnap = null; // { scopeKey, text, editorStateJson, at }

  function hasRecentRealUserInput(windowMs = 2000) {
    return (
      lastRealUserInputAt > 0 &&
      lastRealUserInputEpoch === activeRouteEpoch &&
      (Date.now() - lastRealUserInputAt) <= windowMs
    );
  }

  function markRealUserInput() {
    lastRealUserInputAt = Date.now();
    lastRealUserInputEpoch = activeRouteEpoch;
    staleRouteResidual = null;
  }

  function isStaleRouteResidualText(scopeKey, candidateText) {
    if (!staleRouteResidual || !scopeKey || staleRouteResidual.fromScope === scopeKey) return false;
    if (userEditedCurrentRoute || hasRecentRealUserInput()) return false;
    const txt = String(candidateText == null ? "" : candidateText);
    if (txt.trim() === "") return false;
    return sha256TextPrefix(txt) === staleRouteResidual.textHash;
  }

  function normalizeRenderedUserMsgText(raw) {
    return String(raw == null ? "" : raw)
      .replace(/\r\n/g, "\n")
      .replace(/\u200b/g, "")
      .replace(/[ \t]+/g, " ")
      .trim();
  }

  function countRenderedUserMessageNodes() {
    try {
      if (!document || typeof document.querySelectorAll !== "function") return 0;
      const outer = document.querySelectorAll('[data-testid="user-message"], [data-testid="user-input-step"]');
      if (outer && outer.length > 0) return outer.length;
      const fallback = document.querySelectorAll('.agy-user-bubble, [data-testid="user-message-bubble"], [data-bubble-side="user"]');
      return fallback ? fallback.length : 0;
    } catch (_) {
      return 0;
    }
  }

  function findMatchingRenderedUserMessageForDraft(scopeKey, draftText, draftAtts = []) {
    if (typeof scopeKey !== "string" || !scopeKey.startsWith("conv:") || scopeKey !== getActiveEffectiveScopeKey()) {
      return false;
    }
    const normWant = normalizeRenderedUserMsgText(draftText);
    if (!normWant) return false;
    const wantClean = normWant.replace(/^(?:[@/][^\s]+\s+)+/, "").trim();
    const wantAttCount = Array.isArray(draftAtts) ? draftAtts.length : 0;
    const matchesMsgText = (node) => {
      if (!node) return false;
      const raw = String((node.innerText !== undefined ? node.innerText : node.textContent) || "");
      const norm = normalizeRenderedUserMsgText(raw);
      if (!norm) return false;
      return norm === normWant || (wantClean.length > 0 && norm === wantClean);
    };
    try {
      if (!document || typeof document.querySelectorAll !== "function") return false;
      let rawNodes = document.querySelectorAll('[data-testid="user-message"], [data-testid="user-input-step"]');
      if (!rawNodes || rawNodes.length === 0) {
        rawNodes = document.querySelectorAll(
          '[data-testid="user-message-bubble"], .agy-user-bubble, .agy-user-bubble-frame, [data-bubble-side="user"]'
        );
      }
      if (!rawNodes || rawNodes.length === 0) return false;

      const uniqueRoots = [];
      const seenRoots = new Set();
      for (let i = 0; i < rawNodes.length; i++) {
        const n = rawNodes[i];
        if (!n || isInsideComposer(n)) continue;
        if (typeof n.closest === "function" && n.closest('[data-mgy-drafts-ui="1"], [data-mgy-ai-ui="1"]')) continue;
        const stepOuter = (typeof n.closest === "function" && n.closest('[data-testid="user-input-step"]')) || null;
        const msgOuter = (typeof n.closest === "function" && n.closest('[data-testid="user-message"]')) || null;
        const root = stepOuter || msgOuter || n;
        if (seenRoots.has(root)) continue;
        seenRoots.add(root);
        uniqueRoots.push(root);
      }
      if (uniqueRoots.length === 0) return false;

      const startIdx = Math.max(0, uniqueRoots.length - 12);
      for (let i = uniqueRoots.length - 1; i >= startIdx; i--) {
        const stepRoot = uniqueRoots[i];
        let textMatched = matchesMsgText(stepRoot);
        if (!textMatched && typeof stepRoot.querySelectorAll === "function") {
          const innerBubbles = stepRoot.querySelectorAll(
            '[data-testid="user-message-bubble"], .agy-user-bubble, [data-bubble-side="user"]'
          );
          for (let b = 0; innerBubbles && b < innerBubbles.length; b++) {
            if (matchesMsgText(innerBubbles[b])) {
              textMatched = true;
              break;
            }
          }
        }
        if (!textMatched) continue;
        if (wantAttCount > 0) {
          if (typeof stepRoot.querySelectorAll === "function") {
            const mediaNodeList = stepRoot.querySelectorAll(
              'img, [data-testid*="attachment"], [data-testid="user-message-media-scroll"] > button, [data-testid="user-message-media-scroll"] > div'
            );
            const rawMedia = mediaNodeList ? Array.from(mediaNodeList) : [];
            const distinctMedia = rawMedia.filter(
              (node, idx) =>
                node &&
                !rawMedia.some(
                  (other, oIdx) => oIdx !== idx && other && typeof other.contains === "function" && other.contains(node)
                )
            );
            if (distinctMedia.length < wantAttCount) {
              continue;
            }
          }
        }
        return true;
      }
    } catch (_) {}
    return false;
  }

  function nowServerMs() {
    return typeof window.__mgyServerNow === "function" ? window.__mgyServerNow() : Date.now();
  }

  function markQueuedEditIntent(scopeKey, text) {
    if (!scopeKey) return;
    const st = getScopeState(scopeKey);
    const now = Date.now();
    submitSuppressionByScope.delete(scopeKey);
    if (pendingSendButtonPress && pendingSendButtonPress.scopes.includes(scopeKey)) {
      pendingSendButtonPress = null;
    }
    queuedEditGuardByScope.set(scopeKey, {
      at: now,
      serverAt: nowServerMs(),
      textHash: text ? sha256TextPrefix(text) : "",
      baselineRev: Number(st.rev || 0),
    });
    pendingWsSendByScope.delete(scopeKey);
    pendingLiveApplyByScope.delete(scopeKey);
    markRealUserInput();
    userEditedCurrentRoute = true;
  }

  function getActiveQueuedEditGuard(scopeKey) {
    if (!scopeKey) return null;
    const g = queuedEditGuardByScope.get(scopeKey);
    if (!g) return null;
    if ((Date.now() - g.at) > QUEUED_EDIT_GUARD_TTL_MS) {
      queuedEditGuardByScope.delete(scopeKey);
      return null;
    }
    return g;
  }

  function clearQueuedEditGuard(scopeKey) {
    if (!scopeKey) return;
    queuedEditGuardByScope.delete(scopeKey);
  }

  function isInRouteStorageGrace() {
    return Date.now() < routeStorageGraceUntil;
  }

  function clearRouteHydrationTimers() {
    for (const id of routeHydrationTimers) clearTimeout(id);
    routeHydrationTimers = [];
  }

  function getScopeState(scopeKey) {
    let st = scopeStates.get(scopeKey);
    if (!st) {
      const saved = persistedRevs[scopeKey] || {};
      st = {
        scopeKey,
        rev: Number(saved.rev || 0) || 0,
        globalRev: Number(saved.globalRev || 0) || 0,
        editVersion: 0,
        serverDraft: null,
        text: "",
        editorStateJson: null,
        richText: null,
        attachments: [],
        removedAttachmentIds: [],
        dirty: false,
        lastSyncedTextHash: String(saved.textHash || ""),
        lastSyncedAttSig: String(saved.attSig || ""),
        conflict: null,
        deleted: Boolean(saved.deleted),
        deletedReason: String(saved.deletedReason || ""),
        updatedAtMs: Number(saved.updatedAtMs || 0) || 0,
      };
      scopeStates.set(scopeKey, st);
    }
    return st;
  }

  function recordSyncedMeta(st, draft) {
    if (!st || !draft) return;
    st.rev = Math.max(st.rev, Number(draft.rev || 0));
    st.globalRev = Math.max(st.globalRev, Number(draft.globalRev || 0));
    st.serverDraft = draft;
    st.deleted = !!draft.deleted;
    st.deletedReason = String(draft.deletedReason || "");
    st.updatedAtMs = Number(draft.updatedAtMs || Date.now());
    st.lastSyncedTextHash = draft.deleted ? sha256TextPrefix("") : (draft.textHash || sha256TextPrefix(draft.text || ""));
    st.lastSyncedAttSig = draft.deleted ? "" : attachmentsSignature(draft.attachments || []);
    // Note: NEVER advance lastGlobalRev here! lastGlobalRev is strictly a full/incremental list watermark
    // updated only when GET /gateway/drafts (list) succeeds so single-scope ops never skip concurrent drafts.
    const prevSaved = persistedRevs[st.scopeKey] || {};
    persistedRevs[st.scopeKey] = {
      rev: st.rev,
      globalRev: st.globalRev,
      textHash: st.lastSyncedTextHash,
      attSig: st.lastSyncedAttSig,
      updatedAtMs: st.updatedAtMs,
      deleted: st.deleted,
      deletedReason: st.deletedReason,
      submittedTextHash: st.deleted ? (prevSaved.submittedTextHash || "") : "",
    };
    savePersistedMeta();
  }

  function getActiveEffectiveScopeKey() {
    const lk = getActiveLocalKey();
    const resumed = resumedScopeByLocalKey.get(lk);
    if (resumed) return resumed;
    return mapLocalKeyToScopeKey(lk);
  }

  // ---- Composer DOM Helpers & Focus Protection ----

  function findComposerContainer() {
    return (
      document.getElementById("antigravity.agentSidePanelInputBox") ||
      document.querySelector('[data-testid="agent-input-box"]') ||
      document.querySelector('[data-testid="chat-composer"]') ||
      document.querySelector('.surface-composer')
    );
  }

  function findComposerEditable() {
    const comp = findComposerContainer();
    if (comp) {
      const inner = comp.querySelector('[contenteditable="true"], textarea');
      if (inner) return inner;
    }
    return document.querySelector('[data-lexical-editor="true"]');
  }

  function isEditableElement(el) {
    if (!el || el.nodeType !== 1) return false;
    const tag = el.tagName;
    if (tag === "INPUT" || tag === "TEXTAREA" || tag === "SELECT") return true;
    return !!el.isContentEditable;
  }

  function isComposerFocused() {
    const ed = findComposerEditable();
    if (!ed) return false;
    const active = document.activeElement;
    return !!active && (active === ed || ed.contains(active));
  }

  function readLiveEditorSnapshot() {
    const ed = findComposerEditable();
    if (!ed) return null;
    if (ed.tagName === "TEXTAREA") {
      const text = String(ed.value || "").replace(/\r\n/g, "\n");
      return {
        text,
        editorStateJson: buildLexicalEditorStateFromText(text),
      };
    }
    const lex = ed.__lexicalEditor;
    if (lex && typeof lex.getEditorState === "function") {
      try {
        const es = lex.getEditorState();
        if (es && typeof es.toJSON === "function") {
          const jsonObj = es.toJSON();
          if (isValidLexicalEditorState(jsonObj)) {
            return {
              text: extractPlainTextFromLexical(jsonObj),
              editorStateJson: jsonObj,
            };
          }
        }
      } catch (_) {}
    }
    const text = String(ed.innerText || ed.textContent || "").replace(/\r\n/g, "\n").replace(/\n$/, "");
    return {
      text,
      editorStateJson: buildLexicalEditorStateFromText(text),
    };
  }

  let applyingLiveEditorSeq = 0;
  const lastAppliedToEditorByScope = new Map(); // scopeKey -> { text, at }

  function getNormalizedEditorText(ed) {
    if (!ed) return "";
    if (ed.tagName === "TEXTAREA") return String(ed.value || "").replace(/\r\n/g, "\n");
    const lex = ed.__lexicalEditor;
    if (lex && typeof lex.getEditorState === "function") {
      try {
        const es = lex.getEditorState();
        if (es && typeof es.toJSON === "function") {
          const jsonObj = es.toJSON();
          if (isValidLexicalEditorState(jsonObj)) {
            return extractPlainTextFromLexical(jsonObj);
          }
        }
      } catch (_) {}
    }
    return String(ed.innerText || ed.textContent || "").replace(/\r\n/g, "\n").replace(/\u200b/g, "").replace(/\n$/, "");
  }

  function clearLexicalRootViaApi(lex) {
    if (!lex || typeof lex.update !== "function" || typeof lex.getEditorState !== "function") return false;
    let cleared = false;
    try {
      lex.update(() => {
        const es = lex.getEditorState();
        const nodeMap = es && es._nodeMap;
        const root = nodeMap && typeof nodeMap.get === "function" ? nodeMap.get("root") : null;
        if (!root) return;
        if (typeof root.clear === "function") {
          root.clear();
          if (typeof root.select === "function") {
            try { root.select(); } catch (_) {}
          }
          cleared = true;
        } else if (typeof root.getChildren === "function") {
          const children = root.getChildren();
          if (Array.isArray(children)) {
            for (let i = children.length - 1; i >= 0; i--) {
              if (children[i] && typeof children[i].remove === "function") {
                children[i].remove();
              }
            }
            if (typeof root.select === "function") {
              try { root.select(); } catch (_) {}
            }
            cleared = true;
          }
        }
      }, { discrete: true, tag: "mgy-draft-sync" });
    } catch (_) {
      return false;
    }
    return cleared;
  }

  function selectAllInsideLexical(ed) {
    if (!ed) return false;
    try { ed.focus({ preventScroll: true }); } catch (_) { try { ed.focus(); } catch (__) {} }
    const sel = typeof window.getSelection === "function" ? window.getSelection() : null;
    if (!sel) return false;

    let firstText = null;
    let lastText = null;
    try {
      if (typeof document.createTreeWalker === "function" && typeof NodeFilter !== "undefined") {
        const walker = document.createTreeWalker(ed, NodeFilter.SHOW_TEXT);
        let n = walker.nextNode();
        while (n) {
          if (n.nodeValue && n.nodeValue.length > 0) {
            if (!firstText) firstText = n;
            lastText = n;
          }
          n = walker.nextNode();
        }
      }
    } catch (_) {}

    try {
      const range = document.createRange();
      if (firstText && lastText) {
        range.setStart(firstText, 0);
        range.setEnd(lastText, lastText.nodeValue.length);
      } else {
        range.selectNodeContents(ed);
      }
      sel.removeAllRanges();
      sel.addRange(range);
    } catch (_) {}
    try { document.execCommand("selectAll", false); } catch (_) {}
    return true;
  }

  function clearLiveEditorContent(ed) {
    if (!ed) return false;
    try { ed.focus({ preventScroll: true }); } catch (_) { try { ed.focus(); } catch (__) {} }
    const lex = ed.__lexicalEditor;
    if (lex) {
      clearLexicalRootViaApi(lex);
      if (getNormalizedEditorText(ed).length === 0) return true;
      // Fallback: dispatch Lexical's registered CLEAR_EDITOR_COMMAND if exposed
      try {
        if (lex._commands && typeof lex._commands.keys === "function" && typeof lex.dispatchCommand === "function") {
          for (const cmd of lex._commands.keys()) {
            if (cmd && typeof cmd === "object" && String(cmd.type || "").toUpperCase() === "CLEAR_EDITOR_COMMAND") {
              lex.dispatchCommand(cmd, undefined);
              break;
            }
          }
        }
      } catch (_) {}
      if (getNormalizedEditorText(ed).length === 0) return true;
    }

    // Select all text nodes inside Lexical (not root div) and trigger delete
    selectAllInsideLexical(ed);
    try {
      if (typeof InputEvent !== "undefined") {
        ed.dispatchEvent(new InputEvent("beforeinput", {
          inputType: "deleteContentBackward",
          bubbles: true,
          cancelable: true,
        }));
      }
    } catch (_) {}
    if (getNormalizedEditorText(ed).length === 0) return true;

    selectAllInsideLexical(ed);
    try { document.execCommand("delete", false); } catch (_) {}
    if (getNormalizedEditorText(ed).length === 0) return true;

    selectAllInsideLexical(ed);
    try {
      if (typeof KeyboardEvent !== "undefined") {
        ed.dispatchEvent(new KeyboardEvent("keydown", {
          key: "Backspace",
          code: "Backspace",
          keyCode: 8,
          bubbles: true,
          cancelable: true,
        }));
      }
      document.execCommand("delete", false);
    } catch (_) {}
    return getNormalizedEditorText(ed).length === 0;
  }

  function applyTextToLiveEditor(targetText, opts = {}) {
    const ed = findComposerEditable();
    if (!ed) return false;
    const desired = String(targetText == null ? "" : targetText).replace(/\r\n/g, "\n");
    const curSnap = readLiveEditorSnapshot();
    if (curSnap && curSnap.text === desired) {
      if (opts.keepFocus) {
        try { ed.focus({ preventScroll: true }); } catch (_) { try { ed.focus(); } catch (__) {} }
      }
      return true;
    }

    const activeScope = getActiveEffectiveScopeKey();
    const recent = activeScope ? lastAppliedToEditorByScope.get(activeScope) : null;
    if (!opts.userInitiated && recent && recent.text === desired && (Date.now() - recent.at) < 450) {
      return true;
    }

    const prevActive = document.activeElement;
    const wasFocused = !!prevActive && (prevActive === ed || ed.contains(prevActive));
    // Never steal focus away from another active input/search box unless forced by an explicit user click.
    if (!opts.userInitiated && !wasFocused && prevActive && prevActive !== document.body && prevActive !== document.documentElement && isEditableElement(prevActive)) {
      pendingLiveApplyByScope.set(activeScope, { text: desired });
      return false;
    }

    if (activeScope) {
      lastAppliedToEditorByScope.set(activeScope, { text: desired, at: Date.now() });
    }
    ++applyingLiveEditorSeq;
    isProgrammaticHydrating = true;
    try {
      if (ed.tagName === "TEXTAREA") {
        const setter = Object.getOwnPropertyDescriptor(HTMLTextAreaElement.prototype, "value")?.set;
        if (setter) setter.call(ed, desired);
        else ed.value = desired;
        ed.dispatchEvent(new Event("input", { bubbles: true }));
        return true;
      }

      // Preferred path: replace the entire Lexical EditorState atomically via parseEditorState/setEditorState
      // when available on the host Lexical build.
      const lex = ed.__lexicalEditor;
      if (lex && typeof lex.parseEditorState === "function" && typeof lex.setEditorState === "function") {
        try {
          const stateObj = isValidLexicalEditorState(opts.editorStateJson)
            ? opts.editorStateJson
            : buildLexicalEditorStateFromText(desired);
          const parsed = lex.parseEditorState(stateObj);
          lex.setEditorState(parsed, { tag: "mgy-draft-sync" });
          if (opts.keepFocus) {
            try { ed.focus({ preventScroll: true }); } catch (_) {}
          }
          return true;
        } catch (_) {}
      }

      try { ed.focus({ preventScroll: true }); } catch (_) { try { ed.focus(); } catch (__) {} }

      if (desired.length === 0) {
        clearLiveEditorContent(ed);
      } else {
        // Always clear existing content FIRST and verify emptiness before inserting replacement text
        // so "Use Remote", "Merge Both", and Inbox Load never append onto or duplicate existing text!
        if (getNormalizedEditorText(ed).length > 0) {
          clearLiveEditorContent(ed);
        }
        const remaining = getNormalizedEditorText(ed);
        if (remaining.length > 0) {
          // If clearing did not commit synchronously, keep full text-node selection so insert replaces it.
          selectAllInsideLexical(ed);
        } else {
          // Place collapsed caret cleanly at start of editor/paragraph before inserting
          try {
            const sel = typeof window.getSelection === "function" ? window.getSelection() : null;
            if (sel) {
              const targetNode = ed.firstElementChild || ed;
              const range = document.createRange();
              range.setStart(targetNode, 0);
              range.collapse(true);
              sel.removeAllRanges();
              sel.addRange(range);
            }
          } catch (_) {}
        }

        if (desired.includes("\n") && typeof DataTransfer !== "undefined" && typeof ClipboardEvent !== "undefined") {
          // Multi-line insert: single paste event (never chain with execCommand to avoid duplication!)
          try {
            const dt = new DataTransfer();
            dt.setData("text/plain", desired);
            ed.dispatchEvent(new ClipboardEvent("paste", {
              clipboardData: dt,
              bubbles: true,
              cancelable: true,
            }));
          } catch (_) {}
        } else {
          // Single-line insert: single insertText command. Observe whether browser emitted beforeinput
          // (Lexical intercepts beforeinput with preventDefault() and schedules async state updates,
          // causing execCommand to return false even though Lexical ALREADY queued the insert!).
          let sawBeforeInput = false;
          const onBeforeInput = () => { sawBeforeInput = true; };
          if (typeof ed.addEventListener === "function") {
            ed.addEventListener("beforeinput", onBeforeInput, true);
          }
          let ok = false;
          try {
            ok = Boolean(document.execCommand("insertText", false, desired));
          } catch (_) {
          } finally {
            if (typeof ed.removeEventListener === "function") {
              ed.removeEventListener("beforeinput", onBeforeInput, true);
            }
          }
          if (!ok && !sawBeforeInput && getNormalizedEditorText(ed).length === 0 && typeof InputEvent !== "undefined") {
            try {
              ed.dispatchEvent(new InputEvent("beforeinput", {
                inputType: "insertText",
                data: desired,
                bubbles: true,
                cancelable: true,
              }));
            } catch (_) {}
          }
        }
      }

      if (!wasFocused && !opts.keepFocus) {
        try { ed.blur(); } catch (_) {}
        if (prevActive && prevActive !== ed && prevActive !== document.body && typeof prevActive.focus === "function") {
          try { prevActive.focus({ preventScroll: true }); } catch (_) {}
        }
      }
      return true;
    } catch (_) {
      return false;
    } finally {
      isProgrammaticHydrating = false;
    }
  }

  // ---- Eager Attachment Upload (POST /api/v1/attachments) ----

  function dismissDraftToast() {
    if (uploadErrorTimer) {
      clearTimeout(uploadErrorTimer);
      uploadErrorTimer = null;
    }
    if (uploadToastExitTimer) {
      clearTimeout(uploadToastExitTimer);
      uploadToastExitTimer = null;
    }
    const el = document.getElementById("mgy-draft-upload-err");
    if (!el || el.style.display === "none") {
      uploadErrorMsg = "";
      return;
    }
    el.classList.add("is-leaving");
    uploadToastExitTimer = setTimeout(() => {
      uploadToastExitTimer = null;
      uploadErrorMsg = "";
      const cur = document.getElementById("mgy-draft-upload-err");
      if (cur) {
        cur.classList.remove("is-leaving");
        cur.style.display = "none";
        cur.textContent = "";
      }
    }, DRAFT_TOAST_EXIT_MS);
  }

  function showDraftToast(message, isError = true) {
    const clean = String(message || "").trim();
    if (!clean) return;
    uploadErrorMsg = clean;
    uploadToastIsError = isError === true || isError === "error";
    if (uploadErrorTimer) {
      clearTimeout(uploadErrorTimer);
      uploadErrorTimer = null;
    }
    if (uploadToastExitTimer) {
      clearTimeout(uploadToastExitTimer);
      uploadToastExitTimer = null;
    }
    renderUploadErrorBanner();
    uploadErrorTimer = setTimeout(() => {
      uploadErrorTimer = null;
      dismissDraftToast();
    }, DRAFT_TOAST_DURATION_MS);
  }

  function showDraftUploadError(message) {
    showDraftToast(message, true);
  }

  function renderUploadErrorBanner() {
    let el = document.getElementById("mgy-draft-upload-err");
    if (!uploadErrorMsg) {
      if (el) {
        el.classList.remove("is-leaving");
        el.style.display = "none";
        el.textContent = "";
      }
      return;
    }
    ensureStyles();
    if (!el) {
      el = document.createElement("div");
      el.id = "mgy-draft-upload-err";
      el.setAttribute("data-mgy-ai-ui", "1");
      el.setAttribute("data-mgy-drafts-ui", "1");
    }
    if (!el.__mgyToastClickBound) {
      el.__mgyToastClickBound = true;
      el.addEventListener("click", (ev) => {
        if (ev && typeof ev.preventDefault === "function") ev.preventDefault();
        if (ev && typeof ev.stopPropagation === "function") ev.stopPropagation();
        dismissDraftToast();
      });
    }
    if (document.body && el.parentElement !== document.body) {
      document.body.appendChild(el);
    }
    el.setAttribute("role", uploadToastIsError ? "alert" : "status");
    el.classList.remove("is-success", "is-error", "is-leaving");
    el.classList.add("floating", uploadToastIsError ? "is-error" : "is-success");
    el.style.display = "flex";
    const iconSvg = uploadToastIsError ? ICONS.alert : (ICONS.check || ICONS.alert);
    el.innerHTML = `
      <span style="display:inline-flex;color:#FFFFFF;flex-shrink:0;">${iconSvg}</span>
      <span style="flex:1 1 auto;min-width:0;word-break:break-word;">${esc(uploadErrorMsg)}</span>
      <button type="button" class="mgy-dr-icon-btn" data-dr-err-close style="width:calc(20px * var(--app-font-scale, 1));height:calc(20px * var(--app-font-scale, 1));flex-shrink:0;color:#FFFFFF;" data-mgy-tip="${esc(T.close)}" aria-label="${esc(T.close)}">${ICONS.close}</button>
    `;
    const cls = el.querySelector("[data-dr-err-close]");
    if (cls) {
      cls.addEventListener("click", (ev) => {
        if (ev && typeof ev.preventDefault === "function") ev.preventDefault();
        if (ev && typeof ev.stopPropagation === "function") ev.stopPropagation();
        dismissDraftToast();
      });
    }
  }

  async function parseUploadErrorMessage(res, cleanName) {
    let detail = "";
    try {
      const ct = String((res.headers && typeof res.headers.get === "function" && res.headers.get("content-type")) || "").toLowerCase();
      if (ct.includes("application/json") && typeof res.json === "function") {
        const j = await res.json();
        if (j && typeof j === "object") {
          detail = String(j.message || j.error || "").trim();
        }
      } else if (typeof res.text === "function") {
        const raw = (await res.text()).trim();
        if (raw.startsWith("{")) {
          const j = JSON.parse(raw);
          detail = String((j && (j.message || j.error)) || "").trim();
        } else if (raw) {
          detail = raw.slice(0, 180);
        }
      } else if (typeof res.json === "function") {
        const j = await res.json();
        if (j && typeof j === "object") {
          detail = String(j.message || j.error || "").trim();
        }
      }
    } catch (_) {}
    if (!detail) {
      if (res.status === 413) detail = T.uploadErrTooLarge;
      else if (res.status === 507) detail = T.uploadErrStorageFull;
      else detail = T.uploadErrGeneric(res.status || "error");
    }
    return `${T.uploadErrPrefix} (${cleanName}): ${detail}`;
  }

  function rememberBoundedCache(map, key, value, maxEntries = 128) {
    if (!key || !value) return;
    if (map.has(key)) map.delete(key);
    else if (map.size >= maxEntries) {
      const oldest = map.keys().next().value;
      if (oldest !== undefined) map.delete(oldest);
    }
    map.set(key, value);
  }

  function buildFileQuickMetaKey(file) {
    if (!file || typeof file !== "object") return "";
    const name = String(file.name || "").trim();
    const size = Number(file.size || 0);
    const lastModified = Number(file.lastModified || 0);
    const mime = String(file.type || "").trim().toLowerCase();
    if (!name || !Number.isFinite(size) || size <= 0 || !Number.isFinite(lastModified) || lastModified <= 0) {
      return "";
    }
    return `meta:${name}|${size}|${lastModified}|${mime}`;
  }

  function hasPendingUploadsForScope(scopeKey) {
    const target = scopeKey ? String(scopeKey) : getActiveEffectiveScopeKey();
    if (!target) return false;
    for (const batch of activeAttachmentBatches.values()) {
      if (batch && !batch.canceled && batch.scopeKey === target) return true;
    }
    for (const entry of activeAttachmentUploads.values()) {
      if (!entry) continue;
      if (entry.consumers) {
        for (const c of entry.consumers) {
          if (c && !c.aborted && c.scopeKey === target) return true;
        }
      } else if (entry.scopeKey === target) {
        return true;
      }
    }
    return false;
  }

  function cancelAttachmentUpload(uploadId) {
    const id = String(uploadId || "").trim();
    if (!id) return false;
    const entry = activeAttachmentUploads.get(id);
    if (!entry) return false;
    activeAttachmentUploads.delete(id);
    if (entry.consumers) {
      for (const c of Array.from(entry.consumers)) {
        if (c && !c.aborted) {
          c.aborted = true;
          entry.consumers.delete(c);
          if (typeof c.finishNull === "function") {
            try { c.finishNull(); } catch (_) {}
          }
        }
      }
    }
    if (entry.cleanupCoalesce) {
      try { entry.cleanupCoalesce(); } catch (_) {}
    }
    if (entry.controller && typeof entry.controller.abort === "function") {
      try { entry.controller.abort(); } catch (_) {}
    }
    return true;
  }

  function cancelAllAttachmentUploads(scopeKey) {
    const filterScope = scopeKey ? String(scopeKey) : "";
    const batchesWithActiveEntry = new Set();
    const matchingUploadIds = new Set();
    for (const entry of activeAttachmentUploads.values()) {
      if (!entry) continue;
      if (entry.consumers) {
        for (const c of entry.consumers) {
          if (!c || c.aborted) continue;
          if (c.batchId) batchesWithActiveEntry.add(c.batchId);
          if (!filterScope || !c.scopeKey || c.scopeKey === filterScope) {
            matchingUploadIds.add(`${entry.id}::${c.id || ""}`);
          }
        }
      } else {
        if (entry.batchId) batchesWithActiveEntry.add(entry.batchId);
        if (!filterScope || !entry.scopeKey || entry.scopeKey === filterScope) {
          matchingUploadIds.add(entry.id);
        }
      }
    }
    let batchWithoutActiveUpload = 0;
    for (const batch of Array.from(activeAttachmentBatches.values())) {
      if (!batch) continue;
      if (filterScope && batch.scopeKey && batch.scopeKey !== filterScope) continue;
      batch.canceled = true;
      activeAttachmentBatches.delete(batch.id);
      if (!batchesWithActiveEntry.has(batch.id)) {
        batchWithoutActiveUpload++;
      }
      if (batch.controller && typeof batch.controller.abort === "function") {
        try { batch.controller.abort(); } catch (_) {}
      }
    }
    for (const entry of Array.from(activeAttachmentUploads.values())) {
      if (!entry) continue;
      if (entry.consumers) {
        if (!filterScope) {
          cancelAttachmentUpload(entry.id);
          continue;
        }
        for (const c of Array.from(entry.consumers)) {
          if (!c || c.aborted) continue;
          if (!c.scopeKey || c.scopeKey === filterScope) {
            if (typeof c.abort === "function") {
              c.abort();
            }
          }
        }
      } else {
        if (filterScope && entry.scopeKey && entry.scopeKey !== filterScope) continue;
        if (cancelAttachmentUpload(entry.id)) {
          matchingUploadIds.add(entry.id);
        }
      }
    }
    return matchingUploadIds.size + batchWithoutActiveUpload;
  }

  async function uploadFileAsAttachment(file, opts = {}) {
    if (!file || typeof file !== "object") return null;
    const fileSize = Number(file.size || 0);
    if (!Number.isFinite(fileSize) || fileSize <= 0) return null;
    if (opts && opts.signal && opts.signal.aborted) return null;

    const mimeType = String((opts && opts.mimeType) || file.type || "").trim() || "application/octet-stream";
    const cleanName = String((opts && opts.filename) || file.name || "").trim() ||
      `pasted-${Date.now().toString(36)}.${extFromMime(mimeType)}`;
    const uploadNode = String(opts.nodeId || getActiveTargetNodeId());
    const nodePartKey = draftPartition(uploadNode);
    const coalesceKey = `${nodePartKey}::${cleanName}::${mimeType}`;

    let perFileMap = uploadingByFileObj ? uploadingByFileObj.get(file) : null;
    let sharedTask = perFileMap ? perFileMap.get(coalesceKey) : null;

    if (!sharedTask) {
      const uploadId = `up-${++attachmentUploadSeq}-${Date.now().toString(36)}`;
      const controller = typeof AbortController !== "undefined" ? new AbortController() : null;
      const scopeKey = String((opts && opts.scopeKey) || "");
      const batchId = String((opts && opts.batchId) || "");
      const cleanupCoalesce = () => {
        if (perFileMap && perFileMap.get(coalesceKey) === sharedTask) {
          perFileMap.delete(coalesceKey);
        }
      };

      sharedTask = {
        uploadId,
        controller,
        scopeKey,
        batchId,
        consumers: new Set(),
        rawPromise: null,
      };
      if (uploadingByFileObj) {
        if (!perFileMap) {
          perFileMap = new Map();
          uploadingByFileObj.set(file, perFileMap);
        }
        perFileMap.set(coalesceKey, sharedTask);
      }

      let bodyRef = file;
      activeAttachmentUploads.set(uploadId, {
        id: uploadId,
        controller,
        scopeKey,
        batchId,
        consumers: sharedTask.consumers,
        cleanupCoalesce,
      });

      sharedTask.rawPromise = (async () => {
        uploadingCount++;
        renderAttachmentsBar();
        try {
          const fetchOpts = {
            method: "POST",
            credentials: "same-origin",
            headers: {
              "X-File-Name": encodeURIComponent(cleanName),
              "Content-Type": mimeType,
            },
            body: bodyRef,
          };
          if (controller && controller.signal) {
            fetchOpts.signal = controller.signal;
          }
          bodyRef = null;
          const res = await nativeFetch(ATTACHMENTS_ENDPOINT, fetchOpts);
          if (controller && controller.signal && controller.signal.aborted) {
            return null;
          }
          if (!res.ok) {
            const msg = await parseUploadErrorMessage(res, cleanName);
            showDraftUploadError(msg);
            return null;
          }
          const data = await res.json();
          if (controller && controller.signal && controller.signal.aborted) {
            return null;
          }
          if (!data || !data.id) {
            showDraftUploadError(`${T.uploadErrPrefix} (${cleanName}): ${T.uploadErrGeneric("invalid")}`);
            return null;
          }
          const isImg = String(data.mime || mimeType || "").toLowerCase().startsWith("image/") || data.kind === "image";
          const descriptor = {
            attachmentId: String(data.id).toLowerCase(),
            nodeId: uploadNode,
            kind: isImg ? "image" : (String(data.kind || "").toLowerCase() || "file"),
            filename: String(data.name || cleanName),
            mimeType: String(data.mime || mimeType || ""),
            sizeBytes: Number(data.size || fileSize) || fileSize,
            sha256: String(data.sha256 || "").toLowerCase(),
            gatewayPath: String(data.path || ""),
            estimatedTokens: Number(data.estimatedTokens || 0) || 0,
            addedAtMs: Date.now(),
            addedByDeviceId: DEVICE_ID,
          };
          if (descriptor.sha256) {
            rememberBoundedCache(uploadedBySha256, `${nodePartKey}::${descriptor.sha256}`, descriptor, 256);
          }
          return descriptor;
        } catch (err) {
          const wasAborted = Boolean(
            (controller && controller.signal && controller.signal.aborted) ||
            (err && (err.name === "AbortError" || err.code === 20))
          );
          if (!wasAborted) {
            showDraftUploadError(`${T.uploadErrPrefix} (${cleanName}): ${T.uploadErrGeneric("network")}`);
          }
          return null;
        } finally {
          bodyRef = null;
          cleanupCoalesce();
          activeAttachmentUploads.delete(uploadId);
          uploadingCount = Math.max(0, uploadingCount - 1);
          renderAttachmentsBar();
        }
      })();
    }

    const consumer = {
      id: `c-${++attachmentUploadSeq}`,
      aborted: false,
      scopeKey: String((opts && opts.scopeKey) || ""),
      batchId: String((opts && opts.batchId) || ""),
      abort: null,
      finishNull: null,
    };
    sharedTask.consumers.add(consumer);

    return new Promise((resolve) => {
      let settled = false;
      const finish = (val) => {
        if (settled) return;
        settled = true;
        resolve(val);
      };
      consumer.finishNull = () => finish(null);

      const onCallerAbort = () => {
        if (consumer.aborted) return;
        consumer.aborted = true;
        sharedTask.consumers.delete(consumer);
        finish(null);
        // Only abort the underlying upload if zero non-aborted callers remain waiting on this File
        if (sharedTask.consumers.size === 0) {
          cancelAttachmentUpload(sharedTask.uploadId);
        }
      };
      consumer.abort = onCallerAbort;

      if (opts && opts.signal) {
        if (opts.signal.aborted) {
          onCallerAbort();
          return;
        }
        if (typeof opts.signal.addEventListener === "function") {
          opts.signal.addEventListener("abort", onCallerAbort, { once: true });
        }
      }

      sharedTask.rawPromise.then(
        (desc) => {
          sharedTask.consumers.delete(consumer);
          if (opts && opts.signal && typeof opts.signal.removeEventListener === "function") {
            try { opts.signal.removeEventListener("abort", onCallerAbort); } catch (_) {}
          }
          if (consumer.aborted) {
            finish(null);
            return;
          }
          finish(desc ? { ...desc, addedAtMs: Date.now() } : null);
        },
        () => {
          sharedTask.consumers.delete(consumer);
          finish(null);
        }
      );
    });
  }

  async function uploadBytesAsAttachment(bytes, filename, mimeType, opts = {}) {
    if (!bytes || bytes.length === 0) return null;
    if (opts && opts.signal && opts.signal.aborted) return null;
    const sha = sha256Hex(bytes);
    const uploadNode = String(opts.nodeId || getActiveTargetNodeId());
    const nodePartKey = draftPartition(uploadNode);
    const cacheKey = `${nodePartKey}::${sha}`;
    if (uploadedBySha256.has(cacheKey)) {
      return { ...uploadedBySha256.get(cacheKey), addedAtMs: Date.now() };
    }
    const cleanName = String(filename || "").trim() || `attachment-${sha.slice(0, 8)}.${extFromMime(mimeType)}`;
    let sharedTask = uploadingBySha256.get(cacheKey);

    if (!sharedTask) {
      const uploadId = `up-${++attachmentUploadSeq}-${Date.now().toString(36)}`;
      const controller = typeof AbortController !== "undefined" ? new AbortController() : null;
      const scopeKey = String((opts && opts.scopeKey) || "");
      const batchId = String((opts && opts.batchId) || "");
      const cleanupCoalesce = () => {
        if (uploadingBySha256.get(cacheKey) === sharedTask) {
          uploadingBySha256.delete(cacheKey);
        }
      };

      sharedTask = {
        uploadId,
        controller,
        scopeKey,
        batchId,
        consumers: new Set(),
        rawPromise: null,
      };
      uploadingBySha256.set(cacheKey, sharedTask);
      activeAttachmentUploads.set(uploadId, {
        id: uploadId,
        controller,
        scopeKey,
        batchId,
        consumers: sharedTask.consumers,
        cleanupCoalesce,
      });

      sharedTask.rawPromise = (async () => {
        uploadingCount++;
        renderAttachmentsBar();
        try {
          const fetchOpts = {
            method: "POST",
            credentials: "same-origin",
            headers: {
              "X-File-Name": encodeURIComponent(cleanName),
              "Content-Type": mimeType || "application/octet-stream",
            },
            body: bytes,
          };
          if (controller && controller.signal) {
            fetchOpts.signal = controller.signal;
          }
          const res = await nativeFetch(ATTACHMENTS_ENDPOINT, fetchOpts);
          if (controller && controller.signal && controller.signal.aborted) {
            return null;
          }
          if (!res.ok) {
            const msg = await parseUploadErrorMessage(res, cleanName);
            showDraftUploadError(msg);
            return null;
          }
          const data = await res.json();
          if (controller && controller.signal && controller.signal.aborted) {
            return null;
          }
          if (!data || !data.id) {
            showDraftUploadError(`${T.uploadErrPrefix} (${cleanName}): ${T.uploadErrGeneric("invalid")}`);
            return null;
          }
          const isImg = String(data.mime || mimeType || "").toLowerCase().startsWith("image/") || data.kind === "image";
          const descriptor = {
            attachmentId: String(data.id).toLowerCase(),
            nodeId: uploadNode,
            kind: isImg ? "image" : (String(data.kind || "").toLowerCase() || "file"),
            filename: String(data.name || cleanName),
            mimeType: String(data.mime || mimeType || ""),
            sizeBytes: Number(data.size || bytes.length) || bytes.length,
            sha256: String(data.sha256 || sha).toLowerCase(),
            gatewayPath: String(data.path || ""),
            estimatedTokens: Number(data.estimatedTokens || 0) || 0,
            addedAtMs: Date.now(),
            addedByDeviceId: DEVICE_ID,
          };
          rememberBoundedCache(uploadedBySha256, cacheKey, descriptor, 256);
          if (descriptor.sha256 && descriptor.sha256 !== sha) {
            rememberBoundedCache(uploadedBySha256, `${nodePartKey}::${descriptor.sha256}`, descriptor, 256);
          }
          return descriptor;
        } catch (err) {
          const wasAborted = Boolean(
            (controller && controller.signal && controller.signal.aborted) ||
            (err && (err.name === "AbortError" || err.code === 20))
          );
          if (!wasAborted) {
            showDraftUploadError(`${T.uploadErrPrefix} (${cleanName}): ${T.uploadErrGeneric("network")}`);
          }
          return null;
        } finally {
          cleanupCoalesce();
          activeAttachmentUploads.delete(uploadId);
          uploadingCount = Math.max(0, uploadingCount - 1);
          renderAttachmentsBar();
        }
      })();
    }

    const consumer = {
      id: `cb-${++attachmentUploadSeq}`,
      aborted: false,
      scopeKey: String((opts && opts.scopeKey) || ""),
      batchId: String((opts && opts.batchId) || ""),
      abort: null,
      finishNull: null,
    };
    sharedTask.consumers.add(consumer);

    return new Promise((resolve) => {
      let settled = false;
      const finish = (val) => {
        if (settled) return;
        settled = true;
        resolve(val);
      };
      consumer.finishNull = () => finish(null);
      const onCallerAbort = () => {
        if (consumer.aborted) return;
        consumer.aborted = true;
        sharedTask.consumers.delete(consumer);
        finish(null);
        if (sharedTask.consumers.size === 0) {
          cancelAttachmentUpload(sharedTask.uploadId);
        }
      };
      consumer.abort = onCallerAbort;

      if (opts && opts.signal) {
        if (opts.signal.aborted) {
          onCallerAbort();
          return;
        }
        if (typeof opts.signal.addEventListener === "function") {
          opts.signal.addEventListener("abort", onCallerAbort, { once: true });
        }
      }

      sharedTask.rawPromise.then(
        (desc) => {
          sharedTask.consumers.delete(consumer);
          if (opts && opts.signal && typeof opts.signal.removeEventListener === "function") {
            try { opts.signal.removeEventListener("abort", onCallerAbort); } catch (_) {}
          }
          if (consumer.aborted) {
            finish(null);
            return;
          }
          finish(desc ? { ...desc, addedAtMs: Date.now() } : null);
        },
        () => {
          sharedTask.consumers.delete(consumer);
          finish(null);
        }
      );
    });
  }

  function addAttachmentsToScope(scopeKey, newAtts, markNativeDisplayed) {
    if (!scopeKey || !Array.isArray(newAtts) || newAtts.length === 0) return false;
    const st = getScopeState(scopeKey);
    const beforeSig = attachmentsSignature(st.attachments);
    const removedSet = new Set(st.removedAttachmentIds || []);
    for (const a of newAtts) {
      if (a && a.attachmentId) removedSet.delete(a.attachmentId.toLowerCase());
    }
    st.removedAttachmentIds = [...removedSet];
    st.attachments = mergeAttachmentsORSet(st.attachments, [], newAtts, []);
    if (markNativeDisplayed) {
      let set = nativeDisplayedIdsByScope.get(scopeKey);
      if (!set) {
        set = new Set();
        nativeDisplayedIdsByScope.set(scopeKey, set);
      }
      const graceUntil = Date.now() + 1200;
      for (const a of newAtts) {
        if (a && a.attachmentId) {
          const aid = a.attachmentId.toLowerCase();
          set.add(aid);
          nativeGraceUntilById.set(aid, graceUntil);
        }
      }
    }
    const afterSig = attachmentsSignature(st.attachments);
    if (afterSig !== beforeSig) {
      st.editVersion = (st.editVersion || 0) + 1;
      st.dirty = true;
      st.deleted = false;
      renderAttachmentsBar();
      renderInboxBadgeAndPopover();
      return true;
    }
    return false;
  }

  async function processInlineMediaArray(scopeKey, mediaArr, markNativeDisplayed) {
    if (!scopeKey || !Array.isArray(mediaArr) || mediaArr.length === 0) return;
    const originScopeKey = String(scopeKey);
    const batchController = typeof AbortController !== "undefined" ? new AbortController() : null;
    const batch = {
      id: `batch-${++attachmentBatchSeq}-${Date.now().toString(36)}`,
      scopeKey: originScopeKey,
      nodeId: getActiveTargetNodeId(),
      partition: draftPartition(),
      canceled: false,
      controller: batchController,
    };
    activeAttachmentBatches.set(batch.id, batch);
    const uploaded = [];
    try {
      for (let i = 0; i < mediaArr.length; i++) {
        if (batch.partition !== draftPartition() || batch.canceled || (batchController && batchController.signal.aborted)) break;
        const m = mediaArr[i];
        if (!m || typeof m !== "object") continue;
        const mime = String(m.mimeType || m.mime || "application/octet-stream");
        const rawB64 = m.inlineData || m.base64Data || (m.payload && m.payload.case === "inlineData" ? m.payload.value : "");
        if (typeof rawB64 === "string" && rawB64.length > 0) {
          const bytes = decodeBase64ToBytes(rawB64);
          if (bytes && bytes.length > 0) {
            const fname = m.fileName || m.filename || m.name || `image-${sha256Hex(bytes).slice(0, 8)}.${extFromMime(mime)}`;
            const desc = await uploadBytesAsAttachment(bytes, fname, mime, {
              scopeKey: originScopeKey,
              batchId: batch.id, nodeId: batch.nodeId,
              signal: batchController ? batchController.signal : undefined,
            });
            if (batch.partition !== draftPartition() || batch.canceled || (batchController && batchController.signal.aborted)) break;
            if (desc) uploaded.push(desc);
          }
        } else if (typeof m.uri === "string" && m.uri) {
          const idMatch = m.uri.match(/\/api\/v1\/attachments\/([0-9a-f]{16})/i) || m.uri.match(/([0-9a-f]{16})-[^/\\]+$/i);
          if (idMatch) {
            uploaded.push({
              attachmentId: idMatch[1].toLowerCase(),
              nodeId: batch.nodeId,
              kind: mime.startsWith("image/") ? "image" : "file",
              filename: m.fileName || m.filename || idMatch[1],
              mimeType: mime,
              addedAtMs: Date.now(),
              addedByDeviceId: DEVICE_ID,
            });
          }
        }
      }
      if (batch.partition === draftPartition() && !batch.canceled && !(batchController && batchController.signal.aborted) && uploaded.length > 0) {
        const stillOnOrigin = originScopeKey === getActiveEffectiveScopeKey();
        if (addAttachmentsToScope(originScopeKey, uploaded, Boolean(markNativeDisplayed) && stillOnOrigin)) {
          await flushScopeNow(originScopeKey, { keepalive: false });
        }
      }
    } finally {
      activeAttachmentBatches.delete(batch.id);
      renderAttachmentsBar();
    }
  }

  const RELAY_MAX_UPLOAD_MB = 64;
  const NATIVE_TEXT_LIMIT_BYTES = 1 * 1024 * 1024;
  const NATIVE_DOC_LIMIT_BYTES = 10 * 1024 * 1024;
  const NATIVE_DEFAULT_LIMIT_BYTES = 20 * 1024 * 1024;
  const NATIVE_TEXT_EXT_RE = /\.(txt|md|markdown|csv|tsv|json|jsonl|xml|html?|css|scss|less|js|mjs|cjs|jsx|ts|tsx|py|go|rs|java|kt|swift|c|cc|cpp|h|hpp|cs|rb|php|sh|bash|zsh|fish|yaml|yml|toml|ini|conf|env|log|sql|graphql|vue|svelte)$/i;
  const NATIVE_DOC_EXT_RE = /\.(pdf|docx|xlsx|pptx|odt|ods|odp|rtf)$/i;
  const handledComposerFiles = typeof WeakSet !== "undefined" ? new WeakSet() : null;

  function isRelayOriginForUploads() {
    return false;
  }

  function getEffectiveUploadLimitBytes() {
    try {
      if (typeof window.__mgyUploadLimitBytes === "function") {
        const v = Number(window.__mgyUploadLimitBytes());
        if (Number.isFinite(v) && v > 0) return v;
      }
    } catch (_) {}
    const onRelay = isRelayOriginForUploads();
    let rawMB = 0;
    try {
      const raw = localStorage.getItem("mgy_max_upload_mb");
      if (raw !== null) {
        const parsed = Number(raw);
        if (Number.isFinite(parsed) && (parsed === 0 || parsed >= 5)) rawMB = parsed;
      }
    } catch (_) {}
    if (rawMB <= 0) {
      return onRelay ? RELAY_MAX_UPLOAD_MB * 1024 * 1024 : Number.MAX_SAFE_INTEGER;
    }
    const effMB = onRelay ? Math.min(rawMB, RELAY_MAX_UPLOAD_MB) : rawMB;
    return effMB * 1024 * 1024;
  }

  function formatUploadLimitExceededMsg(sizeBytes, limitBytes) {
    try {
      if (typeof window.__mgyUploadBlockedMsg === "function") {
        const m = window.__mgyUploadBlockedMsg(sizeBytes, limitBytes);
        if (m) return String(m);
      }
    } catch (_) {}
    const sizeMB = Math.max(1, Math.ceil((Number(sizeBytes) || 0) / 1048576));
    const capMB = Math.max(1, Math.round((Number(limitBytes) || 20 * 1048576) / 1048576));
    return `${T.uploadErrTooLarge} (${sizeMB} MB / ${capMB} MB)`;
  }

  function exceedsNativeAntigravityUploadLimit(file) {
    if (!file || typeof file !== "object") return false;
    const sz = Number(file.size || 0);
    if (!Number.isFinite(sz) || sz <= 0) return false;
    const name = String(file.name || "");
    const mime = String(file.type || "").split(";")[0].trim().toLowerCase();
    if (mime === "application/pdf" || NATIVE_DOC_EXT_RE.test(name) ||
        mime === "application/vnd.openxmlformats-officedocument.wordprocessingml.document" ||
        mime === "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet" ||
        mime === "application/vnd.openxmlformats-officedocument.presentationml.presentation") {
      return sz > NATIVE_DOC_LIMIT_BYTES;
    }
    if (mime.startsWith("text/") || mime === "application/json" || mime === "application/xml" || NATIVE_TEXT_EXT_RE.test(name)) {
      return sz > NATIVE_TEXT_LIMIT_BYTES;
    }
    return sz > NATIVE_DEFAULT_LIMIT_BYTES;
  }

  async function handleComposerFilesCaptured(fileList, opts = {}) {
    if (!fileList || fileList.length === 0) return;
    const originScopeKey = getActiveEffectiveScopeKey();
    if (!originScopeKey) return;
    const files = Array.from(fileList).slice(0, MAX_ATTACHMENTS_PER_MSG);
    for (const file of files) {
      if (handledComposerFiles && file && typeof file === "object") {
        handledComposerFiles.add(file);
      }
    }
    const batchController = typeof AbortController !== "undefined" ? new AbortController() : null;
    const batch = {
      id: `batch-${++attachmentBatchSeq}-${Date.now().toString(36)}`,
      scopeKey: originScopeKey,
      nodeId: getActiveTargetNodeId(),
      partition: draftPartition(),
      canceled: false,
      controller: batchController,
    };
    activeAttachmentBatches.set(batch.id, batch);
    const uploadedNative = [];
    const uploadedDirect = [];
    const limitBytes = getEffectiveUploadLimitBytes();
    const forceDirectDisplay = Boolean(opts && opts.forceDirectDisplay);
    try {
      for (const file of files) {
        if (batch.partition !== draftPartition() || batch.canceled || (batchController && batchController.signal.aborted)) break;
        const sz = file ? Number(file.size || 0) : 0;
        if (!file || !Number.isFinite(sz) || sz <= 0) continue;
        if (Number.isFinite(limitBytes) && limitBytes > 0 && limitBytes < Number.MAX_SAFE_INTEGER && sz > limitBytes) {
          showDraftUploadError(formatUploadLimitExceededMsg(sz, limitBytes));
          continue;
        }
        try {
          const desc = await uploadFileAsAttachment(file, {
            scopeKey: originScopeKey,
            batchId: batch.id, nodeId: batch.nodeId,
            signal: batchController ? batchController.signal : undefined,
          });
          if (batch.partition !== draftPartition() || batch.canceled || (batchController && batchController.signal.aborted)) break;
          if (desc) {
            if (forceDirectDisplay || exceedsNativeAntigravityUploadLimit(file)) {
              uploadedDirect.push(desc);
            } else {
              uploadedNative.push(desc);
            }
          }
        } catch (_) {}
      }
      if (batch.partition === draftPartition() && !batch.canceled && !(batchController && batchController.signal.aborted)) {
        const stillOnOrigin = originScopeKey === getActiveEffectiveScopeKey();
        let mutated = false;
        if (uploadedNative.length > 0 && addAttachmentsToScope(originScopeKey, uploadedNative, stillOnOrigin)) {
          mutated = true;
        }
        if (uploadedDirect.length > 0 && addAttachmentsToScope(originScopeKey, uploadedDirect, false)) {
          mutated = true;
        }
        if (mutated) {
          await flushScopeNow(originScopeKey, { keepalive: false });
        }
      }
    } finally {
      activeAttachmentBatches.delete(batch.id);
      renderAttachmentsBar();
    }
  }

  function handleOversizeUploadFromNative(file) {
    try {
      if (!file || typeof file !== "object") return false;
      const sz = Number(file.size || 0);
      if (!Number.isFinite(sz) || sz <= 0) return false;
      if (handledComposerFiles && handledComposerFiles.has(file)) {
        return true;
      }
      const limitBytes = getEffectiveUploadLimitBytes();
      if (Number.isFinite(limitBytes) && limitBytes > 0 && limitBytes < Number.MAX_SAFE_INTEGER && sz > limitBytes) {
        if (handledComposerFiles) handledComposerFiles.add(file);
        showDraftUploadError(formatUploadLimitExceededMsg(sz, limitBytes));
        return true;
      }
      handleComposerFilesCaptured([file], { forceDirectDisplay: true });
      return true;
    } catch (_) {
      return false;
    }
  }

  function interceptComposerFileEvent(ev, fileList, opts = {}) {
    const allFiles = Array.from(fileList || []).filter((f) => f && typeof f === "object");
    if (allFiles.length === 0) return false;
    const limitBytes = getEffectiveUploadLimitBytes();
    const hasLimit = Number.isFinite(limitBytes) && limitBytes > 0 && limitBytes < Number.MAX_SAFE_INTEGER;
    let hasOversizeOrBlocked = false;
    const nativeSafeFiles = [];
    for (const f of allFiles) {
      const sz = Number(f.size || 0);
      const overGateway = hasLimit && sz > limitBytes;
      const overNative = exceedsNativeAntigravityUploadLimit(f);
      if (overGateway || overNative) {
        hasOversizeOrBlocked = true;
      } else {
        nativeSafeFiles.push(f);
      }
    }
    handleComposerFilesCaptured(allFiles);
    if (!hasOversizeOrBlocked) return false;
    if (nativeSafeFiles.length === 0 && !opts.preserveTextEvent) {
      if (ev && typeof ev.preventDefault === "function") ev.preventDefault();
      if (ev && typeof ev.stopImmediatePropagation === "function") ev.stopImmediatePropagation();
      if (opts.inputEl) {
        try { opts.inputEl.value = ""; } catch (_) {}
      }
      return true;
    }
    if (nativeSafeFiles.length > 0 && opts.inputEl && typeof DataTransfer === "function") {
      try {
        const dt = new DataTransfer();
        for (const f of nativeSafeFiles) dt.items.add(f);
        opts.inputEl.files = dt.files;
      } catch (_) {}
    }
    return false;
  }

  // ---- Gateway Sync Engine (GET / PUT / DELETE /gateway/drafts) ----

  function buildPutPayloadForScope(scopeKey, opts = {}) {
    const st = getScopeState(scopeKey);
    const lk = mapScopeKeyToLocalKey(scopeKey);
    const isActiveScope = scopeKey === getActiveEffectiveScopeKey();

    let text = st.text || "";
    let editorStateObj = null;

    if (opts.overrideText !== undefined) {
      text = String(opts.overrideText || "");
      editorStateObj = opts.overrideEditorState || buildLexicalEditorStateFromText(text);
    } else if (isActiveScope) {
      const live = readLiveEditorSnapshot();
      const ignoreLiveForRouteSwitch =
        live &&
        (isStaleRouteResidualText(scopeKey, live.text) ||
          (isInRouteStorageGrace() && !userEditedCurrentRoute && !hasRecentRealUserInput() && live.text !== (st.text || "")));
      if (live && !ignoreLiveForRouteSwitch) {
        text = live.text;
        editorStateObj = live.editorStateJson;
      } else if (lk) {
        const map = readLocalDraftsMap();
        if (map[lk] && isValidLexicalEditorState(map[lk].editorStateJson)) {
          const candidateTxt = extractPlainTextFromLexical(map[lk].editorStateJson);
          if (!isStaleRouteResidualText(scopeKey, candidateTxt)) {
            editorStateObj = map[lk].editorStateJson;
            text = candidateTxt;
          }
        }
      }
    } else if (lk) {
      const map = readLocalDraftsMap();
      if (map[lk] && isValidLexicalEditorState(map[lk].editorStateJson)) {
        const candidateTxt = extractPlainTextFromLexical(map[lk].editorStateJson);
        if (!isStaleRouteResidualText(scopeKey, candidateTxt)) {
          editorStateObj = map[lk].editorStateJson;
          text = candidateTxt;
        } else if (isValidLexicalEditorState(st.editorStateJson)) {
          editorStateObj = st.editorStateJson;
        }
      } else if (isValidLexicalEditorState(st.editorStateJson)) {
        editorStateObj = st.editorStateJson;
      }
    } else if (isValidLexicalEditorState(st.editorStateJson)) {
      editorStateObj = st.editorStateJson;
    }

    st.text = text;
    if (editorStateObj) st.editorStateJson = editorStateObj;
    let atts = opts.overrideAttachments !== undefined
      ? normalizeAttachmentList(opts.overrideAttachments)
      : normalizeAttachmentList(st.attachments);
    const serverAtts = (st.serverDraft && !st.serverDraft.deleted && Array.isArray(st.serverDraft.attachments))
      ? normalizeAttachmentList(st.serverDraft.attachments, st.serverDraft.nodeId)
      : [];
    const userActivelyClearedAll =
      text.trim() === "" &&
      atts.length === 0 &&
      (userEditedCurrentRoute || hasRecentRealUserInput() || Boolean(opts.userCleared)) &&
      (!isActiveScope || reconcileNativeDisplayedAttachments(scopeKey, serverAtts).matchedIds.size === 0);
    let effectiveRemovedIds = Array.isArray(st.removedAttachmentIds) ? st.removedAttachmentIds.slice() : [];
    if (userActivelyClearedAll && serverAtts.length > 0) {
      const remSet = new Set(effectiveRemovedIds.map((x) => String(x || "").toLowerCase()).filter(Boolean));
      for (const sa of serverAtts) remSet.add(sa.attachmentId.toLowerCase());
      effectiveRemovedIds = [...remSet].slice(-64);
      st.removedAttachmentIds = effectiveRemovedIds;
    } else if (
      !opts.force &&
      opts.overrideAttachments === undefined &&
      atts.length === 0 &&
      serverAtts.length > 0 &&
      effectiveRemovedIds.length === 0
    ) {
      // Non-clobber guard: never drop existing server attachments when local RAM hasn't explicitly removed them.
      atts = serverAtts;
      st.attachments = atts;
    }
    const isEmpty = text.trim() === "" && atts.length === 0;
    let richText = null;
    if (!isEmpty && editorStateObj && !opts.omitRichText) {
      richText = buildRichTextSidecar(editorStateObj, text);
    }

    const payload = {
      scopeKey,
      baseRev: opts.baseRev !== undefined ? opts.baseRev : (st.rev || 0),
      deviceId: DEVICE_ID,
      writerId: WRITER_ID,
      deviceLabel: DEVICE_LABEL,
      text: isEmpty ? "" : text,
      attachments: atts,
      removedAttachmentIds: effectiveRemovedIds,
      clear: isEmpty,
    };
    if (richText) payload.richText = richText;
    if (opts.force) payload.force = true;
    if (opts.reason) payload.reason = opts.reason;
    if (st.serverDraft) {
      if (st.serverDraft.workspaceUri) payload.workspaceUri = st.serverDraft.workspaceUri;
      if (st.serverDraft.workspaceName) payload.workspaceName = st.serverDraft.workspaceName;
      if (st.serverDraft.title) payload.title = st.serverDraft.title;
    }
    return { payload, text, textHash: sha256TextPrefix(payload.text), attSig: attachmentsSignature(atts), isEmpty };
  }

  function schedulePushScope(scopeKey) {
    if (!scopeKey) return;
    if (pushTimers.has(scopeKey)) {
      clearTimeout(pushTimers.get(scopeKey));
    }
    const timer = setTimeout(() => {
      pushTimers.delete(scopeKey);
      flushScopeNow(scopeKey, { keepalive: false });
    }, DEBOUNCE_MS);
    pushTimers.set(scopeKey, timer);
  }

  function cancelPushScope(scopeKey) {
    if (pushTimers.has(scopeKey)) {
      clearTimeout(pushTimers.get(scopeKey));
      pushTimers.delete(scopeKey);
    }
  }

  function flushScopeNow(scopeKey, opts = {}) {
    if (!scopeKey) return Promise.resolve();
    cancelPushScope(scopeKey);
    const partition = draftPartition();
    if (opts && opts._inlineRetry) {
      return runFlushScopeNow(scopeKey, opts);
    }
    return enqueueScopeNetworkOp(
      scopeKey,
      () => partition === draftPartition() ? runFlushScopeNow(scopeKey, opts) : false,
      { kind: "put", immediateKeepalive: Boolean(opts && opts.keepalive) }
    );
  }

  async function runFlushScopeNow(scopeKey, opts = {}) {
      const st = getScopeState(scopeKey);
      // If there is an unresolved conflict on this scope and this isn't a forced resolution, don't clobber.
      if (st.conflict && !opts.force) return;
      if (!opts.force && (isScopeAwaitingSendConfirmation(scopeKey) || pendingWsSendByScope.has(scopeKey) || isScopeSubmitSuppressed(scopeKey, opts.overrideText))) {
        return;
      }

      const built = buildPutPayloadForScope(scopeKey, opts);
      if (!opts.force) {
        if (isScopeSubmitSuppressed(scopeKey, built.text)) {
          st.dirty = false;
          return;
        }
        // Skip no-op write if textHash and attachments match last synced state.
        if (built.isEmpty && st.rev === 0 && !st.serverDraft) {
          st.dirty = false;
          return;
        }
        if (!st.dirty && built.textHash === st.lastSyncedTextHash && built.attSig === st.lastSyncedAttSig) {
          return;
        }
      }

      const reqSeq = ++globalClientSeq;
      const putPartition = draftPartition();
      const activeNodeForPut = getActiveTargetNodeId();
      if ((built.payload.attachments || []).some(a => String(a.nodeId || "") !== activeNodeForPut)) return false;
      if (activeNodeForPut && !built.payload.nodeId) {
        built.payload.nodeId = activeNodeForPut;
      }
      built.payload.clientUpdatedAtMs = nowServerMs();
      built.payload.clientSeq = reqSeq;

      let bodyStr = JSON.stringify(built.payload);
      let useKeepalive = !!opts.keepalive;
      if (useKeepalive && bodyStr.length > KEEPALIVE_MAX_BYTES) {
        // Respect browser 64KB keepalive limit: drop richText sidecar so canonical text + attachment IDs still flush!
        const slim = { ...built.payload };
        delete slim.richText;
        bodyStr = JSON.stringify(slim);
        if (bodyStr.length > KEEPALIVE_MAX_BYTES) useKeepalive = false;
      }

      const controller = typeof AbortController !== "undefined" ? new AbortController() : null;
      let trackSet = inFlightPutsByScope.get(scopeKey);
      if (!trackSet) {
        trackSet = new Set();
        inFlightPutsByScope.set(scopeKey, trackSet);
      }
      const trackEntry = { seq: reqSeq, controller };
      trackSet.add(trackEntry);

      try {
        const fetchOpts = {
          method: "PUT",
          credentials: "same-origin",
          keepalive: useKeepalive,
          headers: { "Content-Type": "application/json" },
          body: bodyStr,
        };
        if (controller && controller.signal) {
          fetchOpts.signal = controller.signal;
        }
        const res = await nativeFetch(DRAFTS_ENDPOINT, fetchOpts);

        if (putPartition !== draftPartition() || (controller && controller.signal && controller.signal.aborted) ||
            reqSeq <= (invalidatedPutSeqByScope.get(scopeKey) || 0)) {
          return;
        }

        let data = null;
        try { data = await res.json(); } catch (_) {}

        if (putPartition !== draftPartition() || (controller && controller.signal && controller.signal.aborted) ||
            reqSeq <= (invalidatedPutSeqByScope.get(scopeKey) || 0)) {
          return;
        }

        if (res.status === 409 && data && data.serverDraft) {
          const sd = data.serverDraft;
          if (
            built.isEmpty &&
            !opts._retriedOwnClear409 &&
            !sd.deleted &&
            String(sd.updatedByWriterId || "") === WRITER_ID &&
            Number(sd.clientSeq || 0) <= globalClientSeq &&
            String(sd.nodeId || "") === activeNodeForPut
          ) {
            st.rev = Math.max(st.rev, Number(sd.rev || 0));
            st.globalRev = Math.max(st.globalRev, Number(sd.globalRev || 0));
            st.serverDraft = sd;
            return runFlushScopeNow(scopeKey, { ...opts, baseRev: Number(sd.rev || st.rev), _retriedOwnClear409: true });
          }
          if (Number(sd.rev || 0) > st.rev) st.rev = Number(sd.rev || 0);
          if (Number(sd.globalRev || 0) > st.globalRev) st.globalRev = Number(sd.globalRev || 0);
          st.serverDraft = sd;
          st.conflict = {
            serverDraft: sd,
            mergedAttachments: normalizeAttachmentList(data.mergedAttachments || sd.attachments || [], sd.nodeId),
            localText: built.text,
            localAttachments: normalizeAttachmentList(st.attachments),
          };
          st.dirty = true;
          if (built.isEmpty) {
            showDraftToast(T.conflictTitle(sd.updatedByDeviceLabel || T.otherDevice), true);
          }
          renderConflictBanner();
          renderInboxBadgeAndPopover();
          return true;
        }

        if (!res.ok || !data) return false;

        if (data.status === "superseded_by_delete" && data.draft) {
          applyRemoteDraft(data.draft, { silent: true, force: true });
          return true;
        }

        if (data.status === "superseded_by_sent" && data.draft) {
          const isActive = scopeKey === getActiveEffectiveScopeKey();
          const qGuard = getActiveQueuedEditGuard(scopeKey);
          const localSent = localSentMetaByScope.get(scopeKey);
          const tombAt = Number(data.draft.updatedAtMs || 0);
          const isPostQueuedEdit = Boolean(
            qGuard &&
            built.text.trim() !== "" &&
            (!tombAt || tombAt <= qGuard.serverAt + 3000)
          );
          const isPostLocalSendNewEdit = Boolean(
            !isPostQueuedEdit &&
            !isScopeSubmitSuppressed(scopeKey, built.text) &&
            localSent &&
            (Date.now() - localSent.at) <= 60000 &&
            userEditedCurrentRoute &&
            isActive &&
            built.text.trim() !== "" &&
            Number(data.draft.rev || 0) <= (localSent.prevRev + 2) &&
            (!tombAt || tombAt <= localSent.serverAt + 10000)
          );
          if (!opts._retriedAfterSent && (isPostQueuedEdit || isPostLocalSendNewEdit)) {
            const tombRev = Number(data.draft.rev || 0);
            if (tombRev > st.rev) st.rev = tombRev;
            if (Number(data.draft.globalRev || 0) > st.globalRev) {
              st.globalRev = Number(data.draft.globalRev || 0);
            }
            st.serverDraft = data.draft;
            st.deleted = false;
            st.deletedReason = "";
            st.dirty = true;
            persistedRevs[scopeKey] = {
              ...(persistedRevs[scopeKey] || {}),
              rev: st.rev,
              globalRev: st.globalRev,
              deleted: false,
              deletedReason: "",
            };
            savePersistedMeta();
            return flushScopeNow(scopeKey, { ...opts, baseRev: st.rev, _retriedAfterSent: true, _inlineRetry: true });
          }
          // Rule 2: Authoritative sent tombstone! Immediately clear local draft & update rev.
          applyRemoteDraft(data.draft, { forceClearSent: true });
          return;
        }

        if (data.draft) {
          if ((st.deleted && (st.deletedReason === "sent" || st.deletedReason === "deleted")) ||
              isScopeAwaitingSendConfirmation(scopeKey) ||
              pendingWsSendByScope.has(scopeKey) ||
              isScopeSubmitSuppressed(scopeKey, built.text)) {
            const dRev = Number(data.draft.rev || 0);
            if (dRev > st.rev) st.rev = dRev;
            if (Number(data.draft.globalRev || 0) > st.globalRev) {
              st.globalRev = Number(data.draft.globalRev || 0);
            }
            return;
          }

          const isActiveNow = scopeKey === getActiveEffectiveScopeKey();
          const curLiveNow = isActiveNow ? readLiveEditorSnapshot() : null;
          const curLocalTextNow = curLiveNow ? curLiveNow.text : String(st.text || "");
          const curLocalHashNow = sha256TextPrefix(curLocalTextNow);
          const curLocalAttSigNow = attachmentsSignature(st.attachments || []);
          const localAdvancedDuringFlight =
            curLocalHashNow !== built.textHash || curLocalAttSigNow !== built.attSig;

          if (data.status === "merged" && localAdvancedDuringFlight) {
            const merged = data.draft;
            const mergedAttSig = attachmentsSignature(merged.attachments);
            const serverChanged = String(merged.text || "") !== built.text || mergedAttSig !== built.attSig;
            if (serverChanged && (String(merged.text || "") !== curLocalTextNow || mergedAttSig !== curLocalAttSigNow)) {
              // The auto-merge covers the submitted version only. Leave a
              // later edit untouched until the two versions are reconciled.
              recordSyncedMeta(st, merged);
              st.conflict = {
                serverDraft: merged,
                mergedAttachments: mergeAttachmentsORSet(merged.attachments, merged.removedAttachmentIds, st.attachments, st.removedAttachmentIds),
                localText: curLocalTextNow,
                localAttachments: normalizeAttachmentList(st.attachments),
              };
              st.dirty = true;
              renderAllUI();
              return true;
            }
          }
          if (data.status === "stale_ignored" || localAdvancedDuringFlight) {
            recordSyncedMeta(st, data.draft);
            if (curLocalTextNow.trim() !== "" || (Array.isArray(st.attachments) && st.attachments.length > 0)) {
              st.deleted = false;
              st.deletedReason = "";
            }
            st.dirty = (curLocalHashNow !== st.lastSyncedTextHash) || (curLocalAttSigNow !== st.lastSyncedAttSig);
            if (st.dirty && !pushTimers.has(scopeKey)) {
              schedulePushScope(scopeKey);
            }
            renderAllUI();
            return true;
          }

          recordSyncedMeta(st, data.draft);
          st.attachments = normalizeAttachmentList(data.draft.attachments || [], data.draft.nodeId);
          st.removedAttachmentIds = Array.isArray(data.draft.removedAttachmentIds) ? data.draft.removedAttachmentIds : [];
          st.dirty = false;
          st.conflict = null;
          writeLocalPersistedAttachments(scopeKey, data.draft.deleted ? [] : st.attachments);
          if (!data.draft.deleted) {
            clearQueuedEditGuard(scopeKey);
            localSentMetaByScope.delete(scopeKey);
          }

          if (!data.draft.deleted && String(data.draft.text || "").trim() !== "") {
            const syncedLk = mapScopeKeyToLocalKey(scopeKey);
            if (syncedLk) {
              const curMap = readLocalDraftsMap();
              const existingMedia = (curMap[syncedLk] && Array.isArray(curMap[syncedLk].media)) ? curMap[syncedLk].media : [];
              const nextEditorState = resolveEditorStateFromDraft(data.draft);
              writeLocalDraftEntry(syncedLk, { editorStateJson: nextEditorState, media: existingMedia });
            }
          }

          if (data.status === "merged") {
            const remoteText = String(data.draft.text || "");
            const isActive = scopeKey === getActiveEffectiveScopeKey();
            if (remoteText !== built.text) {
              if (!isActive || !isComposerFocused()) {
                // This is our own PUT response, so the ordinary self-echo
                // guard would discard the server's merged text.
                applyRemoteDraft(data.draft, { silent: true, force: true });
              } else {
                st.conflict = {
                  serverDraft: data.draft,
                  mergedAttachments: normalizeAttachmentList(data.draft.attachments || [], data.draft.nodeId),
                  localText: curLocalTextNow,
                  localAttachments: normalizeAttachmentList(st.attachments),
                };
              }
            }
          }
          renderAllUI();
          return opts.requireSavedDraft && (data.status === "ok" || data.status === "updated") ? data.draft : true;
        }
        return true;
      } catch (_) {
        return false;
      } finally {
        trackSet.delete(trackEntry);
      }
  }

  function flushAllDirtyScopes(keepalive) {
    if (isProgrammaticHydrating || applyingRemoteStorage) return Promise.resolve();
    const toFlush = new Set();
    for (const [k, st] of scopeStates.entries()) {
      if ((st.dirty || pushTimers.has(k)) && !st.conflict && !st.deleted && !isScopeAwaitingSendConfirmation(k) && !pendingWsSendByScope.has(k) && !isScopeSubmitSuppressed(k)) {
        toFlush.add(k);
      }
    }
    const tasks = [];
    for (const k of toFlush) {
      tasks.push(flushScopeNow(k, { keepalive: !!keepalive }));
    }
    for (const q of scopeOpQueues.values()) {
      if (q) tasks.push(q);
    }
    return tasks.length > 0 ? Promise.all(tasks) : Promise.resolve();
  }

  // ---- Applying Incoming Remote Drafts (Focus Protection + Sent Tombstones) ----

  function hasUnsyncedLocalEdits(scopeKey) {
    const st = getScopeState(scopeKey);
    if (st.dirty || pushTimers.has(scopeKey)) return true;
    const isActive = scopeKey === getActiveEffectiveScopeKey();
    if (isActive && userEditedCurrentRoute && !isProgrammaticHydrating) {
      const live = readLiveEditorSnapshot();
      if (live) {
        const h = sha256TextPrefix(live.text);
        if (live.text.trim() !== "" && h !== st.lastSyncedTextHash) return true;
      }
    }
    return false;
  }

  function applyRemoteDraft(draft, opts = {}) {
    if (!draft || !draft.scopeKey) return;
    const activeNode = getActiveTargetNodeId();
    const draftNode = String(draft.nodeId || "").trim();
    if (activeNode !== draftNode) {
      return;
    }
    if (opts.isInitialBoot) initialBootPullDone = true;
    const scopeKey = String(draft.scopeKey);
    const st = getScopeState(scopeKey);
    const incomingRev = Number(draft.rev || 0);
    if (!opts.force && !opts.forceClearSent && incomingRev > 0 && incomingRev < st.rev) {
      return;
    }

    // Reconcile any local recoverable submission copy superseded by an authoritative server tombstone
    // BEFORE same-revision replay / self-echo early returns (so already-sent ghost copies vanish on reload too).
    const prunedRecoverable = draft.deleted ? pruneRecoverableSubmissionsForAuthoritativeDraft(draft) : false;

    const isActive = scopeKey === getActiveEffectiveScopeKey();
    const localKey = mapScopeKeyToLocalKey(scopeKey) || (isActive ? getActiveLocalKey() : null);
    const isFromSelf = draft.updatedByWriterId
      ? draft.updatedByWriterId === WRITER_ID
      : Boolean(draft.updatedByDeviceId && draft.updatedByDeviceId === DEVICE_ID);
    const incomingHasAtts = Array.isArray(draft.attachments) && draft.attachments.length > 0;
    const needsInitialHydration = Boolean(
      opts.isInitialBoot &&
      !userEditedCurrentRoute &&
      !st.dirty &&
      (st.text === "" || (incomingHasAtts && (!Array.isArray(st.attachments) || st.attachments.length === 0)))
    );

    // Same-revision replay guard: never replay an already-consumed tombstone/draft (incomingRev === st.rev)
    // to wipe or overwrite unsynced local edits (e.g. clicking Edit on a queued message before debounce PUT).
    if (!opts.force && !opts.forceClearSent && !opts.userInitiated && incomingRev > 0 && incomingRev === st.rev) {
      if (draft.deleted) {
        if (!st.serverDraft) st.serverDraft = draft;
        const shouldApplyInitialEmptyClear = Boolean(
          opts.isInitialBoot &&
          !(isActive && userEditedCurrentRoute) &&
          !st.dirty &&
          !pushTimers.has(scopeKey) &&
          !getActiveQueuedEditGuard(scopeKey) &&
          !st.deleted
        );
        if (!shouldApplyInitialEmptyClear) {
          if (prunedRecoverable) renderInboxBadgeAndPopover();
          return;
        }
      } else if (!needsInitialHydration && (st.dirty || pushTimers.has(scopeKey) || (isActive && userEditedCurrentRoute) || getActiveQueuedEditGuard(scopeKey))) {
        if (!st.serverDraft) st.serverDraft = draft;
        return;
      }
    }

    // Self-echo guard: a device must NEVER pop a conflict banner against its own saves,
    // EXCEPT on initial boot hydration when in-memory state is still empty (e.g. after F5 reload)!
    if (isFromSelf && !needsInitialHydration && !opts.force && !opts.userInitiated && !(draft.deleted && draft.deletedReason === "sent")) {
      if (incomingRev > 0 && incomingRev <= st.rev) {
        if (!st.serverDraft) st.serverDraft = draft;
        if (prunedRecoverable) renderInboxBadgeAndPopover();
        return;
      }
      if (isActive && (st.dirty || pushTimers.has(scopeKey) || userEditedCurrentRoute || isComposerFocused())) {
        if (incomingRev > st.rev) {
          st.rev = incomingRev;
          persistedRevs[scopeKey] = { ...(persistedRevs[scopeKey] || {}), rev: st.rev };
          savePersistedMeta();
        }
        if (prunedRecoverable) renderInboxBadgeAndPopover();
        return;
      }
    }

    // Case 1: Deleted / Sent Tombstone
    if (draft.deleted) {
      const isSent = draft.deletedReason === "sent" || opts.forceClearSent;
      if (isSent && !opts.force && !opts.userInitiated) {
        const qGuard = getActiveQueuedEditGuard(scopeKey);
        const liveSnapForSent = isActive ? readLiveEditorSnapshot() : null;
        const liveTextForSent = liveSnapForSent ? String(liveSnapForSent.text || "") : String(st.text || "");
        const draftUpdatedAt = Number(draft.updatedAtMs || 0);
        const sentRacedQueuedEdit = Boolean(
          qGuard &&
          liveTextForSent.trim() !== "" &&
          (!draftUpdatedAt || draftUpdatedAt <= qGuard.serverAt + 3000)
        );
        const hasTrackedInFlightSend = Boolean(activeSendContextsByScope.has(scopeKey) && activeSendContextsByScope.get(scopeKey).size > 0);
        const hasPostSendLocalEdits = Boolean(
          hasNewerEditThanInFlightSend(scopeKey) ||
          (!hasTrackedInFlightSend &&
            (st.dirty || pushTimers.has(scopeKey)) &&
            !isScopeSubmitSuppressed(scopeKey, liveTextForSent) &&
            (liveTextForSent.trim() !== "" || (Array.isArray(st.attachments) && st.attachments.length > 0)) &&
            (localSentMetaByScope.has(scopeKey) ||
              (!opts.forceClearSent && !isScopeAwaitingSendConfirmation(scopeKey) &&
                (sha256TextPrefix(liveTextForSent) !== st.lastSyncedTextHash ||
                  attachmentsSignature(st.attachments) !== st.lastSyncedAttSig))))
        );
        if (sentRacedQueuedEdit || hasPostSendLocalEdits) {
          if (incomingRev > st.rev) {
            st.rev = incomingRev;
          }
          if (Number(draft.globalRev || 0) > st.globalRev) {
            st.globalRev = Number(draft.globalRev || 0);
          }
          st.serverDraft = draft;
          st.deleted = false;
          st.deletedReason = "";
          if (liveTextForSent !== "") {
            st.text = liveTextForSent;
          }
          if (liveSnapForSent && isValidLexicalEditorState(liveSnapForSent.editorStateJson)) {
            st.editorStateJson = liveSnapForSent.editorStateJson;
          }
          st.dirty = true;
          persistedRevs[scopeKey] = {
            ...(persistedRevs[scopeKey] || {}),
            rev: st.rev,
            globalRev: st.globalRev,
            textHash: sha256TextPrefix(""),
            attSig: "",
            updatedAtMs: Number(draft.updatedAtMs || Date.now()),
          };
          savePersistedMeta();
          pendingWsSendByScope.delete(scopeKey);
          pendingLiveApplyByScope.delete(scopeKey);
          schedulePushScope(scopeKey);
          renderAllUI();
          return;
        }
      }
      if (!isSent && !opts.force && !opts.userInitiated && (st.conflict || (isActive && isComposerFocused() && hasUnsyncedLocalEdits(scopeKey)))) {
        // Focus & conflict protection: remote cleared while user is typing or has an unresolved conflict -> keep non-blocking conflict banner!
        const live = isActive ? readLiveEditorSnapshot() : null;
        st.conflict = {
          serverDraft: draft,
          mergedAttachments: normalizeAttachmentList(st.attachments),
          localText: live ? live.text : (st.conflict ? st.conflict.localText : st.text),
          localAttachments: normalizeAttachmentList(st.attachments),
        };
        renderConflictBanner();
        return;
      }

      cancelPushScope(scopeKey);
      abortInFlightPuts(scopeKey);
      pendingWsSendByScope.delete(scopeKey);
      recordSyncedMeta(st, draft);
      st.text = "";
      st.richText = null;
      st.attachments = [];
      st.removedAttachmentIds = [];
      st.dirty = false;
      st.conflict = null;
      writeLocalPersistedAttachments(scopeKey, []);
      nativeDisplayedIdsByScope.delete(scopeKey);
      trackedNativeAttachments = trackedNativeAttachments.filter((t) => t.scopeKey !== scopeKey);

      if (isSent) {
        for (const [ck, info] of linkedWsSourceScopeByConv.entries()) {
          if (info && info.sourceScope === scopeKey) {
            linkedWsSourceScopeByConv.delete(ck);
          }
        }
        const linked = linkedWsSourceScopeByConv.get(scopeKey);
        if (linked) {
          linkedWsSourceScopeByConv.delete(scopeKey);
          if (Date.now() - linked.at <= 30000 && linked.sourceScope && linked.sourceScope !== scopeKey) {
            const srcScope = linked.sourceScope;
            const srcSnap = (linked.frozenCtx && linked.frozenCtx.byScope) ? linked.frozenCtx.byScope.get(srcScope) : null;
            const curSrcSt = getScopeState(srcScope);
            const frozenEditVer = srcSnap ? Number(srcSnap.editVersion || 0) : Number(curSrcSt.editVersion || 0);
            const frozenBaseRev = srcSnap ? Number(srcSnap.baseRev || 0) : getConfirmedScopeBaseRev(srcScope);
            const priorText = srcSnap ? String(srcSnap.text || "") : String(curSrcSt.text || "");
            const priorAtts = (srcSnap && Array.isArray(srcSnap.attachments))
              ? srcSnap.attachments
              : (Array.isArray(curSrcSt.attachments) ? curSrcSt.attachments : []);
            const priorAttIds = priorAtts.map((a) => String((a && a.attachmentId) || "").trim().toLowerCase()).filter(Boolean);
            const priorHash = priorText.trim() !== "" || priorAttIds.length ? sha256TextPrefix(priorText.replace(/\r\n/g, "\n")) : "";
            const serverAlreadyTombstoned = Boolean(curSrcSt.serverDraft && curSrcSt.serverDraft.deleted);

            // Immediately confirm linked new:* source draft locally (clearing __home__ & updating mgy_draft_revs)
            if (linked.frozenCtx) {
              confirmScopesSent(linked.frozenCtx, { sendConditionalDelete: false });
            } else {
              markScopesSentLocally([srcScope], linked.activeLk, linked.resumedScope, linked.isSendingFromHome, false);
            }

            // Issue conditional DELETE after a brief grace window unless server already pushed source tombstone or user re-edited
            if (!serverAlreadyTombstoned && (frozenBaseRev > 0 || priorHash || priorAttIds.length > 0)) {
              const sentPartition = draftPartition();
              setTimeout(() => {
                if (sentPartition !== draftPartition()) return;
                const latestSt = scopeStates.get(srcScope);
                if (latestSt && latestSt.serverDraft && latestSt.serverDraft.deleted) return;
                if (latestSt && Number(latestSt.editVersion || 0) > frozenEditVer) return;
                sendConditionalSentDelete(srcScope, frozenBaseRev, frozenEditVer, nowServerMs(), {
                  sentTextHash: priorHash,
                  sentAttachmentIds: priorAttIds,
                  originWriterId: srcSnap ? srcSnap.originWriterId : "",
                });
              }, 80);
            }
          }
        } else if (scopeKey.startsWith("conv:") && !userEditedCurrentRoute) {
          const nowSentMs = Date.now();
          const pendingNew = recentNewToConvByConv.get(scopeKey);
          const hasSubmittedTransition = Boolean(
            (pendingNew && pendingNew.submitted && (nowSentMs - pendingNew.at) <= RECENT_NEW_TO_CONV_TTL_MS) ||
            (pendingStartCascadeIntent && nowSentMs <= pendingStartCascadeIntent.until)
          );
          const transitionId = pendingNew?.clientMsgId || pendingStartCascadeIntent?.id;
          if (hasSubmittedTransition && transitionId) {
            const resolvedCtx = resolveSingleSendDraftContext(scopeKey.slice(5), transitionId);
            const sourceScopes = resolvedCtx.scopes.filter((sk) => sk && sk !== scopeKey);
            if (sourceScopes.length > 0) {
              resolvedCtx.scopes = sourceScopes;
              confirmScopesSent(resolvedCtx, { sendConditionalDelete: true });
            }
          }
        }
      }

      if (localKey) {
        writeLocalDraftEntry(localKey, null);
        if (resumedScopeByLocalKey.get(localKey) === scopeKey) {
          resumedScopeByLocalKey.delete(localKey);
        }
      }
      if (isActive) {
        applyTextToLiveEditor("", { userInitiated: isSent });
        lastLiveEditorSnap = { scopeKey, text: "", editorStateJson: buildLexicalEditorStateFromText(""), at: Date.now() };
      }
      renderAllUI();
      return;
    }

    // Case 2: Non-deleted remote draft update
    const remoteText = String(draft.text || "");
    const remoteHash = draft.textHash || sha256TextPrefix(remoteText);
    const remoteAtts = normalizeAttachmentList(draft.attachments || [], draft.nodeId);

    // Check current local text for comparison
    let currentLocalText = st.text || "";
    if (isActive && (!isInRouteStorageGrace() || userEditedCurrentRoute)) {
      const live = readLiveEditorSnapshot();
      if (live) currentLocalText = live.text;
    } else if (localKey) {
      const map = readLocalDraftsMap();
      if (map[localKey] && isValidLexicalEditorState(map[localKey].editorStateJson)) {
        currentLocalText = extractPlainTextFromLexical(map[localKey].editorStateJson);
      }
    }
    const currentLocalHash = sha256TextPrefix(currentLocalText);
    const textChanged = remoteHash !== currentLocalHash;
    const attsChanged = attachmentsSignature(remoteAtts) !== attachmentsSignature(st.attachments);

    // Preserve any ALREADY unresolved conflict banner until user clicks an action, it converges, or a sent tombstone clears it!
    if (st.conflict && !opts.force && !opts.userInitiated) {
      if (!textChanged && !attsChanged) {
        st.conflict = null;
        recordSyncedMeta(st, draft);
        st.dirty = false;
        renderAllUI();
        return;
      }
      st.conflict = {
        serverDraft: draft,
        mergedAttachments: mergeAttachmentsORSet(remoteAtts, draft.removedAttachmentIds, st.attachments, st.removedAttachmentIds),
        localText: currentLocalText || st.conflict.localText || st.text,
        localAttachments: normalizeAttachmentList(st.attachments),
      };
      renderConflictBanner();
      renderInboxBadgeAndPopover();
      return;
    }

    // Focus protection when composer IS actively focused with real unsynced local edits
    if (!opts.silent && !opts.userInitiated && isActive && textChanged && isComposerFocused() && hasUnsyncedLocalEdits(scopeKey)) {
      st.conflict = {
        serverDraft: draft,
        mergedAttachments: mergeAttachmentsORSet(remoteAtts, draft.removedAttachmentIds, st.attachments, st.removedAttachmentIds),
        localText: currentLocalText,
        localAttachments: normalizeAttachmentList(st.attachments),
      };
      renderConflictBanner();
      renderInboxBadgeAndPopover();
      return;
    }

    // Also protect offline local edits on initial boot for non-empty diverging text
    if (opts.isInitialBoot && textChanged && currentLocalText.trim() !== "" && currentLocalHash !== st.lastSyncedTextHash) {
      if (isActive) {
        st.conflict = {
          serverDraft: draft,
          mergedAttachments: mergeAttachmentsORSet(remoteAtts, draft.removedAttachmentIds, st.attachments, st.removedAttachmentIds),
          localText: currentLocalText,
          localAttachments: normalizeAttachmentList(st.attachments),
        };
        renderConflictBanner();
      } else {
        // Trigger 4-rule PUT with stored baseRev so server auto-merges or flags 409 cleanly
        st.dirty = true;
        flushScopeNow(scopeKey, { keepalive: false });
      }
      renderInboxBadgeAndPopover();
      return;
    }

    // Safe to apply silently!
    cancelPushScope(scopeKey);
    recordSyncedMeta(st, draft);
    if (opts.userInitiated) {
      staleRouteResidual = null;
    }
    // Before auto-hydrating an active conv:<cid> draft into an empty composer, check if the conversation
    // DOM already renders this exact sent user message; if so, skip auto-hydration and conditionally reconcile!
    if (
      !opts.userInitiated &&
      !draft.deleted &&
      isActive &&
      scopeKey.startsWith("conv:") &&
      remoteText.trim() !== "" &&
      (readLiveEditorSnapshot()?.text || "").trim() === ""
    ) {
      st.text = remoteText;
      st.richText = draft.richText || null;
      st.attachments = remoteAtts;
      st.removedAttachmentIds = Array.isArray(draft.removedAttachmentIds) ? draft.removedAttachmentIds : [];
      st.dirty = false;
      st.conflict = null;
      if (maybeReconcileAlreadyRenderedConvDraft(scopeKey, st, draft)) {
        return;
      }
    }
    st.text = remoteText;
    st.richText = draft.richText || null;
    st.attachments = remoteAtts;
    st.removedAttachmentIds = Array.isArray(draft.removedAttachmentIds) ? draft.removedAttachmentIds : [];
    st.dirty = false;
    st.conflict = null;
    writeLocalPersistedAttachments(scopeKey, remoteAtts);

    const editorStateJson = resolveEditorStateFromDraft(draft);
    if (localKey) {
      if (remoteText.trim() === "" && remoteAtts.length === 0) {
        writeLocalDraftEntry(localKey, null);
      } else {
        const curMap = readLocalDraftsMap();
        const existingMedia = (curMap[localKey] && Array.isArray(curMap[localKey].media)) ? curMap[localKey].media : [];
        writeLocalDraftEntry(localKey, { editorStateJson, media: existingMedia });
      }
    }

    if (isActive && (textChanged || (remoteText.trim() !== "" && (readLiveEditorSnapshot()?.text || "").trim() === ""))) {
      applyTextToLiveEditor(remoteText, {
        editorStateJson,
        userInitiated: !!opts.userInitiated,
        keepFocus: !!opts.keepFocus || isComposerFocused(),
      });
    }
    renderAllUI();
  }

  // ---- Pull / Incremental Sync ----

  let currentPull = null;

  async function pullDraftsFromGateway(opts = {}) {
    const partition = draftPartition();
    if (currentPull?.partition === partition) {
      currentPull.queued = true;
      currentPull.initial ||= !!opts.initial;
      return;
    }
    // A slow gateway must not hold the next gateway's first pull hostage.
    const pull = currentPull = { partition, queued: false, initial: false };
    try {
      const isInitial = !!opts.initial;
      const activeNode = getActiveTargetNodeId();
      const qParams = new URLSearchParams();
      const hasUnreconciledRecoverables = loadRecoverableSubmissions(partition).some((rec) => {
        if (!rec || !rec.scopeKey) return false;
        const stCur = scopeStates.get(rec.scopeKey);
        return !(stCur && stCur.serverDraft && stCur.serverDraft.deleted);
      });
      if (isInitial || hasUnreconciledRecoverables) {
        qParams.set("includeDeleted", "1");
      } else if (opts.scopeKey) {
        qParams.set("scopeKey", String(opts.scopeKey));
      } else if (lastGlobalRev > 0) {
        qParams.set("sinceRev", String(lastGlobalRev));
      } else {
        qParams.set("includeDeleted", "1");
      }
      if (activeNode) {
        qParams.set("nodeId", activeNode);
      }
      const url = `${DRAFTS_ENDPOINT}?${qParams.toString()}`;

      const res = await nativeFetch(url, { credentials: "same-origin" });
      if (!res.ok) return;
      const data = await res.json();
      if (currentPull !== pull || partition !== draftPartition() || !data || typeof data !== "object") return;

      const isListFetch = !opts.scopeKey;
      const serverScopes = new Set();
      const acceptForCurrentNode = (d) => {
        if (!d || !d.scopeKey) return false;
        const dn = String(d.nodeId || "").trim();
        if (activeNode !== dn) return false;
        return true;
      };
      if (data.draft && acceptForCurrentNode(data.draft)) {
        serverScopes.add(data.draft.scopeKey);
        applyRemoteDraft(data.draft, { isInitialBoot: isInitial });
      } else if (isPlainObject(data.drafts)) {
        for (const d of Object.values(data.drafts)) {
          if (!acceptForCurrentNode(d)) continue;
          serverScopes.add(d.scopeKey);
          applyRemoteDraft(d, { isInitialBoot: isInitial });
        }
      }

      if (isListFetch && typeof data.globalRev === "number") {
        if (data.globalRev < lastGlobalRev) {
          lastGlobalRev = 0;
          savePersistedMeta();
          pull.queued = true;
        } else if (data.globalRev > lastGlobalRev) {
          lastGlobalRev = data.globalRev;
          savePersistedMeta();
        }
      }

      if (isInitial) {
        const activeLkOnBoot = getActiveLocalKey();
        const nowBootMs = nowServerMs();
        const STALE_LOCAL_ATT_TTL_MS = 24 * 60 * 60 * 1000;
        const localMap = readLocalDraftsMap();
        const localAttsMap = readLocalPersistedAttachmentsMap();
        const freshLocalAttsByScope = new Map();

        for (const skAtt of Object.keys(localAttsMap)) {
          if (serverScopes.has(skAtt)) continue;
          const savedMeta = persistedRevs[skAtt];
          const rawAtts = normalizeAttachmentList(localAttsMap[skAtt]);
          if (savedMeta && (savedMeta.deleted || Number(savedMeta.rev || 0) > 0)) {
            writeLocalPersistedAttachments(skAtt, []);
            continue;
          }
          const freshAtts = rawAtts.filter((a) => {
            const added = Number((a && a.addedAtMs) || 0);
            return !(added > 0 && nowBootMs - added > STALE_LOCAL_ATT_TTL_MS);
          });
          if (freshAtts.length !== rawAtts.length) {
            writeLocalPersistedAttachments(skAtt, freshAtts);
          }
          if (freshAtts.length > 0 && (!skAtt.startsWith("conv:") || mapScopeKeyToLocalKey(skAtt) === activeLkOnBoot)) {
            freshLocalAttsByScope.set(skAtt, freshAtts);
            const stAtt = getScopeState(skAtt);
            stAtt.deleted = false;
            stAtt.deletedReason = "";
            stAtt.attachments = mergeAttachmentsORSet(stAtt.attachments || [], [], freshAtts, []);
            stAtt.dirty = true;
          }
        }

        const candidateLocalKeys = new Set(Object.keys(localMap));
        for (const lk of candidateLocalKeys) {
          const entry = localMap[lk];
          const sk = mapLocalKeyToScopeKey(lk);
          if (!sk || serverScopes.has(sk)) continue;
          const txt = extractPlainTextFromLexical(entry && entry.editorStateJson);
          const hasMedia = entry && Array.isArray(entry.media) && entry.media.length > 0;
          const persistedAtts = freshLocalAttsByScope.get(sk) || [];
          if (txt.trim() !== "" || hasMedia || persistedAtts.length > 0) {
            const savedMeta = persistedRevs[sk];
            const txtHash = sha256TextPrefix(txt);
            const trimmedTxtHash = sha256TextPrefix(txt.trim());
            const isActiveBootLk = lk === activeLkOnBoot;
            if (savedMeta && savedMeta.deleted) {
              const matchesSubmitted = !savedMeta.submittedTextHash ||
                savedMeta.submittedTextHash === txtHash ||
                savedMeta.submittedTextHash === trimmedTxtHash;
              if (!isActiveBootLk || txt.trim() === "" || matchesSubmitted) {
                writeLocalDraftEntry(lk, null);
                writeLocalPersistedAttachments(sk, []);
                continue;
              }
            }
            if (savedMeta && Number(savedMeta.rev || 0) > 0) {
              const matchesPrevSynced = txt.trim() === "" ||
                savedMeta.textHash === txtHash ||
                savedMeta.textHash === trimmedTxtHash;
              if (!isActiveBootLk || matchesPrevSynced) {
                writeLocalDraftEntry(lk, null);
                writeLocalPersistedAttachments(sk, []);
                continue;
              }
            }
            if (sk.startsWith("conv:") && !isActiveBootLk) {
              continue;
            }
            const st = getScopeState(sk);
            st.deleted = false;
            st.deletedReason = "";
            st.text = txt;
            if (persistedAtts.length > 0) {
              st.attachments = mergeAttachmentsORSet(st.attachments || [], [], persistedAtts, []);
            }
            st.dirty = true;
            if (hasMedia) {
              processInlineMediaArray(sk, entry.media, isActiveBootLk);
            }
            flushScopeNow(sk, { keepalive: false });
          }
        }
      }

      renderAllUI();
    } catch (_) {
    } finally {
      if (currentPull !== pull) return;
      currentPull = null;
      if (opts.initial && partition === draftPartition()) {
        initialBootPullDone = true;
        for (const delayMs of [250, 700, 1400]) {
          setTimeout(() => {
            if (partition !== draftPartition()) return;
            attachLexicalUpdateListenerIfNeeded();
            hydrateActiveRouteIfClean(getActiveEffectiveScopeKey());
            renderAllUI();
          }, delayMs);
        }
      }
      if (pull.queued && partition === draftPartition()) {
        pullDraftsFromGateway({ initial: pull.initial });
      }
    }
  }

  async function deleteRemoteDraft(scopeKey) {
    if (!scopeKey) return;
    const st = getScopeState(scopeKey);
    cancelPushScope(scopeKey);
    abortInFlightPuts(scopeKey);
    const partition = draftPartition();
    const editVersion = st.editVersion;
    const seenBaseRev = Number(
      (st.conflict && st.conflict.serverDraft && st.conflict.serverDraft.rev) ||
      (st.serverDraft && st.serverDraft.rev) ||
      st.rev ||
      0
    );
    const delSeq = ++globalClientSeq;
    const delTs = nowServerMs();
    const params = new URLSearchParams({
      scopeKey,
      reason: "deleted",
      deviceId: DEVICE_ID,
      writerId: WRITER_ID,
      deviceLabel: DEVICE_LABEL,
      force: "1",
      clientTsMs: String(delTs),
      clientSeq: String(delSeq),
    });
    if (seenBaseRev > 0) {
      params.set("baseRev", String(seenBaseRev));
    }
    const activeNode = getActiveTargetNodeId();
    if (activeNode) {
      params.set("nodeId", activeNode);
    }
    let res, data;
    try {
      res = await nativeFetch(`${DRAFTS_ENDPOINT}?${params.toString()}`, {
        method: "DELETE",
        credentials: "same-origin",
      });
      data = await res.json();
    } catch (_) {}
    if (partition !== draftPartition() || scopeStates.get(scopeKey) !== st) return;

    const conflict = res?.status === 409;
    const sd = conflict ? data?.serverDraft : data?.draft;
    // The gateway explicitly returns {status:"ok",draft:null} when the
    // target was absent. An error or empty response is never confirmation.
    const absent = res?.ok && data?.status === "ok" && sd === null;
    const matchesScope = sd && sd.scopeKey === scopeKey && String(sd.nodeId || "") === activeNode;
    if (!absent && !(matchesScope && (conflict || (res?.ok && sd.deleted === true)))) {
      if (st.dirty && !st.conflict && !pushTimers.has(scopeKey)) schedulePushScope(scopeKey);
      showDraftToast(T.deleteFailed, true);
      return;
    }
    if (st.rev > (absent ? seenBaseRev : Number(sd.rev || 0))) return;

    if (conflict) {
      showDraftToast(T.conflictTitle(sd.updatedByDeviceLabel || T.otherDevice), true);
    }
    if (st.editVersion !== editVersion) {
      // The reply covers only the version visible when the trash button was
      // clicked. Preserve edits made while the gateway was processing it.
      if (sd) {
        st.rev = Math.max(st.rev, Number(sd.rev || 0));
        st.globalRev = Math.max(st.globalRev, Number(sd.globalRev || 0));
        st.serverDraft = sd;
      }
      st.dirty = true;
      if (conflict) {
        st.conflict = {
          serverDraft: sd,
          mergedAttachments: mergeAttachmentsORSet(sd.attachments, sd.removedAttachmentIds, st.attachments, st.removedAttachmentIds),
          localText: st.text,
          localAttachments: normalizeAttachmentList(st.attachments),
        };
      } else if (!pushTimers.has(scopeKey)) {
        schedulePushScope(scopeKey);
      }
      renderAllUI();
      return;
    }
    if (conflict) {
      recordSyncedMeta(st, sd);
      st.text = String(sd.text || "");
      st.richText = sd.richText || null;
      st.attachments = normalizeAttachmentList(sd.attachments || [], sd.nodeId);
      st.removedAttachmentIds = Array.isArray(sd.removedAttachmentIds) ? sd.removedAttachmentIds : [];
      st.dirty = false;
      st.conflict = null;
      renderAllUI();
      return;
    }
    writeLocalPersistedAttachments(scopeKey, []);
    applyRemoteDraft(sd || {
      scopeKey, nodeId: activeNode, rev: st.rev, updatedAtMs: delTs,
      deleted: true, deletedReason: "deleted",
    }, { silent: true, force: true });
  }

  // ---- Resume Remote Draft into Current Composer ----

  function resumeRemoteDraftIntoComposer(scopeKey) {
    const st = scopeStates.get(scopeKey);
    if (!st || st.deleted) return;
    const activeLk = getActiveLocalKey();
    const prevScope = getActiveEffectiveScopeKey();

    // Flush any unsaved edits on the previous scope first so nothing is lost
    if (prevScope && prevScope !== scopeKey) {
      const prevSt = getScopeState(prevScope);
      if (prevSt.dirty || pushTimers.has(prevScope)) {
        flushScopeNow(prevScope, { keepalive: false });
      }
    }

    // Bind draftScopeKey when resuming a session:* or different new:* scope
    const naturalScope = mapLocalKeyToScopeKey(activeLk);
    if (scopeKey !== naturalScope && (scopeKey.startsWith("session:") || scopeKey.startsWith("new:"))) {
      resumedScopeByLocalKey.set(activeLk, scopeKey);
    } else if (scopeKey === naturalScope) {
      resumedScopeByLocalKey.delete(activeLk);
    }

    const draftObj = st.serverDraft || {
      scopeKey,
      text: st.text,
      textHash: sha256TextPrefix(st.text || ""),
      richText: st.richText,
      attachments: st.attachments,
    };
    const editorStateJson = resolveEditorStateFromDraft(draftObj);
    const plainText = String(draftObj.text || "");

    // If resuming a conv:* draft into a DIFFERENT conversation, copy its text + attachments into current scope
    if (scopeKey.startsWith("conv:") && scopeKey !== naturalScope) {
      const targetSt = getScopeState(naturalScope);
      targetSt.editVersion = (targetSt.editVersion || 0) + 1;
      targetSt.text = plainText;
      targetSt.attachments = mergeAttachmentsORSet(targetSt.attachments, [], st.attachments, []);
      targetSt.dirty = true;
      writeLocalDraftEntry(activeLk, { editorStateJson, media: [] });
      applyTextToLiveEditor(plainText, { editorStateJson, userInitiated: true, keepFocus: true });
      schedulePushScope(naturalScope);
    } else {
      // Same scope OR bound session:*/new:* scope
      nativeDisplayedIdsByScope.delete(scopeKey);
      writeLocalDraftEntry(activeLk, { editorStateJson, media: [] });
      applyTextToLiveEditor(plainText, { editorStateJson, userInitiated: true, keepFocus: true });
    }

    inboxPopoverOpen = false;
    renderAllUI();
  }

  // ---- Conflict Banner Resolution Actions ----

  function resolveConflictUseRemote(scopeKey) {
    const st = scopeStates.get(scopeKey);
    if (!st || !st.conflict || !st.conflict.serverDraft) return;
    const remote = st.conflict.serverDraft;
    st.conflict = null;
    applyRemoteDraft(remote, { silent: true, userInitiated: true, keepFocus: true, force: true });
  }

  function resolveConflictKeepLocal(scopeKey) {
    const st = scopeStates.get(scopeKey);
    if (!st || !st.conflict || !st.conflict.serverDraft) return;
    const baseRev = Number(st.conflict.serverDraft.rev || st.rev || 0);
    st.editVersion = (st.editVersion || 0) + 1;
    st.conflict = null;
    st.dirty = true;
    renderConflictBanner();
    flushScopeNow(scopeKey, { baseRev, force: true, keepalive: false });
  }

  function resolveConflictMergeBoth(scopeKey) {
    const st = scopeStates.get(scopeKey);
    if (!st || !st.conflict || !st.conflict.serverDraft) return;
    const remote = st.conflict.serverDraft;
    const baseRev = Number(remote.rev || st.rev || 0);
    const live = scopeKey === getActiveEffectiveScopeKey() ? readLiveEditorSnapshot() : null;
    const localText = String(live ? live.text : (st.conflict.localText || st.text || ""));
    const remoteText = String(remote.text || "");

    let mergedText = "";
    if (!localText.trim()) mergedText = remoteText;
    else if (!remoteText.trim()) mergedText = localText;
    else if (localText.trim() === remoteText.trim()) mergedText = localText;
    else mergedText = localText.trim() + CONFLICT_MERGE_DIVIDER + remoteText.trim();

    const mergedAtts = mergeAttachmentsORSet(
      remote.attachments || [],
      remote.removedAttachmentIds || [],
      st.conflict.mergedAttachments && st.conflict.mergedAttachments.length > 0 ? st.conflict.mergedAttachments : st.attachments,
      st.removedAttachmentIds || []
    );

    const editorStateJson = buildLexicalEditorStateFromText(mergedText);
    st.editVersion = (st.editVersion || 0) + 1;
    st.conflict = null;
    st.text = mergedText;
    st.attachments = mergedAtts;
    st.dirty = true;

    const activeLk = getActiveLocalKey();
    const localKey = mapScopeKeyToLocalKey(scopeKey) || (scopeKey === getActiveEffectiveScopeKey() ? activeLk : null);
    if (localKey) {
      writeLocalDraftEntry(localKey, { editorStateJson, media: [] });
    }
    if (scopeKey === getActiveEffectiveScopeKey()) {
      applyTextToLiveEditor(mergedText, { editorStateJson, userInitiated: true, keepFocus: true });
    }
    renderAllUI();
    flushScopeNow(scopeKey, {
      baseRev,
      force: true,
      overrideText: mergedText,
      overrideEditorState: editorStateJson,
      overrideAttachments: mergedAtts,
      keepalive: false,
    });
  }

  // ---- SendUserCascadeMessage window.fetch Interceptor ----

  const nativeFetch = window.fetch.bind(window);
  const SEND_MSG_RE = /\/exa\.language_server_pb\.[^/]+\/SendUserCascadeMessage(?:\?|$)/;
  const START_CASCADE_RE = /\/exa\.language_server_pb\.[^/]+\/StartCascade(?:\?|$)/;

  function onStartCascadeDetected() {
    const activeLk = getActiveLocalKey();
    const resumedScope = resumedScopeByLocalKey.get(activeLk) || "";
    const naturalScope = mapLocalKeyToScopeKey(activeLk);
    if (getActiveCascadeId() || !isNewComposerScope(naturalScope)) return;
    const snap = (pendingSubmitIntent && Date.now() <= pendingSubmitIntent.until)
      ? pendingSubmitIntent
      : capturePreSubmitSnapshot();
    const now = Date.now();
    pendingStartCascadeIntent = {
      ...snap,
      sourceScope: naturalScope,
      resumedScope: snap.resumedScope || resumedScope,
      activeLk,
      isFromHome: true,
      at: now,
      until: now + 20000,
    };
    cancelPushScope(naturalScope);
    abortInFlightPuts(naturalScope);
    if (resumedScope && resumedScope !== naturalScope) {
      cancelPushScope(resumedScope);
      abortInFlightPuts(resumedScope);
    }
  }

  function collectEmbeddedAttachmentInfo(rawObj) {
    const embeddedIds = new Set();
    const embeddedShas = new Set();
    const nativeImageKeys = new Set();

    const scanText = (txt) => {
      if (typeof txt !== "string" || !txt) return;
      const re = /\b([0-9a-f]{16})-/gi;
      let m;
      while ((m = re.exec(txt)) !== null) embeddedIds.add(m[1].toLowerCase());
    };
    scanText(rawObj.text);
    if (Array.isArray(rawObj.items)) {
      for (const it of rawObj.items) {
        if (it && typeof it.text === "string") scanText(it.text);
      }
    }
    if (Array.isArray(rawObj.attachments)) {
      for (const it of rawObj.attachments) {
        const id = typeof it === "string" ? it : (it && it.id);
        if (typeof id === "string" && id.trim()) embeddedIds.add(id.trim().toLowerCase());
      }
    }
    const scanMedia = (arr, field) => {
      if (!Array.isArray(arr)) return;
      for (const item of arr) {
        if (!item || typeof item !== "object") continue;
        if (typeof item.uri === "string") scanText(item.uri);
        const b64 = item[field] || item.base64Data || (item.payload?.case === "inlineData" && item.payload.value);
        if (typeof b64 === "string" && b64.length > 0) {
          const bytes = decodeBase64ToBytes(b64);
          if (bytes && bytes.length > 0) {
            const sha = sha256Hex(bytes);
            embeddedShas.add(sha);
            embeddedIds.add(sha.slice(0, 16));
            if (arr === rawObj.media && String(item.mimeType || "").trim().toLowerCase().startsWith("image/")) {
              nativeImageKeys.add(sha);
              nativeImageKeys.add(sha.slice(0, 16));
            }
          }
        }
      }
    };
    scanMedia(rawObj.media, "inlineData");
    scanMedia(rawObj.images, "base64Data");
    return { embeddedIds, embeddedShas, nativeImageKeys };
  }

  async function readSendBody(input, init) {
    const body = init?.body ?? (typeof Request !== "undefined" && input instanceof Request ? input.clone() : null);
    if (typeof body === "string") return body;
    if (ArrayBuffer.isView(body)) return new Uint8Array(body.buffer, body.byteOffset, body.byteLength);
    if (body instanceof ArrayBuffer) return new Uint8Array(body);
    if (typeof body?.arrayBuffer === "function") return new Uint8Array(await body.arrayBuffer());
    return null;
  }

  // SendUserCascadeMessage: cascade_id = 1, repeated items = 2, item.text = 1.
  // Never assign a staged submission to an opaque or truncated protobuf by queue order.
  function readNativeSend(body) {
    if (!(body instanceof Uint8Array)) return null;
    const decoder = new TextDecoder("utf-8", { fatal: true });
    function fields(bytes, visit) {
      let pos = 0;
      const readVarint = () => {
        let value = 0;
        for (let shift = 0; shift < 70 && pos < bytes.length; shift += 7) {
          const b = bytes[pos++];
          value += (b & 127) * 2 ** shift;
          if (!(b & 128)) return value;
        }
        throw new Error("invalid varint");
      };
      while (pos < bytes.length) {
        const tag = readVarint();
        if (tag < 8 || tag > 0xffffffff) throw new Error("invalid tag");
        switch (tag & 7) {
          case 0: readVarint(); break;
          case 1: pos += 8; break;
          case 2: {
            const length = readVarint();
            if (length > bytes.length - pos) throw new Error("invalid length");
            visit(tag >>> 3, bytes.subarray(pos, pos + length));
            pos += length;
            break;
          }
          case 5: pos += 4; break;
          default: throw new Error("invalid wire type");
        }
      }
      if (pos !== bytes.length) throw new Error("truncated field");
    }
    try {
      let cid = "", text = "";
      fields(body, (id, data) => {
        if (id === 1) cid = decoder.decode(data);
        if (id === 2) fields(data, (field, value) => { if (field === 1) text += decoder.decode(value); });
      });
      return cid ? { cid, text } : null;
    } catch (_) { return null; }
  }

  function readHeaderValue(hdrs, lowerName) {
    if (!hdrs) return "";
    if (typeof hdrs.get === "function") {
      return String(hdrs.get(lowerName) || "").trim();
    }
    if (Array.isArray(hdrs)) {
      for (let i = 0; i < hdrs.length; i++) {
        const pair = hdrs[i];
        if (Array.isArray(pair) && pair.length >= 2 && String(pair[0] || "").toLowerCase() === lowerName) {
          return String(pair[1] || "").trim();
        }
      }
      return "";
    }
    if (typeof hdrs === "object") {
      const keys = Object.keys(hdrs);
      for (let i = 0; i < keys.length; i++) {
        if (keys[i].toLowerCase() === lowerName) {
          return String(hdrs[keys[i]] || "").trim();
        }
      }
    }
    return "";
  }

  function hasPreserveDraftHeader(input, init) {
    const fromInit = init && init.headers ? readHeaderValue(init.headers, "x-mgy-preserve-draft") : "";
    if (fromInit) return fromInit === "1";
    const isReq = typeof Request !== "undefined" && input instanceof Request;
    const fromReq = isReq && input.headers ? readHeaderValue(input.headers, "x-mgy-preserve-draft") : "";
    return fromReq === "1";
  }

  function rejectedReceipt(m) {
    if (!isPlainObject(m)) return false;
    if (m.ok === false || m.accepted === false || m.success === false || m.error) return true;
    if (m.code != null && !["", "ok", "0"].includes(String(m.code).trim().toLowerCase())) return true;
    return [m.httpStatus, m.statusCode, m.status].some(status => status != null &&
      (Number.isFinite(Number(status)) ? Number(status) >= 300 : !["", "ok", "success"].includes(String(status).toLowerCase())));
  }

  async function evaluateUpstreamSendOutcome(res, sendCtx, reqUrl) {
    if (!res) return "unconfirmed";
    const header = (name) => res.headers && typeof res.headers.get === "function"
      ? String(res.headers.get(name) || "").trim() : "";
    const status = header("x-mgy-send-status").toLowerCase();
    if (status === "unknown" || (!status && (res.status >= 500 || res.status === 408))) return "unconfirmed";
    if (!res.ok || (status && status !== "accepted" && status !== "replayed_accepted")) return "rejected";
    const echoed = header("x-client-message-id");
    if (echoed && echoed !== sendCtx.clientMsgId) return "unconfirmed";
    const ct = header("content-type").split(";")[0].toLowerCase();
    if (ct === "application/proto") return status || "unconfirmed";
    if (ct.includes("html")) return "unconfirmed";
    let body;
    try {
      const reader = typeof res.clone === "function" ? res.clone() : res;
      body = await reader.json();
    } catch (_) { return "unconfirmed"; }
    if (!isPlainObject(body)) return "unconfirmed";
    const parts = [body, body.result, body.end].filter(isPlainObject);
    if (parts.some(rejectedReceipt)) return "rejected";
    if (status) return status;
    for (const part of parts) {
      if (part.ok === true || part.accepted === true || part.success === true) return "accepted";
      for (const key of ["stepId", "messageId", "trajectoryId", "queuedMessageId", "turnId"]) {
        if (typeof part[key] === "string" && part[key].trim()) return "accepted";
      }
    }
    // A direct Connect unary Empty response is valid. Old gateway 200 {}
    // also represents dedup and supersession, so cannot confirm a submission.
    return Object.keys(body).length === 0 && !String(reqUrl).includes("/api/") ? "accepted" : "unconfirmed";
  }

  function resolveSingleSendDraftContext(
    targetCid,
    explicitClientId = "",
    targetNodeId = getActiveTargetNodeId(),
    wireText = null,
    nativePayloadClientId = ""
  ) {
    const convScope = targetCid ? ("conv:" + targetCid) : "";
    const activeCid = getActiveCascadeId();
    const activeLk = getActiveLocalKey();
    const activeNaturalScope = mapLocalKeyToScopeKey(activeLk);
    const isSendingFromHome = !activeCid && isNewComposerScope(activeNaturalScope);
    const recentNew = convScope ? consumeRecentNewSourceForConv(convScope) : null;
    const startIntentEligible = Boolean(
      pendingStartCascadeIntent &&
      Date.now() <= pendingStartCascadeIntent.until &&
      !userEditedCurrentRoute &&
      (!recentNew || !recentNew.sourceScope || pendingStartCascadeIntent.sourceScope === recentNew.sourceScope)
    );
    const startIntent = startIntentEligible ? pendingStartCascadeIntent : null;
    if (startIntent) pendingStartCascadeIntent = null;

    let resumedScope = "";
    if (targetCid && activeCid === targetCid) {
      resumedScope = resumedScopeByLocalKey.get(activeLk) || "";
    } else if (!activeCid) {
      resumedScope = resumedScopeByLocalKey.get(activeLk) || "";
    }
    if (!resumedScope) {
      resumedScope = (recentNew && recentNew.resumedScope) || (startIntent && startIntent.resumedScope) || "";
    }

    const homeSourceScope = (isSendingFromHome ? activeNaturalScope : "") ||
      (recentNew && recentNew.sourceScope) ||
      (startIntent && startIntent.sourceScope) ||
      "";

    const primaryDraftScope = resumedScope || homeSourceScope || convScope || activeNaturalScope;
    // When resuming an external draft (e.g. new:home) inside an existing conversation conv:<cid>,
    // ONLY consume/clear resumedScope — NEVER include or delete conv:<cid>'s own unsent draft!
    const exclusiveScope = Boolean(resumedScope && convScope && resumedScope !== convScope);
    const scopes = [];
    if (primaryDraftScope) scopes.push(primaryDraftScope);
    if (!exclusiveScope && convScope && convScope !== primaryDraftScope && !scopes.includes(convScope)) {
      scopes.push(convScope);
    }

    const now = Date.now();
    const partition = draftPartition(targetNodeId);
    const eligible = (intent) => intent && intent.partition === partition && now <= intent.until &&
      intent.scopes && scopes.some((sk) => intent.scopes.includes(sk));
    while (pendingSubmitQueue.length && now > pendingSubmitQueue[0].until) pendingSubmitQueue.shift();
    // The native host normally supplies no ID. Bind it to a single matching
    // submitted value before writing an ID. Never dequeue by scope or replace
    // the native payload with text from a different pending submission.
    const normalizeWireCandidateText = (s) =>
      String(s == null ? "" : s)
        .replace(/\r\n/g, "\n")
        .replace(/\u200b/g, "")
        .replace(/[ \t]+/g, " ")
        .trim();
    const stripLexicalMentionPrefixes = (s) =>
      normalizeWireCandidateText(s)
        .replace(/^(?:[@/][^\s]+\s+)+/, "")
        .trim();
    const wireMatchesCandidateText = (wire, cand) => {
      if (wire === null || wire === undefined) return false;
      const rawW = String(wire).replace(/\r\n/g, "\n");
      const rawC = String(cand == null ? "" : cand).replace(/\r\n/g, "\n");
      if (rawW === rawC) return true;
      const nw = normalizeWireCandidateText(rawW);
      const nc = normalizeWireCandidateText(rawC);
      if (nw === nc) return true;
      if (nw.length > 0) {
        const sc = stripLexicalMentionPrefixes(rawC);
        if (sc.length > 0 && nw === sc) return true;
      }
      return false;
    };

    const cleanExplicitId = String(explicitClientId || "").trim();
    const cleanPayloadId = String(nativePayloadClientId || "").trim();
    const candidates = pendingSubmitQueue.filter(eligible);
    if (eligible(startIntent) && !candidates.some(x => x.id === startIntent.id)) candidates.push(startIntent);
    let matching;
    if (cleanExplicitId) {
      matching = candidates.filter((item) => item.id === cleanExplicitId);
    } else {
      const payloadIdMatches = cleanPayloadId ? candidates.filter((item) => item.id === cleanPayloadId) : [];
      matching = payloadIdMatches.length > 0
        ? payloadIdMatches
        : candidates.filter((item) => wireMatchesCandidateText(wireText, item.text));
    }
    // If user double-pressed Enter on identical text, claim the latest matching intent and prune redundant older duplicates.
    const matchedSubmit = matching.length >= 1 ? matching[matching.length - 1] : null;
    // Only treat an unmatched ID as external/replay when it came from an explicit gateway/HTTP header (never Antigravity 2.42's native random payload.clientMessageId UUID!).
    const isExternalOrReplay = partition !== draftPartition() ||
      (!matchedSubmit && Boolean(cleanExplicitId || candidates.length));
    if (matchedSubmit) {
      const matchedIds = new Set(matching.map((m) => m.id));
      for (let i = pendingSubmitQueue.length - 1; i >= 0; i--) {
        if (matchedIds.has(pendingSubmitQueue[i].id)) {
          pendingSubmitQueue.splice(i, 1);
        }
      }
      if (pendingSubmitIntent && matchedIds.has(pendingSubmitIntent.id)) pendingSubmitIntent = null;
      if (matchedIds.size > 1) {
        const redundantIds = new Set([...matchedIds].filter((id) => id !== matchedSubmit.id));
        if (redundantIds.size > 0) {
          const pruned = loadRecoverableSubmissions(partition).filter((x) => !redundantIds.has(x.clientMsgId));
          saveRecoverableSubmissions(pruned, partition);
        }
      }
    }

    const preSubmitMaxClientSeq = (matchedSubmit && Number(matchedSubmit.preSubmitMaxClientSeq || 0) > 0)
      ? Number(matchedSubmit.preSubmitMaxClientSeq)
      : globalClientSeq;

    const byScope = new Map();
    for (const sk of scopes) {
      const st = scopeStates.get(sk);
      const curEditVer = Number((st && st.editVersion) || 0);
      const intentHasScope = Boolean(matchedSubmit && matchedSubmit.editVersionByScope && Object.prototype.hasOwnProperty.call(matchedSubmit.editVersionByScope, sk));
      const intentEditVer = intentHasScope ? Number(matchedSubmit.editVersionByScope[sk] || 0) : curEditVer;
      const useIntentSnap = Boolean(intentHasScope);

      if (!isExternalOrReplay && curEditVer <= intentEditVer) {
        cancelPushScope(sk);
        abortInFlightPuts(sk);
      }

      const sd = (st && st.serverDraft && !st.serverDraft.deleted) ? st.serverDraft : null;
      const frozenBaseRev = (useIntentSnap && matchedSubmit.syncedBaseRevByScope && matchedSubmit.syncedBaseRevByScope[sk] !== undefined)
        ? Number(matchedSubmit.syncedBaseRevByScope[sk] || 0)
        : ((useIntentSnap && matchedSubmit.baseRevByScope && matchedSubmit.baseRevByScope[sk] !== undefined)
            ? Number(matchedSubmit.baseRevByScope[sk] || 0)
            : (sd ? Number(sd.rev || getConfirmedScopeBaseRev(sk) || 0) : getConfirmedScopeBaseRev(sk)));
      const frozenEditVersion = useIntentSnap ? intentEditVer : curEditVer;
      const frozenOriginWriter = (useIntentSnap && matchedSubmit.syncedOriginWriterByScope && matchedSubmit.syncedOriginWriterByScope[sk])
        ? String(matchedSubmit.syncedOriginWriterByScope[sk])
        : ((useIntentSnap && matchedSubmit.originWriterByScope && matchedSubmit.originWriterByScope[sk])
            ? String(matchedSubmit.originWriterByScope[sk])
            : ((sd && sd.updatedByWriterId) ? String(sd.updatedByWriterId) : WRITER_ID));

      let frozenText = "";
      if (useIntentSnap && matchedSubmit) {
        if (matchedSubmit.textByScope && matchedSubmit.textByScope[sk] !== undefined) {
          frozenText = String(matchedSubmit.textByScope[sk] || "");
        } else if (sk === (matchedSubmit.primaryScope || primaryDraftScope)) {
          frozenText = String(matchedSubmit.text || "");
        } else if (st && !st.deleted && String(st.text || "") !== "") {
          frozenText = String(st.text);
        }
      } else if (!isExternalOrReplay && st && !st.deleted && String(st.text || "") !== "") {
        frozenText = String(st.text);
      } else if (!isExternalOrReplay && sk === getActiveEffectiveScopeKey()) {
        const live = readLiveEditorSnapshot();
        if (live && live.text && !isStaleRouteResidualText(sk, live.text)) frozenText = String(live.text);
      }

      let frozenEditorState = null;
      if (useIntentSnap && matchedSubmit) {
        if (matchedSubmit.editorStateByScope && isValidLexicalEditorState(matchedSubmit.editorStateByScope[sk])) {
          frozenEditorState = matchedSubmit.editorStateByScope[sk];
        } else if (sk === (matchedSubmit.primaryScope || primaryDraftScope) && isValidLexicalEditorState(matchedSubmit.editorStateJson)) {
          frozenEditorState = matchedSubmit.editorStateJson;
        }
      }
      if (!frozenEditorState) {
        frozenEditorState = (!isExternalOrReplay && st && isValidLexicalEditorState(st.editorStateJson))
          ? st.editorStateJson
          : buildLexicalEditorStateFromText(frozenText);
      }

      const rawFrozenAtts = (useIntentSnap && matchedSubmit && matchedSubmit.attachmentsByScope && Array.isArray(matchedSubmit.attachmentsByScope[sk]))
        ? cloneAttachmentsList(matchedSubmit.attachmentsByScope[sk])
        : ((!isExternalOrReplay && st && !st.deleted && Array.isArray(st.attachments) && st.attachments.length > 0)
            ? cloneAttachmentsList(st.attachments)
            : []);
      const frozenAtts = rawFrozenAtts.filter((a) => {
        const attNode = String((a && a.nodeId) || "").trim();
        if (attNode !== targetNodeId) {
          return false;
        }
        return true;
      });

      let syncedTextHash = "";
      if (useIntentSnap && matchedSubmit && matchedSubmit.syncedTextHashByScope && matchedSubmit.syncedTextHashByScope[sk]) {
        syncedTextHash = String(matchedSubmit.syncedTextHashByScope[sk]);
      } else if (sd) {
        syncedTextHash = String(sd.textHash || sha256TextPrefix(String(sd.text || "").replace(/\r\n/g, "\n")));
      } else if (st && st.lastSyncedTextHash && frozenBaseRev > 0) {
        syncedTextHash = String(st.lastSyncedTextHash);
      }

      let syncedAttachmentIds = null;
      if (useIntentSnap && matchedSubmit && matchedSubmit.syncedAttachmentIdsByScope && Array.isArray(matchedSubmit.syncedAttachmentIdsByScope[sk])) {
        syncedAttachmentIds = matchedSubmit.syncedAttachmentIdsByScope[sk].slice();
      } else if (sd) {
        const sdAtts = normalizeAttachmentList(sd.attachments || [], sd.nodeId);
        const submittedIds = new Set(frozenAtts.map((a) => String((a && a.attachmentId) || "").trim().toLowerCase()).filter(Boolean));
        const removedIds = new Set(((st && st.removedAttachmentIds) || []).map((x) => String(x || "").trim().toLowerCase()).filter(Boolean));
        const hasUnconsumed = sdAtts.some((a) => {
          const aid = a.attachmentId.toLowerCase();
          return !submittedIds.has(aid) && !removedIds.has(aid);
        });
        if (!hasUnconsumed) {
          syncedAttachmentIds = sdAtts.map((a) => a.attachmentId.toLowerCase());
        }
      }

      const hadRemote = Boolean(
        frozenBaseRev > 0 ||
        (useIntentSnap && matchedSubmit && matchedSubmit.hadRemoteByScope && matchedSubmit.hadRemoteByScope[sk]) ||
        (!isExternalOrReplay && st && st.serverDraft && !st.serverDraft.deleted)
      );

      byScope.set(sk, {
        scopeKey: sk,
        baseRev: frozenBaseRev,
        originWriterId: frozenOriginWriter,
        syncedTextHash,
        syncedAttachmentIds,
        preSubmitMaxClientSeq,
        editVersion: frozenEditVersion,
        text: frozenText,
        editorStateJson: frozenEditorState,
        attachments: frozenAtts,
        hadRemote,
      });
    }

    const sendCtx = {
      clientMsgId: cleanExplicitId || cleanPayloadId || (matchedSubmit && matchedSubmit.id) || newSubmitId(),
      wireClientMessageId: cleanPayloadId,
      partition,
      fromFrozenSubmit: Boolean(matchedSubmit),
      isExternalOrReplay,
      preSubmitMaxClientSeq,
      targetNodeId,
      targetCid,
      convScope,
      primaryDraftScope,
      exclusiveScope,
      extraDraftScopeKey: (convScope && primaryDraftScope && primaryDraftScope !== convScope) ? primaryDraftScope : "",
      scopes,
      byScope,
      activeLk: (recentNew && recentNew.activeLk) || activeLk,
      resumedScope,
      isSendingFromHome: Boolean(isSendingFromHome || homeSourceScope),
      at: now,
    };
    stageRecoverableSubmission(sendCtx, matchedSubmit?.id);
    return sendCtx;
  }

  function incrementInFlightHttpSend(scopes) {
    for (const sk of scopes) {
      if (!sk) continue;
      inFlightHttpSendsByScope.set(sk, (inFlightHttpSendsByScope.get(sk) || 0) + 1);
    }
  }

  function decrementInFlightHttpSend(scopes) {
    for (const sk of scopes) {
      if (!sk) continue;
      const next = (inFlightHttpSendsByScope.get(sk) || 0) - 1;
      if (next > 0) inFlightHttpSendsByScope.set(sk, next);
      else inFlightHttpSendsByScope.delete(sk);
    }
  }

  function sendConditionalSentDelete(scopeKey, frozenBaseRev, frozenEditVersion, serverNow, condOpts = {}) {
    const hasBaseRev = Number(frozenBaseRev) > 0;
    const sentTextHash = condOpts && condOpts.sentTextHash ? String(condOpts.sentTextHash) : "";
    const sentAttIds = (condOpts && Array.isArray(condOpts.sentAttachmentIds)) ? condOpts.sentAttachmentIds.filter(Boolean) : [];
    if (!scopeKey || (!hasBaseRev && !sentTextHash && sentAttIds.length === 0)) {
      return Promise.resolve();
    }
    const partition = draftPartition();
    const originNode = getActiveTargetNodeId();
    const execDeleteAttempt = async (attemptBaseRev, attemptOriginWriter, attemptTextHash, attemptAttIds, isRetry) => {
      if (partition !== draftPartition()) return;
      const curBefore = scopeStates.get(scopeKey);
      // If user already started a newer edit before this queued DELETE ran, skip DELETE so newer draft is never wiped!
      if (curBefore && Number(curBefore.editVersion || 0) > Number(frozenEditVersion || 0)) {
        return;
      }
      const attemptHasBaseRev = Number(attemptBaseRev) > 0;
      const delSeq = ++globalClientSeq;
      const qs = new URLSearchParams({
        scopeKey,
        reason: "sent",
        deviceId: DEVICE_ID,
        writerId: WRITER_ID,
        deviceLabel: DEVICE_LABEL,
        clientTsMs: String(serverNow || nowServerMs()),
        clientSeq: String(delSeq),
      });
      if (originNode) {
        qs.set("nodeId", originNode);
        qs.set("originNodeId", originNode);
      }
      if (attemptTextHash) qs.set("sentTextHash", attemptTextHash);
      if (attemptAttIds.length) qs.set("sentAttachmentIds", attemptAttIds.join(","));
      if (attemptHasBaseRev) {
        qs.set("baseRev", String(Number(attemptBaseRev)));
        if (attemptOriginWriter) {
          qs.set("originWriterId", String(attemptOriginWriter));
        }
      } else {
        qs.set("originWriterId", attemptOriginWriter ? String(attemptOriginWriter) : WRITER_ID);
      }
      try {
        const res = await nativeFetch(`${DRAFTS_ENDPOINT}?${qs.toString()}`, {
          method: "DELETE",
          credentials: "same-origin",
          keepalive: true,
        });
        if (!res) return;
        let data = null;
        if (typeof res.json === "function") {
          try { data = await res.json(); } catch (_) {}
        }
        if (partition !== draftPartition()) return;
        const cur = getScopeState(scopeKey);
        if (res.status === 409) {
          const sDraft = data && (data.serverDraft || data.draft);
          // Controlled single retry ONLY when an in-flight PUT from THIS exact tab session (WRITER_ID)
          // issued BEFORE Enter (clientSeq <= preSubmitMaxClientSeq) landed right before abortInFlightPuts,
          // and the user has performed zero post-Enter local edits on the same node.
          const maxPreSeq = Number((condOpts && condOpts.preSubmitMaxClientSeq) || 0);
          if (
            !isRetry &&
            sDraft &&
            !sDraft.deleted &&
            Number(sDraft.rev || 0) > 0 &&
            String(sDraft.updatedByWriterId || "") === WRITER_ID &&
            maxPreSeq > 0 &&
            Number(sDraft.clientSeq || 0) <= maxPreSeq &&
            Number(cur.editVersion || 0) === Number(frozenEditVersion || 0) &&
            !getActiveQueuedEditGuard(scopeKey) &&
            String(sDraft.nodeId || "") === String(originNode || "")
          ) {
            const retryHash = String(sDraft.textHash || sha256TextPrefix(String(sDraft.text || "").replace(/\r\n/g, "\n")));
            const retryAttIds = normalizeAttachmentList(sDraft.attachments || [], sDraft.nodeId).map((a) => a.attachmentId.toLowerCase());
            await execDeleteAttempt(Number(sDraft.rev), WRITER_ID, retryHash, retryAttIds, true);
            return;
          }
          // Cross-tab or cross-device newer draft exists: align rev & serverDraft, NEVER retry with force=1!
          if (sDraft) {
            const sRev = Number(sDraft.rev || 0);
            if (sRev > cur.rev) cur.rev = sRev;
            if (Number(sDraft.globalRev || 0) > cur.globalRev) {
              cur.globalRev = Number(sDraft.globalRev || 0);
            }
            cur.serverDraft = sDraft;
            persistedRevs[scopeKey] = {
              ...(persistedRevs[scopeKey] || {}),
              rev: cur.rev,
              globalRev: cur.globalRev,
              deleted: Boolean(sDraft.deleted),
              deletedReason: String(sDraft.deletedReason || ""),
            };
            savePersistedMeta();
          }
          return;
        }
        if (res.ok && data && data.draft) {
          const dRev = Number(data.draft.rev || 0);
          if (dRev > cur.rev) cur.rev = dRev;
          if (Number(data.draft.globalRev || 0) > cur.globalRev) {
            cur.globalRev = Number(data.draft.globalRev || 0);
          }
          if (Number(cur.editVersion || 0) === Number(frozenEditVersion || 0) && !cur.dirty && !getActiveQueuedEditGuard(scopeKey)) {
            recordSyncedMeta(cur, data.draft);
            if (condOpts && condOpts.autoReconcileRendered) {
              cur.text = "";
              cur.editorStateJson = null;
              cur.richText = null;
              cur.attachments = [];
              cur.removedAttachmentIds = [];
              cur.conflict = null;
              cur.deleted = true;
              cur.deletedReason = "sent";
              cur.lastSyncedTextHash = sha256TextPrefix("");
              cur.lastSyncedAttSig = "";
              writeLocalPersistedAttachments(scopeKey, []);
              nativeDisplayedIdsByScope.delete(scopeKey);
              trackedNativeAttachments = trackedNativeAttachments.filter((t) => t.scopeKey !== scopeKey);
              lastAppliedToEditorByScope.delete(scopeKey);
              pendingLiveApplyByScope.delete(scopeKey);
              const mappedLk = mapScopeKeyToLocalKey(scopeKey);
              if (mappedLk) {
                writeLocalDraftEntry(mappedLk, null);
                if (resumedScopeByLocalKey.get(mappedLk) === scopeKey) {
                  resumedScopeByLocalKey.delete(mappedLk);
                }
              }
              if (scopeKey === getActiveEffectiveScopeKey()) {
                applyTextToLiveEditor("", { userInitiated: false });
                lastLiveEditorSnap = {
                  scopeKey,
                  text: "",
                  editorStateJson: buildLexicalEditorStateFromText(""),
                  at: Date.now(),
                };
              }
              renderAllUI();
            }
          } else {
            persistedRevs[scopeKey] = {
              ...(persistedRevs[scopeKey] || {}),
              rev: cur.rev,
              globalRev: cur.globalRev,
            };
            savePersistedMeta();
          }
        }
      } catch (_) {}
    };
    return enqueueScopeNetworkOp(scopeKey, () => execDeleteAttempt(
      frozenBaseRev,
      (condOpts && condOpts.originWriterId) ? String(condOpts.originWriterId) : "",
      sentTextHash,
      sentAttIds,
      false
    ), { kind: "delete" });
  }

  function confirmScopesSent(ctx, opts = {}) {
    if (!ctx || !Array.isArray(ctx.scopes) || ctx.scopes.length === 0) return;
    if (ctx.isExternalOrReplay) return;
    clearRecoverableSubmissionOnAccept(ctx);
    if (ctx.partition !== undefined && ctx.partition !== draftPartition()) return;
    untrackActiveSendContext(ctx);
    const now = Date.now();
    const serverNow = nowServerMs();
    let anyUneditedCleared = false;

    for (const sk of ctx.scopes) {
      const snap = (ctx.byScope && ctx.byScope.get(sk)) || null;
      const st = getScopeState(sk);
      const frozenEditVer = snap ? Number(snap.editVersion || 0) : Number(st.editVersion || 0);
      // Strictly use the frozen baseRev from the time of submission — NEVER Math.max with getLatestKnownRev(sk)!
      const frozenBaseRev = snap ? Number(snap.baseRev || 0) : getConfirmedScopeBaseRev(sk);
      const priorText = snap ? String(snap.text || "") : String(st.text || "");
      const priorAtts = (snap && Array.isArray(snap.attachments))
        ? snap.attachments
        : (Array.isArray(st.attachments) ? st.attachments : []);
      const priorAttIds = priorAtts.map((a) => String((a && a.attachmentId) || "").trim().toLowerCase()).filter(Boolean);
      const priorHash = priorText.trim() !== "" || priorAttIds.length ? sha256TextPrefix(priorText.replace(/\r\n/g, "\n")) : "";
      const deleteTextHash = (frozenBaseRev > 0 && snap && snap.syncedTextHash) ? String(snap.syncedTextHash) : priorHash;
      const deleteAttIds = (frozenBaseRev > 0 && snap && Array.isArray(snap.syncedAttachmentIds)) ? snap.syncedAttachmentIds : priorAttIds;
      const preSubmitMaxClientSeq = Number((snap && snap.preSubmitMaxClientSeq) || ctx.preSubmitMaxClientSeq || 0);

      pendingWsSendByScope.delete(sk);

      // N06 guard: if the user typed or attached new content AFTER the send started, preserve their new edits!
      if (Number(st.editVersion || 0) > frozenEditVer) {
        submitSuppressionByScope.delete(sk);
        st.deleted = false;
        st.deletedReason = "";
        st.dirty = true;
        flushScopeNow(sk, { keepalive: false });
        continue;
      }

      let effectiveBaseRev = frozenBaseRev;
      let effectiveDeleteTextHash = deleteTextHash;
      let effectiveDeleteAttIds = deleteAttIds;
      let effectiveOriginWriter = snap ? snap.originWriterId : "";

      // If another revision arrived while our send was queued/in-flight:
      // - If it was ONLY our own pre-Enter in-flight PUT (same WRITER_ID, clientSeq <= preSubmitMaxClientSeq,
      //   zero post-Enter edits), adopt its rev/hash/attachments and proceed with normal send cleanup.
      // - Otherwise (true cross-tab or cross-device newer edit), keep newer remote state in memory while
      //   issuing only a strict conditional DELETE at frozenBaseRev.
      if (!st.deleted && frozenBaseRev > 0 && Number(st.rev || 0) > frozenBaseRev) {
        const sdCur = st.serverDraft;
        const isOwnPreSubmitAdvance = Boolean(
          sdCur &&
          !sdCur.deleted &&
          Number(sdCur.rev || 0) === Number(st.rev || 0) &&
          String(sdCur.updatedByWriterId || "") === WRITER_ID &&
          preSubmitMaxClientSeq > 0 &&
          Number(sdCur.clientSeq || 0) > 0 &&
          Number(sdCur.clientSeq || 0) <= preSubmitMaxClientSeq &&
          Number(st.editVersion || 0) === frozenEditVer
        );
        if (isOwnPreSubmitAdvance) {
          effectiveBaseRev = Number(sdCur.rev);
          effectiveOriginWriter = WRITER_ID;
          effectiveDeleteTextHash = String(
            sdCur.textHash || sha256TextPrefix(String(sdCur.text || "").replace(/\r\n/g, "\n"))
          );
          effectiveDeleteAttIds = normalizeAttachmentList(sdCur.attachments || [], sdCur.nodeId).map(
            (a) => a.attachmentId.toLowerCase()
          );
        } else {
          if (opts.sendConditionalDelete !== false) {
            sendConditionalSentDelete(sk, frozenBaseRev, frozenEditVer, serverNow, {
              sentTextHash: deleteTextHash,
              sentAttachmentIds: deleteAttIds,
              originWriterId: snap ? snap.originWriterId : "",
              preSubmitMaxClientSeq,
            });
          }
          continue;
        }
      }

      anyUneditedCleared = true;
      cancelPushScope(sk);
      abortInFlightPuts(sk);
      clearQueuedEditGuard(sk);
      const alreadySentDeleted = Boolean(st.deleted && st.deletedReason === "sent" && !st.dirty);

      localSentMetaByScope.set(sk, { at: now, serverAt: serverNow, prevRev: frozenBaseRev });
      submitSuppressionByScope.set(sk, {
        at: now,
        serverAt: serverNow,
        textHash: priorHash || sha256TextPrefix(""),
        normText: normalizeSubmitText(priorText),
        until: now + SUBMIT_SUPPRESS_TTL_MS,
      });

      st.text = "";
      st.editorStateJson = null;
      st.richText = null;
      st.attachments = [];
      st.removedAttachmentIds = [];
      st.dirty = false;
      st.conflict = null;
      st.deleted = true;
      st.deletedReason = "sent";
      st.lastSyncedTextHash = sha256TextPrefix("");
      st.lastSyncedAttSig = "";

      persistedRevs[sk] = {
        ...(persistedRevs[sk] || {}),
        rev: Math.max(Number(st.rev || 0), frozenBaseRev),
        globalRev: Number(st.globalRev || (persistedRevs[sk] && persistedRevs[sk].globalRev) || 0),
        textHash: sha256TextPrefix(""),
        attSig: "",
        updatedAtMs: serverNow,
        deleted: true,
        deletedReason: "sent",
        submittedTextHash: priorHash || (persistedRevs[sk] && persistedRevs[sk].submittedTextHash) || "",
      };
      savePersistedMeta();

      nativeDisplayedIdsByScope.delete(sk);
      trackedNativeAttachments = trackedNativeAttachments.filter((t) => t.scopeKey !== sk);
      writeLocalPersistedAttachments(sk, []);
      lastAppliedToEditorByScope.delete(sk);
      pendingLiveApplyByScope.delete(sk);
      if (lastLiveEditorSnap && lastLiveEditorSnap.scopeKey === sk) {
        lastLiveEditorSnap = { scopeKey: sk, text: "", editorStateJson: buildLexicalEditorStateFromText(""), at: now };
      }

      const mappedLk = mapScopeKeyToLocalKey(sk);
      if (mappedLk) {
        writeLocalDraftEntry(mappedLk, null);
      }

      const hasPriorDraft = Boolean(effectiveBaseRev > 0 || effectiveDeleteTextHash || effectiveDeleteAttIds.length > 0 || (snap && snap.hadRemote));
      if (opts.sendConditionalDelete !== false && !alreadySentDeleted && hasPriorDraft) {
        sendConditionalSentDelete(sk, effectiveBaseRev, frozenEditVer, serverNow, {
          sentTextHash: effectiveDeleteTextHash,
          sentAttachmentIds: effectiveDeleteAttIds,
          originWriterId: effectiveOriginWriter,
          preSubmitMaxClientSeq,
        });
      }
    }

    if (ctx.resumedScope) {
      resumedScopeByLocalKey.delete(ctx.activeLk);
    }
    if (anyUneditedCleared && (ctx.isSendingFromHome || ctx.scopes.some(isNewComposerScope))) {
      writeLocalDraftEntry("__home__", null);
      resumedScopeByLocalKey.delete("__home__");
    }
    if (anyUneditedCleared) {
      userEditedCurrentRoute = false;
    }
    renderAllUI();
  }

  function restoreScopesAfterRejectedSend(ctx, unconfirmed = false) {
    if (!ctx || !Array.isArray(ctx.scopes) || ctx.scopes.length === 0) return;
    if (ctx.isExternalOrReplay) return;
    // A lost response does not stop a detached gateway request. Keep its
    // original in_flight record eligible for receipt checks after reconnect.
    if (!unconfirmed) markRecoverableSubmissionFailed(ctx);
    if (ctx.partition !== undefined && ctx.partition !== draftPartition()) return;
    untrackActiveSendContext(ctx);
    const activeScope = getActiveEffectiveScopeKey();

    for (const sk of ctx.scopes) {
      pendingWsSendByScope.delete(sk);
      submitSuppressionByScope.delete(sk);
      if (pendingStartCascadeIntent && (pendingStartCascadeIntent.sourceScope === sk || pendingStartCascadeIntent.resumedScope === sk)) {
        pendingStartCascadeIntent = null;
      }
      if (pendingHomeWsSend && pendingHomeWsSend.sourceScope === sk) {
        pendingHomeWsSend = null;
      }
      const snap = ctx.byScope ? ctx.byScope.get(sk) : null;
      if (!snap) continue;
      const st = getScopeState(sk);
      // Only restore frozen draft into live composer if user did not enter newer edits while failed send was in flight;
      // if user DID enter newer edits, keep newer edits active and ensure they schedule a save while the failed copy
      // remains persisted in RECOVERABLE_SENDS_KEY!
      if (Number(st.editVersion || 0) !== Number(snap.editVersion || 0)) {
        if (st.dirty && !pushTimers.has(sk)) {
          schedulePushScope(sk);
        }
        continue;
      }
      st.deleted = false;
      st.deletedReason = "";
      if (!st.text && snap.text) {
        st.text = snap.text;
        st.editorStateJson = snap.editorStateJson || buildLexicalEditorStateFromText(snap.text);
      }
      if ((!Array.isArray(st.attachments) || st.attachments.length === 0) && Array.isArray(snap.attachments) && snap.attachments.length > 0) {
        st.attachments = cloneAttachmentsList(snap.attachments);
      }
      const lk = mapScopeKeyToLocalKey(sk) || (sk === activeScope ? getActiveLocalKey() : null);
      if (lk && (st.text || (Array.isArray(st.attachments) && st.attachments.length > 0))) {
        const es = isValidLexicalEditorState(st.editorStateJson)
          ? st.editorStateJson
          : buildLexicalEditorStateFromText(st.text || "");
        writeLocalDraftEntry(lk, { editorStateJson: es, media: [] });
      }
      if (sk === activeScope && snap.text) {
        const live = readLiveEditorSnapshot();
        if (!live || live.text === "") {
          applyTextToLiveEditor(snap.text, {
            editorStateJson: snap.editorStateJson,
            userInitiated: true,
            keepFocus: true,
          });
        }
      }
      if (st.dirty && !pushTimers.has(sk)) {
        schedulePushScope(sk);
      }
    }
    renderAllUI();
  }

  async function dispatchDraftSend(input, init, rawUrl, ctx) {
    const headers = init.headers;
    if (!headers.has("x-client-message-id")) headers.set("X-Client-Message-Id", ctx.clientMsgId);
    if (ctx.isExternalOrReplay) return nativeFetch(input, init);

    const primary = ctx.byScope.get(ctx.primaryDraftScope);
    if (primary?.baseRev) {
      headers.set("X-Mgy-Draft-Base-Rev", String(primary.baseRev));
      if (primary.syncedTextHash) headers.set("X-Mgy-Draft-Synced-Text-Hash", String(primary.syncedTextHash));
      const preSeq = Number(primary.preSubmitMaxClientSeq || ctx.preSubmitMaxClientSeq || 0);
      if (preSeq > 0) headers.set("X-Mgy-Draft-Pre-Submit-Seq", String(preSeq));
      const consumedAtts = Array.isArray(primary.syncedAttachmentIds)
        ? primary.syncedAttachmentIds
        : (Array.isArray(primary.attachments)
            ? primary.attachments.map((a) => String((a && a.attachmentId) || "").trim().toLowerCase())
            : []);
      const sortedHttpAttIds = Array.from(new Set(consumedAtts.map((id) => String(id || "").trim().toLowerCase()).filter(Boolean))).sort();
      if (sortedHttpAttIds.length > 0) headers.set("X-Mgy-Draft-Sent-Attachments", sortedHttpAttIds.join(","));
    }
    headers.set("X-Mgy-Draft-Origin-Writer", primary?.originWriterId || WRITER_ID);
    if (ctx.extraDraftScopeKey) headers.set("X-Mgy-Draft-Scope", ctx.extraDraftScopeKey);
    if (ctx.exclusiveScope) headers.set("X-Mgy-Draft-Exclusive-Scope", "1");

    trackActiveSendContext(ctx);
    incrementInFlightHttpSend(ctx.scopes);
    let res;
    try {
      res = await nativeFetch(input, init);
    } catch (err) {
      // Keep the frozen copy in the inbox. Do not reinsert a possibly
      // delivered message into the composer without checking its receipt.
      if (ctx.partition === draftPartition()) {
        const hasCopy = loadRecoverableSubmissions(ctx.partition).some(x =>
          x.clientMsgId === ctx.clientMsgId && x.status === "in_flight"
        );
        if (hasCopy) untrackActiveSendContext(ctx);
        else restoreScopesAfterRejectedSend(ctx, true); // storage unavailable
      }
      throw err;
    } finally {
      if (ctx.partition === draftPartition()) {
        decrementInFlightHttpSend(ctx.scopes);
        if (!res) renderInboxBadgeAndPopover();
      }
    }
    const outcome = await evaluateUpstreamSendOutcome(res, ctx, rawUrl);
    if (outcome === "accepted") {
      confirmScopesSent(ctx, { sendConditionalDelete: true });
    } else if (outcome === "replayed_accepted" && ctx.fromFrozenSubmit) {
      confirmScopesSent(ctx, { sendConditionalDelete: false });
    } else {
      restoreScopesAfterRejectedSend(ctx, outcome === "unconfirmed");
    }
    return res;
  }

  window.fetch = async function (input, init) {
    // Never fall through to a second native fetch when preparing or
    // dispatching a send throws.
    const isReq = typeof Request !== "undefined" && input instanceof Request;
    const rawUrl = typeof input === "string" ? input : (isReq ? input.url : String(input || ""));
    const method = String((init && init.method) || (isReq && input.method) || "GET").toUpperCase();
    if (method === "POST" && START_CASCADE_RE.test(rawUrl)) {
      onStartCascadeDetected();
    }
    if (method === "POST" && SEND_MSG_RE.test(rawUrl)) {
      if (hasPreserveDraftHeader(input, init)) {
        return nativeFetch.apply(window, arguments);
      }
      const requestHeaders = new Headers(init?.headers || (isReq ? input.headers : undefined));
      const sendNode = requestHeaders.get("x-mgy-target-node") || extractTargetNodeFromUrl(rawUrl);
      const sendPartition = draftPartition(sendNode);
      if (sendPartition !== draftPartition()) return nativeFetch.apply(window, arguments);
      const body = await readSendBody(input, init);
      if (sendPartition !== draftPartition()) {
        // The host resolves its route at dispatch time. Refuse to deliver
        // the previous partition's request on the newly selected route.
        throw new DOMException("Draft route changed", "AbortError");
      }
      const bodyText = typeof body === "string" ? body : body ? new TextDecoder().decode(body) : "";
      if (bodyText && bodyText.trim().startsWith("{")) {
        let payload = null;
        try { payload = JSON.parse(bodyText); } catch (_) { payload = null; }
        if (isPlainObject(payload) && typeof payload.cascadeId === "string" && payload.cascadeId.trim()) {
          const targetCid = payload.cascadeId.trim();
          const incomingHdrs = requestHeaders;
          const explicitReqClientId = String(
            incomingHdrs.get("x-client-message-id") ||
            incomingHdrs.get("x-mgy-client-msg-id") ||
            incomingHdrs.get("idempotency-key") ||
            ""
          ).trim();
          const nativePayloadClientId = String(
            payload.clientMessageId ||
            (isPlainObject(payload.metadata) && payload.metadata.clientMessageId) ||
            ""
          ).trim();
          const wireText = Array.isArray(payload.items)
            ? payload.items.map(item => String(item?.text || "")).join("")
            : (typeof payload.text === "string" ? payload.text : null);
          const sendCtx = resolveSingleSendDraftContext(targetCid, explicitReqClientId, sendNode, wireText, nativePayloadClientId);
          const primarySnap = sendCtx.byScope.get(sendCtx.primaryDraftScope);
          const primaryAtts = (primarySnap ? primarySnap.attachments : []).filter((a) => {
            const attNode = String((a && a.nodeId) || "").trim();
            if (attNode !== sendNode) return false;
            return true;
          });

          let modified = false;
          if (sendCtx.fromFrozenSubmit && primarySnap) {
            const frozenAttachPayload = [];
            const seenFrozen = new Set();
            for (const a of primaryAtts) {
              const id = String(a.attachmentId || "").toLowerCase();
              if (!id || seenFrozen.has(id)) continue;
              seenFrozen.add(id);
              frozenAttachPayload.push({ id });
            }
            if (frozenAttachPayload.length > 0) {
              payload.attachments = frozenAttachPayload.slice(0, MAX_ATTACHMENTS_PER_MSG);
              modified = true;
            } else if (Array.isArray(payload.attachments) && payload.attachments.length > 0) {
              delete payload.attachments;
              modified = true;
            }
          } else if (!sendCtx.isExternalOrReplay) {
            const { embeddedIds, embeddedShas } = collectEmbeddedAttachmentInfo(payload);
            const toAttach = [];
            const seenAttach = new Set();
            for (const a of primaryAtts) {
              const id = String(a.attachmentId || "").toLowerCase();
              const sha = String(a.sha256 || "").toLowerCase();
              if (!id || seenAttach.has(id)) continue;
              if (embeddedIds.has(id) || (sha && embeddedShas.has(sha))) continue;
              seenAttach.add(id);
              toAttach.push({ id });
            }
            if (toAttach.length > 0) {
              const existing = Array.isArray(payload.attachments) ? payload.attachments : [];
              const remainingSlots = Math.max(0, MAX_ATTACHMENTS_PER_MSG - existing.length);
              if (remainingSlots > 0) {
                payload.attachments = [...existing, ...toAttach.slice(0, remainingSlots)];
                modified = true;
              }
            }
          }

          if (!sendCtx.isExternalOrReplay && sendCtx.extraDraftScopeKey) {
            payload.draftScopeKey = sendCtx.extraDraftScopeKey;
            if (!Array.isArray(payload.attachments)) {
              payload.attachments = [];
            }
            modified = true;
          }

          const nextInit = { ...(init || {}), method: "POST", headers: incomingHdrs };
          if (modified) {
            nextInit.body = JSON.stringify(payload);
            incomingHdrs.delete("content-length");
          }
          if (!incomingHdrs.has("content-type")) incomingHdrs.set("content-type", "application/json");
          return dispatchDraftSend(input, nextInit, rawUrl, sendCtx);
        }
      } else {
        // Binary Protobuf SendUserCascadeMessage (Desktop Web native ConnectRPC transport)
        const native = readNativeSend(body);
        const targetCid = native?.cid || getActiveCascadeId();
        const hdrs = requestHeaders;
        const explicit = hdrs.get("x-client-message-id") || hdrs.get("x-mgy-client-msg-id") || hdrs.get("idempotency-key") || "";
        const sendCtx = resolveSingleSendDraftContext(targetCid, explicit, sendNode, native?.text ?? null);
        return dispatchDraftSend(input, { ...(init || {}), headers: hdrs }, rawUrl, sendCtx);
      }
    }
    return nativeFetch.apply(window, arguments);
  };

  function markScopesSentLocally(candidateScopes, activeLk, resumedScope, isSendingFromHome, sendDeleteFallback, submittedTextHint) {
    const scopes = Array.isArray(candidateScopes) ? candidateScopes.filter(Boolean) : [];
    const byScope = new Map();
    for (const sk of scopes) {
      const st = scopeStates.get(sk);
      const baseRev = getConfirmedScopeBaseRev(sk);
      byScope.set(sk, {
        scopeKey: sk,
        baseRev,
        editVersion: Number((st && st.editVersion) || 0),
        text: String(submittedTextHint !== undefined ? submittedTextHint : ((st && st.text) || "")),
        editorStateJson: (st && st.editorStateJson) || null,
        attachments: (st && !st.deleted) ? cloneAttachmentsList(st.attachments) : [],
        hadRemote: baseRev > 0,
      });
    }
    confirmScopesSent(
      {
        scopes,
        byScope,
        activeLk,
        resumedScope,
        isSendingFromHome: Boolean(isSendingFromHome),
      },
      { sendConditionalDelete: Boolean(sendDeleteFallback) }
    );
  }

  // Also intercept /connect-websocket (including E2EEWebSocket) SendUserCascadeMessage & StartCascade frames
  // so Desktop Web cancels/aborts any pending debounce or in-flight PUT while the send is in flight.
  try {
    const sendMarkerBytes = utf8Bytes("SendUserCascadeMessage");
    const startMarkerBytes = utf8Bytes("StartCascade");
    const hookedConnectSockets = typeof WeakSet !== "undefined" ? new WeakSet() : null;
    const inFlightWsSendsBySocket = typeof WeakMap !== "undefined" ? new WeakMap() : null;
    let wsAnonStreamSeq = 0;

    const bytesContainMarker = (u8, marker) => {
      if (!u8 || u8.length < marker.length) return false;
      outer: for (let i = 0; i <= u8.length - marker.length; i++) {
        for (let j = 0; j < marker.length; j++) {
          if (u8[i + j] !== marker[j]) continue outer;
        }
        return true;
      }
      return false;
    };
    const containsMarkerSync = (data, strMarker, byteMarker) => {
      if (typeof data === "string") return data.slice(0, MAX_WS_SCAN_BYTES).includes(strMarker);
      let u8 = null;
      if (data instanceof ArrayBuffer) u8 = new Uint8Array(data, 0, Math.min(data.byteLength, MAX_WS_SCAN_BYTES));
      else if (ArrayBuffer.isView(data)) u8 = new Uint8Array(data.buffer, data.byteOffset, Math.min(data.byteLength, MAX_WS_SCAN_BYTES));
      return bytesContainMarker(u8, byteMarker);
    };
    const decodeWsHeadText = (data) => {
      try {
        if (typeof data === "string") return data.slice(0, MAX_WS_SCAN_BYTES);
        if (data instanceof ArrayBuffer) {
          return new TextDecoder().decode(new Uint8Array(data, 0, Math.min(data.byteLength, MAX_WS_SCAN_BYTES)));
        }
        if (ArrayBuffer.isView(data)) {
          return new TextDecoder().decode(new Uint8Array(data.buffer, data.byteOffset, Math.min(data.byteLength, MAX_WS_SCAN_BYTES)));
        }
      } catch (_) {}
      return "";
    };
    const MAX_WS_LARGE_FRAME_BYTES = 8 * 1024 * 1024;
    const scrubWsLargeJsonStrings = (rawStr) => {
      if (typeof rawStr !== "string" || rawStr.length <= 2048) return rawStr;
      return rawStr.replace(/("(?:inlineData|base64Data|thumbnail)"\s*:\s*")[^"]{256,}(")/g, "$1$2");
    };
    const extractWsPayloadText = (payload) => {
      if (!isPlainObject(payload)) return undefined;
      if (Array.isArray(payload.items)) {
        const parts = [];
        for (const item of payload.items) {
          if (!item || typeof item !== "object") continue;
          if (typeof item.text === "string") {
            parts.push(item.text);
          } else if (isPlainObject(item.slashCommand) && isPlainObject(item.slashCommand.info) && typeof item.slashCommand.info.name === "string" && item.slashCommand.info.name.trim()) {
            const name = item.slashCommand.info.name.trim();
            parts.push(name.startsWith("/") ? name : ("/" + name));
          }
        }
        return parts.join("");
      }
      if (typeof payload.text === "string") return payload.text;
      if (Array.isArray(payload.media) || Array.isArray(payload.attachments)) return "";
      return undefined;
    };
    const unwrapConnectFrameBytesToJsonText = (u8) => {
      if (!(u8 instanceof Uint8Array) || u8.byteLength === 0) return "";
      let slice = u8;
      if (u8.byteLength >= 6 && (u8[0] === 0 || u8[0] === 1)) {
        const frameLen = ((u8[1] << 24) >>> 0) + ((u8[2] << 16) >>> 0) + ((u8[3] << 8) >>> 0) + (u8[4] >>> 0);
        if (frameLen > 0 && frameLen <= u8.byteLength - 5 && u8[5] === 0x7b) {
          slice = u8.subarray(5, 5 + frameLen);
        }
      }
      return new TextDecoder().decode(slice);
    };
    const decodeFullWsCandidateText = (data) => {
      try {
        if (typeof data === "string") {
          return data.length > MAX_WS_LARGE_FRAME_BYTES ? data.slice(0, MAX_WS_LARGE_FRAME_BYTES) : data;
        }
        if (data instanceof ArrayBuffer) {
          const u8 = new Uint8Array(data, 0, Math.min(data.byteLength, MAX_WS_LARGE_FRAME_BYTES));
          return unwrapConnectFrameBytesToJsonText(u8);
        }
        if (ArrayBuffer.isView(data)) {
          const u8 = new Uint8Array(data.buffer, data.byteOffset, Math.min(data.byteLength, MAX_WS_LARGE_FRAME_BYTES));
          return unwrapConnectFrameBytesToJsonText(u8);
        }
      } catch (_) {}
      return "";
    };
    const extractWsSendEnvelope = (data) => {
      const fullRaw = decodeFullWsCandidateText(data);
      const head = fullRaw ? fullRaw.slice(0, MAX_WS_SCAN_BYTES) : decodeWsHeadText(data);
      if (!fullRaw && !head) return { cascadeId: "", streamId: "" };
      const parseFromFrameObj = (frame) => {
        if (!isPlainObject(frame)) return null;
        let payload = isPlainObject(frame.payload) ? frame.payload : null;
        if (!payload && typeof frame.data === "string" && frame.data.length > 0) {
          const rawBytes = decodeBase64ToBytes(frame.data);
          if (rawBytes && rawBytes.byteLength > 0) {
            const innerTxt = scrubWsLargeJsonStrings(unwrapConnectFrameBytesToJsonText(rawBytes));
            if (innerTxt && innerTxt.trimStart().startsWith("{")) {
              try {
                const innerObj = JSON.parse(innerTxt);
                if (isPlainObject(innerObj)) payload = isPlainObject(innerObj.payload) ? innerObj.payload : innerObj;
              } catch (_) {}
            }
          }
        }
        if (!payload) payload = frame;
        const readWsHeaderCI = (hdrObj, lowerName) => {
          if (!isPlainObject(hdrObj)) return "";
          for (const [k, v] of Object.entries(hdrObj)) {
            if (String(k || "").trim().toLowerCase() !== lowerName) continue;
            if (typeof v === "string") return v.trim();
            if (Array.isArray(v)) {
              for (const item of v) {
                const s = String(item == null ? "" : item).trim();
                if (s) return s;
              }
              return "";
            }
          }
          return "";
        };
        const frameHdrObj = isPlainObject(frame.headers) ? frame.headers : null;
        const metaHdrObj = isPlainObject(payload.metadata) && isPlainObject(payload.metadata.headers)
          ? payload.metadata.headers
          : null;
        const cid = String(payload.cascadeId || payload.cascade_id || "").trim();
        const text = extractWsPayloadText(payload);
        const headerClientId =
          readWsHeaderCI(frameHdrObj, "x-client-message-id") ||
          readWsHeaderCI(frameHdrObj, "x-mgy-client-msg-id") ||
          readWsHeaderCI(frameHdrObj, "idempotency-key") ||
          readWsHeaderCI(metaHdrObj, "x-client-message-id") ||
          readWsHeaderCI(metaHdrObj, "x-mgy-client-msg-id") ||
          readWsHeaderCI(metaHdrObj, "idempotency-key");
        const payloadClientId = String(
          payload.clientMessageId ||
          (isPlainObject(payload.metadata) && payload.metadata.clientMessageId) ||
          ""
        ).trim();
        const preserveDraft =
          readWsHeaderCI(frameHdrObj, "x-mgy-preserve-draft") === "1" ||
          readWsHeaderCI(frameHdrObj, "x-mgy-draft-preserve-draft") === "1" ||
          readWsHeaderCI(metaHdrObj, "x-mgy-preserve-draft") === "1" ||
          readWsHeaderCI(metaHdrObj, "x-mgy-draft-preserve-draft") === "1";
        if (cid || text !== undefined) {
          return {
            cascadeId: cid,
            streamId: String(frame.streamId || "").trim(),
            headerClientId,
            payloadClientId,
            preserveDraft,
            text,
          };
        }
        return null;
      };
      if (fullRaw && fullRaw.trimStart().startsWith("{")) {
        try {
          const scrubbed = scrubWsLargeJsonStrings(fullRaw);
          const parsed = parseFromFrameObj(JSON.parse(scrubbed));
          if (parsed) return parsed;
        } catch (_) {}
      }
      let streamId = "";
      const sm = head.match(/"streamId"\s*:\s*"([^"]+)"/);
      if (sm && sm[1]) streamId = sm[1].trim();
      const cm = (fullRaw || head).match(/"cascadeId"\s*:\s*"([^"]+)"/) || (fullRaw || head).match(/"cascade_id"\s*:\s*"([^"]+)"/);
      let regexText;
      const tm = (fullRaw || head).match(/"text"\s*:\s*"((?:[^"\\]|\\.)*)"/);
      if (tm && tm[1] !== undefined) {
        try { regexText = JSON.parse(`"${tm[1]}"`); } catch (_) { regexText = tm[1]; }
      }
      if (cm && cm[1]) return { cascadeId: cm[1].trim(), streamId, ...(regexText !== undefined ? { text: regexText } : {}) };
      if (!streamId) {
        const um = head.match(/[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}/);
        if (um && um[0]) return { cascadeId: um[0], streamId: "", ...(regexText !== undefined ? { text: regexText } : {}) };
      }
      return { cascadeId: "", streamId };
    };

    const bindWsInstanceConfirmationListeners = (wsInstance) => {
      if (!wsInstance || typeof wsInstance !== "object") return null;
      if (!inFlightWsSendsBySocket) return null;
      let streamMap = inFlightWsSendsBySocket.get(wsInstance);
      if (!streamMap) {
        streamMap = new Map();
        inFlightWsSendsBySocket.set(wsInstance, streamMap);
      }
      if (typeof wsInstance.addEventListener !== "function") return streamMap;
      if (hookedConnectSockets && hookedConnectSockets.has(wsInstance)) return streamMap;
      if (hookedConnectSockets) hookedConnectSockets.add(wsInstance);

      const MAX_WS_JSON_FRAME_BYTES = 4 * 1024 * 1024;
      const decodeWsFullFrameText = (data) => {
        try {
          if (typeof data === "string") {
            return { text: data.slice(0, MAX_WS_JSON_FRAME_BYTES), truncated: data.length > MAX_WS_JSON_FRAME_BYTES };
          }
          if (data instanceof ArrayBuffer) {
            const truncated = data.byteLength > MAX_WS_JSON_FRAME_BYTES;
            return {
              text: new TextDecoder().decode(new Uint8Array(data, 0, Math.min(data.byteLength, MAX_WS_JSON_FRAME_BYTES))),
              truncated,
            };
          }
          if (ArrayBuffer.isView(data)) {
            const truncated = data.byteLength > MAX_WS_JSON_FRAME_BYTES;
            return {
              text: new TextDecoder().decode(new Uint8Array(data.buffer, data.byteOffset, Math.min(data.byteLength, MAX_WS_JSON_FRAME_BYTES))),
              truncated,
            };
          }
        } catch (_) {}
        return { text: "", truncated: false };
      };

      const handleDecodedWsTerminalFrame = (decoded) => {
        if (!streamMap || streamMap.size === 0 || !decoded) return;
        const raw = decoded.text;
        if (!raw || !raw.trim().startsWith("{")) return;
        if (decoded.truncated) {
          const sm = raw.match(/"streamId"\s*:\s*"([^"]+)"/);
          if (sm && sm[1] && streamMap.has(sm[1].trim())) {
            streamMap.delete(sm[1].trim());
          }
          return;
        }
        let msg = null;
        try {
          msg = JSON.parse(raw);
        } catch (_) {
          const sm = raw.match(/"streamId"\s*:\s*"([^"]+)"/);
          if (sm && sm[1] && streamMap.has(sm[1].trim())) {
            streamMap.delete(sm[1].trim());
          }
          return;
        }
        if (!isPlainObject(msg)) return;
        const sid = String(msg.streamId || msg.id || "").trim();
        if (!sid || !streamMap.has(sid)) return;

        const hasError = msg.type === "error" || [msg, msg.end, msg.result].some(rejectedReceipt);
        const isHeadersFrame = String(msg.type || "").trim().toLowerCase() === "headers";
        const isEnd = !isHeadersFrame && Boolean(
          msg.type === "end" ||
          msg.end === true ||
          isPlainObject(msg.end) ||
          msg.flags === 2 ||
          msg.done === true
        );
        if (!hasError && !isEnd) return;

        const ctx = streamMap.get(sid);
        streamMap.delete(sid);
        if (ctx?.partition === draftPartition() && ctx.convScope) {
          linkedWsSourceScopeByConv.delete(ctx.convScope);
        }
        if (hasError) {
          restoreScopesAfterRejectedSend(ctx);
        } else {
          confirmScopesSent(ctx, { sendConditionalDelete: true });
        }
      };

      wsInstance.addEventListener("message", (ev) => {
        if (!streamMap || streamMap.size === 0 || !ev) return;
        if (typeof Blob !== "undefined" && ev.data instanceof Blob) {
          const truncated = ev.data.size > MAX_WS_JSON_FRAME_BYTES;
          ev.data.slice(0, MAX_WS_JSON_FRAME_BYTES).arrayBuffer().then((buf) => {
            handleDecodedWsTerminalFrame({
              text: new TextDecoder().decode(new Uint8Array(buf)),
              truncated,
            });
          }).catch(() => {});
          return;
        }
        handleDecodedWsTerminalFrame(decodeWsFullFrameText(ev.data));
      });

      const handleDisconnectBeforeEnd = () => {
        if (!streamMap || streamMap.size === 0) return;
        const remaining = Array.from(streamMap.values());
        streamMap.clear();
        for (const ctx of remaining) {
          if (ctx?.partition === draftPartition() && ctx.convScope) {
            linkedWsSourceScopeByConv.delete(ctx.convScope);
            const convSt = scopeStates.get(ctx.convScope);
            if (convSt && convSt.deleted && convSt.deletedReason === "sent") {
              continue;
            }
          }
          restoreScopesAfterRejectedSend(ctx);
        }
      };
      wsInstance.addEventListener("close", handleDisconnectBeforeEnd);
      wsInstance.addEventListener("error", handleDisconnectBeforeEnd);
      return streamMap;
    };

    const onWsSendDetected = (wsInstance, envelope) => {
      if (envelope && envelope.preserveDraft) return null;
      const explicitCid = (envelope && envelope.cascadeId) || "";
      const streamId = (envelope && envelope.streamId) || "";
      const activeCid = explicitCid || getActiveCascadeId();
      const sendCtx = resolveSingleSendDraftContext(
        activeCid,
        envelope?.headerClientId || envelope?.clientId || "",
        getActiveTargetNodeId(),
        envelope?.text ?? null,
        envelope?.payloadClientId || ""
      );
      if (sendCtx.isExternalOrReplay) return sendCtx;
      trackActiveSendContext(sendCtx);
      const scopes = sendCtx.scopes;
      const linkedSourceScope = sendCtx.primaryDraftScope;
      const now = Date.now();

      if (activeCid && linkedSourceScope && linkedSourceScope !== ("conv:" + activeCid)) {
        const srcSnap = sendCtx.byScope.get(linkedSourceScope);
        const sourceOnlyByScope = new Map();
        if (srcSnap) sourceOnlyByScope.set(linkedSourceScope, srcSnap);
        linkedWsSourceScopeByConv.set("conv:" + activeCid, {
          sourceScope: linkedSourceScope,
          activeLk: sendCtx.activeLk,
          resumedScope: sendCtx.resumedScope,
          isSendingFromHome: sendCtx.isSendingFromHome,
          frozenCtx: {
            partition: sendCtx.partition,
            clientMsgId: sendCtx.clientMsgId,
            scopes: [linkedSourceScope],
            byScope: sourceOnlyByScope,
            activeLk: sendCtx.activeLk,
            resumedScope: sendCtx.resumedScope,
            isSendingFromHome: sendCtx.isSendingFromHome,
          },
          at: now,
        });
      } else if (!activeCid && linkedSourceScope) {
        const srcSnap = sendCtx.byScope.get(linkedSourceScope);
        const sourceOnlyByScope = new Map();
        if (srcSnap) sourceOnlyByScope.set(linkedSourceScope, srcSnap);
        pendingHomeWsSend = {
          sourceScope: linkedSourceScope,
          activeLk: sendCtx.activeLk,
          resumedScope: sendCtx.resumedScope,
          frozenCtx: {
            partition: sendCtx.partition,
            clientMsgId: sendCtx.clientMsgId,
            scopes: [linkedSourceScope],
            byScope: sourceOnlyByScope,
            activeLk: sendCtx.activeLk,
            resumedScope: sendCtx.resumedScope,
            isSendingFromHome: true,
          },
          at: now,
          until: now + 15000,
        };
      }

      const until = now + 15000;
      for (const sk of scopes) {
        clearQueuedEditGuard(sk);
        pendingWsSendByScope.set(sk, until);
      }

      const streamMap = bindWsInstanceConfirmationListeners(wsInstance);
      if (streamMap) {
        const key = streamId || `__ws_anon_${++wsAnonStreamSeq}`;
        streamMap.set(key, sendCtx);
      }

      // Hide roaming attachment bar during in-flight WS send so it never flashes while native chips unmount
      renderAttachmentsBar();

      if (scopes.length > 0) {
        setTimeout(() => {
          if (sendCtx.partition !== draftPartition()) return;
          for (const sk of scopes) {
            if (pendingWsSendByScope.has(sk)) {
              pullDraftsFromGateway({ scopeKey: sk });
            }
          }
        }, 1500);
        setTimeout(() => {
          if (sendCtx.partition !== draftPartition()) return;
          let changed = false;
          for (const sk of scopes) {
            if ((pendingWsSendByScope.get(sk) || 0) <= Date.now()) {
              pendingWsSendByScope.delete(sk);
              changed = true;
            }
          }
          if (changed) {
            checkTrackedNativeRemovals();
            renderAttachmentsBar();
          }
        }, 15100);
      }
      return sendCtx;
    };

    const injectDraftProofHeadersIntoWsStartJson = (rawJson, sendCtx) => {
      if (typeof rawJson !== "string" || !sendCtx || sendCtx.isExternalOrReplay) return rawJson;
      if (!rawJson.trimStart().startsWith("{")) return rawJson;
      const primary = sendCtx.byScope && sendCtx.byScope.get(sendCtx.primaryDraftScope);
      const convSnap = (sendCtx.convScope && sendCtx.byScope) ? sendCtx.byScope.get(sendCtx.convScope) : null;
      const proofSnap = (primary && Number(primary.baseRev) > 0) ? primary : ((convSnap && Number(convSnap.baseRev) > 0) ? convSnap : primary);
      const wantBaseRev = Number((proofSnap && proofSnap.baseRev) || 0);
      const wantWriter = String((proofSnap && proofSnap.originWriterId) || "").trim();
      const wantExtraScope = String(sendCtx.extraDraftScopeKey || (sendCtx.exclusiveScope ? sendCtx.primaryDraftScope : "") || "").trim();
      const sendNode = getActiveTargetNodeId();
      const attSourceSnap = (primary && Array.isArray(primary.attachments) && primary.attachments.length > 0)
        ? primary
        : ((convSnap && Array.isArray(convSnap.attachments) && convSnap.attachments.length > 0) ? convSnap : primary);
      const primaryAtts = (attSourceSnap && Array.isArray(attSourceSnap.attachments) ? attSourceSnap.attachments : []).filter((a) => {
        if (!a || !a.attachmentId) return false;
        const attNode = String(a.nodeId || "").trim();
        return attNode === sendNode;
      });
      if (wantBaseRev <= 0 && !wantExtraScope && primaryAtts.length === 0) return rawJson;
      try {
        const frame = JSON.parse(rawJson);
        if (!isPlainObject(frame)) return rawJson;
        const fType = String(frame.type || "").trim().toLowerCase();
        if (fType && fType !== "start") return rawJson;
        if (!isPlainObject(frame.payload) && typeof frame.data !== "string") return rawJson;
        const nextHeaders = isPlainObject(frame.headers) ? { ...frame.headers } : {};
        const useArrayHeaderValues = Object.values(nextHeaders).some((v) => Array.isArray(v));
        const formatHeaderVal = (val) => (useArrayHeaderValues ? [String(val)] : String(val));
        const hasHeaderCI = (name) => {
          const lower = name.toLowerCase();
          return Object.keys(nextHeaders).some((k) => k.toLowerCase() === lower);
        };
        let changed = false;
        const injectedAttachIds = [];
        if (isPlainObject(frame.payload) && primaryAtts.length > 0) {
          const { embeddedIds, embeddedShas, nativeImageKeys } = collectEmbeddedAttachmentInfo(frame.payload);
          const nativeMediaArr = Array.isArray(frame.payload.media) ? frame.payload.media : [];
          let unclaimedNativeFiles = 0;
          const nativeDisplayedSet = nativeDisplayedIdsByScope.get(sendCtx.primaryDraftScope) || null;
          // Count native image/* entries already carried in payload.media so canvas-resized
          // small images (whose SHA-256 differs from the raw uploaded file) are not double-attached.
          let unclaimedNativeImages = 0;
          for (const m of nativeMediaArr) {
            if (!m || typeof m !== "object") continue;
            const mt = String(m.mimeType || "").trim().toLowerCase();
            if (mt.startsWith("image/")) unclaimedNativeImages++;
            else unclaimedNativeFiles++;
          }
          // Reserve exact matches first, independently of attachment order.
          // One native image cannot also stand in for a different roaming file.
          const pending = [];
          const seenAttach = new Set();
          for (const a of primaryAtts) {
            const id = String(a.attachmentId || "").trim().toLowerCase();
            const sha = String(a.sha256 || "").trim().toLowerCase();
            if (!id || seenAttach.has(id)) continue;
            seenAttach.add(id);
            if (embeddedIds.has(id) || (sha && embeddedShas.has(sha))) {
              if (nativeImageKeys.has(id) || nativeImageKeys.has(sha)) unclaimedNativeImages--;
              continue;
            }
            pending.push({ id, image: isImageAttachment(a), native: nativeDisplayedSet?.has(id),
              small: Number(a.sizeBytes || 0) <= NATIVE_DEFAULT_LIMIT_BYTES });
          }
          const claimed = new Set();
          for (const item of pending) {
            if (!item.native) continue;
            if (item.image && unclaimedNativeImages > 0) unclaimedNativeImages--;
            else if (!item.image && unclaimedNativeFiles > 0) unclaimedNativeFiles--;
            else continue;
            claimed.add(item.id);
          }
          const possibleResizes = pending.filter(item => item.image && item.small && !claimed.has(item.id));
          if (unclaimedNativeImages >= possibleResizes.length) {
            for (const item of possibleResizes) claimed.add(item.id);
          }
          const toAttach = pending.filter(item => !claimed.has(item.id)).map(({ id }) => ({ id }));
          if (toAttach.length > 0) {
            const existing = Array.isArray(frame.payload.attachments) ? frame.payload.attachments : [];
            const remainingSlots = Math.max(0, MAX_ATTACHMENTS_PER_MSG - existing.length);
            if (remainingSlots > 0) {
              const appended = toAttach.slice(0, remainingSlots);
              frame.payload = {
                ...frame.payload,
                attachments: [...existing, ...appended],
              };
              const appendedIds = appended.map((x) => x.id);
              injectedAttachIds.push(...appendedIds);
              nextHeaders["X-Mgy-Draft-Attach-Ids"] = formatHeaderVal(appendedIds.join(","));
              changed = true;
            }
          }
        }
        const consumedAttSource = proofSnap
          ? (Array.isArray(proofSnap.syncedAttachmentIds)
              ? proofSnap.syncedAttachmentIds
              : (Array.isArray(proofSnap.attachments)
                  ? proofSnap.attachments.map((a) => String((a && a.attachmentId) || "").trim().toLowerCase())
                  : []))
          : [];
        const sortedSentAttIds = Array.from(
          new Set(
            [...consumedAttSource, ...injectedAttachIds]
              .map((id) => String(id || "").trim().toLowerCase())
              .filter(Boolean)
          )
        ).sort();
        if (wantBaseRev > 0 && wantWriter) {
          if (!hasHeaderCI("X-Mgy-Draft-Base-Rev")) {
            nextHeaders["X-Mgy-Draft-Base-Rev"] = formatHeaderVal(wantBaseRev);
            changed = true;
          }
          if (!hasHeaderCI("X-Mgy-Draft-Origin-Writer")) {
            nextHeaders["X-Mgy-Draft-Origin-Writer"] = formatHeaderVal(wantWriter);
            changed = true;
          }
          const wantSyncedHash = String((proofSnap && proofSnap.syncedTextHash) || "").trim().toLowerCase();
          if (wantSyncedHash && !hasHeaderCI("X-Mgy-Draft-Synced-Text-Hash")) {
            nextHeaders["X-Mgy-Draft-Synced-Text-Hash"] = formatHeaderVal(wantSyncedHash);
            changed = true;
          }
          const wantPreSubmitSeq = Number((proofSnap && proofSnap.preSubmitMaxClientSeq) || sendCtx.preSubmitMaxClientSeq || 0);
          if (wantPreSubmitSeq > 0 && !hasHeaderCI("X-Mgy-Draft-Pre-Submit-Seq")) {
            nextHeaders["X-Mgy-Draft-Pre-Submit-Seq"] = formatHeaderVal(wantPreSubmitSeq);
            changed = true;
          }
          if (sortedSentAttIds.length > 0 && !hasHeaderCI("X-Mgy-Draft-Sent-Attachments")) {
            nextHeaders["X-Mgy-Draft-Sent-Attachments"] = formatHeaderVal(sortedSentAttIds.join(","));
            changed = true;
          }
        }
        if (wantExtraScope && !hasHeaderCI("X-Mgy-Draft-Scope")) {
          nextHeaders["X-Mgy-Draft-Scope"] = formatHeaderVal(wantExtraScope);
          changed = true;
        }
        if (sendCtx.exclusiveScope && !hasHeaderCI("X-Mgy-Draft-Exclusive-Scope")) {
          nextHeaders["X-Mgy-Draft-Exclusive-Scope"] = formatHeaderVal("1");
          changed = true;
        }
        if (!changed) return rawJson;
        const outFrame = {};
        for (const k of Object.keys(frame)) {
          if ((k === "payload" || k === "data") && !Object.prototype.hasOwnProperty.call(outFrame, "headers")) {
            outFrame.headers = nextHeaders;
          }
          outFrame[k] = k === "headers" ? nextHeaders : frame[k];
        }
        if (!Object.prototype.hasOwnProperty.call(outFrame, "headers")) {
          outFrame.headers = nextHeaders;
        }
        return JSON.stringify(outFrame);
      } catch (_) {
        return rawJson;
      }
    };

    const observedWsFrames = typeof WeakSet !== "undefined" ? new WeakSet() : null;
    let lastStringWsFrame = "";
    let lastStringWsFrameAt = 0;
    let lastStringWsResult = null;
    const inspectConnectWsFrame = (wsInstance, wsUrl, data) => {
      try {
        if (typeof wsUrl !== "string" || !wsUrl.includes("/connect-websocket")) return data;
        if (data && typeof data === "object" && observedWsFrames) {
          if (observedWsFrames.has(data)) return data;
          observedWsFrames.add(data);
        } else if (typeof data === "string") {
          const t = Date.now();
          const sig = data.length + ":" + data.slice(0, 256);
          if (sig === lastStringWsFrame && (t - lastStringWsFrameAt) < 15) {
            return typeof lastStringWsResult === "string" ? lastStringWsResult : data;
          }
          lastStringWsFrame = sig;
          lastStringWsFrameAt = t;
          lastStringWsResult = null;
        }
        if (typeof Blob !== "undefined" && data instanceof Blob) {
          const framePartition = draftPartition();
          data.slice(0, MAX_WS_LARGE_FRAME_BYTES).arrayBuffer().then((buf) => {
            if (framePartition !== draftPartition()) return;
            const u8 = new Uint8Array(buf);
            if (bytesContainMarker(u8, startMarkerBytes)) {
              onStartCascadeDetected();
            }
            if (bytesContainMarker(u8, sendMarkerBytes)) {
              onWsSendDetected(wsInstance, extractWsSendEnvelope(u8));
            }
          }).catch(() => {});
          return data;
        }
        if (containsMarkerSync(data, "StartCascade", startMarkerBytes)) {
          onStartCascadeDetected();
        }
        if (containsMarkerSync(data, "SendUserCascadeMessage", sendMarkerBytes)) {
          const sendCtx = onWsSendDetected(wsInstance, extractWsSendEnvelope(data));
          if (typeof data === "string" && sendCtx && !sendCtx.isExternalOrReplay) {
            const injected = injectDraftProofHeadersIntoWsStartJson(data, sendCtx);
            if (typeof injected === "string" && injected !== data) {
              lastStringWsResult = injected;
              lastStringWsFrame = injected.length + ":" + injected.slice(0, 256);
              lastStringWsFrameAt = Date.now();
              return injected;
            }
          }
        }
      } catch (_) {}
      return data;
    };

    let wsSendHookDepth = 0;
    const prevWsHook = window.__MGY_ON_WS_SEND__;
    window.__MGY_ON_WS_SEND__ = function (wsUrl, data, wsInstance) {
      if (typeof prevWsHook === "function") {
        try {
          const prevOut = prevWsHook(wsUrl, data, wsInstance);
          if (typeof prevOut === "string" && typeof data === "string") data = prevOut;
        } catch (_) {}
      }
      // Re-entrancy guard: when WebSocket.prototype.send or E2EEWebSocket.prototype.send already
      // inspected & injected this exact outgoing call synchronously, never re-enter onWsSendDetected
      // (which would overwrite streamMap after one-shot new:* route intents were already consumed).
      if (wsSendHookDepth > 0) return data;
      return inspectConnectWsFrame(wsInstance || null, wsUrl, data);
    };

    if (typeof WebSocket !== "undefined" && WebSocket.prototype && typeof WebSocket.prototype.send === "function") {
      const origWSSend = WebSocket.prototype.send;
      WebSocket.prototype.send = function (data) {
        const nextData = inspectConnectWsFrame(this, this && this.url, data);
        wsSendHookDepth += 1;
        try {
          if (typeof nextData === "string" && typeof data === "string" && nextData !== data) {
            return origWSSend.call(this, nextData);
          }
          return origWSSend.apply(this, arguments);
        } finally {
          wsSendHookDepth -= 1;
        }
      };
    }
  } catch (_) {}

  // ---- Hook localStorage["conversation-input-drafts"] Writes ----

  function handleLocalStorageDraftsMutation(nextRawStr) {
    let nextMap = {};
    if (typeof nextRawStr === "string" && nextRawStr.trim()) {
      try {
        const parsed = JSON.parse(nextRawStr);
        if (isPlainObject(parsed)) nextMap = parsed;
      } catch (_) {
        return;
      }
    }
    const prevMap = lastLocalStorageSnapshot || {};
    lastLocalStorageSnapshot = nextMap;

    const touchedKeys = new Set([...Object.keys(prevMap), ...Object.keys(nextMap)]);
    const activeLk = getActiveLocalKey();
    for (const lk of touchedKeys) {
      const prevStr = prevMap[lk] ? JSON.stringify(prevMap[lk]) : null;
      const nextStr = nextMap[lk] ? JSON.stringify(nextMap[lk]) : null;
      if (prevStr === nextStr) continue;

      const sk = (lk === activeLk && resumedScopeByLocalKey.get(activeLk))
        ? resumedScopeByLocalKey.get(activeLk)
        : mapLocalKeyToScopeKey(lk);
      if (!sk) continue;

      // Skip localStorage echoes while a WS/HTTP send confirmation or UI submit suppression is active
      const wsSendUntil = pendingWsSendByScope.get(sk) || 0;
      if (wsSendUntil > Date.now()) continue;

      const st = getScopeState(sk);
      // Boot hydration barrier: before initial gateway pull completes, ignore Antigravity's
      // native localStorage boot re-writes unless the user actively typed/pasted right now.
      if (!initialBootPullDone && !hasRecentRealUserInput()) continue;
      const nextEntry = nextMap[lk];
      if (!nextEntry) {
        if (isScopeAwaitingSendConfirmation(sk) || isScopeSubmitSuppressed(sk, "")) continue;
        // Ignore Antigravity's native eviction / route-switch cleanup when user is not actively clearing this composer!
        if ((isInRouteStorageGrace() && !userEditedCurrentRoute) || lk !== activeLk || !isComposerFocused()) continue;
        const emptyHash = sha256TextPrefix("");
        if (st.text === "" && st.lastSyncedTextHash === emptyHash) continue;
        // Only clear text; if roaming attachments remain, keep them until explicitly removed or sent!
        st.editVersion = (st.editVersion || 0) + 1;
        st.text = "";
        st.editorStateJson = null;
        st.richText = null;
        st.dirty = true;
        userEditedCurrentRoute = true;
        schedulePushScope(sk);
      } else {
        const txt = extractPlainTextFromLexical(nextEntry.editorStateJson);
        if (txt === "" && isScopeAwaitingSendConfirmation(sk)) continue;
        if (isScopeSubmitSuppressed(sk, txt)) {
          writeLocalDraftEntry(lk, null);
          continue;
        }
        const txtHash = sha256TextPrefix(txt);
        const hasMedia = Array.isArray(nextEntry.media) && nextEntry.media.length > 0;
        // Anti-cross-conversation leakage guard: reject non-active route background localStorage writes,
        // route-switch grace window echoes, and stale reused-Lexical residual text from previous conversation!
        const isGraceEcho = isInRouteStorageGrace() && !userEditedCurrentRoute && !hasRecentRealUserInput();
        const isResidualEcho = isStaleRouteResidualText(sk, txt);
        if (lk !== activeLk || isGraceEcho || isResidualEcho) {
          if (lk === activeLk && (isGraceEcho || isResidualEcho) && txt.trim() !== "" && txt !== String(st.text || "")) {
            if (hasMedia) {
              writeLocalDraftEntry(lk, { editorStateJson: buildLexicalEditorStateFromText(st.text || ""), media: nextEntry.media });
            } else if (String(st.text || "").trim() === "") {
              writeLocalDraftEntry(lk, null);
            }
          }
          continue;
        }
        if (hasMedia) {
          processInlineMediaArray(sk, nextEntry.media, lk === activeLk);
        }
        if (txtHash === st.lastSyncedTextHash && txt === st.text) continue;
        st.editVersion = (st.editVersion || 0) + 1;
        st.text = txt;
        if (isValidLexicalEditorState(nextEntry.editorStateJson)) {
          st.editorStateJson = nextEntry.editorStateJson;
        }
        st.dirty = true;
        st.deleted = false;
        schedulePushScope(sk);
      }
    }
  }

  if (origStorageSetItem && origStorageRemoveItem) {
    if (origStorageGetItem) {
      Storage.prototype.getItem = function (k) {
        return origStorageGetItem.call(this, this === window.localStorage && k === STORAGE_KEY ? draftStorageKey(k) : k);
      };
    }
    Storage.prototype.setItem = function (k, v) {
      origStorageSetItem.call(this, this === window.localStorage && k === STORAGE_KEY ? draftStorageKey(k) : k, v);
      if (this === window.localStorage && k === STORAGE_KEY && !applyingRemoteStorage && !isProgrammaticHydrating) {
        handleLocalStorageDraftsMutation(String(v));
      }
    };
    Storage.prototype.removeItem = function (k) {
      origStorageRemoveItem.call(this, this === window.localStorage && k === STORAGE_KEY ? draftStorageKey(k) : k);
      if (this === window.localStorage && k === STORAGE_KEY && !applyingRemoteStorage && !isProgrammaticHydrating) {
        handleLocalStorageDraftsMutation("");
      }
    };
  }

  // ---- Real-Time WebSocket (/gateway/events -> drafts_changed) via Shared Singleton Bus ----

  let eventsBus = null;
  let eventsUnsub = null;
  let wsEverConnected = false;

  function ensureSharedEventsBus() {
    if (typeof window.__MGY_GET_EVENTS_BUS__ === "function") {
      return window.__MGY_GET_EVENTS_BUS__();
    }
    let busInstance = null;
    window.__MGY_GET_EVENTS_BUS__ = function() {
      if (busInstance) return busInstance;
      const subscribers = new Set();
      let ws = null;
      let reconnectTimer = null;
      let retryDelay = 2000;

      function scheduleReconnect() {
        if (reconnectTimer || document.hidden || subscribers.size === 0) return;
        const delay = retryDelay;
        retryDelay = Math.min(30000, Math.round(retryDelay * 1.8));
        reconnectTimer = setTimeout(() => {
          reconnectTimer = null;
          if (!document.hidden && subscribers.size > 0) connect();
        }, delay);
      }

      function connect() {
        if (window.__MGY_DESKTOP_SESSION_ENDED__) return;
        if (ws && (ws.readyState === WebSocket.OPEN || ws.readyState === WebSocket.CONNECTING)) return;
        if (reconnectTimer) {
          clearTimeout(reconnectTimer);
          reconnectTimer = null;
        }
        try {
          const proto = location.protocol === "https:" ? "wss:" : "ws:";
          const sock = new WebSocket(`${proto}//${location.host}/gateway/events`);
          ws = sock;
          sock.onopen = () => {
            retryDelay = 2000;
          };
          sock.onmessage = (ev) => {
            let msg = null;
            try { msg = JSON.parse(ev.data); } catch (_) { return; }
            if (!msg || typeof msg !== "object") return;
            subscribers.forEach((fn) => {
              try { fn(msg); } catch (_) {}
            });
          };
          sock.onclose = async () => {
            if (ws !== sock) return;
            ws = null;
            const check = window.__MGY_CHECK_DESKTOP_SESSION__;
            if (typeof check === "function" && !(await check())) return;
            scheduleReconnect();
          };
          sock.onerror = () => {
            try { sock.close(); } catch (_) {}
          };
        } catch (_) {
          scheduleReconnect();
        }
      }

      document.addEventListener("visibilitychange", () => {
        if (!document.hidden && subscribers.size > 0 && (!ws || ws.readyState === WebSocket.CLOSED)) {
          retryDelay = 2000;
          connect();
        }
      });
      window.addEventListener("online", () => {
        if (!document.hidden && subscribers.size > 0 && (!ws || ws.readyState === WebSocket.CLOSED)) {
          retryDelay = 2000;
          connect();
        }
      });

      busInstance = {
        subscribe(fn) {
          if (typeof fn !== "function") return () => {};
          subscribers.add(fn);
          if (!document.hidden) connect();
          return () => {
            subscribers.delete(fn);
          };
        },
        isOpen() {
          return Boolean(ws && ws.readyState === WebSocket.OPEN);
        },
        reconnect() {
          retryDelay = 2000;
          if (reconnectTimer) {
            clearTimeout(reconnectTimer);
            reconnectTimer = null;
          }
          if (ws && ws.readyState !== WebSocket.OPEN && ws.readyState !== WebSocket.CONNECTING) {
            ws = null;
          }
          connect();
        }
      };
      return busInstance;
    };
    return window.__MGY_GET_EVENTS_BUS__();
  }

  function connectEventsSocket() {
    if (eventsUnsub) return;
    eventsBus = ensureSharedEventsBus();
    if (!eventsBus || typeof eventsBus.subscribe !== "function") return;
    eventsUnsub = eventsBus.subscribe((msg) => {
      if (!msg || typeof msg !== "object") return;
      if (msg.type === "hello") {
        if (wsEverConnected) {
          pullDraftsFromGateway({ initial: false });
        }
        wsEverConnected = true;
        return;
      }
      if (msg.type !== "drafts_changed" || !msg.draft) return;
      const d = msg.draft;
      // Ignore own echo UNLESS it is an authoritative "sent" tombstone
      const isOwnEcho = d.updatedByWriterId
        ? d.updatedByWriterId === WRITER_ID
        : Boolean(d.updatedByDeviceId && d.updatedByDeviceId === DEVICE_ID);
      if (isOwnEcho && d.deletedReason !== "sent") {
        return;
      }
      if (d.scopeKey) {
        pullDraftsFromGateway({ scopeKey: d.scopeKey });
      } else {
        pullDraftsFromGateway({ initial: false });
      }
    });
  }

  // ---- Route Change & Lifecycle Flush ----

  let lastDraftPartition = draftPartition();
  const draftStatesByPartition = new Map();
  function switchDraftPartition(next) {
    for (const sk of pushTimers.keys()) cancelPushScope(sk);
    for (const sk of inFlightPutsByScope.keys()) abortInFlightPuts(sk);
    for (const batch of activeAttachmentBatches.values()) {
      batch.canceled = true;
      if (batch.controller) batch.controller.abort();
    }
    draftStatesByPartition.set(lastDraftPartition, new Map(scopeStates));
    scopeStates.clear();
    for (const [sk, st] of draftStatesByPartition.get(next) || []) scopeStates.set(sk, st);
    draftStatesByPartition.delete(next);
    lastDraftPartition = next;
    initialBootPullDone = false;
    for (const map of [resumedScopeByLocalKey, nativeDisplayedIdsByScope, pendingLiveApplyByScope,
      inFlightHttpSendsByScope, pendingWsSendByScope, linkedWsSourceScopeByConv, recentNewToConvByConv,
      activeSendContextsByScope, queuedEditGuardByScope, localSentMetaByScope, submitSuppressionByScope,
      scopeOpQueues, scopeOpQueueKinds]) map.clear();
    pendingSubmitIntent = pendingStartCascadeIntent = pendingHomeWsSend = pendingSendButtonPress = null;
    trackedNativeAttachments = [];
    lastLiveEditorSnap = null;
    lastLocalStorageSnapshot = readLocalDraftsMap();
    persistedRevs = loadPersistedRevs();
    lastGlobalRev = Number(rawGetItem(draftStorageKey(GLOBAL_REV_KEY)) || 0);
    userEditedCurrentRoute = false;
    clearRouteHydrationTimers();
    const current = scopeStates.get(getActiveEffectiveScopeKey());
    applyTextToLiveEditor(current && !current.deleted ? current.text : "", { userInitiated: true });
    renderAllUI();
    checkUnresolvedSubmissions();
    pullDraftsFromGateway({ initial: true });
  }

  let lastRouteKey = location.pathname + location.search;
  let lastActiveScopeKey = getActiveEffectiveScopeKey();

  function maybeReconcileLinkedNewDraftForRenderedConv(convScope) {
    if (!convScope || !convScope.startsWith("conv:") || convScope !== getActiveEffectiveScopeKey()) return false;
    const now = Date.now();
    const linked = linkedWsSourceScopeByConv.get(convScope);
    const recent = recentNewToConvByConv.get(convScope);
    const srcScope =
      (linked && (now - linked.at) <= 60000 && linked.sourceScope) ||
      (recent && recent.submitted && (now - recent.at) <= RECENT_NEW_TO_CONV_TTL_MS && recent.sourceScope) ||
      "";
    if (!srcScope || !isNewComposerScope(srcScope)) return false;
    const srcSt = scopeStates.get(srcScope);
    if (!srcSt || srcSt.deleted || srcSt.conflict) return false;
    const draftLike = srcSt.serverDraft || srcSt;
    const wantText = String((draftLike && draftLike.text !== undefined ? draftLike.text : srcSt.text) || "");
    if (wantText.trim() === "") return false;
    const atts = normalizeAttachmentList((draftLike && draftLike.attachments) || srcSt.attachments || [], draftLike && draftLike.nodeId);
    if (!findMatchingRenderedUserMessageForDraft(convScope, wantText, atts)) return false;
    const rev = Number((draftLike && draftLike.rev) || (srcSt.serverDraft && srcSt.serverDraft.rev) || srcSt.rev || 0);
    if (rev > 0 && reconciledRenderedRevByScope.get(srcScope) !== rev) {
      reconciledRenderedRevByScope.set(srcScope, rev);
      const writer = String((draftLike && draftLike.updatedByWriterId) || (srcSt.serverDraft && srcSt.serverDraft.updatedByWriterId) || "");
      const textHash = String((draftLike && draftLike.textHash) || sha256TextPrefix(wantText.replace(/\r\n/g, "\n")));
      const attIds = atts.map((a) => a.attachmentId.toLowerCase());
      sendConditionalSentDelete(srcScope, rev, Number(srcSt.editVersion || 0), nowServerMs(), {
        originWriterId: writer,
        sentTextHash: textHash,
        sentAttachmentIds: attIds,
        autoReconcileRendered: true,
      });
    }
    return true;
  }

  function maybeReconcileAlreadyRenderedConvDraft(scopeKey, st, draftLike) {
    if (!scopeKey || !scopeKey.startsWith("conv:") || scopeKey !== getActiveEffectiveScopeKey()) return false;
    maybeReconcileLinkedNewDraftForRenderedConv(scopeKey);
    const wantText = String((draftLike && draftLike.text !== undefined ? draftLike.text : (st && st.text)) || "");
    if (wantText.trim() === "") return false;
    const atts = normalizeAttachmentList((draftLike && draftLike.attachments) || (st && st.attachments) || [], draftLike && draftLike.nodeId);
    if (!findMatchingRenderedUserMessageForDraft(scopeKey, wantText, atts)) return false;
    const rev = Number((draftLike && draftLike.rev) || (st && st.serverDraft && st.serverDraft.rev) || (st && st.rev) || 0);
    const lk = mapScopeKeyToLocalKey(scopeKey);
    if (lk) writeLocalDraftEntry(lk, null);
    if (rev > 0 && reconciledRenderedRevByScope.get(scopeKey) !== rev) {
      reconciledRenderedRevByScope.set(scopeKey, rev);
      const writer = String((draftLike && draftLike.updatedByWriterId) || (st && st.serverDraft && st.serverDraft.updatedByWriterId) || "");
      const textHash = String((draftLike && draftLike.textHash) || sha256TextPrefix(wantText.replace(/\r\n/g, "\n")));
      const attIds = atts.map((a) => a.attachmentId.toLowerCase());
      sendConditionalSentDelete(scopeKey, rev, Number((st && st.editVersion) || 0), nowServerMs(), {
        originWriterId: writer,
        sentTextHash: textHash,
        sentAttachmentIds: attIds,
        autoReconcileRendered: true,
      });
    }
    renderAllUI();
    return true;
  }

  function hydrateActiveRouteIfClean(targetScope) {
    if (!targetScope || targetScope !== getActiveEffectiveScopeKey()) return false;
    if (userEditedCurrentRoute) return true; // stop retrying once user starts typing
    const st = scopeStates.get(targetScope);
    if (!st || st.deleted || st.dirty || st.conflict) return true;
    const wantText = String((st.serverDraft ? st.serverDraft.text : st.text) || "");
    if (wantText.trim() === "") return true;
    if (maybeReconcileAlreadyRenderedConvDraft(targetScope, st, st.serverDraft || st)) {
      return true;
    }
    const ed = findComposerEditable();
    if (!ed || (ed.tagName !== "TEXTAREA" && !ed.__lexicalEditor)) return false; // wait until Lexical attaches
    const live = readLiveEditorSnapshot();
    if (!live) return false; // composer not mounted yet, keep retrying
    if (live.text.trim() === wantText.trim() && !isStaleRouteResidualText(targetScope, live.text)) return true;
    if (live.text.trim() === "" || isStaleRouteResidualText(targetScope, live.text)) {
      staleRouteResidual = null;
      const editorStateJson = resolveEditorStateFromDraft(st.serverDraft || { text: wantText, textHash: sha256TextPrefix(wantText), richText: st.richText });
      applyTextToLiveEditor(wantText, {
        editorStateJson,
        userInitiated: false,
        keepFocus: isComposerFocused(),
      });
      renderAllUI();
      return true;
    }
    return true;
  }

  function isScopeInSubmitTransition(sk, nowMs = Date.now()) {
    if (!sk) return false;
    if (isScopeAwaitingSendConfirmation(sk, nowMs)) return true;
    if (isScopeSubmitSuppressed(sk)) return true;
    if ((pendingWsSendByScope.get(sk) || 0) > nowMs) return true;
    if (pendingStartCascadeIntent && nowMs <= pendingStartCascadeIntent.until &&
        (pendingStartCascadeIntent.sourceScope === sk || pendingStartCascadeIntent.resumedScope === sk)) {
      return true;
    }
    if (pendingHomeWsSend && nowMs <= pendingHomeWsSend.until && pendingHomeWsSend.sourceScope === sk) {
      return true;
    }
    return false;
  }

  function onRouteChanged() {
    const nextRoute = location.pathname + location.search;
    const partition = draftPartition();
    if (partition !== lastDraftPartition) {
      lastRouteKey = nextRoute;
      activeRouteEpoch += 1;
      staleRouteResidual = null;
      switchDraftPartition(partition);
      lastActiveScopeKey = getActiveEffectiveScopeKey();
      return;
    }
    if (nextRoute === lastRouteKey) return;
    const prevScope = lastActiveScopeKey;
    lastRouteKey = nextRoute;
    const nextScope = getActiveEffectiveScopeKey();
    lastActiveScopeKey = nextScope;

    const nowRouteMs = Date.now();
    if (prevScope !== nextScope) {
      activeRouteEpoch += 1;
      const liveOnSwitch = readLiveEditorSnapshot();
      const prevStSnap = prevScope ? scopeStates.get(prevScope) : null;
      const leavingText = String(
        (liveOnSwitch && liveOnSwitch.text) ||
        (lastLiveEditorSnap && lastLiveEditorSnap.scopeKey === prevScope && lastLiveEditorSnap.text) ||
        (prevStSnap && !prevStSnap.deleted && prevStSnap.text) ||
        ""
      );
      if (staleRouteResidual && staleRouteResidual.fromScope === nextScope) {
        staleRouteResidual = null;
      } else if (prevScope && leavingText.trim() !== "") {
        const leavingHash = sha256TextPrefix(leavingText);
        const nextSt = nextScope ? scopeStates.get(nextScope) : null;
        const nextHasSameDraft = Boolean(
          nextSt &&
          !nextSt.deleted &&
          String(nextSt.text || "").trim() !== "" &&
          sha256TextPrefix(nextSt.text) === leavingHash
        );
        if (!nextHasSameDraft) {
          staleRouteResidual = {
            fromScope: prevScope,
            toScope: nextScope || "",
            text: leavingText,
            textHash: leavingHash,
            epoch: activeRouteEpoch,
            at: nowRouteMs,
          };
        }
      }
    }
    pruneRecentNewToConv(nowRouteMs);
    const submitTransitionFromPrev = isScopeInSubmitTransition(prevScope, nowRouteMs);
    if (isNewComposerScope(prevScope) && typeof nextScope === "string" && nextScope.startsWith("conv:")) {
      const prevLk = mapScopeKeyToLocalKey(prevScope) || "__home__";
      const prevResumed = resumedScopeByLocalKey.get(prevLk) ||
        (pendingSubmitIntent && pendingSubmitIntent.resumedScope) ||
        (pendingStartCascadeIntent && pendingStartCascadeIntent.resumedScope) ||
        "";
      recentNewToConvByConv.set(nextScope, {
        sourceScope: prevScope,
        resumedScope: prevResumed,
        activeLk: prevLk,
        submitted: submitTransitionFromPrev,
        clientMsgId: submitTransitionFromPrev ? (pendingSubmitIntent?.id || pendingStartCascadeIntent?.id) : "",
        at: nowRouteMs,
      });
      if (pendingHomeWsSend && nowRouteMs <= pendingHomeWsSend.until && pendingHomeWsSend.sourceScope === prevScope) {
        linkedWsSourceScopeByConv.set(nextScope, {
          sourceScope: prevScope,
          activeLk: pendingHomeWsSend.activeLk || "__home__",
          resumedScope: pendingHomeWsSend.resumedScope || "",
          isSendingFromHome: true,
          frozenCtx: pendingHomeWsSend.frozenCtx || null,
          at: nowRouteMs,
        });
        pendingHomeWsSend = null;
      }
    }

    routeStorageGraceUntil = nowRouteMs + 350;
    userEditedCurrentRoute = false;
    clearRouteHydrationTimers();

    // Flush previous scope using its ALREADY captured st.text / lastLiveEditorSnap (never read new route DOM!)
    // CRITICAL: If leaving prevScope due to a message submit (/ -> /c/<cid>), NEVER flush prevScope back
    // as a draft; instead cancel & abort any pending PUT and ensure home localStorage is clean!
    if (prevScope && prevScope !== nextScope) {
      trackedNativeAttachments = trackedNativeAttachments.filter((t) => t.scopeKey !== prevScope);
      if (submitTransitionFromPrev) {
        cancelPushScope(prevScope);
        abortInFlightPuts(prevScope);
        if (isScopeSubmitSuppressed(prevScope) && isNewComposerScope(prevScope)) {
          writeLocalDraftEntry("__home__", null);
        }
      } else {
        const prevSt = scopeStates.get(prevScope);
        if (prevSt && !prevSt.conflict && !prevSt.deleted) {
          if (lastLiveEditorSnap && lastLiveEditorSnap.scopeKey === prevScope && lastLiveEditorSnap.text !== prevSt.text) {
            const snapHash = sha256TextPrefix(lastLiveEditorSnap.text);
            if (snapHash !== prevSt.lastSyncedTextHash) {
              prevSt.text = lastLiveEditorSnap.text;
              if (isValidLexicalEditorState(lastLiveEditorSnap.editorStateJson)) {
                prevSt.editorStateJson = lastLiveEditorSnap.editorStateJson;
              }
              prevSt.dirty = true;
            }
          }
          if (prevSt.dirty || pushTimers.has(prevScope)) {
            flushScopeNow(prevScope, {
              keepalive: true,
              overrideText: prevSt.text,
              overrideEditorState: prevSt.editorStateJson,
            });
          }
        }
      }
    }

    // Fetch fresh draft state for newly active conversation so cross-device updates appear immediately.
    if (nextScope) {
      pullDraftsFromGateway({ scopeKey: nextScope });
    }

    // Re-mount UI, bind Lexical listener, and hydrate empty (even auto-focused!) composer across React's mount window.
    for (const delayMs of [60, 220, 520]) {
      const tid = setTimeout(() => {
        attachLexicalUpdateListenerIfNeeded();
        renderAllUI();
        hydrateActiveRouteIfClean(nextScope);
      }, delayMs);
      routeHydrationTimers.push(tid);
    }
  }

  function captureActiveScopeBeforeRouteLeave() {
    if (isProgrammaticHydrating || applyingRemoteStorage) return;
    const sk = getActiveEffectiveScopeKey();
    if (!sk) return;
    if (isScopeInSubmitTransition(sk)) {
      cancelPushScope(sk);
      abortInFlightPuts(sk);
      return;
    }
    const st = scopeStates.get(sk);
    if (!st || st.conflict || st.deleted) return;
    const snap = readLiveEditorSnapshot();
    if (!snap) return;
    const snapHash = sha256TextPrefix(snap.text);
    const hasChangedText = snap.text !== st.text && snapHash !== st.lastSyncedTextHash;
    if (!userEditedCurrentRoute && !st.dirty && !hasChangedText) return;
    st.text = snap.text;
    if (isValidLexicalEditorState(snap.editorStateJson)) {
      st.editorStateJson = snap.editorStateJson;
    }
    lastLiveEditorSnap = { scopeKey: sk, text: snap.text, editorStateJson: snap.editorStateJson, at: Date.now() };
    st.dirty = true;
  }

  try {
    const origPush = history.pushState.bind(history);
    const origReplace = history.replaceState.bind(history);
    history.pushState = function () {
      captureActiveScopeBeforeRouteLeave();
      const r = origPush.apply(history, arguments);
      onRouteChanged();
      return r;
    };
    history.replaceState = function () {
      captureActiveScopeBeforeRouteLeave();
      const r = origReplace.apply(history, arguments);
      onRouteChanged();
      return r;
    };
    window.addEventListener("popstate", onRouteChanged);
  } catch (_) {}

  // ---- Styles (Apple HIG / Native Antigravity Dark + Light Tokens) ----

  function ensureStyles() {
    if (document.getElementById("mgy-drafts-sync-css")) return;
    const st = document.createElement("style");
    st.id = "mgy-drafts-sync-css";
    st.textContent = `
      :root {
        --mgy-dr-accent: #0f766e;
        --mgy-dr-accent-text: #0f766e;
        --mgy-dr-accent-btn: #18181b;
        --mgy-dr-accent-soft: rgba(15, 118, 110, 0.09);
        --mgy-dr-warn: #b45309;
        --mgy-dr-warn-bg: rgba(180, 83, 9, 0.1);
        --mgy-dr-warn-border: rgba(180, 83, 9, 0.3);
        --mgy-dr-danger: #b91c1c;
        --mgy-dr-danger-soft: rgba(185, 28, 28, 0.09);
        --mgy-dr-surface: #ffffff;
        --mgy-dr-surface-sub: #f4f4f5;
        --mgy-dr-card-bg: #f8f9fb;
        --mgy-dr-pill-neutral-bg: #f1f5f9;
        --mgy-dr-pill-neutral-fg: #52525b;
        --mgy-dr-border: #e4e4e7;
        --mgy-dr-fg: #18181b;
        --mgy-dr-muted: #52525b;
        --mgy-dr-shadow: 0 12px 32px -6px rgba(24, 24, 27, 0.12), 0 4px 12px -2px rgba(24, 24, 27, 0.06);
      }
      :root:has(> body.dark),
      :root:has(> body.dark-theme),
      :root:has(> body.theme-dark),
      body.dark,
      body.dark-theme,
      body.theme-dark,
      html.dark,
      html.dark-theme,
      html.theme-dark,
      html[style*="color-scheme: dark"],
      html[style*="color-scheme:dark"],
      [data-theme="dark"] {
        --mgy-dr-accent: #2dd4bf;
        --mgy-dr-accent-text: #2dd4bf;
        --mgy-dr-accent-btn: #0f766e;
        --mgy-dr-accent-soft: rgba(45, 212, 191, 0.16);
        --mgy-dr-warn: #fbbf24;
        --mgy-dr-warn-bg: rgba(251, 191, 36, 0.14);
        --mgy-dr-warn-border: rgba(251, 191, 36, 0.34);
        --mgy-dr-danger: #f87171;
        --mgy-dr-danger-soft: rgba(248, 113, 113, 0.16);
        --mgy-dr-surface: #2b3b52;
        --mgy-dr-surface-sub: rgba(74, 93, 128, 0.36);
        --mgy-dr-card-bg: #223045;
        --mgy-dr-pill-neutral-bg: rgba(148, 179, 218, 0.14);
        --mgy-dr-pill-neutral-fg: #c5d1e0;
        --mgy-dr-border: rgba(148, 179, 218, 0.34);
        --mgy-dr-fg: #edf2f7;
        --mgy-dr-muted: #94a3b8;
        --mgy-dr-shadow: 0 24px 60px rgba(4, 10, 22, 0.72), 0 0 0 1px rgba(148, 179, 218, 0.22), inset 0 1px 0 rgba(255, 255, 255, 0.08);
      }

      @keyframes mgyDraftSlideIn {
        from { opacity: 0; transform: translateY(4px); }
        to { opacity: 1; transform: translateY(0); }
      }
      @keyframes mgyDraftPopIn {
        from { opacity: 0; transform: translateY(5px) scale(0.985); }
        to { opacity: 1; transform: translateY(0) scale(1); }
      }

      /* Toolbar / Floating Cross-Device Drafts Trigger */
      #mgy-drafts-inbox-btn {
        display: none;
        align-items: center;
        justify-content: center;
        gap: 5px;
        height: calc(28px * var(--app-font-scale, 1));
        padding: 0 8px;
        flex-shrink: 0;
        border-radius: var(--agy-radius-field, 18px);
        border: 1px solid transparent;
        background: transparent;
        color: var(--mgy-dr-muted);
        font-family: inherit;
        font-size: var(--text-sm, calc(0.75rem * var(--app-font-scale, 1)));
        font-weight: 500;
        line-height: 1;
        cursor: pointer;
        white-space: nowrap;
        user-select: none;
        -webkit-app-region: no-drag;
        transition: background-color 120ms ease, color 120ms ease, border-color 120ms ease;
      }
      @media (max-width: 430px) {
        #mgy-drafts-inbox-btn:not(.floating) {
          padding: 0 7px;
          gap: 4px;
        }
        #mgy-drafts-inbox-btn:not(.floating) .mgy-dr-label {
          display: none;
        }
      }
      #mgy-drafts-inbox-btn:hover,
      #mgy-drafts-inbox-btn.active {
        background: var(--mgy-dr-surface-sub);
        border-color: var(--mgy-dr-border);
        color: var(--mgy-dr-fg);
      }
      #mgy-drafts-inbox-btn.floating {
        position: fixed;
        top: calc(10px + env(safe-area-inset-top, 0px));
        right: 16px;
        z-index: 8050;
        background: var(--mgy-dr-surface);
        border-color: var(--mgy-dr-border);
        box-shadow: 0 4px 14px rgba(0, 0, 0, 0.14);
        backdrop-filter: blur(10px);
        -webkit-backdrop-filter: blur(10px);
      }
      .mgy-dr-badge {
        display: inline-flex;
        align-items: center;
        justify-content: center;
        min-width: calc(16px * var(--app-font-scale, 1));
        height: calc(16px * var(--app-font-scale, 1));
        padding: 0 5px;
        border-radius: var(--agy-radius-field, 18px);
        background: var(--mgy-dr-accent-btn);
        color: #ffffff;
        font-size: var(--text-xs, calc(0.6875rem * var(--app-font-scale, 1)));
        font-weight: 600;
        font-variant-numeric: tabular-nums;
      }

      /* Cross-Device Drafts Inbox Popover */
      #mgy-drafts-popover {
        position: fixed;
        z-index: 8120;
        width: min(calc(396px * var(--app-font-scale, 1)), calc(100vw - 16px));
        max-width: calc(100vw - 16px);
        max-height: calc(100dvh - 76px);
        background: var(--mgy-dr-surface);
        color: var(--mgy-dr-fg);
        border: 1px solid var(--mgy-dr-border);
        border-radius: var(--agy-radius-panel, 21px);
        box-shadow: var(--mgy-dr-shadow);
        display: none;
        flex-direction: column;
        overflow: hidden;
        font-family: inherit;
        font-size: var(--text-sm, calc(0.75rem * var(--app-font-scale, 1)));
        animation: mgyDraftPopIn 140ms cubic-bezier(0.2, 0.8, 0.2, 1);
      }
      .mgy-dr-pop-hdr {
        display: flex;
        align-items: center;
        justify-content: space-between;
        gap: 8px;
        padding: 8px;
        border-bottom: 1px solid var(--mgy-dr-border);
        flex-shrink: 0;
      }
      .mgy-dr-pop-title {
        display: inline-flex;
        align-items: center;
        gap: 8px;
        font-size: var(--text-base, calc(0.875rem * var(--app-font-scale, 1)));
        font-weight: 600;
        color: var(--mgy-dr-fg);
      }
      .mgy-dr-pop-list {
        flex: 1 1 auto;
        min-height: 0;
        overflow-y: auto;
        overscroll-behavior: contain;
        scrollbar-width: none;
        -ms-overflow-style: none;
        padding: 8px;
        display: flex;
        flex-direction: column;
        gap: 8px;
      }
      .mgy-dr-pop-list::-webkit-scrollbar {
        display: none;
        width: 0;
        height: 0;
      }
      .mgy-dr-card {
        border: 1px solid color-mix(in srgb, var(--mgy-dr-border) 78%, transparent);
        border-radius: var(--agy-radius-card, 19px);
        background: var(--mgy-dr-card-bg);
        padding: 8px;
        display: flex;
        flex-direction: column;
        gap: 8px;
        transition: border-color 120ms ease, background-color 120ms ease;
      }
      .mgy-dr-card:hover {
        border-color: color-mix(in srgb, var(--mgy-dr-accent) 45%, var(--mgy-dr-border));
      }
      .mgy-dr-card-top {
        display: flex;
        align-items: center;
        gap: 8px;
        font-size: var(--text-xs, calc(0.6875rem * var(--app-font-scale, 1)));
        color: var(--mgy-dr-muted);
      }
      .mgy-dr-pill {
        display: inline-flex;
        align-items: center;
        padding: 2px 7px;
        border-radius: var(--agy-radius-field, 18px);
        font-size: var(--text-xs, calc(0.6875rem * var(--app-font-scale, 1)));
        font-weight: 600;
        background: var(--mgy-dr-accent-soft);
        color: var(--mgy-dr-accent-text);
        flex-shrink: 0;
      }
      .mgy-dr-pill.neutral {
        background: var(--mgy-dr-pill-neutral-bg);
        color: var(--mgy-dr-pill-neutral-fg);
      }
      .mgy-dr-card-text {
        font-size: var(--text-compact, calc(0.8125rem * var(--app-font-scale, 1)));
        line-height: 1.45;
        color: var(--mgy-dr-fg);
        display: -webkit-box;
        -webkit-line-clamp: 2;
        -webkit-box-orient: vertical;
        overflow: hidden;
        word-break: break-word;
        white-space: pre-wrap;
      }
      .mgy-dr-card-atts {
        display: flex;
        align-items: center;
        gap: 8px;
        flex-wrap: wrap;
      }
      .mgy-dr-mini-thumb {
        width: 28px;
        height: 28px;
        border-radius: max(0px, calc(var(--agy-radius-field, 18px) - 4px));
        object-fit: cover;
        border: 1px solid var(--mgy-dr-border);
        background: var(--mgy-dr-surface-sub);
      }
      .mgy-dr-mini-file {
        display: inline-flex;
        align-items: center;
        gap: 4px;
        min-height: calc(22px * var(--app-font-scale, 1));
        max-width: 160px;
        padding: 2px 7px;
        border-radius: var(--agy-radius-field, 18px);
        border: 1px solid var(--mgy-dr-border);
        background: var(--mgy-dr-surface);
        color: var(--mgy-dr-muted);
        font-size: var(--text-xs, calc(0.6875rem * var(--app-font-scale, 1)));
      }
      .mgy-dr-card-actions {
        display: flex;
        align-items: center;
        gap: 8px;
        margin-top: 0;
      }
      .mgy-dr-btn {
        display: inline-flex;
        align-items: center;
        justify-content: center;
        gap: 6px;
        min-height: calc(28px * var(--app-font-scale, 1));
        padding: 4px 8px;
        border-radius: var(--agy-radius-field, 18px);
        border: 1px solid var(--mgy-dr-border);
        background: var(--mgy-dr-surface);
        color: var(--mgy-dr-fg);
        font-family: inherit;
        font-size: var(--text-sm, calc(0.75rem * var(--app-font-scale, 1)));
        font-weight: 500;
        cursor: pointer;
        white-space: nowrap;
        transition: background-color 110ms ease, border-color 110ms ease, color 110ms ease;
      }
      .mgy-dr-btn:hover {
        background: var(--mgy-dr-surface-sub);
        border-color: color-mix(in srgb, var(--mgy-dr-fg) 24%, transparent);
      }
      .mgy-dr-btn.primary {
        border-color: transparent;
        background: var(--mgy-dr-accent-btn);
        color: #ffffff;
        font-weight: 600;
      }
      .mgy-dr-btn.primary:hover {
        filter: brightness(1.08);
        background: var(--mgy-dr-accent-btn);
        color: #ffffff;
      }
      .mgy-dr-btn.danger-ghost {
        border-color: transparent;
        background: transparent;
        color: var(--mgy-dr-muted);
        padding: 0 6px;
        margin-left: auto;
      }
      .mgy-dr-btn.danger-ghost:hover {
        background: var(--mgy-dr-danger-soft);
        color: var(--mgy-dr-danger);
      }
      .mgy-dr-icon-btn {
        display: inline-flex;
        align-items: center;
        justify-content: center;
        width: calc(26px * var(--app-font-scale, 1));
        height: calc(26px * var(--app-font-scale, 1));
        border-radius: var(--agy-radius-field, 18px);
        border: none;
        background: transparent;
        color: var(--mgy-dr-muted);
        cursor: pointer;
        transition: background-color 110ms ease, color 110ms ease;
      }
      .mgy-dr-icon-btn:hover {
        background: var(--mgy-dr-surface-sub);
        color: var(--mgy-dr-fg);
      }

      /* Roaming Draft Attachments Bar Above Composer */
      #mgy-draft-attachments-bar {
        width: 100%;
        display: none;
        flex-direction: column;
        gap: 8px;
        padding: 8px;
        margin-bottom: 8px;
        border-radius: var(--agy-radius-card, 19px);
        border: 1px solid var(--mgy-dr-border);
        background: var(--mgy-dr-card-bg);
        color: var(--mgy-dr-fg);
        font-family: inherit;
        user-select: none;
        animation: mgyDraftSlideIn 140ms ease-out;
      }
      .mgy-dr-att-hdr {
        display: flex;
        align-items: center;
        gap: 8px;
        font-size: var(--text-xs, calc(0.6875rem * var(--app-font-scale, 1)));
        color: var(--mgy-dr-muted);
      }
      .mgy-dr-att-strip {
        display: flex;
        align-items: center;
        gap: 8px;
        flex-wrap: wrap;
      }
      .mgy-dr-att-img-chip {
        position: relative;
        width: 44px;
        height: 44px;
        border-radius: var(--agy-radius-field, 18px);
        border: 1px solid var(--mgy-dr-border);
        background: var(--mgy-dr-surface-sub);
        overflow: visible;
        flex: 0 0 auto;
      }
      .mgy-dr-att-img-chip img {
        width: 100%;
        height: 100%;
        border-radius: max(0px, calc(var(--agy-radius-field, 18px) - 2px));
        object-fit: cover;
        cursor: zoom-in;
        display: block;
      }
      .mgy-dr-att-img-rm {
        position: absolute;
        top: -5px;
        right: -5px;
        width: 17px;
        height: 17px;
        border-radius: var(--agy-radius-field, 18px);
        border: 1px solid var(--mgy-dr-border);
        background: var(--mgy-dr-surface);
        color: var(--mgy-dr-fg);
        display: inline-flex;
        align-items: center;
        justify-content: center;
        cursor: pointer;
        padding: 0;
        box-shadow: 0 1px 4px rgba(0, 0, 0, 0.2);
      }
      .mgy-dr-att-img-rm:hover {
        background: var(--mgy-dr-danger);
        border-color: var(--mgy-dr-danger);
        color: #ffffff;
      }
      .mgy-dr-att-file-chip {
        display: inline-flex;
        align-items: center;
        gap: 6px;
        min-height: calc(30px * var(--app-font-scale, 1));
        max-width: 240px;
        padding: calc(3px * var(--app-font-scale, 1)) 6px calc(3px * var(--app-font-scale, 1)) 8px;
        border-radius: var(--agy-radius-field, 18px);
        border: 1px solid var(--mgy-dr-border);
        background: var(--mgy-dr-surface-sub);
        color: var(--mgy-dr-fg);
        font-size: var(--text-sm, calc(0.75rem * var(--app-font-scale, 1)));
      }
      .mgy-dr-att-file-name {
        overflow: hidden;
        text-overflow: ellipsis;
        white-space: nowrap;
        min-width: 0;
      }
      .mgy-dr-att-file-size {
        font-size: var(--text-xs, calc(0.6875rem * var(--app-font-scale, 1)));
        color: var(--mgy-dr-muted);
        flex-shrink: 0;
      }
      .mgy-dr-att-file-rm {
        display: inline-flex;
        align-items: center;
        justify-content: center;
        width: 18px;
        height: 18px;
        border-radius: var(--agy-radius-field, 18px);
        border: none;
        background: transparent;
        color: var(--mgy-dr-muted);
        cursor: pointer;
        padding: 0;
        flex-shrink: 0;
      }
      .mgy-dr-att-file-rm:hover {
        background: var(--mgy-dr-danger-soft);
        color: var(--mgy-dr-danger);
      }

      /* Non-Blocking Conflict Resolution Banner Above Composer */
      #mgy-draft-conflict-bar {
        width: 100%;
        display: none;
        flex-direction: column;
        gap: 8px;
        padding: 8px;
        margin-bottom: 8px;
        border-radius: var(--agy-radius-card, 19px);
        border: 1px solid var(--mgy-dr-warn-border);
        background: var(--mgy-dr-warn-bg);
        color: var(--mgy-dr-fg);
        font-family: inherit;
        animation: mgyDraftSlideIn 150ms ease-out;
      }
      .mgy-dr-cf-top {
        display: flex;
        align-items: center;
        gap: 8px;
        font-size: var(--text-sm, calc(0.75rem * var(--app-font-scale, 1)));
        font-weight: 600;
      }
      .mgy-dr-cf-preview {
        font-size: var(--text-sm, calc(0.75rem * var(--app-font-scale, 1)));
        color: var(--mgy-dr-muted);
        overflow: hidden;
        text-overflow: ellipsis;
        white-space: nowrap;
      }
      .mgy-dr-cf-actions {
        display: flex;
        align-items: center;
        gap: 8px;
        flex-wrap: wrap;
      }

      /* Top-Center 3000ms Two-Color Global Floating Toast */
      #mgy-draft-upload-err,
      #mgy-draft-upload-err.floating {
        position: fixed;
        top: calc(14px + env(safe-area-inset-top, 0px));
        left: 50%;
        right: auto;
        bottom: auto;
        transform: translateX(-50%);
        z-index: 99995;
        width: max-content;
        max-width: min(460px, calc(100vw - 24px));
        display: none;
        align-items: center;
        gap: 8px;
        padding: 10px 16px;
        margin: 0;
        border-radius: var(--agy-radius-field, 18px);
        border: 1px solid #991B1B;
        background: #B91C1C;
        color: #FFFFFF;
        font-family: inherit;
        font-size: var(--text-sm, calc(0.8125rem * var(--app-font-scale, 1)));
        font-weight: 500;
        line-height: 1.4;
        box-shadow: var(--mgy-dr-shadow);
        pointer-events: auto;
        cursor: pointer;
        user-select: none;
        transition: opacity 180ms ease-out, transform 180ms ease-out;
        animation: mgyDraftSlideIn 140ms ease-out;
      }
      #mgy-draft-upload-err.is-success {
        background: #15803D;
        border-color: #166534;
        color: #FFFFFF;
      }
      #mgy-draft-upload-err.is-error {
        background: #B91C1C;
        border-color: #991B1B;
        color: #FFFFFF;
      }
      #mgy-draft-upload-err.is-leaving {
        opacity: 0;
        transform: translate(-50%, -8px);
        pointer-events: none;
      }

      /* Lightbox Modal for Full Image Preview */
      #mgy-draft-lightbox {
        position: fixed;
        inset: 0;
        z-index: 99996;
        background: rgba(7, 13, 26, 0.78);
        backdrop-filter: blur(8px);
        -webkit-backdrop-filter: blur(8px);
        display: flex;
        flex-direction: column;
        align-items: center;
        justify-content: center;
        padding: calc(env(safe-area-inset-top, 0px) + 20px) max(16px, calc(env(safe-area-inset-right, 0px) + 16px)) calc(env(safe-area-inset-bottom, 0px) + 20px) max(16px, calc(env(safe-area-inset-left, 0px) + 16px));
        box-sizing: border-box;
        gap: 10px;
        overflow: hidden;
        touch-action: none;
      }
      #mgy-draft-lightbox img {
        max-width: min(92vw, 1100px);
        max-height: 82vh;
        border-radius: var(--agy-radius-card, 19px);
        box-shadow: 0 20px 60px rgba(4, 10, 22, 0.65);
        user-select: none;
        -webkit-user-select: none;
        -webkit-touch-callout: none;
        -webkit-user-drag: none;
        touch-action: none;
        transition: transform 150ms ease-out;
      }
      #mgy-draft-lightbox img.is-interacting {
        transition: none;
      }
    `;
    document.head.appendChild(st);
  }

  // ---- UI Rendering ----

  function findTitlebarActionRow() {
    const tb = document.querySelector('[data-testid="pane-titlebar-toolbar"]');
    if (tb) return tb.querySelector("div.flex.items-center") || tb;
    // Portrait mobile home header: mount inline in the right-aligned action group before search/settings icons.
    // Anchor on `rect.right` (never `rect.left`) so widening the container when inserting our button cannot oscillate.
    const mobileRoot = (typeof document.querySelector === "function" && document.querySelector('[data-testid="mobile-layout"]')) || document.body;
    const vw = window.innerWidth || 0;
    if (mobileRoot && typeof mobileRoot.querySelectorAll === "function" && vw > 0) {
      const candidates = mobileRoot.querySelectorAll("header div.flex.items-center, div.flex.items-center.justify-between > div.flex.items-center, div.border-b div.flex.items-center");
      let best = null;
      let bestWidth = Infinity;
      for (let i = 0; i < candidates.length; i++) {
        const el = candidates[i];
        if (!el || (typeof el.closest === "function" && el.closest('[data-mgy-ai-ui="1"]'))) continue;
        if (typeof el.getBoundingClientRect !== "function" || typeof el.querySelectorAll !== "function") continue;
        const rect = el.getBoundingClientRect();
        if (rect.width <= 0 || rect.height <= 0 || rect.top > 130 || rect.bottom > 175) continue;
        if (rect.right < vw * 0.65 || rect.width >= vw * 0.80) continue;
        const nativeBtns = el.querySelectorAll("button:not(#mgy-drafts-inbox-btn)");
        if (nativeBtns.length < 1) continue;
        if (rect.width < bestWidth) {
          best = el;
          bestWidth = rect.width;
        }
      }
      if (best) return best;
    }
    return null;
  }

  function getInboxDraftsList() {
    const activeScope = getActiveEffectiveScopeKey();
    const list = [];
    for (const st of scopeStates.values()) {
      if (!st || st.deleted) continue;
      const d = st.serverDraft;
      const text = String((d ? d.text : st.text) || "");
      const atts = normalizeAttachmentList(d ? (d.attachments || []) : st.attachments);
      if (text.trim() === "" && atts.length === 0) continue;

      const sk = st.scopeKey;
      const isSessionOrNew = sk.startsWith("session:") || sk.startsWith("new:");
      const fromOtherDevice = !!(d && d.updatedByDeviceId && d.updatedByDeviceId !== DEVICE_ID);
      if (!fromOtherDevice && isScopeInSubmitTransition(sk)) continue;
      const isCurrentActiveEmptyOrDifferent = sk !== activeScope;

      // Include: all session:*, all new:* (except an already-active local-only new:home with no remote edits),
      // and any other-device conv:* drafts!
      if (sk.startsWith("session:")) {
        list.push({ st, draft: d, text, atts, priority: 0 });
      } else if (sk.startsWith("new:")) {
        if (isCurrentActiveEmptyOrDifferent || fromOtherDevice) {
          list.push({ st, draft: d, text, atts, priority: 1 });
        }
      } else if (sk.startsWith("conv:") && fromOtherDevice) {
        list.push({ st, draft: d, text, atts, priority: 2 });
      }
    }
    list.sort((a, b) => {
      if (a.priority !== b.priority) return a.priority - b.priority;
      return (b.st.updatedAtMs || 0) - (a.st.updatedAtMs || 0);
    });
    return list;
  }

  function renderInboxBadgeAndPopover() {
    if (!document.body) return;
    ensureStyles();
    const items = getInboxDraftsList();
    const recoverableItems = getRecoverableSubmissions().filter((x) =>
      x && (x.status === "failed_recoverable" || !isScopeAwaitingSendConfirmation(x.scopeKey))
    );
    const totalCount = items.length + recoverableItems.length;

    let btn = document.getElementById("mgy-drafts-inbox-btn");
    if (!btn) {
      btn = document.createElement("button");
      btn.type = "button";
      btn.id = "mgy-drafts-inbox-btn";
      btn.setAttribute("data-mgy-ai-ui", "1");
      btn.setAttribute("data-mgy-drafts-ui", "1");
      btn.addEventListener("click", (ev) => {
        ev.preventDefault();
        ev.stopPropagation();
        inboxPopoverOpen = !inboxPopoverOpen;
        if (inboxPopoverOpen) {
          pullDraftsFromGateway({ initial: false });
        }
        renderInboxBadgeAndPopover();
      });
    }

    const row = findTitlebarActionRow();
    if (row) {
      btn.classList.remove("floating");
      const turnGroup = document.getElementById("mgy-titlebar-turn-group");
      const targetAnchor = (turnGroup && turnGroup.parentElement === row) ? turnGroup.nextSibling : row.firstChild;
      if (btn.parentElement !== row) {
        row.insertBefore(btn, targetAnchor);
      }
    } else {
      btn.classList.add("floating");
      if (btn.parentElement !== document.body) {
        document.body.appendChild(btn);
      }
    }

    if (totalCount === 0) {
      btn.style.display = "none";
      btn.dataset.renderSig = "";
      inboxPopoverOpen = false;
      const pop = document.getElementById("mgy-drafts-popover");
      if (pop) {
        pop.style.display = "none";
        pop.dataset.renderSig = "";
      }
      return;
    }

    btn.style.display = "inline-flex";
    btn.classList.toggle("active", inboxPopoverOpen);
    const btnSig = `${items.length}:${recoverableItems.length}`;
    if (btn.dataset.renderSig !== btnSig) {
      btn.dataset.renderSig = btnSig;
      const tipTxt = `${T.inboxTitle} (${totalCount})`;
      btn.setAttribute("data-mgy-tip", tipTxt);
      btn.setAttribute("aria-label", tipTxt);
      btn.innerHTML = `${ICONS.inbox}<span class="mgy-dr-label">${esc(T.inboxBtn)}</span><span class="mgy-dr-badge">${esc(T.inboxCount(totalCount))}</span>`;
    }

    let pop = document.getElementById("mgy-drafts-popover");
    if (!inboxPopoverOpen) {
      if (pop) pop.style.display = "none";
      return;
    }
    if (!pop) {
      pop = document.createElement("div");
      pop.id = "mgy-drafts-popover";
      pop.setAttribute("data-mgy-ai-ui", "1");
      pop.setAttribute("data-mgy-drafts-ui", "1");
      document.body.appendChild(pop);
    }

    const rect = btn.getBoundingClientRect();
    const top = Math.min(window.innerHeight - 160, rect.bottom + 8);
    const maxH = Math.max(240, Math.floor(window.innerHeight - top - 8));
    pop.style.display = "flex";
    const popW = Math.min(window.innerWidth - 16, Math.ceil(pop.getBoundingClientRect().width || pop.offsetWidth || 396));
    const left = Math.max(8, Math.min(window.innerWidth - popW - 8, rect.right - popW));
    pop.style.left = `${Math.round(left)}px`;
    pop.style.top = `${Math.round(top)}px`;
    pop.style.maxHeight = `${Math.round(maxH)}px`;

    const activeCid = getActiveCascadeId();
    const recSig = recoverableItems.map((r) => `${r.clientMsgId}@${r.status}@${(r.text || "").length}@${attachmentsSignature(r.attachments || [])}`).join("||");
    const popSig = activeCid + "::" + items.map(({ st, text, atts }) =>
      `${st.scopeKey}@${st.rev}@${st.updatedAtMs}@${text.length}@${attachmentsSignature(atts)}`
    ).join("||") + "::rec:" + recSig;
    if (pop.dataset.renderSig === popSig) return;
    pop.dataset.renderSig = popSig;
    while (pop.children && pop.children.length > 0) {
      const ch = pop.children.pop();
      if (ch && typeof ch.remove === "function") ch.remove();
    }
    pop.innerHTML = `
      <div class="mgy-dr-pop-hdr">
        <span class="mgy-dr-pop-title">${ICONS.inbox}<span>${esc(T.inboxTitle)}</span><span class="mgy-dr-badge">${esc(T.inboxCount(totalCount))}</span></span>
        <span style="display:inline-flex;align-items:center;gap:2px;">
          <button type="button" class="mgy-dr-icon-btn" data-dr-refresh data-mgy-tip="${esc(T.refresh)}" aria-label="${esc(T.refresh)}">${ICONS.refresh}</button>
          <button type="button" class="mgy-dr-icon-btn" data-dr-close data-mgy-tip="${esc(T.close)}" aria-label="${esc(T.close)}">${ICONS.close}</button>
        </span>
      </div>
      <div class="mgy-dr-pop-list">
        ${items.map(({ st, draft, text, atts }) => {
          const sk = st.scopeKey;
          const scopeLabel = sk.startsWith("session:") ? T.scopeSession : (sk.startsWith("new:") ? T.scopeNew : T.scopeConv);
          const devLabel = (draft && draft.updatedByDeviceLabel) || "";
          const rel = fmtRelTime(st.updatedAtMs);
          const subTitle = (draft && (draft.title || draft.workspaceName)) || (sk.startsWith("conv:") ? sk.slice(5, 13) : "");
          const previewText = text.trim() || T.attachmentsOnly;
          const isOtherConv = sk.startsWith("conv:") && sk.slice(5) !== activeCid;
          const attHtml = atts.length > 0 ? `
            <div class="mgy-dr-card-atts">
              ${atts.slice(0, 4).map((a) => isImageAttachment(a)
                ? `<img class="mgy-dr-mini-thumb" src="${ATTACHMENTS_ENDPOINT}/${encodeURIComponent(a.attachmentId)}?preview=thumb" alt="${esc(a.filename)}" data-mgy-tip="${esc(a.filename)}" />`
                : `<span class="mgy-dr-mini-file" data-mgy-tip="${esc(a.filename)}">${ICONS.file}<span style="overflow:hidden;text-overflow:ellipsis;white-space:nowrap;">${esc(a.filename)}</span></span>`
              ).join("")}
              ${atts.length > 4 ? `<span class="mgy-dr-pill neutral">+${atts.length - 4}</span>` : ""}
            </div>` : "";
          return `
            <div class="mgy-dr-card" data-dr-scope="${esc(sk)}">
              <div class="mgy-dr-card-top">
                <span class="mgy-dr-pill">${esc(scopeLabel)}</span>
                ${devLabel ? `<span class="mgy-dr-pill neutral">${esc(devLabel)}</span>` : ""}
                ${subTitle ? `<span style="overflow:hidden;text-overflow:ellipsis;white-space:nowrap;min-width:0;">${esc(subTitle)}</span>` : ""}
                ${rel ? `<span style="margin-left:auto;flex-shrink:0;">${esc(rel)}</span>` : ""}
              </div>
              <div class="mgy-dr-card-text">${esc(previewText)}</div>
              ${attHtml}
              <div class="mgy-dr-card-actions">
                ${isOtherConv
                  ? `<button type="button" class="mgy-dr-btn primary" data-dr-open="${esc(sk.slice(5))}">${ICONS.external}<span>${esc(T.openConvBtn)}</span></button><button type="button" class="mgy-dr-btn" data-dr-resume="${esc(sk)}">${ICONS.arrowDownLeft}<span>${esc(T.copyHereBtn || T.resumeBtn)}</span></button>`
                  : `<button type="button" class="mgy-dr-btn primary" data-dr-resume="${esc(sk)}">${ICONS.arrowDownLeft}<span>${esc(T.resumeBtn)}</span></button>`}
                <button type="button" class="mgy-dr-btn danger-ghost" data-dr-delete="${esc(sk)}" data-mgy-tip="${esc(T.deleteBtn)}" aria-label="${esc(T.deleteBtn)}">${ICONS.trash}</button>
              </div>
            </div>
          `;
        }).join("")}
      </div>
    `;

    const refBtn = pop.querySelector("[data-dr-refresh]");
    if (refBtn) refBtn.addEventListener("click", () => {
      checkUnresolvedSubmissions();
      pullDraftsFromGateway({ initial: true });
    });
    const clsBtn = pop.querySelector("[data-dr-close]");
    if (clsBtn) clsBtn.addEventListener("click", () => { inboxPopoverOpen = false; renderInboxBadgeAndPopover(); });

    pop.querySelectorAll("[data-dr-resume]").forEach((b) => {
      b.addEventListener("click", (ev) => {
        ev.preventDefault();
        ev.stopPropagation();
        const sk = b.getAttribute("data-dr-resume");
        if (sk) resumeRemoteDraftIntoComposer(sk);
      });
    });
    pop.querySelectorAll("[data-dr-open]").forEach((b) => {
      b.addEventListener("click", (ev) => {
        ev.preventDefault();
        ev.stopPropagation();
        const cid = b.getAttribute("data-dr-open");
        if (cid) {
          inboxPopoverOpen = false;
          renderInboxBadgeAndPopover();
          location.assign("/c/" + encodeURIComponent(cid));
        }
      });
    });
    pop.querySelectorAll("[data-dr-delete]").forEach((b) => {
      b.addEventListener("click", (ev) => {
        ev.preventDefault();
        ev.stopPropagation();
        const sk = b.getAttribute("data-dr-delete");
        if (sk) deleteRemoteDraft(sk);
      });
    });

    if (recoverableItems.length > 0) {
      const recListEl = document.createElement("div");
      recListEl.setAttribute("id", "mgy-dr-recoverable-list");
      recListEl.classList.add("mgy-dr-pop-list");
      for (const rec of recoverableItems) {
        const card = document.createElement("div");
        card.classList.add("mgy-dr-card");
        card.setAttribute("data-dr-recoverable-card", rec.clientMsgId);

        const topRow = document.createElement("div");
        topRow.classList.add("mgy-dr-card-top");
        const statusPill = document.createElement("span");
        statusPill.classList.add("mgy-dr-pill", "neutral");
        statusPill.textContent = rec.status === "failed_recoverable"
          ? (T.scopeFailedCopy || "发送失败副本")
          : (T.scopePendingCopy || "待确认发送");
        topRow.appendChild(statusPill);
        const recRel = fmtRelTime(rec.updatedAtMs || rec.createdAtMs);
        if (recRel) {
          const timeSpan = document.createElement("span");
          timeSpan.style.marginLeft = "auto";
          timeSpan.style.flexShrink = "0";
          timeSpan.textContent = recRel;
          topRow.appendChild(timeSpan);
        }
        card.appendChild(topRow);

        const preview = document.createElement("div");
        preview.classList.add("mgy-dr-card-text");
        const recAttCount = Array.isArray(rec.attachments) ? rec.attachments.length : 0;
        const previewTxt = String(rec.text || "").trim() || T.attachmentsOnly;
        preview.textContent = recAttCount > 0 ? `${previewTxt} (${T.attachmentsCount(recAttCount)})` : previewTxt;
        card.appendChild(preview);

        const actions = document.createElement("div");
        actions.classList.add("mgy-dr-card-actions");

        const restoreBtn = document.createElement("button");
        restoreBtn.type = "button";
        restoreBtn.classList.add("mgy-dr-btn", "primary");
        restoreBtn.setAttribute("id", "mgy-dr-restore-" + rec.clientMsgId);
        restoreBtn.setAttribute("data-dr-restore", rec.clientMsgId);
        restoreBtn.textContent = T.resumeBtn || "恢复提交";
        restoreBtn.addEventListener("click", (ev) => {
          if (ev && typeof ev.preventDefault === "function") ev.preventDefault();
          if (ev && typeof ev.stopPropagation === "function") ev.stopPropagation();
          restoreFailedSubmission(rec.clientMsgId);
        });
        actions.appendChild(restoreBtn);

        const dismissBtn = document.createElement("button");
        dismissBtn.type = "button";
        dismissBtn.classList.add("mgy-dr-btn", "danger-ghost");
        dismissBtn.setAttribute("id", "mgy-dr-dismiss-rec-" + rec.clientMsgId);
        dismissBtn.setAttribute("data-dr-dismiss-recoverable", rec.clientMsgId);
        dismissBtn.textContent = T.deleteBtn || "丢弃";
        dismissBtn.addEventListener("click", (ev) => {
          if (ev && typeof ev.preventDefault === "function") ev.preventDefault();
          if (ev && typeof ev.stopPropagation === "function") ev.stopPropagation();
          removeRecoverableSubmissionById(rec.clientMsgId);
          renderInboxBadgeAndPopover();
        });
        actions.appendChild(dismissBtn);

        card.appendChild(actions);
        recListEl.appendChild(card);
      }
      pop.appendChild(recListEl);
    }
  }

  function findComposerMountAnchor() {
    const inputBox = document.querySelector('[data-testid="agent-input-box"]');
    const cardOuter = document.getElementById("antigravity.agentSidePanelInputBox") || document.querySelector('[data-testid="chat-composer"]');
    if (!cardOuter || !cardOuter.parentElement) return null;
    const mountParent = (inputBox && cardOuter.parentElement === inputBox) ? inputBox : cardOuter.parentElement;
    return { mountParent, cardOuter };
  }

  function hashDataUrlCached(dataUrl) {
    if (typeof dataUrl !== "string" || !dataUrl.startsWith("data:")) return "";
    const key = dataUrl.length + ":" + dataUrl.slice(0, 96) + ":" + dataUrl.slice(-32);
    if (dataUrlShaCache.has(key)) return dataUrlShaCache.get(key);
    const bytes = decodeBase64ToBytes(dataUrl);
    if (!bytes || bytes.length === 0) return "";
    const sha = sha256Hex(bytes);
    if (dataUrlShaCache.size >= 64) {
      const firstKey = dataUrlShaCache.keys().next().value;
      if (firstKey !== undefined) dataUrlShaCache.delete(firstKey);
    }
    dataUrlShaCache.set(key, sha);
    return sha;
  }

  function extractNativeAttachmentInfo(el) {
    const img = el && typeof el.querySelector === "function" ? el.querySelector("img") : null;
    const src = img ? String(img.getAttribute("src") || "") : "";
    const idMatch = src.match(/\/api\/v1\/attachments\/([0-9a-f]{16})/i);
    const explicitId = (
      (el && el.getAttribute && (el.getAttribute("data-attachment-id") || el.getAttribute("data-mgy-att-id"))) ||
      (idMatch ? idMatch[1] : "")
    ).toLowerCase();
    const dataSha = src.startsWith("data:") ? hashDataUrlCached(src) : "";
    const nameCandidates = [];
    const pushName = (v) => {
      const s = String(v || "").trim();
      if (s && !nameCandidates.includes(s)) nameCandidates.push(s);
    };
    if (el && el.getAttribute) {
      pushName(el.getAttribute("title"));
      pushName(el.getAttribute("aria-label"));
    }
    if (img) {
      pushName(img.getAttribute("alt"));
      pushName(img.getAttribute("title"));
    }
    if (el && el.textContent) {
      const txt = String(el.textContent).replace(/\s+/g, " ").trim();
      if (txt && txt.length <= 160) pushName(txt);
    }
    return { el, explicitId, dataSha, nameCandidates, isImage: Boolean(img) };
  }

  function collectLocalStorageMediaShas(localKey) {
    const shas = new Set();
    if (!localKey) return shas;
    try {
      const map = readLocalDraftsMap();
      const entry = map[localKey];
      if (!entry || !Array.isArray(entry.media)) return shas;
      for (const m of entry.media) {
        if (!m || typeof m !== "object") continue;
        const rawB64 = m.inlineData || m.base64Data || (m.payload && m.payload.case === "inlineData" ? m.payload.value : "");
        if (typeof rawB64 === "string" && rawB64.length > 0) {
          const sha = hashDataUrlCached(rawB64.startsWith("data:") ? rawB64 : ("data:application/octet-stream;base64," + rawB64));
          if (sha) shas.add(sha);
        }
      }
    } catch (_) {}
    return shas;
  }

  function reconcileNativeDisplayedAttachments(scopeKey, allAtts) {
    const matchedIds = new Set();
    const elByAttId = new Map();
    const attIdByEl = new Map();
    const list = normalizeAttachmentList(allAtts);
    if (!scopeKey || list.length === 0) {
      return { matchedIds, elByAttId, attIdByEl };
    }

    const comp = findComposerContainer();
    const nativeEls = (comp && typeof comp.querySelectorAll === "function")
      ? Array.from(comp.querySelectorAll('[data-testid="input-attachment"]'))
      : [];
    const trackedSet = nativeDisplayedIdsByScope.get(scopeKey) || null;
    const now = Date.now();

    if (nativeEls.length === 0) {
      // No native [data-testid="input-attachment"] currently mounted in composer:
      // only keep items inside their brief post-paste mount grace window so they don't flicker.
      for (const a of list) {
        const aid = a.attachmentId.toLowerCase();
        const graceUntil = nativeGraceUntilById.get(aid) || 0;
        if (graceUntil > now && trackedSet && trackedSet.has(aid)) {
          matchedIds.add(aid);
        }
      }
      return { matchedIds, elByAttId, attIdByEl };
    }

    const nativeInfos = nativeEls.map(extractNativeAttachmentInfo);
    const usedEls = new Set();
    const assignMatch = (att, info) => {
      const aid = att.attachmentId.toLowerCase();
      matchedIds.add(aid);
      elByAttId.set(aid, info.el);
      attIdByEl.set(info.el, aid);
      usedEls.add(info.el);
    };

    // Pass 1: Explicit attachment ID match
    for (const a of list) {
      const aid = a.attachmentId.toLowerCase();
      const found = nativeInfos.find((inf) => !usedEls.has(inf.el) && inf.explicitId === aid);
      if (found) assignMatch(a, found);
    }

    // Pass 2: Cryptographic SHA-256 match for data: URLs
    for (const a of list) {
      const aid = a.attachmentId.toLowerCase();
      if (matchedIds.has(aid) || !a.sha256) continue;
      const found = nativeInfos.find((inf) => !usedEls.has(inf.el) && inf.dataSha && inf.dataSha === a.sha256);
      if (found) assignMatch(a, found);
    }

    // Pass 3: Filename match
    for (const a of list) {
      const aid = a.attachmentId.toLowerCase();
      if (matchedIds.has(aid) || !a.filename) continue;
      const lowerName = a.filename.toLowerCase();
      const found = nativeInfos.find((inf) =>
        !usedEls.has(inf.el) &&
        inf.nameCandidates.some((c) => c.toLowerCase() === lowerName || c.toLowerCase().includes(lowerName))
      );
      if (found) assignMatch(a, found);
    }

    // Pass 4: Tracked nativeDisplayedIdsByScope matched against remaining native elements (same kind preferred)
    if (trackedSet && trackedSet.size > 0) {
      for (const a of list) {
        const aid = a.attachmentId.toLowerCase();
        if (matchedIds.has(aid) || !trackedSet.has(aid)) continue;
        const wantImg = isImageAttachment(a);
        const found = nativeInfos.find((inf) => !usedEls.has(inf.el) && inf.isImage === wantImg) ||
          nativeInfos.find((inf) => !usedEls.has(inf.el));
        if (found) assignMatch(a, found);
      }
    }

    // Pass 5: Post-reload localStorage media SHA256 fallback (for blob: URL thumbnails restored by Antigravity)
    if (usedEls.size < nativeInfos.length) {
      const localShas = collectLocalStorageMediaShas(getActiveLocalKey());
      if (localShas.size > 0) {
        for (const a of list) {
          const aid = a.attachmentId.toLowerCase();
          if (matchedIds.has(aid) || !a.sha256 || !localShas.has(a.sha256)) continue;
          const wantImg = isImageAttachment(a);
          const found = nativeInfos.find((inf) => !usedEls.has(inf.el) && inf.isImage === wantImg) ||
            nativeInfos.find((inf) => !usedEls.has(inf.el));
          if (found) assignMatch(a, found);
        }
      }
    }

    // Sync tracked set & live DOM element refs for bidirectional removal detection (T3-004)
    if (matchedIds.size > 0) {
      let set = nativeDisplayedIdsByScope.get(scopeKey);
      if (!set) {
        set = new Set();
        nativeDisplayedIdsByScope.set(scopeKey, set);
      }
      for (const id of matchedIds) set.add(id);
    }
    if (comp) {
      const nextTracked = trackedNativeAttachments.filter((t) => t.scopeKey !== scopeKey);
      for (const [aid, el] of elByAttId.entries()) {
        nextTracked.push({ el, attId: aid, scopeKey, comp });
      }
      trackedNativeAttachments = nextTracked;
    }

    return { matchedIds, elByAttId, attIdByEl };
  }

  function clickNativeAttachmentRemoveButton(attEl) {
    if (!attEl || typeof attEl.querySelector !== "function") return false;
    const btn =
      attEl.querySelector('button[aria-label*="remove" i], button[aria-label*="delete" i], button[aria-label*="close" i]') ||
      attEl.querySelector('button[title*="remove" i], button[title*="delete" i], button[title*="移除"], button[title*="删除"], button[title*="刪除"], button[title*="削除"]') ||
      attEl.querySelector("button");
    if (!btn) return false;
    suppressNativeRemovalSync = true;
    try {
      btn.click();
      return true;
    } catch (_) {
      return false;
    } finally {
      setTimeout(() => { suppressNativeRemovalSync = false; }, 120);
    }
  }

  function removeAttachmentFromLocalStorageMedia(scopeKey, targetAtt) {
    if (!targetAtt) return;
    const lk = mapScopeKeyToLocalKey(scopeKey) || (scopeKey === getActiveEffectiveScopeKey() ? getActiveLocalKey() : null);
    if (!lk) return;
    const map = readLocalDraftsMap();
    const entry = map[lk];
    if (!entry || !Array.isArray(entry.media) || entry.media.length === 0) return;
    const targetId = String(targetAtt.attachmentId || "").toLowerCase();
    const targetSha = String(targetAtt.sha256 || "").toLowerCase();
    const targetName = String(targetAtt.filename || "").toLowerCase();
    let changed = false;
    const nextMedia = entry.media.filter((m) => {
      if (!m || typeof m !== "object") return true;
      const uri = String(m.uri || "").toLowerCase();
      if (targetId && uri.includes(targetId)) { changed = true; return false; }
      const rawB64 = m.inlineData || m.base64Data || (m.payload && m.payload.case === "inlineData" ? m.payload.value : "");
      if (targetSha && typeof rawB64 === "string" && rawB64.length > 0) {
        const sha = hashDataUrlCached(rawB64.startsWith("data:") ? rawB64 : ("data:application/octet-stream;base64," + rawB64));
        if (sha === targetSha) { changed = true; return false; }
      }
      const mName = String(m.fileName || m.filename || m.name || "").toLowerCase();
      if (targetName && mName && mName === targetName) { changed = true; return false; }
      return true;
    });
    if (changed) {
      writeLocalDraftEntry(lk, { editorStateJson: entry.editorStateJson, media: nextMedia });
    }
  }

  function removeAttachmentFromScope(scopeKey, attId, opts = {}) {
    const cleanId = String(attId || "").toLowerCase();
    if (!scopeKey || !cleanId) return false;
    const st = scopeStates.get(scopeKey);
    if (!st) return false;
    const curList = normalizeAttachmentList(st.attachments);
    const targetAtt = curList.find((x) => x.attachmentId.toLowerCase() === cleanId);
    const nextList = curList.filter((x) => x.attachmentId.toLowerCase() !== cleanId);
    const remSet = new Set((st.removedAttachmentIds || []).map((x) => String(x || "").toLowerCase()));
    const alreadyRemoved = !targetAtt && remSet.has(cleanId);
    if (alreadyRemoved) return false;

    if (opts.syncNative !== false && scopeKey === getActiveEffectiveScopeKey()) {
      const rec = reconcileNativeDisplayedAttachments(scopeKey, curList);
      const nativeEl = rec.elByAttId.get(cleanId);
      if (nativeEl) clickNativeAttachmentRemoveButton(nativeEl);
      removeAttachmentFromLocalStorageMedia(scopeKey, targetAtt);
    }

    st.attachments = nextList;
    remSet.add(cleanId);
    st.removedAttachmentIds = [...remSet].slice(-64);
    const nset = nativeDisplayedIdsByScope.get(scopeKey);
    if (nset) nset.delete(cleanId);
    nativeGraceUntilById.delete(cleanId);
    trackedNativeAttachments = trackedNativeAttachments.filter((t) => !(t.scopeKey === scopeKey && t.attId === cleanId));
    st.editVersion = (st.editVersion || 0) + 1;
    st.dirty = true;
    renderAllUI();
    flushScopeNow(scopeKey, { keepalive: false });
    return true;
  }

  function checkTrackedNativeRemovals() {
    if (suppressNativeRemovalSync || isProgrammaticHydrating) return;
    const activeScope = getActiveEffectiveScopeKey();
    if (!activeScope || activeScope !== lastActiveScopeKey) return;
    if (isScopeAwaitingSendConfirmation(activeScope)) return;
    const wsSendUntil = pendingWsSendByScope.get(activeScope) || 0;
    if (wsSendUntil > Date.now()) return;
    const st = scopeStates.get(activeScope);
    if (!st || st.deleted) return;

    const candidateDetachedIds = [];
    for (const item of trackedNativeAttachments) {
      if (item.scopeKey !== activeScope) continue;
      // Only consider removal when the SAME composer container is still mounted (not route unmount!)
      if (item.comp && item.comp.isConnected && item.el && !item.el.isConnected) {
        candidateDetachedIds.push(item.attId);
      }
    }
    if (candidateDetachedIds.length === 0) return;

    // Re-reconcile against the LIVE composer DOM BEFORE treating detached element refs as removed!
    // React frequently unmounts & remounts [data-testid="input-attachment"] elements (e.g. image decode,
    // thumbnail swap, reorder, or layout re-render); if the attachment is still represented by a fresh
    // connected DOM node in the same composer, rebind trackedNativeAttachments and NEVER delete it.
    const liveRec = reconcileNativeDisplayedAttachments(activeScope, st.attachments);
    const now = Date.now();
    const removedIds = [];
    for (const id of candidateDetachedIds) {
      const cleanId = String(id || "").toLowerCase();
      if (!cleanId) continue;
      if (liveRec.matchedIds.has(cleanId)) continue;
      if ((nativeGraceUntilById.get(cleanId) || 0) > now) continue;
      removedIds.push(cleanId);
    }
    if (removedIds.length === 0) return;
    for (const id of removedIds) {
      removeAttachmentFromScope(activeScope, id, { syncNative: false });
    }
  }

  function renderAttachmentsBar() {
    const anchor = findComposerMountAnchor();
    if (!anchor) return;
    ensureStyles();

    const activeLk = getActiveLocalKey();
    const activeScope = getActiveEffectiveScopeKey();
    const resumedScope = resumedScopeByLocalKey.get(activeLk) || "";
    const st = scopeStates.get(activeScope);
    const allAtts = st && !st.deleted ? normalizeAttachmentList(st.attachments) : [];
    const { matchedIds } = reconcileNativeDisplayedAttachments(activeScope, allAtts);
    const roamingAtts = allAtts.filter((a) => !matchedIds.has(a.attachmentId.toLowerCase()));

    let bar = document.getElementById("mgy-draft-attachments-bar");
    const wsSendPending = (pendingWsSendByScope.get(activeScope) || 0) > Date.now();
    if (wsSendPending || (roamingAtts.length === 0 && !resumedScope && uploadingCount === 0)) {
      if (bar) {
        bar.style.display = "none";
        bar.dataset.renderSig = "";
      }
      return;
    }

    if (!bar) {
      bar = document.createElement("div");
      bar.id = "mgy-draft-attachments-bar";
      bar.setAttribute("data-mgy-ai-ui", "1");
      bar.setAttribute("data-mgy-drafts-ui", "1");
    }
    const nextPromptBar = document.getElementById("mgy-next-prompt-bar");
    const attInsertBefore = (nextPromptBar && nextPromptBar.parentElement === anchor.mountParent) ? nextPromptBar : anchor.cardOuter;
    if (bar.parentElement !== anchor.mountParent || bar.nextElementSibling !== attInsertBefore) {
      anchor.mountParent.insertBefore(bar, attInsertBefore);
    }

    bar.style.display = "flex";
    const resumedLabel = resumedScope
      ? ((st && st.serverDraft && (st.serverDraft.title || st.serverDraft.workspaceName)) || resumedScope.replace(/^(session|new):/, ""))
      : "";
    const hasRemoteDeviceAtt = roamingAtts.some((a) => a && a.addedByDeviceId && a.addedByDeviceId !== DEVICE_ID);
    const isLocalOnlyDirect = uploadingCount === 0 && !resumedScope && roamingAtts.length > 0 && !hasRemoteDeviceAtt;
    const barSig = `${activeScope}::${resumedScope}::${resumedLabel}::${uploadingCount}::${isLocalOnlyDirect ? "local" : "sync"}::${attachmentsSignature(roamingAtts)}`;
    if (bar.dataset.renderSig === barSig) return;
    bar.dataset.renderSig = barSig;

    bar.innerHTML = `
      <div class="mgy-dr-att-hdr">
        ${isLocalOnlyDirect ? ICONS.paperclip : ICONS.cloud}
        ${resumedScope ? `<span class="mgy-dr-pill">${esc(T.resumedPrefix)}: ${esc(resumedLabel)}</span>` : ""}
        <span>${uploadingCount > 0 ? esc(T.uploadingAtt) : esc(isLocalOnlyDirect ? T.localUploadedHint : T.syncedHint)}</span>
        ${uploadingCount > 0 ? `<button type="button" class="mgy-dr-icon-btn" data-dr-cancel-uploads style="margin-left:auto;width:calc(20px * var(--app-font-scale, 1));height:calc(20px * var(--app-font-scale, 1));" data-mgy-tip="${esc(T.close)}" aria-label="${esc(T.close)}">${ICONS.close}</button>` : ""}
        ${resumedScope ? `<button type="button" class="mgy-dr-icon-btn" data-dr-unlink style="${uploadingCount > 0 ? "" : "margin-left:auto;"}width:calc(20px * var(--app-font-scale, 1));height:calc(20px * var(--app-font-scale, 1));" data-mgy-tip="${esc(T.unlinkSession)}" aria-label="${esc(T.unlinkSession)}">${ICONS.close}</button>` : ""}
      </div>
      ${roamingAtts.length > 0 ? `
        <div class="mgy-dr-att-strip">
          ${roamingAtts.map((a) => {
            if (isImageAttachment(a)) {
              const thumbUrl = `${ATTACHMENTS_ENDPOINT}/${encodeURIComponent(a.attachmentId)}?preview=thumb`;
              return `
                <div class="mgy-dr-att-img-chip" data-dr-att-id="${esc(a.attachmentId)}" data-mgy-tip="${esc(a.filename)}${a.sizeBytes ? " · " + humanSize(a.sizeBytes) : ""}">
                  <img src="${thumbUrl}" alt="${esc(a.filename)}" draggable="false" data-dr-preview="${esc(a.attachmentId)}" />
                  <button type="button" class="mgy-dr-att-img-rm" data-dr-rm-att="${esc(a.attachmentId)}" data-mgy-tip="${esc(T.removeAttTip)}" aria-label="${esc(T.removeAttTip)}">${ICONS.close}</button>
                </div>
              `;
            }
            const sz = humanSize(a.sizeBytes);
            return `
              <div class="mgy-dr-att-file-chip" data-dr-att-id="${esc(a.attachmentId)}" data-mgy-tip="${esc(a.filename)}${sz ? " · " + sz : ""}">
                ${ICONS.paperclip}
                <span class="mgy-dr-att-file-name">${esc(a.filename)}</span>
                ${sz ? `<span class="mgy-dr-att-file-size">${esc(sz)}</span>` : ""}
                <button type="button" class="mgy-dr-att-file-rm" data-dr-rm-att="${esc(a.attachmentId)}" data-mgy-tip="${esc(T.removeAttTip)}" aria-label="${esc(T.removeAttTip)}">${ICONS.close}</button>
              </div>
            `;
          }).join("")}
        </div>
      ` : ""}
    `;

    const cancelUploadsBtn = bar.querySelector("[data-dr-cancel-uploads]");
    if (cancelUploadsBtn) {
      cancelUploadsBtn.addEventListener("click", (ev) => {
        ev.preventDefault();
        ev.stopPropagation();
        cancelAllAttachmentUploads(activeScope);
      });
    }

    const unlinkBtn = bar.querySelector("[data-dr-unlink]");
    if (unlinkBtn) {
      unlinkBtn.addEventListener("click", (ev) => {
        ev.preventDefault();
        ev.stopPropagation();
        resumedScopeByLocalKey.delete(activeLk);
        renderAllUI();
      });
    }

    bar.querySelectorAll("[data-dr-rm-att]").forEach((b) => {
      b.addEventListener("click", (ev) => {
        ev.preventDefault();
        ev.stopPropagation();
        const attId = String(b.getAttribute("data-dr-rm-att") || "").toLowerCase();
        if (!attId) return;
        removeAttachmentFromScope(activeScope, attId, { syncNative: true });
      });
    });

    bar.querySelectorAll("[data-dr-preview]").forEach((img) => {
      img.addEventListener("click", (ev) => {
        ev.preventDefault();
        ev.stopPropagation();
        const attId = String(img.getAttribute("data-dr-preview") || "").toLowerCase();
        const found = roamingAtts.find((x) => x.attachmentId.toLowerCase() === attId);
        if (found) {
          lightboxAtt = found;
          renderLightbox();
        }
      });
    });
  }

  function reorderDraftAttachmentsInScope(fromAttId, toAttId) {
    const fromId = String(fromAttId || "").toLowerCase();
    const toId = String(toAttId || "").toLowerCase();
    if (!fromId || !toId || fromId === toId) return false;
    const activeScope = getActiveEffectiveScopeKey();
    const st = scopeStates.get(activeScope);
    if (!activeScope || !st || st.deleted) return false;
    const list = normalizeAttachmentList(st.attachments);
    const fromIdx = list.findIndex((a) => a.attachmentId.toLowerCase() === fromId);
    const toIdx = list.findIndex((a) => a.attachmentId.toLowerCase() === toId);
    if (fromIdx < 0 || toIdx < 0 || fromIdx === toIdx) return false;
    const next = list.slice();
    const [moved] = next.splice(fromIdx, 1);
    next.splice(toIdx, 0, moved);
    st.editVersion = (st.editVersion || 0) + 1;
    st.attachments = next;
    st.dirty = true;
    renderAttachmentsBar();
    flushScopeNow(activeScope, { keepalive: false });
    return true;
  }

  function syncNativeReorderedAttachmentsToDraft(detail) {
    const activeScope = getActiveEffectiveScopeKey();
    const st = scopeStates.get(activeScope);
    if (!activeScope || !st || st.deleted) return;
    const list = normalizeAttachmentList(st.attachments);
    if (list.length < 2) return;
    const fromIdx = detail && Number.isInteger(detail.fromIdx) ? detail.fromIdx : -1;
    const toIdx = detail && Number.isInteger(detail.toIdx) ? detail.toIdx : -1;
    if (fromIdx < 0 || toIdx < 0 || fromIdx === toIdx) return;

    const trackedSet = nativeDisplayedIdsByScope.get(activeScope);
    const nativeSlots = [];
    for (let i = 0; i < list.length; i++) {
      const aid = list[i].attachmentId.toLowerCase();
      if (!trackedSet || trackedSet.size === 0 || trackedSet.has(aid)) {
        nativeSlots.push(i);
      }
    }
    if (fromIdx >= nativeSlots.length || toIdx >= nativeSlots.length) return;

    const nativeItems = nativeSlots.map((slotIdx) => list[slotIdx]);
    const [moved] = nativeItems.splice(fromIdx, 1);
    nativeItems.splice(toIdx, 0, moved);

    const next = list.slice();
    for (let i = 0; i < nativeSlots.length; i++) {
      next[nativeSlots[i]] = nativeItems[i];
    }
    if (attachmentsSignature(next) !== attachmentsSignature(list)) {
      st.editVersion = (st.editVersion || 0) + 1;
      st.attachments = next;
      st.dirty = true;
      reconcileNativeDisplayedAttachments(activeScope, next);
      flushScopeNow(activeScope, { keepalive: false });
    }
  }

  window.__mgyReorderDraftAttachments = reorderDraftAttachmentsInScope;
  window.addEventListener("mgy:native-attachments-reordered", (ev) => {
    syncNativeReorderedAttachmentsToDraft(ev && ev.detail ? ev.detail : null);
  });

  function renderConflictBanner() {
    const anchor = findComposerMountAnchor();
    if (!anchor) return;
    ensureStyles();

    const activeScope = getActiveEffectiveScopeKey();
    const st = scopeStates.get(activeScope);
    let bar = document.getElementById("mgy-draft-conflict-bar");
    if (!st || !st.conflict || !st.conflict.serverDraft) {
      if (bar) {
        bar.style.display = "none";
        bar.dataset.renderSig = "";
      }
      return;
    }

    if (!bar) {
      bar = document.createElement("div");
      bar.id = "mgy-draft-conflict-bar";
      bar.setAttribute("data-mgy-ai-ui", "1");
      bar.setAttribute("data-mgy-drafts-ui", "1");
      // Prevent clicking banner buttons from stealing focus away from composer
      bar.addEventListener("mousedown", (ev) => { ev.preventDefault(); });
    }
    const attBar = document.getElementById("mgy-draft-attachments-bar");
    const nextPromptBar = document.getElementById("mgy-next-prompt-bar");
    const insertBeforeEl = (attBar && attBar.parentElement === anchor.mountParent)
      ? attBar
      : ((nextPromptBar && nextPromptBar.parentElement === anchor.mountParent) ? nextPromptBar : anchor.cardOuter);
    if (bar.parentElement !== anchor.mountParent || bar.nextElementSibling !== insertBeforeEl) {
      anchor.mountParent.insertBefore(bar, insertBeforeEl);
    }

    const remote = st.conflict.serverDraft;
    const devLabel = remote.updatedByDeviceLabel || T.otherDevice;
    const rel = fmtRelTime(remote.updatedAtMs);
    const titleText = remote.deleted ? T.conflictCleared(devLabel) : T.conflictTitle(devLabel);
    const remotePreview = remote.deleted
      ? ""
      : ((remote.text || "").trim() || (remote.attachments && remote.attachments.length ? T.attachmentsCount(remote.attachments.length) : ""));
    const remoteAttBadge = (!remote.deleted && Array.isArray(remote.attachments) && remote.attachments.length > 0 && (remote.text || "").trim())
      ? ` · ${T.attachmentsCount(remote.attachments.length)}`
      : "";

    bar.style.display = "flex";
    const cfSig = `${activeScope}::${remote.rev || 0}::${remote.deleted ? 1 : 0}::${remote.textHash || ""}::${attachmentsSignature(remote.attachments || [])}`;
    if (bar.dataset.renderSig === cfSig) return;
    bar.dataset.renderSig = cfSig;
    bar.innerHTML = `
      <div class="mgy-dr-cf-top">
        <span style="display:inline-flex;color:var(--mgy-dr-warn);flex-shrink:0;">${ICONS.alert}</span>
        <span style="min-width:0;overflow:hidden;text-overflow:ellipsis;white-space:nowrap;">${esc(titleText)}</span>
        ${rel ? `<span style="font-size:var(--text-xs, calc(0.6875rem * var(--app-font-scale, 1)));font-weight:400;color:var(--mgy-dr-muted);flex-shrink:0;">${esc(rel)}</span>` : ""}
        <button type="button" class="mgy-dr-icon-btn" data-cf-dismiss style="margin-left:auto;width:calc(20px * var(--app-font-scale, 1));height:calc(20px * var(--app-font-scale, 1));" data-mgy-tip="${esc(T.close)}" aria-label="${esc(T.close)}">${ICONS.close}</button>
      </div>
      ${remotePreview ? `<div class="mgy-dr-cf-preview">${esc(remotePreview)}${esc(remoteAttBadge)}</div>` : ""}
      <div class="mgy-dr-cf-actions">
        <button type="button" class="mgy-dr-btn primary" data-cf-remote>${esc(T.useRemoteBtn)}</button>
        <button type="button" class="mgy-dr-btn" data-cf-local>${esc(T.keepLocalBtn)}</button>
        ${!remote.deleted ? `<button type="button" class="mgy-dr-btn" data-cf-merge>${esc(T.mergeBothBtn)}</button>` : ""}
      </div>
    `;

    const btnRemote = bar.querySelector("[data-cf-remote]");
    if (btnRemote) btnRemote.addEventListener("click", () => resolveConflictUseRemote(activeScope));
    const btnLocal = bar.querySelector("[data-cf-local]");
    if (btnLocal) btnLocal.addEventListener("click", () => resolveConflictKeepLocal(activeScope));
    const btnMerge = bar.querySelector("[data-cf-merge]");
    if (btnMerge) btnMerge.addEventListener("click", () => resolveConflictMergeBoth(activeScope));
    const btnDismiss = bar.querySelector("[data-cf-dismiss]");
    if (btnDismiss) {
      btnDismiss.addEventListener("click", () => {
        if (st) st.conflict = null;
        renderConflictBanner();
      });
    }
  }

  function renderLightbox() {
    let lb = document.getElementById("mgy-draft-lightbox");
    if (!lightboxAtt) {
      if (lb) lb.remove();
      return;
    }
    ensureStyles();
    if (!lb) {
      lb = document.createElement("div");
      lb.id = "mgy-draft-lightbox";
      lb.setAttribute("data-mgy-ai-ui", "1");
      lb.setAttribute("data-mgy-drafts-ui", "1");
      document.body.appendChild(lb);
    }
    const fullUrl = `${ATTACHMENTS_ENDPOINT}/${encodeURIComponent(lightboxAtt.attachmentId)}`;
    lb.innerHTML = `
      <img src="${fullUrl}" alt="${esc(lightboxAtt.filename)}" draggable="false" />
      <div style="color:#f4f4f5;font-family:inherit;font-size:var(--text-sm, calc(0.75rem * var(--app-font-scale, 1)));opacity:0.86;position:relative;z-index:2;pointer-events:none;">${esc(lightboxAtt.filename)}${lightboxAtt.sizeBytes ? " · " + humanSize(lightboxAtt.sizeBytes) : ""}</div>
    `;

    const img = lb.querySelector("img");
    const MIN_Z = 0.5, MAX_Z = 4;
    let zoom = 1, panX = 0, panY = 0;
    let drag = null, pinch = null, suppressClickUntil = 0;

    const clampPan = (z, px, py) => {
      const rc = lb.getBoundingClientRect();
      const mx = Math.max(0, (rc.width * (z - 1)) / (2 * z)) + rc.width * 0.25;
      const my = Math.max(0, (rc.height * (z - 1)) / (2 * z)) + rc.height * 0.25;
      return { x: Math.max(-mx, Math.min(mx, px)), y: Math.max(-my, Math.min(my, py)) };
    };
    const applyTransform = (interacting) => {
      if (!img) return;
      lb.dataset.mgyZoom = String(zoom);
      img.classList.toggle("is-interacting", !!interacting);
      img.style.transform = `scale(${zoom}) translate(${zoom > 1 ? panX : 0}px, ${zoom > 1 ? panY : 0}px)`;
      img.style.cursor = zoom > 1 ? (interacting ? "grabbing" : "grab") : "zoom-in";
    };
    lb.__mgyClose = () => {
      lightboxAtt = null;
      renderLightbox();
    };
    applyTransform(false);

    lb.onclick = (ev) => {
      if (Date.now() < suppressClickUntil) return;
      if (ev.target === lb) {
        lightboxAtt = null;
        renderLightbox();
      }
    };
    if (img) {
      img.ondblclick = (ev) => {
        ev.stopPropagation();
        if (zoom !== 1) {
          zoom = 1; panX = 0; panY = 0;
        } else {
          const rc = img.getBoundingClientRect();
          zoom = 2;
          panX = (rc.left + rc.width / 2 - ev.clientX) / 2;
          panY = (rc.top + rc.height / 2 - ev.clientY) / 2;
        }
        suppressClickUntil = Date.now() + 260;
        applyTransform(false);
      };
      img.onpointerdown = (ev) => {
        if (zoom <= 1 || ev.button !== 0 || pinch) return;
        ev.preventDefault();
        try { img.setPointerCapture(ev.pointerId); } catch (_) {}
        drag = { sx: ev.clientX, sy: ev.clientY, px: panX, py: panY, moved: false };
        applyTransform(true);
      };
      img.onpointermove = (ev) => {
        if (!drag || pinch || zoom <= 1) return;
        const dx = ev.clientX - drag.sx, dy = ev.clientY - drag.sy;
        if (Math.abs(dx) > 3 || Math.abs(dy) > 3) drag.moved = true;
        const c = clampPan(zoom, drag.px + dx / zoom, drag.py + dy / zoom);
        panX = c.x; panY = c.y;
        applyTransform(true);
      };
      const endDrag = () => {
        if (!drag) return;
        if (drag.moved) suppressClickUntil = Date.now() + 250;
        drag = null;
        applyTransform(false);
      };
      img.onpointerup = endDrag;
      img.onpointercancel = endDrag;
    }

    const onWheel = (ev) => {
      ev.preventDefault();
      ev.stopPropagation();
      const rawDy = ev.deltaMode === 1 ? ev.deltaY * 24 : (ev.deltaMode === 2 ? ev.deltaY * 240 : ev.deltaY);
      const dy = Math.max(-260, Math.min(260, rawDy));
      if (!dy) return;
      const fac = (ev.ctrlKey || ev.metaKey) ? Math.exp(-dy * 0.01) : Math.exp(-dy * 0.0028);
      const oldZ = zoom;
      const newZ = Math.min(MAX_Z, Math.max(MIN_Z, oldZ * fac));
      if (Math.abs(newZ - oldZ) < 1e-4) return;
      if (newZ <= 1) {
        zoom = newZ; panX = 0; panY = 0;
      } else {
        const rc = lb.getBoundingClientRect();
        const ox = ev.clientX - (rc.left + rc.width / 2);
        const oy = ev.clientY - (rc.top + rc.height / 2);
        const oldPx = oldZ > 1 ? panX : 0;
        const oldPy = oldZ > 1 ? panY : 0;
        const c = clampPan(newZ, oldPx + ox * (1 / newZ - 1 / oldZ), oldPy + oy * (1 / newZ - 1 / oldZ));
        zoom = newZ; panX = c.x; panY = c.y;
      }
      applyTransform(false);
    };
    const touchMetrics = (ts) => {
      const a = ts[0], b = ts[1];
      return { d: Math.hypot(b.clientX - a.clientX, b.clientY - a.clientY), mx: (a.clientX + b.clientX) / 2, my: (a.clientY + b.clientY) / 2 };
    };
    let tpan = null, tap = null, lastTap = null;
    const onTS = (ev) => {
      const now = Date.now();
      if (ev.touches.length >= 2) {
        ev.preventDefault();
        ev.stopPropagation();
        drag = null;
        tpan = null;
        tap = null;
        const m = touchMetrics(ev.touches);
        pinch = { d0: Math.max(10, m.d), mx0: m.mx, my0: m.my, z0: zoom, px0: zoom > 1 ? panX : 0, py0: zoom > 1 ? panY : 0 };
        applyTransform(true);
      } else if (ev.touches.length === 1) {
        const t = ev.touches[0];
        tap = { x: t.clientX, y: t.clientY, t: now, moved: false };
        if (zoom > 1.02) {
          ev.stopPropagation();
          drag = null;
          tpan = { sx: t.clientX, sy: t.clientY, px: panX, py: panY, moved: false };
        } else {
          tpan = null;
        }
      }
    };
    const onTM = (ev) => {
      if (pinch && ev.touches.length >= 2) {
        ev.preventDefault();
        ev.stopPropagation();
        const m = touchMetrics(ev.touches);
        const rc = lb.getBoundingClientRect();
        const cx = rc.left + rc.width / 2, cy = rc.top + rc.height / 2;
        const newZ = Math.min(MAX_Z, Math.max(MIN_Z, pinch.z0 * (m.d / pinch.d0)));
        if (newZ <= 1) {
          zoom = newZ; panX = 0; panY = 0;
        } else {
          const c = clampPan(newZ, pinch.px0 + (m.mx - cx) / newZ - (pinch.mx0 - cx) / pinch.z0, pinch.py0 + (m.my - cy) / newZ - (pinch.my0 - cy) / pinch.z0);
          zoom = newZ; panX = c.x; panY = c.y;
        }
        applyTransform(true);
      } else if (pinch) {
        ev.preventDefault();
        ev.stopPropagation();
      } else if (tpan && ev.touches.length === 1) {
        const t = ev.touches[0];
        const dx = t.clientX - tpan.sx, dy = t.clientY - tpan.sy;
        if (!tpan.moved && (Math.abs(dx) > 3 || Math.abs(dy) > 3)) {
          tpan.moved = true;
          tap = null;
        }
        if (tpan.moved) {
          ev.preventDefault();
          ev.stopPropagation();
          const c = clampPan(zoom, tpan.px + dx / zoom, tpan.py + dy / zoom);
          panX = c.x; panY = c.y;
          applyTransform(true);
        }
      } else if (tap && ev.touches.length === 1) {
        const t = ev.touches[0];
        if (Math.hypot(t.clientX - tap.x, t.clientY - tap.y) > 12) tap.moved = true;
      }
    };
    const onTE = (ev) => {
      const now = Date.now();
      if (pinch && ev.touches.length === 1) {
        pinch = null;
        suppressClickUntil = now + 360;
        if (zoom > 1.02) {
          const rem = ev.touches[0];
          tpan = { sx: rem.clientX, sy: rem.clientY, px: panX, py: panY, moved: true };
        } else {
          if (zoom < 1) { zoom = 1; panX = 0; panY = 0; }
          applyTransform(false);
        }
      } else if (pinch && ev.touches.length === 0) {
        pinch = null;
        suppressClickUntil = now + 360;
        if (zoom < 1) { zoom = 1; panX = 0; panY = 0; }
        applyTransform(false);
      } else if (tpan && ev.touches.length === 0) {
        if (tpan.moved) suppressClickUntil = now + 260;
        tpan = null;
        applyTransform(false);
      }
      if (ev.touches.length === 0 && tap) {
        const tp = tap;
        tap = null;
        if (!tp.moved && now - tp.t < 260 && now > suppressClickUntil) {
          if (lastTap && now - lastTap.t < 300 && Math.hypot(tp.x - lastTap.x, tp.y - lastTap.y) < 28) {
            lastTap = null;
            suppressClickUntil = now + 380;
            if (zoom > 1.05) {
              zoom = 1; panX = 0; panY = 0;
            } else {
              const rc = lb.getBoundingClientRect();
              const tz = Math.min(MAX_Z, 2.5);
              const cx = rc.left + rc.width / 2, cy = rc.top + rc.height / 2;
              const c = clampPan(tz, (cx - tp.x) * (1 - 1 / tz), (cy - tp.y) * (1 - 1 / tz));
              zoom = tz; panX = c.x; panY = c.y;
            }
            applyTransform(false);
          } else {
            lastTap = { x: tp.x, y: tp.y, t: now };
          }
        }
      }
    };
    if (lb._mgyWheelCleanup) {
      try { lb._mgyWheelCleanup(); } catch (_) {}
    }
    const onGest = (ev) => ev.preventDefault();
    const onCtx = (ev) => {
      if (pinch || ev.pointerType === "touch" || ev.pointerType === "pen" || (ev.sourceCapabilities && ev.sourceCapabilities.firesTouchEvents)) {
        ev.preventDefault();
        ev.stopPropagation();
      }
    };
    lb.addEventListener("wheel", onWheel, { passive: false });
    lb.addEventListener("touchstart", onTS, { passive: false, capture: true });
    lb.addEventListener("touchmove", onTM, { passive: false, capture: true });
    lb.addEventListener("touchend", onTE, { passive: true, capture: true });
    lb.addEventListener("touchcancel", onTE, { passive: true, capture: true });
    lb.addEventListener("gesturestart", onGest, { passive: false });
    lb.addEventListener("gesturechange", onGest, { passive: false });
    lb.addEventListener("contextmenu", onCtx, true);
    lb._mgyWheelCleanup = () => {
      lb.removeEventListener("wheel", onWheel);
      lb.removeEventListener("touchstart", onTS, true);
      lb.removeEventListener("touchmove", onTM, true);
      lb.removeEventListener("touchend", onTE, true);
      lb.removeEventListener("touchcancel", onTE, true);
      lb.removeEventListener("gesturestart", onGest);
      lb.removeEventListener("gesturechange", onGest);
      lb.removeEventListener("contextmenu", onCtx, true);
    };
  }

  let draftsChangedEventTimer = null;
  let lastDispatchedDraftsSig = null;

  function computeDraftsSummarySignature() {
    const parts = [];
    for (const st of scopeStates.values()) {
      if (!st || st.deleted) continue;
      const text = String(st.text || "").trim();
      const atts = Array.isArray(st.attachments) ? st.attachments : [];
      if (!text && atts.length === 0) continue;
      parts.push(`${st.scopeKey}:${sha256TextPrefix(text)}:${attachmentsSignature(atts)}:${st.updatedAtMs || 0}`);
    }
    try {
      const raw = localStorage.getItem("inputDrafts");
      if (raw) parts.push(`ls:${raw.length}:${sha256TextPrefix(raw)}`);
    } catch (_) {}
    parts.sort();
    return parts.join("|");
  }

  function notifyDraftsChanged() {
    const nextSig = computeDraftsSummarySignature();
    if (nextSig === lastDispatchedDraftsSig) return;
    lastDispatchedDraftsSig = nextSig;
    if (draftsChangedEventTimer) return;
    draftsChangedEventTimer = setTimeout(() => {
      draftsChangedEventTimer = null;
      try {
        window.dispatchEvent(new CustomEvent("mgy-drafts-changed"));
      } catch (_) {}
    }, 60);
  }

  function renderAllUI(opts) {
    renderInboxBadgeAndPopover();
    renderAttachmentsBar();
    renderConflictBanner();
    renderUploadErrorBanner();
    if (!opts || !opts.silent) {
      notifyDraftsChanged();
    }
  }

  // ---- Composer Event Listeners (Lexical UpdateListener, Live Typing, Paste/Drop/File Input, Native Removal) ----

  function isInsideComposer(target) {
    if (!target || target.nodeType !== 1) return false;
    const comp = findComposerContainer();
    return !!comp && (comp === target || comp.contains(target));
  }

  function attachLexicalUpdateListenerIfNeeded() {
    const ed = findComposerEditable();
    const lex = ed && ed.__lexicalEditor;
    if (!lex || typeof lex.registerUpdateListener !== "function") return;
    if (attachedLexicalEditors && attachedLexicalEditors.has(lex)) return;
    if (attachedLexicalEditors) attachedLexicalEditors.add(lex);
    try {
      lex.registerUpdateListener(({ editorState, tags, dirtyElements, dirtyLeaves }) => {
        if (isProgrammaticHydrating || applyingRemoteStorage) return;
        if (tags && typeof tags.has === "function" && tags.has("mgy-draft-sync")) return;
        const isQueuedEdit = Boolean(tags && typeof tags.has === "function" && tags.has("queued-message-edit"));
        // Boot & route-switch hydration barrier: ignore React/Lexical mount hydration spitting out
        // stale localStorage or empty root state before initial pull completes!
        if (!isQueuedEdit && !initialBootPullDone && !hasRecentRealUserInput()) return;
        if (!isQueuedEdit && isInRouteStorageGrace() && !userEditedCurrentRoute && !hasRecentRealUserInput()) return;
        const hasDirty =
          (dirtyElements && dirtyElements.size > 0) ||
          (dirtyLeaves && dirtyLeaves.size > 0);
        if (!hasDirty) return;
        if (!editorState || typeof editorState.toJSON !== "function") return;
        try {
          const jsonObj = editorState.toJSON();
          if (!isValidLexicalEditorState(jsonObj)) return;
          const text = extractPlainTextFromLexical(jsonObj);
          if (isQueuedEdit) {
            const sk = getActiveEffectiveScopeKey();
            if (text.trim() !== "") {
              markQueuedEditIntent(sk, text);
            } else {
              clearQueuedEditGuard(sk);
            }
            onLiveComposerEdited({ text, editorStateJson: jsonObj, userInitiated: true });
            return;
          }
          onLiveComposerEdited({ text, editorStateJson: jsonObj });
        } catch (_) {}
      });
    } catch (_) {}
  }

  function onLiveComposerEdited(overrideSnap) {
    if (isProgrammaticHydrating || applyingRemoteStorage) return;
    const isExplicitUserInit = Boolean(overrideSnap && overrideSnap.userInitiated);
    if (!initialBootPullDone && !hasRecentRealUserInput() && !isExplicitUserInit) return;
    const sk = getActiveEffectiveScopeKey();
    if (!sk) return;
    if (!isExplicitUserInit && isInRouteStorageGrace() && !userEditedCurrentRoute && !hasRecentRealUserInput()) {
      return;
    }
    const snap = overrideSnap || readLiveEditorSnapshot();
    if (!snap) return;
    if (!isExplicitUserInit && isStaleRouteResidualText(sk, snap.text)) {
      return;
    }
    // Ignore automatic empty clear emitted by host composer right after Enter/Send while awaiting send confirmation
    if (snap.text === "" && !isExplicitUserInit && isScopeAwaitingSendConfirmation(sk)) {
      return;
    }
    if (!isExplicitUserInit && isScopeSubmitSuppressed(sk, snap.text)) {
      return;
    }
    const st = getScopeState(sk);
    const nextHash = sha256TextPrefix(snap.text);
    // CRITICAL ANTI-WIPE GUARD: If RAM has never held non-empty text for this scope in this
    // page lifecycle (st.text === "") and the editor reports empty (""), NEVER treat that as a
    // user-initiated clear even if localStorage["mgy_draft_revs"] had a non-empty lastSyncedTextHash!
    if (snap.text.trim() === "" && String(st.text || "").trim() === "" && !hasRecentRealUserInput() && !isExplicitUserInit) {
      return;
    }
    if (isExplicitUserInit) {
      staleRouteResidual = null;
    }
    lastLiveEditorSnap = {
      scopeKey: sk,
      text: snap.text,
      editorStateJson: isValidLexicalEditorState(snap.editorStateJson) ? snap.editorStateJson : buildLexicalEditorStateFromText(snap.text),
      at: Date.now(),
    };
    const recent = lastAppliedToEditorByScope.get(sk);
    if (recent && recent.text === snap.text && (Date.now() - recent.at) < 450 && nextHash === st.lastSyncedTextHash) {
      return;
    }
    if (nextHash === sha256TextPrefix(st.text) && nextHash === st.lastSyncedTextHash) return;
    userEditedCurrentRoute = true;
    pendingLiveApplyByScope.delete(sk);
    submitSuppressionByScope.delete(sk);
    const activeQGuard = getActiveQueuedEditGuard(sk);
    if (activeQGuard) {
      if (snap.text.trim() !== "") {
        activeQGuard.at = Date.now();
        activeQGuard.serverAt = nowServerMs();
        activeQGuard.textHash = nextHash;
      } else {
        clearQueuedEditGuard(sk);
      }
    }
    st.editVersion = (st.editVersion || 0) + 1;
    st.text = snap.text;
    if (isValidLexicalEditorState(snap.editorStateJson)) {
      st.editorStateJson = snap.editorStateJson;
    }
    st.dirty = true;
    st.deleted = false;
    schedulePushScope(sk);
    notifyDraftsChanged();
  }

  function scheduleMicrotaskComposerSync() {
    const run = () => {
      if (!isProgrammaticHydrating) onLiveComposerEdited();
    };
    if (typeof queueMicrotask === "function") {
      queueMicrotask(run);
    } else {
      Promise.resolve().then(run);
    }
    setTimeout(run, 30);
  }

  // ---- Mobile File-Picker Post-Return & Zombie-Focus Recovery ----
  // On mobile WebViews (iOS Safari / PWA / Android Chrome), selecting an image via the "+"
  // Base UI BottomSheet opens the OS photo picker mid-exit-transition, which can either:
  //   1. leave a closed off-screen `[data-testid="bottom-sheet"][data-closed][data-ending-style]`
  //      stalled in DOM with modal focus-trapping / inert `#root`, or
  //   2. trigger Base UI `finalFocus` programmatically outside a user gesture, putting
  //      `[data-lexical-editor="true"]` into iOS/mobile "zombie focus" where tapping the
  //      already-focused contenteditable refuses to open the software keyboard until blurred first.
  let mobileFilePickerClickedAt = 0;
  let mobileFilePickerReturnedAt = 0;
  let mobileFilePickerRecoveryUntil = 0;
  let mobileFilePickerUserInteracted = false;
  let mobilePickerWasFocusedBeforeTap = false;
  let mobileFilePickerTimers = [];

  function isMobileTouchDevice() {
    try {
      if (typeof window.matchMedia === "function" && window.matchMedia("(pointer: coarse)").matches) {
        return true;
      }
    } catch (_) {}
    try {
      if (typeof navigator !== "undefined" && Number(navigator.maxTouchPoints || 0) > 0) {
        return true;
      }
    } catch (_) {}
    return false;
  }

  function clearMobileFilePickerTimers() {
    while (mobileFilePickerTimers.length > 0) {
      clearTimeout(mobileFilePickerTimers.pop());
    }
  }

  function isComposerFileInput(el) {
    if (!el || el.tagName !== "INPUT" || el.type !== "file") return false;
    return isInsideComposer(el) || !el.closest('#mgy-pt-backdrop, [role="dialog"]');
  }

  function unstickClosedMobileSheets(forceInertFallback) {
    let unstuck = 0;
    try {
      const stuckSheets = document.querySelectorAll(
        '[data-testid="bottom-sheet"][data-closed][data-ending-style], [data-base-ui-portal] [role="dialog"][data-closed][data-ending-style]'
      );
      for (let i = 0; i < stuckSheets.length; i++) {
        const sheet = stuckSheets[i];
        if (typeof sheet.getAnimations === "function") {
          const anims = sheet.getAnimations();
          for (let j = 0; j < anims.length; j++) {
            try { anims[j].cancel(); unstuck++; } catch (_) {}
          }
        }
        // Also cancel animations on parent portal/backdrop if any remain pending
        const portal = sheet.closest ? sheet.closest("[data-base-ui-portal]") : null;
        if (portal && typeof portal.querySelectorAll === "function") {
          const closedNodes = portal.querySelectorAll("[data-closed][data-ending-style]");
          for (let j = 0; j < closedNodes.length; j++) {
            if (typeof closedNodes[j].getAnimations === "function") {
              const anims = closedNodes[j].getAnimations();
              for (let k = 0; k < anims.length; k++) {
                try { anims[k].cancel(); unstuck++; } catch (_) {}
              }
            }
          }
        }
      }
      if (forceInertFallback) {
        const openDialog = document.querySelector('[role="dialog"]:not([data-closed]), [role="alertdialog"]:not([data-closed])');
        const stillStuck = document.querySelector('[data-testid="bottom-sheet"][data-closed][data-ending-style], [data-base-ui-portal] [role="dialog"][data-closed][data-ending-style]');
        if (!openDialog && stillStuck) {
          const rootEl = document.getElementById("root");
          if (rootEl) {
            if (rootEl.hasAttribute("data-base-ui-inert")) { rootEl.removeAttribute("data-base-ui-inert"); unstuck++; }
            if (rootEl.getAttribute("aria-hidden") === "true") { rootEl.removeAttribute("aria-hidden"); unstuck++; }
            if (rootEl.hasAttribute("inert")) { rootEl.removeAttribute("inert"); unstuck++; }
          }
        }
      }
    } catch (_) {}
    return unstuck;
  }

  function clearZombieComposerFocusAfterPicker() {
    if (mobileFilePickerUserInteracted) return false;
    const ed = findComposerEditable();
    if (!ed) return false;
    const active = document.activeElement;
    if (active && (active === ed || ed.contains(active))) {
      try { ed.blur(); return true; } catch (_) {}
    }
    return false;
  }

  function onMobileFilePickerClicked() {
    if (!isMobileTouchDevice()) return;
    const now = Date.now();
    mobileFilePickerClickedAt = now;
    mobileFilePickerReturnedAt = 0;
    mobileFilePickerRecoveryUntil = now + 60000;
    mobileFilePickerUserInteracted = false;
    clearMobileFilePickerTimers();
  }

  function onMobileFilePickerReturned(reason) {
    if (!isMobileTouchDevice()) return;
    const now = Date.now();
    const recentlyClicked = mobileFilePickerClickedAt > 0 && (now - mobileFilePickerClickedAt) < 120000;
    if (!recentlyClicked && reason !== "change" && reason !== "cancel") return;
    mobileFilePickerReturnedAt = now;
    mobileFilePickerRecoveryUntil = now + 8000;
    mobileFilePickerUserInteracted = false;
    clearMobileFilePickerTimers();

    // Wait past the 500ms normal BottomSheet exit transition (from original click) before
    // force-canceling stalled animations so healthy transitions never snap prematurely.
    const elapsedSinceClick = mobileFilePickerClickedAt > 0 ? (now - mobileFilePickerClickedAt) : 650;
    const unstickDelay = elapsedSinceClick >= 600 ? 60 : Math.max(80, 620 - elapsedSinceClick);

    mobileFilePickerTimers.push(setTimeout(() => {
      if (Date.now() > mobileFilePickerRecoveryUntil) return;
      clearZombieComposerFocusAfterPicker();
    }, 90));

    mobileFilePickerTimers.push(setTimeout(() => {
      if (Date.now() > mobileFilePickerRecoveryUntil) return;
      unstickClosedMobileSheets(false);
      clearZombieComposerFocusAfterPicker();
    }, unstickDelay));

    mobileFilePickerTimers.push(setTimeout(() => {
      if (Date.now() > mobileFilePickerRecoveryUntil) return;
      unstickClosedMobileSheets(true);
      clearZombieComposerFocusAfterPicker();
    }, unstickDelay + 180));
  }

  function markMobileFilePickerInputResolved() {
    if (mobileFilePickerRecoveryUntil > 0 || mobileFilePickerClickedAt > 0) {
      mobileFilePickerUserInteracted = true;
      mobilePickerWasFocusedBeforeTap = false;
      mobileFilePickerRecoveryUntil = 0;
      mobileFilePickerClickedAt = 0;
      clearMobileFilePickerTimers();
    }
  }

  function findSendTriggerButton(target) {
    const el = target && target.nodeType === 3 ? target.parentElement : target;
    if (!el || el.nodeType !== 1 || typeof el.closest !== "function") return null;
    if (el.closest('[data-mgy-drafts-ui="1"]')) return null;
    const matched = el.closest(SEND_TRIGGER_SELECTOR);
    if (!matched) return null;
    const btn = (matched.tagName === "BUTTON" || matched.getAttribute("role") === "button")
      ? matched
      : (matched.closest('button, [role="button"]') || matched);
    if (btn.disabled || btn.getAttribute("aria-disabled") === "true" || btn.hasAttribute("disabled")) {
      return null;
    }
    return btn;
  }

  function hasOpenComposerAutocompleteMenu() {
    try {
      if (typeof document.querySelectorAll !== "function") return false;
      const menus = document.querySelectorAll(
        '[role="listbox"]:not([data-closed]):not([hidden]), [data-lexical-typeahead], .lexical-typeahead-menu'
      );
      for (let i = 0; i < menus.length; i++) {
        const m = menus[i];
        if (!m || (typeof m.closest === "function" && m.closest('[data-mgy-drafts-ui="1"]'))) continue;
        if (m.style && (m.style.display === "none" || m.style.visibility === "hidden")) continue;
        if (typeof m.getBoundingClientRect === "function") {
          const r = m.getBoundingClientRect();
          if (r && r.width > 0 && r.height > 0) return true;
        } else {
          return true;
        }
      }
    } catch (_) {}
    return false;
  }

  function cloneAttachmentsList(list) {
    return normalizeAttachmentList(list).map((a) => ({ ...a }));
  }

  function hasPendingUploadsForActiveComposer() {
    const activeLk = getActiveLocalKey();
    const resumedScope = resumedScopeByLocalKey.get(activeLk) || "";
    const naturalScope = mapLocalKeyToScopeKey(activeLk);
    if (resumedScope && hasPendingUploadsForScope(resumedScope)) return true;
    if (naturalScope && hasPendingUploadsForScope(naturalScope)) return true;
    return false;
  }

  function capturePreSubmitSnapshot() {
    const activeLk = getActiveLocalKey();
    const resumedScope = resumedScopeByLocalKey.get(activeLk) || "";
    const naturalScope = mapLocalKeyToScopeKey(activeLk);
    const effectiveScope = resumedScope || naturalScope;
    const exclusiveScope = Boolean(resumedScope && naturalScope && resumedScope !== naturalScope && naturalScope.startsWith("conv:"));
    const scopes = [];
    if (effectiveScope) scopes.push(effectiveScope);
    if (!exclusiveScope && naturalScope && naturalScope !== effectiveScope) scopes.push(naturalScope);
    const live = readLiveEditorSnapshot();
    const st = effectiveScope ? scopeStates.get(effectiveScope) : null;
    let text = live ? String(live.text || "") : String((st && st.text) || "");
    let editorStateJson = (live && isValidLexicalEditorState(live.editorStateJson))
      ? live.editorStateJson
      : ((st && isValidLexicalEditorState(st.editorStateJson)) ? st.editorStateJson : null);
    if (!text && activeLk) {
      const map = readLocalDraftsMap();
      if (map[activeLk] && isValidLexicalEditorState(map[activeLk].editorStateJson)) {
        editorStateJson = map[activeLk].editorStateJson;
        text = extractPlainTextFromLexical(editorStateJson);
      }
    }
    if (!text && st && !st.deleted && st.text) {
      text = String(st.text);
    }
    if (!editorStateJson) {
      editorStateJson = buildLexicalEditorStateFromText(text);
    }
    const baseRevByScope = {};
    const originWriterByScope = {};
    const editVersionByScope = {};
    const syncedBaseRevByScope = {};
    const syncedOriginWriterByScope = {};
    const syncedTextHashByScope = {};
    const syncedAttachmentIdsByScope = {};
    const textByScope = {};
    const editorStateByScope = {};
    const attachmentsByScope = {};
    const hadRemoteByScope = {};
    for (const sk of scopes) {
      const s = scopeStates.get(sk);
      const sd = (s && s.serverDraft && !s.serverDraft.deleted) ? s.serverDraft : null;
      // Freeze server-persisted baseline rev & writer so <800ms unsynced tail edits never trigger self-409!
      const rev = sd ? Number(sd.rev || getConfirmedScopeBaseRev(sk) || 0) : getConfirmedScopeBaseRev(sk);
      baseRevByScope[sk] = rev;
      syncedBaseRevByScope[sk] = rev;
      const syncedWriter = (sd && sd.updatedByWriterId) ? String(sd.updatedByWriterId) : WRITER_ID;
      originWriterByScope[sk] = syncedWriter;
      syncedOriginWriterByScope[sk] = syncedWriter;
      editVersionByScope[sk] = Number((s && s.editVersion) || 0);
      textByScope[sk] = sk === effectiveScope ? text : String((s && !s.deleted && s.text) || "");
      editorStateByScope[sk] = sk === effectiveScope
        ? editorStateJson
        : ((s && isValidLexicalEditorState(s.editorStateJson)) ? s.editorStateJson : buildLexicalEditorStateFromText(textByScope[sk]));
      attachmentsByScope[sk] = (s && !s.deleted) ? cloneAttachmentsList(s.attachments) : [];
      if (sd) {
        syncedTextHashByScope[sk] = String(sd.textHash || sha256TextPrefix(String(sd.text || "").replace(/\r\n/g, "\n")));
        const sdAtts = normalizeAttachmentList(sd.attachments || [], sd.nodeId);
        const subIds = new Set(attachmentsByScope[sk].map((a) => String((a && a.attachmentId) || "").trim().toLowerCase()).filter(Boolean));
        const remIds = new Set(((s && s.removedAttachmentIds) || []).map((x) => String(x || "").trim().toLowerCase()).filter(Boolean));
        const hasUnconsumed = sdAtts.some((a) => {
          const aid = a.attachmentId.toLowerCase();
          return !subIds.has(aid) && !remIds.has(aid);
        });
        if (!hasUnconsumed) {
          syncedAttachmentIdsByScope[sk] = sdAtts.map((a) => a.attachmentId.toLowerCase());
        }
      } else if (s && s.lastSyncedTextHash && rev > 0) {
        syncedTextHashByScope[sk] = String(s.lastSyncedTextHash);
      }
      hadRemoteByScope[sk] = Boolean(rev > 0 || sd);
    }
    const hasAtts = scopes.some((sk) => attachmentsByScope[sk] && attachmentsByScope[sk].length > 0);
    const hasServerOrSynced = scopes.some((sk) => {
      const s = scopeStates.get(sk);
      return Boolean(s && !s.deleted && (String(s.text || "").trim() !== "" || (s.serverDraft && !s.serverDraft.deleted) || pushTimers.has(sk)));
    });
    return {
      id: newSubmitId(),
      partition: draftPartition(),
      targetNodeId: getActiveTargetNodeId(),
      preSubmitMaxClientSeq: globalClientSeq,
      scopes,
      exclusiveScope,
      activeLk,
      resumedScope,
      naturalScope,
      effectiveScope,
      primaryScope: effectiveScope,
      text,
      editorStateJson,
      textHash: sha256TextPrefix(text.replace(/\r\n/g, "\n")),
      normText: normalizeSubmitText(text),
      baseRevByScope,
      originWriterByScope,
      syncedBaseRevByScope,
      syncedOriginWriterByScope,
      syncedTextHashByScope,
      syncedAttachmentIdsByScope,
      editVersionByScope,
      textByScope,
      editorStateByScope,
      attachmentsByScope,
      hadRemoteByScope,
      hasContent: text.trim() !== "" || hasAtts || hasServerOrSynced,
    };
  }

  function armPreSubmitButtonFreeze() {
    const snap = capturePreSubmitSnapshot();
    if (!snap.hasContent || snap.scopes.length === 0) return null;
    const now = Date.now();
    pendingSendButtonPress = {
      ...snap,
      at: now,
      until: now + 1500,
    };
    for (const sk of snap.scopes) {
      cancelPushScope(sk);
    }
    return pendingSendButtonPress;
  }

  function handleUserSubmitTriggered(_source, preSnap) {
    const snap = (preSnap && preSnap.hasContent && (Date.now() - (preSnap.at || 0)) <= 2000)
      ? preSnap
      : capturePreSubmitSnapshot();
    pendingSendButtonPress = null;
    if (!snap || !snap.hasContent || snap.scopes.length === 0) return false;
    const now = Date.now();
    const isFromHome = !getActiveCascadeId() && snap.scopes.some(isNewComposerScope);
    for (const sk of snap.scopes) {
      cancelPushScope(sk);
      abortInFlightPuts(sk);
    }
    const frozenIntent = {
      ...snap,
      isFromHome,
      at: now,
      until: now + SUBMIT_SUPPRESS_TTL_MS,
    };
    pendingSubmitIntent = frozenIntent;
    while (pendingSubmitQueue.length >= 16) {
      pendingSubmitQueue.shift();
    }
    pendingSubmitQueue.push(frozenIntent);
    stagePreSubmitSnapshot(frozenIntent);
    if (isFromHome && snap.naturalScope) {
      pendingStartCascadeIntent = {
        ...snap,
        sourceScope: snap.naturalScope,
        resumedScope: snap.resumedScope,
        activeLk: snap.activeLk,
        isFromHome: true,
        at: now,
        until: now + 20000,
      };
    }
    return true;
  }

  function blockSubmitWhileUploading(ev) {
    if (!hasPendingUploadsForActiveComposer()) return false;
    if (ev) {
      if (typeof ev.preventDefault === "function") ev.preventDefault();
      if (typeof ev.stopPropagation === "function") ev.stopPropagation();
      if (typeof ev.stopImmediatePropagation === "function") ev.stopImmediatePropagation();
    }
    pendingSendButtonPress = null;
    showDraftUploadError(T.uploadPendingSendWarn);
    return true;
  }

  function installDocumentListeners() {
    let composing = false;
    const handledSendClickEvents = typeof WeakSet !== "undefined" ? new WeakSet() : null;
    const onPotentialSendPress = (ev) => {
      if (ev && ev.button !== undefined && ev.button !== 0) return;
      const btn = findSendTriggerButton(ev && ev.target);
      if (!btn) return;
      if (blockSubmitWhileUploading(ev)) return;
      armPreSubmitButtonFreeze();
    };
    const onPotentialSendClick = (ev) => {
      if (!ev) return;
      if (handledSendClickEvents && typeof ev === "object") {
        if (handledSendClickEvents.has(ev)) return;
      }
      const btn = findSendTriggerButton(ev.target);
      if (!btn) return;
      if (handledSendClickEvents && typeof ev === "object") {
        handledSendClickEvents.add(ev);
      }
      if (blockSubmitWhileUploading(ev)) return;
      handleUserSubmitTriggered("button", pendingSendButtonPress);
    };
    document.addEventListener("pointerdown", onPotentialSendPress, true);
    document.addEventListener("mousedown", onPotentialSendPress, true);
    document.addEventListener("click", onPotentialSendClick, true);
    document.addEventListener("click", onPotentialSendClick, false);

    document.addEventListener("compositionstart", (ev) => {
      if (isInsideComposer(ev.target)) {
        composing = true;
        markRealUserInput();
        markMobileFilePickerInputResolved();
      }
    }, true);
    document.addEventListener("compositionend", (ev) => {
      if (isInsideComposer(ev.target)) {
        composing = false;
        markRealUserInput();
        onLiveComposerEdited();
      }
    }, false);
    document.addEventListener("beforeinput", (ev) => {
      if (isInsideComposer(ev.target) && ev.isTrusted !== false) {
        const it = String(ev.inputType || "");
        if (it === "insertParagraph" && !ev.shiftKey) return;
        markRealUserInput();
        markMobileFilePickerInputResolved();
      }
    }, true);
    document.addEventListener("keydown", (ev) => {
      if (!isInsideComposer(ev.target)) return;
      if (ev.key === "Enter") {
        const isIme = Boolean(composing || ev.isComposing || ev.keyCode === 229);
        const isModifierSubmit = Boolean((ev.metaKey || ev.ctrlKey || (ev.altKey && !ev.shiftKey)) && !isIme);
        const isPlainEnterSubmit = Boolean(!isIme && !ev.shiftKey && !ev.altKey && !ev.metaKey && !ev.ctrlKey && !hasOpenComposerAutocompleteMenu());
        if (isModifierSubmit || isPlainEnterSubmit) {
          if (blockSubmitWhileUploading(ev)) return;
          if (!ev.defaultPrevented) {
            handleUserSubmitTriggered("keydown", null);
          }
          return;
        }
        markRealUserInput();
        markMobileFilePickerInputResolved();
        return;
      }
      if (ev.key && (ev.key.length === 1 || ev.key === "Backspace" || ev.key === "Delete")) {
        markRealUserInput();
        markMobileFilePickerInputResolved();
      }
    }, true);
    // Bubble-phase input listener fires AFTER Lexical/DOM updates, avoiding capture-phase 1-char lag!
    document.addEventListener("input", (ev) => {
      if (composing || !isInsideComposer(ev.target)) return;
      markRealUserInput();
      markMobileFilePickerInputResolved();
      onLiveComposerEdited();
    }, false);

    document.addEventListener("focusin", (ev) => {
      if (isInsideComposer(ev.target)) {
        attachLexicalUpdateListenerIfNeeded();
      }
    }, true);

    // Flush immediately on composer blur (ONLY if genuinely dirty, not mid-hydration, and NOT clicking a send button!)
    document.addEventListener("focusout", (ev) => {
      if (isProgrammaticHydrating || applyingRemoteStorage) return;
      if (isInsideComposer(ev.target)) {
        if (ev && ev.relatedTarget && findSendTriggerButton(ev.relatedTarget)) {
          if (!hasPendingUploadsForActiveComposer()) {
            armPreSubmitButtonFreeze();
          }
          return;
        }
        const sk = getActiveEffectiveScopeKey();
        if (isScopeInSubmitTransition(sk) || pendingWsSendByScope.has(sk)) return;
        const st = scopeStates.get(sk);
        if (st && !st.conflict && !st.deleted && (st.dirty || pushTimers.has(sk))) {
          flushScopeNow(sk, { keepalive: true });
        }
      } else if (pendingLiveApplyByScope.size > 0) {
        setTimeout(() => {
          const sk = getActiveEffectiveScopeKey();
          const pending = pendingLiveApplyByScope.get(sk);
          if (pending && !isComposerFocused()) {
            pendingLiveApplyByScope.delete(sk);
            applyTextToLiveEditor(pending.text, { userInitiated: false });
          }
        }, 40);
      }
    }, true);

    // Capture pasted files AND schedule microtask sync for single-line / multiline Markdown text pastes!
    document.addEventListener("paste", (ev) => {
      if (isProgrammaticHydrating || !isInsideComposer(ev.target)) return;
      attachLexicalUpdateListenerIfNeeded();
      const cd = ev.clipboardData;
      const files = cd && cd.files;
      const hasFiles = Boolean(files && files.length > 0);
      let pastedText = "";
      if (cd && typeof cd.getData === "function") {
        try { pastedText = String(cd.getData("text/plain") || ""); } catch (_) {}
      }
      const hasPlainText = pastedText.trim().length > 0 || (!hasFiles && (!cd || typeof cd.getData !== "function"));
      if (hasFiles) {
        interceptComposerFileEvent(ev, files, { preserveTextEvent: hasPlainText });
      }
      if (hasPlainText) {
        markRealUserInput();
        scheduleMicrotaskComposerSync();
      }
    }, true);

    document.addEventListener("cut", (ev) => {
      if (isProgrammaticHydrating || !isInsideComposer(ev.target)) return;
      markRealUserInput();
      scheduleMicrotaskComposerSync();
    }, true);

    document.addEventListener("drop", (ev) => {
      if (!isInsideComposer(ev.target)) return;
      const files = ev.dataTransfer && ev.dataTransfer.files;
      if (files && files.length > 0) {
        interceptComposerFileEvent(ev, files);
      }
    }, true);

    document.addEventListener("click", (ev) => {
      const t = ev.target;
      const targetEl = t && t.nodeType === 3 ? t.parentElement : t;
      if (targetEl && typeof targetEl.closest === "function" && targetEl.closest('button[data-queued-action="edit"]')) {
        attachLexicalUpdateListenerIfNeeded();
        const sk = getActiveEffectiveScopeKey();
        if (sk) {
          markQueuedEditIntent(sk, "");
          scheduleMicrotaskComposerSync();
        }
      }
      if (isComposerFileInput(t)) {
        onMobileFilePickerClicked();
      }
    }, true);

    document.addEventListener("cancel", (ev) => {
      const t = ev.target;
      if (isComposerFileInput(t)) {
        onMobileFilePickerReturned("cancel");
      }
    }, true);

    document.addEventListener("change", (ev) => {
      const t = ev.target;
      if (!t || t.tagName !== "INPUT" || t.type !== "file") return;
      if (isComposerFileInput(t)) {
        onMobileFilePickerReturned("change");
      }
      if (!t.files || t.files.length === 0) return;
      // Only capture composer file inputs (ignore unrelated settings or modal file pickers)
      if (isComposerFileInput(t)) {
        if (findComposerContainer()) {
          interceptComposerFileEvent(ev, t.files, { inputEl: t });
        }
      }
    }, true);

    // Detect clicks on native [data-testid="input-attachment"] remove buttons -> immediately sync removal to Gateway (T3-004)
    document.addEventListener("click", (ev) => {
      if (suppressNativeRemovalSync || !ev.target || !ev.target.closest) return;
      const attEl = ev.target.closest('[data-testid="input-attachment"]');
      if (!attEl || !isInsideComposer(attEl)) return;
      const btn = ev.target.closest("button");
      if (!btn || !attEl.contains(btn)) return;
      const activeScope = getActiveEffectiveScopeKey();
      const st = scopeStates.get(activeScope);
      if (!activeScope || !st || st.deleted) return;
      const rec = reconcileNativeDisplayedAttachments(activeScope, st.attachments);
      const matchedId = rec.attIdByEl.get(attEl);
      if (!matchedId) return;
      setTimeout(() => {
        if (!attEl.isConnected && getActiveEffectiveScopeKey() === activeScope) {
          removeAttachmentFromScope(activeScope, matchedId, { syncNative: false });
        }
      }, 60);
    }, true);

    // Immediate keepalive flush on visibilitychange(hidden), pagehide, and window blur
    document.addEventListener("visibilitychange", () => {
      if (document.visibilityState === "hidden") {
        flushAllDirtyScopes(true);
      } else if (document.visibilityState === "visible") {
        onMobileFilePickerReturned("visibility");
        if (eventsBus && !eventsBus.isOpen()) {
          eventsBus.reconnect();
        } else if (!eventsBus) {
          connectEventsSocket();
        }
        pullDraftsFromGateway({ initial: false });
      }
    });

    window.addEventListener("pagehide", () => {
      flushAllDirtyScopes(true);
    });

    window.addEventListener("blur", () => {
      flushAllDirtyScopes(true);
    });

    window.addEventListener("focus", () => {
      onMobileFilePickerReturned("focus");
      pullDraftsFromGateway({ initial: false });
    });

    window.addEventListener("online", () => {
      checkUnresolvedSubmissions();
      flushAllDirtyScopes(false);
      pullDraftsFromGateway({ initial: false });
    });

    // Cross-tab localStorage synchronization: reflect tombstones/deletes written by sibling tabs immediately
    // so an inactive tab never displays stale inbox badges or re-uploads an already-submitted home draft.
    window.addEventListener("storage", (ev) => {
      if (!ev || applyingRemoteStorage) return;
      if (ev.key === draftStorageKey(REVS_KEY)) {
        const nextRevs = loadPersistedRevs();
        persistedRevs = nextRevs;
        let uiDirty = false;
        for (const [sk, meta] of Object.entries(nextRevs)) {
          if (!meta || typeof meta !== "object") continue;
          const st = scopeStates.get(sk);
          if (meta.deleted && st && (!st.deleted || Number(meta.rev || 0) >= Number(st.rev || 0))) {
            cancelPushScope(sk);
            abortInFlightPuts(sk);
            st.deleted = true;
            st.deletedReason = String(meta.deletedReason || "sent");
            st.text = "";
            st.richText = null;
            st.attachments = [];
            st.dirty = false;
            st.conflict = null;
            st.rev = Math.max(Number(st.rev || 0), Number(meta.rev || 0));
            st.globalRev = Math.max(Number(st.globalRev || 0), Number(meta.globalRev || 0));
            st.lastSyncedTextHash = sha256TextPrefix("");
            st.lastSyncedAttSig = "";
            uiDirty = true;
          }
        }
        if (uiDirty) renderAllUI();
      } else if (ev.key === draftStorageKey(STORAGE_KEY)) {
        lastLocalStorageSnapshot = readLocalDraftsMap();
        renderAllUI({ silent: true });
      }
    });

    window.addEventListener("resize", () => {
      if (inboxPopoverOpen) renderInboxBadgeAndPopover();
    }, { passive: true });

    let draftsDismissShieldUntil = 0;
    document.addEventListener("pointerdown", (ev) => {
      if (draftsDismissShieldUntil && Date.now() > draftsDismissShieldUntil) {
        draftsDismissShieldUntil = 0;
      }
      const t = ev.target;
      if (inboxPopoverOpen && t && !t.closest("#mgy-drafts-popover")) {
        inboxPopoverOpen = false;
        renderInboxBadgeAndPopover();
        draftsDismissShieldUntil = Date.now() + 420;
        ev.preventDefault();
        ev.stopPropagation();
        ev.stopImmediatePropagation();
        return;
      }
      const targetEl = t && t.nodeType === 3 ? t.parentElement : t;
      if (mobileFilePickerRecoveryUntil > 0 && Date.now() <= mobileFilePickerRecoveryUntil && targetEl && isInsideComposer(targetEl)) {
        unstickClosedMobileSheets(true);
        const ed = findComposerEditable();
        const active = document.activeElement;
        mobilePickerWasFocusedBeforeTap = !!(ed && active && (active === ed || ed.contains(active)));
      }
    }, true);

    document.addEventListener("click", (ev) => {
      if (draftsDismissShieldUntil && Date.now() <= draftsDismissShieldUntil) {
        draftsDismissShieldUntil = 0;
        ev.preventDefault();
        ev.stopPropagation();
        ev.stopImmediatePropagation();
        return;
      }
      const t = ev.target;
      const targetEl = t && t.nodeType === 3 ? t.parentElement : t;
      if (inboxPopoverOpen && targetEl && !targetEl.closest("#mgy-drafts-popover")) {
        inboxPopoverOpen = false;
        renderInboxBadgeAndPopover();
        ev.preventDefault();
        ev.stopPropagation();
        ev.stopImmediatePropagation();
        return;
      }
      // Inside a trusted tap on the composer right after a mobile photo/file picker returns,
      // recover from iOS/Android zombie focus (ed was ALREADY focused programmatically before
      // this tap, with soft keyboard closed) via a synchronous blur + focus cycle.
      if (
        mobileFilePickerRecoveryUntil > 0 &&
        Date.now() <= mobileFilePickerRecoveryUntil &&
        !mobileFilePickerUserInteracted &&
        ev.isTrusted !== false &&
        targetEl &&
        isInsideComposer(targetEl) &&
        !(targetEl.closest && targetEl.closest('button, a, [role="button"], [data-testid="input-attachment"], input, select'))
      ) {
        const wasZombie = mobilePickerWasFocusedBeforeTap;
        mobilePickerWasFocusedBeforeTap = false;
        mobileFilePickerUserInteracted = true;
        unstickClosedMobileSheets(true);
        const ed = findComposerEditable();
        if (ed) {
          const active = document.activeElement;
          const isNowFocused = active === ed || (active && ed.contains(active));
          if (wasZombie && isNowFocused) {
            try { ed.blur(); } catch (_) {}
            try { ed.focus({ preventScroll: true }); } catch (_) { try { ed.focus(); } catch (__) {} }
          } else if (!isNowFocused) {
            try { ed.focus({ preventScroll: true }); } catch (_) { try { ed.focus(); } catch (__) {} }
          }
        }
      }
    }, true);

    document.addEventListener("keydown", (ev) => {
      if (ev.key !== "Escape") return;
      if (lightboxAtt) {
        lightboxAtt = null;
        renderLightbox();
        return;
      }
      if (inboxPopoverOpen) {
        inboxPopoverOpen = false;
        renderInboxBadgeAndPopover();
      }
    });
  }

  // ---- Boot & DOM Observer ----

  let domRafScheduled = false;
  let renderedMsgCheckTimer = null;
  let lastRenderedMsgCheckAt = 0;
  let lastObservedUserMsgCount = 0;
  let lastObservedUserMsgScope = "";

  function checkDelayedRenderedUserMessagesForActiveConv() {
    const sk = getActiveEffectiveScopeKey();
    if (!sk || !sk.startsWith("conv:")) {
      lastObservedUserMsgScope = sk || "";
      lastObservedUserMsgCount = 0;
      return;
    }
    const count = countRenderedUserMessageNodes();
    const scopeChanged = sk !== lastObservedUserMsgScope;
    const increased = scopeChanged ? count > 0 : count > lastObservedUserMsgCount;
    lastObservedUserMsgScope = sk;
    lastObservedUserMsgCount = count;
    if (!increased || userEditedCurrentRoute) return;
    maybeReconcileLinkedNewDraftForRenderedConv(sk);
    const st = scopeStates.get(sk);
    if (!st || st.deleted || st.dirty || st.conflict) return;
    maybeReconcileAlreadyRenderedConvDraft(sk, st, st.serverDraft || st);
  }

  function scheduleRenderedUserMessagesCheck() {
    const sk = getActiveEffectiveScopeKey();
    if (!sk || !sk.startsWith("conv:") || userEditedCurrentRoute) return;
    const st = scopeStates.get(sk);
    if (!st || st.deleted || st.dirty || st.conflict) return;
    const now = Date.now();
    const elapsed = now - lastRenderedMsgCheckAt;
    if (elapsed >= 200) {
      lastRenderedMsgCheckAt = now;
      checkDelayedRenderedUserMessagesForActiveConv();
      return;
    }
    if (renderedMsgCheckTimer) return;
    renderedMsgCheckTimer = setTimeout(() => {
      renderedMsgCheckTimer = null;
      lastRenderedMsgCheckAt = Date.now();
      checkDelayedRenderedUserMessagesForActiveConv();
    }, Math.max(40, 200 - elapsed));
  }

  function onDomMutated() {
    scheduleRenderedUserMessagesCheck();
    if (domRafScheduled) return;
    domRafScheduled = true;
    requestAnimationFrame(() => {
      domRafScheduled = false;
      onRouteChanged();
      attachLexicalUpdateListenerIfNeeded();
      checkTrackedNativeRemovals();
      checkDelayedRenderedUserMessagesForActiveConv();
      hydrateActiveRouteIfClean(getActiveEffectiveScopeKey());
      renderAllUI({ silent: true });
    });
  }

  function boot() {
    ensureStyles();
    installDocumentListeners();
    attachLexicalUpdateListenerIfNeeded();
    renderAllUI();
    connectEventsSocket();
    checkUnresolvedSubmissions();
    // Kick off initial pull immediately (0ms delay) so authoritative Gateway draft hydrates
    // before any stale localStorage/Lexical edit can race, with an offline fallback timer.
    pullDraftsFromGateway({ initial: true });
    setTimeout(() => { initialBootPullDone = true; }, 2500);

    const isOwnDraftsNode = (n) => !!(n && n.nodeType === 1 && ((n.getAttribute && n.getAttribute("data-mgy-drafts-ui") === "1") || (n.closest && n.closest('[data-mgy-drafts-ui="1"]'))));
    const obs = new MutationObserver((mutations) => {
      for (let i = 0; i < mutations.length; i++) {
        const m = mutations[i];
        const t = m.target;
        if (isOwnDraftsNode(t)) continue;
        if (m.type === "childList") {
          const added = m.addedNodes || [];
          const removed = m.removedNodes || [];
          let onlyOwn = (added.length + removed.length) > 0;
          for (let j = 0; onlyOwn && j < added.length; j++) {
            if (!isOwnDraftsNode(added[j])) onlyOwn = false;
          }
          for (let j = 0; onlyOwn && j < removed.length; j++) {
            if (!isOwnDraftsNode(removed[j])) onlyOwn = false;
          }
          if (onlyOwn) continue;
        }
        onDomMutated();
        return;
      }
    });
    if (document.documentElement) {
      obs.observe(document.documentElement, { childList: true, subtree: true });
    }

    // Periodic safety pull when tab is visible and shared WS bus isn't open
    setInterval(() => {
      if (document.visibilityState !== "visible") return;
      if (!eventsBus || !eventsBus.isOpen()) {
        pullDraftsFromGateway({ initial: false });
      }
    }, 25000);
  }

  function getActiveDraftsSnapshot() {
    const byScope = new Map();
    for (const st of scopeStates.values()) {
      if (!st || st.deleted) continue;
      const text = String(st.text || "").trim();
      const atts = Array.isArray(st.attachments) ? st.attachments : [];
      if (!text && atts.length === 0) continue;
      byScope.set(st.scopeKey, {
        scopeKey: st.scopeKey,
        cascadeId: st.scopeKey.startsWith("conv:") ? st.scopeKey.slice(5) : "",
        text,
        attachmentCount: atts.length,
        updatedAtMs: Number(st.updatedAtMs || (st.serverDraft && st.serverDraft.updatedAtMs) || 0) || Date.now(),
        deviceLabel: String(st.updatedByDeviceLabel || (st.serverDraft && st.serverDraft.updatedByDeviceLabel) || DEVICE_LABEL),
        workspaceName: String(st.workspaceName || (st.serverDraft && st.serverDraft.workspaceName) || ""),
        title: String(st.title || (st.serverDraft && st.serverDraft.title) || ""),
      });
    }
    // Also merge any purely local unsynced Antigravity inputDrafts (e.g., before first push completes)
    try {
      const localMap = readLocalDraftsMap();
      if (localMap && typeof localMap === "object") {
        for (const [lk, entry] of Object.entries(localMap)) {
          if (!entry || typeof entry !== "object") continue;
          const sk = mapLocalKeyToScopeKey(lk);
          if (!sk || byScope.has(sk)) continue;
          const existing = scopeStates.get(sk);
          const savedMeta = persistedRevs[sk];
          if ((existing && existing.deleted) || (savedMeta && savedMeta.deleted)) continue;
          const txt = extractPlainTextFromLexical(entry.editorStateJson).trim();
          const mediaCount = Array.isArray(entry.media) ? entry.media.length : 0;
          if (!txt && mediaCount === 0) continue;
          byScope.set(sk, {
            scopeKey: sk,
            cascadeId: sk.startsWith("conv:") ? sk.slice(5) : "",
            text: txt,
            attachmentCount: mediaCount,
            updatedAtMs: Date.now(),
            deviceLabel: DEVICE_LABEL,
            workspaceName: "",
            title: "",
          });
        }
      }
    } catch (_) {}
    return Array.from(byScope.values()).sort((a, b) => (b.updatedAtMs || 0) - (a.updatedAtMs || 0));
  }

  // Expose native oversize upload bridge, single-source composer setter & testable helpers
  try {
    window.__mgyHandleOversizeUpload = handleOversizeUploadFromNative;
    window.__mgySetComposerText = (text, opts) =>
      applyTextToLiveEditor(text, Object.assign({ userInitiated: true, keepFocus: true }, opts || {}));
    window.__MGY_DESKTOP_DRAFTS__ = {
      deviceId: DEVICE_ID,
      writerId: WRITER_ID,
      deviceLabel: DEVICE_LABEL,
      MAX_ATTACHMENTS_PER_MSG,
      CONFLICT_MERGE_DIVIDER,
      sha256Hex,
      sha256TextPrefix,
      extractPlainTextFromLexical,
      buildLexicalEditorStateFromText,
      buildRichTextSidecar,
      resolveEditorStateFromDraft,
      mapLocalKeyToScopeKey,
      mapScopeKeyToLocalKey,
      mergeAttachmentsORSet,
      applyTextToLiveEditor,
      applyRemoteDraft,
      onLiveComposerEdited,
      resolveConflictMergeBoth,
      reconcileNativeDisplayedAttachments,
      removeAttachmentFromScope,
      buildFileQuickMetaKey,
      uploadFileAsAttachment,
      uploadBytesAsAttachment,
      handleComposerFilesCaptured,
      handleOversizeUploadFromNative,
      exceedsNativeAntigravityUploadLimit,
      getEffectiveUploadLimitBytes,
      showDraftToast,
      showDraftUploadError,
      cancelAttachmentUpload,
      cancelAllAttachmentUploads,
      hasPendingUploadsForScope,
      getActiveUploadIds: () => Array.from(activeAttachmentUploads.keys()),
      getScopeState,
      pullDraftsFromGateway,
      flushScopeNow,
      renderAllUI,
      renderInboxBadgeAndPopover,
      refresh: () => pullDraftsFromGateway({ initial: false }),
      flush: () => flushAllDirtyScopes(false),
      getScopes: () => Array.from(scopeStates.values()),
      getActiveDrafts: getActiveDraftsSnapshot,
      getInboxDrafts: getInboxDraftsList,
      getRecoverableSubmissions,
      restoreFailedSubmission,
      resumeDraft: resumeRemoteDraftIntoComposer,
      deleteDraft: deleteRemoteDraft,
      deleteRemoteDraft,
      unstickClosedMobileSheets,
      onMobileFilePickerClicked,
      onMobileFilePickerReturned,
    };
  } catch (_) {}

  if (document.readyState === "loading") {
    document.addEventListener("DOMContentLoaded", boot);
  } else {
    boot();
  }
})();
