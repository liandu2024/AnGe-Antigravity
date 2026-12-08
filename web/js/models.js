// 动态模型目录与常用模型（常用模型 1 / 常用模型 2 + 长按全模型二级选单）。
//
// 网关 GET /gateway/models 返回 language_server 当前可用的模型（含内部枚举）和建议默认模型；
// 设置页配置两个常用模型（均支持全部模型与全部思考强度），新会话首选常用模型 1；
// 单击模型胶囊在两个常用模型间快速切换；长按/右键列出全部模型（Gemini 蓝 / Claude 橙 / Orchestrator 钛灰）及二级思考强度（Low -> Medium -> High -> Extra，默认 Medium）。

const MODEL_FALLBACK = {
  gemini: "gemini-4-neon-high",
  claude: "claude-opus-4-6-thinking",
  orchestrator: "gemini-pro-orchestrator-neon"
};
const MODEL_ENUM_FALLBACK = {
  gemini: "MODEL_PLACEHOLDER_M532",
  claude: "MODEL_PLACEHOLDER_M26",
  orchestrator: "MODEL_PLACEHOLDER_M537"
};
const MODEL_CATALOG_KEY = "agy_model_catalog";
const MODEL_DEFAULT_KEY = (provider) => `agy_default_${provider}_model`;
const FAVORITE_MODEL_KEY = (slot) => `agy_favorite_model_${slot}`;
const IGNORED_PICKER_TAGS = new Set(["new", "fast", "notice", "提示"]);
const CLAUDE_ENUM_TOKENS = ["m26", "m35", "m400", "m401", "m402", "m403", "m404", "m405"];
const ORCHESTRATOR_ENUM_TOKENS = ["m537", "m667", "m681"];
const MODEL_FALLBACK_ORDER = [
  "gemini-4-neon-high", "gemini-4-neon-xhigh", "gemini-4-neon-medium", "gemini-4-neon-low",
  "gemini-4-carbon-medium", "gemini-4-carbon-high", "gemini-4-carbon-low",
  "gemini-4-argon-medium", "gemini-4-argon-high", "gemini-4-argon-low",
  "gemini-4-hydrogen-xhigh", "gemini-4-hydrogen-high", "gemini-4-hydrogen-medium", "gemini-4-hydrogen-low",
  "gemini-3.8-flash-high", "gemini-3.8-flash-medium", "gemini-3.8-flash-low",
  "claude-opus-5-5-high", "claude-opus-5-5-medium", "claude-opus-5-5-low",
  "claude-sonnet-5-5-high", "claude-sonnet-5-5-medium", "claude-sonnet-5-5-low",
  "claude-opus-4-6-thinking", "claude-sonnet-4-6",
  "gemini-pro-orchestrator-neon", "gemini-pro-orchestrator", "gemini-pro-orchestrator-argon"
];
const MODEL_STATIC_NAMES = {
  "gemini-4-neon-xhigh": "Gemini 4 Neon (XHigh)",
  "gemini-4-neon-high": "Gemini 4 Neon (High)",
  "gemini-4-neon-medium": "Gemini 4 Neon (Medium)",
  "gemini-4-neon-low": "Gemini 4 Neon (Low)",
  "gemini-4-neon": "Gemini 4 Neon",
  "gemini-4-hydrogen-xhigh": "Gemini 4 Hydrogen (XHigh)",
  "gemini-4-hydrogen-high": "Gemini 4 Hydrogen (High)",
  "gemini-4-hydrogen-medium": "Gemini 4 Hydrogen (Medium)",
  "gemini-4-hydrogen-low": "Gemini 4 Hydrogen (Low)",
  "gemini-4-carbon-high": "Gemini 4 Carbon (High)",
  "gemini-4-carbon-medium": "Gemini 4 Carbon (Medium)",
  "gemini-4-carbon-low": "Gemini 4 Carbon (Low)",
  "gemini-4-carbon": "Gemini 4 Carbon",
  "gemini-4-argon-high": "Gemini 4 Argon (High)",
  "gemini-4-argon-medium": "Gemini 4 Argon (Medium)",
  "gemini-4-argon-low": "Gemini 4 Argon (Low)",
  "gemini-3.8-flash-high": "Gemini 3.8 Flash (High)",
  "gemini-3.8-flash-medium": "Gemini 3.8 Flash (Medium)",
  "gemini-3.8-flash-low": "Gemini 3.8 Flash (Low)",
  "gemini-3.1-pro-high": "Gemini 3.1 Pro (High)",
  "gemini-3.1-pro-low": "Gemini 3.1 Pro (Low)",
  "claude-opus-5-5-high": "Claude Opus 5.5 (High)",
  "claude-opus-5-5-medium": "Claude Opus 5.5 (Medium)",
  "claude-opus-5-5-low": "Claude Opus 5.5 (Low)",
  "claude-sonnet-5-5-high": "Claude Sonnet 5.5 (High)",
  "claude-sonnet-5-5-medium": "Claude Sonnet 5.5 (Medium)",
  "claude-sonnet-5-5-low": "Claude Sonnet 5.5 (Low)",
  "claude-opus-4-6-thinking": "Claude Opus 4.6 (Thinking)",
  "claude-sonnet-4-6": "Claude Sonnet 4.6 (Thinking)",
  "gemini-pro-orchestrator-neon": "Orchestrator (Neon)",
  "orchestrator-neon": "Orchestrator (Neon)",
  "gemini-pro-orchestrator": "Orchestrator (Carbon)",
  "gemini-pro-orchestrator-argon": "Orchestrator (Argon)",
  "orchestrator-carbon": "Orchestrator (Carbon)",
  "orchestrator-argon": "Orchestrator (Argon)",
  "gemini-flash-worker-agy": "Gemini 4 Hydrogen (Orchestrator)",
  "gpt-oss-120b-medium": "GPT-OSS 120B (Medium)",
};

let modelCatalog = { models: [], defaults: {}, live: false };
let modelPrefsMutationGen = 0;
let lastWebModelCatalogSyncAt = 0;

function isClaudeModel(id) {
  const lower = String(id || "").toLowerCase();
  if (lower.includes("claude")) return true;
  return CLAUDE_ENUM_TOKENS.some((tok) => lower.includes(tok));
}

function modelProviderKind(id) {
  const lower = String(id || "").toLowerCase();
  if (isClaudeModel(lower)) return "claude";
  if (lower.includes("orch") || ORCHESTRATOR_ENUM_TOKENS.some((tok) => lower.includes(tok))) return "orchestrator";
  if (lower.includes("gpt")) return "other";
  return "gemini";
}

// 输入框上方胶囊的厂商名
function modelProviderLabel(id) {
  switch (modelProviderKind(id)) {
    case "claude": return "Claude";
    case "orchestrator": return "Orchestrator";
    case "other": return "GPT";
    default: return "Gemini";
  }
}

function normalizeDisplayName(raw) {
  return String(raw || "")
    .trim()
    .replace(/(\(|[\s,\-·/|:]\s*)(xhigh|extra(?:[\s\-]+high)?)\)/gi, "$1XHigh)");
}

function parsePureEffortRank(raw) {
  const s = String(raw || "").trim().toLowerCase();
  if (s === "xhigh" || s === "extra" || s === "extra high" || s === "extra-high") return 3;
  if (s === "high") return 2;
  if (s === "medium" || s === "med") return 1;
  if (s === "low") return 0;
  return -1;
}

