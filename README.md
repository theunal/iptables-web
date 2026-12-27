# iptables-web

[![License](https://img.shields.io/badge/License-Apache%202.0-blue.svg)](https://opensource.org/licenses/Apache-2.0)
[![Go version](https://img.shields.io/github/go-mod/go-version/theunal/iptables-web)](https://github.com/theunal/iptables-web/blob/main/go.mod)

**iptables-web** is a lightweight web console for managing `iptables` and `ip6tables` on Linux. A single static Go binary embeds a modern [SolidJS](https://www.solidjs.com/) user interface, a JSON REST API, and the command wrappers needed for day-to-day firewall administration and learning.

## Table of Contents

- [Features](#features)
- [Prerequisites](#prerequisites)
- [Installation](#installation)
  - [Docker (recommended)](#docker-recommended)
  - [Automatic image publishing (GitHub Actions → Docker Hub)](#automatic-image-publishing-github-actions--docker-hub)
  - [Binary](#binary)
  - [Build from source](#build-from-source)
- [Configuration](#configuration)
- [Running and monitoring](#running-and-monitoring)
- [Security](#security)
- [Web UI guide](#web-ui-guide)
- [REST API](#rest-api)
- [FAQ](#faq)
- [Additional docs](#additional-docs)
- [License](#license)

## Features

- **Dual-stack management** – first-class support for `iptables` and `ip6tables`; switch protocols from the UI or with the `protocol` API field.
- **Embedded SolidJS UI** – no separate web server or external assets; browse tables and chains, insert/append/edit/delete rules, zero counters, save snapshots, and import/export rule sets.
- **REST API** – every UI action is backed by an HTTP endpoint suitable for automation.
- **Command helper** – inspect `iptables-save` output or run raw `iptables` arguments when explicitly enabled.
- **English and Turkish UI** – language can be switched from the header and is remembered in the browser.
- **Hardened by default** – the service binds to loopback and raw `/exec` is disabled by default; strict input validation, constant-time Basic Auth checks, login rate limiting, CSRF/Origin checks, security headers with a strict CSP, request size limits, timeouts, graceful shutdown, optional TLS, and an auto-generated password when none is configured.

> Linux only. The process needs permission to manage the host firewall (`root` or `CAP_NET_ADMIN`; Docker needs `NET_ADMIN`, optionally `NET_RAW`, and `--net=host`). The container does not need `--privileged`.

## Prerequisites

| Requirement | Details |
| --- | --- |
| OS | Linux with netfilter/iptables support. |
| Privileges | `root` or `CAP_NET_ADMIN`; Docker needs `--cap-add=NET_ADMIN --cap-add=NET_RAW --net=host`. |
| Runtime commands | `iptables`, `iptables-save`, `iptables-restore`; `ip6tables`, `ip6tables-save`, `ip6tables-restore` for IPv6. |
| Go toolchain (build only) | Go 1.27.4 (see `go.mod`). |
| Node.js toolchain (build only) | Node.js 26 or newer with npm (for the SolidJS frontend). |

## Installation

### Docker (recommended)

CI publishes a multi-architecture image (`linux/amd64` and `linux/arm64`) to Docker Hub:

```bash
docker pull theunal/iptables-web:latest
```

Run it:

```bash
docker run -d \
  --name iptables-web \
  --cap-drop=ALL \
  --cap-add=NET_ADMIN \
  --cap-add=NET_RAW \
  --net=host \
  --restart unless-stopped \
  -e IPT_WEB_ADDRESS=127.0.0.1:10001 \
  -e IPT_WEB_USERNAME=admin \
  -e IPT_WEB_PASSWORD='change-me-to-a-long-secret' \
  theunal/iptables-web:latest
```

- `--cap-drop=ALL --cap-add=NET_ADMIN --cap-add=NET_RAW --net=host` grants only the firewall capability the container needs (instead of `--privileged`) and lets it manage the host firewall over host networking. The container process still runs as root inside the container because `iptables` requires it.
- `IPT_WEB_ADDRESS` defaults to `127.0.0.1:10001`, so the API is reachable only from the host loopback initially. Use `:10001` or `0.0.0.0:10001` only behind TLS/a reverse proxy and firewall rules that restrict access.
- Raw `/exec` is disabled by default. Set `IPT_WEB_ENABLE_EXEC=true` only if you really need arbitrary iptables arguments.
- If `IPT_WEB_PASSWORD` (or `-p`) is omitted, a strong random password is generated and printed once in the container logs at startup. Set a long password explicitly for persistent deployments.
- Optional rule snapshots: mount a writable directory and set `IPT_WEB_SAVE_V4=/var/lib/iptables-web/rules.v4` (and/or `IPT_WEB_SAVE_V6=/var/lib/iptables-web/rules.v6`). The UI/API can then save full rule snapshots; set `IPT_WEB_RESTORE_ON_START=true` to load existing snapshots automatically when the container starts.
- Replace `theunal` with your Docker Hub username/organization when it differs.
- To build the image locally instead, run `docker build -t iptables-web:latest .`.

### Automatic image publishing (GitHub Actions → Docker Hub)

The repository includes `.github/workflows/docker.yml`, `compose.yaml`, and `.env.example`. CI tests the project and publishes images to Docker Hub; it does **not** connect to or deploy anything on a server.

- On every push to `main` and on `v*` tags, GitHub Actions runs `make test` (frontend build, `go vet`, `go test`), builds a multi-arch image, and pushes it to `theunal/iptables-web` (`latest` on `main`, `sha-*` on every push, and semver tags for `v*` releases).
- On `v*` tags the same workflow also builds `linux/amd64` and `linux/arm64` binaries and publishes a GitHub Release.
- Pull requests run tests and build the image without pushing; the image namespace falls back to `theunal` when Docker Hub secrets are unavailable (for example on forked pull requests).
- No SSH deploy job or server secrets exist in the workflow.

Required GitHub secrets (**Settings → Secrets and variables → Actions → New repository secret**):

| Secret | Description |
| --- | --- |
| `DOCKERHUB_USERNAME` | Docker Hub username or organization; also used as the image namespace. |
| `DOCKERHUB_TOKEN` | Docker Hub access token with **Read & Write** permissions (Docker Hub → Account Settings → Security → New Access Token). |

The `theunal/iptables-web` repository is created on the first push (public by default). Check progress under the **Actions** tab and the new tags on Docker Hub.

Manual server setup and updates with Compose (no automatic deployment):

```bash
git clone https://github.com/theunal/iptables-web.git /opt/iptables-web
cd /opt/iptables-web
cp .env.example .env
chmod 600 .env
# Edit .env: set IPT_WEB_IMAGE to theunal/iptables-web:latest,
# IPT_WEB_PASSWORD, IPT_WEB_ADDRESS, TLS/reverse-proxy and persistence options.
docker compose pull
docker compose up -d
```

To update a server to the newest published image later, run `docker compose pull && docker compose up -d` again.

- `docker compose logs -f iptables-web` shows the generated password when `IPT_WEB_PASSWORD` is empty.
- `docker compose down` stops the stack.
- **Private Docker Hub repository:** run `docker login` on the server before `docker compose pull`.
- **TLS:** place certificates under `./certs` (mounted read-only at `/certs`) and set `IPT_WEB_TLS_CERT=/certs/fullchain.pem` and `IPT_WEB_TLS_KEY=/certs/privkey.pem` in `.env`.
- **TLS reverse proxy:** keep `IPT_WEB_ADDRESS=127.0.0.1:10001`, set `IPT_WEB_HSTS=true` so HSTS is still sent, and set `IPT_WEB_TRUSTED_PROXIES` to the proxy address(es) so per-client rate limiting reads `X-Forwarded-For` only from trusted hops.
- **Rule snapshots:** `./rules` is mounted at `/var/lib/iptables-web`. Set `IPT_WEB_SAVE_V4=/var/lib/iptables-web/rules.v4` (and/or `IPT_WEB_SAVE_V6=/var/lib/iptables-web/rules.v6`) to enable **Save rules to disk**, and optionally `IPT_WEB_RESTORE_ON_START=true` to restore those files on startup.
- **iptables backend:** the Ubuntu-based image ships `iptables` with the `nf_tables` backend. If the host uses `iptables-legacy`, make sure both sides use the same backend (`iptables -V` on the host); otherwise container changes may not appear in the host's legacy rules.
- **Local usage:** `make deploy` runs `docker compose up -d --build`; `make pull`, `make logs`, and `make down` wrap the common Compose commands.

Docker Compose environment variables (`.env`):

| Variable | Default | Description |
| --- | --- | --- |
| `IPT_WEB_IMAGE` | `theunal/iptables-web:latest` | Image pulled from Docker Hub; set to your Docker Hub namespace. |
| `IPT_WEB_ADDRESS` | `127.0.0.1:10001` | Listen address; `127.0.0.1:10001` accepts host-local connections only. |
| `IPT_WEB_USERNAME` | `admin` | Basic Auth username. |
| `IPT_WEB_PASSWORD` | *(empty → generated)* | Basic Auth password; if empty, read the generated password from `docker compose logs iptables-web`. |
| `IPT_WEB_ENABLE_EXEC` | `false` | Set to `true` to enable the raw `/exec` endpoint. |
| `IPT_WEB_HSTS` | `false` | Send HSTS even when TLS is terminated by a reverse proxy. |
| `IPT_WEB_TRUSTED_PROXIES` | *(none)* | Comma-separated proxy IPs/CIDRs allowed to set `X-Forwarded-For` for rate limiting. |
| `IPT_WEB_SAVE_V4` / `IPT_WEB_SAVE_V6` | *(disabled)* | Container paths for saved IPv4/IPv6 snapshots; leave empty to disable saving. |
| `IPT_WEB_RESTORE_ON_START` | `false` | Restore existing snapshot files at startup before serving requests. |
| `IPT_WEB_TLS_CERT` | *(disabled)* | Container path to the PEM certificate, for example `/certs/fullchain.pem`. |
| `IPT_WEB_TLS_KEY` | *(disabled)* | Container path to the PEM private key, for example `/certs/privkey.pem`. |
| `IPT_WEB_VERSION` / `IPT_WEB_BUILD_DATE` | `dev` / `unknown` | Build metadata used only by local `docker compose up --build`. |

GitHub configuration checklist:

1. Push the repository to GitHub with Actions enabled; the workflow runs automatically on pushes to `main` and `v*` tags.
2. Add the `DOCKERHUB_USERNAME` and `DOCKERHUB_TOKEN` secrets described above. The workflow uses them only for `docker login` and image tags; no server credentials are required.
3. Make sure your Docker Hub namespace matches `DOCKERHUB_USERNAME` (the image is pushed as `theunal/iptables-web`).
4. Set `IPT_WEB_IMAGE` on servers to the same image name so `docker compose pull` fetches the new versions.

### Binary

Release binaries are published on the GitHub Releases page for `linux/amd64` and `linux/arm64`. Run the matching one on a Linux host:

```bash
chmod +x iptables-server-<tag>-linux-amd64   # use -linux-arm64 on ARM64 hosts
sudo ./iptables-server-<tag>-linux-amd64 -a 127.0.0.1:10001
```

If no password is supplied, watch the startup log for the generated password:

```text
generated password for user "admin": <random-password>
```

### Build from source

Requirements: Go 1.27.4 and Node.js 26+ with npm.

```bash
git clone https://github.com/theunal/iptables-web.git
cd iptables-web

make release          # builds the frontend, then iptables-server
sudo ./iptables-server -a 127.0.0.1:10001
```

`make release` runs `npm ci` and `npm run build` in `web/`, then compiles the Go binary with build version/date metadata. Other useful targets:

| Target | Purpose |
| --- | --- |
| `make web-install` | Install frontend dependencies from `web/package-lock.json`. |
| `make web-build` | Build the SolidJS frontend into `web/dist` (embedded by Go). |
| `make test` | Build the frontend, run `go vet ./...`, and run `go test ./...`. |
| `make build-binary` | Compile the Go binary using the existing `web/dist` build (supports `GOOS`, `GOARCH`, `BIN_FILE`). |
| `make release` | Build the frontend and produce `./iptables-server`. |
| `make run` | Build the frontend and run the server from source. |
| `make docker-build` | Build the container image locally. |
| `make deploy` | Build and start the Compose stack (`docker compose up -d --build`). |
| `make pull` | Pull the published image from Docker Hub. |
| `make logs` | Follow the `iptables-web` container logs. |
| `make down` | Stop and remove the Compose stack. |
| `make images` | Alias for `make docker-build`. |
| `make clean` | Remove build artifacts. |

Manual equivalent:

```bash
cd web
npm ci
npm run build
cd ..
go build -o iptables-server .
```

The frontend is embedded with `//go:embed`, so `web/dist` must exist before invoking `go build`, `go test`, or `go vet` directly.

## Configuration

Priority: **CLI flag > environment variable > default**.

| Description | CLI flag | Environment variable | Default |
| --- | --- | --- | --- |
| Listen address | `-a` | `IPT_WEB_ADDRESS` | `127.0.0.1:10001` |
| Basic Auth username | `-u` | `IPT_WEB_USERNAME` | `admin` |
| Basic Auth password | `-p` | `IPT_WEB_PASSWORD` | *(generated randomly if unset)* |
| TLS certificate file | `-tls-cert` | `IPT_WEB_TLS_CERT` | *(disabled)* |
| TLS private key file | `-tls-key` | `IPT_WEB_TLS_KEY` | *(disabled)* |
| Send HSTS behind a TLS reverse proxy | `-hsts` | `IPT_WEB_HSTS` | `false` |
| Trusted reverse-proxy IPs/CIDRs | `-trusted-proxies` | `IPT_WEB_TRUSTED_PROXIES` | *(none)* |
| Enable raw `/exec` endpoint | `-enable-exec` | `IPT_WEB_ENABLE_EXEC` | `false` |
| Persisted IPv4 rules file | `-save-v4` | `IPT_WEB_SAVE_V4` | *(disabled)* |
| Persisted IPv6 rules file | `-save-v6` | `IPT_WEB_SAVE_V6` | *(disabled)* |
| Restore saved files at startup | `-restore-on-start` | `IPT_WEB_RESTORE_ON_START` | `false` |

Notes:

- `-tls-cert` and `-tls-key` must be set together. When both are present the server serves HTTPS directly and sends HSTS headers.
- Without TLS flags the server speaks plain HTTP and no HSTS header is sent unless `-hsts`/`IPT_WEB_HSTS=true` is set for a TLS-terminating reverse proxy. In that case bind the service to `127.0.0.1:10001`.
- When a reverse proxy is used, set `-trusted-proxies`/`IPT_WEB_TRUSTED_PROXIES` to the proxy IPs/CIDRs (for example `127.0.0.1,::1`). Only requests whose direct peer is in this list can supply `X-Forwarded-For`; otherwise every client shares the proxy's rate-limit bucket.
- Raw command execution is disabled by default. Enable it explicitly with `-enable-exec=true` or `IPT_WEB_ENABLE_EXEC=true`. Dedicated validated endpoints for insert/append/replace/flush/delete/import/export remain available.
- `-save-v4`/`-save-v6` enable the **Save rules to disk** action and `/saveRules` endpoint. The snapshot is written atomically with mode `0600`. Setting `-restore-on-start`/`IPT_WEB_RESTORE_ON_START=true` loads existing snapshot files at startup (for example after a reboot when the container restarts automatically). Without restore-on-start, restore the files manually with `iptables-restore`/`ip6tables-restore` or your distribution's boot service.

## Running and monitoring

On startup the server prints the listen address, build version/date, and security hints:

```text
listen address: 127.0.0.1:10001
Build Version:  <commit>  Date:  <yyyy-mm-dd hh:mm:ss>
```

- Open `http://127.0.0.1:10001` (or `https://...` with TLS / reverse proxy) and authenticate with Basic Auth.
- If no password was configured, copy the generated password from the `generated password for user "admin": ...` log line. It is only logged once.
- At startup the server checks `iptables --version` and `ip6tables --version`. If the log reports `init ipv6 iptables failed`, `ip6tables` is unavailable on the host; IPv4 continues to work and IPv6 requests return `503`.
- `SIGINT`/`SIGTERM` trigger graceful shutdown with a 10-second drain timeout.

## Security

- **Safe defaults:** listen address defaults to `127.0.0.1:10001`, raw `/exec` is disabled, and Compose drops all capabilities before adding only `NET_ADMIN` and `NET_RAW`.
- **Authentication:** HTTP Basic Auth is required on every route, including static UI assets and docs. Credentials are compared in constant time using SHA-256 digests and `subtle.ConstantTimeCompare`.
- **Brute-force protection:** after 10 failed authentication attempts from an IP within a minute, further requests are rejected with HTTP `429` and `Retry-After: 60`. A successful login clears the counter. The failure table is capped at 4096 entries. Behind a reverse proxy, configure trusted proxies so clients are identified from `X-Forwarded-For`; headers from untrusted peers are ignored.
- **CSRF protection:** non-GET requests must include `X-Requested-With: iptables-web`. Cross-origin `Origin`/`Sec-Fetch-Site` requests are rejected.
- **Headers and CSP:** responses include `X-Content-Type-Options: nosniff`, `X-Frame-Options: DENY`, `Referrer-Policy: no-referrer`, `Permissions-Policy`, `Cross-Origin-Opener-Policy`, `Cross-Origin-Resource-Policy`, and a strict CSP (`script-src 'self'`, `style-src 'self'`, no inline scripts). HSTS is added when TLS is configured directly or `IPT_WEB_HSTS=true`.
- **Input validation:** tables are limited to `raw`, `mangle`, `nat`, and `filter`; chain names are validated; rule IDs must be positive numbers; rule arguments cannot contain action/table flags. Commands are executed with `exec.Command` directly (no shell), with `-w` to wait for the xtables lock.
- **Concurrency:** POST requests are serialized so read-modify-write operations cannot race on rule numbers or the xtables lock.
- **Request limits:** JSON bodies are capped at 8 MiB, import payloads at 4 MiB, raw command strings at 16 KiB / 128 arguments, and `http.Server` has read, write, idle, and header timeouts. `Content-Type` must be exactly `application/json` (media-type parameters allowed).
- **CSRF-safe import:** `iptables-restore` receives rules over stdin; no temporary files are created.
- **Snapshots:** the optional saved rules file is written atomically with mode `0600`; its path is chosen by the administrator at startup.
- **Response envelope:** API responses always use `{"code":0,"msg":"OK","data":...}` on success and `{"code":1,"msg":"...","data":null}` on error, with appropriate HTTP status codes.
- **Generated secrets:** when no password is configured, 24 random bytes are encoded as a 32-character base64url password.

For production, run behind HTTPS (directly with `-tls-cert`/`-tls-key` or through a reverse proxy with `IPT_WEB_HSTS=true`) and restrict the listen address and firewall access to the management host.

## Web UI guide

1. **Protocol switch** – the IPv4/IPv6 toggle in the header controls every request and refreshes the current table when changed. The detected `iptables`/`ip6tables` version is shown next to the title.
2. **Language switch** – choose English or Türkçe from the header. The choice is saved in `localStorage`.
3. **Tables and chains** – tabs cover `raw`, `mangle`, `nat`, and `filter`. Built-in and custom chains are shown with their rules; the sidebar directory jumps to a chain.
4. **Chain actions** – **Insert**, **Append**, **Zero counters**, **Flush chain**, **Refresh**, and **View command** (shows the saved lines for that chain; this filtered view is for inspection only and is not a valid `iptables-restore` input).
5. **Rule actions** – click a rule number or **Edit** to load its saved definition and replace it (`-R`). **Zero** resets counters for one rule; **Delete** removes it.
6. **Global actions** (sidebar) – flush all tables/current table, delete empty custom chains, zero all/current table counters, save rules to disk (when `IPT_WEB_SAVE_V4`/`IPT_WEB_SAVE_V6` is configured), view the current table (`iptables-save -t <table>`), run an iptables command (only when `/exec` is enabled), export all rules, import rules, and open the command reference. Destructive actions ask for confirmation; exported or command output can be copied or downloaded.

## REST API

All routes require Basic Auth. Unless noted, request bodies are JSON with `Content-Type: application/json`, and every `POST` must include `X-Requested-With: iptables-web`. Optional `protocol` may be `ipv4` (default) or `ipv6`. Responses use the envelope `{"code":0,"msg":"OK","data":...}`; errors use `code: 1` with a non-2xx HTTP status.

| Path | Method | JSON body / query | Description |
| --- | --- | --- | --- |
| `/version` | GET | `?protocol=ipv4\|ipv6` | Underlying binary version string. |
| `/config` | GET | – | UI configuration (`{"enableExec":false,"saveV4":false,"saveV6":false}`). |
| `/listRule` | POST | `{"table","chain","protocol"}` | List chains or rules for a single chain. |
| `/listExec` | POST | `{"table","chain","protocol"}` | Return `iptables-save` output, optionally filtered to one chain (view-only lines). |
| `/flushRule` | POST | `{"table","chain","protocol"}` | Flush a table/chain; empty `table` and `chain` flush every table. |
| `/flushMetrics` | POST | `{"table","chain","id","protocol"}` | Zero counters for a rule (`id`), chain, or table. |
| `/deleteRule` | POST | `{"table","chain","id","protocol"}` | Delete a rule by 1-based number. |
| `/getRuleInfo` | POST | `{"table","chain","id","protocol"}` | Return the `iptables-save` line for a rule. |
| `/insertRule` | POST | `{"table","chain","args","protocol"}` | Insert at the top of a chain (`-I`). `args` is the rule specification. |
| `/appendRule` | POST | `{"table","chain","args","protocol"}` | Append to a chain (`-A`). |
| `/replaceRule` | POST | `{"table","chain","id","rule","protocol"}` | Replace rule `id` (`-R`). A leading `-A <chain>` is accepted and stripped. |
| `/flushEmptyCustomChain` | POST | `{"protocol"}` | Delete all empty custom chains. |
| `/export` | POST | `{"table","chain","protocol"}` | Export rules as `iptables-save` text. Without `chain` the output is valid `iptables-restore` input; with `chain` it is filtered view-only lines. |
| `/import` | POST | `{"rule","protocol"}` | Restore rules from text via `iptables-restore` on stdin (max 4 MiB). |
| `/saveRules` | POST | `{"protocol"}` | Write a full IPv4/IPv6 snapshot to the configured save path; returns `{"path":"..."}` or `400` when saving is not configured. |
| `/exec` | POST | `{"args","protocol"}` | Run raw `iptables`/`ip6tables` arguments; returns `403` when disabled (default). |

Example:

```bash
curl -u admin:secret \
  -H 'Content-Type: application/json' \
  -H 'X-Requested-With: iptables-web' \
  -d '{"table":"filter","chain":"INPUT","args":"-p tcp --dport 8080 -j ACCEPT","protocol":"ipv4"}' \
  http://127.0.0.1:10001/appendRule
```

`args`/`rule` strings are split into arguments with shell-like quoting, but are never passed to a shell.

## FAQ

1. **“ipv6 iptables not available”** – the host lacks `ip6tables` or the process lacks permission. IPv4 still works; install `ip6tables` if needed.
2. **The Basic Auth prompt keeps appearing** – verify the URL, username, and password. After 10 failed attempts in a minute, requests return `429` until the window expires. Behind a reverse proxy, configure `IPT_WEB_TRUSTED_PROXIES` so one client cannot block everyone.
3. **A rule change has no effect** – run the command directly on the host to check for syntax errors, missing extensions/modules, or nftables/iptables mixing (`iptables -V` shows which backend is in use).
4. **Import fails** – inspect the error message from `iptables-restore` (often malformed rules, mixed IPv4/IPv6 content, or missing kernel modules). A `/export` result with `chain` set is filtered view-only text and cannot be imported; use an unfiltered export.
5. **`/exec` returns 403** – raw execution is disabled by default. Enable it with `-enable-exec=true`/`IPT_WEB_ENABLE_EXEC=true`, or use the dedicated rule endpoints instead.
6. **Changes are lost after a reboot** – runtime iptables rules are not persistent by definition. Configure `IPT_WEB_SAVE_V4`/`IPT_WEB_SAVE_V6` and use **Save rules to disk** (or `/saveRules`), optionally with `IPT_WEB_RESTORE_ON_START=true`, or restore the saved files with `iptables-restore` from a boot service on the host.
7. **Direct `go build` fails with “pattern all:web/dist: no matching files found”** – build the frontend first (`make web-build` or `cd web && npm ci && npm run build`).

## Additional docs

- [docs/usage-guide.md](docs/usage-guide.md) – detailed usage guide and API notes.
- [docs/iptables-command-reference.md](docs/iptables-command-reference.md) – common `iptables`/`ip6tables` commands and examples (also served by the app at `/docs/iptables-command-reference`).

## License

iptables-web is released under the Apache 2.0 License. See the [LICENSE](./LICENSE) file for details.
