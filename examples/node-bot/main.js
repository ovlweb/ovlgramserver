const fs = require("node:fs");
const reply = require("greeting");
const event = JSON.parse(fs.readFileSync(0, "utf8"));
console.log(reply(event.text));
