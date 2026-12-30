// SPDX-License-Identifier: MIT
// Copyright (C) 2026 Aditya Salunkhe
// Checks a wasmdroid site (site/dist) for GitHub Pages before upload: with PAGES_BASE (a project page's /<repo>/) the
// pages load their files under that path and the site has a .nojekyll (so files starting with _ such as _headers and
// _android are published). Every file a page loads must be in the site. Exit 0: all ok; 1: a page fails; 2: usage.
//   PAGES_BASE=/wasmdroid/ node site/github-pages.mjs [SITE_DIR]
import { existsSync, readFileSync } from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";

const site = path.resolve(process.argv[2] || fileURLToPath(new URL("./dist", import.meta.url)));
const pages = process.env.PAGES_BASE || "";
if (pages !== "" && !/^\/(?:[\w.-]+\/)*$/.test(pages)) {
	console.error(`github-pages: PAGES_BASE=${pages}: give a path that starts and ends with "/", such as /wasmdroid/ (or none for a root page)`);
	process.exit(2);
}
const fail = (why) => { console.error(`github-pages: ${why}`); process.exit(1); };
const releases = path.join(site, "releases.json");
if (!existsSync(releases)) fail(`no ${releases} (assemble the site first)`);
const list = JSON.parse(readFileSync(releases, "utf8"));
if (!Array.isArray(list) || !list.length) fail(`${releases} lists no release`);
let bad = 0;
const ok = (what, good, got) => { console.log(`  ${good ? "ok  " : "FAIL"} ${what}${good ? "" : `: ${got}`}`); if (!good) bad++; };
const urlsOf = (text) => [...text.matchAll(/\b(?:src|href)="(\/[^"]*)"/g)].map((m) => m[1]);
/** The site's own path of a URL the page writes: under `pages`, else as it is (a root page). */
const own = (u) => (pages && u.startsWith(pages) ? u.slice(pages.length - 1) : u);
if (pages && !existsSync(path.join(site, ".nojekyll"))) ok(".nojekyll", false, "missing: GitHub Pages' Jekyll drops files starting with _ (_headers, _android)");
for (const r of list) {
	const page = path.join(site, r.id, "index.html");
	if (!existsSync(page)) { ok(`${r.id}/index.html`, false, "missing"); continue; }
	const urls = urlsOf(readFileSync(page, "utf8"));
	ok(`${r.id}: its files are under ${pages}${r.id}/`, urls.length > 0 && urls.every((u) => pages === "" || u.startsWith(`${pages}${r.id}/`)), urls.join(" ") || "no URLs");
	ok(`${r.id}: every file it loads is in the site`, urls.every((u) => existsSync(path.join(site, own(u)))), urls.filter((u) => !existsSync(path.join(site, own(u)))).join(" "));
}
ok("/ is the latest page", readFileSync(path.join(site, "index.html"), "utf8") === readFileSync(path.join(site, list.at(-1).id, "index.html"), "utf8"), "differs");
console.log(`github-pages: ${bad ? `${bad} FAILED` : "all ok"} (${list.map((r) => r.id).join(", ")} under ${pages || "/"})`);
process.exit(bad ? 1 : 0);
