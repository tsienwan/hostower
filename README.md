# Hostower

[简体中文](README.zh-CN.md) | [繁體中文](README.zh-TW.md) | **English** | [日本語](README.ja.md) | [한국어](README.ko.md) | [Français](README.fr.md) | [Deutsch](README.de.md)

**A self-hosted control tower for your servers.** One person sees all of their hosts in one place and acts on them. Every change goes through a deterministic risk check and a human approval, and leaves a verifiable audit trail.

![Collaboration map: the tower dispatching tasks to AI coding assistants on several hosts](docs/images/screenshots/en/crew.gif)

AI coding assistants on your hosts work under the same rules: every task is risk-checked, approved by a person and audited.

The name is host + tower: a lighthouse sees every ship on the water and guides them.

Current version: **v0.53.11** (see [CHANGELOG.en.md](CHANGELOG.en.md)). Until it has passed an external security review, run it on a private network or behind a reverse proxy that authenticates users.

Hostower is made for one person: there is a single account (the owner), with no additional members or permission levels. Do not share that account, because anyone who signs in can act on every host.

## How it works

Every operation — from the web UI, the command line, the chat bot or an MCP client — takes the same path:

```
entry → gateway (authentication, origin check, rate limit) → security kernel: classify → approve → execute → audit → executor → host
```

| Level | Meaning | Examples | Handling |
| --- | --- | --- | --- |
| L0 | Read-only | `df -h`, `docker ps` | Runs automatically |
| L1 | Change | Install packages, edit config, restart services | One approval |
| L2 | High risk | Delete data, change the firewall or sshd, reboot | Approve in the web UI with an on-the-spot Passkey or authenticator code, and type the host name |
| L3 | Most dangerous | `rm -rf /`, writing block devices, reading private keys, `curl … \| sh` | Only the owner can approve, after verifying on the web page and typing the confirmation; reading such files is still refused outright |

The owner can give hosts an approval mode so that requests submitted by AI assistants (the MCP entry) wait less for a person: in “Auto” the AI's L1 runs directly, in “Full access” both L1 and L2 run directly; L3 and requests made by people are not affected, and requests run this way are recorded in the audit log as “policy approval”. New hosts default to “Ask”.

Operations you submit yourself on the page no longer send you to the request page: L1 runs right after you submit (you can turn this off in Settings), and L2 opens a confirmation dialog in place, then runs after you type the host name and verify your identity. The approver is still recorded in the audit log.

Under **Apps → Installed**, the owner can approve automatic update requests in batches. After verifying their identity, they can also allow automatic L2 updates for a specific app instance on one host. L2 access is off by default. L3 requests always need individual approval.

A rule engine assigns the level: a shell parser splits pipes, `&&`, command substitution and `sh -c` into single commands, checks each one, and takes the highest level. Commands it cannot parse or does not recognize are L1. The engine's behavior is pinned by a [test table](internal/kernel/risk/testdata/table.txt).

## Features

