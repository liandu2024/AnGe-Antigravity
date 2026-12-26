package proxy

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"antigravity-mobile/internal/cockpit"
)

func TestReview25AccountChangeSameEndpoint(t *testing.T) {
	for _, inflight := range []bool{false, true} {
		t.Run(fmt.Sprintf("inflight=%v", inflight), func(t *testing.T) {
			dir := t.TempDir()
			for _, k := range []string{"AGY_DATA_DIR", "MULTIGRAVITY_DATA_DIR", "COCKPIT_TOOLS_DATA_DIR"} {
				t.Setenv(k, dir)
			}
			cockpit.ResetQuotaEstimateCaches()
			defer cockpit.ResetQuotaEstimateCaches()
			var calls atomic.Int32
			start, release := make(chan struct{}), make(chan struct{})
			tr := &mockComparableTransport{fn: func(r *http.Request) (*http.Response, error) {
				n := 700
				if calls.Add(1) == 1 {
					n = 100
					close(start)
					<-release
				}
				raw := fmt.Sprintf(`{"generatorMetadata":[{"chatModel":{"model":"gemini-4-carbon","chatStartMetadata":{"contextWindowMetadata":{"maxContextTokens":"8192","estimatedTokensUsed":"%d"}},"usage":{"inputTokens":%d,"outputTokens":10,"responseId":"id-%d"}}}]}`, n, n, n)
				return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(bytes.NewReader([]byte(raw))), Request: r}, nil
			}}
			client := &http.Client{Transport: tr}
			p := &Proxy{shortClient: client, mediumClient: client, activePort: 49501, activeToken: "test", activeScheme: "https"}
			t.Cleanup(p.Shutdown)
			p.ObserveLiveAccountEmail("a@example.invalid")
			id := "test-account-switch"
			result := make(chan *ContextMeterItem, 1)
			go func() { result <- p.FetchContextMeter(id) }()
			select {
			case <-start:
			case <-time.After(3 * time.Second):
				close(release)
				t.Fatal("first metadata fetch did not start")
			}
			if inflight {
				p.ObserveLiveAccountEmail("b@example.invalid")
			}
			close(release)
			old := <-result
			if !inflight {
				p.ObserveLiveAccountEmail("b@example.invalid")
			}
			current := p.FetchContextMeter(id)
			if current == nil {
				t.Fatal("no meter after switching accounts")
			}
			t.Logf("inflight=%t nonNilFirst=%t B.input=%d B.used=%d metadataRequests=%d", inflight, old != nil, current.InputTokens, current.UsedTokens, calls.Load())
			if current.InputTokens != 700 || current.UsedTokens != 700 || calls.Load() != 2 || (inflight && old != nil) {
				t.Error("same-endpoint switch used A metadata or skipped B refresh")
			}
		})
	}
}

func TestReview25LateWarmupAcrossPorts(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("MGY_MAX_HISTORICAL_SYNC", "3")
	resetTrajectoryGlobals()
	defer resetTrajectoryGlobals()
	dir := filepath.Join(home, ".gemini", "antigravity", "conversations")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "r5-test.db"), make([]byte, 65536), 0600); err != nil {
		t.Fatal(err)
	}
	var bCalls atomic.Int32
	start, release := make(chan struct{}), make(chan struct{})
	tr := &mockComparableTransport{fn: func(r *http.Request) (*http.Response, error) {
		status := 200
		if r.URL.Port() == "49501" {
			close(start)
			<-release
		} else if bCalls.Add(1) == 1 {
			status = 503
		}
		return &http.Response{StatusCode: status, Header: make(http.Header), Body: http.NoBody, Request: r}, nil
	}}
	p := &Proxy{shortClient: &http.Client{Transport: tr}, activePort: 49501, activeScheme: "https"}
	t.Cleanup(p.Shutdown)
	done := make(chan error, 1)
	go func() { done <- p.SyncHistoricalTrajectories(49501, "A") }()
	select {
	case <-start:
	case <-time.After(2 * time.Second):
		close(release)
		t.Fatal("no A request")
	}
	p.mu.Lock()
	p.activePort = 49502
	p.upstreamEpoch.Add(1)
	p.mu.Unlock()
	b1 := p.SyncHistoricalTrajectories(49502, "B")
	close(release)
	a := <-done
	b2 := p.SyncHistoricalTrajectories(49502, "B")
	t.Logf("A=%v B1=%v B2=%v BLoadCalls=%d want 2 (503 then success)", a, b1, b2, bCalls.Load())
	if err := p.SyncHistoricalTrajectories(49502, "B"); err != nil {
		t.Fatal(err)
	}
	if bCalls.Load() != 2 {
		t.Error("late A success suppressed B retry")
	}
}

