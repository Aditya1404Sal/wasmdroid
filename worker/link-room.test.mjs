// SPDX-License-Identifier: MIT
// Copyright (C) 2026 Aditya Salunkhe
// Tests for a link's room: a fake clock and fake sockets with attachments drive Link; a fake ctx drives LinkRoom.
import { test } from "node:test";
import assert from "node:assert/strict";
import { Link, LinkRoom, LINK_SETUP_MS, SEAT_MS, JOINS_PER_MIN, NO_ROOM, TAKEN, TOO_MANY } from "./link-room.mjs";
import { ICE, MSG_MAX, PING, PONG } from "./share-room.mjs";

const T0 = 1800000000000;
const MIN = 60000;
const ROOM = "cd".repeat(16);
const TOKEN = /^[A-Za-z0-9_-]{22}$/;
const OFFER = [
	"v=0",
	"o=- 4611731400430051336 2 IN IP4 127.0.0.1",
	"s=-",
	"t=0 0",
	"a=group:BUNDLE 0",
	"m=application 9 UDP/DTLS/SCTP webrtc-datachannel",
	"c=IN IP4 0.0.0.0",
	"a=ice-ufrag:abcd",
	"a=ice-pwd:abcdefghijklmnopqrstuvwx",
	"a=fingerprint:sha-256 AB:CD:EF",
	"a=setup:actpass",
	"a=mid:0",
	"a=sctp-port:5000",
	"a=max-message-size:262144",
	"",
].join("\r\n");
const ANSWER = OFFER.replace("a=setup:actpass", "a=setup:active");
const COMMIT = { t: "commit", c: "c".repeat(43) };
const PAGE_HELLO = { t: "hello", fp: "page-fp", mac: "page-mac" };
const AGENT_FP = "A1:".repeat(31) + "B2";
const AGENT_HELLO = { t: "hello", fp: AGENT_FP, mac: "agent-mac", who: "Test Agent 1.0" };
const OFFER_MSG = { t: "sdp", kind: "offer", sdp: OFFER, mac: "offer-mac" };
const ANSWER_MSG = { t: "sdp", kind: "answer", sdp: ANSWER, mac: "answer-mac" };

/** Timers run by advance(ms) in due order; live() counts the pending ones; forget() drops them all (an evicted object). */
function fakeClock() {
	let now = T0;
	let seq = 0;
	const timers = new Map();
	return {
		now: () => now,
		setTimer: (fn, ms) => {
			timers.set(++seq, { at: now + ms, fn });
			return seq;
		},
		clearTimer: (h) => timers.delete(h),
		advance(ms) {
			const end = now + ms;
			for (;;) {
				let next = null;
				for (const [h, t] of timers) if (t.at <= end && (!next || t.at < next[1].at)) next = [h, t];
				if (!next) break;
				timers.delete(next[0]);
				now = next[1].at;
				next[1].fn();
			}
			now = end;
		},
		live: () => timers.size,
		forget: () => timers.clear(),
	};
}

/** A hibernatable socket's members; the attachment is kept as a copy, as the runtime keeps it. */
function fakeSock() {
	return {
		got: [],
		raw: [],
		closes: [],
		open: true,
		att: undefined,
		send(text) {
			assert.equal(typeof text, "string");
			this.raw.push(text);
			this.got.push(JSON.parse(text));
		},
		close(code) {
			this.closes.push(code);
			this.open = false;
		},
		serializeAttachment(v) {
			this.att = structuredClone(v);
		},
		deserializeAttachment() {
			return this.att === undefined ? null : structuredClone(this.att);
		},
	};
}
const ts = (sock) => sock.got.map((m) => m.t);
const last = (sock) => sock.got.at(-1);
const tail = (sock, n) => sock.got.slice(-n);

function makeLink() {
	const clock = fakeClock();
	const all = new Set();
	const opts = { sockets: () => [...all].filter((s) => s.open), now: clock.now, setTimer: clock.setTimer, clearTimer: clock.clearTimer };
	const h = {
		clock,
		opts,
		link: new Link(opts),
		connect(side, back = false, token = null) {
			const sock = fakeSock();
			all.add(sock);
			h.link.connect(sock, { side, back, token });
			return sock;
		},
		say: (sock, m) => h.link.message(sock, typeof m === "string" ? m : JSON.stringify(m)),
		/** The client went away: the runtime reports the close. */
		drop(sock) {
			sock.open = false;
			h.link.gone(sock);
		},
		/** The object woke again: its timers are gone, a new Link reads the same sockets. */
		rebuild() {
			clock.forget();
			h.link = new Link(opts);
		},
	};
	return h;
}

function opened() {
	const h = makeLink();
	const page = h.connect("page");
	return { ...h, page, pageToken: page.got[0].token };
}

function joined() {
	const h = opened();
	const agent = h.connect("agent");
	return { ...h, agent, agentToken: agent.got[0].token };
}

