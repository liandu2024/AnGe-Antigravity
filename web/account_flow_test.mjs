import test from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import vm from "node:vm";

const read = file => readFileSync(new URL(file, import.meta.url), "utf8");
const flush = () => new Promise(resolve => setImmediate(resolve));
const member = { username: "alice", role: "user", has_any_access: true };
const response = (body, status = 200) => ({ status, ok: status < 400, json: async () => body });

function element() {
  const classes = new Set();
  const listeners = {};
  const nodes = new Map();
  const attributes = new Map();
  return {
    children: [], value: "", style: {}, innerHTML: "",
    classList: {
      add(name) { classes.add(name); },
      remove(name) { classes.delete(name); },
      toggle(name, on) { if (on) classes.add(name); else classes.delete(name); },
      contains(name) { return classes.has(name); },
    },
    addEventListener(name, callback) { listeners[name] = callback; },
    dispatch(name = "click") { return listeners[name]({ preventDefault() {} }); },
    setAttribute(key, value) { attributes.set(key, value); },
    getAttribute(key) { return attributes.get(key); },
    focus() {},
    reset() { this.resetCount = (this.resetCount || 0) + 1; },
    appendChild(child) { this.children.push(child); child.parentNode = this; },
    insertBefore(child) { this.appendChild(child); },
    set textContent(value) { this.text = value; this.children.length = 0; },
    querySelectorAll() { return []; },
    querySelector(selector) {
      const name = selector.startsWith("#") ? selector.slice(1) : selector.slice(1, -1);
      if (!this.innerHTML.includes(name)) return null;
      if (!nodes.has(selector)) nodes.set(selector, element());
      return nodes.get(selector);
    },
  };
}

async function openPage(path, { fetch, bridge = {}, embedded = false } = {}) {
  const url = new URL(path, "https://gateway.invalid");
  const page = url.pathname === "/admin" ? "admin" : "auth";
  const html = read(page + ".html");
  const elements = new Map();
  for (const [, id] of html.matchAll(/\bid="([^"]+)"/g)) {
    elements.set(id, element());
  }
  const get = id => elements.get(id);
  const timers = [];
  const storage = new Map();
  const calls = [];
  const navigations = [];
  const events = {};
  const location = { origin: url.origin, search: url.search, hash: url.hash, href: url.href, pathname: url.pathname,
    replace: target => navigations.push(target), assign: target => navigations.push(target) };
  const win = {
    ...bridge, location, URL, URLSearchParams,
    history: { replaceState(_state, _title, href) { location.href = href; } },
    addEventListener(name, callback) { events[name] = callback; },
    localStorage: { setItem(key, value) { storage.set(key, value); } },
    document: {
      documentElement: element(), getElementById: get, createElement: element,
      querySelector: () => null, querySelectorAll: () => [],
      addEventListener(name, callback) { events[name] = callback; },
    },
    setTimeout(fn, ms) { timers.push({ fn, ms }); return timers.length; },
    clearTimeout() {},
    async fetch(url, init) {
      calls.push({ url, method: init.method, body: init.body && JSON.parse(init.body) });
      const result = await fetch?.(url, init);
      if (result) return result;
      if (url === "/api/v1/auth/status") return response({ initialized: true, oidc_enabled: true });
      if (url === "/api/v1/auth/me") return response({ user: member, has_any_access: true, oidc_enabled: true });
      return response({});
    },
  };
  win.window = win;
  win.top = embedded ? { location: { ...location, pathname: "/chatgpt", search: "?thread=original", hash: "#tab" } } : win;
  if (embedded) location.replace = location.assign = () => assert.fail("navigation must leave the settings iframe");
  win.parent = win.top;
  vm.runInNewContext(read("js/toast.js"), win);
  vm.runInNewContext(read(page + ".js"), win);
  events.DOMContentLoaded();
  await flush();
  return { win, get, calls, storage, navigations, timers, events,
    lastToast: () => get("toast-container").children.at(-1),
    async poll() {
      const i = timers.findIndex(t => t.ms === 2000);
      assert.notEqual(i, -1);
      await timers.splice(i, 1)[0].fn();
    },
  };
}

test("Web OIDC keeps the original deep link and consumes conflict feedback only once", async () => {
  const next = "/chatgpt?thread=T%2B1&node=remote#latest";
  const h = await openPage("/auth?auth_error=oidc_conflict&conflict_field=email&next=" + encodeURIComponent(next));
  assert.match(h.lastToast().text, /邮箱/);
  assert.match(h.lastToast().className, /toast-error/);
  assert.ok(h.timers.some(t => t.ms === 3000));
  const cleaned = new URL(h.win.location.href);
  assert.deepEqual([...cleaned.searchParams], [["next", next]]);
  h.get("oidc-login-btn").dispatch();
  const start = new URL(h.win.location.href, cleaned);
  assert.equal(start.pathname, "/api/v1/auth/oidc/start");
  assert.equal(start.searchParams.get("next"), next);
});