function extractTrailingEffort(raw) {
  const trimmed = String(raw || "").trim();
  if (!trimmed) return null;
  const pure = parsePureEffortRank(trimmed);
  if (pure >= 0) return { base: "", rank: pure };
  const m = trimmed.match(/^(.*?)[\s,\-·/|:–—]+(extra[\s\-]+high|xhigh|extra|medium|med|high|low)$/i);
  if (!m) return null;
  const rank = parsePureEffortRank(m[2]);
  if (rank < 0) return null;
  return { base: m[1].trim(), rank };
}

function cleanOrchestratorModelPart(raw) {
  let s = String(raw || "").trim().replace(/^[\s\-·,/:|–—()]+|[\s\-·,/:|–—()]+$/g, "");
  const lower = s.toLowerCase();
  if (lower.startsWith("gemini 4 ")) s = s.slice("gemini 4 ".length);
  else if (lower.startsWith("gemini ")) s = s.slice("gemini ".length);
  else if (lower.startsWith("claude ")) s = s.slice("claude ".length);
  return s.replace(/^[\s\-·,/:|–—()]+|[\s\-·,/:|–—()]+$/g, "");
}

function parseOrchestratorName(fullName, id = "") {
  const normalized = normalizeDisplayName(fullName);
  const stripOrch = (text) => {
    let s = String(text || "").trim();
    if (/^orchestrator\b/i.test(s)) s = s.slice("orchestrator".length).trim();
    if (/\(orchestrator\)$/i.test(s)) s = s.slice(0, -"(orchestrator)".length).trim();
    else if (/\borchestrator$/i.test(s)) s = s.slice(0, -"orchestrator".length).trim();
    return cleanOrchestratorModelPart(s);
  };
  if (!normalized) {
    return { modelName: "", effortRank: parseEffortRank(id) };
  }
  const m = normalized.match(/^(.+?)\s*\(([^()]+)\)$/);
  if (m) {
    const prefix = m[1].trim();
    const inside = m[2].trim();
    const pureEffort = parsePureEffortRank(inside);
    if (pureEffort >= 0) {
      const pm = prefix.match(/^(.+?)\s*\(([^()]+)\)$/);
      if (pm) {
        const pBefore = pm[1].trim();
        const pInner = pm[2].trim();
        if (/^orchestrator\b/i.test(pBefore)) {
          return { modelName: cleanOrchestratorModelPart(pInner), effortRank: pureEffort };
        }
        if (/^orchestrator$/i.test(pInner)) {
          return { modelName: cleanOrchestratorModelPart(pBefore), effortRank: pureEffort };
        }
      }
      return { modelName: stripOrch(prefix), effortRank: pureEffort };
    }
    const split = extractTrailingEffort(inside);
    if (split) {
      if (/^orchestrator\b/i.test(prefix)) {
        return { modelName: cleanOrchestratorModelPart(split.base), effortRank: split.rank };
      }
      if (/^orchestrator$/i.test(split.base)) {
        return { modelName: cleanOrchestratorModelPart(prefix), effortRank: split.rank };
      }
      return { modelName: cleanOrchestratorModelPart(split.base), effortRank: split.rank };
    }
    const idRank = parseEffortRank(id);
    if (/^orchestrator\b/i.test(prefix)) {
      return { modelName: cleanOrchestratorModelPart(inside), effortRank: idRank };
    }
    if (/^orchestrator$/i.test(inside)) {
      return { modelName: cleanOrchestratorModelPart(prefix), effortRank: idRank };
    }
    return { modelName: stripOrch(normalized), effortRank: idRank };
  }
  const split = extractTrailingEffort(normalized);
  if (split) {
    return { modelName: stripOrch(split.base), effortRank: split.rank };
  }
  return { modelName: stripOrch(normalized), effortRank: parseEffortRank(id) };
}

function formatOrchestratorSlidePickerTitle(rawTitle) {
  const { modelName } = parseOrchestratorName(rawTitle);
  return modelName ? `Orch ${modelName}` : "Orch";
}

function formatModelIDAsDisplayName(id) {
  const trimmed = String(id || "").trim();
  if (!trimmed) return "";
  const staticHit = MODEL_STATIC_NAMES[trimmed.toLowerCase()];
  if (staticHit) return staticHit;
  const tokens = trimmed.split("-").filter(Boolean);
  if (!tokens.length) return trimmed;
  let qualifier = null;
  if (tokens.length >= 2 && tokens[tokens.length - 2].toLowerCase() === "extra" && tokens[tokens.length - 1].toLowerCase() === "high") {
    tokens.pop();
    tokens.pop();
    qualifier = "XHigh";
  } else {
    const qualifiers = new Set(["xhigh", "extra", "high", "medium", "low", "thinking"]);
    if (tokens.length > 1 && qualifiers.has(tokens[tokens.length - 1].toLowerCase())) {
      const q = tokens.pop().toLowerCase();
      qualifier = (q === "xhigh" || q === "extra") ? "XHigh" : (q.charAt(0).toUpperCase() + q.slice(1));
    }
  }
  const lowerTokens = tokens.map((t) => t.toLowerCase());
  const isGeminiProOrch = lowerTokens.length >= 3 && lowerTokens[0] === "gemini" && lowerTokens[1] === "pro" && lowerTokens[2] === "orchestrator";
  if (isGeminiProOrch || lowerTokens[0] === "orchestrator") {
    const rest = isGeminiProOrch ? tokens.slice(3) : tokens.slice(1);
    const modelName = rest.length
      ? rest.map((tok) => (/^[a-z]/i.test(tok) ? tok.charAt(0).toUpperCase() + tok.slice(1) : tok)).join(" ")
      : (isGeminiProOrch ? "Carbon" : "");
    const base = modelName ? `Orchestrator (${modelName})` : "Orchestrator";
    return qualifier ? `${base} (${qualifier})` : base;
  }
  const parts = [];
  for (const tok of tokens) {
    if (/^\d+$/.test(tok) && parts.length && /^[\d.]+$/.test(parts[parts.length - 1])) {
      parts[parts.length - 1] += `.${tok}`;
    } else if (/^(gpt|oss)$/i.test(tok)) {
      parts.push(tok.toUpperCase());
    } else if (/^[a-z]/i.test(tok)) {
      parts.push(tok.charAt(0).toUpperCase() + tok.slice(1));
    } else {
      parts.push(tok);
    }
  }
  const base = parts.join(" ");
  return qualifier ? `${base} (${qualifier})` : base;
}

function formatPickerLabel(name, tag) {
  const cleanName = normalizeDisplayName(name);
  const cleanTag = String(tag || "").trim();
  if (cleanTag && !IGNORED_PICKER_TAGS.has(cleanTag.toLowerCase())) {
    return `${cleanName} · ${cleanTag}`;
  }
  return cleanName;
}

function modelDisplayName(id) {
  const m = modelCatalog.models.find((x) => x.id === id);
  return (m && m.name) ? normalizeDisplayName(m.name) : formatModelIDAsDisplayName(id);
}