function hellos(h, page = h.page, agent = h.agent) {
	h.say(agent, COMMIT);
	h.say(page, PAGE_HELLO);
	h.say(agent, AGENT_HELLO);
}

function approved() {
	const h = joined();
	hellos(h);
	h.say(h.page, OFFER_MSG);
	h.say(h.agent, ANSWER_MSG);
	h.say(h.page, { t: "approve" });
	return h;
}

/** An agent the room let go: `msgs` then the end, and a 1000 close. */
function assertLetGo(sock, msgs, why) {
	assert.deepEqual(tail(sock, msgs.length + 1), [...msgs, { t: "end", why }], why);
	assert.deepEqual(sock.closes, [1000], why);
}

test("room: the page opens, the agent joins, and commit, hellos, sdp, approve and cand pass in the share's order", () => {
	assert.deepEqual([LINK_SETUP_MS, SEAT_MS, JOINS_PER_MIN, NO_ROOM, TAKEN, TOO_MANY], [600000, 60000, 6, 4404, 4409, 4429]);
	const h = opened();
	assert.deepEqual(ts(h.page), ["open"]);
	assert.deepEqual(Object.keys(h.page.got[0]).sort(), ["t", "token"]);
	assert.match(h.pageToken, TOKEN);

	const agent = h.connect("agent");
	assert.deepEqual(agent.got, [{ t: "joined", ice: ICE, token: agent.got[0].token }]);
	assert.match(agent.got[0].token, TOKEN);
	assert.notEqual(agent.got[0].token, h.pageToken);
	assert.deepEqual(last(h.page), { t: "joined", ice: ICE });

	// Each message is rebuilt from its own fields: anything else on it does not pass.
	h.say(agent, { ...COMMIT, extra: 1 });
	assert.deepEqual(last(h.page), COMMIT);
	h.say(h.page, { ...PAGE_HELLO, who: "not the page's" });
	assert.deepEqual(last(agent), PAGE_HELLO);
	h.say(agent, { ...AGENT_HELLO, extra: 1 });
	assert.deepEqual(last(h.page), AGENT_HELLO);
	h.say(h.page, OFFER_MSG);
	assert.deepEqual(last(agent), OFFER_MSG);
	h.say(agent, ANSWER_MSG);
	assert.deepEqual(last(h.page), ANSWER_MSG);
	h.say(h.page, { t: "approve" });
	assert.deepEqual(last(agent), { t: "approved" });
	h.say(h.page, { t: "cand", c: "candidate:1 page" });
	assert.deepEqual(last(agent), { t: "cand", c: "candidate:1 page" });
	h.say(agent, { t: "cand", c: "candidate:1 agent" });
	assert.deepEqual(last(h.page), { t: "cand", c: "candidate:1 agent" });

	// Pings are answered (the Worker's runtime does it there); nothing else changes.
	h.say(h.page, PING);
	assert.equal(h.page.raw.at(-1), PONG);
	h.say(agent, PING);
	assert.equal(agent.raw.at(-1), PONG);
	assert.deepEqual(ts(h.page), ["open", "joined", "commit", "hello", "sdp", "cand", "pong"]);
	assert.deepEqual(ts(agent), ["joined", "hello", "sdp", "approved", "cand", "pong"]);
	assert.deepEqual([h.page.closes, agent.closes], [[], []]);

	// A who of 256 characters passes; control characters or 257 do not (the agent is let go as broken).
	const h2 = joined();
	h2.say(h2.agent, { ...AGENT_HELLO, who: "w".repeat(256) });
	assert.deepEqual(last(h2.page), { ...AGENT_HELLO, who: "w".repeat(256) });
	for (const who of ["a\u0007b", "line\nbreak", "w".repeat(257), 42, undefined]) {
		const h3 = joined();
		h3.say(h3.agent, { ...AGENT_HELLO, who });
		assertLetGo(h3.agent, [], "broken");
		assert.deepEqual(last(h3.page), { t: "cancel", why: "broken" }, String(who));
	}
});

test("room: an agent's hello whose fingerprint the page would not read frees only that agent", () => {
	for (const fp of ["agent-fp", AGENT_FP.toLowerCase(), AGENT_FP.slice(3), AGENT_FP + ":C3", ` ${AGENT_FP}`, AGENT_FP.replace(/:/g, ""), ""]) {
		const h = joined();
		h.say(h.agent, COMMIT);
		h.say(h.page, PAGE_HELLO);
		h.say(h.agent, { ...AGENT_HELLO, fp });
		assertLetGo(h.agent, [], "broken");
		assert.deepEqual(last(h.page), { t: "cancel", why: "broken" }, fp);
		assert.equal(ts(h.page).includes("hello"), false, "nothing of it reaches the page");
		assert.deepEqual(h.page.closes, [], "the page keeps its room");
		assert.deepEqual(ts(h.connect("agent")), ["joined"], "the next agent joins");
	}
});

