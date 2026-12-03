package handler

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/tracerbiubiubiu/zhuzhao/internal/config"
)

// TestReferenceAssetsPageBrowserScenarios drives the real embedded page assets
// through the real page handlers against an exclusive loopback server. All
// auth, session, source and result responses are synthetic and served by the
// in-process mock below; no server-side admission, cursor binding, org scope
// or login path is exercised (those remain unverified here). The test is
// gated: it only runs when X03_REFERENCE_ASSETS_BROWSER=1 so ordinary runs
// stay offline and fast.
func TestReferenceAssetsPageBrowserScenarios(t *testing.T) {
	if os.Getenv("X03_REFERENCE_ASSETS_BROWSER") != "1" {
		t.Skip("browser scenarios need X03_REFERENCE_ASSETS_BROWSER=1")
	}
	node, err := exec.LookPath("node")
	if err != nil {
		t.Fatalf("node is required for browser scenarios: %v", err)
	}
	script, err := filepath.Abs(filepath.Join("testdata", "reference_assets_browser_check.mjs"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(script); err != nil {
		t.Fatalf("browser script missing: %v", err)
	}

	gin.SetMode(gin.TestMode)
	engine := gin.New()
	engine.GET(config.ReferenceAssetsPage, ReferenceAssetsPage)
	engine.GET(config.ReferenceAssetsPage+"/app.js", ReferenceAssetsPageScript)
	engine.GET(config.ReferenceAssetsPage+"/app.css", ReferenceAssetsPageStyles)

	// Mocked boundaries (synthetic, loopback-only): captcha probe, login and
	// the query endpoint. The control endpoint lets the driver script select
	// the canned response, arm an explicit hold gate for the next read, or
	// release that gate. Delays and gate waits happen outside the state lock
	// so scenario switches take effect mid-flight, and every completed read
	// is logged with its synthetic account id (never the Authorization value)
	// for order/pairing assertions.
	var hits atomic.Int64
	var mu sync.Mutex
	state := &scenario{Log: []queryRecord{}, done: make(chan struct{})}
	engine.GET("/api/v1/auth/captcha", func(c *gin.Context) {
		mu.Lock()
		defer mu.Unlock()
		c.JSON(http.StatusOK, gin.H{"data": gin.H{"enabled": false}})
	})
	engine.POST("/api/v1/auth/login", func(c *gin.Context) {
		var body struct {
			EmployeeNo string `json:"employee_no"`
		}
		_ = c.ShouldBindJSON(&body)
		name := strings.TrimSpace(body.EmployeeNo)
		if name == "" {
			name = "anonymous"
		}
		mu.Lock()
		defer mu.Unlock()
		c.JSON(http.StatusOK, gin.H{"data": gin.H{"access_token": "synthetic-token-" + name}})
	})
	engine.GET("/api/v1/extensions/reference-assets", func(c *gin.Context) {
		// The arrival count moves behind the plan snapshot so the driver's
		// "arrived and held" probe can only fire after this request has
		// actually selected its response and gate under the lock.
		mu.Lock()
		plan := state.plan(c)
		seq := hits.Add(1)
		mu.Unlock()
		started := time.Now()
		heldUntilGate := false
		unblockedBy := ""
		if plan.Hold {
			heldUntilGate = true
			select {
			case <-plan.GateCh:
				unblockedBy = "gate"
			case <-state.done:
				unblockedBy = "done"
			}
		}
		if plan.DelayMS > 0 {
			time.Sleep(plan.DelayMS)
		}
		if plan.Status == http.StatusOK {
			c.Data(http.StatusOK, "application/json; charset=utf-8", []byte(plan.Body))
		} else {
			if plan.Status == http.StatusServiceUnavailable {
				c.Header("Retry-After", "1")
			}
			c.JSON(plan.Status, gin.H{"reason": plan.Reason})
		}
		mu.Lock()
		state.Log = append(state.Log, queryRecord{
			Seq: seq, Account: accountLabel(c.Request.Header.Get("Authorization")), Query: c.Request.URL.RawQuery,
			Mode: plan.Mode, StartedMS: started.UnixMilli(), CompletedMS: time.Now().UnixMilli(),
			HeldUntilGate: heldUntilGate, ClientCanceled: c.Request.Context().Err() != nil,
			UnblockedBy: unblockedBy,
		})
		mu.Unlock()
	})
	engine.GET("/__x03/log", func(c *gin.Context) {
		mu.Lock()
		defer mu.Unlock()
		c.JSON(http.StatusOK, state.Log)
	})
	engine.POST("/__x03/control", func(c *gin.Context) {
		var next struct {
			Mode      string `json:"mode"`
			DelayMS   int64  `json:"delay_ms"`
			ResetHits bool   `json:"reset_hits"`
			Gate      string `json:"gate"`
			Action    string `json:"action"`
		}
		if err := c.BindJSON(&next); err != nil ||
			(next.Mode == "" && next.Action != "release" && next.Gate != "hold") {
			c.String(http.StatusBadRequest, "bad control")
			return
		}
		mu.Lock()
		defer mu.Unlock()
		if next.Action == "release" {
			if state.gate != nil {
				close(state.gate)
				state.gate = nil
			}
			c.String(http.StatusOK, "released")
			return
		}
		if next.Mode != "" {
			state.Mode, state.DelayMS = next.Mode, time.Duration(next.DelayMS)*time.Millisecond
		}
		if next.ResetHits {
			hits.Store(0)
		}
		if next.Gate == "hold" {
			state.HoldNext = true
			state.gate = make(chan struct{})
		}
		c.String(http.StatusOK, "ok")
	})
	engine.GET("/__x03/hits", func(c *gin.Context) {
		c.String(http.StatusOK, strconv.FormatInt(hits.Load(), 10))
	})

	server := httptest.NewServer(engine)
	// Cleanups run LIFO: close(done) first so a gate-held read cannot deadlock
	// server.Close, which waits for outstanding requests.
	t.Cleanup(server.Close)
	t.Cleanup(func() { close(state.done) })

	evidence := os.Getenv("X03_BROWSER_EVIDENCE_DIR")
	if evidence == "" {
		evidence = t.TempDir()
	}
	if err := os.MkdirAll(evidence, 0o755); err != nil {
		t.Fatal(err)
	}
	reportPath := filepath.Join(evidence, "browser-report.json")

	ctx := t.Context()
	cmd := exec.CommandContext(ctx, node, script, "--base", server.URL, "--report", reportPath, "--evidence", evidence)
	cmd.Env = append(os.Environ(), "ELECTRON_DISABLE_SECURITY_WARNINGS=1")
	out, execErr := cmd.CombinedOutput()
	t.Logf("browser driver output:\n%s", out)
	if execErr != nil {
		t.Fatalf("browser scenarios failed: %v", execErr)
	}
	data, readErr := os.ReadFile(reportPath)
	if readErr != nil {
		t.Fatalf("browser report missing: %v", readErr)
	}
	var report struct {
		Pass       bool     `json:"pass"`
		FailedCase []string `json:"failed_scenarios"`
	}
	if err := json.Unmarshal(data, &report); err != nil {
		t.Fatalf("browser report unreadable: %v", err)
	}
	if !report.Pass {
		t.Fatalf("browser scenarios reported failures: %s", strings.Join(report.FailedCase, ", "))
	}
}

type scenario struct {
	Mode     string
	DelayMS  time.Duration
	HoldNext bool
	gate     chan struct{}
	done     chan struct{}
	Log      []queryRecord
}

var cannedPages = map[string]string{
	// Two-page read: incomplete first page with a native next cursor.
	"page1": `{"items":[` +
		`{"device_id":"410101","name":"车间一号网关","owner_org_ref":"4101","category":"网关","status":"healthy","observed_at":"2026-11-30T02:10:00Z","stale":false},` +
		`{"device_id":"410102","name":"车间二号温控","owner_org_ref":"4101","category":"温控","status":"degraded","observed_at":"2026-11-29T18:40:00Z","stale":true}` +
		`],"next_cursor":"synthetic-cursor-page-2","complete":false,"source_id":"synthetic-directory","` +
		`observed_at":"2026-11-30T02:10:00Z","fetched_at":"2026-11-30T03:00:05Z","mapping_version":"synthetic-v1","warnings":[]}`,
	// Final page for the same applied query.
	"page2": `{"items":[` +
		`{"device_id":"410103","name":"车间三号摄像头","owner_org_ref":"4101","category":"摄像","status":"down","observed_at":"2026-11-30T01:55:00Z","stale":false}` +
		`],"complete":true,"source_id":"synthetic-directory","` +
		`observed_at":"2026-11-30T01:55:00Z","fetched_at":"2026-11-30T03:00:40Z","mapping_version":"synthetic-v1","warnings":[]}`,
	// Complete single page without a cursor (last page, nothing following).
	"singlepage": `{"items":[` +
		`{"device_id":"410201","name":"库房门禁","owner_org_ref":"4102","category":"门禁","status":"healthy","observed_at":"2026-11-30T02:30:00Z","stale":false}` +
		`],"complete":true,"source_id":"synthetic-directory","` +
		`observed_at":"2026-11-30T02:30:00Z","fetched_at":"2026-11-30T03:01:10Z","mapping_version":"synthetic-v1","warnings":[]}`,
	// Long Chinese names plus every freshness/status combination.
	"rows": `{"items":[` +
		`{"device_id":"420101","name":"南区联合车间恒温恒湿集中控制器组第二批次东侧走廊末端三号机组状态记录仪","owner_org_ref":"4201","category":"暖通","status":"healthy","observed_at":"2026-11-30T02:00:00Z","stale":false},` +
		`{"device_id":"420102","name":"北区水泵房压力监测仪","owner_org_ref":"4201","category":"传感","status":"down","observed_at":"2026-11-30T02:05:00Z","stale":false},` +
		`{"device_id":"420103","name":"东区配电室遥测终端","owner_org_ref":"4201","category":"终端","status":"unknown","observed_at":null,"stale":false},` +
		`{"device_id":"420104","name":"西区冷库温度记录仪","owner_org_ref":"4201","category":"传感","status":"degraded","observed_at":"2026-11-28T09:00:00Z","stale":true}` +
		`],"complete":true,"source_id":"synthetic-directory","` +
		`observed_at":"2026-11-30T02:05:00Z","fetched_at":"2026-11-30T03:02:00Z","mapping_version":"synthetic-v1","warnings":[]}`,
	"empty": `{"items":[],"complete":true,"source_id":"synthetic-directory","` +
		`observed_at":"2026-11-30T03:03:00Z","fetched_at":"2026-11-30T03:03:00Z","mapping_version":"synthetic-v1","warnings":[]}`,
	"not_queried": `{"items":[],"complete":true,"source_id":"synthetic-directory","` +
		`observed_at":"2026-11-30T03:04:00Z","fetched_at":"2026-11-30T03:04:00Z","mapping_version":"local-scope-v1","warnings":["source_not_queried"]}`,
	"partial": `{"items":[` +
		`{"device_id":"430101","name":"临时车间读数","owner_org_ref":"4301","category":"传感","status":"healthy","observed_at":"2026-11-30T02:20:00Z","stale":false}` +
		`],"next_cursor":"synthetic-cursor-partial","complete":false,"source_id":"synthetic-directory","` +
		`observed_at":"2026-11-30T02:20:00Z","fetched_at":"2026-11-30T03:05:00Z","mapping_version":"synthetic-v1","warnings":["source_partial"]}`,
}

// plan snapshots the canned answer for one read under the state lock. The
// caller releases the lock before applying plan.DelayMS or waiting on the
// hold gate, so scenario switches take effect while a read is still in
// flight. The gate wait also observes the test-done channel so a failed run
// can never leak a blocked handler.
func (s *scenario) plan(c *gin.Context) queryPlan {
	delay := s.DelayMS
	hold := s.HoldNext
	s.HoldNext = false
	// Selected under the lock at request entry: release/hold never race with
	// the post-lock wait, and a released (nil) gate can never be selected.
	gate := s.gate
	pick := func(name, body string) queryPlan {
		return queryPlan{Status: http.StatusOK, Body: body, DelayMS: delay, Mode: name, Hold: hold, GateCh: gate}
	}
	cursor := strings.TrimSpace(c.Query("cursor"))
	if s.Mode == "page1" && cursor == "synthetic-cursor-page-2" {
		return pick("page2", cannedPages["page2"])
	}
	if s.Mode == "partial" && cursor == "synthetic-cursor-partial" {
		return pick("partial_tail", `{"items":[],"complete":true,"source_id":"synthetic-directory","`+
			`observed_at":"2026-11-30T02:25:00Z","fetched_at":"2026-11-30T03:05:30Z","mapping_version":"synthetic-v1","warnings":[]}`)
	}
	if body, ok := cannedPages[s.Mode]; ok {
		return pick(s.Mode, body)
	}
	if s.Mode == "" {
		return queryPlan{Status: http.StatusInternalServerError, Reason: "no scenario armed", Mode: "unarmed", Hold: hold, GateCh: gate}
	}
	status := map[string]int{"503": http.StatusServiceUnavailable, "429": http.StatusTooManyRequests,
		"409": http.StatusConflict, "403": http.StatusForbidden, "401": http.StatusUnauthorized,
		"400": http.StatusBadRequest}[s.Mode]
	if status == 0 {
		return queryPlan{Status: http.StatusInternalServerError, Reason: "unknown scenario", Mode: s.Mode, Hold: hold, GateCh: gate}
	}
	reason := map[int]string{http.StatusServiceUnavailable: "source_unavailable", http.StatusTooManyRequests: "quota",
		http.StatusConflict: "contract_mismatch", http.StatusForbidden: "not_authorized",
		http.StatusUnauthorized: "session_expired", http.StatusBadRequest: "invalid_input"}[status]
	return queryPlan{Status: status, Reason: reason, DelayMS: delay, Mode: s.Mode, Hold: hold, GateCh: gate}
}

type queryPlan struct {
	Status  int
	Reason  string
	Body    string
	DelayMS time.Duration
	Mode    string
	Hold    bool
	GateCh  <-chan struct{}
}

type queryRecord struct {
	Seq            int64  `json:"seq"`
	Account        string `json:"account"`
	Query          string `json:"query"`
	Mode           string `json:"mode"`
	StartedMS      int64  `json:"started_ms"`
	CompletedMS    int64  `json:"completed_ms"`
	HeldUntilGate  bool   `json:"held_until_gate"`
	ClientCanceled bool   `json:"client_canceled"`
	UnblockedBy    string `json:"unblocked_by"`
}

// accountLabel keeps only the synthetic account id needed for pairing; the
// full Authorization value is never stored or printed.
func accountLabel(authorization string) string {
	const prefix = "Bearer synthetic-token-"
	if name := strings.TrimPrefix(authorization, prefix); name != authorization && name != "" {
		return name
	}
	return "unknown"
}