function formatFullNameToCompact(full) {
  const trimmed = normalizeDisplayName(full);
  if (!trimmed) return "";
  if (/^orchestrator\b/i.test(trimmed)) {
    const { modelName, effortRank } = parseOrchestratorName(trimmed);
    const base = modelName ? `Orch ${modelName}` : "Orch";
    if (effortRank >= 0) {
      const shortEffort = ["Low", "Med", "High", "XHigh"][effortRank];
      return `${base} · ${shortEffort}`;
    }
    return base;
  }
  const match = trimmed.match(/^(.+?)\s*\(([^)]+)\)$/);
  if (match) {
    let base = match[1].trim();
    let variant = match[2].trim();
    const bl = base.toLowerCase();
    if (bl.startsWith("gemini 4 ")) base = base.slice("gemini 4 ".length);
    else if (bl.startsWith("gemini ")) base = base.slice("gemini ".length);
    else if (bl.startsWith("claude ")) base = base.slice("claude ".length);
    else if (bl.startsWith("orchestrator")) base = "Orch";
    const vl = variant.toLowerCase();
    if (vl === "medium") variant = "Med";
    else if (vl === "thinking") variant = "Think";
    else if (vl === "xhigh" || vl === "extra" || vl === "extra high" || vl === "extra-high") variant = "XHigh";
    return `${base} · ${variant}`;
  }
  let base = trimmed;
  const bl = base.toLowerCase();
  if (bl.startsWith("gemini 4 ")) base = base.slice("gemini 4 ".length);
  else if (bl.startsWith("gemini ")) base = base.slice("gemini ".length);
  else if (bl.startsWith("claude ")) base = base.slice("claude ".length);
  else if (bl.startsWith("orchestrator")) base = "Orch";
  return base;
}

function compactModelDisplayName(id) {
  return formatFullNameToCompact(modelDisplayName(id));
}

function providerSortRank(p) {
  switch (String(p || "").toLowerCase()) {
    case "gemini": return 0;
    case "claude": return 1;
    case "orchestrator": return 2;
    default: return 3;
  }
}

function isExcludedPickerModelId(id) {
  const lower = String(id || "").trim().toLowerCase();
  return lower.includes("gpt-oss") || lower.endsWith("-disabled");
}

function allSortedModelOptions() {
  const filtered = (modelCatalog.models || []).filter((m) => !isExcludedPickerModelId(m.id));
  const raw = filtered.length > 0
    ? filtered
    : MODEL_FALLBACK_ORDER.map((id) => ({ id, name: MODEL_STATIC_NAMES[id], provider: modelProviderKind(id) }));
  return raw.map((opt, index) => ({ opt, index })).sort((a, b) => {
    const ka = modelProviderKind(a.opt.id);
    const kb = modelProviderKind(b.opt.id);
    const pa = (ka === "orchestrator" || !a.opt.provider) ? ka : a.opt.provider.toLowerCase();
    const pb = (kb === "orchestrator" || !b.opt.provider) ? kb : b.opt.provider.toLowerCase();
    const ra = providerSortRank(pa);
    const rb = providerSortRank(pb);
    if (ra !== rb) return ra - rb;
    return a.index - b.index;
  }).map((x) => x.opt);
}

function parseEffortRank(labelOrId) {
  const pure = parsePureEffortRank(labelOrId);
  if (pure >= 0) return pure;
  const s = String(labelOrId || "").trim().toLowerCase();
  if (s.endsWith("-xhigh") || s.endsWith("-extra-high") || s.endsWith("-extra")) return 3;
  if (s.endsWith("-high")) return 2;
  if (s.endsWith("-medium")) return 1;
  if (s.endsWith("-low")) return 0;
  return -1;
}

function effortDisplayLabel(label, id) {
  const r = parseEffortRank(label) >= 0 ? parseEffortRank(label) : parseEffortRank(id);
  return ["Low", "Medium", "High", "XHigh"][r] || label;
}

function modelEffortRank(id) {
  const direct = parseEffortRank(id);
  if (direct >= 0) return direct;
  const full = modelDisplayName(id);
  const m = full.match(/\(([^()]+)\)$/);
  if (m) {
    const pure = parsePureEffortRank(m[1]);
    if (pure >= 0) return pure;
    const split = extractTrailingEffort(m[1]);
    if (split) return split.rank;
  }
  return -1;
}

function buildModelFamilies() {
  const opts = allSortedModelOptions();
  const map = new Map();
  const order = [];
  for (const opt of opts) {
    const fullName = opt.name ? normalizeDisplayName(opt.name) : modelDisplayName(opt.id);
    const kind = modelProviderKind(opt.id);
    const optProv = String(opt.provider || "").toLowerCase();
    const prov = (kind === "orchestrator" || optProv === "orchestrator" || /^orchestrator\b/i.test(fullName))
      ? "orchestrator"
      : (optProv || kind);

    let familyName = fullName;
    let variantLabel = "默认";
    if (prov === "orchestrator") {
      const { modelName, effortRank } = parseOrchestratorName(fullName, opt.id);
      familyName = modelName ? `Orchestrator (${modelName})` : "Orchestrator";
      if (effortRank >= 0) {
        variantLabel = ["Low", "Medium", "High", "XHigh"][effortRank];
      }
    } else {
      const m = fullName.match(/^(.+?)\s*\(([^)]+)\)$/);
      if (m) {
        familyName = m[1].trim();
        variantLabel = m[2].trim();
      }
    }
    const variant = { id: opt.id, label: variantLabel, rawName: fullName, tag: opt.tag || null, quotaPool: opt.quotaPool || null };
    if (!map.has(familyName)) {
      order.push(familyName);
      map.set(familyName, { id: familyName, name: familyName, provider: prov, variants: [variant] });
    } else {
      map.get(familyName).variants.push(variant);
    }
  }
  const families = order.map((k) => {
    const fam = map.get(k);
    const variantRank = (v) => (parseEffortRank(v.label) >= 0 ? parseEffortRank(v.label) : parseEffortRank(v.id));
    const hasEffort = fam.variants.length > 1 && fam.variants.every((v) => variantRank(v) >= 0);
    const hasAnyEffort = fam.variants.length > 1 && fam.variants.some((v) => variantRank(v) >= 0);
    const ordered = hasAnyEffort
      ? [...fam.variants].sort((a, b) => {
          const ra = variantRank(a) >= 0 ? variantRank(a) : Number.MAX_SAFE_INTEGER;
          const rb = variantRank(b) >= 0 ? variantRank(b) : Number.MAX_SAFE_INTEGER;
          return ra - rb; // Low -> Medium -> High -> Extra
        })
      : fam.variants;
    const medIdx = ordered.findIndex((v) => variantRank(v) === 1);
    const highIdx = ordered.findIndex((v) => variantRank(v) === 2);
    const extraIdx = ordered.findIndex((v) => variantRank(v) === 3);
    const defaultIdx = fam.provider === "orchestrator"
      ? (highIdx >= 0 ? highIdx : (medIdx >= 0 ? medIdx : (extraIdx >= 0 ? extraIdx : 0)))
      : (medIdx >= 0 ? medIdx : (highIdx >= 0 ? highIdx : 0));
    return {
      ...fam,
      hasEffortVariants: hasEffort,
      hasAnyEffortVariants: hasAnyEffort,
      variantsTopToBottom: ordered,
      defaultVariantIndex: defaultIdx
    };
  });
  return families.map((f, idx) => ({ f, idx })).sort((a, b) => {
    const r = providerSortRank(a.f.provider) - providerSortRank(b.f.provider);
    return r !== 0 ? r : a.idx - b.idx;
  }).map((x) => x.f);
}

// 常用模型读写（自动从旧版 default_gemini / default_claude 迁移）
function getFavoriteModel(slot) {
  let saved = "";
  try {
    saved = localStorage.getItem(FAVORITE_MODEL_KEY(slot)) || "";
    if (!saved) {
      const legacyKey = slot === 1 ? MODEL_DEFAULT_KEY("gemini") : MODEL_DEFAULT_KEY("claude");
      saved = localStorage.getItem(legacyKey) || "";
    }
  } catch (_) {}
  const fallback = slot === 1 ? MODEL_FALLBACK.gemini : MODEL_FALLBACK.claude;
  const resolved = saved || fallback;
  return validatedFavoriteModel(resolved, fallback, slot === 2 ? getFavoriteModelSafeRaw(1) : null);
}

