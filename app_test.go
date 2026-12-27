package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/theunal/iptables-web/pkg/iptables"
)

type fakeIptables struct {
	calls []string

	versionResult string
	versionErr    error

	listRuleResult map[string][]iptables.TableList
	listRuleErr    error

	flushRuleErr             error
	flushMetricsErr          error
	deleteRuleErr            error
	insertRuleErr            error
	appendRuleErr            error
	replaceRuleErr           error
	listExecResult           string
	listExecErr              error
	execResult               string
	execErr                  error
	execArgs                 []string
	getRuleInfoResult        string
	getRuleInfoErr           error
	flushEmptyCustomChainErr error
	exportResult             string
	exportErr                error
	importErr                error
}

func (f *fakeIptables) record(kind string, parts ...string) {
	call := kind
	for _, p := range parts {
		call += "|" + p
	}
	f.calls = append(f.calls, call)
}

func (f *fakeIptables) Version() (string, error) {
	f.record("version")
	return f.versionResult, f.versionErr
}

func (f *fakeIptables) ListRule(table, chain string) (map[string][]iptables.TableList, error) {
	f.record("listRule", table, chain)
	return f.listRuleResult, f.listRuleErr
}

func (f *fakeIptables) FlushRule(table, chain string) error {
	f.record("flushRule", table, chain)
	return f.flushRuleErr
}

func (f *fakeIptables) FlushMetrics(table, chain, id string) error {
	f.record("flushMetrics", table, chain, id)
	return f.flushMetricsErr
}

func (f *fakeIptables) DeleteRule(table, chain, id string) error {
	f.record("deleteRule", table, chain, id)
	return f.deleteRuleErr
}

func (f *fakeIptables) InsertRule(table, chain, args string) error {
	f.record("insertRule", table, chain, args)
	return f.insertRuleErr
}

func (f *fakeIptables) AppendRule(table, chain, args string) error {
	f.record("appendRule", table, chain, args)
	return f.appendRuleErr
}

func (f *fakeIptables) ReplaceRule(table, chain, id, rule string) error {
	f.record("replaceRule", table, chain, id, rule)
	return f.replaceRuleErr
}

func (f *fakeIptables) ListExec(table, chain string) (string, error) {
	f.record("listExec", table, chain)
	return f.listExecResult, f.listExecErr
}

func (f *fakeIptables) Exec(param ...string) (string, error) {
	f.execArgs = append([]string(nil), param...)
	f.record("exec", strings.Join(param, " "))
	return f.execResult, f.execErr
}

func (f *fakeIptables) GetRuleInfo(table, chain, id string) (string, error) {
	f.record("getRuleInfo", table, chain, id)
	return f.getRuleInfoResult, f.getRuleInfoErr
}

func (f *fakeIptables) FlushEmptyCustomChain() error {
	f.record("flushEmptyCustomChain")
	return f.flushEmptyCustomChainErr
}

func (f *fakeIptables) Export(table, chain string) (string, error) {
	f.record("export", table, chain)
	return f.exportResult, f.exportErr
}

func (f *fakeIptables) Import(rule string) error {
	f.record("import", rule)
	return f.importErr
}

func (f *fakeIptables) lastCall() string {
	if len(f.calls) == 0 {
		return ""
	}
	return f.calls[len(f.calls)-1]
}

func testConfig() Config {
	return Config{
		Address:    ":10001",
		Username:   "admin",
		Password:   "test-password-123",
		EnableExec: true,
	}
}

func newTestHandler(t *testing.T, cfg Config, v4, v6 iptables.Iptableser) http.Handler {
	t.Helper()
	app, err := newApp(v4, v6, cfg)
	if err != nil {
		t.Fatalf("newApp: %v", err)
	}
	return app.handler()
}

func doRequest(h http.Handler, method, target, body string, setup func(*http.Request)) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, target, strings.NewReader(body))
	if setup != nil {
		setup(req)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func withAuth(req *http.Request) {
	req.SetBasicAuth("admin", "test-password-123")
}

func postJSONReq(body string) func(*http.Request) {
	return func(req *http.Request) {
		withAuth(req)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Requested-With", "iptables-web")
		req.Header.Set("Origin", "http://"+req.Host)
		req.Header.Set("Sec-Fetch-Site", "same-origin")
		_ = body
	}
}

func postJSON(h http.Handler, target, body string) *httptest.ResponseRecorder {
	return doRequest(h, http.MethodPost, target, body, postJSONReq(body))
}

type envelope struct {
	Code int             `json:"code"`
	Msg  string          `json:"msg"`
	Data json.RawMessage `json:"data"`
}

func decodeEnvelope(t *testing.T, rec *httptest.ResponseRecorder) envelope {
	t.Helper()
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		t.Fatalf("Content-Type = %q, want application/json; body=%s", ct, rec.Body.String())
	}
	var env envelope
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatalf("response is not JSON: %v; body=%s", err, rec.Body.String())
	}
	return env
}

func clearIPTWebEnv(t *testing.T) {
	t.Helper()
	keys := []string{
		"IPT_WEB_ADDRESS", "IPT_WEB_USERNAME", "IPT_WEB_PASSWORD",
		"IPT_WEB_TLS_CERT", "IPT_WEB_TLS_KEY", "IPT_WEB_ENABLE_EXEC",
		"IPT_WEB_HSTS", "IPT_WEB_TRUSTED_PROXIES", "IPT_WEB_SAVE_V4",
		"IPT_WEB_SAVE_V6", "IPT_WEB_RESTORE_ON_START",
	}
	for _, key := range keys {
		if value, ok := os.LookupEnv(key); ok {
			t.Cleanup(func() { _ = os.Setenv(key, value) })
		} else {
			t.Cleanup(func() { _ = os.Unsetenv(key) })
		}
		_ = os.Unsetenv(key)
	}
}

