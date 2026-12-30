#!/usr/bin/env node
import crypto from "node:crypto";
import fs from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";
import zlib from "node:zlib";

const REPO_URL = "https://github.com/skipcap-api/skipcap-mcp";
const MCPB_FILENAME = "skipcap-mcp.mcpb";
const SEMVER_RE = /^\d+\.\d+\.\d+(?:-[0-9A-Za-z.-]+)?(?:\+[0-9A-Za-z.-]+)?$/;

const TARGETS = [
  {
    goos: "darwin",
    goarch: "arm64",
    npmPkg: "@skipcap/mcp-darwin-arm64",
    os: "darwin",
    cpu: "arm64",
    binary: "skipcap-mcp",
    mcpbEntry: "server/skipcap-mcp-darwin-arm64",
  },
  {
    goos: "darwin",
    goarch: "amd64",
    npmPkg: "@skipcap/mcp-darwin-x64",
    os: "darwin",
    cpu: "x64",
    binary: "skipcap-mcp",
    mcpbEntry: "server/skipcap-mcp-darwin-x64",
  },
  {
    goos: "linux",
    goarch: "amd64",
    npmPkg: "@skipcap/mcp-linux-x64",
    os: "linux",
    cpu: "x64",
    binary: "skipcap-mcp",
    mcpbEntry: "server/skipcap-mcp-linux-x64",
  },
  {
    goos: "linux",
    goarch: "arm64",
    npmPkg: "@skipcap/mcp-linux-arm64",
    os: "linux",
    cpu: "arm64",
    binary: "skipcap-mcp",
    mcpbEntry: "server/skipcap-mcp-linux-arm64",
  },
  {
    goos: "windows",
    goarch: "amd64",
    npmPkg: "@skipcap/mcp-win32-x64",
    os: "win32",
    cpu: "x64",
    binary: "skipcap-mcp.exe",
    mcpbEntry: "server/skipcap-mcp-windows-amd64.exe",
  },
];

// Fixed DOS epoch (1980-01-01 00:00:00) keeps .mcpb ZIP digests reproducible.
const ZIP_DOS_TIME = 0x0000;
const ZIP_DOS_DATE = 0x0021;

const CRC32_TABLE = buildCrc32Table();

function buildCrc32Table() {
  const table = new Uint32Array(256);
  for (let i = 0; i < 256; i += 1) {
    let c = i;
    for (let j = 0; j < 8; j += 1) {
      c = (c & 1) ? (0xedb88320 ^ (c >>> 1)) : (c >>> 1);
    }
    table[i] = c >>> 0;
  }
  return table;
}

function crc32(buf) {
  let c = 0xffffffff;
  for (let i = 0; i < buf.length; i += 1) {
    c = CRC32_TABLE[(c ^ buf[i]) & 0xff] ^ (c >>> 8);
  }
  return (c ^ 0xffffffff) >>> 0;
}

function sha256Hex(buf) {
  return crypto.createHash("sha256").update(buf).digest("hex");
}

function createZip(entries) {
  const localParts = [];
  const centralParts = [];
  let offset = 0;

  for (const entry of entries) {
    const nameBuf = Buffer.from(entry.name, "utf8");
    const dataBuf = Buffer.isBuffer(entry.data) ? entry.data : Buffer.from(entry.data);
    const compressedBuf = zlib.deflateRawSync(dataBuf, { level: 6 });
    const checksum = crc32(dataBuf);
    const unixMode = entry.executable ? 0o100755 : 0o100644;
    const externalAttr = (unixMode << 16) >>> 0;

    const localHeader = Buffer.alloc(30);
    localHeader.writeUInt32LE(0x04034b50, 0);
    localHeader.writeUInt16LE(20, 4);
    localHeader.writeUInt16LE(0, 6);
    localHeader.writeUInt16LE(8, 8);
    localHeader.writeUInt16LE(ZIP_DOS_TIME, 10);
    localHeader.writeUInt16LE(ZIP_DOS_DATE, 12);
    localHeader.writeUInt32LE(checksum, 14);
    localHeader.writeUInt32LE(compressedBuf.length, 18);
    localHeader.writeUInt32LE(dataBuf.length, 22);
    localHeader.writeUInt16LE(nameBuf.length, 26);
    localHeader.writeUInt16LE(0, 28);

    localParts.push(localHeader, nameBuf, compressedBuf);

    const centralHeader = Buffer.alloc(46);
    centralHeader.writeUInt32LE(0x02014b50, 0);
    centralHeader.writeUInt16LE(0x0314, 4);
    centralHeader.writeUInt16LE(20, 6);
    centralHeader.writeUInt16LE(0, 8);
    centralHeader.writeUInt16LE(8, 10);
    centralHeader.writeUInt16LE(ZIP_DOS_TIME, 12);
    centralHeader.writeUInt16LE(ZIP_DOS_DATE, 14);
    centralHeader.writeUInt32LE(checksum, 16);
    centralHeader.writeUInt32LE(compressedBuf.length, 20);
    centralHeader.writeUInt32LE(dataBuf.length, 24);
    centralHeader.writeUInt16LE(nameBuf.length, 28);
    centralHeader.writeUInt16LE(0, 30);
    centralHeader.writeUInt16LE(0, 32);
    centralHeader.writeUInt16LE(0, 34);
    centralHeader.writeUInt16LE(0, 36);
    centralHeader.writeUInt32LE(externalAttr, 38);
    centralHeader.writeUInt32LE(offset, 42);

    centralParts.push(centralHeader, nameBuf);
    offset += localHeader.length + nameBuf.length + compressedBuf.length;
  }

  const centralSize = centralParts.reduce((sum, part) => sum + part.length, 0);
  const endRecord = Buffer.alloc(22);
  endRecord.writeUInt32LE(0x06054b50, 0);
  endRecord.writeUInt16LE(0, 4);
  endRecord.writeUInt16LE(0, 6);
  endRecord.writeUInt16LE(entries.length, 8);
  endRecord.writeUInt16LE(entries.length, 10);
  endRecord.writeUInt32LE(centralSize, 12);
  endRecord.writeUInt32LE(offset, 16);
  endRecord.writeUInt16LE(0, 20);

  return Buffer.concat([...localParts, ...centralParts, endRecord]);
}

