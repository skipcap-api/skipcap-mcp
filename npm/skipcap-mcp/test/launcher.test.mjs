import assert from "node:assert/strict";
import { EventEmitter } from "node:events";
import { createRequire } from "node:module";
import path from "node:path";
import test from "node:test";

const require = createRequire(import.meta.url);
const launcher = require("../bin/skipcap-mcp.js");

function makeBufferStream() {
  const chunks = [];
  return {
    write(chunk) {
      chunks.push(String(chunk));
    },
    text() {
      return chunks.join("");
    },
  };
}

class FakeChild extends EventEmitter {
  constructor() {
    super();
    this.exitCode = null;
    this.signalCode = null;
    this.killedSignals = [];
  }

  kill(signal) {
    this.killedSignals.push(signal);
    return true;
  }
}

test("maps all five supported platforms to the right package and binary", () => {
  assert.deepEqual(launcher.getPlatformTarget("darwin", "arm64"), {
    pkg: "@skipcap/mcp-darwin-arm64",
    binary: "skipcap-mcp",
  });
  assert.deepEqual(launcher.getPlatformTarget("darwin", "x64"), {
    pkg: "@skipcap/mcp-darwin-x64",
    binary: "skipcap-mcp",
  });
  assert.deepEqual(launcher.getPlatformTarget("linux", "x64"), {
    pkg: "@skipcap/mcp-linux-x64",
    binary: "skipcap-mcp",
  });
  assert.deepEqual(launcher.getPlatformTarget("linux", "arm64"), {
    pkg: "@skipcap/mcp-linux-arm64",
    binary: "skipcap-mcp",
  });
  assert.deepEqual(launcher.getPlatformTarget("win32", "x64"), {
    pkg: "@skipcap/mcp-win32-x64",
    binary: "skipcap-mcp.exe",
  });
  assert.equal(launcher.getPlatformTarget("freebsd", "x64"), null);
  assert.equal(launcher.getPlatformTarget("win32", "arm64"), null);
  assert.equal(launcher.getPlatformTarget("toString", "x64"), null);
});

test("resolves platform binary relative to package.json", () => {
  const target = launcher.getPlatformTarget("linux", "x64");
  const resolved = launcher.resolveBinaryPath(target, (id) => {
    assert.equal(id, "@skipcap/mcp-linux-x64/package.json");
    return "/opt/node_modules/@skipcap/mcp-linux-x64/package.json";
  });
  assert.equal(
    resolved,
    path.join("/opt/node_modules/@skipcap/mcp-linux-x64", "bin", "skipcap-mcp"),
  );
});

test("prints releases URL and exits non-zero when platform is unsupported", () => {
  const stderr = makeBufferStream();
  let exitCode = null;
  let spawned = false;

  launcher.run({
    platform: "openbsd",
    arch: "x64",
    stderr,
    exit(code) {
      exitCode = code;
    },
    spawn() {
      spawned = true;
      return new FakeChild();
    },
  });

  assert.equal(spawned, false);
  assert.equal(exitCode, 1);
  assert.match(stderr.text(), /unsupported platform openbsd-x64/);
  assert.match(stderr.text(), /https:\/\/github\.com\/skipcap-api\/skipcap-mcp\/releases/);
});

test("prints releases URL and exits non-zero when platform binary is missing", () => {
  const stderr = makeBufferStream();
  let exitCode = null;
  let spawned = false;

  launcher.run({
    platform: "darwin",
    arch: "arm64",
    resolve() {
      const err = new Error("Cannot find module");
      err.code = "MODULE_NOT_FOUND";
      throw err;
    },
    stderr,
    exit(code) {
      exitCode = code;
    },
    spawn() {
      spawned = true;
      return new FakeChild();
    },
  });

  assert.equal(spawned, false);
  assert.equal(exitCode, 1);
  assert.match(stderr.text(), /@skipcap\/mcp-darwin-arm64/);
  assert.match(stderr.text(), /https:\/\/github\.com\/skipcap-api\/skipcap-mcp\/releases/);
});

