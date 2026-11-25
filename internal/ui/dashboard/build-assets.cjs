// Optional developer-only compaction. The app serves checked-in assets without Node or a build.
// Set BEACON_TERSER to an installed terser package path; no dependency is added to the app.
const fs = require('node:fs/promises');
const path = require('node:path');
const { minify } = require(process.env.BEACON_TERSER || 'terser');
(async () => {
  const source = await fs.readFile(path.join(__dirname, 'source/app.js'), 'utf8');
  const script = await minify(source, {
    compress: { defaults: true, join_vars: false, toplevel: false, passes: 2 },
    mangle: { toplevel: true, reserved: ['EN', 'BN', 'apps', 'sendingMessage', 'item', 'ownURL', 'status', 'warningDismiss', 'dismissedWarningText'] },
    keep_fnames: true,
    format: { beautify: true, width: 1e6, indent_level: 0, quote_style: 1, semicolons: false },
  });
  await fs.writeFile(path.join(__dirname, 'assets/app.js'), script.code + '\n');
  const css = await fs.readFile(path.join(__dirname, 'source/app.css'), 'utf8');
  await fs.writeFile(path.join(__dirname, 'assets/app.css'), css.replace(/\/\*[\s\S]*?\*\//g, '').replace(/\s*([{};:,])\s*/g, '$1').replace(/;}/g, '}').trim() + '\n');
  const html = await fs.readFile(path.join(__dirname, 'source/index.html'), 'utf8');
  // Plain localized controls/copy are filled from EN/BN at startup; fallback stays in source.
  const localized = html.replace(/(<(p|button|label)\b[^>]*\bdata-i18n="[^"]+"[^>]*>)[^<]*(<\/\2>)/g, '$1$3');
  await fs.writeFile(path.join(__dirname, 'assets/index.html'), localized.replace(/>\s+</g, '><').trimEnd() + '\n');
})().catch(error => { console.error(error); process.exitCode = 1; });
