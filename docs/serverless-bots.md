# Host a bot on this server

An administrator can enable **TELESRV_SERVERLESS_ENABLED** under server settings. It defaults to off. Changes take effect within a second. Disabling hosting pauses every hosted program. Turning it back on resumes the saved programs.

## Deploy

1. Create a bot in BotFather or choose one you own. Stop any external responder for that bot first to avoid duplicate replies.
2. Open the BotFather Mini App, choose the bot and open **Serverless → Command hosting**. Choose a single JSON file up to 3,500 bytes, then select **Deploy commands**.
3. Alternatively send this entire message to BotFather, replacing the bot username.

```text
/serverless @yourbot {"Commands":{"/start":"Welcome! Send /hours for opening times.","/hours":"Open 09:00–17:00 on weekdays."}}
```

Open a private chat with the bot and send /start. Check the deployment with `/serverless @yourbot status`. Remove it with `/serverless @yourbot off`. Removing it deletes the saved program. Editing a deployment replaces the whole program.

## Optional contributions

```json
{
  "Commands": {
    "/start": "Welcome! Use /help for details.",
    "/help": "You can support this bot with /stars or /gram."
  },
  "Monetization": {
    "Stars": 5,
    "GRAM": 1
  }
}
```

The bot offers a native Stars invoice for /stars and shows the bot's local Wallet address and requested amount for /gram. The user must review and confirm the payment. GRAM is simulated on this server. The amount is denominated in whole units. A Wallet transfer does not trigger an order callback. Use this for voluntary contributions only. Omit a currency to disable it or omit Monetization to disable both. BotFather shows the current availability. No fiat or external cryptocurrency checkout is supported.

## Prompt for an AI assistant

> Generate only a JSON object for a hosted BotFather program. Use a Commands object mapping slash commands to literal text replies. Include /start. Use at most 32 commands with 1–32 lowercase ASCII letters, digits or underscores after the slash. Each reply must be nonempty and at most 1500 UTF-8 bytes. Keep the entire JSON under 3500 UTF-8 bytes. Do not define /stars or /gram. If requested, include a Monetization object with Stars or GRAM or both, using integer amounts from 1 to 100000. Never include credentials, tokens, executable code, markdown fences, network requests, variables, loops, storage, or unsupported fields. The bot handles private chat commands only. Here is what my bot should do …

The JSON editor interprets only fixed commands. Use the ZIP method below for Python or Node. There is no filesystem or network access from a program. Bot tokens belong outside this editor and outside AI prompts.

## Upload a file or a game

Open **Moderation → Serverless** as an administrator to turn hosting on. Enable approval to require an explicit grant. Owners use **Request access** in BotFather or send `/serverless request`. Pending requests appear first. Assign 1–1024 MiB per owner, shared across deployments, then choose Allowed and save. The default is 4 MiB. In open mode all users have access except those explicitly blocked. Requiring approval pauses anyone without an explicit grant. Blocking stops replies and app delivery but preserves files.

In BotFather, choose the bot and open **Command hosting** for a single JSON file or **Deployment hosting** for ZIPs. One deployment replaces the previous program on that bot. Command files have an independent 3,500-byte limit and do not consume the deployment quota. The check runs without changing the live bot. It validates the command schema, payment amounts, paths, unpacked size, HTML entry and direct asset links. It cannot test every JavaScript interaction. Review the report and select **Deploy package**. Open the bot, send /start, then tap **Open app**. Uploading commands alone replaces any existing app. Use HTTPS on a public deployment. Loopback addresses only reach the device running the server.

ZIP layout, with no enclosing folder

    bot.json
    app/index.html
    app/game.js
    app/art.png

For a command-only bot, only bot.json is required. If app files exist, include app/index.html. Use up to 4096 entries, 64 MiB compressed and unpacked, subject to the owner's quota. Supported extensions are json, html, js, mjs, wasm, css, png, jpg, jpeg, webp, avif, gif, mp3, wav, ogg, m4a, mp4, webm, woff, woff2 and ttf. Use plain relative paths with letters, numbers, dots, hyphens and underscores. Keep backend code out of app/. Do not include links, credentials or remote dependencies. All files are public. The sandbox supports local projects and file downloads. It cannot read the account, host cookies or other apps’ storage. Payments use /stars or /gram in the bot chat. Review third-party packages before publishing.

