# Changelog

[简体中文](CHANGELOG.md) | **English**

Versions follow [Semantic Versioning](https://semver.org/). Each release groups the changes users will notice; the newest release is at the top.

## v0.53.12 — 2027-01-01

- **Aleph remote browser.** Fixed a problem that prevented code entry when Douyin opened an SMS dialog inside its two-column sign-in page. You still click Verify yourself.
- **Existing installations.** After upgrading Hostower, update Aleph under **Apps → Installed**. This updates the remote browser if enabled and keeps its profile volume. The catalog now includes Aleph and its standalone search adapter at 0.35.13.

## v0.53.11 — 2026-12-31

- **Aleph remote browser.** Fixed a problem that prevented typing an SMS code when Douyin split the verification dialog into several components. You still choose when to verify on Douyin.
- **Existing installations.** After upgrading Hostower, update Aleph under **Apps → Installed**. This updates the remote browser if enabled and keeps its profile volume. The catalog now includes Aleph and its standalone search adapter at 0.35.12.

## v0.53.10 — 2026-12-31

- **Aleph remote browser.** You can now fill in both fields on Douyin’s password sign-in page. Your device encrypts the password for the verified form in the remote browser. You still choose when to sign in. Open Aleph over HTTPS and use only a server you trust.
- **Existing installations.** After upgrading Hostower, update Aleph under **Apps → Installed**. If enabled, the remote browser updates with Aleph and keeps its profile volume. The app catalog now includes Aleph and the standalone search adapter at 0.35.11.

## v0.53.9 — 2026-12-30

- **Aleph remote browser.** If Douyin opens the password tab, tap the phone field to enter your number on your device. Choose **Switch and fill** to switch to SMS sign-in and fill in the number. You still request the code and sign in yourself.
- **Existing installations.** Upgrade Hostower, then update Aleph in **Apps → Installed**. An enabled remote browser updates with Aleph and keeps its profile volume. The catalog now includes Aleph 0.35.10 and its matching standalone search adapter.

## v0.53.8 — 2026-12-30

- **Aleph remote browser.** After scanning a Douyin QR code, tapping the SMS field can now open a local code entry box even when the platform draws the field label separately. The browser verifies the visible field and masked recipient again before filling in the code.
- **Existing installations.** Upgrade Hostower, then update Aleph in **Apps → Installed**. If you enabled the remote browser, it updates with Aleph and keeps the existing browser profile volume. The catalog now includes Aleph 0.35.9 and its matching standalone search adapter.

## v0.53.7 — 2026-12-30

- **Aleph remote browser.** Fixed an issue where tapping the Douyin SMS code field after a QR scan only refreshed the preview. The remote browser now recognizes full-screen and nested verification panels and checks the field and masked recipient again before entering a code.
- **Existing installations.** Upgrade Hostower, then update Aleph under Apps → Installed. If enabled, the remote browser updates with Aleph and keeps the existing browser profile volume. The catalog now includes Aleph and its standalone search adapter at 0.35.8.

## v0.53.6 — 2026-12-30

- **Aleph remote browser.** If Douyin requests additional verification after a scan, you can enlarge the central QR code or fill in a recognized SMS field. Aleph checks the account name on the creator homepage when connecting.
- **Existing installations.** Upgrade Hostower, then update Aleph under Apps → Installed. This also updates the remote browser when enabled and reuses the existing browser profile volume. The catalog now ships Aleph and its standalone search adapter at 0.35.7.

## v0.53.5 — 2026-12-30

- **Douyin QR sign-in.** The Aleph remote browser shows the verification window that may appear after scanning. Once you complete verification, Aleph automatically checks the creator account for you to review and link.
- **Existing installations.** After upgrading Hostower, update Aleph under Apps → Installed. This also updates the remote browser when enabled and reuses its profile volume. The catalog now ships Aleph and the standalone search adapter at 0.35.6.

## v0.53.4 — 2026-12-30

- **Aleph remote browser.** The “Enable VPS browser” switch is now called “Enable remote browser” in the installer and app settings. Your choice stays in effect. Scroll or search for calling codes on Xiaohongshu and Douyin, and switch between enlarged views of the Douyin QR code and SMS form.
- **Existing installations.** After upgrading Hostower, update Aleph under Apps → Installed. This also updates the remote browser if enabled and keeps its profiles. The catalog now ships Aleph and the standalone search adapter at 0.35.4.

## v0.53.3 — 2026-12-30

- **Xiaohongshu SMS sign-in.** Use your phone or computer keyboard to fill in the phone number and SMS code in Aleph’s VPS browser. You still control sending the code and signing in. The enlarged sign-in panel uses a lossless image at twice the resolution when available.
- **Existing installations.** After upgrading Hostower, update Aleph under Apps → Installed to update the enabled VPS browser and keep its profiles. The catalog now ships Aleph and the standalone search adapter at 0.35.3.

## v0.53.2 — 2026-12-30

- **Aleph VPS browser.** Each browser process uses a private virtual display to fix a stalled preview when switching from SMS to QR sign-in on Xiaohongshu. Aleph enlarges the sign-in form on phones and offers to reopen the page if the platform reports an error.
- **Existing installations.** After upgrading Hostower, update Aleph under Apps → Installed. This also updates the browser if enabled and keeps its profile volume. The catalog now ships Aleph and the standalone search adapter at 0.35.2.

## v0.53.1 — 2026-12-29

- **Aleph QR sign-in.** The updated VPS browser keeps the Xiaohongshu sign-in screen open when you switch from phone sign-in to a QR code. After upgrading Hostower, update the Aleph instance under Apps → Installed. This also updates the browser if enabled, keeping the existing profile volume.
- **App catalog.** Aleph and the standalone search adapter now use 0.35.1.

## v0.53.0 — 2026-12-29

- **VPS browser for Aleph.** Turn on **Enable VPS browser** during installation or when editing an existing instance. Hostower sets up a dedicated Chromium service and checks it without opening another port. For an existing instance, it checks the browser before switching over and attempts to restore the previous configuration if the change fails. Turning the browser off preserves sign-in data.
- **App catalog.** Aleph and its standalone search adapter now use 0.35.0. The Hermes setup form and guide explain how to use its built-in browser and check tool permissions.

## v0.52.1 — 2026-12-27

- **App versions.** The installed apps list, container page and update dialog use the same image versions when Hostower can verify them. Manifest-only updates explicitly show the revision. Automatic updates to upstream tags recheck the target tag before submitting it for approval.
- **App catalog.** Aleph and the standalone search adapter now use 0.25.1.

## v0.52.0 — 2026-12-27

- **Allow L2 updates per app instance.** Under **Apps → Installed**, turn on automatic update requests and execution. The owner can then verify their identity to allow L2 updates for a specific app instance on one host. This permission is off by default. Each L3 request still needs individual approval.
- **Approve automatic updates in batches.** The owner can review and approve up to 50 pending automatic update requests at once. If the selection includes L2, enter the host name or host count and verify once. Each request keeps its own result.
- **App catalog.** Aleph and the standalone search adapter now use 0.25.0. Aleph subscriptions can reuse a corrected title, year and folder format for new episodes. The standalone adapter remains search-only.

## v0.51.1 — 2026-12-27

- **Review downloads in Aleph chats.** Assistants can return search results to the chat that requested them. Select a verified match to review its destination and confirm before downloading. Delegated searches use the receiving assistant’s permissions. With search-only access, expired results or an unverifiable source, you can search again from the reply table.
- **App catalog.** Aleph and the standalone search adapter now use 0.24.0. The adapter remains search-only. For existing pairings, update the Hermes Docker template to `1.1.1-6` to keep the binding and grants. For standalone deployments, update the entire `aleph-link` plugin to `1.2.1`. If you installed the resource skill manually, update it to `1.0.1` in Aleph’s skill library.

## v0.51.0 — 2026-12-27

- **App catalog.** Aleph and the standalone search adapter now use 0.22.0. Update Aleph and its Hermes plugin before enabling proactive messages on a direct connection.
- **Hermes can follow up.** Open **Proactive messages** in an Aleph chat to choose topics, a check interval, a daily limit and quiet hours for each assistant. This is off by default. The assistant decides whether to reach out and waits for your reply before sending another message. Checks may use model quota.
- **Direct connections and chat tokens.** For direct connections, update the Hermes Docker template to `1.1.1-5` or, for a standalone deployment, the entire `aleph-link` plugin to `1.2.0`. With a Hostower chat token, proactive messages appear in the original one-to-one chat. This requires a managed Hermes container on a host that allows unattended L1 actions. High-sensitivity hosts are excluded.
- **Fewer duplicate update prompts.** When the catalog catches up to an upstream tag you already installed, Hostower compares the Compose configuration and the image each container uses. If the deployment matches, it skips the redundant prompt and automatic update. Separate template revisions still appear when needed.

## v0.50.2 — 2026-12-27

- **App catalog.** Aleph and its standalone search adapter now use 0.21.1. Aleph can log transactions from Apple Shortcuts, start downloads from chat tables and switch between four companions. Handle pending download and ledger confirmations before updating Aleph, as they expire on restart.
- OpenClaw CLI and Docker now use 2026.12.21. DeepSeek Harness moves to 0.3.0-rc.5 and remains a preview.

## v0.50.1 — 2026-12-26

- **Scroll through long menus.** In **Apps → Installed**, the menu opens on the side with enough room when possible. Scroll inside it to reach the remaining actions. Wide tables omit menu entries for update, start, stop and restart when the row already has those buttons.
- **Aligned update notices.** The icon, update count and action button on the Installed tab are vertically centered. Upgrade notes appear on a separate line.
- **Compare results in chat.** When an assistant summarizes multiple Aleph search results, including results from a teammate, Hostower asks it to use a table by default. Chat tables use a neutral gray header and alternating row shades on phones and desktops. Wide tables scroll horizontally within the reply, leaving more room for file names.
- **App catalog.** Aleph and its standalone search adapter use version 0.20.2. Existing Hermes links and assistant grants carry over.

## v0.50.0 — 2026-12-26

### Confirm downloads in Aleph chats

- Save requests appear in the chat that started them when Aleph can verify their origin. A Hermes assistant handling a delegated request uses its own grant. Aleph requires owner confirmation for delegated saves with a routing code. In confirmation mode, choose a folder, confirm or decline in the chat or in Downloads. Requests without a verified origin remain in Downloads.
- Open Settings → Skill library in Aleph to install, update or remove Find and save resources for a specific Hermes instance and assistant. The skill has its own version and grants no permissions. Manual installations survive disconnection. Reconnecting respects explicit removals and leaves edited files intact.
- On versions of Hermes that support prompt refresh, agents pick up changes to their instructions on the next turn. Existing chats and history stay intact. Save again if the refresh fails.
- The app catalog now includes Aleph and the standalone search adapter 0.20.0. Update the Hermes container template to 1.1.1-4 to keep existing links and grants. For standalone Hermes, update the entire aleph-link plugin directory and restart the gateway. Plugin 1.1.0 includes resource skill 1.0.0.

## v0.49.0 — 2026-12-26

### Verify once when linking Aleph and Hermes

- Linking and unlinking now require L3 approval. Submitting a request leaves both containers running. The owner reviews the steps on the request page, types the confirmation and verifies once with a passkey or an authenticator code. Hostower recreates the containers only after approval.
- Aleph can show Hostower avatars in the direct Hermes assistant picker when the instances are linked and Aleph has a Hostower chat token. Hostower checks that Hermes is online and both link records agree. Aleph matches the exact instance and assistant. Permissions stay the same.
- Updated Aleph and the standalone search adapter to 0.19.0 in the app catalog. Existing links remain valid with Hermes Docker template 1.1.1-3.

## v0.48.0 — 2026-12-26

### Link Aleph and Hermes from either instance

- Update to Aleph v0.18.0 and Hermes Docker template 1.1.1-3. In **Apps → Installed**, select **Link Hermes** or **Link Aleph**. Find the other instance by host name, alias or container name, check the key reference and approve one plan to set up chat and the return connection for resource access. Wait for active replies to finish before approval because Hostower recreates both containers.
- Containers on the same host use a dedicated Docker network without a domain name. Across hosts, Hostower looks for a shared WireGuard or Tailscale tunnel and can also use an HTTPS reverse proxy. A manually entered Hermes address and key must match the connection saved in Aleph.
- Links identify each instance by host and name and survive updates and container recreation. Grant search and save permissions separately for each assistant in Aleph. Before changing instances, revoke those grants in Aleph and unlink from either side. Existing manual HTTPS settings remain available.

## v0.47.0 — 2026-12-26

### Connect Hermes assistants from Aleph

- Set a trusted Aleph HTTPS address in Hermes (Docker) and approve the settings once. In Aleph v0.17.0, connect directly to that Hermes API to give an assistant access, rotate its key or disconnect without opening Hostower again. Upgrades leave this option off.
- Each connection checks the instance, assistant, address and grant. Manual configurations are preserved. Retry interrupted setup or key rotation from the same Aleph instance. Cancelling the change restores the previous grant. Hostower pairing and private networks remain available. Changing the hourly save limit alone no longer requires pairing again.
- Updated the catalog to Aleph and standalone search adapter 0.17.0 and Hermes Docker template 1.1.1-2. Grant checks now support up to 20 saves per hour.

## v0.46.0 — 2026-12-25

### Pair Hermes assistants from Aleph

- In Aleph v0.15.0 or later, open Download search to select a default Hermes assistant or a named profile by host and Docker instance. You can also create a bot on the selected instance. Assistants with the same name have separate grants. Manual setup remains available for older Aleph versions.
- Check the Aleph address, assistant and permissions in the Hostower pop-up. Once the owner confirms, Aleph sends a dedicated key without a copy-and-paste step. The owner must still approve the connection request. The chat token cannot approve it.
- On the same host, Hostower uses a private network when it finds a matching Aleph instance. Across hosts, Hermes needs HTTPS access to the Aleph site that initiated pairing. If pairing stops partway through, check the request before trying again.

### App catalog

- Updated Aleph and the Aleph component of the standalone search adapter to 0.15.0. The adapter still supports search only.
- The standalone search adapter and LiteLLM icons now have white backgrounds for better visibility in dark mode.

## v0.45.0 — 2026-12-25

### Standalone search for Hermes

- **Search Prowlarr without a full Aleph installation.** Install the standalone search adapter on the Prowlarr host, then choose a host, Hermes container and assistant. Local connections need no domain. For remote hosts, configure an HTTPS reverse proxy that preserves `/agent-resources`.
- **Manage up to 32 grants per adapter.** Add or revoke individual grants without interrupting other assistants’ searches. You can revoke access even when Prowlarr is offline. Assistants share the indexers, search history and query quota.
- **Choose who can save files.** The standalone adapter only supports search. It keeps indexer credentials and download links out of replies. To save to Lumibox, disconnect the assistant from the adapter and search again through full Aleph. Its grant controls the destination folder and whether each download requires confirmation.

### App catalog and upgrades

- Checked all 31 catalog entries. The existing 30 are current on their respective release channels. The new adapter runs Aleph 0.14.0 in search-only mode alongside a relay using the same Hostower image version as the panel.
- Installations and updates now check the supported Node.js versions for OpenClaw and DeepSeek Harness and the minimum npm version for Bitwarden CLI. If needed, Hostower installs a checksum-verified copy of Node.js 24.24.0 in the user’s home directory and leaves the system installation unchanged.
- Upgrades from v0.44.0 reuse the data volume and existing Aleph connections. The adapter is optional. Existing assistants keep their current connections.

## v0.44.0 — 2026-12-25

### Multiple instances and hosts

- **Share Prowlarr across up to 16 Aleph instances.** Search by host name, alias or container name during installation or in **Edit settings**. Each local Aleph keeps its own network. Across hosts, use a common WireGuard or Tailscale tunnel, or bind Prowlarr to loopback behind an HTTPS reverse proxy.
- **Assign access per assistant.** Under **Apps → Installed**, open Prowlarr’s **Resource connections**. Select Aleph first, then Hermes. From Hermes, you can also search other hosts for Aleph or enter an HTTPS URL ending in `/agent-resources`. Issue a separate grant for each assistant. Switching targets clears the selected key and preview.
- **Manage memory by person.** In Hindsight’s **Memory** view, find Hermes instances by host and connect them one at a time. Hostower checks for a shared tunnel across hosts. One person’s instances share memories and a key, with individual recall limits. Give different people separate identities, Hermes instances and data volumes.

### Connections and recovery

- Save and test the Prowlarr URL and API key in each Aleph instance. Everyone using the same Prowlarr shares its indexers, key and search history. After removing a remote entry, disconnect it in Aleph too. Give Hermes only the assistant key issued by Aleph. Revoke that grant in Aleph.
- Prowlarr installation, configuration and restore operations check for concurrent changes and network ownership. Stopped instances retain their links. If a backup’s links differ from the current settings, restore data only. Before migrating Prowlarr, remove links and clear the proxy URL, then select the instances again on the destination host. The catalog template moves to 3.2.1-2 with Prowlarr itself still at 3.2.1. The host needs `flock`.
- When you keep the original data volumes and rebuild containers through the panel, Hostower checks identity before restoring local connections. Disconnecting one Hermes leaves the others connected. Cloned assistants no longer inherit manually configured Aleph tools or grants. If an offline rebuild leaves the memory plugin without its dependencies, reconnect after network access returns.

### Deployment and upgrades

- The prebuilt Linux panel and both official images statically link the official SQLite 3.55.0 C implementation. The build pins and verifies the source. SQLite updates with Hostower. Run `hostower version` to check the engine and version. Pure Go builds remain available with `CGO_ENABLED=0`.
- To upgrade from v0.43.0, back up your data, stop the old instance and reuse the same data volume. No export or import is needed. Never run both versions against the same data at once. Fixed a problem opening databases and snapshots when the data directory name contains `?`, `#` or `%`.
- When installing an npm command-line tool, Hostower downloads Node.js only if the host lacks a compatible version. The download moves from 24.22.3 to 24.24.0 in the same LTS series. Existing instances keep their settings.
- Updated the SFTP client dependency to v1.13.13, which includes an upstream security fix.

## v0.43.0 — 2026-12-25

### New

- **Give one Hermes assistant access to Aleph resources.** Issue a separate grant in a compatible Aleph instance. Under **Apps → Installed**, open the Hermes container’s menu and choose **Connect Aleph resources**. Select the default assistant or a profile and match the grant’s permissions with **Search only**, **Confirm first** or **Save automatically**. For Prowlarr search alone, enter the standalone read-only adapter’s HTTPS URL.
- **Verify permissions and test the connection.** Select an installed Aleph instance on the same host or use HTTPS across hosts. After approval, Hostower checks the grant, tool list and assistant readiness, then tests the assistant’s configuration. The test cannot identify the grant used by an existing session. Revoke the old grant when rotating keys and try a search in a new chat.

### Improvements

- Named profiles reload individually. Changing the default assistant restarts the entire instance. Hostower stops the operation if Hermes is busy or its idle status is unknown. New assistants keep custom tools without inheriting the default assistant’s Aleph grant.
- If setup fails, Hostower attempts to restore the previous configuration. After an interruption, use **Recover interrupted setup** to clear unfinished connections. Hostower rejoins the private network during same-host upgrades and removes it on disconnect or uninstall.
- The catalog now includes Aleph 0.14.0 and Lumibox 0.7.0. If the connection drops after a download request, Aleph checks its receipt with Lumibox to avoid submitting the same request twice.

## v0.42.0

### New

- **Give Hermes long-term memory.** Install Hindsight from the catalog, open Memory under Installed, add a person and connect a Docker instance of Hermes. Each person has separate memories and can connect several Hermes instances with different recall limits. The panel shows counts, the last memory time and connection status without displaying the contents. Rotate keys, disconnect Hermes, retry processing or clear just one person's memories. Removing a person and adding them back preserves their memories.
- **Download with qBittorrent in Lumibox.** Choose a Lumibox instance on the same host during installation. The two apps share only the offline download folder. Follow the setup guide to enable qBittorrent in Lumibox. Torrents and magnet links download to the host first, then transfer to the selected cloud drive. This integration requires Docker 26 or later and Docker Compose 2.26 or later.

### Improvements and fixes

- Stopping a containerized assistant also stops its running commands. Cleanup also runs when the request times out, all execution is paused or the panel restarts. Completed actions stay in effect. With OpenSSH older than 7.9, stopping may take until the next output arrives.
- Hindsight migrations carry over people and connections. After a restore or migration, the panel points out any keys to repair or Hermes instances to reconnect. Protect backups because they contain keys. Use WireGuard or Tailscale for connections between hosts.
- Backups and migrations skip volumes owned by other apps. Before uninstalling an app with its data, Hostower checks for other containers still using its volumes. It also checks the target instance, directory and Docker versions before linking apps and explains any problems.
- Hostower rejects secrets that Compose cannot safely store before writing the environment file and keeps passwords out of error output. Image update checks filter out mistagged versions. Esc closes only the topmost dialog.
- The catalog now includes Aleph 0.13.0, Lumibox 0.6.0, Hermes 1.1.1, OpenClaw 2026.12.20, LiteLLM 1.115.1, n8n 3.7.6, Ollama 0.40.26 and qBittorrent 5.3.2. Both host and Docker editions of Hermes and OpenClaw have been updated.

## v0.41.1

v0.41.0 was never released: its changes are all in this version.

### New

- **Backup models**: when the default model hits a rate limit, runs out of quota, fails or can't be reached, Hermes tries your backups in order. A line under the reply says why it switched and which model answered. You can set up to 3: Hermes has its own list, and each bot can use the same as Hermes, choose its own or have no backup. Set a bot's on its edit page, and Hermes's under “Apps → Installed”, in “More actions → Configure API key and model”.
- **Host aliases**: click “Alias” next to the title on a host's page to give the host a display name. Notifications, the Telegram bot, metrics and Aleph show the alias, or the original name if there is none. Approvals, commands and the audit log in the panel always use the original name, with the alias in small text after it. Notifications about pending approvals say “alias (original name)”.
- Connected apps, such as Aleph v0.12.0, can edit a bot's name, avatar, description, instructions, default model and backup models. As with creating a bot, each change is risk-rated and audited. Whether it waits for your approval depends on the mode you set for that app, or the host's mode if you set none. Apps can't delete bots or change the main agent.

### Improved

- “Settings → Security → Assistant approval modes” has a new layout: one row per assistant with its default and the mode in effect on each host, and one click to change them. Anything that would end up at “Full access” asks you to confirm first, and changes made in another window show up here.
- See what you're approving first: a request's page now shows its intent above the approve button, and the approvals list shows it in full.
- When a change to a bot is waiting for approval, its edit page says why you can't edit it and has a button to go and approve it.
- On phones: OS and kernel names on a host's page and the Deny button in English, German and French are no longer cut off, “Host approval modes” is readable, and the model list is easier to tap.
- “Instructions” on a bot's edit page was mislabeled as “Edit” in English, French and German. Fixed.
- App catalog: Lumibox 0.5.0, Aleph 0.12.0, Claude Code 2.1.358, OpenClaw 2026.12.19 and Antigravity CLI 1.6.4.

## v0.40.0

### New

- **A bot can be the main agent**: one name, one description, one set of instructions, and it assigns the tasks too. You can change any of it later. While there is no main agent, “Make it the main agent” is on by default when you create a bot, so your first bot becomes the main agent. To pick another, open “Agents → Team”, click “Main agent” at the top right and verify once. The switch happens only after the new one is connected; if you don’t approve it or it can’t connect, the current one keeps working. Requires Hermes Agent v1.1.0.
- “Make it the main agent” in Aleph opens the panel with that bot already selected. From Aleph v0.11.0 on, both show the same main agent.

### Improved

- Once you have created bots, a Hermes you’ve never chatted with no longer takes up a row in the chat list. You can still find it by searching for its name.
- The main agent is no longer on other bots’ list of teammates, so tasks can’t go around in circles. Scheduled work saved earlier may still list it; editing that work once updates the list, and asks you to verify as usual.
- If you make the container version of Hermes itself the main agent, restart it once afterwards so it can assign tasks. The page and the FAQ now say so.
- When the main agent doesn’t see the tools for assigning tasks right away, it looks for them first instead of saying it can’t.
- Lumibox in the app catalog is now 0.4.5.

## v0.39.1

### Improved

- Pages no longer draw one thing and then change it once the data arrives. Opening the panel used to say "No hosts yet", "All good" or "0 waiting" for a moment and then correct itself, and cards and buttons were inserted one after another, pushing the rest of the page down. The overview, approvals, activity, credentials, containers, apps, host details, speed test and settings pages now appear complete, and returning to a page shows what you last saw while it refreshes.
- "Team" is now a single list. The bots you created and the assistants installed on your hosts used to be in two cards that looked and worked the same; now the main agent comes first, then the bots, then the assistants, and "New bot" and "Main agent" are at the top.
- Assistants are shown with their official logos without a colored plate behind them, the same as in Aleph.
- When the panel has just been opened, the connection status says "Connecting…" instead of "Reconnecting…".
- The app catalog installs Lumibox 0.4.4.

### Fixed

- Switching hosts quickly on the Containers page could leave the previous host's containers under the new host's name if its answer arrived late, so "Stop" or "Delete" would have been requested for the wrong host. Late answers are now ignored.
- The main agent's avatar no longer jumps from large to small when you open the Assistant page.
- On the live map, the running tasks at the top now move to the next line together when they don't fit. Before, one stayed in the top right corner while the other dropped to the left. Long task names wrap to two lines instead of being cut off after one.

## v0.39.0

### Added

- **Bots**: create several bots in one containerized Hermes Agent. You decide each one's name, look, personality and duties, and each has its own instructions, memory and chats. Talk to them one by one or let the main agent assign them tasks, and delete the ones you no longer need. Choose "New bot" under "Assistant → Team"; the panel doesn't come with any bots of its own.
- Bots in the same Hermes know about each other. When something belongs to a teammate, a bot asks that teammate by itself and tells you the result; the line above the reply says who it asked.
- Give a bot **scheduled work**: write down what to do and when, and the result arrives in the chat like any other message. You verify your identity when saving, and again whenever you change it.
- **Group chats**: put several assistants in one group. Everyone answers what you say; mention someone with `@` and only they answer. Groups can have a name.
- Search inside a chat, or search all your chats. "Library" collects the images and documents each assistant has given you, with the date and time.
- Automatic app updates can back up the data first and remove the old image afterwards. Both are off by default; turn them on in the auto-update card under "Apps → Installed". If the backup fails, the app isn't updated.
- Apps connected to your chats (Aleph v0.10.0 and later) can also rename chats and groups and create bots. Whether you have to approve a new bot depends on the mode you set for that app under "Assistant approval modes". Editing and deleting bots is only possible in the panel.

### Security

- Someone deliberately entering wrong passwords on the sign-in page can no longer stop you from approving L2 requests or opening terminals while you are signed in, or from signing in on a network you have signed in from before.
- A flood of simultaneous sign-in attempts no longer makes the panel's memory use balloon. If it is too busy it asks you to try again in a few seconds, and a slot is kept free for networks you have signed in from before; guessing many one-time codes at once still counts as five tries at most. Sign-in attempts over IPv6 are rate-limited per /64 network, so switching addresses no longer helps an attacker.
- Connections that never finish sending their request are closed after 30 seconds without data; slow uploads of large files are unaffected.
- When a reverse proxy adds the client address as a separate header line (as HAProxy does), a forged address can no longer be used to get around sign-in rate limits. nginx and Caddy were never affected.

### Improved

- "Agent collaboration" is now called "Assistant", and chats are listed by who you talk to: one row per assistant. Open it to continue where you left off, or start a new topic for something else.
- **Read-only queries from AI assistants are no longer written to the audit log by default** (listing hosts, reading metrics, checking a request's status), so an app that asks every minute doesn't bury the important entries. You can turn them on under "Settings → Audit". Submitting, canceling, assigning tasks and calls without permission are always recorded.
- The main agent can't be removed by accident: you can replace it with another assistant but not clear it, and its card and app can't be deleted until you do. Its avatar wears a crown.
- A new look: buttons, pop-ups, the terminal toolbar and the sign-in page are clear glass, and the phone's bottom bar is a floating capsule. Grays are neutral, and date and time pickers and hover tips have their own style.
- **App catalog brought up to date**: Aleph 0.10.0, Lumibox 0.4.3, Hermes Agent 1.1.0, Claude Code 2.1.357, Codex 0.180.0, Antigravity CLI 1.6.3, OpenClaw 2026.12.18, 3X-UI 3.13.0, LiteLLM 1.115.0 and n8n 3.7.5. Read the note on the install page before upgrading 3X-UI. Antigravity CLI no longer publishes builds for Alpine (musl), so new versions can't be installed there. From 1.1.0, Hermes Agent can no longer install skills from skills.sh or ClawHub; skills you already have keep working but get no more updates.
- When Codex may edit files, commands that leave its sandbox are always refused. Since 0.180.0 Codex lets another AI approve them by default; the panel turns that off, and a command of your own that turns it on needs L2 approval.
- Long chats open faster: the latest 20 messages are shown first, and "N earlier messages" loads more without moving what you are reading. Find and search results still reach the oldest messages. An open chat also no longer re-renders every few seconds, so phones stay cooler.
- The panel uses less mobile data: large API responses are compressed (the app catalog drops from 125 KB to 43 KB). New tokens, keys, initial passwords and host file contents are not compressed.
- When installing Lumibox from the catalog or changing its settings, you can enter the reverse proxy's address (`LUMIBOX_TRUSTED_PROXIES`). If your Lumibox sits behind a reverse proxy, add it under "Edit settings" after upgrading.
- With a large audit log, opening the overview or the audit page no longer slows down other pages, and the library opens faster when you have many chats.
- The overview uses less power: usage bars jump straight to the new value, and pages stop polling in the background and refresh as soon as you return.

### Fixed

- `hermes` commands with options such as `-m` or `--provider` before the subcommand were rated too low. They are now rated by the actual subcommand.
- The Hermes Agent install notes are now translated in every language.
- More commands that delete Hermes memories, chats or checkpoints now need L2 approval. So do commands that send its bots or logs elsewhere, and commands run directly on a host that loosen its approvals or create its scheduled jobs. Scripts run through `docker exec` are rated by what they contain.
- In a narrow window, the right side of the collaboration map is no longer cut off.
- Text you type right after sending the first message of a new topic is no longer lost, and the "failed to send" notice no longer covers the send button.
- An old audit entry that can't be read no longer makes upgrading, opening the audit page or verification fail; it is shown as it is.
- While you are scrolled back in a chat, a new message from scheduled work or another app no longer jumps the page to the bottom.

## v0.38.0

### Added

- See how an assistant got to its answer. Above each reply in a chat there is now a "Thinking · Tool calls" line, collapsed by default. Open it to see the thinking, what the assistant said along the way and every tool it used, in order; open a tool for its parameters and result. While the assistant is running, that line says what it is doing. How much you see depends on the assistant: Claude Code and Codex give a summary of their thinking, Hermes Agent's thinking appears once it has finished, Antigravity shows only tools, and OpenClaw only tool names.
- Let another app of yours, such as Aleph v0.8.0, join your "Agent collaboration" chats, so you can read them and carry on from either side. Issue a token under "Settings → Security → Chat access" and enter it in that app. The app can't approve requests, open terminals or change settings. Messages sent from it count as started by an AI and are rated and approved as usual; you can set a mode just for it under "Assistant approval modes".

### Improved

- The chat's input box and model menu have a new, more compact layout on desktop and phone.
- On a request's page, assistant tasks now show the steps and the reply, with the raw output one click away. Exit codes are no longer shown there; the audit log still has them.
- When a command's output exceeds the limit, its beginning and end are kept. Before, only the beginning was kept and the final result was lost.
- Claude Code commands that carry temporary settings (`--settings`) now need L2 approval, because such settings can loosen the assistant's permissions. Using them only to show thinking summaries is exempt.

### Fixed

- Providers that aren't signed in to Hermes Agent no longer appear among the models you can pick. Before, signing in to Google alone also listed GPT, Claude and other models that couldn't be used.

## v0.37.0

### Added

- Pick a model and a thinking effort in "Agent collaboration" chats. The choice applies only to the following messages in that chat and doesn't change the assistant's own settings.
- What you can pick comes from the assistant itself, so you no longer end up with a model it can't use. Models are grouped by provider, showing whether it is connected with an API key or a subscription sign-in, or whether that sign-in has expired; each model shows the levels it supports. The list is read the first time you open it (a read-only query, approved and audited as usual), again after half a day or a configuration change, and whenever you refresh it. Claude Code can't list its models, so you see the ones Anthropic offers now; if your plan doesn't include one, you get an error after sending.
- Images an assistant mentions in its reply show up right in the chat. PDF, Word, Excel, PowerPoint, CSV and Markdown files open with a click and can be downloaded. Files can be up to 20 MB, every read is audited, and private keys and credential files still can't be read.

### Improved

- The chat page is now a fixed chat window: only the conversation scrolls, while the chat list, title and input box stay in place. Chats, the live map and the agent team have their own tabs.
- The Anthropic model presets now list the latest generation.

### Fixed

- Text in buttons and tabs sat slightly too low; it now lines up with the icons. "More" in the phone's bottom bar is no longer larger than its neighbors.
- On the collaboration map, the text for hosts without an assistant no longer overlaps the load bars.

## v0.36.0

### Added

- The web UI of Hermes Agent (Docker) can have its own sign-in password: set it at install time, or add it later under "Installed → Edit settings". Once it is set, connecting another app (such as Aleph) to Hermes no longer changes your sign-in password along with the API key. If you don't set one, you sign in with the API key as before; instances you already have need no change.
- When you connect another app to Hermes and its web UI has no password of its own yet, the page warns you first that the sign-in password will change too.

### Improved

- When you edit an app's settings, you can change just one secret and keep the rest; before, you had to choose every secret again. You can also create a new secret on the spot instead of going to the Credentials page first.
- Install and settings forms only show the fields that apply: the port and password of the Hermes web UI stay hidden while the web UI is off.

## v0.35.1

### Fixed

- Tables and code in assistants' replies no longer look cut off: long content wraps, while short values such as host names and numbers stay on one line. When a table has too many columns to fit, its right edge fades to show you can scroll. Markdown tables in the file preview behave the same way.

## v0.35.0

### Added

- Dispatching a task under "Agent collaboration" is now a chat: write what you want, the assistant's reply appears in the same chat, and you can follow up without being sent to the Activity page. When you continue, the earlier conversation is passed along to the assistant; open "Details" next to a reply to see the actual command and full output.
- Chats are stored in the panel and visible only to you. They survive a reload or a change of device, and you can delete them (only the chat history goes; the requests and audit records stay).
- Give the same task to several assistants, read their replies side by side, then pick one of them to sum them up. L2 messages are approved right in the chat, and you can stop a run at any time.

### Improved

- Choosing how many levels to search under "File sync", and which assistant sums up the replies, now uses the panel's own dropdown instead of the system-styled list.

### Changed

- Agent tasks you dispatched before this version don't turn into chats; find them under Activity as before.

## v0.34.1

### Fixed

- The main agent is no longer listed twice when you dispatch a task under "Agent collaboration"; before, a single assistant showed up as two. You can now also pick the main agent together with others, and each of them then does the same task on its own.
- On phones, a single assistant now takes the full width, so its name is no longer cut off.

## v0.34.0

### New features

- Delete panel backups right on the page: each entry under "Settings → Panel → Automatic backup" now has a delete button, and you verify your identity first. Change how many to keep at any time (1 to 60); a lower number takes effect as soon as you save. Backups made on the command line are never pruned automatically.
- When uninstalling an app you can tick "Also delete the backups". It's off by default: backups stay on the host and can be restored after reinstalling with the same instance name. If a backup is scheduled, you are reminded that uninstalling doesn't stop it.
- When updating apps you can limit the backups kept per app: older ones are deleted after a successful update. There's no limit by default, and your choice is remembered. When there are backups to delete, the update is approved as a high-risk operation; apps with a scheduled backup follow their own number.
- "Back up and restore" has a new "Clean up old ones" button that deletes all but the latest few in one go after showing you which ones will go.

### Fixed

- The spinning "Updating" icon now lines up with its text and no longer wobbles; icons and text in badges and small buttons share the same center line too.
- On phones, long button labels at the bottom of a dialog wrap instead of pushing "Cancel" off the screen.

## v0.33.1

### Fixed

- Lumibox in the app catalog is updated to 0.3.2, which fixes two ways to lose a file and one password problem: renaming `a.txt` to an existing `A.txt` overwrote the latter; changing only the case of a file name from a WebDAV client deleted the file on case-insensitive storage such as SMB or OneDrive; and after a folder was renamed or moved, its password and deny rules stopped applying.
- If you already have Lumibox, we recommend updating it under "Installed"; your sign-ins and settings are kept. For folders renamed before the update, the settings are still on the old path, so please check them in Lumibox.

## v0.33.0

### New features

- Aleph in the app catalog is now 0.6.0, with a new "Disable hosts" option. Choose on when installing for someone who doesn't manage servers: that Aleph shows no hosts and can't connect to Hostower, while turning on Hermes and OpenClaw through Hostower still works. You can switch it at any time under "Edit settings".
- If Aleph is already installed, just update it under Installed. Its login and settings are kept.

## v0.32.1

### Fixes

- In languages other than Chinese, the status in the Activity list and in "Recent operations" on the host page (such as "Awaiting approval") no longer overlaps the time next to it. Long target hosts in the Activity list and long states in the container list no longer run into the next column either.
- The Audit, Activity and "Recent operations" lists now use a single font instead of switching between monospaced and regular rows. Commands are still shown in a monospaced font when you open the details.

## v0.32.0

### New features

**Find and act faster**

- Quick jump: press `Ctrl+K` (`⌘K` on a Mac), or click the search box at the top of the sidebar (the magnifier at the top right on a phone), and type a few letters to go straight to a host, app, page or request.
- The Runs page lists recently used commands; click one to fill it in again. In a request's details, "Run again" carries over the hosts and the command, which are classified and approved from scratch.
- Terminal recordings play back right in the page: seek, change speed, and long idle stretches are shortened automatically.
- The terminal is much easier to use on a phone: Ctrl, Tab, Esc and arrow keys sit above the keyboard, and the screen resizes with it. On both computers and phones you can insert a snippet into the terminal.

**Look after your hosts**

- A Services tab on the host page: status, memory and recent logs of systemd services, with start, stop, restart and enable at boot. Failed ones come first.
- A Disk tab: see which folders take the space and which files are largest, and tick what can safely be removed (package caches, old logs, old temporary files, dangling Docker images and build cache). Disk alerts open this page directly.
- A Security tab: a security check covering SSH password login, root login, accounts without a password, firewall, Fail2ban, public ports, security updates and more, each with a verdict, the reason and where to fix it.
- A Volumes section on the Containers page: how large each volume is, what uses it and which app it belongs to. Unused ones can be removed.
- Hosts can have a provider, an expiry date and a cost. You are reminded before a host expires, "Renewed" moves the date forward by one period, and the monthly total is shown below the host list.
- "Needs attention" on the overview: hosts about to expire and the important findings of the security check. Hidden when there is nothing.

**Backups and schedules**

- Back up an app before updating it: if the backup fails the update doesn't run, and if something goes wrong the version and the data are restored together.
- The app list shows which apps have no backup and when the last one was made. You are notified when a scheduled backup fails or didn't happen on time.
- App backups can be copied straight to another host and fetched back to restore. The two hosts use a one-time key, SHA-256 is checked on both ends, and the key is removed afterwards.
- The panel can back itself up every day (Settings → Panel → Automatic backup): the database, master key, audit log and terminal recordings, encrypted with a passphrase, keeping the latest few and notifying you on failure. The files stay on the panel's own machine, so copy one elsewhere from time to time.
- Schedules show their recent runs: whether each succeeded, how long it took and why it failed, with repeated failures marked. "Run now" lets you try one first, classified and approved as usual.

**Notifications and sign-in**

- Alert thresholds and durations for disk, memory and CPU can be changed, also for a single host.
- Notification channels can have quiet hours: requests waiting for your approval and serious alerts still go out, and the rest is sent as one message when they end.
- Hosts can be put in maintenance, which holds back their offline, resource, app, certificate and site notifications. Restarting a host from the panel starts 15 minutes of it automatically.
- Notification when a site can't be opened: every 5 minutes the panel opens each site's home page like an ordinary visitor, notifies you after two failures in a row and again when it recovers. The check can be turned off per site.
- Notification when someone signs in to a host over SSH from an address not seen before.
- Settings → Security lists the devices signed in to the panel, and you can sign out any one of them. Signing in from a new device sends a notification.

### Security

- More operations that would cut connections now need L2 approval: stopping container engines such as Docker, and stopping or restarting the panel itself, its private tunnel, or services for networking and sign-in. Restarting Docker is still L1.
- "Revoke all sessions" now also unlinks the chat bot. This step used to be attached to "Sign out" by mistake: the chat entry kept working after revoking, while an ordinary sign-out forced you to pair again.

### Fixes

- Chinese characters split across chunks in terminal recordings no longer turn into garbage.
- When migrating an app, a new host reaching the old one over a private network or tunnel address no longer always fails.
- Opening one of the later settings sections on a phone now scrolls the section bar to it, and host names in the installed list no longer break into two lines.
- 18 kinds of audit events, such as "Allowed by tier" and "Schedule saved", now show a name instead of an event code. In languages other than Chinese, the same button no longer switches between two translations, and cut-off text is shown in full.

### Other

- Lumibox in the app catalog is updated to 0.3.0 with 20 new features, including favorites and recent files, quick jump, photos by month, e-books and comics, version history, a duplicate finder, speed limits and traffic statistics.

### Upgrade notes

- If your sign-in has already expired, the first sign-in after upgrading sends a "new device signed in" notification. This is expected.
- Notifications for hosts about to expire, sites that can't be opened, sign-ins to hosts from new addresses, new devices signing in to the panel, apps not backed up on time and failed panel backups are on by default for existing channels. Turn off the ones you don't need under Settings → Notifications & bot.

## v0.31.0

### New features

- Notifications can go straight to your phone or computer: under "Settings → Notifications & bot → Add channel" choose "This device" and tap "Turn on push"; no other app is needed. Tapping a notification opens the request it is about; approving still happens on the page. The content is encrypted on the panel, so the push service in between cannot read it. On iPhone and iPad, add Hostower to the Home Screen first (iOS 16.4 or later).
- Back up and restore app data: open "More → Back up and restore" on a container app under "Installed" to back up now, schedule a daily or weekly backup (you choose how many to keep), or restore from one, including the version and settings it had at that time. The current data is set aside before a restore and put back if anything fails. Backups stay on the host the app runs on.
- Safer panel upgrades: when a new version changes the database structure, a verified snapshot is taken first. If the new version does not start, the previous program and database are put back automatically, the audit log records it, you are notified, and automatic updates skip that version from then on. `hostower rollback` does the same by hand when you switch images yourself.
- Commands and scheduled tasks can declare their own timeout, up to 6 hours, so backing up a lot of data is no longer cut off after 10 minutes.

### Security

- Stricter risk levels: a number of command forms were mistaken for read-only (L0) and ran without approval, for example `docker compose -p ps down -v`, `systemctl -t status reboot`, `sed`, `awk` and `tar` options that execute programs, reading credentials through a relative path after `cd`, and commands hidden in `trap`. A command now counts as read-only only if every option is recognised; anything else needs approval. Container commands and compose files share the same checks: mounting system directories, `--mount`, `--device` and `--cap-add` are always L2. **Upgrading soon is recommended**, especially if AI assistants submit commands over MCP.

### Fixes

- Audit archiving: when the archive directory was full, it used to report success and then delete the records from the database while the archive file was broken. It now stops if anything cannot be written, and deletes only after reading the archive back from disk and verifying it.
- The notification channel list no longer squeezes out the names on phones, and longer menu labels in Settings no longer spill out of their box.

### Other

- The README states that Hostower is made for one person.
- Lumibox in the app catalog is updated to 0.2.0 and gains "Alternate URLs", so the same Lumibox can be opened at several addresses.

## v0.30.0

### New features

- The app catalog now includes Prowlarr 3.2.1: a search relay that sends one search to all the indexer sites you add, for apps such as Aleph and Sonarr. It listens only on the host itself by default and keeps its data in a Docker volume. If Aleph is on the same host, enter its instance name and Aleph can reach Prowlarr by container name without exposing a port; the getting-started guide shows the address to enter in Aleph. New upstream versions are offered as updates.

## v0.29.1

### Improvements

- The panel opens faster: its scripts and styles are now compressed with Brotli, so the first visit (and the first one after each upgrade) downloads about 20% less. The PDF preview script, which used to be sent uncompressed, drops from about 1.2 MB to about 0.3 MB. Brotli is used over HTTPS; plain `http://` with an IP address still uses gzip.
- The single sign-on login page is now compressed too: its scripts and styles drop from about 430 KB to about 100 KB. An Authelia that is already installed does not switch by itself: after upgrading the panel, open its "Edit settings" under "Installed" and submit once (no changes needed), and the login page container moves to this version.
- These files are compressed at build time, so the tower no longer does it on the fly; the program file is about 4 MB larger as a result.
- Lumibox in the app catalog is updated to 0.1.38: app passwords and API tokens can be limited to several folders, and its pages open faster.

## v0.29.0

### New features

- Aleph in the app catalog is updated to 0.3.0 and supports alternate URLs: the same Aleph can be opened at several addresses (say, one direct and one relayed through another machine). Fill in "Alternate URLs" in the install form or under "Edit settings", 10 at most. Each must be https and a subdomain of the public URL, and mistakes are reported before you submit. You log in once on each address; passkeys work on all of them. If you already run 0.2.0, update it under "Installed" and then add them.

## v0.28.0

### New features

- Aleph 0.2.0 joins the app catalog: a personal portal for watching videos, reading comics and novels, storing files, chatting with AI assistants and checking host status from your phone or computer. It runs as non-root with a read-only root filesystem and listens only on the local machine by default. Its encryption passphrase is an app secret, so it never appears in commands or the audit log, and the getting-started guide reads out the setup code you need the first time. Hostower takes care of its updates.

### Improvements

- The install and "Edit settings" forms now show the hints for secret parameters, such as "don't change it after installation" or "at least 16 characters"; previously only ordinary parameters showed theirs.
- The LiteLLM icon fills its tile instead of sitting inside a white border.
- The tower in the collaboration map is now the same lighthouse as the project logo.

## v0.27.0

### New features

- Other apps (your own personal portal, for example) can use Hostower to turn on an agent's API server: the app opens the panel's `/link/agent` page; after you confirm where it comes from and pick the instance and listen address, the API key it generated in the browser is stored as an app secret and a request is submitted that is rated and waits for your approval as usual. Hermes Agent (container and command-line editions) and OpenClaw (container and command-line editions) are supported. The key is never shown and never appears in commands or the audit log, and the result goes back only to the app that asked.
- Switch hosts right from the host page: click the host name in the title to list every host (with online status and OS icon, filterable when there are many) and jump to another one on the same tab. Previous and next buttons sit next to the title, and the `[` and `]` keys work too.
- The host page's "Logins" card now says whether the failed logins are a risk: whether SSH accepts keys only, whether root can log in with a password, and whether Fail2ban is running. If Fail2ban is missing or stopped, one click takes you to its card on the Network tab.
- `/metrics` now includes each host's OS version (`hostower_host_info`).

### Improvements

- The app catalog follows upstream releases: Antigravity CLI 1.6.1, Claude Code 2.1.353, DeepSeek Harness 0.3.0-rc.4, OpenClaw 2026.12.16 (command-line and container), Hermes Agent 1.0.8 (command-line and container), LiteLLM 1.114.2, Lumibox 0.1.36, n8n 3.6.8, Ollama 0.40.25, Open WebUI 0.14.3.
- "Choose another" when setting the main agent now looks like a button you can click.

## v0.26.0

### New features

- Tasks go to the main agent by default: it does the work itself or hands parts to the right assistants and sums everything up in one reply. Pick specific assistants to send a task only to them. When you set the main agent you can say which assistant on which host it is (tokens issued by one-click connect are matched automatically), so the panel knows where to hand tasks; a main agent that is not on a managed host can only be instructed where it runs.
- While no main agent is set, the dispatch card asks you to choose one first and recommends one: assistants already connected to MCP come first, then the kind of assistant and the host's spare CPU and memory. The recommendation is only a suggestion; setting it still needs the owner's on-the-spot verification.
- The container editions of Hermes Agent and OpenClaw can now take tasks: a task runs inside the assistant's own container, cannot reach files on the host and needs no working directory. They can also be registered as team members so the main agent can hand them tasks.

### Improvements

- Dispatching no longer needs the "Preview rating" step: once the form is filled in, the expected level shows next to the submit button, and the request is rated and approved in place as usual after you submit. When several assistants split a task into several requests, each one goes through in-place approval.
- Assistant cards in the dispatch form are redesigned: the avatar carries a status dot for online, offline and working, the role shows next to the name, and hovering, selecting and working are animated.
- Opening the Agent collaboration page no longer draws every assistant first and switches to the real picture seconds later: while hosts are still being checked, only the tower and placeholders are drawn.
- The moving dots on the collaboration diagram fade in and out at both ends instead of jumping back to the start.
- The mobile tab bar shortens "Agent collaboration" to "Agents", and its icon matches the size of the others.

## v0.25.0

### New features

- Main agent and agent team: on the Agent collaboration page, register a card for each assistant on your hosts (name, duty, role, working directory, standing instructions), then make one MCP-connected assistant the main agent. It can run on any machine that can reach the panel, sees the team and host overview, hands tasks to the right assistant by duty and collects the results, or does the work itself when none fits. Handed-off tasks are rated and audited as usual; whether they wait for your approval depends on the main agent's tier. At most 3 at a time and 20 per hour. When you switch, the old one loses these abilities immediately and the new one sees the dispatch history. Each assistant's memory is shown read-only; the panel doesn't copy or merge it.
- Approval modes per assistant: on the same host, Claude Code can wait for approval while Harness runs automatically. Settings has an assistant × host table where you can select cells, rows or columns and set them in bulk.
- Installed Claude Code, Codex, Hermes Agent and OpenClaw can connect to Hostower's MCP in one click under "Apps → Installed": the panel issues a token, writes it into the assistant's config and tests the connection; the token itself never appears in commands or the audit log.

### Improvements

- Dispatching a task now asks what to do first, then whom to assign it to: pick several, registered assistants show their card name, and the working directory defaults to the card's. Common tasks fill in with one click; Ctrl+Enter submits. Selecting, submitting and cards appearing are animated, and the animation stops when the system asks for reduced motion.
- Agent collaboration moves to second place in the navigation and shows directly in the mobile tab bar; "Run" moves into "More".
- Host rows in the Agent collaboration diagram line up in columns: equal widths, with load bars and online status aligned; with more than two assistants, the first is shown followed by "+N".

### Fixes

- The page shell now fills the viewport, so the bottom navigation no longer scrolls away on phones.
- Lines level with the tower in the Agent collaboration diagram no longer occasionally disappear.

## v0.24.9

### New

- Notifications when an app goes down: every 5 minutes the panel checks container apps on each host and sends "App not healthy" when a container crashed, keeps restarting, fails its health check or is gone (seen twice in a row), and "App back to normal" once it recovers. Apps you stopped yourself and apps with an operation in progress are not counted. Existing notification channels get both ticked on upgrade.

### Fixes

- The Agents page recognizes the container editions of Hermes and OpenClaw: before, a host with only the container edition from the app catalog showed "no assistants". They now appear with a dashed line and a box badge (they run inside the container and cannot take tasks).
- In the Agents diagram, the line to an assistant level with the tower (such as Antigravity) no longer disappears; dashed lines for assistants not yet installed and offline hosts are brighter, so they show on phones too.
- After changing an app's settings or single sign-on, the request page no longer says "the app is installed" and the setup guide no longer pops up: install requests are now marked explicitly by the server.

## v0.24.8

### New

- The Agents page is now a dispatch flow: the tower, each assistant and the hosts sit in three columns joined by curves, so you can see at a glance which assistants are on which host. While something runs, sparks travel along the curves to the busy hosts; hover (or tap on a phone) an assistant or host to light up only its connections. Each host shows its status, assistants, gateways and CPU, and assistants installed outside the app catalog are recognized too.

### Improvements

- The quota cell in the traffic ranking shows "used / limit" and how the quota is counted (outbound only, inbound + outbound, ...), so it matches the "Total" next to it; the network cell in the overview host table shows used / limit too.
- Narrow screens: the "Reload config file" button in Settings and the task buttons no longer get their labels cut off, the top bar wraps when space runs out, and "Auto-update settings" and "Uninstall" on the host page's process card are no longer split across two lines.
- Lumibox in the app catalog is now 0.1.35: tapping an input on a phone no longer zooms the page in.

## v0.24.7

### Fixes

- On iPhone, iPad and Mac, button icons and labels line up: the plus in "Add host" sat a little high, while labels and status badges such as "Running" sat a little low.
- On phones, icon-only buttons are round with the icon centered: "Open panel", "Getting started" and similar buttons on the Apps page were slightly tall with the icon off-center, and the delete button on the speed test page is no longer squeezed in tight spots.

## v0.24.6

### Fixes

- Opening the Apps page no longer pops up a getting-started guide out of nowhere. After the page reloaded, apps installed long ago were taken for freshly installed ones, which showed up most often when coming back to the Apps page after a while.

### Improvements

- Lumibox in the app catalog moves to 0.1.34: the PDF toolbar's zoom and page number line up, tapped buttons no longer keep their highlight on phones, and on iPhone the page keeps clear of the rounded corners, status bar and home indicator, so bottom-sheet menus no longer lose their corners.

## v0.24.5

### Improvements

- Lumibox in the app catalog moves to 0.1.32: a new phone layout with a bottom tab bar (Files, Tasks, Shares, Me), a floating button for New and Upload, bottom-sheet menus and long-press to select; the desktop layout is unchanged.

## v0.24.4

### New

- Apps can update without approving each time: once “Auto-request updates” is on in Apps → Installed, a new “Run app updates automatically” switch appears below it. After the owner turns it on with on-the-spot verification, auto-requested L1 updates run right away and are recorded in the audit log as “Run app updates automatically”; L2 and above, and installs, updates and uninstalls you start yourself, still need approval. Auto-update requests still waiting when you turn it on are withdrawn and resubmitted.

## v0.24.3

### Improvements

- Lumibox in the app catalog moves to 0.1.31: its egress proxy accepts a username and password and can be a public proxy; the controls under the video no longer jump as the status text changes; double-tap the sides of the picture to rewind or fast-forward, and the middle to pause or resume.

## v0.24.2

### Improvements

- **SOCKS5 proxy** can rely on the source address alone: with the source-ip authentication it needs no password and only lets the IP or network in “Allowed address” connect, so the proxy URL carries no credentials, which suits programs that only accept such URLs (such as Lumibox's egress proxy). With password authentication you can also limit the source address. The image moves to 1.1.0, and installed proxies show an update.

## v0.24.1

### Improvements

- The app catalog follows upstream's new versions: Antigravity CLI 1.6.0, 1Password CLI 2.44.0, Claude Code 2.1.352, Codex 0.179.0, DeepSeek Harness 0.3.0-rc.3, OpenClaw 2026.12.14 (CLI and container), Hermes Agent 1.0.6 (CLI and container), LiteLLM 1.114.0, Lumibox 0.1.29, n8n 3.6.6, New API 1.0.0-rc.53, Ollama 0.40.23 and Open WebUI 0.14.2.
- MariaDB moves to 13.1: updating from 12.3 upgrades the data automatically on first start, with no way back to the old version, so back up data/ in the instance directory first.
- **SOCKS5 proxy** now shows its name in the interface language and has its own icon.

## v0.24.0

### New features

- The app catalog now has **SOCKS5 proxy**, so programs on another host (such as Lumibox's egress proxy) can go out to the internet through this one. Set the listen address to a tunnel address so only hosts on that network can reach it; a username and password are required, and by default the proxy refuses to reach loopback or private addresses. It uses an image built by Hostower itself.

### Fixes

- Apps whose update has already been submitted (waiting for approval or running) are no longer updated twice: they show **Awaiting approval** or **Updating**, **Update all** only submits the rest, and the button can't be double-clicked while submitting.

## v0.23.1

### Fixes

- With automatic update requests on, updating an app yourself (**Update** or **Update all**) now withdraws the automatic request for the same update that was still waiting for approval, so a finished update is no longer left waiting for you to approve it.

## v0.23.0

### New features

- The site list now marks “Nothing listening”: when a reverse proxy forwards to an address and port on this host where nothing is listening (so it would show 502), a hint appears next to the target explaining the usual causes and how to fix it.
- “Publish under another host's domain” now also switches sites on the app's host that forwarded to the app (for example to `127.0.0.1`) to the tunnel address, in the same request and with rollback, so the original domain no longer breaks after publishing.
- If the app has a “Public URL” setting (Lumibox, for example), you can tick an option to change it to the new domain while publishing: such apps accept only one public URL, and passkeys, login and share links are built from it.
- When “Edit settings” changes the listen address or port, the preview lists the sites that would stop working.
- When adding a site and the firewall doesn't allow the ports it needs yet (such as 80 and 443), you can tick “Also allow” to do it in the same request.
- Before adding a site, the panel looks up the domain and warns if it doesn't resolve to this host or has no DNS record yet.

## v0.22.4

### Fixes

- The panel only had an SVG site icon, which Safari on iOS 18 and earlier does not support, so Favorites could keep showing an old icon; `/favicon.ico` also returned a web page. A real `favicon.ico` and PNG site icons are now included.

## v0.22.3

### Fixes

- After upgrading to v0.22.1, the icon in Safari Favorites and on the iOS Home Screen could still be the old one: Safari caches icons by their address and does not refresh them even after website data is cleared. The icon now has a new address; remove the favorite or Home Screen bookmark and add it again to get the new icon.

## v0.22.2

### Improvements

- The logo in the top-left corner and the browser tab icon now use the same new design as the iOS Home Screen icon. In the light theme it has a dark tower, a bright yellow lamp and bright blue waves, so it no longer looks dull.

## v0.22.1

### Improvements

- Redrew the icon used on the iOS Home Screen and in Safari Favorites: it is now a 512×512 high-resolution image with a bolder, fuller design, so it no longer looks blurry. If you already added the panel to your Home Screen, remove it and add it again to get the new icon.

## v0.22.0

### New features

- The “More” menu of an app under Installed now has “Publish under another host's domain”: pick an entry host and a domain, and the panel checks for a WireGuard or Tailscale tunnel between the two hosts and for Caddy on the entry host, then builds one request approved once: the app's listen address is changed to its tunnel address (so the panel port is no longer open to the internet), and a reverse-proxy site is added on the entry host. If the site step fails, the listen address is changed back. Afterwards “Open panel” uses the domain automatically.
- When port 443 is routed by Nginx by domain (`stream` + `ssl_preread`) and the map already sends domains to the local Caddy, adding a site recognizes it: the site is placed on Caddy's port, and the same request adds one line for the domain to the map; removing the site deletes only that line. A backup is taken first and restored if `nginx -t` fails, and lines you wrote are left alone.

### Improvements

- Adding a site that forwards to a WireGuard peer's tunnel address no longer warns that “this hop is plain HTTP”; it now explains that the hop is encrypted by WireGuard.

## v0.21.3

### Fixes

- When creating a WireGuard interface, the suggested tunnel address could land in Docker's default range (starting with 172.17–172.31) and clash with container networks on the host, because it followed the subnet of any known interface, including ones configured by hand with other tools. It now only follows interfaces Hostower created outside Docker's range and otherwise uses the default 10.x subnet; the dialog warns if you type an address in Docker's range.

## v0.21.2

### Improvements

- After the enhanced collector is replaced with a new version, the new one takes over within seconds. Before, it waited for the old collector's once-a-minute self-check and then another minute for the sampling script, showing "Built-in script" on the process card in between. Now the collector checks every 5 seconds whether it has been replaced and exits if so, and the sampling script starts the new one right away. Collectors from v0.21.1 and earlier still take a while this one time; from this version on it is fast.
- The **Collector auto-update** switch has its own card: **Settings → Security → Enhanced collector**. On hosts with the collector installed, the process card has an **Auto-update settings** button that jumps straight there.

## v0.21.1

### Improvements

- Actions in **Installed** line up in columns: open panel, getting started, update, start/stop and restart each have a fixed slot that stays empty when it doesn't apply, so the same button sits in the same place on every row. Panel address, settings, single sign-on, domain access, migrate, view in containers and uninstall move into a **More** menu at the end of the row, each with a label. When the table gets narrow, the text buttons shrink to icons first, then update, start/stop and restart move into the menu too, so there is no horizontal scrolling.

## v0.21.0

### New features

- The enhanced collector can follow panel updates: three minutes after the panel starts (and every 6 hours after that), online hosts with an older collector are grouped by CPU architecture into one update request; approve it once and they all update. A denied version is not asked again; expired or failed requests are retried after a day. The owner can also turn on **Collector auto-update** under **Settings → Security → Host approval modes** (on-the-spot verification, off by default); these updates then run right away and are recorded in the audit log as "Collector auto-update". Only this one kind of request is let through: a fixed command that only replaces an existing collector, and the program sent must be the one bundled with the panel (the kernel rechecks its digest).
- An app's listen address can be the host's Tailscale / WireGuard address: the port is reachable only through the tunnel, not from the internet. The getting-started guide and **Open panel** use that address.
- The host list and host details show a distribution icon before the system name. Systems that simple-icons lacks (Amazon Linux, openEuler, Anolis, Kylin, UOS, OpenCloudOS, CloudLinux, Clear Linux, Flatcar, Photon OS and others) use the official logo from their own website; Windows is the four-pane window; Oracle Linux, TencentOS and Alibaba Cloud Linux, which have no logo of their own, use the Linux penguin. All icons are monochrome.

### Improvements

- Deleting a host also clears what was recorded under its name: the pinned SSH host key, approval mode, traffic quota and statistics, alert records, app panel addresses, metrics history and speed test results. A different machine connected later under the same name starts fresh and is not rejected for a mismatched host key. A host that scheduled tasks still target cannot be deleted. Request history and the audit log are kept.
- Request page: once a request starts running, progress is at the top and the actual commands are collapsed at the bottom.
- The activity and approval lists show what each operation is for; the command is on its detail page.
- When the overview's host list gets narrow, it shows less in order of importance (first used/total, then tags, the CPU sparkline and the network column) instead of cutting content in half; system names are shortened and uptime is shown in days.
- The network speed in the overview's **This machine** card is split into inbound and outbound columns.

## v0.20.0

### New features

- New servers can be onboarded from the panel with root: in **Add host**, choose **Onboard a new server with root** and enter root's password or private key once. The panel generates a new key for the host and submits an onboarding request (high risk, L2) that creates the dedicated account `hostower`, installs the new public key, sets up passwordless sudo, fixes hostname resolution and adds the account to the docker group if there is one. Once approved, it signs in with that root credential this one time, and connects as `hostower` from then on. The credential lives only in memory and is discarded as soon as the request ends (run, denied, cancelled or not approved within 10 minutes); it is never written to the database, logs or audit.
- The host overview has a new **Maintenance** card: whether the login account is root, has passwordless sudo and is in the docker group; whether the hostname resolves; how many packages can be upgraded (apt, dnf, with security updates marked); and whether the system asks for a restart and which packages asked. You can fix the hostname (L1), upgrade all packages (L1) or restart in one minute (L2); each is submitted as a request and runs after approval.
- Container apps from the app catalog can update straight to a newer upstream release within the same major version: **Installed** and the Containers page show "Update to x available", and updating (or auto-update) switches to the new tag without waiting for a new Hostower release.
- A login account with passwordless sudo can be added to the docker group from the panel: when the Containers page reports no permission on docker.sock, click **Add to docker group**; the panel reconnects automatically after approval. Installing Docker also adds it.
- Hermes Agent (Docker) can turn on its built-in web UI at install (the **Web UI** parameter, off by default): user name `admin`, password is the API key, and **Open panel** opens it. Existing instances update without choosing the key again and keep the web UI off; turn it on by changing settings under **Installed**. The image is updated to v1.0.4.

### Improvements

- The process card on the host page can be collapsed and starts collapsed; whether it is expanded is remembered in this browser.
- Added an `apple-touch-icon`, so the icon in Safari favorites and on the iOS home screen is no longer blurry.

## v0.19.1

### Improvements

- The 3x-ui icon in the app catalog is redesigned: a dark "3X" with one stroke of the X in mint and crisp edges, replacing the version traced from the official bitmap.
- The OpenList icon drops its dark backing square and shows the official mark directly.

## v0.19.0

### New features

- On the **Agent collaboration** page, Gemini CLI is replaced by Antigravity CLI (`agy`) when dispatching tasks, matching the one the app catalog installs. Read-only tasks use its plan mode, and ticking **Allow changes to files in the working directory** uses its accept-edits mode. It cannot be used to summarize. Plan mode is its own convention (it investigates with read-only tools and proposes a plan), not an enforced sandbox; the FAQ says so.

### Security

- A hand-typed command such as `agy -p …` that does not state `--mode plan` or `--mode accept-edits` is now rated high risk (L2): run non-interactively it defaults to auto mode, changing files and running commands on its own without asking. Such commands used to be rated as an ordinary change (L1). Commands that pass `--settings` are rated high risk too.

### Improvements

- 3x-ui and OpenList now show their official icons in the app catalog, so every app in the catalog has one. The OpenList icon is used under CC BY-NC-SA 4.0 (no commercial use) and is not covered by this project's AGPL; the details are in `internal/apps/catalog/icons/README.md`.

### Fixes

- The getting-started guide for Antigravity CLI said that setting the `GEMINI_API_KEY` environment variable was enough to use an API key, but with only the variable set it still asks you to sign in. The guide is corrected: first put `{"modelProvider":"gemini"}` in `~/.gemini/antigravity-cli/settings.json`, then set the variable.

## v0.18.1

### Improvements

- LiteLLM, Open WebUI and Authelia now show their official icons in the app catalog instead of generic ones.
- On the **Agent collaboration** page the agents' letter avatars are replaced by their official icons: in the agent choice when dispatching a task, in recent tasks and in the host table.

## v0.18.0

### New features

- The app catalog adds three secret-manager tools, so an AI agent on a host can fetch a secret when it needs one instead of having it written into a file the agent can read:
  - 1Password CLI (`op`): give it a service account token, then read a value with `op read "op://vault/item/field"` or pass secrets to one command with `op run`.
  - Bitwarden Secrets Manager CLI (`bws`): give it a machine account access token, then read a value with `bws secret get` or pass secrets to one command with `bws run`; choose the US region, the EU region or your own server.
  - Bitwarden CLI (`bw`): reads and writes your own password vault and can connect to a self-hosted server; it needs the master password to unlock, so it is installed without configuration.
- `op` and `bws` can be configured at install time or with **Configure access token** under **Installed**: the token is stored as an app secret and written to a file on the host that only the login account can read, and never appears in commands or the audit log; after that, running `op` or `bws` carries the token. Any program running as the same account on that host can use the token, so grant it only the vaults or projects it needs, read-only where possible; the FAQ has a new entry on this.

### Improvements

- Apps of the "single program" type can now be installed from a zip archive as well as a tar.gz. Apps that ship as a zip need `unzip` on the host, and the install says so clearly when it is missing.

## v0.17.0

### New features

- The container versions of OpenClaw and Hermes Agent can now be given a model under **Installed**: click **Configure API key and model**, pick a model provider and enter the API key and model, the same as for the two that install into the login account. The configuration is written into the instance's own data volume and the API key never appears in commands or the audit log; OpenClaw restarts its container once after saving, and Hermes Agent picks it up immediately.
- **Subscription sign-in** works for the container versions too: to use a subscription (such as ChatGPT) instead of an API key, click it to open a terminal with the sign-in command already filled in, then authorise in your own browser as prompted. The getting-started guide now describes the API-key route and the subscription route separately; after a subscription sign-in OpenClaw still needs a default model chosen.

### Fixes

- The hint for the Hermes Agent (Docker) API key said "at least 8 characters", but the API does not start with fewer than 16. The hint and guide are corrected; for an instance that already uses a short key, switch to a longer one under **Edit settings**.
- Hermes Agent (Docker) no longer reports "upstream major v2026.9.24 available": that is an old tag from before upstream changed its version numbering and is not newer than the current version.
- When the action buttons on a row under **Installed** do not fit, they now wrap instead of needing a horizontal scroll to reach the last few.

## v0.16.1

### Fixes

- The getting-started guide and the post-install note for DeepSeek Harness said to run `dsh`, which fails with `--profile <name> is required`. They now describe its two actual entry points: `dsh headless "your task"` for a single task, and `dsh web --no-open` for the web UI, which listens on the local machine only — open an SSH tunnel as the guide shows, then open the address printed in the terminal.

## v0.16.0

### New features

- The app catalog adds container versions of OpenClaw and Hermes Agent (OpenClaw (Docker), Hermes Agent (Docker)): they run from the official images inside a container, cannot reach files on the host, and keep their data in their own Docker volumes. One instance serves one person; install another with a different instance name and port. They are independent of the two existing apps that install into the login account's directory. OpenClaw comes with its web Control UI, signed in with the gateway token chosen at install; Hermes Agent exposes an OpenAI-compatible API protected by a key. Both listen on the local machine only by default, and the model is configured after install; the getting-started guide has the steps.

### Improvements

- The app catalog follows upstream releases: Antigravity CLI 1.5.30, Claude Code 2.1.346, Codex 0.177.4, DeepSeek Harness 0.3.0-rc.1, OpenClaw 2026.12.11, Hermes Agent 1.0.3, LiteLLM 1.113.4, Lumibox 0.1.8, n8n 3.5.8, Ollama 0.40.22.

## v0.15.1

### Security

- Built with Go 1.26.12, fixing newly published vulnerabilities in the standard library's `net/http` (GO-2026-7037, 7049, 7051, 7052), which the panel's reverse proxy, HTTP/2 and outgoing requests use.
- go-jose upgraded to v4.1.6, fixing vulnerabilities that could cause a panic while parsing (GO-2026-6810, 6812, 6813); it is used to verify ID tokens when single sign-on (OIDC) is enabled.

### Fixes

- In the "AI services' region and risk controls" table on the Environment tab, the "Differs from IP location" and "Outside service coverage" labels overlapped the next column in English and other languages; they now wrap when there is not enough room. In English, French and German these labels are now the shorter "Available / Not available".

## v0.15.0

### New features

- Short-lived SSH certificates: turn them on per host from the "SSH login" card on the host's Network tab. Once on, every time the panel logs in to that host it signs a certificate valid for 5 minutes and discards it afterwards; the host only needs to trust the panel's signing key, and once the certificate is in use you can remove the old long-lived key from the host. Turning it on or off and removing or restoring the key are requests you approve (L2). If the certificate is not accepted the panel falls back to the old key, so it cannot lock itself out. Requires OpenSSH 8.2 or newer on the host and a login account that is root or has passwordless sudo. Only the owner can switch it.

### Fixes

- In narrower windows, the network column of the overview host table cut off the upload rate.

## v0.14.0

### New features

- Scheduled tasks: create a task on the Schedules page with a time (five-field cron), a time zone, hosts and one command, and it is submitted automatically on time. It is classified and audited like a manual request. Saving is approving: for commands that change the host (L1, L2) you verify your identity once when saving, and from then on they run on time; read-only commands need no verification; forbidden operations (L3) cannot be scheduled. Changing the time, hosts or command asks you to verify again. Only the owner can create tasks.
- When configuring an AI tool, the model suggestions now include each provider's newest models from a public model catalog, without waiting for a Hostower release. The panel only queries it when the configuration page is opened and neither needs nor uses your API key; if the catalog is unreachable, the built-in entries are used as before.

### Improvements

- The model field uses the same style as the other dropdowns, and you can type a model name that is not in the list; switching provider fills in a default model.
- The built-in model names are updated to current models.
- Checkboxes only toggle when you click the box or its text, not the empty space on the same row.
- In the overview host table, the network bar sits on the same line as the memory and disk bars; on the environment page, the Action column of the tools table lines up with the Response column of the sites table.

### Fixes

- Changing a host's tier cleared the "Paused" notice at the top of the page.

### Removed

- "L2 needs two people": the switch had no UI and no start-up flag, so it never took effect; it is now removed from the code and the documentation.

## v0.13.0

### New features

- Audit forwarding: under Settings → Security → Audit forwarding, enter a syslog (TLS, TCP, UDP) or Webhook receiver outside the panel, and every audit record is also sent there with its sequence number and hash. If the panel's machine is compromised the local audit log can be altered, but the copy already sent cannot. An unreachable receiver does not affect anything the panel does: records queue up and are sent in order once it is back. Only the owner can change it, after verifying their identity.
- The leak check gains a DNS item: which resolver this device's name lookups go out from. First point a dedicated subdomain at the panel with an NS record and enter it under "DNS check settings" at the bottom of the leak check card; during a check the panel opens UDP 53 for one minute, so `53/udp` has to be allowed. Without that setting the item does not appear and the port is never opened.
- The same card can check a host's DNS: pick a host to see which resolver its lookups go out from (a read-only command).
- The Network tab of the host detail page has a "Ping replies" switch: a host can stop replying to ping (IPv4 and IPv6), and the setting survives a reboot. Monitoring that relies on ping will see the host as down; open ports can still be scanned.

### Improvements

- On the host Environment tab, columns such as Status, Response and Version now line up across the tables; on the Overview, the host column of the traffic ranking lines up with the host table above it.

## v0.12.0

### New features

- Notifications gain "Certificate expiring": one reminder each at 14, 7, 3 and 1 days left and once when a site certificate has expired. The panel looks at the site certificates on every host every 12 hours, and skips the check when no channel subscribes to this event.
- The host detail page has a new "Logins" card: who is logged in now, recent logins, and the source addresses with the most failed SSH logins in the last 24 hours.
- A Prometheus metrics endpoint, `GET /metrics`: host up/down, CPU, memory, disk, traffic and per-container usage. It is authenticated with its own read-only token, issued and revoked under Settings → Security; that token cannot reach any other endpoint.
- Backup and restore for the panel itself: `hostower backup` packs the database, master key, audit log and terminal recordings into one passphrase-encrypted file without stopping the panel; `hostower restore` restores from it, for moving to another machine. The passphrase is stored nowhere: lose it and the backup cannot be restored. See the FAQ for usage.

### Improvements

- The panel opens faster the first time: pages load on demand, and the first screen downloads over 40% less script.
- The app catalog follows upstream releases: Antigravity CLI 1.5.27, Claude Code 2.1.337, Codex 0.175.0, DeepSeek Harness 0.2.2-rc.5, OpenClaw 2026.12.7, LiteLLM 1.113.1, Lumibox 0.1.6, New API 1.0.0-rc.52, Ollama 0.40.21, Open WebUI 0.14.0.
- Four catalog apps move to a new major version: n8n 3.5.5, MariaDB 12.3, PostgreSQL 19, Hermes Agent 1.0.0. n8n and MariaDB migrate their data automatically on first start after the update and cannot go back afterwards, so back up first. **An installed PostgreSQL 18 cannot be updated to 19 in one click** (the data directories are incompatible), and its settings can no longer be changed from the panel; the instance keeps running, and upgrading takes `pg_upgrade` or an export and import into a fresh 19.

## v0.11.0

### New features

- The Speed test page has a new "Leak check for this device": it checks whether the device you're using the panel on reveals its real location outside the proxy — the exit address the panel sees and where it is, the public address WebRTC gets (flagged as a leak when it differs from the exit address), and the browser's time zone and language (flagged when the exit is outside mainland China but the time zone or language points there). Each item has a verdict label and advice.
- The WebRTC check uses a STUN responder built into the panel, which opens UDP port 3478 for one minute only after you click "Start check". To use it, allow `3478/udp` in the firewall of the host the panel runs on; when the panel runs in a container, also add `"3478:3478/udp"` to `ports` in `compose.yaml`.

## v0.10.4

### Improvements

- In Docker deployments, the panel's auto-update replaces the program in the data directory, not the image, so on the Containers page the panel container's image tag stays at the version originally pulled. That row now has a "Running" badge showing the version actually running; hovering it explains why.

## v0.10.3

### Improvements

- In the host list on the Overview page, the network column now shows download and upload rates on one line (download on the left, upload on the right); hosts with a traffic quota get a quota bar beneath, laid out like the memory and disk columns. The column is also wider, and in a narrow window the upload rate moves to the next line instead of being cut off.

## v0.10.2

### Fixes

- In the site list on the Network page, when port 443 is held by another program (such as Nginx routing by domain name) and a site is written as `domain:8443`, clicking the address opened the URL with `:8443`, which is unreachable from outside. It now opens the address without the port, and hovering the link explains why; the address column still shows what the configuration says.

## v0.10.1

### Fixes

- Adding a Caddy site on the Network page failed when reloading Caddy (`permission denied` in the log) and the site was taken back down. Validating the configuration created the site's log file as root, so Caddy could not write to it. The log file is now created and handed to Caddy before validation; the install script does the same when it sets up HTTPS for the panel. On a host that already hit this, run `chown -R caddy:caddy /var/log/caddy` once and add the site again.

### Improvements

- When installing an app, the Submit button shows "Submitting…", the install window closes as soon as the request is created, and after approval the request page opens to show the install progress — no more closing the window by hand or submitting twice because nothing seemed to happen.
- The magnifier icon on the "Catalog" button shown when nothing is installed is now clearly visible.

## v0.10.0

### New features

- App migration: under "Apps → Installed", a container app can be moved to another host together with its data. The new host pulls the very same image (by digest, verified again after start), and the data travels straight from the old host to the new one without passing through the host Hostower runs on; every file is checked after the transfer. The confirmation sheet lists every mount the containers really have and what happens to each, and you can pick which data to move; host directories mounted into containers, anonymous volumes and files written outside any mount are not moved, and you are told so explicitly. If any step fails, everything is put back the way it was; on success the app on the old host stays stopped and marked "Migrated to …" with its data untouched, for you to uninstall once you're satisfied. The FAQ gained "How do I move an app and its data to another host?".
- Step-by-step requests: one request can hold several steps that run in order, each with an optional rollback command, approved once; every step and every rollback command is risk-rated and audited as usual. The request page shows each step's command, rollback command and output. App migration is built on it.

### Improvements

- Codex CLI and Antigravity CLI show their official logos in the app catalog instead of a generic icon.

## v0.9.3

### New features

- The panel can have alternate addresses: add them under "Settings → Panel → Alternate addresses", one per line, up to 10 (or via the `HOSTOWER_ALT_URLS` environment variable). For example `https://panel.example.com` direct and `https://cn.panel.example.com` relayed through a better-connected host; you can sign in and work from both, and Passkey keeps working. Alternate addresses must be the public URL's domain or a subdomain of it and must use https; changing them requires verification and takes effect after a restart. New FAQ entry: "Can I open the Hostower panel from more than one address?"

## v0.9.2

### Fixes

- Installing with the install script or the compose files under `deploy/` gave the 0.8.9 image, because v0.9.0 and v0.9.1 forgot to update it. They now point to 0.9.2, and the release workflow fails if the version numbers are not updated together. If you installed 0.8.9, run the install script again to upgrade; your data is kept.

## v0.9.1

### Improvements

- Running downloaded content directly (`curl … | sh`, `bash <(curl …)`) is still L3, and its reason now suggests the alternative: download it to a file, review it, then run it, which is usually L1. The MCP instructions and the `submit_command` tool description tell AI the same, so it no longer gets stuck on L3 when installing software; on hosts set to **Auto** or **Full**, these steps run directly by policy.
- The FAQ has a new entry, "Which operations are L3?", listing every L3 category and the approach above.

## v0.9.0

### New

- The host's **Network** tab now manages Tailscale: install it, join the network (browser sign-in or a saved auth key, which never appears in commands or the audit log), change settings, disconnect, log out and uninstall. When Hostower itself reaches the host over Tailscale, operations that would cut it off are not offered.
- The host's **Network** tab now manages WireGuard: install and create an interface, connect two hosts in one step (one request changes both sides, one approval), add manual peers (phones and computers, with a client config template), start, stop, delete and uninstall. Private keys are generated on the host and never leave it; the page shows each peer's last handshake and traffic, with a step-by-step guide.
- WireGuard line test: when connecting two hosts, ping the other host 20 times over each of its IPv4 and IPv6 addresses (plus the tunnel once connected), compare loss, latency and jitter, mark the better line and fill it in with one click. Read-only, no approval needed. The connect dialog pre-fills both sides with the detected public addresses.
- Switch to the tunnel: once the panel's own host and another host are connected over WireGuard, the peer's row offers to change that host's connection address to its tunnel address in one click, and switches back automatically if it can't connect. You can then close its public SSH.
- Caddy and Nginx can be uninstalled from the page: the configuration is kept by default, and is deleted (along with Caddy's certificates) only if you tick **Also delete the configuration**. Uninstall is not offered while you have the panel open through a site on that host, so the panel can't cut itself off. The Sites card has a new usage guide, including how to share port 443 with a proxy tool by SNI.

### Improvements

- One less step for your own operations: after you submit on the page, you are no longer sent to the request page. L1 runs right after you submit (turn this off under **Settings → Security → Your own operations**; saved per device); L2 opens a confirmation dialog in place and runs after you type the host name and verify your identity, leaving you on the same page. L3 still goes to the request page for item-by-item review. The approver and audit records are exactly as before, and requests submitted by AI still follow the host's approval mode.
- The FAQ has a new "Approvals and tiers" section, plus answers on uninstalling Caddy / Nginx, sharing port 443 between Caddy and Reality, whether WireGuard should use IPv4 or IPv6, and whether to switch a host to its tunnel address after connecting.

## v0.8.9

### Improvements

- Installing with `install.sh --url https://your-domain` now works out of the box: the script installs Caddy, reverse-proxies the domain to the panel and obtains a certificate, so you can open the panel by its domain right away. The domain must already point at the machine and ports 80 and 443 must be reachable from outside; if another program (such as Nginx) holds those ports the script leaves it alone and explains how to hook it up. Pass `--no-proxy` to skip this. The site is the same kind as those under **Sites** on the host's **Network** tab and can be edited there later.

## v0.8.8

### New

- The image list on the Containers page shows whether each image is in use (and by which containers). You can tick several and delete them together, or select every unused image in one click; images in use can't be ticked. A batch delete is still a single request that goes through approval.
- Updating a container or an app can now **delete the old image after a successful update**: once the new container is up, the image it replaced is removed, so there's nothing left to clean up by hand.

### Improvements

- Initial accounts read by the getting-started guide are shown field by field: 3x-ui's user name and password and Lumibox's setup token each get their own line with a copy button, and the raw log line is tucked under **Raw output**.
- Commands, user names and connection addresses in getting-started guides are shown as code with a copy button. When 3x-ui's initial account can't be found, the guide gives a reset command you can copy and run as is (the instance name in the old hint was not filled in).
- Lumibox in the app catalog is updated to 0.1.5 and marked as managed by Hostower: Lumibox's own settings page only announces new versions and no longer updates itself, so updates happen under **Installed** and the versions shown on both sides always match.
- **Back to the previous page** in the request detail header is now a small icon button next to the breadcrumb.

## v0.8.7

### Improvements

- If you are on the Apps page when an install finishes, it switches to **Installed** and opens that app's getting-started guide, so the initial account or setup token is right there. The guide entry on each **Installed** row is now a labeled **Getting started** button instead of a small rocket icon.
- **Access by domain** on an **Installed** row no longer jumps to the host's Network page; the add-site dialog opens right on the Apps page. If the host has neither Caddy nor Nginx yet, or its login account lacks root, the dialog says so and offers a button to the Network page.
- Lumibox in the app catalog is updated to 0.1.4: pages before sign-in, including the create-administrator page, show Lumibox's name and icon in the browser tab.

## v0.8.6

### Improved

- Lumibox in the app catalog is updated to 0.1.3: setup now uses a token instead of a link with an address. Opening Lumibox's getting-started guide reads and shows the setup token right away, with a copy button; enter it on Lumibox's create-administrator page.

## v0.8.5

### Improved

- Lumibox in the app catalog is updated to 0.1.2: the setup page explains where to find the link and accepts the whole link pasted in. Instances on 0.1.1 show an update under Installed.

### Fixed

- "Check now" on the Apps page queries the image registries on the spot instead of using versions and tag lists cached hours earlier, so a release published upstream moments ago shows up right away.

## v0.8.4

### Added

- **Lumibox** in the app catalog: a self-hosted drive that mounts local folders, object storage and online drives into one tree, with online previews, sharing and WebDAV. It runs as a non-root user and has no initial password; after installing, click "Read setup link" in the getting-started guide and open the link to create the administrator. The Installed list has an "Open panel" button for it.

## v0.8.3

### Improved

- The light spots on the left of the sign-in pages become a flowing glow: soft colour blobs that drift slowly behind a frosted-glass layer with a faint grain. They stay still when the system asks for reduced motion. The panel and unified sign-in pages match.
- The sign-in pages no longer show any mark in the top-left corner.

## v0.8.2

### Improved

- The panel and unified sign-in pages show only a neutral mark in the top-left corner, no longer the domain or IP address.
- The light spots on the left of the sign-in pages scale with the window, so on large screens they no longer sit only in the corners.

## v0.8.1

### Improved

- The panel's sign-in page uses the same split layout as the unified sign-in page: a dark brand area on the left and the form on the right, with only the form on narrow screens. Its wording is now neutral and shows only the domain, no longer “Sign in to Hostower” or a description of the panel.

## v0.8.0

### Added

- Unified sign-in page: Authelia's sign-in page is replaced by a Hostower design (split layout, the panel's fonts, seven languages) covering sign-in (passkey or password), two-step verification, the signed-in page, setting up and managing one-time codes and passkeys, sign-out and OIDC authorization. Only the look changes: Authelia still handles sign-in, two-step verification and sessions. Before sign-in the page doesn't reveal what's behind it or which apps are connected. You can switch back to Authelia's built-in page in the unified sign-in settings.

### Improved

- The FAQ gains an entry on Authelia's verification code not arriving by email, and the setup guide now gives the correct command to read it.

### Upgrade notes

- After upgrading the panel, update Authelia to 4.39.28-1 under “Installed” to get the new sign-in page: the instance gains a sign-in page container (Hostower's own image) that now listens on the published port, so your site's address and port stay the same. Changing the unified sign-in settings before updating asks you to update first.
- After the update, Authelia's container is named “<instance>-authelia”: read the verification code with `sudo docker exec authelia-authelia cat /config/notification.txt` (use your instance name if it isn't authelia).

## v0.7.1

### Improved

- 3x-ui in the app catalog is updated to v3.12.0.
- “Installed” now points out versions that upstream has released within the same major version but the catalog doesn't include yet (for example “Upstream has v3.12.0”); previously only new major versions were shown. This is only a hint: one-click updates wait for the catalog.

### Fixed

- The inputs for “Paths without sign-in” on sites and for callback addresses in unified sign-in were squeezed into one line, hiding multi-line content.

### Upgrade notes

- Before moving 3x-ui to 3.12, check its Xray template: the new core refuses unencrypted VLESS or Trojan outbounds to addresses such as `100.64.0.0/10` (including Tailscale addresses) or `198.18.0.0/15`, and does not start if one exists. Add encryption to it or point it at a private address first. After the upgrade every admin must sign in again once. <!-- hygiene:allow 上游说明里的网段 -->

## v0.7.0

### Added

- Unified sign-in: Authelia joins the app catalog. One account (password plus one-time code, or a passkey) signs you in to the panel and your apps. Under “Installed” → “Unified sign-in” you set the sign-in requirement (two steps by default, or one), whether a passkey alone may sign in, and register connected apps (OIDC); the panel itself can be connected in one click. These settings are approved as high-risk operations and are validated inside the container before they take effect. Client secrets come from app secrets and are hashed inside the container before they are stored; no plaintext stays on the host.
- “Require sign-in” for sites: sites on the Network tab (Caddy and Nginx) can require signing in through Authelia first, which suits apps such as 3x-ui that lack a strong sign-in of their own; paths used by clients, such as subscription links and WebDAV, can be left open. User-info headers sent by the client are removed. HTTPS domains only.

### Changed

- In the app catalog, Gemini CLI is replaced by Google's Antigravity CLI (`agy`): the single program Google publishes is downloaded at a pinned version and placed in `~/.local/bin` only after its SHA-512 checks out, with no sudo and no Node.js. The Environment tab now detects `agy` too; Gemini CLI is still detected, and Agent collaboration can still dispatch to it.
- The approval reason for a declared level now reads “Level declared at submission” (it used to say “Level declared by the snippet”).

### Upgrade notes

- Gemini CLI installs made from the app catalog earlier keep working; the catalog just no longer offers it or its updates.
- Sites with “Require sign-in” depend on Authelia: if it stops or breaks, those sites stop opening (nothing is let through). Don't leave single sign-on as the panel's only sign-in method.

## v0.6.1

### Improved

- The app catalog shows the official icons of Gemini CLI, Ollama, n8n, New API, OpenClaw and Hermes Agent.

## v0.6.0

### Added

- Host approval modes: under “Settings → Security → Host approval modes”, set hosts to “Ask”, “Auto” or “Full access” so that requests submitted by AI assistants (the MCP entry) wait less for a person. In “Auto” the AI's L1 runs directly; in “Full access” both L1 and L2 run directly (only L1 when “L2 needs two people” is on); a request runs directly only if every host it touches allows it. There is a default mode and each host can be set individually; the host the panel runs on is always “Ask” unless set individually. Only the owner can change modes, after verifying on the spot, and every change is audited; requests run this way are shown in their details and in the audit log as “policy approval”, naming each host's mode and who set it when.
- OpenClaw and Hermes Agent in the app catalog: install them on hosts and configure the model provider, model and API key (merged into their own configuration; other settings are left alone). Hermes Agent is installed with the upstream installer script (pinned to this version and checked before it runs) and takes about 2.6 GB; on the few systems that lack libatomic, install it as root first.
- Agent collaboration can dispatch tasks to OpenClaw and Hermes Agent. OpenClaw is read-only by default and, when ticked, only allows changes inside the working directory; Hermes Agent has no read-only mode, so tasks sent to it always require L2 approval.
- The MCP access page has examples for OpenClaw and Hermes Agent; `list_hosts` now includes each host's mode.

### Changed

- L3 (the most dangerous operations) is no longer refused outright; it waits for approval instead: only the owner can approve it on the web page, after verifying their identity on the spot and typing the confirmation. The chat and MCP entries cannot approve it, and no mode ever runs it automatically. Reading files such as private keys is still refused outright.
- The ops role can still approve only up to L2, so it cannot approve L3.

### Upgrade notes

- After upgrading every host is in “Ask” mode and behaves as before; requests submitted by AI run directly only after you raise a host's mode.
- Think before setting a host to “Full access”: if malicious text in a web page or log leads the AI astray, it can do anything that host's login account can do (except L3), with nobody looking before it runs. Only use it for test machines and machines you can rebuild at any time.

## v0.5.9

### Added

- **This device** speed tests can cover several hosts at once: in direct mode, tick up to 8 hosts and approve once; the browser tests them one after another and the panel shows a comparison table with latency, download, upload, latency during download, return retransmission rate and return line, marking the host with the lowest latency.
- Two line-quality metrics: latency while downloading and uploading (how much latency rises when the link is saturated), and, in direct mode, the return retransmission rate (the share of segments the host had to resend while you download, read from its TCP connections; the more loss on the return path, the higher it is).
- The return route now probes every hop 5 times, and the report gains a per-hop loss column that shows which segment has the problem.
- Each test is labelled with the network it was run from (region and carrier): shown in the history, and the Speed test page lists the latest result for every network × host pair, making it easy to compare home, office and mobile networks. It uses the same region lookup as route hops; the owner can turn it off on the Speed test page.

### Changed

- Removed pasting a forward route into the report: the forward path (this device to the host) cannot be traced from a browser, so the report shows only the return route and says why. Forward routes pasted earlier are no longer shown.

### Upgrade notes

- The database schema goes to 20; it migrates automatically on upgrade.
- When a batch includes a host with higher sensitivity, the whole request is approved at the highest level.

## v0.5.8

### Added

- Sites can be edited: the site list on the Network tab has an **Edit** button for changing the site type, forward target, HTTPS mode and options without removing and re-adding the site. The new configuration is validated first; if validation or reload fails, the previous configuration is restored automatically and the existing site is unaffected. A copy of the previous configuration is kept on the host (`.prev`). The domain and public port cannot be changed: add another site, then remove the old one.
- After the panel is upgraded, pages that are still open show a banner asking you to refresh: previously, after an automatic upgrade the version shown in the corner was already the new one while new features stayed invisible until the page was reloaded.

### Changed

- The panel's default listen port changes from 18443 to 8693 (install script, Docker images, compose examples and documentation all follow).

### Upgrade notes

- Existing panels keep their port: if you never set a listen address under **Settings → Panel**, the upgrade pins it to the previous `127.0.0.1:18443` (the database schema goes to 19 and migrates automatically). Change it under **Settings → Panel** if you want the new port.
- Docker deployments: the listen port inside the image is now 8693. If you keep an older compose file, change the port mapping from `18443:18443` to `8693:8693` (or `127.0.0.1:18443:8693` to keep the host-side port); deployments that set `HOSTOWER_LISTEN` themselves are unaffected.

## v0.5.7

### Added

- The Speed test page has **This device ↔ host**: it treats the device you are viewing the panel on (a phone at home, at work or on the go) as a node, measures latency, jitter, download and upload between it and any host, and traces the route from that host back to it, showing which carrier line the return path takes and every hop.
  - Direct to a host: a temporary speed test service is started on the chosen host (needs python3; default port 28080, changeable) and the browser opens a separate page that connects to it directly, without going through the panel. The service only accepts the address carrying a one-time token, waits at most two minutes and exits when the test is done. Opening a port is a change (L1) and needs approval; the host's firewall and the cloud provider's security group must allow the port. The test page uses HTTP, so the browser may warn that it is not secure.
  - To the panel: the browser exchanges data with the panel to measure speed, and the return route can be traced from any host; tracing and pinging only, no approval needed.
  - The forward route (this device → server) cannot be traced from a browser: paste the output of `tracert`, `traceroute`, `tracepath` or `mtr` into the report and the line and hops are identified the same way.
  - The report also shows latency and packet loss when pinging the device from the host, and the protocol and connection type (Wi‑Fi, cellular) reported by the browser. These results appear in the speed test history but do not count as the host's own latest result.

### Upgrade notes

- The database schema goes to 18 (one new table); it migrates automatically on upgrade.

## v0.5.6

### Added

- The Network tab supports Tailscale: one-click install (official package repository), join a network, change settings (name on the network, DNS, subnet routes, Tailscale SSH), disconnect and log out, and it shows the host's private address and network. Joining works by logging in from the browser (the request output gives the login link) or with an auth key stored as an app secret; the key never appears in commands, requests or the audit log. All of these are high-risk operations (L2) that require re-verification on approval; when Hostower itself reaches the host over Tailscale, disconnect and log out are not offered.
- A site's reverse proxy can forward to another host: when adding a site, **Forward to** can be another host from the inventory, or an IPv4 address or host name. Use a host with a good route as the entry point for a service on another host; when that host has joined Tailscale its private address is listed, and the hop between the two is encrypted.

### Improved

- The **Disks** row on the host page no longer draws a thick blue frame around the whole card when it has keyboard focus.

## v0.5.5

### Added

- The built-in local host (`local`) can switch its connection to SSH under **Edit** (the address must be `127.0.0.1` or `localhost`, with a credential), and can switch back to the direct local connection at any time. When the service sets `NoNewPrivileges` and the direct connection cannot escalate, an account that can sudo now manages the firewall and sites on this same host, without adding the machine a second time.
- After putting an app behind a reverse proxy, **Open panel** opens the site's address automatically: it applies when a site added by Hostower on that host proxies to the app's port and no panel address has been set; a panel address you set still wins.

### Improved

- The tabs on the Apps page are now Installed, Catalog, Environment, and the page opens on **Installed**.

## v0.5.4

### Improved

- Returning to the overview shows the traffic ranking at once from the last data and swaps in fresh data when it arrives; it used to appear only after the request returned, leaving a gap when the panel is far away.
- The settings page does the same: on reopening, every card appears at once instead of popping in one by one and pushing the page around.

### Fixed

- Opening **Approvals** from the navigation no longer shows "Back to the previous page" at the top. The button appears only when submitting several requests at once took you there automatically.

## v0.5.3

### Improved

- The add-site dialog has a new **Public port** field: it shows the default as soon as the dialog opens (443 for HTTPS, 80 for HTTP only), so the port no longer has to be written into the address. When 443 is already held by another program (for example 3x-ui's Xray), the field is prefilled with a free port; switching back to the occupied port names the program holding it and offers a one-click replacement.

## v0.5.2

### Improved

- When adding a site, if the port it needs (443 by default) is already held by another program (for example 3x-ui's Xray), the site is no longer added: when the program can be identified, the preview says so and suggests writing the address with a port (for example `app.example.com:8443`); when it cannot, the first step of the command checks again and changes nothing if the port is taken.
- If reloading Caddy or Nginx fails after adding a site, the new site is withdrawn automatically, the log is shown, and the service is restored to its previous configuration. Previously the site file stayed in place and Caddy remained stuck in “reloading”, which had to be fixed by hand on the host.
- Caddy and Nginx are no longer shown as “Not running” while they are reloading their configuration.

### Fixed

- When the network dropped silently (a network change, a restart of the proxy in front, or after the computer slept), the page kept showing “Live” while receiving no updates, and requests stayed at “Running”. The page now shows “Reconnecting…” and reconnects on its own after 45 seconds without a message from the server.

## v0.5.1

### Added

- Host **Network** page: when Caddy or Nginx is installed but not running, a **Start** button appears next to the status (previewed and approved as usual). Previously the page only said “Not running” and you had to run the command yourself.

### Improved

- Adding or removing a site now also starts Caddy or Nginx if it is not running; previously that step failed and left behind a site that could not be reached.
- When starting or reloading Caddy or Nginx fails, the request output includes the service's recent log, so the cause is visible right away (usually another program holding port 80 or 443).
- On the **Network** page, after you submit an install of Caddy, Nginx or Fail2ban, or enable the firewall, the button turns into “Awaiting approval” / “Installing…” and links back to that request, so it cannot be submitted twice.
- The description of **Listen port** under **Settings → Panel** now makes clear that it is the port Hostower itself listens on; behind a reverse proxy, the port you use in the browser is the one in the public URL.
- FAQ additions: what to check when an AI assistant cannot connect over MCP (an untrusted self-signed certificate, Codex not seeing the token environment variable), and what to do when the Sites card says “Not running”.

### Fixed

- When a command finished very quickly, the request stayed at “Running” on the page until a refresh.

## v0.5.0

### Added

- **MCP access**: AI assistants such as Claude Code and Codex can connect to the panel's `/mcp` over MCP (Model Context Protocol) to list hosts and metrics, estimate a command's level, submit commands, and check or cancel the requests they submitted. Their commands are classified as usual: read-only ones run directly, the rest wait for a person to approve them in the web UI. The AI cannot approve, and there are no terminal, file, credential or settings tools. The owner issues tokens under **Settings → Security → MCP access**; a token is shown once, can have an expiry and can be revoked at any time. Every call is audited with the entry `mcp`.
- **Resource alerts**: a notification is sent when any mount point is above 90% for 5 minutes, memory is above 90% for 5 minutes, or CPU is above 90% for 10 minutes, and a recovery notice once it has stayed below the recovery line for 5 minutes, so it does not flap around the threshold. It only uses the samples already collected and runs nothing new on the host; existing notification channels subscribe to the three new events automatically, and alerts are not resent after a panel restart.

### Improved

- The script downloaded on first visit (and the first visit after each upgrade) dropped from about 2.5 MB to about 250 KB: only the current language's dictionary is downloaded, and static files are sent compressed.
- The "Runs, last 24h" and "Pending approval" cards on the overview now state the outcome (All succeeded, N failed, All clear) instead of following the number with "No failures" / "Nothing waiting".
- The egress column of the environment table labels both IPv4 and IPv6, with the IP on hover; previously only v6 was labeled, which looked as if hosts had IPv6 only.

### Fixed

- A thin line briefly appeared when switching to the Snippets page.

## v0.4.3

### Added

- Apps with a web panel under Apps → Installed (OpenList, 3x-ui, Uptime Kuma, Portainer, LiteLLM, Open WebUI, New API, n8n) get an **Open panel** button that opens it in a new tab. The address is built from the instance's current listen address and port, so it follows changes made in **Edit settings**; if the app only listens on 127.0.0.1 you are asked to set a panel address first.
- The **Panel address** next to it can be set per instance: override the port and path (for example the panel port and path changed inside 3x-ui), enter a full address (sites on the Network page that already reverse-proxy to that port are listed and fill in with one click), or go through an SSH tunnel (the page shows an `ssh -N -L` command and the button opens the local port). Only the owner can change it; it does not touch the host, every change is audited, and the address cannot contain a username, password, query or fragment.

### Fixed

- After a page sat open for a long time or the computer woke from sleep, the traffic card sometimes showed "Cannot reach the tower" until the page was reloaded.

## v0.4.2

### Improved

- Hosts on the collaboration map are now circles like the control tower: the arc of the outer load ring is CPU usage (yellow above 70%, red above 90%), the small server lights inside show online, running or offline, and the line under the name spells out CPU or "Waiting for approval" / "Offline"; assistants sit on the right of the circle and gateways on the left, and links stop outside the ring.
- The collaboration map is shown at most at its natural size and centered, so icons and text no longer grow on wide screens.

### Fixed

- The task and summary boxes were only one line tall with the text squeezed together; they are multi-line again.
- The letter inside an assistant's round badge sat off-center with some system fonts.

## v0.4.1

### Improved

- After approving or denying, you are taken back to the page the operation was submitted from (host details, containers, apps, network, files, Agents) instead of having to find it again from the overview; approving from the Approvals list returns to the list so you can approve the next one. Run, Snippets and opening a terminal still stay on the request page to show the output.
- Back on the original page, the container list, installed apps, network settings and file list refresh by themselves when the related request finishes; updating the enhanced collector first shows "Installing…" and then the new version.

## v0.4.0

### Added

- Agent collaboration (a new page in the sidebar):
  - Dispatch a task: hand the same task to Claude Code, Codex CLI or Gemini CLI on several hosts, each working on its own host. Read-only by default; you can allow edits inside the working directory only. Dispatching is one request and runs only after approval.
  - Compare results side by side, then "Summarize": the outputs of all hosts are combined and given to the assistant on one host to compare and summarize (also a request).
  - Collaboration map: a live picture of the tower and the hosts. Operations fly along the lines like small packets (colored by agent task, file distribution, app install and other commands), busy assistants bob with a "…" bubble, flowing links show which LiteLLM / New API gateway an assistant calls models through, and hosts waiting for approval flash a question mark. Animations stop when the system asks for reduced motion.
  - Assistants and gateways per host: which assistants are installed, which model provider they use, which gateway they go through and how many tasks they ran recently.
- Risk levels: running an AI coding assistant normally is a change (L1); skipping permission prompts or the sandbox (`--dangerously-skip-permissions`, `--yolo`, `--sandbox danger-full-access` and so on), or arguments that cannot be fully seen, are high risk (L2).
- Environment check:
  - Egress IP is now shown in two columns, IPv4 and IPv6, each with its own ownership, type, risk score and proxy flag (before, hosts with IPv6 only showed the IPv6 egress).
  - New "AI services: region and anti-abuse": which region ChatGPT, Claude and Google put the host in and whether it is within their usual service regions; whether the ChatGPT website demands a CAPTCHA, whether Google search treats the host as unusual traffic, and whether the IP location matches the region the AI services see. The Apps → Environment table gains a column for these signals.

### Fixed

- Risk levels: prefixing a command with `command` / `builtin` (e.g. `command rm -rf /`) turned L3 into L1, and paths such as `/etc/./shadow` or `/proc/self/root/etc/shadow` slipped past the private-key and credential rules as read-only. Both are now classified as written.
- A host that accepted the connection but never finished the SSH handshake left requests "running" forever; file reads and writes did not stop on timeout or when the browser disconnected; a silently dropped network kept being reused as a dead connection.
- Running on many hosts re-saved the entire output every time one host finished, slowing down other commands running at the same time.
- Uploaded files are re-checked against their content digest before running (previously only the size).
- When the image registry or npm was unreachable, opening the Apps page waited for a timeout per app; automatic update requests could resubmit a version that had been denied.
- Web UI: the Agents page went blank when a snippet's name started with "agent"; the Installed list failed with more than 50 hosts; data from the previous session stayed in memory after signing out; a long-open page kept growing its request list and output cache; every output chunk re-rendered every output box on the page.

### Improved

- README screenshots now show the current interface.

## v0.3.0

### Added

- File sync (a new page in the sidebar):
  - Distribute to hosts: drag files onto the page, pick a target directory and hosts (all, filtered by tag, or one by one), up to 20 files at a time. Each file is one request and is written to the same directory on the chosen hosts after approval; risk levels, approval and audit work the same as for typed commands.
  - Collect from hosts: find files on several hosts by directory and file-name pattern (wildcards such as `*.log`), preview the list, then download them as one archive laid out as "host name/file path". Finding is a read-only query, every downloaded file is audited, and private keys and credential files still cannot be read.

## v0.2.0

### Added

- Getting-started guide for apps: after an app is installed, click the rocket icon under Apps → Installed to see its address (clickable), what the initial account is and the next few steps, without logging in to the host to dig through logs. A successful install request links to it as well. Apps that only listen on the host itself say that a reverse proxy is needed.
- Read the initial account: 3x-ui generates a random username and password on first start and prints them once in its log; the guide can now read that line for you (a single read-only query; the result is shown, not stored).
- New apps in the catalog: OpenList, Open WebUI, LiteLLM, New API, Ollama, n8n and Gemini CLI, plus a new Storage category. OpenList's admin password and LiteLLM's master key are set from app secrets at install time. LiteLLM and New API come with their own dashboards for per-key token usage.
- Environment check per host: a new Environment tab on the host page.
  - Egress IP: address, location, operator, type (data center, residential, business and so on), whether it is flagged as a proxy, a risk score, and whether there is IPv6 egress.
  - LLM APIs: whether OpenAI, Anthropic (Claude), Google Gemini, xAI and DeepSeek can be used (available, restricted, unreachable).
  - Websites and streaming: whether Google, YouTube, Netflix, Disney+, Prime Video, Spotify, TikTok, Facebook, Instagram, X, Telegram, Discord, Reddit, the ChatGPT and Gemini web apps, GitHub, Docker Hub, npm and Wikipedia open; YouTube and Netflix show which region the host lands in, and Netflix also tells whether non-original titles are available.
  - Which AI command-line tools (Claude Code, Codex CLI, Gemini CLI and others, with version and sign-in state) and runtimes are installed; missing ones link straight to installation.
- Apps → Environment: one table for all hosts, showing each host's egress type and risk score, which model APIs it can use, which region common sites put it in, and which AI command-line tools it has.

- Install progress: the request page of an app install shows a progress track with the current step (prepare, download, create, start, done) and, while images download, how many layers are finished; a running request has a moving highlight on top. Animations are off when the system asks for reduced motion.

### Improved

- On phones the bottom bar keeps only Overview, Run, Approvals and Apps; the other pages (Activity, Containers, Speed test, Snippets, Credentials, Audit, Settings) move into More.
- Operations that need approval (installing apps, opening ports, changing sites and so on) take you to the request page after submitting: the request and approvals pages now have a "Back to the previous page" button, and a finished request offers it too, so you no longer depend on the browser's back button.
- The Installed list shows an Open link for apps that are reachable from outside; catalog cards link to the official documentation.
- Corrected the 3x-ui notes: the panel listens on port 2053 by default and the initial account is not fixed.

## v0.1.7

### Fixes

- With the page left open, after the network dropped and came back the traffic card and metric history could keep showing "Cannot reach the tower" for up to a minute; they now reload as soon as the live connection is restored.

## v0.1.6

### Fixes

- After a network drop or the computer sleeping, a host's traffic card could keep showing "Could not read traffic: Cannot reach the tower" for a long time; the traffic card, traffic ranking, this-machine card and metric history now reload as soon as the tab becomes visible or the network comes back.

## v0.1.5

### Fixes

- After the page sat idle for a long time (computer asleep, network dropped for a while) it could stay on "Reconnecting" and stack up "Cannot reach the tower" toasts; it now reconnects as soon as the network comes back or the tab becomes visible, returns to the sign-in page if the session has expired, and no longer repeats the same toast.
- On a host's page, the network and disk I/O cards' headline number, legend and min/avg/max did not agree: the legend now shows the latest sample like the headline, and min/avg/max are computed on the combined total (previously only inbound or read).

## v0.1.4

### Fixes

- After installing or starting Fail2ban from the Network tab, the final status check could fail with "Failed to access socket path" and mark the operation as failed even though it had succeeded; it now waits until Fail2ban responds before checking.

## v0.1.3

### New

- Monthly traffic quota per host: set the allowance (GB/TB), billing mode (outbound only, inbound only, sum, or the larger of the two), monthly reset day and an optional single interface, and calibrate against the provider's panel. The host page shows usage this cycle, days left, projected end-of-cycle usage and daily/monthly bar charts; the overview shows a progress bar and a traffic ranking.
- Traffic alerts: one notification through the existing channels when usage reaches a set percentage, and one when the current pace is projected to exceed the quota; each fires at most once per level per cycle.
- New read-only chat bot command `/traffic`.

### Improvements

- Network rates and monthly traffic count only uplink interfaces: traffic on tunnels, bridges, VLAN sub-interfaces and bond members is no longer counted twice.
- In the dark theme, tabs and segmented buttons now look like a macOS segmented control.

### Fixes

- When the service running Hostower forbids privilege escalation (systemd NoNewPrivileges), removing an app together with its data failed because files written by the container could not be deleted; a temporary container now deletes them.
- After a page sat idle for a long time, the browser could reuse a connection the network had silently dropped, leaving parts of the page blank; read-only requests now retry once on a network error.

## v0.1.2

### New

- The Network tab of a host can manage Nginx and Caddy reverse-proxy sites: three HTTPS modes, certificate list and renewal, and access and error logs; the configuration is validated before it is written.
- The same tab installs and configures Fail2ban: enable SSH protection, set ban time and retry count, and view and unban blocked IPs. Because Fail2ban controls the firewall, every change other than viewing needs approval with on-the-spot verification in the web UI.

### Improvements

- "Listening ports" is now a table grouped by source: one row for host processes and one per container. Container ports that bypass the firewall are flagged once, with the advice to bind them to 127.0.0.1.

## v0.1.1

### Fixes

- When the sign-in session expires, the page no longer sits on "Reconnecting…": a dropped live connection now checks the session and returns to the sign-in page if it has expired.
- If refreshing a host's history charts fails (network drop, SSH tunnel closed, expired session), the charts are no longer wiped to "Not enough history"; the data already shown stays and the reason is displayed, and the history is fetched again as soon as the tab is visible or the network is back.
- Failures to write metric history to the database are now logged instead of being dropped silently.

## v0.1.0

The first release.

### Security kernel

- Every entry point goes through one path: classify → approve → execute → audit. Levels only ever go up; nobody can allow L3.
- The rule engine classifies each command from the shell syntax tree, and its behavior is pinned by a test table; rule packs can only tighten.
- Approvals are bound to a digest of what will run; L2 needs on-the-spot Passkey or authenticator verification in the web UI; when an AI submits a request, a person must approve it.
- The audit log uses a hash chain and database triggers against tampering, keeps a JSONL file copy and can be verified offline; optional archive-then-prune.
- Credentials are envelope-encrypted, and only `ref:<name>` ever appears elsewhere.

### Hosts and monitoring

- Hosts are managed over SSH with nothing to install; a built-in local host; add, edit, delete and reconnect hosts from the UI.
- One long-lived SSH connection per host streams a sample every 5 seconds, including per-container usage; history is kept on disk with adjustable retention.
- Optional enhanced collector: one-click install from the panel (through approval), adds a process ranking, and takes effect within seconds of installing or uninstalling.

### Operations

- Run commands with streaming output; batches, rolling runs, dry runs, stop on error; parameterized Snippets.
- Interactive terminal: approved as L2 and fully recorded.
- Browse, search, preview (images, PDF, Markdown, CSV, Office documents), edit, upload and download files.

### Containers and apps

- Manage containers and images, deploy or update by image, registry logins, image archive import; images with fixed version tags show newer versions within the same major version.
- App catalog: Docker Compose apps and npm CLI tools; AI coding tools can be configured with a model provider (DeepSeek Harness supports third-party providers and custom model endpoints).
- Hosts without Docker or Docker Compose can install it from the UI (from Docker's official repositories, per OS).

### Other

- Sign-in: Passkeys, passwords (with optional authenticator codes), OIDC single sign-on.
- Notifications: Telegram, Feishu/Lark, Discord, email; Telegram direct-message commands.
- Speed test: latency, download, upload, with optional traceroutes; guesses the carrier route from backbone prefixes and autonomous systems (China Telecom CN2 GIA/GT, 163, CTGNet; China Unicom 9929/4837; China Mobile CMIN2/CMI/CMNET), and marks the long-haul segment and hop locations that may be wrong.
- Signed self-update; three deployment methods: default image, host-mode image, binary.
- The interface comes in seven languages with light and dark themes.
