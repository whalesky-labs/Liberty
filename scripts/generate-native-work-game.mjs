import { readFile, mkdir, writeFile } from "node:fs/promises";
import { createRequire } from "node:module";
import { fileURLToPath } from "node:url";
import path from "node:path";
import ts from "typescript";

const root = fileURLToPath(new URL("../", import.meta.url));
const source = path.join(root, "packages/desktop-resources/work-game");
const output = path.join(root, "apps/native/internal/desktop/game-bundle");
const require = createRequire(import.meta.url);
const phaser = path.dirname(require.resolve("phaser/package.json"));
const emitter = path.dirname(
  createRequire(path.join(phaser, "package.json")).resolve(
    "eventemitter3/package.json",
  ),
);
const check = process.argv.includes("--check");
if (!check) await mkdir(output, { recursive: true });
async function asset(name, bytes) {
  const file = path.join(output, name);
  if (!check) await writeFile(file, bytes);
  else if (!(await readFile(file)).equals(Buffer.from(bytes)))
    throw new Error(`Work game asset drift: ${name}`);
}
const entry = path.join(source, "scene.ts");
const program = ts.createProgram([entry], {
  target: ts.ScriptTarget.ES2020,
  outFile: "scene.js",
  strict: true,
  skipLibCheck: true,
  types: ["phaser"],
  newLine: ts.NewLineKind.LineFeed,
});
const diagnostics = ts.getPreEmitDiagnostics(program);
if (diagnostics.length)
  throw new Error(ts.formatDiagnosticsWithColorAndContext(diagnostics, ts.sys));
let script;
program.emit(undefined, (name, text) => {
  if (path.basename(name) === "scene.js") script = text;
});
if (!script) throw new Error("Missing Phaser scene");
await asset("scene.js", script);
for (const name of ["index.html", "scene.css", "station-pieces.svg"])
  await asset(name, await readFile(path.join(source, name)));
await asset(
  "phaser.js",
  await readFile(path.join(phaser, "dist/phaser-arcade-physics.min.js")),
);
const notices = await Promise.all(
  [path.join(phaser, "LICENSE.md"), path.join(emitter, "LICENSE")].map((file) =>
    readFile(file, "utf8"),
  ),
);
await asset(
  "NOTICE.txt",
  notices.map((text) => text.replaceAll("\r\n", "\n")).join("\n\n"),
);
