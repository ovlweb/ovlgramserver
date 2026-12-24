# Using pack emoji with bots

This server combines the Bot API updates through OwpenGram dev `84e419d4` with local Mildly support. The example uses the configured Bot API gateway.

1. Call `getStickerSet` with the pack's short name, such as `dogeemoji`. Omit the addemoji URL prefix.
2. Pick a sticker with type `custom_emoji`. Keep its `custom_emoji_id` as a string to preserve all digits. Use its `emoji` as the fallback text.
3. Send that text with a `custom_emoji` entity. Offsets and lengths use UTF-16 code units. JavaScript string lengths already use those units.

```js
async function sendPackEmoji(call, chatId, name) {
  const pack = await call("getStickerSet", { name })
  const sticker = pack.stickers.find(s => s.custom_emoji_id && s.emoji)
  if (!sticker) throw new Error("No custom emoji with a fallback found")
  const prefix = "Hello "
  return call("sendMessage", {
    chat_id: chatId,
    text: prefix + sticker.emoji,
    entities: [{
      type: "custom_emoji",
      offset: prefix.length,
      length: sticker.emoji.length,
      custom_emoji_id: sticker.custom_emoji_id
    }]
  })
}
```

Here `call` is an authenticated Bot API client returning the unwrapped result. Use a chat where the bot already has permission to send messages. To look up IDs directly, call `getCustomEmojiStickers` with `custom_emoji_ids`.

System bots and bots with an active collectible username can send Premium emoji. Other bots retain the Unicode fallback for restricted emoji. Free emoji are available to both.

Mildly uses a small selection of matching reaction symbols from server-owned emoji packs. It checks the documents for each turn and sends only the Unicode choices to the AI provider. It formats up to two matching reactions in drafts and final replies. If a pack is unavailable, the reply still works as ordinary text. To test, ask Mildly to respond with a smiling emoji from its available choices and tap the emoji to view its pack.
