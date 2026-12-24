# OwpenGram O11 Custom · source release candidate 1

Based on [owpengram-server dev at 0fb39145](https://github.com/owpengram/owpengram-server/commit/0fb39145f2071f4a90e4c625d90e70ef9e3da767). This is an independently modified distribution. The server reports O11 for client compatibility.

## What changed

- The admin panel has separate Packs tabs for [stickers and emoji](docs/sticker-packs.md) and [GIFs](docs/gif-packs.md). The system pack and Premium promo videos ship with the source. Personal exports stay outside the release.
- Language packs seed in the background. Embedded PostgreSQL keeps its extracted binaries between starts.
- Web Client O11 is embedded. One-to-one calls prefer tgcalls 11 when both participants support it. WebRTC connections use the IPv4 value when the required IPv6 field would otherwise be empty.
- Website statistics are opt-in in this fork. Set `TELESRV_PUBLIC_STATS_ENABLED=true` to publish rounded totals at `/owpengram/public-stats`.
- Premium accounts have five boost slots. One active boost gives a group or channel level 100. Chat permissions still apply.
- [OWallet](docs/test-wallet.md) uses a server-local test balance. Its GRAM transfers do not settle on TON. The separate [crypto checkout](docs/crypto-payments.md) uses this fork's existing provider.
- Personalise, Rose, Mildly, ad campaigns, fact-checker permissions and [BotFather hosting](docs/serverless-bots.md) remain available. Hosting starts disabled.

## Build and run

Use Go 1.25 or later. Start in the directory containing `go.mod`. The first build downloads dependencies. The embedded admin and web client bundles are included.

```sh
go mod download
go mod verify
./owpengram-server.sh
```

On Windows use `owpengram-server.bat`. Open the local setup URL printed by the launcher. Run a fresh installation in a writable directory under a non-root account. The bundled example uses a shared development login code. Configure real code delivery before allowing public sign-ins. Keep the admin listener private.

To build a Linux archive from source on macOS or Linux with the included UI bundles, run

```sh
bash scripts/build-release.sh --platform linux/amd64 --version O11 --skip-web-build --skip-pgcache
```

The built-in database will need network access on first start when its cache is omitted. To rebuild just the admin UI, run `npm ci` and `npm run build` in `cmd/telesrv-admin/web` with Node 24. The separate web client is supplied as prebuilt assets.

## Upgrading a customized installation

1. [Back up](docs/backup-restore.md) PostgreSQL, media, configuration and server keys. Test the update on a copy first. Keep secrets outside Git.
2. Use the binaries from this fork. The upstream update command can replace custom functionality. Preserve your existing settings, keys and user data. Update the bundled language, system and promo directories together with the binaries.
3. The first start applies migrations for sticker packs and language storage. Check startup logs and the admin panel. Existing imported sets remain in the database. A fresh installation starts with the system pack. Add optional sets using the Packs tabs.

## Source and attribution

The upstream server license is included in [LICENSE](LICENSE). The fork modifies the server, administrative UI, services, migrations, tests, documentation and packaging. The bundled web client, language snapshots, fonts, videos and system pack originate from upstream or their respective creators. Preserve their notices and check redistribution rights before publishing a mirror.