func TestLoadConfigDefaults(t *testing.T) {
	clearIPTWebEnv(t)

	cfg, err := loadConfig(nil)
	if err != nil {
		t.Fatalf("loadConfig: %v", err)
	}
	if cfg.Address != "127.0.0.1:10001" {
		t.Fatalf("default address = %q, want 127.0.0.1:10001", cfg.Address)
	}
	if cfg.EnableExec {
		t.Fatal("raw exec must be disabled by default")
	}
	if cfg.HSTS || cfg.RestoreOnStart {
		t.Fatalf("unexpected enabled boolean defaults: %+v", cfg)
	}
	if cfg.SaveV4Path != "" || cfg.SaveV6Path != "" || len(cfg.TrustedProxies) != 0 {
		t.Fatalf("unexpected optional defaults: %+v", cfg)
	}
	if cfg.Username != "admin" || !cfg.PasswordGenerated || len(cfg.Password) < 32 {
		t.Fatalf("unexpected credentials defaults: %+v", cfg)
	}
}

func TestLoadConfigOptionalSettings(t *testing.T) {
	clearIPTWebEnv(t)

	cfg, err := loadConfig([]string{
		"-enable-exec",
		"-hsts",
		"-trusted-proxies", "127.0.0.1,::1,10.0.0.0/8",
		"-save-v4", " /var/lib/iptables-web/rules.v4 ",
		"-save-v6", "/var/lib/iptables-web/rules.v6",
		"-restore-on-start",
	})
	if err != nil {
		t.Fatalf("loadConfig: %v", err)
	}
	if !cfg.EnableExec || !cfg.HSTS || !cfg.RestoreOnStart {
		t.Fatalf("flags were not applied: %+v", cfg)
	}
	if cfg.SaveV4Path != "/var/lib/iptables-web/rules.v4" || cfg.SaveV6Path != "/var/lib/iptables-web/rules.v6" {
		t.Fatalf("save paths = %q, %q", cfg.SaveV4Path, cfg.SaveV6Path)
	}
	if len(cfg.TrustedProxies) != 3 {
		t.Fatalf("trusted proxies = %d, want 3", len(cfg.TrustedProxies))
	}
	if !cfg.TrustedProxies[0].Contains(net.ParseIP("127.0.0.1")) ||
		!cfg.TrustedProxies[1].Contains(net.ParseIP("::1")) ||
		!cfg.TrustedProxies[2].Contains(net.ParseIP("10.1.2.3")) {
		t.Fatalf("unexpected parsed trusted proxies: %+v", cfg.TrustedProxies)
	}

	t.Setenv("IPT_WEB_HSTS", "not-a-bool")
	if _, err := loadConfig(nil); err == nil {
		t.Fatal("expected error for invalid IPT_WEB_HSTS")
	}
	t.Setenv("IPT_WEB_HSTS", "false")
	t.Setenv("IPT_WEB_RESTORE_ON_START", "not-a-bool")
	if _, err := loadConfig(nil); err == nil {
		t.Fatal("expected error for invalid IPT_WEB_RESTORE_ON_START")
	}
	t.Setenv("IPT_WEB_RESTORE_ON_START", "false")
	for _, bad := range []string{"not-an-ip", "127.0.0.1/33", "127.0.0.1,bad"} {
		t.Setenv("IPT_WEB_TRUSTED_PROXIES", bad)
		if _, err := loadConfig(nil); err == nil {
			t.Fatalf("expected error for invalid trusted proxies %q", bad)
		}
	}
}

func TestLoadConfig(t *testing.T) {
	t.Setenv("IPT_WEB_ADDRESS", ":9000")
	t.Setenv("IPT_WEB_USERNAME", "envuser")
	t.Setenv("IPT_WEB_PASSWORD", "env-password-123")
	t.Setenv("IPT_WEB_ENABLE_EXEC", "false")
	t.Setenv("IPT_WEB_TLS_CERT", "")
	t.Setenv("IPT_WEB_TLS_KEY", "")

	cfg, err := loadConfig([]string{"-u", "flaguser"})
	if err != nil {
		t.Fatalf("loadConfig: %v", err)
	}
	if cfg.Address != ":9000" || cfg.Username != "flaguser" || cfg.Password != "env-password-123" || cfg.EnableExec {
		t.Fatalf("unexpected config: %+v", cfg)
	}
	if cfg.PasswordGenerated {
		t.Fatal("password should not be marked generated when configured")
	}

	cfg, err = loadConfig([]string{"-a", ":8080", "-p", "cli-password-123", "-enable-exec"})
	if err != nil {
		t.Fatalf("loadConfig with flags: %v", err)
	}
	if cfg.Address != ":8080" || cfg.Password != "cli-password-123" || !cfg.EnableExec {
		t.Fatalf("CLI flags should override env: %+v", cfg)
	}
}

func TestLoadConfigGeneratesStrongPassword(t *testing.T) {
	t.Setenv("IPT_WEB_ADDRESS", ":10001")
	t.Setenv("IPT_WEB_USERNAME", "admin")
	t.Setenv("IPT_WEB_PASSWORD", "")
	t.Setenv("IPT_WEB_ENABLE_EXEC", "true")
	t.Setenv("IPT_WEB_TLS_CERT", "")
	t.Setenv("IPT_WEB_TLS_KEY", "")

	cfg1, err := loadConfig(nil)
	if err != nil {
		t.Fatalf("loadConfig: %v", err)
	}
	cfg2, err := loadConfig(nil)
	if err != nil {
		t.Fatalf("loadConfig: %v", err)
	}
	if !cfg1.PasswordGenerated || len(cfg1.Password) < 32 {
		t.Fatalf("expected generated password of at least 32 chars, got len=%d generated=%v", len(cfg1.Password), cfg1.PasswordGenerated)
	}
	if cfg1.Password == cfg2.Password {
		t.Fatal("generated passwords must differ between runs")
	}
}

func TestLoadConfigHelpDoesNotExposeEnvironmentPassword(t *testing.T) {
	const secret = "super-secret-env-password-123"
	t.Setenv("IPT_WEB_ADDRESS", ":10001")
	t.Setenv("IPT_WEB_USERNAME", "admin")
	t.Setenv("IPT_WEB_PASSWORD", secret)
	t.Setenv("IPT_WEB_ENABLE_EXEC", "true")
	t.Setenv("IPT_WEB_TLS_CERT", "")
	t.Setenv("IPT_WEB_TLS_KEY", "")

	oldStderr := os.Stderr
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stderr = w
	_, loadErr := loadConfig([]string{"-h"})
	_ = w.Close()
	os.Stderr = oldStderr
	out, _ := io.ReadAll(r)
	_ = r.Close()

	if !errors.Is(loadErr, flag.ErrHelp) {
		t.Fatalf("loadConfig(-h) error = %v, want flag.ErrHelp", loadErr)
	}
	if strings.Contains(string(out), secret) {
		t.Fatalf("help output exposed the environment password: %s", out)
	}
	if !strings.Contains(string(out), "IPT_WEB_PASSWORD") {
		t.Fatalf("help output should still mention IPT_WEB_PASSWORD: %s", out)
	}
}

