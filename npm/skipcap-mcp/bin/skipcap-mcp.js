#!/usr/bin/env node
"use strict";

const childProcess = require("node:child_process");
const os = require("node:os");
const path = require("node:path");

const RELEASES_URL = "https://github.com/skipcap-api/skipcap-mcp/releases";

const PLATFORM_PACKAGES = {
  "darwin-arm64": { pkg: "@skipcap/mcp-darwin-arm64", binary: "skipcap-mcp" },
  "darwin-x64": { pkg: "@skipcap/mcp-darwin-x64", binary: "skipcap-mcp" },
  "linux-x64": { pkg: "@skipcap/mcp-linux-x64", binary: "skipcap-mcp" },
  "linux-arm64": { pkg: "@skipcap/mcp-linux-arm64", binary: "skipcap-mcp" },
  "win32-x64": { pkg: "@skipcap/mcp-win32-x64", binary: "skipcap-mcp.exe" },
};

function getPlatformTarget(platform, arch) {
  const key = `${platform}-${arch}`;
  return Object.prototype.hasOwnProperty.call(PLATFORM_PACKAGES, key)
    ? PLATFORM_PACKAGES[key]
    : null;
}

function resolveBinaryPath(target, resolveFn) {
  const pkgJsonPath = resolveFn(`${target.pkg}/package.json`);
  return path.join(path.dirname(pkgJsonPath), "bin", target.binary);
}

function formatUnsupportedMessage(platform, arch) {
  const supported = Object.keys(PLATFORM_PACKAGES).join(", ");
  return (
    `skipcap-mcp: unsupported platform ${platform}-${arch}.\n` +
    `Supported platforms: ${supported}.\n` +
    `Prebuilt binaries are available at ${RELEASES_URL}\n`
  );
}

function formatMissingBinaryMessage(target, platform, arch) {
  return (
    `skipcap-mcp: could not find platform package "${target.pkg}" for ${platform}-${arch}.\n` +
    `Make sure optional dependencies are installed (avoid --no-optional or --omit=optional).\n` +
    `You can also download the binary directly from ${RELEASES_URL}\n`
  );
}

function signalExitCode(signal) {
  const constants = os.constants && os.constants.signals;
  if (constants && typeof constants[signal] === "number") {
    return 128 + constants[signal];
  }
  return 1;
}

function run(options = {}) {
  const platform = options.platform || process.platform;
  const arch = options.arch || process.arch;
  const args = options.args || process.argv.slice(2);
  const resolveFn = options.resolve || require.resolve;
  const spawnFn = options.spawn || childProcess.spawn;
  const stderr = options.stderr || process.stderr;
  const exitFn = options.exit || process.exit;
  const proc = options.proc || process;

  const target = getPlatformTarget(platform, arch);
  if (!target) {
    stderr.write(formatUnsupportedMessage(platform, arch));
    exitFn(1);
    return null;
  }

  let binaryPath;
  try {
    binaryPath = resolveBinaryPath(target, resolveFn);
  } catch {
    stderr.write(formatMissingBinaryMessage(target, platform, arch));
    exitFn(1);
    return null;
  }

  const child = spawnFn(binaryPath, args, { stdio: "inherit" });
  const forwardedSignals = platform === "win32"
    ? ["SIGINT", "SIGTERM"]
    : ["SIGINT", "SIGTERM", "SIGHUP"];

  const handlers = forwardedSignals.map((sig) => {
    const handler = () => {
      if (child.exitCode === null && child.signalCode === null) {
        // Ignore ESRCH/EPERM when the child exits between the check and kill().
        try {
          child.kill(sig);
        } catch {}
      }
    };
    proc.on(sig, handler);
    return [sig, handler];
  });

  const cleanup = () => {
    for (const [sig, handler] of handlers) {
      proc.removeListener(sig, handler);
    }
  };

  child.on("error", (err) => {
    cleanup();
    stderr.write(`skipcap-mcp: failed to launch ${binaryPath}: ${err.message}\n`);
    stderr.write(`Prebuilt binaries are available at ${RELEASES_URL}\n`);
    exitFn(1);
  });

  child.on("exit", (code, signal) => {
    cleanup();
    if (signal) {
      exitFn(signalExitCode(signal));
      return;
    }
    exitFn(code === null ? 1 : code);
  });

  return child;
}

if (require.main === module) {
  run();
}

module.exports = {
  RELEASES_URL,
  PLATFORM_PACKAGES,
  getPlatformTarget,
  resolveBinaryPath,
  formatUnsupportedMessage,
  formatMissingBinaryMessage,
  run,
};
