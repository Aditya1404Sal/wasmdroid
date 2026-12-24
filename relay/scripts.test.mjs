// SPDX-License-Identifier: MIT
// Copyright (C) 2026 Aditya Salunkhe
// The relay scripts (relay.sh for macOS and Linux, relay.ps1 for Windows; the site serves them at /relay.sh and
// /relay.ps1, the programs under /relay/): both pin the same programs, the pins are a build's SHA256SUMS, what the
// program prints is the page's RELAY_SCRIPT_SAYS, the commands are the page's, and relay.sh runs a program only after
// its SHA-256 matched. No dependencies.
//
//   UNKERNEL_DIR=<unkernel tree> RELAY_BIN_DIR=<relay/build.sh OUT> node --test relay/scripts.test.mjs
//
// UNKERNEL_DIR (default: the unkernel submodule) holds the page's words (web/src/wasmdroid-text.ts) and the AI link's
// test fixtures (web/test), which relay/testdata copies byte for byte; without it those checks are skipped. RELAY_BIN_DIR, a build, adds the checks against its files and runs this computer's program.
// pwsh, where there is one, runs the .ps1 scripts; RELAY_NEED_PWSH=1 (CI) makes a missing pwsh a failure.
import { test } from "node:test";
import assert from "node:assert/strict";
import { spawn, spawnSync } from "node:child_process";
import { createHash } from "node:crypto";
import { chmodSync, cpSync, existsSync, mkdirSync, mkdtempSync, readFileSync, readdirSync, readlinkSync, rmSync, symlinkSync, writeFileSync } from "node:fs";
import { createServer as createHttpServer } from "node:http";
import { createServer } from "node:net";
import { tmpdir } from "node:os";
import path from "node:path";

const HERE = path.dirname(new URL(import.meta.url).pathname);
const REPO = path.dirname(HERE);
const read = (f) => readFileSync(path.join(HERE, f), "utf8");
const SH = read("relay.sh"), PS1 = read("relay.ps1"), MAIN = read("main.go"), AGENT_SH = read("agent.sh"), AGENT_PS1 = read("agent.ps1");
const TEXT = path.resolve(REPO, process.env.UNKERNEL_DIR || "unkernel", "web/src/wasmdroid-text.ts");
const PAGE = existsSync(TEXT) ? readFileSync(TEXT, "utf8") : null;
const WEB_TEST = path.resolve(REPO, process.env.UNKERNEL_DIR || "unkernel", "web/test");
const FIXTURES = ["agent-wire.json", "agent-link-vector.json"];
const BIN = process.env.RELAY_BIN_DIR ? path.resolve(process.env.RELAY_BIN_DIR) : null;
const NAMES = ["darwin-amd64", "darwin-arm64", "linux-amd64", "linux-arm64", "windows-amd64.exe", "windows-arm64.exe"].map((n) => `wasmdroid-relay-${n}`);
const RUN_SH = "curl -fsSL https://wasmdroid.dev/relay.sh | sh";
const RUN_PS1 = "irm https://wasmdroid.dev/relay.ps1 | iex";
const sha256 = (f) => createHash("sha256").update(readFileSync(f)).digest("hex");

/** The one value of `re`'s first group in `text`. */
function one(text, re, what) {
	const all = [...text.matchAll(new RegExp(re.source, `g${re.flags}`))];
	assert.equal(all.length, 1, `${what}: ${all.length} matches of ${re}`);
	return all[0][1];
}

/** The pinned lines: relay.sh's SUMS='...', relay.ps1's $Sums = @'...'@ (a here-string as written). */
const shSums = () => one(SH, /^SUMS='\n([^']*?)\n'$/m, "SUMS");
const ps1Sums = () => one(PS1.replace(/\r\n/g, "\n"), /^\t\$Sums = @'\n([^]*?)\n'@$/m, "$Sums");
/** main.go's string constant `name`. */
const goConst = (name) => JSON.parse(one(MAIN, new RegExp(`^\\t${name}\\s+= ("(?:[^"\\\\]|\\\\.)*")$`, "m"), name));
const goInt = (name) => Number(one(MAIN, new RegExp(`^\\t${name}\\s+= (\\d+)$`, "m"), name));

