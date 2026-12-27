/*
 *
 *  * Licensed to the Apache Software Foundation (ASF) under one or more
 *  * contributor license agreements.  See the NOTICE file distributed with
 *  * this work for additional information regarding copyright ownership.
 *  * The ASF licenses this file to You under the Apache License, Version 2.0
 *  * (the "License"); you may not use this file except in compliance with
 *  * the License.  You may obtain a copy of the License at
 *  *
 *  *     http://www.apache.org/licenses/LICENSE-2.0
 *  *
 *  * Unless required by applicable law or agreed to in writing, software
 *  * distributed under the License is distributed on an "AS IS" BASIS,
 *  * WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
 *  * See the License for the specific language governing permissions and
 *  * limitations under the License.
 *
 */

package main

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"mime"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/theunal/iptables-web/pkg/iptables"
	"github.com/theunal/iptables-web/utils"
)

const (
	maxRequestBody    = 8 << 20
	maxCommandArgs    = 128
	maxCommandArgLen  = 4096
	maxCommandReqSize = 16 << 10
	authFailureLimit  = 10
	authFailureWindow = time.Minute
	maxFailureEntries = 4096
)

var errUnavailable = errors.New("iptables not available")

type App struct {
	cfg       Config
	ipv4      iptables.Iptableser
	ipv6      iptables.Iptableser
	distFS    fs.FS
	indexHTML []byte
	favicon   []byte
	limiter   *failureLimiter
	cmdMu     sync.Mutex
}

func newApp(ipv4, ipv6 iptables.Iptableser, cfg Config) (*App, error) {
	distFS, err := fs.Sub(webDistFS, "web/dist")
	if err != nil {
		return nil, fmt.Errorf("open embedded web assets: %w", err)
	}
	indexHTML, err := fs.ReadFile(distFS, "index.html")
	if err != nil {
		return nil, fmt.Errorf("read embedded index.html: %w", err)
	}
	favicon, err := fs.ReadFile(distFS, "favicon.svg")
	if err != nil {
		return nil, fmt.Errorf("read embedded favicon.svg: %w", err)
	}
	return &App{
		cfg:       cfg,
		ipv4:      ipv4,
		ipv6:      ipv6,
		distFS:    distFS,
		indexHTML: indexHTML,
		favicon:   favicon,
		limiter:   newFailureLimiter(authFailureLimit, authFailureWindow),
	}, nil
}

func (a *App) handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /version", a.handleVersion)
	mux.HandleFunc("GET /config", a.handleConfig)
	mux.HandleFunc("POST /listRule", a.handleListRule)
	mux.HandleFunc("POST /listExec", a.handleListExec)
	mux.HandleFunc("POST /flushRule", a.handleFlushRule)
	mux.HandleFunc("POST /flushMetrics", a.handleFlushMetrics)
	mux.HandleFunc("POST /deleteRule", a.handleDeleteRule)
	mux.HandleFunc("POST /getRuleInfo", a.handleGetRuleInfo)
	mux.HandleFunc("POST /flushEmptyCustomChain", a.handleFlushEmptyCustomChain)
	mux.HandleFunc("POST /export", a.handleExport)
	mux.HandleFunc("POST /import", a.handleImport)
	mux.HandleFunc("POST /exec", a.handleExec)
	mux.HandleFunc("POST /insertRule", a.handleInsertRule)
	mux.HandleFunc("POST /appendRule", a.handleAppendRule)
	mux.HandleFunc("POST /replaceRule", a.handleReplaceRule)
	mux.HandleFunc("POST /saveRules", a.handleSaveRules)

	mux.Handle("GET /assets/", cacheControl(http.StripPrefix("/", http.FileServer(http.FS(a.distFS)))))
	mux.HandleFunc("GET /favicon.svg", a.handleFavicon)
	mux.HandleFunc("GET /favicon.ico", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/favicon.svg", http.StatusMovedPermanently)
	})
	mux.HandleFunc("GET /docs/iptables-command-reference", a.handleDoc)
	mux.HandleFunc("GET /", a.handleIndex)

	var h http.Handler = mux
	h = a.serializeMutations(h)
	h = a.csrfMiddleware(h)
	h = a.authMiddleware(h)
	h = a.securityHeaders(h)
	return h
}

