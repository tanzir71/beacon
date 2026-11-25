// Optional asset conversion: render the canonical SVG, then pack real ICO sizes.
// Requires the existing Playwright toolchain and Python Pillow, never at runtime.
const fs = require('node:fs/promises');
const path = require('node:path');
const os = require('node:os');
const cp = require('node:child_process');
const { chromium } = require(process.env.BEACON_PLAYWRIGHT || 'playwright');

(async () => {
  const root = path.join(__dirname, '../..');
  const temporary = await fs.mkdtemp(path.join(os.tmpdir(), 'beacon-favicon-'));
  const raster = path.join(temporary, 'favicon.png');
  let browser;
  try {
    const svg = await fs.readFile(path.join(root, 'assets/favicon.svg'), 'utf8');
    browser = await chromium.launch({ headless: true, ...(process.env.BEACON_CHROMIUM ? { executablePath: process.env.BEACON_CHROMIUM } : {}) });
    const page = await browser.newPage({ viewport: { width: 256, height: 256 }, deviceScaleFactor: 1 });
    await page.route('**/*', route => route.abort());
    await page.setContent('<style>html,body{margin:0}svg{display:block;width:256px;height:256px}</style>' + svg);
    await page.locator('svg').screenshot({ path: raster, omitBackground: true });
    cp.execFileSync(process.env.BEACON_PYTHON || 'python', ['-c', 'import sys; from PIL import Image; Image.open(sys.argv[1]).convert("RGBA").save(sys.argv[2], format="ICO", sizes=[(16,16),(32,32),(48,48)])', raster, path.join(root, 'assets/favicon.ico')], { stdio: 'inherit', windowsHide: true });
    console.log('Generated assets/favicon.ico from the canonical SVG (16, 32, 48px).');
  } finally {
    if (browser) await browser.close();
    // Remove only the known output in this freshly owned temporary directory.
    await fs.rm(raster, { force: true });
    await fs.rmdir(temporary);
  }
})().catch(error => { console.error(error); process.exitCode = 1; });
