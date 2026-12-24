#!/usr/bin/env python3
"""Convert saved Telegram catalog and featured-pack exports to admin upload ZIPs."""

import argparse
from collections import defaultdict
import gzip
import hashlib
import json
from pathlib import Path
import re
import sys
from zipfile import ZipFile, ZIP_DEFLATED

GIFT_BATCH_BYTES = 28 << 20
STICKER_PACK_BYTES = 20 << 20


def load_json(path):
    return json.loads(path.read_bytes())


def write_pack(output, manifest, assets):
    output.parent.mkdir(parents=True, exist_ok=True)
    temporary = output.with_suffix(".zip.part")
    try:
        with ZipFile(temporary, "w", compression=ZIP_DEFLATED) as archive:
            archive.writestr("pack.json", json.dumps(manifest, ensure_ascii=False))
            for name, source in assets.items():
                if isinstance(source, bytes):
                    archive.writestr(name, source)
                else:
                    archive.write(source, name)
        temporary.replace(output)
    finally:
        temporary.unlink(missing_ok=True)


def numeric_id(value):
    value = str(value)
    if not re.fullmatch(r"[0-9]+", value):
        raise ValueError(f"Invalid Telegram ID: {value}")
    return value


def exported_gift_asset(root, entry):
    parts = Path(entry["LocalPath"]).parts
    if "star-gift-assets" not in parts:
        raise ValueError(f"Expected a path under star-gift-assets: {entry['LocalPath']}")
    relative = parts[parts.index("star-gift-assets") + 1 :]
    source = root.joinpath(*relative).resolve()
    if not source.is_relative_to(root) or not source.is_file():
        raise ValueError(f"Missing or invalid gift asset: {source}")
    return source


def gift_archive_title(gift, seen_titles):
    title = (gift.get("title") or "").strip() or f"Gift {gift['id']}"
    if title.casefold() in seen_titles:
        title = f"{title} ({gift['id']})"
    seen_titles.add(title.casefold())
    return title


def strip_lottie_expressions(value):
    removed = 0
    if isinstance(value, dict):
        expression = value.get("x")
        if isinstance(expression, str) and expression.strip():
            del value["x"]
            removed = 1
        for child in value.values():
            removed += strip_lottie_expressions(child)
    elif isinstance(value, list):
        for child in value:
            removed += strip_lottie_expressions(child)
    return removed


