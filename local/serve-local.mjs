// The local copy of the Cloudflare setup on 127.0.0.1:8497 (PORT overrides): site/dist as Workers
// static assets (headers from its _headers) and /lineage/*, /files/* through
// worker/worker.mjs over a stand-in bucket on local files.
// Speaks like the production Worker where the page can tell: POST /session (the Turnstile test key's dummy token) sets
// the signed `wd` cookie; /files/* and /lineage/* except *.json need it (403, decided by worker.mjs itself); x-wasmdroid: 1 on the Worker's answers
// only (not on /lineage/**.json, which production serves as static assets).
// STOP=1 or the file local/stop.now (checked on every request): every Worker path answers Cloudflare's own over-limit
// page (429 "error code: 1027", no x-wasmdroid marker); static paths still serve.
// /__log (every request: time, host, url, range), /__stats and /__reset (local only) report and clear the Worker request count.
import http from "node:http";
import { createHmac, timingSafeEqual } from "node:crypto";
import { appendFileSync, createReadStream, existsSync, readFileSync, statSync } from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";
import { Readable } from "node:stream";
import worker from "../worker/worker.mjs";
import { fileBucket } from "../worker/file-bucket.mjs";

const HERE = path.dirname(fileURLToPath(import.meta.url));
const R = path.dirname(HERE);
const SITE = process.env.SITE_DIR ? path.resolve(process.env.SITE_DIR) : path.join(R, "site/dist");
// SET_DIR: the snapshot sets, laid out as <resolution>/<look>/home.kwsnap.gz etc. (the keys under lineage/).
const SET = process.env.SET_DIR ? path.resolve(process.env.SET_DIR) : path.join(R, "set");
const ISOLATION = {
	"cross-origin-opener-policy": "same-origin",
	"cross-origin-embedder-policy": "require-corp",
	"cross-origin-resource-policy": "same-origin",
};
// IMAGE_FILE: the android.erofs image; default $WASMDROID_IMAGE_DIR/android.erofs.
const IMAGE = path.resolve(process.env.IMAGE_FILE ?? path.join(process.env.WASMDROID_IMAGE_DIR ?? path.join(R, "image"), "android.erofs"));
const HOST = "127.0.0.1", PORT = Number(process.env.PORT ?? 8497);
const STOP_FILE = path.join(HERE, "stop.now");
const stopped = () => process.env.STOP === "1" || existsSync(STOP_FILE);
// The local stand-in for the Worker's COOKIE_KEY and Turnstile's test secret; the dummy token is what the test site key gives.
const COOKIE_KEY = "wasmdroid-local-cookie-key";
const DUMMY_TOKEN = "XXXX.DUMMY.TOKEN.XXXX";
const COOKIE_TTL = Number(process.env.COOKIE_MAX_AGE ?? 43200);
// Chrome treats http://127.0.0.1 as a secure context and accepts Secure cookies there, so the attributes are the Worker's.
const MARK = { "x-wasmdroid": "1" };
const DELAY_MS = Number(process.env.DELAY_MS ?? 0);
const READ_LOG = process.env.READ_LOG ?? "";
let t0 = 0;

const bucket = fileBucket((key) => {
	if (/^distros\/android(-[0-9a-f]{16})?\.erofs$/.test(key)) return IMAGE; // v1's name, or one named by image id
	if (!key.startsWith("lineage/")) return null;
	const file = path.resolve(SET, key.slice("lineage/".length));
	return file.startsWith(SET + path.sep) ? file : null;
});
const env = { BUCKET: bucket, COOKIE_KEY };

const b64u = (buf) => Buffer.from(buf).toString("base64url");
const sign = (payload) => createHmac("sha256", COOKIE_KEY).update(payload).digest();

function reply(res, status, body, type, extra = {}) {
	res.writeHead(status, { ...ISOLATION, ...MARK, "cache-control": "no-store", "content-type": type, ...extra });
	res.end(body);
}

