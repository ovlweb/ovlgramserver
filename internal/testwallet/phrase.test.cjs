const test = require("node:test");
const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");

const source = fs.readFileSync(path.join(__dirname, "wallet.js"), "utf8");
const code = source.slice(source.indexOf("// Money rotation format"), source.indexOf('byId("generate").onclick'));
const {localKey,generateWords,vocabulary}=new Function("wallet",code+";return {localKey,generateWords,vocabulary}")({protected:false});

test("matches wallet-engine rotation_keys_match_the_reference_derivation", async () => {
    // Public wallet-engine/src/wallet/crypto.rs test vector.
    const vector="abandon ".repeat(11)+"about "+"zoo ".repeat(11)+"wrong";
    const jwk=await crypto.subtle.exportKey("jwk",await localKey(vector));
    assert.equal(Buffer.from(jwk.x,"base64url").toString("hex"),"5d6320a0546c2df0908f0477e1ade79226faf854d041548f846b58872de5213e");
    await assert.rejects(localKey(vector.replace("about","abandon")),/1–12/);
    await assert.rejects(localKey(vector.replace("wrong","zoo")),/13–24/);
});
test("fresh 24-word English phrases round-trip on device",async()=>{
    const phrase=await generateWords();
    assert.equal(phrase.split(" ").length,24);
    assert.equal(new Set(vocabulary).size,2048);
    assert.notEqual(phrase,await generateWords());
    const key=await localKey(phrase);
    const recovered=await localKey(phrase.toUpperCase().replaceAll(" ","\n"));
    assert.deepEqual(await crypto.subtle.exportKey("jwk",key),await crypto.subtle.exportKey("jwk",recovered));
});

test("unlock checks the active account public key without a server request", async () => {
    const wallet = {protected:true};
    const {verifiedKey} = new Function("wallet",code+";return {verifiedKey}")(wallet);
    const words = await generateWords();
    const jwk = await crypto.subtle.exportKey("jwk",await localKey(words));
    wallet.send_key = Buffer.from(jwk.x,"base64url").toString("base64");
    assert.equal((await verifiedKey(words)).algorithm.name,"Ed25519");
    wallet.send_key = Buffer.alloc(32).toString("base64");
    await assert.rejects(verifiedKey(words),/do not match/);
});