test("room: a candidate before approve and an SDP with an address are refused", () => {
	const withCand = OFFER + "a=candidate:1 1 udp 1 192.0.2.7 9 typ host\r\n";
	const withAddr = OFFER.replace("c=IN IP4 0.0.0.0", "c=IN IP4 203.0.113.5");

	// The page's candidate before approve does not reach the agent (and ends nothing: a page racing the agent's leave).
	const h = joined();
	hellos(h);
	h.say(h.page, { t: "cand", c: "candidate:1 page" });
	assert.equal(ts(h.agent).includes("cand"), false);
	assert.deepEqual([h.page.closes, h.agent.closes], [[], []]);

	// The agent's candidate before approve lets the agent go as broken; the page hears a cancel, and the room waits.
	h.say(h.agent, { t: "cand", c: "candidate:1 agent" });
	assertLetGo(h.agent, [], "broken");
	assert.deepEqual(last(h.page), { t: "cancel", why: "broken" });
	assert.equal(ts(h.page).includes("cand"), false);
	const next = h.connect("agent");
	assert.deepEqual(ts(next), ["joined"]);

	// An agent's answer with a candidate line or an address: let go, never passed.
	for (const sdp of [withCand, withAddr]) {
		const a = joined();
		hellos(a);
		a.say(a.page, OFFER_MSG);
		a.say(a.agent, { ...ANSWER_MSG, sdp });
		assertLetGo(a.agent, [], "broken");
		assert.equal(ts(a.page).includes("sdp"), false);
	}

	// The page's offer with an address ends the room as broken, for both; the page may open it again.
	for (const sdp of [withCand, withAddr]) {
		const p = joined();
		hellos(p);
		p.say(p.page, { ...OFFER_MSG, sdp });
		assert.equal(ts(p.agent).includes("sdp"), false);
		assertLetGo(p.agent, [], "broken");
		assert.deepEqual(last(p.page), { t: "end", why: "broken" });
		assert.deepEqual(p.page.closes, [1000]);
		assert.equal(p.clock.live(), 0);
		assert.deepEqual(ts(p.connect("page")), ["open"]);
	}

	// MSG_MAX bytes pass, one more does not.
	const m = joined();
	const exact = JSON.stringify({ ...AGENT_HELLO, mac: "" }).length;
	const mac = "m".repeat(MSG_MAX - exact);
	m.say(m.agent, COMMIT);
	m.say(m.agent, { ...AGENT_HELLO, mac });
	assert.deepEqual(last(m.page), { ...AGENT_HELLO, mac });
	const big = joined();
	big.say(big.agent, { ...AGENT_HELLO, mac: mac + "m" });
	assertLetGo(big.agent, [], "broken");
	// So do text that is not a JSON object, binary data and an unknown type.
	for (const bad of ["{", "[]", "null", "42", new ArrayBuffer(4), JSON.stringify({ t: "progress", n: 1 })]) {
		const b = joined();
		b.link.message(b.agent, bad);
		assertLetGo(b.agent, [], "broken");
	}
	// Messages of the other side's role: the agent's approve, refuse or free; the page's commit or answer.
	for (const msg of [{ t: "approve" }, { t: "refuse", why: "x" }, { t: "free" }, { t: "sdp", kind: "offer", sdp: OFFER, mac: "m" }]) {
		const b = joined();
		hellos(b);
		b.say(b.agent, msg);
		assertLetGo(b.agent, [], "broken");
		assert.equal(ts(b.page).includes("approved"), false);
	}
	for (const msg of [COMMIT, ANSWER_MSG]) {
		const b = joined();
		b.say(b.page, msg);
		assert.deepEqual(last(b.page), { t: "end", why: "broken" });
	}
});

test("room: an agent's join before the page opened is closed 4404", () => {
	const h = makeLink();
	const early = h.connect("agent");
	assert.deepEqual([early.got, early.closes], [[], [NO_ROOM]]);
	const back = h.connect("agent", true, "Ab-_0123456789abcdefgh");
	assert.deepEqual([back.got, back.closes], [[], [NO_ROOM]]);
	// A page coming back to a room that is not there (after a deploy) is 4404 too, and opens it again under the same id.
	const pageBack = h.connect("page", true, "Ab-_0123456789abcdefgh");
	assert.deepEqual([pageBack.got, pageBack.closes], [[], [NO_ROOM]]);
	assert.equal(h.clock.live(), 0);
	const page = h.connect("page");
	assert.deepEqual(ts(page), ["open"]);
	const agent = h.connect("agent");
	assert.deepEqual(ts(agent), ["joined"]);
	assert.deepEqual(last(page), { t: "joined", ice: ICE });
	// A bad side is closed 4400.
	const odd = h.connect("send");
	assert.deepEqual(odd.closes, [4400]);
});

