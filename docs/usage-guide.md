# iptables-web Usage Guide

This guide is for administrators who deploy and operate iptables-web. It covers features, installation, configuration, and the basic Web UI and REST API workflows.

## 1. Feature overview

- **Dual-stack rule management**: wraps both `iptables` and `ip6tables`; switch between IPv4 and IPv6 at any time in the UI or per API request.
- **Embedded SolidJS Web UI**: static assets are built with SolidJS/Vite and embedded into the single Go binary. The interface can view rules, insert/append/edit/delete entries, reset counters, and import/export rules.
- **REST API**: every UI action is driven by an HTTP endpoint that can also be called from scripts.
- **Command helper**: inspect saved rules from `iptables-save`, and when enabled run raw `iptables`/`ip6tables` arguments without a shell.

> Linux only. The process needs permission to execute `iptables`/`ip6tables` on the host (normally root or a privileged container).

## 2. Prerequisites

| Requirement | Details |
| --- | --- |
| OS | Linux with kernel netfilter/iptables support. |
| Privileges | Root or equivalent (`CAP_NET_ADMIN`); Docker requires `--privileged --net=host`. |
| Commands | `iptables`, `iptables-save`, `iptables-restore`; the same set with `ip6tables` for IPv6. |
| Go toolchain (build only) | Go 1.27.4, as declared in `go.mod`. |
| Node.js toolchain (build only) | Node.js 26+ with npm for the SolidJS frontend. |

## 3. Deployment

### 3.1 Docker (recommended)

CI tests the project and publishes a multi-arch image (`linux/amd64` and `linux/arm64`) to Docker Hub as `theunal/iptables-web` on every push to `main` and on `v*` tags. The workflow does not deploy anything to a server; it only builds and pushes images.

```bash
docker pull theunal/iptables-web:latest

docker run -d \
  --name iptables-web \
  --privileged=true \
  --net=host \
  --restart unless-stopped \
  -e IPT_WEB_ADDRESS=:10001 \
  -e IPT_WEB_USERNAME=admin \
  -e IPT_WEB_PASSWORD='change-me-to-a-long-secret' \
  theunal/iptables-web:latest
```

- `--privileged --net=host` gives the container access to the host firewall and host networking.
- `IPT_WEB_ADDRESS` defaults to `:10001` (all interfaces). Use `127.0.0.1:10001` to accept local connections only.
- If no password is supplied, one is generated at startup and printed once to the log.
- Replace `theunal` with your Docker Hub username/organization when it differs.
- Build locally with `docker build -t iptables-web:latest .` if you do not want to use the published image.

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
cp .env.example .env    # set IPT_WEB_IMAGE=theunal/iptables-web:latest and credentials
docker compose pull
docker compose up -d
```

Later, update to the newest published image with `docker compose pull && docker compose up -d`.

- `docker compose logs -f iptables-web` shows the generated password when `IPT_WEB_PASSWORD` is empty.
- `docker compose down` stops the stack; `make deploy` builds and starts it locally.
- Private Docker Hub repositories require `docker login` on the server before pulling.
- Place TLS files in `./certs` (mounted at `/certs` read-only) and set `IPT_WEB_TLS_CERT=/certs/fullchain.pem` and `IPT_WEB_TLS_KEY=/certs/privkey.pem`.

### 3.2 Binary

GitHub Releases provide binaries for `linux-amd64` and `linux-arm64`. To build from source:

```bash
git clone https://github.com/theunal/iptables-web.git
cd iptables-web
make release   # builds the frontend and generates ./iptables-server for the host architecture (requires Go and Node.js)
sudo ./iptables-server -a :10001
```

Cross-compile with `GOARCH`: `make release GOARCH=arm64 BIN_FILE=iptables-server-linux-arm64`.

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
| Listen address | `-a` | `IPT_WEB_ADDRESS` | `:10001` | HTTP(S) bind address. |
| Username | `-u` | `IPT_WEB_USERNAME` | `admin` | Basic Auth username. |
| Password | `-p` | `IPT_WEB_PASSWORD` | *(generated)* | Basic Auth password; a random 32-character password is generated and logged once when unset. |
| TLS certificate | `-tls-cert` | `IPT_WEB_TLS_CERT` | *(disabled)* | PEM certificate; must be set together with the key. |
| TLS private key | `-tls-key` | `IPT_WEB_TLS_KEY` | *(disabled)* | PEM private key; must be set together with the certificate. |
| Raw exec endpoint | `-enable-exec` | `IPT_WEB_ENABLE_EXEC` | `true` | Set to `false` to disable `/exec`. |

Priority: command-line flag > environment variable > default. All routes use Basic Auth. Always override the default username and use a strong password, and protect traffic with HTTPS (via `-tls-cert`/`-tls-key` or a reverse proxy).

## 5. Running and monitoring

Open `http://<host>:10001` (or `https://...` with TLS) and enter the Basic Auth credentials. If no password was configured, copy the generated password from the first startup log:

```text
generated password for user "admin": <random-password>
```

- If `iptables` or `ip6tables` is missing or inaccessible, logs show `exec [...] err`; install the required package or run with sufficient privileges.
- In Docker mode, make sure the runtime image contains the iptables tools (the provided Dockerfile installs them).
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
   - **View command**: show the saved `iptables-save` lines for the chain.
