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
	enableExecDefault, err := envBool("IPT_WEB_ENABLE_EXEC", true)
	if err != nil {
		return Config{}, err
	}

	cfg := Config{}
	fs := flag.NewFlagSet("iptables-web", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	fs.StringVar(&cfg.Address, "a", envString("IPT_WEB_ADDRESS", ":10001"), "HTTP listen address (env IPT_WEB_ADDRESS)")
	fs.StringVar(&cfg.Username, "u", envString("IPT_WEB_USERNAME", "admin"), "login username (env IPT_WEB_USERNAME)")
	fs.StringVar(&cfg.Password, "p", "", "login password; generated when unset (env IPT_WEB_PASSWORD)")
	fs.StringVar(&cfg.TLSCert, "tls-cert", envString("IPT_WEB_TLS_CERT", ""), "TLS certificate file (env IPT_WEB_TLS_CERT)")
	fs.StringVar(&cfg.TLSKey, "tls-key", envString("IPT_WEB_TLS_KEY", ""), "TLS private key file (env IPT_WEB_TLS_KEY)")
	fs.BoolVar(&cfg.EnableExec, "enable-exec", enableExecDefault, "enable the raw /exec endpoint (env IPT_WEB_ENABLE_EXEC)")
	if err := fs.Parse(args); err != nil {
		return Config{}, err
	}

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

func generatePassword(nBytes int) (string, error) {
	b := make([]byte, nBytes)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}