function getFavoriteModelSafeRaw(slot) {
  try {
    return localStorage.getItem(FAVORITE_MODEL_KEY(slot)) || (slot === 1 ? localStorage.getItem(MODEL_DEFAULT_KEY("gemini")) : localStorage.getItem(MODEL_DEFAULT_KEY("claude"))) || (slot === 1 ? MODEL_FALLBACK.gemini : MODEL_FALLBACK.claude);
  } catch (_) {
    return slot === 1 ? MODEL_FALLBACK.gemini : MODEL_FALLBACK.claude;
  }
}

function setFavoriteModel(slot, id) {
  try {
    localStorage.setItem(FAVORITE_MODEL_KEY(slot), id);
  } catch (_) {}
}

function validatedFavoriteModel(saved, fallback, avoid = null) {
  const selectable = (modelCatalog.models || []).filter((m) => !isExcludedPickerModelId(m.id));
  if (!modelCatalog.live || !selectable.length) return saved;
  if (selectable.some((m) => m.id === saved)) return saved;
  const differs = (id) => !avoid || id.toLowerCase() !== avoid.toLowerCase();
  const savedKind = modelProviderKind(saved);
  const provDefault = modelCatalog.defaults[savedKind];
  if (provDefault && selectable.some((m) => m.id === provDefault) && differs(provDefault)) return provDefault;
  if (selectable.some((m) => m.id === fallback) && differs(fallback)) return fallback;
  const other = selectable.find((m) => differs(m.id));
  return other ? other.id : (selectable[0]?.id || saved);
}

function getDefaultModel(provider) {
  return provider === "claude" ? getFavoriteModel(2) : getFavoriteModel(1);
}

// 单击胶囊在两个常用模型间快切（当前是第 3 个模型时回切常用模型 1）
function modelToggleTarget(current) {
  const fav1 = getFavoriteModel(1);
  const fav2 = getFavoriteModel(2);
  if (!fav1) return fav2 || current;
  if (!fav2) return fav1;
  return String(current || "").toLowerCase() === fav1.toLowerCase() ? fav2 : fav1;
}

// language_server 里切换默认模型用的内部枚举
function modelEnumFor(id) {
  const m = modelCatalog.models.find((x) => x.id === id);
  if (m && m.enum) return m.enum;
  const kind = modelProviderKind(id);
  return MODEL_ENUM_FALLBACK[kind] || MODEL_ENUM_FALLBACK.gemini;
}

function resolveActiveModel(raw, current) {
  const value = String(raw || "").trim();
  if (!value) return current;
  if (value.toUpperCase().startsWith("MODEL_")) {
    const m = modelCatalog.models.find((x) => x.enum === value);
    if (m) return m.id;
    return modelProviderKind(value) === "claude" ? getFavoriteModel(2) : getFavoriteModel(1);
  }
  return value;
}

async function saveFavoriteModelsToGateway(fav1, fav2, ifUnset = false) {
  try {
    const resp = await fetch("/gateway/model-preferences", {
      method: "PUT",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({
        favoriteModel1: String(fav1 || "").trim(),
        favoriteModel2: String(fav2 || "").trim(),
        ifUnset: Boolean(ifUnset)
      })
    });
    if (!resp.ok) return null;
    return await resp.json().catch(() => null);
  } catch (_) {
    return null;
  }
}

function shouldSeedWebModelPreferences(fav1, fav2, data) {
  if (!data || data.live !== true || !data.modelPreferences || data.modelPreferences.customized) {
    return false;
  }
  const def1 = (data.defaults && data.defaults.gemini) || MODEL_FALLBACK.gemini;
  const def2 = (data.defaults && data.defaults.claude) || MODEL_FALLBACK.claude;
  const norm = (s) => String(s || "").trim().toLowerCase();
  const isCustom1 = norm(fav1) !== norm(MODEL_FALLBACK.gemini) && norm(fav1) !== norm(def1);
  const isCustom2 = norm(fav2) !== norm(MODEL_FALLBACK.claude) && norm(fav2) !== norm(def2);
  return isCustom1 || isCustom2;
}

function applyModelCatalog(data, opts = {}) {
  if (!data || !Array.isArray(data.models) || data.models.length === 0) return;
  const fromCache = Boolean(opts.fromCache);
  const adoptRemote = opts.adoptRemote !== false;
  modelCatalog = {
    models: data.models,
    defaults: data.defaults || {},
    live: data.live === true,
    accountEmail: data.accountEmail || "",
    modelPreferences: data.modelPreferences || null
  };
  if (adoptRemote) {
    const oldFav1 = getFavoriteModelSafeRaw(1);
    const remote = !fromCache ? data.modelPreferences : null;
    const raw1 = (remote && remote.customized && remote.favoriteModel1) ? remote.favoriteModel1 : oldFav1;
    const raw2 = (remote && remote.customized && remote.favoriteModel2) ? remote.favoriteModel2 : getFavoriteModelSafeRaw(2);
    const f1 = modelCatalog.live ? validatedFavoriteModel(raw1, MODEL_FALLBACK.gemini, null) : raw1;
    setFavoriteModel(1, f1);
    const f2 = modelCatalog.live ? validatedFavoriteModel(raw2, MODEL_FALLBACK.claude, f1) : raw2;
    setFavoriteModel(2, f2);
    if (typeof activeModel !== "undefined" && (!activeModel || activeModel === oldFav1)) {
      activeModel = f1;
    }
    if (!fromCache && shouldSeedWebModelPreferences(f1, f2, data)) {
      saveFavoriteModelsToGateway(f1, f2, true);
    }
  }
  if (typeof updateModelSwitchUI === "function") updateModelSwitchUI();
  renderFavoriteModelSettings();
}

async function loadModelCatalog(force = false) {
  if (!force) {
    try {
      const cached = JSON.parse(localStorage.getItem(MODEL_CATALOG_KEY) || "null");
      if (cached) applyModelCatalog(cached, { fromCache: true, adoptRemote: false });
    } catch (_) {}
  }
  const startGen = modelPrefsMutationGen;
  try {
    const resp = await fetch(force ? "/gateway/models?refresh=1" : "/gateway/models");
    if (!resp.ok) return;
    const data = await resp.json();
    lastWebModelCatalogSyncAt = Date.now();
    applyModelCatalog(data, { fromCache: false, adoptRemote: startGen === modelPrefsMutationGen });
    try {
      localStorage.setItem(MODEL_CATALOG_KEY, JSON.stringify(data));
    } catch (_) {}
  } catch (_) {}
}

