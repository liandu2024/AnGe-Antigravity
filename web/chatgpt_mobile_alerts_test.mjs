import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";
import vm from "node:vm";

const app = readFileSync(new URL("_chatgpt/assets/app.js", import.meta.url), "utf8");
const start = app.indexOf("async function connectGatewayEventsWS()");
const end = app.indexOf("function scheduleEventsReconnect()", start);
assert.ok(start >= 0 && end > start);

async function harness(platform = "android", relay = true) {
  const delivered = [];
  const state = {};
  class EventSocket {
    addEventListener(type, fn) { this[type] = fn; }
    sendAlert(alert, extra = {}) {
      this.message({ data: JSON.stringify({ type: "alert", alert, ...extra }) });
    }
  }
  const window = {
    __AGY_NATIVE_APP__: { platform },
    __MGY_FORCE_E2EE__: relay,
    __AGY_NATIVE_NOTIFY__: value => delivered.push(value),
  };
  const ctx = vm.createContext({
    state, window, WebSocket: EventSocket, mintWSTicket: async () => null,
    buildWSURL: path => path, scheduleEventsReconnect() {},
  });
  vm.runInContext(app.slice(start, end), ctx);
  await ctx.connectGatewayEventsWS();
  return { state, window, delivered, reconnect: ctx.connectGatewayEventsWS };
}

const frame = {
  kind: "done", gatewayId: "GW", sourceNodeId: "B", cascadeId: "cx_thread",
  eventId: "evt", title: "title", body: "body",
};

test("Android relay forwards scoped task alerts once, including across reconnects", async () => {
  const { state, delivered, reconnect } = await harness();
  const first = state.eventsWS;
  for (const kind of ["done", "action", "error"]) {
    first.sendAlert({ ...frame, eventId: kind, kind });
  }
  first.close();
  await reconnect();
  first.sendAlert(frame);
  state.eventsWS.sendAlert({ ...frame, eventId: "done" });
  assert.deepEqual(delivered.map(n => n.kind), ["done", "action", "error"]);
  assert.deepEqual({ ...delivered[0] }, {
    title: "title", body: "body", kind: "done", cascadeId: "cx_thread",
    gatewayId: "GW", nodeId: "B", eventId: "done",
  });
  state.eventsWS.sendAlert({ ...frame, eventId: "done", sourceNodeId: "C" });
  assert.equal(delivered.length, 4);
});

test("Android direct and iOS retain their own channels, HTTP 426 can switch to the relay", async () => {
  const direct = await harness("android", false);
  direct.state.eventsWS.sendAlert(frame);
  assert.equal(direct.delivered.length, 0);
  direct.window.__MGY_E2EE__ = { isRelayOrigin: () => true };
  direct.state.eventsWS.sendAlert(frame);
  assert.equal(direct.delivered.length, 1);
  const ios = await harness("ios");
  ios.state.eventsWS.sendAlert(frame);
  assert.equal(ios.delivered.length, 0);
});

test("Android relay rejects ambiguous and incomplete notification identities", async () => {
  const { state, delivered } = await harness();
  for (const extra of [{ gatewayId: "" }, { sourceNodeId: "" }, { cascadeId: "" }, { kind: "unknown" }]) {
    state.eventsWS.sendAlert({ ...frame, ...extra });
  }
  state.eventsWS.sendAlert(frame, { nodeId: "C" });
  state.eventsWS.sendAlert(frame, { gw: "other" });
  state.eventsWS.sendAlert(frame, { eventId: "other" });
  assert.equal(delivered.length, 0);
  state.eventsWS.sendAlert({ ...frame, eventId: "" });
  state.eventsWS.sendAlert({ ...frame, eventId: "" });
  assert.equal(delivered.length, 1);
});
