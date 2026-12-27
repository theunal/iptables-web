# iptables-web Usage Guide

This guide is for administrators who deploy and operate iptables-web. It covers features, installation, configuration, and the basic Web UI and REST API workflows.

## 1. Feature overview

- **Dual-stack rule management**: wraps both `iptables` and `ip6tables`; switch between IPv4 and IPv6 at any time in the UI or per API request.
- **Embedded SolidJS Web UI**: static assets are built with SolidJS/Vite and embedded into the single Go binary. The interface can view rules, insert/append/edit/delete entries, reset counters, save snapshots, and import/export rules.
- **REST API**: every UI action is driven by an HTTP endpoint that can also be called from scripts.
- **Command helper**: inspect saved rules from `iptables-save`, and when explicitly enabled run raw `iptables`/`ip6tables` arguments without a shell.

> Linux only. The process needs permission to execute `iptables`/`ip6tables` on the host (normally root or `CAP_NET_ADMIN`). Docker needs only `NET_ADMIN` (and `NET_RAW`) capabilities with host networking, not `--privileged`.

## 2. Prerequisites

| Requirement | Details |
| --- | --- |
| OS | Linux with kernel netfilter/iptables support. |
| Privileges | Root or equivalent (`CAP_NET_ADMIN`); Docker requires `--cap-add=NET_ADMIN --cap-add=NET_RAW --net=host`. |
| Commands | `iptables`, `iptables-save`, `iptables-restore`; the same set with `ip6tables` for IPv6. |
| Go toolchain (build only) | Go 1.27.4, as declared in `go.mod`. |
| Node.js toolchain (build only) | Node.js 26+ with npm for the SolidJS frontend. |

## 3. Deployment

### 3.1 Docker (recommended)

CI tests the project and publishes a multi-arch image (`linux/amd64` and `linux/arm64`) to Docker Hub as `theunal/iptables-web` on every push to `main` and on `v*` tags. The workflow does not deploy anything to a server; it only builds/pushes images and, on `v*` tags, publishes GitHub Release binaries.

