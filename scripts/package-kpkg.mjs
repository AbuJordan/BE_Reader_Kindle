import { execSync } from 'node:child_process';
import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import archiver from 'archiver';

const __filename = fileURLToPath(import.meta.url);
const __dirname = path.dirname(__filename);
const ROOT = path.resolve(__dirname, '..');

function findGoBinary() {
  const candidates = [
    process.env.GO_BIN,
    'go',
    'C:\\Users\\Bullard\\AppData\\Local\\Programs\\go\\bin\\go.exe',
    'C:\\Program Files\\Go\\bin\\go.exe',
  ].filter(Boolean);

  for (const bin of candidates) {
    try {
      execSync(`"${bin}" version`, { stdio: 'ignore' });
      return bin;
    } catch (_) {}
  }
  throw new Error('Go toolchain not found. Install Go or set GO_BIN environment variable.');
}

function toLF(filePath) {
  return Buffer.from(fs.readFileSync(filePath, 'utf8').replace(/\r\n/g, '\n'), 'utf8');
}

function parseSemverTuple(rawVersion) {
  const match = String(rawVersion || '0.2.0').match(/(\d+)\.(\d+)\.(\d+)/);
  if (!match) return [0, 2, 0];
  return [Number(match[1]), Number(match[2]), Number(match[3])];
}

