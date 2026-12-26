// Run from the project root with node --test ios/Tests/NativePairingBridge.test.cjs.
const { test } = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const vm = require('node:vm');
const read = path => fs.readFileSync(path, 'utf8');
const transport = read('web/js/e2ee.js');
const bridges = {
  iOS: read('ios/Multigravity/DesktopWorkbenchWebView.swift')
    .split('private static let nativeBridgeScript: String = """\n')[1].split('\n    """')[0]
    .replace('\\(appMarketingVersion)', '1.7.0').replaceAll('\\\\', '\\'),
  Android: read('android/app/src/main/java/com/antigravity/mobile/ui/WebWorkbenchView.kt')
    .split('private val ANDROID_NATIVE_BRIDGE_JS = """\n')[1].split('\n""".trimIndent()')[0]
    .replace(/\$\{[^}]*\}/g, 'true'),
};

for (const [platform, bridge] of Object.entries(bridges)) {
  for (const bridgeFirst of [true, false]) {
    test(platform + ' direct pairing, native bridge ' + (bridgeFirst ? 'first' : 'last'), async () => {
      const received = [];
      const origin = 'https://example.test:58943';
      const env = {
        URL, URLSearchParams, Headers, Request, Response, TextEncoder, TextDecoder, EventTarget,
        WebSocket: class {}, crypto: require('node:crypto').webcrypto, navigator: {},
        location: new URL('/?pair_code=current', origin),
        history: { replaceState(_, __, path) { env.location = new URL(path, origin); } },
        __AGY_PAIR_ATTEMPT_ID__: 'active-attempt',
        webkit: { messageHandlers: { agyNative: { postMessage(message) {
          if (message.type === 'pairCodeConsumed') {
            received.push([message.attemptId, message.origin, message.gatewayId]);
          }
        } } } },
        AgyNative: { onPairCodeConsumed(...args) { received.push(args); } },
        document: { readyState: 'loading', addEventListener() {}, getElementById() { return null; } },
        addEventListener() {}, setTimeout() {}, clearTimeout() {},
        fetch: async () => Response.json(reply, {status}),
      };
      let reply = {device_id: 'test-device', gateway_id: 'GB'};
      let status = 200;
      env.window = env;
      vm.createContext(env);
      for (const script of bridgeFirst ? [bridge, transport] : [transport, bridge]) {
        vm.runInContext(script, env);
      }
      assert.equal(env.__MGY_E2EE_INSTALLED__, true);
      const pair = async (code = 'current', path = '/api/v1/auth/pair') => {
        const response = await env.fetch(path, {method: 'POST', body: JSON.stringify({pairing_code: code})});
        assert.deepEqual(await response.json(), reply);
      };
      env.__agyNotifyPairAttemptResult({code: 'current', status: 200, innerExecuted: true});
      await pair('other');
      await pair('current', 'https://example.test:58944/api/v1/auth/pair');
      status = 401;
      await pair();
      status = 200;
      reply = {gateway_id: 'GB'};
      await pair();
      assert.equal(received.length, 0);
      assert.equal(env.location.search, '?pair_code=current');
      reply = {device_id: 'test-device', gateway_id: 'GB'};
      await pair();
      await pair();
      assert.deepEqual(received, [['active-attempt', origin, 'GB']]);
      assert.equal(env.location.search, '?gw=GB');
    });
  }
}
