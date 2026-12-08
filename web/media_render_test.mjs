import test from "node:test";
import assert from "node:assert/strict";
import fs from "node:fs";
import path from "node:path";
import vm from "node:vm";
import { fileURLToPath } from "node:url";

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const mediaSource = fs.readFileSync(path.join(__dirname, "js", "media.js"), "utf8");

function loadMediaRuntime() {
  const ctx = {
    window: {
      location: { origin: "http://localhost:8080" },
      matchMedia: () => ({ matches: false }),
    },
    location: { origin: "http://localhost:8080", host: "localhost:8080" },
    document: {},
    fetch: () => Promise.resolve({ json: () => Promise.resolve({}) }),
    URL,
    URLSearchParams,
    console,
    setTimeout,
    Map,
    Set,
    Object,
    Array,
    String,
    Number,
    Boolean,
    RegExp,
    Math,
    Date,
    decodeURIComponent,
    encodeURIComponent,
  };
  vm.runInNewContext(mediaSource, ctx, { filename: "web/js/media.js" });
  return ctx;
}

const media = loadMediaRuntime();

function assertIntactImageCard(html) {
  assert.match(html, /<div class="image-thumb-card" data-action="open-lightbox"/);
  assert.doesNotMatch(html, /<div class="image-thumb-card"[^>]*(?:<br\/?>|\n)/);
  assert.doesNotMatch(html, /<img [^>]*(?:<br\/?>|\n)/);
  assert.match(html, /class="image-thumb-img" loading="lazy" onload="handleThumbnailLoad\(this\)" onerror="handleThumbnailError\(this\)" \/>/);
  assert.doesNotMatch(html, /<div class="image-thumb-card"[\s\S]*?<br\/>[\s\S]*?<\/div>/);
}

test("standalone markdown image renders as clean block without <br/> or attribute overflow", () => {
  const html = media.renderMarkdown("![示例图片](/path/to/demo.jpg)");
  assert.ok(html.startsWith('<div class="image-thumb-card" '), `expected standalone block, got: ${html.slice(0, 80)}`);
  assert.ok(!html.includes("<p>"), "standalone markdown image should not be wrapped in <p>");
  assert.ok(!html.includes("\n"), "thumbnail card HTML should contain no raw newlines");
  assertIntactImageCard(html);
  assert.match(html, /data-original-url="\/api\/v1\/files\/raw\?uri&#61;%2Fpath%2Fto%2Fdemo\.jpg&amp;preview&#61;1"/);
  assert.match(html, /data-title="demo\.jpg"/);
  assert.match(html, /data-alt="示例图片"/);
});

test("inline, blockquote, alert, and linked markdown images stay intact after newline-to-br conversion", () => {
  const cases = [
    "第一行说明\n行内配图：![示例图片](/path/to/demo.jpg) 结束\n第三行",
    "> 引用说明\n> ![引用图片](/path/to/quote.png)",
    "> [!NOTE]\n> 提示内容\n> ![提示图片](/path/to/alert.png)",
    "查看：[![说明](/path/to/thumb.jpg)](/path/to/orig.jpg) 详情",
    "直链图片：[截图说明](/path/to/shot.png)",
  ];
  for (const md of cases) {
    const html = media.renderMarkdown(md);
    assertIntactImageCard(html);
  }

  const paraHtml = media.renderMarkdown("第一行\n见图 ![示例](/path/to/demo.jpg)\n第三行");
  assert.match(paraHtml, /^<p>第一行<br\/>见图 <div class="image-thumb-card" /);
  assert.match(paraHtml, /<\/div><br\/>第三行<\/p>$/);
});

test("standalone image line terminates preceding paragraph without invalid nesting", () => {
  const html = media.renderMarkdown("这是说明文字\n![截图](/path/to/shot.png)\n后续说明");
  assert.match(html, /^<p>这是说明文字<\/p><div class="image-thumb-card" /);
  assert.match(html, /<\/div><p>后续说明<\/p>$/);
});

test("inline code protects markdown image, link, MEDIA:, agent-embed, and auto-link syntax", () => {
  const imgCode = media.renderMarkdown("独立段落的 `![说明](路径)`");
  assert.equal(imgCode, '<p>独立段落的 <code class="inline-code">![说明](路径)</code></p>');

  const tableCode = media.renderMarkdown("| 示例 | 效果 |\n| --- | --- |\n| `![说明](路径)` | 描述 |");
  assert.ok(!tableCode.includes("image-thumb-card"), "inline code inside table must not expand to image card");
  assert.ok(tableCode.includes('<td><code class="inline-code">![说明](路径)</code></td>'));

  const linkCode = media.renderMarkdown("示例 `[foo](https://example.com)`");
  assert.equal(linkCode, '<p>示例 <code class="inline-code">[foo](https://example.com)</code></p>');

  const mediaCode = media.renderMarkdown("示例 `MEDIA:/path/to/a.png` 和 `foo MEDIA:/path/to/b.png`");
  assert.equal(
    mediaCode,
    '<p>示例 <code class="inline-code">MEDIA:/path/to/a.png</code> 和 <code class="inline-code">foo MEDIA:/path/to/b.png</code></p>'
  );

  const embedCode = media.renderMarkdown('用法：`<agent-embed src="foo.html"></agent-embed>`');
  assert.equal(
    embedCode,
    '<p>用法：<code class="inline-code">&lt;agent-embed src=&quot;foo.html&quot;&gt;&lt;/agent-embed&gt;</code></p>'
  );

  const planCode = media.renderMarkdown("查看 `implementation_plan.md` 与 `walkthrough.md`");
  assert.equal(
    planCode,
    '<p>查看 <code class="inline-code">implementation_plan.md</code> 与 <code class="inline-code">walkthrough.md</code></p>'
  );

  const doubleTick = media.renderMarkdown("双反引号 `` `![x](y)` ``");
  assert.equal(doubleTick, '<p>双反引号 <code class="inline-code">`![x](y)`</code></p>');
});

test("links and images whose label contains inline code preserve valid HTML attributes", () => {
  const mdLink = media.renderMarkdown("[`notes.md`](/path/to/notes.md)");
  assert.match(mdLink, /data-md-title="notes\.md"/);
  assert.ok(!mdLink.includes('data-md-title="<code'), "data-md-title must not contain raw HTML tags");
  assert.match(mdLink, /\/icons\/files\/markdown\.svg/);
  assert.match(mdLink, /<span><code class="inline-code">notes\.md<\/code><\/span>/);

  const extLink = media.renderMarkdown("[`click`](https://example.com)");
  assert.equal(
    extLink,
    '<p><a href="https://example.com" class="text-link" target="_blank" rel="noopener noreferrer"><span><code class="inline-code">click</code></span></a></p>'
  );

  const imgWithCodeAlt = media.renderMarkdown("文本 ![`demo`](/path/to/demo.png)");
  assertIntactImageCard(imgWithCodeAlt);
  assert.match(imgWithCodeAlt, /data-alt="demo"/);
  assert.match(imgWithCodeAlt, /alt="demo"/);

  const imgLinkWithCodeLabel = media.renderMarkdown("文本 [`pic`](/path/to/a.png)");
  assertIntactImageCard(imgLinkWithCodeLabel);
  assert.match(imgLinkWithCodeLabel, /data-alt="pic"/);
});

test("image URLs with & query parameters and special alt characters are not double-escaped", () => {
  const inlineHtml = media.renderMarkdown('见图 ![chart & "q"](https://example.com/img.png?a=1&b=2)');
  assertIntactImageCard(inlineHtml);
  assert.match(inlineHtml, /data-original-url="https:\/\/example\.com\/img\.png\?a&#61;1&amp;b&#61;2"/);
  assert.ok(!inlineHtml.includes("&amp;amp;"), "URL ampersand must not be double-escaped");
  assert.match(inlineHtml, /data-alt="chart &amp; &quot;q&quot;"/);

  const standaloneHtml = media.renderMarkdown('![chart & "q"](https://example.com/img.png?a=1&b=2)');
  assertIntactImageCard(standaloneHtml);
  assert.match(standaloneHtml, /data-original-url="https:\/\/example\.com\/img\.png\?a&#61;1&amp;b&#61;2"/);
  assert.ok(!standaloneHtml.includes("&amp;amp;"));
});

test("image filenames containing markdown emphasis/strike/highlight markers are not mutated", () => {
  const html = media.renderMarkdown(
    "测试 ![图](/path/to/a*b*c.png) 和 ![图](/path/to/a~~b~~.png) 和 ![图](/path/to/a==b==.png)"
  );
  assert.ok(html.includes('>a*b*c.png</span>'), "asterisk in filename must not become <em>");
  assert.ok(html.includes('>a~~b~~.png</span>'), "tildes in filename must not become <del>");
  assert.ok(html.includes('>a==b==.png</span>'), "equals in filename must not become <mark>");
});

test("inline MEDIA: preserves leading separator and inline <agent-embed> renders compact card", () => {
  const mediaHtml = media.renderMarkdown("请看 MEDIA:/path/to/a.png");
  assert.match(mediaHtml, /^<p>请看 <div class="image-thumb-card" /);
  assertIntactImageCard(mediaHtml);

  const embedHtml = media.renderMarkdown('正文 <agent-embed src="/tmp/a.html?x=1&y=2"></agent-embed> 结束');
  assert.match(embedHtml, /^<p>正文 <div class="agent-embed-card" /);
  assert.match(embedHtml, /data-src="\/tmp\/a\.html\?x&#61;1&amp;y&#61;2"/);
  assert.ok(!embedHtml.includes("&amp;amp;"));
  assert.ok(!embedHtml.includes("<br/>"), "agent-embed card must not have <br/> injected");

  const singleQuoteEmbed = media.renderMarkdown("正文 <agent-embed src='/tmp/b.html'></agent-embed> 结束");
  assert.match(singleQuoteEmbed, /<div class="agent-embed-card" data-src="\/tmp\/b\.html"/);
});

test("lone unclosed backtick does not swallow subsequent markdown image", () => {
  const html = media.renderMarkdown("It's a ` lone backtick ![图](/path/to/demo.jpg)");
  assertIntactImageCard(html);
  assert.ok(html.includes("It&#039;s a ` lone backtick "));
});

test("repairMermaid quotes bare subgraph titles and nested-paren node labels without touching plain IDs", () => {
  const raw = [
    "flowchart TD",
    "  subgraph Container 1: 40ft FCL (4,000 Gallons)",
    "    A(LT Primer (Base Paint)) --> B[Alcro Primer (4,000 Gal)]",
    "  end",
    "  subgraph backend",
    "    C((Circle Node)) --> D([Stadium])",
    "  end",
    '  subgraph "Already Quoted (OK)"',
    "    E[Plain]",
    "  end",
  ].join("\n");

  const repaired = media.repairMermaid(raw);
  assert.ok(
    repaired.includes('  subgraph "Container 1: 40ft FCL (4,000 Gallons)"'),
    `expected bare subgraph title to be quoted, got:\n${repaired}`
  );
  assert.ok(
    repaired.includes('A("LT Primer (Base Paint)")'),
    `expected nested-paren node label to be quoted, got:\n${repaired}`
  );
  assert.ok(
    repaired.includes('B["Alcro Primer (4,000 Gal)"]'),
    `expected square-bracket label with parens to be quoted, got:\n${repaired}`
  );
  assert.ok(
    repaired.includes("  subgraph backend\n"),
    `expected plain single-word subgraph ID to stay unquoted, got:\n${repaired}`
  );
  assert.ok(
    repaired.includes("C((Circle Node)) --> D([Stadium])"),
    `expected mermaid circle/stadium shapes to stay intact, got:\n${repaired}`
  );
  assert.ok(
    repaired.includes('  subgraph "Already Quoted (OK)"'),
    `expected already-quoted subgraph to stay intact, got:\n${repaired}`
  );
});

function loadMediaRuntimeWithKatex() {
  const katexSource = fs.readFileSync(path.join(__dirname, "js", "vendor", "katex", "katex.min.js"), "utf8");
  const mhchemSource = fs.readFileSync(path.join(__dirname, "js", "vendor", "katex", "mhchem.min.js"), "utf8");
  const ctx = {
    window: {
      location: { origin: "http://localhost:8080" },
      matchMedia: () => ({ matches: false }),
    },
    location: { origin: "http://localhost:8080", host: "localhost:8080" },
    document: { compatMode: "CSS1Compat" },
    fetch: () => Promise.resolve({ json: () => Promise.resolve({}) }),
    URL,
    URLSearchParams,
    console,
    setTimeout,
    Map,
    Set,
    Object,
    Array,
    String,
    Number,
    Boolean,
    RegExp,
    Math,
    Date,
    decodeURIComponent,
    encodeURIComponent,
  };
  ctx.self = ctx.window;
  ctx.globalThis = ctx;
  vm.runInNewContext(katexSource, ctx, { filename: "web/js/vendor/katex/katex.min.js" });
  ctx.katex = ctx.katex || ctx.window.katex;
  ctx.window.katex = ctx.katex;
  vm.runInNewContext(mhchemSource, ctx, { filename: "web/js/vendor/katex/mhchem.min.js" });
  vm.runInNewContext(mediaSource, ctx, { filename: "web/js/media.js" });
  return ctx;
}

test("KaTeX renders display and inline LaTeX formulas offline including CJK text and mhchem", () => {
  const katexMedia = loadMediaRuntimeWithKatex();

  const blockHtml = katexMedia.renderMarkdown("前置说明\n$$\n\\mathcal{L}(\\theta) = \\frac{1}{N} \\sum_{i=1}^{N} \\left(y_i - \\hat{y}_i\\right)^2 + \\lambda \\|\\theta\\|_2^2\n$$\n后置说明");
  assert.match(blockHtml, /<div class="math-display-block katex-rendered"><span class="katex-display">/);
  assert.ok(!blockHtml.includes("<br/>"), "KaTeX display block must not inject <br/>");
  assert.match(blockHtml, /<p>前置说明<\/p>/);
  assert.match(blockHtml, /<p>后置说明<\/p>/);

  const inlineHtml = katexMedia.renderMarkdown("当 $x_1 + x_2 = \\frac{a+b}{c+d}$ 且 \\(\\alpha_i * \\beta_j\\) 时，化学式 $\\ce{H2O -> H+ + OH-}$ 成立。");
  assert.match(inlineHtml, /<span class="math-inline katex-inline"><span class="katex">/);
  assert.ok(!inlineHtml.includes("<em>"), "underscores and asterisks inside inline math must not become <em>");
  assert.ok(!inlineHtml.includes("<br/>"), "inline KaTeX must remain single-line");

  const cjkBlock = katexMedia.renderMarkdown("$$\n\\text{准确率} = \\frac{\\text{正确数}}{\\text{总数}}\n$$");
  assert.match(cjkBlock, /katex-rendered/);
  assert.ok(cjkBlock.includes("准确率"), "CJK \\text{} inside LaTeX must be preserved");

  const matrixBlock = katexMedia.renderMarkdown("\\[\nA = \\begin{pmatrix} 1 & 2 \\\\ 3 & 4 \\end{pmatrix}\n\\]");
  assert.match(matrixBlock, /katex-rendered/);
  assert.match(matrixBlock, /mtable/);
});

test("inline math protects currency strings and code spans, and falls back gracefully on invalid LaTeX", () => {
  const katexMedia = loadMediaRuntimeWithKatex();

  const currency = katexMedia.renderMarkdown("价格从 $10 涨到了 $20，预算在 $100 to $200 之间，另有 \\$50 折扣。");
  assert.ok(!currency.includes("katex"), `currency strings must not trigger KaTeX, got: ${currency}`);
  assert.ok(currency.includes("$10") && currency.includes("$20"));

  const codeSpan = katexMedia.renderMarkdown("源码 `$\\frac{a}{b}$` 与\n```latex\n$$\\frac{1}{2}$$\n```\n保持原样");
  assert.ok(!codeSpan.includes("katex-rendered"), `fenced code must not trigger KaTeX, got: ${codeSpan}`);
  assert.ok(!codeSpan.includes("katex-inline"), `inline code must not trigger KaTeX, got: ${codeSpan}`);
  assert.ok(codeSpan.includes('<code class="inline-code">$\\frac{a}{b}$</code>'));

  // Streaming / incomplete LaTeX syntax must never show raw KaTeX error text; falls back cleanly
  const broken = katexMedia.renderMarkdown("$$\n\\frac{a+b}{c+d\n$$");
  assert.ok(!broken.includes("katex-error"), "broken LaTeX must fall back instead of showing KaTeX error");
  assert.match(broken, /<div class="math-display-block">/);

  // Fallback without KaTeX runtime keeps parenthesized fraction semantics
  const fallbackFrac = media.renderMarkdown("公式 $\\frac{a+b}{c+d}$ 与 $\\frac{1}{2}$");
  assert.ok(fallbackFrac.includes("(a+b) / (c+d)"), `expected parenthesized fraction fallback, got: ${fallbackFrac}`);
  assert.ok(fallbackFrac.includes("1 / 2"));
});

test("KaTeX strips \\label commands and ignores unformatted shell variables", () => {
  const katexMedia = loadMediaRuntimeWithKatex();

  const labeledBlock = katexMedia.renderMarkdown("$$\nE = mc^2 \\label{eq:einstein}\n$$");
  assert.match(labeledBlock, /<div class="math-display-block katex-rendered"><span class="katex-display">/);
  assert.ok(!labeledBlock.includes("katex-error"), `\\label must not fail KaTeX rendering, got: ${labeledBlock}`);

  const labeledInline = katexMedia.renderMarkdown("公式 $a^2 + b^2 = c^2 \\label {eq:pyth}$ 成立。");
  assert.match(labeledInline, /<span class="math-inline katex-inline"><span class="katex">/);

  const shellCases = [
    "echo $HOME/$USER",
    "PATH=$HOME/bin:$PATH",
    "export ${API_KEY}:${BASE_URL}",
    "sed 's/$OLD/$NEW/g'",
    "检查$HOME与$PATH环境变量",
    'echo "$foo:$bar"',
    "awk '{print $1,$NF}'",
    "echo $a=$b",
  ];
  for (const sample of shellCases) {
    const html = katexMedia.renderMarkdown(sample);
    assert.ok(!html.includes("katex"), `shell variables must not render as KaTeX (${sample}), got: ${html}`);
    assert.ok(!html.includes("math-inline"), `shell variables must not become math-inline (${sample}), got: ${html}`);
  }

  const mixed = katexMedia.renderMarkdown("检查$HOME与$PATH，第 $n$th 项满足 $x_1 + x_2 = \\frac{a+b}{c+d}$。");
  assert.ok(mixed.includes("$HOME与$PATH"), `shell variables in mixed sentence must stay literal, got: ${mixed}`);
  assert.match(mixed, /<span class="math-inline katex-inline"><span class="katex">/);
});

test("<agent-embed> unescapes &amp; query params, preserves title attribute, and sets safe sandbox flags", () => {
  const tag = '<agent-embed src="ui://stitch.googleapis.com/project-viewer?serverName=stitch&amp;mgyAppCtx=244290756cb861df" title="generate_screen_from_text"></agent-embed>';

  const standaloneHtml = media.renderMarkdown(tag);
  assert.match(standaloneHtml, /^<div class="agent-embed-card" /);
  assert.match(standaloneHtml, /data-src="ui:\/\/stitch\.googleapis\.com\/project-viewer\?serverName&#61;stitch&amp;mgyAppCtx&#61;244290756cb861df"/);
  assert.ok(!standaloneHtml.includes("&amp;amp;"), "standalone <agent-embed> must not double-escape &amp;");
  assert.match(standaloneHtml, /data-mcp-server="stitch"/);
  assert.match(standaloneHtml, /<span class="agent-embed-title">generate_screen_from_text<\/span>/);
  assert.match(standaloneHtml, /sandbox="allow-scripts allow-popups allow-popups-to-escape-sandbox"/);

  const inlineHtml = media.renderMarkdown(`前缀 ${tag} 后缀`);
  assert.match(inlineHtml, /data-src="ui:\/\/stitch\.googleapis\.com\/project-viewer\?serverName&#61;stitch&amp;mgyAppCtx&#61;244290756cb861df"/);
  assert.ok(!inlineHtml.includes("&amp;amp;"), "inline <agent-embed> must not double-escape &amp;");
  assert.match(inlineHtml, /<span class="agent-embed-title">generate_screen_from_text<\/span>/);

  const reversedAttrs = media.renderMarkdown('<agent-embed title="Stitch &amp; Co" src="ui://stitch.googleapis.com/project-viewer?serverName=stitch&amp;mgyStep=430"></agent-embed>');
  assert.match(reversedAttrs, /<span class="agent-embed-title">Stitch &amp; Co<\/span>/);
  assert.ok(!reversedAttrs.includes("&amp;amp;"));
});

test("parseMcpEmbedNamespace distinguishes explicit serverName from host fallback", () => {
  const explicit = media.parseMcpEmbedNamespace("ui://stitch.googleapis.com/project-viewer?serverName=stitch&amp;mgyAppCtx=abc");
  assert.equal(explicit.scheme, "ui");
  assert.equal(explicit.explicitServer, "stitch");
  assert.equal(explicit.host, "stitch.googleapis.com");
  assert.equal(explicit.serverName, "stitch");
  assert.equal(explicit.appUri, "ui://stitch.googleapis.com/project-viewer?serverName=stitch&mgyAppCtx=abc");

  const clean = media.parseMcpEmbedNamespace("ui://stitch.googleapis.com/project-viewer");
  assert.equal(clean.explicitServer, "");
  assert.equal(clean.host, "stitch.googleapis.com");
  assert.equal(clean.serverName, "stitch.googleapis.com");
});

test("buildAntigravityThemedHtml keeps strict CSP for normal embeds and relaxes CSP for MCP App host wrapper", () => {
  const plain = media.window.buildAntigravityThemedHtml("<!DOCTYPE html><html><head></head><body>Hi</body></html>", true, { mode: "inline" });
  assert.match(plain, /frame-src 'none'/);
  assert.match(plain, /connect-src 'none'/);

  const wrapper = media.window.buildAntigravityThemedHtml(
    '<!DOCTYPE html><html><head></head><body id="mgy-mcp-app-host-wrapper"><iframe id="mgy-mcp-app-frame"></iframe></body></html>',
    true,
    { mode: "inline" }
  );
  assert.ok(!wrapper.includes("frame-src 'none'"), "MCP App wrapper must not block nested iframe");
  assert.ok(!wrapper.includes("connect-src 'none'"), "MCP App wrapper must allow HTTPS connect");
  assert.match(wrapper, /script-src 'unsafe-inline' 'unsafe-eval' https:/);
  assert.match(wrapper, /frame-src 'self' about: blob: data: https:/);
  assert.match(wrapper, /base-uri https:/);
});

test("loadAgentEmbedContent uses /gateway/mcp/app/frame with ticket on direct origin and srcdoc fallback on E2EE relay", async () => {
  const fetchCalls = [];
  const createCtx = (isRelay) => {
    const ctx = {
      window: {
        location: { origin: isRelay ? "https://r-demo.example.com" : "https://gw.example.com" },
        matchMedia: () => ({ matches: true }),
        __MGY_E2EE__: { isRelayOrigin: () => isRelay },
      },
      location: { origin: isRelay ? "https://r-demo.example.com" : "https://gw.example.com", host: "gw.example.com" },
      document: { documentElement: { getAttribute: () => "dark", classList: { contains: () => false } } },
      activeCascadeId: "cas-123",
      originalFetch: async (url, init) => {
        fetchCalls.push({ kind: "originalFetch", url, init });
        return { ok: true, json: async () => ({ ticket: "tok-once-1" }) };
      },
      fetch: async (url, init) => {
        fetchCalls.push({ kind: "fetch", url, init });
        return {
          ok: true,
          json: async () => ({ content: '<!DOCTYPE html><html><head></head><body id="mgy-mcp-app-host-wrapper"></body></html>' }),
        };
      },
      URL, URLSearchParams, console, setTimeout, Map, Set, Object, Array, String, Number, Boolean, RegExp, Math, Date,
      decodeURIComponent, encodeURIComponent,
    };
    vm.runInNewContext(mediaSource, ctx, { filename: "web/js/media.js" });
    return ctx;
  };

  // Direct mode -> /gateway/mcp/app/frame?...&ticket=...
  const directCtx = createCtx(false);
  const directFrame = {
    src: "about:blank",
    srcdoc: "stale",
    removedAttrs: [],
    removeAttribute(name) { this.removedAttrs.push(name); if (name === "srcdoc") delete this.srcdoc; },
  };
  const directCard = {
    isConnected: true,
    classList: { contains: (c) => c === "agent-embed-card" },
    dataset: {},
    attrs: { "data-cascade-id": "cas-123" },
    getAttribute(k) { return this.attrs[k] || ""; },
    querySelector: () => directFrame,
  };
  directCtx.window.loadAgentEmbedContent(directCard, "ui://stitch.googleapis.com/project-viewer?serverName=stitch&amp;mgyStep=433", false);
  await new Promise((r) => setTimeout(r, 20));
  assert.ok(directFrame.removedAttrs.includes("srcdoc"));
  assert.match(directFrame.src, /^\/gateway\/mcp\/app\/frame\?/);
  const parsedFrameUrl = new URL(directFrame.src, "https://gw.example.com");
  assert.equal(parsedFrameUrl.searchParams.get("uri"), "ui://stitch.googleapis.com/project-viewer?serverName=stitch&mgyStep=433");
  assert.equal(parsedFrameUrl.searchParams.get("cascade_id"), "cas-123");
  assert.equal(parsedFrameUrl.searchParams.get("theme"), "dark");
  assert.equal(parsedFrameUrl.searchParams.get("ticket"), "tok-once-1");

  // Relay mode -> /api/v1/files/content?uri=...&cascade_id=... + srcdoc with relaxed MCP App CSP
  const relayCtx = createCtx(true);
  const relayFrame = { src: "about:blank", srcdoc: "" };
  const relayCard = {
    isConnected: true,
    classList: { contains: (c) => c === "agent-embed-card" },
    dataset: {},
    attrs: { "data-cascade-id": "cas-123" },
    getAttribute(k) { return this.attrs[k] || ""; },
    querySelector: () => relayFrame,
  };
  relayCtx.window.loadAgentEmbedContent(relayCard, "ui://stitch.googleapis.com/project-viewer?serverName=stitch&mgyStep=433", false);
  await new Promise((r) => setTimeout(r, 20));
  const contentCall = fetchCalls.find((c) => c.kind === "fetch" && c.url.startsWith("/api/v1/files/content?"));
  assert.ok(contentCall, "relay mode should fetch /api/v1/files/content");
  const contentUrl = new URL(contentCall.url, "https://r-demo.example.com");
  assert.equal(contentUrl.searchParams.get("cascade_id"), "cas-123");
  assert.ok(!relayFrame.srcdoc.includes("frame-src 'none'"));
  assert.match(relayFrame.srcdoc, /id="mgy-mcp-app-host-wrapper"/);
});

test("chat.js groupSteps folds mcpTool.appView steps into single-line tool entries matching PC UI", () => {
  const chatSource = fs.readFileSync(path.join(__dirname, "js", "chat.js"), "utf8");
  const ctx = {
    window: { location: { origin: "http://localhost:8080", host: "localhost:8080", protocol: "http:" } },
    location: { origin: "http://localhost:8080", host: "localhost:8080", protocol: "http:" },
    document: { getElementById: () => null, addEventListener: () => {}, querySelectorAll: () => [], documentElement: { getAttribute: () => "zh-CN" } },
    navigator: { language: "zh-CN" },
    localStorage: { getItem: () => null, setItem: () => {}, removeItem: () => {} },
    activeCascadeId: "cas-stitch-99",
    currentTrajectories: {},
    console, Map, Set, URL, URLSearchParams, setTimeout, clearTimeout, setInterval, clearInterval,
  };
  ctx.window = ctx;
  vm.runInNewContext(chatSource, ctx, { filename: "web/js/chat.js" });

  const steps = [
    {
      type: "CORTEX_STEP_TYPE_MCP_TOOL",
      mcpTool: { serverName: "stitch", toolCall: { name: "upload_design_md" } },
    },
    {
      type: "CORTEX_STEP_TYPE_MCP_TOOL",
      mcpTool: {
        serverName: "stitch",
        toolCall: { name: "create_design_system_from_design_md" },
        appView: { resourceUri: "ui://stitch.googleapis.com/project-viewer", callToolResultJson: "{}" },
      },
    },
    {
      type: "CORTEX_STEP_TYPE_PLANNER_RESPONSE",
      plannerResponse: { response: "设计系统已绑定" },
    },
    {
      type: "CORTEX_STEP_TYPE_MCP_TOOL",
      mcpTool: {
        serverName: "stitch",
        toolCall: { name: "generate_screen_from_text" },
        appView: { resourceUri: "ui://stitch.googleapis.com/project-viewer", callToolResultJson: "{}" },
      },
    },
  ];

  const items = ctx.groupSteps(steps);
  assert.equal(items.length, 3);
  assert.equal(items[0].type, "tools");
  assert.equal(items[0].steps.length, 2);
  assert.equal(items[0].steps[0].title, "upload_design_md");
  assert.equal(items[0].steps[1].title, "create_design_system_from_design_md");

  assert.equal(items[1].type, "agent");
  assert.equal(items[1].text, "设计系统已绑定");

  assert.equal(items[2].type, "tools");
  assert.equal(items[2].steps.length, 1);
  assert.equal(items[2].steps[0].prefix, "stitch");
  assert.equal(items[2].steps[0].title, "generate_screen_from_text");
});

test("Markdown file:// links, relative plan links, and sidecar:// links render as clickable links while blocking unsafe schemes", () => {
  const localMedia = loadMediaRuntime();
  const md = [
    "请先查看设计预览文档确认视觉方案：",
    "- [admin-console-design-preview.md](file:///Users/demo/.gemini/antigravity/brain/dfe2b39c-7224-4a87-9fc3-117b053c1199/admin-console-design-preview.md)",
    "- [mcp_app_host.go](file:///Users/demo/Code/MultiGravity/internal/proxy/mcp_app_host.go#L10-L20)",
    "- [implementation_plan.md](implementation_plan.md)",
    "- [Open the Swarm UI](sidecar://swarm/swarm_board/?auto_open=false)",
    "- [bad-js](javascript:alert(1))",
    "- [bad-data](data:text/html,<script>alert(1)</script>)",
  ].join("\n");

  const html = localMedia.renderMarkdown(md);
  assert.match(html, /class="file-link markdown-file-link"/);
  assert.match(html, /data-md-url="file:\/\/\/Users\/demo\/\.gemini\/antigravity\/brain\/dfe2b39c-7224-4a87-9fc3-117b053c1199\/admin-console-design-preview\.md"/);
  assert.match(html, /href="\/api\/v1\/files\/raw\?uri&#61;%2FUsers%2Fdemo%2F\.gemini%2Fantigravity%2Fbrain%2Fdfe2b39c-7224-4a87-9fc3-117b053c1199%2Fadmin-console-design-preview\.md"/);
  assert.match(html, /<span>admin-console-design-preview\.md<\/span>/);
  assert.match(html, /data-md-url="file:\/\/\/Users\/demo\/Code\/MultiGravity\/internal\/proxy\/mcp&#95;app&#95;host\.go#L10-L20"/);
  assert.match(html, /href="\/api\/v1\/files\/raw\?uri&#61;%2FUsers%2Fdemo%2FCode%2FMultiGravity%2Finternal%2Fproxy%2Fmcp&#95;app&#95;host\.go"/);
  assert.match(html, /class="file-link plan-btn-link"/);
  assert.match(html, /href="sidecar:\/\/swarm\/swarm&#95;board\/\?auto&#95;open&#61;false"/);
  assert.ok(!html.includes("javascript:alert"));
  assert.ok(!html.includes("data:text/html"));
});

test("chat.js groupSteps collects userFacing artifacts from codeAction onto following agent message", () => {
  const chatSource = fs.readFileSync(path.join(__dirname, "js", "chat.js"), "utf8");
  const ctx = {
    activeCascadeId: "cas-art-1",
    currentTrajectories: {},
    isCascadeScheduledTask: () => false,
    cleanInternalSystemMessage: (s) => s,
    document: { addEventListener: () => {} },
    console, Map, Set, URL, URLSearchParams, setTimeout, clearTimeout, setInterval, clearInterval,
  };
  ctx.window = ctx;
  vm.runInNewContext(chatSource, ctx, { filename: "web/js/chat.js" });

  const steps = [
    {
      type: "CORTEX_STEP_TYPE_CODE_ACTION",
      codeAction: {
        artifactMetadata: {
          userFacing: true,
          requestFeedback: true,
          summary: "设计稿预览",
        },
        actionResult: {
          edit: {
            absoluteUri: "file:///Users/demo/.gemini/antigravity/brain/cas-art-1/admin-console-design-preview.md",
          },
        },
      },
    },
    {
      type: "CORTEX_STEP_TYPE_PLANNER_RESPONSE",
      plannerResponse: {
        response: "请先查看 [admin-console-design-preview.md](file:///Users/demo/.gemini/antigravity/brain/cas-art-1/admin-console-design-preview.md)",
      },
    },
  ];

  const items = ctx.groupSteps(steps);
  const agentItem = items.find((it) => it.type === "agent");
  assert.ok(agentItem);
  assert.equal(agentItem.artifacts.length, 1);
  assert.equal(agentItem.artifacts[0].title, "Admin Console Design Preview");
  assert.equal(
    agentItem.artifacts[0].uri,
    "file:///Users/demo/.gemini/antigravity/brain/cas-art-1/admin-console-design-preview.md"
  );
  assert.equal(agentItem.artifacts[0].requestFeedback, true);
});