test("room: a second agent's join is closed 4409 and the first agent's messages still pass", () => {
	const h = joined();
	const second = h.connect("agent");
	assert.deepEqual([second.got, second.closes], [[], [TAKEN]]);
	assert.deepEqual(ts(h.page), ["open", "joined"]);
	// A second page while the page seat is held: 4409.
	const page2 = h.connect("page");
	assert.deepEqual([page2.got, page2.closes], [[], [TAKEN]]);
	hellos(h);
	h.say(h.page, OFFER_MSG);
	h.say(h.agent, ANSWER_MSG);
	h.say(h.page, { t: "approve" });
	const third = h.connect("agent");
	assert.deepEqual(third.closes, [TAKEN]);
	h.say(h.agent, { t: "cand", c: "candidate:1 agent" });
	assert.deepEqual(last(h.page), { t: "cand", c: "candidate:1 agent" });
	h.say(h.page, { t: "cand", c: "candidate:1 page" });
	assert.deepEqual(last(h.agent), { t: "cand", c: "candidate:1 page" });
	// A refused socket's late close changes nothing.
	h.link.gone(second);
	h.link.gone(third);
	assert.equal(ts(h.page).includes("gone"), false);
	assert.deepEqual([h.page.closes, h.agent.closes], [[], []]);
});

test("room: the seventh join in a minute is closed 4429", () => {
	const h = opened();
	const leave = [
		(a) => h.say(a, { t: "bye", why: "done" }),
		(a) => h.say(h.page, { t: "refuse", why: "no" }),
		(a) => h.say(h.page, { t: "free" }),
		(a) => h.say(a, { t: "cancel", why: "no-path" }),
	];
	const first = h.connect("agent");
	assert.deepEqual(ts(first), ["joined"]);
	// Joins closed 4409 while the seat is held do not count.
	for (let i = 0; i < 10; i++) assert.deepEqual(h.connect("agent").closes, [TAKEN]);
	leave[0](first);
	for (let i = 1; i < JOINS_PER_MIN; i++) {
		h.clock.advance(1000);
		const a = h.connect("agent");
		assert.deepEqual(ts(a), ["joined"], `join ${i + 1}`);
		leave[i % leave.length](a);
		assert.deepEqual(a.closes, [1000]);
	}
	const seventh = h.connect("agent");
	assert.deepEqual([seventh.got, seventh.closes], [[], [TOO_MANY]]);
	assert.deepEqual(h.connect("agent").closes, [TOO_MANY]);
	// The page heard each of the six joins and nothing of the refused ones.
	assert.equal(ts(h.page).filter((t) => t === "joined").length, JOINS_PER_MIN);
	// A minute after the first join, one more passes.
	h.clock.advance(MIN - 5000 - 1);
	assert.deepEqual(h.connect("agent").closes, [TOO_MANY]);
	h.clock.advance(1);
	assert.deepEqual(ts(h.connect("agent")), ["joined"]);
});

test("room: joins closed 4404 do not count toward the six", () => {
	const h = makeLink();
	// An opener retrying every 5 s while its tab is not up yet.
	for (let i = 0; i < 12; i++) {
		assert.deepEqual(h.connect("agent").closes, [NO_ROOM], `try ${i}`);
		h.clock.advance(4000);
	}
	const page = h.connect("page");
	for (let i = 0; i < JOINS_PER_MIN; i++) {
		const a = h.connect("agent");
		assert.deepEqual(ts(a), ["joined"], `join ${i + 1}`);
		h.say(a, { t: "bye", why: "done" });
	}
	assert.deepEqual(h.connect("agent").closes, [TOO_MANY]);
	assert.deepEqual(ts(page).filter((t) => t === "joined").length, JOINS_PER_MIN);
});

