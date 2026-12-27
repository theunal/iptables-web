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
	"crypto/rand"
	"encoding/base64"
	"flag"
	"fmt"
	"net"
	"os"
	"strconv"
	"strings"
)

type Config struct {
	Address           string
	Username          string
	Password          string
	TLSCert           string
	TLSKey            string
	EnableExec        bool
	HSTS              bool
	TrustedProxies    []*net.IPNet
	SaveV4Path        string
	SaveV6Path        string
	RestoreOnStart    bool
	PasswordGenerated bool
}

func envString(key, fallback string) string {
	if v, ok := os.LookupEnv(key); ok {
		return v
	}
	return fallback
}

func envBool(key string, fallback bool) (bool, error) {
	v, ok := os.LookupEnv(key)
	if !ok || strings.TrimSpace(v) == "" {
		return fallback, nil
	}
	b, err := strconv.ParseBool(strings.TrimSpace(v))
	if err != nil {
		return false, fmt.Errorf("invalid %s value %q: %w", key, v, err)
	}
	return b, nil
}

func loadConfig(args []string) (Config, error) {
	enableExecDefault, err := envBool("IPT_WEB_ENABLE_EXEC", false)
	if err != nil {
		return Config{}, err
	}
	hstsDefault, err := envBool("IPT_WEB_HSTS", false)
	if err != nil {
		return Config{}, err
	}
	restoreDefault, err := envBool("IPT_WEB_RESTORE_ON_START", false)
	if err != nil {
		return Config{}, err
	}

	cfg := Config{}
	trustedProxiesRaw := envString("IPT_WEB_TRUSTED_PROXIES", "")
	fs := flag.NewFlagSet("iptables-web", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	fs.StringVar(&cfg.Address, "a", envString("IPT_WEB_ADDRESS", "127.0.0.1:10001"), "HTTP listen address (env IPT_WEB_ADDRESS)")
	fs.StringVar(&cfg.Username, "u", envString("IPT_WEB_USERNAME", "admin"), "login username (env IPT_WEB_USERNAME)")
	fs.StringVar(&cfg.Password, "p", "", "login password; generated when unset (env IPT_WEB_PASSWORD)")
	fs.StringVar(&cfg.TLSCert, "tls-cert", envString("IPT_WEB_TLS_CERT", ""), "TLS certificate file (env IPT_WEB_TLS_CERT)")
	fs.StringVar(&cfg.TLSKey, "tls-key", envString("IPT_WEB_TLS_KEY", ""), "TLS private key file (env IPT_WEB_TLS_KEY)")
	fs.BoolVar(&cfg.EnableExec, "enable-exec", enableExecDefault, "enable the raw /exec endpoint (env IPT_WEB_ENABLE_EXEC)")
	fs.BoolVar(&cfg.HSTS, "hsts", hstsDefault, "send HSTS header even when TLS is terminated by a reverse proxy (env IPT_WEB_HSTS)")
	fs.StringVar(&trustedProxiesRaw, "trusted-proxies", trustedProxiesRaw, "comma-separated proxy IPs/CIDRs allowed to set X-Forwarded-For (env IPT_WEB_TRUSTED_PROXIES)")
	fs.StringVar(&cfg.SaveV4Path, "save-v4", envString("IPT_WEB_SAVE_V4", ""), "file path for persisted IPv4 rules; empty disables saving (env IPT_WEB_SAVE_V4)")
	fs.StringVar(&cfg.SaveV6Path, "save-v6", envString("IPT_WEB_SAVE_V6", ""), "file path for persisted IPv6 rules; empty disables saving (env IPT_WEB_SAVE_V6)")
	fs.BoolVar(&cfg.RestoreOnStart, "restore-on-start", restoreDefault, "restore saved rule files at startup when they exist (env IPT_WEB_RESTORE_ON_START)")
	if err := fs.Parse(args); err != nil {
		return Config{}, err
	}

	trustedProxies, err := parseTrustedProxies(trustedProxiesRaw)
	if err != nil {
		return Config{}, err
	}
	cfg.TrustedProxies = trustedProxies
	cfg.SaveV4Path = strings.TrimSpace(cfg.SaveV4Path)
	cfg.SaveV6Path = strings.TrimSpace(cfg.SaveV6Path)

	// The environment value is applied after parsing so that it is never
	// exposed as a flag default in usage/help output.
	passwordFlagSet := false
	fs.Visit(func(f *flag.Flag) {
		if f.Name == "p" {
			passwordFlagSet = true
		}
	})
	if !passwordFlagSet {
		cfg.Password = envString("IPT_WEB_PASSWORD", "")
	}

	if strings.TrimSpace(cfg.Address) == "" {
		return Config{}, fmt.Errorf("listen address must not be empty")
	}
	if strings.TrimSpace(cfg.Username) == "" {
		return Config{}, fmt.Errorf("username must not be empty")
	}
	if (cfg.TLSCert == "") != (cfg.TLSKey == "") {
		return Config{}, fmt.Errorf("both -tls-cert and -tls-key (or IPT_WEB_TLS_CERT and IPT_WEB_TLS_KEY) must be set together")
	}
	if cfg.Password == "" {
		password, err := generatePassword(24)
		if err != nil {
			return Config{}, fmt.Errorf("generate password: %w", err)
		}
		cfg.Password = password
		cfg.PasswordGenerated = true
	}
	return cfg, nil
}

func parseTrustedProxies(raw string) ([]*net.IPNet, error) {
	if strings.TrimSpace(raw) == "" {
		return nil, nil
	}
	var networks []*net.IPNet
	for _, part := range strings.Split(raw, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		if strings.Contains(part, "/") {
			_, network, err := net.ParseCIDR(part)
			if err != nil {
				return nil, fmt.Errorf("invalid IPT_WEB_TRUSTED_PROXIES entry %q: %w", part, err)
			}
			networks = append(networks, network)
			continue
		}
		ip := net.ParseIP(part)
		if ip == nil {
			return nil, fmt.Errorf("invalid IPT_WEB_TRUSTED_PROXIES entry %q: not an IP or CIDR", part)
		}
		bits := 32
		if ip.To4() == nil {
			bits = 128
		}
		networks = append(networks, &net.IPNet{IP: ip, Mask: net.CIDRMask(bits, bits)})
	}
	return networks, nil
}

func generatePassword(nBytes int) (string, error) {
	b := make([]byte, nBytes)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}