// serializeMutations prevents concurrent read-modify-write operations from
// racing on rule numbers and the xtables lock.
func (a *App) serializeMutations(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			a.cmdMu.Lock()
			defer a.cmdMu.Unlock()
		}
		next.ServeHTTP(w, r)
	})
}

type apiResponse struct {
	Code int    `json:"code"`
	Msg  string `json:"msg"`
	Data any    `json:"data"`
}

func writeJSON(w http.ResponseWriter, status, code int, msg string, data any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(apiResponse{Code: code, Msg: msg, Data: data})
}

func writeOK(w http.ResponseWriter, data any) {
	writeJSON(w, http.StatusOK, 0, "OK", data)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, 1, msg, nil)
}

func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) (int, error) {
	ct := strings.TrimSpace(r.Header.Get("Content-Type"))
	mediaType, _, err := mime.ParseMediaType(ct)
	if err != nil || !strings.EqualFold(mediaType, "application/json") {
		return http.StatusUnsupportedMediaType, errors.New("Content-Type must be application/json")
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxRequestBody)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			return http.StatusRequestEntityTooLarge, errors.New("request body is too large")
		}
		return http.StatusBadRequest, fmt.Errorf("invalid JSON body: %v", err)
	}
	if err := dec.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return http.StatusBadRequest, errors.New("request body must contain a single JSON object")
	}
	return 0, nil
}

func (a *App) decodable(w http.ResponseWriter, r *http.Request, dst any) bool {
	status, err := decodeJSON(w, r, dst)
	if err != nil {
		writeError(w, status, err.Error())
		return false
	}
	return true
}

func (a *App) pickIptables(protocol string) (iptables.Iptableser, error) {
	switch strings.ToLower(strings.TrimSpace(protocol)) {
	case "", "ipv4", "ip4", "4":
		if a.ipv4 == nil {
			return nil, fmt.Errorf("%w: ipv4", errUnavailable)
		}
		return a.ipv4, nil
	case "ipv6", "ip6", "6":
		if a.ipv6 == nil {
			return nil, fmt.Errorf("%w: ipv6 iptables not available", errUnavailable)
		}
		return a.ipv6, nil
	default:
		return nil, fmt.Errorf("%w: unsupported protocol %q", iptables.ErrInvalidArgument, protocol)
	}
}

func (a *App) writeCommandError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, iptables.ErrInvalidArgument):
		writeError(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, iptables.ErrRuleNotFound):
		writeError(w, http.StatusNotFound, err.Error())
	case errors.Is(err, errUnavailable):
		writeError(w, http.StatusServiceUnavailable, err.Error())
	default:
		writeError(w, http.StatusInternalServerError, err.Error())
	}
}

func (a *App) handleVersion(w http.ResponseWriter, r *http.Request) {
	ipc, err := a.pickIptables(r.URL.Query().Get("protocol"))
	if err != nil {
		a.writeCommandError(w, err)
		return
	}
	v, err := ipc.Version()
	if err != nil {
		a.writeCommandError(w, err)
		return
	}
	writeOK(w, v)
}

func (a *App) handleConfig(w http.ResponseWriter, _ *http.Request) {
	writeOK(w, map[string]bool{
		"enableExec": a.cfg.EnableExec,
		"saveV4":     a.cfg.SaveV4Path != "",
		"saveV6":     a.cfg.SaveV6Path != "",
	})
}

type tableChainRequest struct {
	Table    string `json:"table"`
	Chain    string `json:"chain"`
	Protocol string `json:"protocol"`
}

type ruleIDRequest struct {
	Table    string `json:"table"`
	Chain    string `json:"chain"`
	ID       string `json:"id"`
	Protocol string `json:"protocol"`
}

