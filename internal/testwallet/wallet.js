(async()=>{
const byId = document.getElementById.bind(document);
const current = new URL(location.href);
const initData = window.Telegram?.WebApp?.initData
    || new URLSearchParams(current.hash.slice(1)).get("tgWebAppData")
    || current.searchParams.get("tgWebAppData")
    || "";
const tr=await window.appTranslator(initData,"./locale",true);
history.replaceState(null, "", current.pathname);
const start = new URLSearchParams(initData).get("start_param") || "";
const payTo = /^pay_([0-9a-f]{32})$/.exec(start);
const unit = 1000000000n;
const sheetButtons = [...document.querySelectorAll("[data-open]")];
const tabButtons = [...document.querySelectorAll("[data-tab]")];
const images = new Map();
let pending;
let fundingOrder;
let wallet;
let sessionKey, lockTimer, expires = 0;
function signingState() {
    const enabled = wallet.protected;
 byId("vault").hidden=!enabled||(!sessionKey&&!wallet.backup);
 byId("vault-clear").hidden=!sessionKey||!wallet.backup;
 byId("vault-action").textContent=sessionKey?(wallet.backup?tr("Replace encrypted backup"):tr("Save encrypted backup")):tr("Unlock from backup");
 byId("lock").textContent=tr("Lock now");
    byId("keys").hidden = !wallet.activated;
    byId("keys").textContent = sessionKey ? tr("Signing unlocked  ·  Lock settings") : enabled ? tr("Unlock local transfers") : tr("Set up local signing");
    byId("restore").hidden = !enabled || !!sessionKey;
    byId("lock").hidden = !sessionKey;
    byId("unlock").hidden = !enabled || !!sessionKey;
}
function lockSigning() {
    clearTimeout(lockTimer);
    sessionKey = undefined;
    expires = 0;
    if (wallet) signingState();
    for (const field of ["phrase","repeat","restore-words","vault-pass"]) byId(field).value = "";
    byId("words").textContent = "";
    byId("setup").hidden = true;
}
window.addEventListener("pagehide", lockSigning);
byId("lock").onclick = lockSigning;
byId("quick-copy").onclick = () => byId("copy").click();
byId("restore").onsubmit = async event => {
    event.preventDefault();
    const field = byId("restore-words");
    const value = field.value;
    field.value = "";
    try {
        sessionKey = await verifiedKey(value);
        expires = Date.now() + 300000;
        clearTimeout(lockTimer);
        lockTimer = setTimeout(lockSigning, 300000);
        signingState();
        openSheet("");
        notice(tr("Transfers unlocked for five minutes."));
    } catch (err) { notice(err.message, true); }
};

const notice = (message, error = false) => {
    byId("notice").textContent = message;
    byId("notice").dataset.error = String(error);
};

async function request(body, image = false) {
    const response = await fetch("./api/wallet", {
        method: "POST",
        headers: {"Content-Type": "application/json"},
        body: JSON.stringify({init_data: initData, ...body})
    });
    if (image && response.ok) return response.blob();
    const data = await response.json().catch(() => ({}));
    if (response.ok) return data;
    const error = new Error(tr(data.error) || tr("The wallet is temporarily unavailable."));
    error.rejected = response.status < 500;
    throw error;
}

function format(value) {
    const whole = BigInt(value);
    const fraction = String(whole % unit).padStart(9, "0").replace(/0+$/, "");
    return String(whole / unit) + (fraction ? "." + fraction : "");
}

function parseAmount(value) {
    const parts = /^(\d{1,8})(?:\.(\d{1,9}))?$/.exec(value.trim().replace(",", "."));
    if (!parts) throw Error(tr("Enter a positive amount with up to nine decimal places."));
    const total = BigInt(parts[1]) * unit + BigInt((parts[2] || "").padEnd(9, "0"));
    if (total <= 0n) throw Error(tr("Enter an amount greater than zero."));
    return total.toString();
}

function transferID() {
    const bytes = crypto.getRandomValues(new Uint8Array(16));
    bytes[6] = (bytes[6] & 15) | 64;
    bytes[8] = (bytes[8] & 63) | 128;
    const hex = Array.from(bytes, (byte) => byte.toString(16).padStart(2, "0")).join("");
    return [hex.slice(0, 8), hex.slice(8, 12), hex.slice(12, 16), hex.slice(16, 20), hex.slice(20)].join("-");
}

function openSheet(id) {
    if (id !== "keys-panel") {
        byId("words").textContent = "";
        byId("setup").hidden = true;
        byId("repeat").value = byId("restore-words").value = "";
    }
    if (id !== "send-panel") byId("phrase").value = "";
    for (const button of sheetButtons) {
        const visible = button.dataset.open === id;
        byId(button.dataset.open).hidden = !visible;
        button.setAttribute("aria-expanded", String(visible));
    }
}

function selectTab(id) {
    for (const button of tabButtons) {
        const visible = button.dataset.tab === id;
        byId(button.dataset.tab + "-pane").hidden = !visible;
        button.setAttribute("aria-pressed", String(visible));
    }
}

function renderImage(element, id) {
    element.hidden = true;
    element.dataset.gift = id || "";
    if (!id) return;
    if (!images.has(id)) {
        images.set(id, request({action: "image", gift_id: id}, true)
            .then(URL.createObjectURL).catch(() => ""));
    }
    images.get(id).then((source) => {
        if (source && element.dataset.gift === id) {
            element.src = source;
            element.hidden = false;
        }
    });
}

function option(text, value) {
    const item = document.createElement("option");
    item.textContent = text;
    item.value = value;
    return item;
}

function tile(kind, label, gift, wording, run) {
    const item = document.createElement("li");
    const art = document.createElement("div");
    art.className = "tile-art";
    const glyph = document.createElement("span");
    glyph.textContent = {username: "@", number: "#", gift: "✦"}[kind];
    glyph.setAttribute("aria-hidden", "true");
    art.append(glyph);
    if (gift) {
        const image = document.createElement("img");
        image.alt = "";
        image.onload = () => { glyph.hidden = true; };
        art.append(image);
        renderImage(image, gift.id);
    }
    const title = document.createElement("strong");
    title.textContent = label;
    const button = document.createElement("button");
    button.type = "button";
    button.textContent = wording;
    button.onclick = async () => {
        button.disabled = true;
        try { await run(); }
        catch (error) { notice(error.message, true); }
        finally { button.disabled = false; }
    };
    item.append(art, title, button);
    return item;
}

function showActivity(rows) {
    byId("activity").replaceChildren(...rows.map((row) => {
        const item = document.createElement("li");
        item.className = row.incoming ? "incoming" : "outgoing";
        const name = document.createElement("strong");
        name.textContent = row.peer;
        const amount = document.createElement("span");
        amount.textContent = (row.incoming ? "+" : "−") + format(row.amount) + " Test TON";
        if (row.incoming) amount.className = "credit";
        const date = document.createElement("small");
        date.textContent = new Date(row.date * 1000).toLocaleString();
        item.append(name, amount, date);
        return item;
    }));
    byId("no-activity").hidden = rows.length > 0;
}

function showCollection(gifts, assets) {
    const owned = gifts.filter((gift) => gift.in_wallet);
    const available = gifts.filter((gift) => !gift.in_wallet);
    const giftTile = (gift, added) => tile("gift", gift.title, gift, added ? tr("Remove from Money") : tr("Move to Money"),
        () => refresh({action: added ? "remove_gift" : "add_gift", gift_id: gift.id}));
    byId("collection").replaceChildren(...owned.map((gift) => giftTile(gift, true)), ...assets.map((asset) =>
        tile(asset.kind, asset.label, null, tr("Transfer"), async () => {
            const recipient = prompt(tr("Recipient @username, wallet alias or address"));
            if (!recipient) return;
            const target = await request({action: "resolve", address: recipient});
            if (!confirm(tr("Transfer ") + asset.label + " to " + target.name + "?")) return;
            await refresh({address: target.address, kind: asset.kind, label: asset.label});
            notice(tr("Collectible transferred."));
        })));
    byId("available-gifts").replaceChildren(...available.map((gift) => giftTile(gift, false)));
    byId("no-assets").hidden = owned.length + assets.length > 0;
    byId("no-gifts").hidden = available.length > 0;
    byId("card-gift").replaceChildren(option(tr("No gift"), ""), ...owned.map((gift) => option(gift.title, gift.id)));
    byId("card-gift").value = wallet.card.gift_id;
    byId("alias").replaceChildren(option(tr("No alias"), ""), ...assets.filter((a) => a.kind === "username")
        .map((a) => option(a.label.slice(1).toLowerCase() + ".admin", a.label.toLowerCase())));
    byId("alias").value = wallet.alias ? "@" + wallet.alias.slice(0, -6) : "";
}

let balanceFrame, shownBalance = 0n;
function updateBalance(value) {
    const target = BigInt(value), from = shownBalance;
    cancelAnimationFrame(balanceFrame);
    const output = byId("balance");
    output.setAttribute("aria-label", format(target) + " Test TON");
    const start = performance.now();
    function tick(now) {
        const t = Math.max(0, Math.min(1, (now-start)/720));
        shownBalance = from + (target-from)*BigInt(Math.round((1-(1-t)**4)*10000))/10000n;
        output.textContent = t===1 ? format(target) : format(shownBalance/10000000n*10000000n);
        if(t<1) balanceFrame=requestAnimationFrame(tick);
    }
    tick(matchMedia("(prefers-reduced-motion: reduce)").matches || target===from ? start+720 : start);
}
async function refresh(body = {}) {
    wallet = await request(body);
    byId("protect").hidden = wallet.protected || !wallet.activated;
    signingState();
    byId("quick-copy").disabled = !wallet.activated;
    document.querySelector('[data-open="send-panel"]').disabled = !wallet.activated;
    if (!wallet.activated) byId("address").textContent = tr("Send /start to @fragmentwalletbot");
    updateBalance(wallet.balance);
    if (wallet.activated) byId("address").textContent = wallet.alias || wallet.friendly_address || wallet.address;
    byId("receive-address").value = wallet.friendly_address || wallet.address;
    byId("card").dataset.theme = wallet.card.theme;
    byId("theme").value = wallet.card.theme;
    renderImage(byId("card-art"), wallet.card.gift_id);
    showActivity(wallet.activity || []);
    showCollection(wallet.gifts || [], wallet.assets || []);
    const funding = wallet.funding || {};
    byId("funding-button").hidden = !funding.stars_price && !funding.crypto;
    byId("buy-stars").hidden = !funding.stars_price;
    byId("buy-stars").textContent = `Buy 10 Test GRAM for ${funding.stars_price} Stars`;
    byId("deposit-crypto").hidden = !funding.crypto;
    byId("wallet").hidden = false;
}

function setReview(visible) {
    byId("transfer").hidden = visible;
    byId("review").hidden = !visible;
}

byId("transfer").onsubmit = async (event) => {
    event.preventDefault();
    byId("send").disabled = true;
    try {
        const amount = parseAmount(byId("amount").value);
        const recipient = await request({action: "resolve", address: byId("recipient").value});
        pending = {address: recipient.address, amount, request_id: transferID()};
        byId("payment-summary").textContent = tr("Send ") + format(amount) + tr(" Test TON to ") + recipient.name + "?";
        setReview(true);
    } catch (error) { notice(error.message, true); }
    finally { byId("send").disabled = false; }
};

byId("cancel-transfer").onclick = () => { pending = undefined; setReview(false); };
byId("confirm-transfer").onclick = async () => {
    if (!pending) return;
    byId("confirm-transfer").disabled = true;
    byId("cancel-transfer").disabled = true;
    try {
        if (wallet.protected) {
            if (sessionKey && Date.now() >= expires) lockSigning();
            const value = byId("phrase").value;
            byId("phrase").value = "";
            const key = sessionKey || await verifiedKey(value);
            pending.signature = await signMoney(key, ["owpg-local-send",wallet.address,pending.address,pending.amount,pending.request_id].join(":"));
        }
        await refresh(pending);
        pending = undefined;
        setReview(false);
        byId("transfer").reset();
        openSheet("");
        notice(tr("Test TON sent."));
    } catch (error) {
        notice(error.message, true);
        if (error.rejected) { pending = undefined; setReview(false); }
    } finally {
        byId("confirm-transfer").disabled = false;
        byId("cancel-transfer").disabled = false;
    }
};

byId("copy").onclick = async () => {
    try {
        await navigator.clipboard.writeText(wallet.alias || wallet.friendly_address || wallet.address);
        notice(wallet.alias ? tr("Wallet alias copied.") : tr("Wallet address copied."));
    } catch {
        byId("receive-address").select();
        notice(tr("Select and copy the wallet address."));
    }
};

function editForm(id, payload, done) {
    byId(id).onsubmit = async (event) => {
        event.preventDefault();
        const button = event.currentTarget.querySelector("button");
        button.disabled = true;
        try { await refresh(payload()); notice(done); }
        catch (error) { notice(error.message, true); }
        finally { button.disabled = false; }
    };
}
editForm("alias-form", () => ({action: "alias", alias: byId("alias").value}), tr("Wallet alias saved."));
editForm("design-form", () => ({action: "card", theme: byId("theme").value, gift_id: byId("card-gift").value}), tr("Card design saved."));

byId("buy-stars").onclick = () => {
    const key = "wallet-funding-" + wallet.address;
    try { fundingOrder ||= JSON.parse(sessionStorage.getItem(key)); } catch {}
    fundingOrder ||= {request_id: transferID(), stars_price: wallet.funding.stars_price};
    try { sessionStorage.setItem(key, JSON.stringify(fundingOrder)); } catch {}
    byId("confirm-stars").hidden = false;
    byId("confirm-stars").textContent = `Request invoice · ${fundingOrder.stars_price} Stars`;
};
byId("confirm-stars").onclick = async () => {
    if (!fundingOrder) return;
    const button = byId("confirm-stars");
    button.disabled = true;
    const key = "wallet-funding-" + wallet.address;
    const finish = () => {
        fundingOrder = undefined;
        button.hidden = true;
        try { sessionStorage.removeItem(key); } catch {}
    };
    try {
        await refresh({action: "buy_stars", ...fundingOrder});
        finish();
        notice(tr("Invoice sent. Open the Wallet bot chat and confirm payment there. No Stars have been taken yet."));
    } catch (error) {
        if (error.rejected) finish();
        notice(error.message, true);
    } finally {
        button.disabled = false;
    }
};
byId("deposit-crypto").onclick = async () => {
    const button = byId("deposit-crypto");
    button.disabled = true;
    try {
        const info = await request({action: "crypto_deposit"});
        byId("crypto-address").value = info.address;
        byId("crypto-contract").value = info.contract;
        byId("crypto-network").textContent = `Send at least 0.10 USDC on ${info.network}, then enter its transaction hash. 0.10 USDC credits 10 Test GRAM.`;
        byId("crypto-details").hidden = false;
        notice("");
    } catch (error) {
        notice(error.message, true);
    } finally {
        button.disabled = false;
    }
};
editForm("crypto-claim", () => ({action: "redeem_crypto", tx_hash: byId("crypto-hash").value}), tr("USDC deposit verified and credited."));

for (const button of sheetButtons) button.onclick = () => openSheet(byId(button.dataset.open).hidden ? button.dataset.open : "");
for (const button of tabButtons) button.onclick = () => selectTab(button.dataset.tab);
if (!initData) {
    notice(tr("Open Wallet inside @fragmentwalletbot."), true);
} else {
    refresh().then(() => {
        notice("");
        if (payTo) { byId("recipient").value = "owpg-test:" + payTo[1]; openSheet("send-panel"); }
        if (start === "unlock" && wallet.activated) openSheet("keys-panel");
        if (start === "receive") openSheet("receive-panel");
        if (!wallet.activated) { notice(tr("Send /start to @fragmentwalletbot to activate Money."),true); openSheet(""); } else if (start === "send") openSheet("send-panel");
        if (start === "fund" && !byId("funding-button").hidden) openSheet("funding-panel");
        if (start === "collection") selectTab("collection");
    }).catch((error) => notice(error.message, true));
}

// Money rotation format. Each group has its own BIP-39 checksum.
// English list from wallet-engine vendor/ton/resources/mnemonics/wordlist_en.txt
const vocabulary = "abandon ability able about above absent absorb abstract absurd abuse access accident account accuse achieve acid acoustic acquire across act action actor actress actual adapt add addict address adjust admit adult advance advice aerobic affair afford afraid again age agent agree ahead aim air airport aisle alarm album alcohol alert alien all alley allow almost alone alpha already also alter always amateur amazing among amount amused analyst anchor ancient anger angle angry animal ankle announce annual another answer antenna antique anxiety any apart apology appear apple approve april arch arctic area arena argue arm armed armor army around arrange arrest arrive arrow art artefact artist artwork ask aspect assault asset assist assume asthma athlete atom attack attend attitude attract auction audit august aunt author auto autumn average avocado avoid awake aware away awesome awful awkward axis baby bachelor bacon badge bag balance balcony ball bamboo banana banner bar barely bargain barrel base basic basket battle beach bean beauty because become beef before begin behave behind believe below belt bench benefit best betray better between beyond bicycle bid bike bind biology bird birth bitter black blade blame blanket blast bleak bless blind blood blossom blouse blue blur blush board boat body boil bomb bone bonus book boost border boring borrow boss bottom bounce box boy bracket brain brand brass brave bread breeze brick bridge brief bright bring brisk broccoli broken bronze broom brother brown brush bubble buddy budget buffalo build bulb bulk bullet bundle bunker burden burger burst bus business busy butter buyer buzz cabbage cabin cable cactus cage cake call calm camera camp can canal cancel candy cannon canoe canvas canyon capable capital captain car carbon card cargo carpet carry cart case cash casino castle casual cat catalog catch category cattle caught cause caution cave ceiling celery cement census century cereal certain chair chalk champion change chaos chapter charge chase chat cheap check cheese chef cherry chest chicken chief child chimney choice choose chronic chuckle chunk churn cigar cinnamon circle citizen city civil claim clap clarify claw clay clean clerk clever click client cliff climb clinic clip clock clog close cloth cloud clown club clump cluster clutch coach coast coconut code coffee coil coin collect color column combine come comfort comic common company concert conduct confirm congress connect consider control convince cook cool copper copy coral core corn correct cost cotton couch country couple course cousin cover coyote crack cradle craft cram crane crash crater crawl crazy cream credit creek crew cricket crime crisp critic crop cross crouch crowd crucial cruel cruise crumble crunch crush cry crystal cube culture cup cupboard curious current curtain curve cushion custom cute cycle dad damage damp dance danger daring dash daughter dawn day deal debate debris decade december decide decline decorate decrease deer defense define defy degree delay deliver demand demise denial dentist deny depart depend deposit depth deputy derive describe desert design desk despair destroy detail detect develop device devote diagram dial diamond diary dice diesel diet differ digital dignity dilemma dinner dinosaur direct dirt disagree discover disease dish dismiss disorder display distance divert divide divorce dizzy doctor document dog doll dolphin domain donate donkey donor door dose double dove draft dragon drama drastic draw dream dress drift drill drink drip drive drop drum dry duck dumb dune during dust dutch duty dwarf dynamic eager eagle early earn earth easily east easy echo ecology economy edge edit educate effort egg eight either elbow elder electric elegant element elephant elevator elite else embark embody embrace emerge emotion employ empower empty enable enact end endless endorse enemy energy enforce engage engine enhance enjoy enlist enough enrich enroll ensure enter entire entry envelope episode equal equip era erase erode erosion error erupt escape essay essence estate eternal ethics evidence evil evoke evolve exact example excess exchange excite exclude excuse execute exercise exhaust exhibit exile exist exit exotic expand expect expire explain expose express extend extra eye eyebrow fabric face faculty fade faint faith fall false fame family famous fan fancy fantasy farm fashion fat fatal father fatigue fault favorite feature february federal fee feed feel female fence festival fetch fever few fiber fiction field figure file film filter final find fine finger finish fire firm first fiscal fish fit fitness fix flag flame flash flat flavor flee flight flip float flock floor flower fluid flush fly foam focus fog foil fold follow food foot force forest forget fork fortune forum forward fossil foster found fox fragile frame frequent fresh friend fringe frog front frost frown frozen fruit fuel fun funny furnace fury future gadget gain galaxy gallery game gap garage garbage garden garlic garment gas gasp gate gather gauge gaze general genius genre gentle genuine gesture ghost giant gift giggle ginger giraffe girl give glad glance glare glass glide glimpse globe gloom glory glove glow glue goat goddess gold good goose gorilla gospel gossip govern gown grab grace grain grant grape grass gravity great green grid grief grit grocery group grow grunt guard guess guide guilt guitar gun gym habit hair half hammer hamster hand happy harbor hard harsh harvest hat have hawk hazard head health heart heavy hedgehog height hello helmet help hen hero hidden high hill hint hip hire history hobby hockey hold hole holiday hollow home honey hood hope horn horror horse hospital host hotel hour hover hub huge human humble humor hundred hungry hunt hurdle hurry hurt husband hybrid ice icon idea identify idle ignore ill illegal illness image imitate immense immune impact impose improve impulse inch include income increase index indicate indoor industry infant inflict inform inhale inherit initial inject injury inmate inner innocent input inquiry insane insect inside inspire install intact interest into invest invite involve iron island isolate issue item ivory jacket jaguar jar jazz jealous jeans jelly jewel job join joke journey joy judge juice jump jungle junior junk just kangaroo keen keep ketchup key kick kid kidney kind kingdom kiss kit kitchen kite kitten kiwi knee knife knock know lab label labor ladder lady lake lamp language laptop large later latin laugh laundry lava law lawn lawsuit layer lazy leader leaf learn leave lecture left leg legal legend leisure lemon lend length lens leopard lesson letter level liar liberty library license life lift light like limb limit link lion liquid list little live lizard load loan lobster local lock logic lonely long loop lottery loud lounge love loyal lucky luggage lumber lunar lunch luxury lyrics machine mad magic magnet maid mail main major make mammal man manage mandate mango mansion manual maple marble march margin marine market marriage mask mass master match material math matrix matter maximum maze meadow mean measure meat mechanic medal media melody melt member memory mention menu mercy merge merit merry mesh message metal method middle midnight milk million mimic mind minimum minor minute miracle mirror misery miss mistake mix mixed mixture mobile model modify mom moment monitor monkey monster month moon moral more morning mosquito mother motion motor mountain mouse move movie much muffin mule multiply muscle museum mushroom music must mutual myself mystery myth naive name napkin narrow nasty nation nature near neck need negative neglect neither nephew nerve nest net network neutral never news next nice night noble noise nominee noodle normal north nose notable note nothing notice novel now nuclear number nurse nut oak obey object oblige obscure observe obtain obvious occur ocean october odor off offer office often oil okay old olive olympic omit once one onion online only open opera opinion oppose option orange orbit orchard order ordinary organ orient original orphan ostrich other outdoor outer output outside oval oven over own owner oxygen oyster ozone pact paddle page pair palace palm panda panel panic panther paper parade parent park parrot party pass patch path patient patrol pattern pause pave payment peace peanut pear peasant pelican pen penalty pencil people pepper perfect permit person pet phone photo phrase physical piano picnic picture piece pig pigeon pill pilot pink pioneer pipe pistol pitch pizza place planet plastic plate play please pledge pluck plug plunge poem poet point polar pole police pond pony pool popular portion position possible post potato pottery poverty powder power practice praise predict prefer prepare present pretty prevent price pride primary print priority prison private prize problem process produce profit program project promote proof property prosper protect proud provide public pudding pull pulp pulse pumpkin punch pupil puppy purchase purity purpose purse push put puzzle pyramid quality quantum quarter question quick quit quiz quote rabbit raccoon race rack radar radio rail rain raise rally ramp ranch random range rapid rare rate rather raven raw razor ready real reason rebel rebuild recall receive recipe record recycle reduce reflect reform refuse region regret regular reject relax release relief rely remain remember remind remove render renew rent reopen repair repeat replace report require rescue resemble resist resource response result retire retreat return reunion reveal review reward rhythm rib ribbon rice rich ride ridge rifle right rigid ring riot ripple risk ritual rival river road roast robot robust rocket romance roof rookie room rose rotate rough round route royal rubber rude rug rule run runway rural sad saddle sadness safe sail salad salmon salon salt salute same sample sand satisfy satoshi sauce sausage save say scale scan scare scatter scene scheme school science scissors scorpion scout scrap screen script scrub sea search season seat second secret section security seed seek segment select sell seminar senior sense sentence series service session settle setup seven shadow shaft shallow share shed shell sheriff shield shift shine ship shiver shock shoe shoot shop short shoulder shove shrimp shrug shuffle shy sibling sick side siege sight sign silent silk silly silver similar simple since sing siren sister situate six size skate sketch ski skill skin skirt skull slab slam sleep slender slice slide slight slim slogan slot slow slush small smart smile smoke smooth snack snake snap sniff snow soap soccer social sock soda soft solar soldier solid solution solve someone song soon sorry sort soul sound soup source south space spare spatial spawn speak special speed spell spend sphere spice spider spike spin spirit split spoil sponsor spoon sport spot spray spread spring spy square squeeze squirrel stable stadium staff stage stairs stamp stand start state stay steak steel stem step stereo stick still sting stock stomach stone stool story stove strategy street strike strong struggle student stuff stumble style subject submit subway success such sudden suffer sugar suggest suit summer sun sunny sunset super supply supreme sure surface surge surprise surround survey suspect sustain swallow swamp swap swarm swear sweet swift swim swing switch sword symbol symptom syrup system table tackle tag tail talent talk tank tape target task taste tattoo taxi teach team tell ten tenant tennis tent term test text thank that theme then theory there they thing this thought three thrive throw thumb thunder ticket tide tiger tilt timber time tiny tip tired tissue title toast tobacco today toddler toe together toilet token tomato tomorrow tone tongue tonight tool tooth top topic topple torch tornado tortoise toss total tourist toward tower town toy track trade traffic tragic train transfer trap trash travel tray treat tree trend trial tribe trick trigger trim trip trophy trouble truck true truly trumpet trust truth try tube tuition tumble tuna tunnel turkey turn turtle twelve twenty twice twin twist two type typical ugly umbrella unable unaware uncle uncover under undo unfair unfold unhappy uniform unique unit universe unknown unlock until unusual unveil update upgrade uphold upon upper upset urban urge usage use used useful useless usual utility vacant vacuum vague valid valley valve van vanish vapor various vast vault vehicle velvet vendor venture venue verb verify version very vessel veteran viable vibrant vicious victory video view village vintage violin virtual virus visa visit visual vital vivid vocal voice void volcano volume vote voyage wage wagon wait walk wall walnut want warfare warm warrior wash wasp waste water wave way wealth weapon wear weasel weather web wedding weekend weird welcome west wet whale what wheat wheel when where whip whisper wide width wife wild will win window wine wing wink winner winter wire wisdom wise wish witness wolf woman wonder wood wool word work world worry worth wrap wreck wrestle wrist write wrong yard year yellow you young youth zebra zero zone zoo".split(" ");
const normalizeWords = value => value.normalize("NFKD").trim().toLowerCase().split(/\s+/).join(" ");
const bytesOf = text => new TextEncoder().encode(text);
const binary = n => n.toString(2).padStart(8,"0");

async function encodeHalf(bytes) {
    const checksum = new Uint8Array(await crypto.subtle.digest("SHA-256",bytes))[0];
    const bits = Array.from(bytes,binary).join("")+binary(checksum).slice(0,4);
    return bits.match(/.{11}/g).map(b=>vocabulary[parseInt(b,2)]).join(" ");
}

async function generateWords() {
    const random = crypto.getRandomValues(new Uint8Array(32));
    return (await encodeHalf(random.slice(0,16)))+" "+(await encodeHalf(random.slice(16)));
}

async function checkHalf(words,start) {
    const bits = words.map((word,i)=>{
        const n=vocabulary.indexOf(word);
        if(n<0) throw Error("Check word "+(start+i)+".");
        return n.toString(2).padStart(11,"0");
    }).join("");
    const bytes = Uint8Array.from(bits.slice(0,128).match(/.{8}/g),b=>parseInt(b,2));
    if(await encodeHalf(bytes)!==words.join(" ")) throw Error("Check words "+start+"–"+(start+11)+" and their order.");
}

async function mac(key,data) {
    const k=await crypto.subtle.importKey("raw", key,{name:"HMAC",hash:"SHA-512"},false,["sign"]);
    return new Uint8Array(await crypto.subtle.sign("HMAC", k, data));
}

// Same hardened Ed25519 path as wallet-engine's derive_half_key.
async function deriveHalf(words) {
    const material=await crypto.subtle.importKey("raw",bytesOf(words.join(" ")),"PBKDF2",false,["deriveBits"]);
    const seed=await crypto.subtle.deriveBits({name:"PBKDF2",hash:"SHA-512",salt:bytesOf("mnemonic"),iterations:2048},material,512);
    let block=await mac(bytesOf("ed25519 seed"),seed);
    for(const index of [44,607,0]){
        const data=new Uint8Array(37);
        data.set(block.slice(0,32),1);
        new DataView(data.buffer).setUint32(33,0x80000000+index);
        block=await mac(block.slice(32),data);
    }
    return block.slice(0,32);
}

async function localKey(value) {
    const words=normalizeWords(value).split(" ");
    let seed;
    if(words.length===16 && wallet.protected) {
        // Read-only compatibility for signing keys enabled before the upgrade.
        seed=new Uint8Array(await crypto.subtle.digest("SHA-256", bytesOf("owpg-local-v1:"+wallet.address+":"+words.join(" "))));
    } else {
        if(words.length!==24) throw Error("Use the 24 English words generated here for this account.");
        await checkHalf(words.slice(0,12),1);
        await checkHalf(words.slice(12),13);
        seed=await deriveHalf(words.slice(12));
    }
    const pkcs8=new Uint8Array([48,46,2,1,0,48,5,6,3,43,101,112,4,34,4,32,...seed]);
    return crypto.subtle.importKey("pkcs8",pkcs8,"Ed25519",true,["sign"]);
}
async function verifiedKey(value) {
    const key = await localKey(value);
    const {x} = await crypto.subtle.exportKey("jwk",key);
    if (x.replaceAll("-","+").replaceAll("_","/")+"=" !== wallet.send_key)
        throw Error("Those words do not match this account’s local signing key.");
    return key;
}
async function signMoney(key, text) {
    const signature = await crypto.subtle.sign("Ed25519",key,new TextEncoder().encode(text));
    return btoa(String.fromCharCode(...new Uint8Array(signature)));
}
byId("generate").onclick = async () => {
    let words;
    try { words=await generateWords(); await localKey(words); } catch { notice(tr("This device does not support local signing."),true); return; }
    byId("words").textContent = words.split(" ").map((word,i)=>i===12?"\n"+word:word).join(" "); byId("setup").hidden=false; byId("repeat").value="";
};
byId("enable").onclick = async () => {
    try {
        const value = normalizeWords(byId("repeat").value);
        if (!value || value !== normalizeWords(byId("words").textContent)) throw Error(tr("Check the words and their order."));
        const key = await localKey(value);
        const jwk = await crypto.subtle.exportKey("jwk",key);
        if (!confirm(tr("Require these words for every Test TON transfer? Sending cannot be recovered without them."))) return;
        await refresh({action:"protect",public_key:jwk.x.replaceAll("-","+").replaceAll("_","/")+"=",signature:await signMoney(key,"owpg-local-enable:"+wallet.address)});
        byId("words").textContent="";byId("repeat").value="";notice(tr("Local signing enabled. Unlock here to send Test TON."));
    } catch (error) { notice(error.message,true); }
};

async function backupKey(password,salt){
    const secret=await crypto.subtle.importKey("raw",bytesOf(password),"PBKDF2",false,["deriveKey"]);
    return crypto.subtle.deriveKey({name:"PBKDF2",salt,iterations:600000,hash:"SHA-256"},secret,{name:"AES-GCM",length:256},false,["encrypt","decrypt"]);
}
async function writeBackup(blob,key){
    const backup=btoa(String.fromCharCode(...blob));
    const signature=await signMoney(key,"owpg-backup-v1:"+wallet.address+":"+backup);
    await refresh({action:"backup",backup,signature});
}
byId("vault-form").onsubmit=async event=>{
    event.preventDefault();
    const field=byId("vault-pass"),password=field.value,key=sessionKey,epoch=expires;
    field.value="";
    const button=byId("vault-action");button.disabled=true;
    const aad=bytesOf(wallet.address+":"+wallet.send_key);
    try {
        if(key){
            if(wallet.backup&&!confirm(tr("Replace the existing OWallet backup?")))return;
            const salt=crypto.getRandomValues(new Uint8Array(16)),iv=crypto.getRandomValues(new Uint8Array(12));
            const wrap=await backupKey(password,salt);
            const raw=new Uint8Array(await crypto.subtle.exportKey("pkcs8",key));
            const encrypted=await crypto.subtle.encrypt({name:"AES-GCM",iv,additionalData:aad},wrap,raw);
            raw.fill(0);
            if(sessionKey!==key||Date.now()>=epoch)return;
            await writeBackup(new Uint8Array([1,...salt,...iv,...new Uint8Array(encrypted)]),key);
            notice(tr("Encrypted OWallet backup saved."));
        }else{
            const blob=Uint8Array.from(atob(wallet.backup),x=>x.charCodeAt(0));
            const wrap=await backupKey(password,blob.slice(1,17));
            const raw=new Uint8Array(await crypto.subtle.decrypt({name:"AES-GCM",iv:blob.slice(17,29),additionalData:aad},wrap,blob.slice(29)));
            const restored=await crypto.subtle.importKey("pkcs8",raw,"Ed25519",true,["sign"]);
            raw.fill(0);
            const jwk=await crypto.subtle.exportKey("jwk",restored);
            if(jwk.x.replaceAll("-","+").replaceAll("_","/")+"="!==wallet.send_key)throw Error();
            if(document.hidden)return;
            sessionKey=restored;expires=Date.now()+300000;clearTimeout(lockTimer);lockTimer=setTimeout(lockSigning,300000);
            signingState();openSheet("");notice(tr("Transfers unlocked for five minutes."));
        }
    }catch{notice(key?tr("Could not save backup. Keep your words safe."):tr("Cannot unlock this backup. Check your password."),true)}
    finally{button.disabled=false}
};
byId("vault-clear").onclick=async()=>{
    if(!sessionKey||!confirm(tr("Delete this backup? You will need your signing words next time.")))return;
    try{await writeBackup([],sessionKey);notice(tr("Backup deleted."))}catch{notice(tr("Could not delete backup."),true)}
};

})();