/** The page's RELAY_SCRIPT_SAYS, RELAY_LOCAL and relayCommand(os, host), read from its text file. */
function pageWords() {
	const local = one(PAGE, /^export const RELAY_LOCAL = `([^`]*)`;$/m, "RELAY_LOCAL").replaceAll("${RELAY_PORT}", one(PAGE, /^export const RELAY_PORT = (\d+);$/m, "RELAY_PORT"));
	const arr = one(PAGE, /^export const RELAY_SCRIPT_SAYS: readonly string\[\] = \[\n([^]*?)\n\];$/m, "RELAY_SCRIPT_SAYS");
	const says = [...arr.matchAll(/^\t(?:"([^"\\]*)"|`([^`\\]*)`),$/gm)].map((m) => m[1] ?? m[2].replaceAll("${RELAY_LOCAL}", local));
	assert.equal(says.length, arr.split("\n").length, "every line a plain string or a template with RELAY_LOCAL only");
	const cmd = one(PAGE, /^export const relayCommand = \(os: RelayOs, host: string\): string =>\n\t(.*);$/m, "relayCommand");
	const [, win, unix] = /^os === "windows" \? `([^`]*)` : `([^`]*)`$/.exec(cmd) ?? assert.fail(`relayCommand: ${cmd}`);
	return { local, says, command: (os, host) => (os === "windows" ? win : unix).replaceAll("${host}", host) };
}

/** A free port on 127.0.0.1. */
const freePort = () => new Promise((ok) => { const s = createServer().listen(0, "127.0.0.1", () => { const p = s.address().port; s.close(() => ok(p)); }); });

/** This computer's program in a build, if it has one. */
function hostProgram() {
	const os = { darwin: "darwin", linux: "linux" }[process.platform], arch = { arm64: "arm64", x64: "amd64" }[process.arch];
	return BIN && os && arch && existsSync(path.join(BIN, `wasmdroid-relay-${os}-${arch}`)) ? `wasmdroid-relay-${os}-${arch}` : null;
}

/** Runs `cmd args`, waits for `lines` lines of stdout, sends SIGINT; resolves with its whole output and exit code. */
function runUntil(cmd, args, env, lines) {
	return new Promise((ok, no) => {
		const p = spawn(cmd, args, { env, stdio: ["ignore", "pipe", "pipe"] });
		let out = "", err = "", sent = false;
		const timer = setTimeout(() => { p.kill("SIGKILL"); no(new Error(`no ${lines} lines in 20 s: ${JSON.stringify(out)} ${err}`)); }, 20000);
		p.stdout.on("data", (d) => {
			out += d;
			if (!sent && out.split("\n").length > lines) { sent = true; p.kill("SIGINT"); }
		});
		p.stderr.on("data", (d) => { err += d; });
		p.on("close", (code, signal) => { clearTimeout(timer); ok({ out, err, code: code ?? signal }); });
	});
}

test("both scripts pin the same six programs, each with a SHA-256", () => {
	const sums = shSums();
	assert.equal(ps1Sums(), sums);
	const lines = sums.split("\n").map((l) => /^([0-9a-f]{64}) {2}(\S+)$/.exec(l) ?? assert.fail(`not a SHA256SUMS line: ${l}`));
	assert.deepEqual(lines.map((m) => m[2]), NAMES);
});

test("the pins are the build's SHA256SUMS, and each program has its SHA-256", { skip: !BIN && "no RELAY_BIN_DIR" }, () => {
	const sums = readFileSync(path.join(BIN, "SHA256SUMS"), "utf8");
	assert.equal(`${shSums()}\n`, sums);
	for (const l of sums.trim().split("\n")) {
		const [sum, name] = l.split("  ");
		assert.equal(sha256(path.join(BIN, name)), sum, name);
	}
	assert.deepEqual(readdirSync(BIN).sort(), [...NAMES, "SHA256SUMS"].sort());
});

test("each script fetches its system's programs from the site's /relay/, over HTTPS only", () => {
	assert.equal(one(SH, /^FROM=(\S+)$/m, "FROM"), "https://wasmdroid.dev/relay");
	assert.equal(one(PS1, /^\t\$From = '([^']*)'$/m, "$From"), "https://wasmdroid.dev/relay");
	const sh = Object.fromEntries([...SH.matchAll(/^\t([A-Za-z]+\/[a-z0-9_]+(?: \| [A-Za-z]+\/[a-z0-9_]+)*)\) name=(\S+) ;;$/gm)].map((m) => [m[1], m[2]]));
	assert.deepEqual(sh, {
		"Darwin/arm64": "wasmdroid-relay-darwin-arm64", "Darwin/x86_64": "wasmdroid-relay-darwin-amd64",
		"Linux/x86_64": "wasmdroid-relay-linux-amd64", "Linux/aarch64 | Linux/arm64": "wasmdroid-relay-linux-arm64",
	});
	const ps1 = Object.fromEntries([...PS1.matchAll(/^\t\t'([A-Z0-9]+)' \{ '(\S+)' \}$/gm)].map((m) => [m[1], m[2]]));
	assert.deepEqual(ps1, { AMD64: "wasmdroid-relay-windows-amd64.exe", ARM64: "wasmdroid-relay-windows-arm64.exe" });
	assert.match(SH, /curl -fsSL --proto '=https' -o "\$relay\.part" "\$FROM\/\$name"/);
	assert.match(PS1, /Invoke-WebRequest -Uri "\$From\/\$Name" -OutFile \$Part /);
	// The program runs from its folder only after its SHA-256 matched (checked, or fetched and checked).
	assert.match(SH, /\n\tif \[ "\$\(sha256 "\$relay"\)" != "\$sum" \]; then\n[^]*?\n\tfi\n[^]*?\n\texec "\$relay" -port "\$PORT" -origin "\$ORIGIN" \$\{open:\+"\$open"\} <\/dev\/null\n\}\n\nmain "\$@"\n$/);
	assert.match(PS1, /\n\tif \(\(Get-Sha256 \$Relay\) -ne \$Sum\) \{\n[^]*?\n\t\}\n\n[^]*?Start-Process -FilePath \$Relay -ArgumentList \$RelayArgs /);
	assert.match(PS1, /Get-FileHash -LiteralPath \$File -Algorithm SHA256/);
	assert.match(SH, /shasum -a 256 <"\$1"/);
	assert.match(SH, /sha256sum <"\$1"/);
});

test("the scripts' defaults are the program's: port 6001, the page's origin", () => {
	assert.equal(goInt("defaultPort"), 6001);
	assert.equal(goConst("defaultOrigin"), "https://wasmdroid.dev");
	assert.equal(one(SH, /^PORT=\$\{WASMDROID_RELAY_PORT:-(\d+)\}$/m, "PORT"), "6001");
	assert.equal(one(SH, /^ORIGIN=\$\{WASMDROID_RELAY_ORIGIN:-(\S+)\}$/m, "ORIGIN"), "https://wasmdroid.dev");
	assert.equal(one(PS1, /^\t\$Port = if \(\$env:WASMDROID_RELAY_PORT\) \{ \$env:WASMDROID_RELAY_PORT \} else \{ '(\d+)' \}$/m, "$Port"), "6001");
	assert.equal(one(PS1, /^\t\$Origin = if \(\$env:WASMDROID_RELAY_ORIGIN\) \{ \$env:WASMDROID_RELAY_ORIGIN \} else \{ '(\S+)' \}$/m, "$Origin"), "https://wasmdroid.dev");
});