test("room: refuse and free close the agent's socket and the room waits for the next agent; the page's bye ends the room", () => {
	const h = joined();
	hellos(h);
	h.say(h.page, OFFER_MSG);
	h.say(h.agent, ANSWER_MSG);
	const pageSeen = h.page.got.length;
	h.say(h.page, { t: "refuse", why: "x".repeat(400) });
	assertLetGo(h.agent, [{ t: "refuse", why: "x".repeat(300) }], "refused");
	assert.equal(h.page.got.length, pageSeen);
	// The runtime's close of the let-go socket comes later and is not a `gone`.
	h.link.gone(h.agent);
	assert.equal(h.page.got.length, pageSeen);
	assert.equal(h.clock.live(), 0);
	// A page message about the agent that left is dropped, not a fault.
	h.say(h.page, { t: "approve" });
	h.say(h.page, { t: "free" });
	h.say(h.page, { t: "refuse", why: "late" });
	h.say(h.page, { t: "cancel", why: "no-path" });
	h.say(h.page, { t: "cand", c: "candidate:1 page" });
	assert.deepEqual(h.page.closes, []);

	// free: after approve, the agent seat is free again and the next agent joins.
	const a2 = h.connect("agent");
	assert.deepEqual(ts(a2), ["joined"]);
	hellos(h, h.page, a2);
	h.say(h.page, { t: "approve" });
	h.say(h.page, { t: "free" });
	assertLetGo(a2, [{ t: "approved" }], "freed");
	assert.equal(h.clock.live(), 0);

	// cancel from either side: relayed, and the seat is free.
	const a3 = h.connect("agent");
	h.say(h.page, { t: "cancel", why: "unverified" });
	assertLetGo(a3, [{ t: "cancel", why: "unverified" }], "cancelled");
	const a4 = h.connect("agent");
	h.say(a4, { t: "cancel", why: "not-a-why" });
	assertLetGo(a4, [], "cancelled");
	assert.deepEqual(last(h.page), { t: "cancel" });

	// The agent's bye: the page hears it, the seat is free.
	const a5 = h.connect("agent");
	h.say(a5, { t: "bye", why: "w".repeat(80) });
	assertLetGo(a5, [], "bye");
	assert.deepEqual(last(h.page), { t: "bye", why: "w".repeat(64) });
	assert.deepEqual(h.page.closes, []);

	// The page's bye ends the room: the agent hears it, both sockets close, nothing is left.
	const a6 = h.connect("agent");
	hellos(h, h.page, a6);
	h.say(h.page, { t: "approve" });
	h.say(h.page, { t: "bye", why: "ended" });
	assertLetGo(a6, [{ t: "bye", why: "ended" }], "bye");
	assert.deepEqual(last(h.page), { t: "end", why: "bye" });
	assert.deepEqual(h.page.closes, [1000]);
	assert.equal(h.clock.live(), 0);
	assert.deepEqual(h.connect("agent").closes, [NO_ROOM]);
	assert.deepEqual(h.connect("page", true, h.pageToken).closes, [NO_ROOM]);
	assert.deepEqual(ts(h.connect("page")), ["open"]);

	// An agent's bye or a page's bye without a why text is a bad message.
	const b = joined();
	b.say(b.agent, { t: "bye" });
	assertLetGo(b.agent, [], "broken");
	b.say(b.page, { t: "bye", why: 7 });
	assert.deepEqual(last(b.page), { t: "end", why: "broken" });
});

test("room: an agent not approved in 10 minutes is dropped and the page hears cancel expired", () => {
	const h = joined();
	hellos(h);
	h.clock.advance(LINK_SETUP_MS - 1);
	assert.deepEqual(h.agent.closes, []);
	h.clock.advance(1);
	assertLetGo(h.agent, [{ t: "refuse", why: "expired" }], "expired");
	assert.deepEqual(last(h.page), { t: "cancel", why: "expired" });
	assert.deepEqual(h.page.closes, []);
	// The room waits for the next agent with no timer.
	assert.equal(h.clock.live(), 0);
	const next = h.connect("agent");
	assert.deepEqual(ts(next), ["joined"]);
	// An approve stops the clock.
	hellos(h, h.page, next);
	h.clock.advance(LINK_SETUP_MS - 1);
	h.say(h.page, { t: "approve" });
	assert.equal(h.clock.live(), 0);
	h.clock.advance(LINK_SETUP_MS);
	assert.deepEqual(next.closes, []);

	// An agent whose socket is down when its setup runs out gets the refuse on its back=1 within SEAT_MS.
	const d = joined();
	d.clock.advance(LINK_SETUP_MS - 30000);
	d.drop(d.agent);
	d.clock.advance(30000);
	assert.deepEqual(tail(d.page, 2), [{ t: "gone" }, { t: "cancel", why: "expired" }]);
	const late = d.connect("agent", true, d.agentToken);
	assertLetGo(late, [{ t: "refuse", why: "expired" }], "expired");
	assert.deepEqual(d.connect("agent", true, d.agentToken).closes, [NO_ROOM]);
});

test("room: after approve no timer runs: 11 minutes and 4 hours later messages still pass", () => {
	const h = approved();
	assert.equal(h.clock.live(), 0);
	h.clock.advance(11 * MIN);
	h.say(h.page, { t: "cand", c: "candidate:1 page" });
	assert.deepEqual(last(h.agent), { t: "cand", c: "candidate:1 page" });
	h.clock.advance(4 * 60 * MIN);
	h.say(h.agent, { t: "cand", c: "candidate:1 agent" });
	assert.deepEqual(last(h.page), { t: "cand", c: "candidate:1 agent" });
	// A new offer and answer (a lost data channel's resume) pass too.
	h.say(h.page, OFFER_MSG);
	assert.deepEqual(last(h.agent), OFFER_MSG);
	h.say(h.agent, ANSWER_MSG);
	assert.deepEqual(last(h.page), ANSWER_MSG);
	assert.deepEqual([h.page.closes, h.agent.closes], [[], []]);
	assert.equal(h.clock.live(), 0);
	// Hellos, commit and approve belong to the setup: the agent's is a bad message after it, the page's is dropped.
	h.say(h.page, PAGE_HELLO);
	h.say(h.page, { t: "approve" });
	assert.deepEqual(h.page.closes, []);
	assert.equal(ts(h.agent).filter((t) => t === "approved").length, 1);
	h.say(h.agent, COMMIT);
	assertLetGo(h.agent, [], "broken");
});