def gift_packs(args):
    root = args.assets.resolve()
    catalog = load_json(args.catalog)
    if catalog.get("partial"):
        raise ValueError("Use a complete gift export.")
    index = {}
    for entry in catalog["assets"]:
        doc_id = numeric_id(entry.get("DocumentIdText") or entry["DocumentId"])
        index.setdefault(doc_id, entry)
    attributes = defaultdict(list)
    for item in catalog["upgrade_attributes"]:
        attributes[str(item["gift_id"])].append(item)

    normalized = {}

    def animation(doc_id, files):
        doc_id = numeric_id(doc_id)
        name = f"animations/{doc_id}.tgs"
        if name not in files:
            if name not in normalized:
                source = exported_gift_asset(root, index[doc_id])
                with gzip.open(source, "rt", encoding="utf-8") as handle:
                    lottie = json.load(handle)
                if strip_lottie_expressions(lottie):
                    normalized[name] = gzip.compress(json.dumps(lottie, ensure_ascii=False, separators=(",", ":")).encode(), mtime=0)
                    print(f"Removed expression from {source.name}; retained existing keyframes.", file=sys.stderr)
                else:
                    normalized[name] = source
            files[name] = normalized[name]
        return name

    seen_titles = set()
    batch, assets = [], {}
    batch_bytes = 0
    batch_number = 1

    def save_batch():
        output = args.output / f"telegifts-pack-{batch_number:02d}.zip"
        write_pack(output, {
            "pack_name": f"Telegifts - Pack {batch_number}",
            "author": "Telegram",
            "description": "A collection of Telegram Star Gifts, including collectible models, patterns, and backdrops where available.",
            "gifts": batch,
        }, assets)
        print(f"{output} ({len(batch)} gifts)")

    for gift in catalog["gifts"]:
        gift_id = numeric_id(gift["id"])
        files = {}
        if gift.get("auction"):
            raise ValueError(f"Gift {gift_id} is an auction and needs local auction settings.")
        title = gift_archive_title(gift, seen_titles)
        restocking = bool(gift.get("sold_out")) and args.restock
        spec = {
            "id_slug": f"gift-{gift_id}",
            "title": title,
            "stars": gift["stars"],
            "convert_stars": gift.get("convert_stars") or 0,
            "base_animation": animation(gift["sticker_document_id"], files),
            "birthday": bool(gift.get("birthday")),
            "limited": bool(gift.get("limited")),
            "sold_out": bool(gift.get("sold_out")) and not args.restock,
            "first_sale_date": 0 if restocking else (gift.get("first_sale_date") or 0),
            "last_sale_date": 0 if restocking else (gift.get("last_sale_date") or 0),
            "availability_total": gift.get("availability_total") or 0,
            "resell_min_stars": gift.get("resell_min_stars") or 0,
        }
        if gift.get("upgrade_stars"):
            upgrade = {
                "upgrade_stars": gift["upgrade_stars"],
                "supply_total": gift["availability_total"],
                "slug_prefix": f"gift-{gift_id}",
                "models": [],
                "patterns": [],
                "backdrops": [],
            }
            for item in attributes[gift_id]:
                kind = item["type"]
                attr = {"name": item["name"], "permille": item["rarity_permille"]}
                if kind == "backdrop":
                    for color in ("center", "edge", "pattern", "text"):
                        attr[color] = f"#{item[color + '_color'] & 0xffffff:06x}"
                elif kind in ("model", "pattern"):
                    attr["animation"] = animation(item["document"]["document_id"], files)
                else:
                    raise ValueError(f"Unexpected upgrade attribute type: {kind}")
                upgrade[kind + "s"].append(attr)
            spec["upgrade"] = upgrade
        file_sizes = {name: len(source) if isinstance(source, bytes) else source.stat().st_size for name, source in files.items()}
        full_size = sum(file_sizes.values())
        if full_size > GIFT_BATCH_BYTES:
            raise ValueError(f"Gift {gift_id} exceeds the archive limit.")
        additional_bytes = sum(size for name, size in file_sizes.items() if name not in assets)
        if batch and batch_bytes + additional_bytes > GIFT_BATCH_BYTES:
            save_batch()
            batch_number += 1
            batch, assets = [], {}
            batch_bytes = 0
            additional_bytes = full_size
        batch.append(spec)
        assets.update(files)
        batch_bytes += additional_bytes
    if batch:
        save_batch()


def sticker_pack(args):
    root = args.assets.resolve()
    manifest = load_json(root / "manifest.json")
    short_name = args.short_name.casefold()
    for group, kind, limit in (("sticker_packs", "stickers", 120), ("emoji_packs", "emoji", 200)):
        for pack in manifest[group]:
            if short_name == "--all":
                write_sticker_pack(root, args.output / kind, pack, kind, limit)
            elif pack["short_name"].casefold() == short_name:
                return write_sticker_pack(root, args.output, pack, kind, limit)
    if short_name == "--all":
        index = []
        for group in ("sticker_packs", "emoji_packs"):
            kind = "emoji" if group == "emoji_packs" else "stickers"
            for pack in manifest[group]:
                file = args.output / kind / (pack["short_name"] + ".zip")
                with ZipFile(file) as z:
                    data = json.loads(z.read("pack.json"))
                    if z.testzip() or len(z.namelist()) != 1+len(pack["documents"]):
                        raise ValueError(f"Invalid archive {file}")
                    for item in data["items"]:
                        if z.read(item["file"]) != (root/pack["short_name"]/item["file"]).read_bytes():
                            raise ValueError(f"Asset mismatch in {file}")
                index.append({"path":file.relative_to(args.output).as_posix(),"title":data["title"],"kind":kind,"count":len(data["items"]),"text_color":data["text_color"],"sha256":hashlib.sha256(file.read_bytes()).hexdigest()})
        (args.output/"index.json").write_text(json.dumps(index,ensure_ascii=False,indent=2),encoding="utf-8")
        print(f"Verified {len(index)} packs and {sum(i['count'] for i in index)} originals")
        return
    raise ValueError(f"Pack {args.short_name} was not found in {root / 'manifest.json'}")