func TestLoadConfigValidation(t *testing.T) {
	t.Setenv("IPT_WEB_ADDRESS", ":10001")
	t.Setenv("IPT_WEB_USERNAME", "admin")
	t.Setenv("IPT_WEB_PASSWORD", "secret-password")
	t.Setenv("IPT_WEB_TLS_CERT", "")
	t.Setenv("IPT_WEB_TLS_KEY", "")
	t.Setenv("IPT_WEB_ENABLE_EXEC", "not-a-bool")
	if _, err := loadConfig(nil); err == nil {
		t.Fatal("expected error for invalid IPT_WEB_ENABLE_EXEC")
	}

	t.Setenv("IPT_WEB_ENABLE_EXEC", "true")
	t.Setenv("IPT_WEB_TLS_CERT", "cert.pem")
	if _, err := loadConfig(nil); err == nil {
		t.Fatal("expected error when only TLS cert is set")
	}
	t.Setenv("IPT_WEB_TLS_KEY", "key.pem")
	if cfg, err := loadConfig(nil); err != nil || cfg.TLSCert != "cert.pem" || cfg.TLSKey != "key.pem" {
		t.Fatalf("expected valid TLS config, got %+v, %v", cfg, err)
	}

	t.Setenv("IPT_WEB_TLS_CERT", "")
	t.Setenv("IPT_WEB_TLS_KEY", "")
	t.Setenv("IPT_WEB_ADDRESS", "  ")
	if _, err := loadConfig(nil); err == nil {
		t.Fatal("expected error for blank address")
	}
	if _, err := loadConfig([]string{"-a", ":8080", "-u", "  "}); err == nil {
		t.Fatal("expected error for blank username")
	}
}

func TestAuth(t *testing.T) {
	fake := &fakeIptables{}
	h := newTestHandler(t, testConfig(), fake, fake)

	rec := doRequest(h, http.MethodGet, "/config", "", nil)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("no credentials status = %d, want 401", rec.Code)
	}
	if got := rec.Header().Get("WWW-Authenticate"); !strings.HasPrefix(got, "Basic realm=") {
		t.Fatalf("WWW-Authenticate = %q", got)
	}
	env := decodeEnvelope(t, rec)
	if env.Code != 1 || env.Msg == "" {
		t.Fatalf("unexpected unauthorized envelope: %+v", env)
	}

	rec = doRequest(h, http.MethodGet, "/config", "", func(req *http.Request) {
		req.SetBasicAuth("admin", "wrong-password")
	})
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("wrong password status = %d, want 401", rec.Code)
	}

	rec = doRequest(h, http.MethodGet, "/config", "", func(req *http.Request) {
		req.SetBasicAuth("wrong-user", "test-password-123")
	})
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("wrong username status = %d, want 401", rec.Code)
	}

	rec = doRequest(h, http.MethodGet, "/config", "", withAuth)
	if rec.Code != http.StatusOK {
		t.Fatalf("valid credentials status = %d, want 200; body=%s", rec.Code, rec.Body.String())
	}
	env = decodeEnvelope(t, rec)
	if env.Code != 0 {
		t.Fatalf("unexpected envelope: %+v", env)
	}
	var cfg map[string]bool
	if err := json.Unmarshal(env.Data, &cfg); err != nil || cfg["enableExec"] != true {
		t.Fatalf("config data = %s, err=%v", env.Data, err)
	}
}

func TestAuthRateLimit(t *testing.T) {
	fake := &fakeIptables{}
	h := newTestHandler(t, testConfig(), fake, fake)

	for i := 0; i < authFailureLimit; i++ {
		rec := doRequest(h, http.MethodGet, "/config", "", func(req *http.Request) {
			req.SetBasicAuth("admin", "wrong-password")
			req.RemoteAddr = "192.0.2.10:40000"
		})
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("failure %d status = %d, want 401", i+1, rec.Code)
		}
	}

	rec := doRequest(h, http.MethodGet, "/config", "", func(req *http.Request) {
		withAuth(req)
		req.RemoteAddr = "192.0.2.10:40001"
	})
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("blocked request status = %d, want 429", rec.Code)
	}
	if rec.Header().Get("Retry-After") == "" {
		t.Fatal("expected Retry-After header on 429")
	}
	if env := decodeEnvelope(t, rec); env.Code != 1 {
		t.Fatalf("unexpected 429 envelope: %+v", env)
	}

	// Another client address is unaffected.
	rec = doRequest(h, http.MethodGet, "/config", "", func(req *http.Request) {
		withAuth(req)
		req.RemoteAddr = "192.0.2.11:40000"
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("other client status = %d, want 200", rec.Code)
	}
}

func TestAuthSuccessResetsFailures(t *testing.T) {
	fake := &fakeIptables{}
	h := newTestHandler(t, testConfig(), fake, fake)
	const ip = "192.0.2.20:1234"
	for i := 0; i < authFailureLimit-1; i++ {
		rec := doRequest(h, http.MethodGet, "/config", "", func(req *http.Request) {
			req.SetBasicAuth("admin", "wrong-password")
			req.RemoteAddr = ip
		})
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("failure %d status = %d", i+1, rec.Code)
		}
	}
	rec := doRequest(h, http.MethodGet, "/config", "", func(req *http.Request) {
		withAuth(req)
		req.RemoteAddr = ip
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("valid request status = %d, want 200", rec.Code)
	}
	for i := 0; i < authFailureLimit; i++ {
		rec := doRequest(h, http.MethodGet, "/config", "", func(req *http.Request) {
			req.SetBasicAuth("admin", "wrong-password")
			req.RemoteAddr = ip
		})
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("post-reset failure %d status = %d, want 401 (counter should have reset)", i+1, rec.Code)
		}
	}
}

