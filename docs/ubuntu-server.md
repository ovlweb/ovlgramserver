# OwpenGram on Ubuntu amd64

Fresh installation only. Target Ubuntu Server 24.04 LTS, systemd, amd64, cgroup v2, two cores and 4 GiB RAM. The archive contains compiled binaries, public language and sticker seeds and two example bots. It contains no live accounts, database, bot tokens or RSA identity. Installing a new instance creates a separate server. To move an existing service, plan a separate migration of its PostgreSQL database, blobs, signing keys and configuration.

Verify the release checksum against the supplied SHA-256 file, then extract and install.

```sh
shasum -a 256 -c owpengram-ubuntu-amd64.tar.gz.sha256
tar xzf owpengram-ubuntu-amd64.tar.gz
cd ubuntu-amd64
sudo bash setup-ubuntu.sh
sudo bash setup-ubuntu.sh check
```

The setup installs Ubuntu packages, creates a dedicated owpengram account and peer-authenticated PostgreSQL database, delegates CPU, memory and process limits to its user manager, enables lingering and starts a user service. It refuses to overwrite existing accounts or installations. Do not rerun a partial install as an upgrade. Check logs first. The check command runs both sample interpreters through the native isolation path.

## Private first login

Forward the admin port from your workstation with `ssh -L 2600:127.0.0.1:2600 your-user@your-server`. Open http://127.0.0.1:2600. Read the generated password privately on the server with `sudo grep '^TELESRV_ADMIN_UI_PASSWORD=' /var/lib/owpengram/.env`. Keep this file private.

The installer binds client, public web and admin listeners to loopback. Hosting, TURN, SFU and live streaming start disabled. Before exposing client endpoints, replace development login codes with a working delivery provider, configure the advertised IP, HTTPS public URL and allowed origins, then configure client and web listeners and firewall rules. Keep the admin API and panel private. Install ffmpeg before enabling streaming. No real payments are enabled by the installer.

## Manage and diagnose

```sh
sudo systemctl --user --machine=owpengram@.host status owpengram.service
sudo systemctl --user --machine=owpengram@.host restart owpengram.service
sudo journalctl _SYSTEMD_USER_UNIT=owpengram.service -n 60
sudo bash setup-ubuntu.sh check
```

If a probe fails, check that the user manager is running and has cpu, memory and pids controllers, then inspect the journal for Bubblewrap or AppArmor denials. Use a supported distro policy permitting Bubblewrap user namespaces. Do not turn off AppArmor or run uploaded files directly. Recheck and restart after repairs. Check the installed versions with /usr/bin/python3 --version and /usr/bin/node --version. Modules must match these versions and Linux x86-64 glibc. Use pure source dependencies where possible.

See serverless-bots.md for owner approval, ZIP layout, limits and the message contract.

## Import stickers and emoji

Extract the separate telegram-packs.zip once. It contains index.json and one import ZIP per pack in the stickers and emoji folders. Keep those inner ZIPs intact. Choose the matching pack type in Stickers, select Import ZIP and leave the title and short name blank to use pack.json. If the short name is taken, enter a new one. The admin importer accepts the same individual packs.

Each manifest specifies title, short_name, kind, thumbnail, text_color and ordered items with file and emoji. The thumbnail references an item. Adaptive color uses the surrounding text color for emoji designed as monochrome artwork. Leave it off for multicolor artwork. Previously compressed imports need the original file to recover detail.

The setup script installs FFmpeg, including ffprobe. The Mini App accepts separate packs of still images, TGS or silent VP9 WebM. Video emoji must be 100 × 100 pixels. Video stickers can be up to 512 × 512. Each clip can be up to 512 KiB, 3 seconds and 30 frames per second. The ZIP limit is 24 MiB compressed and 32 MiB extracted.