test("room: a gone side keeps its seat 60 s; back=1 with its token returns, another token is closed", () => {
	const h = joined();
	h.say(h.agent, COMMIT);
	h.drop(h.agent);
	assert.deepEqual(last(h.page), { t: "gone" });
	// Control messages for a gone side wait; others are dropped.
	h.say(h.page, PAGE_HELLO);
	h.clock.advance(SEAT_MS - 1);
	assert.deepEqual(h.connect("agent", true, "Ab-_0123456789abcdefgh").closes, [TAKEN]);
	assert.deepEqual(h.connect("agent").closes, [TAKEN]);
	const back = h.connect("agent", true, h.agentToken);
	assert.deepEqual(back.got, [{ t: "rejoined", ice: ICE }, PAGE_HELLO]);
	assert.deepEqual(last(h.page), { t: "back" });
	h.say(back, AGENT_HELLO);
	assert.deepEqual(last(h.page), AGENT_HELLO);
	h.say(h.page, OFFER_MSG);
	h.say(back, ANSWER_MSG);
	h.say(h.page, { t: "approve" });
	assert.deepEqual(last(back), { t: "approved" });

	// The page goes: the agent hears it, its messages for the page wait, and the page's back=1 gets them.
	h.drop(h.page);
	assert.deepEqual(last(back), { t: "gone" });
	h.say(back, { t: "cand", c: "candidate:1 agent" });
	h.say(back, { t: "cancel", why: "stalled" });
	assertLetGo(back, [], "cancelled");
	const a2 = h.connect("agent");
	assert.deepEqual(ts(a2), ["joined"]);
	h.say(a2, COMMIT);
	assert.deepEqual(h.connect("page", true, "Ab-_0123456789abcdefgh").closes, [TAKEN]);
	assert.deepEqual(h.connect("page").closes, [TAKEN]);
	h.clock.advance(SEAT_MS - 1);
	const page = h.connect("page", true, h.pageToken);
	assert.deepEqual(page.got, [{ t: "rejoined", ice: ICE }, { t: "cancel", why: "stalled" }, { t: "joined", ice: ICE }, COMMIT]);
	assert.deepEqual(last(a2), { t: "back" });

	// A socket the room still holds is replaced by its side's back=1.
	const again = h.connect("page", true, h.pageToken);
	assert.deepEqual(page.closes, [4000]);
	assert.deepEqual(ts(again), ["rejoined"]);
	h.link.gone(page);
	assert.equal(ts(a2).filter((t) => t === "gone").length, 0);

	// 60 s away: the agent's seat is free again (its back=1 is 4404), the page's ends the room.
	h.drop(a2);
	h.clock.advance(SEAT_MS);
	assert.deepEqual(h.connect("agent", true, a2.got[0].token).closes, [NO_ROOM]);
	assert.deepEqual(again.closes, []);
	const a3 = h.connect("agent");
	assert.deepEqual(ts(a3), ["joined"]);
	h.drop(again);
	h.clock.advance(SEAT_MS - 1);
	assert.deepEqual(a3.closes, []);
	h.clock.advance(1);
	assertLetGo(a3, [{ t: "gone" }], "gone");
	assert.equal(h.clock.live(), 0);
	assert.deepEqual(h.connect("page", true, h.pageToken).closes, [NO_ROOM]);
	assert.deepEqual(ts(h.connect("page")), ["open"]);

	// The page freeing an agent whose socket is down: the seat is free at once, its back=1 within SEAT_MS gets the end.
	const f = approved();
	f.drop(f.agent);
	f.say(f.page, { t: "free" });
	assert.deepEqual(ts(f.connect("agent")).at(-1), "joined");
	const late = f.connect("agent", true, f.agentToken);
	assertLetGo(late, [], "freed");
	assert.deepEqual(f.connect("agent", true, f.agentToken).closes, [TAKEN]);
	f.clock.advance(SEAT_MS);
	assert.equal(f.clock.live(), 1); // the new agent's setup
});

test("room: the other side hears gone at once when a socket closes", () => {
	for (const stage of [joined, approved]) {
		const h = stage();
		h.drop(h.agent);
		assert.deepEqual(last(h.page), { t: "gone" }, stage.name);
		const back = h.connect("agent", true, h.agentToken);
		assert.equal(back.got[0].t, "rejoined");
		h.drop(h.page);
		assert.deepEqual(last(back), { t: "gone" }, stage.name);
		// Its back=1 hears that the other side is still away.
		const page = h.connect("page", true, h.pageToken);
		assert.deepEqual(last(back), { t: "back" });
		h.drop(back);
		assert.deepEqual(last(page), { t: "gone" });
		const back2 = h.connect("agent", true, h.agentToken);
		assert.equal(back2.got[0].t, "rejoined");
		h.drop(page);
		const page2 = h.connect("page", true, h.pageToken);
		h.drop(back2);
		assert.deepEqual(last(page2), { t: "gone" });
		h.drop(page2);
		const page3 = h.connect("page", true, h.pageToken);
		assert.deepEqual(page3.got, [{ t: "rejoined", ice: ICE }, { t: "gone" }], "a page back while the agent is away hears it");
	}
	// A page alone: its close tells nobody, and its seat waits SEAT_MS.
	const p = opened();
	p.drop(p.page);
	assert.equal(p.clock.live(), 1);
	assert.deepEqual(ts(p.connect("page", true, p.pageToken)), ["rejoined"]);
	assert.equal(p.clock.live(), 0);
});

