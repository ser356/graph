#!/usr/bin/env node
// Selects and downloads the correct prebuilt `graph` binary for the
// current platform on postinstall. Mirrors esbuild's pattern.
//
// SECURITY: only fetches over HTTPS from a fixed GitHub Releases URL and
// verifies the SHA-256 checksum listed in the checksums.txt uploaded by
// GoReleaser. Any mismatch aborts install.

const fs = require("fs");
const path = require("path");
const https = require("https");
const crypto = require("crypto");
const { execSync } = require("child_process");
const pkg = require("./package.json");

const REPO = "ser356/graph";
const VERSION = pkg.version;

// Map (process.platform, process.arch) -> goreleaser asset name.
const MAP = {
  "linux-x64":   `graph_${VERSION}_Linux_amd64.tar.gz`,
  "linux-arm64": `graph_${VERSION}_Linux_arm64.tar.gz`,
  "darwin-x64":  `graph_${VERSION}_Darwin_amd64.tar.gz`,
  "darwin-arm64":`graph_${VERSION}_Darwin_arm64.tar.gz`,
  "win32-x64":   `graph_${VERSION}_Windows_amd64.zip`,
};

const key = `${process.platform}-${process.arch}`;
const asset = MAP[key];
if (!asset) {
  console.error(`graph: unsupported platform ${key}`);
  process.exit(1);
}

const url = `https://github.com/${REPO}/releases/download/v${VERSION}/${asset}`;
const checksumURL = `https://github.com/${REPO}/releases/download/v${VERSION}/checksums.txt`;
const binDir = path.join(__dirname, "bin");
fs.mkdirSync(binDir, { recursive: true });
const archivePath = path.join(binDir, asset);

function fetch(target, dest) {
  return new Promise((resolve, reject) => {
    https.get(target, (res) => {
      if (res.statusCode === 302 || res.statusCode === 301) {
        return fetch(res.headers.location, dest).then(resolve, reject);
      }
      if (res.statusCode !== 200) return reject(new Error(`HTTP ${res.statusCode} for ${target}`));
      const file = fs.createWriteStream(dest);
      res.pipe(file);
      file.on("finish", () => file.close(resolve));
      file.on("error", reject);
    }).on("error", reject);
  });
}

async function main() {
  console.log(`graph: fetching ${asset}`);
  await fetch(url, archivePath);

  // Verify checksum.
  const sums = require("os").tmpdir() + "/graph_checksums.txt";
  await fetch(checksumURL, sums);
  const expected = fs.readFileSync(sums, "utf8")
    .split("\n")
    .map(l => l.trim().split(/\s+/))
    .find(([, name]) => name === asset);
  if (!expected) throw new Error("checksum not found in checksums.txt");
  const actual = crypto.createHash("sha256").update(fs.readFileSync(archivePath)).digest("hex");
  if (actual !== expected[0]) {
    throw new Error(`checksum mismatch: got ${actual}, want ${expected[0]}`);
  }

  // Extract.
  if (asset.endsWith(".zip")) {
    execSync(`cd "${binDir}" && unzip -o "${asset}" graph.exe`, { stdio: "inherit" });
    fs.renameSync(path.join(binDir, "graph.exe"), path.join(binDir, "graph.exe"));
  } else {
    execSync(`cd "${binDir}" && tar -xzf "${asset}" graph`, { stdio: "inherit" });
  }
  fs.unlinkSync(archivePath);

  const binName = process.platform === "win32" ? "graph.exe" : "graph";
  fs.chmodSync(path.join(binDir, binName), 0o755);
  console.log(`graph: installed at ${path.join(binDir, binName)}`);
}

main().catch((err) => {
  console.error("graph install failed:", err.message);
  process.exit(1);
});