```bash
docker pull theunal/iptables-web:latest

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

- `--cap-drop=ALL --cap-add=NET_ADMIN --cap-add=NET_RAW --net=host` gives the container access to the host firewall and host networking without full `--privileged` mode. The process still runs as root inside the container.
- `IPT_WEB_ADDRESS` defaults to `127.0.0.1:10001` (host loopback only). Expose `:10001`/`0.0.0.0:10001` only behind TLS/a reverse proxy and a restrictive firewall.
- Raw `/exec` is disabled by default; set `IPT_WEB_ENABLE_EXEC=true` only when needed.
- If no password is supplied, one is generated at startup and printed once to the log. Set an explicit password for persistent deployments because an empty value generates a new password on every start.
- Replace `theunal` with your Docker Hub username/organization when it differs.
- Build locally with `docker build -t iptables-web:latest .` if you do not want to use the published image.
- The image uses `iptables` with the `nf_tables` backend. If the host uses `iptables-legacy`, make both sides use the same backend (`iptables -V` on the host).

#### Docker Hub publishing and manual Compose updates

GitHub Actions requires two repository secrets:

| Secret | Description |
| --- | --- |
| `DOCKERHUB_USERNAME` | Docker Hub username or organization; also used as the image namespace. |
| `DOCKERHUB_TOKEN` | Docker Hub access token with **Read & Write** permissions. |

CI never connects to servers. To run or update a server manually with `compose.yaml`:

```bash
git clone https://github.com/theunal/iptables-web.git /opt/iptables-web
cd /opt/iptables-web
cp .env.example .env    # set credentials, address, TLS/proxy and persistence options
docker compose pull
docker compose up -d
```

Later, update to the newest published image with `docker compose pull && docker compose up -d`.

- `docker compose logs -f iptables-web` shows the generated password when `IPT_WEB_PASSWORD` is empty.
- `docker compose down` stops the stack; `make deploy` builds and starts it locally.
- Private Docker Hub repositories require `docker login` on the server before pulling.
- Place TLS files in `./certs` (mounted at `/certs` read-only) and set `IPT_WEB_TLS_CERT=/certs/fullchain.pem` and `IPT_WEB_TLS_KEY=/certs/privkey.pem`.
- With a TLS reverse proxy, keep the listen address on loopback, set `IPT_WEB_HSTS=true`, and list the proxy IPs/CIDRs in `IPT_WEB_TRUSTED_PROXIES`.
- `./rules` is mounted at `/var/lib/iptables-web`. Set `IPT_WEB_SAVE_V4=/var/lib/iptables-web/rules.v4` (and/or `IPT_WEB_SAVE_V6=/var/lib/iptables-web/rules.v6`) to enable saving; set `IPT_WEB_RESTORE_ON_START=true` to restore existing snapshot files when the container starts.

### 3.2 Binary

GitHub Releases provide binaries for `linux-amd64` and `linux-arm64`. To build from source:

```bash
git clone https://github.com/theunal/iptables-web.git
cd iptables-web
make release   # builds the frontend and generates ./iptables-server for the host architecture (requires Go and Node.js)
sudo ./iptables-server -a 127.0.0.1:10001
```

Cross-compile with `GOARCH`: `make release GOARCH=arm64 BIN_FILE=iptables-server-linux-arm64`. To reuse an existing frontend build, run `make build-binary GOOS=linux GOARCH=arm64 BIN_FILE=...`.

Use `nohup`, `systemd`, or `supervisor` to keep the process running in the background. Build version and date are injected through `-ldflags`.

### 3.3 Building from source manually

```bash
cd web
npm ci
npm run build
cd ..
go build -trimpath -o iptables-server .
```

The Go binary embeds `web/dist`, so the frontend build must exist before compiling or testing the Go code.

## 4. Configuration

| Option | CLI flag | Environment variable | Default | Notes |
| --- | --- | --- | --- | --- |
| Listen address | `-a` | `IPT_WEB_ADDRESS` | `127.0.0.1:10001` | HTTP(S) bind address; loopback only by default. |
| Username | `-u` | `IPT_WEB_USERNAME` | `admin` | Basic Auth username. |
| Password | `-p` | `IPT_WEB_PASSWORD` | *(generated)* | Basic Auth password; a random 32-character password is generated and logged once when unset. |
| TLS certificate | `-tls-cert` | `IPT_WEB_TLS_CERT` | *(disabled)* | PEM certificate; must be set together with the key. |
| TLS private key | `-tls-key` | `IPT_WEB_TLS_KEY` | *(disabled)* | PEM private key; must be set together with the certificate. |
| HSTS behind reverse proxy | `-hsts` | `IPT_WEB_HSTS` | `false` | Send HSTS when TLS is terminated by a proxy. |
| Trusted proxies | `-trusted-proxies` | `IPT_WEB_TRUSTED_PROXIES` | *(none)* | Comma-separated proxy IPs/CIDRs allowed to set `X-Forwarded-For`. |
| Raw exec endpoint | `-enable-exec` | `IPT_WEB_ENABLE_EXEC` | `false` | Set to `true` to enable `/exec`. |
| Saved IPv4 rules file | `-save-v4` | `IPT_WEB_SAVE_V4` | *(disabled)* | Enables **Save rules to disk** and `/saveRules` for IPv4. |
| Saved IPv6 rules file | `-save-v6` | `IPT_WEB_SAVE_V6` | *(disabled)* | Enables **Save rules to disk** and `/saveRules` for IPv6. |
| Restore saved files at startup | `-restore-on-start` | `IPT_WEB_RESTORE_ON_START` | `false` | Imports existing snapshot files before serving. |

Priority: command-line flag > environment variable > default. All routes use Basic Auth. Always override the default username and use a strong password, and protect traffic with HTTPS (via `-tls-cert`/`-tls-key` or a reverse proxy with `IPT_WEB_HSTS=true`).

- Raw `/exec` is disabled by default; enable it explicitly only if arbitrary iptables arguments are required.
- Without trusted-proxy configuration, rate limiting identifies clients by the direct peer IP. Behind a reverse proxy all requests share the proxy's IP, so configure `IPT_WEB_TRUSTED_PROXIES` to use `X-Forwarded-For` from trusted hops only.
- Saved rule files are written atomically with mode `0600`. With `-restore-on-start` the server imports existing files on startup; otherwise restore them at boot with `iptables-restore`/`ip6tables-restore` or your distribution's persistence service.

## 5. Running and monitoring

Open `http://127.0.0.1:10001` (or `https://...` with TLS / reverse proxy) and enter the Basic Auth credentials. If no password was configured, copy the generated password from the first startup log:

```text
generated password for user "admin": <random-password>
```

- At startup the server checks `iptables --version` and `ip6tables --version`. If `ip6tables` is missing or inaccessible, the log shows `init ipv6 iptables failed`; IPv4 continues to work and IPv6 API requests return `503`.
- If `iptables` itself is unavailable, startup fails with `init ipv4 iptables failed`.
- In Docker mode, make sure the runtime image contains the iptables tools (the provided Dockerfile installs them) and uses the same backend as the host.
- The service shuts down gracefully when it receives `SIGINT` or `SIGTERM`.

## 6. Web UI guide

1. **Protocol switch**: the IPv4/IPv6 toggle in the header controls the protocol used by all requests and refreshes the current table when changed.
2. **Language switch**: select English or Türkçe in the header. The preference is stored in the browser.
3. **Tables and chains**: tabs cover `raw`, `mangle`, `nat`, and `filter`. Built-in and custom chains are displayed with their rules; the sidebar directory jumps to a chain.
4. **Chain action buttons**:
   - **Insert**: `iptables -t <table> -I <chain> ...` via the validated `/insertRule` endpoint.
   - **Append**: `iptables -t <table> -A <chain> ...` via `/appendRule`.
   - **Zero counters**: `-Z` for the chain via `/flushMetrics`.
   - **Flush chain**: `-F <chain>` via `/flushRule`.
   - **Refresh**: reload the current table.
   - **View command**: show the saved `iptables-save` lines for the chain. Filtered chain output is view-only and is not valid `iptables-restore` input.
5. **Rule actions**: click the rule number or **Edit** to replace a rule (`-R` via `/replaceRule`), **Zero** to reset one rule's counters, or **Delete** to remove it.
6. **Global actions** (sidebar):
   - Flush all tables or the current table.
   - Delete empty custom chains.
   - Zero counters for all tables or the current table.
   - Save rules to disk when `IPT_WEB_SAVE_V4`/`IPT_WEB_SAVE_V6` is configured (disabled otherwise).
   - View the current table (`iptables-save -t <table>`).
   - Run a raw iptables command (`/exec`; disabled by default; enable with `-enable-exec=true`).
   - Import/export rules (export uses `iptables-save`; import sends text to `iptables-restore` over stdin, without temporary files).
   - Open the command reference at `/docs/iptables-command-reference`.

## 7. REST API quick reference

All endpoints require Basic Auth. `POST` requests require `Content-Type: application/json` and the header `X-Requested-With: iptables-web`; they accept an optional `protocol` field (`ipv4`/`ipv6`, default `ipv4`).

Responses use the envelope `{"code":0,"msg":"OK","data":...}` on success. Errors return `{"code":1,"msg":"...","data":null}` with a non-2xx HTTP status (`400` validation error, `401` unauthorized, `403` CSRF/exec disabled, `404` rule not found, `413` body too large, `415` wrong content type, `429` rate limited, `500` command failure, `503` protocol unavailable).

| Path | Method | Body / query | Description |
| --- | --- | --- | --- |
| `/version` | GET | `protocol` query | Current binary command version. |
| `/config` | GET | – | UI configuration (`enableExec`, `saveV4`, `saveV6`). |
| `/listRule` | POST | `table`, `chain` | List chains or the rules of one chain. |
| `/listExec` | POST | `table`, `chain` | `iptables-save` output; when `chain` is set, only view-only rule lines for that chain. |
| `/flushRule` | POST | `table`, `chain` | Flush the table/chain; if both are empty, flush every table. |
| `/flushMetrics` | POST | `table`, `chain`, `id` | Zero counters; an empty `id` targets the chain/table. |
| `/deleteRule` | POST | `table`, `chain`, `id` | Delete a rule by 1-based number. |
| `/getRuleInfo` | POST | `table`, `chain`, `id` | Return the saved line for a rule. |
| `/insertRule` | POST | `table`, `chain`, `args` | Insert a rule at the top of the chain. |
| `/appendRule` | POST | `table`, `chain`, `args` | Append a rule to the chain. |
| `/replaceRule` | POST | `table`, `chain`, `id`, `rule` | Replace a rule by number. |
| `/flushEmptyCustomChain` | POST | – | Delete empty custom chains. |
| `/export` | POST | `table`, `chain` | Export rules as `iptables-save` text; unfiltered output is importable, chain-filtered output is view-only. |
| `/import` | POST | `rule` | Restore rules with `iptables-restore` over stdin (max 4 MiB). |
| `/saveRules` | POST | `protocol` | Write a full snapshot to the configured save path; `400` when saving is not configured. |
| `/exec` | POST | `args` | Execute raw `iptables` arguments; `403` when disabled (default). |

