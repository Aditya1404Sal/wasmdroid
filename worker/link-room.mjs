// SPDX-License-Identifier: MIT
// Copyright (C) 2026 Aditya Salunkhe
// A link's room: the Durable Object where a person's page (side=page) and an AI agent's program (side=agent) swap
// the signalling of one phone link, by the share's rules (page = send, agent = get). The page opens it and holds it;
// one agent at a time joins, is approved by the person or refused, and may leave or be let go while the page stays.
// After approve no timer runs: the peers talk directly and the room only serves drops and comebacks.
// It keeps nothing in storage. The state (phase, each seat's token and socket id, the hellos, the setup's start, the
// recent joins) sits in each seat socket's attachment, so the object may hibernate and a Link built again goes on;
// queues, the late ends and timers live in memory, and a pending timer keeps the object awake.
//
// Messages, one JSON text frame each. F, M, K: text (M of an sdp at most 64, K at most 128; the agent's F a sha-256
// fingerprint as the page reads it, FP); N: text of at most 256 characters without control characters; S: an SDP
// without candidate or address lines (sdpRefusal); C: as sent; W: text, cut to 300 (the page's "busy": an AI holds
// the phone); Y: no-path, unverified, stalled or broken, else left out; B: text, cut to 64.
//   page -> room                                  room -> agent
//     {"t":"hello","fp":F,"mac":M}                  {"t":"hello","fp":F,"mac":M}
//     {"t":"sdp","kind":"offer","sdp":S,"mac":M}    {"t":"sdp","kind":"offer","sdp":S,"mac":M}
//     {"t":"approve"}                               {"t":"approved"}
//     {"t":"cand","c":C}                            {"t":"cand","c":C}
//     {"t":"refuse","why":W}                        {"t":"refuse","why":W}, {"t":"end","why":"refused"}
//     {"t":"cancel","why":Y}                        {"t":"cancel","why":Y}, {"t":"end","why":"cancelled"}
//     {"t":"free"}                                  {"t":"end","why":"freed"}
//     {"t":"bye","why":B}                           {"t":"bye","why":B}, {"t":"end","why":"bye"}
//                                                   (the room ends: the page gets {"t":"end","why":"bye"})
//   agent -> room                                 room -> page
//     {"t":"commit","c":K}                          {"t":"commit","c":K}
//     {"t":"hello","fp":F,"mac":M,"who":N}          {"t":"hello","fp":F,"mac":M,"who":N}
//     {"t":"sdp","kind":"answer","sdp":S,"mac":M}   {"t":"sdp","kind":"answer","sdp":S,"mac":M}
//     {"t":"cand","c":C}                            {"t":"cand","c":C}
//     {"t":"cancel","why":Y}                        {"t":"cancel","why":Y}; to the agent {"t":"end","why":"cancelled"}
//     {"t":"bye","why":B}                           {"t":"bye","why":B}; to the agent {"t":"end","why":"bye"}
//   either: {"t":"ping"} -> {"t":"pong"} (on the Worker the runtime answers it without waking the object)
// The room's own:
//   the page's open: {"t":"open","token":T}; a join: to the agent {"t":"joined","ice":ICE,"token":T}, to the page
//     {"t":"joined","ice":ICE}
//   back=1 with the seat's token: {"t":"rejoined"} (a page with no agent seated) or {"t":"rejoined","ice":ICE}, then
//     what waited for it, then {"t":"gone"} if the other side is away; the other side hears {"t":"back"}
//   {"t":"gone"}: the other side's socket closed (its seat waits SEAT_MS)
//   the setup runs out (LINK_SETUP_MS after the join, no approve): to the agent {"t":"refuse","why":"expired"},
//     {"t":"end","why":"expired"}; to the page {"t":"cancel","why":"expired"}
//   an agent's bad message: to it {"t":"end","why":"broken"}, to the page {"t":"cancel","why":"broken"}
//   the room ends (the page's bye or bad message, the page away SEAT_MS): {"t":"end","why":"bye"|"broken"|"gone"}
//   An agent away SEAT_MS loses its seat silently (its back=1 is then 4404).
// Every socket the room lets go gets {"t":"end",...} last, then a close 1000; an agent let go while its socket is
// down gets those on its back=1 within SEAT_MS. A refused connect is closed at once: 4404 no room, 4409 taken (the
// seat is held, or back=1 with another token), 4429 too many joins, 4400 a bad side.
// Phases: commit and hellos (once each) before approve; sdp before and after; approve after both hellos; cand after
// approve. A page message out of its phase (a race with the agent's leave) is dropped; an agent's is a bad message;
// a bad page message ends the room. Only joins that find the agent seat free count toward JOINS_PER_MIN.
// Node runs Link for the tests and serve-local; LinkRoom needs the Workers runtime.

