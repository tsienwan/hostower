# FAQ

[简体中文](faq.md) | [繁體中文](faq.zh-TW.md) | **English** | [日本語](faq.ja.md) | [한국어](faq.ko.md) | [Français](faq.fr.md) | [Deutsch](faq.de.md)

The most common problems and tips when connecting hosts, installing Docker and installing apps. Host names and addresses in the examples are placeholders; replace them with your own.

- [Approvals and tiers](#approvals-and-tiers)
- [Connecting hosts](#connecting-hosts)
- [sudo](#sudo)
- [Docker and container apps](#docker-and-container-apps)
- [Sites, certificates and Fail2ban](#sites-certificates-and-fail2ban)
- [Networking: Tailscale and WireGuard](#networking-tailscale-and-wireguard)
- [Enhanced collector](#enhanced-collector)
- [Traffic quotas](#traffic-quotas)
- [Resource alerts](#resource-alerts)
- [Speed test and leak check](#speed-test-and-leak-check)
- [Updating Hostower](#updating-hostower)

---

## Approvals and tiers

### Do I still have to approve every operation I submit on a page myself?

You no longer have to go to the request page. After you click **Submit** on a page:

- **L1 (changes)** run right away. You can turn this off under **Settings → Security → Your own operations** on this device; a confirmation then appears first.
- **L2 (high risk)** opens a confirmation in place: type the host name, verify with your passkey or authenticator code, and it runs while you stay on the same page.
- **L3 (most dangerous)** still has to be reviewed item by item and approved on the request page.

The audit log still records who approved. Read-only operations (L0) already run directly.

### Can operations submitted by AI run without my approval?

Yes, by setting a **tier** per host (**Settings → Security → Host tiers**):

- **Ask** (default): every change submitted by AI waits for you.
- **Auto**: L1 submitted by AI runs directly; L2 still waits for you.
- **Full**: L1 and L2 submitted by AI both run directly.

Requests run by tier are recorded in the audit log as **policy approval**, with who set each host's tier and when. L3 never runs automatically at any tier, and AI cannot approve on your behalf: the MCP and chat entry points have no approval tool. Only use **Full** on test machines you can rebuild at any time.

Different assistants on the same host can differ too, for example **Ask** for Claude Code and **Auto** for a monitoring assistant: under **Settings → Security → Assistant approval modes**, each row is an assistant (one token), followed by its default and the mode in effect on each host; click one to change it. With many hosts, only those set separately are listed and the rest are under **N more**. Each assistant uses the first one that is set: its setting for that host → its default → the host's mode; the panel's own host is not affected by assistant defaults. Once you have verified your identity, you can keep changing others for a few minutes without verifying again. Revoking an assistant's token clears its settings (they are kept when one-click connect issues a new token).

### How do I run a command on a schedule? What if nobody is around to approve it?

Create a task on the **Schedules** page: choose the time (five-field cron, for example `30 3 * * *` is 03:30 every day), the time zone and the hosts, and write one command. Only the owner can create tasks. When the time comes, the command is classified and audited exactly like a manual request.

**Saving is approving**:

- **Read-only (L0)**: save it and it runs on time.
- **Changes the host (L1, L2)**: you verify your identity once when saving; from then on it runs on time without per-run approval, and the audit log records "Released by advance approval" with who approved it and when.
- **Forbidden (L3)**: cannot be made a scheduled task.

The approval is bound to the content: changing the time, zone, hosts or command asks you to verify again, and the approval then covers the changed content. Renaming, disabling or enabling needs no verification. You can **Revoke approval** on the task card; after that each run creates a request that waits for approval.

A run is skipped while the previous run's request has not finished; runs missed while the panel was down are not replayed; nothing is triggered while execution is paused.

“Recent runs” on the task card shows the last 10 results. Open it to see the last 20 with their time, duration, reason for failure and request; two or more failures in a row are flagged. To try a task first, use “Run now”: it submits the saved command as a request of your own, approved like any manual one, and does not affect the schedule. It also works for disabled tasks.

A task is one command. To do several things, write `a && b`, or put them in a script on the host and call it (which also means trusting whoever can edit that script).

### Which operations are L3? AI keeps getting stuck on L3 when installing software

Only these kinds are L3, and routine operations rarely hit them:

- **Destroying the system**: `rm -rf /`, deleting or moving critical system directories such as `/etc`, recursively changing their permissions.
- **Rewriting disks**: `dd` to a block device, `mkfs`, `wipefs`, `fdisk`, `parted`.
- **Reading or sending out secrets**: SSH private keys, `/etc/shadow`, certificate private keys, cloud credentials, WireGuard private keys.
- **Running downloaded content directly**: `curl … | sh`, `bash <(curl …)`.
- **Fork bombs**.

The one you are most likely to hit is running downloaded content directly, because many official install commands are written that way. Submitting it in separate steps is not L3: download it to a file with `curl -fsSL -o /tmp/install.sh https://…` (L1), review it with `cat /tmp/install.sh` (L0), then submit `sh /tmp/install.sh` (L1). The MCP instructions already tell AI to do this; on hosts set to **Auto** or **Full**, these steps run directly by policy.

## Connecting hosts

### Why can't an SSH credential use root?

Hostower holds "the keys to every host", so each host needs one more gate that Hostower itself cannot open:

1. **Limit the damage if the panel is compromised**: if the database and master key leak, an attacker gets the private keys Hostower stores. A root key means full control of the host; a restricted account can only do what sudo allows.
2. **Classification can never be perfect**: the risk engine has to parse shell, and there may always be a bypass nobody thought of. sudo restrictions are enforced by the host's own system — an independent second line of defense.
3. **The interactive terminal is not classified command by command**: opening a terminal needs an L2 approval and is fully recorded, but the commands typed inside are not classified one by one. Logged in as root, anything goes once it is approved.
4. **Operational practice**: many systems forbid root SSH logins by default; with a dedicated account, the host's `auth.log` and sudo log show exactly what Hostower did.

This is a hard rule: a user name of `root` is rejected outright.

### My new server only has a root password or key. Can I onboard it from the panel?

Yes. In **Add host**, set **Host sign-in** to **Onboard a new server with root** and enter the address and root's password (or private key). Hostower then:

1. generates a new key for this host and stores it as credential `ssh/<host name>` with login user `hostower`;
2. adds the host and submits an onboarding request (high risk, L2): create the account `hostower`, install the new key's public key, set up passwordless sudo (checked with `visudo` first), add the host name to `/etc/hosts`, and add the account to the docker group if there is one;
3. after you verify and approve on the web page, signs in with the root credential **this once** to run it, and from then on connects as `hostower`.

The root password or key you enter is used for this one request only: it lives only in the panel's memory and is discarded once the request runs, is denied, or isn't approved within 10 minutes. It is never written to the database, logs or audit (the audit only records that a one-time credential was used and whether it was a password or a key). To retry, enter it again. root's SSH login is left unchanged; whether to disable it is up to you.

### How do I create a dedicated account for Hostower?

On the managed host, as root:

```bash
useradd -m -s /bin/bash hostower
mkdir -p /home/hostower/.ssh
echo 'ssh-ed25519 AAAA… (public key)' >> /home/hostower/.ssh/authorized_keys
chown -R hostower:hostower /home/hostower/.ssh
chmod 700 /home/hostower/.ssh
chmod 600 /home/hostower/.ssh/authorized_keys
```

Then set up sudo (next section), and add an SSH credential under **Credentials** in Hostower: user name `hostower`, and the private key that matches the public key above (the whole block from `-----BEGIN` to `-----END`).

### root can already log in with a key. Does the new account need its own key setup?

Yes. Public keys are per account: each account only trusts the keys in its own `~/.ssh/authorized_keys`, and `/root/.ssh/authorized_keys` applies to root only.

Two ways to do it:

- **Recommended: generate a separate key for Hostower.** Keep using your original key for root; that private key stays with you and is never given to Hostower.

  ```bash
  ssh-keygen -t ed25519 -f hostower_key -N ""
  ```

  Put the contents of `hostower_key.pub` into the hostower account's `authorized_keys`, and the contents of `hostower_key` into the Hostower credential.
- **Quick: copy root's public keys.**

  ```bash
  cp /root/.ssh/authorized_keys /home/hostower/.ssh/
  ```

  The cost: the same private key can log in as both hostower and root, so a leak from Hostower is a root leak. If you do this, set `PermitRootLogin no` in `/etc/ssh/sshd_config` and restart sshd. Before you do, make sure you can log in as hostower and `sudo -i` to root, so you don't lock yourself out.

### I don't remember which public key goes with my private key

Derive it on the computer that has the private key:

```bash
ssh-keygen -y -f private_key_file
```

### Error: `ssh: unable to authenticate, attempted methods [none publickey]`

The network connection works, but the host does not accept this private key. Check, from most to least common:

1. **The public key is not in this account's `authorized_keys`.** Check with `sudo cat /home/hostower/.ssh/authorized_keys`; "No such file or directory" means it was never added.
2. **Permissions are too open**: sshd silently ignores such keys. `.ssh` must be 700 and `authorized_keys` 600, both owned by the account.
3. **Wrong user name**: the user name in the credential must be the account that holds the public key.
4. **The private key was pasted incompletely**: the first or last line is missing, or line breaks were lost.

Test from your own computer:

```bash
ssh -i private_key_file -o IdentitiesOnly=yes hostower@192.0.2.10
```

If that fails too, read the sshd log on the host:

```bash
sudo journalctl -u ssh -u sshd -n 30 --no-pager
```

`bad ownership or modes` means a permission problem; `Invalid user` means a wrong user name. If you can log in but Hostower can't, paste the private key into **Credentials** again.

Once fixed, there is nothing else to do: Hostower reconnects automatically.

### Error: the host key does not match the first connection

Hostower records a host's key on first connection and refuses to connect if it changes later. Someone may be intercepting the connection, or the host may have been reinstalled. Once you have confirmed a reinstall, clear the old record on the machine that runs Hostower:

```bash
hostower hostkey forget web-1
```

### After deleting a host, can I give its name to another machine?

Yes. When you delete a host from its detail page, everything recorded under its name is cleared too: the pinned SSH host key, SSH short-lived certificate state, approval mode, traffic quota and statistics, the alias, alert records, app panel addresses, metrics history and speed test results. A new machine connected under the same name starts fresh: it is not rejected for a mismatched host key and does not inherit the old machine's settings. Request history and the audit log are kept (the audit log is append-only), so the old machine's entries still carry the name. A host that scheduled tasks still target cannot be deleted; change or delete those tasks first so they don't move to the new machine.

### How do I give a host a display name?

Next to the title on the host's detail page there is an "Alias" button. Enter one (up to 32 characters) and save; it takes effect right away. Change or remove it in the same place. Hosts from the config file and the machine running the panel can have one too.

- **Where the alias is shown**: Aleph, notifications, replies from the Telegram bot, and `hostower_host_alias` in the metrics. Notifications waiting for approval say "alias (original name)", so you can tell which machine it is.
- **Where the original name stays**: approvals, commands, terminals, approval modes and audit in the panel. The overview, the host list, the host switcher and the request details show the alias in small text after the original name, and searching for the alias finds the host. When an approval asks you to type the host name, it is still the original one.
- Hosts without an alias show their original name everywhere. In commands to the Telegram bot you can use either name.
- An alias cannot match another host's name or alias. Case, full-width characters and different kinds of dashes make no difference.

---

## sudo

### Should the account have sudo? How do I set it up?

Installing packages, installing Docker and changing the firewall all need root. A non-root account uses `sudo -n` (passwordless; it never waits for a password). Two options:

**Option 1: passwordless sudo for everything (simplest)**

```bash
echo 'hostower ALL=(ALL) NOPASSWD: ALL' > /etc/sudoers.d/hostower
chmod 440 /etc/sudoers.d/hostower
visudo -c
```

Always run `visudo -c` and look for `parsed OK`: a broken sudoers file can disable sudo entirely.

With this, the account is close to root in what it can do. The protection comes from Hostower itself: every change is classified, approved by you and audited. Compared with logging in as root directly, two benefits remain: root SSH logins can be disabled, and the logs show which actions came from Hostower.

**Option 2: allow only some commands (allow list)**

Suitable when Hostower should only do a few things, for example:

```
hostower ALL=(root) NOPASSWD: /usr/bin/systemctl, /usr/bin/journalctl
```

Note that commands such as `env`, `tee`, `docker` and `sh` let you run anything or write any file, so putting them on the list is equivalent to option 1. Features like **Install Docker** need exactly those commands, so they only work with option 1.

**Check that it works:**

```bash
su - hostower -c 'sudo -n true && echo ok'
```

### Older systems report `you must have a tty`

On older systems such as CentOS 7, sudoers may contain `Defaults requiretty`. Turn it off for this account:

```bash
echo 'Defaults:hostower !requiretty' >> /etc/sudoers.d/hostower
visudo -c
```

---

## Docker and container apps

### How do I enable the remote browser in Aleph? Does Hermes need it too?

1. Turn on **Enable remote browser** during Aleph setup. For an existing instance, open **Apps → Installed → Edit settings** and leave its encryption key unchanged. Preview the plan, submit it and complete approval. The host needs Linux with user namespaces and Docker Compose v2. The browser is limited to 1.5 CPUs and 1.5 GiB of memory.
2. In Aleph, open **Settings → Credentials → Publishing accounts**, add a Xiaohongshu or Douyin account, select **Remote browser** and sign in. Hostower connects a separate browser to each instance without opening a new port. Confirm the account and content before publishing.
3. Turning the browser off retains sign-in data. To remove a session, use **Clear remote login** before switching it off. Protect any backup or migration copy of the `creator-profiles` volume, which contains sign-in data.

The Hermes container includes an on-demand browser. Its chat interface setting is independent, and Hermes has no access to Aleph's publishing sessions. If the tool is unavailable, run `docker exec -it <instance> hermes tools` on the host and check permissions for the relevant platform.

![How do I enable the remote browser in Aleph? Does Hermes need it too?](images/screenshots/en/aleph-browser.png)

### How do I give one Hermes assistant access to Aleph resources?

**Link both instances in Hostower.** Use Aleph v0.35.0 and Hermes container template `1.1.1-6`. Once both containers are running, sign in as the Hostower owner. Use separate instances for different users.

1. Open **Apps → Installed**. Choose **Link Hermes** under Aleph or **Link Aleph** under Hermes. Search by host name, alias or container name. Containers on the same host appear first. Check the host and instance names on both sides.
2. Check the connection method and Hermes API key. If no key is selected or the key has changed, select the app secret for this instance. Expand the steps to review the plan. Wait for any replies to finish, then choose **Submit for approval**. Approval recreates both containers.
3. In Aleph, open **Download search → Assistant access** and grant each assistant its own permissions. Wait a minute or two and try a search in a new chat. To unlink the instances, first revoke the relevant assistant grants in Aleph. Open the link from either side, choose **Unbind** and submit for approval.

Linking and unlinking both require L3 approval. Submitting a plan creates a pending request. The owner reviews both instances and the steps on the request page, types the confirmation and verifies once with a passkey or an authenticator code before execution.

**Already paired?** Update the Hermes container template under **Installed** to keep existing links and grants. For standalone Hermes, update the entire plugin directory described below, including `aleph-resources/SKILL.md`, then restart the gateway. The skill provides instructions only. It grants no search or download access.

In Aleph, open **Settings → Skill library → Find and save resources** and select the Hermes instance and assistant. If prompted to update the plugin, update the Hermes container template and refresh the list. If the gateway still uses the old plugin, restart it when idle.

**Resource skill versions** are independent of the plugin version. Each assistant uses its own copy. The plugin supplies the available version, and updates preserve the installation mode.

- Skills installed automatically with a grant update when you reconnect or check the connection. Disconnecting removes only unmodified automatic installations.
- Manually installed skills require manual updates and remain after disconnecting. If you uninstall a skill, reconnecting leaves it off until you install it again manually.
- The plugin leaves user files and edits untouched. It also refuses to downgrade or replace different content under the same version.

**Why did Aleph search again?** To reuse a result, the assistant needs save access and must pass the routing code for the current turn when searching. Update the `aleph-link` plugin to `1.2.1` and the resource skill to `1.0.1`. Search-only access, older clients and expired results still require a new search. Delegated tasks use the receiving assistant’s permissions.

**No save request in the chat?** Check **Downloads** in Aleph before trying again. If you delegate a task, the assistant that saves the resource needs its own grant and must pass back the routing code for this turn. If the code is missing or Aleph cannot verify the instance, review the request in Downloads.

**An existing chat still uses the old instructions?** On versions of Hermes that support prompt refresh, saving an agent in Hostower tells that agent to reload its instructions on the next turn. Chat history stays intact. If the refresh fails, save again. On older versions of Hermes, start a new chat.

**Missing an avatar in Hermes Direct?** Check that Aleph has a chat token for this Hostower, the instances are linked and Hermes is online. Refresh the assistant list. Existing links remain valid. The default assistant uses the Hermes logo. If Aleph cannot match the instance, it shows a consistent local avatar and ignores namesakes on other instances.

**Which address should I use?**

- **Same host.** The containers use a private Docker network for this pair. On a new installation, leave **Trusted Aleph address** blank. No domain is required.
- **Different hosts.** Hostower first looks for a usable tunnel between the hosts. If none is available, set Aleph’s public HTTPS URL. Hostower looks for a single HTTPS reverse proxy on the Hermes host that points to this instance’s API port.
- **Manual entry.** Enter only the Hermes API’s HTTPS base URL, with no path, query or trailing slash. Aleph must already have a connection to this Hermes instance. Both the URL and API key must match that saved connection exactly.

**Keep using direct pairing on older versions.** Existing manual settings are preserved. If Hermes already trusts another address, check Aleph’s public URL first. To keep using direct pairing, edit the Hermes container settings and select or enter a **Trusted Aleph address** that Hermes can reach, such as `https://aleph.example.com`. Once approved, clients holding the instance’s primary API key can manage assistant grants for that address. Connect Aleph to the Hermes API and grant access per assistant. Clearing the address only disables direct pairing. Revoke access in Aleph.

If setup or key rotation is interrupted, retry from the same Aleph instance. Hermes keeps the previous settings until Aleph confirms or cancels the change. Recovery preserves unrelated settings and stops if you edit the managed MCP entry or key variable. Reconnect older profiles that share the default assistant’s variable in Hostower first. A damaged grant record can block other assistants on the same instance until repaired.

**Standalone Hermes.** With Hermes v1.1.1 on Linux, copy the entire [aleph-link directory](../internal/apps/aleph-link) to `$HERMES_HOME/plugins/aleph-link`. Set `HERMES_ALEPH_URL=https://aleph.example.com` in the gateway environment, using your Aleph address. Enable the API server with authentication, run `hermes plugins enable aleph-link` and restart the gateway. Install the plugin in the default profile only. Give each instance its own volume, API key and stable `HERMES_ALEPH_INSTANCE` value, such as `hermes-a`. Cloning a paired volume also copies its identity and keys.

**Why can I chat but get no proactive messages?** Configure model credentials for that assistant. Proactive checks cannot use the default profile’s login or run a command to obtain a key. The assistant’s model receives up to eight recent messages, its persona and excerpts from enabled local memory. It can choose to stay silent. The check uses no tools and writes nothing to Hermes conversations or memory.

With a Hostower chat token, this works only in one-to-one chats with managed Hermes containers. The host must be below high sensitivity and the token’s effective tier on that host must allow L1 operations automatically (Auto or Full). Hostower keeps the checks and results in its request and audit records. Updating the container keeps your proactive messaging settings if you retain its data volume. If you delete and recreate the volume, select the assistant again and exchange a message first.

**Pairing through Hostower**

1. In Aleph’s resource search settings, give each assistant its own grant. **Search only** allows lookups. **Confirm first** requires approval in Aleph before downloading. **Save automatically** allows downloads to an authorized folder. Use a separate Hermes instance per user because assistants in one container share a filesystem.
2. With Aleph v0.15.0 or later, set up the Hostower chat token in Aleph. Choose **Add access** to pick an online Hermes assistant by host and instance, or select **New bot**. The instance and profile distinguish assistants with the same name. Allow pop-ups and choose **Authorize and pair**. Aleph issues the key only after the Hostower owner confirms the source, assistant and permissions. The owner must then approve the connection request. The chat token cannot approve it.

   For older Aleph versions or manual setup, go to **Apps → Installed** and open **Resource connections** for Prowlarr and select the Aleph and Hermes containers by host. You can also start from **Connect Aleph resources** in Hermes. Choose the default assistant or a profile. For another host, select the remote Aleph or enter its reachable HTTPS URL ending in `/agent-resources`. Match the grant’s permissions, save the assistant’s key, preview and submit for approval.
3. Once approved, Hostower verifies permissions, lists tools and tests the connection. Wait for replies to finish. A named profile reloads independently. Changing the default assistant restarts the entire instance. On the same host, Hostower uses a private Docker network and rejoins it during upgrades.

Connection checks ask the local Hermes gateway whether the chosen assistant is ready, then test its configuration and list tools. The displayed grant ID belongs to this test. The gateway does not expose the grant ID used by a running session. Existing chats may retain earlier settings. If pairing stops partway through, check the request first. To rotate the key or change access mode, pair again from the original grant in Aleph. The new key invalidates the old one. Keep the grant and try a search in a new chat.

Before changing the address or deleting the assistant, revoke the grant in Aleph, disconnect here, then delete the app secret separately. If setup was interrupted, choose **Recover interrupted setup**.

### Standalone search adapter

1. Select **Standalone search adapter** in the catalog, choose the Prowlarr host and instance and enter its API key. Local connections need no domain. For other hosts, proxy HTTPS to the local adapter port (default `127.0.0.1:8661`). Forward `/agent-resources` and the `Authorization` header. Enter only the HTTPS base URL in the form.
2. Choose **Add grant**, select the Hermes container by host and pick an assistant. Generate one grant per assistant, up to 32. Each can be revoked separately. Indexers, history and query limits are shared. Preview, submit and approve installation. Use **Connect Hermes** on the adapter to connect and check each assistant. Apply changes in **Edit settings** to add or revoke grants later.
3. Each assistant receives only its own key. Revoke the grant and apply before disconnecting the assistant and deleting its app key. The adapter uses Aleph’s `-search-only` process. To save a result to Lumibox, search again and select it through full Aleph with a save grant.
4. Grant changes require no restart. The adapter and full Aleph use the same assistant connection. Disconnect before switching. Use separate Hermes instances for different users. The two adapter services share a network. If checks fail after restarting one container, restart the whole adapter instance from Hostower.

### Installing an app fails with "this host has no Docker Compose v2"

The host has no Docker, or it has Docker without the `docker compose` plugin. The app install dialog and the Containers page now check first and, if something is missing, show a note with an **Install Docker** button.

- The button creates a request (L1; when the login account isn't root and installs with passwordless sudo, it is also added to the docker group, which makes it L2, and Hostower reconnects automatically afterwards). When approving, you see every command assembled for this specific host; nothing runs until you approve.
- Debian, Ubuntu, Raspbian, the CentOS family (Rocky, AlmaLinux, RHEL) and Fedora install from Docker's official repositories; Alpine, Arch and openSUSE use their own repositories. It never downloads and runs a script (`curl … | sh`).
- If Docker is present and only Compose is missing, only the Compose plugin is installed.
- The account must be root or have passwordless sudo (see the previous section); otherwise there is no button.
- If the system is not recognized, install Docker manually following Docker's official documentation.

### After installing Docker, the Containers page reports `permission denied … docker.sock`

The login account is not in the `docker` group.

**If the account has passwordless sudo, add it from the panel**: the Containers page shows an **[Add to docker group]** button. It creates a request (`sudo -n usermod -aG docker <account>`, L2, approved on the web); after it runs, Hostower reconnects to the host automatically and the new group takes effect right away. The docker group is equivalent to root, but such an account can already run anything as root, so no extra power is granted. When you install Docker from the panel, such an account is added to the docker group at the same time and can use Docker right after.

**If the account has no passwordless sudo**, Hostower does not add it: that would be the panel granting itself more power, so only a person on the host should do it.

1. On the host, as root (you can copy the command from the Containers page):

   ```bash
   usermod -aG docker hostower
   ```

2. Back on the Containers page, click **Reconnect**.

A new group only takes effect after logging in again. **Reconnect** closes Hostower's connection to this host and logs in once more, without restarting Hostower. Note: commands running on this host at that moment are interrupted.

The `local` host in host mode is an exception: it runs as the Hostower process itself, so you must restart Hostower.

### Why are containers named like `3x-ui-3x-ui-1`?

That is Docker Compose's default naming (project-service-index), which older versions produced. Now an app with a single service names its container after the instance; an app with several services uses "instance-service".

For apps already installed, edit their settings or update them once under **Installed** and the container is recreated with the new name; data directories are untouched. If the host already has a container with the same name that Hostower did not create, deployment reports a name conflict; deal with that container first.

### An app is installed. Where do I open it, and what are the initial account and password?

Under **Apps → Installed**, click the **Getting started** button on that row: it shows the address (you can click it to open), notes on the initial account and the next few steps. If you are on the Apps page when the install finishes, it switches to **Installed** and opens this guide for you; once an install request has run successfully, the request's detail page has the same entry point.

- For apps whose initial password can be set at install time (OpenList's admin password, LiteLLM's master key, database passwords), the password is the app secret you chose during installation.
- Apps where you create the administrator yourself on first visit (Uptime Kuma, Portainer, Open WebUI, New API, n8n) have no initial account; open them soon after installing and complete the registration.
- 3x-ui's initial user name and password are generated randomly on first start and appear only once, in the container log: in the getting-started guide click **Read the initial user name and password**, and the panel reads that line with a single read-only query. After the container has been recreated the log no longer contains it; in that case reset them in a terminal on the host with the command given in the guide.
- Lumibox has no initial password: on first start it prints a one-time setup token to the container log. It works only once and stops working after a restart. The getting-started guide reads and shows it as soon as you open it; open Lumibox and enter it on the create-administrator page. If nothing is found or the token is rejected, restart the app under **Installed** and open the guide again.
- Aleph has no initial password either: on first start it prints a setup code to the container log. The getting-started guide reads and shows it as soon as you open it; enter it on the first-time setup page, then set a password and link an authenticator app. Until setup is finished, every restart prints a new code. Without a **Public URL** it accepts only `127.0.0.1` and `localhost`; to open it by domain or IP, fill in the public URL under **Edit settings** first. To open it at several addresses (say, one direct and one relayed through another machine), put the others in **Alternate URLs** and add a reverse proxy site for each: they must be https and subdomains of the public URL. You log in once on each address; passkeys work on all of them. When installing for someone who doesn't manage servers, set **Disable hosts** to on: that Aleph shows no hosts and can't connect to Hostower, but turning on Hermes or OpenClaw through Hostower still works. Do not change the encryption passphrase chosen at install, or the tokens and authenticator secret it stored can no longer be decrypted.
- Anyone can set the password on the first visit to Prowlarr. Keep it on loopback until setup is complete. During installation or in **Edit settings**, search by host, alias or container name and select multiple Aleph instances. Use **Choose remote containers** for other hosts.
  - On the same host, Prowlarr joins each instance’s network separately. Use `http://<Prowlarr instance name>:9696`. For other hosts, Hostower only records the selection. Use an HTTPS reverse proxy or the address and port on a shared WireGuard or Tailscale network.
  - Save the address and Prowlarr API key (Settings → General) separately in each Aleph under **Settings → Download search**. All clients share the indexers, key and search history. Removing a connection leaves the key valid. Disconnect in Aleph and, to revoke access fully, rotate the Prowlarr key and update the remaining clients.
- qBittorrent's user name is always `admin` and the password is the **Web UI password** chosen at install, set again on every start: to change it, pick another app secret under **Edit settings**; a password changed on its own page is reset at the next restart. To use it from Lumibox on the same host, enter Lumibox's instance name in the install form or under **Edit settings**; qBittorrent then joins its container network and shares its offline download folder (Lumibox's database and keys stay out of reach). In Lumibox, under **Settings → Offline download**, enable qBittorrent, enter `http://<qBittorrent instance name>:8080` as the Web UI URL, then the username and password. Files are first downloaded to this host's disk and then moved into the drive, so leave enough free space. Some hosting providers forbid BitTorrent; check their terms first.
- If qBittorrent won't install when connected to Lumibox: a message asking for Docker 26 and Docker Compose 2.26 or later means you need to upgrade Docker first (older versions would mount Lumibox's whole data volume, so nothing is installed or changed); a message that there is no such app instance (没有应用实例) means the instance name is wrong or Lumibox is not on this host; a message that the shared folder does not exist yet (还没有要共用的目录) means Lumibox is too old: update it and submit again. After restoring Lumibox from a backup, restart qBittorrent so that both use the same folder again. To uninstall Lumibox and delete its data, first uninstall qBittorrent or clear the Lumibox instance name in its “Edit settings”: while qBittorrent still mounts Lumibox's volume the volume cannot be deleted, so Hostower stops and names the container using it.
- qBittorrent does not open the BitTorrent incoming port by default; downloads work without it. For faster downloads, set **Open the BitTorrent incoming port** to on under **Edit settings** and allow TCP and UDP on that port in your cloud provider's firewall (security group).
- OpenClaw (Docker) and Hermes Agent (Docker) have no account and use the secret chosen at install: for OpenClaw, enter the gateway token under Gateway secret in the Control UI; for Hermes Agent, send the API key with each API call; set **Web UI** to on at install (or later under **Installed** by changing its settings) to get its built-in web UI: user name `admin`, password is the **Web UI password** (or the API key if you have not set one), **Open panel** opens it, and you sign in again after the container restarts. OpenClaw's Control UI only accepts local addresses by default: when it listens on 127.0.0.1 only, open an SSH tunnel first and use `http://localhost:<port>`; to open it through a domain, add the domain to its allowed origins with the command in the getting-started guide. Both need a model configured after install: under **Installed**, click **Configure API key and model** to pick a provider and enter an API key; to use a subscription (such as ChatGPT) click **Subscription sign-in** and follow the prompts in the terminal. The Hermes Agent API key must be at least 16 characters, or the API will not start.
- Hindsight needs no separate login or manual key entry. Under **Installed**, open Hindsight’s **More → Memory**, choose **Add a person**, then **Connect Hermes**. Browse hosts and connect Hermes Agent (Docker) containers from the catalog one at a time. Each connection restarts the selected instance. A person’s instances and profiles share their memory and key. Use separate Hermes instances for different people to keep memories isolated. Across hosts, use WireGuard or Tailscale and keep Hindsight private.
  - After a rebuild, Hostower checks the existing plugin. If the SDK is missing while offline, wait until the host can reach the official plugin and package sources. Choose **Reconnect** in **Memory** and approve the repair to reinstall missing dependencies. After a restore or migration, follow the **Repair** or **Reconnect** prompt.
  - **Memory** shows only counts and timestamps. Host administrators can still read everyone’s memories. Protect backups because they contain keys.

If the address does not open, first check whether the listen address is `127.0.0.1` (reachable only from the host itself; set up a reverse proxy, or change it to `0.0.0.0` under **Edit settings**), then check whether the host firewall and the cloud provider's security group allow that port.

### **Open panel** opens the wrong address, or the app listens only on `127.0.0.1`

Apps with a web panel (OpenList, Lumibox, Aleph, Prowlarr, qBittorrent, 3x-ui, Uptime Kuma, Portainer, LiteLLM, Open WebUI, New API, n8n, OpenClaw (Docker)) have an **Open panel** button on their row under **Installed**. By default the address is built from the instance's current listen address and port, so after you change them under **Edit settings** the button follows along. If a site added by Hostower on that host reverse-proxies to the app's port and no panel address has been set, the button opens the site's address instead. When that isn't right, click the link icon next to it to set a **Panel address** (only the owner can change it; it is stored only in Hostower, changes nothing on the host, and every change is audited):

- **Directly on the host**: the port or path was changed inside the app itself (for example, the port and panel path under 3x-ui's "Panel Settings"), which Hostower can't see. Enter the new port and path here.
- **Full address**: the app sits behind a reverse proxy, is reached by a domain, or listens only on `127.0.0.1`. Enter the address the browser should open, such as `https://panel.example.com/xui/`. Sites on the Network page that already proxy to this port are listed and can be filled in with one click.
- **Through an SSH tunnel**: if you don't want to open the port to the outside, the page gives you an `ssh -N -L local-port:127.0.0.1:app-port user@host` command. Run it on your own computer, and the button opens `http://localhost:local-port/path`.

The panel address can't contain a user name, password or anything after `?` or `#`, so no credentials ever end up in the button's link.

### How do I make programs on one host go out to the internet through another (for example, an egress proxy for a cloud drive)?

Under **Apps → Catalog**, install **SOCKS5 proxy** on the host that should be the exit:

1. Set the listen address to that host's private address in WireGuard or Tailscale, so only hosts on that network can reach it. Don't pick 0.0.0.0.
2. Keep the default username if you like, and pick an app secret as the password. The password goes into the proxy URL, so letters and digits are best.
3. After installing, click **Getting started** on its row under **Installed** to see the full proxy URL, like `socks5h://proxy:password@192.0.2.10:1080`, plus a command to check that it connects.
4. Enter that URL in the program that should use the proxy, for example the egress proxy in Lumibox's storage settings.

The proxy uses an image built by Hostower itself (`ghcr.io/tsienwan/hostower-socks5`): it only accepts TCP connections with a username and password, and by default refuses to reach loopback or private addresses. Ports published by Docker bypass ufw, so a tunnel address needs no extra firewall rule. All proxied traffic counts against the exit host; keep an eye on usage if that host has a traffic quota.

### How do I let AI agents on a host use secrets without writing them into files?

The app catalog has the command-line tools of three secret managers:

- **1Password CLI (`op`)** and **Bitwarden Secrets Manager CLI (`bws`)**: meant for AI agents and scripts. After installing, click **Configure access token** under **Installed** and enter the token of a 1Password service account or a Bitwarden machine account (saved as an app secret and written, only at run time, to a host file readable only by the login account). From then on, running `op read "op://vault/item/field"` or `bws secret get SECRET_ID` on that host returns the value with no sign-in; tell the agent to “fetch secrets with this command and never write them to files or print them”.
- **Bitwarden CLI (`bw`)**: reads and writes your own password vault, and also works with Vaultwarden. It is unlocked with your master password, so it suits your own use in a terminal, not unattended use.

Any program running as the same account on that host can use the token and read everything it can see. Give the service account (machine account) only the vaults (projects) it needs, with read-only access, and revoke it in 1Password or Bitwarden when you no longer use it. `op` and `bws` are published as zip files, so the host needs `unzip`.

### What do “Restricted” and “Unreachable” mean on the “Environment” page?

**Environment** on the host page and **Apps → Environment** send a batch of read-only requests from this host and look at how each service answers:

- **AI services' region and risk controls**: which region ChatGPT, Claude and Google (using the region YouTube assigns) place this host in, and whether that region is within the usual service coverage; whether the ChatGPT website demands human verification and whether Google Search flags the address as unusual traffic; and whether the IP database's location matches the region the AI services see (a mismatch often gets the host treated as being in an unsupported region).
- **Model APIs** (OpenAI, Anthropic, Google Gemini, xAI, DeepSeek): the request is sent without a key. An answer of “missing key” means **Available**; add a key and you can call it. A refusal based on the country or region of the egress means **Restricted**; use a host in another region, or route through a gateway such as LiteLLM or New API.
- **Websites and streaming** (Google, YouTube, Netflix, Disney+, TikTok, Facebook, X, the ChatGPT web app and others): **Available** if the site opens normally; **Restricted** if it refuses or redirects to a “not available in your region” page. For YouTube and Netflix the region you land in is shown as well; Netflix is judged with a non-original title, and “Originals only” means that region's catalog is not open to this address.
- **Unreachable**: no connection within 8 seconds; the network may be blocking it, or the host may not have `curl`.
- **Uncertain**: the connection worked, but the answer is none of the above, so no conclusion can be drawn.

Only the way each service responds is checked here; no account is signed in. Each provider's web app and subscription sign-in have their own region and risk-control rules, so neither an available API nor a site that opens guarantees that an account will work. The same page also lists which AI CLI tools are installed on the host (Claude Code, Codex CLI, Gemini CLI and others) and the runtimes; versions are read from the installation directories, and these programs are never executed.

### What are the type and risk score under “Egress IP”? How accurate are they?

Websites see the host's egress address. What type it is and whether it has a bad record affect whether you get restricted and how often you have to pass human verification:

- **Type**: data center, residential broadband, business line, mobile network and so on. A VPS almost always has a data center address; streaming services often show it originals only, and subscription sign-ins for AI services are more likely to trip risk control.
- **Proxy flag**: whether the database has marked it as a proxy or VPN exit.
- **Risk score**: 0 to 100; the higher it is, the more abuse has been recorded for this address or its network range. Below 33 counts as low, above 66 as high.
- Also shown: the operator (ASN), the location, and whether traffic goes through Cloudflare WARP.
- IPv4 and IPv6 are checked and shown separately: on hosts with IPv6, many websites prefer IPv6, and the two egresses may differ in ownership and reputation.

The host gets this information by looking up its own egress address in a public IP database (proxycheck.io). It is for reference only: different databases may reach different conclusions, and websites' risk control does not rely on these alone. When the lookup fails, “Not found” is shown and the other checks are unaffected.

### What is “Agents”? Will the assistants mess with my hosts?

“Chats” on the “Agents” page lets you hand work to Claude Code, Codex CLI, Antigravity CLI, OpenClaw or Hermes Agent on your hosts the way you would in a chat: write what you want (for example “check the nginx configuration and recent error logs”), the reply appears in the same chat, and you can carry on from there. You can also give the same task to assistants on several hosts; each one only works on its own host. Their replies are shown side by side, and you can pick one of them to sum them up.

- Every message is a request, rated and audited as usual: L1 starts right after you send it by default, while L2 runs only after you click “Approve” in the chat and verify your identity. To see the actual command, the full output and the risk level, click “Details” in the row of small icons below a reply (on a computer, hover over an older reply to show the icons).
- To see how it got there, open the “Thinking · Tool calls” line above a reply. It lists the thinking, what the assistant said along the way and every tool it used, in order; open a tool to see its parameters and result. While it is running, that line says what it is doing. It is collapsed by default. How much you see depends on the assistant: Claude Code and Codex give a summary of their thinking, which may be missing when they thought only briefly; Hermes Agent's thinking appears once it has finished; Antigravity shows only tools; OpenClaw only says which tools it used.
- You can click “Stop” to the right of the input box while a reply is in progress. It works whether the assistant is waiting for the model, writing or running a command. A container edition ends within a few seconds together with the command it is running, and uses no more of your model quota; the same happens when a request times out or you pause all execution. What it has already done is not undone. You can carry on right away, and it knows that the last message was not finished. An assistant installed directly on a host also stops at once, but some commands it started separately may run to their end. If the host's OpenSSH is older than 7.9 (as shipped with CentOS 7 or Ubuntu 18.04), the assistant only stops the next time it outputs something.
- The list is arranged by who you talk to: one row per assistant. Open it to carry on where you left off, or start a new topic for something else. To bring several together, choose “+” and then “New group chat”: everyone answers what you say, and `@` a name to have only that one answer. You can name the group, and change it later under “More → Group name and members” at the top right; without a name it shows its members.
- Chats are stored in the panel and visible only to you; they are still there after a reload or on another device. When you continue a chat, the earlier conversation is sent along to the assistant (only the most recent part if it is long). Deleting a chat only deletes the chat history; the requests and audit records stay.
- Below the input box you can choose a model and a thinking effort. The choice applies only to the following messages in that chat and doesn't change the assistant's own settings; leave it alone to use the assistant's own setting. Your last choice for each kind of assistant is remembered in this browser. The models and levels on offer come from the assistant itself. They are read the first time you open the picker (a read-only query, approved and audited as usual), and again after half a day, after you change the assistant's configuration in the panel, or when it wasn't signed in last time; you can also refresh them from the top right corner. Models are grouped by provider, showing whether it is connected with an API key or a subscription sign-in. A provider whose sign-in has expired can't be picked until you sign in again and refresh. Each model shows the levels it supports, and unsupported levels aren't offered. Claude Code can't list its models, so you see the ones Anthropic offers now; if your plan doesn't include one, the reply shows Claude Code's own error. When you ask several assistants of the same kind, only models all of them can use are listed; when you ask different kinds together, each uses its own model.
- When a reply mentions a file path, images are shown right below the reply, while PDF, Word, Excel, PowerPoint, CSV and Markdown files appear as cards you can open on the page or download. Files of a container edition are taken from its container. They are fetched from the host each time, up to 20 MB per file, and every read is audited; a file the assistant has since cleaned up shows “File does not exist”, so download anything you want to keep. Only paths written in the reply are recognized, and private keys and credential files still can't be read.
- “Find in this chat” under “More” at the top right searches the open chat; the search box at the top left searches all of them. “Library” collects the images and documents an assistant has given you, each marked with when you got it, and opens them in place.
- Read-only by default: the assistant can look but not change anything, and asking it to run commands is refused. Setting the permission to “Can edit files” only opens up changes inside the working directory (acceptEdits for Claude Code, the workspace-write sandbox for Codex, accept-edits for Antigravity CLI). Read-only for Antigravity CLI means its plan mode: according to its documentation it investigates with read-only tools and proposes a plan; that is its own convention, not an enforced sandbox. OpenClaw has no permission prompts of its own, so it is restricted by settings that apply to that run only: command execution is disabled as a whole, file tools are confined to the working directory, and by default the file-writing tools are disabled too. Hermes Agent has no read-only mode (its file tools both read and write and cannot be confined to the working directory): it gets tools to read and write files and to look things up online, no terminal, and these tasks always require L2 approval.
- The page has no switch for skipping permission prompts or the sandbox; such commands typed by hand (for example `--dangerously-skip-permissions` or `--yolo`) are rated high-risk (L2).
- The assistant must first be installed and configured (API key or subscription sign-in) from the app catalog. You'll be told which hosts don't have it.

The collaboration map at the top of the page shows live what the tower is sending to which host (colors distinguish Agent tasks, file distribution, app installs and other commands), which assistant is thinking, and which LiteLLM / New API instance each assistant calls models through. When the system's “reduce motion” setting is on, the map's animations stop.

### How do the main agent and the agent team work? Does the panel take over each assistant’s memory?

Create a bot on the “Agents” page; if there is no main agent yet, it becomes the main agent by default. You write its name, description and instructions, can change them at any time, and simply tell it what you need. To use an existing one instead, click “Main agent” at the top right of “Team” and pick a bot or an assistant on one of your hosts; for one that is not on a managed host (on your own computer, for example), pick its MCP token.

Under “Team” on the “Agents” page, register a card for each assistant on your hosts: name, duty, role (general, developer, reviewer, Q&A; the last two are always read-only), working directory and standing instructions. The main agent uses these to decide who gets which task.

- The main agent gets four extra MCP tools: list assistants, view a host overview (resources, installed apps and ports, network; no credentials or file contents), hand a task to an assistant, and check the tasks it handed off. When no assistant fits, it does the work itself.
- A handed-off task is the same kind of command as one sent from “Chats” on the page: rated as usual and audited; whether it waits for your approval depends on the main agent’s tier. It never gets more access than the target assistant’s role allows. At most 3 at a time and 20 per hour.
- When you switch the main agent, the old one loses these tools immediately; the dispatch history belongs to the “main agent” seat, so the new one sees earlier tasks and results. Revoking its token also clears the main agent. When you switch to a bot, the panel first connects it to Hostower (an ordinary request, about half a minute) and only then switches; if that fails, nothing changes and the current main agent keeps working.
- Memory stays with each assistant (for example `~/.claude/CLAUDE.md` for Claude Code, `~/.codex/AGENTS.md` for Codex). “Memory” on a card shows these files read-only; the panel doesn’t copy or merge them. When switching, have the old assistant write a handover, review it, and give it to the new assistant to store with its own memory feature; credentials and conversations are not moved.
- When you start a new chat under “Chats”, pick whom to assign it to, then write what to do. By default it goes to the main agent, which does the work itself or uses the tools above to hand parts to the right assistants and then sums everything up in one reply. Pick specific assistants to send it only to them (several allowed; registered assistants show their card name). You can also pick the main agent together with others; each of them then does the same task on its own. The working directory defaults to the one on the card.
- When a bot is the main agent, the panel gives it its own MCP token and takes it back when you switch. An assistant on a host has to be connected to Hostower first (“Connect to Hostower” under “Apps → Installed”). If you make the container version of Hermes itself the main agent, restart it once so it can see the tools for assigning tasks; bots don’t need this. A main agent that is not on a managed host can only be instructed where it runs.
- While no main agent is set, “Chats” asks you to choose one first. If the container version of Hermes is installed, it guides you through creating a bot; otherwise it recommends an existing assistant: those already connected to MCP come first, then the kind of assistant and the host's spare CPU and memory. The recommendation is only a suggestion; setting it still needs the owner's on-the-spot verification.
- The container editions of Hermes Agent and OpenClaw can take tasks too: they run through `docker exec` inside their container, cannot reach files on the host, and need no working directory.
- The AI, chat and MCP entry points can’t set the main agent or change cards or tiers; only the owner can, on the web page after verifying on the spot.

### Can I set up several bots in one Hermes, each with its own job?

Yes. In **Agents → Team**, click **New bot**: give it a name, pick a look, and write what it is like, what it takes care of and what it should ask you about first. One could write social posts, another keep up with the stocks you follow, another help with everyday life. The panel comes with no bots of its own; you create the ones you need. You can also leave the instructions empty and tell the bot in the chat — it remembers.

- Each bot has its own instructions, memory, chats and skills, and you talk to it separately under **Chats**. You can pick a model and thinking effort for it; otherwise it uses the same as Hermes.
- If you have a main agent, it sees the bots' names and descriptions, hands them the work that suits them and sums up the results for you. A bot can be the main agent too; other bots in the same Hermes can read its token, so install a second Hermes if you want them kept apart. The main agent can't be deleted directly: switch to another one first.
- Once you have bots, Hermes itself no longer takes a row in the chat list unless you have chatted with it. To talk to it directly, search for its name in the chat list.
- Bots in the same Hermes know about each other. If you mention something another one looks after, the bot asks it on its own and tells you the result; the line above the reply shows whom it asked. This stays inside that Hermes's container, needs no approval and can't reach the host, but each question uses the model once more. Assistants on other hosts or in another Hermes get work through the main agent.
- You can give a bot scheduled work: in its chat, open “More → Scheduled work”, write what to do and when, and the result arrives in the chat like a message. You verify your identity when saving, and saving is the approval; changing it means verifying again. Once a bot is deleted, its scheduled work no longer runs.
- Creating or changing a bot is an ordinary request (L1); creating one usually takes under twenty seconds. Deleting a bot also deletes its memory, chats and skills for good, so it is approved as a high-risk operation (L2). In the panel only the owner can do any of this, after verifying on the spot. An app you connected (such as Aleph) can create and change bots too, and its approval mode decides whether that waits for you; it can't delete them.
- Bots live in the container edition of Hermes Agent and can't reach files on the host; the script edition isn't supported. Bots in the same Hermes keep their things apart but aren't isolated from one another; for full separation, install another Hermes. They use that Hermes's sign-in, API keys and quota, so all its bots share the same allowance.
- When you change that Hermes's settings in the panel, its bots follow. If you switch the Hermes model in a terminal, bots without a model of their own switch only after you open their settings and save once more.
- Only bots created in the panel appear here. Profiles you made yourself with `hermes profile` aren't listed and aren't touched.

### Can it switch to another model when one is rate limited or out of quota?

Hermes Agent can. Give it a few backup models (up to 3). When the default model is rate limited, out of quota, failing, unreachable, signed out or no longer offered, Hermes moves on to the next one in the list by itself; the next message tries the default again first.

- For Hermes itself: under **Apps → Installed**, open **More actions → Configure API key and model** on that row, choose under **Backup models** and put them in order. Bots without their own backups change too.
- For one bot: open its settings (also there when you create it). **Backup models** has three options: Same as Hermes, Choose, and No backup. Each bot has its own; they don't affect each other.
- You can only choose models this Hermes can use right now, and not the default model itself. A different provider is best: if the backup comes from the same provider as the default, one problem there may take out both. The page points this out but doesn't stop you.
- You are told when it happens: under the reply it says which backup model answered and why the chosen one wasn't used (rate limit, error, unreachable and so on; if Hermes recorded no reason, it only says which model answered). You get an error only when the backups fail as well.
- Backups you added with `hermes fallback add` in a terminal are recognised; read the available models again and they appear. Entries you don't touch stay as they are: settings such as the endpoint address and key are kept, and never shown in the panel. Models with spaces, Chinese characters and the like in their names can't be changed in the panel; it only says how many there are, and they stay as they are too.
- Only the owner can change this, after verifying on the spot. It is an ordinary request (L1), and both the request and the audit log say what the backups were changed to. An app you connected (such as Aleph) can change a bot's backups too, and its approval mode decides whether that waits for you; Hermes's own list can only be changed here. MCP and chat bots can't change either.

### Installing Hermes Agent fails and says libatomic is missing?

The Node.js bundled with Hermes Agent needs the system `libatomic` runtime library, which minimal system images often lack. The installer tries to install it with sudo; if the login account has no passwordless sudo that fails and so does the installation, with a hint from Hostower at the top of the output. Install the library as root (`apt-get install -y libatomic1` on Debian and Ubuntu), then install again from the app catalog.

It is installed with the upstream installer script (pinned to the catalog version and checked before it runs), brings its own Python and Node.js, takes about 2.6 GB, and the first installation takes a few minutes. Uninstalling keeps the configuration and data in `~/.hermes`.

### How do I connect Claude Code or Codex to Hostower over MCP? Can the AI approve its own requests?

Hermes Agent, OpenClaw (script and container editions), Claude Code and Codex installed by the panel need no manual setup: in **Apps → Installed**, open the instance's **More actions → Connect to Hostower**, choose how long the token stays valid, verify your identity and submit. The panel issues a token named `host.instance` (not shown to you; kept in the panel's credential store) and submits an ordinary request that writes the access URL into the assistant's configuration, writes the token through standard input into a file only the login account can read, and tries the connection once. The request is classified and waits for your approval as usual; commands and the audit log only carry a reference to the token. The same dialog can reconnect (new token) or disconnect (revokes the token at once, then submits a request that removes the configuration). For Claude Code the entry goes into the user-level configuration `~/.claude.json`; container editions are restarted once after connecting or disconnecting. Set up assistants you installed yourself as below.

1. Issue a token under “Settings → Security → MCP access” (one per assistant; its name appears in requests and the audit log). The token is shown only once, so save it.
2. Configure the assistant with it. The settings page shows ready-made examples with your address filled in:
   - Claude Code: `claude mcp add --transport http hostower https://hostower.example.com/mcp --header "Authorization: Bearer <token>"`
   - Codex: add this to `~/.codex/config.toml`
     ```toml
     [mcp_servers.hostower]
     url = "https://hostower.example.com/mcp"
     bearer_token_env_var = "HOSTOWER_MCP_TOKEN"
     ```

     and put the token in the `HOSTOWER_MCP_TOKEN` environment variable before starting Codex.
   - OpenClaw: `openclaw mcp set hostower '{"url":"https://hostower.example.com/mcp","transport":"streamable-http","headers":{"Authorization":"Bearer ${HOSTOWER_MCP_TOKEN}"}}'`, then put `HOSTOWER_MCP_TOKEN=<token>` in `~/.openclaw/.env`.
   - Hermes Agent: add this to `~/.hermes/config.yaml`
     ```yaml
     mcp_servers:
       hostower:
         url: "https://hostower.example.com/mcp"
         headers:
           Authorization: "Bearer ${HOSTOWER_MCP_TOKEN}"
     ```

     and put `HOSTOWER_MCP_TOKEN=<token>` in `~/.hermes/.env`.
3. Then just ask the assistant things like “check the disk on web-1” or “restart nginx on web-1”.

Commands the assistant submits are classified as usual: read-only ones (L0) run right away and the result goes back to the assistant; everything else becomes a request that waits for your approval under “Approvals”, while the assistant waits for the result with `get_request`; When a host is set to “Auto” or “Full access”, L1 (and L2 under “Full access”) runs directly by policy without your approval (set this under “Settings → Security → Host approval modes”); only the owner can approve L3, after verifying on the web page. The assistant has no tools to approve, open terminals, read or write files or change settings, and cannot see requests submitted by others. In request details and the audit log, the initiator is the token name and the entry is `mcp`.

- The assistant must run somewhere that can reach Hostower's address: if the panel is only reachable locally or on your LAN, so must the assistant be.
- The certificate on the access URL must be one the assistant trusts. A self-signed certificate you clicked through in the browser (for example Caddy's `tls internal`, or a certificate issued only for an IP) is rejected by the assistant, which shows up as a connection or initialization failure. Give the access URL a domain with a real certificate (Caddy obtains one automatically for a domain), or use an SSH tunnel to forward Hostower's listen port to your machine, for example `ssh -N -L 9443:127.0.0.1:9443 <user>@<server>`, and point the assistant at `http://127.0.0.1:9443/mcp`.
- Codex reads the token environment variable only at startup. With the desktop app, set `HOSTOWER_MCP_TOKEN` as a user environment variable, then quit Codex completely and reopen it; a variable set temporarily in one terminal is not visible to it.
- Revoke the token in the same place when you no longer need it; “Revoke all sessions” under “Security” revokes all MCP tokens too.
- The output of read-only commands passes through the AI provider (anything that looks like a credential is masked first). If you don't want that, don't issue a token. For what a leaked token can and cannot do, see the [threat model](threat-model.md#mcp-入口) (Chinese).

### Can I see these chats in another app and carry on from there?

Yes. Issue a token under “Settings → Security → Chat access” (you verify your identity first) and enter it in that app together with the panel address. Take Aleph: once it is set up, the chats under “Agents” appear in its chat list and you can carry on from either side. The chats are stored only in the panel.

- That app can list assistants (those registered under “Team” and the container versions installed from the app market) and the models they can use, read your chats, send messages, fetch files mentioned in replies, and stop messages it sent itself. It can't approve or deny requests, open terminals, pause or resume execution, or change settings, credentials or modes, and it can't see requests outside the chats. Bots you created in Hermes are listed too and can be chatted with separately, if that app’s version supports them.
- It can also rename your chats and groups, create bots in Hermes (up to 10 an hour) and change existing ones (up to 30 times an hour): name, avatar, description, instructions, default model and backup models. Whether that waits for your approval depends on the mode set for this name (or the host's mode, if the name has none of its own); nothing changes until it is approved, and each one is audited. Deleting bots, choosing another main agent and deleting chats are done here.
- Messages sent from there count as started by an AI, with the token's name as the requester, and are rated and audited as usual: by default you approve L1 on the web page. To skip that, set this name to “Auto” under “Assistant approval modes”. The chat shows which app a message came from.
- Use one token per app. A token is shown only once and expires; revoke it in the same place when you no longer need it. “Revoke all sessions” revokes it too.

### Another app needs Hermes Agent's API. Can Hostower enable it in one click?

Yes, for both the container edition and the command-line (script-installed) edition. When another app (your own personal portal, say) needs to call it, that app can open Hostower's `/link/agent?kind=hermes&from=<its address>` page:

1. The page first shows which address is asking. Only after you click "Allow" does it accept the API key that app generated in your browser. The key arrives by cross-window message in the browser; it never goes into a URL or through that app's server.
2. You pick the instance and the listen address (a tunnel address if that app runs on another host; the command-line edition also needs a port, 8642 by default) and submit. The panel stores the key as the instance's app secret, then submits an ordinary request:
   - Container edition: replaces the API key chosen at install time and recreates the container with the new listen address. If the web UI has no password of its own, its sign-in password changes too; the page warns you.
   - Command-line edition: writes the API server switch, listen address, port and key into `~/.hermes/.env`, restarts its gateway, then tries the key once.

   The request is rated as usual and waits for your approval; commands and the audit log only contain a reference to the key. Conversations in progress are interrupted.
3. When it finishes, the page tells that app the result (host, instance, listen address and port, never the key).

The container edition of OpenClaw can be enabled the same way (`kind=openclaw`): besides replacing the gateway token and listen address, this turns on its OpenAI-compatible chat API. After the token changes, the control UI and any other client already connected must sign in again with the new token; the new token is held by that app, and Hostower never shows it. The command-line edition of OpenClaw works too: the command writes the gateway's listen address, port and token to `~/.openclaw/openclaw.json`, turns on the chat API and restarts the gateway. If the gateway isn't installed as a service (`openclaw gateway install`), Hostower starts one in the background, which won't come back after the host reboots; install it as a service first if you want it to stay up.

Only the owner can use this page. So that it can exchange messages with the window that opened it, this page alone keeps `window.opener` (`Cross-Origin-Opener-Policy: unsafe-none`); every other page is unchanged.

### After connecting another app to Hermes Agent, its web UI says the password is wrong

When the container edition of Hermes Agent has no separate web UI password, the web UI uses the API key. Connecting another app replaces the API key, so the sign-in password changes with it, and Hostower does not show the new one.

Go to **Apps → Installed**, open the instance's **More** menu and click **Edit settings**. For **Web UI password**, pick an app secret or click **New** to generate one on the spot (write it down before saving), leave **API key** on **Keep current**, then submit. After approval the container is recreated once; sign in as `admin` with the new password. Apps already connected are not affected, and changing the API key later no longer changes the sign-in password.

### The model I want is not in the list when configuring an AI tool

Just type the model name into the **Model** field, as given in the provider's documentation. The list is only a set of suggestions and does not restrict what you enter.

The first few entries are built-in common models (updated with Hostower releases); the rest come from the public model catalog models.dev, newest first. The panel requests this catalog itself; it neither needs nor uses your API key, is only queried when the configuration page is opened, and is cached for half a day. If the panel cannot reach it, only the built-in entries are listed. OpenRouter and custom endpoints have no suggestions; enter the name yourself. <!-- hygiene:allow 公开的模型目录 -->

### How do I track how many tokens each AI tool uses?

Install LiteLLM or New API (under **AI tools** in the app catalog), point the API address of Claude Code, Codex CLI and the other tools at it, and issue a separate key for each tool or each person. The number of calls, token usage and cost per key and per model are shown in the gateway's own admin interface. Hostower itself neither proxies nor records model requests.

### How do I send the same file to several hosts? How do I collect logs from several hosts?

Use **File sync** in the left sidebar:

- **Distribute to hosts**: drag the files in (up to 20 at a time), enter the target directory and pick the hosts. Each file becomes one request: you first see where it will be written on each host and the risk level, and nothing is written until it is approved. A directory that does not exist is created automatically, and a file with the same name is overwritten. Writing to system directories requires the login account to have permission; writing to sensitive paths such as `/etc/ssh` is classified as high-risk.
- **Collect from hosts**: enter the directory and a file-name pattern (for example `*.log`; `*` stands for any run of characters and `?` for a single character), pick the hosts and how many levels down to look, click **Search** first to see which files there are, then click **Download archive**. Inside the archive, files are stored as “host name/file path”.

Limits on collecting: at most 200 files per host, no single file larger than 100 MB, and no more than 1 GB in total per download; files that cannot be read (private keys, credential files, or files the login account has no permission for) and those over the limits are listed in “_跳过的文件.txt” (skipped files) inside the archive. Searching is a read-only query; every downloaded file is recorded in the audit log.

### How do images with fixed version tags (such as `v3.9.0`) get updated?

The Containers page reads the tag list from the registry:

- If there is a newer version within the same major version, it shows **New version vX**; updating switches to the new tag and recreates the container with the same settings.
- A newer major version is only mentioned, never applied automatically: major upgrades may contain breaking changes, so read the release notes first.
- Container apps installed from the catalog work the same way: when the catalog pins a fixed version and upstream releases a newer one in the same major version, **Installed** shows **Update to vX available**, and updating switches to the new tag (the approval shows the new compose file). With automatic update requests on, this request is submitted for you too; if you update the instance yourself before approving it, the automatic request is withdrawn once your update finishes, so there is nothing left to approve. The switched tag is remembered for the instance, so changing settings and migrating keep it; once the catalog includes the same or a newer version, the next update follows the catalog again.

**Which app updates can run automatically?**

Turn on **Auto-request updates** under **Apps → Installed**. The owner can then verify their identity and turn on **Run app updates automatically** to let system-requested L1 updates run immediately. Turning on this global switch withdraws pending automatic updates and resubmits them with the new settings.

**L2 is off by default.** Under **Automatic L2 updates → Manage instances**, find the app instance on the target host, turn on its switch and verify your identity. This applies to new requests only. Reinstalling the same app under the same instance name keeps the grant, so revoke it first if the instance will serve a different purpose. Installs, updates and uninstalls you start yourself follow the usual approval process.

**Already waiting for approval?** On the same page, the owner can choose **Review in bulk**, select up to 50 automatic update requests and approve them together after review. If any are L2, enter the host name for a single host or the number of distinct hosts for several, then verify once. L3 requests still need individual approval.

The update dialog has a “Delete the old image after a successful update” checkbox: the old image is deleted only after the new container starts, and if another container still uses it Docker refuses the deletion without affecting the update. This browser remembers the choice. To roll back after deleting it, pull the old version again.

Container apps from the app store work the same way: when you update an app from the Apps page or the Containers page, the confirmation has the same “Delete the old image after a successful update” checkbox. Before submitting, the panel reads the images each container of the instance currently uses: a changed tag has its old tag deleted, and a re-pulled tag has the old image deleted by ID. The images to delete are written at the end of the update command, so you see them when approving. Updates started automatically keep the old image by default: turn on “Delete old images after automatic updates” under “Auto-request updates” in Apps → Installed, and each successful update deletes the image it replaced.

### Old image versions keep piling up. How do I clean them up?

In the “Images” list on the Containers page, every image is marked “In use” (followed by the containers using it, running or stopped) or “Unused”. Click “Select all unused”, or filter by “Unused” and tick images one by one, then click “Delete”: the selected images become one `docker rmi` command submitted as a single request, which runs only after approval. Images in use can't be ticked and their delete button is disabled; delete the containers using them first. Even if something is misjudged, Docker itself refuses to delete an image a container still references.

### Can I delete volumes? Which ones are unused?

"Volumes" at the bottom of the "Containers" page lists every volume on the host: its size, which containers use it, and when it was created. Volumes of apps installed from the app catalog are marked with the app.
Volumes no container uses can be deleted, several at a time. The data inside is gone for good, so this is an L2 request and asks you to type the host name.

- Running and stopped containers both count as "in use": stopping a container does not free its volume.
- Volumes of apps that are still installed cannot be deleted here; to remove an app with its data, choose "Uninstall and delete data" on the "Apps" page. "Left over from the uninstalled app …" marks data kept during uninstall; installing an app with the same name again picks it up.
- "Anonymous volumes", whose names are long strings of letters and digits, are created automatically when a container names none, and often stay behind after the container is removed. Make sure they hold nothing you need.
- Docker measures sizes on demand. With many or very large volumes it may not finish, and "—" is shown; the size of network volumes is unknown too.

### How do I back up an app's data, and restore it when something breaks?

Under "Apps → Installed", the more menu of a container app has "Back up and restore".

- **Backup**: packs the volumes you select and the files in the app's folder into one archive, kept on the app's own host in `~/.hostower/app-backups/<instance>/`. The app is paused while packing by default so that database files stay consistent, and continues by itself. Back up right away, or every day, week or month, keeping only the latest few (you choose how many, 1 to 60). When backups pile up, "Clean up old ones" deletes all but the latest few in one go; you can also delete a single backup.
- **A scheduled backup** is an ordinary scheduled task: you verify your identity once when saving it, and it then runs on time; it also shows on the "Schedules" page. If an app update adds or removes volumes, the backup fails and asks you to save it again rather than silently leaving something out.
- **Restore**: stops the app, saves the current data, puts the backup's data in place and starts the app. If any step fails, everything goes back to how it was. After a bad update, you can also tick "Also bring back that version and its settings".

Not included: the app's secrets (`.env`), host folders mounted into the container, and anonymous volumes. Uninstalling an app keeps its backups by default, so you can still restore them after reinstalling with the same instance name. If you don't want them, tick "Also delete the backups" in the uninstall dialog. Uninstalling doesn't stop a scheduled backup; stop it on the Schedules page.

Backups live on the same host as the app, so they protect against accidental deletion and failed upgrades. To survive losing the host itself, copy the backup to another host (see the next question) or download it (over 100 MB can't be downloaded from the page; use `scp`).

### How do I keep a copy of an app's backup on another host, and restore from it if the host dies?

In the backup list under "Back up and restore", click "Copy to another host", choose the target host and, once the check passes, click "Copy" and approve it once on the web page. The target host pulls straight from the source host with a one-time key, not through the panel. It then verifies size and SHA-256 and deletes the copy if they don't match, so no half-written copy is left.

Copied backups are listed below the table in "Apps → Installed", showing which host they came from and which host they are on; you can delete them there. The files are in `~/.hostower/app-backups-from/<source host>/<instance>/` on the target host. Scheduled backups don't prune them; delete them yourself when you no longer need them.

To restore from a copy:

1. If the original host is still there, click "Bring back" and choose it. If it is gone, first install the same app on a new host with the same instance name.
2. Click "Bring back" and choose the host that has the app installed. The backup goes back among the app's own backups.
3. Open "Back up and restore" for that app and restore this backup.

Backups don't contain the app's secrets (`.env`). On a new host, the secrets you enter during installation must be the same as before, or the app may not be able to open its own data. Keep them somewhere safe, or reuse the ones stored under "Credentials".

The target host must be able to reach the source host over SSH. If both are on the same private network or tunnel, enter that address in the check. Copying is manual; it can't be scheduled.

### Can I back up an app's data before updating it?

Yes. When you update an app from the Apps page or the Containers page, "Back up the data first" is ticked in the confirmation (your last choice is remembered): the app's data is packed onto its own host first, and the update runs only if that succeeds. The app is paused briefly while packing.

If the update goes wrong: pick the backup from before the update under "Back up and restore" and tick "Also bring back that version and its settings". Version and data then go back together.

- By default this backup only adds and doesn't delete older ones. To limit the number, tick "Limit backups kept per app" in the same dialog and set how many (remembered for next time): older ones are deleted after a successful update. When there are any to delete, the update is approved as a high-risk operation (L2).
- Apps with a scheduled backup aren't affected by that number: the next scheduled run tidies up to the number it keeps, and the same selection of data is used.
- Apps without data (the SOCKS5 proxy, for example) and command-line tools have no backup step.
- Updates started automatically don't back up first by default. Turn on "Back up data before automatic updates" under "Auto-request updates" in Apps → Installed, and they too run only after a successful backup. These backups are kept; for apps with a scheduled backup, the next scheduled run tidies them up to the number it keeps.

### How do I see which apps have no backup? Will I be told when a scheduled backup fails?

In Apps → Installed, every app that has data shows a small line under its name: how long ago the last backup was, whether backups are scheduled, or "No backup". Click it to open "Back up and restore". Apps without data (the SOCKS5 proxy, for example) have no such line.

When a scheduled backup failed, was skipped, or produced nothing new for more than two cycles, that line turns into a warning and an "App backup overdue" notification is sent. The panel checks once an hour which backups really exist on the host. You are reminded once per app; as soon as there is a new backup (a manual one counts too) the app is fine again, without another notification. Offline hosts are skipped; being offline has its own notification.

When you upgrade, existing notification channels are subscribed to this automatically. If no channel is subscribed, the check does not run, but the list still shows the state.

### How do I move an app and its data to another host?

Under "Apps → Installed", every container app has a "Migrate to another host" button. Pick the new host and Hostower first runs read-only checks on both hosts, then shows a confirmation sheet:

- **Version**: the new host pulls the image by its digest and the image ID is checked again after start — it is exactly the image the old host is running, with no upgrade on the side. Both hosts must have the same CPU architecture; an image built on the host itself has no digest and can't be moved.
- **Data to move**: the app's volumes and the files in its app directory, each listed with its size. You can tick only some of them.
- **Everything the containers actually mount**: read from the running containers (`docker inspect`), with what happens to each entry, so nothing is skipped silently.
- **Not moved, and you have to confirm you've seen it**: host directories mounted into the containers (say the host's `/srv/media` mounted into a file-sharing app as storage — it isn't managed by the app catalog and may be large; the sheet tells you whether the same path exists on the new host, and preparing it is up to you), anonymous volumes, and files written inside a container outside any mount (those are lost whenever the container is recreated anyway).
- **App secrets**: never copied from the old host. Hostower writes the environment file on the new host from the credential store, so you choose again the secrets this app is using now.

The data goes **straight** from the old host to the new one, not through the host Hostower runs on: the new host generates a one-time SSH key, and the old host lets that key run one fixed read-only script (it can only read the selected data), only from the new host's address, and only for a few hours; it is removed as soon as the transfer is done. So the new host must be able to reach the old host's SSH port; if both sit on the same private network you can enter the private address in the sheet. A test connection is made before anything is touched, and every file is compared by SHA-256 after the transfer.

The whole migration is one request (high risk, L2), approved once and run in order; the request page shows each step's command, rollback command and output. If any step fails, the steps already done are rolled back in reverse order: the new host is cleaned up and the app on the old host is started again.

After a successful migration the app on the old host stays stopped and is marked "Migrated to …"; it can no longer be started or updated, and its data is left as it was. Once you're happy with the new host, click "Uninstall" on the old host's row and tick the option to delete data. The panel address, reverse-proxy sites and DNS don't follow along — point them at the new host yourself.

---

## Sites, certificates and Fail2ban

### Caddy or Nginx?

On the host's “Network” page both can be installed in one click (from the system repositories), and both can serve the three kinds of site: reverse proxy, static directory and redirect.

- **Caddy** obtains and renews HTTPS certificates automatically and is the least work. Pick it unless you have a reason not to.
- **Nginx** suits you if you know Nginx or the host already has Nginx configuration. Certificates can come from Let's Encrypt automatically (Hostower installs certbot along the way, and certbot renews on its own schedule), or you can point to certificates already on the host.

Both need ports 80 and 443, so Hostower installs only one per host. It only manages the files it writes (`/etc/caddy/sites.d/`, `/etc/nginx/conf.d/hostower-*.conf`); existing configuration on the host is left alone. The Sites card has a **Guide** that walks you from adding the DNS record to opening the site.

### How do I uninstall Caddy or Nginx?

Click **Uninstall Caddy** (or **Uninstall Nginx**) on the Sites card: the service stops, the package is removed, and the sites on this host stop with it. By default the configuration stays on the host so a reinstall can pick it up again. With **Also delete the configuration** ticked, Caddy's `/etc/caddy` and the certificates it obtained are deleted, or Nginx's `/etc/nginx` (certificates obtained by certbot are kept).

If you opened the panel through one of the sites on this host (for example, the panel is reverse-proxied through it), the page does not allow uninstalling, so the panel does not become unreachable. Open the panel through another address first.

### Getting a Let's Encrypt certificate failed

When it fails, the site is served over HTTP for now and other sites are unaffected. Common causes:

- The domain does not resolve to this host yet (or the DNS change has not propagated).
- Port 80 is not reachable from outside: both the host firewall and the cloud provider's security group must allow 80 and 443.
- Another program is already using port 80.
- Too many requests for the same domain in a short time hit Let's Encrypt's limits (at most 5 certificates per week for the same set of domains).

Once fixed, remove the site and add it again.

When you add a site, the panel first looks up where the domain resolves (from the panel's side) and warns you if it isn't this host's address (this can be a false alarm behind NAT or a CDN). If the firewall (ufw or firewalld) doesn't allow the ports the site needs yet (80 and 443 for an HTTPS site that obtains a certificate), the dialog offers “Also allow”, merged into the same request as adding the site (firewall changes are high-risk, so approving asks you to verify again). Cloud security groups are outside the panel's reach; open them yourself.

### The Sites card says “Caddy · Not running”

When it is installed but the service is not running, no site on this host can be reached and no certificate is requested. Click “Start Caddy” next to it (the same goes for Nginx); it runs after approval. Adding or removing a site also starts the service if it is not running.

If the start fails, the request output includes the service's recent log. The most common cause is another program holding port 80 or 443, such as a Caddy, Nginx or container you set up yourself on the host. Stop whatever holds the port, then click start again.

### A site shows 502 and the list says “Nothing listening”

When a reverse-proxy site forwards to an address and port on this host and nothing was listening there at detection time, the site list on the Network page marks it next to the target. Usually the app is stopped, or its listen address or port changed: for example, after changing the listen address from `127.0.0.1` to a tunnel address, a site forwarding to `127.0.0.1` can no longer connect. Click “Edit site” and set “Forward to” to the address the app listens on now (for a tunnel address, choose “Another address…” and type it). If containers run with Docker's userland-proxy turned off, this mark can be a false alarm.

When you change the listen address or port in “Edit settings”, the preview lists the sites that would break. With “Publish under another host's domain”, those sites are switched to the tunnel address in the same request (and switched back on rollback); sites using an existing certificate can't be changed automatically and you're told to change them yourself.

### Port 443 is already used by 3x-ui (Xray)

Two programs cannot listen on the same port. Either move the Xray inbound to another port, or give the site an address with a port (e.g. `app.example.com:8443`); in that case Nginx can only use an existing certificate, while Caddy can still obtain one automatically.

They can also share 443: Xray owns 443, routes by the domain name in the TLS handshake (SNI), and passes connections that are not for it on to Caddy. A common setup points the `dest` or fallback of VLESS + Reality to `127.0.0.1:8443` and gives the site the address `app.example.com:8443`. Routing only looks at the name in the handshake and decrypts nothing, so the two do not interfere. But when Xray is down the website is down too, and Caddy cannot use 443 to obtain certificates (an address with a port can still get one over port 80). All of this is set in Xray's configuration; Hostower does not change it for you.

If port 443 is routed by Nginx by domain (`stream` with `ssl_preread`, with a `map $ssl_preread_server_name …` in the config) and the map already sends some domains to the local Caddy's port (for example `127.0.0.1:8443`), Hostower recognizes it when you add a site: the domain site is placed on that Caddy port automatically, and the same request adds one line for the domain to the map (ending with a `# hostower` marker). A backup is taken first and restored if `nginx -t` or the reload fails; removing the site deletes only that line. Lines you wrote and the rest of the config are left alone; if the domain is already in the map and goes elsewhere, nothing is changed and you're asked to edit it yourself first.

### I want a host with a good route to be the entry point for a service on another host

Say host A has the better route and host B has the storage, and you want browsers to connect to A while A forwards to an app on B:

1. First connect the two hosts through an encrypted tunnel, in one of two ways: on the **Network** tab of both hosts, install **Tailscale** and **Join network** (same Tailscale account; you can log in from the browser, or store an auth key as an app secret first and pick it — the key never appears in commands or the audit log), after which each host has a `100.x` private address; or connect them with **WireGuard** (see "How do I connect two hosts with WireGuard?" below), after which each host has a tunnel address.
2. On A's **Network** tab, add a site of type reverse proxy, set **Forward to** to B's Tailscale address or WireGuard tunnel address (it is listed once you have opened B's Network tab; otherwise choose **Another address** and type it), and enter the port of the app on B.

The hop from A to B then runs through an encrypted tunnel and B's port does not have to be open to the internet. Three things to keep in mind: the app on B must not listen only on `127.0.0.1`; uploads and downloads both count against A's traffic; installing a tunnel, joining, changing its settings and disconnecting are all high-risk operations that require re-verification on approval.

For a container app installed from the app catalog on B, the best listen address is B's tunnel address (when installing or under **Change settings**, the drop-down lists B's Tailscale and WireGuard addresses): the port is then reachable only through the tunnel, not from the internet, with no extra firewall setup. When you pick a tunnel address, Hostower also turns on `net.ipv4.ip_nonlocal_bind` on B (written to `/etc/sysctl.d`), because at boot the tunnel interface often comes up after Docker, and without it the container fails to start because it can't bind to that address; this step needs the login account to be root or have passwordless sudo. If you pick `0.0.0.0` instead, note that ports published by Docker bypass host firewalls such as ufw, so block them in your cloud provider's security group.

Without a tunnel you can enter B's public address directly, but that hop is plain HTTP and B's port should be allowed only from A's IP.

For container apps from the app market this can be done in one go: in Installed, open that app's “More” menu, choose “Publish under another host's domain”, pick the entry host and enter the domain. The panel first checks that the two hosts are tunnelled and that the entry host has Caddy, then builds one multi-step request approved once: change the app's listen address to its tunnel address (skipped if it already is), and add a reverse-proxy site on the entry host (if Nginx routes 443 by domain, the domain is added to its map too; see the previous entry). If the site step fails, the listen address is changed back. Afterwards “Open panel” uses the domain automatically. Sites on the app's host that forwarded to this app (for example to `127.0.0.1`) are switched to the tunnel address in the same request, so they don't break when the listen address changes. If the app has a “Public URL” setting (Lumibox, for example), you can tick an option to change it to the new domain as well: such apps accept only one public URL, and passkeys, login cookies and share links are all built from it, so they don't work from any other address.

### Can I open the Hostower panel from more than one address?

Yes. For example `https://panel.example.com` goes straight to the host running the panel, and `https://cn.panel.example.com` is relayed through another host with a better route (see the previous question). Add them under "Settings → Panel → Alternate addresses", one per line, up to 10. Saving requires verification, and the change takes effect after a restart. You can also use the `HOSTOWER_ALT_URLS` environment variable (separated by spaces or commas).

- Alternate addresses must be `https://` and must be the public URL's domain itself or a subdomain of it. That way Passkey works on every address, and no other site is treated as the panel itself. Alternate addresses can't be set while the public URL is an IP.
- The relaying host must pass the original `Host` header through (Caddy does this by default), otherwise live pages can't connect.
- Links, notifications, single sign-on callbacks and the MCP endpoint sent by the panel still use the public URL.

### I want one account to sign in to the panel, 3x-ui, OpenList and other apps

Install **Authelia** (unified sign-in) from the app catalog, then:

1. At install time, enter the sign-in page's domain (for example `auth.example.com`), a username and an email, and choose an app secret as the password. Sites that use it must be under its parent domain (`example.com`) for the sign-in state to carry over.
2. On the Network tab, add a reverse-proxy site (HTTPS) for the sign-in domain that forwards to Authelia's port. If the entry point and Authelia are on different hosts, forward to that host's Tailscale address and set Authelia's listen address to that host's Tailscale address (pick it from the drop-down; the port is then reachable only through the tunnel).
3. Open the sign-in page, sign in with username and password, and add a one-time code app and a passkey under its “Settings”. The verification code asked for while adding them is not emailed; see the next question for how to read it.
4. In “Installed”, click “Unified sign-in” on the Authelia row: choose the sign-in requirement (two steps by default: password plus one-time code, or password plus passkey; one step is also possible), whether a passkey alone may sign in, and register the connected apps.

There are two ways to connect an app:

- **The app supports OIDC** (OpenList, Open WebUI, Portainer, New API and others): add the app under “Unified sign-in” with its callback address and an app secret as the client secret, then enter the issuer (the sign-in page's address), the client ID and the same secret in the app's own settings. The panel itself can be connected too: click “Connect this panel”, and once that is in effect, “Point the panel's single sign-on to it”.
- **The app does not support OIDC** (such as 3x-ui): on the Network tab, turn on “Require sign-in” for its site and enter Authelia's address and port. Visitors who are not signed in are sent to the sign-in page; list paths used by clients, such as subscription links, WebDAV and share links, under “Paths without sign-in”. The app's own password still applies, so you sign in twice, but strangers never even see the app's login page.

Changes to the unified sign-in settings are approved as high-risk operations (you re-verify when approving), because they decide who can sign in to which sites and apps. New settings are validated inside the container first and only take effect if they pass; otherwise nothing changes. If Authelia stops or breaks, sites that require sign-in stop opening (nothing is let through), while the panel's own sign-in methods keep working, so don't leave single sign-on as the panel's only sign-in method.

### Authelia asks for a verification code when adding a one-time code app or passkey, but no email arrives

The Authelia from the app catalog sends no email: notifications that would normally be emailed, including this code, are written to `/config/notification.txt` inside the container.

1. In Authelia's “Settings”, click “Add” and wait until the page says a code has been sent. Only then is it written; before that the file is empty.
2. Run this in a terminal on the host (the container is named “<instance>-authelia”; if your instance isn’t called `authelia`, use its name):

   ```bash
   sudo docker exec authelia-authelia cat /config/notification.txt
   ```

3. The string between the two dashed lines is the code; enter it on the page. It works once and expires after a few minutes; if you send a new one, read the newest block at the end of the file.

The container writes this file as root and only root can read it, so the host's Files tab cannot open it; use the command above. If you are worried, the revoke link in the notification cancels the code, and you can send a new one.

### What does the security check look at, and what do I do about "Urgent" items?

It is the "Security" tab of a host. It combines existing read-only checks and gives a verdict on each: whether SSH accepts passwords, whether root can sign in with one, accounts without a password, whether the firewall and Fail2ban are running, which ports are open to the outside, whether Docker exposes ports past the firewall, pending security updates, and whether a reboot is needed.

- **Urgent**: likely to end badly if left alone, such as SSH on the public internet accepting passwords without Fail2ban, or a database port open to the world. Only these show up under "Needs attention" on the overview.
- **Worth fixing**: a risk, but less pressing, or possibly covered elsewhere (ufw is off, but your cloud provider has a security group).
- **Unknown**: the login account lacks permission, or the system does not provide the information. It does not mean things are fine.

The check changes nothing. The button next to an item takes you to where it can be handled; "Turn off passwords", "Keys only for root" and "Lock these accounts" open the Run page with the command filled in, to be reviewed, submitted and approved as usual. Before turning off passwords, make sure you have a working key yourself; the panel connects with a key or certificate and is not affected.

The overview uses the latest result: a host is checked again only when someone opens the overview and its result is more than a day old. Checking on the "Security" tab updates the overview right away.

### Can Fail2ban ban me or Hostower?

The allowlist always contains the loopback addresses and the address Hostower connects from, and Hostower logs in with a key, so it leaves no failed attempts. If your own public IP changes, add the networks you usually come from to the allowlist.

If you get banned anyway: click unban next to the IP on the “Network” page, or log in from another address or the cloud provider's console and run:

```bash
sudo fail2ban-client set sshd unbanip 203.0.113.7
```

Fail2ban changes firewall rules, so installing it, changing its settings and unbanning are high-risk operations (L2): they can only be approved on the web, with a fresh identity check.

### How do I stop a host replying to ping?

On the Network tab of the host detail page, the firewall card has a "Ping replies" row at the bottom; click "Stop replying". It only changes kernel parameters (no reply to IPv4 or IPv6 pings), written to `/etc/sysctl.d/90-hostower-ping.conf` so it survives a reboot. Pinging out from the host is not affected.

Three things to keep in mind: monitoring that relies on ping (such as an Uptime Kuma Ping monitor) will see the host as down; line tests from other hosts cannot measure latency to it; and it only stops ping replies, so open ports can still be scanned. To expose less, have the firewall allow only the ports you need. If ping replies were turned off by something other than Hostower (your own sysctl setting), the page shows it but does not change it.

---

## Networking: Tailscale and WireGuard

### Tailscale or WireGuard?

Both build encrypted tunnels between hosts, so services can be open to the tunnel only instead of the internet. Both can be installed, configured and uninstalled in one click on a host's **Network** tab; every change is a high-risk operation (L2) that requires re-verification on approval.

- **WireGuard** needs no third party and uses almost no resources. It suits a few hosts that all have public addresses. Hostower can connect two of your hosts in one step, and phones or computers can join as peers.
- **Tailscale** needs a Tailscale account and its coordination servers. In return it traverses NAT automatically, does not need pairing device by device, and lets devices reach each other by name. It suits machines behind NAT or many devices.

Both cards have a **Guide** that walks you through the steps.

### How do I connect two hosts with WireGuard?

1. On A's **Network** tab, click **Create interface** on the WireGuard card (WireGuard is installed along the way if needed). The interface name defaults to `wg0`; use a private network for the tunnel address (the panel suggests one); the listen port defaults to `51820/udp`. If ufw or firewalld is enabled you can open the port at the same time; open it in your cloud provider's security group yourself.
2. On B's **Network** tab, create an interface the same way, with another address in the same network (if you have viewed A's Network tab, the panel avoids A's address automatically).
3. On A's interface, click **Connect another host**, choose B and its interface, and fill in both public addresses. If one side is behind NAT, fill in only the other. This submits one request with one command per host, approved once.
4. When the peer's **Latest handshake** shows a time, it is working. From then on A reaches B at B's tunnel address, and vice versa.

The private key is generated on the host itself and kept in `/etc/wireguard/<interface>.key`, readable only by root; the configuration reads it from that file with `PostUp`. Commands, requests, the audit log and the page only ever show public keys. Risk classification treats the whole of `/etc/wireguard` as a credentials directory and refuses to read the configurations and keys in it; only the `.hostower` description files written by Hostower can be read, and they contain just addresses, ports and peer public keys.

### How do I connect a phone or computer to WireGuard?

1. Install the WireGuard client on the device, create an empty tunnel and copy its public key. The client generates the private key, which never leaves the device.
2. On the host's interface, click **Add peer** and enter that public key; set the allowed address to the device's tunnel address (`/32` for one device); leave the public address empty, as the device connects in.
3. Fill in the rest on the device using the template in the card's **Guide** (it already contains the host's public key and address).

`AllowedIPs` in the template only routes the tunnel network. Do not change it to `0.0.0.0/0` to use it as an internet proxy: WireGuard traffic is easy to fingerprint and is often identified and throttled across borders.

### I already configured WireGuard on the host myself. Will it be changed?

No. Configurations you wrote in `/etc/wireguard` are listed on the card, marked **Configured by hand**: you can view their status and enable or disable them, but Hostower does not change their configuration or peers, and does not read the private keys in them. To manage one from the page, create a separate interface (with another name and port). Uninstalling WireGuard disables all interfaces, including the ones configured by hand.

### Should WireGuard connect over IPv4 or IPv6?

Either works when both hosts have that kind of public address. Their speeds can differ: between the same two data centres, IPv4 and IPv6 often take different carriers and routes, with different latency and loss.

The **Connect another host** dialog has **Test whether IPv4 or IPv6 is better**: it pings the other host 20 times over each kind of address, compares loss, average latency and jitter, and recommends one; **Fill in** switches both public addresses to that kind. For hosts that are already connected, **Test the line** on the peer's row also tests the tunnel itself. It is read-only, needs no approval and takes about ten seconds.

Latency and loss reflect the quality of the route, and throughput usually follows: the path with less loss and jitter also transfers more steadily. The tunnel adding a little latency over the direct path is the encryption overhead and is normal.

### Once two hosts are connected with WireGuard, should Hostower reach the host through its tunnel address?

It is not required but recommended. The panel then reaches that host through the tunnel, so its SSH port no longer needs to be open to the internet (allow only the tunnel network in the firewall), which removes one target for scanning and brute force.

Once the panel's own host is connected to another host, the peer's row on the panel host's WireGuard interface has **Reach through the tunnel**. It replaces that host's address with its tunnel address (the port is kept) and reconnects right away to verify; if the host cannot be reached, the previous address is restored automatically. The host's SSH key is remembered by host name, so changing the address needs no new confirmation.

After that, Hostower reaches the host through that interface, so the page no longer offers disabling or deleting the interface, removing that peer or uninstalling WireGuard, to avoid cutting itself off. To go back to the public address, edit the host's address in the host list.

### Can Hostower cut itself off?

When Hostower reaches a host through a WireGuard interface (its source address is in that interface's network or in a peer's allowed addresses), the page does not offer disabling or deleting that interface, removing or changing that peer, or uninstalling WireGuard. The same goes for Tailscale: when Hostower connects through Tailscale, disconnecting, signing out and uninstalling are not offered. To do any of these, first change the host's address in Hostower to one that does not go through the tunnel.

### What does uninstalling Tailscale do?

It signs out first, removing the device from the Tailscale network; if Tailscale's servers cannot be reached this step is skipped, and you remove the device in the Tailscale admin console yourself. It then stops the service, uninstalls the package, and deletes the package repository added at install time and this device's state in `/var/lib/tailscale`.

---

## Enhanced collector

### How long until the page reflects an installed collector?

Once the request is approved and succeeds, Hostower immediately reconnects the host's sampling, so **Enhanced collector &lt;version&gt;** and the process ranking usually appear within seconds. While waiting, the button shows **Awaiting approval**, then **Installing…**, then **Switching collection mode…**, so it can't be submitted twice. Uninstalling works the same way.

### Does the enhanced collector on my hosts update when the panel updates?

By default it submits the update and you approve it; you can also let it skip approval. Three minutes after the panel starts (and every 6 hours after that), it looks for online hosts whose enhanced collector version differs from the panel's, and groups them by CPU architecture into one update request (L1, submitted by "Collector auto-update"); approve it once under **Approvals** and they all update. By default it never approves anything itself. Each host and version is submitted only once: if you deny it, it is not asked again; expired or failed requests are retried after a day. Hosts that were offline are picked up in the next round after they come back. You can also update yourself with **Update to …** on the process card of the host page.

If you don't want to approve every time, turn on **Collector auto-update** under **Settings → Security → Enhanced collector** (the **Auto-update settings** button on a host's process card goes straight there) (owner only, with on-the-spot verification). These updates then run right away and are recorded in the audit log as "Collector auto-update", noting who turned the switch on and when. Only this one kind of request is let through: a fixed command that only replaces the collector on hosts that already have it, and the program sent must be the one bundled with the running panel (the kernel recomputes its digest). Everything else still waits for approval.

---

## Traffic quotas

### Monthly traffic in the panel doesn't match the provider's panel

The figures on the host page's "Traffic" card and in the overview's "Traffic ranking" come from each interface's cumulative counters, counted like this:

- **Only uplink interfaces count.** Tunnels such as WireGuard, OpenVPN and Tailscale, bridges such as `br0` and `vmbr0`, VLAN sub-interfaces such as `eth0.100`, and bond members carry the same traffic and are not counted twice; virtual interfaces such as `lo`, `docker0` and `veth…` are excluded. To bill by a single interface, choose it under "Interface counted" in "Set quota".
- **Days follow the time zone of the machine running the panel.** If your provider bills in another time zone, the first and last day of a period can differ by a few hours of traffic.
- **Traffic while the panel was disconnected or restarting is caught up**; when a host reboots, the few seconds between the last sample and the reboot are lost.
- **Traffic used before the host was connected can't be measured.** Enter the usage your provider shows for this period in "Set quota" and the period is aligned to it. Calibration only applies to the current period and expires with it; changing the billing mode, interface or reset day also clears it.

Your provider's bill is authoritative.

### Network rates are lower after upgrading

Network rates now use the same rule as monthly traffic and only count uplink interfaces. Before, traffic on tunnels and bridges was added on top of the physical interface, so the same traffic was counted twice and the numbers were too high. History stored before the upgrade still uses the old rule.

### I didn't get a traffic alert

When an alert percentage (80%, 95% and 100% by default) is reached, or the quota is projected to be exceeded at the current rate, a notification goes to channels subscribed to "Traffic alert level reached" and "Projected to exceed traffic quota"; each level is sent once per period. Existing channels get both ticked on upgrade; if you unticked them, tick them again under "Settings → Notifications & bot". The projection needs at least a full day of data in the period.

---

## Resource alerts

### When are disk, memory and CPU alerts sent?

Hostower decides from the samples it already collects; it does not run anything extra on the host. The default alert lines are:

- **Disk**: any mount point above 90% for 5 minutes;
- **Memory**: usage above 90% for 5 minutes (buffers and cache do not count as used);
- **CPU**: usage above 90% for 10 minutes.

A single dip below 90% restarts the timer. Once an alert is sent, the same thing is not reported again until usage falls back (disk below 85%, memory and CPU below 80%) and stays there for 5 minutes; then a recovery notice is sent. Nothing is judged while a host is offline, and restarting the panel does not resend alerts that have not recovered. You can change the alert lines; see the next question.

Notifications go to channels subscribed to "Disk almost full", "High memory usage" and "High CPU usage". Existing channels get all three ticked on upgrade; untick them under "Settings → Notifications & bot" if you do not want them.

### The alert lines are too early or too late. How do I change them?

Open the "Alert lines" card under "Settings → Notifications & bot". The first row is the default for every host without its own setting. With "Set one host" you can move a single line for that host, or choose "Don't notify" to turn one off (for example on a machine whose CPU is always busy). There is also an "Alert lines" button above the charts on the host page.

You only set the line and the duration; the recovery line follows automatically: 5% lower for disks, 10% lower for memory and CPU. After you raise a line, alerts already sent no longer count, and crossing the new line notifies again. Only the owner can change this, and every change is written to the audit log.

### How do I keep notifications from waking me at night?

Edit the notification channel, turn on "Quiet hours", and set a start and end time (it may cross midnight, for example 23:00 to 08:00). During that time only urgent notifications are sent: serious ones such as a host going offline or a failed run, and requests waiting for approval. The rest (host back online, disk almost full and so on) are kept and sent as one summary when quiet hours end. A panel restart does not lose them.

Each channel has its own quiet hours, so your phone can stay silent at night while the group chat keeps receiving. Times use the time zone the interface was set to when you saved; the form shows it.

### How do I avoid a flood of alerts while I reboot or move a host?

Open the host's page and, in the "Notifications" row of the "Maintenance" card, choose "Start maintenance": 1 hour, 4 hours, until tomorrow morning, or a time you pick. Until then no offline, resource, app, certificate or site notifications are sent for that host, and its page and the overview show "Maintenance". It ends by itself, or earlier with "End maintenance". If something is still wrong when it ends, you are notified as usual.

Approvals, run results, traffic and security notifications such as logins are not affected. When you reboot a host from the panel, it gets 15 minutes automatically.

### The disk is nearly full. How do I find out what fills it, and clean up?

Open the "Disk" tab of that host (the "Disk usage above 90%" notification leads straight there).

- **What takes up space**: go through the directories level by level; click a name to go deeper. Only this one partition is measured, for some twenty seconds at most; if a directory is too large to finish, the ones not measured yet are marked so you can open them separately.
- **Largest files**: up to 30 files over 50 MB on this partition; click a name to open its directory in "Files".
- **Safe to clean up**: the package cache, old systemd logs (the latest 200 MB stay), temporary files untouched for 30 days, dangling Docker images and the Docker build cache. Tick what you want and submit; it runs once approved. Temporary files and Docker items make the request L2, because what is deleted cannot be brought back.

The panel does not guess whether anything else may be deleted, and there is no "delete this directory" button. For the usual suspects: remove unused images one by one on the "Containers" page; very large `*-json.log` files under `/var/lib/docker/containers/` are container logs, so give the container a log size limit (`logging.options.max-size` in compose) and recreate it, which also removes the old log.
If the login account is neither root nor allowed to use sudo without a password, some directories cannot be read and the numbers are too low.

### When are certificate expiry reminders sent?

The panel checks the certificates on every host every 12 hours and sends one reminder each at 14, 7, 3 and 1 days left and once after expiry; a renewed certificate starts over. It looks at two kinds of certificates:

- **Managed by certbot** (Nginx + Let's Encrypt): it reads the expiry date certbot reports;
- **Other HTTPS sites** (obtained automatically by Caddy, or using an existing certificate): the panel connects to the site's domain once, like any visitor, and reads the certificate's expiry date.

Caddy and certbot normally renew about 30 days before expiry, so a reminder usually means automatic renewal is failing (the DNS record changed, port 80 is blocked). These sites are not checked: sites addressed by IP, Caddy's self-signed sites, sites reachable only from a private network or Tailscale, and sites the panel cannot reach.

Reminders go to channels subscribed to "Certificate expiring". Existing channels get it ticked on upgrade; when no channel subscribes, the check does not run.

### Can my phone alert me right away when a request needs approval?

Yes. On the phone or computer that should receive notifications, open Hostower, go to "Settings → Notifications & bot → Add channel", choose "This device", tap "Turn on push" and allow notifications when the browser asks. A test notification appears next; seeing it means it works.
Tapping a notification opens the request it is about. It only contains a summary; approving still happens on the page. To receive them on several devices, add each device once from that device.

- **iPhone and iPad**: first tap "Share → Add to Home Screen" in Safari, then open Hostower from the Home Screen and add the channel there (iOS 16.4 or later). Hostower on the Home Screen is separate from Safari, so you sign in again the first time.
- **An HTTPS address is required**; browsers insist on it.
- **Nothing arrives**: read the reason shown under the channel in Settings. Chrome and most Android browsers relay through Google's service, so a phone that cannot reach Google receives nothing; use Telegram, Feishu, Discord or email instead. After clearing site data or turning notifications off, add the device again.
- **Who can read it**: the content is encrypted on the panel and only that device can decrypt it. The push service in between only knows that there is a notification.

### Can I be reminded before a host expires? How is the cost worked out?

Yes. On a host's "Summary" tab, find "Provider and cost" and fill in the provider, expiry date, renewal period, price and renewal page (all optional). It works for hosts declared in the configuration file too; the file is not changed.

- **Reminders**: channels subscribed to "Host expiring soon" get one message at 30, 7, 3 and 1 day(s) left and one when the host expires; hosts renewed monthly start at 7 days. Existing channels are subscribed automatically when you upgrade. The same hosts also show up under "Needs attention" on the overview.
- **After renewing**: click "Renewed" to move the expiry date forward by one period. It only updates the record in the panel and pays for nothing. Do this for hosts with automatic payment as well, or change the date.
- **Cost**: the monthly total is below the host list on the overview, one figure per currency with no conversion. Quarterly, half-yearly and yearly prices are spread over the months; "Not renewing" is left out.

You enter all of this yourself: the panel does not ask the provider and does not send it to the host. Only the owner can see it, and dates follow the clock of the machine Hostower runs on. Deleting the host clears it.

### Will I be notified when an app goes down?

Yes. Every 5 minutes the panel looks at the container apps installed from the app catalog on each host and sends "App not healthy" when a container crashed (exit code other than 0, or 137/143 from being stopped), keeps restarting, fails its own health check, or is gone entirely.
It only fires after two checks in a row (about 10 minutes) show the problem, so a quick restart or an image pull will not bother you; once it recovers you get "App back to normal".

Not counted as problems: apps you stopped yourself in the panel, the time while a request is running against the app (start/stop, update, settings change, uninstall), old instances already moved to another host, and command-line tools (no long-running container).
Apps on an offline host are not checked; going offline has its own notification.

Notifications go to channels subscribed to "App not healthy" and "App back to normal". Existing channels get both ticked on upgrade; when no channel subscribes, the check does not run. It only reads container states, never logs or app data.

### Will I be notified when a website is down?

Yes. Every 5 minutes the panel opens the home page of the Caddy and Nginx sites on the "Network" page like an ordinary visitor. If a site cannot be reached, has a bad certificate or returns 5xx (such as 502) twice in a row (about 10 minutes), you get "Site down", and "Site back up" once it recovers. 4xx answers count as fine, because many sites ask you to sign in first. The last result and response time are shown under the site's address.

Not checked: sites on a bare IP address, domains that point to a private address, hosts that are offline, and sites whose check you turned off (the heart button in the site's row). The request carries no credentials and the page content is not read. When you upgrade, existing channels get both notifications ticked automatically; if no channel subscribes, nothing is checked.

### Will I know if someone signs in to a host with my key?

Yes. Every 10 minutes the panel reads each host's SSH login log. When a source address it has never seen appears, it sends "Host login from a new address" with the host, account, source, authentication method and time; "Logins" on the host's page also marks it as "New source".
If it was not you, replace that account's keys and password right away, and look for unfamiliar public keys in `~/.ssh/authorized_keys`.

The first time the panel looks at a host, all existing sources count as known, so you do not get a flood of messages. Addresses in the same network (IPv4 /24, IPv6 /64) count as one source, so a home connection that changes its address usually does not keep alerting you. The panel's own connections and terminals opened in the panel do not count. A source that has not appeared for 180 days is forgotten and reported again next time.
Reading the whole login log needs root or passwordless sudo; without it, only logins that opened a terminal are visible. If no channel subscribes, nothing is checked.

### How do I know who is signed in to the panel?

“Settings → Security → Signed-in devices” lists the sessions that are signed in right now: which device and browser, from which address, how they signed in, when they signed in and when they were last used. The one you are using is marked. You can sign out any of the others individually; it takes effect immediately, and terminals and pages it has open are cut off within half a minute.
When a device or address that has never signed in before signs in successfully, a “New device signed in to the panel” notification is sent (subscribed by default). The same browser on the same operating system counts as the same device, and the same network (IPv4 /24, IPv6 /64) counts as the same address. Anything not seen for 180 days is forgotten and reported again when it returns.
If you see one you don't recognise, sign it out first, then change your password and check your passkeys and authenticator; when in doubt, use “Revoke all sessions”. The device name comes from what the browser says about itself and can be faked, so treat it as a hint.

### How do I feed the metrics into Prometheus or Grafana?

Go to Settings → Security → Metrics endpoint and click Issue (you verify your identity first), then copy the token and the configuration shown below it into your Prometheus configuration file. The token is shown only once; if you lose it, reissue it and the old one stops working at once.

The token can only read `/metrics` and works on no other endpoint. The output is sample data the panel already holds (online state, OS version, CPU, memory, disks, network, container usage, traffic usage, host aliases); scraping runs no command on any host. At most 30 scrapes per minute, which covers Prometheus's usual 15-second or 1-minute interval.

A 401 means the token is wrong or none has been issued. A 429 means you are scraping too often, or a wrong token was tried many times in a short while; wait a minute.

---

## Speed test and leak check

### The leak check says WebRTC: "The panel's STUN port received no request from this device". What now?

During a leak check the panel opens UDP port 3478 for one minute and answers the browser's STUN requests, which shows the public address WebRTC gets. If no request arrived, there are two possibilities:

- The proxy client blocked WebRTC's UDP. Nothing leaks in that case, so you can leave it.
- UDP port 3478 on the panel isn't reachable from outside. Allow `3478/udp` in the firewall of the host the panel runs on; when the panel runs in a container, also add `"3478:3478/udp"` to `ports` in `compose.yaml`. If the panel's domain is proxied by Cloudflare (orange cloud), UDP can't get through and this check can't run.

The exit address is the source address the panel sees on the connection: it only represents what websites see when the panel is also reached through the proxy.

### How do I check for DNS leaks?

A DNS leak means your traffic goes through the proxy while name lookups still go to your local ISP's resolver, which can then see which domains you visit. For the panel to spot this, your device has to look up a name that only the panel can answer, so two things come first (owner only):

1. At your domain, add an NS record that points a dedicated subdomain at the panel's host name, for example `dnscheck.example.com  NS  panel.example.com`.
2. On the Speed test page, open "DNS check settings" at the bottom of the "Leak check for this device" card, enter that subdomain and save.

After that, "Start check" adds a DNS row listing the resolvers your lookups went out from. During a check the panel opens UDP port 53 for one minute, so allow `53/udp` in the firewall of the panel's host. When the panel runs in a container, publish the port as well; port 53 on the host is often taken by the system's own resolver service, and publishing on the public address avoids the conflict, for example `203.0.113.10:53:53/udp`.

"Host DNS" in the same card checks a host instead: the panel has it resolve a random name (a read-only command) and shows which resolver the lookup went out from.

This item looks at the path the device itself uses to resolve names. When the browser opens pages through an HTTP or SOCKS proxy, the proxy resolves the names and this path is not used; in TUN mode you should see the resolver on the proxy's side here.

---

## Updating Hostower

### Do I need to move my database for v0.43.0 → v0.44.0?

Normally no. Official Linux builds and images bundle the official C version of SQLite 3.55.0 with the signed program. No host SQLite installation, update or data export/import is needed. Schema 44 stays unchanged, so the switch creates no automatic snapshot.

- **Before upgrading**, stop the panel. Copy the whole data directory (default `/data` inside containers), including `hostower.db-wal`, and save any external master key separately. Allow only one panel to write to these files. Update as usual. **Settings** shows the running version. `hostower version` identifies the binary you invoked and its SQLite version.
- **Paths containing `#`, `?` or `%HH` such as `%20`** may have sent the old database elsewhere. Before upgrading, use the old `hostower backup` for an encrypted backup. Test `hostower restore` in a separate empty directory with a simple path. If the database is missing, locate the original. Never create a blank file. The new version stops if it detects old data without the expected `hostower.db`.
- **To revert manually**, first use the new panel to return multi-instance connections to a compatible setup. Older templates can overwrite them. Disable automatic updates, stop the panel and back up again. After an in-panel update, move `update/` outside the data directory for safekeeping. Otherwise both host and container deployments may restart the newer copy. Start the v0.43.0 binary or image with the same data and master key. No `rollback` is needed for the unchanged schema.

### New features don't show up after an update

Hostower is a single-page app. After the server restarts with a new version, open pages reconnect automatically and **Settings** shows the new version number, but the page code itself is still the old one. Hard-refresh once with `Ctrl+F5` (`Cmd+Shift+R` on a Mac).

### The panel won't start after an update, or I want to go back to an older version. What do I do?

When a new version needs to upgrade the database structure, it first keeps a snapshot in `db-snapshots/` in the data directory (the latest 3 are kept). If the snapshot cannot be saved (the disk is full, for example), nothing is upgraded and your data stays as it was.

- **You updated from Settings → Updates and the new version won't start**: the next start goes back to the previous version automatically. If the new version had already upgraded the database, the snapshot is put back as well. The failure is written to the audit log and sent as a notification. Automatic updates skip that version from then on; you can still retry it by hand.
- **Restore a pre-upgrade snapshot only if a schema change prevents the older version from opening the database.** Stop the panel, switch back to the older image or binary and run the following commands.

```bash
docker compose run --rm hostower rollback              # list the snapshots and the version each one came from
docker compose run --rm hostower rollback <snapshot>    # put that one back
```

The database that was replaced is moved to `db-snapshots/replaced-<time>/` and never deleted. Changes and audit records made after the snapshot exist only there. Delete it yourself once you no longer need it.

### Why does Settings say "This build has no update source configured"?

Automatic updates only work for official releases, because they verify the release signature with the release public key. A self-built binary has no release key; update it by replacing the binary or image yourself.

### Where is the initial password?

In the `initial-password` file in the data directory; it is never written to logs. With Docker:

```bash
sudo cat data/initial-password   # run in the directory that holds compose.yaml
```

After signing in, change the password and add a Passkey or authenticator as soon as possible. If every sign-in method is lost, run `hostower auth reset-password` on the server.

### How do I see what was done in a terminal session?

Find that "Open interactive terminal" entry under Activity and open it to replay the session: you can drag the slider and change the speed, and pauses longer than 1.5 seconds are shortened. You can also download the recording (asciicast format) and play it with `asciinema play`.

A recording holds only the terminal's output. Keyboard input is not recorded separately because it may contain passwords. If the panel's disk is full and the recording cannot be written, the terminal is disconnected at once.

### How do I keep a copy of the audit log on another machine?

Under Settings → Security → Audit forwarding, choose syslog or Webhook, enter the receiver, verify your identity and save. From then on, every audit record is also sent there (with its sequence number and hash). If the panel's machine is compromised the local audit log can be altered, but the copy already sent cannot.

- **syslog**: write `host:port` and pick TLS, TCP or UDP. Messages are RFC 5424 with the record's JSON as the body.
- **Webhook**: the panel POSTs `{"source":"hostower","records":[…]}`, at most 50 records at a time; an optional token goes in the `Authorization: Bearer` header. Only a 2xx response counts as received.

An unreachable receiver does not affect anything the panel does: records queue up and are sent in order once it is back (the same record may arrive twice; de-duplicate on `seq`). Only records written after you turn it on are sent, never the history. UDP, TCP and `http://` are not encrypted; use them only on an internal network or through a tunnel.

### How do I avoid leaving a long-lived key on my hosts? (Short-lived SSH certificates)

On the host's Network tab, click "Turn on short-lived certificates" on the "SSH login" card. This is a request you approve: it writes the public key of the panel's signing key (CA) to the host and makes sshd trust it. From then on, every time the panel logs in to that host it signs a certificate valid for 5 minutes and discards it afterwards.

- Once the request has run, click "Reconnect"; the card shows "Short-lived certificate" when it is in use. If it says the login still used the key, the reason the certificate was not accepted is shown next to it.
- The panel cannot lock itself out: if the certificate is not accepted, it falls back to the old key.
- Once the certificate is in use you can click "Remove the old key" to delete it from the host's `authorized_keys`; leave it if you want a fallback. After removal, the panel's signing key is the only credential for that host — it lives in the data directory, so back it up.
- Requirements: OpenSSH 8.2 or newer on the host, a login account that is root or has passwordless sudo, and an accurate host clock. The host the panel itself runs on does not go through SSH and cannot use this.
- To turn it off, click "Turn off short-lived certificates". The panel only really turns it off after a login with the key has succeeded.

### A service will not start. How do I see why and restart it from the panel?

Open the "Services" tab of that host. Failed ones come first; click a name to see why it exited, what it uses and the last 200 lines of its log, without opening a terminal.
Start, stop, restart and the start-at-boot switch each create a request that runs once it is approved, like everything else. The page refreshes itself twice afterwards, because some services only exit a second or two after starting.

- **Services that can lock you out**: for SSH, networking, the firewall, private network tunnels, the container engine and the panel itself, stopping or restarting first explains the consequences, and the request is L2, so you verify your identity on the spot.
- **"On demand"**: such a service has no start-at-boot setting because another service, a timer or a socket starts it, so there is no switch.
- **The log is empty or incomplete**: the login account needs passwordless sudo (or membership of the `systemd-journal` group) to read all logs.
- **No list at all**: only systemd is supported. Systems that use OpenRC, such as Alpine, say so; use the terminal there.

### How do I upgrade system packages or restart a host from the panel?

The **Maintenance** card on the host's **Overview** checks the host with a read-only command, so you don't need to log in to the server:

- **Login account**: whether it is root, has passwordless sudo, and is in the docker group.
- **Hostname**: whether it resolves. If it doesn't, sudo warns `unable to resolve host` every time. **[Fix]** adds it to `/etc/hosts` (`127.0.1.1`); the request is L1.
- **System updates**: how many packages can be upgraded and how many of them are security updates; you can expand the list. **[Upgrade]** refreshes the package lists and then upgrades everything (apt `full-upgrade`, dnf `upgrade`), keeping the host's current configuration files when they changed; the request is L1. apt and dnf are supported.
- **Restart**: whether the system asks for a restart and which packages asked for it (`/run/reboot-required` on Debian and Ubuntu). **[Restart]** submits an L2 request; the restart begins one minute after approval (`shutdown -r +1`).

All of these need the login account to be root or have passwordless sudo. Each creates a request, and the approval shows the exact command. On hosts with **High** sensitivity the level goes up one more step.

### How do I make the panel back itself up automatically?

Turn it on under "Settings → Panel → Automatic backup": set a passphrase (at least 12 characters), the time of day and how many backups to keep, and verify your identity once when saving. The panel then backs itself up every day to `panel-backups/` in the data directory and reads each file back to verify it. You can also click "Back up now" at any time. A backup contains the database, the master key, the audit log and terminal recordings, in the same file format as `hostower backup` on the command line.

- **Keep the passphrase somewhere outside the panel.** The panel stores it encrypted, only uses it to make backups, and never shows it again. If it is lost, the backups can't be restored. If you change it, earlier backups still need the old one.
- **Copy the files elsewhere yourself.** They are on the same machine as the panel and are lost with it. Backups contain the master key, so they can't be downloaded from the web page; get them on the server:

```bash
docker compose cp hostower:/data/panel-backups ./panel-backups      # container install: run in the directory with compose.yaml
sudo cp -r /var/lib/hostower/panel-backups ./                       # running the binary directly: use your own data directory
```

- **Restore from the command line** with `hostower restore`; see the next question.
- If an automatic backup fails, a notification is sent ("Panel backup failed", subscribed by default) and the settings page shows the reason. If there isn't enough free space, nothing is written.
- If the panel was stopped at the scheduled time, it makes the backup after the next start.
- **You can change how many to keep at any time** (1 to 60). With a lower number, older automatic backups are deleted as soon as you save; files made on the command line are never pruned automatically.
- **Delete backups you don't need right in the list**, including those made on the command line. You verify your identity first, and a deleted backup can't be recovered.

### How do I back up the panel, or move it to another machine?

On the server, run `hostower backup` and enter a passphrase twice when prompted (at least 10 characters; it is not echoed):

```bash
docker compose exec hostower hostower backup        # with a container deployment, run it in the directory that holds compose.yaml
sudo -u hostower HOSTOWER_DATA=/var/lib/hostower hostower backup   # when running the binary directly, use your own data directory
```

The panel keeps running. The backup file is written to `panel-backups/` in the data directory by default (`-o` chooses another location) and contains the database, the master key, the audit file copy and archives, and terminal recordings; add `--no-recordings` to leave the recordings out. The whole file is encrypted with the passphrase, which is stored nowhere: **lose it and the backup cannot be restored**. The backup file plus the passphrase equals every host credential, so keep the two apart.

To move to a new machine: install the same or a newer version there, **do not start it yet** (or stop it first), copy the backup file over, then:

```bash
hostower restore hostower-20261201-030000.htbk
```

If the data directory already holds data it refuses; add `--force` to continue, and the existing data is moved into a `pre-restore-<time>` directory instead of being deleted. Start the panel once the restore finishes. A backup from a newer version cannot be restored; upgrade the program first.

If the access address (domain) changes, Passkeys are bound to the old domain: sign in with the password and add them again. Managed hosts need no change; SSH credentials and host keys are in the backup.

For scheduled backups from a script, put the passphrase in a file only you can read and point `--passphrase-file` at it. Every backup and restore is written to the audit log.