For an AI assistant building the ZIP, append this to the JSON instructions above

> Put the command JSON in bot.json at the archive root. Create a self-contained mobile browser game in app/index.html with inline CSS and JavaScript. Use touch and keyboard controls. Use relative URLs for bundled assets and document.baseURI for URL resolution. Use localStorage for preferences and await OwpFiles.put(name, blob) for larger projects. Use a user-initiated download link with a blob URL for exports. Keep dependencies in the bundle. Do not rely on external requests or Telegram credentials. Keep all payments in bot chat and list the enabled payment commands in /start. Validate the ZIP structure and test play, restart and mobile resizing. Return the ZIP and list the tests you actually completed.

## Browser storage, media and exports

Launch from the bot menu at `/miniapps/hosted/<bot-id>/`. A direct link to the raw `index.html` asset skips the storage bridge. The server provides the new bridge even for previously deployed bundles. Apps using native IndexedDB directly must switch file operations to `OwpFiles`.

- Use `localStorage.getItem`, `setItem`, `removeItem`, `key`, `length` and `clear` for text. Maximum serialized size is 262,144 UTF-16 code units per bot. Use `await OwpFiles.flush()` to confirm delivery of previous text writes before closing. The browser may impose a smaller shared quota.
- Use `OwpFiles` for up to 128 local Blob or File objects totaling 64 MiB per bot. Keys must be 1–160 characters. Writes are asynchronous. Check for errors, including when the WebView has storage disabled. A missing key returns null.
- Storage belongs to a bot and browser profile on this origin. It can be shared between accounts using that profile. It does not sync across devices. Clearing website data or using an ephemeral WebView can remove projects. Do not store secrets or sensitive files. Replacing code on the same bot retains its projects.
- Use a regular file input and `URL.createObjectURL` for previews. Use a download link with a filename on a user click. Actual saving and codec support depend on the client. Rendering happens on the device. The browser can fetch the bundle's own files, use blob workers and run single-threaded WebAssembly. External APIs and CDN files are blocked.

```js
// Save a user-selected file and title.
await OwpFiles.put('source', input.files[0]);
localStorage.setItem('title', 'Draft');
await OwpFiles.flush();

// Restore and prepare a visible download link.
const file = await OwpFiles.get('source');
if (file) {
  link.href = URL.createObjectURL(file);
  link.download = file.name || 'export.webm';
}
// Revoke the object URL when the preview is discarded.
// await OwpFiles.remove('source') deletes the local file.
```

For a quick test, use a spare bot with **Deployment hosting** access. Upload **Clip-Check.zip** and deploy. This replaces the selected bot's current deployment. Open the bot menu, choose a small video, close and reopen the Mini App, then use **Export original**. Remove the saved clip when finished. No video is uploaded to the server.

## Additional bot names

Use **BotFather → Edit Info → Buy via PremiumBot**, or send PremiumBot `/botname @yourbot @anothernamebot`. Check the recipient and Stars price before confirming. Return to Edit Info and use **Move up** to set display order. Sales must be enabled on the server.

## Python and Node workers

1. In **Moderation → Serverless** enable hosting. For the owner choose **Allowed**, select **Allow code**, set CPU seconds, RAM and storage, and save. Open access to JSON hosting alone does not authorize code. With approval enabled, an owner first sends `/serverless request`.
2. Open **BotFather → your bot → Deployment hosting**. Select a ZIP with exactly one entry point at the root. Python uses `main.py` and packages under `lib/`. Node uses `main.js`, an optional `package.json` and packages under `node_modules/`. Dependencies must already be bundled. There is no install step. Use portable pure Python or JavaScript modules, or binaries matching the selected worker (Ubuntu amd64 glibc for native, Linux arm64 musl for the Mac VM). Remove links, test fixtures, caches and nested archives. No bot token is needed.
3. The server boots the package and sends a synthetic /start event. Deployment rechecks the same files and limits before replacing the previous version. A successful check verifies a valid reply to /start. Test other commands separately.
4. Each private message starts a fresh isolated worker. Read one line of UTF-8 JSON from stdin with fields `text`, `user_id`, `bot_id` and optional `language_code` (the sender’s client locale). Mini Apps receive `user.language_code` in signed launch data. Choose the matching localized copy in your own code and fall back to English. Write one plain text reply of 1–4096 UTF-8 bytes to stdout and exit. One virtual CPU, 1–5 CPU seconds and 320–768 MiB RAM per invocation. VMs time out after CPU time plus 3 seconds. Podman stops the container after CPU time plus 1 second. One invocation runs at a time on this server. Each VM or Podman guest runs as an unprivileged user with a 4 MiB temporary directory. It has no network, persistent state, host folders or environment secrets. Uploaded storage is shared per owner at 1–1024 MiB.
5. Optional `bot.json` declares commands and Monetization as above. The host handles /stars and /gram. The code handles the rest. A separate optional `app/index.html` launches in the bot menu. Only files inside app/ are published. Removing the Python & Node grant stops code execution. Blocking the owner also blocks the browser app.