function renderFavoriteModelSettings() {
  const options = allSortedModelOptions();
  const groupDefs = [
    { key: "gemini", title: "Gemini" },
    { key: "claude", title: "Claude" },
    { key: "orchestrator", title: "Orchestrator" },
    { key: "other", title: "其他模型" }
  ];
  for (const slot of [1, 2]) {
    const select = document.getElementById(`settings-favorite-${slot}`);
    if (!select) continue;
    const current = getFavoriteModel(slot);
    const hasCurrent = options.some((m) => m.id === current);
    const parts = [];
    if (!hasCurrent && current) {
      parts.push(`<option value="${escapeHtml(current)}">${escapeHtml(modelDisplayName(current))}</option>`);
    }
    for (const grp of groupDefs) {
      const items = options.filter((m) => {
        const k = modelProviderKind(m.id);
        const resolved = (k === "orchestrator" || !m.provider) ? k : m.provider.toLowerCase();
        return grp.key === "other" ? !["gemini", "claude", "orchestrator"].includes(resolved) : resolved === grp.key;
      });
      if (!items.length) continue;
      const optsHtml = items.map((m) => {
        const label = formatPickerLabel(m.name || modelDisplayName(m.id), m.tag);
        return `<option value="${escapeHtml(m.id)}">${escapeHtml(label)}</option>`;
      }).join("");
      parts.push(`<optgroup label="${grp.title}">${optsHtml}</optgroup>`);
    }
    select.innerHTML = parts.join("");
    select.value = current;
  }
  const note = document.getElementById("settings-models-note");
  if (note) {
    note.textContent = modelCatalog.live
      ? "新会话默认使用首选模型，已有会话自动同步电脑端最新模型；短按模型胶囊切换首选与次选，长按可任选模型。"
      : "当前显示内置模型列表；新会话默认使用首选模型，已有会话自动同步电脑端最新模型；短按模型胶囊切换首选与次选，长按可任选模型。";
  }
}

function initModelSettings() {
  for (const slot of [1, 2]) {
    document.getElementById(`settings-favorite-${slot}`)?.addEventListener("change", (e) => {
      const prevFav1 = getFavoriteModel(1);
      modelPrefsMutationGen += 1;
      setFavoriteModel(slot, e.target.value);
      const nextFav1 = getFavoriteModel(1);
      const nextFav2 = getFavoriteModel(2);
      if (slot === 1 && typeof activeModel !== "undefined" && (!activeModel || activeModel === prevFav1)) {
        activeModel = nextFav1;
      }
      saveFavoriteModelsToGateway(nextFav1, nextFav2, false);
      if (typeof updateModelSwitchUI === "function") updateModelSwitchUI();
    });
  }
  document.addEventListener("visibilitychange", () => {
    if (document.visibilityState === "visible" && Date.now() - lastWebModelCatalogSyncAt >= 15000) {
      loadModelCatalog(false);
    }
  });
  document.getElementById("btn-refresh-models")?.addEventListener("click", async (e) => {
    const btn = e.currentTarget;
    const label = btn.querySelector("span");
    const origText = label ? label.textContent : "";
    btn.disabled = true;
    if (label) label.textContent = "正在刷新...";
    try {
      await loadModelCatalog(true);
      if (label) label.textContent = modelCatalog.live ? "已刷新" : "刷新失败，仍为内置列表";
    } finally {
      setTimeout(() => {
        btn.disabled = false;
        if (label) label.textContent = origText || "刷新模型列表";
      }, 1200);
    }
  });
  renderFavoriteModelSettings();
  loadModelCatalog();
}

// Web 端长按 / 右键全模型二级菜单（蓝色 Gemini / 橙色 Claude / 石墨钛灰 Orchestrator；二级菜单 Low -> Medium -> High -> Extra，默认 Medium）
let webPickerState = null;
let _webPickerRepositionCleanup = null;

function _cleanupWebPickerReposition() {
  if (typeof _webPickerRepositionCleanup === "function") {
    try { _webPickerRepositionCleanup(); } catch (_) {}
  }
  _webPickerRepositionCleanup = null;
}

function dismissWebModelPicker(opts = {}) {
  _cleanupWebPickerReposition();
  const overlay = document.getElementById("model-picker-overlay");
  if (overlay) {
    if (!opts.fromPopover && window.AgyPopover) {
      window.AgyPopover.close(overlay, { silent: true });
    } else {
      overlay.classList.add("hidden");
    }
    overlay.replaceChildren();
  }
  document.getElementById("btn-model-switch")?.setAttribute("aria-expanded", "false");
  webPickerState = null;
}

function splitModelNameAndEffort(fullName, id = "") {
  const normalized = normalizeDisplayName(fullName || modelDisplayName(id));
  const effortRank = modelEffortRank(id);
  const effortText = effortRank >= 0 ? ["Low", "Medium", "High", "Extra High"][effortRank] : "";
  if (/^orchestrator\b/i.test(normalized)) {
    const parsed = parseOrchestratorName(normalized, id);
    const sub = [parsed.modelName ? `Gemini 4 ${parsed.modelName}` : "", parsed.effortRank >= 0 ? ["Low", "Medium", "High", "Extra High"][parsed.effortRank] : ""]
      .filter(Boolean).join(" ");
    return { baseName: "Orchestrator", effortText: sub || effortText };
  }
  const m = normalized.match(/^(.+?)\s*\(([^()]+)\)$/);
  if (m) {
    const inside = m[2].trim();
    const r = parsePureEffortRank(inside);
    if (r >= 0) {
      return { baseName: m[1].trim(), effortText: ["Low", "Medium", "High", "Extra High"][r] };
    }
    return { baseName: m[1].trim(), effortText: inside };
  }
  return { baseName: normalized || id, effortText };
}

function localizedEffortLabel(label, id) {
  const r = parseEffortRank(label) >= 0 ? parseEffortRank(label) : parseEffortRank(id);
  const zh = typeof document !== "undefined" && String(document.documentElement.getAttribute("lang") || "").startsWith("zh");
  if (r === 0) return zh ? "低" : "Low";
  if (r === 1) return zh ? "中" : "Medium";
  if (r === 2) return zh ? "高" : "High";
  if (r === 3) return "Extra High";
  return effortDisplayLabel(label, id);
}

// --- 模型选择器行内额度余量（复用行色胶囊，默认 5h，可在 设置 → 外观与主题 → 界面显示 中切换） ---
const MODEL_PICKER_QUOTA_ENABLED_KEY = "mgy.modelPickerQuotaEnabled";
const MODEL_PICKER_QUOTA_WEEKLY_KEY = "mgy.modelPickerQuotaWeekly";

function isModelPickerQuotaEnabled() {
  if (window.CompactModePrefs && typeof window.CompactModePrefs.shouldShowModelPickerQuota === "function") {
    return window.CompactModePrefs.shouldShowModelPickerQuota();
  }
  try { return localStorage.getItem(MODEL_PICKER_QUOTA_ENABLED_KEY) !== "0"; } catch (_) { return true; }
}

function isModelPickerQuotaWeekly() {
  try { return localStorage.getItem(MODEL_PICKER_QUOTA_WEEKLY_KEY) === "1"; } catch (_) { return false; }
}

const CLAUDE_ORCHESTRATOR_TOKENS = ["claude", "opus", "sonnet", "haiku", "anthropic"];

function orchestratorUsesClaudeQuotaPool(row) {
  const variants = row.variants || [];
  const explicit = variants
    .map((v) => String(v.quotaPool || "").trim().toLowerCase())
    .find(Boolean);
  if (explicit === "claude") return true;
  if (explicit === "gemini") return false;
  const titleLower = String(row.title || "").toLowerCase();
  if (CLAUDE_ORCHESTRATOR_TOKENS.some((tok) => titleLower.includes(tok))) return true;
  return variants.some((v) => {
    const idLower = String(v.id || "").toLowerCase();
    const rawLower = String(v.rawName || "").toLowerCase();
    return isClaudeModel(idLower) || CLAUDE_ORCHESTRATOR_TOKENS.some((tok) => idLower.includes(tok) || rawLower.includes(tok));
  });
}