test("room: a Link built again over the same sockets knows its phase and both seats", () => {
	// Approved: rebuilt, candidates pass, both seats are held, both tokens come back.
	const h = approved();
	h.rebuild();
	h.say(h.page, { t: "cand", c: "candidate:1 page" });
	assert.deepEqual(last(h.agent), { t: "cand", c: "candidate:1 page" });
	h.say(h.agent, { t: "cand", c: "candidate:1 agent" });
	assert.deepEqual(last(h.page), { t: "cand", c: "candidate:1 agent" });
	assert.deepEqual(h.connect("page").closes, [TAKEN]);
	assert.deepEqual(h.connect("agent").closes, [TAKEN]);
	assert.equal(h.clock.live(), 0);
	h.rebuild();
	const back = h.connect("agent", true, h.agentToken);
	assert.deepEqual(ts(back), ["rejoined"]);
	assert.deepEqual(h.agent.closes, [4000]);
	h.rebuild();
	h.link.gone(h.agent);
	assert.equal(ts(h.page).filter((t) => t === "gone").length, 0, "the replaced socket stays replaced");
	h.say(back, { t: "bye", why: "done" });
	assert.deepEqual(last(h.page), { t: "bye", why: "done" });

	// Each attachment is small and holds no message text.
	const sizes = [h.page, back].map((s) => (s.att === undefined ? 0 : JSON.stringify(s.att).length));
	assert.ok(sizes.every((n) => n < 2048), String(sizes));
	assert.equal(JSON.stringify(h.page.att).includes("page-fp"), false);

	// Joined: the hellos and the setup's start come back with it.
	const j = joined();
	hellos(j);
	j.clock.advance(5 * MIN);
	j.rebuild();
	assert.deepEqual(j.connect("agent").closes, [TAKEN]);
	j.say(j.agent, AGENT_HELLO);
	assertLetGo(j.agent, [], "broken");
	const j2 = joined();
	hellos(j2);
	j2.clock.advance(5 * MIN);
	j2.rebuild();
	j2.clock.advance(5 * MIN);
	assertLetGo(j2.agent, [{ t: "refuse", why: "expired" }], "expired");
	const j3 = joined();
	hellos(j3);
	j3.rebuild();
	j3.say(j3.page, { t: "approve" });
	assert.deepEqual(last(j3.agent), { t: "approved" });

	// Open: the recent joins come back, so the six still hold.
	const o = opened();
	for (let i = 0; i < 3; i++) o.say(o.connect("agent"), { t: "bye", why: "done" });
	o.rebuild();
	for (let i = 0; i < 3; i++) {
		const a = o.connect("agent");
		assert.deepEqual(ts(a), ["joined"]);
		o.say(a, { t: "bye", why: "done" });
	}
	assert.deepEqual(o.connect("agent").closes, [TOO_MANY]);

	// A seat whose socket is not among them is away: the other side hears it and the seat waits SEAT_MS.
	const w = approved();
	w.agent.open = false;
	w.rebuild();
	assert.deepEqual(last(w.page), { t: "gone" });
	assert.equal(w.clock.live(), 1);
	assert.deepEqual(ts(w.connect("agent", true, w.agentToken)), ["rejoined"]);

	// No socket with an attachment: no room.
	const n = makeLink();
	n.rebuild();
	assert.deepEqual(n.connect("agent").closes, [NO_ROOM]);
});

// --- LinkRoom on a fake runtime ---

/** One end of a WebSocketPair: the server side records frames, closes and its attachment. */
function fakeWs() {
	return {
		frames: [],
		closes: [],
		accepted: null,
		att: null,
		accept() {
			this.accepted = "plain";
		},
		send(text) {
			this.frames.push(JSON.parse(text));
		},
		close(code) {
			this.closes.push(code);
		},
		serializeAttachment(v) {
			this.att = structuredClone(v);
		},
		deserializeAttachment() {
			return structuredClone(this.att);
		},
	};
}

/** Workers' globals for one test: WebSocketPair, WebSocketRequestResponsePair, a Response that takes 101, and timers
 * that are recorded but never fire (the room's run on minutes). */