async function openSession(req, res) {
	if (req.method !== "POST") return reply(res, 405, "POST only\n", "text/plain; charset=utf-8", { allow: "POST" });
	let raw = "";
	for await (const c of req) raw += c;
	let token;
	try {
		token = JSON.parse(raw)?.token;
	} catch {}
	if (token !== DUMMY_TOKEN) return reply(res, 403, '{"ok":false}', "application/json");
	const payload = b64u(JSON.stringify({ exp: Math.floor(Date.now() / 1000) + COOKIE_TTL }));
	const cookie = `wd=${payload}.${b64u(sign(payload))}; Path=/; Max-Age=${COOKIE_TTL}; HttpOnly; Secure; SameSite=Strict`;
	reply(res, 200, '{"ok":true}', "application/json", { "set-cookie": cookie });
}

const needsSession = (p) => p.startsWith("/files/") || (p.startsWith("/lineage/") && !p.endsWith(".json"));

const log = [];
const stats = { since: new Date().toISOString(), requests: 0, byPath: {} };

const MIME = {
	".html": "text/html; charset=utf-8", ".js": "text/javascript; charset=utf-8", ".mjs": "text/javascript; charset=utf-8",
	".css": "text/css; charset=utf-8", ".json": "application/json", ".wasm": "application/wasm", ".svg": "image/svg+xml",
	".png": "image/png", ".ico": "image/x-icon", ".txt": "text/plain; charset=utf-8", ".webmanifest": "application/manifest+json",
	".map": "application/json", ".woff2": "font/woff2",
};

/** The headers `_headers` gives `pathname` (Cloudflare's format: path lines, indented `Name: value` lines). */
function siteHeaders(pathname) {
	const out = {};
	let file;
	try {
		file = readFileSync(path.join(SITE, "_headers"), "utf8");
	} catch {
		return out;
	}
	let on = false;
	for (const line of file.split("\n")) {
		if (!line.trim() || line.trim().startsWith("#")) continue;
		if (!/^\s/.test(line)) {
			const re = new RegExp("^" + line.trim().replace(/[.+?^${}()|[\]\\]/g, "\\$&").replace(/\*/g, ".*") + "$");
			on = re.test(pathname);
		} else if (on) {
			const i = line.indexOf(":");
			if (i > 0) out[line.slice(0, i).trim().toLowerCase()] = line.slice(i + 1).trim();
		}
	}
	return out;
}

function staticFile(pathname) {
	let rel;
	try {
		rel = decodeURIComponent(pathname);
	} catch {
		return null;
	}
	let file = path.resolve(SITE, "." + rel);
	if (file !== SITE && !file.startsWith(SITE + path.sep)) return null;
	try {
		if (statSync(file).isDirectory()) file = path.join(file, "index.html");
		const st = statSync(file);
		return st.isFile() ? { file, st } : null;
	} catch {
		return null;
	}
}

function sendStatic(req, res, pathname) {
	// The android page is also reachable at /android.html (the unkernel test tools use that path).
	if (pathname === "/android.html") pathname = "/";
	const hit = existsSync(SITE) ? staticFile(pathname) : null;
	const base = { ...siteHeaders(pathname) };
	if (!hit || (req.method !== "GET" && req.method !== "HEAD")) {
		const status = hit ? 405 : 404;
		res.writeHead(status, { ...base, "content-type": "text/plain; charset=utf-8", "cache-control": "no-store" });
		return res.end(req.method === "HEAD" ? undefined : status === 404 ? "not found\n" : "GET or HEAD only\n");
	}
	const { file, st } = hit;
	res.writeHead(200, {
		"content-type": MIME[path.extname(file)] ?? "application/octet-stream",
		"content-length": st.size,
		"cache-control": "public, max-age=0, must-revalidate",
		etag: `"${st.size.toString(16)}-${Math.floor(st.mtimeMs).toString(16)}"`,
		...base,
	});
	if (req.method === "HEAD") return res.end();
	createReadStream(file).pipe(res);
}

