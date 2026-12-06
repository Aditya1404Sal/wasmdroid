// Assembles the site folder from the unkernel web build: android.html as index.html and every file it loads (found by
// scanning the page and each file it names for the names of files in the build), the kernel, and _headers.
// node assemble-site.mjs BUILD_PUBLIC_DIR SITE_DIR KERNEL
import { cpSync, existsSync, mkdirSync, readFileSync, readdirSync, rmSync, statSync, writeFileSync } from "node:fs";
import path from "node:path";

const [pub, site, kernel] = process.argv.slice(2).map((p) => path.resolve(p));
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
writeFileSync(path.join(site, "_headers"), "/*\n  Cross-Origin-Opener-Policy: same-origin\n  Cross-Origin-Embedder-Policy: require-corp\n  Cross-Origin-Resource-Policy: same-origin\n/\n  Cache-Control: no-cache\n/index.html\n  Cache-Control: no-cache\n");
console.log(`site: ${keep.size} files from the build + kernel + _headers`);