### Prompt for generating a worker

> Build a complete ZIP for the OwpenGram private-message worker. Use either Python 3.12 main.py with modules in lib/ or Node 24 main.js with preinstalled modules under node_modules/. Read exactly one JSON event from stdin containing text, user_id and bot_id. Always reply to /start. Write a single plain text response to stdout, no logs or debug output, 1–4096 UTF-8 bytes. Exit promptly. No polling, network, tokens, shell, permanent storage or external services. Include all dependencies as regular files. No enclosing folder. Include a valid bot.json with Commands and a /start greeting if using host-managed payments. Only integer Stars and GRAM are supported. Put optional public browser assets under app/, separate from private code. Test with a single-line JSON event. Describe each test and its actual result.

### Runtime location

### Ubuntu native execution

The Ubuntu package selects `native` in `data/botvm/backend`. Run `sudo bash setup-ubuntu.sh check` from the unpacked release. Python and Node.js start only on demand. Each event runs inside a fresh Bubblewrap namespace under a transient systemd user service. No image, container daemon or guest OS is required. The interpreter sees a read-only system runtime, read-only package, private process and network namespaces and a cleared environment. Do not depend on temporary storage. The host kernel is shared. Keep public code uploads restricted to trusted owners until you have verified the host isolation policy.

Start with 2 CPU seconds, 384 MiB memory and 4 MiB storage per owner. One event runs at a time. Other concurrent requests may receive a busy response. Limits include 75% of one logical core, 24 tasks, no swap and a wall time of twice the CPU seconds plus one second. Each interpreter incurs startup work. No per-bot process remains idle.

In Moderation → Serverless choose a bundle policy. Standard permits ZIP uploads with separate code approval. By request requires the owner to use Request hosting in BotFather, then an admin selects Approved under Bundles and checks Allow code for executable packages. Open grants code access to new owners while preserving existing user restrictions. Freeze uploads retains the previous runtime policy. Suspend all pauses bundle execution and Mini Apps without deleting them. The master hosting switch also pauses JSON commands. Account blocks take precedence. Changes apply to subsequent requests.

### Optional Linux containers

Run the service as a dedicated unprivileged Linux user with rootless Podman at /usr/bin/podman, cgroups v2 and delegated CPU, memory and PID controllers. Preload either or both trusted local images under that same user before startup.

```sh
podman pull docker.io/library/python:3.12-alpine
podman pull docker.io/library/node:24-alpine
```

At startup, hosting runs a short probe for each interpreter. Check Moderation → Serverless. A missing runtime, failed limit setup or missing image disables that language. Restart after installing images. Workers have no network, a read-only code mount, a 4 MiB temporary filesystem and one CPU. Dependency installation must happen before upload. Containers share the Linux kernel. Use a dedicated worker host for untrusted public submissions. For two cores and 4 GiB RAM, start with 384 MiB and 2 CPU seconds, and increase only after measuring available resources. Limit each archive to 64 MiB compressed and unpacked. User quotas cover all unpacked ZIPs together, up to 1 GiB.

### Optional Apple Silicon VM

To explicitly opt into the VM on this Mac, write the single word `vm` to `data/botvm/backend` under the deployment root and restart. Use `podman` or remove the marker to return to containers. Use `off` to disable code. The host never executes uploaded scripts directly.

The guest images live in data/botvm under the deployment root. This build targets Apple Silicon with Homebrew QEMU at /opt/homebrew/bin/qemu-system-aarch64 and Hypervisor.framework. Images are built from Alpine 3.23 arm64 packages, including the Python or Node runtime. Build tools and guest init are in deploy/botvm. If the runtime is missing or a guest fails, the server refuses the deployment. It never falls back to executing the upload on the host.
