import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";
import vm from "node:vm";

const app = readFileSync(new URL("_chatgpt/assets/app.js", import.meta.url), "utf8");
const start = app.indexOf("async function connectGatewayEventsWS()");
const end = app.indexOf("function scheduleEventsReconnect()", start);
assert.ok(start >= 0 && end > start);

async function harness(platform) {
  const delivered = [];
  const drafts = [];
  const state = {};
  class EventSocket {
    addEventListener(type, fn) { this[type] = fn; }
    sendAlert(alert, extra = {}) {
      this.message({ data: JSON.stringify({ type: "alert", alert, ...extra }) });
    }
  }
  const window = {
    __AGY_NATIVE_APP__: { platform },
    __MGY_FORCE_E2EE__: false,
    __AGY_NATIVE_NOTIFY__: value => delivered.push(value),
  };
  const ctx = vm.createContext({
    state, window, WebSocket: EventSocket, mintWSTicket: async () => "test-ticket",
    handleRemoteDraftChanged: draft => drafts.push(draft.scopeKey),
    buildWSURL: path => path, scheduleEventsReconnect() {}, isWSOpenOrConnecting: ws => !!ws,
  });
  vm.runInContext(app.slice(start, end), ctx);
  await ctx.connectGatewayEventsWS();
  return { state, window, delivered, drafts, reconnect: ctx.connectGatewayEventsWS };
}

const frame = {
  kind: "done", gatewayId: "GW", sourceNodeId: "B", cascadeId: "cx_thread",
  eventId: "evt", title: "title", body: "body",
};

for (const platform of ["android", "ios"]) {
  test(platform + " uses only the native notification channel across WebView reconnects", async () => {
    const { state, delivered, drafts, reconnect, window } = await harness(platform);
    const first = state.eventsWS;
    for (const kind of ["done", "action", "error"]) {
      first.sendAlert({ ...frame, eventId: kind, kind });
    }
    assert.deepEqual(delivered, []);
    first.close();
    await reconnect();
    assert.notEqual(state.eventsWS, first);
    first.sendAlert(frame);
    const draftFrame = { data: JSON.stringify({ type: "drafts_changed", draft: { scopeKey: "current" } }) };
    first.message(draftFrame);
    state.eventsWS.message(draftFrame);
    assert.deepEqual(drafts, ["current"], "only the live socket still handles draft events");
    // Legacy values may remain in a WebView after upgrading.
    window.__MGY_FORCE_E2EE__ = true;
    window.__MGY_E2EE__ = { isRelayOrigin: () => true };
    state.eventsWS.sendAlert(frame);
    state.eventsWS.sendAlert(frame, { nodeId: "other" });
    assert.deepEqual(delivered, []);
  });
}