Validation and safety rules:

- Tables must be one of `raw`, `mangle`, `nat`, `filter`.
- Chain names are limited to 64 characters from `A-Z`, `a-z`, `0-9`, `_`, and `-`, and cannot start with `-`.
- Rule IDs must be positive integers; `getRuleInfo` returns `404` when the rule does not exist.
- Rule argument strings are tokenized with shell-like quoting and passed as an argument vector (no shell). Action/table flags such as `-t`, `-A`, `-I`, `-R`, `-D`, `-F`, `-X`, `-P`, `-N`, `-E`, and `-Z` are rejected inside `insertRule`/`appendRule`/`replaceRule` arguments.

## 8. Security notes

- **Safe defaults**: listens on `127.0.0.1:10001` and raw `/exec` is disabled; Compose drops all capabilities and adds only `NET_ADMIN` and `NET_RAW`.
- **Authentication**: constant-time credential comparison; failed attempts are limited to 10 per IP per minute (`429` with `Retry-After`). Trusted proxies are configured explicitly with `IPT_WEB_TRUSTED_PROXIES`; untrusted `X-Forwarded-For` headers are ignored.
- **CSRF**: non-GET routes require `X-Requested-With: iptables-web`; cross-origin `Origin` and `Sec-Fetch-Site` headers are rejected.
- **Security headers**: `X-Content-Type-Options`, `X-Frame-Options`, `Referrer-Policy`, `Permissions-Policy`, COOP/CORP, and a strict CSP (`script-src 'self'`, `style-src 'self'`). HSTS is sent when TLS is configured or `IPT_WEB_HSTS=true`.
- **Limits and timeouts**: request bodies up to 8 MiB, imports up to 4 MiB, raw commands up to 16 KiB and 128 tokens, plus HTTP read/write/idle/header timeouts and graceful shutdown. `Content-Type` must be the `application/json` media type.
- **Command safety**: arguments are executed with `exec.Command` (no shell) and `-w` (xtables lock wait); POST requests are serialized to avoid rule-number races.
- **Raw exec**: disabled by default; enable only when needed with `-enable-exec=true` or `IPT_WEB_ENABLE_EXEC=true`.

## 9. FAQ

1. **“ipv6 iptables not available”**: the host lacks `ip6tables` or the user lacks permission; the log reports `init ipv6 iptables failed` at startup. Ignore it if IPv6 is not used or install `ip6tables`.
2. **Changes do not take effect**: verify the command directly on the host and check whether nftables/iptables backends are mixed (`iptables -V`); Docker and host must use the same backend.
3. **Import fails**: check for mixed IPv4/IPv6 content, invalid syntax, or missing modules such as `conntrack`; the log contains the `iptables-restore` error. A `/export` response filtered with `chain` is view-only and not importable; use unfiltered export.
4. **Repeated login prompts**: verify the URL and credentials; after 10 failed attempts in a minute the client IP is temporarily blocked. Behind a reverse proxy set `IPT_WEB_TRUSTED_PROXIES`.
5. **Rules disappear after reboot**: runtime rules are not persistent. Configure `IPT_WEB_SAVE_V4`/`IPT_WEB_SAVE_V6` and save via the UI/API, optionally with `IPT_WEB_RESTORE_ON_START=true`, or restore snapshots from a host boot service.
6. **`/exec` returns 403**: raw execution is disabled by default; enable it explicitly or use the dedicated rule endpoints.

## 10. Further reading

- [iptables-command-reference.md](iptables-command-reference.md) – common iptables commands and scenario examples (also available in the browser at `/docs/iptables-command-reference`).
- [README.md](../README.md) – installation, configuration, API summary, and security overview.
- `Makefile` – build targets and build metadata flags.
