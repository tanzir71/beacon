// Optional developer-only compaction. The app serves checked-in assets without Node or a build.
// Set BEACON_TERSER to an installed terser package path; no dependency is added to the app.
const fs = require('node:fs/promises');
const path = require('node:path');
const { minify } = require(process.env.BEACON_TERSER || 'terser');
(async () => {
  for (const [input, output] of [['app.js', 'assets/app.js'], ['chat.js', 'modules/chat.js'], ['squares.js', 'modules/squares.js'], ['sites.js', 'modules/sites.js'], ['peer-sites.js', 'modules/peer-sites.js'], ['network.js', 'modules/network.js'], ['contacts.js', 'modules/contacts.js'], ['seeds.js', 'modules/seeds.js'], ['bundles.js', 'modules/bundles.js'], ['drills.js', 'modules/drills.js'], ['lighthouse.js', 'modules/lighthouse.js']]) {
  const source = await fs.readFile(path.join(__dirname, 'source', input), 'utf8');
  const script = await minify(source, {
    compress: { defaults: true, join_vars: false, toplevel: false, passes: 2 },
    // Classic lazy scripts share the shell's bindings; only function-local names
    // may be mangled. This also keeps browser diagnostics readable.
    mangle: { toplevel: false, reserved: ['item', 'ownURL', 'status'] },
    keep_fnames: true,
    format: { beautify: false, quote_style: 1, semicolons: true },
  });
  await fs.writeFile(path.join(__dirname, output), script.code + '\n');
  }
  const safetyScript = await fs.readFile(path.join(__dirname, 'source/safety.js'), 'utf8');
  const safetyResult = await minify(safetyScript, {compress:{defaults:true,passes:2},mangle:{toplevel:false},keep_fnames:true});
  await fs.writeFile(path.join(__dirname,'modules/safety.js'),safetyResult.code+'\n');
  const safetyCSS=await fs.readFile(path.join(__dirname,'source/safety.css'),'utf8');await fs.writeFile(path.join(__dirname,'modules/safety.css'),safetyCSS.trim()+'\n');
  const squaresCSS=await fs.readFile(path.join(__dirname,'source/squares.css'),'utf8');await fs.writeFile(path.join(__dirname,'modules/squares.css'),squaresCSS.trim()+'\n');
  const css = await fs.readFile(path.join(__dirname, '../resources/theme.css'), 'utf8') + await fs.readFile(path.join(__dirname, 'source/app.css'), 'utf8');
  await fs.writeFile(path.join(__dirname, 'assets/app.css'), css.replace(/\/\*[\s\S]*?\*\//g, '').replace(/\s*([{};:,])\s*/g, '$1').replace(/;}/g, '}').trim() + '\n');
  const contacts = await fs.readFile(path.join(__dirname, 'source/contacts.css'), 'utf8');
  await fs.writeFile(path.join(__dirname, 'modules/contacts.css'), contacts.replace(/\s*([{};:,])\s*/g, '$1').replace(/;}/g, '}').trim() + '\n');
  const seeds = await fs.readFile(path.join(__dirname, 'source/seeds.css'), 'utf8');
  await fs.writeFile(path.join(__dirname, 'modules/seeds.css'), seeds.replace(/\s*([{};:,])\s*/g, '$1').replace(/;}/g, '}').trim() + '\n');
  const html = await fs.readFile(path.join(__dirname, 'source/index.html'), 'utf8');
  const lighthouse = await fs.readFile(path.join(__dirname, 'source/lighthouse.css'), 'utf8');
  await fs.writeFile(path.join(__dirname, 'modules/lighthouse.css'), lighthouse.replace(/\s*([{};:,])\s*/g, '$1').replace(/;}/g, '}').trim() + '\n');
  const bundles = await fs.readFile(path.join(__dirname, 'source/bundles.css'), 'utf8');
  await fs.writeFile(path.join(__dirname, 'modules/bundles.css'), bundles.replace(/\s*([{};:,])\s*/g, '$1').replace(/;}/g, '}').trim() + '\n');
  const drills = await fs.readFile(path.join(__dirname, 'source/drills.css'), 'utf8');
  await fs.writeFile(path.join(__dirname, 'modules/drills.css'), drills.replace(/\s*([{};:,])\s*/g, '$1').replace(/;}/g, '}').trim() + '\n');
  // Retain bindings: Go renders a complete localized fallback before JavaScript.
  await fs.writeFile(path.join(__dirname, 'assets/index.html'), html.replace(/>\s+</g, '><').trimEnd() + '\n');
  const help = await fs.readFile(path.join(__dirname, 'source/dhcp.html'), 'utf8');
  await fs.writeFile(path.join(__dirname, 'assets/dhcp.html'), help.replace(/>\s+</g, '><').trimEnd() + '\n');
})().catch(error => { console.error(error); process.exitCode = 1; });