function parseArgs(argv) {
  const defaultRepoRoot = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
  const opts = {
    dist: "dist",
    version: "",
    tag: "",
    repoRoot: defaultRepoRoot,
    updateServerJson: false,
  };

  for (let i = 0; i < argv.length; i += 1) {
    const arg = argv[i];
    if (arg === "--update-server-json") {
      opts.updateServerJson = true;
    } else if (arg === "--dist" && i + 1 < argv.length) {
      opts.dist = argv[i + 1];
      i += 1;
    } else if (arg === "--version" && i + 1 < argv.length) {
      opts.version = argv[i + 1];
      i += 1;
    } else if (arg === "--tag" && i + 1 < argv.length) {
      opts.tag = argv[i + 1];
      i += 1;
    } else if (arg === "--repo-root" && i + 1 < argv.length) {
      opts.repoRoot = argv[i + 1];
      i += 1;
    } else {
      throw new Error(`Unknown or incomplete argument: ${arg}`);
    }
  }

  if (!opts.version) {
    throw new Error("Missing required flag: --version <semver>");
  }
  const cleanVersion = opts.version.startsWith("v") ? opts.version.slice(1) : opts.version;
  if (!SEMVER_RE.test(cleanVersion)) {
    throw new Error(`Invalid semver version: ${opts.version}`);
  }
  opts.version = cleanVersion;
  opts.tag = opts.tag || `v${cleanVersion}`;
  opts.dist = path.resolve(opts.dist);
  opts.repoRoot = path.resolve(opts.repoRoot);
  return opts;
}

function loadArtifactsIndex(distDir) {
  const indexPath = path.join(distDir, "artifacts.json");
  if (!fs.existsSync(indexPath)) {
    return null;
  }
  const parsed = JSON.parse(fs.readFileSync(indexPath, "utf8"));
  return Array.isArray(parsed) ? parsed : null;
}

function resolveContainedBinary(realDistDir, candidatePath, expectedName) {
  if (!fs.existsSync(candidatePath)) {
    return null;
  }
  const realCandidate = fs.realpathSync(candidatePath);
  if (!realCandidate.startsWith(`${realDistDir}${path.sep}`)) {
    throw new Error(`Artifact path escapes dist directory: ${candidatePath}`);
  }
  if (path.basename(realCandidate) !== expectedName) {
    throw new Error(`Unexpected binary filename for ${expectedName}: ${realCandidate}`);
  }
  const stat = fs.statSync(realCandidate);
  if (!stat.isFile()) {
    throw new Error(`Artifact path is not a regular file: ${realCandidate}`);
  }
  return realCandidate;
}