type protocolRequest struct {
	Protocol string `json:"protocol"`
}

type importRequest struct {
	Rule     string `json:"rule"`
	Protocol string `json:"protocol"`
}

type execRequest struct {
	Args     string `json:"args"`
	Protocol string `json:"protocol"`
}

type ruleArgsRequest struct {
	Table    string `json:"table"`
	Chain    string `json:"chain"`
	Args     string `json:"args"`
	Protocol string `json:"protocol"`
}

type replaceRuleRequest struct {
	Table    string `json:"table"`
	Chain    string `json:"chain"`
	ID       string `json:"id"`
	Rule     string `json:"rule"`
	Protocol string `json:"protocol"`
}

func (a *App) pickAndWrite(w http.ResponseWriter, protocol string) (iptables.Iptableser, bool) {
	ipc, err := a.pickIptables(protocol)
	if err != nil {
		a.writeCommandError(w, err)
		return nil, false
	}
	return ipc, true
}

func (a *App) handleListRule(w http.ResponseWriter, r *http.Request) {
	var req tableChainRequest
	if !a.decodable(w, r, &req) {
		return
	}
	ipc, ok := a.pickAndWrite(w, req.Protocol)
	if !ok {
		return
	}
	data, err := ipc.ListRule(req.Table, req.Chain)
	if err != nil {
		a.writeCommandError(w, err)
		return
	}
	writeOK(w, data)
}

func (a *App) handleListExec(w http.ResponseWriter, r *http.Request) {
	var req tableChainRequest
	if !a.decodable(w, r, &req) {
		return
	}
	ipc, ok := a.pickAndWrite(w, req.Protocol)
	if !ok {
		return
	}
	data, err := ipc.ListExec(req.Table, req.Chain)
	if err != nil {
		a.writeCommandError(w, err)
		return
	}
	writeOK(w, data)
}

func (a *App) handleFlushRule(w http.ResponseWriter, r *http.Request) {
	var req tableChainRequest
	if !a.decodable(w, r, &req) {
		return
	}
	ipc, ok := a.pickAndWrite(w, req.Protocol)
	if !ok {
		return
	}
	if err := ipc.FlushRule(req.Table, req.Chain); err != nil {
		a.writeCommandError(w, err)
		return
	}
	writeOK(w, nil)
}

func (a *App) handleFlushMetrics(w http.ResponseWriter, r *http.Request) {
	var req ruleIDRequest
	if !a.decodable(w, r, &req) {
		return
	}
	ipc, ok := a.pickAndWrite(w, req.Protocol)
	if !ok {
		return
	}
	if err := ipc.FlushMetrics(req.Table, req.Chain, req.ID); err != nil {
		a.writeCommandError(w, err)
		return
	}
	writeOK(w, nil)
}

func (a *App) handleDeleteRule(w http.ResponseWriter, r *http.Request) {
	var req ruleIDRequest
	if !a.decodable(w, r, &req) {
		return
	}
	ipc, ok := a.pickAndWrite(w, req.Protocol)
	if !ok {
		return
	}
	if err := ipc.DeleteRule(req.Table, req.Chain, req.ID); err != nil {
		a.writeCommandError(w, err)
		return
	}
	writeOK(w, nil)
}

func (a *App) handleGetRuleInfo(w http.ResponseWriter, r *http.Request) {
	var req ruleIDRequest
	if !a.decodable(w, r, &req) {
		return
	}
	ipc, ok := a.pickAndWrite(w, req.Protocol)
	if !ok {
		return
	}
	data, err := ipc.GetRuleInfo(req.Table, req.Chain, req.ID)
	if err != nil {
		a.writeCommandError(w, err)
		return
	}
	writeOK(w, data)
}

