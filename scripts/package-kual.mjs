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

async function main() {
  const goBin = findGoBinary();
  console.log(`[package-kual] Using Go: ${goBin}`);

  // 1. Build Vite Legacy ES5 bundle
  console.log('[package-kual] Building Vite Legacy WebKit UI...');
  execSync('npm run build', { cwd: ROOT, stdio: 'inherit' });

  // 2. Cross-compile static pure-Go ARMv7 binary (runs on both armhf/kindlehf & armel Kindles)
  const buildDir = path.join(ROOT, 'release');
  fs.mkdirSync(buildDir, { recursive: true });
  const armBinPath = path.join(buildDir, 'be-server-arm');

  console.log('[package-kual] Cross-compiling static linux/arm GOARM=7 companion server...');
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

  // 3. Package KUAL extension ZIP with LF line endings and POSIX 0755 modes
  const zipPath = path.join(buildDir, 'be-reader-kindle-kual.zip');
  const output = fs.createWriteStream(zipPath);
  const archive = archiver('zip', { zlib: { level: 9 } });

  const done = new Promise((resolve, reject) => {
    output.on('close', resolve);
    archive.on('error', reject);
  });

  archive.pipe(output);

  const BASE = 'extensions/be-reader';

  // KUAL config & menu
  archive.append(toLF(path.join(ROOT, 'kindle/kual/config.xml')), { name: `${BASE}/config.xml` });
  archive.append(toLF(path.join(ROOT, 'kindle/kual/menu.json')), { name: `${BASE}/menu.json` });

  // KUAL shell scripts (LF + executable 0755)
  const scriptsDir = path.join(ROOT, 'kindle/kual/bin');
  for (const fname of fs.readdirSync(scriptsDir)) {
    if (!fname.endsWith('.sh')) continue;
    archive.append(toLF(path.join(scriptsDir, fname)), {
      name: `${BASE}/bin/${fname}`,
      mode: 0o755,
    });
  }

  // Static ARMv7 Go binary (executable 0755)
  archive.file(armBinPath, {
    name: `${BASE}/bin/be-server-arm`,
    mode: 0o755,
  });

  // Mesquite WAF bootstrap files
  archive.append(toLF(path.join(ROOT, 'kindle/mesquite/config.xml')), { name: `${BASE}/mesquite/config.xml` });
  archive.append(toLF(path.join(ROOT, 'kindle/mesquite/index.html')), { name: `${BASE}/mesquite/index.html` });

  // Scriptlets for direct launch from Kindle Library (fw 5.16.x–5.20.x without KUAL)
  const scriptletsDir = path.join(ROOT, 'kindle/scriptlets');
  if (fs.existsSync(scriptletsDir)) {
    for (const fname of fs.readdirSync(scriptletsDir)) {
      if (!fname.endsWith('.sh')) continue;
      archive.append(toLF(path.join(scriptletsDir, fname)), {
        name: `documents/${fname}`,
        mode: 0o755,
      });
    }
  }

  // Built Vite Legacy ES5 WebKit UI assets
  archive.directory(path.join(ROOT, 'dist'), `${BASE}/web`);

  await archive.finalize();
  await done;

  const stat = fs.statSync(zipPath);
  console.log(`[package-kual] Created ${zipPath} (${(stat.size / (1024 * 1024)).toFixed(2)} MB)`);
}

main().catch((err) => {
  console.error('[package-kual] Failed:', err);
  process.exit(1);
});
