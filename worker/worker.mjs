// The wasmdroid.dev Worker: serves the private R2 bucket's two kinds of file
// on the page's own origin. Exactly one bucket call per request (head or get).
// Reference behaviour: unkernel/web/server/range.ts distroReply.
// The `wd` cookie cannot be revoked one by one: rotating COOKIE_KEY ends every session (everyone signs in again), and
// the cookie is not bound to an IP address.

// The image: v1's name, or one named by its image id, so that two releases' images can share the bucket.
const IMAGE_PATH = /^\/files\/(distros\/android(?:-[0-9a-f]{16})?\.erofs)$/;

const ISOLATION = {
	"cross-origin-opener-policy": "same-origin",
	"cross-origin-embedder-policy": "require-corp",
	"cross-origin-resource-policy": "same-origin",
	// Marks the Worker's own answers, so the page can tell them from Cloudflare's over-limit page.
	"x-wasmdroid": "1",
};

const SITEVERIFY = "https://challenges.cloudflare.com/turnstile/v0/siteverify";
const COOKIE_NAME = "wd";
const COOKIE_TTL = 43200;
const enc = new TextEncoder();

async function hmac(env, data) {
	const key = await crypto.subtle.importKey("raw", enc.encode(env.COOKIE_KEY), { name: "HMAC", hash: "SHA-256" }, false, ["sign"]);
	return new Uint8Array(await crypto.subtle.sign("HMAC", key, enc.encode(data)));
}