async function sendWorker(req, res, url) {
	const arrived = Date.now();
	if (READ_LOG) {
		res.on("close", () => {
			const range = req.headers.range ?? "-";
			appendFileSync(READ_LOG, `${arrived - t0} ${req.method} ${url.pathname} ${range} ${res.bytesSent} ${res.statusCode} done+${Date.now() - arrived}ms\n`);
		});
	}
	if (DELAY_MS > 0) await new Promise((r) => setTimeout(r, DELAY_MS));
	stats.requests++;
	const k = `${req.method} ${url.pathname}`;
	stats.byPath[k] = (stats.byPath[k] ?? 0) + 1;
	if (stopped()) {
		// /lineage/**.json are static assets in production: they keep serving while the Worker is over its limit.
		if (!needsSession(url.pathname) && url.pathname.startsWith("/lineage/") && url.pathname.endsWith(".json")) return sendStatic(req, res, url.pathname);
		// Cloudflare's own page: no x-wasmdroid marker, and (like the real one) not the Worker's isolation headers.
		res.writeHead(429, { "content-type": "text/html; charset=utf-8" });
		return res.end(req.method === "HEAD" ? undefined : "<!doctype html><title>Error 1027</title><p>error code: 1027</p>\n");
	}
	if (url.pathname === "/session") return openSession(req, res);
	const headers = new Headers();
	for (const [name, value] of Object.entries(req.headers)) if (typeof value === "string") headers.set(name, value);
	const r = await worker.fetch(new Request(url, { method: req.method, headers }), env);
	const out = Object.fromEntries(r.headers);
	// /lineage/**.json is a static asset in production: no Worker marker.
	if (!needsSession(url.pathname)) delete out["x-wasmdroid"];
	res.writeHead(r.status, out);
	if (!r.body || req.method === "HEAD") return res.end();
	const body = Readable.fromWeb(r.body);
	res.on("close", () => body.destroy());
	body.pipe(res);
}

http.createServer(async (req, res) => {
	res.bytesSent = 0;
	for (const m of ["write", "end"]) {
		const orig = res[m].bind(res);
		res[m] = (chunk, ...rest) => {
			if (chunk && typeof chunk !== "function") res.bytesSent += Buffer.byteLength(chunk);
			return orig(chunk, ...rest);
		};
	}
	try {
		const url = new URL(req.url, `http://${HOST}:${PORT}`);
		if (!url.pathname.startsWith("/__")) {
			if (!t0) t0 = Date.now();
			const entry = { t: Date.now(), method: req.method, host: req.headers.host, url: req.url, range: req.headers.range ?? null, status: null };
			res.on("close", () => { entry.status = res.statusCode; });
			log.push(entry);
			if (log.length > 50000) log.shift();
		}
		if (url.pathname === "/__log") {
			res.writeHead(200, { "content-type": "application/json", "cache-control": "no-store" });
			return res.end(JSON.stringify(log) + "\n");
		}
		if (url.pathname === "/__stats" || url.pathname === "/__reset") {
			res.writeHead(200, { "content-type": "application/json", "cache-control": "no-store" });
			res.end(JSON.stringify(stats, null, 1) + "\n");
			if (url.pathname === "/__reset") {
				stats.since = new Date().toISOString();
				stats.requests = 0;
				t0 = 0;
				stats.byPath = {};
				log.length = 0;
			}
			return;
		}
		if (url.pathname === "/session" || url.pathname.startsWith("/lineage/") || url.pathname.startsWith("/files/")) return await sendWorker(req, res, url);
		sendStatic(req, res, url.pathname);
	} catch (e) {
		console.error(e);
		if (!res.headersSent) res.writeHead(500, { "content-type": "text/plain" });
		res.end("internal error\n");
	}
}).listen(PORT, HOST, () => console.log(`serve-local on http://${HOST}:${PORT}${stopped() ? " (stopped)" : ""}${existsSync(SITE) ? "" : " (no site/dist yet: static paths 404)"}`));