func TestFailureLimiterWindow(t *testing.T) {
	l := newFailureLimiter(2, time.Minute)
	if !l.Allow("1.2.3.4") {
		t.Fatal("fresh limiter should allow")
	}
	l.Fail("1.2.3.4")
	l.Fail("1.2.3.4")
	if l.Allow("1.2.3.4") {
		t.Fatal("limiter should block after max failures")
	}
	if !l.Allow("5.6.7.8") {
		t.Fatal("other IP should still be allowed")
	}
	l.mu.Lock()
	l.failures["1.2.3.4"].reset = time.Now().Add(-time.Second)
	l.mu.Unlock()
	if !l.Allow("1.2.3.4") {
		t.Fatal("limiter should allow after window expires")
	}
	l.Fail("1.2.3.4")
	if !l.Allow("1.2.3.4") {
		t.Fatal("expired record should restart count at 1")
	}
}

func TestCSRFProtection(t *testing.T) {
	fake := &fakeIptables{}
	h := newTestHandler(t, testConfig(), fake, fake)
	body := `{"table":"filter","chain":"INPUT"}`

	rec := doRequest(h, http.MethodPost, "/flushRule", body, func(req *http.Request) {
		withAuth(req)
		req.Header.Set("Content-Type", "application/json")
	})
	if rec.Code != http.StatusForbidden {
		t.Fatalf("missing CSRF header status = %d, want 403", rec.Code)
	}
	if env := decodeEnvelope(t, rec); env.Code != 1 {
		t.Fatalf("unexpected envelope: %+v", env)
	}

	rec = doRequest(h, http.MethodPost, "/flushRule", body, func(req *http.Request) {
		withAuth(req)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Requested-With", "XMLHttpRequest")
	})
	if rec.Code != http.StatusForbidden {
		t.Fatalf("wrong CSRF header status = %d, want 403", rec.Code)
	}

	rec = doRequest(h, http.MethodPost, "/flushRule", body, func(req *http.Request) {
		withAuth(req)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Requested-With", "iptables-web")
		req.Header.Set("Origin", "http://evil.example")
	})
	if rec.Code != http.StatusForbidden {
		t.Fatalf("cross-origin status = %d, want 403", rec.Code)
	}

	rec = doRequest(h, http.MethodPost, "/flushRule", body, func(req *http.Request) {
		withAuth(req)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Requested-With", "iptables-web")
		req.Header.Set("Sec-Fetch-Site", "cross-site")
	})
	if rec.Code != http.StatusForbidden {
		t.Fatalf("cross-site fetch status = %d, want 403", rec.Code)
	}
	if len(fake.calls) != 0 {
		t.Fatalf("rejected requests must not reach iptables, calls=%v", fake.calls)
	}

	rec = doRequest(h, http.MethodPost, "/flushRule", body, func(req *http.Request) {
		withAuth(req)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Requested-With", "iptables-web")
		req.Header.Set("Origin", "https://"+req.Host)
		req.Header.Set("Sec-Fetch-Site", "same-origin")
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("same-origin request status = %d, want 200; body=%s", rec.Code, rec.Body.String())
	}
	if fake.lastCall() != "flushRule|filter|INPUT" {
		t.Fatalf("unexpected call: %q", fake.lastCall())
	}
}

func TestJSONDecodingValidation(t *testing.T) {
	fake := &fakeIptables{}
	h := newTestHandler(t, testConfig(), fake, fake)

	cases := []struct {
		name        string
		contentType string
		body        string
		wantStatus  int
	}{
		{"form content type", "application/x-www-form-urlencoded", `table=filter`, http.StatusUnsupportedMediaType},
		{"missing content type", "", `{"table":"filter"}`, http.StatusUnsupportedMediaType},
		{"jsonp content type", "application/jsonp", `{"table":"filter"}`, http.StatusUnsupportedMediaType},
		{"json suffix content type", "application/json-sec", `{"table":"filter"}`, http.StatusUnsupportedMediaType},
		{"malformed content type", "application/json; charset", `{"table":"filter"}`, http.StatusUnsupportedMediaType},
		{"malformed json", "application/json", `{`, http.StatusBadRequest},
		{"unknown field", "application/json", `{"table":"filter","unknown":true}`, http.StatusBadRequest},
		{"trailing json", "application/json", `{"table":"filter"}{"table":"nat"}`, http.StatusBadRequest},
		{"non-object json", "application/json", `[]`, http.StatusBadRequest},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := doRequest(h, http.MethodPost, "/flushRule", tc.body, func(req *http.Request) {
				withAuth(req)
				req.Header.Set("X-Requested-With", "iptables-web")
				if tc.contentType != "" {
					req.Header.Set("Content-Type", tc.contentType)
				}
			})
			if rec.Code != tc.wantStatus {
				t.Fatalf("status = %d, want %d; body=%s", rec.Code, tc.wantStatus, rec.Body.String())
			}
			if env := decodeEnvelope(t, rec); env.Code != 1 {
				t.Fatalf("unexpected envelope: %+v", env)
			}
		})
	}

	large := `{"table":"` + strings.Repeat("a", maxRequestBody+1) + `"}`
	rec := doRequest(h, http.MethodPost, "/flushRule", large, func(req *http.Request) {
		withAuth(req)
		req.Header.Set("X-Requested-With", "iptables-web")
		req.Header.Set("Content-Type", "application/json")
	})
	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("oversized body status = %d, want 413", rec.Code)
	}
	if len(fake.calls) != 0 {
		t.Fatalf("invalid requests must not reach iptables, calls=%v", fake.calls)
	}

	rec = doRequest(h, http.MethodPost, "/flushRule", `{"table":"filter"}`, func(req *http.Request) {
		withAuth(req)
		req.Header.Set("X-Requested-With", "iptables-web")
		req.Header.Set("Content-Type", "application/json; charset=utf-8")
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("content type with charset status = %d, want 200; body=%s", rec.Code, rec.Body.String())
	}
}