const b64u = (bytes) => btoa(String.fromCharCode(...bytes)).replace(/\+/g, "-").replace(/\//g, "_").replace(/=+$/, "");

function unb64u(text) {
	try {
		const bin = atob(text.replace(/-/g, "+").replace(/_/g, "/"));
		return Uint8Array.from(bin, (c) => c.charCodeAt(0));
	} catch {
		return null;
	}
}

function equalBytes(a, b) {
	if (a.length !== b.length) return false;
	let diff = 0;
	for (let i = 0; i < a.length; i++) diff |= a[i] ^ b[i];
	return diff === 0;
}

/** True when the request carries a `wd` cookie with a good signature that has not expired. */
async function hasSession(request, env) {
	const header = request.headers.get("cookie") ?? "";
	const part = header.split(";").map((c) => c.trim()).find((c) => c.startsWith(`${COOKIE_NAME}=`));
	if (!part) return false;
	const [payload, sig, ...extra] = part.slice(COOKIE_NAME.length + 1).split(".");
	if (!payload || !sig || extra.length) return false;
	const given = unb64u(sig);
	if (!given || !equalBytes(given, await hmac(env, payload))) return false;
	try {
		const exp = JSON.parse(new TextDecoder().decode(unb64u(payload)))?.exp;
		return typeof exp === "number" && exp > Date.now() / 1000;
	} catch {
		return false;
	}
}

function json(status, body, extra = {}) {
	return new Response(JSON.stringify(body), {
		status,
		headers: { ...ISOLATION, "cache-control": "no-store", "content-type": "application/json", ...extra },
	});
}

/** POST /session: verify the Turnstile token, then hand out the signed cookie. */
async function openSession(request, env) {
	let token;
	try {
		token = (await request.json())?.token;
	} catch {}
	if (typeof token !== "string" || token === "") return json(403, { ok: false });
	const form = new URLSearchParams({ secret: env.TURNSTILE_SECRET, response: token });
	const ip = request.headers.get("cf-connecting-ip");
	if (ip) form.set("remoteip", ip);
	let verdict;
	try {
		const r = await globalThis.fetch(SITEVERIFY, { method: "POST", body: form });
		verdict = await r.json();
	} catch {
		return json(403, { ok: false });
	}
	if (verdict?.success !== true) return json(403, { ok: false });
	const payload = b64u(enc.encode(JSON.stringify({ exp: Math.floor(Date.now() / 1000) + COOKIE_TTL })));
	const cookie = `${COOKIE_NAME}=${payload}.${b64u(await hmac(env, payload))}; Path=/; Max-Age=${COOKIE_TTL}; HttpOnly; Secure; SameSite=Strict`;
	return json(200, { ok: true }, { "set-cookie": cookie });
}

/** Files that need the cookie: the image, and everything under /lineage except json. */
function needsSession(pathname) {
	return pathname.startsWith("/files/") || (pathname.startsWith("/lineage/") && !pathname.endsWith(".json"));
}

/** The R2 key for a URL path, or null when the path names nothing we serve. */
export function keyFor(pathname) {
	const image = IMAGE_PATH.exec(pathname);
	if (image) return image[1];
	if (!pathname.startsWith("/lineage/")) return null;
	let key;
	try {
		key = decodeURIComponent(pathname.slice(1));
	} catch {
		return null;
	}
	const rest = key.slice("lineage/".length).split("/");
	if (rest.some((s) => s === "" || s === "." || s === ".." || /[\\\0]/.test(s))) return null;
	return key;
}

function fail(status, text, method, extra = {}) {
	return new Response(method === "HEAD" ? null : `${text}\n`, {
		status,
		headers: { ...ISOLATION, "cache-control": "no-store", "content-type": "text/plain; charset=utf-8", ...extra },
	});
}

/**
 * A single `bytes=` range: {offset, length?} for `a-b` and `a-`, {suffix} for
 * `-n`; null when absent, malformed or multi-range (the reference then answers
 * the whole file, which RFC 9110 allows); "bad" for `a-b` with b < a.
 */
function parseRange(value) {
	const m = /^bytes=(\d*)-(\d*)$/.exec((value ?? "").trim());
	if (!m || (!m[1] && !m[2])) return null;
	if (!m[1]) return { suffix: Number(m[2]) };
	const offset = Number(m[1]);
	if (!m[2]) return { offset };
	const end = Number(m[2]);
	return end < offset ? "bad" : { offset, length: end - offset + 1 };
}

function notModified(obj) {
	return new Response(null, { status: 304, headers: { ...ISOLATION, etag: obj.httpEtag, "cache-control": "no-cache" } });
}

function headers(size, etag, key, extra) {
	return {
		...ISOLATION,
		"accept-ranges": "bytes",
		etag,
		"cache-control": "no-cache",
		"content-type": key.endsWith(".json") ? "application/json" : "application/octet-stream",
		"content-length": String(size),
		...extra,
	};
}

export default {
	async fetch(request, env) {
		const method = request.method;
		const pathname = new URL(request.url).pathname;
		if (pathname === "/session") {
			if (method !== "POST") return fail(405, "POST only", method, { allow: "POST" });
			return openSession(request, env);
		}
		if (method !== "GET" && method !== "HEAD") return fail(405, "GET or HEAD only", method, { allow: "GET, HEAD" });
		if (needsSession(pathname) && !(await hasSession(request, env))) return fail(403, "forbidden", method);
		const key = keyFor(pathname);
		if (key === null) return fail(404, "not found", method);

		if (method === "HEAD") {
			const obj = await env.BUCKET.head(key);
			if (!obj) return fail(404, "not found", method);
			return new Response(null, { status: 200, headers: headers(obj.size, obj.httpEtag, key) });
		}

		const range = parseRange(request.headers.get("range"));
		if (range === null) {
			const obj = await env.BUCKET.get(key, { onlyIf: request.headers });
			if (!obj) return fail(404, "not found", method);
			if (!("body" in obj)) return notModified(obj);
			return new Response(obj.size === 0 ? null : obj.body, { status: 200, headers: headers(obj.size, obj.httpEtag, key) });
		}
		if (range === "bad" || range.suffix === 0) {
			// Unsatisfiable whatever the size; one head call gives the size for Content-Range.
			const obj = await env.BUCKET.head(key);
			if (!obj) return fail(404, "not found", method);
			return fail(416, "range not satisfiable", method, { "content-range": `bytes */${obj.size}`, etag: obj.httpEtag });
		}

		let obj;
		try {
			obj = await env.BUCKET.get(key, { onlyIf: request.headers, range });
		} catch (e) {
			// R2 refuses a range that starts past the end of the object.
			if (/range/i.test(String(e?.message)) || e?.code === 10039) return fail(416, "range not satisfiable", method);
			throw e;
		}
		if (!obj) return fail(404, "not found", method);
		if (!("body" in obj)) return notModified(obj);
		const size = obj.size;
		const start = range.suffix !== undefined ? Math.max(0, size - range.suffix) : range.offset;
		if (start >= size) {
			await obj.body?.cancel();
			return fail(416, "range not satisfiable", method, { "content-range": `bytes */${size}`, etag: obj.httpEtag });
		}
		const end = range.length !== undefined ? Math.min(start + range.length - 1, size - 1) : size - 1;
		return new Response(obj.body, {
			status: 206,
			headers: headers(end - start + 1, obj.httpEtag, key, { "content-range": `bytes ${start}-${end}/${size}` }),
		});
	},
};
