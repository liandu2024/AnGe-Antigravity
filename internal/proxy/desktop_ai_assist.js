(() => {
  if (window.__MGY_DESKTOP_AI_ASSIST_INIT__) return;
  window.__MGY_DESKTOP_AI_ASSIST_INIT__ = true;

  const UI_LANG = String(window.__MGY_DESKTOP_LANG__ || "zh");
  const IS_ZH = UI_LANG === "zh" || UI_LANG === "zh-Hans";
  const IS_ZH_HANT = UI_LANG === "zh-Hant";
  const IS_JA = UI_LANG === "ja";
  const IS_TR = UI_LANG === "tr";
  const IS_EN = !IS_ZH && !IS_ZH_HANT && !IS_JA && !IS_TR;

  const L = IS_EN ? {
    btnLabel: "AI Translate",
    modalTitle: "AI Assist & Translation Logs",
    tabSettings: "Settings & Engine",
    tabLogs: "Translation Logs",
    secToggles: "Translation & Assist Toggles",
    tTitle: "Auto-translate new conversation titles",
    tTitleSub: "Translates newly created non-target-language conversation titles in the background (existing history stays untouched).",
    tStepPlan: "Live Step Plan translation",
    tStepPlanSub: "Automatically translates checklist steps into the target language.",
    tFocus: "Live Focus / status translation",
    tFocusSub: "Translates real-time agent activity status text into the target language.",
    tDetail: "Lazy Thinking & Tool Summary translation",
    tDetailSub: "Translates thinking blocks only when expanded and tool group headers. Tool output results are NEVER auto-translated.",
    tChapter: "Outline chapter title translation",
    tChapterSub: "Generates and translates section chapter titles in the Conversation Outline drawer.",
    tSwarm: "Swarm board translation",
    tSwarmSub: "Translates Swarm titles, goals, threads, statuses, and board posts into the target language.",
    tSlash: "Slash command & skill descriptions",
    tSlashSub: "Visually translates command, skill, and MCP prompt descriptions in the / menu while keeping English search.",
    tNextPrompt: "Next-prompt suggestion chips",
    tNextPromptSub: "Shows AI-predicted follow-up prompt chips above the input box after a turn completes.",
    tRehydrate: "Post-compact context rehydration",
    tRehydrateSub: "Installs a lightweight local PreInvocation hook that restores recent goals, edited files, and open items once after /compact.",
    tLang: "Target translation language",
    secEngine: "Inference Channels (Translation & Next-Prompt)",
    engineTabTranslate: "Translation Engine",
    engineTabNextPrompt: "Next-Prompt Engine",
    optInheritTranslate: "Follow Translation Engine",
    provider: "Provider",
    builtinNotice: "Note: Antigravity Built-in calls a lightweight model via the local language_server GetModelResponse RPC and consumes a small amount of your Antigravity subscription quota. If you are concerned about quota usage or account risk, choose a custom inference/translation engine (OpenAI-compatible, Gemini, or Anthropic).",
    presets: "Quick Presets",
    baseUrl: "Base URL",
    apiKey: "API Key",
    apiKeySaved: "Saved: ",
    apiKeyClear: "Clear Key",
    modelId: "Model ID",
    fetchModels: "Fetch Remote Models",
    fetching: "Fetching...",
    saveBtn: "Save Settings",
    testBtn: "Test Translation Now",
    testPromptBtn: "Test Prompt Engine",
    testing: "Testing...",
    savedOk: "Saved successfully",
    logsFilterAll: "All Modules",
    logsStatusAll: "All Status",
    logsStatusErr: "Errors Only",
    logsStatusCache: "Cache Hits",
    logsRefresh: "Refresh",
    logsClear: "Clear Logs",
    logsEmpty: "No translation logs recorded yet.",
    logsNote: "Records client, trigger module, provider/model, latency, cache hits, errors, and source -> translated samples (never logs API keys).",
    pillTranslate: "Translate",
    pillTranslating: "Translating...",
    pillOriginal: "Original",
    pillTranslated: "Translated",
    close: "Close",
    langAuto: "Follow System / Auto",
    curEnginePrefix: "Active engine: ",
    targetLangPrefix: "Target: ",
    noTranslationReturned: "No translation returned — switch to Logs tab for details.",
    loadingLogs: "Loading logs...",
    logMetaTr: (tr, req, cacheHits) => `${tr}/${req} translated` + (cacheHits ? ` (${cacheHits} cached)` : ""),
    hookReady: "Hook Ready",
    hookPending: "Hook Inactive",
    peekTip: "Double-click to toggle original / translated",
    artBtnTranslate: "Translate",
    artBtnTranslating: "Translating...",
    artBtnOriginal: "Original",
    artBtnTipTranslate: "Translate document",
    artBtnTipOriginal: "Show original document",
    artBtnTipCancel: "Cancel translation",
    artNoTranslatable: "No foreign text to translate",
    artEngineUnavail: "Configure a translation engine in Settings first",
    artTranslateFailed: "Translation failed, please retry",
    artPartialTimeout: "Some sections timed out; showing completed translations"
  } : IS_TR ? {
    btnLabel: "AI Çeviri",
    modalTitle: "AI Yardım ve Çeviri Günlükleri",
    tabSettings: "Ayarlar ve Motor",
    tabLogs: "Çeviri Günlükleri",
    secToggles: "Çeviri ve Yardım Anahtarları",
    tTitle: "Yeni sohbet başlıklarını otomatik çevir",
    tTitleSub: "Yeni oluşturulan hedef dil dışındaki sohbet başlıklarını arka planda hedef dile çevirir (mevcut geçmişe dokunulmaz).",
    tStepPlan: "Canlı Adım Planı çevirisi",
    tStepPlanSub: "Sohbet görünümündeki kontrol listesi adımlarını hedef dile otomatik çevirir.",
    tFocus: "Canlı Odak / durum çevirisi",
    tFocusSub: "Gerçek zamanlı ajan etkinlik durumu metnini hedef dile çevirir.",
    tDetail: "Düşünce ve Araç Özeti isteğe bağlı çeviri",
    tDetailSub: "Düşünce bloklarını yalnızca açıldığında ve araç grubu başlıklarını çevirir. Araç çıktıları ASLA otomatik çevrilmez.",
    tChapter: "Anahat bölüm başlığı çevirisi",
    tChapterSub: "Sohbet Anahattı çekmecesinde bölüm başlıklarını otomatik oluşturur ve çevirir.",
    tSwarm: "Swarm arayüzü çevirisi",
    tSwarmSub: "Swarm panosundaki başlıkları, hedefleri, akışları, durumları ve pano mesajlarını hedef dile çevirir.",
    tSlash: "Eğik çizgi komut ve beceri açıklamaları",
    tSlashSub: "/ menüsündeki komut, beceri ve MCP istemi açıklamalarını görsel olarak çevirir (İngilizce arama korunur).",
    tNextPrompt: "Sonraki istem öneri çipleri",
    tNextPromptSub: "Bir tur tamamlandıktan sonra giriş kutusunun üstünde AI destekli takip önerileri gösterir.",
    tRehydrate: "Sıkıştırma sonrası bağlam yenileme",
    tRehydrateSub: "/compact sonrasında son hedefleri, düzenlenen dosyaları ve açık maddeleri bir kez geri yükleyen yerel kanca kurar.",
    tLang: "Hedef çeviri dili",
    secEngine: "Çıkarım Kanalları (Çeviri ve İstem Önerisi)",
    engineTabTranslate: "Çeviri Motoru",
    engineTabNextPrompt: "İstem Öneri Motoru",
    optInheritTranslate: "Çeviri Motorunu İzle",
    provider: "Sağlayıcı",
    builtinNotice: "Not: Antigravity Dahili motoru, yerel language_server üzerindeki GetModelResponse RPC çağrısıyla hafif bir model kullanır ve Antigravity abonelik kotanızdan az miktarda tüketir. Kota tüketimi veya hesap riski konusunda endişeliyseniz OpenAI uyumlu, Gemini veya Anthropic gibi özel bir çıkarım/çeviri motoru seçebilirsiniz.",
    presets: "Hızlı Ön Ayarlar",
    baseUrl: "Base URL",
    apiKey: "API Anahtarı",
    apiKeySaved: "Kayıtlı: ",
    apiKeyClear: "Anahtarı Temizle",
    modelId: "Model ID",
    fetchModels: "Uzak Modelleri Getir",
    fetching: "Alınıyor...",
    saveBtn: "Ayarları Kaydet",
    testBtn: "Çeviriyi Şimdi Test Et",
    testPromptBtn: "Öneri Motorunu Test Et",
    testing: "Test ediliyor...",
    savedOk: "Başarıyla kaydedildi",
    logsFilterAll: "Tüm Modüller",
    logsStatusAll: "Tüm Durumlar",
    logsStatusErr: "Yalnızca Hatalar",
    logsStatusCache: "Önbellek İsabetleri",
    logsRefresh: "Yenile",
    logsClear: "Günlükleri Temizle",
    logsEmpty: "Henüz kayıtlı çeviri günlüğü yok.",
    logsNote: "İstemci, tetikleyici modül, sağlayıcı/model, gecikme, önbellek isabeti, hata ve örnekleri kaydeder (API anahtarı asla kaydedilmez).",
    pillTranslate: "Çevir",
    pillTranslating: "Çevriliyor...",
    pillOriginal: "Özgün",
    pillTranslated: "Çeviri",
    close: "Kapat",
    langAuto: "Sistemi İzle / Otomatik",
    curEnginePrefix: "Etkin motor: ",
    targetLangPrefix: "Hedef: ",
    noTranslationReturned: "Çeviri dönmedi — ayrıntılar için Günlükler sekmesine bakın.",
    loadingLogs: "Günlükler yükleniyor...",
    logMetaTr: (tr, req, cacheHits) => `${tr}/${req} çevrildi` + (cacheHits ? ` (${cacheHits} önbellek)` : ""),
    hookReady: "Kanca Hazır",
    hookPending: "Kanca Etkin Değil",
    peekTip: "Özgün / çeviri arasında geçiş yapmak için çift tıklayın",
    artBtnTranslate: "Çevir",
    artBtnTranslating: "Çevriliyor...",
    artBtnOriginal: "Özgün",
    artBtnTipTranslate: "Belgeyi çevir",
    artBtnTipOriginal: "Özgün belgeyi göster",
    artBtnTipCancel: "Çeviriyi iptal et",
    artNoTranslatable: "Çevrilecek yabancı metin yok",
    artEngineUnavail: "Önce ayarlardan çeviri motoru yapılandırın",
    artTranslateFailed: "Çeviri başarısız, tekrar deneyin",
    artPartialTimeout: "Bazı bölümler zaman aşımına uğradı; tamamlananlar gösteriliyor"
  } : IS_JA ? {
    btnLabel: "AI 翻訳",
    modalTitle: "AI アシスト・翻訳ログ",
    tabSettings: "翻訳設定とエンジン",
    tabLogs: "翻訳ログ・モジュール診断",
    secToggles: "翻訳スイッチ",
    tTitle: "新規会話タイトル自動翻訳",
    tTitleSub: "新規作成された会話タイトルを翻訳先言語へ自動翻訳します（既存の履歴は変更しません）。",
    tStepPlan: "ステップ計画のリアルタイム翻訳",
    tStepPlanSub: "会話内のチェックリストステップを翻訳先言語へ自動翻訳します。",
    tFocus: "実行中ステータスの翻訳",
    tFocusSub: "エージェントの現在の作業ステータスを翻訳先言語へ自動翻訳します。",
    tDetail: "思考・ツール見出しの展開時翻訳",
    tDetailSub: "思考ブロックは展開時のみ翻訳。ツール実行結果は自動翻訳しません。",
    tChapter: "アウトライン章タイトル自動翻訳",
    tChapterSub: "会話アウトラインドロワーのセクション見出しを自動生成・翻訳します。",
    tSwarm: "スウォーム画面の翻訳",
    tSwarmSub: "スウォームボードのタイトル・目標・スレッド・状況・ボード投稿を翻訳先言語へ翻訳します。",
    tSlash: "スラッシュコマンド・スキル説明の翻訳",
    tSlashSub: "/ メニューのコマンド・スキル・MCP プロンプト説明を視覚的に翻訳します（英語検索は維持）。",
    tNextPrompt: "次のプロンプト提案チップ",
    tNextPromptSub: "応答完了後に入力欄の上に次の質問・指示候補を表示します。",
    tRehydrate: "圧縮後のコンテキスト再注入",
    tRehydrateSub: "/compact 後に直近の要件・変更ファイル・未完了項目を1回だけ自動補完するローカルフックを有効にします。",
    tLang: "翻訳先言語",
    secEngine: "推論チャンネル (翻訳 / プロンプト提案)",
    engineTabTranslate: "翻訳エンジン",
    engineTabNextPrompt: "プロンプト提案エンジン",
    optInheritTranslate: "翻訳エンジンに追従",
    provider: "プロバイダー",
    builtinNotice: "注意：Antigravity 内蔵エンジンはローカル language_server の GetModelResponse RPC を通じて軽量モデルを呼び出し、Antigravity サブスクリプション枠を少量消費します。枠消費やアカウントリスクが気になる場合は、OpenAI 互換・Gemini・Anthropic などのカスタム推論／翻訳エンジンをご利用ください。",
    presets: "プリセット",
    baseUrl: "Base URL",
    apiKey: "API キー",
    apiKeySaved: "保存済み: ",
    apiKeyClear: "キーを削除",
    modelId: "モデル ID",
    fetchModels: "モデル一覧を取得",
    fetching: "取得中...",
    saveBtn: "設定を保存",
    testBtn: "翻訳テスト",
    testPromptBtn: "提案エンジンをテスト",
    testing: "テスト中...",
    savedOk: "保存しました",
    logsFilterAll: "すべて",
    logsStatusAll: "すべての状態",
    logsStatusErr: "エラーのみ",
    logsStatusCache: "キャッシュのみ",
    logsRefresh: "更新",
    logsClear: "ログ消去",
    logsEmpty: "翻訳ログはまだありません。",
    logsNote: "クライアント・発火モジュール・モデル・所要時間・キャッシュ・サンプルを記録します（APIキーは記録しません）。",
    pillTranslate: "翻訳",
    pillTranslating: "翻訳中...",
    pillOriginal: "原文",
    pillTranslated: "訳文",
    close: "閉じる",
    langAuto: "システムに従う / 自動",
    curEnginePrefix: "現在のエンジン：",
    targetLangPrefix: "翻訳先：",
    noTranslationReturned: "訳文が返されませんでした。「ログ」タブで詳細を確認してください。",
    loadingLogs: "ログを読み込み中...",
    logMetaTr: (tr, req, cacheHits) => `訳 ${tr}/${req}` + (cacheHits ? ` (キャッシュ ${cacheHits})` : ""),
    hookReady: "フック有効",
    hookPending: "フック未登録",
    peekTip: "ダブルクリックで原文・訳文を切替",
    artBtnTranslate: "翻訳",
    artBtnTranslating: "翻訳中…",
    artBtnOriginal: "原文",
    artBtnTipTranslate: "ドキュメントを翻訳",
    artBtnTipOriginal: "原文を表示",
    artBtnTipCancel: "翻訳を中止",
    artNoTranslatable: "翻訳対象のテキストはありません",
    artEngineUnavail: "先に設定で翻訳エンジンを構成してください",
    artTranslateFailed: "翻訳に失敗しました。再試行してください",
    artPartialTimeout: "一部の段落がタイムアウトしました。完了分を表示しています"
  } : IS_ZH_HANT ? {
    btnLabel: "AI 翻譯",
    modalTitle: "AI 輔助與翻譯日誌",
    tabSettings: "翻譯設定與引擎",
    tabLogs: "翻譯日誌與觸發模組",
    secToggles: "翻譯開關",
    tTitle: "自動翻譯新對話標題",
    tTitleSub: "僅將開啟後新建的非目標語言對話標題自動翻譯為目標語言，不改寫既有歷史標題。",
    tStepPlan: "步驟計畫即時翻譯",
    tStepPlanSub: "自動將對話中顯示的步驟計畫清單翻譯為目標語言。",
    tFocus: "即時焦點與狀態翻譯",
    tFocusSub: "即時將智慧體目前正在執行的狀態文案翻譯為目標語言。",
    tDetail: "展開思考過程時自動翻譯",
    tDetailSub: "僅在手動展開思考過程時按需翻譯，並翻譯工具步驟標題；命令輸出與檔案內容永不翻譯。",
    tChapter: "大綱章節標題自動翻譯",
    tChapterSub: "在右側對話大綱抽屜中自動產生並翻譯階段章節標題。",
    tSwarm: "蜂群介面翻譯",
    tSwarmSub: "開啟蜂群看板時將標題、目標、工作流主題、狀態與協作板訊息自動翻譯為目標語言。",
    tSlash: "斜線指令與技能描述翻譯",
    tSlashSub: "輸入 / 彈出選單時，將技能、系統指令與 MCP 提示詞的描述視覺翻譯為目標語言（保留英文關鍵字檢索）。",
    tNextPrompt: "下一步提示詞建議氣泡",
    tNextPromptSub: "每輪對話完成後在輸入框上方顯示快捷後續指令建議。",
    tRehydrate: "壓縮後自動補回關鍵記憶",
    tRehydrateSub: "執行 /compact 後自動補回近期目標、改動檔案與未完成項（由本機 Hook 自動完成）。",
    tLang: "目標翻譯語言",
    secEngine: "模型推理通道",
    engineTabTranslate: "翻譯推理通道",
    engineTabNextPrompt: "提示詞建議通道",
    optInheritTranslate: "跟隨翻譯通道",
    provider: "服務商",
    builtinNotice: "說明：Antigravity 內建引擎透過本機 language_server 的 GetModelResponse RPC 呼叫輕量模型執行翻譯／推理，會消耗少量 Antigravity 訂閱額度。如果您擔心額度或帳號風控風險，建議選擇 OpenAI 相容、Gemini 或 Anthropic 等自訂推理／翻譯引擎。",
    presets: "常用預設",
    baseUrl: "Base URL",
    apiKey: "API Key",
    apiKeySaved: "已儲存：",
    apiKeyClear: "清除密鑰",
    modelId: "模型 ID",
    fetchModels: "取得可用模型",
    fetching: "取得中...",
    saveBtn: "儲存設定",
    testBtn: "立即測試翻譯",
    testPromptBtn: "測試建議通道",
    testing: "測試中...",
    savedOk: "設定已儲存並立即生效",
    logsFilterAll: "全部模組",
    logsStatusAll: "全部狀態",
    logsStatusErr: "僅錯誤",
    logsStatusCache: "僅快取命中",
    logsRefresh: "重新整理",
    logsClear: "清空日誌",
    logsEmpty: "暫無翻譯日誌記錄。",
    logsNote: "記錄每次翻譯的來源端、觸發模組、模型通道、耗時、快取命中與原文譯文樣本（絕不記錄 API Key）。",
    pillTranslate: "翻譯",
    pillTranslating: "翻譯中…",
    pillOriginal: "原文",
    pillTranslated: "看譯文",
    close: "關閉",
    langAuto: "跟隨系統 / 自動",
    curEnginePrefix: "目前引擎：",
    targetLangPrefix: "目標語言：",
    noTranslationReturned: "未傳回譯文，請切到「翻譯日誌」查看詳細原因。",
    loadingLogs: "正在載入日誌...",
    logMetaTr: (tr, req, cacheHits) => `譯 ${tr}/${req}` + (cacheHits ? ` (快取 ${cacheHits})` : ""),
    hookReady: "Hook 已就緒",
    hookPending: "Hook 未註冊",
    peekTip: "雙擊切換原文 / 譯文",
    artBtnTranslate: "翻譯",
    artBtnTranslating: "翻譯中…",
    artBtnOriginal: "原文",
    artBtnTipTranslate: "翻譯目前文件",
    artBtnTipOriginal: "切回原文",
    artBtnTipCancel: "取消翻譯",
    artNoTranslatable: "目前文件無需翻譯",
    artEngineUnavail: "請先在設定中心配置翻譯引擎",
    artTranslateFailed: "翻譯失敗，請重試",
    artPartialTimeout: "部分段落翻譯逾時，已顯示已完成部分"
  } : {
    btnLabel: "AI 翻译",
    modalTitle: "AI 辅助与翻译日志",
    tabSettings: "翻译设置与引擎",
    tabLogs: "翻译日志与触发模块",
    secToggles: "翻译与智能辅助",
    tTitle: "自动翻译新对话标题",
    tTitleSub: "仅将开启后新建的非目标语言对话标题自动翻译为目标语言，不改写已有历史标题。",
    tStepPlan: "步骤计划实时翻译",
    tStepPlanSub: "自动将对话视图中的步骤计划列表翻译为目标语言。",
    tFocus: "实时焦点 / 执行状态翻译",
    tFocusSub: "实时将智能体当前正在运行的状态文案翻译为目标语言。",
    tDetail: "展开思考过程时自动翻译",
    tDetailSub: "仅在手动展开思考过程时按需翻译，并翻译工具步骤标题；命令输出与文件内容永不翻译。",
    tChapter: "对话大纲章节标题翻译",
    tChapterSub: "在右侧「第 X/Y 轮」大纲抽屉中自动生成并翻译阶段章节标题。",
    tSwarm: "蜂群界面翻译",
    tSwarmSub: "打开蜂群看板时将标题、目标、工作流主题、状态与协作板消息自动翻译为目标语言。",
    tSlash: "斜杠命令与技能描述翻译",
    tSlashSub: "输入 / 弹出命令菜单时，将技能、系统命令与 MCP 提示词的描述视觉翻译为目标语言（保留英文关键词检索）。",
    tNextPrompt: "下一步提示词建议气泡",
    tNextPromptSub: "每轮对话完成后在输入框上方挂载快捷追问与后续指令建议。",
    tRehydrate: "压缩后自动补回关键记忆",
    tRehydrateSub: "执行 /compact 后自动补回近期目标、改动文件与未完成项（由本机 Hook 自动完成）。",
    tLang: "目标翻译语言",
    secEngine: "模型推理通道",
    engineTabTranslate: "翻译推理通道",
    engineTabNextPrompt: "提示词建议通道",
    optInheritTranslate: "跟随翻译通道",
    provider: "服务商",
    builtinNotice: "说明：Antigravity 内置引擎通过本地 language_server 的 GetModelResponse RPC 调用轻量模型执行翻译/推理，会消耗少量 Antigravity 订阅额度。如果您担心额度或账号风控风险，建议选择 OpenAI 兼容、Gemini 或 Anthropic 等自定义推理/翻译引擎。",
    presets: "常用预设",
    baseUrl: "Base URL",
    apiKey: "API Key",
    apiKeySaved: "已保存：",
    apiKeyClear: "清除密钥",
    modelId: "模型 ID",
    fetchModels: "获取可用模型",
    fetching: "获取中...",
    saveBtn: "保存配置",
    testBtn: "立即测试翻译",
    testPromptBtn: "测试建议通道",
    testing: "测试中...",
    savedOk: "配置已保存并立即生效",
    logsFilterAll: "全部模块",
    logsStatusAll: "全部状态",
    logsStatusErr: "仅错误",
    logsStatusCache: "仅缓存命中",
    logsRefresh: "刷新",
    logsClear: "清空日志",
    logsEmpty: "暂无翻译日志记录。",
    logsNote: "记录每次翻译的来源端、触发模块、模型通道、耗时、缓存命中与原文译文样本（绝不记录 API Key）。",
    pillTranslate: "翻译",
    pillTranslating: "翻译中…",
    pillOriginal: "原文",
    pillTranslated: "看译文",
    close: "关闭",
    langAuto: "跟随系统 / 自动",
    curEnginePrefix: "当前引擎：",
    targetLangPrefix: "目标语言：",
    noTranslationReturned: "未返回译文，请切到「翻译日志」查看详细原因。",
    loadingLogs: "正在加载日志...",
    logMetaTr: (tr, req, cacheHits) => `译 ${tr}/${req}` + (cacheHits ? ` (缓存 ${cacheHits})` : ""),
    hookReady: "Hook 已就绪",
    hookPending: "Hook 未注册",
    peekTip: "双击切换原文 / 译文",
    artBtnTranslate: "翻译",
    artBtnTranslating: "翻译中…",
    artBtnOriginal: "原文",
    artBtnTipTranslate: "翻译当前文档",
    artBtnTipOriginal: "切回原文",
    artBtnTipCancel: "取消翻译",
    artNoTranslatable: "当前文档无需翻译",
    artEngineUnavail: "请先在设置中心配置翻译引擎",
    artTranslateFailed: "翻译失败，请重试",
    artPartialTimeout: "部分段落翻译超时，已显示已完成部分"
  };

  const state = {
    loaded: false,
    status: null,
    prefs: {
      titleTranslateEnabled: false,
      titleTranslateLang: "",
      stepPlanTranslateEnabled: false,
      focusTranslateEnabled: false,
      stepDetailTranslateEnabled: false,
      chapterTitleTranslateEnabled: false,
      swarmTranslateEnabled: false,
      slashCommandTranslateEnabled: false,
      nextPromptEnabled: false,
      postCompactRehydrateEnabled: false,
      engineMode: "",
      customBaseUrl: "",
      customModel: "",
      nextPromptEngineMode: "",
      nextPromptCustomBaseUrl: "",
      nextPromptCustomModel: ""
    },
    resolvedLang: UI_LANG === "zh" ? "zh-Hans" : UI_LANG,
    providers: [],
    usingCustomEngine: false,
    hasCustomApiKey: false,
    maskedApiKey: "",
    savedKeySlots: {},
    providerProfiles: {},
    nextPromptProviderProfiles: {},
    slotProfiles: {},
    modelName: "",
    nextPromptUsingCustomEngine: false,
    nextPromptHasCustomApiKey: false,
    nextPromptMaskedApiKey: "",
    nextPromptModelName: "",
    engineTarget: "translate",
    cache: new Map(), // key = normKind + "|" + lang + "|" + orig -> translated
    inFlight: new Set(),
    failedUntil: new Map(),
    inlineQueues: new Map(), // bucketKey = module|kind -> Map(orig -> Set(entry))
    blockQueues: new Map(),  // bucketKey = module|kind -> Map(origSerialized -> Set(blockEntry))
    inlineTimer: null,
    thoughtStates: new WeakMap(), // containerEl -> { origSig, showingTr, ... }
    thoughtPanels: new Set(),     // iterable Set of active thought panels for instant restore on toggle OFF
    textOrigMap: new WeakMap(),   // TextNode -> { orig, origRaw, tr, kind, hadTitle, prevTitle }
    translatedTextNodes: new Set(), // iterable Set of translated text nodes for instant restore on toggle OFF
    blockOrigMap: new WeakMap(),  // Element -> { origNodes, origSerialized, tr, kind, hadTitle, prevTitle, origPlainText, appliedTextContent }
    translatedBlocks: new Set(),  // iterable Set of placeholder-translated prose blocks
    slashCatalog: new Map(),      // normalizedCmdName -> normalizedDesc
    slashCatalogLoadedAt: 0,
    slashCatalogLang: "",
    slashCatalogLoading: null,
    slashDescEntries: new Set(),  // hidden original description Elements
    slashOverlayMap: new WeakMap(), // origDescEl -> { trEl, origDisplay, cmdName, origDesc, rawVisibleDesc, tr, lang }
    slashDescQueue: new Map(),    // normDesc -> Set({ descEl, cmdName, origDesc, rawVisibleDesc })
    slashInFlightRescan: new Set(), // cache keys hit by a second scan while already inFlight
    slashDescTimer: null,
    userExpandedTriggers: new WeakSet(), // thinking triggers explicitly clicked by the user
    lastUserActivityAt: Date.now(),
    modalOpen: false,
    activeTab: "settings",
    logModuleFilter: "",
    logStatusFilter: "",
    remoteModels: [],
    pendingClearKey: false
  };

  function getActiveCascadeId() {
    const m = location.pathname.match(/\/c\/([0-9a-fA-F-]{8,64})/);
    return m ? m[1] : "";
  }

  function effectiveTargetLang() {
    const explicit = (state.prefs.titleTranslateLang || "").trim();
    if (explicit) return explicit;
    if (state.resolvedLang) return state.resolvedLang;
    if (UI_LANG === "zh") return "zh-Hans";
    return UI_LANG;
  }

  window.__MGY_GET_AI_TARGET_LANG__ = effectiveTargetLang;
  window.__MGY_GET_AI_PREFS__ = () => state.prefs;

  function isEnglishTarget(lang) {
    const l = String(lang || "").toLowerCase();
    return l === "en" || l.startsWith("en-");
  }

  const RE_GLUE_WORDS = /\b(?:the|and|for|with|from|into|that|this|when|while|after|before|should|would|could|have|has|had|been|being|are|was|were|will|check|verify|update|fix|build|test|read|write|create|delete|remove|add|run|running|waiting|completed|failed|analyzing|inspecting|searching|loading|fetching|generating|configuring|deploying|refactoring|implementing|comprehensive|summary|guide|report|plan)\b/i;
  const RE_SHELL_QUOTED = /"(?:\\.|[^"\\])*"|'(?:\\.|[^'\\])*'/g;
  const RE_SHELL_ENV = /^[A-Za-z_][A-Za-z0-9_]*=\S*$/;
  const RE_SHELL_FLAG = /(?:^|\s)--?[A-Za-z0-9][A-Za-z0-9_-]*(?:=\S*)?/;
  const RE_SHELL_CHAIN = /(?:\s\|\s|\s&&\s|\s\|\|\s|;\s|\s2>&1|\s>>?\s|\$\(|\$\{)/;
  const RE_SHELL_PATH_URL = /(?:^|\s)(?:\.\.?\/|~\/|\/[A-Za-z0-9_.\-/]+|https?:\/\/\S+|:[0-9]{2,5}\b)/;
  const RE_PROSE_GLUE_TOKEN = /^(?:the|and|is|are|was|were|that|this|should|would|could|will|into|from|with|for|before|after|when|while|your|our|their|about|because|please|ensure|make|sure)$/;
  const UNAMBIGUOUS_SHELL_CMDS = new Set([
    "git", "gh", "curl", "wget", "npm", "npx", "pnpm", "yarn", "bun", "node", "deno",
    "gofmt", "golangci-lint", "cargo", "rustc", "rustup", "python", "python3", "pip", "pip3", "uv", "pytest", "poetry",
    "docker", "docker-compose", "podman", "kubectl", "helm", "terraform", "aws", "gcloud", "az",
    "brew", "apt", "apt-get", "yum", "dnf", "pacman", "systemctl", "launchctl", "journalctl",
    "ssh", "scp", "rsync", "sftp", "lsof", "netstat", "ss", "ps", "pgrep", "pkill", "killall",
    "rg", "grep", "egrep", "fgrep", "ag", "fd", "ls", "ll", "cd", "pwd", "cp", "mv", "rm",
    "mkdir", "rmdir", "chmod", "chown", "ln", "wc", "uniq", "tr", "sed", "awk", "xargs", "tee", "jq", "yq",
    "tar", "gzip", "gunzip", "unzip", "zip", "sh", "bash", "zsh", "fish", "sudo", "nohup",
    "cmake", "ninja", "bazel", "gradle", "mvn", "xcodebuild", "swift", "swiftc", "xcrun", "simctl", "adb", "fastlane",
    "sqlite3", "psql", "mysql", "redis-cli", "mongosh", "openssl", "ssh-keygen", "base64", "shasum", "sha256sum", "md5",
    "printf", "uname", "whoami", "whereis", "hostname", "ifconfig", "dig", "nslookup", "nc", "ncat", "socat", "httpie",
    "tsc", "eslint", "prettier", "vite", "webpack", "esbuild", "playwright", "vitest", "jest", "mocha", "cypress", "mgy"
  ]);
  const AMBIGUOUS_SHELL_CMDS = new Set([
    "go", "make", "find", "open", "cat", "head", "tail", "sort", "cut", "diff", "kill", "time", "watch", "test",
    "set", "echo", "export", "source", "patch", "date", "touch", "less", "more", "read", "wait", "sleep", "which", "ping", "env"
  ]);
  const GO_SUBCMDS = new Set([
    "build", "test", "run", "mod", "get", "vet", "fmt", "install", "tool", "env", "version", "generate", "work", "clean", "doc", "list"
  ]);

  function looksLikeShellCommand(raw) {
    let s = String(raw || "").trim();
    if (!s || !/[ \t]/.test(s) || s.includes("\n\n") || /\[\[MGY_\d+\]\]/.test(s)) return false;
    if (s.startsWith("$ ") || s.startsWith("% ")) s = s.slice(2).trim();
    const unquoted = s.replace(RE_SHELL_QUOTED, " ");
    const fields = unquoted.trim().split(/\s+/).filter(Boolean);
    if (fields.length < 2) return false;
    let glueCount = 0;
    for (let i = 0; i < fields.length; i++) {
      const tok = fields[i].toLowerCase().replace(/^[.,;:!?()[\]{}]+|[.,;:!?()[\]{}]+$/g, "");
      if (RE_PROSE_GLUE_TOKEN.test(tok)) glueCount++;
    }
    const hasFlag = RE_SHELL_FLAG.test(unquoted);
    const hasChain = RE_SHELL_CHAIN.test(unquoted);
    const hasPath = RE_SHELL_PATH_URL.test(unquoted);
    if ((unquoted.includes(". ") || (unquoted.trim().endsWith(".") && !hasChain && !hasFlag)) && glueCount >= 2) {
      return false;
    }
    let idx = 0;
    let hadEnv = false;
    while (idx < fields.length && RE_SHELL_ENV.test(fields[idx])) {
      hadEnv = true;
      idx++;
    }
    if (idx >= fields.length) return hadEnv;
    const cmd = fields[idx];
    if (cmd.startsWith("./") || cmd.startsWith("../") || cmd.startsWith("/") || cmd.startsWith("~/")) {
      return glueCount <= 1;
    }
    if (UNAMBIGUOUS_SHELL_CMDS.has(cmd)) {
      if (glueCount >= 3 && !hasFlag && !hasChain && !hasPath) return false;
      return true;
    }
    if (AMBIGUOUS_SHELL_CMDS.has(cmd)) {
      if (cmd === "go" && idx + 1 < fields.length && GO_SUBCMDS.has(fields[idx + 1]) && glueCount <= 1) return true;
      if ((hasFlag || hasChain || hasPath || hadEnv || (cmd === "export" && idx + 1 < fields.length && fields[idx + 1].includes("="))) && glueCount <= 1) {
        return true;
      }
      return false;
    }
    if (hasChain && (hasFlag || hasPath || hadEnv) && glueCount <= 1) return true;
    return false;
  }

  function stripNonProseTokens(raw) {
    return String(raw || "")
      .replace(/\[\[MGY_\d+\]\]/g, " ")
      .replace(/`[^`]*`/g, " ")
      .replace(/\]\((?:https?:|file:|\/)[^)\s]*\)/gi, "]")
      .replace(/\b(?:https?|file):\/\/[^\s<>)"']+/gi, " ")
      .replace(/(?:^|[\s(])(?:\/[\w.+\-]+){2,}/g, " ")
      .replace(/\b[\w.+\-]+\.(?:tsx?|jsx?|go|swift|py|rs|md|json|ya?ml|css|scss|html|sh|sql|proto|pb|xcstrings|toml|lock|mjs|cjs|vue|svelte|kt|java|c|cpp|h|hpp)\b/gi, " ")
      .replace(/\b(?:[a-z]+[A-Z]\w*|\w+_\w+)\b/g, " ")
      .trim();
  }

  const RE_PROSE_LABEL_WORD = /^(?:[A-Z][a-z]{2,}(?:-[a-z]{2,})*[:;!?]?|[A-Z]{3,12}:)$/;

  function needsTranslation(raw, targetLang) {
    const t = String(raw || "").trim();
    if (!t || t.length < 2 || t.length > 2400) return false;
    if ((t.startsWith("{") && t.endsWith("}")) || (t.startsWith("[") && t.endsWith("]"))) return false;
    if (!t.includes(" ") && !RE_PROSE_LABEL_WORD.test(t) && (t.startsWith("/") || t.includes("/Users/") || t.includes("C:\\") || /[._/:\\-]/.test(t))) return false;
    if (looksLikeShellCommand(t)) return false;

    const prose = stripNonProseTokens(t);
    if (!prose) return false;

    let han = 0, kana = 0, hangul = 0, latin = 0, cyrillic = 0, arabic = 0, thai = 0, hebrew = 0;
    for (let i = 0; i < prose.length; i++) {
      const c = prose.charCodeAt(i);
      if ((c >= 0x4e00 && c <= 0x9fff) || (c >= 0x3400 && c <= 0x4dbf)) han++;
      else if (c >= 0x3040 && c <= 0x30ff) kana++;
      else if ((c >= 0xac00 && c <= 0xd7af) || (c >= 0x1100 && c <= 0x11ff)) hangul++;
      else if ((c >= 65 && c <= 90) || (c >= 97 && c <= 122)) latin++;
      else if (c >= 0x0400 && c <= 0x04ff) cyrillic++;
      else if (c >= 0x0600 && c <= 0x06ff) arabic++;
      else if (c >= 0x0e00 && c <= 0x0e7f) thai++;
      else if (c >= 0x0590 && c <= 0x05ff) hebrew++;
    }
    const base = String(targetLang || "").toLowerCase().split("-")[0];
    if (base === "en") {
      const nonLatin = han + kana + hangul + cyrillic + arabic + thai + hebrew;
      if (nonLatin === 0) return false;
      if (latin > 0 && nonLatin * 4 < (latin + nonLatin)) return false;
      return true;
    }
    if (t.length < 4 && han < 2 && kana < 2 && hangul < 2) return false;
    if (base === "zh") {
      if (kana >= 2 || hangul >= 2 || cyrillic >= 3 || arabic >= 3 || thai >= 3 || hebrew >= 3) return true;
      if (han > 0 && han * 3 >= (han + latin)) return false;
      if (han >= 2 && !RE_GLUE_WORDS.test(prose)) return false;
      return latin >= 4;
    }
    if (base === "ja") {
      if (hangul >= 2 || cyrillic >= 3 || arabic >= 3 || thai >= 3 || hebrew >= 3) return true;
      if (kana >= 2 && (kana + han) * 3 >= (kana + han + latin)) return false;
      return latin >= 4 || han >= 2;
    }
    if (base === "ko") {
      if (kana >= 2 || cyrillic >= 3 || arabic >= 3 || thai >= 3 || hebrew >= 3) return true;
      if (hangul >= 2 && hangul * 3 >= (hangul + latin)) return false;
      return latin >= 4 || han >= 2;
    }
    return latin >= 4 || han >= 2 || kana >= 2 || hangul >= 2 || cyrillic >= 3 || arabic >= 3 || thai >= 3 || hebrew >= 3;
  }

  function isInsideProtectedTag(node) {
    let el = node && node.nodeType === 1 ? node : (node ? node.parentElement : null);
    while (el) {
      const tag = el.tagName;
      if (tag === "PRE" || tag === "CODE" || tag === "TEXTAREA" || tag === "INPUT" || tag === "SCRIPT" || tag === "STYLE") {
        return true;
      }
      if (el.isContentEditable || el.getAttribute("data-mgy-ai-ui") === "1") return true;
      el = el.parentElement;
    }
    return false;
  }

  const MAX_CACHE_ENTRIES = 1500;

  function setCache(key, val) {
    if (state.cache.has(key)) state.cache.delete(key);
    state.cache.set(key, val);
    while (state.cache.size > MAX_CACHE_ENTRIES) {
      const oldest = state.cache.keys().next().value;
      state.cache.delete(oldest);
    }
    if (state.failedUntil.size > 500) {
      const now = Date.now();
      for (const [fk, ts] of state.failedUntil.entries()) {
        if (ts <= now) state.failedUntil.delete(fk);
      }
    }
  }

  function normalizeCacheKind(kind) {
    const k = String(kind || "").toLowerCase().trim();
    if (!k || k === "detail" || k === "prose" || k === "tool_title" || k === "thought" || k === "artifact" || k === "focus" || k === "subagent" || k === "task" || k === "title") {
      return "text";
    }
    return k;
  }

  function getCacheKey(kind, lang, text) {
    return normalizeCacheKind(kind) + "|" + String(lang || "").toLowerCase() + "|" + text;
  }

  function isDomTranslationActive() {
    if (!state.loaded) return false;
    if (!effectiveTargetLang()) return false;
    return !!(state.prefs.stepDetailTranslateEnabled || state.prefs.focusTranslateEnabled || state.prefs.stepPlanTranslateEnabled || state.prefs.slashCommandTranslateEnabled);
  }

  function isKindEnabled(kind) {
    if (!state.loaded || !effectiveTargetLang()) return false;
    const k = String(kind || "").toLowerCase().trim();
    if (k === "slash_desc") return !!state.prefs.slashCommandTranslateEnabled;
    if (k === "step_plan") return !!state.prefs.stepPlanTranslateEnabled;
    if (k === "focus") return !!(state.prefs.focusTranslateEnabled || state.prefs.stepDetailTranslateEnabled);
    if (k === "tool_title") return !!(state.prefs.stepDetailTranslateEnabled || state.prefs.focusTranslateEnabled);
    if (k === "thought") return !!state.prefs.stepDetailTranslateEnabled;
    if (k === "prose" || k === "artifact" || k === "title" || k === "subagent" || k === "task") {
      return !!(state.prefs.stepDetailTranslateEnabled || state.prefs.focusTranslateEnabled || state.prefs.stepPlanTranslateEnabled);
    }
    return false;
  }

  function restoreDisabledTranslations(forceAll) {
    // 1. Restore plain inline text nodes whose translation category is now disabled
    for (const node of Array.from(state.translatedTextNodes)) {
      if (!node || !node.isConnected) {
        state.translatedTextNodes.delete(node);
        continue;
      }
      const rec = state.textOrigMap.get(node);
      if (!rec) {
        state.translatedTextNodes.delete(node);
        continue;
      }
      if (forceAll || !isKindEnabled(rec.kind)) {
        if (node.nodeValue === rec.tr) {
          node.nodeValue = rec.origRaw;
        }
        const parent = node.parentElement;
        if (parent && !rec.hadTitle && parent.getAttribute("data-mgy-tip") === rec.orig) {
          parent.removeAttribute("data-mgy-tip");
        }
        state.textOrigMap.delete(node);
        state.translatedTextNodes.delete(node);
      }
    }

    // 2. Restore placeholder-serialized prose blocks losslessly to their exact original DOM childNodes
    for (const blk of Array.from(state.translatedBlocks)) {
      if (!blk || !blk.isConnected) {
        state.translatedBlocks.delete(blk);
        continue;
      }
      const rec = state.blockOrigMap.get(blk);
      if (!rec) {
        state.translatedBlocks.delete(blk);
        continue;
      }
      if (forceAll || !isKindEnabled(rec.kind)) {
        if (blk.textContent === rec.appliedTextContent && Array.isArray(rec.origNodes) && rec.origNodes.length) {
          const frag = document.createDocumentFragment();
          for (let i = 0; i < rec.origNodes.length; i++) {
            frag.appendChild(rec.origNodes[i]);
          }
          while (blk.firstChild) blk.removeChild(blk.firstChild);
          blk.appendChild(frag);
        }
        if (!rec.hadTitle && blk.getAttribute("data-mgy-tip") === rec.origPlainText) {
          blk.removeAttribute("data-mgy-tip");
        } else if (rec.hadTitle) {
          if (rec.prevTitle) blk.setAttribute("data-mgy-tip", rec.prevTitle);
          else blk.removeAttribute("data-mgy-tip");
        }
        state.blockOrigMap.delete(blk);
        state.translatedBlocks.delete(blk);
      }
    }

    // 3. Restore expanded thought panels immediately when stepDetailTranslateEnabled turns off
    for (const panelEl of Array.from(state.thoughtPanels)) {
      if (!panelEl || !panelEl.isConnected) {
        state.thoughtPanels.delete(panelEl);
        continue;
      }
      const st = state.thoughtStates.get(panelEl);
      if (!st) {
        state.thoughtPanels.delete(panelEl);
        continue;
      }
      if (forceAll || !isKindEnabled("thought")) {
        if (st.sealedTimer) { clearTimeout(st.sealedTimer); st.sealedTimer = null; }
        if (st.tailTimer) { clearTimeout(st.tailTimer); st.tailTimer = null; }
        st.showingTr = false;
        const sourceRoot = panelEl.firstElementChild;
        const trBody = panelEl.querySelector(':scope > [data-mgy-thought-body="1"]');
        if (sourceRoot && sourceRoot.getAttribute("data-mgy-ai-ui") !== "1") {
          sourceRoot.style.display = "";
        }
        if (trBody) {
          trBody.style.display = "none";
        }
      }
    }

    // 3b. Restore slash-command / skill menu overlays when slashCommandTranslateEnabled turns off or language changes
    if (forceAll || !isKindEnabled("slash_desc")) {
      restoreSlashDescOverlays();
      if (forceAll) {
        state.slashCatalogLoadedAt = 0;
      }
    }

    // 4. Prune pending queued batches for disabled kinds
    if (forceAll) {
      state.inlineQueues.clear();
      state.blockQueues.clear();
      if (state.inlineTimer) { clearTimeout(state.inlineTimer); state.inlineTimer = null; }
    } else {
      for (const bucketKey of Array.from(state.inlineQueues.keys())) {
        const k = bucketKey.split("|")[1];
        if (!isKindEnabled(k)) state.inlineQueues.delete(bucketKey);
      }
      for (const bucketKey of Array.from(state.blockQueues.keys())) {
        const k = bucketKey.split("|")[1];
        if (!isKindEnabled(k)) state.blockQueues.delete(bucketKey);
      }
    }
  }

  let syncTranslationObserver = () => {};

  async function loadPrefs() {
    try {
      const t0 = Date.now();
      const res = await fetch("/gateway/ai-assist/prefs", { credentials: "same-origin" });
      if (!res.ok) return;
      const dateHdr = res.headers.get("Date");
      if (dateHdr) {
        const srvMs = Date.parse(dateHdr);
        const now = Date.now();
        if (Number.isFinite(srvMs)) {
          const halfRtt = Math.min(2000, Math.max(0, (now - t0) / 2));
          const diff = (srvMs + halfRtt) - now;
          window.__MGY_CLOCK_OFFSET_MS__ = Math.abs(diff) > 1500 ? Math.round(diff) : 0;
        }
      }
      const data = await res.json();
      const prevLang = effectiveTargetLang();
      applyStatusPayload(data);
      state.loaded = true;
      updateFooterButtonDot();
      const langChanged = prevLang !== effectiveTargetLang();
      restoreDisabledTranslations(langChanged);
      if (langChanged) resetAllArtifactViewTranslations();
      mountArtifactViewTranslateButtons();
      syncTranslationObserver();
      if (isDomTranslationActive()) {
        scheduleDomScan();
      }
      maybeKickTitleSync();
    } catch (_) {}
  }

  function applyStatusPayload(data) {
    if (!data || typeof data !== "object") return;
    state.status = data;
    if (data.prefs && typeof data.prefs === "object") {
      state.prefs = Object.assign({}, state.prefs, data.prefs);
    }
    state.resolvedLang = data.resolvedLang || state.resolvedLang;
    state.providers = Array.isArray(data.providers) ? data.providers : state.providers;
    state.usingCustomEngine = !!data.usingCustomEngine;
    state.hasCustomApiKey = !!data.hasCustomApiKey;
    state.maskedApiKey = data.maskedApiKey || "";
    state.savedKeySlots = (data.savedKeySlots && typeof data.savedKeySlots === "object") ? data.savedKeySlots : {};
    state.providerProfiles = (data.providerProfiles && typeof data.providerProfiles === "object") ? data.providerProfiles : {};
    state.nextPromptProviderProfiles = (data.nextPromptProviderProfiles && typeof data.nextPromptProviderProfiles === "object") ? data.nextPromptProviderProfiles : {};
    state.slotProfiles = (data.slotProfiles && typeof data.slotProfiles === "object") ? data.slotProfiles : {};
    state.modelName = data.modelName || data.modelId || "";
    state.nextPromptUsingCustomEngine = !!data.nextPromptUsingCustomEngine;
    state.nextPromptHasCustomApiKey = !!data.nextPromptHasCustomApiKey;
    state.nextPromptMaskedApiKey = data.nextPromptMaskedApiKey || "";
    state.nextPromptModelName = data.nextPromptModelName || data.nextPromptModelId || "";
  }

  let lastTitleKickAt = 0;
  let lastSeenCascadeId = "";
  let newConvoKickTimers = [];

  function maybeKickTitleSync(force) {
    if (!state.prefs.titleTranslateEnabled) return;
    const now = Date.now();
    if (!force && now - lastTitleKickAt < 18000) return;
    lastTitleKickAt = now;
    // Desktop Web receives updates via gRPC-Web / StreamAgentStateUpdates instead of polling
    // GetAllCascadeTrajectories JSON; trigger the gateway RPC directly so gateway.title_auto
    // picks up newly created Desktop conversations promptly.
    fetch("/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories", {
      method: "POST",
      credentials: "same-origin",
      headers: {
        "Content-Type": "application/json",
        "Connect-Protocol-Version": "1"
      },
      body: "{}"
    }).catch(() => {});
  }

  function checkCascadeNavigationForTitleSync() {
    const cid = getActiveCascadeId();
    if (!cid || cid === lastSeenCascadeId) return;
    lastSeenCascadeId = cid;
    newConvoKickTimers.forEach((t) => clearTimeout(t));
    newConvoKickTimers = [];
    if (!state.prefs.titleTranslateEnabled) return;
    // Antigravity generates the initial English title a few seconds after the first message;
    // kick title sync shortly after entering a conversation so new titles translate promptly.
    newConvoKickTimers.push(setTimeout(() => maybeKickTitleSync(true), 4500));
    newConvoKickTimers.push(setTimeout(() => maybeKickTitleSync(true), 14000));
  }

  async function callTranslateAPI(sourceModule, kind, items, force, signal) {
    const lang = effectiveTargetLang();
    if (!items || !items.length) return {};
    const payload = {
      client: "desktop",
      sourceModule: sourceModule,
      cascadeId: getActiveCascadeId(),
      targetLang: lang,
      force: !!force,
      items: items.map((it) => ({ id: it.id, kind: kind, text: it.text }))
    };
    const fetchOpts = {
      method: "POST",
      credentials: "same-origin",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(payload)
    };
    if (signal) fetchOpts.signal = signal;
    const res = await fetch("/gateway/ai-assist/translate", fetchOpts);
    if (!res.ok) throw new Error("HTTP " + res.status);
    const data = await res.json();
    return (data && data.translations) ? data.translations : {};
  }

  function applyTranslatedTextNode(node, orig, tr, kind) {
    if (!node || !node.isConnected) return;
    if (kind && !isKindEnabled(kind)) return;
    const raw = node.nodeValue || "";
    const leading = raw.match(/^\s*/)[0] || "";
    const trailing = raw.match(/\s*$/)[0] || "";
    const finalVal = leading + tr + trailing;
    const prevRec = state.textOrigMap.get(node);
    const parent = node.parentElement;
    const hadTitle = prevRec ? prevRec.hadTitle : !!(parent && (parent.hasAttribute("data-mgy-tip") || parent.hasAttribute("title")));
    const prevTitle = prevRec ? prevRec.prevTitle : (parent ? (parent.getAttribute("data-mgy-tip") || parent.getAttribute("title") || "") : "");
    const origRaw = prevRec ? prevRec.origRaw : raw;
    state.textOrigMap.set(node, {
      orig: orig,
      origRaw: origRaw,
      tr: finalVal,
      kind: kind || (prevRec && prevRec.kind) || "prose",
      hadTitle: hadTitle,
      prevTitle: prevTitle
    });
    state.translatedTextNodes.add(node);
    if (node.nodeValue !== finalVal) {
      node.nodeValue = finalVal;
    }
  }

  const BLOCK_CHILD_SELECTOR = "p, div, ul, ol, li, pre, blockquote, table, thead, tbody, tr, h1, h2, h3, h4, h5, h6, hr, section, article, form, button";
  const RE_PLACEHOLDER_TOKEN = /\[\[MGY_(\d+)\]\]/g;
  const RE_PLACEHOLDER_SPLIT = /(\[\[MGY_\d+\]\])/g;

  function applyTranslatedProseBlock(entry, tr) {
    const blk = entry && entry.blk;
    if (!blk || !blk.isConnected || !isKindEnabled(entry.kind)) return false;
    if (!entry.origNodes || !entry.origNodes.length) return false;
    // Ensure React has not already replaced children while request was in flight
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

    const hadTitle = blk.hasAttribute("data-mgy-tip") || blk.hasAttribute("title");
    const prevTitle = blk.getAttribute("data-mgy-tip") || blk.getAttribute("title") || "";
    const origPlainText = (blk.textContent || "").trim();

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

    while (blk.firstChild) blk.removeChild(blk.firstChild);
    blk.appendChild(frag);
    state.blockOrigMap.set(blk, {
      origNodes: entry.origNodes,
      origSerialized: entry.origSerialized,
      tr: tr,
      kind: entry.kind,
      sourceModule: entry.sourceModule,
      hadTitle: hadTitle,
      prevTitle: prevTitle,
      origPlainText: origPlainText,
      appliedTextContent: blk.textContent
    });
    state.translatedBlocks.add(blk);
    return true;
  }

  function queueProseBlock(blk, sourceModule, kind) {
    if (!blk || !blk.isConnected || isInsideProtectedTag(blk)) return;
    if (!isKindEnabled(kind)) return;
    if (blk.classList && (blk.classList.contains("sr-only") || blk.getAttribute("aria-hidden") === "true")) return;

    const prevRec = state.blockOrigMap.get(blk);
    if (prevRec && blk.textContent === prevRec.appliedTextContent) {
      return; // Already showing our placeholder-rehydrated translation
    }

    // If block wraps nested block children (e.g. <li><p>...</p><ul>...</ul></li>):
    // skip <li> wrapping <p> (child <p> is scanned directly); otherwise only scan direct non-block text nodes.
    if (blk.querySelector && blk.querySelector(BLOCK_CHILD_SELECTOR)) {
      if (blk.tagName === "LI" && blk.querySelector("p")) return;
      for (let i = 0; i < blk.childNodes.length; i++) {
        const ch = blk.childNodes[i];
        if (ch.nodeType === 3 && ch.nodeValue && ch.nodeValue.trim()) {
          queueInlineTextNode(ch, sourceModule, kind);
        }
      }
      return;
    }

    const origNodes = Array.from(blk.childNodes);
    const inlineNodes = [];
    let serialized = "";
    let directText = "";
    for (let i = 0; i < origNodes.length; i++) {
      const ch = origNodes[i];
      if (ch.nodeType === 3) {
        const v = ch.nodeValue || "";
        serialized += v;
        directText += v;
      } else if (ch.nodeType === 1) {
        if (ch.getAttribute && ch.getAttribute("data-mgy-ai-ui") === "1") return;
        serialized += "[[MGY_" + inlineNodes.length + "]]";
        inlineNodes.push(ch);
      }
    }

    // Pure text block with no inline elements -> simple fast path
    if (inlineNodes.length === 0) {
      collectLeafTextNodes(blk).forEach((tn) => queueInlineTextNode(tn, sourceModule, kind));
      return;
    }

    const leading = serialized.match(/^\s*/)[0] || "";
    const trailing = serialized.match(/\s*$/)[0] || "";
    const serializedTrimmed = serialized.trim();
    const lang = effectiveTargetLang();

    // If there is no translatable prose outside inline nodes (e.g. <p><strong>Heading</strong></p>),
    // fall back to leaf text nodes (which still skips <code>/<kbd> via isInsideProtectedTag).
    if (!directText.trim() || !needsTranslation(serializedTrimmed, lang)) {
      collectLeafTextNodes(blk).forEach((tn) => queueInlineTextNode(tn, sourceModule, kind));
      return;
    }

    const entry = {
      blk: blk,
      origNodes: origNodes,
      inlineNodes: inlineNodes,
      origSerialized: serializedTrimmed,
      leading: leading,
      trailing: trailing,
      sourceModule: sourceModule,
      kind: kind
    };

    const ck = getCacheKey(kind, lang, serializedTrimmed);
    if (state.cache.has(ck)) {
      applyTranslatedProseBlock(entry, state.cache.get(ck));
      return;
    }
    const failUntil = state.failedUntil.get(ck) || 0;
    if (Date.now() < failUntil) return;

    const bucketKey = sourceModule + "|" + kind;
    let bucket = state.blockQueues.get(bucketKey);
    if (!bucket) {
      bucket = new Map();
      state.blockQueues.set(bucketKey, bucket);
    }
    let set = bucket.get(serializedTrimmed);
    if (!set) {
      set = new Set();
      bucket.set(serializedTrimmed, set);
    }
    set.add(entry);

    if (!state.inlineTimer) {
      state.inlineTimer = setTimeout(flushInlineQueues, 140);
    }
  }

  const LOCAL_FILE_VERB_RE = /^(Reading|Read|Editing|Edited|Writing|Wrote|Creating|Created|Deleting|Deleted|Viewing|Viewed|Listing|Listed|Searching|Searched|Analyzing|Analyzed|Checking|Checked)\s+([^\s]+(?:\.[a-zA-Z0-9_-]{1,12}|\/[^\s]*))$/;
  const LOCAL_VERB_MAPS = {
    "zh": {
      Reading: "正在读取", Read: "已读取", Editing: "正在编辑", Edited: "已编辑",
      Writing: "正在写入", Wrote: "已写入", Creating: "正在创建", Created: "已创建",
      Deleting: "正在删除", Deleted: "已删除", Viewing: "正在查看", Viewed: "已查看",
      Listing: "正在列出", Listed: "已列出", Searching: "正在搜索", Searched: "已搜索",
      Analyzing: "正在分析", Analyzed: "已分析", Checking: "正在检查", Checked: "已检查",
      "Running command": "正在运行命令", "Exploring": "正在探索", "Explored": "已探索",
      "Working": "工作中", "Thinking": "思考中", "Compacting": "压缩中"
    },
    "zh-hant": {
      Reading: "正在讀取", Read: "已讀取", Editing: "正在編輯", Edited: "已編輯",
      Writing: "正在寫入", Wrote: "已寫入", Creating: "正在建立", Created: "已建立",
      Deleting: "正在刪除", Deleted: "已刪除", Viewing: "正在檢視", Viewed: "已檢視",
      Listing: "正在列出", Listed: "已列出", Searching: "正在搜尋", Searched: "已搜尋",
      Analyzing: "正在分析", Analyzed: "已分析", Checking: "正在檢查", Checked: "已檢查",
      "Running command": "正在執行指令", "Exploring": "正在探索", "Explored": "已探索",
      "Working": "工作中", "Thinking": "思考中", "Compacting": "壓縮中"
    },
    "ja": {
      Reading: "読み込み中", Read: "読み込み済み", Editing: "編集中", Edited: "編集済み",
      Writing: "書き込み中", Wrote: "書き込み済み", Creating: "作成中", Created: "作成済み",
      Deleting: "削除中", Deleted: "削除済み", Viewing: "表示中", Viewed: "表示済み",
      Listing: "一覧表示中", Listed: "一覧表示済み", Searching: "検索中", Searched: "検索済み",
      Analyzing: "分析中", Analyzed: "分析済み", Checking: "確認中", Checked: "確認済み",
      "Running command": "コマンドを実行中", "Exploring": "探索中", "Explored": "探索済み",
      "Working": "作業中", "Thinking": "思考中", "Compacting": "圧縮中"
    },
    "tr": {
      Reading: "Okunuyor", Read: "Okundu", Editing: "Düzenleniyor", Edited: "Düzenlendi",
      Writing: "Yazılıyor", Wrote: "Yazıldı", Creating: "Oluşturuluyor", Created: "Oluşturuldu",
      Deleting: "Siliniyor", Deleted: "Silindi", Viewing: "Görüntüleniyor", Viewed: "Görüntülendi",
      Listing: "Listeleniyor", Listed: "Listelendi", Searching: "Aranıyor", Searched: "Arandı",
      Analyzing: "İnceleniyor", Analyzed: "İncelendi", Checking: "Kontrol ediliyor", Checked: "Kontrol edildi",
      "Running command": "Komut çalıştırılıyor", "Exploring": "Keşfediliyor", "Explored": "Keşfedildi",
      "Working": "Çalışıyor", "Thinking": "Düşünüyor", "Compacting": "Sıkıştırılıyor"
    },
    "ko": {
      Reading: "읽는 중", Read: "읽음", Editing: "편집 중", Edited: "편집됨",
      Writing: "작성 중", Wrote: "작성됨", Creating: "생성 중", Created: "생성됨",
      Deleting: "삭제 중", Deleted: "삭제됨", Viewing: "보는 중", Viewed: "확인됨",
      Listing: "목록 조회 중", Listed: "목록 조회됨", Searching: "검색 중", Searched: "검색됨",
      Analyzing: "분석 중", Analyzed: "분석됨", Checking: "확인 중", Checked: "확인됨",
      "Running command": "명령 실행 중", "Exploring": "탐색 중", "Explored": "탐색 완료",
      "Working": "작업 중", "Thinking": "생각 중", "Compacting": "압축 중"
    }
  };

  function tryLocalToolLabelTranslate(raw, targetLang) {
    const t = String(raw || "").trim();
    if (!t) return null;
    const lowerLang = String(targetLang || "").toLowerCase();
    const mapKey = lowerLang.startsWith("zh-hant") || lowerLang.startsWith("zh-tw") || lowerLang.startsWith("zh-hk")
      ? "zh-hant"
      : (lowerLang.startsWith("zh") ? "zh" : (lowerLang.startsWith("ja") ? "ja" : (lowerLang.startsWith("tr") ? "tr" : (lowerLang.startsWith("ko") ? "ko" : ""))));
    if (!mapKey) return null;
    const dict = LOCAL_VERB_MAPS[mapKey];
    if (dict[t]) return dict[t];
    const m = LOCAL_FILE_VERB_RE.exec(t);
    if (m && dict[m[1]]) {
      return mapKey === "ja" ? (m[2] + " を" + dict[m[1]]) : (dict[m[1]] + " " + m[2]);
    }
    return null;
  }

  function isElementNearViewport(el) {
    if (!el || !el.isConnected || document.visibilityState !== "visible") return false;
    const rect = el.getBoundingClientRect();
    if (rect.width === 0 && rect.height === 0) return false;
    const vh = window.innerHeight || document.documentElement.clientHeight || 900;
    return rect.bottom >= -140 && rect.top <= vh + 140;
  }

  const RE_TRAILING_ELAPSED = /(\s*·\s*\d+(?:m\s*\d+s|s))$/i;

  function queueInlineTextNode(textNode, sourceModule, kind) {
    if (!textNode || textNode.nodeType !== 3 || !textNode.isConnected) return;
    if (isInsideProtectedTag(textNode)) return;
    const parent = textNode.parentElement;
    if (parent && (parent.classList.contains("sr-only") || parent.getAttribute("aria-hidden") === "true")) return;
    // Wait for Antigravity's ~250ms slot-transition animation ([data-slot]) to settle into the full text node
    if (parent && parent.closest && parent.closest("[data-slot]")) {
      if (!state.slotRetryTimer) {
        state.slotRetryTimer = setTimeout(() => {
          state.slotRetryTimer = null;
          scheduleDomScan();
        }, 280);
      }
      return;
    }

    const raw = textNode.nodeValue || "";
    const rawTrimmed = raw.trim();
    if (!rawTrimmed) return;

    const prev = state.textOrigMap.get(textNode);
    if (prev && raw === prev.tr) {
      return; // Already showing our translation
    }

    let trimmed = rawTrimmed;
    let timerSuffix = "";
    if (kind === "focus" || kind === "tool_title") {
      const mElapsed = RE_TRAILING_ELAPSED.exec(rawTrimmed);
      if (mElapsed && mElapsed.index > 0) {
        trimmed = rawTrimmed.slice(0, mElapsed.index).trim();
        timerSuffix = mElapsed[1];
      }
    }

    const lang = effectiveTargetLang();
    if (!needsTranslation(trimmed, lang)) return;

    // 0ms / 0-token local translation for standard file-verb labels (e.g. "Reading foo.png", "Editing triad.css")
    if (kind === "tool_title" || kind === "focus") {
      const localTr = tryLocalToolLabelTranslate(trimmed, lang);
      if (localTr) {
        applyTranslatedTextNode(textNode, rawTrimmed, localTr + timerSuffix, kind);
        return;
      }
    }

    const ck = getCacheKey(kind, lang, trimmed);
    if (state.cache.has(ck)) {
      applyTranslatedTextNode(textNode, rawTrimmed, state.cache.get(ck) + timerSuffix, kind);
      return;
    }
    const failUntil = state.failedUntil.get(ck) || 0;
    if (Date.now() < failUntil) return;

    const bucketKey = sourceModule + "|" + kind;
    let bucket = state.inlineQueues.get(bucketKey);
    if (!bucket) {
      bucket = new Map();
      state.inlineQueues.set(bucketKey, bucket);
    }
    let set = bucket.get(trimmed);
    if (!set) {
      set = new Set();
      bucket.set(trimmed, set);
    }
    set.add({ node: textNode, rawTrimmed: rawTrimmed, timerSuffix: timerSuffix, kind: kind });

    if (!state.inlineTimer) {
      state.inlineTimer = setTimeout(flushInlineQueues, 140);
    }
  }

  function flushInlineQueues() {
    state.inlineTimer = null;
    if (!state.loaded) return;
    const lang = effectiveTargetLang();
    if (!lang) {
      state.inlineQueues.clear();
      state.blockQueues.clear();
      return;
    }

    const textBuckets = Array.from(state.inlineQueues.entries());
    const blockBuckets = Array.from(state.blockQueues.entries());
    state.inlineQueues.clear();
    state.blockQueues.clear();

    const allBucketKeys = new Set();
    textBuckets.forEach(([k]) => allBucketKeys.add(k));
    blockBuckets.forEach(([k]) => allBucketKeys.add(k));
    const textBucketMap = new Map(textBuckets);
    const blockBucketMap = new Map(blockBuckets);

    for (const bucketKey of allBucketKeys) {
      const parts = bucketKey.split("|");
      const sourceModule = parts[0];
      const kind = parts[1];
      if (!isKindEnabled(kind)) continue;

      const batchItems = [];
      const nodesById = new Map();
      const blocksById = new Map();
      let idx = 0;

      const textMap = textBucketMap.get(bucketKey);
      if (textMap) {
        for (const [orig, entrySet] of textMap.entries()) {
          const liveEntries = Array.from(entrySet).filter((e) => e && e.node && e.node.isConnected);
          if (!liveEntries.length) continue;
          const ck = getCacheKey(kind, lang, orig);
          if (state.cache.has(ck)) {
            const cached = state.cache.get(ck);
            liveEntries.forEach((e) => applyTranslatedTextNode(e.node, e.rawTrimmed, cached + (e.timerSuffix || ""), kind));
            continue;
          }
          if (state.inFlight.has(ck)) continue;
          state.inFlight.add(ck);
          const id = "i" + (idx++);
          batchItems.push({ id: id, text: orig, ck: ck });
          nodesById.set(id, { orig: orig, ck: ck, entries: liveEntries });
          if (batchItems.length >= 16) break;
        }
      }

      const blockMap = blockBucketMap.get(bucketKey);
      if (blockMap && batchItems.length < 16) {
        for (const [origSer, entrySet] of blockMap.entries()) {
          const liveBlocks = Array.from(entrySet).filter((e) => e && e.blk && e.blk.isConnected);
          if (!liveBlocks.length) continue;
          const ck = getCacheKey(kind, lang, origSer);
          if (state.cache.has(ck)) {
            const cached = state.cache.get(ck);
            liveBlocks.forEach((e) => applyTranslatedProseBlock(e, cached));
            continue;
          }
          if (state.inFlight.has(ck)) continue;
          state.inFlight.add(ck);
          const id = "b" + (idx++);
          batchItems.push({ id: id, text: origSer, ck: ck });
          blocksById.set(id, { orig: origSer, ck: ck, entries: liveBlocks });
          if (batchItems.length >= 16) break;
        }
      }

      if (!batchItems.length) continue;

      callTranslateAPI(sourceModule, kind, batchItems, false)
        .then((translations) => {
          const stillActive = isKindEnabled(kind) && effectiveTargetLang() === lang;
          for (const it of batchItems) {
            state.inFlight.delete(it.ck);
            const tr = translations && translations[it.id];
            if (tr && tr.trim()) {
              const cleanTr = tr.trim();
              setCache(it.ck, cleanTr);
              if (!stillActive) continue;
              const info = nodesById.get(it.id);
              if (info) {
                info.entries.forEach((e) => {
                  const cur = (e.node.nodeValue || "").trim();
                  if (cur === e.rawTrimmed || cur.startsWith(info.orig)) {
                    const mCur = RE_TRAILING_ELAPSED.exec(cur);
                    const curSuffix = (mCur && mCur.index > 0) ? mCur[1] : (e.timerSuffix || "");
                    applyTranslatedTextNode(e.node, cur || e.rawTrimmed, cleanTr + curSuffix, kind);
                  }
                });
              }
              const bInfo = blocksById.get(it.id);
              if (bInfo) {
                bInfo.entries.forEach((e) => {
                  applyTranslatedProseBlock(e, cleanTr);
                });
              }
            } else {
              state.failedUntil.set(it.ck, Date.now() + 60000);
            }
          }
        })
        .catch(() => {
          for (const it of batchItems) {
            state.inFlight.delete(it.ck);
            state.failedUntil.set(it.ck, Date.now() + 30000);
          }
        });
    }
  }

  function collectLeafTextNodes(rootEl) {
    const out = [];
    if (!rootEl) return out;
    const walker = document.createTreeWalker(rootEl, NodeFilter.SHOW_TEXT);
    let n;
    while ((n = walker.nextNode())) {
      if (n.nodeValue && n.nodeValue.trim()) {
        out.push(n);
      }
    }
    return out;
  }

  function findThinkingPanel(triggerBtn) {
    if (!triggerBtn || triggerBtn.getAttribute("aria-expanded") !== "true") return null;
    // j4 renders trigger button and content region inside the same wrapper div
    let wrapper = triggerBtn.parentElement;
    for (let depth = 0; depth < 3 && wrapper; depth++) {
      const panel = wrapper.querySelector(".cursor-edit, .border-l.border-border");
      if (panel && !triggerBtn.contains(panel)) return panel;
      wrapper = wrapper.parentElement;
    }
    return null;
  }

  function extractThoughtParagraphs(sourceRoot) {
    if (!sourceRoot) return [];
    const blocks = sourceRoot.querySelectorAll("p, li, h1, h2, h3, h4, blockquote");
    const out = [];
    if (blocks.length > 0) {
      blocks.forEach((el) => {
        if (el.closest("pre")) return;
        // Skip parent block if it wraps child blocks we already collect
        if (el.tagName === "LI" && el.querySelector("p")) return;
        const txt = (el.textContent || "").trim();
        if (txt) out.push(txt);
      });
    }
    if (out.length === 0) {
      const raw = (sourceRoot.textContent || "").trim();
      if (raw) {
        raw.split(/\n{2,}/).forEach((p) => {
          const t = p.trim();
          if (t) out.push(t);
        });
      }
    }
    return out;
  }

  function ensureThoughtUI(panelEl, autoAllowed, isStreaming) {
    if (!panelEl || !panelEl.isConnected) return;
    const sourceRoot = panelEl.firstElementChild;
    if (!sourceRoot || sourceRoot.getAttribute("data-mgy-ai-ui") === "1") return;

    // Remove any legacy pill bar if present
    const oldBar = panelEl.querySelector(':scope > [data-mgy-thought-bar="1"]');
    if (oldBar) oldBar.remove();

    const lang = effectiveTargetLang();
    const paragraphs = extractThoughtParagraphs(sourceRoot);
    if (!paragraphs.length) return;
    const hasForeign = paragraphs.some((p) => needsTranslation(p, lang));
    if (!hasForeign) return;

    let st = state.thoughtStates.get(panelEl);
    if (!st) {
      st = {
        origSig: "",
        showingTr: false,
        inFlightSet: new Set(),
        sealedTimer: null,
        tailTimer: null,
        userToggledOriginal: false
      };
      state.thoughtStates.set(panelEl, st);
    }
    state.thoughtPanels.add(panelEl);

    let trBody = panelEl.querySelector(':scope > [data-mgy-thought-body="1"]');
    if (!trBody) {
      trBody = document.createElement("div");
      trBody.setAttribute("data-mgy-thought-body", "1");
      trBody.setAttribute("data-mgy-ai-ui", "1");
      trBody.style.cssText = "display:none;font-family:inherit;font-size:var(--text-compact, calc(0.8125rem * var(--app-font-scale, 1)));line-height:1.65;white-space:pre-wrap;word-break:break-word;cursor:text;";
      // Silent double-click peek to toggle original/translated without cluttering UI with hover popups
      const togglePeek = (ev) => {
        const curLang = effectiveTargetLang();
        const curParas = extractThoughtParagraphs(sourceRoot);
        if (!st.showingTr && !curParas.some((p) => state.cache.has(getCacheKey("thought", curLang, p)))) return;
        ev.stopPropagation();
        st.userToggledOriginal = !st.userToggledOriginal;
        st.showingTr = !st.userToggledOriginal;
        renderThoughtView(panelEl, sourceRoot, st, trBody);
      };
      trBody.addEventListener("dblclick", togglePeek);
      sourceRoot.addEventListener("dblclick", togglePeek);
      panelEl.appendChild(trBody);
    }

    const sig = lang + "::" + paragraphs.join("\n\n");
    const changed = sig !== st.origSig;
    if (changed) {
      st.origSig = sig;
    }

    // Progressive in-place render: as soon as any paragraph is cached, display seamlessly without buttons
    const hasAnyCached = paragraphs.some((p) => needsTranslation(p, lang) && state.cache.has(getCacheKey("thought", lang, p)));
    if (hasAnyCached && autoAllowed && !st.userToggledOriginal) {
      st.showingTr = true;
      renderThoughtView(panelEl, sourceRoot, st, trBody);
    }

    if (!autoAllowed || st.userToggledOriginal) {
      renderThoughtView(panelEl, sourceRoot, st, trBody);
      return;
    }

    // Split into sealed (completed) paragraphs vs actively-streaming tail paragraph
    const sealedEnd = (isStreaming && paragraphs.length > 1) ? paragraphs.length - 1 : (isStreaming ? 0 : paragraphs.length);
    const uncachedSealed = [];
    for (let i = 0; i < sealedEnd; i++) {
      const p = paragraphs[i];
      if (!needsTranslation(p, lang)) continue;
      const ck = getCacheKey("thought", lang, p);
      if (!state.cache.has(ck) && !st.inFlightSet.has(ck) && Date.now() >= (state.failedUntil.get(ck) || 0)) {
        uncachedSealed.push({ idx: i, text: p, ck: ck });
      }
    }

    // 1. Sealed / finished paragraphs translate IMMEDIATELY (~80ms)
    if (uncachedSealed.length > 0 && !st.sealedTimer) {
      st.sealedTimer = setTimeout(() => {
        st.sealedTimer = null;
        if (panelEl.isConnected && document.visibilityState === "visible" && !st.userToggledOriginal) {
          triggerThoughtParagraphBatch(panelEl, sourceRoot, st, trBody, uncachedSealed, "desktop.thought_expand");
        }
      }, 80);
    }

    // 2. Actively-streaming tail paragraph translates on a steady throttle (~950ms) so continuous token
    //    streaming never starves translation indefinitely while avoiding per-token API churn.
    if (isStreaming && paragraphs.length > 0) {
      const tailIdx = paragraphs.length - 1;
      const tailText = paragraphs[tailIdx];
      if (tailText.length >= 24 && needsTranslation(tailText, lang)) {
        const tailCk = getCacheKey("thought", lang, tailText);
        if (!state.cache.has(tailCk) && !st.inFlightSet.has(tailCk) && Date.now() >= (state.failedUntil.get(tailCk) || 0)) {
          if (!st.tailTimer) {
            st.tailTimer = setTimeout(() => {
              st.tailTimer = null;
              if (!panelEl.isConnected || document.visibilityState !== "visible" || st.userToggledOriginal) return;
              const latestParas = extractThoughtParagraphs(sourceRoot);
              if (!latestParas.length) return;
              const latestIdx = latestParas.length - 1;
              const latestText = latestParas[latestIdx];
              if (!needsTranslation(latestText, lang)) return;
              const latestCk = getCacheKey("thought", lang, latestText);
              if (state.cache.has(latestCk) || st.inFlightSet.has(latestCk)) return;
              triggerThoughtParagraphBatch(panelEl, sourceRoot, st, trBody, [{ idx: latestIdx, text: latestText, ck: latestCk }], "desktop.thought_expand");
            }, 950);
          }
        }
      }
    }
  }

  function renderThoughtView(panelEl, sourceRoot, st, trBody) {
    if (!panelEl || !sourceRoot || !trBody) return;
    const lang = effectiveTargetLang();
    const paragraphs = extractThoughtParagraphs(sourceRoot);
    const hasAnyCached = paragraphs.some((p) => needsTranslation(p, lang) && state.cache.has(getCacheKey("thought", lang, p)));

    if (st.showingTr && hasAnyCached && !st.userToggledOriginal) {
      trBody.textContent = "";
      paragraphs.forEach((p, i) => {
        const ck = getCacheKey("thought", lang, p);
        const tr = state.cache.get(ck) || p;
        const pEl = document.createElement("p");
        pEl.style.cssText = i === paragraphs.length - 1 ? "margin:0;" : "margin:0 0 8px 0;";
        pEl.textContent = tr;
        trBody.appendChild(pEl);
      });
      sourceRoot.style.display = "none";
      trBody.style.display = "block";
    } else {
      sourceRoot.style.display = "";
      trBody.style.display = "none";
    }
  }

  async function triggerThoughtParagraphBatch(panelEl, sourceRoot, st, trBody, entries, sourceModule) {
    if (!entries || !entries.length) return;
    const items = [];
    const ckById = new Map();
    entries.forEach((e, i) => {
      if (state.cache.has(e.ck) || st.inFlightSet.has(e.ck)) return;
      st.inFlightSet.add(e.ck);
      const id = "p" + i;
      items.push({ id: id, text: e.text });
      ckById.set(id, e.ck);
    });
    if (!items.length) return;

    try {
      for (let off = 0; off < items.length; off += 16) {
        const chunk = items.slice(off, off + 16);
        const translations = await callTranslateAPI(sourceModule, "thought", chunk, false);
        for (const it of chunk) {
          const ck = ckById.get(it.id);
          const tr = translations && translations[it.id];
          if (tr && tr.trim()) {
            setCache(ck, tr.trim());
          } else {
            state.failedUntil.set(ck, Date.now() + 45000);
          }
        }
      }
      if (!st.userToggledOriginal && isKindEnabled("thought")) {
        st.showingTr = true;
      }
    } catch (_) {
      for (const it of items) {
        state.failedUntil.set(ckById.get(it.id), Date.now() + 30000);
      }
    } finally {
      for (const it of items) {
        st.inFlightSet.delete(ckById.get(it.id));
      }
      if (panelEl.isConnected) {
        renderThoughtView(panelEl, sourceRoot, st, trBody);
      }
    }
  }

  let scanScheduled = false;
  let scanTimer = null;
  let lastScanAt = 0;
  let domScanGen = 0;

  function yieldToMain() {
    if (typeof window !== "undefined" && "scheduler" in window && window.scheduler && typeof window.scheduler.yield === "function") {
      return window.scheduler.yield();
    }
    return new Promise((resolve) => setTimeout(resolve, 0));
  }

  function scheduleDomScan() {
    if (!isDomTranslationActive()) return;
    if (scanScheduled || scanTimer) return;
    const elapsed = Date.now() - lastScanAt;
    if (elapsed < 220) {
      scanTimer = setTimeout(() => {
        scanTimer = null;
        scheduleDomScan();
      }, 220 - elapsed);
      return;
    }
    scanScheduled = true;
    requestAnimationFrame(() => {
      scanScheduled = false;
      lastScanAt = Date.now();
      runDomScan();
    });
  }

  async function runDomScan() {
    if (!isDomTranslationActive()) return;
    if (document.visibilityState !== "visible") return;
    const lang = effectiveTargetLang();
    if (!lang) return;
    const myGen = ++domScanGen;
    const nowPerf = () => (typeof performance !== "undefined" && typeof performance.now === "function") ? performance.now() : Date.now();
    const scanStart = nowPerf();

    const userRecentlyActive = (Date.now() - state.lastUserActivityAt) < 120000;
    const vh = window.innerHeight || document.documentElement.clientHeight || 900;
    const nearView = (el) => {
      if (!el || !el.isConnected) return false;
      const rect = el.getBoundingClientRect();
      if (rect.width === 0 && rect.height === 0) return false;
      return rect.bottom >= -140 && rect.top <= vh + 140;
    };

    // Phase 1 (READ-ONLY): collect all near-viewport candidates before any DOM writes to avoid layout thrashing
    const inlineTasks = [];
    const proseBlockTasks = [];
    const thoughtTasks = [];
    const seenInlineNodes = new Set();
    const seenProseBlocks = new Set();
    const seenThoughtPanels = new Set();
    const seenCollapsibles = new Set();

    const addInlineTask = (tn, mod, kind) => {
      if (!tn || seenInlineNodes.has(tn)) return;
      seenInlineNodes.add(tn);
      inlineTasks.push([tn, mod, kind]);
    };
    const addProseBlockTask = (blk, mod, kind) => {
      if (!blk || seenProseBlocks.has(blk)) return;
      seenProseBlocks.add(blk);
      proseBlockTasks.push([blk, mod, kind]);
    };

    if (state.prefs.focusTranslateEnabled || state.prefs.stepDetailTranslateEnabled) {
      document.querySelectorAll('[data-testid="agent-loading"], [data-testid="ephemeral-tool-status"], [data-testid="side-question-tool-status"], [data-testid="side-question-waiting-status"]').forEach((bar) => {
        if (!nearView(bar)) return;
        collectLeafTextNodes(bar).forEach((tn) => {
          addInlineTask(tn, "desktop.focus_live", "focus");
        });
      });
    }

    const containers = document.querySelectorAll("[data-step-rows]");
    const agentResponses = document.querySelectorAll('[data-testid="agent-response"]');
    // T2-006: titleTranslateEnabled ONLY governs background new conversation titles, never DOM content scanning
    const anyContentOn = !!(state.prefs.stepDetailTranslateEnabled || state.prefs.focusTranslateEnabled || state.prefs.stepPlanTranslateEnabled);

    const scanCollapsibleHeaders = (root) => {
      if (!(state.prefs.stepDetailTranslateEnabled || state.prefs.focusTranslateEnabled)) return;
      root.querySelectorAll('[data-testid="tool-group-collapsible"], [data-testid="worked-for-collapsible"], [data-testid="progress-updates-collapsible"], [data-testid="subagent-group-collapsible"]').forEach((btn) => {
        if (seenCollapsibles.has(btn) || !nearView(btn)) return;
        seenCollapsibles.add(btn);
        collectLeafTextNodes(btn).forEach((tn) => {
          if (tn.parentElement && tn.parentElement.closest('[data-testid="tool-group-elapsed"]')) return;
          addInlineTask(tn, "desktop.tool_group", "tool_title");
        });
      });
    };

    const scanThinkingTriggers = (root) => {
      root.querySelectorAll('[data-testid="thinking-collapsible-trigger"]').forEach((btn) => {
        if (btn.getAttribute("aria-expanded") === "true") {
          const panel = findThinkingPanel(btn);
          if (panel && !seenThoughtPanels.has(panel)) {
            seenThoughtPanels.add(panel);
            const userClicked = state.userExpandedTriggers.has(btn);
            const inView = nearView(panel);
            const trigTxt = (btn.textContent || "").trim();
            const isStreaming = /思考中|思考\s*\d|Thinking/i.test(trigTxt);
            const autoAllowed = !!state.prefs.stepDetailTranslateEnabled && (userClicked || (inView && userRecentlyActive));
            thoughtTasks.push([panel, autoAllowed, isStreaming]);
          }
        }
      });
    };

    containers.forEach((root) => {
      if (state.prefs.stepPlanTranslateEnabled) {
        root.querySelectorAll('[data-testid="step-plan-item"]').forEach((li) => {
          if (!nearView(li)) return;
          collectLeafTextNodes(li).forEach((tn) => {
            addInlineTask(tn, "desktop.step_plan", "step_plan");
          });
        });
      }

      scanCollapsibleHeaders(root);
      if (state.prefs.stepDetailTranslateEnabled || state.prefs.focusTranslateEnabled) {
        root.querySelectorAll(":scope > div > .group.flex.w-full.min-w-0.items-center.min-h-8").forEach((row) => {
          if (!nearView(row)) return;
          collectLeafTextNodes(row).forEach((tn) => {
            if (tn.parentElement && tn.parentElement.closest('[data-testid="tool-group-elapsed"], [data-screenshot-volatile]')) return;
            addInlineTask(tn, "desktop.step_header", "tool_title");
          });
        });
      }

      scanThinkingTriggers(root);

      if (anyContentOn) {
        root.querySelectorAll('[data-testid="browser-subagent-step"], [data-testid="browser-subagent-thinking"], [data-testid="subagent-node"]').forEach((node) => {
          if (!nearView(node)) return;
          collectLeafTextNodes(node).forEach((tn) => {
            addInlineTask(tn, "desktop.subagent_step", "subagent");
          });
        });

        const allBubbles = Array.from(root.querySelectorAll('[data-testid="agent-message-bubble"]'));
        const turnHost = root.closest('[data-testid="agent-response"]') || root;
        const hasActiveTurnSpinner = !!turnHost.querySelector('[data-testid="agent-loading"], [data-testid="ephemeral-tool-status"], [data-testid="tool-group-elapsed"]');
        allBubbles.forEach((bubble, bIdx) => {
          if (!nearView(bubble)) return;
          const isActivelyStreamingTail = hasActiveTurnSpinner && bIdx === allBubbles.length - 1 && !bubble.nextElementSibling;
          if (isActivelyStreamingTail) return;
          bubble.querySelectorAll("p, li, h1, h2, h3, h4, blockquote, td, th").forEach((blk) => {
            if (blk.closest('pre, code, button, [data-testid="bubble-artifact-card"], [data-testid="artifact-card"]')) return;
            addProseBlockTask(blk, "desktop.agent_reply", "prose");
          });
        });
      }
    });

    // T2-007: Live Antigravity 2.37.0 completed turns collapse step rows under [data-testid="worked-for-collapsible"]
    // and render final assistant prose + [data-testid="system-message-row"] directly inside [data-testid="agent-response"].
    const PROSE_EXCLUDE_SEL = 'pre, code, button, [data-mgy-ai-ui="1"], [data-step-rows], [data-testid="user-message"], [data-testid="worked-for-collapsible"], [data-testid="tool-group-collapsible"], [data-testid="progress-updates-collapsible"], [data-testid="subagent-group-collapsible"], [data-testid="turn-cards-container"], [data-testid="cascade-system-message-toolbar"], [data-testid="bubble-artifact-card"], [data-testid="artifact-card"], [data-testid="thinking-collapsible-trigger"], [data-testid="system-message-row"], .cursor-edit, [data-mgy-thought-body="1"]';
    agentResponses.forEach((resp) => {
      if (!nearView(resp)) return;
      scanCollapsibleHeaders(resp);
      scanThinkingTriggers(resp);

      if (anyContentOn) {
        resp.querySelectorAll('[data-testid="system-message-row"]').forEach((sysRow) => {
          if (!nearView(sysRow)) return;
          collectLeafTextNodes(sysRow).forEach((tn) => {
            if (tn.parentElement && tn.parentElement.closest('button, kbd, [data-testid="tool-group-elapsed"], [data-testid="cascade-system-message-toolbar"]')) return;
            addInlineTask(tn, "desktop.system_message", "prose");
          });
        });

        const hasActiveTurnSpinner = !!resp.querySelector('[data-testid="agent-loading"], [data-testid="ephemeral-tool-status"], [data-testid="tool-group-elapsed"]');
        const proseCandidates = [];
        resp.querySelectorAll("p, li, h1, h2, h3, h4, blockquote, td, th").forEach((blk) => {
          if (blk.closest(PROSE_EXCLUDE_SEL)) return;
          // Exclude blocks belonging to an expanded thinking panel (handled lazily by ensureThoughtUI)
          const borderPanel = blk.closest(".border-l.border-border");
          if (borderPanel && seenThoughtPanels.has(borderPanel)) return;
          if (!nearView(blk)) return;
          proseCandidates.push(blk);
        });
        proseCandidates.forEach((blk, idx) => {
          if (hasActiveTurnSpinner && idx === proseCandidates.length - 1) return;
          addProseBlockTask(blk, "desktop.agent_reply", "prose");
        });
      }
    });

    // Artifact cards ([data-testid="artifact-card"]) live inside [data-testid="turn-cards-container"],
    // which is mounted as a sibling OUTSIDE [data-step-rows]. Scan globally and skip action buttons
    // (Proceed / Open / shortcut kbd) so artifact titles & summaries translate cleanly.
    if (anyContentOn) {
      document.querySelectorAll('[data-testid="bubble-artifact-card"], [data-testid="artifact-card"]').forEach((card) => {
        if (!nearView(card)) return;
        collectLeafTextNodes(card).forEach((tn) => {
          if (tn.parentElement && tn.parentElement.closest('button, kbd, [data-testid="artifact-card-split-button"], [data-testid="artifact-card-url-split-button"]')) return;
          addInlineTask(tn, "desktop.artifact_card", "artifact");
        });
      });
    }

    if (anyContentOn) {
      const ov = document.querySelector('[data-testid="overview-panel"], [data-testid="overview-panel-host"]');
      if (ov && nearView(ov)) {
        ov.querySelectorAll('[data-testid="subagent-node"], [data-testid="doc-row-title"], [data-testid="overview-goals-body"], [data-testid="artifact-row"], [data-testid="side-question-row"]').forEach((el) => {
          collectLeafTextNodes(el).forEach((tn) => {
            if (tn.parentElement && tn.parentElement.closest('[data-testid="side-question-row-delete"], button, kbd')) return;
            addInlineTask(tn, "desktop.overview", "title");
          });
        });
        ov.querySelectorAll('[data-testid="running-items-tasks"]').forEach((el) => {
          collectLeafTextNodes(el).forEach((tn) => {
            if (tn.parentElement && tn.parentElement.closest('[data-testid="background-task-command"]')) return;
            addInlineTask(tn, "desktop.overview_tasks", "task");
          });
        });
      }
    }

    // Phase 2 (WRITE): apply cached translations & queue uncached strings with 50ms total budget (Phase 1 + Phase 2) for INP responsiveness
    let deadline = scanStart + 50;
    const maybeYield = async () => {
      if (nowPerf() < deadline) return true;
      await yieldToMain();
      if (myGen !== domScanGen || !isDomTranslationActive() || document.visibilityState !== "visible") {
        return false;
      }
      deadline = nowPerf() + 50;
      return true;
    };

    for (let i = 0; i < proseBlockTasks.length; i++) {
      const task = proseBlockTasks[i];
      if (!task[0] || !task[0].isConnected) continue;
      queueProseBlock(task[0], task[1], task[2]);
      if (nowPerf() >= deadline) {
        if (!(await maybeYield())) return;
      }
    }
    for (let i = 0; i < inlineTasks.length; i++) {
      const task = inlineTasks[i];
      if (!task[0] || !task[0].isConnected) continue;
      queueInlineTextNode(task[0], task[1], task[2]);
      if (nowPerf() >= deadline) {
        if (!(await maybeYield())) return;
      }
    }
    for (let i = 0; i < thoughtTasks.length; i++) {
      const t = thoughtTasks[i];
      if (!t[0] || !t[0].isConnected) continue;
      ensureThoughtUI(t[0], t[1], t[2]);
      if (nowPerf() >= deadline) {
        if (!(await maybeYield())) return;
      }
    }
    if (state.prefs.slashCommandTranslateEnabled) {
      scanSlashCommandMenus(nearView);
    }
  }

  // ---- Slash Command / Skill / MCP Prompt Visual-Only Description Translation ----

  const SLASH_CMD_NAME_RE = /^\/?(?:mcp:[a-zA-Z0-9_.-]+:[a-zA-Z0-9_.:-]+|[a-zA-Z][a-zA-Z0-9_.-]{1,63})$/;
  const KNOWN_BUILTIN_SLASH_NAMES = new Set([
    "plan", "goal", "compact", "boost", "teamwork", "grill-me", "learn", "swarm",
    "schedule", "browser", "automation", "workflow", "btw", "plugin", "mcp"
  ]);
  const SLASH_CATALOG_TTL_MS = 2 * 60 * 1000;
  const SLASH_DESC_MAX_BATCH = 16;
  const SLASH_DESC_MAX_BATCH_CHARS = 6500;

  function normalizeSlashCmdName(raw) {
    return String(raw || "").trim().replace(/^\/+/, "").toLowerCase();
  }

  function normalizeSlashDesc(raw) {
    return String(raw || "").replace(/\s+/g, " ").trim();
  }

  function normalizeLangTagForCompare(raw) {
    return String(raw || "").trim().toLowerCase().replace(/_/g, "-");
  }

  function upsertSlashCatalogEntry(rawName, rawDesc, rawTranslated, trLang, expectedLang) {
    const key = normalizeSlashCmdName(rawName);
    const desc = normalizeSlashDesc(rawDesc);
    if (!key || !desc) return;
    state.slashCatalog.set(key, desc);
    const tr = normalizeSlashDesc(rawTranslated);
    const normTrLang = normalizeLangTagForCompare(trLang);
    const normExpLang = normalizeLangTagForCompare(expectedLang);
    if (tr && normTrLang && normExpLang && normTrLang === normExpLang) {
      setCache(getCacheKey("slash_desc", expectedLang, desc), tr);
    }
  }

  function ingestSlashPayload(data, expectedLang) {
    if (!data || typeof data !== "object") return;
    const cmds = Array.isArray(data.commands) ? data.commands : null;
    if (cmds) {
      for (let i = 0; i < cmds.length; i++) {
        const c = cmds[i];
        if (!c || typeof c !== "object") continue;
        const name = (c.info && c.info.name) || c.name || "";
        const desc = c.description || "";
        const tr = c.translatedDescription || "";
        const trLang = c.translatedLang || "";
        if (name && desc) upsertSlashCatalogEntry(name, desc, tr, trLang, expectedLang);
      }
    }
    const prompts = Array.isArray(data.prompts)
      ? data.prompts
      : (Array.isArray(data.mcpPrompts) ? data.mcpPrompts : (Array.isArray(data.items) ? data.items : null));
    if (prompts) {
      for (let i = 0; i < prompts.length; i++) {
        const pr = prompts[i];
        if (!pr || typeof pr !== "object") continue;
        const desc = pr.description || "";
        if (!desc) continue;
        const rawName = pr.name || pr.promptName || "";
        const srv = pr.serverName || pr.server || "";
        if (rawName) {
          upsertSlashCatalogEntry(rawName, desc, "", "", expectedLang);
          if (srv && !String(rawName).startsWith("mcp:")) {
            upsertSlashCatalogEntry("mcp:" + srv + ":" + rawName, desc, "", "", expectedLang);
          }
        }
      }
    }
  }

  let passiveSlashFetchInstalled = false;
  function installPassiveSlashFetchTap() {
    if (passiveSlashFetchInstalled || typeof window.fetch !== "function") return;
    passiveSlashFetchInstalled = true;
    const prevFetch = window.fetch;
    window.fetch = function (input, init) {
      const promise = prevFetch.apply(this, arguments);
      try {
        const rawUrl = typeof input === "string" ? input : (input && input.url ? input.url : "");
        if (rawUrl && (rawUrl.indexOf("/GetSlashCommands") !== -1 || rawUrl.indexOf("/ListMcpPrompts") !== -1)) {
          promise.then((resp) => {
            if (!resp || !resp.ok || typeof resp.clone !== "function") return;
            const ct = (resp.headers && resp.headers.get && resp.headers.get("content-type")) || "";
            if (ct.toLowerCase().indexOf("json") === -1) return;
            resp.clone().json().then((data) => {
              ingestSlashPayload(data, "");
              if (isKindEnabled("slash_desc")) scheduleDomScan();
            }).catch(() => {});
          }).catch(() => {});
        }
      } catch (_) {}
      return promise;
    };
  }

  function ensureSlashCatalog() {
    if (!isKindEnabled("slash_desc")) return;
    const lang = effectiveTargetLang();
    const now = Date.now();
    if (state.slashCatalogLoading) return;
    if (state.slashCatalogLoadedAt && state.slashCatalogLang === lang && (now - state.slashCatalogLoadedAt) < SLASH_CATALOG_TTL_MS) {
      return;
    }
    const url = lang
      ? "/gateway/slash-commands?targetLang=" + encodeURIComponent(lang)
      : "/gateway/slash-commands";
    state.slashCatalogLoading = fetch(url, { credentials: "same-origin" })
      .then((res) => (res.ok ? res.json() : null))
      .then((data) => {
        if (data) {
          ingestSlashPayload(data, lang);
          state.slashCatalogLoadedAt = Date.now();
          state.slashCatalogLang = lang;
          if (isKindEnabled("slash_desc")) scheduleDomScan();
        }
      })
      .catch(() => {})
      .finally(() => {
        state.slashCatalogLoading = null;
      });
  }

  function restoreSingleSlashOverlay(descEl) {
    if (!descEl) return;
    const rec = state.slashOverlayMap.get(descEl);
    if (rec) {
      if (rec.trEl && rec.trEl.parentNode) {
        rec.trEl.remove();
      }
      if (descEl.isConnected) {
        descEl.style.display = rec.origDisplay || "";
        descEl.removeAttribute("data-mgy-slash-orig");
      }
      state.slashOverlayMap.delete(descEl);
    } else if (descEl.isConnected && descEl.getAttribute("data-mgy-slash-orig") === "1") {
      descEl.style.display = "";
      descEl.removeAttribute("data-mgy-slash-orig");
    }
    state.slashDescEntries.delete(descEl);
  }

  function restoreSlashDescOverlays() {
    for (const descEl of Array.from(state.slashDescEntries)) {
      restoreSingleSlashOverlay(descEl);
    }
    document.querySelectorAll('[data-mgy-slash-tr="1"]').forEach((el) => el.remove());
    document.querySelectorAll('[data-mgy-slash-orig="1"]').forEach((el) => {
      el.style.display = "";
      el.removeAttribute("data-mgy-slash-orig");
    });
    state.slashDescEntries.clear();
    state.slashDescQueue.clear();
    state.slashInFlightRescan.clear();
    if (state.slashDescTimer) {
      clearTimeout(state.slashDescTimer);
      state.slashDescTimer = null;
    }
  }

  function applySlashDescOverlay(descEl, cmdName, origDesc, tr, lang, rawVisibleDesc) {
    if (!descEl || !descEl.isConnected || !descEl.parentNode || !isKindEnabled("slash_desc")) return;
    const observedRaw = rawVisibleDesc !== undefined ? rawVisibleDesc : normalizeSlashDesc(descEl.textContent);
    const existing = state.slashOverlayMap.get(descEl);
    if (
      existing &&
      existing.trEl &&
      existing.trEl.isConnected &&
      existing.trEl.parentNode === descEl.parentNode &&
      descEl.nextSibling === existing.trEl
    ) {
      if (existing.cmdName === cmdName && existing.tr === tr && existing.lang === lang && existing.rawVisibleDesc === observedRaw) {
        return;
      }
      existing.trEl.textContent = tr;
      existing.trEl.setAttribute("data-mgy-tip", origDesc);
      existing.trEl.setAttribute("data-mgy-slash-cmd", cmdName);
      existing.cmdName = cmdName;
      existing.origDesc = origDesc;
      existing.rawVisibleDesc = observedRaw;
      existing.tr = tr;
      existing.lang = lang;
      return;
    }
    if (existing) {
      restoreSingleSlashOverlay(descEl);
    }
    const origDisplay = descEl.style.display || "";
    const trEl = document.createElement("span");
    trEl.setAttribute("data-mgy-ai-ui", "1");
    trEl.setAttribute("data-mgy-slash-tr", "1");
    trEl.setAttribute("data-mgy-slash-cmd", cmdName);
    trEl.setAttribute("data-mgy-tip", origDesc);
    if (descEl.className && typeof descEl.className === "string") {
      trEl.className = descEl.className;
    } else {
      trEl.style.cssText = "flex:1 1 auto;min-width:0;overflow:hidden;text-overflow:ellipsis;white-space:nowrap;";
    }
    trEl.textContent = tr;
    descEl.setAttribute("data-mgy-slash-orig", "1");
    descEl.style.display = "none";
    descEl.parentNode.insertBefore(trEl, descEl.nextSibling);
    state.slashOverlayMap.set(descEl, {
      trEl: trEl,
      origDisplay: origDisplay,
      cmdName: cmdName,
      origDesc: origDesc,
      rawVisibleDesc: observedRaw,
      tr: tr,
      lang: lang
    });
    state.slashDescEntries.add(descEl);
  }

  function flushSlashDescQueue() {
    state.slashDescTimer = null;
    if (!isKindEnabled("slash_desc")) {
      state.slashDescQueue.clear();
      return;
    }
    const lang = effectiveTargetLang();
    if (!lang) {
      state.slashDescQueue.clear();
      return;
    }
    const snapshot = Array.from(state.slashDescQueue.entries());
    state.slashDescQueue.clear();

    const batchItems = [];
    const byId = new Map();
    let idx = 0;
    let batchChars = 0;
    for (let i = 0; i < snapshot.length; i++) {
      const [normDesc, entrySet] = snapshot[i];
      const live = Array.from(entrySet).filter((e) =>
        e && e.descEl && e.descEl.isConnected && normalizeSlashDesc(e.descEl.textContent) === e.rawVisibleDesc
      );
      if (!live.length) continue;
      const ck = getCacheKey("slash_desc", lang, normDesc);
      if (state.cache.has(ck)) {
        const cached = state.cache.get(ck);
        live.forEach((e) => applySlashDescOverlay(e.descEl, e.cmdName, e.origDesc, cached, lang, e.rawVisibleDesc));
        continue;
      }
      if (state.inFlight.has(ck)) {
        state.slashInFlightRescan.add(ck);
        continue;
      }
      const failUntil = state.failedUntil.get(ck) || 0;
      if (Date.now() < failUntil) continue;
      if (
        batchItems.length >= SLASH_DESC_MAX_BATCH ||
        (batchItems.length > 0 && batchChars + normDesc.length > SLASH_DESC_MAX_BATCH_CHARS)
      ) {
        state.slashDescQueue.set(normDesc, new Set(live));
        continue;
      }
      state.inFlight.add(ck);
      batchChars += normDesc.length;
      const id = "sd" + (idx++);
      batchItems.push({ id: id, text: normDesc, ck: ck });
      byId.set(id, { ck: ck, normDesc: normDesc, entries: live });
    }
    if (state.slashDescQueue.size > 0 && !state.slashDescTimer) {
      state.slashDescTimer = setTimeout(flushSlashDescQueue, 120);
    }
    if (!batchItems.length) return;

    callTranslateAPI("desktop.slash_menu", "slash_desc", batchItems, false)
      .then((translations) => {
        const stillActive = isKindEnabled("slash_desc") && effectiveTargetLang() === lang;
        let needsRescan = false;
        for (let i = 0; i < batchItems.length; i++) {
          const it = batchItems[i];
          state.inFlight.delete(it.ck);
          const hadWaiter = state.slashInFlightRescan.delete(it.ck);
          const tr = translations && translations[it.id];
          if (tr && tr.trim()) {
            const cleanTr = tr.trim();
            setCache(it.ck, cleanTr);
            const info = byId.get(it.id);
            let appliedAny = false;
            if (info) {
              info.entries.forEach((e) => {
                if (
                  stillActive &&
                  e.descEl &&
                  e.descEl.isConnected &&
                  normalizeSlashDesc(e.descEl.textContent) === e.rawVisibleDesc
                ) {
                  applySlashDescOverlay(e.descEl, e.cmdName, e.origDesc, cleanTr, lang, e.rawVisibleDesc);
                  appliedAny = true;
                }
              });
            }
            if (stillActive && (!appliedAny || hadWaiter)) {
              needsRescan = true;
            }
          } else {
            state.failedUntil.set(it.ck, Date.now() + 60000);
          }
        }
        if (stillActive && needsRescan) {
          scheduleDomScan();
        }
      })
      .catch(() => {
        for (let i = 0; i < batchItems.length; i++) {
          const it = batchItems[i];
          state.inFlight.delete(it.ck);
          state.slashInFlightRescan.delete(it.ck);
          state.failedUntil.set(it.ck, Date.now() + 30000);
        }
      });
  }

  function queueSlashDescOverlay(descEl, cmdName, origDesc) {
    if (!descEl || !descEl.isConnected || !isKindEnabled("slash_desc")) return;
    const lang = effectiveTargetLang();
    const normDesc = normalizeSlashDesc(origDesc);
    const rawVisibleDesc = normalizeSlashDesc(descEl.textContent);
    if (!normDesc || !needsTranslation(normDesc, lang)) {
      if (state.slashOverlayMap.has(descEl)) restoreSingleSlashOverlay(descEl);
      return;
    }
    const ck = getCacheKey("slash_desc", lang, normDesc);
    if (state.cache.has(ck)) {
      applySlashDescOverlay(descEl, cmdName, normDesc, state.cache.get(ck), lang, rawVisibleDesc);
      return;
    }
    if (state.inFlight.has(ck)) {
      state.slashInFlightRescan.add(ck);
      return;
    }
    const failUntil = state.failedUntil.get(ck) || 0;
    if (Date.now() < failUntil) return;

    let set = state.slashDescQueue.get(normDesc);
    if (!set) {
      set = new Set();
      state.slashDescQueue.set(normDesc, set);
    }
    set.add({ descEl: descEl, cmdName: cmdName, origDesc: normDesc, rawVisibleDesc: rawVisibleDesc });
    if (!state.slashDescTimer) {
      state.slashDescTimer = setTimeout(flushSlashDescQueue, 90);
    }
  }

  function extractRowTextSlots(row) {
    const slots = [];
    function collectFrom(el, depth) {
      if (!el || el.nodeType !== 1 || depth > 3) return;
      const children = el.children;
      for (let i = 0; i < children.length; i++) {
        const ch = children[i];
        if (!ch || ch.nodeType !== 1) continue;
        if (ch.getAttribute("data-mgy-ai-ui") === "1" || ch.getAttribute("data-mgy-slash-tr") === "1") continue;
        if (ch.getAttribute("aria-hidden") === "true") continue;
        const tn = ch.tagName;
        if (tn === "SVG" || tn === "IMG" || tn === "KBD" || tn === "STYLE" || tn === "SCRIPT") continue;
        const txt = (ch.textContent || "").trim();
        if (!txt) continue;
        let textChildCount = 0;
        let hasDirectNonWsText = false;
        for (let k = 0; k < ch.childNodes.length; k++) {
          const n = ch.childNodes[k];
          if (n.nodeType === 3 && n.nodeValue && n.nodeValue.trim()) {
            hasDirectNonWsText = true;
          } else if (n.nodeType === 1 && n.tagName !== "SVG" && n.getAttribute("data-mgy-ai-ui") !== "1" && (n.textContent || "").trim()) {
            textChildCount++;
          }
        }
        const cs = typeof window.getComputedStyle === "function" ? window.getComputedStyle(ch) : null;
        const isContainerLayout = cs && (cs.display === "flex" || cs.display === "inline-flex" || cs.display === "grid");
        if (!hasDirectNonWsText && textChildCount >= 2 && isContainerLayout && depth < 2) {
          collectFrom(ch, depth + 1);
        } else {
          slots.push({ el: ch, text: txt });
        }
      }
    }
    collectFrom(row, 0);
    return slots;
  }

  function parseSlashRow(row) {
    if (!row || !row.isConnected) return null;
    if (row.closest('[data-mgy-ai-ui="1"], [data-testid="agent-response"], [data-testid="user-message"], [data-testid="conversation-list-sidebar"], [data-testid="overview-panel"], [data-testid="artifact-view"], [role="dialog"]')) {
      return null;
    }
    if (row.tagName === "DIV" && row.querySelector('[role="option"], [role="menuitem"], button, li')) {
      return null;
    }
    const slots = extractRowTextSlots(row);
    if (slots.length < 2 || slots.length > 4) return null;
    const rawName = slots[0].text;
    if (!SLASH_CMD_NAME_RE.test(rawName)) return null;
    const cmdName = normalizeSlashCmdName(rawName);
    const descSlot = slots[1];
    if (!descSlot || !descSlot.el || !descSlot.text) return null;
    if (descSlot.text === rawName || (!/\s/.test(descSlot.text) && descSlot.text.length < 12)) return null;
    const isKnown = state.slashCatalog.has(cmdName) || cmdName.startsWith("mcp:") || KNOWN_BUILTIN_SLASH_NAMES.has(cmdName);
    return { row: row, cmdName: cmdName, descEl: descSlot.el, visibleDesc: descSlot.text, isKnown: isKnown };
  }

  function findSlashMenuCandidates() {
    const containers = new Set();
    document.querySelectorAll('[role="listbox"], [role="menu"], [data-radix-popper-content-wrapper]').forEach((el) => {
      if (el && el.isConnected && !el.closest('[data-mgy-ai-ui="1"], [role="dialog"]')) {
        containers.add(el);
      }
    });
    const composer = document.querySelector('[data-testid="agent-input-box"], [data-testid="chat-composer"]');
    if (composer) {
      let host = composer.parentElement;
      for (let d = 0; d < 3 && host && host !== document.body; d++) {
        host.querySelectorAll(":scope > div").forEach((sib) => {
          if (!sib || sib === composer || sib.contains(composer)) return;
          if (sib.getAttribute("data-mgy-ai-ui") === "1") return;
          const r = sib.getBoundingClientRect();
          if (r.width >= 240 && r.height >= 36 && r.height <= 640) {
            containers.add(sib);
          }
        });
        host = host.parentElement;
      }
    }
    return Array.from(containers);
  }

  function reconcileSlashOverlays() {
    for (const descEl of Array.from(state.slashDescEntries)) {
      if (!descEl || !descEl.isConnected) {
        restoreSingleSlashOverlay(descEl);
        continue;
      }
      const rec = state.slashOverlayMap.get(descEl);
      if (
        !rec ||
        !rec.trEl ||
        !rec.trEl.isConnected ||
        rec.trEl.parentNode !== descEl.parentNode ||
        descEl.nextSibling !== rec.trEl
      ) {
        restoreSingleSlashOverlay(descEl);
        continue;
      }
      if (rec.lang !== effectiveTargetLang()) {
        restoreSingleSlashOverlay(descEl);
        continue;
      }
      if (normalizeSlashDesc(descEl.textContent) !== rec.rawVisibleDesc) {
        restoreSingleSlashOverlay(descEl);
      }
    }
  }

  function scanSlashCommandMenus(nearView) {
    if (!isKindEnabled("slash_desc")) return;
    ensureSlashCatalog();
    reconcileSlashOverlays();

    const candidates = findSlashMenuCandidates();
    if (!candidates.length) return;

    const seenRows = new Set();
    for (let c = 0; c < candidates.length; c++) {
      const box = candidates[c];
      if (!box || !box.isConnected || !nearView(box)) continue;
      const rawRows = box.querySelectorAll('[role="option"], [role="menuitem"], button, li');
      const parsed = [];
      let knownCount = 0;
      const inspectList = rawRows.length > 0 ? rawRows : box.querySelectorAll("div");
      for (let i = 0; i < inspectList.length; i++) {
        const el = inspectList[i];
        if (!el || seenRows.has(el) || !nearView(el)) continue;
        const p = parseSlashRow(el);
        if (!p) continue;
        seenRows.add(el);
        parsed.push(p);
        if (p.isKnown) knownCount++;
      }
      if (knownCount === 0 || !parsed.length) continue;

      for (let i = 0; i < parsed.length; i++) {
        const item = parsed[i];
        const existing = state.slashOverlayMap.get(item.descEl);
        if (existing && existing.cmdName !== item.cmdName) {
          restoreSingleSlashOverlay(item.descEl);
        }
        let fullDesc = state.slashCatalog.get(item.cmdName) || "";
        if (!fullDesc) {
          if (/^(?:\.\.\.|…)/.test(item.visibleDesc)) {
            if (state.slashOverlayMap.has(item.descEl)) restoreSingleSlashOverlay(item.descEl);
            continue;
          }
          fullDesc = item.visibleDesc;
        }
        queueSlashDescOverlay(item.descEl, item.cmdName, fullDesc);
      }
    }
  }

  // ---- Artifact Document View Manual Translate / Original Toggle ([data-testid="artifact-view"]) ----

  const ART_INLINE_FMT_TAGS = new Set(["STRONG", "EM", "B", "I", "MARK", "DEL", "S"]);
  const ART_BLOCK_CHILD_TAGS = new Set([
    "P", "DIV", "UL", "OL", "LI", "PRE", "BLOCKQUOTE", "TABLE", "THEAD", "TBODY", "TR",
    "H1", "H2", "H3", "H4", "H5", "H6", "HR", "SECTION", "ARTICLE", "FORM"
  ]);
  function isArtifactNestedBlockChild(el) {
    if (!el || el.nodeType !== 1 || !ART_BLOCK_CHILD_TAGS.has(el.tagName)) return false;
    if (el.tagName === "DIV") {
      if (el.classList && (el.classList.contains("inline-flex") || el.classList.contains("inline-block") || el.classList.contains("inline"))) {
        return false;
      }
      if (typeof window !== "undefined" && typeof window.getComputedStyle === "function") {
        try {
          const disp = window.getComputedStyle(el).display || "";
          if (disp.startsWith("inline")) return false;
        } catch (_) {}
      }
    }
    return true;
  }
  const ART_PROTECTED_SEL = 'pre, code, kbd, samp, var, svg, button, textarea, input, select, script, style, .katex, .katex-display, .mermaid, .monaco-editor, [data-mgy-ai-ui="1"], [contenteditable="true"]';
  const ART_CHUNK_MAX_ITEMS = 4;
  const ART_CHUNK_MAX_CHARS = 2400;
  const ART_CHUNK_CONCURRENCY = 2;
  const ART_REQ_TIMEOUT_MS = 28000;
  const ART_MAX_CONSECUTIVE_FAILURES = 3;
  const ART_TRANSLATE_ICON_SVG = `<svg width="13.5" height="13.5" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="m5 8 6 6"/><path d="m4 14 6-6 2-3"/><path d="M2 5h12"/><path d="M7 2h1"/><path d="m22 22-5-10-5 10"/><path d="M14 18h6"/></svg>`;

  const artifactViewStates = new WeakMap();
  const activeArtifactViews = new Set();

  function ensureArtifactTranslateStyles() {
    if (document.getElementById("mgy-desktop-art-tr-css")) return;
    const st = document.createElement("style");
    st.id = "mgy-desktop-art-tr-css";
    st.textContent = `
      @keyframes mgyArtTrSpin {
        from { transform: rotate(0deg); }
        to { transform: rotate(360deg); }
      }
      .mgy-art-tr-btn {
        position: relative;
        z-index: 2;
        display: inline-flex;
        align-items: center;
        justify-content: center;
        gap: 5px;
        height: calc(26px * var(--app-font-scale, 1));
        padding: 0 9px;
        margin-right: 0;
        border-radius: var(--agy-radius-field, 18px);
        border: 1px solid transparent;
        background: transparent;
        color: var(--muted-foreground, var(--mgy-ink-2, #71717a));
        font-family: inherit;
        font-size: var(--text-xs, calc(0.75rem * var(--app-font-scale, 1)));
        font-weight: 500;
        line-height: 1;
        white-space: nowrap;
        flex: 0 0 auto;
        cursor: pointer;
        user-select: none;
        touch-action: manipulation;
        -webkit-app-region: no-drag;
        app-region: no-drag;
        transition: background-color 150ms cubic-bezier(0.16, 1, 0.3, 1), color 150ms cubic-bezier(0.16, 1, 0.3, 1), border-color 150ms cubic-bezier(0.16, 1, 0.3, 1), transform 180ms cubic-bezier(0.34, 1.32, 0.64, 1);
      }
      .mgy-art-tr-btn > * {
        pointer-events: none;
      }
      .mgy-art-tr-ico {
        display: inline-flex;
        align-items: center;
        justify-content: center;
        flex: 0 0 auto;
      }
      .mgy-art-tr-btn:hover:not(:disabled):not(.is-disabled) {
        background: var(--secondary, rgba(148, 163, 184, 0.14));
        color: var(--foreground, inherit);
      }
      .mgy-art-tr-btn:active:not(:disabled):not(.is-disabled) {
        transform: scale(0.96);
      }
      .mgy-art-tr-btn:disabled,
      .mgy-art-tr-btn.is-disabled {
        opacity: 0.42;
        color: var(--muted-foreground, var(--mgy-ink-3, #a1a1aa));
        background: transparent;
        border-color: transparent;
        cursor: not-allowed;
        transform: none;
      }
      .mgy-art-tr-btn.is-active {
        color: var(--foreground, var(--mgy-ink, inherit));
        border-color: transparent;
        background: transparent;
      }
      .mgy-art-tr-btn.is-loading {
        color: var(--foreground, inherit);
        border-color: transparent;
        background: transparent;
      }
      .mgy-art-tr-spin {
        width: 12px;
        height: 12px;
        border-radius: 999px;
        border: 1.6px solid currentColor;
        border-top-color: transparent;
        display: inline-block;
        flex: 0 0 auto;
        animation: mgyArtTrSpin 680ms linear infinite;
      }
      .mgy-art-tr-fallback-bar {
        display: flex;
        align-items: center;
        justify-content: flex-end;
        gap: 6px;
        padding: 6px 12px;
        border-bottom: 1px solid var(--border, rgba(148, 163, 184, 0.18));
        flex: 0 0 auto;
      }
      .mgy-art-tr-toast {
        position: fixed;
        z-index: 99985;
        padding: 6px 11px;
        border-radius: var(--agy-radius-field, 18px);
        background: var(--popover, var(--mgy-surface, #1e293b));
        color: var(--popover-foreground, var(--mgy-ink, #edf2f7));
        border: 1px solid var(--border, rgba(148, 179, 218, 0.28));
        box-shadow: 0 10px 28px rgba(0, 0, 0, 0.28);
        font-family: inherit;
        font-size: var(--text-xs, calc(0.75rem * var(--app-font-scale, 1)));
        line-height: 1.35;
        pointer-events: none;
        white-space: nowrap;
        opacity: 0;
        transform: translateY(-4px);
        transition: opacity 150ms ease, transform 150ms ease;
      }
      .mgy-art-tr-toast.is-open {
        opacity: 1;
        transform: translateY(0);
      }
      @media (prefers-reduced-motion: reduce) {
        .mgy-art-tr-spin { animation: none !important; }
        .mgy-art-tr-btn, .mgy-art-tr-toast { transition: none !important; }
      }
    `;
    document.head.appendChild(st);
  }

  function isInsideProtectedArtifactTag(node) {
    const el = node && node.nodeType === 1 ? node : (node ? node.parentElement : null);
    if (!el) return true;
    if (el.isContentEditable) return true;
    if (typeof el.closest === "function" && el.closest(ART_PROTECTED_SEL)) return true;
    return false;
  }

  function getArtifactViewContentRoot(viewEl) {
    if (!viewEl || !viewEl.isConnected) return null;
    if (viewEl.querySelector(".monaco-editor")) return null;
    return viewEl.querySelector("[data-markdown-root]") || viewEl.querySelector("[data-print-root]") || null;
  }

  function computeArtifactContentSignature(contentRoot) {
    if (!contentRoot || !contentRoot.isConnected) return "";
    const txt = (contentRoot.textContent || "").trim();
    const len = txt.length;
    const head = txt.slice(0, 140);
    const tail = len > 140 ? txt.slice(-140) : "";
    return len + "|" + (contentRoot.children ? contentRoot.children.length : 0) + "|" + head + "|" + tail;
  }

  function getOrCreateArtifactViewState(viewEl) {
    let st = artifactViewStates.get(viewEl);
    if (!st) {
      st = {
        mode: "idle", // "idle" | "translating" | "translated"
        hasTranslatable: true,
        checkedSig: "",
        checkedLang: "",
        checkedRoot: null,
        autoHandledKey: "",
        opSeq: 0,
        contentRoot: null,
        docSentinel: null,
        translatedSig: "",
        translatedBlocks: [],
        translatedTexts: [],
        btn: null,
        fallbackBar: null,
        headerHost: null,
        mountMode: "",
        abortCtrl: null,
        progressDone: 0,
        progressTotal: 0
      };
      artifactViewStates.set(viewEl, st);
    }
    activeArtifactViews.add(viewEl);
    return st;
  }

  function isArtifactDocAlive(viewEl, contentRoot, docSentinel) {
    if (!viewEl || !viewEl.isConnected || !contentRoot || !contentRoot.isConnected) return false;
    if (docSentinel && (!docSentinel.isConnected || !contentRoot.contains(docSentinel))) return false;
    return true;
  }

  function showArtifactTranslateToast(btn, msg) {
    if (!msg) return;
    ensureArtifactTranslateStyles();
    let toast = document.getElementById("mgy-art-tr-toast");
    if (!toast) {
      toast = document.createElement("div");
      toast.id = "mgy-art-tr-toast";
      toast.className = "mgy-art-tr-toast";
      toast.setAttribute("data-mgy-ai-ui", "1");
      toast.setAttribute("role", "status");
      toast.setAttribute("aria-live", "polite");
      document.body.appendChild(toast);
    }
    if (toast._hideTimer) { clearTimeout(toast._hideTimer); toast._hideTimer = null; }
    toast.textContent = msg;
    const rect = btn && btn.isConnected && btn.getBoundingClientRect ? btn.getBoundingClientRect() : null;
    if (rect && rect.width > 0) {
      const top = Math.min((window.innerHeight || 900) - 44, Math.max(12, Math.round(rect.bottom + 8)));
      const right = Math.max(12, Math.round((window.innerWidth || 1200) - rect.right));
      toast.style.top = top + "px";
      toast.style.right = right + "px";
      toast.style.left = "auto";
    } else {
      toast.style.top = "56px";
      toast.style.right = "20px";
      toast.style.left = "auto";
    }
    toast.classList.add("is-open");
    toast._hideTimer = setTimeout(() => {
      toast._hideTimer = null;
      toast.classList.remove("is-open");
    }, 2400);
  }

  function ensureArtifactTranslateButtonChildren(btn) {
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
    btn._mgyArtParts = { ico: ico, spin: spin, lbl: lbl };
    return btn._mgyArtParts;
  }

  function updateArtifactTranslateButtonUI(st) {
    const btn = st && st.btn;
    if (!btn || !btn.isConnected) return;
    const hideNoLang = !effectiveTargetLang();
    const wantDisp = hideNoLang ? "none" : "inline-flex";
    if (btn.style.display !== wantDisp) btn.style.display = wantDisp;
    if (st.fallbackBar && st.fallbackBar.isConnected) {
      const fbDisp = hideNoLang ? "none" : "flex";
      if (st.fallbackBar.style.display !== fbDisp) st.fallbackBar.style.display = fbDisp;
    }
    const isLoading = st.mode === "translating";
    const isTranslated = st.mode === "translated";
    const isDisabled = !isLoading && !isTranslated && st.hasTranslatable === false;
    btn.disabled = isDisabled;
    if (isDisabled) {
      if (btn.getAttribute("aria-disabled") !== "true") btn.setAttribute("aria-disabled", "true");
    } else if (btn.hasAttribute("aria-disabled")) {
      btn.removeAttribute("aria-disabled");
    }
    btn.classList.toggle("is-disabled", isDisabled);
    btn.classList.toggle("is-loading", isLoading);
    btn.classList.toggle("is-active", isTranslated);
    const wantPressed = isTranslated ? "true" : "false";
    if (btn.getAttribute("aria-pressed") !== wantPressed) btn.setAttribute("aria-pressed", wantPressed);
    if (btn.hasAttribute("title")) btn.removeAttribute("title");

    const parts = ensureArtifactTranslateButtonChildren(btn);
    if (!parts) return;
    let tipText = L.artBtnTipTranslate;
    let labelText = L.artBtnTranslate;
    if (isLoading) {
      tipText = L.artBtnTipCancel;
      labelText = st.progressTotal > 1
        ? (L.artBtnTranslating + " " + Math.min(st.progressDone, st.progressTotal) + "/" + st.progressTotal)
        : L.artBtnTranslating;
    } else if (isTranslated) {
      tipText = L.artBtnTipOriginal;
      labelText = L.artBtnOriginal;
    } else if (isDisabled) {
      tipText = L.artNoTranslatable;
      labelText = L.artBtnTranslate;
    }
    if (btn.getAttribute("data-mgy-tip") !== tipText) btn.setAttribute("data-mgy-tip", tipText);
    if (btn.getAttribute("aria-label") !== tipText) btn.setAttribute("aria-label", tipText);
    const icoDisp = isLoading ? "none" : "inline-flex";
    const spinDisp = isLoading ? "inline-block" : "none";
    if (parts.ico.style.display !== icoDisp) parts.ico.style.display = icoDisp;
    if (parts.spin.style.display !== spinDisp) parts.spin.style.display = spinDisp;
    if (parts.lbl.textContent !== labelText) parts.lbl.textContent = labelText;
  }

  function restoreArtifactViewTranslation(viewEl, opts) {
    const st = artifactViewStates.get(viewEl);
    if (!st) return;
    const clearAutoGuard = Boolean(opts && opts.clearAutoGuard);
    const hadActiveOrTranslated = st.mode === "translating" || st.mode === "translated" || st.translatedBlocks.length > 0 || st.translatedTexts.length > 0;
    st.opSeq++;
    if (st.abortCtrl) {
      try { st.abortCtrl.abort(); } catch (_) {}
      st.abortCtrl = null;
    }
    st.progressDone = 0;
    st.progressTotal = 0;
    // 1. Restore placeholder-rehydrated blocks first so original inline child nodes reconnect
    for (let i = st.translatedBlocks.length - 1; i >= 0; i--) {
      const rec = st.translatedBlocks[i];
      const blk = rec && rec.blk;
      if (!blk || !blk.isConnected) continue;
      if (blk.getAttribute("data-mgy-art-tr") !== "1") continue;
      const anchor = rec.tailAnchor && rec.tailAnchor.parentNode === blk ? rec.tailAnchor : null;
      if (rec.tailAnchor && !anchor) {
        // Trailing nested block child was removed/replaced by React; skip destructive rewrite
        blk.removeAttribute("data-mgy-art-tr");
        continue;
      }
      const frag = document.createDocumentFragment();
      for (let j = 0; j < rec.origNodes.length; j++) {
        frag.appendChild(rec.origNodes[j]);
      }
      while (blk.firstChild && blk.firstChild !== anchor) {
        blk.removeChild(blk.firstChild);
      }
      blk.insertBefore(frag, anchor);
      blk.removeAttribute("data-mgy-art-tr");
      if (!rec.hadTitle && blk.getAttribute("data-mgy-tip") === rec.origPlainText) {
        blk.removeAttribute("data-mgy-tip");
      }
    }
    // 2. Restore all leaf text nodes (including inside re-attached <strong>/<em> elements)
    for (let i = st.translatedTexts.length - 1; i >= 0; i--) {
      const rec = st.translatedTexts[i];
      const node = rec && rec.node;
      if (!node || !node.isConnected) continue;
      if (node.nodeValue === rec.appliedValue) {
        node.nodeValue = rec.origRaw;
      }
      const parent = node.parentElement;
      if (parent && !rec.hadTitle && parent.getAttribute("data-mgy-tip") === rec.orig) {
        parent.removeAttribute("data-mgy-tip");
      }
    }
    st.translatedBlocks = [];
    st.translatedTexts = [];
    st.translatedSig = "";
    st.docSentinel = null;
    st.mode = "idle";
    if (clearAutoGuard) {
      st.autoHandledKey = "";
      st.checkedSig = "";
      st.checkedLang = "";
      st.checkedRoot = null;
      st.hasTranslatable = true;
    } else if (hadActiveOrTranslated && st.contentRoot && st.contentRoot.isConnected) {
      const lang = effectiveTargetLang();
      const restoredSig = computeArtifactContentSignature(st.contentRoot);
      st.autoHandledKey = lang + "|" + restoredSig;
      st.checkedSig = restoredSig;
      st.checkedLang = lang;
      st.checkedRoot = st.contentRoot;
      st.hasTranslatable = true;
    }
    updateArtifactTranslateButtonUI(st);
  }

  function resetAllArtifactViewTranslations() {
    for (const viewEl of Array.from(activeArtifactViews)) {
      if (!viewEl || !viewEl.isConnected) {
        activeArtifactViews.delete(viewEl);
        continue;
      }
      restoreArtifactViewTranslation(viewEl, { clearAutoGuard: true });
    }
  }

  function applyArtifactTextTask(st, task, tr) {
    const node = task && task.node;
    if (!node || !node.isConnected || !tr) return false;
    const raw = node.nodeValue || "";
    if (raw.trim() !== task.orig) return false;
    const leading = raw.match(/^\s*/)[0] || "";
    const trailing = raw.match(/\s*$/)[0] || "";
    const finalVal = leading + tr + trailing;
    const parent = node.parentElement;
    const hadTitle = !!(parent && (parent.hasAttribute("data-mgy-tip") || parent.hasAttribute("title")));
    node.nodeValue = finalVal;
    st.translatedTexts.push({
      node: node,
      orig: task.orig,
      origRaw: raw,
      appliedValue: finalVal,
      hadTitle: hadTitle
    });
    return true;
  }

  function applyArtifactBlockTask(st, task, tr) {
    const blk = task && task.blk;
    if (!blk || !blk.isConnected || !tr) return false;
    if (blk.getAttribute("data-mgy-art-tr") === "1") return false;
    const anchor = task.tailAnchor;
    if (anchor && anchor.parentNode !== blk) return false;
    for (let i = 0; i < task.origNodes.length; i++) {
      if (task.origNodes[i].parentNode !== blk) return false;
    }
    const expectedCount = task.inlineNodes.length;
    const seen = new Set();
    let totalMatches = 0;
    let m;
    RE_PLACEHOLDER_TOKEN.lastIndex = 0;
    while ((m = RE_PLACEHOLDER_TOKEN.exec(tr)) !== null) {
      const idx = Number(m[1]);
      if (!Number.isInteger(idx) || idx < 0 || idx >= expectedCount || seen.has(idx)) return false;
      seen.add(idx);
      totalMatches++;
    }
    if (totalMatches !== expectedCount) return false;

    const hadTitle = blk.hasAttribute("data-mgy-tip") || blk.hasAttribute("title");
    const origPlainText = task.origNodes.map((n) => n.textContent || "").join("").trim();
    const frag = document.createDocumentFragment();
    if (task.leading) frag.appendChild(document.createTextNode(task.leading));
    const parts = tr.split(RE_PLACEHOLDER_SPLIT);
    for (let i = 0; i < parts.length; i++) {
      const part = parts[i];
      if (!part) continue;
      const pm = /^\[\[MGY_(\d+)\]\]$/.exec(part);
      if (pm) {
        const inlineNode = task.inlineNodes[Number(pm[1])];
        if (inlineNode) frag.appendChild(inlineNode);
      } else {
        frag.appendChild(document.createTextNode(part));
      }
    }
    if (task.trailing) frag.appendChild(document.createTextNode(task.trailing));

    while (blk.firstChild && blk.firstChild !== anchor) {
      blk.removeChild(blk.firstChild);
    }
    blk.insertBefore(frag, anchor || null);
    blk.setAttribute("data-mgy-art-tr", "1");
    st.translatedBlocks.push({
      blk: blk,
      origNodes: task.origNodes,
      tailAnchor: anchor || null,
      hadTitle: hadTitle,
      origPlainText: origPlainText
    });
    return true;
  }

  const RE_TR_PROSE_WORDS = /\b(?:ve|bir|için|ile|olarak|değil|veya|dosya|görev|değişiklik|yapılandırma|hata|kontrol|çalışma)\b/gi;

  function stripDocLangNoise(raw) {
    return stripNonProseTokens(raw)
      .replace(/\b[A-Z][a-z]+[A-Z]\w*\b/g, " ")
      .replace(/\b[A-Z]{2,}(?:-[A-Za-z0-9]+)*\b/g, " ")
      .trim();
  }

  function isArtifactDocAlreadyTargetLang(contentRoot, targetLang) {
    if (!contentRoot || !contentRoot.isConnected) return false;

    let han = 0, kana = 0, hangul = 0, latin = 0, cyrillic = 0, arabic = 0, trSpecial = 0, trWords = 0;
    const textNodes = collectLeafTextNodes(contentRoot);
    for (let idx = 0; idx < textNodes.length; idx++) {
      const node = textNodes[idx];
      if (!node || !node.isConnected || isInsideProtectedArtifactTag(node)) continue;
      const p = node.parentElement;
      if (p && (p.classList.contains("sr-only") || p.getAttribute("aria-hidden") === "true")) continue;
      const prose = stripDocLangNoise(node.nodeValue || "");
      if (!prose) continue;
      for (let i = 0; i < prose.length; i++) {
        const c = prose.charCodeAt(i);
        if ((c >= 0x4e00 && c <= 0x9fff) || (c >= 0x3400 && c <= 0x4dbf)) han++;
        else if (c >= 0x3040 && c <= 0x30ff) kana++;
        else if ((c >= 0xac00 && c <= 0xd7af) || (c >= 0x1100 && c <= 0x11ff)) hangul++;
        else if (c >= 0x0400 && c <= 0x04ff) cyrillic++;
        else if (c >= 0x0600 && c <= 0x06ff) arabic++;
        else if ((c >= 65 && c <= 90) || (c >= 97 && c <= 122)) latin++;
        else if (c >= 0x00c0 && c <= 0x024f) {
          latin++;
          if (c === 0x00e7 || c === 0x00c7 || c === 0x011f || c === 0x011e || c === 0x0131 || c === 0x0130 || c === 0x00f6 || c === 0x00d6 || c === 0x015f || c === 0x015e || c === 0x00fc || c === 0x00dc) {
            trSpecial++;
          }
        }
      }
      if (trWords < 2) {
        const m = prose.match(RE_TR_PROSE_WORDS);
        if (m) trWords += m.length;
      }
    }

    const base = String(targetLang || "").toLowerCase().split("-")[0];
    if (base === "en") {
      const nonLatin = han + kana + hangul + cyrillic + arabic;
      if (nonLatin === 0) return true;
      return nonLatin < 4 && latin >= nonLatin * 4;
    }
    if (base === "zh") {
      if ((kana >= 6 && kana * 5 >= han) || (kana >= 4 && han < 20)) return false;
      if (han >= 2 && latin < 4 && kana < 2 && hangul < 2) return true;
      return han >= 6 && han * 3 >= (latin + hangul * 2);
    }
    if (base === "ja") {
      if (kana >= 2 && latin < 4 && hangul < 2) return true;
      return kana >= 6 && (kana + han) * 3 >= (latin + hangul * 2);
    }
    if (base === "ko") {
      if (hangul >= 2 && latin < 4 && han < 2 && kana < 2) return true;
      return hangul >= 6 && hangul * 2 >= (latin + han + kana);
    }
    if (base === "tr") {
      return han < 6 && kana < 4 && hangul < 4 && latin >= 16 && (trSpecial >= 2 || trWords >= 2);
    }
    return false;
  }

  function collectArtifactViewUnits(contentRoot, lang) {
    const blockTasks = [];
    const textTasks = [];
    const orderedTasks = [];
    const seenTextNodes = new Set();

    const addTextNode = (tn) => {
      if (!tn || tn.nodeType !== 3 || !tn.isConnected || seenTextNodes.has(tn)) return;
      if (isInsideProtectedArtifactTag(tn)) return;
      const p = tn.parentElement;
      if (p && (p.classList.contains("sr-only") || p.getAttribute("aria-hidden") === "true")) return;
      const raw = tn.nodeValue || "";
      const orig = raw.trim();
      if (!orig || !needsTranslation(orig, lang)) return;
      seenTextNodes.add(tn);
      const tTask = { node: tn, orig: orig };
      textTasks.push(tTask);
      orderedTasks.push({ kind: "text", task: tTask, text: orig });
    };

    const blocks = contentRoot.querySelectorAll("p, li, h1, h2, h3, h4, h5, h6, blockquote, td, th, .task-checked-content");
    blocks.forEach((blk) => {
      if (!blk || !blk.isConnected || isInsideProtectedArtifactTag(blk)) return;
      if (blk.classList && (blk.classList.contains("sr-only") || blk.getAttribute("aria-hidden") === "true")) return;
      if (blk.tagName === "LI" && blk.querySelector(":scope > p, :scope > .task-checked-content")) return;
      if (blk.tagName === "BLOCKQUOTE" && blk.querySelector(":scope > p, :scope > ul, :scope > ol")) return;
      if (blk.classList && blk.classList.contains("task-checked-content") && blk.querySelector(":scope > p")) return;

      // Collect contiguous leading inline nodes up to the first nested block child (e.g. <li><strong>Option A:</strong> text <ul>...</ul></li>)
      const prefixNodes = [];
      let tailAnchor = null;
      for (let i = 0; i < blk.childNodes.length; i++) {
        const ch = blk.childNodes[i];
        if (isArtifactNestedBlockChild(ch)) {
          tailAnchor = ch;
          break;
        }
        prefixNodes.push(ch);
      }
      if (!prefixNodes.length) return;

      const inlineNodes = [];
      let serialized = "";
      let directText = "";
      for (let i = 0; i < prefixNodes.length; i++) {
        const ch = prefixNodes[i];
        if (ch.nodeType === 3) {
          const v = ch.nodeValue || "";
          serialized += v;
          directText += v;
        } else if (ch.nodeType === 1) {
          if (ch.getAttribute && ch.getAttribute("data-mgy-ai-ui") === "1") return;
          serialized += "[[MGY_" + inlineNodes.length + "]]";
          inlineNodes.push(ch);
        }
      }

      // Queue leaf texts inside inline formatting nodes (<strong>, <em>, etc.) so bold headings like "Behavior:" / "Option A:" translate right alongside their block
      for (let i = 0; i < inlineNodes.length; i++) {
        const inEl = inlineNodes[i];
        if (ART_INLINE_FMT_TAGS.has(inEl.tagName)) {
          collectLeafTextNodes(inEl).forEach((tn) => addTextNode(tn));
        }
      }

      if (inlineNodes.length === 0) {
        prefixNodes.forEach((ch) => {
          if (ch.nodeType === 3) addTextNode(ch);
        });
        return;
      }

      const leading = serialized.match(/^\s*/)[0] || "";
      const trailing = serialized.match(/\s*$/)[0] || "";
      const serializedTrimmed = serialized.trim();
      if (!directText.trim() || !needsTranslation(serializedTrimmed, lang)) {
        prefixNodes.forEach((ch) => {
          if (ch.nodeType === 3) addTextNode(ch);
          else if (ch.nodeType === 1 && !isInsideProtectedArtifactTag(ch)) {
            collectLeafTextNodes(ch).forEach((tn) => addTextNode(tn));
          }
        });
        return;
      }

      const bTask = {
        blk: blk,
        origNodes: prefixNodes,
        tailAnchor: tailAnchor,
        inlineNodes: inlineNodes,
        origSerialized: serializedTrimmed,
        leading: leading,
        trailing: trailing
      };
      blockTasks.push(bTask);
      orderedTasks.push({ kind: "block", task: bTask, text: serializedTrimmed });
    });

    return { blockTasks: blockTasks, textTasks: textTasks, orderedTasks: orderedTasks };
  }

  async function toggleArtifactViewTranslate(viewEl, opts) {
    if (!viewEl || !viewEl.isConnected) return;
    const isAuto = Boolean(opts && opts.auto);
    const st = getOrCreateArtifactViewState(viewEl);
    if (st.mode === "translating" || st.mode === "translated") {
      if (isAuto) return;
      restoreArtifactViewTranslation(viewEl);
      return;
    }

    if (!state.loaded) {
      const prefSeq = ++st.opSeq;
      st.mode = "translating";
      st.progressDone = 0;
      st.progressTotal = 0;
      updateArtifactTranslateButtonUI(st);
      await loadPrefs();
      if (st.opSeq !== prefSeq || !viewEl.isConnected) return;
      st.mode = "idle";
      updateArtifactTranslateButtonUI(st);
    }
    const lang = effectiveTargetLang();
    if (!lang) {
      updateArtifactTranslateButtonUI(st);
      return;
    }
    const contentRoot = getArtifactViewContentRoot(viewEl);
    if (!contentRoot) return;

    const curSig = computeArtifactContentSignature(contentRoot);
    st.checkedSig = curSig;
    st.checkedLang = lang;
    st.checkedRoot = contentRoot;
    if (isArtifactDocAlreadyTargetLang(contentRoot, lang)) {
      st.hasTranslatable = false;
      updateArtifactTranslateButtonUI(st);
      if (!isAuto) showArtifactTranslateToast(st.btn, L.artNoTranslatable);
      return;
    }

    const { blockTasks, textTasks, orderedTasks } = collectArtifactViewUnits(contentRoot, lang);
    if (!blockTasks.length && !textTasks.length) {
      st.hasTranslatable = false;
      updateArtifactTranslateButtonUI(st);
      if (!isAuto) showArtifactTranslateToast(st.btn, L.artNoTranslatable);
      return;
    }
    st.hasTranslatable = true;
    st.autoHandledKey = lang + "|" + curSig;

    const mySeq = ++st.opSeq;
    const docSentinel = contentRoot.firstElementChild || contentRoot.firstChild || null;
    st.contentRoot = contentRoot;
    st.docSentinel = docSentinel;
    st.translatedBlocks = [];
    st.translatedTexts = [];

    // Group tasks by unique source string in top-to-bottom DOM order so the visible top translates first
    const blocksByText = new Map();
    const textsByText = new Map();
    const uncachedList = [];
    const seenUncached = new Set();
    let appliedCount = 0;

    for (let i = 0; i < orderedTasks.length; i++) {
      const entry = orderedTasks[i];
      const ck = getCacheKey("artifact", lang, entry.text);
      if (state.cache.has(ck)) {
        const ok = entry.kind === "block"
          ? applyArtifactBlockTask(st, entry.task, state.cache.get(ck))
          : applyArtifactTextTask(st, entry.task, state.cache.get(ck));
        if (ok) appliedCount++;
      } else {
        const bucketMap = entry.kind === "block" ? blocksByText : textsByText;
        let arr = bucketMap.get(entry.text);
        if (!arr) { arr = []; bucketMap.set(entry.text, arr); }
        arr.push(entry.task);
        if (!seenUncached.has(entry.text)) {
          seenUncached.add(entry.text);
          uncachedList.push({ text: entry.text, ck: ck });
        }
      }
    }

    if (uncachedList.length === 0) {
      if (appliedCount > 0) {
        st.mode = "translated";
        st.translatedSig = computeArtifactContentSignature(contentRoot);
        updateArtifactTranslateButtonUI(st);
      } else {
        st.hasTranslatable = false;
        updateArtifactTranslateButtonUI(st);
        if (!isAuto) showArtifactTranslateToast(st.btn, L.artNoTranslatable);
      }
      return;
    }

    if (state.status && state.status.available === false) {
      if (appliedCount > 0) {
        st.mode = "translated";
        st.translatedSig = computeArtifactContentSignature(contentRoot);
        updateArtifactTranslateButtonUI(st);
      } else if (!isAuto) {
        showArtifactTranslateToast(st.btn, L.artEngineUnavail);
      }
      return;
    }

    // Split uncached unique items into 1-to-1 backend sub-chunks (<= 4 items, <= 2400 chars)
    const buildChunks = (list) => {
      const out = [];
      let cur = [];
      let chars = 0;
      for (let i = 0; i < list.length; i++) {
        const u = list[i];
        if (cur.length > 0 && (cur.length >= ART_CHUNK_MAX_ITEMS || chars + u.text.length > ART_CHUNK_MAX_CHARS)) {
          out.push(cur);
          cur = [];
          chars = 0;
        }
        cur.push(u);
        chars += u.text.length;
      }
      if (cur.length > 0) out.push(cur);
      return out;
    };

    const chunks = buildChunks(uncachedList);
    const resolvedTexts = new Set();

    const runAbort = typeof AbortController === "function" ? new AbortController() : null;
    st.abortCtrl = runAbort;
    st.mode = "translating";
    st.progressDone = 0;
    st.progressTotal = chunks.length;
    updateArtifactTranslateButtonUI(st);

    let consecutiveFailures = 0;
    let abortedByFailures = false;

    const executeChunkPass = async (passChunks) => {
      let nextChunkIdx = 0;
      const runWorker = async () => {
        while (true) {
          if (abortedByFailures || st.opSeq !== mySeq || !isArtifactDocAlive(viewEl, contentRoot, docSentinel)) return;
          const cIdx = nextChunkIdx++;
          if (cIdx >= passChunks.length) return;
          const chunk = passChunks[cIdx];
          const reqItems = chunk.map((u, idx) => ({ id: "a" + idx, text: u.text }));
          const reqAbort = typeof AbortController === "function" ? new AbortController() : null;
          let timeoutId = null;
          let onParentAbort = null;
          if (reqAbort) {
            if (runAbort && runAbort.signal) {
              if (runAbort.signal.aborted) { reqAbort.abort(); }
              else {
                onParentAbort = () => { try { reqAbort.abort(); } catch (_) {} };
                runAbort.signal.addEventListener("abort", onParentAbort, { once: true });
              }
            }
            timeoutId = setTimeout(() => { try { reqAbort.abort(); } catch (_) {} }, ART_REQ_TIMEOUT_MS);
          }
          let chunkApplied = 0;
          try {
            const translations = await callTranslateAPI("desktop.artifact_view", "artifact", reqItems, true, reqAbort ? reqAbort.signal : undefined);
            if (st.opSeq !== mySeq || !isArtifactDocAlive(viewEl, contentRoot, docSentinel)) return;
            for (let idx = 0; idx < chunk.length; idx++) {
              const u = chunk[idx];
              const tr = translations && translations["a" + idx];
              const cleanTr = tr ? String(tr).trim() : "";
              if (!cleanTr) continue;
              resolvedTexts.add(u.text);
              setCache(u.ck, cleanTr);
              const bList = blocksByText.get(u.text);
              if (bList) {
                for (let k = 0; k < bList.length; k++) {
                  if (applyArtifactBlockTask(st, bList[k], cleanTr)) { appliedCount++; chunkApplied++; }
                }
              }
              const tList = textsByText.get(u.text);
              if (tList) {
                for (let k = 0; k < tList.length; k++) {
                  if (applyArtifactTextTask(st, tList[k], cleanTr)) { appliedCount++; chunkApplied++; }
                }
              }
            }
          } catch (_) {
            // Network failure / timeout / abort handled via chunkApplied === 0
          } finally {
            if (timeoutId) clearTimeout(timeoutId);
            if (onParentAbort && runAbort && runAbort.signal) {
              runAbort.signal.removeEventListener("abort", onParentAbort);
            }
          }
          if (st.opSeq !== mySeq || !isArtifactDocAlive(viewEl, contentRoot, docSentinel)) return;
          st.progressDone++;
          if (chunkApplied > 0) {
            consecutiveFailures = 0;
          } else {
            consecutiveFailures++;
            if (consecutiveFailures >= ART_MAX_CONSECUTIVE_FAILURES) {
              abortedByFailures = true;
              if (runAbort) { try { runAbort.abort(); } catch (_) {} }
            }
          }
          updateArtifactTranslateButtonUI(st);
        }
      };

      const workerCount = Math.min(ART_CHUNK_CONCURRENCY, passChunks.length);
      const workers = [];
      for (let w = 0; w < workerCount; w++) workers.push(runWorker());
      await Promise.all(workers);
    };

    await executeChunkPass(chunks);

    // Automatic single retry pass for items dropped by transient proxy timeouts/EOFs once upstream proved healthy
    if (!abortedByFailures && appliedCount > 0 && st.opSeq === mySeq && isArtifactDocAlive(viewEl, contentRoot, docSentinel)) {
      const missingItems = uncachedList.filter((u) => !resolvedTexts.has(u.text));
      if (missingItems.length > 0) {
        const retryChunks = buildChunks(missingItems);
        st.progressTotal += retryChunks.length;
        consecutiveFailures = 0;
        updateArtifactTranslateButtonUI(st);
        await executeChunkPass(retryChunks);
      }
    }

    if (st.abortCtrl === runAbort) st.abortCtrl = null;
    if (st.opSeq !== mySeq || !isArtifactDocAlive(viewEl, contentRoot, docSentinel)) return;
    st.progressDone = 0;
    st.progressTotal = 0;
    const remainingMissing = uncachedList.filter((u) => !resolvedTexts.has(u.text)).length;
    if (appliedCount > 0) {
      st.mode = "translated";
      st.translatedSig = computeArtifactContentSignature(contentRoot);
      updateArtifactTranslateButtonUI(st);
      if (abortedByFailures || remainingMissing > 0) {
        showArtifactTranslateToast(st.btn, L.artPartialTimeout);
      }
    } else {
      st.mode = "idle";
      st.docSentinel = null;
      updateArtifactTranslateButtonUI(st);
      // uncachedList was non-empty, so 0 applied items means upstream failed/returned empty
      if (!isAuto) showArtifactTranslateToast(st.btn, L.artTranslateFailed);
    }
  }

  function findArtifactViewHeaderMount(viewEl, contentRoot) {
    if (!viewEl || !contentRoot) return null;
    const printRoot = viewEl.querySelector("[data-print-root]");

    // 1. Standalone Editor mode: upstream renders [data-testid="artifact-editor-header"] directly inside viewEl
    const edHeader = viewEl.querySelector('[data-testid="artifact-editor-header"]');
    if (edHeader && !contentRoot.contains(edHeader)) {
      const innerRow = edHeader.firstElementChild;
      if (innerRow && innerRow.children && innerRow.children.length >= 2) {
        const rightGroup = innerRow.children[innerRow.children.length - 1];
        if (rightGroup && !rightGroup.closest('[data-mgy-ai-ui="1"]')) {
          return { mode: "header", host: innerRow, beforeNode: rightGroup };
        }
      }
    }

    // 2. Manager Side Panel mode (`vae` -> sibling `sae` header bar above the flex-1 body wrapper containing viewEl;
    //    real upstream wrapper chain xod->zod->q1->t1->qae->rae->vae is 10-14 levels deep, so walk up to 24 levels before [data-side-panel-body])
    let cur = viewEl;
    for (let depth = 0; depth < 24 && cur && cur.parentElement; depth++) {
      if (cur.hasAttribute && cur.hasAttribute("data-side-panel-body")) break;
      if (cur === document.body) break;
      let prev = cur.previousElementSibling;
      while (prev) {
        if (!prev.contains(viewEl) && !(prev.getAttribute && prev.getAttribute("data-mgy-ai-ui") === "1")) {
          const sidebarToggle = prev.querySelector ? prev.querySelector('[data-testid="sidebar-toggle"]') : null;
          const ariaLbl = prev.getAttribute ? (prev.getAttribute("aria-label") || "") : "";
          const isPaneHeader = !!(
            sidebarToggle ||
            (prev.classList && prev.classList.contains("browser-hole-opaque")) ||
            /\bheader$/i.test(ariaLbl.trim())
          );
          if (isPaneHeader) {
            let rightGroup = null;
            if (sidebarToggle) {
              let anc = sidebarToggle;
              while (anc && anc.parentElement && anc.parentElement !== prev) anc = anc.parentElement;
              if (anc && anc.parentElement === prev) rightGroup = anc;
            }
            if (!rightGroup && prev.children && prev.children.length >= 2) {
              for (let i = prev.children.length - 1; i >= 0; i--) {
                const ch = prev.children[i];
                if (ch.closest && ch.closest('[data-mgy-ai-ui="1"]')) continue;
                if (ch.querySelector && ch.querySelector("button")) {
                  rightGroup = ch;
                  break;
                }
              }
            }
            if (rightGroup) {
              return { mode: "header", host: prev, beforeNode: rightGroup };
            }
          }
        }
        prev = prev.previousElementSibling;
      }
      cur = cur.parentElement;
    }

    // 3. Generic inside-viewEl top-band right-cluster header detection
    const allBtns = Array.from(viewEl.querySelectorAll("button")).filter((b) => {
      if (!b || !b.isConnected) return false;
      if (b.closest('[data-mgy-ai-ui="1"]')) return false;
      if (contentRoot.contains(b)) return false;
      if (printRoot && printRoot.contains(b)) return false;
      const rect = b.getBoundingClientRect ? b.getBoundingClientRect() : null;
      if (rect && rect.width === 0 && rect.height === 0) return false;
      return true;
    });

    // Anchor header detection to the non-scrolling viewEl top band (never the scrolling contentRoot.top)
    const viewRect = viewEl.getBoundingClientRect ? viewEl.getBoundingClientRect() : null;
    let headerBtns = allBtns;
    if (viewRect && viewRect.height > 0) {
      headerBtns = allBtns.filter((b) => {
        const r = b.getBoundingClientRect();
        return r.top >= viewRect.top - 4 && r.bottom <= viewRect.top + 88;
      });
    }

    if (headerBtns.length > 0) {
      let rightmost = headerBtns[0];
      let maxRight = -Infinity;
      for (let i = 0; i < headerBtns.length; i++) {
        const r = headerBtns[i].getBoundingClientRect ? headerBtns[i].getBoundingClientRect().right : i;
        if (r >= maxRight) {
          maxRight = r;
          rightmost = headerBtns[i];
        }
      }
      const host = rightmost.parentElement;
      if (host && host !== viewEl) {
        const rightHalfCutoff = (viewRect && viewRect.width > 0) ? (viewRect.left + viewRect.width * 0.45) : -Infinity;
        const rightClusterBtns = headerBtns.filter((b) => {
          if (!Number.isFinite(rightHalfCutoff) || !b.getBoundingClientRect) return true;
          return b.getBoundingClientRect().left >= rightHalfCutoff;
        });
        const matchSet = rightClusterBtns.length > 0 ? rightClusterBtns : [rightmost];
        let clusterHost = host;
        if (host.parentElement && host.parentElement !== viewEl) {
          const nonUiHostChildren = Array.from(host.children).filter((c) => !c.closest('[data-mgy-ai-ui="1"]'));
          // Only escalate through a thin single-button wrapper when parent holds multiple right-side cluster buttons
          if (nonUiHostChildren.length === 1 && nonUiHostChildren[0] === rightmost) {
            const parentClusterHits = matchSet.filter((b) => host.parentElement.contains(b));
            if (parentClusterHits.length >= 2) {
              clusterHost = host.parentElement;
            }
          }
        }
        // Insert right before the first direct child of clusterHost that belongs to the right-side action cluster
        let firstActionChild = null;
        for (let i = 0; i < clusterHost.children.length; i++) {
          const ch = clusterHost.children[i];
          if (ch.closest('[data-mgy-ai-ui="1"]')) continue;
          if (matchSet.some((hb) => ch === hb || ch.contains(hb))) {
            firstActionChild = ch;
            break;
          }
        }
        return { mode: "header", host: clusterHost, beforeNode: firstActionChild };
      }
    }

    const fallbackAnchor = printRoot || contentRoot;
    if (fallbackAnchor && fallbackAnchor.parentElement) {
      return { mode: "fallback", host: fallbackAnchor.parentElement, beforeNode: fallbackAnchor };
    }
    return null;
  }

  function syncArtifactViewTranslatableAndAutoTranslate(viewEl, st, contentRoot) {
    if (!viewEl || !st || !contentRoot || !contentRoot.isConnected) return;
    const lang = effectiveTargetLang();
    if (!lang) {
      st.hasTranslatable = false;
      st.checkedSig = "";
      st.checkedLang = lang;
      st.checkedRoot = contentRoot;
      updateArtifactTranslateButtonUI(st);
      return;
    }
    if (st.mode === "translating" || st.mode === "translated") {
      updateArtifactTranslateButtonUI(st);
      return;
    }
    const curSig = computeArtifactContentSignature(contentRoot);
    if (st.checkedSig !== curSig || st.checkedLang !== lang || st.checkedRoot !== contentRoot) {
      st.checkedSig = curSig;
      st.checkedLang = lang;
      st.checkedRoot = contentRoot;
      if (isArtifactDocAlreadyTargetLang(contentRoot, lang)) {
        st.hasTranslatable = false;
      } else {
        const units = collectArtifactViewUnits(contentRoot, lang);
        st.hasTranslatable = (units.blockTasks.length > 0 || units.textTasks.length > 0);
      }
    }
    updateArtifactTranslateButtonUI(st);

    const docKey = lang + "|" + curSig;
    if (
      st.mode === "idle" &&
      st.hasTranslatable &&
      st.autoHandledKey !== docKey &&
      state.loaded &&
      (!state.status || state.status.available !== false)
    ) {
      st.autoHandledKey = docKey;
      toggleArtifactViewTranslate(viewEl, { auto: true });
    }
  }

  function mountArtifactViewTranslateButtons() {
    // Prune detached artifact views and clean up any sibling header buttons they owned
    for (const v of Array.from(activeArtifactViews)) {
      if (!v || !v.isConnected) {
        const oldSt = artifactViewStates.get(v);
        if (oldSt) {
          oldSt.opSeq++;
          if (oldSt.abortCtrl) { try { oldSt.abortCtrl.abort(); } catch (_) {} oldSt.abortCtrl = null; }
          if (oldSt.btn && oldSt.btn.isConnected) oldSt.btn.remove();
          if (oldSt.fallbackBar && oldSt.fallbackBar.isConnected) oldSt.fallbackBar.remove();
          oldSt.btn = null;
          oldSt.fallbackBar = null;
          oldSt.headerHost = null;
          oldSt.mountMode = "";
        }
        activeArtifactViews.delete(v);
      }
    }

    const views = document.querySelectorAll('[data-testid="artifact-view"]');
    if (!views.length) return;
    ensureArtifactTranslateStyles();

    views.forEach((viewEl) => {
      const contentRoot = getArtifactViewContentRoot(viewEl);
      if (!contentRoot) {
        // Reused [data-testid="artifact-view"] switched to .monaco-editor or empty view: clean up state & button
        const existingSt = artifactViewStates.get(viewEl);
        if (existingSt) {
          existingSt.opSeq++;
          if (existingSt.abortCtrl) { try { existingSt.abortCtrl.abort(); } catch (_) {} existingSt.abortCtrl = null; }
          existingSt.mode = "idle";
          existingSt.hasTranslatable = true;
          existingSt.checkedSig = "";
          existingSt.checkedLang = "";
          existingSt.checkedRoot = null;
          existingSt.autoHandledKey = "";
          existingSt.progressDone = 0;
          existingSt.progressTotal = 0;
          existingSt.contentRoot = null;
          existingSt.docSentinel = null;
          existingSt.translatedBlocks = [];
          existingSt.translatedTexts = [];
          existingSt.translatedSig = "";
          existingSt.mountMode = "";
          if (existingSt.btn && existingSt.btn.isConnected) existingSt.btn.remove();
          if (existingSt.fallbackBar && existingSt.fallbackBar.isConnected) existingSt.fallbackBar.remove();
          existingSt.btn = null;
          existingSt.fallbackBar = null;
          existingSt.headerHost = null;
        } else {
          const orphanBtn = viewEl.querySelector('[data-mgy-art-tr-btn="1"]');
          if (orphanBtn) orphanBtn.remove();
          const orphanBar = viewEl.querySelector(".mgy-art-tr-fallback-bar");
          if (orphanBar) orphanBar.remove();
        }
        return;
      }
      const st = getOrCreateArtifactViewState(viewEl);

      // Detect tab switch / in-place document refresh inside a reused [data-testid="artifact-view"]
      if (st.mode === "translated") {
        const curSig = computeArtifactContentSignature(contentRoot);
        if (st.contentRoot !== contentRoot || !isArtifactDocAlive(viewEl, contentRoot, st.docSentinel) || (st.translatedSig && curSig !== st.translatedSig)) {
          st.opSeq++;
          st.translatedBlocks = [];
          st.translatedTexts = [];
          st.translatedSig = "";
          st.docSentinel = null;
          st.checkedSig = "";
          st.checkedLang = "";
          st.checkedRoot = null;
          st.autoHandledKey = "";
          st.mode = "idle";
        }
      } else if (st.mode === "translating" && st.contentRoot) {
        if (st.contentRoot !== contentRoot || !isArtifactDocAlive(viewEl, contentRoot, st.docSentinel)) {
          st.opSeq++;
          if (st.abortCtrl) { try { st.abortCtrl.abort(); } catch (_) {} st.abortCtrl = null; }
          st.progressDone = 0;
          st.progressTotal = 0;
          st.translatedBlocks = [];
          st.translatedTexts = [];
          st.translatedSig = "";
          st.docSentinel = null;
          st.checkedSig = "";
          st.checkedLang = "";
          st.checkedRoot = null;
          st.autoHandledKey = "";
          st.mode = "idle";
        }
      }
      st.contentRoot = contentRoot;

      let btn = st.btn && st.btn.isConnected && (viewEl.contains(st.btn) || (st.headerHost && st.headerHost.contains(st.btn)))
        ? st.btn
        : viewEl.querySelector('[data-mgy-art-tr-btn="1"]');

      // Keep an already-mounted native header button in place without re-probing across scroll states
      if (btn && st.mountMode === "header" && btn.parentElement && btn.parentElement !== viewEl && !btn.closest(".mgy-art-tr-fallback-bar")) {
        st.btn = btn;
        syncArtifactViewTranslatableAndAutoTranslate(viewEl, st, contentRoot);
        return;
      }

      const mount = findArtifactViewHeaderMount(viewEl, contentRoot);
      if (!mount || !mount.host) return;

      // Clean up any stale button left in a persistent sibling pane header after artifact-view remounted
      if (!btn && mount.mode === "header" && mount.host.children) {
        for (let i = mount.host.children.length - 1; i >= 0; i--) {
          const ch = mount.host.children[i];
          if (ch.getAttribute && ch.getAttribute("data-mgy-art-tr-btn") === "1") {
            ch.remove();
          }
        }
      }

      if (!btn) {
        btn = document.createElement("button");
        btn.type = "button";
        btn.className = "mgy-art-tr-btn";
        btn.setAttribute("data-mgy-art-tr-btn", "1");
        btn.setAttribute("data-mgy-ai-ui", "1");
        ensureArtifactTranslateButtonChildren(btn);
        btn.addEventListener("pointerdown", (ev) => {
          ev.stopPropagation();
        });
        btn.addEventListener("mousedown", (ev) => {
          ev.stopPropagation();
        });
        btn.addEventListener("click", (ev) => {
          ev.preventDefault();
          ev.stopPropagation();
          if (btn.disabled) return;
          toggleArtifactViewTranslate(viewEl);
        });
      }
      st.btn = btn;
      st.mountMode = mount.mode;
      st.headerHost = mount.mode === "header" ? mount.host : null;

      if (mount.mode === "header") {
        if (btn.parentElement !== mount.host) {
          mount.host.insertBefore(btn, mount.beforeNode || null);
          if (st.fallbackBar && st.fallbackBar.isConnected) {
            st.fallbackBar.remove();
            st.fallbackBar = null;
          }
        }
      } else {
        if (!st.fallbackBar || !st.fallbackBar.isConnected || !viewEl.contains(st.fallbackBar)) {
          const bar = document.createElement("div");
          bar.className = "mgy-art-tr-fallback-bar";
          bar.setAttribute("data-mgy-ai-ui", "1");
          bar.appendChild(btn);
          mount.host.insertBefore(bar, mount.beforeNode || null);
          st.fallbackBar = bar;
        } else if (btn.parentElement !== st.fallbackBar) {
          st.fallbackBar.appendChild(btn);
        }
      }

      syncArtifactViewTranslatableAndAutoTranslate(viewEl, st, contentRoot);
    });
  }

  // ---- Desktop Sidebar Footer Widgets (Quota Card + Dedicated AI Translate Row) & Modal UI ----

  const QUOTA_COLLAPSE_KEY = "mgy_desktop_quota_collapsed";
  const quotaState = {
    groups: [],
    loading: false,
    error: "",
    lastFetchedAt: 0,
    collapsed: (() => {
      try { return localStorage.getItem(QUOTA_COLLAPSE_KEY) !== "0"; } catch (_) { return true; }
    })()
  };

  const QL = IS_EN ? {
    title: "Model Quota",
    titleShort: "Quota",
    refresh: "Refresh quota",
    loading: "Loading quota...",
    unavailable: "Quota unavailable",
    w5h: "5h",
    wWeek: "Week",
    w5hShort: "5h",
    wWeekShort: "W",
    expandTip: "Click to expand model quota details",
    engineOff: "Off",
    engineUnset: "Unset",
    engineBuiltin: "Built-in"
  } : IS_TR ? {
    title: "Model Kotası",
    titleShort: "Kota",
    refresh: "Kotayı yenile",
    loading: "Kota yükleniyor...",
    unavailable: "Kota alınamıyor",
    w5h: "5sa",
    wWeek: "Hafta",
    w5hShort: "5s",
    wWeekShort: "H",
    expandTip: "Model kota ayrıntılarını genişletmek için tıklayın",
    engineOff: "Kapalı",
    engineUnset: "Ayarlı değil",
    engineBuiltin: "Dahili"
  } : IS_JA ? {
    title: "残りクォータ",
    titleShort: "残枠",
    refresh: "クォータを更新",
    loading: "読み込み中...",
    unavailable: "取得できません",
    w5h: "5h",
    wWeek: "週",
    w5hShort: "5",
    wWeekShort: "週",
    expandTip: "クリックしてモデル残枠の詳細を表示",
    engineOff: "オフ",
    engineUnset: "未設定",
    engineBuiltin: "内蔵"
  } : IS_ZH_HANT ? {
    title: "模型剩餘額度",
    titleShort: "額度",
    refresh: "重新整理額度",
    loading: "載入額度中...",
    unavailable: "暫無額度資料",
    w5h: "5時",
    wWeek: "每週",
    w5hShort: "5",
    wWeekShort: "週",
    expandTip: "點擊展開模型剩餘額度詳情",
    engineOff: "已關閉",
    engineUnset: "未設定",
    engineBuiltin: "內建"
  } : {
    title: "模型剩余额度",
    titleShort: "额度",
    refresh: "刷新配额",
    loading: "加载额度中...",
    unavailable: "暂无额度数据",
    w5h: "5小时",
    wWeek: "每周",
    w5hShort: "5",
    wWeekShort: "周",
    expandTip: "点击展开模型剩余额度详情",
    engineOff: "已关闭",
    engineUnset: "未配置",
    engineBuiltin: "内置"
  };

  function shortEngineTag() {
    const anyOn = !!(state.prefs.titleTranslateEnabled || state.prefs.stepPlanTranslateEnabled || state.prefs.focusTranslateEnabled || state.prefs.stepDetailTranslateEnabled || state.prefs.chapterTitleTranslateEnabled || state.prefs.swarmTranslateEnabled || state.prefs.slashCommandTranslateEnabled || state.prefs.nextPromptEnabled);
    if (!anyOn) return QL.engineOff;
    if (!state.usingCustomEngine) {
      return String(state.prefs.engineMode || "").toLowerCase() === "builtin" ? QL.engineBuiltin : QL.engineUnset;
    }
    const base = String(state.prefs.customBaseUrl || "").toLowerCase();
    const mdl = String(state.prefs.customModel || state.modelName || "");
    if (base.includes("deepseek") || mdl.toLowerCase().includes("deepseek")) return "DeepSeek";
    if (base.includes("openrouter")) return "OpenRouter";
    if (base.includes("dashscope") || mdl.toLowerCase().includes("qwen")) return "Qwen";
    if (base.includes("siliconflow")) return "SiliconFlow";
    if (base.includes("127.0.0.1") || base.includes("localhost")) return "Ollama";
    if (state.prefs.engineMode === "anthropic") return "Claude";
    if (state.prefs.engineMode === "gemini") return "Gemini";
    return mdl ? mdl.slice(0, 12) : "Custom";
  }

  function updateFooterButtonDot() {
    const dot = document.getElementById("mgy-desktop-ai-dot");
    const btn = document.getElementById("mgy-desktop-ai-btn");
    const tag = document.getElementById("mgy-desktop-ai-tag");
    const rightWrap = document.getElementById("mgy-desktop-ai-status");
    if (!dot || !btn) return;
    // T5-014: Never flash "AI · 未配置" before /gateway/ai-assist/prefs resolves
    if (!state.loaded) {
      if (rightWrap) rightWrap.style.display = "none";
      if (tag) tag.textContent = "";
      return;
    }
    const anyOn = !!(state.prefs.titleTranslateEnabled || state.prefs.stepPlanTranslateEnabled || state.prefs.focusTranslateEnabled || state.prefs.stepDetailTranslateEnabled || state.prefs.chapterTitleTranslateEnabled || state.prefs.swarmTranslateEnabled || state.prefs.slashCommandTranslateEnabled || state.prefs.nextPromptEnabled);
    const isBuiltin = String(state.prefs.engineMode || "").toLowerCase() === "builtin";
    if (rightWrap) {
      rightWrap.style.display = anyOn ? "inline-flex" : "none";
    }
    dot.style.background = !anyOn ? "#64748b" : (state.usingCustomEngine ? "#22c55e" : (isBuiltin ? "#38bdf8" : "#f59e0b"));
    if (tag) tag.textContent = anyOn ? ("AI · " + shortEngineTag()) : "";
    btn.removeAttribute("title");
    btn.setAttribute("data-mgy-tip", L.modalTitle + (state.modelName ? (" (" + state.modelName + ")") : ""));
  }

  function shortGroupName(rawName) {
    const s = String(rawName || "").trim();
    if (/gemini/i.test(s)) return "Gemini";
    if (/claude/i.test(s) && /gpt/i.test(s)) return "Claude / GPT";
    if (/claude/i.test(s)) return "Claude";
    if (/gpt/i.test(s)) return "GPT";
    return s.replace(/模型群$/, "").trim() || s;
  }

  function compactGroupName(rawName) {
    const s = String(rawName || "").trim();
    if (/gemini/i.test(s)) return "Gemini";
    if (/claude/i.test(s) && /gpt/i.test(s)) return "Claude/GPT";
    if (/claude/i.test(s)) return "Claude";
    if (/gpt/i.test(s)) return "GPT";
    return shortGroupName(s).replace(/\s*\/\s*/g, "/");
  }

  function formatShortCountdown(resetTimeIso) {
    if (!resetTimeIso) return "";
    const ts = Date.parse(resetTimeIso);
    if (!Number.isFinite(ts)) return "";
    const nowMs = window.__mgyServerNow ? window.__mgyServerNow() : Date.now();
    const diffSec = Math.max(0, Math.floor((ts - nowMs) / 1000));
    if (diffSec < 60) return "";
    const days = Math.floor(diffSec / 86400);
    const hours = Math.floor((diffSec % 86400) / 3600);
    const mins = Math.floor((diffSec % 3600) / 60);
    const uDay = IS_EN ? "d" : (IS_TR ? "g" : (IS_JA ? "日" : "天"));
    const uHour = IS_EN ? "h" : (IS_TR ? "sa" : (IS_JA ? "時間" : (IS_ZH_HANT ? "時" : "时")));
    const uMin = IS_EN ? "m" : (IS_TR ? "dk" : "分");
    if (days > 0) return days + uDay + (hours > 0 ? (hours + uHour) : "");
    if (hours > 0) return hours + uHour + (mins > 0 ? (mins + uMin) : "");
    return mins + uMin;
  }

  function formatCompactWindowRatio(bucket, isFiveH, isWeekly) {
    if (!bucket) return "";
    if (!isFiveH && !isWeekly) {
      return String(bucket.displayName || bucket.window || "").slice(0, 2);
    }
    const total = isFiveH ? 5 : 7;
    const unit = isFiveH ? "5h" : "7d";
    const unitMs = isFiveH ? 3600000 : 86400000;
    const frac = typeof bucket.remainingFraction === "number" ? bucket.remainingFraction : null;
    const pct = frac !== null ? Math.max(0, Math.min(100, Math.round(frac * 100))) : null;
    if (bucket.resetTime) {
      const ts = Date.parse(bucket.resetTime);
      if (Number.isFinite(ts)) {
        const nowMs = window.__mgyServerNow ? window.__mgyServerNow() : Date.now();
        const diffMs = ts - nowMs;
        if (diffMs > 0) {
          const rem = Math.min(total, Math.max(0, Math.floor(diffMs / unitMs)));
          return rem + "/" + unit;
        }
        return (pct !== null && pct >= 100 ? total : 0) + "/" + unit;
      }
    }
    if (pct !== null && pct >= 100) {
      return total + "/" + unit;
    }
    return unit;
  }

  function quotaBarColor(pct) {
    if (pct <= 15) return "var(--mgy-dock-red, #dc2626)";
    if (pct < 40) return "var(--mgy-dock-orange, #b45309)";
    return "var(--mgy-dock-green, #15803d)";
  }

  function ensureDockStyles() {
    if (document.getElementById("mgy-desktop-dock-css")) return;
    const st = document.createElement("style");
    st.id = "mgy-desktop-dock-css";
    st.textContent = `
      @keyframes mgyQuotaSpin {
        from { transform: rotate(0deg); }
        to { transform: rotate(360deg); }
      }
      @keyframes mgyQuotaFadeIn {
        from { opacity: 0; transform: translateY(2px); }
        to { opacity: 1; transform: translateY(0); }
      }
      #mgy-desktop-sidebar-extras {
        --mgy-dock-ink: #18181b;
        --mgy-dock-ink-2: #52525b;
        --mgy-dock-ink-3: #71717a;
        --mgy-dock-line: #e4e4e7;
        --mgy-dock-hover-bg: rgba(24, 24, 27, 0.05);
        --mgy-dock-hover-ink: #18181b;
        --mgy-dock-track: rgba(24, 24, 27, 0.1);
        --mgy-dock-red: #b91c1c;
        --mgy-dock-orange: #b45309;
        --mgy-dock-green: #15803d;
        display: flex;
        flex-direction: column;
        gap: 8px;
        width: 100%;
        padding-top: 0;
        padding-bottom: 0;
        margin-top: 0;
        margin-bottom: 0;
        border-top: none;
        user-select: none;
        box-sizing: border-box;
      }
      /* Reuse Antigravity's native single 1px divider above the sidebar footer without duplicating a second border-top */
      .bg-sidebar .h-px:has(+ * #mgy-desktop-sidebar-extras) {
        height: 1px !important;
        min-height: 1px !important;
        max-height: 1px !important;
        border: none !important;
        background-color: var(--card-edge, var(--border, #e4e4e7)) !important;
      }
      body.dark .bg-sidebar .h-px:has(+ * #mgy-desktop-sidebar-extras),
      body.dark-theme .bg-sidebar .h-px:has(+ * #mgy-desktop-sidebar-extras),
      body.theme-dark .bg-sidebar .h-px:has(+ * #mgy-desktop-sidebar-extras),
      html.dark .bg-sidebar .h-px:has(+ * #mgy-desktop-sidebar-extras),
      html.dark-theme .bg-sidebar .h-px:has(+ * #mgy-desktop-sidebar-extras),
      html.theme-dark .bg-sidebar .h-px:has(+ * #mgy-desktop-sidebar-extras),
      [data-theme="dark"] .bg-sidebar .h-px:has(+ * #mgy-desktop-sidebar-extras) {
        background-color: var(--card-edge, rgba(148, 179, 218, 0.28)) !important;
      }
      body.dark #mgy-desktop-sidebar-extras,
      body.dark-theme #mgy-desktop-sidebar-extras,
      body.theme-dark #mgy-desktop-sidebar-extras,
      html.dark #mgy-desktop-sidebar-extras,
      html.dark-theme #mgy-desktop-sidebar-extras,
      html.theme-dark #mgy-desktop-sidebar-extras,
      [data-theme="dark"] #mgy-desktop-sidebar-extras {
        --mgy-dock-ink: #f4f4f5;
        --mgy-dock-ink-2: #a1a1aa;
        --mgy-dock-ink-3: #71717a;
        --mgy-dock-line: rgba(255, 255, 255, 0.09);
        --mgy-dock-hover-bg: rgba(255, 255, 255, 0.07);
        --mgy-dock-hover-ink: #ffffff;
        --mgy-dock-track: rgba(255, 255, 255, 0.12);
        --mgy-dock-red: #f87171;
        --mgy-dock-orange: #fbbf24;
        --mgy-dock-green: #4ade80;
      }
      #mgy-desktop-quota-card {
        display: flex;
        flex-direction: column;
        border-radius: var(--agy-radius-card, 19px);
        padding: 8px;
        background: transparent;
        box-sizing: border-box;
        cursor: pointer;
        transition: background-color 180ms cubic-bezier(0.22, 1, 0.36, 1);
      }
      #mgy-desktop-quota-card:hover {
        background: var(--sidebar-muted, var(--mgy-dock-hover-bg));
      }
      #mgy-desktop-quota-card.is-collapsed {
        padding: 8px;
        cursor: pointer;
      }
      #mgy-desktop-quota-card.is-collapsed .mgy-dock-qhdr {
        display: none;
      }
      .mgy-dock-qhdr {
        display: flex;
        align-items: center;
        justify-content: space-between;
        gap: 4px;
        min-height: 20px;
        flex-wrap: nowrap;
      }
      .mgy-dock-qtitle-btn {
        display: flex;
        align-items: center;
        gap: 8px;
        min-width: 0;
        flex: 1 1 auto;
        background: transparent;
        border: none;
        padding: 0;
        color: var(--foreground, var(--mgy-dock-ink));
        cursor: pointer;
        text-align: left;
        font-family: inherit;
        font-size: var(--text-base, 0.875rem);
        line-height: var(--text-base--line-height, calc(1.25 / 0.875));
        font-weight: 400;
        white-space: nowrap;
        overflow: hidden;
        transition: color 160ms cubic-bezier(0.22, 1, 0.36, 1);
      }
      .mgy-dock-qtitle-btn:hover {
        color: var(--mgy-dock-hover-ink);
      }
      #mgy-desktop-quota-chevron {
        flex: 0 0 auto;
        width: 16px;
        height: 16px;
        opacity: 0.88;
        display: inline-flex;
        align-items: center;
        justify-content: center;
        transition: transform 280ms cubic-bezier(0.34, 1.32, 0.64, 1), opacity 160ms ease;
      }
      #mgy-desktop-quota-chevron svg {
        width: 16px;
        height: 16px;
        display: block;
      }
      #mgy-desktop-quota-card.is-collapsed #mgy-desktop-quota-chevron {
        transform: rotate(180deg);
      }
      #mgy-desktop-quota-title {
        flex: 0 0 auto;
        white-space: nowrap;
      }
      #mgy-desktop-quota-summary {
        display: none;
      }
      #mgy-desktop-quota-compact {
        display: none;
        flex-direction: column;
        gap: 8px;
        width: 100%;
        background: transparent;
        border: none;
        padding: 0;
        margin: 0;
        color: var(--mgy-dock-ink);
        cursor: pointer;
        text-align: left;
        font-family: inherit;
      }
      #mgy-desktop-quota-card.is-collapsed #mgy-desktop-quota-compact {
        display: flex;
        animation: mgyQuotaFadeIn 160ms cubic-bezier(0.22, 1, 0.36, 1);
      }
      .mgy-dock-qcompact-row {
        display: grid;
        grid-template-columns: minmax(0, 1fr) 5.5em 5.5em;
        align-items: baseline;
        column-gap: 8px;
        width: 100%;
        font-size: calc(12px * var(--app-font-scale, 1));
        line-height: 1.35;
        font-variant-numeric: tabular-nums;
      }
      .mgy-dock-qcompact-name {
        font-weight: 560;
        color: var(--mgy-dock-ink);
        white-space: nowrap;
        overflow: hidden;
        text-overflow: ellipsis;
      }
      .mgy-dock-qcompact-cell {
        display: inline-flex;
        align-items: baseline;
        justify-content: flex-end;
        gap: 3px;
        white-space: nowrap;
      }
      .mgy-dock-qcompact-pct {
        font-weight: 600;
        color: var(--mgy-dock-ink-2);
      }
      .mgy-dock-qcompact-unit {
        font-size: var(--mgy-fs-sm, calc(0.8125rem * var(--app-font-scale, 1)));
        font-weight: 400;
        color: var(--mgy-dock-ink-3);
        min-width: 2.35em;
        text-align: left;
      }
      .mgy-dock-qcompact-empty {
        font-size: var(--mgy-fs-sm, calc(0.8125rem * var(--app-font-scale, 1)));
        line-height: 1.35;
        color: var(--mgy-dock-ink-3);
      }
      #mgy-desktop-quota-refresh {
        flex: 0 0 auto;
        width: calc(24px * var(--app-font-scale, 1));
        height: calc(24px * var(--app-font-scale, 1));
        display: inline-flex;
        align-items: center;
        justify-content: center;
        background: transparent;
        border: none;
        color: var(--mgy-dock-ink-3);
        cursor: pointer;
        padding: 0;
        margin-right: 0;
        border-radius: var(--agy-radius-field, 18px);
        line-height: 1;
        transition: background-color 160ms cubic-bezier(0.22, 1, 0.36, 1), color 160ms cubic-bezier(0.22, 1, 0.36, 1), transform 200ms cubic-bezier(0.34, 1.32, 0.64, 1);
      }
      #mgy-desktop-quota-refresh svg {
        width: calc(13.5px * var(--app-font-scale, 1));
        height: calc(13.5px * var(--app-font-scale, 1));
        display: block;
      }
      #mgy-desktop-quota-refresh:hover {
        color: var(--mgy-dock-hover-ink);
        background: var(--mgy-dock-hover-bg);
      }
      #mgy-desktop-quota-refresh:active {
        transform: scale(0.92);
      }
      #mgy-desktop-quota-refresh.is-spinning svg {
        animation: mgyQuotaSpin 760ms linear infinite;
      }
      /* Zero-cut Grid Accordion Collapse (Lucian #023/#044) */
      #mgy-desktop-quota-collapse {
        display: grid;
        grid-template-rows: 1fr;
        transition: grid-template-rows 280ms cubic-bezier(0.22, 1, 0.36, 1);
      }
      #mgy-desktop-quota-card.is-collapsed #mgy-desktop-quota-collapse {
        display: none;
        grid-template-rows: 0fr;
      }
      #mgy-desktop-quota-card:not(.is-collapsed) #mgy-desktop-quota-body {
        animation: mgyQuotaFadeIn 180ms cubic-bezier(0.22, 1, 0.36, 1);
      }
      #mgy-desktop-quota-collapse > div {
        overflow: hidden;
        min-height: 0;
      }
      #mgy-desktop-quota-body {
        display: flex;
        flex-direction: column;
        gap: 8px;
        padding-top: 8px;
        padding-bottom: 0;
        opacity: 1;
        transform: translateY(0);
        transition: opacity 220ms cubic-bezier(0.22, 1, 0.36, 1) 40ms, transform 260ms cubic-bezier(0.22, 1, 0.36, 1) 40ms;
      }
      #mgy-desktop-quota-card.is-collapsed #mgy-desktop-quota-body {
        opacity: 0;
        transform: translateY(-4px);
        transition: opacity 120ms ease, transform 160ms ease;
      }
      .mgy-dock-qgroup {
        display: flex;
        flex-direction: column;
        gap: 8px;
      }
      .mgy-dock-qgroup-name {
        font-size: var(--mgy-fs-sm, calc(0.8125rem * var(--app-font-scale, 1)));
        font-weight: 600;
        letter-spacing: 0.01em;
        color: var(--mgy-dock-ink-2);
        display: flex;
        align-items: center;
        justify-content: space-between;
      }
      .mgy-dock-qrow {
        display: grid;
        grid-template-columns: 3.1em minmax(28px, 1fr) 2.8em minmax(5.0em, max-content);
        align-items: center;
        column-gap: 6px;
        width: 100%;
        font-size: var(--mgy-fs-sm, calc(0.8125rem * var(--app-font-scale, 1)));
        line-height: 1.3;
        font-variant-numeric: tabular-nums;
      }
      .mgy-dock-qwin {
        min-width: 0;
        color: var(--mgy-dock-ink-3);
        white-space: nowrap;
        overflow: hidden;
        text-overflow: ellipsis;
      }
      .mgy-dock-qtrack {
        width: 100%;
        min-width: 0;
        height: 3.5px;
        border-radius: 999px;
        background: var(--mgy-dock-track);
        overflow: hidden;
      }
      .mgy-dock-qfill {
        height: 100%;
        border-radius: 999px;
        transition: width 420ms cubic-bezier(0.22, 1, 0.36, 1), background-color 240ms ease;
      }
      .mgy-dock-qval {
        min-width: 0;
        text-align: right;
        font-variant-numeric: tabular-nums;
        font-size: var(--mgy-fs-sm, calc(0.8125rem * var(--app-font-scale, 1)));
        font-weight: 600;
        color: var(--mgy-dock-ink-2);
        white-space: nowrap;
      }
      .mgy-dock-qval.is-low {
        color: var(--mgy-dock-red);
      }
      .mgy-dock-qcd {
        text-align: right;
        font-size: var(--mgy-fs-sm, calc(0.8125rem * var(--app-font-scale, 1)));
        color: var(--mgy-dock-ink-3);
        font-variant-numeric: tabular-nums;
        white-space: nowrap;
      }
      /* Native-weight Settings Center Row — matches Antigravity footer buttons seamlessly */
      #mgy-desktop-ai-btn {
        width: 100%;
        display: flex;
        align-items: center;
        justify-content: space-between;
        gap: 8px;
        background: transparent;
        color: var(--mgy-dock-ink);
        border: none;
        border-radius: var(--agy-radius-field, 18px);
        padding: 6px 8px;
        font-size: var(--mgy-fs-base, calc(0.875rem * var(--app-font-scale, 1)));
        font-weight: 500;
        line-height: 1.3;
        cursor: pointer;
        text-align: left;
        transition: background-color 160ms cubic-bezier(0.16, 1, 0.3, 1), color 160ms cubic-bezier(0.16, 1, 0.3, 1), transform 200ms cubic-bezier(0.34, 1.32, 0.64, 1);
      }
      #mgy-desktop-ai-btn:hover {
        background: var(--mgy-dock-hover-bg);
        color: var(--mgy-dock-hover-ink);
      }
      #mgy-desktop-ai-btn:active {
        transform: scale(0.985);
      }
      #mgy-desktop-ai-status {
        display: inline-flex;
        align-items: center;
        gap: 5px;
        flex: 0 0 auto;
        font-size: var(--mgy-fs-sm, calc(0.8125rem * var(--app-font-scale, 1)));
        color: var(--mgy-dock-ink-3);
      }
      #mgy-desktop-ai-dot {
        width: 5px;
        height: 5px;
        border-radius: 999px;
        background: var(--mgy-dock-ink-3);
        display: inline-block;
        transition: background-color 200ms ease;
      }
      @media (prefers-reduced-motion: reduce) {
        #mgy-desktop-quota-collapse, #mgy-desktop-quota-body, #mgy-desktop-quota-chevron,
        #mgy-desktop-quota-summary, #mgy-desktop-quota-compact, #mgy-desktop-quota-refresh svg, .mgy-dock-qfill {
          animation: none !important;
          transition: none !important;
        }
      }
    `;
    document.head.appendChild(st);
  }

  function renderQuotaCard() {
    const card = document.getElementById("mgy-desktop-quota-card");
    const body = document.getElementById("mgy-desktop-quota-body");
    const summary = document.getElementById("mgy-desktop-quota-summary");
    const compact = document.getElementById("mgy-desktop-quota-compact");
    const titleEl = document.getElementById("mgy-desktop-quota-title");
    const refreshBtn = document.getElementById("mgy-desktop-quota-refresh");
    if (!body) return;

    if (card) {
      card.classList.toggle("is-collapsed", !!quotaState.collapsed);
      card.removeAttribute("title");
      card.removeAttribute("data-mgy-tip");
    }

    if (titleEl) {
      titleEl.textContent = QL.title;
      titleEl.removeAttribute("title");
    }

    if (refreshBtn) {
      refreshBtn.classList.toggle("is-spinning", !!quotaState.loading);
      refreshBtn.disabled = !!quotaState.loading;
    }

    const groups = Array.isArray(quotaState.groups) ? quotaState.groups : [];

    if (summary) {
      summary.textContent = "";
      summary.classList.remove("has-data");
    }

    // Two-row compact summary when collapsed:
    // Gemini       89% 3/5h    86% 5/7d
    // Claude/GPT  100% 5/5h   100% 7/7d
    if (compact) {
      compact.textContent = "";
      if (!groups.length) {
        const emptyEl = document.createElement("div");
        emptyEl.className = "mgy-dock-qcompact-empty";
        emptyEl.textContent = QL.title + " — " + (quotaState.loading ? QL.loading : (quotaState.error || QL.unavailable));
        compact.appendChild(emptyEl);
      } else {
        const appendCell = (rowEl, bucket, unitLabel) => {
          const cell = document.createElement("span");
          cell.className = "mgy-dock-qcompact-cell";
          if (bucket && typeof bucket.remainingFraction === "number") {
            const pct = Math.max(0, Math.min(100, Math.round(bucket.remainingFraction * 100)));
            const pctEl = document.createElement("span");
            pctEl.className = "mgy-dock-qcompact-pct";
            pctEl.style.color = pct <= 15 ? "var(--mgy-dock-red)" : (pct < 40 ? "var(--mgy-dock-orange)" : "var(--mgy-dock-ink-2)");
            pctEl.textContent = pct + "%";
            const unitEl = document.createElement("span");
            unitEl.className = "mgy-dock-qcompact-unit";
            unitEl.textContent = unitLabel;
            cell.appendChild(pctEl);
            cell.appendChild(unitEl);
          }
          rowEl.appendChild(cell);
        };

        groups.forEach((g) => {
          const buckets = Array.isArray(g.buckets) ? g.buckets : [];
          if (!buckets.length) return;
          const fiveH = buckets.find((b) => String(b.window || b.bucketId || "").toLowerCase().includes("5h"));
          const weekly = buckets.find((b) => String(b.window || b.bucketId || "").toLowerCase().includes("week"));
          const firstBucket = fiveH || (!weekly ? buckets[0] : null);
          const secondBucket = weekly || (buckets.length > 1 && buckets[1] !== firstBucket ? buckets[1] : null);
          const firstUnit = formatCompactWindowRatio(firstBucket, !!fiveH, false);
          const secondUnit = formatCompactWindowRatio(secondBucket, false, !!weekly);

          const cRow = document.createElement("div");
          cRow.className = "mgy-dock-qcompact-row";
          const nameEl = document.createElement("span");
          nameEl.className = "mgy-dock-qcompact-name";
          nameEl.textContent = compactGroupName(g.displayName);
          cRow.appendChild(nameEl);
          appendCell(cRow, firstBucket, firstUnit);
          appendCell(cRow, secondBucket, secondUnit);
          compact.appendChild(cRow);
        });
      }
    }

    body.textContent = "";

    if (!groups.length) {
      const empty = document.createElement("div");
      empty.style.cssText = "font-size:calc(11px * var(--app-font-scale, 1));color:var(--mgy-dock-ink-3);padding:2px 0;";
      empty.textContent = quotaState.loading ? QL.loading : (quotaState.error || QL.unavailable);
      body.appendChild(empty);
      return;
    }

    groups.forEach((g) => {
      const buckets = Array.isArray(g.buckets) ? g.buckets : [];
      if (!buckets.length) return;

      const grpWrap = document.createElement("div");
      grpWrap.className = "mgy-dock-qgroup";

      const gTitle = document.createElement("div");
      gTitle.className = "mgy-dock-qgroup-name";
      gTitle.textContent = shortGroupName(g.displayName);
      grpWrap.appendChild(gTitle);

      // Show 5h first then weekly (or preserve order if custom)
      const ordered = buckets.slice().sort((a, b) => {
        const aw = String(a.window || a.bucketId || "").toLowerCase();
        const bw = String(b.window || b.bucketId || "").toLowerCase();
        const ar = aw.includes("5h") ? 0 : (aw.includes("week") ? 1 : 2);
        const br = bw.includes("5h") ? 0 : (bw.includes("week") ? 1 : 2);
        return ar - br;
      });

      ordered.forEach((bk) => {
        const frac = typeof bk.remainingFraction === "number" ? bk.remainingFraction : 0;
        const pct = Math.max(0, Math.min(100, Math.round(frac * 100)));
        const win = String(bk.window || bk.bucketId || "").toLowerCase();
        const winLabel = win.includes("5h") ? QL.w5h : (win.includes("week") ? QL.wWeek : (bk.displayName || win));
        const cd = pct < 100 ? formatShortCountdown(bk.resetTime) : "";
        const color = quotaBarColor(pct);

        const row = document.createElement("div");
        row.className = "mgy-dock-qrow";

        const lbl = document.createElement("span");
        lbl.className = "mgy-dock-qwin";
        lbl.textContent = winLabel;

        const track = document.createElement("div");
        track.className = "mgy-dock-qtrack";
        const fill = document.createElement("div");
        fill.className = "mgy-dock-qfill";
        fill.style.width = `${pct}%`;
        fill.style.background = color;
        track.appendChild(fill);

        const val = document.createElement("span");
        val.className = "mgy-dock-qval" + (pct <= 15 ? " is-low" : "");
        val.textContent = pct + "%";

        row.appendChild(lbl);
        row.appendChild(track);
        row.appendChild(val);

        const cdEl = document.createElement("span");
        cdEl.className = "mgy-dock-qcd";
        cdEl.textContent = cd;
        row.appendChild(cdEl);

        grpWrap.appendChild(row);
      });

      body.appendChild(grpWrap);
    });
  }

  async function fetchQuotaSummary(forceRefresh) {
    if (quotaState.loading) return;
    quotaState.loading = true;
    quotaState.error = "";
    renderQuotaCard();
    try {
      const res = await fetch("/exa.language_server_pb.LanguageServerService/RetrieveUserQuotaSummary", {
        method: "POST",
        credentials: "same-origin",
        headers: {
          "Content-Type": "application/json",
          "Connect-Protocol-Version": "1"
        },
        body: JSON.stringify({ forceRefresh: !!forceRefresh })
      });
      if (!res.ok) throw new Error("HTTP " + res.status);
      const data = await res.json();
      const groups = data && data.response && Array.isArray(data.response.groups) ? data.response.groups : [];
      quotaState.groups = groups;
      quotaState.lastFetchedAt = Date.now();
    } catch (_) {
      if (!quotaState.groups.length) quotaState.error = QL.unavailable;
    } finally {
      quotaState.loading = false;
      renderQuotaCard();
    }
  }
  window.__mgyRefreshSidebarQuota = () => fetchQuotaSummary(true);

  function mountFooterButton() {
    if (document.getElementById("mgy-desktop-sidebar-extras")) return true;
    let row = document.getElementById("mgy-desktop-footer-row");
    if (!row && typeof window.__mgyMountLangControl === "function") {
      try { window.__mgyMountLangControl(); } catch (_) {}
      row = document.getElementById("mgy-desktop-footer-row");
    }
    if (!row || !row.parentElement) return false;
    ensureDockStyles();

    const extras = document.createElement("div");
    extras.id = "mgy-desktop-sidebar-extras";
    extras.setAttribute("data-mgy-ai-ui", "1");

    // 1. Minimalist Architectural Quota Dock (smooth grid-template-rows collapse, zero boxy border)
    const quotaCard = document.createElement("div");
    quotaCard.id = "mgy-desktop-quota-card";
    if (quotaState.collapsed) quotaCard.classList.add("is-collapsed");

    const qHdr = document.createElement("div");
    qHdr.className = "mgy-dock-qhdr";

    const qTitleBtn = document.createElement("button");
    qTitleBtn.type = "button";
    qTitleBtn.className = "mgy-dock-qtitle-btn";
    const qChevron = document.createElement("span");
    qChevron.id = "mgy-desktop-quota-chevron";
    qChevron.innerHTML = `<svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="m6 9 6 6 6-6"/></svg>`;
    const qTitleTxt = document.createElement("span");
    qTitleTxt.id = "mgy-desktop-quota-title";
    qTitleTxt.textContent = quotaState.collapsed ? QL.titleShort : QL.title;
    const qSummary = document.createElement("span");
    qSummary.id = "mgy-desktop-quota-summary";
    qTitleBtn.appendChild(qChevron);
    qTitleBtn.appendChild(qTitleTxt);
    qTitleBtn.appendChild(qSummary);

    const qRefresh = document.createElement("button");
    qRefresh.id = "mgy-desktop-quota-refresh";
    qRefresh.type = "button";
    qRefresh.setAttribute("data-mgy-tip", QL.refresh);
    qRefresh.setAttribute("aria-label", QL.refresh);
    qRefresh.innerHTML = `<svg width="13.5" height="13.5" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M21 12a9 9 0 1 1-9-9c2.52 0 4.93 1 6.74 2.74L21 8"/><path d="M21 3v5h-5"/></svg>`;
    qRefresh.addEventListener("click", (ev) => {
      ev.preventDefault();
      ev.stopPropagation();
      fetchQuotaSummary(true);
    });

    qHdr.appendChild(qTitleBtn);
    qHdr.appendChild(qRefresh);

    const qCollapse = document.createElement("div");
    qCollapse.id = "mgy-desktop-quota-collapse";
    const qCollapseInner = document.createElement("div");
    const qBody = document.createElement("div");
    qBody.id = "mgy-desktop-quota-body";
    qCollapseInner.appendChild(qBody);
    qCollapse.appendChild(qCollapseInner);

    const qCompact = document.createElement("button");
    qCompact.id = "mgy-desktop-quota-compact";
    qCompact.type = "button";
    qCompact.setAttribute("aria-label", QL.expandTip);

    quotaCard.addEventListener("click", (ev) => {
      const target = ev && ev.target;
      if (target && target.closest && target.closest("#mgy-desktop-cockpit-btn, #mgy-desktop-quota-refresh")) {
        return;
      }
      ev.preventDefault();
      ev.stopPropagation();
      quotaState.collapsed = !quotaState.collapsed;
      try { localStorage.setItem(QUOTA_COLLAPSE_KEY, quotaState.collapsed ? "1" : "0"); } catch (_) {}
      renderQuotaCard();
    });

    quotaCard.appendChild(qHdr);
    quotaCard.appendChild(qCollapse);
    quotaCard.appendChild(qCompact);

    // 2. Native-Weight Settings Center Entry Row (clean hover row matching sidebar footer)
    const btn = document.createElement("button");
    btn.id = "mgy-desktop-ai-btn";
    btn.type = "button";

    const settingsCenterLabel = IS_EN ? "AnGe-Gravity Center" : (IS_TR ? "AnGe-Gravity Merkezi" : (IS_JA ? "AnGe-Gravity 設定" : (IS_ZH_HANT ? "AnGe-Gravity 設定中心" : "AnGe-Gravity 设置中心")));
    const leftWrap = document.createElement("span");
    leftWrap.style.cssText = "display:inline-flex;align-items:center;gap:8px;min-width:0;";
    leftWrap.innerHTML = `<svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round" style="flex:0 0 auto;opacity:0.78;"><line x1="4" y1="21" x2="4" y2="14"></line><line x1="4" y1="10" x2="4" y2="3"></line><line x1="12" y1="21" x2="12" y2="12"></line><line x1="12" y1="8" x2="12" y2="3"></line><line x1="20" y1="21" x2="20" y2="16"></line><line x1="20" y1="12" x2="20" y2="3"></line><line x1="1" y1="14" x2="7" y2="14"></line><line x1="9" y1="8" x2="15" y2="8"></line><line x1="17" y1="16" x2="23" y2="16"></line></svg>`;
    const txt = document.createElement("span");
    txt.style.cssText = "white-space:nowrap;overflow:hidden;text-overflow:ellipsis;";
    txt.textContent = settingsCenterLabel;
    leftWrap.appendChild(txt);

    const rightWrap = document.createElement("span");
    rightWrap.id = "mgy-desktop-ai-status";
    rightWrap.style.display = "none";
    const dot = document.createElement("span");
    dot.id = "mgy-desktop-ai-dot";
    const tag = document.createElement("span");
    tag.id = "mgy-desktop-ai-tag";
    tag.textContent = "";
    rightWrap.appendChild(dot);
    rightWrap.appendChild(tag);

    btn.appendChild(leftWrap);
    btn.appendChild(rightWrap);
    btn.addEventListener("click", (ev) => {
      ev.preventDefault();
      ev.stopPropagation();
      if (typeof window.__mgyOpenSettingsCenter === "function") {
        window.__mgyOpenSettingsCenter("ai");
      } else {
        openModal();
      }
    });

    extras.appendChild(quotaCard);
    row.parentElement.insertBefore(extras, row);

    updateFooterButtonDot();
    renderQuotaCard();
    if (!quotaState.lastFetchedAt || Date.now() - quotaState.lastFetchedAt > 180000) {
      fetchQuotaSummary(false);
    }
    return true;
  }

  function isDarkTheme() {
    const body = document.body;
    if (body && (body.classList.contains("dark") || body.classList.contains("dark-theme") || body.classList.contains("theme-dark"))) {
      return true;
    }
    const html = document.documentElement;
    if (html && (html.classList.contains("dark") || html.classList.contains("dark-theme") || html.classList.contains("theme-dark"))) {
      return true;
    }
    const cs = body ? (getComputedStyle(body).backgroundColor || "") : "";
    const m = cs.match(/\d+/g);
    if (m && m.length >= 3) {
      return (Number(m[0]) + Number(m[1]) + Number(m[2])) / 3 < 128;
    }
    return true;
  }

  function ensureModalStyles() {
    if (document.getElementById("mgy-desktop-ai-styles")) return;
    const style = document.createElement("style");
    style.id = "mgy-desktop-ai-styles";
    style.textContent = `
      #mgy-ai-backdrop { position:fixed;inset:0;z-index:99990;background:rgba(7,13,26,0.56);backdrop-filter:blur(14px);-webkit-backdrop-filter:blur(14px);display:flex;align-items:center;justify-content:center;padding:8px; }
      #mgy-ai-modal { width:min(calc(760px * var(--app-font-scale, 1)),96vw);max-height:88vh;border-radius:var(--agy-radius-panel, 21px);display:flex;flex-direction:column;overflow:hidden;box-shadow:0 24px 64px rgba(4,10,22,0.52);font-family:inherit;font-size:var(--text-base, calc(0.875rem * var(--app-font-scale, 1))); }
      #mgy-ai-modal.dark { background:var(--mgy-surface,#1e293b);color:var(--mgy-ink,#edf2f7);border:1px solid var(--mgy-line-strong,rgba(148,179,218,0.36));box-shadow:0 28px 72px rgba(4,10,22,0.75), 0 0 0 1px rgba(148,179,218,0.22), inset 0 1px 0 rgba(255,255,255,0.08); }
      #mgy-ai-modal.light { background:var(--mgy-surface,#ffffff);color:var(--mgy-ink,#18181b);border:1px solid var(--mgy-border,#e4e4e7); }
      .mgy-ai-hdr { display:flex;align-items:center;justify-content:space-between;gap:8px;padding:8px;border-bottom:1px solid var(--mgy-line,#e4e4e7); }
      .mgy-ai-tabs { display:flex;gap:8px;padding:8px 8px 0;border-bottom:1px solid var(--mgy-line,#e4e4e7); }
      .mgy-ai-tab { background:transparent;border:none;color:inherit;opacity:0.65;padding:8px;cursor:pointer;font-family:inherit;font-size:var(--mgy-fs-base, calc(0.875rem * var(--app-font-scale, 1)));font-weight:500;border-bottom:2px solid transparent;white-space:nowrap;flex-shrink:0; }
      .mgy-ai-tab.active { opacity:1;border-bottom-color:var(--mgy-accent,#0f766e); }
      .mgy-ai-body { padding:8px;overflow-y:auto;scrollbar-width:none !important;-ms-overflow-style:none !important;flex:1 1 auto;display:flex;flex-direction:column;gap:16px; }
      .mgy-ai-body::-webkit-scrollbar, .mgy-ai-models-scroll::-webkit-scrollbar { display:none !important;width:0 !important;height:0 !important; }
      .mgy-ai-models-scroll { scrollbar-width:none !important;-ms-overflow-style:none !important; }
      .mgy-ai-card { border:1px solid var(--border,var(--mgy-border,#e4e4e7));background:transparent;box-shadow:none;border-radius:var(--agy-radius-card, 19px);padding:8px;display:flex;flex-direction:column;gap:8px;flex-shrink:0;transition:border-color 180ms cubic-bezier(0.16,1,0.3,1); }
      .mgy-ai-row { display:flex;align-items:center;justify-content:space-between;gap:8px;padding:0; }
      .mgy-ai-row + .mgy-ai-row { border-top:1px solid var(--border,var(--mgy-line,rgba(255,255,255,0.075)));padding-top:8px; }
      .mgy-ai-row > .mgy-ai-label { flex:0 0 auto;white-space:nowrap; }
      .mgy-ai-label { font-weight:500;font-size:var(--text-base, calc(0.875rem * var(--app-font-scale, 1)));line-height:1.35;color:var(--mgy-ink,var(--foreground,inherit));display:flex;align-items:center;gap:8px;flex-wrap:wrap;letter-spacing:-0.01em; }
      .mgy-ai-sub { font-size:var(--text-sm, calc(0.75rem * var(--app-font-scale, 1)));color:var(--mgy-ink-3,#71717a);margin-top:4px;line-height:1.48; }
      .mgy-ai-input, .mgy-ai-select { width:100%;box-sizing:border-box;min-height:calc(32px * var(--app-font-scale, 1));padding:calc(5px * var(--app-font-scale, 1)) 8px;border-radius:var(--agy-radius-field, 18px);border:1px solid var(--border,var(--mgy-border,#e4e4e7));background:var(--background,var(--mgy-surface,#ffffff));color:var(--foreground,var(--mgy-ink,inherit));font-family:inherit;font-size:calc(0.8125rem * var(--app-font-scale, 1));outline:none;transition:border-color 160ms cubic-bezier(0.22,1,0.36,1),box-shadow 160ms cubic-bezier(0.22,1,0.36,1); }
      .mgy-ai-select { border-color:transparent;background:var(--secondary,var(--mgy-surface-hover));color:var(--secondary-foreground,var(--mgy-ink-2)); }
      .mgy-ai-select option { background:var(--mgy-popover,var(--popover,#2b3b52));color:var(--mgy-ink,var(--foreground,inherit)); }
      .mgy-ai-input:focus, .mgy-ai-select:focus { border-color:var(--primary,var(--mgy-accent,#0f766e));box-shadow:0 0 0 3px var(--accent,var(--mgy-accent-soft,rgba(15,118,110,0.09))); }
      .mgy-ai-chips { display:flex;flex-wrap:wrap;gap:8px; }
      .mgy-ai-chip { padding:calc(4px * var(--app-font-scale, 1)) 8px;border-radius:var(--agy-radius-field, 18px);border:1px solid var(--border,var(--mgy-line,rgba(255,255,255,0.08)));background:transparent;color:var(--secondary-foreground,var(--mgy-ink-2,#a1a1aa));font-family:inherit;font-size:var(--text-sm, calc(0.75rem * var(--app-font-scale, 1)));font-weight:400;white-space:nowrap;flex-shrink:0;cursor:pointer;transition:border-color 160ms cubic-bezier(0.22,1,0.36,1),background-color 160ms cubic-bezier(0.22,1,0.36,1),color 160ms cubic-bezier(0.22,1,0.36,1),transform 200ms cubic-bezier(0.34,1.32,0.64,1); }
      .mgy-ai-chip:hover { background:var(--secondary,var(--mgy-surface-hover,rgba(255,255,255,0.055)));color:var(--foreground,var(--mgy-ink,inherit)); }
      .mgy-ai-chip:active { transform:scale(0.96); }
      .mgy-ai-chip.active { border-color:var(--primary,var(--mgy-accent,#0f766e));background:var(--accent,var(--mgy-accent-soft,rgba(15,118,110,0.09)));color:var(--foreground,var(--mgy-ink,inherit));font-weight:500; }
      .mgy-ai-btn { display:inline-flex;align-items:center;justify-content:center;gap:8px;min-height:calc(30px * var(--app-font-scale, 1));padding:calc(4px * var(--app-font-scale, 1)) 10px;border-radius:var(--agy-radius-field, 18px);border:1px solid transparent;background:var(--secondary,var(--mgy-surface-hover));color:var(--secondary-foreground,var(--mgy-ink-2,inherit));font-family:inherit;font-size:calc(0.8125rem * var(--app-font-scale, 1));font-weight:500;white-space:nowrap;flex-shrink:0;cursor:pointer;transition:opacity 150ms cubic-bezier(0.22,1,0.36,1),background-color 150ms cubic-bezier(0.22,1,0.36,1),border-color 150ms cubic-bezier(0.22,1,0.36,1),color 150ms cubic-bezier(0.22,1,0.36,1),transform 200ms cubic-bezier(0.34,1.32,0.64,1); }
      .mgy-ai-btn:hover:not(:disabled) { background:var(--sidebar-secondary,var(--secondary,var(--mgy-surface-active)));border-color:var(--border,var(--mgy-line));color:var(--foreground,var(--mgy-ink,inherit)); }
      .mgy-ai-btn:active:not(:disabled) { transform:scale(0.97); }
      .mgy-ai-btn.primary { background:var(--mgy-ink,#edf2f7);border-color:transparent;color:var(--mgy-on-ink,#0f172a);font-weight:600; }
      .mgy-ai-btn.primary:hover:not(:disabled) { opacity:0.88;background:var(--mgy-ink,#edf2f7);border-color:transparent;color:var(--mgy-on-ink,#0f172a); }
      .mgy-ai-btn.danger { color:var(--mgy-red,#f87171);border-color:color-mix(in srgb,var(--mgy-red,#f87171) 36%,transparent);background:var(--mgy-red-soft,rgba(248,113,113,0.1)); }
      .mgy-ai-btn:disabled { opacity:0.44;cursor:not-allowed; }
      .mgy-ai-log-item { border:1px solid var(--border,var(--mgy-border,#e4e4e7));background:transparent;box-shadow:none;border-radius:var(--agy-radius-card, 19px);padding:8px;display:flex;flex-direction:column;gap:8px;font-size:var(--text-sm, calc(0.75rem * var(--app-font-scale, 1)));flex-shrink:0; }
      .mgy-ai-badge { display:inline-block;padding:2px 8px;border-radius:var(--agy-radius-micro, 8px);font-size:var(--mgy-fs-sm, calc(0.8125rem * var(--app-font-scale, 1)));font-weight:500; }
      .mgy-ai-badge.ok { background:var(--accent,var(--mgy-accent-soft,rgba(15,118,110,0.09)));color:var(--primary,var(--mgy-accent,#0f766e)); }
      .mgy-ai-badge.cache { background:var(--secondary,var(--mgy-surface-hover,rgba(24,24,27,0.068)));color:var(--secondary-foreground,var(--mgy-ink-2,#52525b)); }
      .mgy-ai-badge.err { background:var(--mgy-red-soft,rgba(185,28,28,0.09));color:var(--mgy-red,#b91c1c); }
      .mgy-ai-badge.skip { background:var(--secondary,var(--mgy-surface-hover,rgba(24,24,27,0.068)));color:var(--muted-foreground,var(--mgy-ink-3,#71717a)); }
      .mgy-ai-badge.mod { background:var(--secondary,var(--mgy-surface-hover,rgba(24,24,27,0.068)));color:var(--secondary-foreground,var(--mgy-ink-2,#52525b));font-family:var(--agy-font-mono,"Google Sans Code","SF Mono","JetBrains Mono",ui-monospace,SFMono-Regular,Menlo,monospace); }
      .mgy-ai-sample { font-size:var(--text-sm, calc(0.75rem * var(--app-font-scale, 1)));background:var(--muted,var(--mgy-surface-hover,rgba(255,255,255,0.045)));border-radius:var(--agy-radius-field, 18px);padding:8px;line-height:1.45;word-break:break-word; }
      .mgy-ai-switch { position:relative;width:40px;height:22px;border-radius:var(--agy-radius-field, 18px);background:var(--mgy-switch-off,#d4d4d8);box-shadow:none;border:none;cursor:pointer;flex:0 0 auto;transition:background-color 220ms cubic-bezier(0.22,1,0.36,1);padding:0; }
      .mgy-ai-switch[aria-checked="true"] { background:var(--primary,var(--mgy-accent,#0f766e));box-shadow:none; }
      .mgy-ai-switch-thumb { position:absolute;top:3px;left:3px;width:16px;height:16px;border-radius:max(0px, calc(var(--agy-radius-field, 18px) - 2px));background:#ffffff;box-shadow:0 1px 2px rgba(0,0,0,0.18);transition:transform 280ms cubic-bezier(0.34,1.32,0.64,1),width 160ms cubic-bezier(0.22,1,0.36,1);pointer-events:none; }
      .mgy-ai-switch:active:not(:disabled) .mgy-ai-switch-thumb { width:20px; }
      .mgy-ai-switch[aria-checked="true"] .mgy-ai-switch-thumb { transform:translateX(18px); }
      .mgy-ai-switch[aria-checked="true"]:active:not(:disabled) .mgy-ai-switch-thumb { transform:translateX(14px); }
    `;
    document.head.appendChild(style);
  }

  let fallbackEscHandler = null;

  window.__mgyMountAIAssistTab = function (containerEl, mode) {
    if (!containerEl) return;
    ensureModalStyles();
    state.activeTab = mode === "logs" ? "logs" : "settings";
    state.pendingClearKey = false;
    renderModalBody(containerEl);
    if (typeof window.__mgyEnhanceCustomSelects === "function") {
      window.__mgyEnhanceCustomSelects(containerEl);
    }
    loadPrefs().then(() => {
      if (!containerEl.isConnected) return;
      const scroller = containerEl.closest(".mgy-sc-body");
      const prevTop = scroller ? scroller.scrollTop : 0;
      renderModalBody(containerEl);
      if (typeof window.__mgyEnhanceCustomSelects === "function") {
        window.__mgyEnhanceCustomSelects(containerEl);
      }
      if (scroller) scroller.scrollTop = prevTop;
    });
  };

  function openModal() {
    if (typeof window.__mgyOpenSettingsCenter === "function") {
      window.__mgyOpenSettingsCenter("ai");
      return;
    }
    ensureModalStyles();
    closeModal();
    state.modalOpen = true;
    state.pendingClearKey = false;

    const backdrop = document.createElement("div");
    backdrop.id = "mgy-ai-backdrop";
    backdrop.setAttribute("data-mgy-ai-ui", "1");
    backdrop.addEventListener("click", (ev) => {
      if (ev.target === backdrop) closeModal();
    });

    const modal = document.createElement("div");
    modal.id = "mgy-ai-modal";
    modal.className = isDarkTheme() ? "dark" : "light";
    modal.setAttribute("role", "dialog");
    modal.setAttribute("aria-modal", "true");

    const hdr = document.createElement("div");
    hdr.className = "mgy-ai-hdr";
    const titleWrap = document.createElement("div");
    titleWrap.innerHTML = `<div style="font-weight:600;font-size:var(--text-lg, calc(1rem * var(--app-font-scale, 1)));">${escHtml(L.modalTitle)}</div><div id="mgy-ai-active-engine-sub" style="font-size:var(--text-sm, calc(0.75rem * var(--app-font-scale, 1)));opacity:0.65;margin-top:2px;"></div>`;
    const closeBtn = document.createElement("button");
    closeBtn.type = "button";
    closeBtn.className = "mgy-ai-btn";
    closeBtn.textContent = "✕";
    closeBtn.addEventListener("click", closeModal);
    hdr.appendChild(titleWrap);
    hdr.appendChild(closeBtn);

    const tabs = document.createElement("div");
    tabs.className = "mgy-ai-tabs";
    const tabSettings = document.createElement("button");
    tabSettings.type = "button";
    tabSettings.className = "mgy-ai-tab" + (state.activeTab === "settings" ? " active" : "");
    tabSettings.textContent = L.tabSettings;
    const tabLogs = document.createElement("button");
    tabLogs.type = "button";
    tabLogs.className = "mgy-ai-tab" + (state.activeTab === "logs" ? " active" : "");
    tabLogs.textContent = L.tabLogs;

    const body = document.createElement("div");
    body.className = "mgy-ai-body";
    body.id = "mgy-ai-modal-body";

    tabSettings.addEventListener("click", () => {
      state.activeTab = "settings";
      tabSettings.classList.add("active");
      tabLogs.classList.remove("active");
      renderModalBody(body);
    });
    tabLogs.addEventListener("click", () => {
      state.activeTab = "logs";
      tabLogs.classList.add("active");
      tabSettings.classList.remove("active");
      renderModalBody(body);
    });

    tabs.appendChild(tabSettings);
    tabs.appendChild(tabLogs);
    modal.appendChild(hdr);
    modal.appendChild(tabs);
    modal.appendChild(body);
    backdrop.appendChild(modal);
    document.body.appendChild(backdrop);

    fallbackEscHandler = (ev) => {
      if (ev.key === "Escape") closeModal();
    };
    document.addEventListener("keydown", fallbackEscHandler);

    loadPrefs().then(() => {
      const sub = document.getElementById("mgy-ai-active-engine-sub");
      if (sub) sub.textContent = state.modelName ? (L.curEnginePrefix + state.modelName + " · " + L.targetLangPrefix + effectiveTargetLang()) : "";
      if (state.modalOpen) renderModalBody(body);
    });
    renderModalBody(body);
  }

  function closeModal() {
    state.modalOpen = false;
    if (fallbackEscHandler) {
      document.removeEventListener("keydown", fallbackEscHandler);
      fallbackEscHandler = null;
    }
    const existing = document.getElementById("mgy-ai-backdrop");
    if (existing) existing.remove();
  }

  function escHtml(s) {
    return String(s || "").replace(/[&<>"']/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" }[c]));
  }

  function effectiveEngineDisplayLabel(forNextPrompt) {
    if (forNextPrompt) {
      const npMode = String(state.prefs.nextPromptEngineMode || "").toLowerCase();
      if (!npMode || npMode === "inherit") return effectiveEngineDisplayLabel(false);
      if (state.nextPromptUsingCustomEngine) return state.nextPromptModelName || QL.engineUnset;
      if (npMode === "builtin") return state.nextPromptModelName || QL.engineBuiltin;
      return QL.engineUnset;
    }
    if (state.usingCustomEngine) return state.modelName || QL.engineUnset;
    if (String(state.prefs.engineMode || "").toLowerCase() === "builtin") return state.modelName || QL.engineBuiltin;
    return QL.engineUnset;
  }

  function renderModalBody(body) {
    if (!body) return;
    body.textContent = "";
    const sub = document.getElementById("mgy-ai-active-engine-sub");
    if (sub) {
      sub.textContent = effectiveEngineDisplayLabel(false) + " · " + effectiveTargetLang();
    }
    if (state.activeTab === "logs") {
      renderLogsTab(body);
    } else {
      renderSettingsTab(body);
    }
  }

  function renderSettingsTab(body) {
    // 1. Toggles Card
    const card1 = document.createElement("div");
    card1.className = "mgy-ai-card";
    card1.innerHTML = `<div style="font-weight:600;font-size:calc(0.8125rem * var(--app-font-scale, 1));opacity:0.8;">${escHtml(L.secToggles)}</div>`;

    const toggleDefs = [
      ["titleTranslateEnabled", L.tTitle, L.tTitleSub],
      ["stepPlanTranslateEnabled", L.tStepPlan, L.tStepPlanSub],
      ["focusTranslateEnabled", L.tFocus, L.tFocusSub],
      ["stepDetailTranslateEnabled", L.tDetail, L.tDetailSub],
      ["chapterTitleTranslateEnabled", L.tChapter, L.tChapterSub],
      ["swarmTranslateEnabled", L.tSwarm, L.tSwarmSub],
      ["slashCommandTranslateEnabled", L.tSlash, L.tSlashSub],
      ["nextPromptEnabled", L.tNextPrompt, L.tNextPromptSub],
      ["postCompactRehydrateEnabled", L.tRehydrate, L.tRehydrateSub]
    ];

    toggleDefs.forEach(([key, title, subText]) => {
      const row = document.createElement("div");
      row.className = "mgy-ai-row";
      const left = document.createElement("div");
      left.style.cssText = "min-width:0;flex:1 1 auto;";
      let hookBadgeHtml = "";
      if (key === "postCompactRehydrateEnabled" && state.prefs[key] && state.status) {
        const installed = !!state.status.rehydrateHookInstalled;
        hookBadgeHtml = `<span class="mgy-ai-badge ${installed ? "ok" : "skip"}" data-rehydrate-badge="1">${escHtml(installed ? L.hookReady : L.hookPending)}</span>`;
      }
      left.innerHTML = `<div class="mgy-ai-label"><span>${escHtml(title)}</span>${hookBadgeHtml}</div><div class="mgy-ai-sub">${escHtml(subText)}</div>`;
      const sw = document.createElement("button");
      sw.type = "button";
      sw.className = "mgy-ai-switch";
      sw.setAttribute("role", "switch");
      sw.setAttribute("aria-checked", state.prefs[key] ? "true" : "false");
      sw.innerHTML = `<span class="mgy-ai-switch-thumb"></span>`;
      sw.addEventListener("click", async () => {
        const prevVal = sw.getAttribute("aria-checked") === "true";
        const nextVal = !prevVal;
        sw.setAttribute("aria-checked", nextVal ? "true" : "false");
        const patch = {};
        patch[key] = nextVal;
        try {
          await savePrefsPatch(patch);
          state.cache.clear();
          scheduleDomScan();
          if (key === "postCompactRehydrateEnabled") {
            const labelEl = left.querySelector(".mgy-ai-label");
            const oldBadge = labelEl && labelEl.querySelector("[data-rehydrate-badge]");
            if (oldBadge) oldBadge.remove();
            if (nextVal && state.status && labelEl) {
              const b = document.createElement("span");
              const okHook = !!state.status.rehydrateHookInstalled;
              b.className = "mgy-ai-badge " + (okHook ? "ok" : "skip");
              b.setAttribute("data-rehydrate-badge", "1");
              b.textContent = okHook ? L.hookReady : L.hookPending;
              labelEl.appendChild(b);
            }
          }
          if (typeof window.__mgyFlashCenterSyncPill === "function") {
            window.__mgyFlashCenterSyncPill(IS_EN ? "Synced" : IS_TR ? "Eşitlendi" : IS_JA ? "同期済み" : IS_ZH_HANT ? "已同步" : "已同步", false);
          }
        } catch (_) {
          sw.setAttribute("aria-checked", prevVal ? "true" : "false");
          if (typeof window.__mgyFlashCenterSyncPill === "function") {
            window.__mgyFlashCenterSyncPill(IS_EN ? "Save failed" : IS_TR ? "Kaydetme başarısız" : IS_JA ? "保存失敗" : IS_ZH_HANT ? "儲存失敗" : "保存失败", true);
          }
        }
      });
      row.appendChild(left);
      row.appendChild(sw);
      card1.appendChild(row);
    });

    // Target language selector
    const langRow = document.createElement("div");
    langRow.className = "mgy-ai-row";
    const langLeft = document.createElement("div");
    langLeft.className = "mgy-ai-label";
    langLeft.style.cssText = "flex:0 0 auto;white-space:nowrap;";
    langLeft.textContent = L.tLang;
    const langSel = document.createElement("select");
    langSel.className = "mgy-ai-select";
    langSel.style.width = "220px";
    [
      ["", L.langAuto],
      ["zh-Hans", "简体中文 (zh-Hans)"],
      ["zh-Hant", "繁體中文 (zh-Hant)"],
      ["ja", "日本語 (ja)"],
      ["tr", "Türkçe (tr)"],
      ["ko", "한국어 (ko)"],
      ["en", "English (en)"]
    ].forEach(([val, label]) => {
      const o = document.createElement("option");
      o.value = val;
      o.textContent = label;
      langSel.appendChild(o);
    });
    langSel.value = state.prefs.titleTranslateLang || "";
    langSel.addEventListener("change", async () => {
      const prevLang = state.prefs.titleTranslateLang || "";
      try {
        await savePrefsPatch({ titleTranslateLang: langSel.value });
        state.cache.clear();
        scheduleDomScan();
        if (typeof window.__mgyFlashCenterSyncPill === "function") {
          window.__mgyFlashCenterSyncPill(IS_EN ? "Synced" : IS_TR ? "Eşitlendi" : IS_JA ? "同期済み" : IS_ZH_HANT ? "已同步" : "已同步", false);
        }
      } catch (_) {
        langSel.value = prevLang;
        if (typeof window.__mgyFlashCenterSyncPill === "function") {
          window.__mgyFlashCenterSyncPill(IS_EN ? "Save failed" : IS_TR ? "Kaydetme başarısız" : IS_JA ? "保存失敗" : IS_ZH_HANT ? "儲存失敗" : "保存失败", true);
        }
      }
    });
    langRow.appendChild(langLeft);
    langRow.appendChild(langSel);
    card1.appendChild(langRow);
    body.appendChild(card1);

    // 2. Engine Card (Supports independent Translation vs Next-Prompt engine configuration without resetting scroll)
    const card2 = document.createElement("div");
    card2.className = "mgy-ai-card";
    body.appendChild(card2);

    function renderEngineCard() {
      card2.textContent = "";
      const card2Header = document.createElement("div");
      card2Header.style.cssText = "display:flex;align-items:center;justify-content:space-between;gap:8px;flex-wrap:wrap;";
      card2Header.innerHTML = `<div style="font-weight:600;font-size:calc(0.8125rem * var(--app-font-scale, 1));opacity:0.8;">${escHtml(L.secEngine)}</div>`;

      const targetTabs = document.createElement("div");
      targetTabs.className = "mgy-ai-chips";
      [
        ["translate", L.engineTabTranslate],
        ["next_prompt", L.engineTabNextPrompt]
      ].forEach(([tKey, tLabel]) => {
        const tb = document.createElement("button");
        tb.type = "button";
        tb.className = "mgy-ai-chip" + (state.engineTarget === tKey ? " active" : "");
        tb.textContent = tLabel;
        tb.addEventListener("click", () => {
          if (state.engineTarget === tKey) return;
          state.engineTarget = tKey;
          state.pendingClearKey = false;
          renderEngineCard();
        });
        targetTabs.appendChild(tb);
      });
      card2Header.appendChild(targetTabs);
      card2.appendChild(card2Header);

      const isNP = state.engineTarget === "next_prompt";
      const baseProviders = state.providers.length ? state.providers : [
        { id: "openai", name: IS_EN ? "OpenAI-Compatible API" : (IS_TR ? "OpenAI Uyumlu API" : (IS_JA ? "OpenAI 互換 API" : (IS_ZH_HANT ? "OpenAI 相容介面" : "OpenAI 兼容接口"))), defaultBaseUrl: "https://api.openai.com/v1", defaultModel: "gpt-4o-mini", requiresApiKey: true, supportsModelFetch: true, endpointPresets: [
          { id: "deepseek", label: "DeepSeek", baseUrl: "https://api.deepseek.com/v1", defaultModel: "deepseek-chat" }
        ] },
        { id: "builtin", name: IS_EN ? "Antigravity Built-in" : (IS_TR ? "Antigravity Dahili" : (IS_JA ? "Antigravity 内蔵" : (IS_ZH_HANT ? "Antigravity 內建" : "Antigravity 内置"))), defaultModel: "gemini-3.5-flash-lite", requiresApiKey: false, notice: L.builtinNotice }
      ];
      const providers = isNP
        ? [{ id: "inherit", name: L.optInheritTranslate, requiresApiKey: false }].concat(baseProviders)
        : baseProviders;

      let curMode = isNP
        ? (state.prefs.nextPromptEngineMode || "inherit").toLowerCase()
        : (state.prefs.engineMode || "openai").toLowerCase();
      const provSel = document.createElement("select");
      provSel.className = "mgy-ai-select";
      providers.forEach((p) => {
        const o = document.createElement("option");
        o.value = p.id;
        o.textContent = p.name || p.id;
        provSel.appendChild(o);
      });
      provSel.value = providers.some((p) => p.id === curMode) ? curMode : (isNP ? "inherit" : "openai");

      const activeEffectiveLabel = effectiveEngineDisplayLabel(isNP);
      const provRow = document.createElement("div");
      provRow.innerHTML = `<div class="mgy-ai-sub" style="margin-bottom:4px;display:flex;justify-content:space-between;gap:8px;"><span>${escHtml(L.provider)}</span><span style="opacity:0.85;">${escHtml(activeEffectiveLabel)}</span></div>`;
      provRow.appendChild(provSel);
      card2.appendChild(provRow);

      const builtinNoticeBox = document.createElement("div");
      builtinNoticeBox.id = "mgy-ai-builtin-notice";
      builtinNoticeBox.style.cssText = "display:none;padding:9px 11px;border-radius:var(--agy-radius-card, 19px);border:1px solid rgba(245,158,11,0.38);background:rgba(245,158,11,0.10);color:inherit;font-size:var(--text-sm, calc(0.75rem * var(--app-font-scale, 1)));line-height:1.5;";
      card2.appendChild(builtinNoticeBox);

      const customWrap = document.createElement("div");
      customWrap.style.cssText = "display:flex;flex-direction:column;gap:10px;";

      const presetsWrap = document.createElement("div");
      const baseInput = document.createElement("input");
      baseInput.className = "mgy-ai-input";
      baseInput.value = isNP ? (state.prefs.nextPromptCustomBaseUrl || "") : (state.prefs.customBaseUrl || "");
      const keyInput = document.createElement("input");
      keyInput.className = "mgy-ai-input";
      keyInput.type = "password";
      keyInput.autocomplete = "off";
      const keyInfoRow = document.createElement("div");
      keyInfoRow.style.cssText = "display:flex;align-items:center;justify-content:space-between;font-size:var(--text-sm, calc(0.75rem * var(--app-font-scale, 1)));opacity:0.75;margin-top:4px;";
      const modelInput = document.createElement("input");
      modelInput.className = "mgy-ai-input";
      modelInput.value = isNP ? (state.prefs.nextPromptCustomModel || "") : (state.prefs.customModel || "");
      const recChipsWrap = document.createElement("div");
      recChipsWrap.className = "mgy-ai-chips";
      recChipsWrap.style.cssText = "display:none;margin-top:8px;";
      const remoteModelsWrap = document.createElement("div");
      remoteModelsWrap.style.cssText = "display:none;flex-direction:column;gap:6px;margin-top:10px;padding:8px 10px;border-radius:var(--agy-radius-card, 19px);border:1px solid var(--mgy-border,rgba(148,163,184,0.18));background:var(--secondary,rgba(148,163,184,0.05));";

      function syncModelChipActiveStates() {
        const curModel = (modelInput.value || "").trim();
        recChipsWrap.querySelectorAll("button[data-model-id]").forEach((btn) => {
          btn.classList.toggle("active", btn.getAttribute("data-model-id") === curModel);
        });
        remoteModelsWrap.querySelectorAll("button[data-model-id]").forEach((btn) => {
          btn.classList.toggle("active", btn.getAttribute("data-model-id") === curModel);
        });
      }

      function currentSpec() {
        return providers.find((p) => p.id === provSel.value) || providers[0];
      }

      function originSlotKeyFor(modeId, rawUrl) {
        const m = String(modeId || "").trim().toLowerCase();
        if (!m || m === "builtin" || m === "inherit") return "";
        const sp = providers.find((p) => p.id === m);
        const eff = String(rawUrl || "").trim() || (sp && sp.defaultBaseUrl) || "";
        if (!eff) return "";
        try {
          const u = new URL(eff);
          let port = u.port;
          if ((u.protocol === "https:" && port === "443") || (u.protocol === "http:" && port === "80")) port = "";
          const rawHost = u.hostname.toLowerCase();
          const host = rawHost.includes(":") && !rawHost.startsWith("[") ? "[" + rawHost + "]" : rawHost;
          return m + "|" + u.protocol + "//" + host + (port ? ":" + port : "");
        } catch (_) {
          return "";
        }
      }

      function savedProfileFor(modeId) {
        const m = String(modeId || "").trim().toLowerCase();
        if (!m || m === "builtin" || m === "inherit") return null;
        if (isNP) {
          const activeNP = String(state.prefs.nextPromptEngineMode || "").trim().toLowerCase();
          if (activeNP === m) {
            const u = String(state.prefs.nextPromptCustomBaseUrl || "").trim();
            const mod = String(state.prefs.nextPromptCustomModel || "").trim();
            if (u || mod) return { baseUrl: u, model: mod };
          }
          const npp = state.nextPromptProviderProfiles && state.nextPromptProviderProfiles[m];
          if (npp && (String(npp.baseUrl || "").trim() || String(npp.model || "").trim())) {
            return { baseUrl: String(npp.baseUrl || "").trim(), model: String(npp.model || "").trim() };
          }
          const pp = state.providerProfiles && state.providerProfiles[m];
          if (pp && (String(pp.baseUrl || "").trim() || String(pp.model || "").trim())) {
            return { baseUrl: String(pp.baseUrl || "").trim(), model: String(pp.model || "").trim() };
          }
          return null;
        }
        const activeMode = String(state.prefs.engineMode || "").trim().toLowerCase() || "openai";
        if (activeMode === m) {
          const u = String(state.prefs.customBaseUrl || "").trim();
          const mod = String(state.prefs.customModel || "").trim();
          if (u || mod) return { baseUrl: u, model: mod };
        }
        const pp = state.providerProfiles && state.providerProfiles[m];
        if (pp && (String(pp.baseUrl || "").trim() || String(pp.model || "").trim())) {
          return { baseUrl: String(pp.baseUrl || "").trim(), model: String(pp.model || "").trim() };
        }
        return null;
      }

      function savedSlotProfileFor(modeId, rawUrl) {
        const slot = originSlotKeyFor(modeId, rawUrl);
        if (!slot) return null;
        const channelProf = savedProfileFor(modeId);
        if (channelProf && originSlotKeyFor(modeId, channelProf.baseUrl) === slot) {
          return channelProf;
        }
        const sp = state.slotProfiles && state.slotProfiles[slot];
        if (sp && (String(sp.baseUrl || "").trim() || String(sp.model || "").trim())) {
          return { baseUrl: String(sp.baseUrl || "").trim(), model: String(sp.model || "").trim() };
        }
        return null;
      }

      function currentSavedMaskedKey(spec) {
        if (!spec || spec.id === "builtin" || spec.id === "inherit") return "";
        const slot = originSlotKeyFor(spec.id, baseInput.value);
        const slots = state.savedKeySlots || {};
        if (slot && slots[slot]) return slots[slot];
        if (Object.keys(slots).length === 0) {
          if (isNP && state.nextPromptHasCustomApiKey) {
            const activeNP = String(state.prefs.nextPromptEngineMode || "").trim().toLowerCase();
            if (activeNP === spec.id && slot && slot === originSlotKeyFor(activeNP, state.prefs.nextPromptCustomBaseUrl)) {
              return state.nextPromptMaskedApiKey || "";
            }
          } else if (!isNP && state.hasCustomApiKey) {
            const activeMode = String(state.prefs.engineMode || "").trim().toLowerCase() || "openai";
            if (activeMode === spec.id && slot && slot === originSlotKeyFor(activeMode, state.prefs.customBaseUrl)) {
              return state.maskedApiKey || "";
            }
          }
        }
        return "";
      }

      function syncCustomFields(fromProviderChange) {
        const spec = currentSpec();
        const isBuiltin = !!(spec && spec.id === "builtin");
        if (isBuiltin) {
          builtinNoticeBox.textContent = (spec && spec.notice) || L.builtinNotice;
          builtinNoticeBox.style.display = "block";
        } else {
          builtinNoticeBox.style.display = "none";
        }
        const isNonCustom = !spec || spec.id === "builtin" || spec.id === "inherit";
        customWrap.style.display = isNonCustom ? "none" : "flex";
        if (isNonCustom) return;
        if (fromProviderChange) {
          const saved = savedProfileFor(spec.id);
          baseInput.value = (saved && saved.baseUrl) ? saved.baseUrl : (spec.defaultBaseUrl || "");
          modelInput.value = (saved && saved.model) ? saved.model : (spec.defaultModel || "");
          keyInput.value = "";
          state.pendingClearKey = false;
          remoteModelsWrap.textContent = "";
          remoteModelsWrap.style.display = "none";
        }
        baseInput.placeholder = spec.defaultBaseUrl || "";
        const savedMasked = !state.pendingClearKey ? currentSavedMaskedKey(spec) : "";
        keyInput.placeholder = savedMasked ? (L.apiKeySaved + savedMasked) : (spec.keyPlaceholder || "API Key");
        modelInput.placeholder = spec.defaultModel || "";

        presetsWrap.textContent = "";
        if (Array.isArray(spec.endpointPresets) && spec.endpointPresets.length) {
          presetsWrap.style.display = "block";
          const lbl = document.createElement("div");
          lbl.className = "mgy-ai-sub";
          lbl.style.marginBottom = "4px";
          lbl.textContent = L.presets;
          presetsWrap.appendChild(lbl);
          const chips = document.createElement("div");
          chips.className = "mgy-ai-chips";
          spec.endpointPresets.forEach((ep) => {
            const c = document.createElement("button");
            c.type = "button";
            c.className = "mgy-ai-chip" + ((baseInput.value || "").trim().toLowerCase() === (ep.baseUrl || "").trim().toLowerCase() ? " active" : "");
            c.textContent = ep.label;
            c.addEventListener("click", () => {
              const slotSaved = savedSlotProfileFor(spec.id, ep.baseUrl);
              baseInput.value = (slotSaved && slotSaved.baseUrl) ? slotSaved.baseUrl : ep.baseUrl;
              const restoredModel = (slotSaved && slotSaved.model) ? slotSaved.model : (ep.defaultModel || "");
              if (restoredModel) {
                modelInput.value = restoredModel;
              }
              keyInput.value = "";
              state.pendingClearKey = false;
              remoteModelsWrap.textContent = "";
              remoteModelsWrap.style.display = "none";
              syncCustomFields(false);
            });
            chips.appendChild(c);
          });
          presetsWrap.appendChild(chips);
        } else {
          presetsWrap.style.display = "none";
        }

        keyInfoRow.textContent = "";
        if (savedMasked) {
          keyInfoRow.style.display = "flex";
          const s = document.createElement("span");
          s.textContent = L.apiKeySaved + savedMasked;
          const clr = document.createElement("button");
          clr.type = "button";
          clr.className = "mgy-ai-chip";
          clr.textContent = L.apiKeyClear;
          clr.addEventListener("click", () => {
            state.pendingClearKey = true;
            keyInput.value = "";
            syncCustomFields(false);
          });
          keyInfoRow.appendChild(s);
          keyInfoRow.appendChild(clr);
        } else {
          keyInfoRow.style.display = "none";
        }

        recChipsWrap.textContent = "";
        if (Array.isArray(spec.recommendedModels) && spec.recommendedModels.length) {
          recChipsWrap.style.display = "flex";
          spec.recommendedModels.forEach((mId) => {
            const c = document.createElement("button");
            c.type = "button";
            c.setAttribute("data-model-id", mId);
            c.className = "mgy-ai-chip" + (modelInput.value.trim() === mId ? " active" : "");
            c.textContent = mId;
            c.addEventListener("click", () => {
              modelInput.value = mId;
              syncModelChipActiveStates();
            });
            recChipsWrap.appendChild(c);
          });
        } else {
          recChipsWrap.style.display = "none";
        }
        syncModelChipActiveStates();
      }

      const baseGroup = document.createElement("div");
      baseGroup.innerHTML = `<div class="mgy-ai-sub" style="margin-bottom:4px;">${escHtml(L.baseUrl)}</div>`;
      baseGroup.appendChild(baseInput);

      const keyGroup = document.createElement("div");
      keyGroup.innerHTML = `<div class="mgy-ai-sub" style="margin-bottom:4px;">${escHtml(L.apiKey)}</div>`;
      keyGroup.appendChild(keyInput);
      keyGroup.appendChild(keyInfoRow);

      let baseInputTimer = null;
      baseInput.addEventListener("input", () => {
        remoteModelsWrap.textContent = "";
        remoteModelsWrap.style.display = "none";
        if (baseInputTimer) clearTimeout(baseInputTimer);
        baseInputTimer = setTimeout(() => {
          baseInputTimer = null;
          syncCustomFields(false);
        }, 180);
      });
      modelInput.addEventListener("input", () => {
        syncModelChipActiveStates();
      });

      const modelGroup = document.createElement("div");
      const modelHdr = document.createElement("div");
      modelHdr.style.cssText = "display:flex;align-items:center;justify-content:space-between;gap:8px;margin-bottom:6px;";
      modelHdr.innerHTML = `<span class="mgy-ai-sub" style="margin-top:0;">${escHtml(L.modelId)}</span>`;
      const fetchBtn = document.createElement("button");
      fetchBtn.type = "button";
      fetchBtn.className = "mgy-ai-chip";
      fetchBtn.textContent = L.fetchModels;
      fetchBtn.addEventListener("click", async () => {
        fetchBtn.disabled = true;
        fetchBtn.textContent = L.fetching;
        remoteModelsWrap.textContent = "";
        remoteModelsWrap.style.display = "none";
        try {
          const res = await fetch("/gateway/ai-assist/models", {
            method: "POST",
            credentials: "same-origin",
            headers: { "Content-Type": "application/json" },
            body: JSON.stringify({
              engineMode: provSel.value,
              customBaseUrl: baseInput.value.trim(),
              customApiKey: keyInput.value.trim()
            })
          });
          const data = await res.json();
          const models = Array.isArray(data.models) ? data.models : [];
          remoteModelsWrap.style.display = "flex";
          if (data.error) {
            remoteModelsWrap.innerHTML = `<span style="color:var(--mgy-red,#f87171);font-size:var(--text-sm, calc(0.75rem * var(--app-font-scale, 1)));">${escHtml(data.error)}</span>`;
          } else if (!models.length) {
            remoteModelsWrap.innerHTML = `<span class="mgy-ai-sub" style="margin-top:0;">${IS_EN ? "No models returned" : (IS_TR ? "Model dönmedi" : (IS_JA ? "モデルが返されませんでした" : (IS_ZH_HANT ? "未傳回模型" : "未返回模型")))}</span>`;
          } else {
            const shown = models.slice(0, 60);
            const cap = document.createElement("div");
            cap.className = "mgy-ai-sub";
            cap.style.cssText = "margin-top:0;font-size:var(--text-xs, calc(0.6875rem * var(--app-font-scale, 1)));opacity:0.72;";
            cap.textContent = IS_EN
              ? `Fetched models (${models.length})`
              : (IS_TR ? `Alınan modeller (${models.length})` : (IS_JA ? `取得したモデル (${models.length})` : (IS_ZH_HANT ? `已取得的模型 (${models.length})` : `已获取的模型 (${models.length})`)));
            const listBox = document.createElement("div");
            listBox.className = "mgy-ai-chips mgy-ai-models-scroll";
            listBox.style.cssText = "max-height:132px;overflow-y:auto;padding-top:2px;";
            shown.forEach((m) => {
              const c = document.createElement("button");
              c.type = "button";
              c.setAttribute("data-model-id", m.id);
              c.className = "mgy-ai-chip" + (modelInput.value.trim() === m.id ? " active" : "");
              c.textContent = m.id;
              c.addEventListener("click", () => {
                modelInput.value = m.id;
                syncModelChipActiveStates();
              });
              listBox.appendChild(c);
            });
            remoteModelsWrap.appendChild(cap);
            remoteModelsWrap.appendChild(listBox);
          }
        } catch (err) {
          remoteModelsWrap.style.display = "flex";
          remoteModelsWrap.innerHTML = `<span style="color:var(--mgy-red,#f87171);font-size:var(--text-sm, calc(0.75rem * var(--app-font-scale, 1)));">${escHtml(err.message)}</span>`;
        } finally {
          fetchBtn.disabled = false;
          fetchBtn.textContent = L.fetchModels;
        }
      });
      modelHdr.appendChild(fetchBtn);
      modelGroup.appendChild(modelHdr);
      modelGroup.appendChild(modelInput);
      modelGroup.appendChild(recChipsWrap);
      modelGroup.appendChild(remoteModelsWrap);

      customWrap.appendChild(presetsWrap);
      customWrap.appendChild(baseGroup);
      customWrap.appendChild(keyGroup);
      customWrap.appendChild(modelGroup);
      card2.appendChild(customWrap);

      provSel.addEventListener("change", () => syncCustomFields(true));
      syncCustomFields(false);

      // Actions row + result feedback
      const feedback = document.createElement("div");
      feedback.style.cssText = "font-size:var(--text-sm, calc(0.75rem * var(--app-font-scale, 1)));line-height:1.45;min-height:18px;";

      const actRow = document.createElement("div");
      actRow.style.cssText = "display:flex;align-items:center;gap:8px;flex-wrap:wrap;margin-top:4px;";

      const saveBtn = document.createElement("button");
      saveBtn.type = "button";
      saveBtn.className = "mgy-ai-btn primary";
      saveBtn.textContent = L.saveBtn;
      saveBtn.addEventListener("click", async () => {
        saveBtn.disabled = true;
        feedback.textContent = "";
        try {
          const mode = provSel.value;
          let patch;
          if (isNP) {
            const isNonCustom = mode === "inherit" || mode === "builtin";
            patch = {
              nextPromptEngineMode: mode === "inherit" ? "" : mode
            };
            if (!isNonCustom) {
              patch.nextPromptCustomBaseUrl = baseInput.value.trim();
              patch.nextPromptCustomModel = modelInput.value.trim();
              if (state.pendingClearKey) {
                patch.nextPromptCustomApiKey = "";
              } else if (keyInput.value.trim()) {
                patch.nextPromptCustomApiKey = keyInput.value.trim();
              }
            }
          } else {
            patch = {
              engineMode: mode
            };
            if (mode !== "builtin") {
              patch.customBaseUrl = baseInput.value.trim();
              patch.customModel = modelInput.value.trim();
              if (state.pendingClearKey) {
                patch.customApiKey = "";
              } else if (keyInput.value.trim()) {
                patch.customApiKey = keyInput.value.trim();
              }
            }
          }
          await savePrefsPatch(patch);
          state.pendingClearKey = false;
          keyInput.value = "";
          if (!isNP) state.cache.clear();
          syncCustomFields(false);
          const effName = isNP ? state.nextPromptModelName : state.modelName;
          feedback.style.color = "var(--mgy-green,#22c55e)";
          feedback.textContent = "✓ " + L.savedOk + (effName ? (" (" + effName + ")") : "");
          if (typeof window.__mgyFlashCenterSyncPill === "function") {
            window.__mgyFlashCenterSyncPill(IS_EN ? "Synced" : IS_TR ? "Eşitlendi" : IS_JA ? "同期済み" : IS_ZH_HANT ? "已同步" : "已同步", false);
          }
          if (!isNP) scheduleDomScan();
        } catch (err) {
          feedback.style.color = "var(--mgy-red,#f87171)";
          feedback.textContent = "✗ " + err.message;
        } finally {
          saveBtn.disabled = false;
        }
      });

      const testBtn = document.createElement("button");
      testBtn.type = "button";
      testBtn.className = "mgy-ai-btn";
      testBtn.textContent = isNP ? L.testPromptBtn : L.testBtn;
      testBtn.addEventListener("click", async () => {
        testBtn.disabled = true;
        testBtn.textContent = L.testing;
        feedback.style.color = "inherit";
        feedback.textContent = "";
        const t0 = performance.now();
        try {
          if (isNP) {
            const res = await fetch("/gateway/ai-assist/prefs", {
              method: "POST",
              credentials: "same-origin",
              headers: { "Content-Type": "application/json" },
              body: JSON.stringify({ testConnection: true, testTarget: "next_prompt" })
            });
            const data = await res.json();
            applyStatusPayload(data);
            const ms = data.testLatencyMs || Math.round(performance.now() - t0);
            if (data.testOk) {
              feedback.style.color = "var(--mgy-green,#22c55e)";
              feedback.textContent = `✓ (${ms}ms) ${data.testMessage || state.nextPromptModelName || "OK"}`;
            } else {
              feedback.style.color = "var(--mgy-red,#f87171)";
              feedback.textContent = `✗ (${ms}ms) ${data.testMessage || "Test failed"}`;
            }
          } else {
            const sample = "Reading configuration files and verifying step translation.";
            const out = await callTranslateAPI("desktop.settings_test", "thought", [{ id: "t1", text: sample }], true);
            const ms = Math.round(performance.now() - t0);
            const tr = out && out.t1;
            if (tr) {
              feedback.style.color = "var(--mgy-green,#22c55e)";
              feedback.textContent = `✓ (${ms}ms · ${state.modelName || "engine"}) ${tr}`;
            } else {
              feedback.style.color = "var(--mgy-orange,#f59e0b)";
              feedback.textContent = `(${ms}ms) ${L.noTranslationReturned}`;
            }
          }
        } catch (err) {
          feedback.style.color = "var(--mgy-red,#f87171)";
          feedback.textContent = "✗ " + err.message;
        } finally {
          testBtn.disabled = false;
          testBtn.textContent = isNP ? L.testPromptBtn : L.testBtn;
        }
      });

      actRow.appendChild(saveBtn);
      actRow.appendChild(testBtn);
      card2.appendChild(actRow);
      card2.appendChild(feedback);
      if (typeof window.__mgyEnhanceCustomSelects === "function") {
        window.__mgyEnhanceCustomSelects(card2);
      }
    }

    renderEngineCard();
  }

  async function savePrefsPatch(patch) {
    const prevLang = effectiveTargetLang();
    const res = await fetch("/gateway/ai-assist/prefs", {
      method: "POST",
      credentials: "same-origin",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(patch)
    });
    if (!res.ok) {
      const txt = await res.text().catch(() => "");
      throw new Error(txt || ("HTTP " + res.status));
    }
    const data = await res.json();
    applyStatusPayload(data);
    state.loaded = true;
    updateFooterButtonDot();
    const langChanged = prevLang !== effectiveTargetLang();
    // T2-012: Immediately restore original DOM text/blocks/thoughts when any toggle turns OFF or language changes
    restoreDisabledTranslations(langChanged);
    if (langChanged) resetAllArtifactViewTranslations();
    mountArtifactViewTranslateButtons();
    // OPT-07: Connect or disconnect root MutationObserver dynamically according to active toggles
    syncTranslationObserver();
    if (isDomTranslationActive()) {
      scheduleDomScan();
    }
    const sub = document.getElementById("mgy-ai-active-engine-sub");
    if (sub) sub.textContent = effectiveEngineDisplayLabel(false) + " · " + effectiveTargetLang();
    try { window.dispatchEvent(new CustomEvent("mgy-ai-prefs-updated", { detail: state.prefs })); } catch (_) {}
    try {
      if (typeof BroadcastChannel === "function") {
        const bc = new BroadcastChannel("mgy-ai-prefs");
        bc.postMessage({ prefs: state.prefs });
        bc.close();
      }
    } catch (_) {}
  }

  function renderLogsTab(body) {
    const controls = document.createElement("div");
    controls.style.cssText = "display:flex;align-items:center;justify-content:space-between;gap:8px;flex-wrap:wrap;";

    const statusSel = document.createElement("select");
    statusSel.className = "mgy-ai-select";
    statusSel.style.width = "140px";
    [
      ["", L.logsStatusAll],
      ["error", L.logsStatusErr],
      ["cache_hit", L.logsStatusCache]
    ].forEach(([v, l]) => {
      const o = document.createElement("option");
      o.value = v;
      o.textContent = l;
      statusSel.appendChild(o);
    });
    statusSel.value = state.logStatusFilter;

    const btnWrap = document.createElement("div");
    btnWrap.style.cssText = "display:flex;gap:6px;";
    const refreshBtn = document.createElement("button");
    refreshBtn.type = "button";
    refreshBtn.className = "mgy-ai-btn";
    refreshBtn.textContent = L.logsRefresh;
    const clearBtn = document.createElement("button");
    clearBtn.type = "button";
    clearBtn.className = "mgy-ai-btn danger";
    clearBtn.textContent = L.logsClear;
    btnWrap.appendChild(refreshBtn);
    btnWrap.appendChild(clearBtn);
    controls.appendChild(statusSel);
    controls.appendChild(btnWrap);

    const chipsWrap = document.createElement("div");
    chipsWrap.className = "mgy-ai-chips";

    const listWrap = document.createElement("div");
    listWrap.style.cssText = "display:flex;flex-direction:column;gap:8px;";

    const note = document.createElement("div");
    note.className = "mgy-ai-sub";
    note.textContent = L.logsNote;

    body.appendChild(controls);
    body.appendChild(chipsWrap);
    body.appendChild(listWrap);
    body.appendChild(note);

    let logsReqSeq = 0;

    async function loadLogs() {
      const mySeq = ++logsReqSeq;
      listWrap.innerHTML = `<div class="mgy-ai-log-item" style="gap:8px;"><div class="mgy-sc-skel" style="height:14px;width:48%;"></div><div class="mgy-sc-skel" style="height:11px;width:72%;"></div><div class="mgy-ai-sub">${escHtml(L.loadingLogs)}</div></div>`;
      const params = new URLSearchParams({ limit: "100" });
      if (state.logModuleFilter) params.set("module", state.logModuleFilter);
      if (state.logStatusFilter) params.set("status", state.logStatusFilter);
      try {
        const res = await fetch("/gateway/ai-assist/logs?" + params.toString(), { credentials: "same-origin" });
        const data = await res.json();
        if (mySeq !== logsReqSeq || !listWrap.isConnected) return;
        chipsWrap.textContent = "";
        const allChip = document.createElement("button");
        allChip.type = "button";
        allChip.className = "mgy-ai-chip" + (!state.logModuleFilter ? " active" : "");
        allChip.textContent = `${L.logsFilterAll} (${data.total || 0})`;
        allChip.addEventListener("click", () => {
          state.logModuleFilter = "";
          loadLogs();
        });
        chipsWrap.appendChild(allChip);

        const byMod = data.byModule || {};
        Object.keys(byMod).sort().forEach((mod) => {
          const c = document.createElement("button");
          c.type = "button";
          c.className = "mgy-ai-chip" + (state.logModuleFilter === mod ? " active" : "");
          c.textContent = `${mod} (${byMod[mod]})`;
          c.addEventListener("click", () => {
            state.logModuleFilter = mod;
            loadLogs();
          });
          chipsWrap.appendChild(c);
        });

        listWrap.textContent = "";
        const entries = Array.isArray(data.entries) ? data.entries : [];
        if (!entries.length) {
          listWrap.innerHTML = `<div class="mgy-ai-sub" style="padding:16px 0;text-align:center;">${escHtml(L.logsEmpty)}</div>`;
          return;
        }
        entries.forEach((e) => {
          const item = document.createElement("div");
          item.className = "mgy-ai-log-item";
          const stClass = e.status === "ok" || e.status === "fallback_ok" ? "ok" : (e.status === "cache_hit" ? "cache" : (e.status === "error" ? "err" : "skip"));
          const timeStr = e.timestamp ? new Date(e.timestamp).toLocaleTimeString() : "";
          const metaParts = [
            e.client || "gateway",
            e.model || e.provider || "",
            e.durationMs != null ? (e.durationMs + "ms") : "",
            L.logMetaTr(e.translated || 0, e.requested || 0, e.cacheHits || 0)
          ].filter(Boolean);

          item.innerHTML = `
            <div style="display:flex;align-items:center;justify-content:space-between;gap:6px;flex-wrap:wrap;">
              <div style="display:flex;align-items:center;gap:6px;flex-wrap:wrap;">
                <span class="mgy-ai-badge mod">${escHtml(e.module || e.category || "")}</span>
                <span class="mgy-ai-badge ${stClass}">${escHtml(e.status || "")}</span>
                ${e.kind ? `<span class="mgy-ai-sub">${escHtml(e.kind)}</span>` : ""}
              </div>
              <span class="mgy-ai-sub">${escHtml(timeStr)}</span>
            </div>
            <div class="mgy-ai-sub">${escHtml(metaParts.join(" · "))}</div>
            ${e.error ? `<div style="color:var(--mgy-red,#f87171);font-size:var(--text-sm, calc(0.75rem * var(--app-font-scale, 1)));">${escHtml(e.error)}</div>` : ""}
          `;
          if (Array.isArray(e.samples) && e.samples.length) {
            e.samples.forEach((sm) => {
              const sEl = document.createElement("div");
              sEl.className = "mgy-ai-sample";
              sEl.innerHTML = `<div style="opacity:0.7;">${escHtml(sm.source || "")}</div>` +
                (sm.translated ? `<div style="margin-top:2px;">→ ${escHtml(sm.translated)}</div>` : "");
              item.appendChild(sEl);
            });
          }
          listWrap.appendChild(item);
        });
      } catch (err) {
        if (mySeq !== logsReqSeq || !listWrap.isConnected) return;
        listWrap.innerHTML = `<div style="color:var(--mgy-red,#f87171);">${escHtml(err.message)}</div>`;
      }
    }

    statusSel.addEventListener("change", () => {
      state.logStatusFilter = statusSel.value;
      loadLogs();
    });
    refreshBtn.addEventListener("click", loadLogs);
    clearBtn.addEventListener("click", async () => {
      await fetch("/gateway/ai-assist/logs", { method: "DELETE", credentials: "same-origin" });
      state.logModuleFilter = "";
      loadLogs();
    });
    loadLogs();
  }

  // ---- New Project: Create New Folder Enhancement (backed by /gateway/fs/dirs & /gateway/fs/mkdir) ----

  const NF = IS_EN ? {
    btn: "New Folder",
    pickerBtn: "+ New folder here",
    parentLabel: "Parent folder",
    nameLabel: "New folder name",
    namePh: "e.g. my-new-project",
    createAndAdd: "Create & Add",
    createAndSelect: "Create & Select",
    creating: "Creating...",
    cancel: "Cancel",
    emptyErr: "Please enter a folder name.",
    failed: "Failed to create folder."
  } : IS_TR ? {
    btn: "Yeni Klasör",
    pickerBtn: "+ Burada yeni klasör oluştur",
    parentLabel: "Üst klasör",
    nameLabel: "Yeni klasör adı",
    namePh: "örn. my-new-project",
    createAndAdd: "Oluştur ve Ekle",
    createAndSelect: "Oluştur ve Seç",
    creating: "Oluşturuluyor...",
    cancel: "İptal",
    emptyErr: "Lütfen bir klasör adı girin.",
    failed: "Klasör oluşturulamadı."
  } : IS_JA ? {
    btn: "新規フォルダ",
    pickerBtn: "+ この場所に新規フォルダを作成",
    parentLabel: "親ディレクトリ",
    nameLabel: "フォルダ名",
    namePh: "例: my-new-project",
    createAndAdd: "作成して追加",
    createAndSelect: "作成して選択",
    creating: "作成中...",
    cancel: "キャンセル",
    emptyErr: "フォルダ名を入力してください。",
    failed: "フォルダの作成に失敗しました。"
  } : IS_ZH_HANT ? {
    btn: "新建資料夾",
    pickerBtn: "+ 在目前目錄新建資料夾",
    parentLabel: "上級目錄",
    nameLabel: "新資料夾名稱",
    namePh: "例如：my-new-project",
    createAndAdd: "建立並新增",
    createAndSelect: "建立並選擇",
    creating: "建立中...",
    cancel: "取消",
    emptyErr: "請輸入資料夾名稱。",
    failed: "建立資料夾失敗。"
  } : {
    btn: "新建文件夹",
    pickerBtn: "+ 在当前目录新建文件夹",
    parentLabel: "上级目录",
    nameLabel: "新文件夹名称",
    namePh: "例如：my-new-project",
    createAndAdd: "创建并添加",
    createAndSelect: "创建并选择",
    creating: "创建中...",
    cancel: "取消",
    emptyErr: "请输入文件夹名称。",
    failed: "创建文件夹失败。"
  };

  let cachedFsDirs = null;
  let autoSelectingFolder = false;

  async function fetchRecommendedDirs() {
    if (cachedFsDirs && Date.now() - cachedFsDirs.ts < 30000) return cachedFsDirs.data;
    const res = await fetch("/gateway/fs/dirs", { credentials: "same-origin" });
    if (!res.ok) throw new Error("HTTP " + res.status);
    const data = await res.json();
    cachedFsDirs = { ts: Date.now(), data: data };
    return data;
  }

  async function createLocalFolder(parentPath, name) {
    const res = await fetch("/gateway/fs/mkdir", {
      method: "POST",
      credentials: "same-origin",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ parentPath: parentPath, name: name })
    });
    const data = await res.json().catch(() => ({}));
    if (!res.ok || data.error) {
      throw new Error(data.error || ("HTTP " + res.status));
    }
    return data.path || (parentPath.replace(/\/+$/, "") + "/" + name);
  }

  function setNativeInputValue(inputEl, val) {
    const setter = Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, "value").set;
    setter.call(inputEl, val);
    inputEl.dispatchEvent(new Event("input", { bubbles: true }));
    inputEl.dispatchEvent(new Event("change", { bubbles: true }));
  }

  function findFolderPickerOverlay() {
    const overlays = document.querySelectorAll('div[class*="z-[5100]"]');
    for (let i = overlays.length - 1; i >= 0; i--) {
      const el = overlays[i];
      const inp = el.querySelector("input");
      if (inp && !inp.closest('[data-mgy-ai-ui="1"]')) {
        return { overlay: el, input: inp };
      }
    }
    return null;
  }

  function findPickerConfirmButton(overlay) {
    if (!overlay) return null;
    const btns = overlay.querySelectorAll("button");
    for (let i = 0; i < btns.length; i++) {
      const b = btns[i];
      if (b.closest('[data-mgy-ai-ui="1"]')) continue;
      const t = (b.textContent || "").trim();
      if (t === "确定" || t === "確定" || t === "決定" || t === "OK") return b;
    }
    return null;
  }

  function selectCreatedFolderViaPicker(addBtn, createdPath) {
    return new Promise((resolve) => {
      autoSelectingFolder = true;
      addBtn.click();
      const startedAt = Date.now();
      const poll = () => {
        const found = findFolderPickerOverlay();
        if (found) {
          const confirmBtn = findPickerConfirmButton(found.overlay);
          if (confirmBtn) {
            found.overlay.style.opacity = "0";
            found.overlay.style.pointerEvents = "none";
            setNativeInputValue(found.input, createdPath);
            setTimeout(() => {
              confirmBtn.click();
              setTimeout(() => {
                autoSelectingFolder = false;
                resolve(true);
              }, 120);
            }, 60);
            return;
          }
        }
        if (Date.now() - startedAt > 2600) {
          autoSelectingFolder = false;
          resolve(false);
          return;
        }
        requestAnimationFrame(poll);
      };
      requestAnimationFrame(poll);
    });
  }

  function mountNewFolderInProjectStep() {
    const stepEl = document.querySelector('[data-testid="project-folder-selection-step"]');
    if (!stepEl) return;
    const addBtn = stepEl.querySelector('[data-testid="project-add-folder-button"]');
    if (!addBtn || !addBtn.parentElement) return;
    const btnRow = addBtn.parentElement;
    const outerCol = btnRow.parentElement;
    if (!outerCol) return;

    const isCloud = /Add Resource|添加资源/i.test(addBtn.textContent || "");
    const existingBtn = btnRow.querySelector('[data-mgy-new-folder-btn="1"]');
    const existingPanel = outerCol.querySelector('[data-mgy-new-folder-panel="1"]');
    if (isCloud) {
      if (existingBtn) existingBtn.style.display = "none";
      if (existingPanel) existingPanel.style.display = "none";
      btnRow.style.display = "flex";
      btnRow.style.gridTemplateColumns = "";
      addBtn.style.width = "100%";
      addBtn.style.minWidth = "";
      addBtn.style.justifyContent = "center";
      return;
    }
    btnRow.style.display = "grid";
    btnRow.style.gridTemplateColumns = "repeat(2, minmax(0, 1fr))";
    btnRow.style.alignItems = "stretch";
    addBtn.style.width = "100%";
    addBtn.style.minWidth = "0";
    addBtn.style.justifyContent = "center";
    if (existingBtn) {
      existingBtn.style.display = "inline-flex";
      existingBtn.style.width = "100%";
      existingBtn.style.minWidth = "0";
      existingBtn.style.justifyContent = "center";
      return;
    }

    const nfBtn = document.createElement("button");
    nfBtn.type = "button";
    nfBtn.setAttribute("data-mgy-new-folder-btn", "1");
    nfBtn.setAttribute("data-mgy-ai-ui", "1");
    nfBtn.className = addBtn.className;
    nfBtn.style.cssText = "width:100%;min-width:0;border-left:1px solid var(--border, rgba(148,163,184,0.22));display:inline-flex;align-items:center;justify-content:center;gap:6px;white-space:nowrap;";
    nfBtn.innerHTML = `<svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" style="flex:0 0 auto;"><path d="M12 10v6"/><path d="M9 13h6"/><path d="M20 20a2 2 0 0 0 2-2V8a2 2 0 0 0-2-2h-7.9a2 2 0 0 1-1.69-.9L9.6 3.9A2 2 0 0 0 7.93 3H4a2 2 0 0 0-2 2v13a2 2 0 0 0 2 2Z"/></svg><span>${escHtml(NF.btn)}</span>`;

    const panel = document.createElement("div");
    panel.setAttribute("data-mgy-new-folder-panel", "1");
    panel.setAttribute("data-mgy-ai-ui", "1");
    panel.style.cssText = "display:none;flex-direction:column;gap:10px;padding:12px 14px;border-top:1px solid var(--border, rgba(148,163,184,0.2));background:var(--onyx-frame, rgba(148,163,184,0.06));font-family:inherit;font-size:var(--text-sm, calc(0.8rem * var(--app-font-scale, 1)));";
    panel.innerHTML = `
      <div style="display:flex;flex-direction:column;gap:5px;">
        <div style="color:var(--muted-foreground, inherit);opacity:0.9;font-size:var(--text-xs, calc(0.7333rem * var(--app-font-scale, 1)));">${escHtml(NF.parentLabel)}</div>
        <div data-nf-chips style="display:flex;flex-wrap:wrap;gap:6px;"></div>
        <input data-nf-parent type="text" style="width:100%;box-sizing:border-box;padding:calc(6px * var(--app-font-scale, 1)) 10px;border-radius:var(--agy-radius-field, 18px);border:1px solid var(--card-border, var(--border));background:var(--card, transparent);color:var(--foreground, inherit);font-size:var(--text-sm, calc(0.8rem * var(--app-font-scale, 1)));font-family:var(--agy-font-mono, ui-monospace, SFMono-Regular, Menlo, monospace);outline:none;" />
      </div>
      <div style="display:flex;flex-direction:column;gap:5px;">
        <div style="color:var(--muted-foreground, inherit);opacity:0.9;font-size:var(--text-xs, calc(0.7333rem * var(--app-font-scale, 1)));">${escHtml(NF.nameLabel)}</div>
        <input data-nf-name type="text" placeholder="${escHtml(NF.namePh)}" style="width:100%;box-sizing:border-box;padding:calc(6px * var(--app-font-scale, 1)) 10px;border-radius:var(--agy-radius-field, 18px);border:1px solid var(--card-border, var(--border));background:var(--card, transparent);color:var(--foreground, inherit);font-family:inherit;font-size:var(--text-compact, calc(0.8667rem * var(--app-font-scale, 1)));outline:none;" />
      </div>
      <div data-nf-err style="display:none;color:var(--error, #f87171);font-size:var(--text-sm, calc(0.8rem * var(--app-font-scale, 1)));"></div>
      <div style="display:flex;justify-content:flex-end;align-items:center;gap:8px;padding-top:2px;">
        <button data-nf-cancel type="button" style="padding:calc(5px * var(--app-font-scale, 1)) 12px;border-radius:var(--agy-radius-field, 18px);border:1px solid var(--card-border, var(--border));background:transparent;color:var(--foreground, inherit);font-family:inherit;font-size:var(--text-sm, calc(0.8rem * var(--app-font-scale, 1)));font-weight:500;white-space:nowrap;flex-shrink:0;cursor:pointer;">${escHtml(NF.cancel)}</button>
        <button data-nf-submit type="button" style="padding:calc(5px * var(--app-font-scale, 1)) 14px;border-radius:var(--agy-radius-field, 18px);border:none;background:var(--primary, #0f766e);color:var(--primary-foreground, #ffffff);font-family:inherit;font-size:var(--text-sm, calc(0.8rem * var(--app-font-scale, 1)));font-weight:600;white-space:nowrap;flex-shrink:0;cursor:pointer;">${escHtml(NF.createAndAdd)}</button>
      </div>
    `;

    const chipsEl = panel.querySelector("[data-nf-chips]");
    const parentInp = panel.querySelector("[data-nf-parent]");
    const nameInp = panel.querySelector("[data-nf-name]");
    const errEl = panel.querySelector("[data-nf-err]");
    const cancelBtn = panel.querySelector("[data-nf-cancel]");
    const submitBtn = panel.querySelector("[data-nf-submit]");
    let dirsLoaded = false;

    const loadDirsIntoPanel = async () => {
      if (dirsLoaded && parentInp.value.trim()) return;
      try {
        const d = await fetchRecommendedDirs();
        dirsLoaded = true;
        if (!parentInp.value.trim()) {
          parentInp.value = d.defaultDir || d.currentPath || d.homePath || "";
        }
        chipsEl.textContent = "";
        const recs = Array.isArray(d.recommendedDirs) ? d.recommendedDirs.slice(0, 4) : [];
        recs.forEach((r) => {
          const chip = document.createElement("button");
          chip.type = "button";
          chip.style.cssText = "padding:calc(3px * var(--app-font-scale, 1)) 8px;border-radius:var(--agy-radius-field, 18px);border:1px solid var(--border, rgba(148,163,184,0.28));background:var(--card, rgba(148,163,184,0.08));color:var(--foreground, inherit);font-family:inherit;font-size:var(--text-xs, calc(0.7333rem * var(--app-font-scale, 1)));cursor:pointer;max-width:200px;overflow:hidden;text-overflow:ellipsis;white-space:nowrap;flex-shrink:0;";
          chip.textContent = r.displayPath || r.name || r.path;
          chip.setAttribute("data-mgy-tip", r.path);
          chip.setAttribute("aria-label", r.path);
          chip.addEventListener("click", (ev) => {
            ev.preventDefault();
            ev.stopPropagation();
            parentInp.value = r.path;
            nameInp.focus();
          });
          chipsEl.appendChild(chip);
        });
      } catch (_) {}
    };

    const doSubmit = async () => {
      const name = (nameInp.value || "").trim();
      const parentPath = (parentInp.value || "").trim();
      errEl.style.display = "none";
      if (!name) {
        errEl.textContent = NF.emptyErr;
        errEl.style.display = "block";
        nameInp.focus();
        return;
      }
      submitBtn.disabled = true;
      submitBtn.textContent = NF.creating;
      try {
        const createdPath = await createLocalFolder(parentPath, name);
        panel.style.display = "none";
        nameInp.value = "";
        await selectCreatedFolderViaPicker(addBtn, createdPath);
      } catch (err) {
        errEl.textContent = (err && err.message) || NF.failed;
        errEl.style.display = "block";
      } finally {
        submitBtn.disabled = false;
        submitBtn.textContent = NF.createAndAdd;
      }
    };

    nfBtn.addEventListener("click", (ev) => {
      ev.preventDefault();
      ev.stopPropagation();
      const open = panel.style.display === "flex";
      panel.style.display = open ? "none" : "flex";
      errEl.style.display = "none";
      if (!open) {
        loadDirsIntoPanel();
        setTimeout(() => nameInp.focus(), 40);
      }
    });
    cancelBtn.addEventListener("click", (ev) => {
      ev.preventDefault();
      ev.stopPropagation();
      panel.style.display = "none";
      errEl.style.display = "none";
    });
    submitBtn.addEventListener("click", (ev) => {
      ev.preventDefault();
      ev.stopPropagation();
      doSubmit();
    });
    nameInp.addEventListener("keydown", (ev) => {
      ev.stopPropagation();
      if (ev.key === "Enter") {
        ev.preventDefault();
        doSubmit();
      } else if (ev.key === "Escape") {
        ev.preventDefault();
        panel.style.display = "none";
      }
    });
    parentInp.addEventListener("keydown", (ev) => {
      ev.stopPropagation();
      if (ev.key === "Enter") {
        ev.preventDefault();
        nameInp.focus();
      }
    });

    btnRow.appendChild(nfBtn);
    outerCol.appendChild(panel);
  }

  function resolvePickerHeaderBlock(overlay, input) {
    if (!overlay || !input) return null;
    // Prefer direct child of .agy-fastpick (vertical flex-column card container)
    const fastpick = input.closest(".agy-fastpick");
    if (fastpick && overlay.contains(fastpick)) {
      let cur = input;
      while (cur && cur.parentElement && cur.parentElement !== fastpick) {
        cur = cur.parentElement;
      }
      if (cur && cur.parentElement === fastpick) {
        return cur;
      }
    }
    // Generic fallback: walk upward until parent is a vertical column (or non-flex block) inside overlay
    let cur = input.parentElement;
    while (cur && cur.parentElement && cur.parentElement !== overlay) {
      const p = cur.parentElement;
      const pcs = window.getComputedStyle ? window.getComputedStyle(p) : null;
      const isVerticalParent = !pcs || pcs.display !== "flex" || pcs.flexDirection === "column" || pcs.flexDirection === "column-reverse";
      if (isVerticalParent && cur.nextElementSibling) {
        return cur;
      }
      cur = p;
    }
    return input.closest("div.flex") || input.parentElement;
  }

  function mountNewFolderInInteractivePicker() {
    if (autoSelectingFolder) return;
    const found = findFolderPickerOverlay();
    if (!found) return;
    const { overlay, input } = found;
    if (overlay.querySelector('[data-mgy-picker-nf="1"]')) return;
    const headerBlock = resolvePickerHeaderBlock(overlay, input);
    if (!headerBlock || !headerBlock.parentElement) return;

    const confirmBtn = findPickerConfirmButton(overlay);
    if (confirmBtn) {
      confirmBtn.style.flexShrink = "0";
      confirmBtn.style.whiteSpace = "nowrap";
    }

    const strip = document.createElement("div");
    strip.setAttribute("data-mgy-picker-nf", "1");
    strip.setAttribute("data-mgy-ai-ui", "1");
    strip.style.cssText = "width:100%;box-sizing:border-box;flex:0 0 auto;display:flex;align-items:center;gap:8px;padding:10px 14px;border-top:1px solid var(--border, rgba(148,163,184,0.18));background:var(--onyx-frame, rgba(148,163,184,0.05));font-family:inherit;font-size:var(--text-sm, calc(0.8rem * var(--app-font-scale, 1)));";

    const openBtn = document.createElement("button");
    openBtn.type = "button";
    openBtn.style.cssText = "background:transparent;border:none;color:var(--primary, #0f766e);cursor:pointer;font-family:inherit;font-size:var(--text-sm, calc(0.8rem * var(--app-font-scale, 1)));font-weight:500;padding:2px 4px;display:inline-flex;align-items:center;gap:5px;white-space:nowrap;flex:0 0 auto;";
    openBtn.textContent = NF.pickerBtn;

    const formWrap = document.createElement("div");
    formWrap.style.cssText = "display:none;align-items:center;gap:6px;width:100%;min-width:0;";
    const nameInp = document.createElement("input");
    nameInp.type = "text";
    nameInp.placeholder = NF.namePh;
    nameInp.style.cssText = "flex:1 1 auto;min-width:0;padding:calc(5px * var(--app-font-scale, 1)) 10px;border-radius:var(--agy-radius-field, 18px);border:1px solid var(--card-border, var(--border));background:var(--card, transparent);color:var(--foreground, inherit);font-family:inherit;font-size:var(--text-sm, calc(0.8rem * var(--app-font-scale, 1)));outline:none;";
    const okBtn = document.createElement("button");
    okBtn.type = "button";
    okBtn.style.cssText = "flex:0 0 auto;padding:calc(5px * var(--app-font-scale, 1)) 12px;border-radius:var(--agy-radius-field, 18px);border:none;background:var(--primary, #0f766e);color:var(--primary-foreground, #ffffff);font-family:inherit;font-size:var(--text-sm, calc(0.8rem * var(--app-font-scale, 1)));font-weight:600;white-space:nowrap;cursor:pointer;";
    okBtn.textContent = NF.createAndSelect;
    const cancelBtn = document.createElement("button");
    cancelBtn.type = "button";
    cancelBtn.style.cssText = "flex:0 0 auto;padding:calc(5px * var(--app-font-scale, 1)) 10px;border-radius:var(--agy-radius-field, 18px);border:1px solid var(--card-border, var(--border));background:transparent;color:var(--foreground, inherit);font-family:inherit;font-size:var(--text-sm, calc(0.8rem * var(--app-font-scale, 1)));font-weight:500;white-space:nowrap;cursor:pointer;";
    cancelBtn.textContent = NF.cancel;
    const errSpan = document.createElement("span");
    errSpan.style.cssText = "display:none;color:var(--error, #f87171);font-size:var(--text-xs, calc(0.7333rem * var(--app-font-scale, 1)));white-space:nowrap;flex:0 0 auto;";

    formWrap.appendChild(nameInp);
    formWrap.appendChild(okBtn);
    formWrap.appendChild(cancelBtn);
    formWrap.appendChild(errSpan);

    const doPickerCreate = async () => {
      const name = (nameInp.value || "").trim();
      errSpan.style.display = "none";
      if (!name) {
        errSpan.textContent = NF.emptyErr;
        errSpan.style.display = "inline";
        nameInp.focus();
        return;
      }
      const rawCur = (input.value || "").trim();
      let parentPath = rawCur;
      okBtn.disabled = true;
      okBtn.textContent = NF.creating;
      try {
        let createdPath;
        try {
          createdPath = await createLocalFolder(parentPath, name);
        } catch (firstErr) {
          const lastSlash = Math.max(parentPath.lastIndexOf("/"), parentPath.lastIndexOf("\\"));
          if (lastSlash > 0 && !parentPath.endsWith("/") && !parentPath.endsWith("\\")) {
            createdPath = await createLocalFolder(parentPath.slice(0, lastSlash), name);
          } else {
            throw firstErr;
          }
        }
        setNativeInputValue(input, createdPath);
        const confirmBtn = findPickerConfirmButton(overlay);
        if (confirmBtn) {
          setTimeout(() => confirmBtn.click(), 60);
        }
      } catch (err) {
        errSpan.textContent = (err && err.message) || NF.failed;
        errSpan.style.display = "inline";
      } finally {
        okBtn.disabled = false;
        okBtn.textContent = NF.createAndSelect;
      }
    };

    openBtn.addEventListener("click", (ev) => {
      ev.preventDefault();
      ev.stopPropagation();
      openBtn.style.display = "none";
      formWrap.style.display = "flex";
      setTimeout(() => nameInp.focus(), 20);
    });
    cancelBtn.addEventListener("click", (ev) => {
      ev.preventDefault();
      ev.stopPropagation();
      formWrap.style.display = "none";
      openBtn.style.display = "inline-flex";
      errSpan.style.display = "none";
    });
    okBtn.addEventListener("click", (ev) => {
      ev.preventDefault();
      ev.stopPropagation();
      doPickerCreate();
    });
    nameInp.addEventListener("keydown", (ev) => {
      ev.stopPropagation();
      if (ev.key === "Enter") {
        ev.preventDefault();
        doPickerCreate();
      } else if (ev.key === "Escape") {
        ev.preventDefault();
        formWrap.style.display = "none";
        openBtn.style.display = "inline-flex";
      }
    });

    strip.appendChild(openBtn);
    strip.appendChild(formWrap);
    headerBlock.parentElement.insertBefore(strip, headerBlock.nextSibling);
  }

  function mountNewFolderEnhancements() {
    mountNewFolderInProjectStep();
    mountNewFolderInInteractivePicker();
  }

  // ---- Boot & Observers ----

  function start() {
    installPassiveSlashFetchTap();
    loadPrefs();
    const mountedInitially = mountFooterButton();
    mountNewFolderEnhancements();
    mountArtifactViewTranslateButtons();
    checkCascadeNavigationForTitleSync();

    let sidePanelObs = null;
    let sidePanelObsRoot = null;
    let sidePanelDebounceTimer = null;
    const ensureSidePanelArtifactObserver = () => {
      const panelRoot = document.querySelector("[data-side-panel-body]") || document.querySelector('[data-testid="aux-pane-split"]');
      if (!panelRoot) return;
      if (sidePanelObs && sidePanelObsRoot === panelRoot && panelRoot.isConnected) return;
      if (sidePanelObs) { sidePanelObs.disconnect(); sidePanelObs = null; sidePanelObsRoot = null; }
      sidePanelObsRoot = panelRoot;
      sidePanelObs = new MutationObserver((mutations) => {
        let sawExternal = false;
        for (let i = 0; i < mutations.length; i++) {
          const t = mutations[i].target;
          if (t && t.nodeType === 1 && t.closest && t.closest('[data-mgy-ai-ui="1"], [data-mgy-art-tr="1"]')) continue;
          sawExternal = true;
          break;
        }
        if (!sawExternal) return;
        if (sidePanelDebounceTimer) clearTimeout(sidePanelDebounceTimer);
        sidePanelDebounceTimer = setTimeout(() => {
          sidePanelDebounceTimer = null;
          mountArtifactViewTranslateButtons();
        }, 120);
      });
      sidePanelObs.observe(panelRoot, { childList: true, subtree: true });
    };
    ensureSidePanelArtifactObserver();

    let uiMountRaf = false;
    const scheduleUiMountCheck = () => {
      if (uiMountRaf) return;
      uiMountRaf = true;
      requestAnimationFrame(() => {
        uiMountRaf = false;
        if (!document.getElementById("mgy-desktop-sidebar-extras")) {
          mountFooterButton();
        }
        mountNewFolderEnhancements();
        ensureSidePanelArtifactObserver();
        mountArtifactViewTranslateButtons();
        checkCascadeNavigationForTitleSync();
      });
    };

    // OPT-07: One-shot bootstrap observer (childList only, NO characterData) that disconnects
    // immediately once #mgy-desktop-sidebar-extras mounts into the sidebar footer.
    let bootMountObs = null;
    const ensureBootMountObserver = () => {
      if (document.getElementById("mgy-desktop-sidebar-extras")) {
        if (bootMountObs) { bootMountObs.disconnect(); bootMountObs = null; }
        return;
      }
      if (bootMountObs) return;
      bootMountObs = new MutationObserver(() => {
        if (mountFooterButton()) {
          if (bootMountObs) { bootMountObs.disconnect(); bootMountObs = null; }
        }
      });
      bootMountObs.observe(document.documentElement, { childList: true, subtree: true });
    };
    if (!mountedInitially) {
      ensureBootMountObserver();
    }

    // OPT-07: Heavy root translation observer (childList + characterData + aria-expanded) is ONLY
    // connected when at least one DOM translation feature toggle is enabled and targetLang != en.
    let translationObsActive = false;
    const isAiUiOverlayNode = (n) =>
      !!(n && n.nodeType === 1 && n.getAttribute && (n.getAttribute("data-mgy-ai-ui") === "1" || n.getAttribute("data-mgy-slash-tr") === "1"));

    const isSelfOnlyChildListMutation = (mut) => {
      if (!mut || mut.type !== "childList") return false;
      const added = mut.addedNodes || [];
      const removed = mut.removedNodes || [];
      if (added.length === 0 && removed.length === 0) return false;
      for (let k = 0; k < added.length; k++) {
        if (!isAiUiOverlayNode(added[k])) return false;
      }
      for (let k = 0; k < removed.length; k++) {
        if (!isAiUiOverlayNode(removed[k])) return false;
      }
      return true;
    };

    const translationObs = new MutationObserver((mutations) => {
      if (!isDomTranslationActive()) {
        syncTranslationObserver();
        return;
      }
      let sawExternal = false;
      let sawChildList = false;
      for (let i = 0; i < mutations.length; i++) {
        const mut = mutations[i];
        if (isSelfOnlyChildListMutation(mut)) continue;
        const t = mut.target;
        if (t && t.nodeType === 3) {
          const rec = state.textOrigMap.get(t);
          if (rec && t.nodeValue === rec.tr) continue;
          if (t.parentElement && t.parentElement.closest && t.parentElement.closest('[data-testid="artifact-view"]')) continue;
        }
        if (t && t.nodeType === 1 && t.closest && t.closest('[data-mgy-ai-ui="1"], [data-mgy-art-tr="1"]')) {
          continue;
        }
        sawExternal = true;
        if (mut.type === "childList") sawChildList = true;
        if (sawExternal && sawChildList) break;
      }
      if (!sawExternal) return;
      if (sawChildList) scheduleUiMountCheck();
      scheduleDomScan();
    });

    syncTranslationObserver = () => {
      const shouldObserve = isDomTranslationActive();
      if (shouldObserve && !translationObsActive) {
        translationObs.observe(document.documentElement, {
          childList: true,
          subtree: true,
          characterData: true,
          attributes: true,
          attributeFilter: ["aria-expanded"]
        });
        translationObsActive = true;
      } else if (!shouldObserve && translationObsActive) {
        translationObs.disconnect();
        translationObsActive = false;
      }
    };
    syncTranslationObserver();

    // Lightweight user-driven triggers for New Folder modal, Artifact View button & sidebar re-mount when translation observer is OFF
    let clickMountTimer = null;
    let clickLateTimer = null;
    document.addEventListener("click", (ev) => {
      if (ev && ev.target && ev.target.closest && ev.target.closest('[data-mgy-art-tr-btn="1"]')) return;
      scheduleUiMountCheck();
      if (clickMountTimer) clearTimeout(clickMountTimer);
      clickMountTimer = setTimeout(() => {
        clickMountTimer = null;
        scheduleUiMountCheck();
        if (!document.getElementById("mgy-desktop-sidebar-extras")) {
          ensureBootMountObserver();
        }
      }, 150);
      if (clickLateTimer) clearTimeout(clickLateTimer);
      clickLateTimer = setTimeout(() => {
        clickLateTimer = null;
        ensureSidePanelArtifactObserver();
        mountArtifactViewTranslateButtons();
      }, 600);
    }, { capture: true, passive: true });
    window.addEventListener("popstate", () => {
      scheduleUiMountCheck();
    }, { passive: true });

    // Track explicit user clicks on thinking triggers & general tab activity so idle/background
    // autonomous runs never spam LLM endpoints with hundreds of unviewed thinking blocks.
    let scrollScanTimer = null;
    const markActivity = () => {
      state.lastUserActivityAt = Date.now();
    };
    document.addEventListener("pointerdown", (ev) => {
      markActivity();
      const trig = ev.target && ev.target.closest ? ev.target.closest('[data-testid="thinking-collapsible-trigger"]') : null;
      if (trig) {
        // Clicking a collapsed trigger marks it as explicitly user-expanded
        if (trig.getAttribute("aria-expanded") !== "true") {
          state.userExpandedTriggers.add(trig);
        } else {
          state.userExpandedTriggers.delete(trig);
        }
      }
    }, { capture: true, passive: true });
    document.addEventListener("keydown", markActivity, { passive: true });
    document.addEventListener("wheel", markActivity, { passive: true });
    // Defer expensive translation DOM scans until scrolling rests (`scrollend`),
    // falling back to a trailing debounced `scroll` listener on engines without `scrollend` (Safari < 26.2).
    const supportsScrollEnd = typeof window !== "undefined" && "onscrollend" in window;
    if (supportsScrollEnd) {
      document.addEventListener("scroll", markActivity, { capture: true, passive: true });
      document.addEventListener("scrollend", () => {
        markActivity();
        if (isDomTranslationActive()) {
          scheduleDomScan();
        }
      }, { capture: true, passive: true });
    } else {
      document.addEventListener("scroll", () => {
        markActivity();
        if (!isDomTranslationActive()) return;
        if (scrollScanTimer) clearTimeout(scrollScanTimer);
        scrollScanTimer = setTimeout(() => {
          scrollScanTimer = null;
          if (isDomTranslationActive()) scheduleDomScan();
        }, 160);
      }, { capture: true, passive: true });
    }
    document.addEventListener("visibilitychange", () => {
      if (document.visibilityState === "visible") {
        markActivity();
        if (!document.getElementById("mgy-desktop-sidebar-extras")) {
          ensureBootMountObserver();
        }
        if (isDomTranslationActive()) {
          scheduleDomScan();
        }
        if (Date.now() - quotaState.lastFetchedAt > 120000) {
          fetchQuotaSummary(false);
        }
      }
    });

    // Periodically refresh quota bar countdowns when visible (avoid redundant full trajectory dumps)
    setInterval(() => {
      if (document.visibilityState === "visible") {
        checkCascadeNavigationForTitleSync();
        if (Date.now() - quotaState.lastFetchedAt > 180000) {
          fetchQuotaSummary(false);
        } else if (!quotaState.collapsed && quotaState.groups.length) {
          renderQuotaCard();
        }
      }
    }, 30000);
  }

  if (document.readyState === "loading") {
    document.addEventListener("DOMContentLoaded", start);
  } else {
    start();
  }
})();
