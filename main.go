//go:build linux
// +build linux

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
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/theunal/iptables-web/pkg/iptables"
)

func main() {
	log.SetFlags(log.Lshortfile)

	cfg, err := loadConfig(os.Args[1:])
	if err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return
		}
		log.Fatal(err)
	}

	ipv4, err := iptables.NewIPV4()
	if err != nil {
		log.Fatal("init ipv4 iptables failed: ", err)
	}
	if _, err := ipv4.Version(); err != nil {
		log.Fatal("init ipv4 iptables failed: ", err)
	}
	var ipv6 iptables.Iptableser
	v6cmd, err := iptables.NewIPV6()
	if err != nil {
		log.Println("init ipv6 iptables failed:", err)
	} else if _, err := v6cmd.Version(); err != nil {
		log.Println("init ipv6 iptables failed:", err)
	} else {
		ipv6 = v6cmd
	}

	if cfg.RestoreOnStart {
		if err := restoreSavedRules(ipv4, ipv6, cfg.SaveV4Path, cfg.SaveV6Path); err != nil {
			log.Fatal("restore saved rules failed: ", err)
		}
	}

	app, err := newApp(ipv4, ipv6, cfg)
	if err != nil {
		log.Fatal(err)
	}

	server := &http.Server{
		Addr:              cfg.Address,
		Handler:           app.handler(),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       120 * time.Second,
		MaxHeaderBytes:    1 << 20,
	}

	fmt.Println("listen address:", cfg.Address)
	fmt.Println("Build Version: ", BuildVersion, "  Date: ", BuildDate)
	if cfg.PasswordGenerated {
		log.Printf("generated password for user %q: %s", cfg.Username, cfg.Password)
	} else if cfg.Password == "admin" || len(cfg.Password) < 8 {
		log.Printf("warning: the configured password for user %q is weak; use a longer secret or leave -p/IPT_WEB_PASSWORD unset to generate one", cfg.Username)
	}
	if cfg.TLSCert != "" {
		fmt.Println("TLS enabled")
	} else {
		log.Println("warning: TLS is disabled; Basic Auth credentials are sent in plaintext. Use -tls-cert/-tls-key or a TLS reverse proxy.")
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	errCh := make(chan error, 1)
	go func() {
		var serveErr error
		if cfg.TLSCert != "" {
			serveErr = server.ListenAndServeTLS(cfg.TLSCert, cfg.TLSKey)
		} else {
			serveErr = server.ListenAndServe()
		}
		if serveErr != nil && !errors.Is(serveErr, http.ErrServerClosed) {
			errCh <- serveErr
			return
		}
		errCh <- nil
	}()

	select {
	case err := <-errCh:
		if err != nil {
			log.Fatal(err)
		}
	case <-ctx.Done():
		log.Println("shutting down...")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := server.Shutdown(shutdownCtx); err != nil {
			log.Printf("graceful shutdown failed: %v", err)
		}
	}
}
