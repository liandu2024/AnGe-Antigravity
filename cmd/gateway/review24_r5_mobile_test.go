package main

import (
	"os/exec"
	"strings"
	"testing"
)

func TestMobilePairingScanPreservesOrigin(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("requires Node for DOM-free JavaScript test")
	}
	controls := desktopPairingQRAndControlsJS(desktopPairingCopyFor("zh-CN"), "form")
	start := strings.Index(controls, "function submitWithRaw(raw)")
	end := strings.Index(controls, "window.__agyReceiveQRError")
	if start < 0 || end <= start {
		t.Fatal("pairing scan handler not found")
	}
	// Exercise the actual QR handler with a form that records its submissions.
	source := `
const assert = require("node:assert/strict");
const window = { location: { href: "https://b.example.com/desktop" } };
let input={},btn={},err={},posted=[];
function stopWebScanner(){}
const form={requestSubmit(){posted.push(input.value)}};
` + controls[start:end] + `
const uri = "agy://pair?code=demo&host=b.example.com&port=58943&ssl=1";
window.__agyReceiveQRCode(uri);
window.__agyReceiveQRCode("agy://pair?code=demo&host=a.example.com&ssl=1");
window.__agyReceiveQRCode("http://b.example.com/?pair_code=demo");
assert.deepEqual(posted, []);
window.location.href="https://b.example.com:58943/desktop";
window.__agyReceiveQRCode(uri);
assert.deepEqual(posted, [uri]);
window.__agyReceiveQRCode("agy://pair?code=x&host=b.example.com:443&port=58943&ssl=1");
assert.deepEqual(posted, [uri]);
window.location.href="https://b.example.com/";
window.__agyReceiveQRCode("agy://pair?code=test&host=b.example.com&port=443&ssl=1");
window.__agyReceiveQRCode("manual-code");
assert.equal(posted.length,3);
window.location.href="https://b.example.com/?gw=GB";
window.__agyReceiveQRCode("agy://pair?code=test&host=b.example.com&gw=GA");
assert.equal(posted.length,3);
window.__agyReceiveQRCode("agy://pair?code=test&host=b.example.com&gw=GB");
assert.equal(posted.length,4);
window.location.href="http://[fd7a::1]:58900/";
window.__agyReceiveQRCode("agy://pair?code=test&host=fd7a%3A%3A1");
assert.equal(posted.length,5);
`
	if out, err := exec.Command(node, "-e", source).CombinedOutput(); err != nil {
		t.Fatalf("scan routing failed: %v\n%s", err, out)
	}
}