func TestExecEndpoint(t *testing.T) {
	disabledCfg := testConfig()
	disabledCfg.EnableExec = false
	fake := &fakeIptables{execResult: "should not run"}
	h := newTestHandler(t, disabledCfg, fake, fake)
	rec := postJSON(h, "/exec", `{"args":"-L"}`)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("disabled exec status = %d, want 403", rec.Code)
	}
	if len(fake.calls) != 0 {
		t.Fatalf("disabled exec must not call iptables, calls=%v", fake.calls)
	}
	// Even malformed bodies must not reveal anything when disabled.
	rec = postJSON(h, "/exec", `not-json`)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("disabled exec with malformed body status = %d, want 403", rec.Code)
	}

	v4 := &fakeIptables{execResult: "v4 output"}
	v6 := &fakeIptables{execResult: "v6 output"}
	h = newTestHandler(t, testConfig(), v4, v6)

	rec = postJSON(h, "/exec", `{"args":"-t filter -L INPUT -nv","protocol":"ipv6"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("exec status = %d, want 200; body=%s", rec.Code, rec.Body.String())
	}
	wantArgs := []string{"-t", "filter", "-L", "INPUT", "-nv"}
	if fmt.Sprint(v6.execArgs) != fmt.Sprint(wantArgs) {
		t.Fatalf("exec args = %#v, want %#v", v6.execArgs, wantArgs)
	}
	if len(v4.calls) != 0 {
		t.Fatalf("ipv4 fake should not be called, calls=%v", v4.calls)
	}
	var out string
	env := decodeEnvelope(t, rec)
	if err := json.Unmarshal(env.Data, &out); err != nil || out != "v6 output" {
		t.Fatalf("exec data = %s, err=%v", env.Data, err)
	}

	// Quoted arguments survive splitting.
	rec = postJSON(h, "/exec", `{"args":"-m comment --comment \"hello world\" -j ACCEPT"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("quoted exec status = %d, want 200", rec.Code)
	}
	if got := fmt.Sprint(v4.execArgs); got != "[-m comment --comment hello world -j ACCEPT]" {
		t.Fatalf("quoted exec args = %s", got)
	}

	badCases := []struct {
		name string
		args string
	}{
		{"unterminated quote", `--comment "abc`},
		{"too many args", strings.Repeat(" -p", maxCommandArgs+1)},
		{"argument too long", "-p " + strings.Repeat("a", maxCommandArgLen+1)},
		{"command too long", strings.Repeat("a", maxCommandReqSize+1)},
	}
	for _, tc := range badCases {
		t.Run(tc.name, func(t *testing.T) {
			v4.calls = nil
			v4.execArgs = nil
			payload, _ := json.Marshal(map[string]string{"args": tc.args})
			rec := postJSON(h, "/exec", string(payload))
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want 400; body=%s", rec.Code, rec.Body.String())
			}
			if len(v4.calls) != 0 {
				t.Fatalf("invalid exec must not call iptables, calls=%v", v4.calls)
			}
		})
	}

	v4.execErr = errors.New("iptables failed")
	rec = postJSON(h, "/exec", `{"args":"-L"}`)
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("exec failure status = %d, want 500", rec.Code)
	}
}

func TestCommandEndpoints(t *testing.T) {
	v4 := &fakeIptables{
		versionResult: "iptables v1.8.10 (nf_tables)",
		listRuleResult: map[string][]iptables.TableList{
			"system": {
				iptables.SystemTable{
					SystemTitle: iptables.SystemTitle{Chain: "INPUT", Policy: "ACCEPT", Packets: "10", Bytes: "840"},
					Column:      []iptables.Column{{Num: "1", Target: "ACCEPT", Prot: "all", Action: ""}},
				},
			},
			"custom": {},
		},
		listExecResult:    "-A INPUT -j ACCEPT",
		getRuleInfoResult: "-A INPUT -p tcp -j ACCEPT",
		exportResult:      "*filter\n:INPUT ACCEPT [0:0]\nCOMMIT",
	}
	h := newTestHandler(t, testConfig(), v4, v4)

	tests := []struct {
		name         string
		method       string
		target       string
		body         string
		wantStatus   int
		wantCall     string
		wantContains string
	}{
		{"version", http.MethodGet, "/version?protocol=ipv4", "", http.StatusOK, "version", `"iptables v1.8.10 (nf_tables)"`},
		{"listRule", http.MethodPost, "/listRule", `{"table":"filter"}`, http.StatusOK, "listRule|filter|", `"chain":"INPUT"`},
		{"listExec", http.MethodPost, "/listExec", `{"table":"nat","chain":"PREROUTING"}`, http.StatusOK, "listExec|nat|PREROUTING", `"-A INPUT -j ACCEPT"`},
		{"flushRule", http.MethodPost, "/flushRule", `{"table":"nat","chain":"PREROUTING"}`, http.StatusOK, "flushRule|nat|PREROUTING", "null"},
		{"flushMetrics", http.MethodPost, "/flushMetrics", `{"table":"filter","chain":"INPUT","id":"3"}`, http.StatusOK, "flushMetrics|filter|INPUT|3", "null"},
		{"flushMetrics all", http.MethodPost, "/flushMetrics", `{}`, http.StatusOK, "flushMetrics|||", "null"},
		{"deleteRule", http.MethodPost, "/deleteRule", `{"table":"filter","chain":"INPUT","id":"2"}`, http.StatusOK, "deleteRule|filter|INPUT|2", "null"},
		{"getRuleInfo", http.MethodPost, "/getRuleInfo", `{"table":"filter","chain":"INPUT","id":"1"}`, http.StatusOK, "getRuleInfo|filter|INPUT|1", `"-A INPUT -p tcp -j ACCEPT"`},
		{"flushEmptyCustomChain", http.MethodPost, "/flushEmptyCustomChain", `{}`, http.StatusOK, "flushEmptyCustomChain", "null"},
		{"export", http.MethodPost, "/export", `{"table":"nat"}`, http.StatusOK, "export|nat|", `"*filter\n:INPUT ACCEPT [0:0]\nCOMMIT"`},
		{"import", http.MethodPost, "/import", `{"rule":"*filter\nCOMMIT"}`, http.StatusOK, "import|*filter\nCOMMIT", "null"},
		{"insertRule", http.MethodPost, "/insertRule", `{"table":"filter","chain":"INPUT","args":"-p tcp -j ACCEPT"}`, http.StatusOK, "insertRule|filter|INPUT|-p tcp -j ACCEPT", "null"},
		{"appendRule", http.MethodPost, "/appendRule", `{"table":"filter","chain":"OUTPUT","args":"-j DROP"}`, http.StatusOK, "appendRule|filter|OUTPUT|-j DROP", "null"},
		{"replaceRule", http.MethodPost, "/replaceRule", `{"table":"filter","chain":"INPUT","id":"2","rule":"-A INPUT -j DROP"}`, http.StatusOK, "replaceRule|filter|INPUT|2|-A INPUT -j DROP", "null"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			v4.calls = nil
			var rec *httptest.ResponseRecorder
			if tc.method == http.MethodGet {
				rec = doRequest(h, tc.method, tc.target, "", withAuth)
			} else {
				rec = postJSON(h, tc.target, tc.body)
			}
			if rec.Code != tc.wantStatus {
				t.Fatalf("status = %d, want %d; body=%s", rec.Code, tc.wantStatus, rec.Body.String())
			}
			env := decodeEnvelope(t, rec)
			if env.Code != 0 {
				t.Fatalf("unexpected envelope: %+v", env)
			}
			if tc.wantCall != "" && v4.lastCall() != tc.wantCall {
				t.Fatalf("call = %q, want %q", v4.lastCall(), tc.wantCall)
			}
			if tc.wantContains != "" && !strings.Contains(string(env.Data), tc.wantContains) {
				t.Fatalf("data = %s, want it to contain %s", env.Data, tc.wantContains)
			}
		})
	}
}