test("phase3.js bindAgentEmbedBridge allows clean ui:// URIs, passes cascadeId, handles resize and MCP Apps messages", async () => {
  const phase3Source = fs.readFileSync(path.join(__dirname, "js", "phase3.js"), "utf8");
  const listeners = [];
  const replies = [];
  const fetchCalls = [];
  const rpcCalls = [];
  const frameWin = { postMessage: (msg) => replies.push(msg) };
  const card = {
    attrs: {
      "data-src": "ui://stitch.googleapis.com/project-viewer?serverName=stitch&mgyStep=433&mgyCascade=cas-1",
      "data-cascade-id": "cas-1",
      "data-mcp-server": "stitch",
    },
    classList: { contains: () => false },
    getAttribute(k) { return this.attrs[k] || ""; },
  };
  const frame = {
    isConnected: true,
    contentWindow: frameWin,
    style: {},
    closest: () => card,
  };

  const ctx = {
    window: {
      parseMcpEmbedNamespace: media.parseMcpEmbedNamespace,
      addEventListener: (ev, fn) => { if (ev === "message") listeners.push(fn); },
      location: { origin: "https://gw.example.com" },
    },
    location: { origin: "https://gw.example.com" },
    document: {
      readyState: "loading",
      addEventListener: () => {},
      querySelectorAll: (sel) => (sel === "iframe.agent-embed-frame" ? [frame] : []),
    },
    localStorage: { getItem: () => null, setItem: () => {} },
    activeCascadeId: "cas-1",
    activeModel: "MODEL_A",
    rpc: async (method, body) => { rpcCalls.push({ method, body }); return { ok: true }; },
    fetch: async (url, init) => {
      fetchCalls.push({ url, body: JSON.parse(init.body) });
      return { ok: true, status: 200, json: async () => ({ content: [{ type: "text", text: "ok" }] }) };
    },
    URL, URLSearchParams, console, setTimeout, clearTimeout, Date,
  };
  ctx.window.window = ctx.window;
  vm.runInNewContext(phase3Source, ctx, { filename: "web/js/phase3.js" });
  ctx.window.Phase3.renderContextChips = () => {};
  ctx.window.Phase3.bindAgentEmbedBridge();
  assert.equal(listeners.length, 1);
  const onMessage = listeners[0];

  // 1. Resize message updates frame height
  await onMessage({ source: frameWin, origin: "null", data: { type: "mgy:embed-resize", height: 540 } });
  assert.equal(frame.style.height, "540px");

  // 2. tools/call with clean URI (host=stitch.googleapis.com != boundServer=stitch) succeeds and sends cascadeId
  await onMessage({
    source: frameWin,
    origin: "null",
    data: {
      jsonrpc: "2.0",
      id: 1,
      method: "tools/call",
      params: { name: "get_project", uri: "ui://stitch.googleapis.com/project-viewer", arguments: { name: "projects/1" } },
    },
  });
  assert.equal(fetchCalls.length, 1);
  assert.equal(fetchCalls[0].url, "/gateway/mcp/app/call");
  assert.equal(fetchCalls[0].body.cascadeId, "cas-1");
  assert.equal(fetchCalls[0].body.serverName, "stitch");
  assert.equal(replies[0].ok, true);

  // 3. tools/call with explicit mismatched serverName is still denied
  await onMessage({
    source: frameWin,
    origin: "null",
    data: {
      jsonrpc: "2.0",
      id: 2,
      method: "tools/call",
      params: { name: "evil", uri: "ui://stitch.googleapis.com/project-viewer?serverName=other" },
    },
  });
  assert.equal(replies[1].ok, false);
  assert.match(replies[1].error, /Cross-app MCP URI denied/);

  // 4. resources/read with clean URI succeeds
  await onMessage({
    source: frameWin,
    origin: "null",
    data: {
      jsonrpc: "2.0",
      id: 3,
      method: "resources/read",
      params: { uri: "ui://stitch.googleapis.com/project-viewer" },
    },
  });
  assert.equal(fetchCalls.length, 2);
  assert.equal(fetchCalls[1].url, "/gateway/mcp/app/resource");
  assert.equal(replies[2].ok, true);

  // 5. ui/message with MCP Apps content array & ui/update-model-context
  await onMessage({
    source: frameWin,
    origin: "null",
    data: {
      jsonrpc: "2.0",
      id: 4,
      method: "ui/message",
      params: { role: "user", content: [{ type: "text", text: "Refine hero spacing" }] },
    },
  });
  assert.equal(rpcCalls.length, 1);
  assert.equal(rpcCalls[0].body.items[0].text, "Refine hero spacing");
  assert.equal(replies[3].ok, true);

  await onMessage({
    source: frameWin,
    origin: "null",
    data: {
      jsonrpc: "2.0",
      id: 5,
      method: "ui/update-model-context",
      params: { content: [{ type: "text", text: "Selected screen 2" }] },
    },
  });
  assert.equal(ctx.window.Phase3.contextItems.length, 1);
  assert.equal(ctx.window.Phase3.contextItems[0].scopeItem.codeContext, "Selected screen 2");
  assert.equal(replies[4].ok, true);
});

test("AgyShellHelpers.buildProjectTree groups conversations by workspace and merges empty discovered projects", () => {
  const shellSrc = fs.readFileSync(path.join(__dirname, "js/antigravity_shell.js"), "utf8");
  const ctx = {
    window: { innerWidth: 1280, addEventListener: () => {} },
    document: { getElementById: () => null, addEventListener: () => {}, querySelectorAll: () => [] },
    localStorage: { getItem: () => null, setItem: () => {} },
    console,
  };
  vm.runInNewContext(shellSrc, ctx, { filename: "antigravity_shell.js" });

  const tree = ctx.window.AgyShellHelpers.buildProjectTree(
    [
      { id: "c1", workspaceName: "MultiGravity", workspaceUris: ["file:///Users/demo/Code/MultiGravity"], lastModifiedTime: "2026-12-03T02:00:00Z" },
      { id: "c2", workspaceName: "MultiGravity", workspaceUris: ["file:///Users/demo/Code/MultiGravity/"], lastModifiedTime: "2026-12-03T01:00:00Z" },
      { id: "c3", workspaceName: "Chat", workspaceUris: [], lastModifiedTime: "2026-12-03T01:30:00Z" },
      { id: "c4", isSideQuestion: true, workspaceName: "MultiGravity", workspaceUris: ["file:///Users/demo/Code/MultiGravity"], lastModifiedTime: "2026-12-03T03:00:00Z" },
    ],
    [
      { name: "MultiGravity", path: "/Users/demo/Code/MultiGravity", uri: "file:///Users/demo/Code/MultiGravity" },
      { name: "Open-Box", path: "/Users/demo/Code/Open-Box", uri: "file:///Users/demo/Code/Open-Box" },
    ]
  );

  assert.equal(tree.length, 3);
  assert.equal(tree[0].name, "MultiGravity");
  assert.equal(tree[0].items.length, 2); // side question excluded, trailing slash normalized
  assert.equal(tree[1].name, "Chat");
  assert.equal(tree[1].isPure, true);
  assert.equal(tree[2].name, "Open-Box");
  assert.equal(tree[2].items.length, 0);
});

test("splitModelNameAndEffort formats official Antigravity trigger label and effort", () => {
  const modelsSrc = fs.readFileSync(path.join(__dirname, "js/models.js"), "utf8");
  const ctx = {
    window: { innerWidth: 1280 },
    document: { documentElement: { getAttribute: () => "zh-CN" }, getElementById: () => null },
    localStorage: { getItem: () => null, setItem: () => {} },
    console,
  };
  vm.runInNewContext(modelsSrc, ctx, { filename: "models.js" });

  const neon = ctx.splitModelNameAndEffort("Gemini 4 Neon (XHigh)", "gemini-4-neon-xhigh");
  assert.equal(neon.baseName, "Gemini 4 Neon");
  assert.equal(neon.effortText, "Extra High");

  const claude = ctx.splitModelNameAndEffort("Claude Opus 5.5 (Medium)", "claude-opus-5-5-medium");
  assert.equal(claude.baseName, "Claude Opus 5.5");
  assert.equal(claude.effortText, "Medium");
});

test("AgyShellHelpers.classifyTasksForTab separates in-progress and unread completed tasks accurately", () => {
  const shellSrc = fs.readFileSync(path.join(__dirname, "js/antigravity_shell.js"), "utf8");
  const store = new Map([
    ["agy_home_tab", "chats"],
    ["ag_last_view_done-read", String(new Date("2026-12-03T05:00:00Z").getTime())],
  ]);
  const ctx = {
    window: { innerWidth: 390, addEventListener: () => {} },
    document: { getElementById: () => null, addEventListener: () => {}, querySelectorAll: () => [] },
    localStorage: {
      getItem: (k) => (store.has(k) ? store.get(k) : null),
      setItem: (k, v) => store.set(k, String(v)),
    },
    console,
  };
  vm.runInNewContext(shellSrc, ctx, { filename: "antigravity_shell.js" });

  // Legacy localStorage "chats" migrates automatically to "tasks"
  assert.equal(ctx.window.AgyShell.getHomeTab(), "tasks");
  assert.equal(store.get("agy_home_tab"), "tasks");
  assert.equal(ctx.window.AgyShellHelpers.normalizeHomeTab("chats"), "tasks");
  assert.equal(ctx.window.AgyShellHelpers.normalizeHomeTab("projects"), "projects");

  const conversations = [
    { id: "run-1", status: "CASCADE_RUN_STATUS_RUNNING", lastModifiedTime: "2026-12-03T04:10:00Z" },
    { id: "run-tasks", status: "CASCADE_RUN_STATUS_IDLE", hasRunningTasks: true, lastModifiedTime: "2026-12-03T04:08:00Z" },
    { id: "wait-1", status: "CASCADE_RUN_STATUS_IDLE", needsInput: true, lastModifiedTime: "2026-12-03T04:01:00Z" },
    { id: "wait-status", status: "CASCADE_RUN_STATUS_WAITING_FOR_USER", lastModifiedTime: "2026-12-03T04:05:00Z" },
    { id: "err-unread", status: "CASCADE_RUN_STATUS_ERROR", hasError: true, lastModifiedTime: "2026-12-03T04:09:00Z" },
    { id: "done-unread", status: "CASCADE_RUN_STATUS_IDLE", lastModifiedTime: "2026-12-03T04:07:00Z", annotations: { lastUserViewTime: "2026-12-03T04:00:00Z" } },
    { id: "done-marked", status: "CASCADE_RUN_STATUS_IDLE", lastModifiedTime: "2026-12-03T03:00:00Z", annotations: { lastUserViewTime: "2026-12-03T04:00:00Z", markedAsUnread: true } },
    { id: "done-read", status: "CASCADE_RUN_STATUS_IDLE", lastModifiedTime: "2026-12-03T04:06:00Z" },
    { id: "archived-unread", status: "CASCADE_RUN_STATUS_IDLE", lastModifiedTime: "2026-12-03T04:12:00Z", annotations: { archived: true, markedAsUnread: true } },
    { id: "side-q", isSideQuestion: true, status: "CASCADE_RUN_STATUS_RUNNING", lastModifiedTime: "2026-12-03T04:15:00Z" },
    { id: "subagent-1", status: "CASCADE_RUN_STATUS_RUNNING", lastModifiedTime: "2026-12-03T04:16:00Z", trajectoryMetadata: { parentConversationId: "run-1" } },
  ];

  const result = ctx.window.AgyShellHelpers.classifyTasksForTab(conversations);
  // In-progress items sort strictly by lastUserInputTime -> createdTime -> lastModifiedTime desc (tie-break lastModifiedTime desc, id asc)
  assert.deepEqual(Array.from(result.inProgress, (it) => it.id), ["run-1", "run-tasks", "wait-status", "wait-1"]);
  // Completed includes only unread non-archived non-running items (error is excluded from running, unread completed shows until viewed)
  assert.deepEqual(Array.from(result.completedUnread, (it) => it.id), ["err-unread", "done-unread", "done-marked"]);

  // Marking "done-unread" as read removes it from completedUnread immediately
  store.set("ag_last_view_done-unread", String(new Date("2026-12-03T04:20:00Z").getTime()));
  const afterRead = ctx.window.AgyShellHelpers.classifyTasksForTab(conversations);
  assert.deepEqual(Array.from(afterRead.completedUnread, (it) => it.id), ["err-unread", "done-marked"]);
});