test("what the program prints once it listens is the page's RELAY_SCRIPT_SAYS, at RELAY_LOCAL", { skip: !PAGE && `no ${TEXT} (set UNKERNEL_DIR)` }, () => {
	const { local, says } = pageWords();
	const port = goInt("defaultPort"), origin = goConst("defaultOrigin");
	const link = goConst("sayLink").replace("%s", origin).replace("%d", String(port));
	assert.deepEqual([goConst("sayRuns"), link, goConst("sayAllow")], says);
	assert.equal(local, `ws://127.0.0.1:${port}/`);
	assert.equal(goConst("sayStopped"), "The relay stopped.");
	assert.match(MAIN, /fmt\.Fprintf\(out, "%s\\n"\+sayLink\+"\\n%s\\n", sayRuns, r\.Origin, port, sayAllow\)/, "the three lines, in this order");
});

test("the commands: the scripts' own, the page's, and the program's for another port", { skip: !PAGE && `no ${TEXT} (set UNKERNEL_DIR)` }, () => {
	const { command } = pageWords();
	assert.equal(command("unix", "wasmdroid.dev"), RUN_SH);
	assert.equal(command("windows", "wasmdroid.dev"), RUN_PS1);
	assert.ok(SH.includes(`\n#   ${RUN_SH}\n`));
	assert.ok(PS1.includes(`\n#   ${RUN_PS1}\n`));
	// Each script names the other's command for the other system.
	assert.ok(SH.includes(`On Windows, run in PowerShell: ${RUN_PS1}"`));
	assert.ok(PS1.includes(`On macOS or Linux, run in a terminal: ${RUN_SH}"`));
	// The program's answer when the port is taken: the same command with WASMDROID_RELAY_PORT=6002, from its origin.
	assert.equal(goConst("retryUnix").replace("%s", "https://wasmdroid.dev"), RUN_SH.replace("| sh", "| WASMDROID_RELAY_PORT=6002 sh"));
	assert.equal(goConst("retryWindows").replace("%s", "https://wasmdroid.dev"), `$env:WASMDROID_RELAY_PORT = '6002'; ${RUN_PS1}`);
});

test("the link's fixtures are the unkernel tree's bytes", { skip: !FIXTURES.every((f) => existsSync(path.join(WEB_TEST, f))) && `no ${WEB_TEST} fixtures (set UNKERNEL_DIR)` }, () => {
	for (const f of FIXTURES) {
		assert.ok(readFileSync(path.join(HERE, "testdata", f)).equals(readFileSync(path.join(WEB_TEST, f))), `relay/testdata/${f} differs from the page's`);
	}
});