async function main() {
  const pkgJson = JSON.parse(fs.readFileSync(path.join(ROOT, 'package.json'), 'utf8'));
  const versionTuple = parseSemverTuple(pkgJson.version);
  const versionStr = versionTuple.join('.');

  const goBin = findGoBinary();
  console.log(`[package-kpkg] Using Go: ${goBin}`);

  // 1. Build Vite Legacy ES5 bundle
  console.log('[package-kpkg] Building Vite Legacy WebKit UI...');
  execSync('npm run build', { cwd: ROOT, stdio: 'inherit' });

  // 2. Cross-compile static pure-Go ARMv7 binary (compatible with both kindlehf and kindlepw2/armel)
  const buildDir = path.join(ROOT, 'release');
  fs.mkdirSync(buildDir, { recursive: true });
  const armBinPath = path.join(buildDir, 'be-server-arm');

  console.log('[package-kpkg] Cross-compiling static linux/arm GOARM=7 companion server...');
  execSync(
    `"${goBin}" build -trimpath -ldflags="-s -w" -o "${armBinPath}" .`,
    {
      cwd: path.join(ROOT, 'server'),
      stdio: 'inherit',
      env: {
        ...process.env,
        CGO_ENABLED: '0',
        GOOS: 'linux',
        GOARCH: 'arm',
        GOARM: '7',
      },
    }
  );

  // 3. Build KPM v2 manifest + lifecycle scripts
  const pkgId = 'be-reader';
  const platforms = ['kindlehf', 'kindlepw2'];
  const kpkgName = `${pkgId}_${versionStr}_${platforms.join('-')}.kpkg`;
  const kpkgPath = path.join(buildDir, kpkgName);

  const kpmManifest = {
    manifest_version: 2,
    id: pkgId,
    name: 'Bilingual Edition Reader',
    author: 'Bilingual Edition (AbuJordan)',
    description:
      'E-Ink bilingual EPUB and .be reader with tap-to-translate popups, word alignment, downloadable offline dictionaries, AI word analysis, concordance, and Bluetooth synced audiobooks.',
    version: versionTuple,
    dependencies: [],
    supported_platforms: platforms,
  };

  const installSh = [
    '#!/bin/sh',
    'set -e',
    '',
    'DST="/mnt/us/extensions/be-reader"',
    'mkdir -p "$DST/data" "/mnt/us/documents/BilingualEditions"',
    '',
    '# Stop any running companion server before updating',
    'if [ -f "$DST/bin/stop.sh" ]; then',
    '  /bin/sh "$DST/bin/stop.sh" || true',
    'fi',
    '',
    '# Replace code folders cleanly while preserving data/ (account, offline dicts, settings, progress)',
    'for item in bin mesquite web config.xml menu.json; do',
    '  rm -rf "$DST/$item"',
    '  if [ -e "./be-reader/$item" ]; then',
    '    cp -rf "./be-reader/$item" "$DST/$item"',
    '  fi',
    'done',
    'rm -rf ./be-reader',
    '',
    '# Install Library Scriptlets',
    'for sc in BE_Reader.sh BE_Reader_Probe.sh; do',
    '  if [ -f "/mnt/us/documents/$sc" ]; then',
    '    rm -f "/mnt/us/documents/$sc"',
    '    sleep 1',
    '  fi',
    '  if [ -f "./scriptlets/$sc" ]; then',
    '    cp -f "./scriptlets/$sc" "/mnt/us/documents/$sc"',
    '  fi',
    'done',
    'rm -rf ./scriptlets',
    '',
    'echo "Bilingual Edition Reader installed! Drop .be or .epub books into /mnt/us/documents/BilingualEditions/"',
    '',
  ].join('\n');

  const uninstallSh = [
    '#!/bin/sh',
    '',
    'DST="/mnt/us/extensions/be-reader"',
    'if [ -f "$DST/bin/stop.sh" ]; then',
    '  /bin/sh "$DST/bin/stop.sh" || true',
    'fi',
    'if [ -f "$DST/bin/unregister.sh" ]; then',
    '  /bin/sh "$DST/bin/unregister.sh" || true',
    'fi',
    '',
    'echo "Removing Bilingual Edition Reader scriptlets..."',
    'rm -f /mnt/us/documents/BE_Reader.sh /mnt/us/documents/BE_Reader_Probe.sh',
    '',
    'echo "Removing Bilingual Edition Reader extension (books in documents/BilingualEditions are kept)..."',
    'rm -rf "$DST"',
    '',
  ].join('\n');

  const launchSh = [
    '#!/bin/sh',
    'export DISPLAY=:0',
    'exec /bin/sh /mnt/us/extensions/be-reader/bin/start.sh',
    '',
  ].join('\n');

  // 4. Create standard gzipped tar (.kpkg) with strict Unix LF and POSIX 0755 modes
  const output = fs.createWriteStream(kpkgPath);
  const archive = archiver('tar', { gzip: true, gzipOptions: { level: 9 } });

  const done = new Promise((resolve, reject) => {
    output.on('close', resolve);
    archive.on('error', reject);
  });

  archive.pipe(output);

  archive.append(Buffer.from(JSON.stringify(kpmManifest, null, 2) + '\n', 'utf8'), {
    name: 'manifest.json',
    mode: 0o644,
  });
  archive.append(Buffer.from(installSh, 'utf8'), { name: 'install.sh', mode: 0o755 });
  archive.append(Buffer.from(uninstallSh, 'utf8'), { name: 'uninstall.sh', mode: 0o755 });
  archive.append(Buffer.from(launchSh, 'utf8'), { name: 'launch.sh', mode: 0o755 });

  // Extension payload under be-reader/
  archive.append(toLF(path.join(ROOT, 'kindle/kual/config.xml')), { name: 'be-reader/config.xml', mode: 0o644 });
  archive.append(toLF(path.join(ROOT, 'kindle/kual/menu.json')), { name: 'be-reader/menu.json', mode: 0o644 });

  const scriptsDir = path.join(ROOT, 'kindle/kual/bin');
  for (const fname of fs.readdirSync(scriptsDir)) {
    if (!fname.endsWith('.sh')) continue;
    archive.append(toLF(path.join(scriptsDir, fname)), {
      name: `be-reader/bin/${fname}`,
      mode: 0o755,
    });
  }

  archive.file(armBinPath, { name: 'be-reader/bin/be-server-arm', mode: 0o755 });
  archive.append(toLF(path.join(ROOT, 'kindle/mesquite/config.xml')), { name: 'be-reader/mesquite/config.xml', mode: 0o644 });
  archive.append(toLF(path.join(ROOT, 'kindle/mesquite/index.html')), { name: 'be-reader/mesquite/index.html', mode: 0o644 });
  archive.directory(path.join(ROOT, 'dist'), 'be-reader/web');

  // Scriptlets under scriptlets/
  const scriptletsDir = path.join(ROOT, 'kindle/scriptlets');
  if (fs.existsSync(scriptletsDir)) {
    for (const fname of fs.readdirSync(scriptletsDir)) {
      if (!fname.endsWith('.sh')) continue;
      archive.append(toLF(path.join(scriptletsDir, fname)), {
        name: `scriptlets/${fname}`,
        mode: 0o755,
      });
    }
  }

  await archive.finalize();
  await done;

  // 5. Write ready-to-paste manifest.v2.json snippet for KindleModding/repo PRs
  const repoEntrySnippet = {
    [pkgId]: {
      name: kpmManifest.name,
      author: kpmManifest.author,
      description: kpmManifest.description,
      artifacts: [
        {
          url: `packages/${pkgId}/artifacts/${kpkgName}`,
          version: versionTuple,
          dependencies: [],
          supported_platforms: platforms,
        },
      ],
    },
  };
  const snippetPath = path.join(buildDir, 'kpm-manifest.v2.snippet.json');
  fs.writeFileSync(snippetPath, JSON.stringify(repoEntrySnippet, null, 2) + '\n', 'utf8');

  const stat = fs.statSync(kpkgPath);
  console.log(`[package-kpkg] Created ${kpkgPath} (${(stat.size / (1024 * 1024)).toFixed(2)} MB)`);
  console.log(`[package-kpkg] Wrote manifest.v2.json PR snippet -> ${snippetPath}`);
}

main().catch((err) => {
  console.error('[package-kpkg] Failed:', err);
  process.exit(1);
});