func TestProtocolSelection(t *testing.T) {
	v4 := &fakeIptables{versionResult: "v4"}
	v6 := &fakeIptables{versionResult: "v6"}
	h := newTestHandler(t, testConfig(), v4, v6)

	rec := doRequest(h, http.MethodGet, "/version?protocol=ipv6", "", withAuth)
	if rec.Code != http.StatusOK || v6.lastCall() != "version" || len(v4.calls) != 0 {
		t.Fatalf("ipv6 version failed: status=%d body=%s v4=%v v6=%v", rec.Code, rec.Body.String(), v4.calls, v6.calls)
	}

	// No ipv6 implementation available.
	h = newTestHandler(t, testConfig(), v4, nil)
	rec = doRequest(h, http.MethodGet, "/version?protocol=ipv6", "", withAuth)
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("missing ipv6 status = %d, want 503; body=%s", rec.Code, rec.Body.String())
	}

	rec = doRequest(h, http.MethodGet, "/version?protocol=ipv5", "", withAuth)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("invalid protocol status = %d, want 400", rec.Code)
	}

	rec = postJSON(h, "/listRule", `{"table":"filter","protocol":"ipv6"}`)
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("missing ipv6 listRule status = %d, want 503", rec.Code)
	}
}

func TestCommandErrorMapping(t *testing.T) {
	fake := &fakeIptables{}
	h := newTestHandler(t, testConfig(), fake, fake)

	cases := []struct {
		name       string
		err        error
		wantStatus int
	}{
		{"invalid argument", fmt.Errorf("%w: invalid rule id", iptables.ErrInvalidArgument), http.StatusBadRequest},
		{"rule not found", fmt.Errorf("%w: rule id 9", iptables.ErrRuleNotFound), http.StatusNotFound},
		{"unavailable", fmt.Errorf("%w: ipv4", errUnavailable), http.StatusServiceUnavailable},
		{"internal", errors.New("kernel said no"), http.StatusInternalServerError},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fake.getRuleInfoErr = tc.err
			rec := postJSON(h, "/getRuleInfo", `{"table":"filter","chain":"INPUT","id":"9"}`)
			if rec.Code != tc.wantStatus {
				t.Fatalf("status = %d, want %d; body=%s", rec.Code, tc.wantStatus, rec.Body.String())
			}
			env := decodeEnvelope(t, rec)
			if env.Code != 1 || env.Msg == "" {
				t.Fatalf("unexpected envelope: %+v", env)
			}
		})
	}
}

func TestSecurityHeadersStaticAndDocs(t *testing.T) {
	fake := &fakeIptables{}
	h := newTestHandler(t, testConfig(), fake, fake)

	// UI routes require authentication, including static assets.
	rec := doRequest(h, http.MethodGet, "/", "", nil)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated index status = %d, want 401", rec.Code)
	}

	rec = doRequest(h, http.MethodGet, "/", "", withAuth)
	if rec.Code != http.StatusOK {
		t.Fatalf("index status = %d, want 200; body=%s", rec.Code, rec.Body.String())
	}
	indexHTML := rec.Body.String()
	if !strings.Contains(indexHTML, `<div id="root"></div>`) {
		t.Fatal("index HTML missing root element")
	}
	if strings.Contains(indexHTML, "http://") || strings.Contains(indexHTML, "https://") && !strings.Contains(indexHTML, "schema") {
		// Asset URLs must remain same-origin relative paths.
		t.Fatalf("index HTML contains absolute remote URLs: %s", indexHTML)
	}
	scriptTag := regexp.MustCompile(`<script[^>]*>`)
	inlined := false
	for _, tag := range scriptTag.FindAllString(indexHTML, -1) {
		if !strings.Contains(tag, "src=") {
			inlined = true
			break
		}
	}
	if inlined {
		t.Fatalf("index HTML must not contain inline scripts: %s", indexHTML)
	}
	csp := rec.Header().Get("Content-Security-Policy")
	for _, want := range []string{"default-src 'self'", "script-src 'self'", "style-src 'self'", "frame-ancestors 'none'", "object-src 'none'"} {
		if !strings.Contains(csp, want) {
			t.Fatalf("CSP = %q, missing %q", csp, want)
		}
	}
	if strings.Contains(csp, "unsafe-inline") || strings.Contains(csp, "unsafe-eval") {
		t.Fatalf("CSP must not allow unsafe script/style: %q", csp)
	}
	if got := rec.Header().Get("X-Content-Type-Options"); got != "nosniff" {
		t.Fatalf("X-Content-Type-Options = %q", got)
	}
	if got := rec.Header().Get("X-Frame-Options"); got != "DENY" {
		t.Fatalf("X-Frame-Options = %q", got)
	}
	if got := rec.Header().Get("Referrer-Policy"); got != "no-referrer" {
		t.Fatalf("Referrer-Policy = %q", got)
	}
	if got := rec.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("index Cache-Control = %q", got)
	}
	if got := rec.Header().Get("Strict-Transport-Security"); got != "" {
		t.Fatalf("HSTS must not be set without TLS, got %q", got)
	}

	// Locate the hashed JS asset from the index document.
	assetRe := regexp.MustCompile(`src="(/assets/[^"]+\.js)"`)
	match := assetRe.FindStringSubmatch(indexHTML)
	if match == nil {
		t.Fatalf("could not find JS asset in index: %s", indexHTML)
	}
	rec = doRequest(h, http.MethodGet, match[1], "", withAuth)
	if rec.Code != http.StatusOK {
		t.Fatalf("asset status = %d, want 200", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "javascript") {
		t.Fatalf("asset Content-Type = %q", ct)
	}
	if cc := rec.Header().Get("Cache-Control"); !strings.Contains(cc, "immutable") {
		t.Fatalf("asset Cache-Control = %q", cc)
	}
	rec = doRequest(h, http.MethodGet, match[1], "", nil)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated asset status = %d, want 401", rec.Code)
	}

	rec = doRequest(h, http.MethodGet, "/favicon.svg", "", withAuth)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Header().Get("Content-Type"), "image/svg+xml") {
		t.Fatalf("favicon status=%d content-type=%q", rec.Code, rec.Header().Get("Content-Type"))
	}

	rec = doRequest(h, http.MethodGet, "/docs/iptables-command-reference", "", withAuth)
	if rec.Code != http.StatusOK {
		t.Fatalf("docs status = %d, want 200", rec.Code)
	}
	if body := rec.Body.String(); !strings.Contains(body, "iptables") {
		t.Fatal("docs page does not look like the command reference")
	}
	docCSP := rec.Header().Get("Content-Security-Policy")
	if !strings.Contains(docCSP, "default-src 'none'") || !strings.Contains(docCSP, "style-src 'unsafe-inline'") || strings.Contains(docCSP, "script-src") {
		t.Fatalf("docs CSP = %q", docCSP)
	}

	for _, path := range []string{"/nope", "/index.htm", "/does/not/exist"} {
		rec = doRequest(h, http.MethodGet, path, "", withAuth)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("GET %s status = %d, want 404", path, rec.Code)
		}
	}
	rec = doRequest(h, http.MethodGet, "/index.html", "", withAuth)
	if rec.Code != http.StatusOK {
		t.Fatalf("/index.html status = %d, want 200", rec.Code)
	}
}