test("no Python, ASCII only, and relay.ps1 is one script block", () => {
	for (const t of [SH, PS1]) {
		assert.doesNotMatch(t, /python|pip |venv/i);
		// Windows PowerShell 5.1 reads a file without a BOM as ANSI.
		assert.match(t, /^[\t\n\r\x20-\x7e]*$/);
		assert.doesNotMatch(t, /tailscale/i);
	}
	assert.match(PS1, /\n& \{\n[^]*\n\}\n$/);
	const outside = PS1.replace(/@'\n[^]*?\n'@/g, "").match(/^\S/gm).join("");
	assert.equal(outside, "#".repeat(PS1.match(/^#/gm).length) + "&}", "nothing outside the block but comments");
	// relay.sh: no sudo, nothing written outside its folder.
	assert.doesNotMatch(SH.replace(/^#.*$/gm, ""), /\bsudo\b/, "no sudo but in its comments");
	assert.match(SH, /^\tdir=\$\{WASMDROID_RELAY_DIR:-\$HOME\/\.wasmdroid-relay\}$/m);
});

// relay.sh as a person runs it, with a stand-in curl that serves a build's files (or a wrong file), on this computer.
const SHELLS = ["sh", "dash"].filter((s) => spawnSync(s, ["-c", "exit 0"]).status === 0);
function stubCurl(mode) {
	const dir = mkdtempSync(path.join(tmpdir(), "relay-curl-"));
	// -o FILE URL: copies RELAY_BIN_DIR's file of the URL's name, or writes a program that says RAN.
	writeFileSync(path.join(dir, "curl"), `#!/bin/sh
while [ $# -gt 0 ]; do case $1 in -o) out=$2; shift ;; https://*) url=$1 ;; esac; shift; done
echo "$url" >>"${dir}/fetched"
case ${JSON.stringify(mode)} in
good) cp "$STUB_FROM/\${url##*/}" "$out" ;;
bad) printf '#!/bin/sh\\necho RAN\\n' >"$out" ;;
none) exit 22 ;;
esac
`);
	chmodSync(path.join(dir, "curl"), 0o755);
	return dir;
}
const fetched = (stub) => (existsSync(path.join(stub, "fetched")) ? readFileSync(path.join(stub, "fetched"), "utf8").trim().split("\n") : []);

test("relay.sh deletes a download whose SHA-256 differs and never runs it", { skip: !SHELLS.length && "no sh" }, () => {
	for (const shell of SHELLS) {
		const stub = stubCurl("bad"), home = mkdtempSync(path.join(tmpdir(), "relay-home-"));
		const r = spawnSync(shell, [path.join(HERE, "relay.sh")], { env: { PATH: `${stub}:/usr/bin:/bin:/usr/sbin:/sbin`, HOME: home }, encoding: "utf8" });
		assert.equal(r.status, 1, shell);
		assert.doesNotMatch(r.stdout + r.stderr, /RAN/);
		assert.match(r.stderr, /is not the program this script names \(its SHA-256 differs\), so it was deleted without running/);
		assert.deepEqual(readdirSync(path.join(home, ".wasmdroid-relay")), [], "nothing left");
		assert.equal(fetched(stub).length, 1);
		assert.match(fetched(stub)[0], /^https:\/\/wasmdroid\.dev\/relay\/wasmdroid-relay-(darwin|linux)-(amd64|arm64)$/);
	}
});

test("relay.sh refuses a port that is not one", () => {
	for (const port of ["0", "65536", "60a", "-1", "0600"]) {
		const r = spawnSync("sh", [path.join(HERE, "relay.sh")], { env: { PATH: "/usr/bin:/bin", HOME: tmpdir(), WASMDROID_RELAY_PORT: port }, encoding: "utf8" });
		assert.equal(r.status, 1, port);
		assert.equal(r.stderr, `WASMDROID_RELAY_PORT=${port}: give a port number from 1 to 65535.\n`);
	}
});

test("relay.sh fetches, checks and runs this computer's program, which prints the lines and stops on Ctrl+C; the next run fetches nothing", { skip: !hostProgram() && "no RELAY_BIN_DIR with this computer's program" }, async () => {
	for (const shell of SHELLS) {
		const home = mkdtempSync(path.join(tmpdir(), "relay-home-"));
		for (const round of [1, 2]) {
			const stub = stubCurl("good"), port = await freePort();
			const env = { PATH: `${stub}:/usr/bin:/bin:/usr/sbin:/sbin`, HOME: home, STUB_FROM: BIN, WASMDROID_RELAY_PORT: String(port) };
			const r = await runUntil(shell, [path.join(HERE, "relay.sh")], env, round === 1 ? 4 : 3);
			const fetching = round === 1 ? [`Fetching wasmdroid's relay into ${home}/.wasmdroid-relay...`] : [];
			assert.deepEqual(r.out.trimEnd().split("\n"), [
				...fetching,
				"Your relay runs on this computer.",
				`Open this link to use it: https://wasmdroid.dev/?wisp=ws://127.0.0.1:${port}/`,
				"Chrome may ask to let wasmdroid reach devices on your local network: allow it. Press Ctrl+C to stop the relay.",
				"The relay stopped.",
			], `${shell} round ${round}: ${r.err}`);
			assert.equal(r.code, 130);
			assert.equal(fetched(stub).length, round === 1 ? 1 : 0, "fetched once");
			assert.deepEqual(readdirSync(path.join(home, ".wasmdroid-relay")).sort(), ["wasmdroid-relay", hostProgram()], "the program and the fixed name that links to it");
			assert.equal(sha256(path.join(home, ".wasmdroid-relay", hostProgram())), one(shSums(), new RegExp(`^([0-9a-f]{64})  ${hostProgram()}$`, "m"), "pin"));
		}
		// A program changed in the folder is fetched again before it runs.
		const kept = path.join(home, ".wasmdroid-relay", hostProgram());
		cpSync(path.join(HERE, "relay.sh"), kept);
		const stub = stubCurl("good"), port = await freePort();
		const r = await runUntil(shell, [path.join(HERE, "relay.sh")], { PATH: `${stub}:/usr/bin:/bin:/usr/sbin:/sbin`, HOME: home, STUB_FROM: BIN, WASMDROID_RELAY_PORT: String(port) }, 4);
		assert.equal(fetched(stub).length, 1);
		assert.match(r.out, /The relay stopped\.\n$/);
	}
});

test("the program answers a taken port with the command for another one, exit status 3", { skip: !hostProgram() && "no RELAY_BIN_DIR with this computer's program" }, async () => {
	const ln = createServer().listen(0, "127.0.0.1");
	await new Promise((ok) => ln.on("listening", ok));
	const port = ln.address().port;
	try {
		const r = spawnSync(path.join(BIN, hostProgram()), ["-port", String(port)], { encoding: "utf8" });
		assert.equal(r.status, 3);
		assert.equal(r.stderr, `Port ${port} on this computer is in use: is the relay already running in another window? Stop what uses the port, or choose another one: curl -fsSL https://wasmdroid.dev/relay.sh | WASMDROID_RELAY_PORT=6002 sh\n`);
	} finally {
		ln.close();
	}
});

// ---- the AI agent's side: -agent-open, the fixed name and agent.sh ----

/** A script's pinned lines (relay.sh's and agent.sh's SUMS='...', the .ps1 scripts' here-string). */
const sumsOf = (text) => (text.includes("SUMS='") ? one(text, /^SUMS='\n([^']*?)\n'$/m, "SUMS") : one(text.replace(/\r\n/g, "\n"), /^\t\$Sums = @'\n([^]*?)\n'@$/m, "$Sums"));

/**
 * A copy of the shell scripts whose pins name a made-up program, a folder that serves that program, and this
 * computer's name in the pins: nothing of the real relay is fetched or run.
 */
function fakeSetup(program) {
	const root = mkdtempSync(path.join(tmpdir(), "relay-fake-"));
	const serve = path.join(root, "serve"), scripts = path.join(root, "scripts");
	for (const d of [serve, scripts]) mkdirSync(d);
	const sum = createHash("sha256").update(program).digest("hex");
	const lines = NAMES.map((n) => `${sum}  ${n}`).join("\n");
	for (const n of NAMES) writeFileSync(path.join(serve, n), program);
	for (const f of ["relay.sh", "agent.sh"]) {
		writeFileSync(path.join(scripts, f), read(f).replace(/^SUMS='\n[^']*?\n'$/m, `SUMS='\n${lines}\n'`));
	}
	const os = { darwin: "darwin", linux: "linux" }[process.platform], arch = { arm64: "arm64", x64: "amd64" }[process.arch];
	return { root, serve, scripts, name: `wasmdroid-relay-${os}-${arch}` };
}

/** A program that writes down its arguments in $FAKE_LOG. */
const FAKE_PROGRAM = '#!/bin/sh\necho "ARGS: $*"\necho "$*" >>"$FAKE_LOG"\n';

/** A folder of stand-ins: the curl that serves STUB_FROM and, with `claude`, a claude that writes down its arguments. */
function stubs({ claude, getStatus = 1 } = {}) {
	const dir = stubCurl("good");
	if (claude) {
		writeFileSync(path.join(dir, "claude"), `#!/bin/sh\necho "$*" >>"${dir}/claude-args"\nif [ "$1 $2" = "mcp get" ]; then exit ${getStatus}; fi\nexit 0\n`);
		chmodSync(path.join(dir, "claude"), 0o755);
	}
	return dir;
}

const claudeArgs = (dir) => (existsSync(path.join(dir, "claude-args")) ? readFileSync(path.join(dir, "claude-args"), "utf8").trim().split("\n") : []);
const freshHome = () => mkdtempSync(path.join(tmpdir(), "relay-home-"));
/** Every run has a HOME of its own and a PATH of the stub folder and the system's folders only: never the person's. */
const envFor = (fake, home, stub, extra = {}) => ({ PATH: `${stub}:/usr/bin:/bin:/usr/sbin:/sbin`, HOME: home, STUB_FROM: fake.serve, FAKE_LOG: path.join(home, "log"), ...extra });
const runScript = (shell, script, env) => spawnSync(shell, [script], { env, encoding: "utf8", input: "" });

test("the scripts pass -agent-open only for WASMDROID_AGENT=open", { skip: !SHELLS.length && "no sh" }, () => {
	assert.match(PS1, /if \(\$env:WASMDROID_AGENT -ceq 'open'\) \{ \$RelayArgs \+= ' -agent-open' \}/);
	assert.equal(goConst("sayAgent"), "Your AI agent may open phones in new tabs.");
	const fake = fakeSetup(FAKE_PROGRAM);
	for (const shell of SHELLS) {
		for (const agent of [undefined, "", "close", "OPEN", "open"]) {
			const home = freshHome();
			const env = envFor(fake, home, stubs(), { WASMDROID_RELAY_PORT: "6123", ...(agent === undefined ? {} : { WASMDROID_AGENT: agent }) });
			const r = runScript(shell, path.join(fake.scripts, "relay.sh"), env);
			assert.equal(r.status, 0, `${shell} ${agent}: ${r.stderr}`);
			assert.equal(readFileSync(path.join(home, "log"), "utf8"), `-port 6123 -origin https://wasmdroid.dev${agent === "open" ? " -agent-open" : ""}\n`, `${shell} WASMDROID_AGENT=${agent}`);
		}
	}
});

test("relay.sh links ~/.wasmdroid-relay/wasmdroid-relay to this computer's program, and a second run moves the link", { skip: !SHELLS.length && "no sh" }, () => {
	const fake = fakeSetup(FAKE_PROGRAM);
	for (const shell of SHELLS) {
		const home = freshHome(), dir = path.join(home, ".wasmdroid-relay");
		const env = envFor(fake, home, stubs());
		let r = runScript(shell, path.join(fake.scripts, "relay.sh"), env);
		assert.equal(r.status, 0, r.stderr);
		assert.equal(readlinkSync(path.join(dir, "wasmdroid-relay")), fake.name);
		assert.deepEqual(readdirSync(dir).sort(), [fake.name, "wasmdroid-relay"].sort());
		// A link to another program moves to this one.
		rmSync(path.join(dir, "wasmdroid-relay"));
		symlinkSync("wasmdroid-relay-elsewhere", path.join(dir, "wasmdroid-relay"));
		r = runScript(shell, path.join(fake.scripts, "relay.sh"), env);
		assert.equal(r.status, 0, r.stderr);
		assert.equal(readlinkSync(path.join(dir, "wasmdroid-relay")), fake.name);
		assert.equal(spawnSync(path.join(dir, "wasmdroid-relay"), ["-x"], { env, encoding: "utf8" }).stdout, "ARGS: -x\n", "the fixed name runs the program");
	}
});

test("relay.ps1 copies wasmdroid-relay.exe, and a copy that is in use is no error", () => {
	assert.match(PS1, /try \{ Copy-Item -LiteralPath \$Relay -Destination \(Join-Path \$Dir 'wasmdroid-relay\.exe'\) -Force -ErrorAction Stop \} catch \{ \}/);
	assert.match(AGENT_PS1, /try \{ Copy-Item -LiteralPath \$Relay -Destination \$Fixed -Force -ErrorAction Stop \} catch \{ \}/);
	assert.match(AGENT_PS1, /\$Fixed = Join-Path \$Dir 'wasmdroid-relay\.exe'/);
	// A copy that is in use and differs is said, not used.
	assert.match(AGENT_PS1, /if \(\(Get-Sha256 \$Fixed\) -ne \$Sum\) \{/);
});

test("agent.sh fetches and checks the program, keeps the fixed name, and runs claude mcp add only when claude is on the PATH with no wasmdroid entry", { skip: !SHELLS.length && "no sh" }, () => {
	const fake = fakeSetup(FAKE_PROGRAM);
	const agentSh = path.join(fake.scripts, "agent.sh");
	for (const shell of SHELLS) {
		// claude on the PATH, no entry: it adds one, and says so.
		let home = freshHome(), stub = stubs({ claude: true, getStatus: 1 });
		let r = runScript(shell, agentSh, envFor(fake, home, stub));
		const fixed = path.join(home, ".wasmdroid-relay", "wasmdroid-relay");
		assert.equal(r.status, 0, r.stderr);
		assert.deepEqual(claudeArgs(stub), ["mcp get wasmdroid", `mcp add --scope user wasmdroid -- ${fixed} mcp`]);
		assert.match(r.stdout, /Added wasmdroid to Claude Code/);
		assert.equal(readlinkSync(fixed), fake.name);
		assert.equal(fetched(stub).length, 1);
		assert.ok(!existsSync(path.join(home, "log")), "the program was not run");
		assert.deepEqual(readdirSync(path.join(home, ".wasmdroid-relay")).sort(), [fake.name, "wasmdroid-relay"].sort());
		// A second run fetches nothing.
		const again = stubs();
		runScript(shell, agentSh, envFor(fake, home, again));
		assert.equal(fetched(again).length, 0);
		// A site that is not wasmdroid.dev (the test site's copy) goes into the entry.
		home = freshHome(); stub = stubs({ claude: true, getStatus: 1 });
		runScript(shell, agentSh, envFor(fake, home, stub, { WASMDROID_RELAY_ORIGIN: "http://127.0.0.1:8505" }));
		assert.deepEqual(claudeArgs(stub).slice(1), [`mcp add --scope user wasmdroid -- ${path.join(home, ".wasmdroid-relay", "wasmdroid-relay")} mcp -origin http://127.0.0.1:8505`]);
		// An entry that is there already is left alone.
		home = freshHome(); stub = stubs({ claude: true, getStatus: 0 });
		r = runScript(shell, agentSh, envFor(fake, home, stub));
		assert.deepEqual(claudeArgs(stub), ["mcp get wasmdroid"]);
		assert.match(r.stdout, /has a wasmdroid entry already: left as it is/);
		// claude is not on the PATH: nothing is added.
		home = freshHome(); stub = stubs();
		r = runScript(shell, agentSh, envFor(fake, home, stub));
		assert.equal(r.status, 0, r.stderr);
		assert.deepEqual(claudeArgs(stub), []);
		assert.doesNotMatch(r.stdout, /Added wasmdroid/);
	}
});

test("agent.sh puts the relay's port into the entry and the printed command, and refuses a bad one", { skip: !SHELLS.length && "no sh" }, () => {
	const fake = fakeSetup(FAKE_PROGRAM);
	const agentSh = path.join(fake.scripts, "agent.sh");
	for (const shell of SHELLS) {
		let home = freshHome(), stub = stubs({ claude: true, getStatus: 1 });
		const fixed = path.join(home, ".wasmdroid-relay", "wasmdroid-relay");
		let r = runScript(shell, agentSh, envFor(fake, home, stub, { WASMDROID_RELAY_PORT: "6002" }));
		assert.equal(r.status, 0, r.stderr);
		assert.deepEqual(claudeArgs(stub).slice(1), [`mcp add --scope user wasmdroid -- ${fixed} mcp -relay-port 6002`]);
		assert.ok(r.stdout.includes(`the MCP server is this command (stdio): ${fixed} mcp -relay-port 6002\n`), r.stdout);
		// With a site as well: -origin comes first.
		home = freshHome(); stub = stubs({ claude: true, getStatus: 1 });
		runScript(shell, agentSh, envFor(fake, home, stub, { WASMDROID_RELAY_PORT: "6002", WASMDROID_RELAY_ORIGIN: "http://127.0.0.1:8505" }));
		assert.deepEqual(claudeArgs(stub).slice(1), [`mcp add --scope user wasmdroid -- ${path.join(home, ".wasmdroid-relay", "wasmdroid-relay")} mcp -origin http://127.0.0.1:8505 -relay-port 6002`]);
		// 6001 is the program's default: no -relay-port.
		home = freshHome(); stub = stubs({ claude: true, getStatus: 1 });
		r = runScript(shell, agentSh, envFor(fake, home, stub, { WASMDROID_RELAY_PORT: "6001" }));
		assert.deepEqual(claudeArgs(stub).slice(1), [`mcp add --scope user wasmdroid -- ${path.join(home, ".wasmdroid-relay", "wasmdroid-relay")} mcp`]);
		assert.doesNotMatch(r.stdout, /-relay-port/);
		// An entry that is there already: the line says it may name another port, and how to replace it.
		home = freshHome(); stub = stubs({ claude: true, getStatus: 0 });
		r = runScript(shell, agentSh, envFor(fake, home, stub, { WASMDROID_RELAY_PORT: "6002" }));
		assert.match(r.stdout, /left as it is.*another relay port.*claude mcp remove --scope user wasmdroid/);
		// A bad port is refused as relay.sh refuses it, before anything is fetched.
		for (const port of ["0", "65536", "60a", "-1", "0600"]) {
			home = freshHome(); stub = stubs({ claude: true, getStatus: 1 });
			r = runScript(shell, agentSh, envFor(fake, home, stub, { WASMDROID_RELAY_PORT: port }));
			assert.equal(r.status, 1, port);
			assert.equal(r.stderr, `WASMDROID_RELAY_PORT=${port}: give a port number from 1 to 65535.\n`);
			assert.deepEqual(claudeArgs(stub), []);
			assert.equal(fetched(stub).length, 0);
		}
	}
});

test("agent.sh prints the command for other clients and starts no relay", { skip: !SHELLS.length && "no sh" }, () => {
	const fake = fakeSetup(FAKE_PROGRAM);
	const home = freshHome();
	const r = runScript("sh", path.join(fake.scripts, "agent.sh"), envFor(fake, home, stubs()));
	const fixed = path.join(home, ".wasmdroid-relay", "wasmdroid-relay");
	assert.equal(r.status, 0, r.stderr);
	assert.ok(r.stdout.includes(`the MCP server is this command (stdio): ${fixed} mcp\n`), r.stdout);
	assert.ok(r.stdout.includes(`Its command is ${fixed} and its argument is mcp.\n`));
	assert.equal(/local network/.test(r.stdout), process.platform === "darwin", "macOS's local-network question is named on macOS");
	assert.ok(!existsSync(path.join(home, "log")), "no program ran");
	assert.doesNotMatch(AGENT_SH.replace(/^#.*$/gm, ""), /exec "\$relay"|\$relay" -port|\bsudo\b/);
	assert.doesNotMatch(AGENT_PS1, /Start-Process/);
});

test("agent.sh, agent.ps1, relay.sh and relay.ps1 carry the same SUMS", () => {
	const sums = shSums();
	for (const [name, text] of [["agent.sh", AGENT_SH], ["agent.ps1", AGENT_PS1], ["relay.ps1", PS1]]) assert.equal(sumsOf(text), sums, name);
	for (const t of [AGENT_SH, AGENT_PS1]) {
		assert.doesNotMatch(t, /python|pip |venv/i);
		assert.match(t, /^[\t\n\r\x20-\x7e]*$/);
	}
	assert.match(AGENT_PS1, /\n& \{\n[^]*\n\}\n$/);
	const outside = AGENT_PS1.replace(/@'\n[^]*?\n'@/g, "").match(/^\S/gm).join("");
	assert.equal(outside, "#".repeat(AGENT_PS1.match(/^#/gm).length) + "&}", "nothing outside the block but comments");
	assert.equal(one(AGENT_SH, /^FROM=(\S+)$/m, "FROM"), "https://wasmdroid.dev/relay");
	assert.equal(one(AGENT_PS1, /^\t\$From = '([^']*)'$/m, "$From"), "https://wasmdroid.dev/relay");
});

test("agent-open.json is the unkernel tree's bytes", { skip: !existsSync(path.join(WEB_TEST, "agent-open.json")) && `no ${WEB_TEST}/agent-open.json yet (set UNKERNEL_DIR)` }, () => {
	assert.ok(readFileSync(path.join(HERE, "testdata", "agent-open.json")).equals(readFileSync(path.join(WEB_TEST, "agent-open.json"))), "relay/testdata/agent-open.json differs from the page's");
});

// ---- the .ps1 scripts under pwsh (ubuntu's in CI; skipped where there is none, unless RELAY_NEED_PWSH=1) ----

const PWSH = (() => {
	const r = spawnSync("sh", ["-c", "command -v pwsh"], { encoding: "utf8" });
	return r.status === 0 ? r.stdout.trim() : null;
})();
const NO_PWSH = !PWSH && process.env.RELAY_NEED_PWSH !== "1" && "no pwsh";
const WIN_NAME = "wasmdroid-relay-windows-amd64.exe";

/** A web server for a copy of the scripts' /relay/: serves the files of `dir` and writes down each path asked for. */
async function stubSite(dir) {
	const asked = [];
	const srv = createHttpServer((req, res) => {
		asked.push(req.url);
		const f = path.join(dir, path.basename(req.url));
		if (!req.url.startsWith("/relay/") || !existsSync(f)) {
			res.writeHead(404);
			return res.end();
		}
		res.writeHead(200, { "content-type": "application/octet-stream" });
		res.end(readFileSync(f));
	});
	await new Promise((ok) => srv.listen(0, "127.0.0.1", ok));
	return { from: `http://127.0.0.1:${srv.address().port}/relay`, asked, close: () => new Promise((ok) => srv.close(ok)) };
}

/** A copy of a .ps1 script that fetches from `from` and pins `program` for every system: the real one's $From stays. */
function ps1Copy(file, from, program) {
	const sum = createHash("sha256").update(program).digest("hex");
	const lines = NAMES.map((n) => `${sum}  ${n}`).join("\n");
	const text = read(file)
		.replace(/^\t\$From = '[^']*'$/m, () => `\t$From = '${from}'`)
		.replace(/^\t\$Sums = @'\n[^]*?\n'@$/m, () => `\t$Sums = @'\n${lines}\n'@`);
	assert.ok(text.includes(`$From = '${from}'`) && text.includes(lines), `${file}'s copy`);
	const dir = mkdtempSync(path.join(tmpdir(), "relay-ps1-"));
	writeFileSync(path.join(dir, file), text);
	return { script: path.join(dir, file), sum };
}

/** A folder for the PATH, with a claude.ps1 (as npm installs it on Windows) that writes down its arguments. */
function psStubs({ claude, getStatus = 1 } = {}) {
	const dir = mkdtempSync(path.join(tmpdir(), "relay-ps-"));
	if (claude) {
		const log = path.join(dir, "claude-args").replaceAll("'", "''");
		writeFileSync(path.join(dir, "claude.ps1"), `Add-Content -LiteralPath '${log}' -Value ($args -join ' ')\nif ($args.Count -ge 2 -and $args[0] -eq 'mcp' -and $args[1] -eq 'get') { exit ${getStatus} }\nexit 0\n`);
		chmodSync(path.join(dir, "claude.ps1"), 0o755);
	}
	return dir;
}

/** Runs a script with pwsh -NoProfile -File: a HOME of its own, the stub folder and the system's on the PATH. */
function runPwsh(script, home, stub, extra = {}) {
	assert.ok(PWSH, "pwsh is not on the PATH");
	const env = {
		PATH: `${stub}:/usr/bin:/bin`, HOME: home, PROCESSOR_ARCHITECTURE: "AMD64", FAKE_LOG: path.join(home, "log"),
		POWERSHELL_TELEMETRY_OPTOUT: "1", POWERSHELL_UPDATECHECK: "Off", ...extra,
	};
	return new Promise((ok, no) => {
		const p = spawn(PWSH, ["-NoProfile", "-NonInteractive", "-File", script], { env, stdio: ["ignore", "pipe", "pipe"] });
		let out = "", err = "";
		const timer = setTimeout(() => { p.kill("SIGKILL"); no(new Error(`pwsh ran 60 s: ${out} ${err}`)); }, 60000);
		p.stdout.on("data", (d) => { out += d; });
		p.stderr.on("data", (d) => { err += d; });
		p.on("close", (code) => { clearTimeout(timer); ok({ out, err, code }); });
	});
}

test("agent.ps1 under pwsh fetches and checks the program, keeps the fixed copy, and runs claude mcp add only when claude is on the PATH with no wasmdroid entry", { skip: NO_PWSH }, async () => {
	const serve = mkdtempSync(path.join(tmpdir(), "relay-serve-"));
	writeFileSync(path.join(serve, WIN_NAME), FAKE_PROGRAM);
	const site = await stubSite(serve);
	try {
		const { script, sum } = ps1Copy("agent.ps1", site.from, FAKE_PROGRAM);
		// claude on the PATH, no entry: it adds one, and says so; the program is never run.
		let home = freshHome(), stub = psStubs({ claude: true, getStatus: 1 });
		let r = await runPwsh(script, home, stub);
		const dir = path.join(home, ".wasmdroid-relay"), fixed = path.join(dir, "wasmdroid-relay.exe");
		assert.deepEqual(claudeArgs(stub), ["mcp get wasmdroid", `mcp add --scope user wasmdroid -- ${fixed} mcp`], r.out + r.err);
		assert.match(r.out, /Added wasmdroid to Claude Code/);
		assert.ok(r.out.includes(`the MCP server is this command (stdio): ${fixed} mcp\n`), r.out);
		assert.deepEqual(site.asked, [`/relay/${WIN_NAME}`]);
		assert.deepEqual(readdirSync(dir).sort(), [WIN_NAME, "wasmdroid-relay.exe"].sort());
		assert.equal(sha256(fixed), sum);
		assert.ok(!existsSync(path.join(home, "log")), "the program was not run");
		// A second run fetches nothing.
		await runPwsh(script, home, psStubs());
		assert.equal(site.asked.length, 1);
		// A site that is not wasmdroid.dev goes into the entry, after the --.
		home = freshHome(); stub = psStubs({ claude: true, getStatus: 1 });
		r = await runPwsh(script, home, stub, { WASMDROID_RELAY_ORIGIN: "http://127.0.0.1:8505" });
		assert.deepEqual(claudeArgs(stub).slice(1), [`mcp add --scope user wasmdroid -- ${path.join(home, ".wasmdroid-relay", "wasmdroid-relay.exe")} mcp -origin http://127.0.0.1:8505`], r.out + r.err);
		// An entry that is there already is left alone.
		home = freshHome(); stub = psStubs({ claude: true, getStatus: 0 });
		r = await runPwsh(script, home, stub);
		assert.deepEqual(claudeArgs(stub), ["mcp get wasmdroid"]);
		assert.match(r.out, /has a wasmdroid entry already: left as it is/);
		// claude is not on the PATH: nothing is added.
		home = freshHome(); stub = psStubs();
		r = await runPwsh(script, home, stub);
		assert.deepEqual(claudeArgs(stub), []);
		assert.doesNotMatch(r.out, /Added wasmdroid/);
		assert.match(r.out, /Its command is .*wasmdroid-relay\.exe and its argument is mcp\./);
	} finally {
		await site.close();
	}
});

test("agent.ps1 under pwsh puts the relay's port into the entry and the printed command, and refuses a bad one", { skip: NO_PWSH }, async () => {
	const serve = mkdtempSync(path.join(tmpdir(), "relay-serve-"));
	writeFileSync(path.join(serve, WIN_NAME), FAKE_PROGRAM);
	const site = await stubSite(serve);
	try {
		const { script } = ps1Copy("agent.ps1", site.from, FAKE_PROGRAM);
		let home = freshHome(), stub = psStubs({ claude: true, getStatus: 1 });
		let r = await runPwsh(script, home, stub, { WASMDROID_RELAY_PORT: "6002" });
		const fixed = path.join(home, ".wasmdroid-relay", "wasmdroid-relay.exe");
		assert.deepEqual(claudeArgs(stub).slice(1), [`mcp add --scope user wasmdroid -- ${fixed} mcp -relay-port 6002`], r.out + r.err);
		assert.ok(r.out.includes(`the MCP server is this command (stdio): ${fixed} mcp -relay-port 6002\n`), r.out);
		home = freshHome(); stub = psStubs({ claude: true, getStatus: 1 });
		r = await runPwsh(script, home, stub, { WASMDROID_RELAY_PORT: "6001" });
		assert.deepEqual(claudeArgs(stub).slice(1), [`mcp add --scope user wasmdroid -- ${path.join(home, ".wasmdroid-relay", "wasmdroid-relay.exe")} mcp`], r.out + r.err);
		home = freshHome(); stub = psStubs({ claude: true, getStatus: 0 });
		r = await runPwsh(script, home, stub, { WASMDROID_RELAY_PORT: "6002" });
		assert.match(r.out, /left as it is.*another relay port.*claude mcp remove --scope user wasmdroid/);
		for (const port of ["0", "65536", "60a", "-1", "0600"]) {
			home = freshHome(); stub = psStubs({ claude: true, getStatus: 1 });
			r = await runPwsh(script, home, stub, { WASMDROID_RELAY_PORT: port });
			assert.ok(r.out.includes(`WASMDROID_RELAY_PORT=${port}: give a port number from 1 to 65535.`), r.out + r.err);
			assert.deepEqual(claudeArgs(stub), []);
		}
	} finally {
		await site.close();
	}
});

test("relay.ps1 under pwsh fetches and checks the program, copies the fixed name, and passes -agent-open only for WASMDROID_AGENT=open", { skip: NO_PWSH }, async () => {
	const serve = mkdtempSync(path.join(tmpdir(), "relay-serve-"));
	writeFileSync(path.join(serve, WIN_NAME), FAKE_PROGRAM);
	const site = await stubSite(serve);
	try {
		const { script, sum } = ps1Copy("relay.ps1", site.from, FAKE_PROGRAM);
		const home = freshHome(), dir = path.join(home, ".wasmdroid-relay");
		const first = await runPwsh(script, home, psStubs(), { WASMDROID_RELAY_PORT: "6123" });
		assert.deepEqual(site.asked, [`/relay/${WIN_NAME}`], first.out + first.err);
		assert.equal(sha256(path.join(dir, WIN_NAME)), sum);
		assert.equal(sha256(path.join(dir, "wasmdroid-relay.exe")), sum);
		// The download is no program on Linux until it may run; then each run starts it with its arguments.
		chmodSync(path.join(dir, WIN_NAME), 0o755);
		for (const agent of [undefined, "", "close", "OPEN", "open"]) {
			rmSync(path.join(home, "log"), { force: true });
			const r = await runPwsh(script, home, psStubs(), { WASMDROID_RELAY_PORT: "6123", ...(agent === undefined ? {} : { WASMDROID_AGENT: agent }) });
			assert.equal(readFileSync(path.join(home, "log"), "utf8"), `-port 6123 -origin https://wasmdroid.dev${agent === "open" ? " -agent-open" : ""}\n`, `WASMDROID_AGENT=${agent}: ${r.out} ${r.err}`);
		}
		assert.equal(site.asked.length, 1, "fetched once");
		// A download whose SHA-256 differs is deleted and never run.
		writeFileSync(path.join(serve, WIN_NAME), `${FAKE_PROGRAM}# changed\n`);
		const other = freshHome();
		const r = await runPwsh(script, other, psStubs());
		assert.match(r.out, /is not the program this script names \(its SHA-256 differs\), so it was deleted without running/);
		assert.deepEqual(readdirSync(path.join(other, ".wasmdroid-relay")), []);
		assert.ok(!existsSync(path.join(other, "log")));
	} finally {
		await site.close();
	}
});