function modelPickerQuotaPercent(row) {
  if (!isModelPickerQuotaEnabled()) return null;
  const data = typeof currentCockpitQuotas !== "undefined" ? currentCockpitQuotas : null;
  const acc = data && (data.current_account || (data.accounts && data.accounts[0]));
  if (!acc) return null;
  const weekly = isModelPickerQuotaWeekly();
  const provider = String(row.provider || "");
  let bucket = null;
  if (provider === "claude" || (provider === "orchestrator" && orchestratorUsesClaudeQuotaPool(row))) {
    bucket = weekly ? acc.claude_weekly : (acc.claude_5h || acc.claude_weekly);
  } else if (provider === "gemini" || provider === "orchestrator") {
    const haystack = [row.title, ...(row.variants || []).map((v) => `${v.id || ""} ${v.rawName || ""}`)].join(" ").toLowerCase();
    if (haystack.includes("argon") && acc.gemini_4_argon) {
      bucket = acc.gemini_4_argon;
    } else {
      bucket = weekly ? acc.gemini_weekly : (acc.gemini_5h || acc.gemini_weekly);
    }
  }
  if (!bucket || typeof bucket.remaining_percent !== "number") return null;
  return Math.round(Math.min(100, Math.max(0, bucket.remaining_percent)));
}

function activeModelQuotaPercent(modelId) {
  const id = String(modelId || "").trim();
  if (!id) return null;
  const list = Array.isArray(modelCatalog?.models) ? modelCatalog.models : [];
  const lower = id.toLowerCase();
  const matched = list.find((m) => String(m.id || "").toLowerCase() === lower || String(m.enum || "").toLowerCase() === lower);
  const provider = matched?.provider && matched.provider !== "other"
    ? matched.provider
    : modelProviderKind(id);
  const row = {
    provider,
    title: matched?.name || id,
    variants: [{ id: matched?.id || id, rawName: matched?.name || id, quotaPool: matched?.quotaPool || "" }],
  };
  return modelPickerQuotaPercent(row);
}

function modelPickerQuotaPillHtml(row) {
  const pct = modelPickerQuotaPercent(row);
  if (pct === null) return "";
  return `<span class="mp-quota${pct <= 20 ? " is-low" : ""}">${pct}%</span>`;
}

function openWebModelPicker(anchorEl) {
  const chatInput = document.getElementById("chat-input");
  if (chatInput && document.activeElement === chatInput) {
    try { chatInput.blur(); } catch (_) {}
  }
  if (typeof dismissWebWorkflowPicker === "function") dismissWebWorkflowPicker();
  window.AgyShell?.closeAnchoredPopover?.();
  if (window.Phase3?.closePermMenu) window.Phase3.closePermMenu();
  else document.getElementById("phase3-perm-menu")?.classList.add("hidden");
  const overlay = document.getElementById("model-picker-overlay");
  if (!overlay || !anchorEl) return;
  if (window.AgyPopover?.wasJustDismissedBy?.(overlay, anchorEl)) return;
  if (window.AgyPopover ? window.AgyPopover.isOpen(overlay) : !overlay.classList.contains("hidden")) {
    dismissWebModelPicker();
    return;
  }
  const families = buildModelFamilies();
  const rows = [];
  let prevProv = null;
  for (const fam of families) {
    const isGroupStart = prevProv !== null && prevProv !== fam.provider;
    if (!fam.hasEffortVariants && fam.variantsTopToBottom.length > 1 && fam.provider !== "orchestrator") {
      fam.variantsTopToBottom.forEach((v, idx) => {
        rows.push({
          id: v.id,
          title: v.rawName,
          provider: fam.provider,
          tag: v.tag || "",
          isGroupStart: idx === 0 ? isGroupStart : false,
          variants: [v],
          defaultVariantIndex: 0,
          hasSubmenu: false,
          usesEffortLabels: false
        });
      });
    } else {
      const firstTag = (fam.variantsTopToBottom.find((v) => v.tag)?.tag) || "";
      rows.push({
        id: fam.id,
        title: fam.name,
        provider: fam.provider,
        tag: firstTag,
        isGroupStart,
        variants: fam.variantsTopToBottom,
        defaultVariantIndex: fam.defaultVariantIndex,
        hasSubmenu: fam.variantsTopToBottom.length > 1,
        usesEffortLabels: fam.hasEffortVariants || fam.hasAnyEffortVariants
      });
    }
    prevProv = fam.provider;
  }
  if (!rows.length) return;

  const anchor = anchorEl.getBoundingClientRect();
  const activeIdx = rows.findIndex((r) => r.variants.some((v) => v.id === activeModel));
  const expandedIdx = activeIdx >= 0 && rows[activeIdx].hasSubmenu ? activeIdx : null;
  webPickerState = { rows, anchor, expandedIdx, anchorEl, hasRendered: false };
  anchorEl.setAttribute("aria-expanded", "true");
  if (window.AgyPopover) {
    const res = window.AgyPopover.open(overlay, {
      anchorEl,
      anchorName: "--agy-model-anchor",
      placement: "above",
      align: "start",
      useAnchorPositioning: false,
      onClose: () => dismissWebModelPicker({ fromPopover: true }),
    });
    if (res && res.toggledOff) {
      anchorEl.setAttribute("aria-expanded", "false");
      webPickerState = null;
      return;
    }
  } else {
    overlay.classList.remove("hidden");
  }
  renderWebModelPicker();
}

function buildEffortSubmenuMarkup(row, idx) {
  const tr = (s) => (typeof t === "function" ? t(s) : s);
  const subItems = row.variants.map((v) => {
    const sel = v.id === activeModel;
    const lbl = row.usesEffortLabels ? localizedEffortLabel(v.label, v.id) : v.label;
    return `
      <button type="button" class="agy-mp-row${sel ? " is-active" : ""}" data-variant-id="${escapeHtml(v.id)}">
        <span class="agy-mp-name">${escapeHtml(lbl)}</span>
        <span class="agy-mp-right">${sel ? '<span class="agy-mp-check">✓</span>' : ""}</span>
      </button>`;
  }).join("");
  return `
    <div class="agy-effort-submenu" data-parent-idx="${idx}" role="menu">
      <div class="agy-mp-header"><span>${escapeHtml(tr("思考程度"))}</span></div>
      ${subItems}
    </div>`;
}

function bindEffortVariantButtons(container) {
  if (!container) return;
  container.querySelectorAll("[data-variant-id]").forEach((btn) => {
    btn.addEventListener("click", (e) => {
      e.stopPropagation();
      const id = btn.getAttribute("data-variant-id");
      if (id) selectModel(id);
      dismissWebModelPicker();
    });
  });
}

