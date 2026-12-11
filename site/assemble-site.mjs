// Assembles the site folder from the unkernel web build: android.html as index.html and every file it loads (found by
// scanning the page and each file it names for the names of files in the build), the kernel, the local relay (relay.sh
// and relay.ps1 at the root, the programs under /relay/), and _headers.
// node assemble-site.mjs BUILD_PUBLIC_DIR SITE_DIR KERNEL      env: RELAY_BIN_DIR (relay/build.sh's folder), RELAY_DIR
import { createHash } from "node:crypto";
import { cpSync, existsSync, mkdirSync, readFileSync, readdirSync, rmSync, statSync, writeFileSync } from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";

const [pub, site, kernel] = process.argv.slice(2).map((p) => path.resolve(p));

// The local relay: the scripts from RELAY_DIR (the repo's relay/), the programs and SHA256SUMS from RELAY_BIN_DIR. Each
// program must have its SHA-256, and the scripts must pin exactly these sums, else a script would refuse its program.
const relayDir = path.resolve(process.env.RELAY_DIR || fileURLToPath(new URL("../relay/", import.meta.url)));
if (!process.env.RELAY_BIN_DIR) { console.error("assemble-site: RELAY_BIN_DIR: the relay programs (relay/build.sh OUT)"); process.exit(1); }
const relayBin = path.resolve(process.env.RELAY_BIN_DIR);
const sums = readFileSync(path.join(relayBin, "SHA256SUMS"), "utf8");
const programs = sums.trimEnd().split("\n").map((l) => /^([0-9a-f]{64}) {2}(wasmdroid-relay-[a-z0-9]+-[a-z0-9]+(?:\.exe)?)$/.exec(l));
for (const [i, m] of programs.entries()) {
	if (!m) { console.error(`assemble-site: ${relayBin}/SHA256SUMS line ${i + 1} is not a relay program's`); process.exit(1); }
	if (createHash("sha256").update(readFileSync(path.join(relayBin, m[2]))).digest("hex") !== m[1]) { console.error(`assemble-site: ${m[2]} is not its SHA256SUMS line`); process.exit(1); }
}
const pins = {
	"relay.sh": /^SUMS='\n([^']*?)\n'$/m.exec(readFileSync(path.join(relayDir, "relay.sh"), "utf8"))?.[1],
	"relay.ps1": /^\t\$Sums = @'\r?\n([^]*?)\r?\n'@$/m.exec(readFileSync(path.join(relayDir, "relay.ps1"), "utf8"))?.[1]?.replace(/\r\n/g, "\n"),
};
for (const [f, pinned] of Object.entries(pins)) {
	if (`${pinned}\n` !== sums) { console.error(`assemble-site: ${relayDir}/${f} pins other programs than ${relayBin}/SHA256SUMS`); process.exit(1); }
}

const all = [];
(function walk(d) {
	for (const e of readdirSync(d, { withFileTypes: true })) {
		const f = path.join(d, e.name);
		if (e.isDirectory()) walk(f);
		else if (!/\.(br|gz|zst)$/.test(e.name)) all.push(path.relative(pub, f));
	}
})(pub);
const byName = new Map();
for (const f of all) (byName.get(path.basename(f)) ?? byName.set(path.basename(f), []).get(path.basename(f))).push(f);

const keep = new Set(["android.html"]);
const queue = ["android.html"];
while (queue.length) {
	const f = queue.pop();
	if (!/\.(html|js|mjs|css|json|webmanifest|svg|md)$/.test(f)) continue;
	const text = readFileSync(path.join(pub, f), "utf8");
	for (const m of text.matchAll(/[A-Za-z0-9_][A-Za-z0-9_.\-]*\.(?:js|mjs|css|wasm|png|json|webmanifest|svg|woff2?|ico|html|md|txt)\b/g)) {
		for (const hit of byName.get(m[0]) ?? []) {
			if (!keep.has(hit)) { keep.add(hit); queue.push(hit); }
		}
	}
}
// Never the main page's own entry pages or the images.
for (const f of [...keep]) if (/^distros\//.test(f)) keep.delete(f);

rmSync(site, { recursive: true, force: true });
mkdirSync(site, { recursive: true });
for (const f of keep) {
	const to = path.join(site, f === "android.html" ? "index.html" : f);
	mkdirSync(path.dirname(to), { recursive: true });
	cpSync(path.join(pub, f), to);
}
mkdirSync(path.join(site, "_android"), { recursive: true });
cpSync(kernel, path.join(site, "_android/unkernel.wasm"));

for (const f of Object.keys(pins)) cpSync(path.join(relayDir, f), path.join(site, f));
mkdirSync(path.join(site, "relay"), { recursive: true });
for (const [, , name] of programs) cpSync(path.join(relayBin, name), path.join(site, "relay", name));

writeFileSync(path.join(site, "_headers"), "/*\n  Cross-Origin-Opener-Policy: same-origin\n  Cross-Origin-Embedder-Policy: require-corp\n  Cross-Origin-Resource-Policy: same-origin\n/\n  Cache-Control: no-cache\n/index.html\n  Cache-Control: no-cache\n" +
	// The scripts are read in a browser tab before they are run; a new program keeps its name, so nothing is cached.
	"/relay.sh\n  Content-Type: text/plain; charset=utf-8\n  Cache-Control: no-cache\n/relay.ps1\n  Content-Type: text/plain; charset=utf-8\n  Cache-Control: no-cache\n" +
	"/relay/*\n  Content-Type: application/octet-stream\n  Cache-Control: no-cache\n");
console.log(`site: ${keep.size} files from the build + kernel + relay.sh, relay.ps1 and ${programs.length} relay programs + _headers`);