def write_sticker_pack(root, output, source_pack, kind, limit):
    name = source_pack["short_name"]
    if not re.fullmatch(r"[A-Za-z][A-Za-z0-9_]{0,31}", name):
        raise ValueError(f"Unsupported pack short name: {name}")
    documents = source_pack["documents"]
    if not 1 <= len(documents) <= limit:
        raise ValueError(f"{name} must have between 1 and {limit} documents.")
    emoji_by_id = {}
    for emoji, ids in source_pack.get("pack_emoji", {}).items():
        for doc_id in ids:
            emoji_by_id.setdefault(str(doc_id), emoji)

    items, assets = [], {}
    for document in documents:
        doc_id = numeric_id(document["id"])
        extension = document["ext"].lower()
        if extension not in {".tgs", ".webp", ".webm", ".json"}:
            raise ValueError(f"Unsupported media type in {name}: {extension}")
        filename = doc_id + extension
        asset = (root / name / filename).resolve()
        if not asset.is_relative_to(root) or not asset.is_file() or asset.stat().st_size != document["size"]:
            raise ValueError(f"Missing or incomplete sticker asset: {asset}")
        emoji = document.get("alt") or emoji_by_id.get(doc_id) or "🙂"
        items.append({"file": filename, "emoji": emoji})
        assets[filename] = asset
    if sum(file.stat().st_size for file in assets.values()) > STICKER_PACK_BYTES:
        raise ValueError(f"{name} exceeds the 20 MiB pack limit.")

    manifest = {"title": source_pack["title"], "short_name": name.lower(), "kind": kind, "items": items}
    thumb = str(source_pack.get("thumb_document_id",0))
    manifest.update(text_color=bool(source_pack.get("text_color")),thumbnail=next((key for key in assets if Path(key).stem==thumb),items[0]["file"]),source_id=str(source_pack["id"]),pack_emoji={k:[str(i) for i in ids] for k,ids in source_pack.get("pack_emoji",{}).items()})
    archive = output / f"{name}.zip"
    write_pack(archive, manifest, assets)
    print(f"{archive} ({len(items)} items)")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    subcommands = parser.add_subparsers(required=True)
    gift = subcommands.add_parser("gifts", help="Package a saved Star Gift catalog export")
    gift.add_argument("catalog", type=Path)
    gift.add_argument("assets", type=Path)
    gift.add_argument("output", type=Path)
    stock = gift.add_mutually_exclusive_group()
    stock.add_argument("--restock", action="store_true", help="Use the source supply cap as local stock")
    stock.add_argument("--keep-source-stock", action="store_false", dest="restock", help="Keep the export's sold-out flags")
    gift.set_defaults(run=gift_packs, restock=True)
    sticker = subcommands.add_parser("pack", help="Package a saved sticker or emoji set by short name")
    sticker.add_argument("assets", type=Path, help="Featured packs directory containing manifest.json")
    sticker.add_argument("short_name")
    sticker.add_argument("output", type=Path)
    sticker.set_defaults(run=sticker_pack)
    bulk = subcommands.add_parser("packs", help="Package and verify all featured sets and write index.json")
    bulk.add_argument("assets", type=Path)
    bulk.add_argument("output", type=Path)
    bulk.set_defaults(run=sticker_pack, short_name="--all")
    args = parser.parse_args()
    try:
        args.run(args)
    except (KeyError, OSError, ValueError) as error:
        print(f"Could not prepare import: {error}", file=sys.stderr)
        return 1
    return 0


if __name__ == "__main__":
    sys.exit(main())