test("password and restored sessions land on server-selected workbench or personal settings", async () => {
  for (const [path, hasAccess, expected] of [
    ["/auth", true, "/"],
    ["/auth?next=%2Fadmin#security", false, "/admin#security"],
    ["/auth?next=%2Fauth", true, "/"],
    ["/auth?next=%2Fdesktop%3Fcascade%3D123", true, "/desktop?cascade=123"],
  ]) {
    for (const restored of [true, false]) {
      const h = await openPage(path, { fetch: url => url.endsWith("/status")
        ? response({ initialized: true, authenticated: restored })
        : response({ user: { ...member, has_any_access: hasAccess }, has_any_access: hasAccess }) });
      if (!restored) {
        h.get("login-username").value = "alice";
        h.get("login-password").value = "test-input";
        await h.get("login-form").dispatch("submit");
      }
      assert.deepEqual(h.navigations, [expected]);
      assert.equal(h.storage.has("agy_account_changed_v2"), !restored);
    }
  }
});

test("first administrator setup returns to the requested settings and other pages recheck account changes", async () => {
  const h = await openPage("/auth?next=%2Fadmin%23users", { fetch: url => {
    if (url.endsWith("/status")) return response({ initialized: false });
    if (url.endsWith("/setup")) return response({ authenticated: true, user: { ...member, role: "admin" } });
  } });
  h.get("setup-password").value = h.get("setup-confirm").value = "mock-input";
  await h.get("setup-form").dispatch("submit");
  assert.equal(h.calls.at(-1).body.client_type, "web");
  assert.deepEqual(h.navigations, ["/admin#users"]);
  assert.deepEqual([...h.storage.keys()], ["agy_account_changed_v2"]);
  for (const path of ["/auth", "/admin#security"]) {
    const other = await openPage(path);
    let reloads = 0;
    other.win.location.reload = () => reloads++;
    other.events.storage({ key: "ui-prefs" });
    assert.equal(reloads, 0);
    other.events.storage({ key: "agy_account_changed_v2" });
    assert.equal(reloads, 1);
  }
});

test("mobile shells can change hosts during setup, login and pending access, preserving native OIDC return target", async () => {
  let opens = 0;
  let starts = 0;
  const setup = await openPage("/auth", {
    fetch: () => response({ initialized: false }),
    bridge: { __AGY_NATIVE_OPEN_HOSTS__: () => opens++ },
  });
  assert.equal(setup.get("native-hosts-btn").parentNode, setup.get("view-setup"));
  setup.get("native-hosts-btn").dispatch();
  for (const platform of ["android", "ios"]) {
    const onStart = url => {
      assert.ok(url.endsWith("/api/v1/auth/oidc/start?client=mobile"));
      starts++;
    };
    const bridge = platform === "android"
      ? { AgyNative: { openHostManager: () => opens++, startOidcLogin: onStart } }
      : { webkit: { messageHandlers: { agyNative: { postMessage: msg => msg.type === "openHosts" ? opens++ : onStart(msg.url) } } } };
    const h = await openPage("/auth?next=%2Fchatgpt%3Fthread%3Dtest", { bridge, fetch: url => {
      if (url.endsWith("/mobile-exchange")) return response({ user: { ...member, has_any_access: false } });
    } });
    const btn = h.get("native-hosts-btn");
    assert.equal(btn.parentNode, h.get("view-login"));
    btn.dispatch();
    h.get("oidc-login-btn").dispatch();
    await h.win.__agyCompleteMobileOidc("mock-code", "mock-verifier");
    assert.equal(h.calls.at(-1).body.client_type, platform);
    assert.equal(btn.parentNode, h.get("view-pending"));
    btn.dispatch();
    assert.deepEqual(h.navigations, []);
    await h.get("pending-refresh-btn").dispatch();
    assert.deepEqual(h.navigations, ["/chatgpt?thread=test"]);
  }
  assert.equal(opens, 5);
  assert.equal(starts, 2);
});

test("an expired embedded session preserves the parent workbench query and fragment", async () => {
  const h = await openPage("/admin?embed=1&tab=security", {
    embedded: true,
    fetch: () => response({ error: "unauthenticated" }, 401),
  });
  assert.deepEqual(h.navigations, ["/auth?next=" + encodeURIComponent("/chatgpt?thread=original#tab")]);
});