| Area | What you get |
| --- | --- |
| Hosts | Managed over SSH with nothing to install on the host; a built-in local host (when running the binary directly or the host-mode image); add, edit, delete and reconnect hosts from the UI |
| Monitoring | One long-lived SSH connection per host streaming a sample every 5 seconds: CPU, memory, load, disk I/O, network, filesystem usage, temperature, per-container usage; history kept on disk with adjustable retention; an optional enhanced collector adds a process ranking |
| Operations | Run commands with streaming output; batches, rolling runs, dry runs, stop on error; parameterized Snippets; an interactive terminal (approved as L2, fully recorded, with replay); browse, search, preview, edit, upload and download files; distribute files to multiple hosts, and collect files from multiple hosts by file-name pattern |
| Upkeep | systemd service status and control; disk usage by directory with safe clean-up; a security check; Docker volumes; provider, expiry date and monthly cost of each host; app backups that can be copied to another host, and a daily automatic backup of the panel itself; scheduled tasks with their run history |
| Containers and apps | Manage containers and images, deploy or update by image, log in to registries; an app catalog (Docker Compose apps and npm CLI tools, including OpenList, LiteLLM, Open WebUI and Ollama) that gives you the address, initial account and first steps once an app is installed; scheduled backup and restore of app data; checks each host's egress IP type and risk score (IPv4 and IPv6 separately), which region AI services place it in and their risk-control signals, whether it can use model APIs such as OpenAI, Claude and Gemini, whether sites such as Google, YouTube and Netflix open and in which region, and which AI CLI tools it has installed; install Docker from the UI on hosts that lack it. In **Apps → Installed**, scroll inside long menus. On wide screens the menu omits actions already shown in the row. |
| Network | Firewall (ufw / firewalld, without locking yourself out); Caddy or Nginx sites (reverse proxy, static directory, redirect, automatic HTTPS) with install, uninstall and a usage guide; certificate renewal; Fail2ban; install, set up and uninstall Tailscale and WireGuard, connect two hosts in one step, test whether IPv4 or IPv6 is the better line, then switch a host to connect through the tunnel |
| AI assistants | Chat with Claude Code, Codex CLI, Antigravity CLI, OpenClaw or Hermes Agent on your hosts to hand them work, and carry on from their replies; pick the model and thinking effort, and view the images and documents they produce right in the chat; expand a reply to see the thinking and the tools behind it; give the same task to several, read the replies side by side, then have one of them sum them up; the collaboration map shows live the operations being sent out, which assistants are thinking and the model calls made through a gateway; create several bots in one Hermes, with names, personalities and duties of your choosing, and chat with each one or let the main agent hand them work |
| Long-term memory | Give each person a separate Hindsight identity. Their Hermes instances share memories and a key, with a separate recall limit per instance. Rotate keys in the panel. Connect across hosts over WireGuard or Tailscale. |
| Offline downloads | Connect qBittorrent 5.3.2 to Lumibox 0.7.0 on the same host. They share the download folder while Lumibox keeps its database and keys private. Aleph 0.19.0 can search through Prowlarr and send selected items to Lumibox. |
| Shared Prowlarr | Link up to 16 Aleph instances to one Prowlarr. Search by host name, alias or container name. Each local Aleph keeps its own network. Across hosts, use a shared tunnel or bind Prowlarr to loopback behind an HTTPS reverse proxy. |
| Resource search | Connect the default assistant or a named Hermes profile in Docker to a compatible Aleph instance. Give each a separate grant for search only, downloads after confirmation or automatic saving. For Prowlarr search alone, use the standalone read-only adapter. |
| MCP access | AI assistants such as Claude Code, Codex, OpenClaw and Hermes Agent connect over MCP with an owner-issued token to list hosts, read metrics, estimate risk levels, submit commands and fetch results; requests are classified as usual, L1 and L2 are approved by a person on the web page, and the AI can never approve |
| Credentials | SSH credentials, registry logins and app secrets stored centrally with envelope encryption; everywhere else only `ref:<name>` appears |
| Audit | Hash chain, database triggers against tampering, a JSONL file copy, offline verification; optional archive-then-prune |
| Sign-in | Passkeys, passwords (with optional authenticator codes), OIDC single sign-on; L2 approvals require re-verification on the spot; Unified sign-in for your apps with Authelia from the app catalog: apps that support OIDC sign in through it, and any HTTPS site can require signing in first, with paths such as subscription links left open |
| Notifications and chat | Phone and browser push, Telegram, Feishu/Lark, Discord, email; alerts for offline hosts, traffic, disk, memory, CPU, sites that are down, expiring certificates and hosts, and unfamiliar logins, with adjustable alert lines, quiet hours and maintenance windows; Telegram direct-message commands (status, submit, emergency pause — never approve) |
| Speed test | Latency, download and upload, with optional traceroutes that guess the carrier route (China Telecom CN2 GIA/GT, China Unicom 9929/4837, China Mobile CMIN2/CMI) |
| Deployment | A single static binary; a default image and a host-mode image; signed self-update |
| Interface | Simplified Chinese, Traditional Chinese, English, Japanese, Korean, French, German; light and dark themes |

