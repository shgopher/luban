import fs from "node:fs";
import vm from "node:vm";
import { fileURLToPath } from "node:url";
import { dirname, join } from "node:path";

const here = dirname(fileURLToPath(import.meta.url));
const goroot = process.env.GOROOT || "/opt/homebrew/Cellar/go/1.27.1/libexec";
vm.runInThisContext(fs.readFileSync(join(goroot, "lib/wasm/wasm_exec.js"), "utf8"));
const go = new Go();
const bytes = fs.readFileSync(join(here, "main.wasm"));
const { instance } = await WebAssembly.instantiate(bytes, go.importObject);
go.run(instance);
console.log("goAdd(2,3) =", globalThis.goAdd(2, 3));
console.log("goEcho('wasm') =", globalThis.goEcho("wasm"));
process.exit(0);