test("embedded settings start OIDC at top level and consume binding feedback in personal settings", async () => {
  const embedded = await openPage("/admin?embed=1&tab=security", { embedded: true });
  assert.ok(embedded.calls.some(c => c.url === "/api/v1/auth/sessions"));
  embedded.get("me-oidc-bind-btn").dispatch();
  assert.deepEqual(embedded.navigations, ["/api/v1/auth/oidc/start?mode=bind"]);
  for (const [query, success] of [["oidc_bound=1", true], ["oidc_error=oidc_already_bound", false], ["oidc_error=oidc_bind_failed", false]]) {
    const h = await openPage("/admin?" + query + "#security", {
      fetch: url => url.endsWith("/me") && response({ user: { ...member, oidc_bound: success } }),
    });
    assert.equal(h.win.location.href, "https://gateway.invalid/admin#security");
    assert.match(h.lastToast().className, success ? /toast-success/ : /toast-error/);
  }
});

test("session rows display current and last_seen_ip; only revoking this session exits", async () => {
  let sessions = [{ session_id: "this", current: true, last_seen_ip: "10.0.2.1" }, { session_id: "other", last_seen_ip: "10.0.2.2" }];
  const h = await openPage("/admin#security", { fetch: (url, init) => {
    if (url.endsWith("/sessions")) return response({ sessions });
    if (init.method === "DELETE") {
      sessions = sessions.filter(s => !url.endsWith("/" + s.session_id));
      return response({ ok: true });
    }
  } });
  const rows = h.get("my-sessions-list").children;
  assert.match(rows[0].innerHTML, /当前会话.*10\.0\.2\.1.*退出/);
  assert.match(rows[1].innerHTML, /10\.0\.2\.2.*下线/);
  await rows[1].querySelector("[data-revoke-sess]").dispatch();
  assert.deepEqual(h.navigations, []);
  assert.equal(rows.length, 1);
  await rows[0].querySelector("[data-revoke-sess]").dispatch();
  assert.deepEqual(h.navigations, ["/auth"]);
  assert.equal(h.storage.has("agy_account_changed_v2"), true);
});

test("pending and embedded logout permit retry on failures without signaling account change", async () => {
  for (const [path, id] of [["/auth", "pending-logout-btn"], ["/admin?embed=1", "security-logout-btn"]]) {
    let attempt = 0;
    const h = await openPage(path, { embedded: path.includes("embed"), fetch: url => {
      if (url.endsWith("/status")) return response({ initialized: true, authenticated: true });
      if (url.endsWith("/me")) return response({ user: member, has_any_access: false });
      if (!url.endsWith("/logout")) return;
      if (++attempt === 1) throw new Error("offline");
      if (attempt === 2) return response({ error: "session_revoke_failed", message: "会话撤销失败" }, 500);
      return response({ ok: true, authenticated: false });
    } });
    for (const message of ["offline", "会话撤销失败"]) {
      await h.get(id).dispatch();
      assert.equal(h.lastToast().text, message);
      assert.equal(h.get(id).disabled, false);
      assert.equal(h.storage.size, 0);
      assert.deepEqual(h.navigations, []);
    }
    await h.get(id).dispatch();
    assert.deepEqual(h.navigations, ["/auth"]);
  }
});

test("partial password change refreshes credentials state and reports revocation failure", async () => {
  const h = await openPage("/admin#security", { fetch: url => {
    if (url.endsWith("/password")) return response({
      error: "session_revoke_failed", partial_success: true, message: "密码已修改，旧会话撤销失败",
    }, 500);
  } });
  h.get("new-pwd").value = h.get("new-pwd-confirm").value = "mock-input";
  await h.get("change-password-form").dispatch("submit");
  assert.equal(h.get("change-password-form").resetCount, 1);
  assert.equal(h.get("cur-pwd-group").classList.contains("hidden"), false);
  assert.equal(h.lastToast().text, "密码已修改，旧会话撤销失败");
  assert.match(h.lastToast().className, /toast-error/);
});