async function withRuntime(fn) {
	const names = ["WebSocketPair", "WebSocketRequestResponsePair", "Response", "setTimeout", "clearTimeout"];
	const saved = Object.fromEntries(names.map((n) => [n, globalThis[n]]));
	const pairs = [];
	const timers = new Map();
	let seq = 0;
	globalThis.setTimeout = (fn, ms) => {
		timers.set(++seq, ms);
		return seq;
	};
	globalThis.clearTimeout = (h) => timers.delete(h);
	globalThis.WebSocketPair = function () {
		const pair = { 0: { client: true }, 1: fakeWs() };
		pairs.push(pair);
		return pair;
	};
	globalThis.WebSocketRequestResponsePair = class {
		constructor(request, response) {
			Object.assign(this, { request, response });
		}
	};
	globalThis.Response = class {
		constructor(body, init = {}) {
			Object.assign(this, { body, status: init.status ?? 200, webSocket: init.webSocket ?? null });
		}
	};
	try {
		await fn(pairs, timers);
	} finally {
		for (const n of names) globalThis[n] = saved[n];
	}
}

test("room: a whole link runs with a ctx whose storage throws", async () => {
	await withRuntime(async (pairs, timers) => {
		let touched = 0;
		const accepted = [];
		const ctx = {
			auto: null,
			get storage() {
				touched++;
				throw new Error("no storage in a link's room");
			},
			setWebSocketAutoResponse(pair) {
				this.auto = pair;
			},
			acceptWebSocket(ws) {
				ws.accepted = "hibernatable";
				accepted.push(ws);
			},
			getWebSockets: () => accepted.filter((ws) => ws.closes.length === 0),
		};
		let room = new LinkRoom(ctx, {});
		assert.deepEqual([ctx.auto.request, ctx.auto.response], [PING, PONG]);
		const open = async (query, headers = { upgrade: "websocket" }) => {
			const res = await room.fetch(new Request(`https://wasmdroid.test/link/${ROOM}?${query}`, { headers }));
			return { res, ws: res.status === 101 ? pairs.at(-1)[1] : null };
		};
		const say = (ws, m) => room.webSocketMessage(ws, JSON.stringify(m));

		const bad = await room.fetch(new Request(`https://wasmdroid.test/link/${ROOM.slice(1)}?side=page`, { headers: { upgrade: "websocket" } }));
		assert.equal(bad.status, 404);
		assert.equal((await open("side=page", {})).res.status, 426);

		const { res, ws: page } = await open("side=page");
		assert.equal(res.status, 101);
		assert.deepEqual(res.webSocket, { client: true });
		assert.equal(page.accepted, "hibernatable");
		assert.deepEqual(page.frames.map((f) => f.t), ["open"]);
		assert.equal(page.att.side, "page");

		// A refused connect is a plain socket that closes at once.
		const before = accepted.length;
		const { res: res2, ws: page2 } = await open("side=page");
		assert.equal(res2.status, 101);
		assert.deepEqual([page2.accepted, page2.frames, page2.closes], ["plain", [], [TAKEN]]);
		assert.equal(accepted.length, before);

		assert.equal(timers.size, 0);
		const { ws: agent } = await open("side=agent");
		assert.deepEqual([...timers.values()], [LINK_SETUP_MS]);
		const agentToken = agent.frames[0].token;
		assert.deepEqual(agent.frames, [{ t: "joined", ice: ICE, token: agentToken }]);
		say(agent, COMMIT);
		say(page, PAGE_HELLO);
		say(agent, AGENT_HELLO);
		say(page, OFFER_MSG);
		say(agent, ANSWER_MSG);
		// The object sleeps and wakes: a new LinkRoom over the same sockets goes on.
		room = new LinkRoom(ctx, {});
		say(page, { t: "approve" });
		say(page, { t: "cand", c: "candidate:1 page" });
		say(agent, { t: "cand", c: "candidate:1 agent" });
		assert.deepEqual(agent.frames.map((f) => f.t), ["joined", "hello", "sdp", "approved", "cand"]);
		assert.deepEqual(page.frames.map((f) => f.t), ["open", "joined", "commit", "hello", "sdp", "cand"]);

		// The agent's socket closes: the page hears it at once; its back=1 returns.
		room.webSocketClose(agent);
		assert.deepEqual(agent.closes, [1000]);
		assert.deepEqual(page.frames.at(-1), { t: "gone" });
		const { ws: back } = await open(`side=agent&back=1&token=${agentToken}`);
		assert.deepEqual(back.frames, [{ t: "rejoined", ice: ICE }]);
		assert.deepEqual(page.frames.at(-1), { t: "back" });
		room = new LinkRoom(ctx, {});
		say(page, { t: "bye", why: "ended" });
		assert.deepEqual(back.frames.slice(-2), [{ t: "bye", why: "ended" }, { t: "end", why: "bye" }]);
		assert.deepEqual(page.frames.at(-1), { t: "end", why: "bye" });
		assert.deepEqual([page.closes, back.closes], [[1000], [1000]]);
		// A message on a socket that holds no seat closes it 4404, and a join finds no room.
		room.webSocketMessage(agent, PING);
		assert.deepEqual(agent.closes, [1000, NO_ROOM]);
		const { ws: late } = await open("side=agent");
		assert.deepEqual([late.accepted, late.closes], ["plain", [NO_ROOM]]);
		assert.equal(touched, 0);
	});
});