function positionWebModelSubmenu(overlay, cardEl) {
  if (!overlay || !cardEl || !webPickerState) return;
  const subEl = overlay.querySelector(".agy-effort-submenu");
  if (!subEl) return;
  const cr = cardEl.getBoundingClientRect();
  if (cr.width <= 0 && cardEl.offsetWidth <= 0) return;

  // 卡片入场动画（agy-pop-in）首帧带轻微 scale/translateY，优先取未受 transform 影响的布局坐标避免 150ms 后微跳
  const isTransforming = cardEl.offsetWidth > 0 && Math.abs(cr.width - cardEl.offsetWidth) > 1;
  const cardLeft = isTransforming ? cardEl.offsetLeft : cr.left;
  const cardTop = isTransforming ? cardEl.offsetTop : cr.top;
  const cardW = isTransforming ? cardEl.offsetWidth : cr.width;
  const cardH = isTransforming ? cardEl.offsetHeight : cr.height;
  const cardRight = cardLeft + cardW;
  const cardBottom = cardTop + cardH;

  const hMargin = 12;
  const gap = 6;
  const subRect = subEl.getBoundingClientRect();
  const subW = Math.round(subEl.offsetWidth || subRect.width || 128);
  const subH = Math.round(subEl.offsetHeight || subRect.height || 180);

  const vvTop = window.visualViewport ? Math.max(0, window.visualViewport.offsetTop) : 0;
  const vvHeight = window.visualViewport ? window.visualViewport.height : window.innerHeight;
  const vvBottom = vvTop + vvHeight;

  const placeRight = cardRight + gap + subW <= window.innerWidth - hMargin;
  const nextLeft = placeRight
    ? cardRight + gap
    : Math.max(hMargin, cardLeft - subW - gap);

  const idx = webPickerState.expandedIdx;
  const targetRow = idx !== null && idx !== undefined
    ? cardEl.querySelector(`.agy-mp-row[data-row-idx="${idx}"]`)
    : null;

  const minTop = Math.round(vvTop + 8);
  const maxHeight = Math.max(120, Math.round(vvHeight - 20));
  subEl.style.maxHeight = `${maxHeight}px`;

  let desiredTop = Math.round(cardTop);
  if (targetRow) {
    const rr = targetRow.getBoundingClientRect();
    const rowH = isTransforming ? (targetRow.offsetHeight || rr.height) : rr.height;
    const rowTop = isTransforming
      ? (cardTop + targetRow.offsetTop - cardEl.scrollTop)
      : rr.top;
    if (rowH > 0) {
      const clampedRowTop = Math.max(cardTop + 6, Math.min(rowTop, cardBottom - Math.max(32, rowH)));
      desiredTop = Math.round(clampedRowTop - 6);
    }
  }

  const maxBottom = Math.min(Math.round(vvBottom - 10), Math.round(cardBottom));
  const effectiveSubH = Math.min(subH, maxHeight);
  const maxTop = Math.max(minTop, maxBottom - effectiveSubH);
  const finalTop = Math.max(minTop, Math.min(desiredTop, maxTop));

  subEl.style.left = `${Math.round(nextLeft)}px`;
  subEl.style.top = `${Math.round(finalTop)}px`;
  subEl.style.bottom = "auto";
  subEl.dataset.side = placeRight ? "right" : "left";
}

function syncWideCascadeSubmenu(overlay) {
  if (!overlay || !webPickerState) return;
  const cardEl = overlay.querySelector(".agy-model-card");
  if (!cardEl) return;
  const { rows, expandedIdx } = webPickerState;

  cardEl.querySelectorAll(".agy-mp-row[data-row-idx]").forEach((btn) => {
    const idx = parseInt(btn.getAttribute("data-row-idx"), 10);
    const row = rows[idx];
    const isExpanded = Boolean(row && row.hasSubmenu && expandedIdx === idx);
    btn.classList.toggle("is-expanded", isExpanded);
    btn.classList.toggle("is-hovered", isExpanded);
    btn.setAttribute("aria-expanded", row && row.hasSubmenu ? (isExpanded ? "true" : "false") : "false");
  });

  overlay.querySelector(".agy-effort-submenu")?.remove();
  if (expandedIdx !== null && rows[expandedIdx]?.hasSubmenu) {
    overlay.insertAdjacentHTML("beforeend", buildEffortSubmenuMarkup(rows[expandedIdx], expandedIdx));
    const subEl = overlay.querySelector(".agy-effort-submenu");
    if (subEl) {
      bindEffortVariantButtons(subEl);
      positionWebModelSubmenu(overlay, cardEl);
      if (typeof requestAnimationFrame === "function") {
        requestAnimationFrame(() => {
          if (cardEl.isConnected && subEl.isConnected) {
            positionWebModelSubmenu(overlay, cardEl);
          }
        });
      }
    }
  }
}

function repositionWebModelPicker() {
  const overlay = document.getElementById("model-picker-overlay");
  if (!overlay || !webPickerState || !webPickerState.anchorEl) return;
  const cardEl = overlay.querySelector(".agy-model-card");
  if (!cardEl) return;
  const anchor = webPickerState.anchorEl.getBoundingClientRect();
  webPickerState.anchor = anchor;
  const isWideCascade = window.innerWidth >= 680;
  if (typeof webPickerState.isWideCascade === "boolean" && webPickerState.isWideCascade !== isWideCascade) {
    renderWebModelPicker();
    return;
  }
  const hMargin = 12;
  const gap = 6;
  const cardW = isWideCascade
    ? Math.min(404, window.innerWidth - hMargin * 2)
    : Math.max(240, window.innerWidth - hMargin * 2);
  const vvTop = window.visualViewport ? Math.max(0, window.visualViewport.offsetTop) : 0;
  const maxHeight = Math.max(150, Math.min(460, Math.round(anchor.top - vvTop - 18)));
  cardEl.style.width = `${Math.round(cardW)}px`;
  cardEl.style.maxHeight = `${maxHeight}px`;

  const useCssAnchor = Boolean(isWideCascade && window.AgyPopover?.supportsAnchorPositioning && cardEl.hasAttribute("data-anchor-pos"));
  if (!useCssAnchor) {
    const leftX = isWideCascade
      ? Math.max(hMargin, Math.min(anchor.left, window.innerWidth - cardW - hMargin))
      : hMargin;
    const bottomY = Math.max(10, Math.round(window.innerHeight - anchor.top + gap));
    cardEl.style.left = `${Math.round(leftX)}px`;
    cardEl.style.bottom = `${bottomY}px`;
  }

  if (isWideCascade) {
    positionWebModelSubmenu(overlay, cardEl);
  }
}

function bindWebModelPickerViewportSync() {
  _cleanupWebPickerReposition();
  const onViewport = () => repositionWebModelPicker();
  const t1 = typeof setTimeout === "function" ? setTimeout(onViewport, 160) : 0;
  const t2 = typeof setTimeout === "function" ? setTimeout(onViewport, 340) : 0;
  window.addEventListener?.("resize", onViewport);
  window.visualViewport?.addEventListener?.("resize", onViewport);
  _webPickerRepositionCleanup = () => {
    clearTimeout(t1);
    clearTimeout(t2);
    window.removeEventListener?.("resize", onViewport);
    window.visualViewport?.removeEventListener?.("resize", onViewport);
  };
}