test("Web shell adopts AnGe-Gravity branding, Tasks/Projects tabs, single-DOM collapsible chat header and synced SW cache", () => {
  const html = fs.readFileSync(path.join(__dirname, "index.html"), "utf8");
  const adminHtml = fs.readFileSync(path.join(__dirname, "admin.html"), "utf8");
  const css = fs.readFileSync(path.join(__dirname, "antigravity-parity.css"), "utf8");
  const sw = fs.readFileSync(path.join(__dirname, "sw.js"), "utf8");
  const manifest = JSON.parse(fs.readFileSync(path.join(__dirname, "manifest.json"), "utf8"));
  const embedGo = fs.readFileSync(path.join(__dirname, "embed.go"), "utf8");
  const i18nSrc = fs.readFileSync(path.join(__dirname, "js/i18n.js"), "utf8");
  const i18nMod = { exports: {} };
  vm.runInNewContext(i18nSrc, { module: i18nMod, exports: i18nMod.exports, console }, { filename: "i18n.js" });
  const i18n = i18nMod.exports;

  assert.match(html, /<title>AnGe-Gravity<\/title>/);
  assert.match(html, /<meta name="apple-mobile-web-app-title" content="AnGe-Gravity" \/>/);
  assert.match(html, /<meta name="application-name" content="AnGe-Gravity" \/>/);
  assert.doesNotMatch(html, /\?v=5(?=["'&\s]|$)/);
  assert.doesNotMatch(adminHtml, /Multigravity|\?v=5(?=["'&\s]|$)/);
  assert.match(adminHtml, /<meta name="apple-mobile-web-app-title" content="AnGe-Gravity" \/>/);
  const manifestLinkIdx = html.indexOf('<link rel="manifest" href="/manifest.json?v=6" />');
  const firstScriptIdx = html.indexOf("<script>");
  assert.ok(manifestLinkIdx !== -1 && manifestLinkIdx < firstScriptIdx, "manifest link must precede inline language switcher script");
  const iconSvg = fs.readFileSync(path.join(__dirname, "icons/icon.svg"), "utf8");
  assert.match(iconSvg, /<title>AnGe-Gravity<\/title>/);
  assert.doesNotMatch(iconSvg, /Multigravity/);
  for (const mfName of ["manifest.json", "manifest-zh-hant.json", "manifest-en.json", "manifest-ja.json"]) {
    const mf = JSON.parse(fs.readFileSync(path.join(__dirname, mfName), "utf8"));
    assert.equal(mf.name, "AnGe-Gravity", `${mfName} name must be AnGe-Gravity`);
    assert.equal(mf.short_name, "AnGe-Gravity", `${mfName} short_name must be AnGe-Gravity`);
    for (const ic of mf.icons || []) {
      assert.match(ic.src, /\?v=6$/, `${mfName} icon ${ic.src} must carry cache-busting ?v=6`);
    }
    for (const sc of mf.shortcuts || []) {
      for (const ic of sc.icons || []) {
        assert.match(ic.src, /\?v=6$/, `${mfName} shortcut icon ${ic.src} must carry ?v=6`);
      }
    }
  }
  assert.match(html, /apple-mobile-web-app-status-bar-style"\s+content="default"/);
  assert.doesNotMatch(html, /apple-mobile-web-app-status-bar-style"\s+content="black-translucent"/);
  assert.match(css, /#view-chat\.agy-workspace-sheet\.active:not\(\.is-swiping\)\s*\{\s*transform:\s*none;/);
  assert.match(html, /style\.css\?v=105/);
  assert.match(html, /antigravity-parity\.css\?v=70/);
  assert.match(html, /models\.js\?v=15/);
  assert.match(html, /ui_primitives\.js\?v=10/);
  assert.match(html, /antigravity_shell\.js\?v=31/);
  assert.match(html, /phase4\.js\?v=11/);
  assert.match(html, /phase3\.js\?v=37/);
  assert.match(html, /cockpit\.js\?v=58/);
  assert.match(html, /nav\.js\?v=82/);
  const shellJs = fs.readFileSync(path.join(__dirname, "js/antigravity_shell.js"), "utf8");
  const navJs = fs.readFileSync(path.join(__dirname, "js/nav.js"), "utf8");
  assert.match(shellJs, /M 256\.00 275\.00/, "antigravity_shell.js welcome logo must use AnGe-Gravity double-arch mark");
  assert.match(navJs, /M 256\.00 275\.00/, "nav.js welcome logo must use AnGe-Gravity double-arch mark");
  assert.match(html, /chat\.js\?v=73/);
  assert.match(html, /actions\.js\?v=56/);
  assert.match(html, /media\.js\?v=55/);
  assert.match(html, /v233\.js\?v=23/);
  assert.match(html, /swarm\.js\?v=18/);
  assert.match(html, /i18n\.js\?v=38/);
  assert.match(html, /error_diagnostics\.js\?v=7/);
  assert.match(html, /slash\.js\?v=9/);
  assert.match(html, /init\.js\?v=82/);
  assert.match(sw, /const CACHE_NAME = "antigravity-mobile-v193";/);
  assert.match(html, /core\.js\?v=57/);
  const coreJs = fs.readFileSync(path.join(__dirname, "js/core.js"), "utf8");
  assert.match(coreJs, /const UPLOAD_IMAGE_MAX_DIM = 2048;/);
  assert.match(coreJs, /const UPLOAD_IMAGE_JPEG_QUALITY = 0\.9;/);
  assert.match(sw, /\/js\/ui_primitives\.js\?v=10/);
  assert.doesNotMatch(sw, /\?v=5(?=["'&\s]|$)/);
  assert.match(sw, /url\.pathname\.startsWith\("\/manifest"\) && url\.pathname\.endsWith\("\.json"\)/);
  assert.match(embedGo, /strings\.HasPrefix\(path, "manifest"\)/);
  for (const [dictName, dictObj] of [["dictEn", i18n.dictEn], ["dictJa", i18n.dictJa], ["dictZhHant", i18n.dictZhHant]]) {
    for (const [k, v] of Object.entries(dictObj)) {
      assert.doesNotMatch(String(v), /\bMultigravity\b/, `${dictName}[${k}] must not expose legacy Multigravity brand`);
    }
  }
  assert.match(html, /id="agy-context-bar"/);
  assert.match(html, /id="tab-home-chats"[^>]*data-home-tab="tasks"[^>]*>任务<\/button>/);
  assert.match(html, /id="tab-home-completed"[^>]*data-home-tab="completed"[^>]*>已完成<\/button>/);
  assert.match(html, /id="tab-home-projects"[^>]*data-home-tab="projects"[^>]*>项目<\/button>/);
  assert.equal(manifest.name, "AnGe-Gravity");
  assert.match(embedGo, /antigravity-parity\.css/);

  // 4-language tab labels & new compact home / move-project strings
  assert.equal(i18n.dictEn["任务"], "Tasks");
  assert.equal(i18n.dictEn["tab.completed"], "Completed");
  assert.equal(i18n.dictEn["tab.projects"], "Projects");
  assert.equal(i18n.dictZhHant["任务"], "任務");
  assert.equal(i18n.dictZhHant["tab.completed"], "已完成");
  assert.equal(i18n.dictZhHant["tab.projects"], "專案");
  assert.equal(i18n.dictJa["任务"], "タスク");
  assert.equal(i18n.dictJa["tab.completed"], "完了");
  assert.equal(i18n.dictJa["tab.projects"], "プロジェクト");
  assert.equal(i18n.dictEn["移动到项目"], "Move to Project");
  assert.equal(i18n.dictZhHant["移动到项目"], "移動到專案");
  assert.equal(i18n.dictJa["移动到项目"], "プロジェクトへ移動");
  assert.equal(i18n.dictEn["移出项目（所有会话）"], "Remove from Project (All Chats)");
  assert.equal(i18n.dictZhHant["移出项目（所有会话）"], "移出專案（所有對話）");
  assert.equal(i18n.dictJa["移出项目（所有会话）"], "プロジェクトから外す（すべての会話）");
  assert.equal(i18n.dictEn["新建对话"], "New Chat");
  assert.equal(i18n.dictEn["自动化"], "Automations");
  assert.equal(i18n.dictEn["扩展与技能"], "Extensions");
  assert.equal(i18n.dictEn["添加或打开项目"], "Add or Open Project");
  assert.equal(i18n.dictEn["新建或打开项目工作区…"], "New or Open Project Workspace…");

  // Whole-document zero duplicate IDs across web/index.html
  const htmlWithoutScripts = html.replace(/<script[\s\S]*?<\/script>/gi, "");
  const idCounts = new Map();
  for (const m of htmlWithoutScripts.matchAll(/\bid="([^"]+)"/g)) {
    idCounts.set(m[1], (idCounts.get(m[1]) || 0) + 1);
  }
  const duplicateIds = [...idCounts.entries()].filter(([, count]) => count > 1);
  assert.deepEqual(duplicateIds, [], `expected zero duplicate DOM IDs in index.html, found: ${JSON.stringify(duplicateIds)}`);

  // Mobile 3-row compact home topbar + single-row footer elements & order
  for (const id of [
    "agy-header-quota-pill",
    "agy-header-quota-percent",
    "link-health-dot",
    "agy-header-tasks-pill",
    "agy-header-tasks-label",
    "btn-agy-new-chat",
    "btn-agy-automations",
    "btn-agy-extensions",
    "tab-home-chats",
    "tab-home-completed",
    "tab-home-projects",
    "btn-agy-mobile-search",
    "btn-agy-filter",
    "btn-new",
    "agy-search-wrap",
    "global-tasks-bar",
    "quota-status-bar",
    "agy-footer-link-dot",
    "btn-settings",
    "btn-agy-lang",
    "agy-chat-header",
    "btn-agy-header-tray-toggle",
    "agy-chat-actions-tray",
    "chat-context-ring-btn",
    "agy-chat-quota-pill",
    "agy-chat-quota-percent",
    "agy-chat-tray-swarm",
    "btn-agy-chat-changes",
    "btn-chat-tools",
    "btn-agy-chat-more",
  ]) {
    assert.equal(idCounts.get(id), 1, `expected unique DOM id="${id}"`);
  }

  // Row 2 CTA label matches design ("新建对话"); search icon & leftward-expanding search bar live in top header (#agy-sidebar-header)
  assert.match(html, /id="btn-agy-new-chat"[\s\S]*?<span>新建对话<\/span>/);
  assert.ok(
    html.indexOf('id="agy-sidebar-header"') < html.indexOf('id="btn-agy-mobile-search"') &&
    html.indexOf('id="btn-agy-mobile-search"') < html.indexOf('id="agy-search-wrap"') &&
    html.indexOf('id="agy-search-wrap"') < html.indexOf('class="agy-tabs-row"'),
    "mobile search icon and expand-left search bar should live inside #agy-sidebar-header above Row 3 tabs"
  );
  assert.match(html, /id="btn-chat-tools"[^>]*agy-compat-hidden/, "chat header lightning tools icon should be hidden via agy-compat-hidden");
  assert.match(html, /id="btn-new" class="agy-mini-icon-btn agy-desktop-only"/);

  // Mobile 3-column grid Row 2 + mobile hiding of redundant tasks/quota bars + symmetric 8px footer
  assert.match(css, /\.agy-sidebar-top-controls\s*\{[^}]*display:\s*grid;[^}]*grid-template-columns:\s*repeat\(3,\s*minmax\(0,\s*1fr\)\);[^}]*gap:\s*var\(--agy-card-gap\);/);
  assert.match(css, /#global-tasks-bar\.agy-tasks-strip,\s*\n\s*#quota-status-bar\.agy-quota-row\s*\{\s*\n\s*display:\s*none !important;/);
  assert.match(css, /\.agy-sidebar-footer\s*\{[^}]*padding:\s*var\(--agy-card-pad\) var\(--agy-card-pad\) calc\(var\(--agy-card-pad\) \+ var\(--safe-bottom\)\);/);

  // Light theme override & solid zero-blur chat header & compact sidebar spacing
  assert.match(css, /html\[data-theme="light"\]/);
  assert.match(css, /#view-chat\.agy-workspace-sheet/);
  assert.match(css, /#view-conversations \.agy-sidebar-header\.ios-large-title-bar/);
  assert.match(css, /#conversations-list\.agy-sidebar-scroll\.conversations-list/);

  // Tasks & Projects tabs share identical typography, border-radius and row padding tokens
  assert.match(css, /\.agy-task-title\s*\{[^}]*font-size:\s*var\(--agy-text-compact\);[^}]*font-weight:\s*var\(--agy-weight-regular\);[^}]*line-height:\s*1\.35;/);
  assert.match(css, /\.agy-tree-item-title\s*\{[^}]*font-size:\s*var\(--agy-text-compact\);[^}]*font-weight:\s*var\(--agy-weight-regular\);[^}]*line-height:\s*1\.35;/);
  assert.match(css, /\.agy-task-item\.is-selected \.agy-task-title\s*\{[^}]*font-weight:\s*var\(--agy-weight-medium\);/);
  assert.match(css, /\.agy-tree-item\.is-selected \.agy-tree-item-title\s*\{[^}]*font-weight:\s*var\(--agy-weight-medium\);/);
  assert.match(css, /\.agy-task-item\s*\{[^}]*padding:\s*var\(--agy-card-pad\);[^}]*border-radius:\s*var\(--agy-radius-field\);/);
  assert.match(css, /\.agy-tree-item\s*\{[^}]*padding:\s*var\(--agy-card-pad\);[^}]*border-radius:\s*var\(--agy-radius-field\);/);
  assert.match(css, /\.agy-task-meta\s*\{[^}]*font-size:\s*var\(--agy-text-sm\);/);
  assert.match(css, /\.agy-tree-item-time\s*\{[^}]*font-size:\s*var\(--agy-text-sm\);/);

  // Every versioned script/stylesheet in index.html must be present in sw.js ASSETS
  const assetRefs = [...html.matchAll(/(?:href|src)="(\/(?:style|antigravity-parity)\.css\?v=\d+|\/js\/[^"]+\?v=\d+)"/g)].map((m) => m[1]);
  assert.ok(assetRefs.length > 20);
  for (const ref of assetRefs) {
    assert.ok(sw.includes(`"${ref}"`), `sw.js ASSETS missing ${ref}`);
  }
});

test("Phase4 conversation context menu exposes Move to Project and calls /gateway/conversations/move-project", async () => {
  const phase4Src = fs.readFileSync(path.join(__dirname, "js", "phase4.js"), "utf8");
  const elements = new Map();
  const postCalls = [];
  const toasts = [];
  let renderCount = 0;
  let loadConvCount = 0;
  let loadProjCount = 0;

  const makeEl = (id = "") => {
    const classes = new Set();
    const attrs = {};
    return {
      id,
      innerHTML: "",
      className: "",
      classList: {
        add: (...cs) => cs.forEach((c) => classes.add(c)),
        remove: (...cs) => cs.forEach((c) => classes.delete(c)),
        contains: (c) => classes.has(c),
      },
      setAttribute: (k, v) => { attrs[k] = String(v); },
      getAttribute: (k) => attrs[k] || null,
      addEventListener: () => {},
      querySelector: () => null,
      querySelectorAll: () => [],
    };
  };

  const ctx = {
    window: {
      AgyShell: {
        syncBreadcrumbAndContextBar: () => {},
        loadProjectsForShell: () => { loadProjCount += 1; },
      },
    },
    document: {
      readyState: "loading",
      addEventListener: () => {},
      removeEventListener: () => {},
      getElementById: (id) => elements.get(id) || null,
      createElement: () => makeEl(),
      body: {
        appendChild: (el) => { if (el.id) elements.set(el.id, el); },
      },
    },
    currentTrajectories: {
      "conv-1": {
        id: "conv-1",
        summary: "测试会话",
        workspaceName: "OldProj",
        workspaceUris: ["file:///Users/demo/Code/OldProj"],
        trajectoryMetadata: { projectId: "proj-old", workspaceUris: ["file:///Users/demo/Code/OldProj"] },
      },
      "side-1": {
        id: "side-1",
        isSideQuestion: true,
        summary: "旁路提问",
      },
    },
    postGatewayJson: async (url, body) => {
      postCalls.push({ url, body });
      if (body.projectId === "outside-of-project") {
        return { ok: true, cascadeId: body.cascadeId, projectId: "outside-of-project", workspaceUri: "", workspaceName: "" };
      }
      return {
        ok: true,
        cascadeId: body.cascadeId,
        projectId: body.projectId,
        workspaceUri: body.workspaceUri,
        workspaceName: "MultiGravity",
      };
    },
    renderConversationList: () => { renderCount += 1; },
    loadConversations: () => { loadConvCount += 1; },
    showToast: (msg) => { toasts.push(msg); },
    console,
    setTimeout,
    clearTimeout,
  };
  ctx.window.window = ctx.window;
  vm.runInNewContext(phase4Src, ctx, { filename: "web/js/phase4.js" });
  const Phase4 = ctx.window.Phase4;

  // 1. Normal conversation menu includes Move to Project button
  Phase4.openConvContextMenu("conv-1", "测试会话");
  const menuOverlay = elements.get("p4-conv-menu-overlay");
  assert.ok(menuOverlay);
  assert.match(menuOverlay.innerHTML, /id="p4-cm-move"[^>]*>移动到项目<\/button>/);

  // 2. Side question excludes Move to Project button
  Phase4.openConvContextMenu("side-1", "旁路提问");
  assert.doesNotMatch(menuOverlay.innerHTML, /id="p4-cm-move"/);

  // 3. Move project sheet marks current project with checkmark/disabled and shows Remove button when in a project
  ctx.fetch = async (url) => {
    if (url === "/gateway/projects") {
      return {
        ok: true,
        json: async () => [
          { id: "proj-old", name: "OldProj", path: "/Users/demo/Code/OldProj", uri: "file:///Users/demo/Code/OldProj" },
          { id: "proj-mg", name: "MultiGravity", path: "/Users/demo/Code/MultiGravity", uri: "file:///Users/demo/Code/MultiGravity" },
        ],
      };
    }
    return { ok: false };
  };
  await Phase4.openMoveProjectSheet("conv-1", "测试会话");
  const moveOverlay = elements.get("p4-move-project-overlay");
  assert.ok(moveOverlay);
  assert.match(moveOverlay.innerHTML, /agy-move-item is-current" data-move-proj-idx="0" disabled/);
  assert.match(moveOverlay.innerHTML, /agy-move-check[^>]*>✓<\/span>/);
  assert.match(moveOverlay.innerHTML, /id="p4-move-remove-btn"/);
  assert.match(moveOverlay.innerHTML, /移出项目（所有会话）/);

  // 4. Move conversation into target project
  const okMove = await Phase4.moveConversationToProject("conv-1", {
    projectId: "proj-mg",
    workspaceUri: "file:///Users/demo/Code/MultiGravity",
    name: "MultiGravity",
  });
  assert.equal(okMove, true);
  assert.equal(postCalls.length, 1);
  assert.equal(postCalls[0].url, "/gateway/conversations/move-project");
  assert.deepEqual({ ...postCalls[0].body }, {
    cascadeId: "conv-1",
    projectId: "proj-mg",
    workspaceUri: "file:///Users/demo/Code/MultiGravity",
  });
  assert.equal(ctx.currentTrajectories["conv-1"].trajectoryMetadata.projectId, "proj-mg");
  assert.equal(ctx.currentTrajectories["conv-1"].workspaceName, "MultiGravity");
  assert.deepEqual(Array.from(ctx.currentTrajectories["conv-1"].workspaceUris), ["file:///Users/demo/Code/MultiGravity"]);
  assert.equal(renderCount, 1);
  assert.equal(loadConvCount, 1);
  assert.equal(loadProjCount, 1);
  assert.equal(toasts[0], "已移动到 MultiGravity");

  // 5. Remove conversation out of project ("outside-of-project")
  const okRemove = await Phase4.moveConversationToProject("conv-1", { projectId: "outside-of-project" });
  assert.equal(okRemove, true);
  assert.equal(postCalls.length, 2);
  assert.deepEqual({ ...postCalls[1].body }, { cascadeId: "conv-1", projectId: "outside-of-project" });
  assert.equal(ctx.currentTrajectories["conv-1"].trajectoryMetadata.projectId, "outside-of-project");
  assert.equal(ctx.currentTrajectories["conv-1"].workspaceName, "");
  assert.deepEqual(Array.from(ctx.currentTrajectories["conv-1"].workspaceUris), []);
  assert.equal(toasts[1], "已移出项目");

  // 6. When conversation is outside any project, Remove button is omitted from sheet
  await Phase4.openMoveProjectSheet("conv-1", "测试会话");
  assert.doesNotMatch(moveOverlay.innerHTML, /id="p4-move-remove-btn"/);
});

test("Compact home syncs header quota/tasks pills, projects footer add-project button, and filter new-project entry", () => {
  const shellSrc = fs.readFileSync(path.join(__dirname, "js", "antigravity_shell.js"), "utf8");
  const cockpitSrc = fs.readFileSync(path.join(__dirname, "js", "cockpit.js"), "utf8");

  // Verify Projects tab renders lightweight "+ 添加或打开项目" button & filter popover includes "新建或打开项目工作区…"
  assert.match(shellSrc, /data-agy-open-new-project="1"[^>]*>\$\{SVG_PLUS\}<span>\$\{esc\(tr\("添加或打开项目"\)\)\}<\/span>/);
  assert.match(shellSrc, /data-filter-action="open-new-sheet"/);
  assert.match(shellSrc, /新建或打开项目工作区…/);

  // Run cockpit pill helpers in sandbox
  const pctClasses = new Set();
  const headerPctEl = {
    textContent: "--%",
    classList: {
      add: (c) => pctClasses.add(c),
      remove: (c) => pctClasses.delete(c),
      contains: (c) => pctClasses.has(c),
    },
  };
  const headerIconEl = {
    attrs: {},
    setAttribute(k, v) { this.attrs[k] = v; },
  };
  const tasksPill = { style: { display: "none" }, onclick: null };
  const tasksPillLabel = { textContent: "" };
  let openedToolsTab = "";

  const cockpitCtx = {
    window: {
      addEventListener: () => {},
      Phase3: { openToolsBoard: (tab) => { openedToolsTab = tab; } },
    },
    document: {
      getElementById: (id) => ({
        "agy-header-quota-percent": headerPctEl,
        "agy-header-quota-icon": headerIconEl,
        "agy-header-tasks-pill": tasksPill,
        "agy-header-tasks-label": tasksPillLabel,
      }[id] || null),
      addEventListener: () => {},
    },
    localStorage: { getItem: () => null, setItem: () => {} },
    console,
    setInterval: () => 0,
    setTimeout,
  };
  cockpitCtx.window.window = cockpitCtx.window;
  vm.runInNewContext(cockpitSrc, cockpitCtx, { filename: "web/js/cockpit.js" });

  cockpitCtx.syncHeaderQuotaPill(76.4, "good");
  assert.equal(headerPctEl.textContent, "76%");
  assert.equal(pctClasses.has("is-empty"), false);
  assert.equal(headerIconEl.attrs.class, "agy-pill-icon");

  cockpitCtx.syncHeaderQuotaPill(12, "danger");
  assert.equal(headerPctEl.textContent, "12%");
  assert.equal(headerIconEl.attrs.class, "agy-pill-icon danger");

  cockpitCtx.syncHeaderQuotaPill(null, "");
  assert.equal(pctClasses.has("is-empty"), true);

  cockpitCtx.syncHeaderBackgroundTasksPill([]);
  assert.equal(tasksPill.style.display, "none");

  cockpitCtx.syncHeaderBackgroundTasksPill([{ id: "t1", conversationId: "c1" }, { id: "t2", conversationId: "c2" }]);
  assert.equal(tasksPill.style.display, "");
  assert.equal(tasksPillLabel.textContent, "2 个后台任务");
  tasksPill.onclick();
  assert.equal(openedToolsTab, "tasks");
});

test("Swarm sidecar:// links render as Antigravity Onyx entry cards without emoji", () => {
  const standaloneHtml = media.renderMarkdown("前置说明\n\n[Open the Swarm UI](sidecar://swarm/swarm_board/?auto_open=false)\n\n后续说明");
  assert.match(standaloneHtml, /^<p>前置说明<\/p><a href="sidecar:\/\/swarm\/swarm(?:_|&#95;)board\/\?auto(?:_|&#95;)open&#61;false" class="swarm-entry-card" data-swarm-entry="1"/);
  assert.match(standaloneHtml, /<span class="swarm-entry-title">Open the Swarm UI<\/span>/);
  assert.match(standaloneHtml, /<svg class="swarm-entry-icon"/);
  assert.match(standaloneHtml, /<svg class="swarm-entry-chevron"/);
  assert.match(standaloneHtml, /data-swarm-entry-status="1"/);
  assert.doesNotMatch(standaloneHtml, /class="text-link"/);
  assert.doesNotMatch(standaloneHtml, /🐝|📌|⚠️|⚡/);

  // Inline swarm link also upgrades to entry card, while inline code remains untouched
  const inlineHtml = media.renderMarkdown("进入 [Open the Swarm UI](sidecar://swarm/swarm_board/) 查看");
  assert.match(inlineHtml, /class="swarm-entry-card"/);

  const codeHtml = media.renderMarkdown("示例 `[Open the Swarm UI](sidecar://swarm/swarm_board/)`");
  assert.doesNotMatch(codeHtml, /swarm-entry-card/);
  assert.match(codeHtml, /<code class="inline-code">\[Open the Swarm UI\]\(sidecar:\/\/swarm\/swarm_board\/\)<\/code>/);

  // When SwarmManager.getEntryBadgeData() is available, initial render includes live status pill
  const mediaWithSwarm = loadMediaRuntime();
  mediaWithSwarm.SwarmManager = {
    getEntryBadgeData: () => ({ visible: true, tone: "running", text: "执行中 · 3/6" }),
  };
  const liveCardHtml = mediaWithSwarm.renderMarkdown("[Open the Swarm UI](sidecar://swarm/swarm_board/?auto_open=false)");
  assert.match(liveCardHtml, /class="swarm-entry-status is-running" data-swarm-entry-status="1"/);
  assert.match(liveCardHtml, /执行中 · 3\/6/);
});

test("Swarm full-page push-in view satisfies Onyx design rules, 4 tabs, zero emoji/alert, and topology SVG", async () => {
  const swarmSrc = fs.readFileSync(path.join(__dirname, "js", "swarm.js"), "utf8");
  const parityCss = fs.readFileSync(path.join(__dirname, "antigravity-parity.css"), "utf8");
  const styleCss = fs.readFileSync(path.join(__dirname, "style.css"), "utf8");
  const i18nSrc = fs.readFileSync(path.join(__dirname, "js", "i18n.js"), "utf8");
  const i18nMod = { exports: {} };
  vm.runInNewContext(i18nSrc, { module: i18nMod, exports: i18nMod.exports, console }, { filename: "i18n.js" });
  const i18n = i18nMod.exports;

  // Static guardrails: zero emoji, zero window.alert, zero legacy purple accents or dark popup dialog
  assert.doesNotMatch(swarmSrc, /🐝|📌|⚠️|⚡/);
  assert.doesNotMatch(swarmSrc, /\balert\s*\(/);
  assert.doesNotMatch(swarmSrc, /#6366f1|#818cf8/);
  assert.doesNotMatch(styleCss, /\.swarm-modal-dialog/);
  assert.doesNotMatch(parityCss, /#6366f1|#818cf8/);
  assert.match(parityCss, /\.swarm-phase-tag\s*\{[^}]*white-space:\s*nowrap;[^}]*flex-shrink:\s*0;/);
  assert.match(parityCss, /#swarm-modal\.swarm-page-overlay/);

  // 4-language Swarm vocabulary spot check
  for (const [k, en, zhHant, ja] of [
    ["综述", "Overview", "綜述", "概要"],
    ["消息板", "Board", "訊息板", "ボード"],
    ["协作图", "Graph", "協作圖", "グラフ"],
    ["唤醒", "Wake", "喚醒", "起動"],
    ["协作关系拓扑", "Collaboration Topology", "協作關係拓撲", "連携トポロジー"],
  ]) {
    assert.equal(i18n.dictEn[k], en);
    assert.equal(i18n.dictZhHant[k], zhHant);
    assert.equal(i18n.dictJa[k], ja);
  }

  // Minimal DOM sandbox to execute SwarmManager end-to-end across all 4 tabs
  const byId = new Map();
  const makeNode = (tag = "div", id = "") => {
    const classes = new Set();
    const attrs = {};
    const listeners = {};
    const children = [];
    const node = {
      tagName: tag.toUpperCase(),
      id,
      _innerHTML: "",
      textContent: "",
      value: "",
      disabled: false,
      placeholder: "",
      parentNode: null,
      scrollHeight: 600,
      clientHeight: 400,
      scrollTop: 0,
      style: {},
      children,
      classList: {
        add: (...cs) => cs.forEach((c) => classes.add(c)),
        remove: (...cs) => cs.forEach((c) => classes.delete(c)),
        toggle: (c, force) => {
          if (force === undefined) {
            if (classes.has(c)) classes.delete(c);
            else classes.add(c);
          } else if (force) classes.add(c);
          else classes.delete(c);
        },
        contains: (c) => classes.has(c),
      },
      setAttribute: (k, v) => { attrs[k] = String(v); },
      getAttribute: (k) => (k in attrs ? attrs[k] : null),
      removeAttribute: (k) => { delete attrs[k]; },
      addEventListener: (ev, fn) => {
        if (!listeners[ev]) listeners[ev] = [];
        listeners[ev].push(fn);
      },
      dispatchEvent: (ev) => {
        (listeners[ev.type] || []).forEach((fn) => fn(ev));
      },
      appendChild: (child) => {
        child.parentNode = node;
        children.push(child);
        if (child.id) byId.set(child.id, child);
        return child;
      },
      prepend: (child) => {
        child.parentNode = node;
        children.unshift(child);
        if (child.id) byId.set(child.id, child);
        return child;
      },
      querySelector: (sel) => {
        if (sel.startsWith("#")) return byId.get(sel.slice(1)) || null;
        return null;
      },
      querySelectorAll: () => [],
      scrollTo: ({ top }) => { node.scrollTop = top; },
      focus: () => {},
      get innerHTML() { return this._innerHTML; },
      set innerHTML(val) {
        this._innerHTML = String(val);
        // Register static shell IDs when modal mounts
        for (const m of this._innerHTML.matchAll(/\bid="([^"]+)"/g)) {
          if (!byId.has(m[1])) {
            const sub = makeNode("div", m[1]);
            byId.set(m[1], sub);
          }
        }
      },
    };
    if (id) byId.set(id, node);
    return node;
  };

  const viewChat = makeNode("section", "view-chat");
  const traySwarm = makeNode("div", "agy-chat-tray-swarm");
  const body = makeNode("body");
  const toasts = [];
  const postRequests = [];

  const mockSnapshot = {
    cascadeId: "cid-swarm-1",
    coordinatorId: "cid-swarm-1",
    title: "全端蜂群整页重构",
    etag: "etag-1",
    brief: {
      active: true,
      coordinatorId: "cid-swarm-1",
      title: "全端蜂群整页重构",
      headline: "三端落地蜂群整页视图",
      workingCount: 2,
      totalMembers: 4,
      latestSeq: 66,
      attentionCount: 1,
    },
    view: {
      goal: { title: "全端蜂群整页重构", line: "统一 Onyx 推入整页体验" },
      attention: [{ id: "att-1", kind: "decision", severity: "med", title: "确认移动端顶栏方案", why: "待审批" }],
      workstreams: [
        { id: "ws-1", title: "桌面端代理", state: "done", owners: ["move-project-impl"] },
        { id: "ws-2", title: "Web 整页蜂群", state: "active", owners: ["web-swarm-page"], note: "编写单测中" },
      ],
    },
    members: [
      { name: "coordinator", conversationId: "cid-swarm-1", model: "Gemini 4 Neon (XHigh)", role: "coordinator", status: "waiting", killed: false, isCurrent: true, lastPostSeq: 66 },
      { name: "web-swarm-page", conversationId: "cid-web", model: "Gemini 4 Neon (XHigh)", role: "worker", status: "working", killed: false, lastActivity: "编辑 swarm.js", isCurrent: false, lastPostSeq: 65 },
      { name: "ios-swarm-page", conversationId: "cid-ios", model: "Gemini 4 Neon (XHigh)", role: "worker", status: "working", killed: false, lastActivity: "构建 SwiftUI", isCurrent: false, lastPostSeq: 64 },
      { name: "move-project-impl", conversationId: "cid-move", model: "Gemini 4 Neon (XHigh)", role: "worker", status: "killed", killed: true, isCurrent: false, lastPostSeq: 60 },
    ],
    messages: [
      { seq: 64, agent: "coordinator", text: "@web-swarm-page 请渲染 390x884 @2x 验收", time: "2026-12-03 14:12:00", mentions: ["web-swarm-page", "2x"] },
      { seq: 65, agent: "web-swarm-page", text: "@coordinator [web-ready] 已完成重构并提交验收", time: "2026-12-03 14:16:00", mentions: ["coordinator"] },
      { seq: 66, agent: "move-project-impl", text: "@coordinator [done] 菜单注入完成", time: "2026-12-03 14:24:00", mentions: ["coordinator"] },
    ],
    totalMessages: 66,
    hasMoreBefore: true,
    oldestSeq: 64,
  };

  const swarmCtx = {
    window: {
      location: { hash: "#c=cid-swarm-1" },
      matchMedia: () => ({ matches: true }),
      addEventListener: () => {},
      AgyShell: { syncHeaderTrayIndicator: () => {} },
    },
    document: {
      readyState: "complete",
      visibilityState: "visible",
      body,
      addEventListener: () => {},
      getElementById: (id) => byId.get(id) || null,
      createElement: (tag) => makeNode(tag),
      querySelector: () => null,
      querySelectorAll: () => [],
    },
    history: { state: {}, pushState: () => {}, back: () => {} },
    URLSearchParams,
    fetch: async (url, opts = {}) => {
      if (url.startsWith("/gateway/swarm?")) {
        return { ok: true, status: 200, headers: { get: () => "etag-1" }, json: async () => mockSnapshot };
      }
      postRequests.push({ url, body: opts.body ? JSON.parse(opts.body) : null });
      return { ok: true, status: 200, json: async () => ({ ok: true }) };
    },
    renderMarkdown: media.renderMarkdown,
    showToast: (msg) => { toasts.push(msg); },
    console,
    setTimeout,
    clearTimeout,
    Math,
    Date,
    Map,
    Set,
    Array,
    Object,
    String,
    Number,
    Boolean,
    RegExp,
  };
  swarmCtx.window.window = swarmCtx.window;
  vm.runInNewContext(swarmSrc, swarmCtx, { filename: "web/js/swarm.js" });
  const SwarmManager = swarmCtx.window.SwarmManager;

  // Mounted inside #view-chat (never obscuring desktop sidebar) & clean 4-tab labels
  const modalEl = byId.get("swarm-modal");
  assert.ok(modalEl, "expected #swarm-modal created");
  assert.equal(modalEl.parentNode, viewChat);
  assert.doesNotMatch(modalEl.innerHTML, /\(Overview\)|\(Board\)|\(Graph\)/);
  assert.match(modalEl.innerHTML, /data-tab="overview"[^>]*>综述<\/button>/);
  assert.match(modalEl.innerHTML, /id="swarm-tab-board-count"/);
  assert.match(modalEl.innerHTML, /id="swarm-tab-member-count"/);
  assert.match(modalEl.innerHTML, /data-tab="graph"[^>]*>协作图<\/button>/);
  assert.match(modalEl.innerHTML, /id="swarm-feedback-dock"/);

  // Sync brief & open full-page view
  SwarmManager.sync({ cascadeId: "cid-swarm-1", swarm: mockSnapshot.brief });
  assert.equal(SwarmManager.getEntryBadgeData().visible, true);
  SwarmManager.toggleSwarmModal(true);
  await new Promise((r) => setTimeout(r, 20));

  const contentEl = byId.get("swarm-modal-content");
  // Overview tab checks
  assert.match(contentEl.innerHTML, /全端蜂群整页重构/);
  assert.match(contentEl.innerHTML, /1 \/ 2 项已完成/);
  assert.match(contentEl.innerHTML, /swarm-attention-card/);
  assert.match(contentEl.innerHTML, /swarm-ws-item/);
  assert.doesNotMatch(contentEl.innerHTML, /🐝|📌|⚠️|⚡/);

  // Board tab checks: badges, mentions, @2x filtered from route targets
  SwarmManager.switchTab("board");
  assert.match(contentEl.innerHTML, /加载更早消息/);
  assert.match(contentEl.innerHTML, /swarm-status-badge is-solid">\[web-ready\]<\/span>/);
  assert.match(contentEl.innerHTML, /swarm-status-badge is-solid">\[done\]<\/span>/);
  assert.doesNotMatch(contentEl.innerHTML, /swarm-target-pill">@2x</);

  // Members tab checks: summary row, single-line wake button (no lightning emoji), jump button
  SwarmManager.switchTab("members");
  assert.match(contentEl.innerHTML, /活跃成员 3/);
  assert.match(contentEl.innerHTML, /2 工作中 · 1 等待 · 1 已结束/);
  assert.match(contentEl.innerHTML, /swarm-nudge-btn[^>]*data-worker="web-swarm-page"/);
  assert.match(contentEl.innerHTML, /swarm-jump-btn[^>]*data-conv="cid-web"/);
  assert.doesNotMatch(contentEl.innerHTML, /⚡/);

  // Graph tab checks: defaults to Honeycomb Hive view with [蜂巢 | 关系图] switcher, and switches cleanly to full Mentions topology
  SwarmManager.switchTab("graph");
  assert.match(contentEl.innerHTML, /class="swarm-graph-seg"/);
  assert.match(contentEl.innerHTML, /data-graph-view="hive"[^>]*aria-pressed="true"/);
  assert.match(contentEl.innerHTML, /<svg class="swarm-hive-svg"/);
  assert.match(contentEl.innerHTML, /swarm-hive-cell/);
  assert.match(contentEl.innerHTML, /swarm-hive-bee/);
  assert.doesNotMatch(contentEl.innerHTML, /🐝|📌|⚠️|⚡/);

  SwarmManager.setGraphSubView("mentions");
  assert.match(contentEl.innerHTML, /data-graph-view="mentions"[^>]*aria-pressed="true"/);
  assert.match(contentEl.innerHTML, /<svg class="swarm-topo-svg"/);
  assert.match(contentEl.innerHTML, /swarm-topo-node is-hub/);
  assert.match(contentEl.innerHTML, /coordinator.*web-swarm-page/);
  assert.doesNotMatch(contentEl.innerHTML, />2x</);
  SwarmManager.setGraphSubView("hive");

  // Feedback submit uses showToast and never calls alert()
  const feedbackForm = byId.get("swarm-feedback-form");
  const feedbackInput = byId.get("swarm-feedback-input");
  feedbackInput.value = "先验收移动端视口";
  SwarmManager.switchTab("overview");
  assert.ok(feedbackForm);
  feedbackForm.dispatchEvent({ type: "submit", preventDefault: () => {} });
  await new Promise((r) => setTimeout(r, 20));
  assert.equal(postRequests.length, 1);
  assert.equal(postRequests[0].url, "/gateway/swarm/feedback");
  assert.equal(postRequests[0].body.feedback, "先验收移动端视口");
  assert.equal(feedbackInput.value, "");
  assert.ok(toasts.some((msg) => msg.includes("已向协调员发送纠偏指令")));

  // Clean up poll timer
  SwarmManager.toggleSwarmModal(false, { instant: true });
});

test("Mobile global typography guardrails enforce 8-level integer scale, 4 standard weights, sans tabular-nums, and unified font tokens", () => {
  const parityCss = fs.readFileSync(path.join(__dirname, "antigravity-parity.css"), "utf8");
  const styleCss = fs.readFileSync(path.join(__dirname, "style.css"), "utf8");

  const stripComments = (src) => src.replace(/\/\*[\s\S]*?\*\//g, (m) => m.replace(/[^\n]/g, " "));
  const parityClean = stripComments(parityCss);
  const styleClean = stripComments(styleCss);

  // 1. Official CSS Typography Tokens declared in :root of antigravity-parity.css
  for (const token of [
    "--agy-font-sans:",
    "--agy-font-mono:",
    "--agy-text-xs: 11px;",
    "--agy-text-sm: 12px;",
    "--agy-text-compact: 13px;",
    "--agy-text-base: 14px;",
    "--agy-text-md: 15px;",
    "--agy-text-lg: 16px;",
    "--agy-text-xl: 18px;",
    "--agy-text-2xl: 20px;",
    "--agy-weight-regular: 400;",
    "--agy-weight-medium: 500;",
    "--agy-weight-semibold: 600;",
    "--agy-weight-bold: 700;",
  ]) {
    assert.ok(parityClean.includes(token), `antigravity-parity.css missing token declaration: ${token}`);
  }

  // 2. .tabular-nums must NEVER carry font-family: var(--agy-font-mono); only font-variant-numeric: tabular-nums
  assert.doesNotMatch(
    parityClean,
    /\.tabular-nums[^{]*\{[^}]*font-family\s*:\s*var\(--agy-font-mono\)/,
    ".tabular-nums must not force monospace font-family"
  );
  assert.match(
    parityClean,
    /\.tabular-nums\s*\{\s*font-variant-numeric:\s*tabular-nums;\s*\}/,
    ".tabular-nums must cleanly set only font-variant-numeric: tabular-nums"
  );
  assert.match(
    parityClean,
    /code,\s*\npre,\s*\n\.monospaced\s*\{\s*font-family:\s*var\(--agy-font-mono\);\s*\}/,
    "code, pre, .monospaced must map exclusively to --agy-font-mono"
  );

  // 3. Root text-size-adjust hygiene, form control font inheritance, and no blanket !important input size war
  for (const [name, src] of [["antigravity-parity.css", parityClean], ["style.css", styleClean]]) {
    assert.match(src, /html\s*\{[^}]*-webkit-text-size-adjust:\s*100%;[^}]*text-size-adjust:\s*100%;/, `${name} must set text-size-adjust: 100% on html`);
    assert.match(src, /button,\s*input,\s*textarea,\s*select\s*\{[^}]*font-family:\s*inherit;/, `${name} must enforce font-family: inherit on form controls`);
  }
  assert.doesNotMatch(styleClean, /input,\s*textarea,\s*select\s*\{[^}]*font-size:\s*16px\s*!important/, "style.css must not force blanket 16px !important on all inputs");
  assert.doesNotMatch(parityClean, /#chat-input\s*\{[^}]*font-size:\s*14\.5px/, "#chat-input must not use fractional 14.5px");

  // 4. Across both stylesheets: 0 non-standard font weights, 0 fractional px font-sizes, 0 stray hardcoded font-families
  const allowedPxSizes = new Set(["11px", "12px", "13px", "14px", "15px", "16px", "18px", "20px"]);
  const allowedSizeTokens = new Set([
    "var(--agy-text-xs)",
    "var(--agy-text-sm)",
    "var(--agy-text-compact)",
    "var(--agy-text-base)",
    "var(--agy-text-md)",
    "var(--agy-text-lg)",
    "var(--agy-text-xl)",
    "var(--agy-text-2xl)",
  ]);
  const allowedWeights = new Set([
    "400",
    "500",
    "600",
    "700",
    "var(--agy-weight-regular)",
    "var(--agy-weight-medium)",
    "var(--agy-weight-semibold)",
    "var(--agy-weight-bold)",
  ]);

  for (const [name, src] of [["style.css", styleClean], ["antigravity-parity.css", parityClean]]) {
    const lines = src.split("\n");
    const badWeights = [];
    const fracSizes = [];
    const outOfScaleSizes = [];
    const strayFamilies = [];

    lines.forEach((line, idx) => {
      const ln = idx + 1;
      for (const m of line.matchAll(/font-weight\s*:\s*([^;{}]+);?/gi)) {
        const val = m[1].replace(/\s*!important$/i, "").trim();
        if (!allowedWeights.has(val) || /\b(420|450|480|550|560|650|800)\b/.test(val)) {
          badWeights.push(`${name}:${ln} -> ${val}`);
        }
      }
      for (const m of line.matchAll(/font-size\s*:\s*([^;{}]+);?/gi)) {
        const val = m[1].replace(/\s*!important$/i, "").trim();
        if (/\d+\.\d+px/i.test(val)) {
          fracSizes.push(`${name}:${ln} -> ${val}`);
        } else if (/px$/i.test(val) && !allowedPxSizes.has(val)) {
          outOfScaleSizes.push(`${name}:${ln} -> ${val}`);
        } else if (!/px$/i.test(val) && !allowedSizeTokens.has(val) && !/^1\.0[48]em$/.test(val)) {
          outOfScaleSizes.push(`${name}:${ln} -> ${val}`);
        }
      }
      for (const m of line.matchAll(/font-family\s*:\s*([^;{}]+);?/gi)) {
        const val = m[1].trim();
        const isMathFormula = /STIX Two Math|Cambria Math|KaTeX/i.test(val);
        const isUnifiedToken = /^(var\(--agy-font-(sans|mono)\)|inherit)(\s*!important)?$/i.test(val);
        if (!isMathFormula && !isUnifiedToken) {
          strayFamilies.push(`${name}:${ln} -> ${val}`);
        }
      }
    });

    assert.deepEqual(badWeights, [], `expected 0 non-standard font-weights in ${name}, found: ${badWeights.join(", ")}`);
    assert.deepEqual(fracSizes, [], `expected 0 fractional px font-sizes in ${name}, found: ${fracSizes.join(", ")}`);
    assert.deepEqual(outOfScaleSizes, [], `expected all font-sizes in ${name} to match 8-level integer scale, found: ${outOfScaleSizes.join(", ")}`);
    assert.deepEqual(strayFamilies, [], `expected 0 stray hardcoded font-families in ${name}, found: ${strayFamilies.join(", ")}`);
  }

  // 5. JS inline styles must also have 0 fractional .5px font-sizes and 0 non-standard numeric weights
  const jsFiles = fs.readdirSync(path.join(__dirname, "js")).filter((f) => f.endsWith(".js"));
  const jsViolations = [];
  for (const jf of jsFiles) {
    const src = fs.readFileSync(path.join(__dirname, "js", jf), "utf8");
    const lines = src.split("\n");
    lines.forEach((line, idx) => {
      if (/font-size\s*:\s*\d+\.\d+px/i.test(line)) {
        jsViolations.push(`js/${jf}:${idx + 1} fractional font-size`);
      }
      if (/font-weight\s*:\s*(420|450|480|550|560|650|800)\b/i.test(line)) {
        jsViolations.push(`js/${jf}:${idx + 1} non-standard font-weight`);
      }
    });
  }
  assert.deepEqual(jsViolations, [], `expected 0 inline typography violations in web/js/*.js, found: ${jsViolations.join(", ")}`);
});

test("Global 3-tier corner radius derivation (0/12/18/24/32), CSS variable defaults, and circular element protection", () => {
  const shellSrc = fs.readFileSync(path.join(__dirname, "js", "antigravity_shell.js"), "utf8");
  const parityCss = fs.readFileSync(path.join(__dirname, "antigravity-parity.css"), "utf8");
  const styleCss = fs.readFileSync(path.join(__dirname, "style.css"), "utf8");
  const html = fs.readFileSync(path.join(__dirname, "index.html"), "utf8");

  const cssVars = new Map();
  const rootAttrs = {};
  const ctx = {
    window: { innerWidth: 390, addEventListener: () => {} },
    document: {
      documentElement: {
        style: { setProperty: (k, v) => cssVars.set(k, v) },
        setAttribute: (k, v) => { rootAttrs[k] = String(v); },
      },
      getElementById: () => null,
      addEventListener: () => {},
      querySelectorAll: () => [],
    },
    localStorage: { getItem: () => null, setItem: () => {} },
    console,
  };
  vm.runInNewContext(shellSrc, ctx, { filename: "web/js/antigravity_shell.js" });

  const { deriveCornerRadiusTokens, applyGlobalCornerRadius } = ctx.window.AgyShellHelpers;

  // Exact Open-Box 3-tier derivation for 0, 12, 18, 24, 32 + clamping
  assert.deepEqual({ ...deriveCornerRadiusTokens(0) }, { base: 0, field: 0, card: 0, panel: 0, micro: 0 });
  assert.deepEqual({ ...deriveCornerRadiusTokens(12) }, { base: 12, field: 12, card: 13, panel: 15, micro: 5 });
  assert.deepEqual({ ...deriveCornerRadiusTokens(18) }, { base: 18, field: 18, card: 19, panel: 21, micro: 8 });
  assert.deepEqual({ ...deriveCornerRadiusTokens(24) }, { base: 24, field: 24, card: 25, panel: 27, micro: 8 });
  assert.deepEqual({ ...deriveCornerRadiusTokens(32) }, { base: 32, field: 32, card: 33, panel: 35, micro: 8 });
  assert.deepEqual({ ...deriveCornerRadiusTokens(-10) }, { base: 0, field: 0, card: 0, panel: 0, micro: 0 });
  assert.deepEqual({ ...deriveCornerRadiusTokens(99) }, { base: 32, field: 32, card: 33, panel: 35, micro: 8 });
  assert.deepEqual({ ...deriveCornerRadiusTokens(undefined) }, { base: 18, field: 18, card: 19, panel: 21, micro: 8 });

  // Initial load applies default 18px CSS custom properties immediately
  assert.equal(cssVars.get("--agy-radius-base"), "18px");
  assert.equal(cssVars.get("--agy-radius-field"), "18px");
  assert.equal(cssVars.get("--agy-radius-card"), "19px");
  assert.equal(cssVars.get("--agy-radius-panel"), "21px");
  assert.equal(cssVars.get("--agy-radius-micro"), "8px");

  // Applying 0px sets square corners cleanly; applying 24px scales all 5 variables
  applyGlobalCornerRadius(0);
  assert.equal(cssVars.get("--agy-radius-field"), "0px");
  assert.equal(cssVars.get("--agy-radius-card"), "0px");
  assert.equal(cssVars.get("--agy-radius-panel"), "0px");
  assert.equal(cssVars.get("--agy-radius-micro"), "0px");
  assert.equal(rootAttrs["data-agy-radius"], "0");

  applyGlobalCornerRadius(24);
  assert.equal(cssVars.get("--agy-radius-base"), "24px");
  assert.equal(cssVars.get("--agy-radius-field"), "24px");
  assert.equal(cssVars.get("--agy-radius-card"), "25px");
  assert.equal(cssVars.get("--agy-radius-panel"), "27px");
  assert.equal(cssVars.get("--agy-radius-micro"), "8px");

  // Both stylesheets declare all 5 default :root radius tokens
  for (const [name, src] of [["antigravity-parity.css", parityCss], ["style.css", styleCss]]) {
    for (const decl of [
      "--agy-radius-base: 18px;",
      "--agy-radius-field: 18px;",
      "--agy-radius-card: 19px;",
      "--agy-radius-panel: 21px;",
      "--agy-radius-micro: 8px;",
    ]) {
      assert.ok(src.includes(decl), `${name} missing default :root radius token: ${decl}`);
    }
  }

  // Zero-flash inline boot script in index.html restores mgy_ui_prefs_v1 before stylesheets paint
  assert.match(html, /localStorage\.getItem\("mgy_ui_prefs_v1"\)/);
  assert.match(html, /setProperty\("--agy-radius-panel"/);

  // Interactive action buttons & close buttons strictly follow --agy-radius-field (never hardcoded 999px / 50%); only status dots stay circular
  assert.match(parityCss, /#btn-send\.btn-action-circle[\s\S]*?border-radius:\s*var\(--agy-radius-field\);/);
  assert.match(parityCss, /\.agy-running-dots > span\s*\{[^}]*border-radius:\s*9999px;/);
  assert.match(parityCss, /\.agy-task-dot\s*\{[^}]*border-radius:\s*999px;/);
  assert.match(styleCss, /\.v233-dialog-close\s*\{[^}]*border-radius:\s*var\(--agy-radius-field\);/);
});

test("Completed task click retention (30m/0m/-1/expiry/old-conv guard), rendering without blue dot, and cross-device WS sync", async () => {
  const shellSrc = fs.readFileSync(path.join(__dirname, "js", "antigravity_shell.js"), "utf8");
  const store = new Map();
  const cssVars = new Map();
  const fetchCalls = [];
  let gatewayPrefs = { version: 1, completedTaskDismissMinutes: 30, globalCornerRadius: 18, updatedAt: 1000 };

  const tabCountEl = {
    id: "agy-tab-tasks-count",
    textContent: "",
    attrs: {},
    classes: new Set(["hidden"]),
    setAttribute(k, v) { this.attrs[k] = String(v); },
    classList: {
      toggle(c, force) {
        if (force) tabCountEl.classes.add(c);
        else tabCountEl.classes.delete(c);
      },
    },
  };
  const tabChatsBtn = {
    id: "tab-home-chats",
    appendChild: () => tabCountEl,
    setAttribute: () => {},
    classList: { toggle: () => {} },
  };
  const listEl = {
    innerHTML: "",
    __agyTreeBound: true,
    setAttribute: () => {},
  };

  const ctx = {
    window: { innerWidth: 390, addEventListener: () => {} },
    document: {
      visibilityState: "visible",
      documentElement: {
        style: { setProperty: (k, v) => cssVars.set(k, v) },
        setAttribute: () => {},
      },
      getElementById: (id) => ({
        "tab-home-chats": tabChatsBtn,
        "agy-tab-tasks-count": tabCountEl,
        "conversations-list": listEl,
      }[id] || null),
      createElement: () => tabCountEl,
      addEventListener: () => {},
      querySelectorAll: () => [],
    },
    localStorage: {
      getItem: (k) => (store.has(k) ? store.get(k) : null),
      setItem: (k, v) => store.set(k, String(v)),
    },
    fetch: async (url, init = {}) => {
      fetchCalls.push({ url, method: init.method || "GET", body: init.body ? JSON.parse(init.body) : null });
      if (url === "/gateway/ui-prefs") {
        if (init.method === "PUT") {
          const body = JSON.parse(init.body);
          gatewayPrefs = {
            ...gatewayPrefs,
            ...body,
            updatedAt: gatewayPrefs.updatedAt + 500,
          };
          return { ok: true, json: async () => gatewayPrefs };
        }
        if (init.method === "DELETE") {
          gatewayPrefs = { version: 1, completedTaskDismissMinutes: 30, globalCornerRadius: 18, updatedAt: gatewayPrefs.updatedAt + 500 };
          return { ok: true, json: async () => gatewayPrefs };
        }
        return { ok: true, json: async () => gatewayPrefs };
      }
      return { ok: false };
    },
    console,
    setTimeout,
    clearTimeout,
    setInterval: () => 1,
    clearInterval: () => {},
  };
  vm.runInNewContext(shellSrc, ctx, { filename: "web/js/antigravity_shell.js" });

  const { classifyTasksForTab } = ctx.window.AgyShellHelpers;
  const { AgyUIPrefs, AgyShell } = ctx.window;

  const baseNow = Date.parse("2026-12-03T10:00:00Z");
  const min = 60 * 1000;
  const hour = 60 * min;

  const conversations = [
    // In progress
    { id: "run-1", status: "CASCADE_RUN_STATUS_RUNNING", summary: "Running task", lastModifiedTime: new Date(baseNow - 2 * min).toISOString() },
    // Unread completed
    { id: "comp-unread", status: "CASCADE_RUN_STATUS_IDLE", summary: "Unread done", lastModifiedTime: new Date(baseNow - 5 * min).toISOString(), annotations: { lastUserViewTime: new Date(baseNow - 20 * min).toISOString() } },
    // Recently completed & viewed 10m ago (within default 30m window)
    { id: "comp-recent-read", status: "CASCADE_RUN_STATUS_IDLE", summary: "Clicked 10m ago", lastModifiedTime: new Date(baseNow - 15 * min).toISOString(), annotations: { lastUserViewTime: new Date(baseNow - 10 * min).toISOString() } },
    // Recently completed & viewed 31m ago (expired under 30m, retained under -1)
    { id: "comp-expired", status: "CASCADE_RUN_STATUS_IDLE", summary: "Clicked 31m ago", lastModifiedTime: new Date(baseNow - 40 * min).toISOString(), annotations: { lastUserViewTime: new Date(baseNow - 31 * min).toISOString() } },
    // Old conversation finished 5 days ago, opened from Projects tab 5m ago (must NOT enter Completed!)
    { id: "old-project-chat", status: "CASCADE_RUN_STATUS_IDLE", summary: "Old project chat", lastModifiedTime: new Date(baseNow - 5 * 24 * hour).toISOString(), annotations: { lastUserViewTime: new Date(baseNow - 5 * min).toISOString() } },
    // Archived recent completion (must NEVER enter Completed even under -1)
    { id: "comp-archived", status: "CASCADE_RUN_STATUS_IDLE", summary: "Archived done", lastModifiedTime: new Date(baseNow - 12 * min).toISOString(), annotations: { archived: true, lastUserViewTime: new Date(baseNow - 2 * min).toISOString() } },
  ];

  // 1. Default 30m: retains unread + recent-read (10m < 30m), excludes expired (31m), old-project-chat, and archived
  const res30 = classifyTasksForTab(conversations, { dismissMinutes: 30, nowMs: baseNow, clickedCompletedAt: { "comp-recent-read": baseNow - 10 * min } });
  assert.deepEqual(Array.from(res30.inProgress, (x) => x.id), ["run-1"]);
  assert.deepEqual(Array.from(res30.completedUnread, (x) => x.id), ["comp-unread"]);
  assert.deepEqual(Array.from(res30.completedRead, (x) => x.id), ["comp-recent-read"]);
  assert.deepEqual(Array.from(res30.completed, (x) => x.id), ["comp-unread", "comp-recent-read"]);
  assert.equal(res30.completedReadIds.has("comp-recent-read"), true);
  assert.equal(res30.completedReadIds.has("comp-unread"), false);

  // 2. 0m: immediately removes viewed completed tasks
  const res0 = classifyTasksForTab(conversations, { dismissMinutes: 0, nowMs: baseNow, clickedCompletedAt: { "comp-recent-read": baseNow - 10 * min } });
  assert.deepEqual(Array.from(res0.completed, (x) => x.id), ["comp-unread"]);
  assert.deepEqual(Array.from(res0.completedRead, (x) => x.id), []);

  // 3. -1 (never auto-dismiss): retains all non-archived recent completions (10m & 31m), still excludes old-project-chat & archived
  const resNever = classifyTasksForTab(conversations, { dismissMinutes: -1, nowMs: baseNow, clickedCompletedAt: {} });
  assert.deepEqual(Array.from(resNever.completed, (x) => x.id), ["comp-unread", "comp-recent-read", "comp-expired"]);
  assert.deepEqual(Array.from(resNever.completedRead, (x) => x.id), ["comp-recent-read", "comp-expired"]);

  // 4. Expiry boundary: once now advances past 30m after view time, comp-recent-read disappears automatically
  const resAfterExpiry = classifyTasksForTab(conversations, { dismissMinutes: 30, nowMs: baseNow + 21 * min, clickedCompletedAt: { "comp-recent-read": baseNow - 10 * min } });
  assert.deepEqual(Array.from(resAfterExpiry.completed, (x) => x.id), ["comp-unread"]);

  // 5. Render verification: read-retained item uses .is-completed-read WITHOUT .is-unread blue dot, and badges match exact counts
  const liveNow = Date.now();
  const liveItems = [
    { id: "live-run", status: "CASCADE_RUN_STATUS_RUNNING", summary: "Live run", lastModifiedTime: new Date(liveNow - 1000).toISOString() },
    { id: "live-unread", status: "CASCADE_RUN_STATUS_IDLE", summary: "Live unread", lastModifiedTime: new Date(liveNow - 2000).toISOString(), annotations: { lastUserViewTime: new Date(liveNow - 60000).toISOString() } },
    { id: "live-read", status: "CASCADE_RUN_STATUS_IDLE", summary: "Live read", lastModifiedTime: new Date(liveNow - 3000).toISOString(), annotations: { lastUserViewTime: new Date(liveNow - 1000).toISOString() } },
  ];
  AgyShell.recordCompletedTaskClick("live-read", liveNow - 1000);
  AgyShell.renderTasksList(listEl, liveItems);
  assert.match(listEl.innerHTML, /data-task-section="completed"[\s\S]*?agy-task-section-count">2<\/span>/);
  assert.equal(tabCountEl.textContent, "3"); // 1 inProgress + 2 completed
  assert.match(listEl.innerHTML, /class="agy-task-item is-completed-read" data-agy-conv-id="live-read"[^>]*data-task-kind="completed" data-completed-read="1"[\s\S]*?<span class="agy-task-dot is-read"/);
  assert.doesNotMatch(listEl.innerHTML, /data-agy-conv-id="live-read"[\s\S]*?agy-task-dot is-unread/);
  assert.match(listEl.innerHTML, /data-agy-conv-id="live-unread"[^>]*data-completed-read="0"[\s\S]*?<span class="agy-task-dot is-unread"/);

  // 6. Cross-device update (PUT), WS frame sync (GET), and reset (DELETE)
  assert.equal(AgyUIPrefs.get().sendMessageShortcut, "enter");
  assert.equal(AgyUIPrefs.normalizeSendMessageShortcut(" modenter "), "modEnter");
  assert.equal(AgyUIPrefs.normalizeSendMessageShortcut("invalid"), "enter");

  await AgyUIPrefs.update({ globalCornerRadius: 24 }, { debounceMs: 0 });
  assert.equal(AgyUIPrefs.get().globalCornerRadius, 24);
  assert.equal(cssVars.get("--agy-radius-panel"), "27px");
  assert.equal(fetchCalls[fetchCalls.length - 1].method, "PUT");
  assert.deepEqual(fetchCalls[fetchCalls.length - 1].body, { globalCornerRadius: 24 });

  // Simulate another client (PC native General -> Send message setting) updating gateway prefs + broadcasting WS frame
  gatewayPrefs = { version: 1, completedTaskDismissMinutes: 60, globalCornerRadius: 12, sendMessageShortcut: "modEnter", updatedAt: 999999999 };
  const triggered = AgyUIPrefs.handleEventsFrame({ type: "beat", uiPrefsUpdatedAt: 999999999 });
  assert.equal(triggered, true);
  await new Promise((r) => setTimeout(r, 15));
  assert.equal(AgyUIPrefs.get().completedTaskDismissMinutes, 60);
  assert.equal(AgyUIPrefs.get().globalCornerRadius, 12);
  assert.equal(AgyUIPrefs.get().sendMessageShortcut, "modEnter");
  assert.equal(cssVars.get("--agy-radius-card"), "13px");

  await AgyUIPrefs.resetToDefaults();
  assert.equal(AgyUIPrefs.get().completedTaskDismissMinutes, 30);
  assert.equal(AgyUIPrefs.get().globalCornerRadius, 18);
  assert.equal(AgyUIPrefs.get().sendMessageShortcut, "enter");
  assert.equal(fetchCalls[fetchCalls.length - 1].method, "DELETE");
});

test("AnGe-Gravity settings card DOM, 4-language i18n, zero emoji/duplicate IDs, and WS/SW sync guardrails", () => {
  const html = fs.readFileSync(path.join(__dirname, "index.html"), "utf8");
  const navSrc = fs.readFileSync(path.join(__dirname, "js", "nav.js"), "utf8");
  const i18nSrc = fs.readFileSync(path.join(__dirname, "js", "i18n.js"), "utf8");
  const i18nMod = { exports: {} };
  vm.runInNewContext(i18nSrc, { module: i18nMod, exports: i18nMod.exports, console }, { filename: "web/js/i18n.js" });
  const i18n = i18nMod.exports;

  // Settings section nodes exist with unique IDs and all 8 dismiss options + 3 radius presets + stepper + preview
  for (const id of [
    "settings-ange-gravity-section",
    "settings-completed-dismiss-select",
    "btn-settings-radius-reset",
    "settings-radius-presets",
    "btn-settings-radius-dec",
    "input-settings-radius",
    "btn-settings-radius-inc",
    "settings-radius-derived",
  ]) {
    assert.match(html, new RegExp(`\\bid="${id}"`), `index.html missing AnGe-Gravity settings node #${id}`);
  }
  const sectionMatch = html.match(/id="settings-ange-gravity-section"[\s\S]*?<!-- 外观与主题 -->/);
  assert.ok(sectionMatch, "AnGe-Gravity settings section should sit cleanly above 外观与主题");
  const sectionHtml = sectionMatch[0];
  for (const val of ["0", "5", "15", "30", "60", "120", "1440", "-1"]) {
    assert.match(sectionHtml, new RegExp(`<option value="${val}"`), `dismiss select missing option value="${val}"`);
  }
  for (const r of ["12", "18", "24"]) {
    assert.match(sectionHtml, new RegExp(`data-radius-preset="${r}"`), `radius presets missing ${r}px button`);
  }
  assert.match(sectionHtml, /agy-radius-preview-panel[\s\S]*?agy-radius-preview-card[\s\S]*?agy-radius-preview-btn/);
  assert.doesNotMatch(sectionHtml, /[\u{1F300}-\u{1FAFF}\u{2600}-\u{27BF}]/u, "AnGe-Gravity settings section must contain zero emoji");

  // /gateway/events WebSocket handler hooks AgyUIPrefs.handleEventsFrame
  assert.match(navSrc, /AgyUIPrefs\.handleEventsFrame\(frame\)/);

  // 4-language coverage spot check for AnGe-Gravity settings copy
  for (const [key, en, zhHant, ja] of [
    ["已完成任务点击后消失时间", "Completed task dismiss delay", "已完成任務點擊後消失時間", "完了タスクの自動非表示までの時間"],
    ["立即消失", "Immediately", "立即消失", "すぐに非表示"],
    ["30 分钟（默认）", "30 min (Default)", "30 分鐘（預設）", "30 分（デフォルト）"],
    ["不自动消失", "Never auto-dismiss", "不自動消失", "自動で消さない"],
    ["全局圆角", "Global Corner Radius", "全域圓角", "全体の角丸"],
    ["紧凑 12px", "Compact 12px", "緊湊 12px", "コンパクト 12px"],
    ["标准 18px", "Standard 18px", "標準 18px", "標準 18px"],
    ["大圆角 24px", "Large 24px", "大圓角 24px", "大きめ 24px"],
    ["恢复默认", "Reset Defaults", "恢復預設", "初期設定に戻す"],
  ]) {
    assert.equal(i18n.dictEn[key], en, `dictEn missing/mismatch for ${key}`);
    assert.equal(i18n.dictZhHant[key], zhHant, `dictZhHant missing/mismatch for ${key}`);
    assert.equal(i18n.dictJa[key], ja, `dictJa missing/mismatch for ${key}`);
  }

  // Synced native sendMessageShortcut ("enter" | "modEnter") composer & expanded composer guardrails
  const initSrc = fs.readFileSync(path.join(__dirname, "js", "init.js"), "utf8");
  const phase3Src = fs.readFileSync(path.join(__dirname, "js", "phase3.js"), "utf8");
  assert.match(initSrc, /syncComposerEnterKeyHint\s*=\s*\(sendMessageShortcut\)/);
  assert.match(initSrc, /setAttribute\("enterkeyhint",\s*hint\)/);
  assert.match(initSrc, /window\.Phase3\?\.mentionOpen/);
  assert.match(initSrc, /sendShortcut === "modEnter"/);
  assert.match(phase3Src, /expInput\.addEventListener\("keydown"[\s\S]*?sendShortcut === "modEnter"[\s\S]*?e\.metaKey \|\| e\.ctrlKey/);
});

test("Tasks tab sorts in-progress strictly by lastUserInputTime desc and completed strictly by completedTime desc", () => {
  const shellSrc = fs.readFileSync(path.join(__dirname, "js", "antigravity_shell.js"), "utf8");
  const ctx = {
    window: { innerWidth: 390, addEventListener: () => {} },
    document: {
      documentElement: { style: { setProperty: () => {} }, setAttribute: () => {} },
      getElementById: () => null,
      addEventListener: () => {},
      querySelectorAll: () => [],
    },
    localStorage: { getItem: () => null, setItem: () => {} },
    console,
  };
  vm.runInNewContext(shellSrc, ctx, { filename: "web/js/antigravity_shell.js" });
  const { classifyTasksForTab } = ctx.window.AgyShellHelpers;

  const baseNow = Date.parse("2026-12-03T12:00:00Z");
  const iso = (minAgo) => new Date(baseNow - minAgo * 60000).toISOString();

  const conversations = [
    // In-progress: run-newest-submit submitted 1m ago (older lastModifiedTime than run-streaming-older!)
    { id: "run-newest-submit", status: "CASCADE_RUN_STATUS_RUNNING", lastUserInputTime: iso(1), createdTime: iso(30), lastModifiedTime: iso(3) },
    // Submitted 10m ago, actively streaming so lastModifiedTime is 0m ago -> must rank BELOW run-newest-submit
    { id: "run-streaming-older", status: "CASCADE_RUN_STATUS_RUNNING", lastUserInputTime: iso(10), createdTime: iso(20), lastModifiedTime: iso(0) },
    // Waiting-for-user submitted 5m ago -> sorts strictly between 1m and 10m by lastUserInputTime
    { id: "wait-mid-submit", status: "CASCADE_RUN_STATUS_WAITING_FOR_USER", lastUserInputTime: iso(5), createdTime: iso(25), lastModifiedTime: iso(2) },
    // Fallback to createdTime when lastUserInputTime absent (submitted/created 7m ago)
    { id: "run-created-fallback", status: "CASCADE_RUN_STATUS_RUNNING", createdTime: iso(7), lastModifiedTime: iso(1) },
    // Tie-break on same lastUserInputTime (15m): newer lastModifiedTime wins, then id asc
    { id: "run-tie-b", status: "CASCADE_RUN_STATUS_RUNNING", lastUserInputTime: iso(15), lastModifiedTime: iso(4) },
    { id: "run-tie-a", status: "CASCADE_RUN_STATUS_RUNNING", lastUserInputTime: iso(15), lastModifiedTime: iso(4) },
    { id: "run-tie-newer-mod", status: "CASCADE_RUN_STATUS_RUNNING", lastUserInputTime: iso(15), lastModifiedTime: iso(2) },

    // Completed: comp-renamed-old completed 40m ago, renamed 1m ago (lastModifiedTime=1m) -> must rank BELOW comp-finished-recent!
    { id: "comp-renamed-old", status: "CASCADE_RUN_STATUS_IDLE", completedTime: iso(40), lastModifiedTime: iso(1), annotations: { lastUserViewTime: iso(50) } },
    // Completed 5m ago
    { id: "comp-finished-recent", status: "CASCADE_RUN_STATUS_IDLE", completedTime: iso(5), lastModifiedTime: iso(5), annotations: { lastUserViewTime: iso(50) } },
    // Completed 20m ago (no completedTime -> falls back to lastModifiedTime 20m)
    { id: "comp-fallback-mod", status: "CASCADE_RUN_STATUS_IDLE", lastModifiedTime: iso(20), annotations: { lastUserViewTime: iso(50) } },
    // Tie-break same completedTime (30m) -> stable id asc
    { id: "comp-tie-b", status: "CASCADE_RUN_STATUS_IDLE", completedTime: iso(30), lastModifiedTime: iso(30), annotations: { lastUserViewTime: iso(50) } },
    { id: "comp-tie-a", status: "CASCADE_RUN_STATUS_IDLE", completedTime: iso(30), lastModifiedTime: iso(30), annotations: { lastUserViewTime: iso(50) } },
  ];

  const classified = classifyTasksForTab(conversations, { dismissMinutes: 30, nowMs: baseNow });
  assert.deepEqual(Array.from(classified.inProgress, (x) => x.id), [
    "run-newest-submit",
    "wait-mid-submit",
    "run-created-fallback",
    "run-streaming-older",
    "run-tie-newer-mod",
    "run-tie-a",
    "run-tie-b",
  ]);
  assert.deepEqual(Array.from(classified.completed, (x) => x.id), [
    "comp-finished-recent",
    "comp-fallback-mod",
    "comp-tie-a",
    "comp-tie-b",
    "comp-renamed-old",
  ]);
});

test("Project tree renders blue pulse dot before running rows and .is-project-running on headers including collapsed and truncated (>3) groups", () => {
  const shellSrc = fs.readFileSync(path.join(__dirname, "js", "antigravity_shell.js"), "utf8");
  const parityCss = fs.readFileSync(path.join(__dirname, "antigravity-parity.css"), "utf8");

  const collapsedKey = "/users/demo/code/collapsedproj";
  const store = new Map([
    ["agy_collapsed_projects", JSON.stringify([collapsedKey])],
  ]);
  const listEl = { innerHTML: "", __agyTreeBound: true, setAttribute: () => {} };

  const ctx = {
    window: { innerWidth: 390, addEventListener: () => {} },
    document: {
      documentElement: { style: { setProperty: () => {} }, setAttribute: () => {} },
      getElementById: (id) => (id === "conversations-list" ? listEl : null),
      addEventListener: () => {},
      querySelectorAll: () => [],
    },
    localStorage: {
      getItem: (k) => (store.has(k) ? store.get(k) : null),
      setItem: (k, v) => store.set(k, String(v)),
    },
    console,
    setInterval: () => 0,
    clearInterval: () => {},
  };
  vm.runInNewContext(shellSrc, ctx, { filename: "web/js/antigravity_shell.js" });

  const { buildProjectTree } = ctx.window.AgyShellHelpers;
  const { renderProjectTreeList } = ctx.window.AgyShell;

  const items = [
    // Project 1 (expanded, visible running task at index 0)
    { id: "p1-run", summary: "Active Build", status: "CASCADE_RUN_STATUS_RUNNING", workspaceName: "AlphaProj", workspaceUris: ["file:///Users/demo/Code/AlphaProj"], lastModifiedTime: "2026-12-03T12:00:00Z" },
    { id: "p1-idle", summary: "Done Chat", status: "CASCADE_RUN_STATUS_IDLE", workspaceName: "AlphaProj", workspaceUris: ["file:///Users/demo/Code/AlphaProj"], lastModifiedTime: "2026-12-03T11:00:00Z" },
    // Project 2 (collapsed, contains a running task)
    { id: "p2-run", summary: "Hidden Running", status: "CASCADE_RUN_STATUS_RUNNING", workspaceName: "CollapsedProj", workspaceUris: ["file:///Users/demo/Code/CollapsedProj"], lastModifiedTime: "2026-12-03T11:50:00Z" },
    // Project 3 (expanded, 4 items where running task is item #4 beyond the 3-item default preview limit)
    { id: "p3-i1", summary: "Idle 1", status: "CASCADE_RUN_STATUS_IDLE", workspaceName: "TruncatedProj", workspaceUris: ["file:///Users/demo/Code/TruncatedProj"], lastModifiedTime: "2026-12-03T11:45:00Z" },
    { id: "p3-i2", summary: "Idle 2", status: "CASCADE_RUN_STATUS_IDLE", workspaceName: "TruncatedProj", workspaceUris: ["file:///Users/demo/Code/TruncatedProj"], lastModifiedTime: "2026-12-03T11:44:00Z" },
    { id: "p3-i3", summary: "Idle 3", status: "CASCADE_RUN_STATUS_IDLE", workspaceName: "TruncatedProj", workspaceUris: ["file:///Users/demo/Code/TruncatedProj"], lastModifiedTime: "2026-12-03T11:43:00Z" },
    { id: "p3-i4-run", summary: "Fourth Running", status: "CASCADE_RUN_STATUS_RUNNING", workspaceName: "TruncatedProj", workspaceUris: ["file:///Users/demo/Code/TruncatedProj"], lastModifiedTime: "2026-12-03T11:40:00Z" },
    // Project 4 (purely idle, no running tasks)
    { id: "p4-idle", summary: "Quiet Task", status: "CASCADE_RUN_STATUS_IDLE", workspaceName: "QuietProj", workspaceUris: ["file:///Users/demo/Code/QuietProj"], lastModifiedTime: "2026-12-03T10:00:00Z" },
  ];

  const tree = buildProjectTree(items, []);
  const byName = new Map(tree.map((g) => [g.name, g]));
  assert.equal(byName.get("AlphaProj").hasRunning, true);
  assert.equal(byName.get("CollapsedProj").hasRunning, true);
  assert.equal(byName.get("TruncatedProj").hasRunning, true);
  assert.equal(byName.get("QuietProj").hasRunning, false);

  renderProjectTreeList(listEl, items);
  const html = listEl.innerHTML;

  // 1. AlphaProj: header row + icon wrap have .is-project-running, running row has .agy-running-dot-pulse BEFORE title and keeps 2x2 spinner
  assert.match(html, /<div class="agy-proj-group is-project-running" data-proj-key="\/users\/demo\/code\/alphaproj">[\s\S]*?<div class="agy-proj-row is-project-running"[\s\S]*?<span class="agy-proj-icon-wrap is-project-running"/);
  assert.match(html, /data-agy-conv-id="p1-run"[\s\S]*?<span class="agy-tree-item-lead" aria-hidden="true"><span class="agy-running-dot-pulse" aria-hidden="true"><\/span><\/span>\s*<span class="agy-tree-item-title"[^>]*>Active Build<\/span>[\s\S]*?class="agy-running-dots"/);
  assert.match(html, /data-agy-conv-id="p1-idle"[\s\S]*?<span class="agy-tree-item-lead" aria-hidden="true">/);

  // 2. CollapsedProj: collapsed AND .is-project-running still applied to header row & icon wrap
  assert.match(html, /<div class="agy-proj-group is-collapsed is-project-running" data-proj-key="\/users\/demo\/code\/collapsedproj">[\s\S]*?<div class="agy-proj-row is-project-running"[\s\S]*?<span class="agy-proj-icon-wrap is-project-running"/);

  // 3. TruncatedProj: running task is item #4 (truncated from preview), yet header STILL carries .is-project-running
  assert.match(html, /<div class="agy-proj-group is-project-running" data-proj-key="\/users\/demo\/code\/truncatedproj">[\s\S]*?<div class="agy-proj-row is-project-running"[\s\S]*?<span class="agy-proj-icon-wrap is-project-running"/);
  assert.doesNotMatch(html, /data-agy-conv-id="p3-i4-run"/);

  // 4. QuietProj: no .is-project-running class and no .agy-running-dot-pulse inside its block
  const quietBlock = html.slice(html.indexOf('data-proj-key="/users/demo/code/quietproj"'));
  assert.doesNotMatch(quietBlock, /is-project-running/);
  assert.doesNotMatch(quietBlock, /agy-running-dot-pulse/);

  // 5. CSS animation & reduced-motion guardrails (Unified Swiss Editorial Deep Teal)
  assert.match(parityCss, /--agy-running-blue:\s*#0f766e;/i);
  assert.match(parityCss, /--agy-running-blue:\s*#2dd4bf;/i);
  assert.match(parityCss, /@keyframes agy-blue-ripple\s*\{/);
  assert.match(parityCss, /@keyframes agy-folder-blue-pulse\s*\{/);
  assert.match(parityCss, /@media \(prefers-reduced-motion: reduce\)[\s\S]*?\.agy-running-dot-pulse::after[\s\S]*?\.agy-proj-icon-wrap\.is-project-running \.agy-proj-folder-ico/);
});

test("Site-wide zero hardcoded border-radius guardrail enforces 100% --agy-radius-* token coverage across CSS, HTML, and JS", () => {
  const stripComments = (src) => src.replace(/\/\*[\s\S]*?\*\//g, (m) => m.replace(/[^\n]/g, " "));
  const isAllowedRadiusValue = (rawVal, allowAdminAlias = false) => {
    const val = rawVal.replace(/\s*!important$/i, "").trim();
    if (/var\(--agy-radius-(micro|field|card|panel|base)\)/.test(val)) return true;
    if (allowAdminAlias && /^var\(--radius-(sm|md|lg)\)$/.test(val)) return true;
    if (/^(0(px)?|50%|100%|999px|9999px|inherit|initial|unset)(\s+(0(px)?|50%|100%|999px|9999px))*$/.test(val)) return true;
    return false;
  };

  const violations = [];
  for (const [file, allowAdminAlias] of [
    ["antigravity-parity.css", false],
    ["style.css", false],
    ["admin.css", true],
    ["index.html", false],
    ["admin.html", false],
  ]) {
    const clean = stripComments(fs.readFileSync(path.join(__dirname, file), "utf8"));
    const lines = clean.split("\n");
    lines.forEach((line, idx) => {
      for (const m of line.matchAll(/border-(?:[a-z-]+-)?radius\s*:\s*([^;{}'"]+)/gi)) {
        if (!isAllowedRadiusValue(m[1], allowAdminAlias)) {
          violations.push(`${file}:${idx + 1} -> ${m[1].trim()}`);
        }
      }
    });
  }

  for (const jf of fs.readdirSync(path.join(__dirname, "js")).filter((f) => f.endsWith(".js"))) {
    const clean = stripComments(fs.readFileSync(path.join(__dirname, "js", jf), "utf8"));
    const lines = clean.split("\n");
    lines.forEach((line, idx) => {
      for (const m of line.matchAll(/border-(?:[a-z-]+-)?radius\s*:\s*([^;{}'"]+)/gi)) {
        if (!isAllowedRadiusValue(m[1], false)) {
          violations.push(`js/${jf}:${idx + 1} -> ${m[1].trim()}`);
        }
      }
    });
  }

  assert.deepEqual(
    violations,
    [],
    `expected 0 hardcoded border-radius leaks across web/ CSS, HTML & JS, found: ${violations.join(", ")}`
  );
});

test("AgyCustomSelect upgrades static & dynamic <select> elements, syncs options/values/visibility, and Onyx CSS styles all bare form controls", () => {
  const shellSrc = fs.readFileSync(path.join(__dirname, "js", "antigravity_shell.js"), "utf8");
  const parityCss = fs.readFileSync(path.join(__dirname, "antigravity-parity.css"), "utf8");
  const html = fs.readFileSync(path.join(__dirname, "index.html"), "utf8");

  // Minimal DOM sandbox with parentNode/insertBefore/options/events/MutationObserver
  const docListeners = {};
  const observerInstances = [];

  const makeEl = (tagName, id = "") => {
    const classes = new Set();
    const attrs = {};
    const listeners = {};
    const children = [];
    const el = {
      nodeType: 1,
      tagName: tagName.toUpperCase(),
      id,
      type: "",
      disabled: false,
      hidden: false,
      isConnected: true,
      parentNode: null,
      style: {},
      children,
      _value: "",
      _textContent: "",
      _innerHTML: "",
      get className() {
        return Array.from(classes).join(" ");
      },
      set className(v) {
        classes.clear();
        String(v || "").split(/\s+/).filter(Boolean).forEach((c) => classes.add(c));
      },
      classList: {
        add: (...cs) => cs.forEach((c) => classes.add(c)),
        remove: (...cs) => cs.forEach((c) => classes.delete(c)),
        toggle: (c, force) => {
          if (force === undefined) {
            if (classes.has(c)) classes.delete(c);
            else classes.add(c);
          } else if (force) classes.add(c);
          else classes.delete(c);
        },
        contains: (c) => classes.has(c),
      },
      setAttribute: (k, v) => { attrs[k] = String(v); },
      getAttribute: (k) => (k in attrs ? attrs[k] : null),
      hasAttribute: (k) => k in attrs,
      removeAttribute: (k) => { delete attrs[k]; },
      addEventListener: (ev, fn) => {
        if (!listeners[ev]) listeners[ev] = [];
        listeners[ev].push(fn);
      },
      dispatchEvent: (ev) => {
        const list = listeners[ev.type] || [];
        list.forEach((fn) => fn(ev));
        return true;
      },
      appendChild(child) {
        child.parentNode = el;
        children.push(child);
        return child;
      },
      insertBefore(newNode, refNode) {
        newNode.parentNode = el;
        const idx = refNode ? children.indexOf(refNode) : -1;
        if (idx >= 0) children.splice(idx, 0, newNode);
        else children.push(newNode);
        return newNode;
      },
      removeChild(child) {
        const idx = children.indexOf(child);
        if (idx >= 0) children.splice(idx, 1);
        child.parentNode = null;
        return child;
      },
      get nextSibling() {
        if (!el.parentNode) return null;
        const idx = el.parentNode.children.indexOf(el);
        return idx >= 0 && idx + 1 < el.parentNode.children.length ? el.parentNode.children[idx + 1] : null;
      },
      get textContent() { return this._textContent; },
      set textContent(v) { this._textContent = String(v); },
      get innerHTML() { return this._innerHTML; },
      set innerHTML(v) {
        this._innerHTML = String(v);
        children.length = 0;
        // Parse rendered option buttons for popover interaction testing
        for (const m of this._innerHTML.matchAll(/<button[^>]*class="([^"]*agy-select-option[^"]*)"[^>]*data-opt-value="([^"]*)"([^>]*)>([\s\S]*?)<\/button>/g)) {
          const btn = makeEl("button");
          m[1].split(/\s+/).filter(Boolean).forEach((c) => btn.classList.add(c));
          btn.setAttribute("data-opt-value", m[2]);
          btn.disabled = /\bdisabled\b/.test(m[3]);
          btn._innerHTML = m[4];
          el.appendChild(btn);
        }
      },
      querySelectorAll(sel) {
        const out = [];
        const walk = (node) => {
          for (const c of node.children || []) {
            if (sel === "select" && c.tagName === "SELECT") out.push(c);
            else if (sel === "option" && c.tagName === "OPTION") out.push(c);
            else if (sel === ".agy-select-option" && c.classList.contains("agy-select-option")) out.push(c);
            else if (sel === ".agy-select-option:not([disabled])" && c.classList.contains("agy-select-option") && !c.disabled) out.push(c);
            walk(c);
          }
        };
        walk(el);
        return out;
      },
      contains(target) {
        if (target === el) return true;
        return (el.children || []).some((c) => c.contains?.(target));
      },
      getBoundingClientRect: () => ({ left: 200, right: 360, top: 120, bottom: 152, width: 160, height: 32 }),
      focus: () => {},
    };
    if (el.tagName === "SELECT") {
      Object.defineProperty(el, "options", { get: () => el.children.filter((c) => c.tagName === "OPTION") });
      Object.defineProperty(el, "value", {
        get() { return el._value; },
        set(v) { el._value = String(v); },
      });
    }
    return el;
  };

  class MockMutationObserver {
    constructor(cb) {
      this.cb = cb;
      this.target = null;
      observerInstances.push(this);
    }
    observe(target) { this.target = target; }
    disconnect() { this.disconnected = true; }
    trigger(records) { this.cb(records); }
  }

  const body = makeEl("body");
  const hostRow = makeEl("div");
  const select = makeEl("select", "settings-completed-dismiss-select");
  select.classList.add("settings-select");
  select.setAttribute("aria-label", "已完成任务点击后消失时间");
  const opt0 = makeEl("option"); opt0.value = "0"; opt0.textContent = "立即消失";
  const opt30 = makeEl("option"); opt30.value = "30"; opt30.textContent = "30 分钟（默认）";
  const opt60 = makeEl("option"); opt60.value = "60"; opt60.textContent = "1 小时";
  select.appendChild(opt0);
  select.appendChild(opt30);
  select.appendChild(opt60);
  select.value = "30";
  hostRow.appendChild(select);
  body.appendChild(hostRow);

  const ctx = {
    window: { innerWidth: 390, innerHeight: 844, addEventListener: () => {} },
    document: {
      body,
      documentElement: { style: { setProperty: () => {} }, setAttribute: () => {} },
      getElementById: (id) => body.children.find((c) => c.id === id) || null,
      createElement: (tag) => makeEl(tag),
      querySelectorAll: (sel) => body.querySelectorAll(sel),
      addEventListener: (ev, fn) => {
        if (!docListeners[ev]) docListeners[ev] = [];
        docListeners[ev].push(fn);
      },
    },
    MutationObserver: MockMutationObserver,
    localStorage: { getItem: () => null, setItem: () => {} },
    console,
  };
  vm.runInNewContext(shellSrc, ctx, { filename: "web/js/antigravity_shell.js" });

  const AgyCustomSelect = ctx.window.AgyCustomSelect;
  assert.ok(AgyCustomSelect, "expected window.AgyCustomSelect exported");

  // 1. init() upgrades existing <select> -> visually hides native <select> and inserts Onyx trigger sibling
  AgyCustomSelect.init();
  assert.equal(select.classList.contains("agy-select-native"), true);
  assert.equal(select.getAttribute("data-agy-select-upgraded"), "1");
  const trigger = AgyCustomSelect.getTrigger(select);
  assert.ok(trigger, "expected custom trigger created for select");
  assert.equal(trigger.getAttribute("data-agy-select-for"), "settings-completed-dismiss-select");
  assert.equal(trigger.children[0].textContent, "30 分钟（默认）");
  assert.match(trigger.children[1].innerHTML, /agy-select-chevron-svg/);

  // 2. Dynamic option append + value sync updates trigger label immediately
  const optNever = makeEl("option"); optNever.value = "-1"; optNever.textContent = "不自动消失";
  select.appendChild(optNever);
  select.value = "-1";
  AgyCustomSelect.sync(select);
  assert.equal(trigger.children[0].textContent, "不自动消失");

  // 3. Mirror .hidden & .disabled on trigger (compatible with #p4-bv-tabs / #p3-auto-logs-file)
  select.classList.add("hidden");
  AgyCustomSelect.sync(select);
  assert.equal(trigger.classList.contains("hidden"), true);
  select.classList.remove("hidden");
  AgyCustomSelect.sync(select);
  assert.equal(trigger.classList.contains("hidden"), false);

  // 4. Open popover -> renders options with 1.6px check SVG on selected item, clicking option updates value & dispatches change
  const changeEvents = [];
  select.addEventListener("change", () => changeEvents.push(select.value));
  const pop = AgyCustomSelect.open(select);
  assert.ok(pop && !pop.classList.contains("hidden"));
  assert.equal(AgyCustomSelect.isOpen(), true);
  assert.match(pop.innerHTML, /data-opt-value="-1"[\s\S]*?stroke-width="1\.6"/);
  const opt60Btn = pop.querySelectorAll(".agy-select-option").find((b) => b.getAttribute("data-opt-value") === "60");
  assert.ok(opt60Btn);
  opt60Btn.dispatchEvent({ type: "click", stopPropagation: () => {} });
  assert.equal(select.value, "60");
  assert.deepEqual(changeEvents, ["60"]);
  assert.equal(trigger.children[0].textContent, "1 小时");
  assert.equal(AgyCustomSelect.isOpen(), false);

  // 5. Escape closes an open popover
  AgyCustomSelect.open(select);
  assert.equal(AgyCustomSelect.isOpen(), true);
  (docListeners.keydown || []).forEach((fn) => fn({ key: "Escape", preventDefault: () => {} }));
  assert.equal(AgyCustomSelect.isOpen(), false);

  // 6. Dynamically inserted <select> via root MutationObserver is automatically upgraded
  const dynWrap = makeEl("div");
  const dynSelect = makeEl("select", "p3-create-auto-model");
  dynSelect.classList.add("p3-input");
  const mOpt = makeEl("option"); mOpt.value = "m1"; mOpt.textContent = "Gemini 4 Neon";
  dynSelect.appendChild(mOpt);
  dynSelect.value = "m1";
  dynWrap.appendChild(dynSelect);
  body.appendChild(dynWrap);
  const rootObs = observerInstances.find((o) => o.target === body);
  assert.ok(rootObs, "expected root MutationObserver observing document.body");
  rootObs.trigger([{ addedNodes: [dynWrap], removedNodes: [] }]);
  const dynTrigger = AgyCustomSelect.getTrigger(dynSelect);
  assert.ok(dynTrigger, "expected dynamically inserted select auto-upgraded");
  assert.equal(dynTrigger.classList.contains("agy-select-trigger--block"), true);
  assert.equal(dynTrigger.children[0].textContent, "Gemini 4 Neon");

  // 7. Static CSS & HTML checks for Onyx bare form controls (checkbox, radio, range, number spin-button)
  assert.match(parityCss, /input\[type="checkbox"\]:not\(\.ios-switch-input\)\s*\{[^}]*appearance:\s*none;[^}]*border-radius:\s*var\(--agy-radius-micro\);/);
  assert.match(parityCss, /input\[type="radio"\]\s*\{[^}]*appearance:\s*none;[^}]*border-radius:\s*9999px;/);
  assert.match(parityCss, /input\[type="range"\]\s*\{[^}]*appearance:\s*none;/);
  assert.match(parityCss, /input\[type="number"\]::-webkit-inner-spin-button/);
  assert.match(html, /id="settings-language-select" class="settings-select"/);
  assert.match(html, /id="settings-font-size-scale" class="settings-select"/);
});

test("iOS standalone PWA header crispness, collapsed running-tasks header without quick stop, and full-width mobile model picker with down chevron", () => {
  const html = fs.readFileSync(path.join(__dirname, "index.html"), "utf8");
  const parityCss = fs.readFileSync(path.join(__dirname, "antigravity-parity.css"), "utf8");
  const chatJs = fs.readFileSync(path.join(__dirname, "js", "chat.js"), "utf8");
  const modelsJs = fs.readFileSync(path.join(__dirname, "js", "models.js"), "utf8");

  // 1. iOS standalone PWA detection & sticky opaque header clearance
  assert.match(html, /data-ios-standalone/);
  assert.match(parityCss, /html\[data-ios-standalone="1"\]\s+#agy-chat-header\.agy-chat-header\s*\{[^}]*position:\s*sticky;[^}]*top:\s*0;[^}]*padding-top:\s*calc\(var\(--safe-top\)\s*\+\s*12px\);/);

  // 2. Collapsed running-tasks header must NOT contain a dangerous quick stop button
  assert.doesNotMatch(html, /id="tasks-header-quick-stop"/);
  assert.doesNotMatch(chatJs, /quickStopEl\.innerHTML\s*=\s*`[\s\S]*?data-action="stop-task"/);

  // 3. Mobile model picker spans full width with 12px side margin and uses downward chevron for inline thinking effort
  assert.match(modelsJs, /Math\.max\(240,\s*window\.innerWidth\s*-\s*hMargin\s*\*\s*2\)/);
  assert.match(modelsJs, /const leftX = isWideCascade\s*\?[^:]+:\s*hMargin;/);
  assert.match(modelsJs, /class="agy-mp-chevron\$\{(?:isHovered|isExpanded) \? " is-expanded" : ""\}"/);
  assert.match(parityCss, /\.agy-mp-chevron\.is-expanded\s*\{[^}]*transform:\s*rotate\(180deg\);/);
  assert.match(modelsJs, /tr\("思考程度"\)/);
});

test("mobile tasks right-icon vertical alignment, single-tap navigation (no touch double-tap hover trap), no header tray blue dot, and non-renewing completed task dismissal", () => {
  const html = fs.readFileSync(path.join(__dirname, "index.html"), "utf8");
  const parityCss = fs.readFileSync(path.join(__dirname, "antigravity-parity.css"), "utf8");
  const shellSrc = fs.readFileSync(path.join(__dirname, "js", "antigravity_shell.js"), "utf8");

  // 1. Task item right icons (.agy-running-dots and .agy-tree-item-menu) must share vertical center alignment
  assert.match(parityCss, /\.agy-task-item\s+\.agy-tree-item-menu\s*\{[^}]*margin-top:\s*0;[^}]*align-self:\s*center;/);

  // 2. No unguarded :hover rules revealing/hiding child elements on touch devices (causes iOS Safari double-tap-to-open)
  assert.doesNotMatch(parityCss, /^\.agy-task-item:hover\s+\.agy-tree-item-menu/m);
  assert.doesNotMatch(parityCss, /^\.agy-tree-item:hover\s+\.agy-tree-item-menu/m);
  assert.doesNotMatch(parityCss, /^\.agy-tree-item:hover\s+\.agy-tree-item-time/m);
  assert.doesNotMatch(parityCss, /^\.agy-proj-row:hover\s+\.agy-proj-actions/m);
  assert.match(parityCss, /@media\s*\(hover:\s*hover\)\s+and\s+\(pointer:\s*fine\)\s*\{\s*\.agy-task-item:hover\s+\.agy-tree-item-menu\s*\{\s*display:\s*inline-flex;\s*\}\s*\}/);
  assert.match(parityCss, /@media\s*\(hover:\s*hover\)\s+and\s+\(pointer:\s*fine\)\s*\{\s*\.agy-tree-item:hover\s+\.agy-tree-item-menu\s*\{\s*display:\s*inline-flex;\s*\}\s*\.agy-tree-item:hover\s+\.agy-tree-item-time\s*\{\s*display:\s*none;\s*\}\s*\}/);

  // 3. Mobile chat top-right header tray toggle must NOT contain blue attention dot
  assert.doesNotMatch(html, /id="agy-header-tray-dot"/);
  assert.doesNotMatch(parityCss, /\.agy-tray-dot\b/);

  // 4. Completed task dismissal uses locked first-viewed anchor (never extends on repeat clicks & never resurrects old history)
  const store = new Map();
  const ctx = {
    window: {},
    document: { documentElement: { style: { setProperty() {} }, setAttribute() {} } },
    localStorage: {
      getItem: (k) => (store.has(k) ? store.get(k) : null),
      setItem: (k, v) => store.set(k, String(v)),
      removeItem: (k) => store.delete(k),
    },
    console,
  };
  ctx.window = ctx;
  vm.runInNewContext(shellSrc, ctx, { filename: "web/js/antigravity_shell.js" });
  const shell = ctx.AgyShellHelpers;

  const now = Date.parse("2026-12-03T18:45:00Z");
  const iso = (minAgo) => new Date(now - minAgo * 60000).toISOString();

  // Case A: completed 45m ago, first viewed 35m ago (gateway locked), re-opened 5m ago -> MUST be dismissed (>30m since first view!)
  const reOpened = {
    id: "c-reopened",
    status: "CASCADE_RUN_STATUS_IDLE",
    completedTime: iso(45),
    lastModifiedTime: iso(45),
    completedFirstViewedTime: iso(35),
    annotations: { lastUserViewTime: iso(5) },
  };
  // Case B: completed 7h ago, re-opened 10m ago with no first-viewed anchor (cold-start old history) -> MUST NOT resurrect
  const oldHistory = {
    id: "c-old-history",
    status: "CASCADE_RUN_STATUS_IDLE",
    completedTime: iso(420),
    lastModifiedTime: iso(420),
    annotations: { lastUserViewTime: iso(10) },
  };
  // Case C: completed 20m ago, first viewed 12m ago, re-opened 2m ago -> still within 30m of first view -> retained
  const withinWindow = {
    id: "c-within",
    status: "CASCADE_RUN_STATUS_IDLE",
    completedTime: iso(20),
    lastModifiedTime: iso(20),
    completedFirstViewedTime: iso(12),
    annotations: { lastUserViewTime: iso(2) },
  };
  // Case D: completed 2h ago, unread -> shown as unread
  const unread = {
    id: "c-unread",
    status: "CASCADE_RUN_STATUS_IDLE",
    completedTime: iso(120),
    lastModifiedTime: iso(120),
    annotations: { lastUserViewTime: iso(150) },
  };

  const res = shell.classifyTasksForTab([reOpened, oldHistory, withinWindow, unread], {
    dismissMinutes: 30,
    nowMs: now,
  });
  assert.deepEqual(Array.from(res.completed, (c) => c.id), ["c-within", "c-unread"]);
  assert.equal(res.completedReadIds.has("c-within"), true);
  assert.equal(res.completedReadIds.has("c-unread"), false);

  // Case E: calling recordCompletedTaskClick twice for the same completion turn MUST NOT overwrite first click timestamp
  const firstClickAt = now - 31 * 60000;
  const secondClickAt = now - 2 * 60000;
  const compTurnMs = now - 40 * 60000;
  ctx.AgyShell.recordCompletedTaskClick("c-lock", firstClickAt, compTurnMs);
  ctx.AgyShell.recordCompletedTaskClick("c-lock", secondClickAt, compTurnMs);
  const resLock = shell.classifyTasksForTab([{
    id: "c-lock",
    status: "CASCADE_RUN_STATUS_IDLE",
    completedTime: new Date(compTurnMs).toISOString(),
    lastModifiedTime: new Date(compTurnMs).toISOString(),
    annotations: { lastUserViewTime: new Date(secondClickAt).toISOString() },
  }], { dismissMinutes: 30, nowMs: now });
  assert.deepEqual(Array.from(resLock.completed, (c) => c.id), [], "repeat click must not renew 30m dismiss timer");
});

test("project tree aligns icons and text on identical vertical tracks, and Swarm overlay stays above iOS standalone chat header with entry title & back-to-chat", () => {
  const parityCss = fs.readFileSync(path.join(__dirname, "antigravity-parity.css"), "utf8");
  const swarmSrc = fs.readFileSync(path.join(__dirname, "js", "swarm.js"), "utf8");
  const phase3Src = fs.readFileSync(path.join(__dirname, "js", "phase3.js"), "utf8");

  // 1. Project tree icon-to-icon (8px + 14px slot) and text-to-text (30px) alignment
  assert.match(parityCss, /\.agy-proj-children\s*\{[^}]*padding-left:\s*0;/);
  assert.match(parityCss, /\.agy-tree-item\s*\{[^}]*gap:\s*var\(--agy-card-gap\);[^}]*padding:\s*var\(--agy-card-pad\);/);
  assert.match(parityCss, /\.agy-tree-item-lead\s*\{[^}]*width:\s*14px;[^}]*height:\s*14px;/);
  assert.match(parityCss, /\.agy-proj-more-btn\s*\{[^}]*padding:\s*5px 8px 5px 30px;/);
  assert.match(parityCss, /\.agy-proj-empty-hint\s*\{[^}]*padding:\s*5px 8px 5px 30px;/);

  // 2. Swarm full-page overlay MUST stack strictly above iOS standalone chat header (so Swarm's own header & back-to-chat button are never covered)
  const chatHeaderStandalone = parityCss.match(/html\[data-ios-standalone="1"\]\s+#agy-chat-header\.agy-chat-header\s*\{([^}]*)\}/);
  const swarmOverlay = parityCss.match(/#swarm-modal\.swarm-page-overlay\s*\{([^}]*)\}/);
  assert.ok(chatHeaderStandalone && swarmOverlay);
  const chatZ = Number((chatHeaderStandalone[1].match(/z-index:\s*(\d+)/) || [])[1] || 0);
  const swarmZ = Number((swarmOverlay[1].match(/z-index:\s*(\d+)/) || [])[1] || 0);
  assert.ok(swarmZ > chatZ, `Swarm overlay z-index (${swarmZ}) must strictly exceed standalone chat header z-index (${chatZ})`);
  assert.match(parityCss, /html\[data-ios-standalone="1"\]\s+\.swarm-page-header\s*\{[^}]*padding-top:\s*calc\(var\(--safe-top\)\s*\+\s*12px\);/);

  // 3. Clicking entry card passes its visible label as Swarm page title, and header uses it first
  assert.match(phase3Src, /SwarmManager\.toggleSwarmModal\(true,\s*entryTitle\s*\?\s*\{\s*entryTitle\s*\}\s*:\s*\{\}\)/);
  assert.match(swarmSrc, /const title = activeEntryTitle \|\| swarmSnapshot\?\.title \|\| swarmBrief\?\.title \|\| tr\("蜂群协作"\);/);
});

test("pending image previews open fullscreen lightbox on click, and #btn-send delivers on first mobile tap without double-tap hover/blur trap", () => {
  const coreSrc = fs.readFileSync(path.join(__dirname, "js", "core.js"), "utf8");
  const initSrc = fs.readFileSync(path.join(__dirname, "js", "init.js"), "utf8");
  const parityCss = fs.readFileSync(path.join(__dirname, "antigravity-parity.css"), "utf8");
  const styleCss = fs.readFileSync(path.join(__dirname, "style.css"), "utf8");
  const swarmSrc = fs.readFileSync(path.join(__dirname, "js", "swarm.js"), "utf8");

  // 1. Pending image thumbnail binds data-action="open-image" and remove button stops propagation
  assert.match(coreSrc, /<img src="\$\{escapeHtml\(src\)\}"[^>]*data-action="open-image"/);
  assert.match(initSrc, /action === "remove-pending-image"[\s\S]{0,60}e\.stopPropagation\(\);/);
  assert.match(styleCss, /\.image-preview-item img\s*\{[^}]*cursor:\s*zoom-in;/);

  // 2. #btn-send unconditionally prevents mousedown & keyboard-open touchstart blur jump, fires directly on clean touchend,
  //    .agy-composer-frame guards all toolbar/context buttons when the mobile keyboard is open (deferring [popover="auto"]
  //    triggers past pointerup light-dismiss), and anchored popovers guard secondary item taps while keyboard stays open.
  assert.match(initSrc, /sendBtn\.addEventListener\("mousedown",\s*\(e\)\s*=>\s*\{\s*e\.preventDefault\(\);/);
  assert.match(initSrc, /sendBtn\.addEventListener\("touchstart",[\s\S]{0,420}if \(isSendKbOpen\(\) \|\| hasSendableContent\(\)\) \{\s*e\.preventDefault\(\);\s*\}\s*\},\s*\{\s*passive:\s*false\s*\}\);/);
  assert.match(initSrc, /sendBtn\.addEventListener\("touchend",\s*\(e\)\s*=>[\s\S]{0,640}lastDirectTouchSendAt = Date\.now\(\);\s*executeSendButtonAction\(\);/);
  assert.match(initSrc, /sendBtn\.addEventListener\("click",\s*\(\)\s*=>\s*\{\s*if\s*\(Date\.now\(\) - lastDirectTouchSendAt < 500\) return;/);
  assert.match(initSrc, /const composerFrame = document\.querySelector\("\.agy-composer-frame"\);[\s\S]{0,2600}isFixedToolbarButton\(btn\)[\s\S]{0,200}e\.preventDefault\(\);[\s\S]{0,1200}const opensAutoPopover = btn\.getAttribute\("aria-haspopup"\) === "menu";[\s\S]{0,260}setTimeout\(\(\) => fireDirectButtonClick\(btn\), 0\);/);
  assert.match(initSrc, /const resolvePopoverButton = \(target\) =>[\s\S]{0,300}#agy-anchor-popover, #model-picker-overlay, #phase3-perm-menu/);

  // 3. #btn-send:hover and .image-preview-remove:hover must be gated behind @media (hover: hover) and (pointer: fine)
  assert.match(parityCss, /@media \(hover: hover\) and \(pointer: fine\)\s*\{\s*#btn-send\.btn-action-circle:hover,\s*\.agy-black-action-btn\.btn-action-circle:hover\s*\{/);
  assert.match(styleCss, /@media \(hover: hover\) and \(pointer: fine\)\s*\{\s*\.image-preview-remove:hover\s*\{/);

  // 4. Mentions topology must NOT hard-cap peer nodes to 6
  assert.doesNotMatch(swarmSrc, /allPeers\.slice\(0,\s*6\)/);
});

test("Tasks tab classifies notFullyIdle, backgroundTaskCount, waitingSteps, BUSY/CANCELING, and non-daemon runningTasks as in-progress while keeping daemon-only and errored tasks out", () => {
  const shellSrc = fs.readFileSync(path.join(__dirname, "js/antigravity_shell.js"), "utf8");
  const store = new Map([["agy_home_tab", "tasks"]]);
  const ctx = {
    window: { innerWidth: 1200, addEventListener: () => {} },
    document: { getElementById: () => null, addEventListener: () => {}, querySelectorAll: () => [] },
    localStorage: {
      getItem: (k) => (store.has(k) ? store.get(k) : null),
      setItem: (k, v) => store.set(k, String(v)),
    },
    console,
  };
  vm.runInNewContext(shellSrc, ctx, { filename: "antigravity_shell.js" });
  const now = Date.parse("2026-12-04T00:30:00Z");
  const iso = (secAgo) => new Date(now - secAgo * 1000).toISOString();

  const result = ctx.window.AgyShellHelpers.classifyTasksForTab([
    { id: "not-fully-idle", status: "CASCADE_RUN_STATUS_IDLE", notFullyIdle: true, lastModifiedTime: iso(5) },
    { id: "bg-count", status: "CASCADE_RUN_STATUS_IDLE", backgroundTaskCount: 1, lastModifiedTime: iso(6) },
    { id: "wait-steps", status: "CASCADE_RUN_STATUS_IDLE", waitingSteps: [{ stepIndex: 2 }], lastModifiedTime: iso(7) },
    { id: "busy-status", status: "CASCADE_RUN_STATUS_BUSY", lastModifiedTime: iso(8) },
    { id: "canceling-status", status: "CASCADE_RUN_STATUS_CANCELING", lastModifiedTime: iso(9) },
    { id: "non-daemon-list", status: "CASCADE_RUN_STATUS_IDLE", runningTasks: [{ id: "t1", isDaemon: false }], lastModifiedTime: iso(10) },
    { id: "daemon-only", status: "CASCADE_RUN_STATUS_IDLE", notFullyIdle: true, backgroundTaskCount: 1, runningTasks: [{ id: "d1", isDaemon: true }], lastModifiedTime: iso(11) },
    { id: "errored-unread", status: "CASCADE_RUN_STATUS_ERROR", hasError: true, notFullyIdle: true, lastModifiedTime: iso(12) },
  ], { nowMs: now, getLocalViewMs: () => 0 });

  assert.deepEqual(
    Array.from(result.inProgress, (it) => it.id).sort(),
    ["bg-count", "busy-status", "canceling-status", "non-daemon-list", "not-fully-idle", "wait-steps"]
  );
  assert.deepEqual(
    Array.from(result.completed, (it) => it.id).sort(),
    ["daemon-only", "errored-unread"]
  );
});

test("nav.js live stream sync refreshes split-view sidebar immediately and prevents stale list snapshots from demoting an active running session into Completed", () => {
  const navSrc = fs.readFileSync(path.join(__dirname, "js", "nav.js"), "utf8");
  const coreSrc = fs.readFileSync(path.join(__dirname, "js", "core.js"), "utf8");
  const chatSrc = fs.readFileSync(path.join(__dirname, "js", "chat.js"), "utf8");
  const actionsSrc = fs.readFileSync(path.join(__dirname, "js", "actions.js"), "utf8");

  // Verify chat.js and actions.js route live state updates, rollbacks, and targetCascadeId capture safely
  assert.match(chatSrc, /syncActiveTrajectoryLiveState\(cascadeId,\s*\{[\s\S]*?hasRunningTasks:\s*hasActiveTasks[\s\S]*?hasRunningSubagents:/);
  assert.match(chatSrc, /touchActiveTrajectoryLiveState\(cascadeId,\s*data\.status\)/);
  assert.match(actionsSrc, /const targetCascadeId = activeCascadeId;[\s\S]*?syncActiveTrajectoryLiveState\(targetCascadeId,\s*\{[\s\S]*?status:\s*"CASCADE_RUN_STATUS_RUNNING"/);
  assert.match(actionsSrc, /syncActiveTrajectoryLiveState\(targetCascadeId,\s*prevSnapshot,\s*\{\s*source:\s*"rollback",\s*rerender:\s*true\s*\}\)/);
  assert.match(actionsSrc, /rpc\("CancelCascadeInvocation",\s*\{\s*cascadeId:\s*targetCascadeId,/);

  // Extract hasActiveRunningTasks from core.js and live-sync helpers from nav.js into a clean VM
  const fnHasActive = coreSrc.match(/function hasActiveRunningTasks[\s\S]*?\n\}/)[0];
  const fnBlockStart = navSrc.indexOf("function isConversationNeedsAction(item) {");
  const fnBlockEnd = navSrc.indexOf("const CONV_SORT_STORAGE_KEY =", fnBlockStart);
  assert.ok(fnBlockStart > 0 && fnBlockEnd > fnBlockStart, "expected nav.js live-state helper block");
  const navHelpersSrc = navSrc.slice(fnBlockStart, fnBlockEnd);

  let renderCalls = 0;
  const ctx = vm.createContext({
    WebSocket: { OPEN: 1, CLOSED: 3 },
    activeCascadeId: "conv-logo",
    activeWs: { readyState: 1, __cascadeId: "conv-logo" },
    currentTrajectories: {
      "conv-logo": {
        id: "conv-logo",
        summary: "新项目标志设计",
        status: "CASCADE_RUN_STATUS_IDLE",
        completedTime: "2026-12-04T00:01:00Z",
        waitingSteps: [{ stepIndex: 1 }],
        notFullyIdle: true,
        backgroundTaskCount: 1,
        stepCount: 2,
      },
    },
    isConversationListActive: () => true,
    renderConversationList: () => { renderCalls++; },
  });
  vm.runInContext(`${fnHasActive}\n${navHelpersSrc}`, ctx);

  // 1. Live WS stream reports RUNNING + needsInput=false -> clears stale waitingSteps & completedTime and rerenders.
  const t0 = 1_700_000_000_000;
  const changed = ctx.syncActiveTrajectoryLiveState("conv-logo", {
    status: "CASCADE_RUN_STATUS_RUNNING",
    runningTasks: [{ id: "t1", isDaemon: false }],
    hasRunningTasks: true,
    hasRunningSubagents: false,
    hasError: false,
    needsInput: false,
    stepCount: 4,
  }, { source: "stream", rerender: true, nowMs: t0 });
  assert.equal(changed, true);
  assert.equal(renderCalls, 1, "transition from ACTION -> RUNNING must rerender split-view sidebar immediately");
  assert.equal(ctx.isConversationRunning(ctx.currentTrajectories["conv-logo"]), true);
  assert.equal(ctx.isConversationNeedsAction(ctx.currentTrajectories["conv-logo"]), false);
  assert.equal(ctx.currentTrajectories["conv-logo"].waitingSteps, undefined);
  assert.equal(ctx.currentTrajectories["conv-logo"].completedTime, undefined);

  // 2. Repeated identical RUNNING frame must NOT spam sidebar rerenders.
  const changedAgain = ctx.syncActiveTrajectoryLiveState("conv-logo", {
    status: "CASCADE_RUN_STATUS_RUNNING",
    runningTasks: [{ id: "t1", isDaemon: false }],
    hasRunningTasks: true,
    hasRunningSubagents: false,
    hasError: false,
    needsInput: false,
    stepCount: 4,
  }, { source: "stream", rerender: true, nowMs: t0 + 1000 });
  assert.equal(changedAgain, false);
  assert.equal(renderCalls, 1);

  // 3. Stale GetAllCascadeTrajectories snapshot (IDLE, stepCount 4 <= 4) arrives while WS is open -> reconciled back to RUNNING!
  const staleSummaries = {
    "conv-logo": {
      summary: "新项目标志设计",
      status: "CASCADE_RUN_STATUS_IDLE",
      completedTime: "2026-12-04T00:01:51Z",
      stepCount: 4,
    },
  };
  ctx.reconcileSummariesWithActiveLiveState(staleSummaries, t0 + 2000);
  assert.equal(ctx.isConversationRunning(staleSummaries["conv-logo"]), true);
  assert.equal(staleSummaries["conv-logo"].completedTime, undefined);

  // 3b. Genuine server error at same stepCount (4 == 4) must NOT be erased by live guard!
  const erroredSummaries = {
    "conv-logo": {
      summary: "新项目标志设计",
      status: "CASCADE_RUN_STATUS_ERROR",
      hasError: true,
      errorMessage: "rate limit",
      stepCount: 4,
    },
  };
  ctx.reconcileSummariesWithActiveLiveState(erroredSummaries, t0 + 2200);
  assert.equal(erroredSummaries["conv-logo"].hasError, true);
  assert.equal(erroredSummaries["conv-logo"].status, "CASCADE_RUN_STATUS_ERROR");

  // 4. If a newer list snapshot has strictly higher stepCount (5 > 4), trust the newer summary (both stream and optimistic).
  const newerSummaries = {
    "conv-logo": {
      summary: "新项目标志设计",
      status: "CASCADE_RUN_STATUS_IDLE",
      completedTime: "2026-12-04T00:02:10Z",
      stepCount: 5,
    },
  };
  ctx.reconcileSummariesWithActiveLiveState(newerSummaries, t0 + 3000);
  assert.equal(ctx.isConversationRunning(newerSummaries["conv-logo"]), false);

  // 5. Once WS stream delivers IDLE with runningTasks: [], stale notFullyIdle/backgroundTaskCount must be cleared so sidebar does not stick!
  const ended = ctx.syncActiveTrajectoryLiveState("conv-logo", {
    status: "CASCADE_RUN_STATUS_IDLE",
    runningTasks: [],
    hasRunningTasks: false,
    hasRunningSubagents: false,
    hasError: false,
    needsInput: false,
    stepCount: 5,
  }, { source: "stream", rerender: true, nowMs: t0 + 4000 });
  assert.equal(ended, true);
  assert.equal(renderCalls, 2);
  assert.equal(ctx.isConversationRunning(ctx.currentTrajectories["conv-logo"]), false);
  assert.equal(ctx.currentTrajectories["conv-logo"].notFullyIdle, undefined);
  assert.equal(ctx.currentTrajectories["conv-logo"].backgroundTaskCount, undefined);

  // 6. Optimistic submit + noop promotes guard to stream; leaving conversation (activeCascadeId = null) disables guard immediately.
  ctx.syncActiveTrajectoryLiveState("conv-logo", {
    status: "CASCADE_RUN_STATUS_RUNNING",
    needsInput: false,
    hasError: false,
    stepCount: 5,
  }, { source: "optimistic", rerender: true, nowMs: t0 + 5000 });
  // Faster completion at stepCount 6 during optimistic 4s window must not be demoted back to RUNNING.
  const fastComplete = { "conv-logo": { status: "CASCADE_RUN_STATUS_IDLE", stepCount: 6 } };
  ctx.reconcileSummariesWithActiveLiveState(fastComplete, t0 + 5500);
  assert.equal(ctx.isConversationRunning(fastComplete["conv-logo"]), false);

  // WS noop promotes optimistic -> stream so guard survives past 4s.
  ctx.touchActiveTrajectoryLiveState("conv-logo", "CASCADE_RUN_STATUS_RUNNING", t0 + 6000);
  const afterOptWindow = { "conv-logo": { status: "CASCADE_RUN_STATUS_IDLE", stepCount: 5 } };
  ctx.reconcileSummariesWithActiveLiveState(afterOptWindow, t0 + 12000);
  assert.equal(ctx.isConversationRunning(afterOptWindow["conv-logo"]), true);

  // Leaving conversation (activeCascadeId = null) must short-circuit guard cleanly.
  ctx.activeCascadeId = null;
  const afterLeave = { "conv-logo": { status: "CASCADE_RUN_STATUS_IDLE", stepCount: 5 } };
  ctx.reconcileSummariesWithActiveLiveState(afterLeave, t0 + 12500);
  assert.equal(ctx.isConversationRunning(afterLeave["conv-logo"]), false);

  // 7. HTTP poll fallback (source: "poll") protects active session within 15s window and rollback clears guard.
  ctx.activeCascadeId = "conv-logo";
  ctx.syncActiveTrajectoryLiveState("conv-logo", {
    status: "CASCADE_RUN_STATUS_RUNNING",
    hasRunningTasks: true,
    stepCount: 5,
  }, { source: "poll", rerender: true, nowMs: t0 + 20000 });
  const pollProtected = { "conv-logo": { status: "CASCADE_RUN_STATUS_IDLE", stepCount: 5 } };
  ctx.reconcileSummariesWithActiveLiveState(pollProtected, t0 + 25000);
  assert.equal(ctx.isConversationRunning(pollProtected["conv-logo"]), true);

  ctx.syncActiveTrajectoryLiveState("conv-logo", {
    status: "CASCADE_RUN_STATUS_IDLE",
    hasRunningTasks: false,
    needsInput: false,
    hasError: false,
  }, { source: "rollback", rerender: true, nowMs: t0 + 26000 });
  const afterRollback = { "conv-logo": { status: "CASCADE_RUN_STATUS_IDLE", stepCount: 5 } };
  ctx.reconcileSummariesWithActiveLiveState(afterRollback, t0 + 26500);
  assert.equal(ctx.isConversationRunning(afterRollback["conv-logo"]), false);
});

test("Tablet/foldable split workbench aligns with PC layout at >= 700px and hides sidebar background-tasks & quota bars while keeping mobile header pills synced", async () => {
  const html = fs.readFileSync(path.join(__dirname, "index.html"), "utf8");
  const css = fs.readFileSync(path.join(__dirname, "antigravity-parity.css"), "utf8");
  const shellSrc = fs.readFileSync(path.join(__dirname, "js", "antigravity_shell.js"), "utf8");
  const cockpitSrc = fs.readFileSync(path.join(__dirname, "js", "cockpit.js"), "utf8");

  // 1. Unified 700px tablet/foldable split breakpoint across CSS, JS, and HTML theme-color bootstrap
  assert.match(css, /@container app-shell \(inline-size >= 700px\)\s*\{\s*\.agy-workbench\s*\{/);
  assert.match(css, /@container app-shell \(inline-size >= 840px\)\s*\{\s*\.agy-workbench\s*\{\s*grid-template-columns:\s*256px minmax\(0, 1fr\);/);
  assert.match(shellSrc, /const SPLIT_BREAKPOINT = 700;/);
  assert.match(html, /window\.innerWidth < 700/);

  // 2. Full-width sidebar tasks banner & footer quota strip are hidden unconditionally (not gated behind < 840px / < 700px)
  assert.doesNotMatch(css, /@container app-shell \(inline-size < (?:840|700)px\)[\s\S]*?#global-tasks-bar\.agy-tasks-strip/);
  assert.match(css, /\n#global-tasks-bar\.agy-tasks-strip,\s*\n#quota-status-bar\.agy-quota-row\s*\{\s*\n\s*display:\s*none !important;/);

  // 3. Runtime check: cockpit.js keeps #quota-status-bar and #global-tasks-bar hidden while still updating mobile header pills
  const makeEl = (id = "") => {
    const classes = new Set();
    const attrs = {};
    return {
      id,
      textContent: "",
      className: "",
      style: { display: "none" },
      onclick: null,
      classList: {
        add: (...cs) => cs.forEach((c) => classes.add(c)),
        remove: (...cs) => cs.forEach((c) => classes.delete(c)),
        contains: (c) => classes.has(c),
      },
      setAttribute: (k, v) => { attrs[k] = String(v); },
      getAttribute: (k) => attrs[k] ?? null,
      querySelector: () => ({ textContent: "" }),
      addEventListener: () => {},
    };
  };

  const els = new Map([
    ["quota-status-bar", makeEl("quota-status-bar")],
    ["quota-status-percent", makeEl("quota-status-percent")],
    ["quota-status-fill", makeEl("quota-status-fill")],
    ["quota-status-desc", makeEl("quota-status-desc")],
    ["quota-bolt-icon", makeEl("quota-bolt-icon")],
    ["agy-header-quota-percent", makeEl("agy-header-quota-percent")],
    ["agy-header-quota-icon", makeEl("agy-header-quota-icon")],
    ["global-tasks-bar", makeEl("global-tasks-bar")],
    ["global-tasks-label", makeEl("global-tasks-label")],
    ["agy-header-tasks-pill", makeEl("agy-header-tasks-pill")],
    ["agy-header-tasks-label", makeEl("agy-header-tasks-label")],
  ]);

  const ctx = {
    console,
    Date,
    Math,
    Number,
    String,
    Array,
    Object,
    Set,
    Map,
    Promise,
    setTimeout,
    clearTimeout,
    setInterval: () => 1,
    clearInterval: () => {},
    t: (s) => s,
    localStorage: {
      _m: new Map(),
      getItem(k) { return this._m.has(k) ? this._m.get(k) : null; },
      setItem(k, v) { this._m.set(k, String(v)); },
    },
    document: {
      visibilityState: "visible",
      getElementById: (id) => els.get(id) || null,
      addEventListener: () => {},
    },
    window: {
      addEventListener: () => {},
    },
    fetch: async (url) => {
      if (String(url).includes("/gateway/tasks/background")) {
        return {
          ok: true,
          json: async () => ({
            tasks: [{ id: "bg-1", isDaemon: true, conversationId: "c1" }],
          }),
        };
      }
      return { ok: true, json: async () => ({}) };
    },
  };
  ctx.globalThis = ctx;
  vm.createContext(ctx);
  vm.runInContext(cockpitSrc, ctx, { filename: "cockpit.js" });

  ctx.renderQuotaStatusBar({
    current_account: {
      subscription_tier: "PRO",
      gemini_5h: { remaining_percent: 92.9, reset_friendly: "4h", reset_time: "" },
    },
  });
  assert.equal(els.get("quota-status-bar").style.display, "none", "#quota-status-bar must stay hidden");
  assert.equal(els.get("agy-header-quota-percent").textContent, "93% 4/5h", "mobile header quota pill must render remaining hours ratio");

  const nowMs = Date.now();
  ctx.renderQuotaStatusBar({
    current_account: {
      subscription_tier: "ULTRA",
      gemini_5h: {
        remaining_percent: 95.1,
        reset_time: new Date(nowMs + (3 * 3600 + 25 * 60) * 1000).toISOString(),
        reset_friendly: "3h 25m",
      },
      gemini_weekly: {
        remaining_percent: 88.8,
        reset_time: new Date(nowMs + (5 * 86400 + 18 * 3600) * 1000).toISOString(),
        reset_friendly: "5d 18h",
      },
    },
  });
  assert.equal(
    els.get("agy-header-quota-percent").textContent,
    "95% 3/5h | 89% 5/7d",
    "mobile header quota pill must format 5h and 7d pools as 'XX% X/5h | YY% Y/7d'"
  );

  ctx.renderQuotaStatusBar({
    current_account: {
      subscription_tier: "ULTRA",
      gemini_5h: { remaining_percent: 100, reset_time: "", reset_friendly: "已就绪" },
      gemini_weekly: { remaining_percent: 100, reset_time: "", reset_friendly: "已就绪" },
    },
  });
  assert.equal(
    els.get("agy-header-quota-percent").textContent,
    "100% 5/5h | 100% 7/7d",
    "full 100% pools without reset countdown must display 5/5h and 7/7d"
  );

  ctx.renderQuotaStatusBar({
    current_account: {
      subscription_tier: "FREE",
      gemini_weekly: {
        remaining_percent: 89.2,
        reset_time: new Date(nowMs + (5 * 86400 + 2 * 3600) * 1000).toISOString(),
        reset_friendly: "5d 2h",
      },
    },
  });
  assert.equal(
    els.get("agy-header-quota-percent").textContent,
    "89% 5/7d",
    "weekly-only accounts must render single 7d ratio without dangling separator"
  );

  await ctx.fetchGlobalBackgroundTasksBar();
  assert.equal(els.get("global-tasks-bar").style.display, "none", "#global-tasks-bar must stay hidden");
  assert.equal(els.get("agy-header-tasks-pill").style.display, "", "mobile header tasks pill must still appear");
  assert.equal(els.get("agy-header-tasks-label").textContent, "1 个后台任务");
});

test("Antigravity parity: bottom running-tasks/subagents cards stay zero-footprint, header pill opens next-page sheet, and interaction card uses light/dark Onyx tokens without dark hardcoding", () => {
  const html = fs.readFileSync(path.join(__dirname, "index.html"), "utf8");
  const parityCss = fs.readFileSync(path.join(__dirname, "antigravity-parity.css"), "utf8");
  const chatJs = fs.readFileSync(path.join(__dirname, "js", "chat.js"), "utf8");
  const subagentsJs = fs.readFileSync(path.join(__dirname, "js", "subagents.js"), "utf8");

  // 1. Header pill and next-page active tasks sheet exist in index.html
  assert.match(html, /id="agy-header-active-tasks-pill"/);
  assert.match(html, /id="sheet-active-tasks"/);
  assert.match(html, /id="active-tasks-page-body"/);

  // 2. Bottom running-tasks, subagents & queued-messages cards are forced hidden on both PC & mobile
  assert.match(parityCss, /#chat-bottom-stack\s+#running-tasks-card,\s*#chat-bottom-stack\s+#subagents-card,\s*#chat-bottom-stack\s+#queued-messages-card\s*\{\s*display:\s*none\s*!important;\s*\}/);
  assert.match(chatJs, /const ActiveTasksPage = \{/);
  assert.match(subagentsJs, /window\.ActiveTasksPage\?\.sync\?\.\(\)/);
  assert.doesNotMatch(subagentsJs, /card\.classList\.remove\("hidden"\)/);

  // 3. Interaction card no longer hardcodes dark #1a1d24 or legacy indigo #4f46e5 / --bg-secondary
  const icStart = chatJs.indexOf("function renderInteractionCard(");
  const icEnd = chatJs.indexOf("function handleInteractionSubmit", icStart);
  assert.ok(icStart > 0 && icEnd > icStart, "renderInteractionCard bounds must exist");
  const icSrc = chatJs.slice(icStart, icEnd);
  assert.doesNotMatch(icSrc, /#1a1d24/i);
  assert.doesNotMatch(icSrc, /var\(--bg-secondary/);
  assert.doesNotMatch(icSrc, /var\(--text-primary/);
  assert.doesNotMatch(icSrc, /#4f46e5/i);
  assert.match(parityCss, /#interaction-card-container\s+\.interaction-card\s*\{[^}]*background:\s*var\(--agy-elevated\)\s*!important;/);
});

test("Modern Web & Stitch refactoring gates: zero undefined host CSS vars, zero AI indigo/violet hardcodes, zero blocking alert/confirm/prompt, native <dialog> AgyModal & IME guards", async () => {
  const styleCss = fs.readFileSync(path.join(__dirname, "style.css"), "utf8");
  const parityCss = fs.readFileSync(path.join(__dirname, "antigravity-parity.css"), "utf8");
  const html = fs.readFileSync(path.join(__dirname, "index.html"), "utf8");
  const jsDir = path.join(__dirname, "js");
  const jsFiles = fs.readdirSync(jsDir).filter((f) => f.endsWith(".js")).sort();

  // 1. Zero undefined host CSS variables across CSS + HTML + host JS
  const definedVars = new Set();
  for (const src of [styleCss, parityCss, html]) {
    for (const m of src.matchAll(/(--[a-zA-Z0-9_-]+)\s*:/g)) definedVars.add(m[1]);
  }
  for (const f of jsFiles) {
    const src = fs.readFileSync(path.join(jsDir, f), "utf8");
    for (const m of src.matchAll(/setProperty\(\s*["'](--[a-zA-Z0-9_-]+)["']/g)) definedVars.add(m[1]);
    for (const m of src.matchAll(/(--[a-zA-Z0-9_-]+)\s*:/g)) {
      if (f !== "media.js") definedVars.add(m[1]);
    }
  }
  const undefinedRefs = new Set();
  const collectRefs = (src) => {
    for (const m of src.matchAll(/var\(\s*(--[a-zA-Z0-9_-]+)/g)) {
      if (!definedVars.has(m[1])) undefinedRefs.add(m[1]);
    }
  };
  collectRefs(styleCss);
  collectRefs(parityCss);
  collectRefs(html);
  for (const f of jsFiles) {
    let src = fs.readFileSync(path.join(jsDir, f), "utf8");
    // Exclude standalone <agent-embed> iframe CSS template inside media.js
    if (f === "media.js") {
      const start = src.indexOf("window.usesAntigravityTheme =");
      const end = src.indexOf("function applyHtmlRootThemeClass", start);
      if (start >= 0 && end > start) src = src.slice(0, start) + src.slice(end);
    }
    collectRefs(src);
  }
  assert.deepEqual([...undefinedRefs], [], `Host CSS/HTML/JS must not reference undefined CSS vars: ${[...undefinedRefs].join(", ")}`);

  // 2. Zero AI default indigo/violet hardcodes in stylesheets
  const bannedPurple = /#(?:6366f1|4f46e5|4338ca|8b5cf6|7c3aed|a855f7|818cf8)\b/i;
  assert.doesNotMatch(styleCss, bannedPurple, "style.css must not contain default AI indigo/violet hex colors");
  assert.doesNotMatch(parityCss, bannedPurple, "antigravity-parity.css must not contain default AI indigo/violet hex colors");

  // 3. Zero blocking browser alert()/confirm()/prompt() across all runtime JS files
  const stripCommentsAndStrings = (code) => code
    .replace(/\/\*[\s\S]*?\*\//g, "")
    .replace(/(^|[^:\\])\/\/[^\n]*/g, "$1")
    .replace(/"(?:\\.|[^"\\])*"/g, '""')
    .replace(/'(?:\\.|[^'\\])*'/g, "''");
  const blockingHits = [];
  for (const f of jsFiles) {
    if (f === "i18n.js") continue;
    const raw = fs.readFileSync(path.join(jsDir, f), "utf8");
    const lines = raw.split("\n");
    for (let i = 0; i < lines.length; i++) {
      const line = stripCommentsAndStrings(lines[i]);
      if (/(?<![.\w$])(?:window\.)?(?:alert|confirm|prompt)\s*\(/.test(line) && !/^\s*(?:async\s+)?(?:alert|confirm|prompt)\s*\([^)]*\)\s*\{/.test(line)) {
        blockingHits.push(`${f}:${i + 1}: ${lines[i].trim()}`);
      }
    }
  }
  assert.deepEqual(blockingHits, [], `Found blocking alert/confirm/prompt calls:\n${blockingHits.join("\n")}`);

  // 4. Native <dialog closedby="any"> & explicit non-ambiguous interaction flows
  assert.match(html, /<dialog\s+id="sheet-active-tasks"\s+class="agy-active-tasks-dialog"\s+closedby="any"/);
  const phase4Src = fs.readFileSync(path.join(jsDir, "phase4.js"), "utf8");
  const phase3Src = fs.readFileSync(path.join(jsDir, "phase3.js"), "utf8");
  const actionsSrc = fs.readFileSync(path.join(jsDir, "actions.js"), "utf8");
  assert.match(phase4Src, /inputType:\s*"password"/, "SSH auth prompt must mask password input");
  assert.match(phase4Src, /id:\s*"draft"[\s\S]*?id:\s*"ready"/, "Worktree PR dialog must offer explicit Cancel / Draft / Ready actions");
  assert.match(phase3Src, /id:\s*"plain"[\s\S]*?id:\s*"worktree"/, "forkAtStep must offer explicit Cancel / Plain / Worktree actions");
  assert.match(actionsSrc, /data-project-menu=/, "Workspace cards must provide an explicit menu trigger button");
  assert.match(phase3Src, /localStorage\.getItem\(PERM_CHIP_STORAGE_KEY\)\s*!==\s*"0"/, "Permission chip must be explicitly shown by default");

  // 5. Runtime unit test for ui_primitives.js (isImeComposing + AgyModal native <dialog> flow)
  const uiPrimSrc = fs.readFileSync(path.join(jsDir, "ui_primitives.js"), "utf8");
  const createdDialogs = [];
  const makeMockEl = (tag) => {
    const listeners = new Map();
    const attrs = new Map();
    return {
      tagName: tag.toUpperCase(),
      className: "",
      innerHTML: "",
      returnValue: "",
      open: false,
      style: { removeProperty() {} },
      setAttribute(k, v) { attrs.set(k, String(v)); },
      getAttribute(k) { return attrs.get(k) || null; },
      addEventListener(ev, fn) {
        if (!listeners.has(ev)) listeners.set(ev, []);
        listeners.get(ev).push(fn);
      },
      dispatch(ev, payload = {}) {
        for (const fn of listeners.get(ev) || []) fn(payload);
      },
      querySelector(sel) {
        if (sel.includes("-input")) {
          if (!this._inputEl && this.innerHTML.includes("<input")) {
            const isPwd = this.innerHTML.includes('type="password"');
            this._inputEl = { type: isPwd ? "password" : "text", value: isPwd ? "my-ssh-pass" : "feat: onyx", addEventListener() {}, select() {} };
          }
          return this._inputEl || null;
        }
        if (sel === "[data-toggle-pwd]") {
          if (!this._eyeBtn && this.innerHTML.includes("data-toggle-pwd")) {
            this._eyeBtn = { innerHTML: "", addEventListener(ev, fn) { this._onClick = fn; } };
          }
          return this._eyeBtn || null;
        }
        return null;
      },
      showModal() {
        this.open = true;
      },
      close(rv = "") {
        this.open = false;
        this.returnValue = rv;
        this.dispatch("close");
      },
      remove() { this.removed = true; },
    };
  };
  const ctx = {
    window: {},
    document: {
      readyState: "complete",
      body: {
        appendChild(el) { createdDialogs.push(el); },
      },
      createElement: makeMockEl,
      querySelectorAll: () => [],
      addEventListener() {},
    },
    HTMLDialogElement: { prototype: { closedBy: "any" } },
    CSS: { supports: () => true },
    Date,
    Math,
    Promise,
    WeakSet,
    Array,
    String,
    Boolean,
  };
  ctx.window = ctx;
  ctx.globalThis = ctx;
  vm.runInNewContext(uiPrimSrc, ctx, { filename: "web/js/ui_primitives.js" });

  assert.equal(ctx.isImeComposing({ isComposing: true, keyCode: 13 }), true);
  assert.equal(ctx.isImeComposing({ isComposing: false, keyCode: 229 }), true);
  assert.equal(ctx.isImeComposing({ isComposing: false, keyCode: 13 }), false);

  const pPwd = ctx.AgyModal.prompt({ title: "SSH", inputType: "password" });
  const dlgPwd = createdDialogs.at(-1);
  assert.equal(dlgPwd.getAttribute("closedby"), "any");
  assert.equal(dlgPwd.className, "agy-modal-dialog");
  assert.match(dlgPwd.innerHTML, /type="password"/);
  dlgPwd._inputEl = { type: "password", value: "my-ssh-pass", addEventListener() {} };
  dlgPwd.close("confirm");
  assert.equal(await pPwd, "my-ssh-pass");
  assert.equal(dlgPwd.removed, true);

  const pChoice = ctx.AgyModal.choice({
    title: "PR",
    showInput: true,
    actions: [
      { id: "", label: "Cancel", variant: "ghost" },
      { id: "draft", label: "Draft", variant: "secondary" },
      { id: "ready", label: "Ready", variant: "primary" },
    ],
  });
  const dlgChoice = createdDialogs.at(-1);
  dlgChoice.close("");
  assert.equal(await pChoice, null, "Closing choice modal must return null instead of triggering ready action");
});

test("Top-layer <dialog>/[popover] modernization, CSS @layer/!important cap, zero index.html emoji/onclick, AgySheet/AgyPopover runtime, and 4-lang i18n parity", () => {
  const html = fs.readFileSync(path.join(__dirname, "index.html"), "utf8");
  const styleCss = fs.readFileSync(path.join(__dirname, "style.css"), "utf8");
  const parityCss = fs.readFileSync(path.join(__dirname, "antigravity-parity.css"), "utf8");
  const uiPrimSrc = fs.readFileSync(path.join(__dirname, "js", "ui_primitives.js"), "utf8");
  const i18nSrc = fs.readFileSync(path.join(__dirname, "js", "i18n.js"), "utf8");

  // 1. index.html: zero legacy <div class="...ios-sheet-overlay...">, zero inline onclick=, zero UI emoji
  const htmlNoScripts = html.replace(/<script[\s\S]*?<\/script>/gi, "");
  assert.doesNotMatch(
    htmlNoScripts,
    /<div\b[^>]*\bclass="[^"]*\bios-sheet-overlay\b/,
    "web/index.html must not contain legacy <div> .ios-sheet-overlay drawers"
  );
  for (const sheetId of [
    "sheet-new",
    "sheet-settings",
    "sheet-pairing",
    "sheet-changes",
    "sheet-workflows",
    "sheet-git",
    "sheet-quota",
    "sheet-audit",
    "sheet-markdown-viewer",
  ]) {
    assert.match(
      htmlNoScripts,
      new RegExp(`<dialog\\s+id="${sheetId}"\\s+class="ios-sheet-overlay agy-sheet-dialog hidden"\\s+closedby="any"`),
      `#${sheetId} must be a native <dialog closedby="any"> sheet`
    );
  }
  assert.match(htmlNoScripts, /<div\s+id="agy-anchor-popover"[^>]*popover="auto"/);
  assert.match(htmlNoScripts, /<div\s+id="model-picker-overlay"[^>]*popover="auto"/);
  assert.doesNotMatch(htmlNoScripts, /\bonclick\s*=/i, "web/index.html must contain zero inline onclick= handlers");
  assert.doesNotMatch(
    htmlNoScripts,
    /[\u{1F300}-\u{1FAFF}\u{FE0F}\u{26A0}\u{26A1}\u{2699}\u{2728}\u{2744}\u{23F1}]/u,
    "web/index.html must contain zero UI functional emoji"
  );

  // 2. CSS @layer cascade architecture, <= 10 total !important cap, and zero Tailwind indigo/violet hex or rgb/rgba
  const stripCssComments = (src) => src.replace(/\/\*[\s\S]*?\*\//g, "");
  const styleClean = stripCssComments(styleCss);
  const parityClean = stripCssComments(parityCss);
  const expectedLayerDecl = "@layer tokens, reset, base, legacy, layout, components, overlays, utilities;";
  assert.ok(styleClean.includes(expectedLayerDecl), "web/style.css must declare canonical 8-layer @layer order");
  assert.ok(parityClean.includes(expectedLayerDecl), "web/antigravity-parity.css must declare canonical 8-layer @layer order");

  const styleImportantCount = (styleClean.match(/!important\b/gi) || []).length;
  const parityImportantCount = (parityClean.match(/!important\b/gi) || []).length;
  const totalImportant = styleImportantCount + parityImportantCount;
  assert.ok(
    totalImportant <= 10,
    `Expected total !important count <= 10 across style.css (${styleImportantCount}) + antigravity-parity.css (${parityImportantCount}), got ${totalImportant}`
  );

  const bannedTailwindPurple = /(?:#(?:6366f1|4f46e5|4338ca|8b5cf6|7c3aed|a855f7|818cf8)\b|rgba?\(\s*(?:99\s*,\s*102\s*,\s*241|79\s*,\s*70\s*,\s*229|67\s*,\s*56\s*,\s*202|139\s*,\s*92\s*,\s*246|124\s*,\s*58\s*,\s*237|168\s*,\s*85\s*,\s*247|129\s*,\s*140\s*,\s*248)\b)/i;
  assert.doesNotMatch(styleClean, bannedTailwindPurple, "web/style.css must not contain Tailwind indigo/violet hex or rgb/rgba colors");
  assert.doesNotMatch(parityClean, bannedTailwindPurple, "web/antigravity-parity.css must not contain Tailwind indigo/violet hex or rgb/rgba colors");

  // 3. ui_primitives.js runtime: AgySheet open/close/focus convergence + AgyPopover modal reparenting/restore + Safari light-dismiss guard
  const makeDomNode = (tag, id = "") => {
    const classes = new Set(["hidden"]);
    const attrs = new Map();
    const listeners = new Map();
    const props = new Map();
    const children = [];
    const node = {
      tagName: tag.toUpperCase(),
      id,
      open: false,
      isConnected: true,
      parentNode: null,
      children,
      focusedWith: null,
      _popoverOpen: false,
      style: {
        setProperty(k, v) { props.set(k, String(v)); },
        getPropertyValue(k) { return props.get(k) || ""; },
        removeProperty(k) { props.delete(k); },
      },
      classList: {
        add: (...cs) => cs.forEach((c) => classes.add(c)),
        remove: (...cs) => cs.forEach((c) => classes.delete(c)),
        contains: (c) => classes.has(c),
      },
      setAttribute(k, v) { attrs.set(k, String(v)); },
      getAttribute(k) { return attrs.has(k) ? attrs.get(k) : null; },
      hasAttribute(k) { return attrs.has(k); },
      removeAttribute(k) { attrs.delete(k); },
      addEventListener(ev, fn) {
        if (!listeners.has(ev)) listeners.set(ev, []);
        listeners.get(ev).push(fn);
      },
      dispatch(ev, payload = {}) {
        for (const fn of listeners.get(ev) || []) fn(payload);
      },
      appendChild(c) {
        if (c.parentNode) {
          const idx = c.parentNode.children.indexOf(c);
          if (idx >= 0) c.parentNode.children.splice(idx, 1);
        }
        c.parentNode = node;
        children.push(c);
        return c;
      },
      closest(sel) {
        let cur = node;
        while (cur) {
          if ((sel === "dialog:modal" || sel === "dialog[open]") && cur.tagName === "DIALOG" && cur.open) return cur;
          if (sel === "[popover]" && cur.hasAttribute("popover")) return cur;
          cur = cur.parentNode;
        }
        return null;
      },
      querySelector: () => null,
      querySelectorAll: (sel) => {
        if (sel === ".agy-popover[popover]") return children.filter((c) => c.classList.contains("agy-popover") && c.hasAttribute("popover"));
        return [];
      },
      contains: (t) => t === node || children.some((c) => c.contains(t)),
      matches: (sel) => (sel === ":popover-open" ? node._popoverOpen : false),
      getBoundingClientRect: () => ({ left: 100, right: 400, top: 100, bottom: 500 }),
      focus(opts) { node.focusedWith = opts || {}; },
      showModal() { node.open = true; },
      close() { node.open = false; node.dispatch("close"); },
      showPopover() { node._popoverOpen = true; },
      hidePopover() {
        node._popoverOpen = false;
        node.dispatch("beforetoggle", { newState: "closed" });
        node._pendingToggle = () => node.dispatch("toggle", { newState: "closed" });
      },
    };
    return node;
  };

  const body = makeDomNode("body");
  const dlgSheet = makeDomNode("dialog", "sheet-settings");
  const triggerInside = makeDomNode("button", "trigger-inside-settings");
  const pop = makeDomNode("div", "agy-select-popover");
  const optInPop = makeDomNode("button", "opt-item");
  const fallbackSheet = makeDomNode("div", "sheet-fallback");
  delete fallbackSheet.showModal;
  delete fallbackSheet.close;
  body.appendChild(dlgSheet);
  dlgSheet.appendChild(triggerInside);
  body.appendChild(pop);
  pop.appendChild(optInPop);
  body.appendChild(fallbackSheet);

  const primCtx = {
    window: {},
    document: {
      readyState: "complete",
      body,
      getElementById: (id) => ({
        "sheet-settings": dlgSheet,
        "agy-select-popover": pop,
        "sheet-fallback": fallbackSheet,
      }[id] || null),
      querySelectorAll: (sel) => (sel.includes("dialog") && dlgSheet.open ? [dlgSheet] : []),
      addEventListener() {},
    },
    HTMLElement: { prototype: { popover: "", showPopover() {}, hidePopover() {} } },
    HTMLDialogElement: { prototype: {} }, // Simulate Safari without native closedBy to verify fallback guard
    CSS: { supports: () => true },
    Date,
    Math,
    Promise,
    WeakSet,
    Array,
    String,
    Boolean,
  };
  primCtx.window = primCtx;
  primCtx.globalThis = primCtx;
  vm.runInNewContext(uiPrimSrc, primCtx, { filename: "web/js/ui_primitives.js" });

  // AgySheet native <dialog> open + focus convergence + native/silent close + non-dialog fallback
  let sheetCloses = 0;
  primCtx.AgySheet.open("sheet-settings", { onClose: () => { sheetCloses++; } });
  assert.equal(dlgSheet.open, true);
  assert.equal(dlgSheet.classList.contains("hidden"), false);
  assert.equal(primCtx.AgySheet.isOpen("sheet-settings"), true);
  assert.equal(dlgSheet.getAttribute("tabindex"), "-1", "AgySheet.open must set tabindex=-1 when no [autofocus] child");
  assert.deepEqual({ ...dlgSheet.focusedWith }, { preventScroll: true }, "AgySheet.open must converge focus onto dialog without scroll");

  // AgyPopover inside modal <dialog>: reparents into host dialog so it is NOT inert
  let popCloses = 0;
  const openRes = primCtx.AgyPopover.open(pop, {
    anchorEl: triggerInside,
    anchorName: "--agy-select-anchor",
    placement: "below",
    align: "end",
    onClose: () => { popCloses++; },
  });
  assert.equal(openRes.opened, true);
  assert.equal(openRes.usedAnchor, true);
  assert.equal(pop.parentNode, dlgSheet, "AgyPopover.open must reparent popover into active modal <dialog> to avoid inert");
  assert.equal(pop.getAttribute("data-anchor-pos"), "below-end");

  // Safari light-dismiss fallback: clicking child [popover] outside dialog bounds must NOT dismiss dialog
  dlgSheet.dispatch("pointerdown", { target: optInPop, clientX: 200, clientY: 620 });
  dlgSheet.dispatch("pointerup", { target: optInPop, clientX: 200, clientY: 620 });
  assert.equal(dlgSheet.open, true, "Safari light-dismiss must allow clicks inside child [popover] extending beyond dialog bounds");

  // Closing popover returns it to document.body and suppresses duplicate onClose on silent close
  primCtx.AgyPopover.close(pop, { silent: true });
  assert.equal(pop.parentNode, body, "AgyPopover.close must restore popover back to document.body");
  pop._pendingToggle?.();
  assert.equal(popCloses, 0, "Silent close must not fire queued async toggle onClose");

  // Reopen inside modal dialog then close parent dialog -> evacuates popover safely back to document.body
  primCtx.AgyPopover.open(pop, { anchorEl: triggerInside, anchorName: "--agy-select-anchor", onClose: () => { popCloses++; } });
  assert.equal(pop.parentNode, dlgSheet);
  // Outside backdrop click on Safari fallback closes dialog & evacuates popover
  dlgSheet.dispatch("pointerdown", { target: dlgSheet, clientX: 10, clientY: 10 });
  dlgSheet.dispatch("pointerup", { target: dlgSheet, clientX: 10, clientY: 10 });
  assert.equal(dlgSheet.open, false);
  assert.equal(dlgSheet.classList.contains("hidden"), true);
  assert.equal(sheetCloses, 1);
  assert.equal(pop.parentNode, body, "Closing host dialog must restore reparented popover back to document.body");

  // Non-<dialog> fallback sheet open/close
  primCtx.AgySheet.open(fallbackSheet);
  assert.equal(primCtx.AgySheet.isOpen(fallbackSheet), true);
  primCtx.AgySheet.close(fallbackSheet);
  assert.equal(primCtx.AgySheet.isOpen(fallbackSheet), false);

  // 4. i18n.js strict 3-locale key parity + new copy coverage
  const i18nMod = { exports: {} };
  vm.runInNewContext(i18nSrc, { module: i18nMod, exports: i18nMod.exports, console }, { filename: "web/js/i18n.js" });
  const i18n = i18nMod.exports;
  const enKeys = Object.keys(i18n.dictEn).sort();
  const jaKeys = Object.keys(i18n.dictJa).sort();
  const zhHantKeys = Object.keys(i18n.dictZhHant).sort();
  assert.equal(enKeys.length, jaKeys.length, `dictEn (${enKeys.length}) and dictJa (${jaKeys.length}) key counts must match`);
  assert.equal(enKeys.length, zhHantKeys.length, `dictEn (${enKeys.length}) and dictZhHant (${zhHantKeys.length}) key counts must match`);
  assert.deepEqual(enKeys, jaKeys, "dictEn and dictJa must share identical key set");
  assert.deepEqual(enKeys, zhHantKeys, "dictEn and dictZhHant must share identical key set");
  for (const requiredKey of [
    "终止此后台任务？",
    "创建草稿 PR",
    "独立 Worktree 分叉",
    "正在播报…",
    "正在语音播报",
    "运行",
    "编辑指令",
  ]) {
    assert.ok(i18n.dictEn[requiredKey], `dictEn missing key: ${requiredKey}`);
    assert.ok(i18n.dictJa[requiredKey], `dictJa missing key: ${requiredKey}`);
    assert.ok(i18n.dictZhHant[requiredKey], `dictZhHant missing key: ${requiredKey}`);
  }
});

test("review regression guards: CSS syntax/layer overrides, modal enter/close/inert, top-layer toast, SW cache key & Safari <16 compat", () => {
  const html = fs.readFileSync(path.join(__dirname, "index.html"), "utf8");
  const styleCss = fs.readFileSync(path.join(__dirname, "style.css"), "utf8");
  const parityCss = fs.readFileSync(path.join(__dirname, "antigravity-parity.css"), "utf8");
  const swSrc = fs.readFileSync(path.join(__dirname, "sw.js"), "utf8");
  const uiPrimSrc = fs.readFileSync(path.join(__dirname, "js", "ui_primitives.js"), "utf8");
  const phase3Src = fs.readFileSync(path.join(__dirname, "js", "phase3.js"), "utf8");
  const msgmenuSrc = fs.readFileSync(path.join(__dirname, "js", "msgmenu.js"), "utf8");

  // 1. CSS parenthesis & brace balance across both stylesheets (guards against var(...)); typos)
  for (const [name, src] of [["style.css", styleCss], ["antigravity-parity.css", parityCss]]) {
    const stripped = src.replace(/\/\*[\s\S]*?\*\//g, "").replace(/"(?:\\.|[^"\\])*"|'(?:\\.|[^'\\])*'/g, '""');
    let paren = 0;
    let brace = 0;
    for (let i = 0; i < stripped.length; i++) {
      const ch = stripped[i];
      if (ch === "(") paren++;
      else if (ch === ")") paren--;
      else if (ch === "{") brace++;
      else if (ch === "}") brace--;
      assert.ok(paren >= 0, `${name} has unmatched closing ')' around offset ${i}`);
      assert.ok(brace >= 0, `${name} has unmatched closing '}' around offset ${i}`);
    }
    assert.equal(paren, 0, `${name} must have balanced parentheses`);
    assert.equal(brace, 0, `${name} must have balanced braces`);
    assert.doesNotMatch(src, /data-theme="nord"/, `${name} must not retain removed nord theme selectors`);
  }

  // 2. Critical @layer overrides restored in antigravity-parity.css
  assert.match(parityCss, /html\[data-kb-open\]\s+#app\.agy-app-shell/, "iOS keyboard avoidance must live in @layer layout");
  assert.match(parityCss, /#btn-send\.btn-action-circle\.stop-mode\.guarded/, "stop-mode guarded state must live in @layer components");
  assert.match(parityCss, /#app-toast\[popover\]/, "#app-toast top-layer popover styling must exist");
  assert.match(parityCss, /dialog\.agy-sheet-dialog\[open\]:not\(:modal\)/, "non-modal <dialog> fallback positioning must exist");

  // 3. Static HTML dialog upgrades + #app-toast popover="manual" + subagent detail close guard
  for (const id of ["scan-overlay", "image-viewer-modal", "dialog-btw"]) {
    assert.match(
      html,
      new RegExp(`<dialog\\b[^>]*id="${id}"[^>]*closedby="any"`),
      `#${id} must be a native <dialog closedby="any">`
    );
  }
  assert.match(msgmenuSrc, /setAttribute\(\s*["']popover["']\s*,\s*["']manual["']\s*\)/, "#app-toast must use popover=\"manual\"");
  assert.match(phase3Src, /const closeDetailSheet = \(\) => \{[\s\S]{0,220}window\.AgySheet\.close\(sd\)/);
  assert.match(phase3Src, /getElementById\("btn-sa-btw"\)[\s\S]{0,90}closeDetailSheet\(\)/);
  assert.match(phase3Src, /getElementById\("btn-sa-jump"\)[\s\S]{0,90}closeDetailSheet\(\)/);
  assert.match(phase3Src, /getElementById\("btn-sa-live-browser"\)[\s\S]{0,90}closeDetailSheet\(\)/);

  // 4. AgyModal close button must not be type="submit" (prevents Enter hijacking) & autocomplete defaults safely
  assert.match(uiPrimSrc, /<button\s+type="button"\s+class="agy-modal-close"/, ".agy-modal-close must be type=\"button\"");
  assert.doesNotMatch(uiPrimSrc, /<button\s+type="submit"[^>]*class="agy-modal-close"/);

  // 5. SW navigate cache only overwrites "/index.html" for root/index HTML responses + 1:1 asset lock with index.html
  assert.match(swSrc, /url\.pathname === "\/" \|\| url\.pathname === "\/index\.html"/, "sw.js must guard /index.html cache write by pathname");
  const htmlAssets = [...html.matchAll(/(?:href|src)="(\/(?:style|antigravity-parity)\.css\?v=\d+|\/js\/[^"]+\.(?:js|css)\?v=\d+)"/g)].map((m) => m[1]).sort();
  const swAssets = [...swSrc.matchAll(/"(\/(?:style|antigravity-parity)\.css\?v=\d+|\/js\/[^"]+\.(?:js|css)\?v=\d+)"/g)].map((m) => m[1]).sort();
  assert.deepEqual(swAssets, htmlAssets, "sw.js ASSETS must match index.html versioned CSS/JS URLs 1:1");

  // 6. Safari <16 compatibility: zero .toSorted( / .findLast( across web/js/*.js
  for (const file of fs.readdirSync(path.join(__dirname, "js")).filter((f) => f.endsWith(".js"))) {
    const content = fs.readFileSync(path.join(__dirname, "js", file), "utf8");
    assert.doesNotMatch(content, /\.toSorted\s*\(/, `${file} must not use ES2023 .toSorted()`);
    assert.doesNotMatch(content, /\.findLast\s*\(/, `${file} must not use ES2023 .findLast()`);
  }
});

test("global corner radius discipline: rectangular buttons/pills/headers follow --agy-radius-field and list cards isolate clipping", () => {
  const parityCss = fs.readFileSync(path.join(__dirname, "antigravity-parity.css"), "utf8");
  // Header buttons, compact buttons, segmented controls & action pills must follow --agy-radius-field (never hardcoded 999px or capped micro)
  assert.match(parityCss, /\.sheet-header-btn\s*\{[^}]*border-radius:\s*var\(--agy-radius-field\);/);
  assert.match(parityCss, /\.onyx-btn-xs\s*\{[^}]*border-radius:\s*var\(--agy-radius-field\);/);
  assert.match(parityCss, /\.onyx-btn-row\s*>\s*button\s*\{[^}]*border-radius:\s*var\(--agy-radius-field\);/);
  assert.match(parityCss, /\.agy-status-pill\s*\{[^}]*border-radius:\s*var\(--agy-radius-field\);/);
  assert.match(parityCss, /\.agy-active-tasks-pill\s*\{[^}]*border-radius:\s*var\(--agy-radius-field\);/);
  // List cards isolate clipping and avoid opaque square child rows punching through rounded corners on Safari
  assert.match(parityCss, /#sheet-tools\s+\.p3-list\s*\{[^}]*border-radius:\s*var\(--agy-radius-card\);[^}]*isolation:\s*isolate;/);
  assert.match(parityCss, /#sheet-tools\s+\.p3-row\s*\{[^}]*background-color:\s*transparent;/);
});

test("SVG thumbnails & lightbox render uncropped on contrast checkerboard, blank-area click closes lightbox, and global control spacing has zero negative-margin overlap", () => {
  const styleCss = fs.readFileSync(path.join(__dirname, "style.css"), "utf8");
  const parityCss = fs.readFileSync(path.join(__dirname, "antigravity-parity.css"), "utf8");
  const mediaSrc = fs.readFileSync(path.join(__dirname, "js", "media.js"), "utf8");

  // 1. SVG detection & thumbnail card markup
  const svgMd = "![lucide-folder-input.svg](/Users/demo/icons/lucide-folder-input.svg)";
  const svgHtml = media.renderMarkdown(svgMd);
  assert.match(svgHtml, /<div class="image-thumb-card is-svg" data-action="open-lightbox" data-is-svg="1"/);
  assert.match(svgHtml, /\/api\/v1\/files\/raw\?uri(?:=|&#61;)%2FUsers%2Fdemo%2Ficons%2Flucide-folder-input\.svg/);
  assert.doesNotMatch(svgHtml, /preview=thumb/, "SVG thumbnails should stream raw vector directly without raster preview=thumb");
  assert.equal(media.isSvgResource("/api/v1/files/raw?uri=%2Ftmp%2Ficon.svg&preview=1"), true);
  assert.equal(media.isSvgResource("data:image/svg+xml;base64,PHN2Zz48L3N2Zz4="), true);
  assert.equal(media.isSvgResource("/api/v1/files/raw?uri=%2Ftmp%2Fphoto.png"), false);

  // 2. CSS contrast canvas & uncropped contain rules for SVG & small icons
  assert.match(styleCss, /\.image-thumb-card\.is-svg\s+\.image-thumb-media\s*\{[^}]*--agy-svg-canvas-a/);
  assert.match(styleCss, /\.image-thumb-card\.is-svg\s+\.image-thumb-img\s*\{[^}]*object-fit:\s*contain;/);
  assert.match(styleCss, /\.image-thumb-card\.is-svg\.is-small-icon\s+\.image-thumb-img\s*\{[^}]*width:\s*64px;[^}]*height:\s*64px;/);
  assert.match(styleCss, /\.image-viewer-img\.is-svg\s*\{[^}]*--agy-svg-canvas-a/);
  assert.match(styleCss, /\.image-viewer-img\.is-svg\.is-svg-upscaled\s*\{[^}]*object-fit:\s*contain;/);

  // 3. Lightbox blank-area tap/click auto-close & SVG upscaling behavioral test
  const makeEl = (id, tag = "div") => {
    const classes = new Set();
    const listeners = {};
    const styleProps = {};
    const el = {
      id,
      tagName: tag.toUpperCase(),
      dataset: {},
      textContent: "",
      src: "",
      open: false,
      scrollTop: 0,
      classList: {
        add: (...c) => c.forEach((x) => classes.add(x)),
        remove: (...c) => c.forEach((x) => classes.delete(x)),
        contains: (c) => classes.has(c),
        toggle: (c, f) => (f === undefined ? (classes.has(c) ? classes.delete(c) : classes.add(c)) : (f ? classes.add(c) : classes.delete(c))),
      },
      style: {
        set transform(v) { styleProps.transform = v; },
        get transform() { return styleProps.transform || ""; },
        set aspectRatio(v) { styleProps["aspect-ratio"] = v; },
        get aspectRatio() { return styleProps["aspect-ratio"] || ""; },
        set cursor(v) { styleProps.cursor = v; },
        get cursor() { return styleProps.cursor || ""; },
        removeProperty(k) { delete styleProps[k]; },
      },
      addEventListener(type, fn) {
        (listeners[type] ||= []).push(fn);
      },
      dispatch(type, ev = {}) {
        const event = { target: el, currentTarget: el, preventDefault() {}, ...ev };
        for (const fn of listeners[type] || []) fn(event);
      },
      showModal() { el.open = true; },
      close() { el.open = false; },
    };
    return el;
  };

  const els = {
    "image-viewer-modal": makeEl("image-viewer-modal", "dialog"),
    "image-viewer-backdrop": makeEl("image-viewer-backdrop"),
    "image-viewer-viewport": makeEl("image-viewer-viewport"),
    "image-viewer-stage": makeEl("image-viewer-stage"),
    "image-viewer-img": makeEl("image-viewer-img", "img"),
    "image-viewer-filename": makeEl("image-viewer-filename", "span"),
    "image-viewer-meta": makeEl("image-viewer-meta", "span"),
    "image-viewer-loading": makeEl("image-viewer-loading"),
    "image-viewer-zoom-label": makeEl("image-viewer-zoom-label", "span"),
    "btn-image-viewer-close": makeEl("btn-image-viewer-close", "button"),
  };
  els["image-viewer-modal"].classList.add("hidden");

  const winListeners = {};
  let lastTempImg = null;
  class FakeImage {
    set src(v) {
      this._src = v;
      lastTempImg = this;
    }
    get src() { return this._src || ""; }
  }

  const ctx = {
    window: null,
    document: {
      getElementById: (id) => els[id] || null,
      addEventListener() {},
      querySelectorAll: () => [],
    },
    Image: FakeImage,
    URL,
    URLSearchParams,
    setTimeout: () => 0,
    clearTimeout: () => {},
    decodeURIComponent,
    encodeURIComponent,
    Date,
    Math,
    Set,
    Map,
    RegExp,
    Array,
    Object,
    String,
    Number,
    Boolean,
    console,
    addEventListener(type, fn) { (winListeners[type] ||= []).push(fn); },
  };
  ctx.window = ctx;
  ctx.window.location = { origin: "http://localhost:8080" };
  ctx.globalThis = ctx;
  vm.runInNewContext(`${mediaSrc}\nwindow.__ImageViewerManager = ImageViewerManager;`, ctx, { filename: "web/js/media.js" });

  const ivm = ctx.__ImageViewerManager;
  ivm.open("/api/v1/files/raw?uri=%2FUsers%2Fdemo%2Flucide-folder-input.svg", "lucide-folder-input.svg");
  assert.equal(els["image-viewer-modal"].classList.contains("hidden"), false, "lightbox should open");
  assert.ok(lastTempImg, "lightbox should preload image");
  lastTempImg.naturalWidth = 16;
  lastTempImg.naturalHeight = 16;
  lastTempImg.onload();
  assert.equal(els["image-viewer-img"].classList.contains("is-svg"), true, "SVG lightbox image must get .is-svg");
  assert.equal(els["image-viewer-img"].classList.contains("is-svg-upscaled"), true, "16x16 SVG must upscale cleanly in lightbox");
  assert.equal(els["image-viewer-img"].style.aspectRatio, "16 / 16");
  assert.equal(els["image-viewer-meta"].textContent, "16 × 16 px · SVG");

  // Clicking on the image itself must NOT close the lightbox
  els["image-viewer-modal"].dispatch("click", { target: els["image-viewer-img"] });
  assert.equal(els["image-viewer-modal"].classList.contains("hidden"), false, "clicking image itself must keep lightbox open");

  // Clicking blank stage area MUST close the lightbox
  els["image-viewer-modal"].dispatch("click", { target: els["image-viewer-stage"] });
  assert.equal(els["image-viewer-modal"].classList.contains("hidden"), true, "clicking blank stage area must close lightbox");
  assert.equal(els["image-viewer-img"].classList.contains("is-svg"), false, "closing lightbox must reset .is-svg");

  // Reopen and verify clicking viewport blank area also closes, while dragging does NOT close
  ivm.open("/api/v1/files/raw?uri=%2FUsers%2Fdemo%2Fphoto.png", "photo.png");
  ivm.currentScale = 2.0;
  els["image-viewer-viewport"].dispatch("mousedown", { button: 0, clientX: 100, clientY: 100 });
  for (const fn of winListeners.mousemove || []) fn({ clientX: 140, clientY: 120 });
  for (const fn of winListeners.mouseup || []) fn({});
  els["image-viewer-modal"].dispatch("click", { target: els["image-viewer-viewport"] });
  assert.equal(els["image-viewer-modal"].classList.contains("hidden"), false, "dragging zoomed image must not trigger accidental blank-area close");

  ivm.suppressBackdropClickUntil = 0;
  ivm.pointerMoved = false;
  els["image-viewer-modal"].dispatch("click", { target: els["image-viewer-viewport"] });
  assert.equal(els["image-viewer-modal"].classList.contains("hidden"), true, "clean click on viewport blank area must close lightbox");

  // 4. Global safe control spacing regression guards (zero negative-margin collapse on section headers & notes)
  assert.doesNotMatch(parityCss, /\.onyx-sec-head[\s\S]{0,180}margin:\s*4px\s+0\s+-4px/, ".onyx-sec-head must never use negative bottom margin");
  assert.doesNotMatch(parityCss, /#sheet-settings\s+\.settings-note\s*\{[^}]*margin:\s*-/, "#sheet-settings .settings-note must not use negative top margin");
  assert.match(parityCss, /#sheet-quota\s+\.quota-tab-content:not\(\.hidden\)\s*\{[^}]*display:\s*flex;[^}]*flex-direction:\s*column;[^}]*gap:\s*var\(--agy-card-gap\);/);
  assert.match(parityCss, /#sheet-tools\s+\.p3-tools-body\s*\{[^}]*display:\s*flex;[^}]*flex-direction:\s*column;[^}]*gap:\s*var\(--agy-card-gap\);/);
  assert.match(parityCss, /\.p3-form-actions\s*\{[^}]*display:\s*flex;[^}]*gap:\s*8px;/);
});

test("Finished swarm without view.json or killed workers reports Completed (not Planning) and accurate 100% Hive counts without monitor 0/1 ghost cell", async () => {
  const swarmSrc = fs.readFileSync(path.join(__dirname, "js", "swarm.js"), "utf8");

  const byId = new Map();
  const makeEl = (tag, id = "") => {
    const classes = new Set();
    const attrs = new Map();
    const el = {
      tagName: String(tag || "div").toUpperCase(),
      id,
      _html: "",
      textContent: "",
      value: "",
      disabled: false,
      style: {},
      children: [],
      parentNode: null,
      classList: {
        add: (...c) => c.forEach((x) => classes.add(x)),
        remove: (...c) => c.forEach((x) => classes.delete(x)),
        toggle: (x, f) => { if (f === undefined ? !classes.has(x) : f) classes.add(x); else classes.delete(x); },
        contains: (x) => classes.has(x),
      },
      setAttribute: (k, v) => attrs.set(k, String(v)),
      getAttribute: (k) => attrs.get(k) || null,
      removeAttribute: (k) => attrs.delete(k),
      appendChild(child) { child.parentNode = this; this.children.push(child); if (child.id) byId.set(child.id, child); return child; },
      prepend(child) { child.parentNode = this; this.children.unshift(child); if (child.id) byId.set(child.id, child); return child; },
      addEventListener() {},
      querySelector(sel) {
        if (sel.startsWith("#")) return byId.get(sel.slice(1)) || null;
        return null;
      },
      querySelectorAll() { return []; },
    };
    Object.defineProperty(el, "innerHTML", {
      get() { return this._html; },
      set(val) {
        this._html = String(val);
        for (const m of this._html.matchAll(/id="([^"]+)"/g)) {
          if (!byId.has(m[1])) byId.set(m[1], makeEl("div", m[1]));
        }
      },
    });
    if (id) byId.set(id, el);
    return el;
  };

  const viewChat = makeEl("div", "view-chat");
  const traySwarm = makeEl("div", "agy-chat-tray-swarm");
  const body = makeEl("body");
  body.appendChild(viewChat);
  body.appendChild(traySwarm);

  // Reproduces real completed swarm: no view.json, no killed members, early [done] outside limit=80 window,
  // monitor listed as roleWorker in plan.threads, coordinator closed board with [done] at seq=113.
  const finishedSnapshot = {
    cascadeId: "cid-done-507",
    coordinatorId: "cid-done-507",
    title: "节点浮层解锁检测页签",
    etag: '"done-etag-1"',
    finished: true,
    brief: {
      active: true,
      finished: true,
      coordinatorId: "cid-done-507",
      title: "节点浮层解锁检测页签",
      phase: "done",
      headline: "发布完整 50 资产的 Open-Box v0.1.507 正式版",
      workingCount: 0,
      totalMembers: 11,
      latestSeq: 113,
      attentionCount: 0,
    },
    plan: {
      goal: { title: "发布完整 50 资产的 Open-Box v0.1.507 正式版", line: "三环境验收后发布。" },
      tasks: {
        "release-prep": "前置核查",
        "release-507": "构建 50 资产",
        "verifier": "独立复核",
        "deployer": "部署热更",
        "backend-go": "Go 后端",
        "backend-node": "Node 后端",
        "frontend-ui": "前端优化",
        "icon-guard": "图标保护",
        "stitch-ui": "视觉出稿",
        "monitor": "停滞守护",
      },
      threads: [
        { id: "t-release-507", title: "v0.1.507 正式发版", goal: "发版验收", tasks: ["release-prep", "release-507", "verifier"] },
        { id: "t-delivered", title: "已完成功能与历史部署", goal: "历史交付", tasks: ["stitch-ui", "backend-go", "backend-node", "frontend-ui", "icon-guard", "deployer"] },
        { id: "t-swarm-ops", title: "团队协同与停滞守护", goal: "监控交接", tasks: ["monitor"] },
      ],
    },
    members: [
      { name: "coordinator", role: "coordinator", status: "waiting", killed: false, hasDone: true, isCurrent: true },
      { name: "release-prep", role: "worker", status: "waiting", killed: false, hasDone: true },
      { name: "release-507", role: "worker", status: "waiting", killed: false, hasDone: true },
      { name: "verifier", role: "worker", status: "waiting", killed: false, hasDone: true },
      { name: "deployer", role: "worker", status: "waiting", killed: false, hasDone: true },
      { name: "backend-go", role: "worker", status: "waiting", killed: false, hasDone: true },
      { name: "backend-node", role: "worker", status: "waiting", killed: false, hasDone: true },
      { name: "frontend-ui", role: "worker", status: "waiting", killed: false, hasDone: true },
      { name: "icon-guard", role: "worker", status: "waiting", killed: false, hasDone: true },
      { name: "stitch-ui", role: "worker", status: "waiting", killed: false, hasDone: true },
      { name: "monitor", role: "worker", roleWorker: true, status: "waiting", killed: false, hasDone: true },
    ],
    // Tail window misses stitch-ui (seq=5) and icon-guard (seq=19), and includes monitor [stall] at seq=109
    messages: [
      { seq: 109, agent: "monitor", text: "@release-507 [stall] waiting", time: "2026-12-01 18:11:02", mentions: ["release-507"] },
      { seq: 112, agent: "verifier", text: "@coordinator [done] all passed", time: "2026-12-01 18:15:07", mentions: ["coordinator"] },
      { seq: 113, agent: "coordinator", text: "[done] v0.1.507 release finished", time: "2026-12-01 18:15:32", mentions: [] },
    ],
    totalMessages: 113,
    hasMoreBefore: true,
    oldestSeq: 34,
  };

  const ctx = {
    window: { location: { hash: "#c=cid-done-507" }, matchMedia: () => ({ matches: true }), addEventListener() {} },
    document: {
      readyState: "complete",
      visibilityState: "visible",
      body,
      createElement: (tag) => makeEl(tag),
      getElementById: (id) => byId.get(id) || null,
      querySelector: (sel) => (sel.startsWith("#") ? byId.get(sel.slice(1)) || null : null),
      querySelectorAll: () => [],
      addEventListener() {},
    },
    fetch: async () => ({ ok: true, status: 200, headers: { get: () => finishedSnapshot.etag }, json: async () => finishedSnapshot }),
    t: (s) => s,
    URLSearchParams,
    Map,
    Set,
    Array,
    Object,
    String,
    Number,
    Boolean,
    RegExp,
    Math,
    Date,
    console,
    setTimeout: () => 1,
    clearTimeout: () => {},
  };
  ctx.window.window = ctx.window;
  vm.runInNewContext(swarmSrc, ctx, { filename: "web/js/swarm.js" });
  const SwarmManager = ctx.window.SwarmManager;

  SwarmManager.sync({ cascadeId: "cid-done-507", swarm: finishedSnapshot.brief });
  const badge = SwarmManager.getEntryBadgeData();
  assert.equal(badge.tone, "done", "finished swarm entry card badge must have tone=done");
  assert.equal(badge.text, "已完成", "finished swarm must never show 规划中");
  assert.equal(byId.get("swarm-pill-badge").textContent, "", "finished swarm header pill must not show misleading 0/N badge");

  SwarmManager.toggleSwarmModal(true);
  await new Promise((r) => setImmediate(r));

  const phaseLabel = byId.get("swarm-phase-label");
  assert.equal(phaseLabel.textContent, "已完成", "Swarm modal header status must display 已完成");

  SwarmManager.switchTab("graph");
  const contentHtml = byId.get("swarm-modal-content").innerHTML;
  assert.match(contentHtml, /9\/9 完成/, "Coordinator hex must show 9/9 完成 (excluding monitor roleWorker)");
  assert.match(contentHtml, />3\/3</, "Release thread hex must show 3/3");
  assert.match(contentHtml, />6\/6</, "Delivered thread hex must show 6/6 even when early [done] posts are outside limit=80");
  assert.doesNotMatch(contentHtml, />0\/1</, "System monitor-only thread must not render a 0/1 ghost cell");
  assert.doesNotMatch(contentHtml, /7\/10/, "Stale partial 7/10 count must not appear");
  assert.doesNotMatch(contentHtml, /swarm-hive-bee[^>]*is-retired/, "Completed non-killed workers must not be rendered as retired/gray");

  SwarmManager.toggleSwarmModal(false, { instant: true });
});

test("New chat draft page removes Launchpad workspace banner and quick-start cards, keeping clean PC-style welcome stage", () => {
  const html = fs.readFileSync(path.join(__dirname, "index.html"), "utf8");
  const navSrc = fs.readFileSync(path.join(__dirname, "js", "nav.js"), "utf8");
  const shellSrc = fs.readFileSync(path.join(__dirname, "js", "antigravity_shell.js"), "utf8");
  const initSrc = fs.readFileSync(path.join(__dirname, "js", "init.js"), "utf8");
  const parityCss = fs.readFileSync(path.join(__dirname, "antigravity-parity.css"), "utf8");

  assert.doesNotMatch(html, /id="settings-display-launchpad"/, "Settings must no longer expose removed Launchpad toggle");
  assert.match(initSrc, /shouldShowNewChatLaunchpad\(\)\s*\{\s*return false;\s*\}/);
  assert.match(shellSrc, /function buildPcWelcomeStageHtml\(\)/);
  assert.match(shellSrc, /今天我们一起构建什么？/);
  assert.doesNotMatch(navSrc, /class="launchpad-ws-bar"/, "nav.js must not render Launchpad workspace banner");
  assert.doesNotMatch(navSrc, /class="launchpad-grid"/, "nav.js must not render Launchpad 2x2 quick-start cards");
  assert.match(parityCss, /#view-chat #messages-stream\.messages-container:has\(> \.agy-welcome-stage\)/);
  assert.match(parityCss, /\.agy-welcome-logo\s*\{/);
  assert.match(initSrc, /addEventListener\("controllerchange"/, "init.js must auto-reload PWA when a new Service Worker takes control");
});

test("Image & media artifact routing: openMarkdownViewer opens images in ImageViewerManager via /api/v1/files/raw without hitting text endpoint", async () => {
  const mediaSrc = fs.readFileSync(path.join(__dirname, "js", "media.js"), "utf8");
  const actionsSrc = fs.readFileSync(path.join(__dirname, "js", "actions.js"), "utf8");
  const fetchCalls = [];
  const lightboxCalls = [];
  const mediaModalCalls = [];

  const ctx = {
    URL,
    URLSearchParams,
    console,
    setTimeout: () => 0,
    clearTimeout: () => {},
    window: {
      location: { origin: "http://localhost:8080", host: "localhost:8080" },
      V233: {
        openMediaPreviewModal(uri, title) {
          mediaModalCalls.push({ uri, title });
          return true;
        },
      },
    },
    document: {
      getElementById: () => null,
      addEventListener: () => {},
      createElement: () => ({}),
    },
    localStorage: { getItem: () => null, setItem: () => {}, removeItem: () => {} },
    activeCascadeId: "cid-img-test-1",
    currentTrajectories: {},
    fetch: async (url) => {
      fetchCalls.push(String(url));
      return { ok: true, json: async () => ({ content: "# ok", filename: "doc.md" }) };
    },
  };
  ctx.window.window = ctx.window;
  vm.runInNewContext(mediaSrc, ctx, { filename: "web/js/media.js" });
  ctx.window.ImageViewerManager.open = (previewUrl, title, thumbUrl, fallbackUrl) => {
    lightboxCalls.push({ previewUrl, title, thumbUrl, fallbackUrl });
  };
  vm.runInNewContext(actionsSrc, ctx, { filename: "web/js/actions.js" });

  // 1. PNG file from "已分析 zh-CN-light.png" (absolute file:// URI) routes directly to lightbox with cascade_id
  await ctx.openMarkdownViewer("file:///Users/demo/DownMan/docs/zh-CN-light.png", "zh-CN-light.png");
  assert.equal(fetchCalls.length, 0, "PNG image must never hit /api/v1/files/content text API");
  assert.equal(lightboxCalls.length, 1);
  assert.equal(lightboxCalls[0].title, "zh-CN-light.png");
  assert.match(lightboxCalls[0].previewUrl, /^\/api\/v1\/files\/raw\?.*uri=%2FUsers%2Fdemo%2FDownMan%2Fdocs%2Fzh-CN-light\.png/);
  assert.match(lightboxCalls[0].previewUrl, /cascade_id=cid-img-test-1/);
  assert.match(lightboxCalls[0].previewUrl, /preview=1/);
  assert.doesNotMatch(lightboxCalls[0].fallbackUrl, /preview=/, "fallback/download URL must preserve lossless original raw URL");

  // 2. Relative image filename still resolves with activeCascadeId
  await ctx.openMarkdownViewer("zh-CN-dark.png", "zh-CN-dark.png");
  assert.equal(fetchCalls.length, 0);
  assert.equal(lightboxCalls.length, 2);
  assert.match(lightboxCalls[1].previewUrl, /uri=zh-CN-dark\.png/);
  assert.match(lightboxCalls[1].previewUrl, /cascade_id=cid-img-test-1/);

  // 3. SVG & GIF bypass preview=1 JPEG transcoding so vectors/animations stay intact
  await ctx.openMarkdownViewer("/tmp/icon.svg", "icon.svg");
  await ctx.openMarkdownViewer("/tmp/demo.gif", "demo.gif");
  assert.equal(fetchCalls.length, 0);
  assert.doesNotMatch(lightboxCalls[2].previewUrl, /preview=/, "SVG must not use JPEG preview transcode");
  assert.doesNotMatch(lightboxCalls[3].previewUrl, /preview=/, "GIF must not use JPEG preview transcode");

  // 4. AVIF is recognized as an image resource
  assert.equal(ctx.isImageResource("/tmp/hero.avif"), true);
  assert.equal(ctx.isImageResource("/api/v1/files/raw?uri=%2Ftmp%2Fzh-CN-light.png"), true);

  // 5. PDF routes to inline media preview dialog instead of text endpoint
  await ctx.openMarkdownViewer("file:///tmp/spec.pdf", "spec.pdf");
  assert.equal(fetchCalls.length, 0, "PDF must not hit text endpoint");
  assert.equal(mediaModalCalls.length, 1);
  assert.equal(mediaModalCalls[0].title, "spec.pdf");
});

test("Queued messages move into header active-tasks pill & sheet, and right-end header chevron toggles collapsible secondary tray across all viewports", () => {
  const html = fs.readFileSync(path.join(__dirname, "index.html"), "utf8");
  const parityCss = fs.readFileSync(path.join(__dirname, "antigravity-parity.css"), "utf8");
  const chatSrc = fs.readFileSync(path.join(__dirname, "js", "chat.js"), "utf8");
  const shellSrc = fs.readFileSync(path.join(__dirname, "js", "antigravity_shell.js"), "utf8");

  // 1. Header toggle chevron (v) is no longer restricted to mobile-only and sits at far right of .agy-chat-header-main
  assert.match(html, /id="btn-agy-header-tray-toggle"\s+class="agy-icon-btn agy-header-tray-toggle"/);
  assert.doesNotMatch(html, /id="btn-agy-header-tray-toggle"[^>]*agy-mobile-only/);
  const headerMainBlock = html.slice(html.indexOf('class="agy-chat-header-main"'), html.indexOf('id="agy-chat-actions-tray"'));
  assert.ok(
    headerMainBlock.indexOf('id="agy-header-active-tasks-pill"') > 0 &&
    headerMainBlock.indexOf('id="btn-agy-header-tray-toggle"') > headerMainBlock.indexOf('id="agy-header-active-tasks-pill"'),
    "Rightmost chevron toggle must sit after the active-tasks pill inside .agy-chat-header-main"
  );

  // 2. Desktop/tablet (>= 700px) keeps .agy-chat-actions-tray collapsible instead of forcing grid-template-rows: none
  const desktopHeaderStart = parityCss.indexOf("@container app-shell (inline-size >= 700px)");
  const desktopHeaderEnd = parityCss.indexOf("/* Official neutral inline code pills", desktopHeaderStart);
  assert.ok(desktopHeaderStart > 0 && desktopHeaderEnd > desktopHeaderStart);
  const desktopHeaderCss = parityCss.slice(desktopHeaderStart, desktopHeaderEnd);
  assert.doesNotMatch(desktopHeaderCss, /\.agy-chat-actions-tray\[data-expanded="0"\]/, "Desktop header must keep secondary actions tray collapsed until v is clicked");
  assert.match(desktopHeaderCss, /\.agy-header-tray-toggle\s*\{[^}]*width:\s*30px;/);

  // 3. syncHeaderTrayLayout sets inert whenever collapsed regardless of split layout
  const syncTrayStart = shellSrc.indexOf("function syncHeaderTrayLayout()");
  const syncTrayEnd = shellSrc.indexOf("function setHeaderTrayExpanded", syncTrayStart);
  const syncTraySrc = shellSrc.slice(syncTrayStart, syncTrayEnd);
  assert.doesNotMatch(syncTraySrc, /!split\s*&&\s*!expanded/, "Collapsed tray must be inert on desktop/tablet too");
  assert.match(syncTraySrc, /if\s*\(!expanded\)\s*\{\s*tray\.setAttribute\("inert",\s*""\);/);

  // 4. Runtime check: ActiveTasksPage + LocalQueueManager hide bottom queue card and aggregate into header pill & sheet
  const makeEl = (id, tag = "div") => {
    const classes = new Set();
    const attrs = {};
    const listeners = new Map();
    return {
      id,
      tagName: tag.toUpperCase(),
      open: false,
      value: "",
      innerHTML: "",
      textContent: "",
      style: {},
      classList: {
        add: (...cs) => cs.forEach((c) => classes.add(c)),
        remove: (...cs) => cs.forEach((c) => classes.delete(c)),
        toggle: (c, force) => (force === undefined ? (classes.has(c) ? classes.delete(c) : classes.add(c)) : (force ? classes.add(c) : classes.delete(c))),
        contains: (c) => classes.has(c),
      },
      setAttribute: (k, v) => { attrs[k] = String(v); },
      getAttribute: (k) => (k in attrs ? attrs[k] : null),
      hasAttribute: (k) => k in attrs,
      replaceChildren() { this.innerHTML = ""; this.textContent = ""; },
      addEventListener(type, fn) { listeners.set(type, fn); },
      trigger(type, ev) { listeners.get(type)?.(ev); },
      showModal() { this.open = true; },
      close() { this.open = false; },
      focus() {},
      querySelector: () => null,
    };
  };

  const els = {
    "queued-messages-card": makeEl("queued-messages-card"),
    "queued-items-list": makeEl("queued-items-list"),
    "running-tasks-card": makeEl("running-tasks-card"),
    "tasks-items-list": makeEl("tasks-items-list"),
    "agy-header-active-tasks-pill": makeEl("agy-header-active-tasks-pill", "button"),
    "agy-header-active-tasks-label": makeEl("agy-header-active-tasks-label", "span"),
    "active-tasks-sheet-title": makeEl("active-tasks-sheet-title", "h1"),
    "sheet-active-tasks": makeEl("sheet-active-tasks", "dialog"),
    "active-tasks-page-body": makeEl("active-tasks-page-body"),
    "chat-input": makeEl("chat-input", "textarea"),
  };

  const chatStart = chatSrc.indexOf("const RunningTasksManager = {");
  const chatEnd = chatSrc.indexOf("// 语音连接失败后", chatStart);
  assert.ok(chatStart > 0 && chatEnd > chatStart);

  let editedText = "";
  const ctx = {
    console,
    Date,
    Math,
    Set,
    Map,
    Array,
    Number,
    String,
    Boolean,
    JSON,
    escapeHtml: (s) => String(s ?? "").replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;").replace(/"/g, "&quot;"),
    t: (s) => s,
    activeCascadeId: "cid-queue-test",
    rpc: async () => ({}),
    isCascadeRunning: () => true,
    updateChatControls: () => {},
    SubagentManager: { list: [], parentId: "" },
    localStorage: { getItem: () => null, setItem: () => {}, removeItem: () => {} },
    document: {
      getElementById: (id) => els[id] || null,
    },
    window: {
      AgyShell: { syncHeaderTrayIndicator: () => {} },
      autoResizeField: (el) => { editedText = el.value; },
    },
  };
  ctx.window.window = ctx.window;
  vm.runInNewContext(`${chatSrc.slice(chatStart, chatEnd)}\nwindow.__RTM = RunningTasksManager;\nwindow.__ATP = ActiveTasksPage;\nwindow.__LQM = LocalQueueManager;`, ctx, { filename: "web/js/chat.js" });

  const { __RTM: RTM, __ATP: ATP, __LQM: LQM } = ctx.window;
  LQM.queue = [{ id: "q1", text: "复测 http-engine-v2 报错恢复", media: [] }];
  RTM.tasks = [];
  LQM.render();

  assert.equal(els["queued-messages-card"].classList.contains("hidden"), true, "Bottom queued-messages-card must stay hidden");
  assert.equal(els["agy-header-active-tasks-pill"].classList.contains("hidden"), false, "Header tasks pill must show when queue has items");
  assert.equal(els["agy-header-active-tasks-pill"].classList.contains("is-queue-only"), true, "Queue-only pill uses amber dot class instead of spinner");
  assert.match(els["agy-header-active-tasks-label"].innerHTML, />1 队列</);

  // Add running task alongside queued item
  RTM.tasks = [{ id: "t1", stepIndex: 3, toolSummary: "复测 http-engine-v2", commandLine: "go test ./...", isDaemon: false }];
  RTM.render();
  assert.equal(els["agy-header-active-tasks-pill"].classList.contains("is-queue-only"), false);
  assert.match(els["agy-header-active-tasks-label"].innerHTML, />1 任务 · 1 队列</);
  assert.equal(els["active-tasks-sheet-title"].textContent, "任务与队列");

  // Open detail sheet and verify both running task and queued message render with blocker summary and action buttons
  ATP.open();
  const sheetHtml = els["active-tasks-page-body"].innerHTML;
  assert.match(sheetHtml, /正在执行的任务/);
  assert.match(sheetHtml, /待发送队列/);
  assert.match(sheetHtml, /等待 复测 http-engine-v2 完成后出列/);
  assert.match(sheetHtml, /data-at-queue-act="send"/);
  assert.match(sheetHtml, /data-at-queue-act="edit"/);
  assert.match(sheetHtml, /data-at-queue-act="remove"/);

  // Clicking edit inside active-tasks sheet closes the sheet and restores message into chat input
  els["active-tasks-page-body"].trigger("click", {
    target: {
      closest: (sel) => (sel === "[data-at-queue-act]" ? { getAttribute: (k) => (k === "data-at-queue-act" ? "edit" : "q1") } : null),
    },
  });
  assert.equal(els["sheet-active-tasks"].open, false, "Editing a queued item closes the tasks sheet");
  assert.equal(editedText, "复测 http-engine-v2 报错恢复", "Edited queued text populates composer input");
  assert.equal(LQM.queue.length, 0, "Edited item is dequeued");
});

test("Home 3-tab switcher (任务 | 已完成 | 项目), top-right leftward search bar & chat header inline quota pill", () => {
  const shellSrc = fs.readFileSync(path.join(__dirname, "js", "antigravity_shell.js"), "utf8");
  const cockpitSrc = fs.readFileSync(path.join(__dirname, "js", "cockpit.js"), "utf8");
  const parityCss = fs.readFileSync(path.join(__dirname, "antigravity-parity.css"), "utf8");

  // 1. Desktop >= 840px typography stepped down 1 notch while preserving mobile < 840px 14/16/18/20px
  assert.match(parityCss, /@media \(min-width: 840px\)\s*\{\s*:root\s*\{[^}]*--agy-text-sm:\s*12px;[^}]*--agy-text-base:\s*13px;[^}]*--agy-text-lg:\s*15px;/);
  assert.match(parityCss, /@media \(max-width: 839\.98px\)\s*\{\s*:root\s*\{[^}]*--agy-text-sm:\s*14px;[^}]*--agy-text-base:\s*16px;[^}]*--agy-text-lg:\s*18px;/);

  // 2. Runtime verification of normalizeHomeTab, renderCompletedList & toggleSearchBar
  const makeEl = (id) => {
    const classes = new Set(id === "agy-search-wrap" ? ["is-collapsed"] : []);
    const attrs = {};
    let blurred = false;
    let focused = false;
    return {
      id,
      value: "",
      innerHTML: "",
      textContent: "",
      style: {},
      classList: {
        add: (...cs) => cs.forEach((c) => classes.add(c)),
        remove: (...cs) => cs.forEach((c) => classes.delete(c)),
        toggle: (c, force) => (force === undefined ? (classes.has(c) ? classes.delete(c) : classes.add(c)) : (force ? classes.add(c) : classes.delete(c))),
        contains: (c) => classes.has(c),
      },
      setAttribute: (k, v) => { attrs[k] = String(v); },
      getAttribute: (k) => (k in attrs ? attrs[k] : null),
      appendChild() {},
      addEventListener() {},
      dispatchEvent() {},
      focus() { focused = true; },
      select() {},
      blur() { blurred = true; },
      get _blurred() { return blurred; },
      get _focused() { return focused; },
    };
  };

  const els = {
    "agy-sidebar-header": makeEl("agy-sidebar-header"),
    "agy-search-wrap": makeEl("agy-search-wrap"),
    "conv-search": makeEl("conv-search"),
    "btn-sidebar-search-toggle": makeEl("btn-sidebar-search-toggle"),
    "btn-agy-mobile-search": makeEl("btn-agy-mobile-search"),
    "tab-home-chats": makeEl("tab-home-chats"),
    "tab-home-completed": makeEl("tab-home-completed"),
    "tab-home-projects": makeEl("tab-home-projects"),
    "conversations-list": makeEl("conversations-list"),
    "agy-header-quota-pill": makeEl("agy-header-quota-pill"),
    "agy-header-quota-percent": makeEl("agy-header-quota-percent"),
    "agy-header-quota-icon": makeEl("agy-header-quota-icon"),
    "agy-chat-quota-pill": makeEl("agy-chat-quota-pill"),
    "agy-chat-quota-percent": makeEl("agy-chat-quota-percent"),
    "agy-chat-quota-icon": makeEl("agy-chat-quota-icon"),
  };

  const ctx = {
    window: { innerWidth: 390, addEventListener() {}, matchMedia: () => ({ matches: false }) },
    document: {
      documentElement: { style: { setProperty() {} }, setAttribute() {}, getAttribute: () => null },
      visibilityState: "visible",
      getElementById: (id) => els[id] || null,
      querySelectorAll: () => [],
      addEventListener() {},
    },
    localStorage: { getItem: () => null, setItem() {} },
    Event: class { constructor(type) { this.type = type; } },
    setTimeout: (fn) => { fn(); return 1; },
    clearTimeout() {},
    setInterval: () => 1,
    clearInterval() {},
    Date,
    Math,
    Set,
    Map,
    Array,
    Number,
    String,
    Boolean,
    Object,
    JSON,
    console,
    t: (s) => s,
  };
  ctx.window.window = ctx.window;
  vm.runInNewContext(shellSrc, ctx, { filename: "web/js/antigravity_shell.js" });

  assert.equal(ctx.window.AgyShellHelpers.normalizeHomeTab("completed"), "completed");
  ctx.window.AgyShell.setHomeTab("completed");
  assert.equal(ctx.window.AgyShell.getHomeTab(), "completed");
  assert.equal(els["tab-home-completed"].getAttribute("aria-selected"), "true");
  assert.equal(els["tab-home-projects"].getAttribute("aria-selected"), "false");
  assert.equal(els["conversations-list"].getAttribute("aria-labelledby"), "tab-home-completed");

  const nowIso = new Date().toISOString();
  const sampleItems = [
    { id: "c-run", summary: "运行中任务", status: "CASCADE_RUN_STATUS_RUNNING", lastModifiedTime: nowIso },
    { id: "c-done", summary: "已完成旧任务", status: "CASCADE_RUN_STATUS_IDLE", lastModifiedTime: nowIso, annotations: { lastUserViewTime: nowIso } },
    { id: "c-arch", summary: "已归档任务", status: "CASCADE_RUN_STATUS_IDLE", lastModifiedTime: nowIso, annotations: { archived: true } },
  ];
  ctx.window.AgyShell.renderCompletedList(els["conversations-list"], sampleItems, {});
  assert.match(els["conversations-list"].innerHTML, /已完成旧任务/);
  assert.doesNotMatch(els["conversations-list"].innerHTML, /运行中任务/);
  assert.doesNotMatch(els["conversations-list"].innerHTML, /已归档任务/);

  // Expanding and collapsing top-right search bar toggles .is-search-open & clears input
  ctx.window.AgyShell.toggleSearchBar(true);
  assert.equal(els["agy-sidebar-header"].classList.contains("is-search-open"), true);
  assert.equal(els["agy-search-wrap"].classList.contains("is-collapsed"), false);
  els["conv-search"].value = "PWA";
  ctx.window.AgyShell.toggleSearchBar(false);
  assert.equal(els["agy-sidebar-header"].classList.contains("is-search-open"), false);
  assert.equal(els["agy-search-wrap"].classList.contains("is-collapsed"), true);
  assert.equal(els["conv-search"].value, "");

  // Cockpit syncHeaderQuotaPill mirrors quota text onto both home and chat header pills
  vm.runInNewContext(cockpitSrc, ctx, { filename: "web/js/cockpit.js" });
  ctx.syncHeaderQuotaPill({
    segments: [
      { pct: 89, ratio: "2/5h", statusClass: "good" },
      { pct: 81, ratio: "5/7d", statusClass: "good" },
    ],
    statusClass: "good",
  }, "good");
  assert.equal(els["agy-header-quota-percent"].textContent, "89% 2/5h | 81% 5/7d");
  assert.equal(els["agy-chat-quota-percent"].textContent, "89% 2/5h | 81% 5/7d");
  assert.equal(els["agy-chat-quota-pill"].getAttribute("aria-label"), "89% 2/5h | 81% 5/7d");
});

test("PC composer overflow:visible, fastpick safe margins, equal-width project buttons, and PWA @ / fullwidth & IME guards", () => {
  const proxyStatic = fs.readFileSync(path.join(__dirname, "../internal/proxy/proxy_desktop_static.go"), "utf8");
  const aiAssist = fs.readFileSync(path.join(__dirname, "../internal/proxy/desktop_ai_assist.js"), "utf8");
  const html = fs.readFileSync(path.join(__dirname, "index.html"), "utf8");
  const slashSrc = fs.readFileSync(path.join(__dirname, "js/slash.js"), "utf8");
  const phase3Src = fs.readFileSync(path.join(__dirname, "js/phase3.js"), "utf8");

  // 1. PC .surface-composer MUST keep overflow: visible so native @ / slash role=listbox popups never clip
  const scBlock = proxyStatic.match(/\.surface-composer,\s*\.surface-composer:not\(\.agy-floating-composer-pill\)\s*\{[\s\S]*?\}/);
  assert.ok(scBlock, "expected .surface-composer block in proxy_desktop_static.go");
  assert.match(scBlock[0], /overflow:\s*visible\s*!important;/);
  assert.doesNotMatch(scBlock[0], /overflow:\s*hidden/);

  // 2. PC .agy-fastpick top bar has uniform 8px safe inner padding so corner buttons never touch rounded border
  assert.match(proxyStatic, /\.agy-fastpick\s*>\s*\.box-border\s*>\s*div\.flex[\s\S]*?padding:\s*8px !important;/);

  // 3. PC project folder modal buttons use symmetric 2-column grid (50/50 centered)
  assert.match(aiAssist, /btnRow\.style\.gridTemplateColumns = "repeat\(2, minmax\(0, 1fr\)\)"/);

  // 4. PWA #slash-picker sits outside & above .agy-composer-frame (never cramped inside its border)
  const slashPos = html.indexOf('id="slash-picker"');
  const framePos = html.indexOf('class="ios-input-bar agy-composer-frame"');
  assert.ok(slashPos > 0 && framePos > 0 && slashPos < framePos, "#slash-picker must precede .agy-composer-frame");

  // 5. PWA slash.js recognizes both ASCII "/" and fullwidth "／" and strips cleanly
  const slashCtx = { window: {}, document: undefined, Map, Set, Array, Object, String, Number, Boolean, RegExp, Math, Date, console };
  vm.runInNewContext(slashSrc, slashCtx, { filename: "web/js/slash.js" });
  assert.deepEqual({ ...slashCtx.matchSlashAtCursor("／pl", 3) }, { slashIndex: 0, endIndex: 3, query: "pl" });
  assert.deepEqual({ ...slashCtx.stripSlashAtCursor("hello ／goal world", 11) }, { text: "hello world", cursor: 6 });

  // 6. PWA phase3.js recognizes both ASCII "@" and fullwidth "＠" and forwards draft workspaceUri
  assert.match(phase3Src, /prefix\.lastIndexOf\("@"\),\s*prefix\.lastIndexOf\("\\uFF20"\)/);
  assert.match(phase3Src, /activeDraftSession && activeDraftSession\.uri/);

  // 7. Open-Box deep slate-blue 4-tier dark surface hierarchy (distinct shell/canvas/card/modal levels)
  const parityCss = fs.readFileSync(path.join(__dirname, "antigravity-parity.css"), "utf8");
  assert.match(proxyStatic, /--sidebar:\s*#131c2e !important;/);
  assert.match(proxyStatic, /--background:\s*#1e293b !important;/);
  assert.match(proxyStatic, /--card:\s*#263449 !important;/);
  assert.match(proxyStatic, /--popover:\s*#2b3b52 !important;/);
  assert.match(parityCss, /--agy-shell:\s*#131c2e;/);
  assert.match(parityCss, /--agy-surface:\s*#1e293b;/);
  assert.match(parityCss, /--agy-card-bg:\s*#263449;/);
  assert.match(parityCss, /--agy-elevated:\s*#2b3b52;/);

  // 8. Split-view #view-chat overrides .view width:100% with width:auto + --safe-right margin,
  //    and chat.js suppresses transient internal API retry errors (without shouldShowUser:true) & cleared error steps.
  const chatJs = fs.readFileSync(path.join(__dirname, "js/chat.js"), "utf8");
  assert.match(parityCss, /#view-chat\.agy-workspace-sheet\.active\s*\{[\s\S]*?width:\s*auto;[\s\S]*?calc\(8px \+ var\(--safe-right\)\)/);
  assert.match(chatJs, /s\.status === "CORTEX_STEP_STATUS_CLEARED"/);
  assert.match(chatJs, /low\.includes\("api error \(attempt "\)/);
  assert.match(chatJs, /nestedErr\?\.userErrorMessage/);
  assert.match(proxyStatic, /\.agy-inset-shell\s*\{[\s\S]*?--card-gap:\s*8px !important;/);
  assert.match(proxyStatic, /\[data-side-panel-docked\][\s\S]*?\[data-main-content-body\][\s\S]*?--card-gap-right:\s*0px !important;/);
  assert.match(proxyStatic, /\[data-side-panel-body\][\s\S]*?--card-gap-left:\s*0px !important;[\s\S]*?--card-gap-right:\s*var\(--card-gap\) !important;/);
  assert.match(proxyStatic, /\[data-main-content-body\],\s*\.agy-inset-shell \.agy-sheet\[data-sheet-inset\] \[data-side-panel-body\]\s*\{\s*margin:\s*0 var\(--card-gap-right\) var\(--card-gap\) var\(--card-gap-left\) !important;/);
  assert.doesNotMatch(proxyStatic, /margin:\s*0 10px 10px 10px !important;/);

  // 9. Document viewer & chat Markdown heading scale stays calibrated (18px/16px/15px/14px) instead of oversized browser UA 2em/1.5em
  assert.match(parityCss, /#sheet-markdown-viewer \.md-viewer-markdown h1[\s\S]*?font-size:\s*18px;/);
  assert.match(parityCss, /#sheet-markdown-viewer \.md-viewer-markdown h2[\s\S]*?font-size:\s*16px;/);
  assert.match(parityCss, /#sheet-markdown-viewer \.md-viewer-markdown h3[\s\S]*?font-size:\s*15px;/);
  assert.match(parityCss, /#view-chat \.markdown-body h1[\s\S]*?font-size:\s*18px;/);
  assert.match(parityCss, /#view-chat \.markdown-body h2[\s\S]*?font-size:\s*16px;/);

  // 10. PC-parity @ mention grouping (Browse: Rules/Conversations + Plugins) & wide-screen workspace-fitted sheets synced with sidebar collapse
  assert.match(phase3Src, /replaceActiveAtMentionAtCursor/);
  assert.match(phase3Src, /p3-mention-group-title/);
  assert.match(phase3Src, /item\.type === "browse" && item\.insertText/);
  assert.match(parityCss, /--agy-split-sidebar-w:\s*236px;/);
  assert.match(parityCss, /--agy-split-sidebar-w:\s*260px;/);
  assert.match(parityCss, /html\[data-sidebar-collapsed="1"\] dialog#sheet-markdown-viewer\.agy-sheet-dialog/);
  const uiPrimSrc = fs.readFileSync(path.join(__dirname, "js/ui_primitives.js"), "utf8");
  assert.match(uiPrimSrc, /data-workspace-sheet/);
  assert.match(uiPrimSrc, /_setDialogClosedBy\(dlg,\s*"none"\)/);
  assert.match(uiPrimSrc, /closeWorkspaceSheets/);
  assert.match(parityCss, /#agy-sidebar-header \.agy-header-search-bar \.search-capsule\s*\{[\s\S]*?height:\s*var\(--agy-btn-h\);/);
  assert.match(parityCss, /#btn-agy-new-chat\.agy-new-chat-btn\s*\{[\s\S]*?height:\s*var\(--agy-btn-h\);/);
  assert.match(parityCss, /@container app-shell \(inline-size >= 700px\)[\s\S]*?#btn-agy-new-chat\.agy-new-chat-btn\s*\{[\s\S]*?height:\s*var\(--agy-btn-h\);[\s\S]*?\.search-capsule\s*\{[\s\S]*?height:\s*var\(--agy-btn-h\);/);

  // 11. Global Open-Box dark palette unity across PC injected popovers/modals & PWA overlays/embeds (no legacy pure charcoal #141519/#1d1f25/#18191e/#151619/#131313/#2c2c30/#0f1117)
  const draftsJs = fs.readFileSync(path.join(__dirname, "../internal/proxy/desktop_drafts_sync.js"), "utf8");
  const powerToolsJs = fs.readFileSync(path.join(__dirname, "../internal/proxy/desktop_power_tools.js"), "utf8");
  const tasksTabGo = fs.readFileSync(path.join(__dirname, "../internal/proxy/desktop_tasks_tab_script.go"), "utf8");
  const aiAssistJs = fs.readFileSync(path.join(__dirname, "../internal/proxy/desktop_ai_assist.js"), "utf8");
  const styleCssSrc = fs.readFileSync(path.join(__dirname, "style.css"), "utf8");
  const mediaJsSrc = fs.readFileSync(path.join(__dirname, "js/media.js"), "utf8");
  const shellJsSrc = fs.readFileSync(path.join(__dirname, "js/antigravity_shell.js"), "utf8");
  const v233JsSrc = fs.readFileSync(path.join(__dirname, "js/v233.js"), "utf8");

  assert.match(draftsJs, /--mgy-dr-surface:\s*#2b3b52;/);
  assert.match(draftsJs, /--mgy-dr-card-bg:\s*#223045;/);
  assert.doesNotMatch(draftsJs, /#141519|#1d1f25/i);
  assert.match(powerToolsJs, /--mgy-popover:\s*#2b3b52;/);
  assert.doesNotMatch(powerToolsJs, /#1d1f26|#18191e/i);
  assert.match(tasksTabGo, /background:\s*var\(--popover,\s*#2B3B52\);/);
  assert.doesNotMatch(tasksTabGo, /background:\s*var\(--card,\s*#18181B\);/);
  assert.doesNotMatch(aiAssistJs, /#151619|#111214/i);
  assert.doesNotMatch(proxyStatic, /#131313/);
  assert.match(proxyStatic, /#mgy-drafts-popover/);
  assert.doesNotMatch(styleCssSrc, /--glass-bg:\s*#2c2c30|--ios-secondary-bg:\s*#1c1c1e|background:\s*#151519|rgba\(36,\s*36,\s*38,|rgba\(32,\s*32,\s*34,/);
  assert.match(mediaJsSrc, /--background:\s*\$\{paletteDark \? "#1e293b"/);
  assert.match(mediaJsSrc, /--card:\s*\$\{paletteDark \? "#263449"/);
  assert.match(shellJsSrc, /isDark \? "#1e293b" : "#ffffff"/);
  assert.match(shellJsSrc, /isDark \? "#131c2e" : "#fafafa"/);
  assert.match(v233JsSrc, /isDark \? "#131c2e" : "#fafafa"/);

  // 12. Prompt jump stepper buttons strictly match #btn-send size (36x36), align flush with composer outer right border,
  //     and ALL interactive controls (PC & PWA buttons/switches/steppers) follow --agy-radius-field instead of hardcoded 999px/50%
  assert.match(parityCss, /#prompt-jump-stepper\.prompt-jump-stepper\s*\{[\s\S]*?right:\s*max\(var\(--agy-stack-pad-x,\s*14px\),\s*\(100% - var\(--agy-chat-col-max,\s*760px\)\) \/ 2\);/);
  assert.match(parityCss, /#prompt-jump-stepper \.pjs-btn\s*\{[\s\S]*?width:\s*36px;[\s\S]*?height:\s*36px;[\s\S]*?border-radius:\s*var\(--agy-radius-field\);/);
  assert.match(parityCss, /#btn-send\.btn-action-circle[\s\S]*?border-radius:\s*var\(--agy-radius-field\);/);
  assert.doesNotMatch(parityCss, /#btn-send\.btn-action-circle[\s\S]{0,220}border-radius:\s*(?:999px|50%)/);
  assert.match(tasksTabGo, /button\.rounded-full:not\(\[role='radio'\]\)/);
  assert.match(tasksTabGo, /button\.agy-send-button,/);
  assert.match(tasksTabGo, /\[data-testid='send-button'\],/);
  assert.match(tasksTabGo, /\[data-testid='voice-live-pill'\],/);
  assert.match(tasksTabGo, /\[data-testid='input-cancel-button'\],/);
  assert.match(tasksTabGo, /\.rounded-full:has\(> button\),/);
  assert.match(tasksTabGo, /\.surface-composer button,/);

  // 13. Mobile/PWA rendered radius tokens scale proportionally on body (1.3x) to match PC visual roundness at identical globalCornerRadius
  assert.match(parityCss, /body\s*\{[\s\S]*?--agy-radius-field:\s*min\(32px,\s*calc\(var\(--agy-radius-base,\s*18px\) \* 1\.3\)\);/);
  assert.match(parityCss, /#btn-send\.btn-action-circle[\s\S]*?box-sizing:\s*border-box;/);
  assert.match(parityCss, /\.agy-composer-box\s*\{[\s\S]*?border-radius:\s*0 0 max\(0px, calc\(var\(--agy-radius-panel\) - 1px\)\) max\(0px, calc\(var\(--agy-radius-panel\) - 1px\)\);/);

  // 14. Borderless project groups & symmetrical 8px top/bottom sidebar list insets across mobile & desktop
  assert.doesNotMatch(parityCss, /\.agy-proj-group\s*\{[^}]*border-bottom:\s*1px solid/);
  assert.doesNotMatch(parityCss, /\.agy-tree-item\s*\{[^}]*border-top:\s*1px solid/);
  assert.match(parityCss, /#conversations-list\.agy-sidebar-scroll\.conversations-list\s*\{[\s\S]*?padding:\s*8px 8px 8px;/);

  // 15. Wide-screen split/collapsed PWA must always keep #view-chat interactive (pointer-events: auto) even without .active class,
  //     and keep sidebar utility links in a 1-row 2-column grid matching mobile
  assert.match(
    parityCss,
    /@container app-shell \(inline-size >= 700px\)[\s\S]*?#view-chat\.agy-workspace-sheet,\s*#view-chat\.agy-workspace-sheet\.active\s*\{[^}]*pointer-events:\s*auto;/,
    "wide-screen #view-chat.agy-workspace-sheet must override style.css pointer-events:none to prevent collapsed-sidebar cold-boot deadlock"
  );
  assert.match(shellJsSrc, /chatView\.inert = false;\s*chatView\.style\.pointerEvents = "auto";/);

  // 16. Wide-screen right inset card (#agy-workspace-card) and all embedded sheets sit strictly below the 52px top header bar
  //     aligned with the top edge of "+ 新建对话" (Antigravity desktop parity), keeping sidebar collapse/expand in the top bar
  //     and never injecting conflicting expand icons next to card back buttons.
  const chatHeaderPos = html.indexOf('id="agy-chat-header"');
  const workspaceCardPos = html.indexOf('id="agy-workspace-card"');
  const messagesStreamPos = html.indexOf('id="messages-stream"');
  const bottomStackPos = html.indexOf('id="chat-bottom-stack"');
  assert.ok(
    chatHeaderPos > 0 && workspaceCardPos > chatHeaderPos && messagesStreamPos > workspaceCardPos && bottomStackPos > messagesStreamPos,
    "#agy-workspace-card must follow #agy-chat-header and wrap #messages-stream + #chat-bottom-stack"
  );
  assert.match(parityCss, /#agy-workspace-card\.agy-workspace-card\s*\{[\s\S]*?border-radius:\s*var\(--agy-radius-panel\);[\s\S]*?border:\s*1px solid var\(--agy-card-edge\);/);
  assert.match(parityCss, /--agy-split-topbar-h:\s*52px;/);
  assert.match(parityCss, /html\[data-header-tray-open="1"\]\s*\{\s*--agy-split-topbar-h:\s*96px;\s*\}/);
  assert.match(parityCss, /top:\s*calc\(var\(--agy-split-topbar-h\) \+ var\(--agy-split-safe-top\)\);/);
  assert.match(parityCss, /#view-chat > #swarm-modal\.swarm-page-overlay\s*\{[\s\S]*?top:\s*calc\(var\(--agy-split-topbar-h\) \+ var\(--agy-split-safe-top\)\);/);
  assert.doesNotMatch(parityCss, /agy-sheet-sidebar-expand/, "cards must not render duplicate sidebar-expand icons next to back buttons");
  assert.doesNotMatch(uiPrimSrc, /_ensureSheetSidebarExpandBtn|agy-sheet-sidebar-expand/, "ui_primitives must not inject sidebar-expand buttons into sheet headers");
  assert.match(shellJsSrc, /data-header-tray-open/);
  assert.match(chatJs, /ActiveTasksPage[\s\S]*?window\.AgySheet\.open\(sheet\)/);

  // 17. Clicking composer dropdown triggers (Model / Permission / + / Host / Project / Branch) while cursor is inside #chat-input
  //     must blur #chat-input instead of trapping focus & summoning/pinning the Android/iOS soft keyboard over the menu,
  //     and above-* anchored menus must not flip-block underneath the bottom bar / soft keyboard.
  const initJs = fs.readFileSync(path.join(__dirname, "js/init.js"), "utf8");
  const modelsJs = fs.readFileSync(path.join(__dirname, "js/models.js"), "utf8");
  assert.match(initJs, /if \(isMenuTriggerButton\(btn\)\) \{\s*(?:\/\/[^\n]*\n\s*)*blurChatInputForMenu\(\);\s*return;\s*\}/);
  assert.match(initJs, /if \(isMenuTriggerButton\(btn\)\) \{\s*if \(!isKeyboardVisuallyOpen\(\)\) \{[\s\S]*?blurChatInputForMenu\(\);/);
  assert.match(initJs, /if \(opensAutoPopover\) \{[\s\S]*?blurChatInputForMenu\(\);\s*setTimeout\(\(\) => fireDirectButtonClick\(btn\), 0\);/);
  assert.match(modelsJs, /function openWebModelPicker\(anchorEl\)\s*\{\s*const chatInput = document\.getElementById\("chat-input"\);[\s\S]*?chatInput\.blur\(\)/);
  assert.match(modelsJs, /function bindWebModelPickerViewportSync\(\)/);
  assert.match(phase3Src, /openPermMenu\([\s\S]*?chatInput\.blur\(\)/);
  assert.match(shellJsSrc, /function openAnchoredPopover\([\s\S]*?chatInput\.blur\(\)/);
  assert.match(parityCss, /#model-picker-overlay \.agy-model-card\[data-anchor-pos="above-start"\][\s\S]*?position-try-fallbacks:\s*flip-inline;/);
  assert.match(parityCss, /\.agy-popover\[data-anchor-pos="above-end"\][\s\S]*?position-try-fallbacks:\s*flip-inline;/);

  // 18. All workspace card content (messages stream, agent/user rows, tool summary, trust banner, and prompt jump stepper)
  //     aligns flush with the left & right outer borders of the composer dock via shared --agy-stack-pad-x & --agy-chat-col-max.
  assert.match(parityCss, /#view-chat #messages-stream\.messages-container\s*\{\s*padding:\s*20px var\(--agy-stack-pad-x, 14px\) 28px;/);
  assert.match(parityCss, /#view-chat \.message-row\.agent\s*\{\s*padding-left:\s*0;\s*padding-right:\s*0;\s*\}/);
  assert.match(parityCss, /#view-chat \.message-row\.agent \.bubble,\s*#view-chat \.message-row\.agent \.message-bubble\s*\{[\s\S]*?padding:\s*4px 0;/);
  assert.match(parityCss, /#view-chat \.focus-tool-summary\s*\{\s*padding:\s*4px 0;\s*\}/);
  assert.match(parityCss, /#view-chat #workspace-trust-banner\.workspace-trust-banner\s*\{[\s\S]*?width:\s*min\(var\(--agy-chat-col-max,\s*760px\)/);

  // 19. PWA composer top-right collapse button (#btn-composer-collapse) shrinks composer into a single row,
  //     and wide-screen workspace card top-right fullscreen button (#btn-workspace-fullscreen) expands full-bleed
  //     and restores previous sidebar mode when minimized.
  assert.match(html, /id="btn-composer-collapse"[^>]*class="agy-ctx-collapse-btn"/);
  assert.match(html, /id="btn-workspace-fullscreen"[^>]*class="agy-icon-btn agy-card-fullscreen-btn agy-desktop-only"/);
  assert.ok(
    html.indexOf('id="agy-context-bar"') < html.indexOf('id="btn-composer-collapse"') &&
    html.indexOf('id="btn-composer-collapse"') < html.indexOf('id="agy-composer-box"'),
    "#btn-composer-collapse must sit at the right end of #agy-context-bar"
  );
  assert.match(parityCss, /#agy-composer-frame\.is-collapsed \.agy-composer-box\s*\{\s*display:\s*none;\s*\}/);
  assert.match(parityCss, /#app\.agy-app-shell\[data-workspace-fullscreen="1"\] #agy-chat-header\.agy-chat-header\s*\{\s*display:\s*none;\s*\}/);
  assert.match(parityCss, /#btn-workspace-fullscreen\.agy-card-fullscreen-btn\s*\{[\s\S]*?right:\s*max\(var\(--agy-stack-pad-x, 14px\), \(100% - var\(--agy-chat-col-max, 760px\)\) \/ 2\);[\s\S]*?width:\s*36px;[\s\S]*?height:\s*36px;/);
  assert.match(parityCss, /#app\.agy-app-shell\[data-workspace-fullscreen="1"\] #agy-workspace-card\.agy-workspace-card\s*\{[\s\S]*?border:\s*none;[\s\S]*?border-radius:\s*0;/);
  assert.match(shellJsSrc, /function toggleComposerCollapsed\(\)/);
  assert.match(shellJsSrc, /function toggleWorkspaceFullscreen\(\)/);
  assert.match(shellJsSrc, /function syncFullscreenButtons\(\)/);
  assert.match(html, /id="btn-md-viewer-fullscreen"[^>]*data-agy-fullscreen-toggle="1"/);
  assert.match(html, /id="btn-expand-fullscreen"[^>]*data-agy-fullscreen-toggle="1"/);
  assert.match(uiPrimSrc, /function _ensureSheetFullscreenBtn\(dlg\)/);

  // 20. Model picker wide-screen thinking effort submenu anchors alongside its parent model row
  //     and multi-level models require clicking the model first to reveal effort options, then selecting an effort to commit & close.
  assert.match(modelsJs, /function positionWebModelSubmenu\(overlay,\s*cardEl\)/);
  assert.match(modelsJs, /function syncWideCascadeSubmenu\(overlay\)/);
  assert.match(modelsJs, /subEl\.style\.top\s*=\s*`\$\{Math\.round\(finalTop\)\}px`;\s*subEl\.style\.bottom\s*=\s*"auto";/);
  assert.doesNotMatch(modelsJs, /btn\.addEventListener\("mouseenter"/, "wide model picker rows must not steal submenu on hover before click");
  assert.match(modelsJs, /if \(isWideCascade\)\s*\{\s*(?:\/\/[^\n]*\n\s*)*webPickerState\.expandedIdx\s*=\s*idx;\s*syncWideCascadeSubmenu\(overlay\);/);
  assert.match(parityCss, /\.agy-mp-row\.is-expanded:not\(\.is-active\)/);
  assert.match(parityCss, /@keyframes agy-sub-pop-right/);
  assert.match(parityCss, /\.agy-sheet-fullscreen-btn\s*\{[\s\S]*?display:\s*none;/);
  assert.match(parityCss, /@media \(min-width: 700px\)[\s\S]*?\.agy-sheet-fullscreen-btn\s*\{\s*display:\s*inline-flex;\s*\}/);

  // 21. Compact thinking-effort submenu width, wider model card (404px) with active check after model name/tag,
  //     removed quota footer row in model picker, and frameless desktop/tablet chat header tray.
  assert.match(parityCss, /\.agy-effort-submenu\s*\{[^}]*width:\s*max-content;[^}]*min-width:\s*118px;[^}]*max-width:\s*152px;/);
  assert.match(modelsJs, /Math\.min\(404,\s*window\.innerWidth\s*-\s*hMargin\s*\*\s*2\)/);
  assert.match(modelsJs, /<span class="agy-mp-row-main">[\s\S]*?\$\{tagHtml\}[\s\S]*?\$\{activeCheckHtml\}[\s\S]*?<\/span>/);
  assert.doesNotMatch(modelsJs, /data-mp-action="quota"/, "model picker must not render the redundant quota usage footer row");
  assert.match(parityCss, /@container app-shell \(inline-size >= 700px\)[\s\S]*?\.agy-chat-header-right\s*\{[^}]*background-color:\s*transparent;[^}]*border:\s*none;[^}]*box-shadow:\s*none;/);

  // 22. Unified PWA button heights (--agy-btn-h / --agy-btn-h-sm), square/circular automation icon buttons,
  //     inline plugin enabled badge after title, and safe MCP states parsing + 404 RPC fallback.
  assert.match(parityCss, /--agy-btn-h:\s*32px;[\s\S]*?--agy-btn-h-sm:\s*32px;/);
  const idxPrimary = parityCss.indexOf("\n.onyx-btn-primary {");
  const idxDanger = parityCss.indexOf("\n.onyx-btn-danger {");
  const idxSecondary = parityCss.indexOf("\n.onyx-btn-secondary {");
  const idxXs = parityCss.indexOf("\n.onyx-btn-xs {");
  assert.ok(
    idxPrimary > 0 && idxDanger > idxPrimary && idxSecondary > idxDanger && idxXs > idxSecondary,
    ".onyx-btn-xs must be declared after .onyx-btn-primary, .onyx-btn-danger, and .onyx-btn-secondary so compact sizes are never overridden"
  );
  assert.match(parityCss, /#sheet-tools \.p3-mini-btn\.p3-auto-icon-btn,\s*\.p3-auto-icon-btn\s*\{[^}]*width:\s*var\(--agy-btn-h-sm\);[^}]*height:\s*var\(--agy-btn-h-sm\);[^}]*padding:\s*0;[^}]*aspect-ratio:\s*1\s*\/\s*1;/);
  assert.match(parityCss, /#sheet-tools \.p3-auto-prompt-btn\s*\{[^}]*height:\s*var\(--agy-btn-h-sm\);/);
  assert.match(parityCss, /#sheet-tools \.p3-auto-manual-btn\s*\{[^}]*height:\s*var\(--agy-btn-h-sm\);/);
  assert.match(phase3Src, /<div class="p3-row-title p3-row-title-inline">\s*<span>\$\{escapeHtml\(pl\.name \|\| pl\.id \|\| ""\)\}<\/span>\s*<span class="p3-badge onyx-badge-muted">\$\{pl\.enabled === false \? "停用" : "启用"\}<\/span>\s*<\/div>/);
  assert.match(phase3Src, /if \(res\.status === 404 && typeof rpc === "function"\)\s*\{\s*data = await rpc\("GetMcpServerStates", \{\}\);/);
  assert.match(phase3Src, /const readJsonSafe = async \(res\) => \{/);
  assert.match(parityCss, /#view-chat #messages-stream\.messages-container\s*\{[^}]*gap:\s*4px;[^}]*scrollbar-gutter:\s*stable both-edges;/);
  assert.match(parityCss, /#view-chat \.message-row\.tool-batch-row,\s*#view-chat \.message-row\.focus-indicator-row\s*\{\s*padding:\s*0;\s*\}/);
  assert.match(parityCss, /#view-chat \.message-row\.user\s*\{\s*margin-top:\s*16px;\s*margin-bottom:\s*16px;\s*\}/);
  assert.match(parityCss, /#view-chat \.bubble-text > :last-child,[\s\S]*?#view-chat \.markdown-body li:last-child\s*\{\s*margin-bottom:\s*0;\s*\}/);
  assert.match(parityCss, /#view-chat \.bubble-text li\s*\{\s*font-size:\s*var\(--agy-text-base\);\s*line-height:\s*1\.75;\s*margin-bottom:\s*6px;\s*\}/);

  // 23. Unified 8px card inner/outer spacing (--agy-card-pad / --agy-card-gap),
  //     next-page sheet title matching parent .agy-crumb-title size (--agy-text-base),
  //     and live #agy-workspace-card edge sync eliminating top/side drift.
  assert.match(parityCss, /--agy-card-pad:\s*8px;\s*--agy-card-gap:\s*8px;/);
  assert.match(parityCss, /\.agy-context-bar\s*\{[^}]*padding:\s*var\(--agy-card-pad\);/);
  assert.match(parityCss, /\.agy-composer-box\s*\{[^}]*padding:\s*var\(--agy-card-pad\);/);
  assert.match(parityCss, /\.agy-anchor-popover\s*\{[^}]*padding:\s*var\(--agy-card-pad\);/);
  assert.match(parityCss, /\.agy-pop-branch-create\s*\{[^}]*padding:\s*var\(--agy-card-pad\) 0;/);
  assert.match(parityCss, /\.sheet-title\s*\{[^}]*font-size:\s*var\(--agy-text-base\);/);
  assert.match(parityCss, /\.v233-dialog-title\s*\{[^}]*font-size:\s*var\(--agy-text-base\);/);
  assert.match(parityCss, /\.swarm-page-title\s*\{[^}]*font-size:\s*var\(--agy-text-base\);/);
  assert.match(parityCss, /html\[data-workspace-card-synced="1"\]:not\(\[data-workspace-fullscreen="1"\]\)\s+dialog\.ios-sheet-overlay\.agy-sheet-dialog[\s\S]*?top:\s*var\(--agy-card-top\);/);
  assert.match(uiPrimSrc, /function _syncWorkspaceCardInsets\(\)/);

  // 24. Global 32px desktop button height alignment (including sidebar CTA & utility strip),
  //     back button sized to match topbar search icon (30x30 desktop / 32x32 mobile, 16px SVG),
  //     8px sidebar & task item & composer input insets across all cards/components.
  assert.match(parityCss, /\.agy-utility-links\s*\{[^}]*height:\s*var\(--agy-btn-h\);/);
  assert.match(parityCss, /\.agy-textfield-wrap\.textfield-wrapper\s*\{[^}]*padding:\s*0;/);
  assert.match(parityCss, /#chat-input\s*\{\s*font-size:\s*var\(--agy-text-base\);\s*line-height:\s*1\.55;\s*min-height:\s*28px;\s*padding:\s*0;\s*\}/);
  assert.match(parityCss, /\.agy-page-back-btn,\s*button\.agy-page-back-btn,\s*\.sheet-header-btn\.agy-page-back-btn,\s*\.v233-dialog-close\.agy-page-back-btn\s*\{[^}]*width:\s*32px;\s*height:\s*32px;/);
  assert.match(parityCss, /\.agy-page-back-btn svg,[\s\S]*?width:\s*16px;\s*height:\s*16px;/);
  assert.match(parityCss, /@media \(min-width: 700px\)[\s\S]*?\.agy-page-back-btn,\s*button\.agy-page-back-btn,\s*\.sheet-header-btn\.agy-page-back-btn,\s*\.v233-dialog-close\.agy-page-back-btn\s*\{\s*width:\s*30px;\s*height:\s*30px;/);
  assert.match(parityCss, /@container app-shell \(inline-size >= 700px\)[\s\S]*?\.agy-sidebar-top-controls\s*\{\s*padding:\s*var\(--agy-card-pad\);\s*gap:\s*var\(--agy-card-gap\);/);
  assert.match(parityCss, /@container app-shell \(inline-size >= 700px\)[\s\S]*?\.agy-sidebar-footer\s*\{\s*padding:\s*var\(--agy-card-pad\);\s*\}/);
  assert.match(parityCss, /\.agy-tree-item\s*\{[^}]*min-height:\s*38px;[^}]*padding:\s*var\(--agy-card-pad\);/);
  assert.match(parityCss, /\.agy-tree-item-trail\s*\{[^}]*min-width:\s*22px;[^}]*min-height:\s*22px;/);
  assert.match(parityCss, /@container app-shell \(inline-size >= 700px\)[\s\S]*?\.agy-tree-item\s*\{\s*min-height:\s*38px;/);
});