## Screenshots

Screenshots are from development mode (simulated hosts).

| **Overview: every host at a glance** | **Host details: live metrics** |
| --- | --- |
| ![Overview: every host at a glance](docs/images/screenshots/en/overview.png) | ![Host details: live metrics](docs/images/screenshots/en/host.png) |
| **Run: see the risk preview before submitting** | **Approval: bound to the exact command** |
| ![Run: see the risk preview before submitting](docs/images/screenshots/en/run.png) | ![Approval: bound to the exact command](docs/images/screenshots/en/request.png) |
| **Security check: what to fix and how** | **System services: status, logs and restarts** |
| ![Security check: what to fix and how](docs/images/screenshots/en/checkup.png) | ![System services: status, logs and restarts](docs/images/screenshots/en/services.png) |
| **Containers: usage and update hints** | **App catalog** |
| ![Containers: usage and update hints](docs/images/screenshots/en/containers.png) | ![App catalog](docs/images/screenshots/en/apps.png) |
| **Audit: a verifiable hash chain** | **Hand work to assistants in a chat** |
| ![Audit: a verifiable hash chain](docs/images/screenshots/en/audit.png) | ![Hand work to assistants in a chat](docs/images/screenshots/en/agents.png) |
| **Environment check: egress IP, AI services' region and risk controls** | **File sync: distribute to and collect from multiple hosts** |
| ![Environment check: egress IP, AI services' region and risk controls](docs/images/screenshots/en/env.png) | ![File sync: distribute to and collect from multiple hosts](docs/images/screenshots/en/sync.png) |
| **Connect several Hermes instances to one person** | **Connect one Hermes assistant to Aleph resources** |
| ![Connect several Hermes instances to one person](docs/images/screenshots/en/hindsight.png) | ![Connect one Hermes assistant to Aleph resources](docs/images/screenshots/en/aleph-resources.png) |

**Choose Aleph and Hermes instances by host** · [Setup guide](docs/faq.en.md)

Save and test the Prowlarr URL and API key in each Aleph instance. Everyone using that Prowlarr shares its indexers, key and search history. Use separate deployments for isolation.

Update to Aleph v0.35.0 and Hermes Docker template `1.1.1-6`. In **Apps → Installed**, choose **Link Hermes** on the Aleph card or **Link Aleph** on the Hermes card. Select the other instance by host, check the API key reference and submit the plan. On the L3 request page, the owner types the confirmation and verifies once with a passkey or an authenticator code. Hostower recreates both containers and checks the connection in both directions. On the same host, you can leave **Trusted Aleph address** blank.

In Aleph, open **Download search → Assistant access** to grant each assistant only the permissions it needs. To unlink the instances, revoke those grants first. Existing manual HTTPS settings are preserved. With a Hostower chat token configured, **Hermes Direct** in Aleph shows avatars for assistants matched to the linked instance.

In Aleph, open **Settings → Skill library → Find and save resources** to install, update or remove the skill for a specific Hermes instance and assistant. The skill provides instructions only. Grant access separately. In confirmation mode, save requests that Aleph can trace back to the chat appear there, even when another assistant handles the task. You can also review them in **Downloads**.

When an assistant summarizes several Aleph search results, including a teammate’s findings, Hostower asks it to use a table. Swipe across a wide table in chat to see the remaining columns.

In Aleph, expand **Search results for this turn** and choose a match to review its destination without searching again. A download starts only after you confirm. If the result has expired or Aleph cannot verify its source, use the table to search again.

To let an assistant follow up, chat with it once, then open **Proactive messages** in the Aleph chat menu. This is off by default for each assistant. Choose topics, a check interval, a daily limit and quiet hours. For direct connections, update the `aleph-link` plugin in Hermes. With a Hostower chat token, this requires a managed Hermes container on a host that allows unattended L1 actions. High-sensitivity hosts are excluded. Each check may use model quota even when the assistant chooses to stay silent.

![Choose a Hermes instance on the same host or another host](docs/images/screenshots/en/assistant-binding.png)

**Pairing through Hostower**

With a Hostower chat token in Aleph v0.15.0 or later, go to **Download search → Assistant access → Add access** to choose or create a Hermes assistant. Allow pop-ups. The Hostower owner checks the Aleph address, assistant and permissions before Aleph issues the key, then approves the connection request.

<p align="center"><img src="docs/images/screenshots/en/pairing.png" alt="Confirm the source, instance and permissions" width="390" /></p>

For manual setup, go to **Apps → Installed** and open **Resource connections** for Prowlarr. Choose Aleph first, then Hermes. Give Hermes only the key Aleph issued for that assistant. Across hosts, Hermes needs a reachable Aleph HTTPS URL. Include `/agent-resources` when entering it manually.

![Choose Aleph and Hermes instances by host](docs/images/screenshots/en/prowlarr.png)

## How Hermes searches and saves resources

Choose one route per assistant. Use a dedicated Docker network on the same host. Across hosts, two-way links prefer a shared WireGuard or Tailscale tunnel and can also use HTTPS. For search alone, install the adapter on the Prowlarr host. For downloads, connect to full Aleph and grant permission to save.

```mermaid
flowchart TB
    M("Hostower · Deploy and authorize") -.-> R("Standalone search adapter")
    M -.-> H("Multiple Hermes instances across hosts")
    U("User") --> H
    U --> A("Full Aleph")
    M -.-> A
    A -->|"Chat API"| H
    H -->|"Search only · MCP"| R
    H -->|"Scoped MCP"| A
    R -->|"Search"| P("Prowlarr")
    A -->|"Search"| P
    A -->|"Download to an allowed folder"| L("Lumibox")
    classDef lookup fill:#e6f6f1,stroke:#399985,color:#134e48
    classDef save fill:#eaf1ff,stroke:#5077bf,color:#1b417d
    class R,P lookup
    class A,L save
```

Each adapter supports up to 32 grants. Revoking one leaves other assistants’ searches running. All assistants share Prowlarr indexers, search history and the query quota. [Setup guide](docs/faq.en.md#standalone-search-adapter)

![Grant search access to Hermes assistants on different hosts with the standalone adapter](docs/images/screenshots/en/search-adapter.png)

## Quick start

On a Linux server with Docker and Docker Compose v2, run as root (or a user with sudo):

```bash
bash <(curl -fsSL https://raw.githubusercontent.com/tsienwan/hostower/main/install.sh)
```

To install a specific version, append its tag (for example `v0.53.11`):

```bash
bash <(curl -fsSL https://raw.githubusercontent.com/tsienwan/hostower/main/install.sh) v0.53.11
```

To install the host-mode image (it also manages the machine it runs on, and runs privileged), add `--host`:

```bash
bash <(curl -fsSL https://raw.githubusercontent.com/tsienwan/hostower/main/install.sh) --host
```

To reach it over HTTPS with a domain, pass the public address with `--url`. When it is `https://` plus a domain, the script also installs Caddy on the machine, reverse-proxies the domain to the panel and obtains a certificate, so you can open that address as soon as it finishes (the domain must already resolve to the machine, and ports 80 and 443 must be reachable). If another program such as Nginx already uses port 80 or 443, the script leaves it alone and tells you how to connect it; add `--no-proxy` to skip Caddy. The Caddy site is written the same way as sites added under **Sites** on the host’s **Network** tab, so you can change it there later:

```bash
bash <(curl -fsSL https://raw.githubusercontent.com/tsienwan/hostower/main/install.sh) --url https://hostower.example.com
```

The script installs into `/opt/hostower` (change it with `--dir`), downloads the compose file of the chosen release, starts the container, and prints the URL, the user name `admin` and the initial password. Running it again upgrades in place and keeps `data/`. It only listens on `127.0.0.1`; see [Deploy with Docker](#deploy-with-docker) for the SSH tunnel, HTTPS and backups.

Prefer to read a script before running it as root? Download it first:

```bash
curl -fsSLO https://raw.githubusercontent.com/tsienwan/hostower/main/install.sh
less install.sh
bash install.sh
```

## Deploy with Docker

Official images are published to GitHub Container Registry for linux/amd64 and linux/arm64:

| Image | Use |
| --- | --- |
| `ghcr.io/tsienwan/hostower:0.53.11` | Default image: non-root, read-only, no shell. Manages hosts over SSH (including the machine it runs on, added as an ordinary SSH host). Recommended. |
| `ghcr.io/tsienwan/hostower:0.53.11-host` | Host-mode image: also manages the machine it runs on as the built-in `local` host. Runs privileged — commands on that machine run as root. |

`0` and `latest` (or `0-host` and `latest-host`) always point to the newest release; pin an exact version such as `0.53.11` in production.

### 1. Start

```bash
mkdir -p ~/hostower && cd ~/hostower
curl -fsSLO https://raw.githubusercontent.com/tsienwan/hostower/main/deploy/compose.yaml
mkdir -p data config
sudo chown 65532:65532 data        # the default image runs as UID 65532 and must be able to write data/
docker compose up -d
```

For the host-mode image, use `compose.host.yaml` instead (it runs as root, so no `chown` is needed):

```bash
curl -fsSLO https://raw.githubusercontent.com/tsienwan/hostower/main/deploy/compose.host.yaml
mkdir -p data config
docker compose -f compose.host.yaml up -d
```

### 2. First sign-in

```bash
sudo cat data/initial-password
```

Sign in as `admin` with that password at <http://localhost:8693>. Then change the password and add a Passkey or authenticator under **Settings → Security**. The compose files only listen on `127.0.0.1`; on a remote server, open an SSH tunnel first and browse to the same address on your computer:

```bash
ssh -L 8693:127.0.0.1:8693 user@your-server
```

### 3. Serve it over HTTPS

Put Hostower behind a reverse proxy that terminates TLS. In `compose.yaml`, set `HOSTOWER_PUBLIC_URL` to the public address (for example `https://hostower.example.com`) and keep the `127.0.0.1` port mapping, then run `docker compose up -d` again. With Caddy, the whole site configuration is:

```
hostower.example.com {
    reverse_proxy 127.0.0.1:8693
}
```

### 4. Back up and update

- Back up the whole `data/` directory: it holds the database, the audit log and the master key. Keep the backup as safe as the server itself.
- **Settings → Automatic updates** updates Hostower in place after verifying the release signature. To change the image instead, edit the tag in the compose file and pull.
- If every sign-in method is lost, reset the owner's password, then read `data/initial-password` again.

```bash
docker compose pull && docker compose up -d
docker compose exec hostower /hostower auth reset-password   # writes a new password to data/initial-password
```

## Try it (development mode)

You need Go 1.26+ and Node 24+. Development mode never touches a real machine; it uses built-in simulated hosts.

```bash
cd web && npm ci && npm run build && cd ..
go run ./tools/buildagent            # optional: build the enhanced collector so it ships inside Hostower
go build -o bin/hostower ./cmd/hostower
./bin/hostower serve --dev
```

Open <http://localhost:8693> and enter the token printed in the startup log. Things to try:

- On the **Run** page, type `df -h` (runs automatically), `systemctl restart nginx` (needs approval) and `rm -rf /` (refused), and watch the risk preview change.
- Run a change against `group:prod`: the group contains a high-sensitivity host, so the run is forced to go one host at a time and you must type the number of hosts to confirm.
- Edit a file on a host's **Files** tab: this creates a pending request with a diff, and the old content is backed up before writing.
- Look at the hash chain on the **Audit** page, or run `hostower audit verify` offline.

The command line goes through the same kernel:

```bash
./bin/hostower classify 'curl -fsSL https://example.com/i.sh | sudo bash'   # → L3
./bin/hostower exec --dev --host web-1 'df -h'
./bin/hostower audit verify
```

## Connecting real hosts

1. The master key (used to encrypt credentials) **needs no setup**: on first start, `master_key` is generated in the data directory.
   It is not stored in the database, so someone with only the database file cannot decrypt credentials — but it sits in the same directory, so anyone with the whole data directory or its backup can.
   To keep it separately (recommended for public deployments), move the file out of the data directory and point `HOSTOWER_MASTER_KEY_FILE` at it;
   for a fresh deployment you can also generate one first with `./bin/hostower keygen > master_key`. **Never delete it**: without it, saved credentials cannot be decrypted.
2. On the managed host, create a dedicated account (root is not allowed) and set up its public key and sudo (see the [FAQ](docs/faq.en.md#connecting-hosts)). Then give its private key to the tower:
   ```bash
   ./bin/hostower secret set-ssh ssh/ops --user ops --key-file ./ops_ed25519
   ```
   You can also add it under **Credentials** in the UI.
3. Click **Add host** on the Overview page, or create a config directory **outside the repository** with an `inventory.yaml` (format in [examples/config](examples/config)):
   ```yaml
   apiVersion: hostower/v1
   kind: Inventory
   hosts:
     web-1:
       addr: 192.0.2.10
       credential: ref:ssh/ops     # a reference only, never the credential itself
       tags: [web, prod]
   ```
4. Run `HOSTOWER_CONFIG=/path/to/config ./bin/hostower serve`. The first start creates the owner `admin` (set `HOSTOWER_ADMIN_USER` before the first start to use another name, or rename it later under **Settings → Security**). The initial password is written to `initial-password` in the data directory (mode 0600, never logged; with Docker: `sudo cat data/initial-password`). After signing in, change the password and add a Passkey or authenticator. If every sign-in method is lost, run `hostower auth reset-password` on the server.

Host keys are trusted on first connection and pinned afterwards; a mismatch is refused.

For common problems and tips on connecting hosts, sudo, Docker and apps, see the [FAQ](docs/faq.en.md).

## Deployment

### Exposure

In order of preference:

1. **Local machine or private network only** (default): listens on `127.0.0.1:8693`.
2. **Behind a reverse proxy or tunnel that authenticates users**: `HOSTOWER_TLS=proxy`, `HOSTOWER_PUBLIC_URL=https://…`.
3. **The tower terminates TLS itself**: `HOSTOWER_TLS_CERT` / `HOSTOWER_TLS_KEY` (TLS 1.3 only).

Startup self-check: listening on a non-loopback address without TLS, or exposing development mode, makes the tower **refuse to start** rather than print a warning.

### Three ways to run it

- **Default image** ([deploy/compose.yaml](deploy/compose.yaml)): a single static binary, no shell in the image, non-root, read-only root filesystem.
  It cannot see the host machine; to manage that machine, create a dedicated account on it and add it as an ordinary SSH host. Best isolation.
- **Host-mode image** ([deploy/compose.host.yaml](deploy/compose.host.yaml), `docker build --target host`):
  includes a `local` host out of the box. The trade-off: the container must run privileged, and commands on the local host run as root on the host machine.
- **Run the binary directly** (example in [deploy/hostower.service](deploy/hostower.service)): also includes the `local` host;
  commands run as the account that runs Hostower, so use a dedicated account rather than root, and add it to the `docker` group to manage containers. Set `HOSTOWER_LOCAL=0` if you don't need it.

The trade-offs are explained in the [threat model](docs/threat-model.md) (Chinese).

### Updates

**Upgrading from v0.44.0?** Back up your data, stop the old instance and reuse its data volume. No export or import is needed. Never run both versions against the same data at once.

The prebuilt Linux panel and both official images statically link the official SQLite C implementation. The build pins and verifies the source, and SQLite updates with Hostower. For a pure Go build from source, set `CGO_ENABLED=0`.

**Settings** has an **Automatic updates** switch (off by default). When on, Hostower checks the releases page every few hours, downloads a new version, verifies its release signature and switches over in place.
You can leave it off and click **Check for updates** instead. All three deployment methods work the same way; containers and images stay as they are.
This only works for official releases; a self-built binary has no release key, so replace the binary or image yourself.

After an update, hard-refresh pages that are already open (`Ctrl+F5`) to load the new interface.

## Documentation

| Document | Contents |
| --- | --- |
| [docs/faq.en.md](docs/faq.en.md) | FAQ: connecting hosts, sudo, Docker, the enhanced collector, updates |
| [docs/design.md](docs/design.md) | Design (Chinese): architecture, security kernel, metric sampling, feature modules |
| [docs/threat-model.md](docs/threat-model.md) | Threat model (Chinese): trust boundaries, threats and mitigations, deployment trade-offs |
| [CHANGELOG.en.md](CHANGELOG.en.md) | Release history |
| [CONTRIBUTING.en.md](CONTRIBUTING.en.md) | Contributing: development setup, pre-commit checks, conventions |
| [AGENTS.md](AGENTS.md) | Project rules (Chinese): kernel invariants, compatibility, repository hygiene, i18n, versioning — for people and AI coding assistants alike |
| [SECURITY.en.md](SECURITY.en.md) | How to report security issues privately |

## Project layout

```
cmd/hostower/         main program and CLI (serve, classify, exec, audit verify…)
cmd/hostower-agent/   the optional enhanced collector
internal/kernel/      security kernel: classification (risk/), approval, execution, audit (audit/)
internal/gateway/     HTTP API, authentication, WebSocket
internal/executor/    executors: SSH, local, simulated hosts for development
internal/…            metrics, apps, notifications, speed test, credentials, storage and more
web/                  front end (React + TypeScript + Vite), embedded into the binary
tools/                developer tools: repository hygiene, i18n check, collector build, release signing
deploy/               deployment examples (Compose, systemd)
examples/config/      sample config directory (inventory, Snippets, rule packs)
docs/                 documentation
install.sh            one-line installer (see Quick start)
```

## Development

```bash
go test ./...                 # kernel, classification table, audit chain, modules
go run ./tools/hygiene        # repository hygiene: secrets, non-reserved IPs, non-example domains, files that must not be committed
go run ./tools/i18n           # missing translations
cd web && npm run dev         # front end with hot reload; start the tower with HOSTOWER_PUBLIC_URL=http://localhost:5173
```

Enable the pre-commit checks:

```bash
git config core.hooksPath .githooks
```

Change the [test table](internal/kernel/risk/testdata/table.txt) before changing a classification rule. The full rules are in [AGENTS.md](AGENTS.md); the contribution workflow is in [CONTRIBUTING.en.md](CONTRIBUTING.en.md).

### Working with AI coding assistants

The project rules live in one place, [AGENTS.md](AGENTS.md), and all three tools below read it:

| Tool | How it reads the rules |
| --- | --- |
| OpenAI Codex | Reads `AGENTS.md` directly |
| DeepSeek Harness (dsh) | Reads `AGENTS.md` directly (it also reads `CLAUDE.md`) |
| Claude Code | Reads `CLAUDE.md`, which pulls in the same rules with `@AGENTS.md` |

Put personal local additions in `AGENTS.local.md`, `CLAUDE.local.md` or `AGENTS.override.md`; they are listed in `.gitignore` and never enter the repository.

## Repository hygiene

The repository holds only code, generic examples and documentation. Real inventories, credentials and deployment records live outside it.

- Examples use reserved values only: `192.0.2.0/24`, `198.51.100.0/24`, `203.0.113.0/24`, `example.com`, and role names such as `web-1`.
- `.gitignore` already excludes `/config/`, `/data/`, keys, database files and build output.
- The pre-commit hook and CI both run `tools/hygiene` and `tools/i18n`.

## Known limitations

- The API is plain HTTP/JSON under `/api/v1` with no stability promise yet, and there are no API tokens.
- Hostower collects and stores its own metrics; it does not integrate with Prometheus or other external monitoring.
- The server emits Chinese source strings only (the audit log is append-only, so stored text cannot be rewritten); the UI translates them for display. Command-line output is in Chinese.
- Certificates in the panel settings are file paths; they are not issued or renewed automatically.
- The Passkey flow has not yet been verified end to end with a real authenticator.

## License

[AGPL-3.0-only](LICENSE). Rules for using the project name and logo are in [TRADEMARKS.en.md](TRADEMARKS.en.md).