function renderWebModelPicker() {
  const overlay = document.getElementById("model-picker-overlay");
  if (!overlay || !webPickerState) return;
  const prevCardEl = overlay.querySelector(".agy-model-card");
  const prevScrollTop = prevCardEl ? prevCardEl.scrollTop : 0;
  const isRerender = Boolean(webPickerState.hasRendered);
  if (webPickerState.anchorEl && typeof webPickerState.anchorEl.getBoundingClientRect === "function") {
    webPickerState.anchor = webPickerState.anchorEl.getBoundingClientRect();
  }
  const { rows, anchor, expandedIdx } = webPickerState;
  const isWideCascade = window.innerWidth >= 680;
  webPickerState.isWideCascade = isWideCascade;
  const hMargin = 12;
  const gap = 6;
  const cardW = isWideCascade
    ? Math.min(404, window.innerWidth - hMargin * 2)
    : Math.max(240, window.innerWidth - hMargin * 2);

  // Mobile (<680px): span full width (with symmetric 12px side margin) so long model names never clip.
  // Desktop/Tablet (>=680px): widen card (up to 404px) so long model names never clip and anchor directly 6px ABOVE the trigger button.
  const leftX = isWideCascade
    ? Math.max(hMargin, Math.min(anchor.left, window.innerWidth - cardW - hMargin))
    : hMargin;
  const vvTop = window.visualViewport ? Math.max(0, window.visualViewport.offsetTop) : 0;
  const bottomY = Math.max(10, Math.round(window.innerHeight - anchor.top + gap));
  const maxHeight = Math.max(150, Math.min(460, Math.round(anchor.top - vvTop - 18)));

  const tr = (s) => (typeof t === "function" ? t(s) : s);
  const isActiveTurnRunning = typeof isCascadeRunning === "function" && activeCascadeId && isCascadeRunning(activeCascadeId);
  const headerHtml = `
    <div class="agy-mp-header">
      <span>${escapeHtml(tr("模型"))}</span>
      ${isActiveTurnRunning ? `<span class="agy-mp-running-tag">${escapeHtml(tr("运行中 · 下轮生效"))}</span>` : ""}
    </div>`;

  const rowsHtml = rows.map((row, idx) => {
    const activeVariant = row.variants.find((v) => v.id === activeModel);
    const isActive = Boolean(activeVariant);
    const isExpanded = Boolean(row.hasSubmenu && expandedIdx === idx);
    const displayVariant = activeVariant || row.variants[row.defaultVariantIndex] || row.variants[0];
    const effortRaw = displayVariant && row.usesEffortLabels
      ? (["Low", "Medium", "High", "Extra High"][parseEffortRank(displayVariant.label) >= 0 ? parseEffortRank(displayVariant.label) : parseEffortRank(displayVariant.id)] || displayVariant.label)
      : "";
    const tagText = String(row.tag || "").trim();
    const tagHtml = tagText ? `<span class="agy-mp-tag">${escapeHtml(tagText)}</span>` : "";
    const pct = modelPickerQuotaPercent(row);
    const quotaHtml = pct !== null ? `<span class="agy-mp-quota${pct <= 20 ? " is-low" : ""}">${pct}%</span>` : "";

    let displayName = row.title;
    let displayEffort = effortRaw;
    if (row.provider === "orchestrator") {
      const parsed = parseOrchestratorName(displayVariant?.rawName || row.title, displayVariant?.id || "");
      displayName = "Orchestrator";
      displayEffort = [parsed.modelName ? `Gemini 4 ${parsed.modelName}` : "", effortRaw].filter(Boolean).join(" ");
    }

    const downChevronSvg = `<svg class="agy-mp-chevron${isExpanded ? " is-expanded" : ""}" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><polyline points="6 9 12 15 18 9"></polyline></svg>`;
    const activeCheckHtml = isActive ? '<span class="agy-mp-check" aria-hidden="true">✓</span>' : "";
    const rightIndicator = isWideCascade
      ? `${row.hasSubmenu ? '<span class="agy-mp-arrow-right">›</span>' : ""}`
      : `${row.hasSubmenu ? downChevronSvg : ""}`;

    const rowBtn = `
      <button type="button" class="agy-mp-row${isActive ? " is-active" : ""}${isExpanded ? " is-expanded is-hovered" : ""}" data-row-idx="${idx}" aria-haspopup="${row.hasSubmenu ? "menu" : "false"}" aria-expanded="${row.hasSubmenu ? (isExpanded ? "true" : "false") : "false"}">
        <span class="agy-mp-row-main">
          <span class="agy-mp-name">${escapeHtml(displayName)}</span>
          ${displayEffort ? `<span class="agy-mp-effort">${escapeHtml(displayEffort)}</span>` : ""}
          ${tagHtml}
          ${activeCheckHtml}
        </span>
        <span class="agy-mp-right">
          ${quotaHtml}
          ${rightIndicator}
        </span>
      </button>`;

    // Narrow mobile: expand compact single-line 4-option Thinking effort segmented control inline
    if (!isWideCascade && isExpanded && row.hasSubmenu) {
      const segOpts = row.variants.map((v) => {
        const sel = v.id === activeModel;
        const lbl = row.usesEffortLabels ? localizedEffortLabel(v.label, v.id) : v.label;
        return `<button type="button" class="agy-mp-effort-opt${sel ? " is-selected" : ""}" data-variant-id="${escapeHtml(v.id)}">${escapeHtml(lbl)}</button>`;
      }).join("");
      return `
        ${rowBtn}
        <div class="agy-mp-inline-effort">
          <div class="agy-mp-inline-effort-label">${escapeHtml(tr("思考程度"))}</div>
          <div class="agy-mp-effort-seg">${segOpts}</div>
        </div>`;
    }
    return rowBtn;
  }).join("");

  const cascadeSubmenuHtml = (isWideCascade && expandedIdx !== null && rows[expandedIdx]?.hasSubmenu)
    ? buildEffortSubmenuMarkup(rows[expandedIdx], expandedIdx)
    : "";

  const useCssAnchor = Boolean(isWideCascade && window.AgyPopover?.supportsAnchorPositioning && webPickerState.anchorEl);
  const cardStyle = useCssAnchor
    ? `width:${Math.round(cardW)}px; max-height:${maxHeight}px;`
    : `left:${Math.round(leftX)}px; bottom:${bottomY}px; width:${Math.round(cardW)}px; max-height:${maxHeight}px;`;

  overlay.innerHTML = `
    <div class="mp-backdrop"></div>
    <div class="agy-model-card${isRerender ? " is-rerendered" : ""}" style="${cardStyle}">
      ${headerHtml}${rowsHtml}
    </div>
    ${cascadeSubmenuHtml}
  `;
  webPickerState.hasRendered = true;

  const cardEl = overlay.querySelector(".agy-model-card");
  if (cardEl && isRerender && prevScrollTop > 0) {
    cardEl.scrollTop = prevScrollTop;
  }

  if (useCssAnchor && cardEl) {
    window.AgyPopover.applyAnchor(overlay, webPickerState.anchorEl, cardEl, {
      anchorName: "--agy-model-anchor",
      placement: "above",
      align: "start",
      useAnchorPositioning: true,
    });
  }

  if (isWideCascade && cardEl) {
    positionWebModelSubmenu(overlay, cardEl);
    if (typeof requestAnimationFrame === "function") {
      requestAnimationFrame(() => {
        if (cardEl.isConnected) positionWebModelSubmenu(overlay, cardEl);
      });
    }
    cardEl.addEventListener("scroll", () => {
      positionWebModelSubmenu(overlay, cardEl);
    }, { passive: true });
  } else if (!isWideCascade && isRerender) {
    overlay.querySelector(".agy-mp-inline-effort")?.scrollIntoView?.({ block: "nearest" });
  }

  overlay.querySelector(".mp-backdrop")?.addEventListener("click", () => dismissWebModelPicker());
  overlay.querySelectorAll(".agy-model-card .agy-mp-row").forEach((btn) => {
    const idx = parseInt(btn.getAttribute("data-row-idx"), 10);
    const row = rows[idx];
    btn.addEventListener("click", (e) => {
      e.stopPropagation();
      if (!row.hasSubmenu && row.variants[0]) {
        selectModel(row.variants[0].id);
        dismissWebModelPicker();
        return;
      }
      if (!webPickerState) return;
      if (isWideCascade) {
        // 多级模型先点击弹出紧跟该行的思考深度，待点击思考深度选项后才选中并关闭弹窗
        webPickerState.expandedIdx = idx;
        syncWideCascadeSubmenu(overlay);
      } else {
        webPickerState.expandedIdx = webPickerState.expandedIdx === idx ? null : idx;
        renderWebModelPicker();
      }
    });
  });

  bindEffortVariantButtons(overlay);

  bindWebModelPickerViewportSync();
}
