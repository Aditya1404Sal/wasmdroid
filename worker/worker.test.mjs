import { test } from "node:test";
import assert from "node:assert/strict";
import { mkdtempSync, mkdirSync, readFileSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import path from "node:path";
import { createHmac } from "node:crypto";
import worker, { limitKey } from "./worker.mjs";
import { fileBucket } from "./file-bucket.mjs";

const dir = mkdtempSync(path.join(tmpdir(), "wasmdroid-worker-"));
mkdirSync(path.join(dir, "set/dark"), { recursive: true });
const data = Buffer.from(Array.from({ length: 1000 }, (_, i) => i % 251));
writeFileSync(path.join(dir, "set/dark/home.kwsnap.gz"), data);
writeFileSync(path.join(dir, "set/set.json"), '{"a":1}');
writeFileSync(path.join(dir, "image"), data);
writeFileSync(path.join(dir, "secret"), "no");
const files = {
	"lineage/dark/home.kwsnap.gz": path.join(dir, "set/dark/home.kwsnap.gz"),
	"lineage/set.json": path.join(dir, "set/set.json"),
	"distros/android.erofs": path.join(dir, "image"),
	"distros/other.erofs": path.join(dir, "image"),
	"distros/android-0123456789abcdef.erofs": path.join(dir, "image"),
};
const SIZE = data.length;

const COOKIE_KEY = "00".repeat(32);
const TURNSTILE_SECRET = "1x0000000000000000000000000000000AA";
const b64u = (b) => Buffer.from(b).toString("base64url");
function mint(exp, key = COOKIE_KEY) {
	const payload = b64u(JSON.stringify({ exp }));
	return `${payload}.${b64u(createHmac("sha256", key).update(payload).digest())}`;
}
const now = () => Math.floor(Date.now() / 1000);
const validCookie = () => `wd=${mint(now() + 3600)}`;

// file requests send a valid cookie unless the init says `cookie: null` or gives its own
async function call(pathname, init = {}) {
	const { cookie, ...rest } = init;
	const headers = new Headers(rest.headers);
	const c = cookie === undefined ? validCookie() : cookie;
	if (c !== null) headers.set("cookie", c);
	const bucket = fileBucket((k) => files[k] ?? null);
	const env = { BUCKET: bucket, TURNSTILE_SECRET, COOKIE_KEY };
	const res = await worker.fetch(new Request(`http://x.test${pathname}`, { ...rest, headers }), env);
	return { res, bucket, bytes: Buffer.from(await res.arrayBuffer()) };
}

async function session(token, ip = "203.0.113.7", verdict = true) {
	const seen = [];
	const real = globalThis.fetch;
	globalThis.fetch = async (url, init) => {
		seen.push({ url: String(url), body: new URLSearchParams(String(init.body)), method: init.method });
		return new Response(JSON.stringify({ success: verdict }), { headers: { "content-type": "application/json" } });
	};
	try {
		const headers = { "content-type": "application/json", "cf-connecting-ip": ip };
		const res = await worker.fetch(
			new Request("http://x.test/session", { method: "POST", headers, body: JSON.stringify({ token }) }),
			{ BUCKET: fileBucket(() => null), TURNSTILE_SECRET, COOKIE_KEY },
		);
		return { res, seen, json: await res.json() };
	} finally {
		globalThis.fetch = real;
	}
}
const SNAP = "/lineage/dark/home.kwsnap.gz";
const isolated = (res) => {
	assert.equal(res.headers.get("cross-origin-opener-policy"), "same-origin");
	assert.equal(res.headers.get("cross-origin-embedder-policy"), "require-corp");
	assert.equal(res.headers.get("cross-origin-resource-policy"), "same-origin");
};

test("GET whole file: 200, full body, validators", async () => {
	const { res, bucket, bytes } = await call(SNAP);
	assert.equal(res.status, 200);
	assert.deepEqual(bytes, data);
	assert.equal(res.headers.get("content-length"), String(SIZE));
	assert.match(res.headers.get("etag"), /^"[^"]+"$/);
	assert.equal(res.headers.get("accept-ranges"), "bytes");
	assert.equal(res.headers.get("content-encoding"), null);
	isolated(res);
	assert.equal(bucket.calls.length, 1);
});

test("HEAD: 200, Content-Length, no body", async () => {
	const { res, bucket, bytes } = await call(SNAP, { method: "HEAD" });
	assert.equal(res.status, 200);
	assert.equal(res.headers.get("content-length"), String(SIZE));
	assert.equal(bytes.length, 0);
	isolated(res);
	assert.deepEqual(bucket.calls.map((c) => c[0]), ["head"]);
});

test("Range bytes=0-99: 206 with Content-Range", async () => {
	const { res, bucket, bytes } = await call(SNAP, { headers: { range: "bytes=0-99" } });
	assert.equal(res.status, 206);
	assert.equal(res.headers.get("content-range"), `bytes 0-99/${SIZE}`);
	assert.equal(res.headers.get("content-length"), "100");
	assert.deepEqual(bytes, data.subarray(0, 100));
	assert.equal(res.headers.get("etag"), (await call(SNAP)).res.headers.get("etag"));
	isolated(res);
	assert.equal(bucket.calls.length, 1);
});

test("Range forms: open end, past end clamped, suffix", async () => {
	let r = await call(SNAP, { headers: { range: "bytes=900-" } });
	assert.equal(r.res.headers.get("content-range"), `bytes 900-999/${SIZE}`);
	assert.deepEqual(r.bytes, data.subarray(900));
	r = await call(SNAP, { headers: { range: "bytes=990-5000" } });
	assert.equal(r.res.headers.get("content-range"), `bytes 990-999/${SIZE}`);
	assert.equal(r.res.headers.get("content-length"), "10");
	r = await call(SNAP, { headers: { range: "bytes=-10" } });
	assert.equal(r.res.status, 206);
	assert.equal(r.res.headers.get("content-range"), `bytes 990-999/${SIZE}`);
	assert.deepEqual(r.bytes, data.subarray(990));
	r = await call(SNAP, { headers: { range: "bytes=-5000" } });
	assert.equal(r.res.headers.get("content-range"), `bytes 0-999/${SIZE}`);
	assert.equal(r.bucket.calls.length, 1);
});

test("Range past the end, reversed, or -0: 416 with Content-Range */size", async () => {
	for (const range of [`bytes=${SIZE}-`, `bytes=${SIZE + 5}-${SIZE + 9}`, "bytes=50-10", "bytes=-0"]) {
		const { res, bucket } = await call(SNAP, { headers: { range } });
		assert.equal(res.status, 416, range);
		assert.equal(res.headers.get("content-range"), `bytes */${SIZE}`, range);
		isolated(res);
		assert.equal(bucket.calls.length, 1, range);
	}
});

test("malformed or multi-range: the whole file, as the reference does", async () => {
	for (const range of ["bytes=0-1,5-6", "items=0-1", "bytes=-", "garbage"]) {
		const { res, bytes } = await call(SNAP, { headers: { range } });
		assert.equal(res.status, 200, range);
		assert.equal(bytes.length, SIZE);
	}
});

test("unknown key 404, one bucket call", async () => {
	for (const p of ["/lineage/nope.bin", "/lineage/dark/"]) {
		const { res, bucket } = await call(p);
		assert.equal(res.status, 404, p);
		isolated(res);
		assert.ok(bucket.calls.length <= 1);
	}
	const { res, bucket } = await call("/lineage/nope.bin");
	assert.equal(bucket.calls.length, 1);
	assert.equal((await call("/lineage/nope.bin", { method: "HEAD" })).res.status, 404);
});

test("POST, PUT, DELETE: 405 with Allow, no bucket call", async () => {
	for (const method of ["POST", "PUT", "DELETE", "PATCH"]) {
		const { res, bucket } = await call(SNAP, { method, body: method === "DELETE" ? undefined : "x" });
		assert.equal(res.status, 405, method);
		assert.equal(res.headers.get("allow"), "GET, HEAD");
		isolated(res);
		assert.equal(bucket.calls.length, 0);
	}
});

test("/files: only distros/android.erofs and distros/android-<image id>.erofs", async () => {
	let r = await call("/files/distros/android.erofs", { headers: { range: "bytes=0-9" } });
	assert.equal(r.res.status, 206);
	assert.equal(r.bucket.calls[0][1], "distros/android.erofs");
	r = await call("/files/distros/android-0123456789abcdef.erofs", { headers: { range: "bytes=0-9" } });
	assert.equal(r.res.status, 206);
	assert.equal(r.bucket.calls[0][1], "distros/android-0123456789abcdef.erofs");
	for (const p of ["/files/distros/other.erofs", "/files/x", "/files/", "/files/distros/android.erofs/", "/files/../secret",
		"/files/distros/android-0123456789ABCDEF.erofs", "/files/distros/android-0123.erofs", "/files/distros/android-.erofs",
		"/files/distros/android-0123456789abcdef0.erofs", "/files/distros/android-0123456789abcdef.erofs/", "/files/distros/android-%30123456789abcdef.erofs"]) {
		r = await call(p);
		assert.equal(r.res.status, 404, p);
		assert.equal(r.bucket.calls.length, 0, p);
		isolated(r.res);
	}
});

test("path traversal never reaches the bucket", async () => {
	for (const p of ["/lineage/../secret", "/lineage/%2e%2e/secret", "/lineage/dark/%2e%2e/%2e%2e/secret", "/lineage/a%5c..%5csecret", "/lineage/%zz"]) {
		const { res, bucket } = await call(p);
		assert.equal(res.status, 404, p);
		assert.equal(bucket.calls.length, 0, p);
	}
});

test("every answer carries COOP/COEP/CORP; json is application/json", async () => {
	const { res } = await call("/lineage/set.json");
	assert.equal(res.headers.get("content-type"), "application/json");
	isolated(res);
});

test("exactly one bucket call per request", async () => {
	const reqs = [[SNAP], [SNAP, { method: "HEAD" }], [SNAP, { headers: { range: "bytes=0-9" } }], [SNAP, { headers: { range: "bytes=-9" } }],
		[SNAP, { headers: { range: `bytes=${SIZE}-` } }], [SNAP, { headers: { range: "bytes=9-1" } }], ["/lineage/missing"], ["/lineage/missing", { headers: { range: "bytes=0-9" } }]];
	for (const [p, init] of reqs) assert.equal((await call(p, init)).bucket.calls.length, 1, `${p} ${JSON.stringify(init)}`);
});

test("conditional GET: matching If-None-Match -> 304, no body, one call; else 200", async () => {
	const etag = (await call(SNAP, { method: "HEAD" })).res.headers.get("etag");
	for (const init of [{ headers: { "if-none-match": etag } }, { headers: { "if-none-match": `"x", ${etag}` } }, { headers: { "if-none-match": etag, range: "bytes=0-99" } }]) {
		const { res, bucket, bytes } = await call(SNAP, init);
		assert.equal(res.status, 304);
		assert.equal(bytes.length, 0);
		assert.equal(res.headers.get("etag"), etag);
		assert.equal(res.headers.get("cache-control"), "no-cache");
		isolated(res);
		assert.equal(bucket.calls.length, 1);
	}
	const { res, bytes } = await call(SNAP, { headers: { "if-none-match": '"other"' } });
	assert.equal(res.status, 200);
	assert.equal(bytes.length, SIZE);
	const r = await call(SNAP, { headers: { "if-none-match": '"other"', range: "bytes=0-9" } });
	assert.equal(r.res.status, 206);
});

test("POST /session with a passing token sets the wd cookie", async () => {
	const before = now();
	const { res, json, seen } = await session("good");
	assert.equal(res.status, 200);
	assert.deepEqual(json, { ok: true });
	assert.equal(seen.length, 1);
	assert.equal(seen[0].url, "https://challenges.cloudflare.com/turnstile/v0/siteverify");
	assert.equal(seen[0].method, "POST");
	assert.equal(seen[0].body.get("secret"), TURNSTILE_SECRET);
	assert.equal(seen[0].body.get("response"), "good");
	const sc = res.headers.get("set-cookie");
	const m = /^wd=([A-Za-z0-9_-]+)\.([A-Za-z0-9_-]+); Path=\/; Max-Age=43200; HttpOnly; Secure; SameSite=Strict$/.exec(sc);
	assert.ok(m, sc);
	const { exp } = JSON.parse(Buffer.from(m[1], "base64url").toString());
	assert.ok(exp >= before + 43200 && exp <= now() + 43200, `exp ${exp}`);
	assert.equal(m[2], b64u(createHmac("sha256", COOKIE_KEY).update(m[1]).digest()));
	assert.equal(res.headers.get("x-wasmdroid"), "1");
	isolated(res);
});

test("POST /session with a failing token is 403 and sets no cookie", async () => {
	const { res, json } = await session("bad", "203.0.113.7", false);
	assert.equal(res.status, 403);
	assert.deepEqual(json, { ok: false });
	assert.equal(res.headers.get("set-cookie"), null);
	assert.equal(res.headers.get("x-wasmdroid"), "1");
});

test("POST /session sends remoteip from CF-Connecting-IP", async () => {
	const { seen } = await session("good", "198.51.100.9");
	assert.equal(seen[0].body.get("remoteip"), "198.51.100.9");
});

test("POST /session with a missing token or bad body is 403 without calling siteverify", async () => {
	let called = false;
	const real = globalThis.fetch;
	globalThis.fetch = async () => { called = true; return new Response("{}"); };
	try {
		for (const body of ["not json", "{}", '{"token":5}', '{"token":""}']) {
			const res = await worker.fetch(new Request("http://x.test/session", { method: "POST", body }), { BUCKET: fileBucket(() => null), TURNSTILE_SECRET, COOKIE_KEY });
			assert.equal(res.status, 403, body);
			assert.equal(res.headers.get("x-wasmdroid"), "1");
		}
	} finally {
		globalThis.fetch = real;
	}
	assert.equal(called, false);
});

test("GET /session is 405", async () => {
	const { res } = await call("/session", { cookie: null });
	assert.equal(res.status, 405);
	assert.equal(res.headers.get("x-wasmdroid"), "1");
});

test("a file without the cookie is 403, no bucket call", async () => {
	for (const p of [SNAP, "/files/distros/android.erofs"]) {
		const { res, bucket } = await call(p, { cookie: null });
		assert.equal(res.status, 403, p);
		assert.equal(bucket.calls.length, 0, p);
		assert.equal(res.headers.get("x-wasmdroid"), "1");
		isolated(res);
	}
});

test("a file with a valid cookie is 206 for a Range", async () => {
	const { res } = await call("/files/distros/android.erofs", { headers: { range: "bytes=0-9" }, cookie: `a=b; ${validCookie()}; c=d` });
	assert.equal(res.status, 206);
});

test("an expired cookie is 403", async () => {
	const { res, bucket } = await call(SNAP, { cookie: `wd=${mint(now() - 1)}` });
	assert.equal(res.status, 403);
	assert.equal(bucket.calls.length, 0);
});

test("a cookie with a wrong signature, wrong key or garbage is 403", async () => {
	const good = mint(now() + 3600);
	const flipped = good.slice(0, -2) + (good.endsWith("AA") ? "BB" : "AA");
	for (const c of [flipped, mint(now() + 3600, "11".repeat(32)), "garbage", "a.b.c", ".", `${b64u("not json")}.x`, `${b64u('{"exp":"soon"}')}.x`]) {
		const { res } = await call(SNAP, { cookie: `wd=${c}` });
		assert.equal(res.status, 403, c);
	}
});

test("json under /lineage needs no cookie", async () => {
	const { res, bytes } = await call("/lineage/set.json", { cookie: null });
	assert.equal(res.status, 200);
	assert.equal(bytes.toString(), '{"a":1}');
});

test("every answer carries x-wasmdroid: 1 (200, 206, 304, 403, 404, 405, 416)", async () => {
	const etag = (await call(SNAP, { method: "HEAD" })).res.headers.get("etag");
	const cases = [
		[200, SNAP, {}], [206, SNAP, { headers: { range: "bytes=0-9" } }], [304, SNAP, { headers: { "if-none-match": etag } }],
		[403, SNAP, { cookie: null }], [404, "/lineage/nope.bin", {}], [405, SNAP, { method: "PUT", body: "x" }],
		[416, SNAP, { headers: { range: `bytes=${SIZE}-` } }], [200, SNAP, { method: "HEAD" }],
	];
	for (const [status, p, init] of cases) {
		const { res } = await call(p, init);
		assert.equal(res.status, status, p);
		assert.equal(res.headers.get("x-wasmdroid"), "1", `${status} ${p}`);
	}
});

// --- /wisp/ ---
const WISP_KEY = "test-wisp-key";
const SITE = "https://wasmdroid.test";

// Runs the Worker on /wisp/ with globalThis.fetch stubbed; `stub` answers the upstream call.
async function wisp({ method = "GET", headers = {}, cookie = validCookie(), env = {}, stub = async () => ({ status: 101, webSocket: {} }) } = {}) {
	const calls = [];
	const real = globalThis.fetch;
	globalThis.fetch = async (url, init) => {
		calls.push({ url: String(url), headers: new Headers(init?.headers) });
		return stub(url, init);
	};
	try {
		const h = new Headers({ upgrade: "websocket", connection: "Upgrade", origin: SITE, "cf-connecting-ip": "203.0.113.9", ...headers });
		if (cookie !== null) h.set("cookie", cookie);
		const res = await worker.fetch(new Request(`${SITE}/wisp/`, { method, headers: h }), { COOKIE_KEY, WISP_KEY, ...env });
		return { res, calls };
	} finally {
		globalThis.fetch = real;
	}
}

test("/wisp/ without the cookie is 403 and opens no upstream", async () => {
	const { res, calls } = await wisp({ cookie: null });
	assert.equal(res.status, 403);
	assert.equal(calls.length, 0);
});

test("/wisp/ with another Origin is 403", async () => {
	for (const origin of ["https://evil.example", null]) {
		const headers = origin === null ? { origin: "" } : { origin };
		const { res, calls } = await wisp({ headers });
		assert.equal(res.status, 403, String(origin));
		assert.equal(calls.length, 0);
	}
});

test("/wisp/ without Upgrade: websocket is 426", async () => {
	const { res, calls } = await wisp({ headers: { upgrade: "h2c" } });
	assert.equal(res.status, 426);
	assert.equal(calls.length, 0);
});

test("/wisp/ with POST is 405 and allows GET", async () => {
	const { res } = await wisp({ method: "POST" });
	assert.equal(res.status, 405);
	assert.equal(res.headers.get("allow"), "GET");
});

test("/wisp/ forwards with the key and the visitor address", async () => {
	const stubResponse = { status: 101, webSocket: {} };
	const { res, calls } = await wisp({
		headers: { "cf-connecting-ip": "203.0.113.9", upgrade: "WebSocket", "sec-websocket-protocol": "wisp-v1" },
		stub: async () => stubResponse,
	});
	assert.equal(res, stubResponse);
	assert.equal(calls.length, 1);
	assert.equal(calls[0].url, "https://wisp.wasmdroid.dev/wisp/");
	assert.equal(calls[0].headers.get("x-wisp-key"), WISP_KEY);
	assert.equal(calls[0].headers.get("x-real-ip"), "203.0.113.9");
	assert.equal(calls[0].headers.get("cookie"), null);
	assert.equal(calls[0].headers.get("upgrade"), "WebSocket");
	assert.equal(calls[0].headers.get("sec-websocket-protocol"), "wisp-v1");
});

test("/wisp/ replaces a visitor's own X-Real-IP and X-Wisp-Key", async () => {
	const { calls } = await wisp({ headers: { "x-real-ip": "6.6.6.6", "x-wisp-key": "forged", "cf-connecting-ip": "203.0.113.9" } });
	assert.equal(calls[0].headers.get("x-real-ip"), "203.0.113.9");
	assert.equal(calls[0].headers.get("x-wisp-key"), WISP_KEY);
});

test("/wisp/ upstream failure is 502", async () => {
	assert.equal((await wisp({ stub: async () => { throw new Error("down"); } })).res.status, 502);
	assert.equal((await wisp({ stub: async () => ({ status: 200 }) })).res.status, 502);
});

test("/wisp/ without WISP_KEY is 503", async () => {
	const { res, calls } = await wisp({ env: { WISP_KEY: undefined } });
	assert.equal(res.status, 503);
	assert.equal(calls.length, 0);
});

test("/wisp/ sends upstream only the allowlisted headers", async () => {
	const { calls } = await wisp({
		headers: {
			"x-forwarded-for": "1.1.1.1", forwarded: "for=1.1.1.1", "true-client-ip": "1.1.1.1", "cf-ray": "abc", "x-evil": "1",
			"sec-websocket-key": "k", "sec-websocket-version": "13", "sec-websocket-protocol": "wisp-v1", "sec-websocket-extensions": "x",
		},
	});
	const h = calls[0].headers;
	for (const name of ["x-forwarded-for", "forwarded", "true-client-ip", "cf-ray", "cookie", "x-evil", "cf-connecting-ip"]) assert.equal(h.get(name), null, name);
	for (const name of ["upgrade", "connection", "sec-websocket-key", "sec-websocket-version", "sec-websocket-protocol", "sec-websocket-extensions", "origin", "x-wisp-key", "x-real-ip"]) {
		assert.notEqual(h.get(name), null, name);
	}
});

test("/wisp/ without a visitor address is 503 and opens no upstream", async () => {
	for (const ip of ["", "  "]) {
		const { res, calls } = await wisp({ headers: { "cf-connecting-ip": ip } });
		assert.equal(res.status, 503);
		assert.equal(calls.length, 0);
	}
});

test("limitKey: IPv4 as is, IPv6 per /64", () => {
	assert.equal(limitKey("203.0.113.7"), "203.0.113.7");
	assert.equal(limitKey("2001:db8::1"), limitKey("2001:0db8:0000:0000:0000:0000:0000:0002"));
	assert.equal(limitKey("2001:db8::1"), "2001:db8:0:0::/64");
	assert.equal(limitKey("2001:db8:1:2:aaaa::1"), limitKey("2001:db8:1:2:bbbb::9"));
	assert.equal(limitKey("2001:db8:1:2:aaaa::1"), "2001:db8:1:2::/64");
	assert.notEqual(limitKey("2001:db8:1:3::1"), limitKey("2001:db8:1:2::1"));
	assert.equal(limitKey("2001:DB8:1:2::1"), "2001:db8:1:2::/64");
	assert.equal(limitKey("::1"), "0:0:0:0::/64");
});

test("/wisp/ gives an IPv6 visitor's /64 as X-Real-IP", async () => {
	const { calls } = await wisp({ headers: { "cf-connecting-ip": "2001:db8:1:2:aaaa::1" } });
	assert.equal(calls[0].headers.get("x-real-ip"), "2001:db8:1:2::/64");
});

// --- /share/ ---
const ROOM = "0123456789abcdef".repeat(2);
const TOKEN = "Ab-_0123456789abcdefgh";

// ROOMS records ["id", name] and ["fetch", path+search] and answers "room"; the limits record their keys.
function fakeRooms() {
	const calls = [];
	const ids = new Set();
	const rooms = {
		calls,
		answer: new Response("room"),
		request: null,
		idFromName(name) {
			calls.push(["id", name]);
			const id = { name };
			ids.add(id);
			return id;
		},
		get(id) {
			assert.ok(ids.has(id), "get takes idFromName's id");
			return {
				fetch: async (request) => {
					const u = new URL(request.url);
					calls.push(["fetch", u.pathname + u.search]);
					rooms.request = request;
					return rooms.answer;
				},
			};
		},
	};
	return rooms;
}

function fakeLimit(success) {
	const keys = [];
	return {
		keys,
		async limit(options) {
			assert.deepEqual(Object.keys(options), ["key"]);
			keys.push(options.key);
			return { success };
		},
	};
}

async function share(target, { method = "GET", headers = {}, cookie = validCookie(), env = {}, success = true } = {}) {
	const rooms = fakeRooms();
	const limits = { SHARE_MAKE: fakeLimit(success), SHARE_JOIN: fakeLimit(success), SHARE_BACK: fakeLimit(success) };
	const h = new Headers();
	for (const [name, value] of Object.entries({ upgrade: "websocket", connection: "Upgrade", origin: SITE, ...headers })) if (value !== null) h.set(name, value);
	if (cookie !== null) h.set("cookie", cookie);
	const request = new Request(`${SITE}${target}`, { method, headers: h });
	const res = await worker.fetch(request, { COOKIE_KEY, ROOMS: rooms, ...limits, ...env });
	return { res, request, rooms, limits };
}

test("/share/ refusals, none calling a room", async () => {
	const send = `/share/${ROOM}?side=send`;
	const cases = [
		[403, send, { cookie: null }],
		[403, send, { cookie: `wd=${mint(now() - 1)}` }],
		[403, send, { headers: { origin: "https://evil.example" } }],
		[403, send, { headers: { origin: "" } }],
		[426, send, { headers: { upgrade: null, connection: null } }],
		[426, send, { headers: { upgrade: "h2c" } }],
		[405, send, { method: "POST" }],
		[405, send, { method: "HEAD" }],
		[404, `/share/${ROOM.slice(1)}?side=send`, {}],
		[404, `/share/${ROOM.toUpperCase()}?side=send`, {}],
		[404, "/share/../x?side=send", {}],
		[404, "/share/%2e%2e%2fx?side=send", {}],
		[404, `/share/${ROOM}/?side=send`, {}],
		[400, `/share/${ROOM}?side=x`, {}],
		[400, `/share/${ROOM}`, {}],
		[429, send, { success: false }],
	];
	for (const [status, target, init] of cases) {
		const what = `${status} ${target} ${JSON.stringify(init)}`;
		const { res, rooms, limits } = await share(target, init);
		assert.equal(res.status, status, what);
		assert.deepEqual(rooms.calls, [], what);
		assert.equal(res.headers.get("x-wasmdroid"), "1", what);
		if (status === 405) assert.equal(res.headers.get("allow"), "GET", what);
		// Only the rate limit itself spends the budget.
		const spent = Object.values(limits).flatMap((l) => l.keys).length;
		assert.equal(spent, status === 429 ? 1 : 0, what);
	}
});

test("/share/ rate limits: send uses SHARE_MAKE, get SHARE_JOIN, any back=1 SHARE_BACK, keyed by the cookie's part after the dot", async () => {
	const value = mint(now() + 3600);
	const sig = value.split(".")[1];
	const cases = [
		["side=send", "SHARE_MAKE"],
		["side=get", "SHARE_JOIN"],
		["side=get&back=0", "SHARE_JOIN"],
		[`side=send&back=1&token=${TOKEN}`, "SHARE_BACK"],
		[`side=get&back=1&token=${TOKEN}`, "SHARE_BACK"],
	];
	for (const [query, used] of cases) {
		const { res, limits } = await share(`/share/${ROOM}?${query}`, { cookie: `a=b; wd=${value}; c=d` });
		assert.equal(res.status, 200, query);
		for (const [name, limit] of Object.entries(limits)) assert.deepEqual(limit.keys, name === used ? [sig] : [], `${query} ${name}`);
	}
});

test("/share/ on a Worker without the share bindings: a valid upgrade is 503 unavailable, no limit spent, no throw", async () => {
	const none = { ROOMS: undefined, SHARE_MAKE: undefined, SHARE_JOIN: undefined, SHARE_BACK: undefined };
	const cases = [
		["side=send", none],
		["side=get", none],
		[`side=get&back=1&token=${TOKEN}`, none],
		["side=send", { ROOMS: undefined }],
		["side=send", { SHARE_MAKE: undefined }],
		["side=get", { SHARE_JOIN: undefined }],
		[`side=send&back=1&token=${TOKEN}`, { SHARE_BACK: undefined }],
	];
	for (const [query, env] of cases) {
		const what = `${query} ${Object.keys(env).join(",")}`;
		const { res, rooms, limits } = await share(`/share/${ROOM}?${query}`, { env });
		assert.equal(res.status, 503, what);
		assert.equal(await res.text(), "unavailable\n", what);
		assert.equal(res.headers.get("x-wasmdroid"), "1", what);
		assert.deepEqual(rooms.calls, [], what);
		assert.deepEqual(Object.values(limits).flatMap((l) => l.keys), [], what);
	}
});

test("/share/ good: idFromName(room) and the room's fetch get the request, its answer returned as is", async () => {
	const target = `/share/${ROOM}?side=send&back=1&token=${TOKEN}`;
	const { res, request, rooms } = await share(target);
	assert.equal(res, rooms.answer);
	assert.equal(await res.text(), "room");
	assert.deepEqual(rooms.calls, [["id", ROOM], ["fetch", target]]);
	assert.equal(rooms.request, request);
});

const wrangler = (name) => {
	const text = readFileSync(new URL(`./${name}`, import.meta.url), "utf8");
	return JSON.parse(text.split("\n").filter((line) => !line.trim().startsWith("//")).join("\n"));
};

test("wrangler.jsonc runs the Worker first for /share/* and binds ROOMS, SHARE_MAKE, SHARE_JOIN, SHARE_BACK", () => {
	const config = wrangler("wrangler.jsonc");
	assert.deepEqual(config.assets.run_worker_first.filter((p) => p !== "/link/*"), ["/session", "/wisp/", "/share/*", "/files/*", "/lineage/*", "!/lineage/*.json", "!/lineage/**/*.json"]);
	assert.deepEqual(config.durable_objects.bindings[0], { name: "ROOMS", class_name: "ShareRoom" });
	assert.deepEqual(config.migrations[0], { tag: "share-1", new_sqlite_classes: ["ShareRoom"] });
	assert.deepEqual(config.ratelimits.filter((r) => r.name.startsWith("SHARE_")), [
		{ name: "SHARE_MAKE", namespace_id: "2001", simple: { limit: 5, period: 60 } },
		{ name: "SHARE_JOIN", namespace_id: "2002", simple: { limit: 20, period: 60 } },
		{ name: "SHARE_BACK", namespace_id: "2003", simple: { limit: 20, period: 60 } },
	]);
});

// --- /link/ ---

// LINKS records as ROOMS does; the limits allow `max` per key (null: always), as a minute of Cloudflare's would.
function linkEnv({ max = {}, success = true } = {}) {
	const counting = (n) => {
		const keys = [];
		const seen = new Map();
		return {
			keys,
			async limit(options) {
				assert.deepEqual(Object.keys(options), ["key"]);
				keys.push(options.key);
				seen.set(options.key, (seen.get(options.key) ?? 0) + 1);
				return { success: success && (n == null || seen.get(options.key) <= n) };
			},
		};
	};
	return { LINKS: fakeRooms(), ROOMS: fakeRooms(), LINK_OPEN: counting(max.open), LINK_JOIN: counting(max.join), LINK_BACK: counting(max.back) };
}

const AGENT_IP = "198.51.100.23";

/** A /link/ request: side=page sends the site's Origin and the cookie unless told otherwise; side=agent neither. */
async function link(target, { method = "GET", headers = {}, cookie, env = linkEnv(), agent = /side=agent/.test(target) } = {}) {
	const h = new Headers();
	const base = agent ? { upgrade: "websocket", connection: "Upgrade", "cf-connecting-ip": AGENT_IP } : { upgrade: "websocket", connection: "Upgrade", origin: SITE };
	for (const [name, value] of Object.entries({ ...base, ...headers })) if (value !== null) h.set(name, value);
	const c = cookie === undefined ? (agent ? null : validCookie()) : cookie;
	if (c !== null) h.set("cookie", c);
	const request = new Request(`${SITE}${target}`, { method, headers: h });
	const res = await worker.fetch(request, { COOKIE_KEY, ...env });
	return { res, request, env };
}
const spent = (env) => [env.LINK_OPEN, env.LINK_JOIN, env.LINK_BACK].flatMap((l) => l.keys).length;

test("linkRefusal: side=page needs GET, a WebSocket, the site's Origin and the cookie; 5 opens and 20 comebacks a minute per session", async () => {
	const open = `/link/${ROOM}?side=page`;
	const cases = [
		[403, { cookie: null }],
		[403, { cookie: `wd=${mint(now() - 1)}` }],
		[403, { cookie: `wd=${mint(now() + 3600, "11".repeat(32))}` }],
		[403, { headers: { origin: "https://evil.example" } }],
		[403, { headers: { origin: "" } }],
		[403, { headers: { origin: null } }],
		[426, { headers: { upgrade: null, connection: null } }],
		[426, { headers: { upgrade: "h2c" } }],
		[405, { method: "POST" }],
		[405, { method: "HEAD" }],
	];
	for (const [status, init] of cases) {
		const what = `${status} ${JSON.stringify(init)}`;
		const { res, env } = await link(open, init);
		assert.equal(res.status, status, what);
		assert.equal(res.headers.get("x-wasmdroid"), "1", what);
		if (status === 405) assert.equal(res.headers.get("allow"), "GET", what);
		assert.deepEqual([env.LINKS.calls, env.ROOMS.calls], [[], []], what);
		assert.equal(spent(env), 0, what);
	}
	// Opens spend LINK_OPEN, comebacks LINK_BACK, keyed by the cookie's part after the dot.
	const value = mint(now() + 3600);
	const sig = value.split(".")[1];
	const env = linkEnv({ max: { open: 5, back: 20 } });
	const statuses = async (target, n, cookie = `a=b; wd=${value}`) => {
		const out = [];
		for (let i = 0; i < n; i++) out.push((await link(target, { cookie, env })).res.status);
		return out;
	};
	assert.deepEqual(await statuses(open, 6), [200, 200, 200, 200, 200, 429]);
	assert.deepEqual(await statuses(`${open}&back=0`, 1), [429]);
	const back = `${open}&back=1&token=${TOKEN}`;
	assert.deepEqual(await statuses(back, 21), [...Array(20).fill(200), 429]);
	assert.deepEqual(new Set(env.LINK_OPEN.keys), new Set([sig]));
	assert.deepEqual(new Set(env.LINK_BACK.keys), new Set([sig]));
	assert.deepEqual(env.LINK_JOIN.keys, []);
	// Another session has its own minute.
	assert.deepEqual(await statuses(open, 1, `wd=${mint(now() + 3601)}`), [200]);
	assert.equal(env.LINKS.calls.filter(([k]) => k === "fetch").length, 5 + 20 + 1);
});

test("linkRefusal: side=agent with any Origin header is 403; without one and without a cookie it passes; 20 joins and 20 comebacks a minute per address", async () => {
	const join = `/link/${ROOM}?side=agent`;
	const cases = [
		[403, { headers: { origin: SITE } }],
		[403, { headers: { origin: "https://evil.example" } }],
		[403, { headers: { origin: "" } }],
		[403, { headers: { origin: "null" } }],
		[403, { headers: { origin: SITE }, cookie: validCookie() }],
		[426, { headers: { upgrade: null, connection: null } }],
		[405, { method: "POST" }],
		[405, { method: "HEAD" }],
	];
	for (const [status, init] of cases) {
		const what = `${status} ${JSON.stringify(init)}`;
		const { res, env } = await link(join, init);
		assert.equal(res.status, status, what);
		assert.equal(res.headers.get("x-wasmdroid"), "1", what);
		assert.deepEqual(env.LINKS.calls, [], what);
		assert.equal(spent(env), 0, what);
	}
	// No Origin and no cookie: it passes, keyed by the visitor address (an IPv6 one by its /64).
	const env = linkEnv({ max: { join: 20, back: 20 } });
	const statuses = async (target, n, ip = AGENT_IP) => {
		const out = [];
		for (let i = 0; i < n; i++) out.push((await link(target, { env, headers: { "cf-connecting-ip": ip } })).res.status);
		return out;
	};
	assert.deepEqual(await statuses(join, 21), [...Array(20).fill(200), 429]);
	const back = `${join}&back=1&token=${TOKEN}`;
	assert.deepEqual(await statuses(back, 21), [...Array(20).fill(200), 429]);
	assert.deepEqual(new Set(env.LINK_JOIN.keys), new Set([AGENT_IP]));
	assert.deepEqual(new Set(env.LINK_BACK.keys), new Set([AGENT_IP]));
	assert.deepEqual(env.LINK_OPEN.keys, []);
	assert.deepEqual(await statuses(join, 1, "2001:db8:1:2:3:4:5:6"), [200]);
	assert.equal(env.LINK_JOIN.keys.at(-1), "2001:db8:1:2::/64");
	// A cookie is not looked at.
	assert.equal((await link(join, { cookie: validCookie() })).res.status, 200);
	// No visitor address: unavailable, nothing spent.
	const none = await link(join, { headers: { "cf-connecting-ip": null } });
	assert.equal(none.res.status, 503);
	assert.equal(spent(none.env), 0);
});

test("linkRefusal: another side 400, a bad room id 404, no LINKS or limiter 503", async () => {
	const cases = [
		[400, `/link/${ROOM}?side=send`, {}],
		[400, `/link/${ROOM}?side=get`, { agent: true }],
		[400, `/link/${ROOM}`, {}],
		[400, `/link/${ROOM}?side=`, { agent: true }],
		[404, `/link/${ROOM.slice(1)}?side=page`, {}],
		[404, `/link/${ROOM.toUpperCase()}?side=page`, {}],
		[404, `/link/${ROOM}/?side=agent`, {}],
		[404, "/link/../x?side=page", {}],
		[404, "/link/%2e%2e%2fx?side=agent", {}],
		[404, `/link/${ROOM}0?side=agent`, {}],
	];
	for (const [status, target, init] of cases) {
		const what = `${status} ${target}`;
		const { res, env } = await link(target, init);
		assert.equal(res.status, status, what);
		assert.equal(res.headers.get("x-wasmdroid"), "1", what);
		assert.deepEqual([env.LINKS.calls, env.ROOMS.calls], [[], []], what);
		assert.equal(spent(env), 0, what);
	}
	const missing = [
		["side=page", { LINKS: undefined }],
		["side=page", { LINK_OPEN: undefined }],
		[`side=page&back=1&token=${TOKEN}`, { LINK_BACK: undefined }],
		["side=agent", { LINKS: undefined }],
		["side=agent", { LINK_JOIN: undefined }],
		[`side=agent&back=1&token=${TOKEN}`, { LINK_BACK: undefined }],
	];
	for (const [query, gone] of missing) {
		const what = `${query} ${Object.keys(gone)}`;
		const env = { ...linkEnv(), ...gone };
		const { res } = await link(`/link/${ROOM}?${query}`, { env });
		assert.equal(res.status, 503, what);
		assert.equal(await res.text(), "unavailable\n", what);
		assert.deepEqual(env.LINKS?.calls ?? [], [], what);
		assert.equal([env.LINK_OPEN, env.LINK_JOIN, env.LINK_BACK].flatMap((l) => l?.keys ?? []).length, 0, what);
	}
	// A limit that says no: 429.
	for (const query of ["side=page", "side=agent"]) {
		const { res, env } = await link(`/link/${ROOM}?${query}`, { env: linkEnv({ success: false }) });
		assert.equal(res.status, 429, query);
		assert.deepEqual(env.LINKS.calls, [], query);
	}
});

test("route: /link/<32 hex> goes to LINKS by its id, and /share/ and every other route answer as before", async () => {
	for (const target of [`/link/${ROOM}?side=page`, `/link/${ROOM}?side=agent&back=1&token=${TOKEN}`]) {
		const { res, request, env } = await link(target);
		assert.equal(res, env.LINKS.answer, target);
		assert.deepEqual(env.LINKS.calls, [["id", ROOM], ["fetch", target]], target);
		assert.equal(env.LINKS.request, request, target);
		assert.deepEqual(env.ROOMS.calls, [], target);
	}
	// The share still goes to ROOMS, never to LINKS.
	const env = linkEnv();
	const { res } = await share(`/share/${ROOM}?side=send`, { env: { LINKS: env.LINKS } });
	assert.equal(await res.text(), "room");
	assert.deepEqual(env.LINKS.calls, []);
	// Paths that only start like it are files, as before: 404 from the file routes, no room called.
	for (const target of ["/link", `/links/${ROOM}?side=page`, `/linkx/${ROOM}`]) {
		const { res: r, env: e } = await link(target);
		assert.equal(r.status, 404, target);
		assert.equal(await r.text(), "not found\n", target);
		assert.deepEqual([e.LINKS.calls, e.ROOMS.calls], [[], []], target);
	}
	// The other routes answer as they did.
	assert.equal((await call(SNAP)).res.status, 200);
	assert.equal((await call(SNAP, { cookie: null })).res.status, 403);
	assert.equal((await call("/lineage/set.json", { cookie: null })).res.status, 200);
	assert.equal((await call("/session")).res.status, 405);
	assert.equal((await call("/nothing")).res.status, 404);
});

test("wrangler.jsonc binds LINKS, the three limiters in their namespaces and the link-1 migration, and run /link/* first", async () => {
	const mod = await import("./worker.mjs");
	assert.equal(typeof mod.LinkRoom, "function");
	assert.equal(typeof mod.ShareRoom, "function");
	for (const [name, ns] of [["wrangler.jsonc", "200"]]) {
		const config = wrangler(name);
		assert.deepEqual(config.assets.run_worker_first, ["/session", "/wisp/", "/share/*", "/link/*", "/files/*", "/lineage/*", "!/lineage/*.json", "!/lineage/**/*.json"], name);
		assert.deepEqual(config.durable_objects, { bindings: [{ name: "ROOMS", class_name: "ShareRoom" }, { name: "LINKS", class_name: "LinkRoom" }] }, name);
		assert.deepEqual(config.migrations, [
			{ tag: "share-1", new_sqlite_classes: ["ShareRoom"] },
			{ tag: "link-1", new_sqlite_classes: ["LinkRoom"] },
		], name);
		assert.deepEqual(config.ratelimits, [
			{ name: "SHARE_MAKE", namespace_id: `${ns}1`, simple: { limit: 5, period: 60 } },
			{ name: "SHARE_JOIN", namespace_id: `${ns}2`, simple: { limit: 20, period: 60 } },
			{ name: "SHARE_BACK", namespace_id: `${ns}3`, simple: { limit: 20, period: 60 } },
			{ name: "LINK_OPEN", namespace_id: `${ns}4`, simple: { limit: 5, period: 60 } },
			{ name: "LINK_JOIN", namespace_id: `${ns}5`, simple: { limit: 20, period: 60 } },
			{ name: "LINK_BACK", namespace_id: `${ns}6`, simple: { limit: 20, period: 60 } },
		], name);
	}
});