func TestReview25AlertSourceToNativeAndBrowser(t *testing.T) {
	p := &Proxy{}
	p.SetGatewayIdentity("GB", "test")
	t.Cleanup(p.Shutdown)
	sub, unsubscribe := p.events.subscribe(func(context.Context, <-chan struct{}) {})
	defer unsubscribe()
	al := p.EnrichAlertWithID("done", "cx_same", "evt", "title", "body")
	if al.GatewayID != "GB" || al.SourceNodeID != "local" {
		t.Fatal("missing source on enrichment")
	}
	al.GatewayID, al.SourceNodeID = "GA", "A"
	p.BroadcastAlertEventWithMeta(al)
	select {
	case got := <-sub.alerts:
		if got.GatewayID != "GB" || got.SourceNodeID != "local" || got.EventID != "evt" {
			t.Fatalf("wrong event source: %+v", got)
		}
	case <-time.After(time.Second):
		t.Fatal("no alert")
	}
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("Node not installed")
	}
	cmd := exec.Command(node, "-e", `
const assert = require("node:assert/strict");
const src = require("node:fs").readFileSync("desktop_power_tools.js","utf8");
const start = src.indexOf("  function dispatchConversationNotification(");
const end = src.indexOf("\n  }",start);
assert(start > 0 && end > start);
const out = [], nav = [], activeSysNotifs = new Map();
const window = {location:{search:"?node=A&gw=GB",assign:u=>nav.push(u)},focus(){},
  __AGY_NATIVE_NOTIFY__:p=>out.push(p)};
const document = {hidden:false,hasFocus:()=>true,getElementById:()=>null};
const getActiveCascadeId=()=>"same", notifPrefs={enabled:true}, T={notifDoneTitle:"done"};
const stripPushEmojiPrefix=x=>x, playAlertChime=()=>{},startTitleBlink=()=>{},lookupSidebarTitleByCascadeId=()=>"";
const dispatch=eval("("+src.slice(start,end+4)+")");
const event={gatewayId:"GB",sourceNodeId:"B",eventId:"evt",cascadeId:"same"};
dispatch("done",event);
assert.equal(out.length,1);
for (const k in event) assert.equal(out[0][k],event[k]);
delete window.__AGY_NATIVE_NOTIFY__;
class Notification { static permission="granted";close(){} }
window.Notification=Notification;
dispatch("done",event);
dispatch("done",{...event,cascadeId:"cx_same"});
dispatch("done",{...event,sourceNodeId:""});
for (const n of [...activeSysNotifs.values()]) n.onclick();
assert.deepEqual(nav,["/desktop?cascade=same&node=B&gw=GB","/chatgpt?thread=same&node=B&gw=GB"]);
`)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("alert relay %v: %s", err, out)
	}
}

func TestReview25DesktopAlertConfirmsOnlyLoadedRoute(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("Node not installed")
	}
	cmd := exec.Command(node, "-e", `
const assert = require("node:assert/strict"),fs=require("node:fs"),vm=require("node:vm");
const tools=fs.readFileSync("desktop_power_tools.js","utf8"),sw=fs.readFileSync("desktop_engine_switcher.js","utf8");
function segment(s,a,b) {
  const start=s.indexOf(a),end=s.indexOf(b,start);
  assert(start>=0 && end>start); return s.slice(start,end);
}
const cid="a0b1c2d3-1111-2222-3333-444444444444", origin="https://gateway.invalid";
const location=new URL("/c/"+cid+"?node=A&gw=GB",origin);
const gets=[],acks=[],listeners=[];
const ctx={URL,URLSearchParams,AbortController,location,sessionState:{},
  fetch:(u)=>new Promise(resolve=>gets.push({u,resolve})),
  navigator:{serviceWorker:{addEventListener:(_,fn)=>listeners.push(fn)}},
  history:{pushState:(_,__,u)=>{location.href=new URL(u,origin).href;},replaceState(){}},
  localStorage:{getItem:()=>"",setItem(){}},PopStateEvent:class{},dispatchEvent(){},
  syncConversationWidgets(){},updateVisibleTurnFromDOM(){},renderComposerContextButton(){}
};
ctx.window=ctx;
vm.runInNewContext(segment(tools,"  function getActiveCascadeId(","  function maskEmailAddr(")+
    segment(tools,"  function currentMetaRoute(","  // ---- Chat Viewport")+
    segment(tools,"  let notificationNavigation","  function urlBase64ToUint8Array")+
    segment(sw,"(() => {","  function detectDarkTheme()")+"})();",ctx);
assert.equal(listeners.length,1);
const url="/desktop?cascade="+cid+"&node=B&gw=GB";
const emit=(overrides={})=>listeners[0]({source:{postMessage:m=>acks.push(m)},
    data:{type:"mgy-open-cascade",node:"B",gw:"GB",url,cascadeId:cid,...overrides}});
const reply=(item,obj,node="B")=>item.resolve({ok:true,status:200,headers:{get:k=>k==="X-Mgy-Node"?node:""},json:async()=>obj});
const flush=()=>new Promise(r=>setImmediate(r));
(async()=>{
  emit(); assert.equal(gets.length,1); assert.equal(acks.length,0);
  assert.equal(new URL(gets[0].u,origin).searchParams.get("mgy_node"),"B");
  reply(gets[0],{cascadeId:cid,title:"right"}); await flush();
  assert.equal(acks[0].ok,true);assert.equal(acks[0].url,url);
  assert.equal(acks[0].cascadeId,cid);assert.equal(ctx.sessionState.title,"right");
  emit({node:"A"});await flush();assert.equal(acks.at(-1).ok,false);assert.equal(gets.length,1);
  emit({gw:"GA"});await flush();assert.equal(acks.at(-1).ok,false);assert.equal(gets.length,1);
  for (const [obj,node] of [[{},"B"],[{cascadeId:"other"},"B"],[{cascadeId:cid},"A"]]) {
    emit(); reply(gets.at(-1),obj,node);await flush();assert.equal(acks.at(-1).ok,false);
  }
  const old=ctx.__agyOpenCascade(cid,"A",{gatewayId:"GB",eventId:"old"});
  const next=ctx.__agyOpenCascade(cid,"B",{gatewayId:"GB",eventId:"new"});
  reply(gets.at(-1),{cascadeId:cid,title:"B"});
  reply(gets.at(-2),{cascadeId:cid,title:"A"},"A");
  assert.equal(await old,false);assert.equal(await next,true);assert.equal(ctx.sessionState.title,"B");
})().catch(e=>{console.error(e);process.exitCode=1});
`)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("notification navigation %v: %s", err, out)
	}
}
