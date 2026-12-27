# iptables-web

[![License](https://img.shields.io/badge/License-Apache%202.0-blue.svg)](https://opensource.org/licenses/Apache-2.0)
[![Go version](https://img.shields.io/github/go-mod/go-version/theunal/iptables-web)](https://github.com/theunal/iptables-web/blob/master/go.mod)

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
- **Embedded SolidJS UI** – no separate web server or external assets; browse tables and chains, insert/append/edit/delete rules, zero counters, and import/export rule sets.
- **REST API** – every UI action is backed by an HTTP endpoint suitable for automation.
- **Command helper** – inspect `iptables-save` output or run raw `iptables` arguments when enabled.
- **English and Turkish UI** – language can be switched from the header and is remembered in the browser.
- **Hardened by default** – strict input validation, constant-time Basic Auth checks, login rate limiting, CSRF/Origin checks, security headers with a strict CSP, request size limits, timeouts, graceful shutdown, optional TLS, and an auto-generated password when none is configured.

> Linux only. The process needs permission to manage the host firewall (`root` or `CAP_NET_ADMIN`; Docker requires `--privileged --net=host`).

## Prerequisites

| Requirement | Details |
| --- | --- |
| OS | Linux with netfilter/iptables support. |
| Privileges | `root` or `CAP_NET_ADMIN`; Docker needs `--privileged --net=host`. |
| Runtime commands | `iptables`, `iptables-save`, `iptables-restore`; `ip6tables`, `ip6tables-save`, `ip6tables-restore` for IPv6. |
| Go toolchain (build only) | Go 1.27.4 (see `go.mod`). |
| Node.js toolchain (build only) | Node.js 24 or newer with npm (for the SolidJS frontend). |

## Installation

### Docker (recommended)

CI publishes a multi-architecture image (`linux/amd64` and `linux/arm64`) to Docker Hub:

```bash
docker pull docker.io/theunal/iptables-web:latest
```

Run it:

```bash
docker run -d \
  --name iptables-web \
  --privileged=true \
  --net=host \
  --restart unless-stopped \
  -e IPT_WEB_ADDRESS=:10001 \
  -e IPT_WEB_USERNAME=admin \
  -e IPT_WEB_PASSWORD='change-me-to-a-long-secret' \
  docker.io/theunal/iptables-web:latest
```

- `--privileged --net=host` lets the container manage the host firewall and binds the service directly to the host network.
- `IPT_WEB_ADDRESS` defaults to `:10001`. Use `127.0.0.1:10001` to restrict access to the host.
- If `IPT_WEB_PASSWORD` (or `-p`) is omitted, a strong random password is generated and printed once in the container logs at startup.
- Replace `theunal` with your Docker Hub username/organization when it differs.
- To build the image locally instead, run `docker build -t iptables-web:latest .`.

### Automatic image publishing (GitHub Actions → Docker Hub)

The repository includes `.github/workflows/docker.yml`, `compose.yaml`, and `.env.example`. CI tests the project and publishes images to Docker Hub; it does **not** connect to or deploy anything on a server.

- On every push to `main` and on `v*` tags, GitHub Actions runs `make test` (frontend build, `go vet`, `go test`), builds a multi-arch image, and pushes it to `docker.io/<DOCKERHUB_USERNAME>/iptables-web` (`latest` on `main`, `sha-*` on every push, and semver tags for `v*` releases).
- Pull requests run tests and build the image without pushing.
- No SSH deploy job or server secrets exist in the workflow.

Required GitHub secrets (**Settings → Secrets and variables → Actions → New repository secret**):

| Secret | Description |
| --- | --- |
| `DOCKERHUB_USERNAME` | Docker Hub username or organization; also used as the image namespace. |
| `DOCKERHUB_TOKEN` | Docker Hub access token with **Read & Write** permissions (Docker Hub → Account Settings → Security → New Access Token). |

The `docker.io/<DOCKERHUB_USERNAME>/iptables-web` repository is created on the first push (public by default). Check progress under the **Actions** tab and the new tags on Docker Hub.

Manual server setup and updates with Compose (no automatic deployment):

```bash
git clone https://github.com/theunal/iptables-web.git /opt/iptables-web
cd /opt/iptables-web
cp .env.example .env
chmod 600 .env
# Edit .env: set IPT_WEB_IMAGE to docker.io/<DOCKERHUB_USERNAME>/iptables-web:latest,
# IPT_WEB_PASSWORD, IPT_WEB_ADDRESS, TLS paths, ...
docker compose pull
docker compose up -d
```

To update a server to the newest published image later, run `docker compose pull && docker compose up -d` again.

- `docker compose logs -f iptables-web` shows the generated password when `IPT_WEB_PASSWORD` is empty.
- `docker compose down` stops the stack.
- **Private Docker Hub repository:** run `docker login` on the server before `docker compose pull`.
- **TLS:** place certificates under `./certs` (mounted read-only at `/certs`) and set `IPT_WEB_TLS_CERT=/certs/fullchain.pem` and `IPT_WEB_TLS_KEY=/certs/privkey.pem` in `.env`.
- **Local usage:** `make deploy` runs `docker compose up -d --build`; `make pull`, `make logs`, and `make down` wrap the common Compose commands.

Docker Compose environment variables (`.env`):

| Variable | Default | Description |
| --- | --- | --- |
| `IPT_WEB_IMAGE` | `docker.io/theunal/iptables-web:latest` | Image pulled from Docker Hub; set to your Docker Hub namespace. |
| `IPT_WEB_ADDRESS` | `:10001` | Listen address; use `127.0.0.1:10001` behind a reverse proxy. |
| `IPT_WEB_USERNAME` | `admin` | Basic Auth username. |
| `IPT_WEB_PASSWORD` | *(empty → generated)* | Basic Auth password; if empty, read the generated password from `docker compose logs iptables-web`. |
| `IPT_WEB_ENABLE_EXEC` | `true` | Set to `false` to disable the raw `/exec` endpoint. |
| `IPT_WEB_TLS_CERT` | *(disabled)* | Container path to the PEM certificate, for example `/certs/fullchain.pem`. |
| `IPT_WEB_TLS_KEY` | *(disabled)* | Container path to the PEM private key, for example `/certs/privkey.pem`. |
| `IPT_WEB_VERSION` / `IPT_WEB_BUILD_DATE` | `dev` / `unknown` | Build metadata used only by local `docker compose up --build`. |

GitHub configuration checklist:

1. Push the repository to GitHub with Actions enabled; the workflow runs automatically on pushes to `main` and `v*` tags.
2. Add the `DOCKERHUB_USERNAME` and `DOCKERHUB_TOKEN` secrets described above. The workflow uses them only for `docker login` and image tags; no server credentials are required.
3. Make sure your Docker Hub namespace matches `DOCKERHUB_USERNAME` (the image is pushed as `docker.io/<DOCKERHUB_USERNAME>/iptables-web`).
4. Set `IPT_WEB_IMAGE` on servers to the same image name so `docker compose pull` fetches the new versions.

### Binary

Release binaries are published on the GitHub Releases page. Run one on a Linux host:

```bash
chmod +x iptables-server-<tag>-linux-amd64
sudo ./iptables-server-<tag>-linux-amd64 -a :10001
```

If no password is supplied, watch the startup log for the generated password:

```text
generated password for user "admin": <random-password>
```

### Build from source

Requirements: Go 1.27.4 and Node.js 24+ with npm.

```bash
git clone https://github.com/theunal/iptables-web.git
cd iptables-web

make release          # builds the frontend, then iptables-server
sudo ./iptables-server -a :10001
```

`make release` runs `npm ci` and `npm run build` in `web/`, then compiles the Go binary with build version/date metadata. Other useful targets:

| Target | Purpose |
| --- | --- |
| `make web-install` | Install frontend dependencies from `web/package-lock.json`. |
| `make web-build` | Build the SolidJS frontend into `web/dist` (embedded by Go). |
| `make test` | Build the frontend, run `go vet ./...`, and run `go test ./...`. |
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
| Listen address | `-a` | `IPT_WEB_ADDRESS` | `:10001` |
| Basic Auth username | `-u` | `IPT_WEB_USERNAME` | `admin` |
| Basic Auth password | `-p` | `IPT_WEB_PASSWORD` | *(generated randomly if unset)* |
| TLS certificate file | `-tls-cert` | `IPT_WEB_TLS_CERT` | *(disabled)* |
| TLS private key file | `-tls-key` | `IPT_WEB_TLS_KEY` | *(disabled)* |
| Enable raw `/exec` endpoint | `-enable-exec` | `IPT_WEB_ENABLE_EXEC` | `true` |

Notes:

- `-tls-cert` and `-tls-key` must be set together. When both are present the server serves HTTPS directly and sends HSTS headers.
- Without TLS flags the server speaks plain HTTP and no HSTS header is sent. With `-tls-cert`/`-tls-key` it serves HTTPS directly and adds HSTS; alternatively terminate TLS in a reverse proxy and bind the service to `127.0.0.1:10001`.
- Disable raw command execution by setting `-enable-exec=false` or `IPT_WEB_ENABLE_EXEC=false`. Dedicated validated endpoints for insert/append/replace/flush/delete/import/export remain available.

## Running and monitoring

On startup the server prints the listen address, build version/date, and security hints:

```text
listen address: :10001
Build Version:  <commit>  Date:  <yyyy-mm-dd hh:mm:ss>
```

- Open `http://<host>:10001` (or `https://...` with TLS) and authenticate with Basic Auth.
- If no password was configured, copy the generated password from the `generated password for user "admin": ...` log line. It is only logged once.
- If the log reports an IPv6 initialization problem, `ip6tables` is unavailable on the host; IPv4 continues to work.
- `SIGINT`/`SIGTERM` trigger graceful shutdown with a 10-second drain timeout.

## Security

- **Authentication:** HTTP Basic Auth is required on every route, including static UI assets and docs. Credentials are compared in constant time using SHA-256 digests and `subtle.ConstantTimeCompare`.
- **Brute-force protection:** after 10 failed authentication attempts from an IP within a minute, further requests are rejected with HTTP `429` and `Retry-After: 60`. A successful login clears the counter.
- **CSRF protection:** non-GET requests must include `X-Requested-With: iptables-web`. Cross-origin `Origin`/`Sec-Fetch-Site` requests are rejected.
- **Headers and CSP:** responses include `X-Content-Type-Options: nosniff`, `X-Frame-Options: DENY`, `Referrer-Policy: no-referrer`, `Permissions-Policy`, `Cross-Origin-Opener-Policy`, `Cross-Origin-Resource-Policy`, and a strict CSP (`script-src 'self'`, `style-src 'self'`, no inline scripts). HSTS is added when TLS is configured.
- **Input validation:** tables are limited to `raw`, `mangle`, `nat`, and `filter`; chain names are validated; rule IDs must be positive numbers; rule arguments cannot contain action/table flags. Commands are executed with `exec.Command` directly (no shell).
- **Request limits:** JSON bodies are capped at 8 MiB, import payloads at 4 MiB, raw command strings at 16 KiB / 128 arguments, and `http.Server` has read, write, idle, and header timeouts.
- **CSRF-safe import:** `iptables-restore` receives rules over stdin; no temporary files are created.
- **Response envelope:** API responses always use `{"code":0,"msg":"OK","data":...}` on success and `{"code":1,"msg":"...","data":null}` on error, with appropriate HTTP status codes.
- **Generated secrets:** when no password is configured, 24 random bytes are encoded as a 32-character base64url password.

For production, run behind HTTPS (directly with `-tls-cert`/`-tls-key` or through a reverse proxy) and restrict the listen address and firewall access to the management host.

## Web UI guide

1. **Protocol switch** – the IPv4/IPv6 toggle in the header controls every request and refreshes the current table when changed. The detected `iptables`/`ip6tables` version is shown next to the title.
2. **Language switch** – choose English or Türkçe from the header. The choice is saved in `localStorage`.
3. **Tables and chains** – tabs cover `raw`, `mangle`, `nat`, and `filter`. Built-in and custom chains are shown with their rules; the sidebar directory jumps to a chain.
4. **Chain actions** – **Insert**, **Append**, **Zero counters**, **Flush chain**, **Refresh**, and **View command** (shows the saved lines for that chain).
5. **Rule actions** – click a rule number or **Edit** to load its saved definition and replace it (`-R`). **Zero** resets counters for one rule; **Delete** removes it.
6. **Global actions** (sidebar) – flush all tables/current table, delete empty custom chains, zero all/current table counters, view the current table (`iptables-save -t <table>`), run an iptables command (if `/exec` is enabled), export all rules, import rules, and open the command reference. Destructive actions ask for confirmation; exported or command output can be copied or downloaded.

## REST API

All routes require Basic Auth. Unless noted, request bodies are JSON with `Content-Type: application/json`, and every `POST` must include `X-Requested-With: iptables-web`. Optional `protocol` may be `ipv4` (default) or `ipv6`. Responses use the envelope `{"code":0,"msg":"OK","data":...}`; errors use `code: 1` with a non-2xx HTTP status.

| Path | Method | JSON body / query | Description |
| --- | --- | --- | --- |
| `/version` | GET | `?protocol=ipv4\|ipv6` | Underlying binary version string. |
| `/config` | GET | – | UI configuration (`{"enableExec": true}`). |
| `/listRule` | POST | `{"table","chain","protocol"}` | List chains or rules for a single chain. |
| `/listExec` | POST | `{"table","chain","protocol"}` | Return `iptables-save` output, optionally filtered to a chain. |
| `/flushRule` | POST | `{"table","chain","protocol"}` | Flush a table/chain; empty `table` and `chain` flush every table. |
| `/flushMetrics` | POST | `{"table","chain","id","protocol"}` | Zero counters for a rule (`id`), chain, or table. |
| `/deleteRule` | POST | `{"table","chain","id","protocol"}` | Delete a rule by 1-based number. |
| `/getRuleInfo` | POST | `{"table","chain","id","protocol"}` | Return the `iptables-save` line for a rule. |
| `/insertRule` | POST | `{"table","chain","args","protocol"}` | Insert at the top of a chain (`-I`). `args` is the rule specification. |
| `/appendRule` | POST | `{"table","chain","args","protocol"}` | Append to a chain (`-A`). |
| `/replaceRule` | POST | `{"table","chain","id","rule","protocol"}` | Replace rule `id` (`-R`). A leading `-A <chain>` is accepted and stripped. |
| `/flushEmptyCustomChain` | POST | `{"protocol"}` | Delete all empty custom chains. |
| `/export` | POST | `{"table","chain","protocol"}` | Export rules as text (optionally only one chain). |
| `/import` | POST | `{"rule","protocol"}` | Restore rules from text via `iptables-restore` on stdin (max 4 MiB). |
| `/exec` | POST | `{"args","protocol"}` | Run raw `iptables`/`ip6tables` arguments; returns `403` when disabled. |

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
2. **The Basic Auth prompt keeps appearing** – verify the URL, username, and password. After 10 failed attempts in a minute, requests return `429` until the window expires.
3. **A rule change has no effect** – run the command directly on the host to check for syntax errors, missing extensions/modules, or nftables/iptables mixing (`iptables -V` shows which backend is in use).
4. **Import fails** – inspect the error message from `iptables-restore` (often malformed rules, mixed IPv4/IPv6 content, or missing kernel modules).
5. **`/exec` returns 403** – raw execution is disabled with `-enable-exec=false`/`IPT_WEB_ENABLE_EXEC=false`. Use the dedicated rule endpoints instead.
6. **Direct `go build` fails with “pattern all:web/dist: no matching files found”** – build the frontend first (`make web-build` or `cd web && npm ci && npm run build`).

## Additional docs

- [docs/usage-guide.md](docs/usage-guide.md) – detailed usage guide and API notes.
- [docs/iptables-command-reference.md](docs/iptables-command-reference.md) – common `iptables`/`ip6tables` commands and examples (also served by the app at `/docs/iptables-command-reference`).

## License

iptables-web is released under the Apache 2.0 License. See the [LICENSE](./LICENSE) file for details.