function findBinary(distDir, artifactsIndex, target) {
  const realDistDir = fs.realpathSync(distDir);
  if (artifactsIndex) {
    const match = artifactsIndex.find(
      (item) =>
        item &&
        item.type === "Binary" &&
        item.goos === target.goos &&
        item.goarch === target.goarch &&
        typeof item.path === "string",
    );
    if (match) {
      const candidate = path.isAbsolute(match.path)
        ? match.path
        : path.resolve(distDir, "..", match.path);
      const resolved = resolveContainedBinary(realDistDir, candidate, target.binary);
      if (resolved) {
        return resolved;
      }
      const distRelative = path.resolve(distDir, match.path);
      const resolvedRelative = resolveContainedBinary(realDistDir, distRelative, target.binary);
      if (resolvedRelative) {
        return resolvedRelative;
      }
    }
  }

  const direct = resolveContainedBinary(
    realDistDir,
    path.join(distDir, `${target.goos}_${target.goarch}`, target.binary),
    target.binary,
  );
  if (direct) {
    return direct;
  }

  const entries = fs.readdirSync(distDir, { withFileTypes: true });
  const pattern = new RegExp(`(?:^|_)${target.goos}_${target.goarch}(?:_|$)`);
  for (const entry of entries) {
    if (!entry.isDirectory()) {
      continue;
    }
    if (pattern.test(entry.name)) {
      const resolved = resolveContainedBinary(
        realDistDir,
        path.join(distDir, entry.name, target.binary),
        target.binary,
      );
      if (resolved) {
        return resolved;
      }
    }
  }

  throw new Error(
    `Binary not found in ${distDir} for ${target.goos}/${target.goarch} (${target.binary})`,
  );
}

function writeJson(filePath, value) {
  fs.mkdirSync(path.dirname(filePath), { recursive: true });
  fs.writeFileSync(filePath, `${JSON.stringify(value, null, 2)}\n`, "utf8");
}

function stageNpmPackages(repoRoot, distDir, version, resolvedBinaries) {
  const npmRoot = path.join(distDir, "npm");
  fs.rmSync(npmRoot, { recursive: true, force: true });
  fs.mkdirSync(npmRoot, { recursive: true });

  const licenseSrc = path.join(repoRoot, "LICENSE");
  const readmeSrc = path.join(repoRoot, "README.md");

  for (const target of TARGETS) {
    const pkgDir = path.join(npmRoot, target.npmPkg);
    const binDir = path.join(pkgDir, "bin");
    fs.mkdirSync(binDir, { recursive: true });

    const destBinary = path.join(binDir, target.binary);
    fs.copyFileSync(resolvedBinaries.get(target.npmPkg), destBinary);
    fs.chmodSync(destBinary, 0o755);
    fs.copyFileSync(licenseSrc, path.join(pkgDir, "LICENSE"));
    fs.copyFileSync(readmeSrc, path.join(pkgDir, "README.md"));

    writeJson(path.join(pkgDir, "package.json"), {
      name: target.npmPkg,
      version,
      description: `SkipCap MCP server binary for ${target.goos}/${target.goarch}.`,
      license: "MIT",
      author: "SkipCap <support@skipcap.io>",
      homepage: "https://skipcap.io",
      repository: {
        type: "git",
        url: `git+${REPO_URL}.git`,
      },
      os: [target.os],
      cpu: [target.cpu],
      publishConfig: {
        access: "public",
      },
      files: ["bin", "LICENSE", "README.md"],
    });
  }

  const mainSrcDir = path.join(repoRoot, "npm", "skipcap-mcp");
  const mainDestDir = path.join(npmRoot, "skipcap-mcp");
  fs.mkdirSync(path.join(mainDestDir, "bin"), { recursive: true });
  const launcherDest = path.join(mainDestDir, "bin", "skipcap-mcp.js");
  fs.copyFileSync(path.join(mainSrcDir, "bin", "skipcap-mcp.js"), launcherDest);
  fs.chmodSync(launcherDest, 0o755);
  fs.copyFileSync(licenseSrc, path.join(mainDestDir, "LICENSE"));
  fs.copyFileSync(readmeSrc, path.join(mainDestDir, "README.md"));

  const mainPkg = JSON.parse(fs.readFileSync(path.join(mainSrcDir, "package.json"), "utf8"));
  mainPkg.version = version;
  mainPkg.optionalDependencies = Object.fromEntries(
    TARGETS.map((target) => [target.npmPkg, version]),
  );
  writeJson(path.join(mainDestDir, "package.json"), mainPkg);

  return npmRoot;
}

// MCPB platform_overrides only key by OS (not CPU arch), so macOS and Linux
// use small POSIX launchers to dispatch arm64 vs x64 binaries inside the bundle.
function buildDarwinLauncher() {
  return [
    "#!/bin/sh",
    "set -eu",
    'DIR=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)',
    'case "$(uname -m)" in',
    '  arm64) exec "$DIR/skipcap-mcp-darwin-arm64" "$@" ;;',
    '  x86_64) exec "$DIR/skipcap-mcp-darwin-x64" "$@" ;;',
    '  *) echo "skipcap-mcp: unsupported macOS architecture $(uname -m)" >&2; exit 1 ;;',
    "esac",
    "",
  ].join("\n");
}