test("spawns resolved binary with inherited stdio and forwards exit code", () => {
  const stderr = makeBufferStream();
  const proc = new EventEmitter();
  const child = new FakeChild();
  let captured = null;
  let exitCode = null;

  launcher.run({
    platform: "linux",
    arch: "arm64",
    args: ["--version"],
    resolve: () => "/pkg/@skipcap/mcp-linux-arm64/package.json",
    spawn(cmd, args, opts) {
      captured = { cmd, args, opts };
      return child;
    },
    stderr,
    proc,
    exit(code) {
      exitCode = code;
    },
  });

  assert.deepEqual(captured, {
    cmd: path.join("/pkg/@skipcap/mcp-linux-arm64", "bin", "skipcap-mcp"),
    args: ["--version"],
    opts: { stdio: "inherit" },
  });

  child.emit("exit", 42, null);
  assert.equal(exitCode, 42);
  assert.equal(proc.listenerCount("SIGINT"), 0);
  assert.equal(proc.listenerCount("SIGTERM"), 0);
  assert.equal(proc.listenerCount("SIGHUP"), 0);
  assert.equal(stderr.text(), "");
});

test("forwards signals to child and removes listeners on exit", () => {
  const stderr = makeBufferStream();
  const proc = new EventEmitter();
  const child = new FakeChild();
  let exitCode = null;

  launcher.run({
    platform: "darwin",
    arch: "x64",
    args: [],
    resolve: () => "/pkg/@skipcap/mcp-darwin-x64/package.json",
    spawn: () => child,
    stderr,
    proc,
    exit(code) {
      exitCode = code;
    },
  });

  proc.emit("SIGTERM");
  assert.deepEqual(child.killedSignals, ["SIGTERM"]);

  child.emit("exit", null, "SIGTERM");
  assert.ok(typeof exitCode === "number" && exitCode > 128);
  assert.equal(proc.listenerCount("SIGTERM"), 0);
});

test("reports spawn errors to stderr and exits 1", () => {
  const stderr = makeBufferStream();
  const proc = new EventEmitter();
  const child = new FakeChild();
  let exitCode = null;

  launcher.run({
    platform: "win32",
    arch: "x64",
    args: [],
    resolve: () => "C:\\pkg\\@skipcap\\mcp-win32-x64\\package.json",
    spawn: () => child,
    stderr,
    proc,
    exit(code) {
      exitCode = code;
    },
  });

  child.emit("error", new Error("ENOENT"));
  assert.equal(exitCode, 1);
  assert.match(stderr.text(), /ENOENT/);
  assert.match(stderr.text(), /https:\/\/github\.com\/skipcap-api\/skipcap-mcp\/releases/);
  assert.equal(proc.listenerCount("SIGINT"), 0);
  assert.equal(proc.listenerCount("SIGTERM"), 0);
});

test("ignores kill errors when child exits during signal forwarding", () => {
  const stderr = makeBufferStream();
  const proc = new EventEmitter();
  const child = new FakeChild();
  let exitCode = null;
  child.kill = () => {
    const err = new Error("process already exited");
    err.code = "ESRCH";
    throw err;
  };

  launcher.run({
    platform: "win32",
    arch: "x64",
    args: [],
    resolve: () => "C:\\pkg\\@skipcap\\mcp-win32-x64\\package.json",
    spawn: () => child,
    stderr,
    proc,
    exit(code) {
      exitCode = code;
    },
  });

  assert.doesNotThrow(() => proc.emit("SIGTERM"));
  child.emit("exit", 0, null);
  assert.equal(exitCode, 0);
  assert.equal(proc.listenerCount("SIGINT"), 0);
  assert.equal(proc.listenerCount("SIGTERM"), 0);
  assert.equal(stderr.text(), "");
});
