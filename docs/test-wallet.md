# OwpenGram Test Wallet

Send `/start` to @fragmentwalletbot. New wallets receive 10 Test TON once
and the bot replies with the server-only receiving address. Existing wallets
already received their opening credit. Looking up a balance or receiving a
transfer does not trigger the welcome credit.

Test TON is a server-only balance. The system bot `@fragmentwalletbot` shows the
wallet balance and local collectibles. Open **Wallet** on the Mac running the
server. From another device, use `/balance`, `/activity`, `/collection`, or
`/send <recipient> <amount>` in its private chat. A recipient can be an active
`@username`, an `owpg-test:` address, or a claimed `name.admin` alias.

In **Receive**, choose an owned collectible username to claim its `.admin`
alias. If the collectible changes ownership, the old alias stops resolving.
The new owner can claim it from their wallet. The suffix carries no permissions.
The copied test address is also available in a TON-style format that uses
a reserved workchain. It resolves to the same local wallet as `owpg-test:`.
In **Collection**, add a received gift to your wallet, then choose it in
**Design**. Adding it to the collection keeps the gift with its existing owner.
An upgraded collectible gift also appears in Money's collectibles on compatible
Desktop, Android, and iOS clients. Use it as a card sticker or take its
background colors for the card. A card holds up to ten stickers.
**Transactions** lists ledger activity.

OwpenGram's **Money** panel reads the same balance and transaction history.
Clients with Money display the unit as GRAM. Compatible clients can show another
active user's Test GRAM balance on that user's profile card. The server reports no separate Walt balance. Use Wallet → Send or the bot
command above. Stock clients normally require native TON signing for the
Money Send button. Test TON has no fiat value or withdrawal.

**Optional local signing** is in Wallet → Send. The browser generates 24 English words in two checksummed groups of 12.
The second group derives the signing key with the wallet engine's hardened
Ed25519 path. Only the public key and signature leave the device.
Reopen Money after setup to refresh its public key. The server keeps the
original local address. Clients that require a blockchain address derived
from the phrase may still reject the account. Never use an existing wallet
phrase here. Previously enabled 16-word local phrases still work for local
signatures. Store the words privately before enabling this option.
Once enabled, all outgoing Test TON payments from this account require the
phrase in Wallet, including payments initiated by bots. Chat /send will
no longer work. Losing the phrase locks sending. This feature does not
protect collectible transfers. Never enter a real TON recovery phrase.

For a collectible gift, choose **Move to Money** in Collection or select
@fragmentwalletbot as the gift transfer recipient. The local deposit keeps
ownership on your account and charges no transfer fee.

Money is enabled by default. Change its visibility under **Settings → Client
Features** in the admin panel or with `TELESRV_WALLET_ENABLED`.

## Add funds

Tap **Add Funds** in Fragment Wallet or send `/buy` to `@fragmentwalletbot`.
On Android, **Money → Add Funds → Buy with cash or crypto** opens the same bot
confirmation. A purchase adds 10 Test GRAM for 20 local Stars by default.
**Settings → Wallet Funding** sets the Stars price and the optional USDC
deposit method. The Stars debit and wallet credit settle together.

To enable USDC, configure a trusted HTTPS EVM JSON-RPC endpoint with support
for finalized blocks, its chain ID and display name, the canonical six-decimal
USDC contract, and the extended public key of a dedicated receiving branch.
Use the public key for the branch that holds the deposit addresses. Keep the
corresponding private keys in the operator’s external wallet. After enabling
crypto donations, open **Fund with USDC** or send `/deposit`. Send USDC on the
displayed network and submit the transaction hash after finalization.
0.10 USDC credits 10 Test GRAM and larger deposits use the same rate.

For a trusted HTTPS deployment, set `TELESRV_TEST_WALLET_URL` to the served
URL ending in `/fragment-wallet/`. The loopback option is
`http://127.0.0.1:2401/fragment-wallet/`. The OwpenGram Web client can frame
the local wallet at its configured server port. A separate Web client origin
uses `TELESRV_PUBLIC_WEB_BASE_URL`.

## Admin panel

Open **Economy → Test GRAM** to preview and confirm a credit by username.
The transaction appears in the user's Money and Wallet activity. The admin
ledger also records the operator and reason. **Overview** shows daily transfer
and credit totals for the last 14 days in UTC.

## Bot API

Enable the Bot API on a trusted listener, for example
`TELESRV_BOT_API_ADDR=127.0.0.1:8081`. Use the normal Bot API token in the
request path. These methods work only on the bot's own wallet.

- `getTestWallet` returns the bot's address, decimal balance, and currency.
- `sendTestCredits` accepts a JSON POST with `address`, decimal `amount` as
  a string, and a unique UUID `request_id`. Retry the same payment with the
  same UUID. A successful response contains the updated bot balance.

A bot or Mini App can open the system wallet with the recipient prefilled
using the `pay_` launch parameter followed by the 32-character suffix of the
bot's address. For example, open `@fragmentwalletbot` with
`startapp=pay_0123456789abcdef0123456789abcdef` through this server's normal
Mini App link. The user enters the amount and submits the payment in Wallet.


## Personalise

Open @personalise to edit a minted username. Publish a bio, theme, up to
six HTTPS links and an optional labeled ad. Visitors can use either
`/<username>` or `/nft/username/<username>`. The chat button stays on the page.

The owner can grant publishing access with `/grant @page @editor` and
remove it with `/revoke @page @editor` or `/revoke @page all`. Editors can
also unpublish. Changing ownership clears the page and its editor list.
The editor uses the wallet URL's origin at `/_apps/personalise/`. For mobile
devices, serve both paths on a trusted HTTPS origin and configure
`TELESRV_TEST_WALLET_URL` accordingly. Loopback works only on the host.