func (a *App) handleFlushEmptyCustomChain(w http.ResponseWriter, r *http.Request) {
	var req protocolRequest
	if !a.decodable(w, r, &req) {
		return
	}
	ipc, ok := a.pickAndWrite(w, req.Protocol)
	if !ok {
		return
	}
	if err := ipc.FlushEmptyCustomChain(); err != nil {
		a.writeCommandError(w, err)
		return
	}
	writeOK(w, nil)
}

func (a *App) handleExport(w http.ResponseWriter, r *http.Request) {
	var req tableChainRequest
	if !a.decodable(w, r, &req) {
		return
	}
	ipc, ok := a.pickAndWrite(w, req.Protocol)
	if !ok {
		return
	}
	data, err := ipc.Export(req.Table, req.Chain)
	if err != nil {
		a.writeCommandError(w, err)
		return
	}
	writeOK(w, data)
}

func (a *App) handleImport(w http.ResponseWriter, r *http.Request) {
	var req importRequest
	if !a.decodable(w, r, &req) {
		return
	}
	ipc, ok := a.pickAndWrite(w, req.Protocol)
	if !ok {
		return
	}
	if err := ipc.Import(req.Rule); err != nil {
		a.writeCommandError(w, err)
		return
	}
	writeOK(w, nil)
}

func (a *App) handleExec(w http.ResponseWriter, r *http.Request) {
	if !a.cfg.EnableExec {
		writeError(w, http.StatusForbidden, "exec endpoint is disabled")
		return
	}
	var req execRequest
	if !a.decodable(w, r, &req) {
		return
	}
	if len(req.Args) > maxCommandReqSize {
		writeError(w, http.StatusBadRequest, "command is too long")
		return
	}
	ipc, ok := a.pickAndWrite(w, req.Protocol)
	if !ok {
		return
	}
	tokens, err := utils.SplitArgs(req.Args)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if len(tokens) > maxCommandArgs {
		writeError(w, http.StatusBadRequest, "too many command arguments")
		return
	}
	for _, token := range tokens {
		if len(token) > maxCommandArgLen {
			writeError(w, http.StatusBadRequest, "command argument is too long")
			return
		}
	}
	out, err := ipc.Exec(tokens...)
	if err != nil {
		a.writeCommandError(w, err)
		return
	}
	writeOK(w, out)
}

func (a *App) handleInsertRule(w http.ResponseWriter, r *http.Request) {
	var req ruleArgsRequest
	if !a.decodable(w, r, &req) {
		return
	}
	ipc, ok := a.pickAndWrite(w, req.Protocol)
	if !ok {
		return
	}
	if err := ipc.InsertRule(req.Table, req.Chain, req.Args); err != nil {
		a.writeCommandError(w, err)
		return
	}
	writeOK(w, nil)
}

func (a *App) handleAppendRule(w http.ResponseWriter, r *http.Request) {
	var req ruleArgsRequest
	if !a.decodable(w, r, &req) {
		return
	}
	ipc, ok := a.pickAndWrite(w, req.Protocol)
	if !ok {
		return
	}
	if err := ipc.AppendRule(req.Table, req.Chain, req.Args); err != nil {
		a.writeCommandError(w, err)
		return
	}
	writeOK(w, nil)
}

func (a *App) handleReplaceRule(w http.ResponseWriter, r *http.Request) {
	var req replaceRuleRequest
	if !a.decodable(w, r, &req) {
		return
	}
	ipc, ok := a.pickAndWrite(w, req.Protocol)
	if !ok {
		return
	}
	if err := ipc.ReplaceRule(req.Table, req.Chain, req.ID, req.Rule); err != nil {
		a.writeCommandError(w, err)
		return
	}
	writeOK(w, nil)
}

func (a *App) handleSaveRules(w http.ResponseWriter, r *http.Request) {
	var req protocolRequest
	if !a.decodable(w, r, &req) {
		return
	}
	ipc, ok := a.pickAndWrite(w, req.Protocol)
	if !ok {
		return
	}
	path, err := a.savePathFor(req.Protocol)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	content, err := ipc.Export("", "")
	if err != nil {
		a.writeCommandError(w, err)
		return
	}
	if err := writeFileAtomic(path, content); err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Sprintf("save rules: %v", err))
		return
	}
	writeOK(w, map[string]string{"path": path})
}