function buildLinuxLauncher() {
  return [
    "#!/bin/sh",
    "set -eu",
    'DIR=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)',
    'case "$(uname -m)" in',
    '  x86_64|amd64) exec "$DIR/skipcap-mcp-linux-x64" "$@" ;;',
    '  aarch64|arm64) exec "$DIR/skipcap-mcp-linux-arm64" "$@" ;;',
    '  *) echo "skipcap-mcp: unsupported Linux architecture $(uname -m)" >&2; exit 1 ;;',
    "esac",
    "",
  ].join("\n");
}

function buildMcpb(repoRoot, distDir, version, resolvedBinaries) {
  const manifestPath = path.join(repoRoot, "mcpb", "manifest.json");
  const manifest = JSON.parse(fs.readFileSync(manifestPath, "utf8"));
  manifest.version = version;

  const entries = [
    { name: "LICENSE", data: fs.readFileSync(path.join(repoRoot, "LICENSE")), executable: false },
    {
      name: "manifest.json",
      data: Buffer.from(`${JSON.stringify(manifest, null, 2)}\n`, "utf8"),
      executable: false,
    },
    {
      name: "server/darwin-launcher.sh",
      data: Buffer.from(buildDarwinLauncher(), "utf8"),
      executable: true,
    },
    {
      name: "server/linux-launcher.sh",
      data: Buffer.from(buildLinuxLauncher(), "utf8"),
      executable: true,
    },
    ...TARGETS.map((target) => ({
      name: target.mcpbEntry,
      data: fs.readFileSync(resolvedBinaries.get(target.npmPkg)),
      executable: true,
    })),
  ];

  const zipBuf = createZip(entries);
  const mcpbPath = path.join(distDir, MCPB_FILENAME);
  fs.writeFileSync(mcpbPath, zipBuf);
  return { mcpbPath, sha256: sha256Hex(zipBuf) };
}

function updateChecksums(distDir, mcpbSha256) {
  const checksumsPath = path.join(distDir, "checksums.txt");
  const existingLines = fs.existsSync(checksumsPath)
    ? fs.readFileSync(checksumsPath, "utf8").split(/\r?\n/)
    : [];
  const filtered = existingLines.filter(
    (line) => line.length > 0 && !line.endsWith(`  ${MCPB_FILENAME}`),
  );
  filtered.push(`${mcpbSha256}  ${MCPB_FILENAME}`);
  fs.writeFileSync(checksumsPath, `${filtered.join("\n")}\n`, "utf8");
  return checksumsPath;
}

function updateServerManifest(repoRoot, distDir, version, tag, mcpbSha256, alsoUpdateRepo) {
  const srcPath = path.join(repoRoot, "server.json");
  const server = JSON.parse(fs.readFileSync(srcPath, "utf8"));
  server.version = version;

  if (Array.isArray(server.packages)) {
    for (const pkg of server.packages) {
      if (pkg.registryType === "npm") {
        pkg.version = version;
      } else if (pkg.registryType === "mcpb") {
        pkg.version = version;
        pkg.identifier = `${REPO_URL}/releases/download/${tag}/${MCPB_FILENAME}`;
        pkg.fileSha256 = mcpbSha256;
      }
    }
  }

  const distServerPath = path.join(distDir, "server.json");
  writeJson(distServerPath, server);
  if (alsoUpdateRepo) {
    writeJson(srcPath, server);
  }
  return distServerPath;
}

function main() {
  const opts = parseArgs(process.argv.slice(2));
  const artifactsIndex = loadArtifactsIndex(opts.dist);
  const resolvedBinaries = new Map();
  for (const target of TARGETS) {
    resolvedBinaries.set(target.npmPkg, findBinary(opts.dist, artifactsIndex, target));
  }

  const npmRoot = stageNpmPackages(opts.repoRoot, opts.dist, opts.version, resolvedBinaries);
  const { mcpbPath, sha256 } = buildMcpb(opts.repoRoot, opts.dist, opts.version, resolvedBinaries);
  const checksumsPath = updateChecksums(opts.dist, sha256);
  const serverJsonPath = updateServerManifest(
    opts.repoRoot,
    opts.dist,
    opts.version,
    opts.tag,
    sha256,
    opts.updateServerJson,
  );

  process.stdout.write(
    `${JSON.stringify({ version: opts.version, tag: opts.tag, npmRoot, mcpbPath, mcpbSha256: sha256, checksumsPath, serverJsonPath }, null, 2)}\n`,
  );
}

main();
