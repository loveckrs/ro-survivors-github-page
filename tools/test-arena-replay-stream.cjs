// Run from the repository with: node tools/test-arena-replay-stream.cjs
const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const vm = require("node:vm");

const env = vm.createContext({location: {hostname: "localhost"}, URLSearchParams});
const source = fs.readFileSync(path.join(__dirname, "arena-replay-client.js"), "utf8");
vm.runInContext(source + "\n;globalThis.replayHelpers={roArenaRecordMoves,roArenaMoveReader};", env);
const {roArenaRecordMoves, roArenaMoveReader} = env.replayHelpers;
const game = {moves: [], moveTicks: 0};
const compressed = [];
roArenaRecordMoves(game, compressed);
const ticks = 25 * 60 * 60 * 60;
for (let i = 0; i < ticks; i++) {
  game.moveTicks++;
  game.moves.push(i < ticks - 3 ? 0 : 1024, i === ticks - 1 ? 7 : 0);
}
assert.ok(compressed.length < 256, "input is still compressed after hitting 65535-run boundaries");
assert.equal(game.moves.length, 0, "do not allocate a copy of all raw positions");
const reader = roArenaMoveReader(compressed);
assert.equal(reader.length, 2 * ticks);
for (let i = 0; i < ticks; i++) {
  assert.equal(reader[i * 2], i < ticks - 3 ? 0 : 1024);
  assert.equal(reader[i * 2 + 1], i === ticks - 1 ? 7 : 0);
}
assert.equal(reader[reader.length], undefined);
console.log(ticks + " input pairs streamed correctly");