func TestHSTSBehindReverseProxy(t *testing.T) {
	cfg := testConfig()
	cfg.HSTS = true
	h := newTestHandler(t, cfg, &fakeIptables{}, nil)
	rec := doRequest(h, http.MethodGet, "/config", "", withAuth)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	if got := rec.Header().Get("Strict-Transport-Security"); got == "" {
		t.Fatal("expected HSTS header when IPT_WEB_HSTS is enabled")
	}
}

func TestSaveRulesEndpoint(t *testing.T) {
	dir := t.TempDir()
	v4Path := filepath.Join(dir, "rules.v4")
	cfg := testConfig()
	cfg.SaveV4Path = v4Path

	fake := &fakeIptables{exportResult: "*filter\n:INPUT ACCEPT [0:0]\nCOMMIT"}
	h := newTestHandler(t, cfg, fake, fake)

	rec := doRequest(h, http.MethodGet, "/config", "", withAuth)
	if rec.Code != http.StatusOK {
		t.Fatalf("config status = %d", rec.Code)
	}
	var flags map[string]bool
	if err := json.Unmarshal(decodeEnvelope(t, rec).Data, &flags); err != nil {
		t.Fatalf("decode config: %v", err)
	}
	if !flags["saveV4"] || flags["saveV6"] {
		t.Fatalf("config save flags = %v", flags)
	}

	rec = postJSON(h, "/saveRules", `{"protocol":"ipv4"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("saveRules status = %d, want 200; body=%s", rec.Code, rec.Body.String())
	}
	if fake.lastCall() != "export||" {
		t.Fatalf("saveRules export call = %q", fake.lastCall())
	}
	var result struct {
		Path string `json:"path"`
	}
	if err := json.Unmarshal(decodeEnvelope(t, rec).Data, &result); err != nil || result.Path != v4Path {
		t.Fatalf("saveRules data path = %q, err=%v", result.Path, err)
	}
	content, err := os.ReadFile(v4Path)
	if err != nil {
		t.Fatalf("read saved rules: %v", err)
	}
	if string(content) != "*filter\n:INPUT ACCEPT [0:0]\nCOMMIT\n" {
		t.Fatalf("saved rules = %q", content)
	}
	if runtime.GOOS != "windows" {
		info, err := os.Stat(v4Path)
		if err != nil {
			t.Fatal(err)
		}
		if perm := info.Mode().Perm(); perm != 0o600 {
			t.Fatalf("saved rules mode = %o, want 600", perm)
		}
	}

	fake.calls = nil
	rec = postJSON(h, "/saveRules", `{"protocol":"ipv6"}`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("unconfigured saveRules status = %d, want 400", rec.Code)
	}
	if len(fake.calls) != 0 {
		t.Fatalf("unconfigured save must not call iptables, calls=%v", fake.calls)
	}

	cfg.SaveV4Path = ""
	h = newTestHandler(t, cfg, fake, fake)
	rec = postJSON(h, "/saveRules", `{}`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("disabled saveRules status = %d, want 400", rec.Code)
	}
}

func TestRestoreSavedRules(t *testing.T) {
	dir := t.TempDir()
	v4Path := filepath.Join(dir, "rules.v4")
	if err := os.WriteFile(v4Path, []byte("*filter\nCOMMIT\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	v4 := &fakeIptables{}
	v6 := &fakeIptables{}
	if err := restoreSavedRules(v4, v6, v4Path, filepath.Join(dir, "missing.v6")); err != nil {
		t.Fatalf("restoreSavedRules: %v", err)
	}
	if v4.lastCall() != "import|*filter\nCOMMIT\n" || len(v6.calls) != 0 {
		t.Fatalf("restore calls v4=%v v6=%v", v4.calls, v6.calls)
	}

	// Empty and missing files are skipped without calling iptables.
	emptyPath := filepath.Join(dir, "empty.v6")
	if err := os.WriteFile(emptyPath, []byte("  \n"), 0o600); err != nil {
		t.Fatal(err)
	}
	v4.calls = nil
	v6.calls = nil
	if err := restoreSavedRules(v4, v6, "", emptyPath); err != nil {
		t.Fatalf("restoreSavedRules empty: %v", err)
	}
	if len(v4.calls) != 0 || len(v6.calls) != 0 {
		t.Fatalf("empty restore must not call iptables: v4=%v v6=%v", v4.calls, v6.calls)
	}

	if err := restoreSavedRules(v4, nil, v4Path, ""); err != nil {
		t.Fatalf("unexpected v4 restore error: %v", err)
	}
	if err := restoreSavedRules(v4, nil, "", v4Path); err == nil {
		t.Fatal("expected error restoring IPv6 snapshot without ip6tables")
	}
	v4.importErr = errors.New("restore rejected")
	v4.calls = nil
	if err := restoreSavedRules(v4, nil, v4Path, ""); err == nil {
		t.Fatal("expected import error to be returned")
	}
}

func TestHSTSWhenTLSConfigured(t *testing.T) {
	cfg := testConfig()
	cfg.TLSCert = "cert.pem"
	cfg.TLSKey = "key.pem"
	h := newTestHandler(t, cfg, &fakeIptables{}, nil)
	rec := doRequest(h, http.MethodGet, "/config", "", withAuth)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	if got := rec.Header().Get("Strict-Transport-Security"); got == "" {
		t.Fatal("expected HSTS header when TLS is configured")
	}
}

func TestSecureEqual(t *testing.T) {
	if !secureEqual("abc", "abc") {
		t.Fatal("equal strings should compare equal")
	}
	if secureEqual("abc", "abd") || secureEqual("abc", "abcd") || secureEqual("", "x") {
		t.Fatal("different strings must not compare equal")
	}
	if !secureEqual("", "") {
		t.Fatal("empty strings should compare equal")
	}
}

func TestClientIP(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.RemoteAddr = "203.0.113.5:54321"
	if got := clientIP(req); got != "203.0.113.5" {
		t.Fatalf("clientIP = %q, want 203.0.113.5", got)
	}
	req.RemoteAddr = "unix-socket"
	if got := clientIP(req); got != "unix-socket" {
		t.Fatalf("clientIP fallback = %q", got)
	}
}

func TestClientIPWithTrustedProxies(t *testing.T) {
	trusted, err := parseTrustedProxies("127.0.0.1,10.0.0.0/8,::1")
	if err != nil {
		t.Fatalf("parseTrustedProxies: %v", err)
	}
	cases := []struct {
		name       string
		remoteAddr string
		xff        string
		want       string
	}{
		{"untrusted peer ignores xff", "203.0.113.5:54321", "198.51.100.1", "203.0.113.5"},
		{"trusted peer uses xff", "127.0.0.1:1234", "198.51.100.7", "198.51.100.7"},
		{"trusted chain skips trusted hops", "127.0.0.1:1234", "198.51.100.7, 10.1.2.3", "198.51.100.7"},
		{"rightmost untrusted wins", "127.0.0.1:1234", "10.2.3.4, 198.51.100.8", "198.51.100.8"},
		{"xff with port", "127.0.0.1:1234", "198.51.100.9:5555", "198.51.100.9"},
		{"ipv6 trusted peer", "[::1]:4321", "[2001:db8::5]:1234", "2001:db8::5"},
		{"missing xff falls back to peer", "127.0.0.1:1234", "", "127.0.0.1"},
		{"invalid xff falls back to peer", "127.0.0.1:1234", "not-an-ip", "127.0.0.1"},
		{"all trusted returns leftmost", "127.0.0.1:1234", "10.1.1.5, 10.1.1.6", "10.1.1.5"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			req.RemoteAddr = tc.remoteAddr
			if tc.xff != "" {
				req.Header.Set("X-Forwarded-For", tc.xff)
			}
			if got := clientIPWithTrusted(req, trusted); got != tc.want {
				t.Fatalf("clientIPWithTrusted = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestAuthRateLimitBehindTrustedProxy(t *testing.T) {
	cfg := testConfig()
	cfg.TrustedProxies, _ = parseTrustedProxies("127.0.0.1")
	fake := &fakeIptables{}
	h := newTestHandler(t, cfg, fake, fake)

	for i := 0; i < authFailureLimit; i++ {
		rec := doRequest(h, http.MethodGet, "/config", "", func(req *http.Request) {
			req.RemoteAddr = "127.0.0.1:40000"
			req.Header.Set("X-Forwarded-For", "198.51.100.10")
			req.SetBasicAuth("admin", "wrong-password")
		})
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("failure %d status = %d, want 401", i+1, rec.Code)
		}
	}
	rec := doRequest(h, http.MethodGet, "/config", "", func(req *http.Request) {
		req.RemoteAddr = "127.0.0.1:40001"
		req.Header.Set("X-Forwarded-For", "198.51.100.10")
		withAuth(req)
	})
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("blocked client status = %d, want 429", rec.Code)
	}
	rec = doRequest(h, http.MethodGet, "/config", "", func(req *http.Request) {
		req.RemoteAddr = "127.0.0.1:40002"
		req.Header.Set("X-Forwarded-For", "198.51.100.11")
		withAuth(req)
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("other client behind same proxy status = %d, want 200; body=%s", rec.Code, rec.Body.String())
	}
}

func TestFailureLimiterCapsEntries(t *testing.T) {
	l := newFailureLimiter(10, time.Minute)
	l.maxEntries = 2
	l.Fail("192.0.2.1")
	l.Fail("192.0.2.2")
	l.Fail("192.0.2.3")
	l.mu.Lock()
	n := len(l.failures)
	l.mu.Unlock()
	if n > 2 {
		t.Fatalf("failure map has %d entries, want at most 2", n)
	}
}

func TestGeneratePassword(t *testing.T) {
	p1, err := generatePassword(24)
	if err != nil {
		t.Fatalf("generatePassword: %v", err)
	}
	p2, err := generatePassword(24)
	if err != nil {
		t.Fatalf("generatePassword: %v", err)
	}
	if len(p1) != 32 || len(p2) != 32 || p1 == p2 {
		t.Fatalf("unexpected generated passwords: %q (%d), %q (%d)", p1, len(p1), p2, len(p2))
	}
}
