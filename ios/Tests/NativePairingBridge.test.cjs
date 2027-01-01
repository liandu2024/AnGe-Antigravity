// Run from the project root with: node --test ios/Tests/NativePairingBridge.test.cjs
const { test } = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const vm = require('node:vm');

const read = p => fs.readFileSync(p, 'utf8');
const bridges = {
  iOS: read('ios/Multigravity/DesktopWorkbenchWebView.swift')
    .split('private static let nativeBridgeScript: String = """\n')[1]
    .split('\n    """')[0]
    .replace('\\(appMarketingVersion)', '2.0.0')
    .replaceAll('\\\\', '\\'),
  Android: read('android/app/src/main/java/com/antigravity/mobile/ui/WebWorkbenchView.kt')
    .split('private val ANDROID_NATIVE_BRIDGE_JS = """\n')[1]
    .split('\n""".trimIndent()')[0]
    .replace('${BuildConfig.VERSION_NAME}', '2.0.0')
    .replace('${BuildConfig.DISTRIBUTION_CHANNEL == "direct"}', 'true'),
};

for (const [platform, bridge] of Object.entries(bridges)) {
  test(`${platform} v2 accounts native bridge syncs auth session on load and auth mutations`, async () => {
    const received = [];
    const origin = 'https://example.test:58943';
    let authenticated = false;
    let currentUser = null;
    const timers = [];

    const env = {
      URL,
      URLSearchParams,
      Headers,
      Request,
      Response,
      Promise,
      location: new URL('/auth', origin),
      webkit: {
        messageHandlers: {
          agyNative: {
            postMessage(message) {
              if (message && message.type === 'authSession') {
                received.push({
                  gatewayId: message.gatewayId,
                  gatewayName: message.gatewayName,
                  username: message.username,
                  authenticated: message.authenticated,
                });
              }
            },
          },
        },
      },
      AgyNative: {
        onThemeChanged() {},
        onAuthSession(_orig, gatewayId, gatewayName, username, authed) {
          received.push({ gatewayId, gatewayName, username, authenticated: authed });
        },
      },
      document: {
        readyState: 'complete',
        documentElement: { className: '', getAttribute: () => null },
        body: { className: '', classList: { contains: () => false } },
        addEventListener() {},
      },
      getComputedStyle: () => ({ backgroundColor: 'rgb(250, 250, 250)' }),
      matchMedia: () => ({ matches: false, addEventListener() {} }),
      addEventListener() {},
      setTimeout(fn) {
        timers.push(fn);
        return timers.length;
      },
      clearTimeout() {},
      fetch: async (url) => {
        const u = String(url);
        if (u.endsWith('/api/v1/auth/status')) {
          return Response.json({
            auth_mode: 'accounts_v2',
            initialized: true,
            authenticated,
            gateway_id: 'GW_V2',
            gateway_name: 'Studio Mac',
          });
        }
        if (u.endsWith('/api/v1/auth/me')) {
          return Response.json({ user: currentUser });
        }
        if (u.endsWith('/api/v1/auth/login') || u.endsWith('/api/v1/auth/mobile-exchange')) {
          authenticated = true;
          currentUser = { username: 'alice' };
          return Response.json({ user: currentUser });
        }
        if (u.endsWith('/api/v1/auth/logout')) {
          authenticated = false;
          currentUser = null;
          return Response.json({ ok: true });
        }
        return Response.json({ ok: true });
      },
    };
    env.window = env;
    vm.createContext(env);
    vm.runInContext(bridge, env);

    assert.equal(env.__AGY_NATIVE_APP__.authMode, 'accounts_v2');
    assert.equal(typeof env.__AGY_NATIVE_SCAN_QR__, 'undefined');
    assert.equal(typeof env.__agyNotifyPairAttemptResult, 'undefined');

    // Initial unauthenticated sync
    env.__AGY_SYNC_NATIVE_AUTH__();
    await new Promise(r => setTimeout(r, 20));
    assert.equal(env.__AGY_GATEWAY_ID__, 'GW_V2');
    assert.deepEqual(received[received.length - 1], {
      gatewayId: 'GW_V2',
      gatewayName: 'Studio Mac',
      username: '',
      authenticated: false,
    });

    // Mobile OIDC exchange triggers automatic auth session sync
    await env.fetch('/api/v1/auth/mobile-exchange', { method: 'POST', body: '{}' });
    while (timers.length) timers.shift()();
    await new Promise(r => setTimeout(r, 20));
    assert.deepEqual(received[received.length - 1], {
      gatewayId: 'GW_V2',
      gatewayName: 'Studio Mac',
      username: 'alice',
      authenticated: true,
    });

    // Logout clears username & authenticated flag
    await env.fetch('/api/v1/auth/logout', { method: 'POST' });
    while (timers.length) timers.shift()();
    await new Promise(r => setTimeout(r, 20));
    assert.deepEqual(received[received.length - 1], {
      gatewayId: 'GW_V2',
      gatewayName: 'Studio Mac',
      username: '',
      authenticated: false,
    });
  });
}
