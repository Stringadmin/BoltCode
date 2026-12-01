package automation

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"image/jpeg"
	"net/http"
	"net/http/httptest"
	"os"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Stringadmin/BoltCode/desktop/workbench"
)

// Runs against the same native WebView2 helper embedded in the deliverable.
func TestNativeBrowserAcceptance(t *testing.T) {
	if os.Getenv("BOLTCODE_NATIVE_ACCEPTANCE") != "1" {
		t.Skip("enable after building the Windows helper")
	}
	var fixed atomic.Bool
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/offline" {
			http.Error(w, "unavailable", http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		fmt.Fprintf(w, `<!doctype html><style>body{background:#bc292b}</style><input id="value"><button id="save">Save</button>
<script>const field=document.querySelector('#value');field.value=localStorage.getItem('demo')||'';
if(field.value) document.body.style.background='#31904f';
document.querySelector('#save').onclick=()=>{if(%t)localStorage.setItem('demo',field.value)}</script>`, fixed.Load())
	}))
	defer site.Close()
	client := New(os.DirFS("host/dist"))
	defer client.Close()
	steps := `[{"action":"assert_value","selector":"#value","value":""},{"action":"fill","selector":"#value","value":"sample"},{"action":"click","selector":"#save"},{"action":"reload"},{"action":"assert_value","selector":"#value","value":"sample"}]`
	run := func(path, want string) {
		t.Helper()
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		raw, err := client.Call(ctx, workbench.DesktopRequest{Operation: "browser_verify", URL: site.URL + path, Value: steps})
		if err != nil {
			t.Fatal(err)
		}
		var result workbench.BrowserCheckResult
		if err := json.Unmarshal(raw, &result); err != nil || result.Status != want {
			t.Fatalf("expected %s, got %s: %v %s", want, result.Status, err, result.Error)
		}
		if want == "error" {
			if len(result.Steps) != 1 || result.Steps[0].Detail != "页面返回 HTTP 503" || result.Screenshot != "" {
				t.Fatalf("bad outage evidence: %+v", result.Steps)
			}
			return
		}
		data, err := base64.StdEncoding.DecodeString(result.Screenshot)
		if err != nil || len(data) == 0 || len(data) > 128<<10 {
			t.Fatalf("invalid screenshot bytes %d, %v %s", len(data), err, result.CaptureError)
		}
		img, err := jpeg.Decode(bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		x, y := img.Bounds().Dx()/2, img.Bounds().Dy()/2
		r, g, _, _ := img.At(x, y).RGBA()
		if want == "passed" && g <= r*2 || want == "failed" && r <= g*2 {
			t.Fatalf("screenshot did not show the %s page: red=%d green=%d", want, r, g)
		}
	}
	run("/", "failed")
	fixed.Store(true)
	run("/", "passed")
	run("/offline", "error")
}