func (a *App) savePathFor(protocol string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(protocol)) {
	case "", "ipv4", "ip4", "4":
		if a.cfg.SaveV4Path == "" {
			return "", errors.New("rule persistence is not configured for ipv4 (set IPT_WEB_SAVE_V4)")
		}
		return a.cfg.SaveV4Path, nil
	case "ipv6", "ip6", "6":
		if a.cfg.SaveV6Path == "" {
			return "", errors.New("rule persistence is not configured for ipv6 (set IPT_WEB_SAVE_V6)")
		}
		return a.cfg.SaveV6Path, nil
	default:
		return "", fmt.Errorf("%w: unsupported protocol %q", iptables.ErrInvalidArgument, protocol)
	}
}

func restoreSavedRules(ipv4, ipv6 iptables.Iptableser, v4Path, v6Path string) error {
	items := []struct {
		name string
		path string
		ipc  iptables.Iptableser
	}{
		{"IPv4", v4Path, ipv4},
		{"IPv6", v6Path, ipv6},
	}
	for _, item := range items {
		if item.path == "" {
			continue
		}
		content, err := os.ReadFile(item.path)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return fmt.Errorf("read saved %s rules from %s: %w", item.name, item.path, err)
		}
		if strings.TrimSpace(string(content)) == "" {
			continue
		}
		if item.ipc == nil {
			return fmt.Errorf("restore saved %s rules: iptables not available", item.name)
		}
		if err := item.ipc.Import(string(content)); err != nil {
			return fmt.Errorf("restore saved %s rules from %s: %w", item.name, item.path, err)
		}
	}
	return nil
}

func writeFileAtomic(path, content string) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	if !strings.HasSuffix(content, "\n") {
		content += "\n"
	}
	tmp, err := os.CreateTemp(dir, ".iptables-web-rules-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)

	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		return err
	}
	if _, err := tmp.WriteString(content); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpName, path)
}

func (a *App) handleIndex(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" && r.URL.Path != "/index.html" {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(a.indexHTML)
}

func (a *App) handleFavicon(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "image/svg+xml")
	w.Header().Set("Cache-Control", "private, max-age=86400")
	_, _ = w.Write(a.favicon)
}

func (a *App) handleDoc(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; img-src data:; base-uri 'none'; frame-ancestors 'none'")
	_, _ = w.Write(iptablesCommandDoc)
}

func cacheControl(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "private, max-age=31536000, immutable")
		next.ServeHTTP(w, r)
	})
}

func (a *App) securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
		h.Set("Cross-Origin-Opener-Policy", "same-origin")
		h.Set("Cross-Origin-Resource-Policy", "same-origin")
		h.Set("Content-Security-Policy", "default-src 'self'; script-src 'self'; style-src 'self'; img-src 'self' data:; font-src 'self'; connect-src 'self'; object-src 'none'; base-uri 'none'; form-action 'self'; frame-ancestors 'none'")
		if a.cfg.TLSCert != "" || a.cfg.HSTS {
			h.Set("Strict-Transport-Security", "max-age=31536000; includeSubDomains")
		}
		next.ServeHTTP(w, r)
	})
}

