// Regenerate checked-in desktop assets from the canonical Beam SVG. These
// development-only tools are never needed to build or run Beacon.
const fs = require('node:fs/promises');
const path = require('node:path');
const os = require('node:os');
const cp = require('node:child_process');
const { chromium } = require(process.env.BEACON_PLAYWRIGHT || 'playwright');

(async () => {
  const root = path.resolve(__dirname, '../..');
  const temporary = await fs.mkdtemp(path.join(os.tmpdir(), 'beacon-appicons-'));
  const raster = path.join(temporary, 'beam.png');
  const icons = path.join(root, 'packaging/icons');
  let browser;
  try {
    await fs.mkdir(icons, { recursive: true });
    const svg = await fs.readFile(path.join(root, 'assets/favicon.svg'), 'utf8');
    browser = await chromium.launch({ headless: true, ...(process.env.BEACON_CHROMIUM ? { executablePath: process.env.BEACON_CHROMIUM } : {}) });
    const page = await browser.newPage({ viewport: { width: 1024, height: 1024 }, deviceScaleFactor: 1 });
    await page.route('**/*', route => route.abort());
    await page.setContent('<style>html,body{margin:0}svg{display:block;width:1024px;height:1024px}</style>' + svg);
    await page.locator('svg').screenshot({ path: raster, omitBackground: true });
    cp.execFileSync(process.env.BEACON_PYTHON || 'python', ['-c', [
      'import sys; from pathlib import Path; from PIL import Image',
      'image=Image.open(sys.argv[1]).convert("RGBA"); out=Path(sys.argv[2])',
      'image.save(out/"beacon.ico", format="ICO", sizes=[(n,n) for n in (16,24,32,48,64,128,256)])',
      'image.save(out/"beacon.icns", format="ICNS")',
      'image.resize((256,256),Image.Resampling.LANCZOS).save(out/"beacon.png")',
    ].join('\n'), raster, icons], { stdio: 'inherit', windowsHide: true });
    await fs.writeFile(path.join(icons, 'beacon.svg'), svg);
    const windres = process.env.BEACON_WINDRES || 'windres';
    for (const [arch, target] of [['amd64', 'x86_64-w64-mingw32'], ['arm64', 'aarch64-w64-mingw32']]) {
      const output = path.join(root, 'cmd/beacon', `beacon_windows_${arch}.syso`);
      cp.execFileSync(windres, ['--input=beacon.rc', '--output-format=coff', `--target=${target}`, `--output=${output}`], { cwd: path.join(root, 'packaging/windows'), stdio: 'inherit', windowsHide: true });
      // Resource COFFs contain no executable code or version-dependent state.
      // Normalize the COFF timestamp so regeneration is deterministic.
      const object = await fs.readFile(output);
      const machine = arch === 'amd64' ? 0x8664 : 0xaa64;
      if (object.length < 20 || object.readUInt16LE(0) !== machine) throw new Error(`Invalid ${arch} resource object`);
      object.writeUInt32LE(0, 4);
      await fs.writeFile(output, object);
    }
    console.log('Generated Beam ICO, ICNS, PNG, SVG and Windows amd64/arm64 icon resources.');
  } finally {
    if (browser) await browser.close();
    await fs.rm(raster, { force: true });
    await fs.rmdir(temporary);
  }
})().catch(error => { console.error(error); process.exitCode = 1; });