test("partial administrator actions reflect saved password, disabled and deleted users", async () => {
  let users = [{ ...member, id: "member", enabled: true }];
  const partial = message => response({ code: "session_revoke_failed", partial_success: true, message }, 500);
  const h = await openPage("/admin#users", { fetch: (url, init) => {
    if (url.endsWith("/me")) return response({ user: { ...member, role: "admin" } });
    if (url.endsWith("/users")) return response({ users });
    if (url.endsWith("/member/reset-password")) return partial("已重置，撤销失败");
    if (url.endsWith("/member") && init.method === "PATCH") {
      users = [{ ...users[0], enabled: JSON.parse(init.body).enabled }];
      return partial("已停用，撤销失败");
    }
    if (url.endsWith("/member") && init.method === "DELETE") {
      users = [];
      return partial("已删除，撤销失败");
    }
  } });
  const edit = () => h.get("users-list").children[0].querySelector("[data-edit-user]").dispatch();
  edit();
  h.get("du-reset-pwd").value = "test-input";
  await h.get("du-reset-pwd-btn").dispatch();
  assert.equal(h.get("du-reset-pwd").value, "");
  assert.equal(h.lastToast().text, "已重置，撤销失败");
  h.get("du-enabled-switch").dispatch();
  await h.get("save-user-drawer-btn").dispatch();
  assert.equal(h.lastToast().text, "已停用，撤销失败");
  assert.equal(h.get("users-count-disabled").text, "1");
  assert.ok(h.get("user-drawer-backdrop").classList.contains("hidden"));
  edit();
  h.get("du-delete-user-btn").dispatch();
  await h.get("confirm-takeover-modal-btn").dispatch();
  assert.equal(h.lastToast().text, "已删除，撤销失败");
  assert.equal(h.get("users-count-all").text, "0");
  assert.ok(h.get("takeover-confirm-modal").classList.contains("hidden"));
});

test("gateway update sends confirmation and polls through checking and restart without overlapping", async () => {
  const states = ["idle", "checking", "downloading", "restarting", "offline", "idle"];
  const h = await openPage("/admin#about", { fetch: url => {
    if (url.endsWith("/me")) return response({ user: { ...member, role: "admin" } });
    if (url.endsWith("/apply")) return response({ accepted: true, state: "checking" });
    if (!url.endsWith("/update")) return;
    const state = states.shift();
    if (state === "offline") throw new Error("Restarting");
    return response({ state, currentVersion: states.length ? "2.0.0" : "2.0.1", latestVersion: "2.0.1", updateAvailable: true });
  } });
  const mount = h.get("about-mount");
  await mount.querySelector("[data-ab-apply]").dispatch();
  assert.deepEqual(h.calls.at(-1).body, { confirm: true, allowMajor: false });
  while (states.length) {
    assert.equal(h.timers.filter(t => t.ms === 2000).length, 1);
    await h.poll();
  }
  assert.equal(h.timers.some(t => t.ms === 2000), false);
  assert.match(mount.innerHTML, /已成功升级至 v2\.0\.1/);
});

test("major upgrade with running work requires both confirmations and permits retry after failure", async () => {
  const status = { state: "idle", currentVersion: "1.9.0", latestVersion: "2.0.0", updateAvailable: true, runningCount: 1 };
  let started = false;
  const h = await openPage("/admin#about", { fetch: url => {
    if (url.endsWith("/me")) return response({ user: { ...member, role: "admin" } });
    if (url.endsWith("/apply")) {
      started = true;
      return response({ accepted: true, state: "checking" });
    }
    if (url.endsWith("/update?refresh=1")) return response(status);
    if (url.endsWith("/update")) return response(started ? { ...status, state: "failed", error: "升级失败" } : status);
  } });
  const mount = h.get("about-mount");
  const apply = () => mount.querySelector("[data-ab-apply]").dispatch();
  await apply();
  assert.match(h.lastToast().text, /跨大版本/);
  const checkbox = mount.querySelector("#ab-major-check");
  checkbox.checked = true;
  checkbox.dispatch("change");
  await apply();
  assert.match(mount.innerHTML, /确认重启并升级/);
  assert.equal(started, false);
  await apply();
  assert.deepEqual(h.calls.at(-1).body, { confirm: true, allowMajor: true });
  await h.poll();
  assert.equal(h.lastToast().text, "升级失败");
  assert.match(h.lastToast().className, /toast-error/);
  assert.equal(h.timers.some(t => t.ms === 2000), false);
  await mount.querySelector("[data-ab-check]").dispatch();
  assert.equal(h.calls.at(-1).url, "/gateway/self/update?refresh=1");
  assert.match(mount.innerHTML, /立即升级网关/);
  await apply();
  assert.match(h.lastToast().text, /跨大版本/);
});