func (a *App) csrfMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet, http.MethodHead, http.MethodOptions:
			next.ServeHTTP(w, r)
			return
		}
		if r.Header.Get("X-Requested-With") != "iptables-web" {
			writeError(w, http.StatusForbidden, "missing required header X-Requested-With")
			return
		}
		if origin := r.Header.Get("Origin"); origin != "" {
			u, err := url.Parse(origin)
			if err != nil || !strings.EqualFold(u.Host, r.Host) {
				writeError(w, http.StatusForbidden, "cross-origin request rejected")
				return
			}
		}
		if site := r.Header.Get("Sec-Fetch-Site"); site != "" && site != "same-origin" && site != "none" {
			writeError(w, http.StatusForbidden, "cross-site request rejected")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (a *App) authMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ip := clientIPWithTrusted(r, a.cfg.TrustedProxies)
		if !a.limiter.Allow(ip) {
			w.Header().Set("Retry-After", "60")
			writeError(w, http.StatusTooManyRequests, "too many failed authentication attempts")
			return
		}
		user, pass, ok := r.BasicAuth()
		userOK := secureEqual(user, a.cfg.Username)
		passOK := secureEqual(pass, a.cfg.Password)
		if !ok || !userOK || !passOK {
			a.limiter.Fail(ip)
			w.Header().Set("WWW-Authenticate", `Basic realm="iptables-web", charset="UTF-8"`)
			writeError(w, http.StatusUnauthorized, "unauthorized")
			return
		}
		a.limiter.Reset(ip)
		next.ServeHTTP(w, r)
	})
}

func secureEqual(a, b string) bool {
	ha := sha256.Sum256([]byte(a))
	hb := sha256.Sum256([]byte(b))
	return subtle.ConstantTimeCompare(ha[:], hb[:]) == 1
}

func clientIP(r *http.Request) string {
	return clientIPWithTrusted(r, nil)
}

func clientIPWithTrusted(r *http.Request, trusted []*net.IPNet) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	peer := net.ParseIP(host)
	if peer == nil || !ipInNetworks(peer, trusted) {
		return host
	}
	xff := r.Header.Get("X-Forwarded-For")
	if strings.TrimSpace(xff) == "" {
		return host
	}
	var fallback string
	parts := strings.Split(xff, ",")
	for i := len(parts) - 1; i >= 0; i-- {
		candidate := strings.TrimSpace(parts[i])
		if candidate == "" {
			continue
		}
		ipHost := candidate
		if h, _, err := net.SplitHostPort(candidate); err == nil {
			ipHost = h
		}
		ipHost = strings.Trim(ipHost, "[]")
		ip := net.ParseIP(ipHost)
		if ip == nil {
			return host
		}
		fallback = ip.String()
		if !ipInNetworks(ip, trusted) {
			return ip.String()
		}
	}
	if fallback != "" {
		return fallback
	}
	return host
}

func ipInNetworks(ip net.IP, networks []*net.IPNet) bool {
	for _, network := range networks {
		if network != nil && network.Contains(ip) {
			return true
		}
	}
	return false
}

type failureRecord struct {
	count int
	reset time.Time
}

type failureLimiter struct {
	mu         sync.Mutex
	failures   map[string]*failureRecord
	max        int
	window     time.Duration
	maxEntries int
}

func newFailureLimiter(max int, window time.Duration) *failureLimiter {
	return &failureLimiter{
		failures:   make(map[string]*failureRecord),
		max:        max,
		window:     window,
		maxEntries: maxFailureEntries,
	}
}

func (l *failureLimiter) Allow(ip string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	rec, ok := l.failures[ip]
	if !ok {
		return true
	}
	if time.Now().After(rec.reset) {
		delete(l.failures, ip)
		return true
	}
	return rec.count < l.max
}

func (l *failureLimiter) Fail(ip string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	rec, ok := l.failures[ip]
	if !ok || now.After(rec.reset) {
		l.pruneLocked(now)
		l.failures[ip] = &failureRecord{count: 1, reset: now.Add(l.window)}
	} else {
		rec.count++
	}
}

func (l *failureLimiter) pruneLocked(now time.Time) {
	limit := l.maxEntries
	if limit <= 0 {
		limit = maxFailureEntries
	}
	if len(l.failures) < limit {
		return
	}
	for key, entry := range l.failures {
		if now.After(entry.reset) {
			delete(l.failures, key)
		}
	}
	for key := range l.failures {
		if len(l.failures) < limit {
			break
		}
		delete(l.failures, key)
	}
}

func (l *failureLimiter) Reset(ip string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.failures, ip)
}