import { sdpRefusal, ICE, MSG_MAX, QUEUE_MAX, PING, PONG } from "./share-room.mjs";

export const LINK_SETUP_MS = 600000,
	SEAT_MS = 60000,
	JOINS_PER_MIN = 6,
	NO_ROOM = 4404,
	TAKEN = 4409,
	TOO_MANY = 4429;

const JOIN_WINDOW_MS = 60000;
const enc = new TextEncoder();
const OTHER = { page: "agent", agent: "page" };
// Only these wait in a gone side's queue; anything else for it is dropped.
const CONTROL = new Set(["joined", "commit", "hello", "approved", "cancel", "bye"]);
const CANCEL_WHYS = new Set(["no-path", "unverified", "stalled", "broken"]);
const CONTROL_CHARS = /[\u0000-\u001f\u007f-\u009f]/;
// The page's FP_RE (share-key.ts): a hello it cannot read would end its link.
const FP = /^([0-9A-F]{2}:){31}[0-9A-F]{2}$/;
const LAYOUT = 1; // the attachment's version
const PHASES = new Set(["open", "joined", "approved"]);

const isText = (v, max = Infinity) => typeof v === "string" && v.length <= max;
const b64u = (bytes) => btoa(String.fromCharCode(...bytes)).replace(/\+/g, "-").replace(/\//g, "_").replace(/=+$/, "");

function sameToken(given, token) {
	if (typeof given !== "string" || given.length !== token.length) return false;
	let diff = 0;
	for (let i = 0; i < token.length; i++) diff |= given.charCodeAt(i) ^ token.charCodeAt(i);
	return diff === 0;
}

// Socket calls never throw into the room: a dead socket reports its close by itself.
function say(sock, text) {
	try {
		sock.send(text);
	} catch {}
}
const put = (sock, msg) => say(sock, JSON.stringify(msg));
function shut(sock, code, reason) {
	try {
		sock.close(code, reason);
	} catch {}
}
function attach(sock, value) {
	try {
		sock.serializeAttachment(value);
	} catch {}
}
function attachmentOf(sock) {
	try {
		const a = sock.deserializeAttachment();
		return a?.v === LAYOUT && (a.side === "page" || a.side === "agent") && typeof a.sid === "string" ? a : null;
	} catch {
		return null;
	}
}

/** A message's object, or null when it is too long, not text or not a JSON object. */
function parse(text) {
	if (typeof text !== "string" || text.length > MSG_MAX || enc.encode(text).length > MSG_MAX) return null;
	try {
		const msg = JSON.parse(text);
		return msg !== null && typeof msg === "object" && !Array.isArray(msg) ? msg : null;
	} catch {
		return null;
	}
}

/** A room record read back from an attachment, or null when it is not one. */
function roomFrom(r) {
	if (!r || !PHASES.has(r.phase) || typeof r.page?.token !== "string" || !Number.isFinite(r.n)) return null;
	if ((r.agent === null) !== (r.phase === "open")) return null;
	return {
		n: r.n,
		phase: r.phase,
		page: { token: r.page.token, sid: String(r.page.sid) },
		agent: r.agent && { token: String(r.agent.token), sid: String(r.agent.sid) },
		committed: r.committed === true,
		hellos: Array.isArray(r.hellos) ? r.hellos.filter((s) => s === "page" || s === "agent") : [],
		joinedAt: Number.isFinite(r.joinedAt) ? r.joinedAt : null,
		joins: Array.isArray(r.joins) ? r.joins.filter(Number.isFinite) : [],
	};
}

/** One link's room over sockets with attachments and injected time, so Node can test it and serve-local can run it. */
export class Link {
	#sockets;
	#now;
	#setTimer;
	#clearTimer;
	#rand;
	#ice;
	#rec = null; // the room while the page holds it
	#socks = { page: null, agent: null }; // each seat's live socket; null while that side is away
	#queues = { page: [], agent: [] };
	#timers = new Map();
	#late = new Map(); // a let-go agent's token -> { msgs, until }

	/** `ice`: ICE unless a local run passes its own (serve-local: none, so its pages stay offline). */
	constructor({ sockets, now, setTimer, clearTimer, rand = (n) => crypto.getRandomValues(new Uint8Array(n)), ice = ICE }) {
		this.#sockets = sockets;
		this.#now = now;
		this.#setTimer = setTimer;
		this.#clearTimer = clearTimer;
		this.#rand = rand;
		this.#ice = ice;
		this.#restore();
	}

	connect(sock, { side, back = false, token = null } = {}) {
		if (side !== "page" && side !== "agent") return shut(sock, 4400, "bad side");
		const rec = this.#rec;
		if (back) {
			const seat = rec?.[side];
			if (seat && sameToken(token, seat.token)) return this.#rejoin(side, sock);
			if (side === "agent" && this.#lateEnd(sock, token)) return;
			return seat ? shut(sock, TAKEN, "taken") : shut(sock, NO_ROOM, "no room");
		}
		if (side === "page") return rec ? shut(sock, TAKEN, "taken") : this.#open(sock);
		if (!rec) return shut(sock, NO_ROOM, "no room");
		if (rec.agent) return shut(sock, TAKEN, "taken");
		const now = this.#now();
		rec.joins = rec.joins.filter((t) => now - t < JOIN_WINDOW_MS);
		if (rec.joins.length >= JOINS_PER_MIN) {
			this.#save();
			return shut(sock, TOO_MANY, "too many");
		}
		rec.joins.push(now);
		this.#join(sock, now);
	}

	message(sock, text) {
		const side = this.#sideOf(sock);
		if (!side) return shut(sock, NO_ROOM, "no room");
		const msg = parse(text);
		if (msg?.t === "ping") return say(sock, PONG);
		if ((msg ? this.#handle(side, msg) : "bad") !== "bad") return;
		if (side === "page") this.#end("broken");
		else this.#letAgentGo([], "broken", { t: "cancel", why: "broken" });
	}

	gone(sock) {
		const side = this.#sideOf(sock);
		if (!side) return;
		this.#socks[side] = null;
		this.#away(side);
	}

	#restore() {
		const found = [];
		for (const sock of this.#sockets()) {
			const a = attachmentOf(sock);
			if (a) found.push([sock, a]);
		}
		let rec = null;
		for (const [, a] of found) {
			const r = roomFrom(a.room);
			if (r && (!rec || r.n > rec.n)) rec = r;
		}
		if (!rec) return;
		this.#rec = rec;
		for (const [sock, a] of found) if (rec[a.side]?.sid === a.sid) this.#socks[a.side] = sock;
		if (rec.phase === "joined") this.#arm("setup", Math.max(0, (rec.joinedAt ?? this.#now()) + LINK_SETUP_MS - this.#now()), () => this.#expire());
		for (const side of ["page", "agent"]) if (rec[side] && !this.#socks[side]) this.#away(side);
		this.#save();
	}

	#open(sock) {
		this.#rec = { n: 0, phase: "open", page: { token: this.#token(), sid: this.#sid() }, agent: null, committed: false, hellos: [], joinedAt: null, joins: [] };
		this.#socks = { page: sock, agent: null };
		this.#queues = { page: [], agent: [] };
		this.#save();
		put(sock, { t: "open", token: this.#rec.page.token });
	}

	#join(sock, now) {
		const rec = this.#rec;
		Object.assign(rec, { phase: "joined", agent: { token: this.#token(), sid: this.#sid() }, committed: false, hellos: [], joinedAt: now });
		this.#socks.agent = sock;
		this.#queues.agent = [];
		this.#arm("setup", LINK_SETUP_MS, () => this.#expire());
		this.#save();
		put(sock, { t: "joined", ice: this.#ice, token: rec.agent.token });
		this.#deliver("page", { t: "joined", ice: this.#ice });
	}

	#rejoin(side, sock) {
		const rec = this.#rec;
		const other = OTHER[side];
		// A socket the room still thinks open (the edge has not seen it end) is replaced.
		if (this.#socks[side]) this.#release(this.#socks[side], 4000, "replaced");
		this.#disarm(`seat-${side}`);
		rec[side].sid = this.#sid();
		this.#socks[side] = sock;
		this.#save();
		put(sock, rec.phase === "open" ? { t: "rejoined" } : { t: "rejoined", ice: this.#ice });
		for (const msg of this.#queues[side].splice(0)) put(sock, msg);
		if (rec[other] && !this.#socks[other]) put(sock, { t: "gone" });
		this.#deliver(other, { t: "back" });
	}

	/** After the agent was let go while away: its back=1 with its token, within SEAT_MS, gets its last messages. */
	#lateEnd(sock, token) {
		for (const [known, late] of this.#late) {
			if (!sameToken(token, known)) continue;
			this.#late.delete(known);
			if (this.#now() >= late.until) return false;
			for (const msg of late.msgs) put(sock, msg);
			shut(sock, 1000, late.msgs.at(-1).why);
			return true;
		}
		return false;
	}

	#sideOf(sock) {
		const a = sock == null ? null : attachmentOf(sock);
		if (!a || !this.#rec) return null;
		const seat = this.#rec[a.side];
		return seat && seat.sid === a.sid && this.#socks[a.side] ? a.side : null;
	}

	#away(side) {
		this.#deliver(OTHER[side], { t: "gone" });
		this.#arm(`seat-${side}`, SEAT_MS, () => (side === "page" ? this.#end("gone") : this.#letAgentGo([], "gone", null, false)));
	}

	#expire() {
		this.#letAgentGo([{ t: "refuse", why: "expired" }], "expired", { t: "cancel", why: "expired" });
	}

	/** Acts on one client message: "ok", "skip" (a page's message out of its phase) or "bad". */
	#handle(side, msg) {
		const rec = this.#rec;
		const page = side === "page";
		const skip = page ? "skip" : "bad";
		switch (msg.t) {
			case "commit":
				if (page || !isText(msg.c, 128) || rec.phase !== "joined" || rec.committed) return "bad";
				rec.committed = true;
				this.#save();
				this.#deliver("page", { t: "commit", c: msg.c });
				return "ok";
			case "hello": {
				if (!isText(msg.fp) || !isText(msg.mac)) return "bad";
				if (!page && !(FP.test(msg.fp) && isText(msg.who, 256) && !CONTROL_CHARS.test(msg.who))) return "bad";
				if (rec.phase !== "joined" || rec.hellos.includes(side)) return skip;
				rec.hellos.push(side);
				this.#save();
				const hello = { t: "hello", fp: msg.fp, mac: msg.mac };
				this.#deliver(OTHER[side], page ? hello : { ...hello, who: msg.who });
				return "ok";
			}
			case "sdp":
				if (msg.kind !== (page ? "offer" : "answer") || sdpRefusal(msg.sdp) !== null || !isText(msg.mac, 64)) return "bad";
				if (rec.phase !== "joined" && rec.phase !== "approved") return skip;
				this.#deliver(OTHER[side], { t: "sdp", kind: msg.kind, sdp: msg.sdp, mac: msg.mac });
				return "ok";
			case "approve":
				if (!page) return "bad";
				if (rec.phase !== "joined" || rec.hellos.length !== 2) return "skip";
				Object.assign(rec, { phase: "approved", joinedAt: null });
				this.#disarm("setup");
				this.#save();
				this.#deliver("agent", { t: "approved" });
				return "ok";
			case "cand":
				if (rec.phase !== "approved") return skip;
				this.#deliver(OTHER[side], { t: "cand", c: msg.c });
				return "ok";
			case "refuse":
				if (!page || !isText(msg.why)) return "bad";
				if (!rec.agent) return "skip";
				this.#letAgentGo([{ t: "refuse", why: msg.why.slice(0, 300) }], "refused", null);
				return "ok";
			case "cancel": {
				const note = CANCEL_WHYS.has(msg.why) ? { t: "cancel", why: msg.why } : { t: "cancel" };
				if (!page) this.#letAgentGo([], "cancelled", note);
				else if (!rec.agent) return "skip";
				else this.#letAgentGo([note], "cancelled", null);
				return "ok";
			}
			case "bye": {
				if (!isText(msg.why)) return "bad";
				const note = { t: "bye", why: msg.why.slice(0, 64) };
				if (page) this.#end("bye", [note]);
				else this.#letAgentGo([], "bye", note);
				return "ok";
			}
			case "free":
				if (!page) return "bad";
				if (!rec.agent) return "skip";
				this.#letAgentGo([], "freed", null);
				return "ok";
			default:
				return "bad";
		}
	}

	/** Frees the agent seat: the agent gets `msgs` and the end (later, if it is away and `late`), the page `toPage`. */
	#letAgentGo(msgs, why, toPage, late = true) {
		const rec = this.#rec;
		this.#sendOff(msgs, why, late);
		this.#socks.agent = null;
		this.#queues.agent = [];
		this.#disarm("setup");
		this.#disarm("seat-agent");
		Object.assign(rec, { phase: "open", agent: null, committed: false, hellos: [], joinedAt: null });
		this.#save();
		if (toPage) this.#deliver("page", toPage);
	}

	/** The agent's last messages: now, or kept for its back=1 while it is away. */
	#sendOff(msgs, why, late = true) {
		const all = [...msgs, { t: "end", why }];
		const sock = this.#socks.agent;
		if (sock) {
			for (const msg of all) put(sock, msg);
			return this.#release(sock, 1000, why);
		}
		if (!late) return;
		const token = this.#rec.agent.token;
		const until = this.#now() + SEAT_MS;
		this.#late.set(token, { msgs: all, until });
		// A pending timer keeps the object in memory for that agent's return.
		this.#setTimer(() => {
			if (this.#late.get(token)?.until === until) this.#late.delete(token);
		}, SEAT_MS);
	}

	/** The room ends: the agent gets `toAgent` and the end, the page the end; both seats go. */
	#end(why, toAgent = []) {
		const rec = this.#rec;
		if (!rec) return;
		if (rec.agent) this.#sendOff(toAgent, why);
		const page = this.#socks.page;
		if (page) {
			put(page, { t: "end", why });
			this.#release(page, 1000, why);
		}
		for (const h of this.#timers.values()) this.#clearTimer(h);
		this.#timers.clear();
		this.#rec = null;
		this.#socks = { page: null, agent: null };
		this.#queues = { page: [], agent: [] };
	}

	/** Closes a socket the room lets go; its attachment goes first, so its later events find no seat. */
	#release(sock, code, why) {
		attach(sock, null);
		shut(sock, code, why);
	}

	/** Sends to a connected side; for a gone one queues control messages and drops the rest. */
	#deliver(side, msg) {
		const sock = this.#socks[side];
		if (sock) return put(sock, msg);
		if (!this.#rec?.[side] || !CONTROL.has(msg.t)) return;
		const queue = this.#queues[side];
		queue.push(msg);
		if (queue.length > QUEUE_MAX) this.#end("broken");
	}

	/** Writes the room to each live seat's attachment. */
	#save() {
		const rec = this.#rec;
		if (!rec) return;
		rec.n++;
		for (const side of ["page", "agent"]) {
			const sock = this.#socks[side];
			if (sock) attach(sock, { v: LAYOUT, side, sid: rec[side].sid, room: rec });
		}
	}

	#arm(name, ms, fn) {
		this.#disarm(name);
		const fire = () => {
			// A timer disarmed or re-armed meanwhile does nothing.
			if (this.#timers.get(name) !== h) return;
			this.#timers.delete(name);
			fn();
		};
		const h = this.#setTimer(fire, ms);
		this.#timers.set(name, h);
	}

	#disarm(name) {
		if (!this.#timers.has(name)) return;
		this.#clearTimer(this.#timers.get(name));
		this.#timers.delete(name);
	}

	#token() {
		return b64u(this.#rand(16));
	}

	#sid() {
		return b64u(this.#rand(9));
	}
}

/** What the Link holds for a connecting socket: its frames, close and attachment wait for the runtime socket. */
class PendingSock {
	#ws = null;
	#early = [];
	#att = null;
	closed = null;

	send(text) {
		if (this.#ws) this.#ws.send(text);
		else this.#early.push(text);
	}

	close(code, reason) {
		if (this.#ws) this.#ws.close(code, reason);
		else this.closed ??= [code, reason];
	}

	serializeAttachment(value) {
		if (this.#ws) this.#ws.serializeAttachment(value);
		else this.#att = structuredClone(value);
	}

	deserializeAttachment() {
		return this.#ws ? this.#ws.deserializeAttachment() : structuredClone(this.#att);
	}

	bind(ws) {
		this.#ws = ws;
		if (!this.closed && this.#att !== null) attach(ws, this.#att);
		for (const text of this.#early.splice(0)) say(ws, text);
		if (this.closed) shut(ws, ...this.closed);
	}
}

/** The Durable Object: a Link over its hibernatable sockets, built again whenever the object wakes; no storage. */
export class LinkRoom {
	#ctx;
	#link;

	constructor(ctx) {
		this.#ctx = ctx;
		ctx.setWebSocketAutoResponse(new WebSocketRequestResponsePair(PING, PONG));
		this.#link = new Link({
			sockets: () => ctx.getWebSockets(),
			now: () => Date.now(),
			setTimer: (fn, ms) => setTimeout(fn, ms),
			clearTimer: (h) => clearTimeout(h),
		});
	}

	async fetch(request) {
		const url = new URL(request.url);
		if (!/^\/link\/[0-9a-f]{32}$/.test(url.pathname)) return new Response("not found\n", { status: 404 });
		if (request.headers.get("upgrade")?.toLowerCase() !== "websocket") return new Response("websocket only\n", { status: 426 });
		const query = url.searchParams;
		const sock = new PendingSock();
		this.#link.connect(sock, { side: query.get("side") ?? "", back: query.get("back") === "1", token: query.get("token") });
		const [client, server] = Object.values(new WebSocketPair());
		// A refused connect ends on a plain socket: a hibernatable one that never got a frame stays open after its close.
		if (sock.closed) server.accept();
		else this.#ctx.acceptWebSocket(server);
		sock.bind(server);
		return new Response(null, { status: 101, webSocket: client });
	}

	webSocketMessage(ws, message) {
		this.#link.message(ws, message);
	}

	webSocketClose(ws) {
		this.#link.gone(ws);
		// Completes the close handshake where the runtime does not reply by itself.
		shut(ws, 1000, "");
	}

	webSocketError(ws) {
		this.#link.gone(ws);
	}
}