5. **Rule actions**: click the rule number or **Edit** to replace a rule (`-R` via `/replaceRule`), **Zero** to reset one rule's counters, or **Delete** to remove it.
6. **Global actions** (sidebar):
   - Flush all tables or the current table.
   - Delete empty custom chains.
   - Zero counters for all tables or the current table.
   - View the current table (`iptables-save -t <table>`).
   - Run a raw iptables command (`/exec`; disabled when `-enable-exec=false`).
   - Import/export rules (export uses `iptables-save`; import sends text to `iptables-restore` over stdin, without temporary files).
   - Open the command reference at `/docs/iptables-command-reference`.

## 7. REST API quick reference

All endpoints require Basic Auth. `POST` requests require `Content-Type: application/json` and the header `X-Requested-With: iptables-web`; they accept an optional `protocol` field (`ipv4`/`ipv6`, default `ipv4`).

Responses use the envelope `{"code":0,"msg":"OK","data":...}` on success. Errors return `{"code":1,"msg":"...","data":null}` with a non-2xx HTTP status (`400` validation error, `401` unauthorized, `403` CSRF/exec disabled, `404` rule not found, `413` body too large, `415` wrong content type, `429` rate limited, `500` command failure, `503` protocol unavailable).

| Path | Method | Body / query | Description |
| --- | --- | --- | --- |
| `/version` | GET | `protocol` query | Current binary command version. |
| `/config` | GET | – | UI configuration (`enableExec`). |
| `/listRule` | POST | `table`, `chain` | List chains or the rules of one chain. |
| `/listExec` | POST | `table`, `chain` | `iptables-save` output; when `chain` is set, only lines for that chain. |
| `/flushRule` | POST | `table`, `chain` | Flush the table/chain; if both are empty, flush every table. |
| `/flushMetrics` | POST | `table`, `chain`, `id` | Zero counters; an empty `id` targets the chain/table. |
| `/deleteRule` | POST | `table`, `chain`, `id` | Delete a rule by 1-based number. |
| `/getRuleInfo` | POST | `table`, `chain`, `id` | Return the saved line for a rule. |
| `/insertRule` | POST | `table`, `chain`, `args` | Insert a rule at the top of the chain. |
| `/appendRule` | POST | `table`, `chain`, `args` | Append a rule to the chain. |
| `/replaceRule` | POST | `table`, `chain`, `id`, `rule` | Replace a rule by number. |
| `/flushEmptyCustomChain` | POST | – | Delete empty custom chains. |
| `/export` | POST | `table`, `chain` | Export rules as text. |
| `/import` | POST | `rule` | Restore rules with `iptables-restore` over stdin (max 4 MiB). |
| `/exec` | POST | `args` | Execute raw `iptables` arguments; `403` when disabled. |

Validation and safety rules:

- Tables must be one of `raw`, `mangle`, `nat`, `filter`.
- Chain names are limited to 64 characters from `A-Z`, `a-z`, `0-9`, `_`, and `-`, and cannot start with `-`.
- Rule IDs must be positive integers; `getRuleInfo` returns `404` when the rule does not exist.
- Rule argument strings are tokenized with shell-like quoting and passed as an argument vector (no shell). Action/table flags such as `-t`, `-A`, `-I`, `-R`, `-D`, `-F`, `-X`, `-P`, `-N`, `-E`, and `-Z` are rejected inside `insertRule`/`appendRule`/`replaceRule` arguments.

## 8. Security notes

- **Authentication**: constant-time credential comparison; failed attempts are limited to 10 per IP per minute (`429` with `Retry-After`).
- **CSRF**: non-GET routes require `X-Requested-With: iptables-web`; cross-origin `Origin` and `Sec-Fetch-Site` headers are rejected.
- **Security headers**: `X-Content-Type-Options`, `X-Frame-Options`, `Referrer-Policy`, `Permissions-Policy`, COOP/CORP, and a strict CSP (`script-src 'self'`, `style-src 'self'`). HSTS is sent when TLS is configured.
- **Limits and timeouts**: request bodies up to 8 MiB, imports up to 4 MiB, raw commands up to 16 KiB and 128 tokens, plus HTTP read/write/idle/header timeouts and graceful shutdown.
- **Raw exec**: disable `/exec` with `-enable-exec=false` or `IPT_WEB_ENABLE_EXEC=false` when raw command execution is not needed.

## 9. FAQ

1. **“ipv6 iptables not available”**: the host lacks `ip6tables` or the user lacks permission; ignore it if IPv6 is not used or install `ip6tables`.
2. **Changes do not take effect**: verify the command directly on the host and check whether nftables/iptables backends are mixed (`iptables -V`).
3. **Import fails**: check for mixed IPv4/IPv6 content, invalid syntax, or missing modules such as `conntrack`; the log contains the `iptables-restore` error.
4. **Repeated login prompts**: verify the URL and credentials; after 10 failed attempts in a minute the client IP is temporarily blocked.

## 10. Further reading

- [iptables-command-reference.md](iptables-command-reference.md) – common iptables commands and scenario examples (also available in the browser at `/docs/iptables-command-reference`).
- [README.md](../README.md) – installation, configuration, API summary, and security overview.
- `Makefile` – build targets and build metadata flags.