test("My Profile supports self-service nickname & email updates, 3-state OIDC guidance, and read-only About for members", async () => {
  const memberUser = {
    id: "u_alice",
    username: "alice",
    display_name: "Alice",
    email: "",
    role: "user",
    has_password: true,
    has_any_access: true,
    oidc_bound: false,
  };
  let savedProfile = null;
  const h = await openPage("/admin", {
    fetch: (url, init) => {
      if (url === "/api/v1/auth/me" && (!init.method || init.method === "GET")) {
        return response({ user: memberUser, has_any_access: true, oidc_enabled: true, oidc_display_name: "Authentik", version: "2.0.0" });
      }
      if (url === "/api/v1/auth/me" && init.method === "PATCH") {
        savedProfile = JSON.parse(init.body);
        Object.assign(memberUser, savedProfile);
        return response({ ok: true, user: memberUser });
      }
      if (url === "/api/v1/auth/sessions") return response({ sessions: [{ session_id: "s1", current: true, last_seen_ip: "10.0.0.5" }] });
      if (url.startsWith("/gateway/self/update")) assert.fail("members must never call admin /gateway/self/update");
    },
  });

  // Member defaults to "我的信息" (security) with simplified header title & OIDC provider label.
  assert.equal(h.get("admin-brand-title").text, "个人设置");
  assert.equal(h.get("admin-section-title").text, "我的信息");
  assert.equal(h.get("me-oidc-title").text, "Authentik 单点登录");
  assert.equal(h.get("me-oidc-bind-btn").text, "绑定 Authentik");
  assert.equal(h.get("me-oidc-bind-btn").classList.contains("hidden"), false);
  assert.equal(h.get("me-profile-save-btn").disabled, true);

  // Editing nickname & email enables Save and persists via PATCH /api/v1/auth/me.
  assert.equal(h.get("sidebar-acct-name").text, "Alice");
  assert.equal(h.get("sidebar-acct-email").text, "@alice");
  h.get("me-profile-display-name").value = "林晓";
  h.get("me-profile-email").value = "linxiao@example.com";
  h.get("me-profile-display-name").dispatch("input");
  assert.equal(h.get("me-profile-save-btn").disabled, false);
  await h.get("profile-form").dispatch("submit");
  assert.deepEqual(savedProfile, { display_name: "林晓", email: "linxiao@example.com" });
  assert.equal(h.get("me-display-name").text, "林晓");
  assert.equal(h.get("me-avatar").text, "林");
  assert.equal(h.get("sidebar-acct-name").text, "林晓");
  assert.equal(h.get("sidebar-acct-email").text, "linxiao@example.com");
  assert.equal(h.get("sidebar-acct-avatar").text, "林");
  assert.match(h.lastToast().className, /toast-success/);

  // Member opening #about sees read-only About card without invoking /gateway/self/update.
  const memberAbout = await openPage("/admin#about", {
    fetch: (url) => {
      if (url === "/api/v1/auth/me") return response({ user: memberUser, has_any_access: true, oidc_enabled: false, version: "2.0.0" });
      if (url.startsWith("/gateway/self/update")) assert.fail("members must never fetch admin update status");
    },
  });
  assert.match(memberAbout.get("about-mount").innerHTML, /AnGe-Gravity.*v2\.0\.0.*GitHub 仓库/);
  assert.match(memberAbout.get("about-mount").innerHTML, /t\.me\/angeworld2024.*安格视界 TG 群/);
  assert.match(memberAbout.get("about-mount").innerHTML, /youtube\.com\/@Ange-Digital-Life/);
  assert.match(memberAbout.get("about-mount").innerHTML, /blog\.angeworld\.cc\/market.*安格超市/);
  for (const eco of ["AnGe-Panel", "OPENDOOR", "DownMan", "TOPIP"]) {
    assert.equal(memberAbout.get("about-mount").innerHTML.includes(eco), true, `missing eco card ${eco}`);
  }
  assert.equal(memberAbout.get("about-mount").innerHTML.includes("立即升级网关"), false);
  assert.equal(memberAbout.get("about-check-update-btn").classList.contains("hidden"), true);
  assert.equal(memberAbout.get("me-oidc-goto-config-btn").classList.contains("hidden"), true);

  // Admin with OIDC disabled sees shortcut button to configure OIDC.
  const adminNoOidc = await openPage("/admin#security", {
    fetch: (url) => {
      if (url === "/api/v1/auth/me") return response({ user: { ...memberUser, id: "admin", role: "admin", username: "admin" }, has_any_access: true, oidc_enabled: false });
      if (url === "/api/v1/auth/sessions") return response({ sessions: [] });
    },
  });
  assert.equal(adminNoOidc.get("me-oidc-pill").text, "未启用");
  assert.equal(adminNoOidc.get("me-oidc-goto-config-btn").classList.contains("hidden"), false);
});
