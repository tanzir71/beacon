// Test-only API fixtures use the same Go renderer and catalogs as the app.
const cp = require('node:child_process');
const fs = require('node:fs/promises');
const path = require('node:path');
const data = JSON.parse(cp.execFileSync('go', ['run', './scripts/uifixture'], { cwd: path.join(__dirname, '../../..'), encoding: 'utf8', windowsHide: true }));
async function fixtureAsset(name, request) {
  if (name === 'index.html') {
    const query = new URL(request.url, 'http://fixture.test').searchParams.get('lang');
    const locale = query === 'bn' || query !== 'en' && request.headers['accept-language']?.startsWith('bn') ? 'bn' : 'en';
    return Buffer.from(data.pages[locale]);
  }
  if (name === 'i18n/en.json' || name === 'i18n/bn.json') return Buffer.from(JSON.stringify(data.catalogs[name.slice(5, 7)]));
  if (name === 'i18n/paths/en.json' || name === 'i18n/paths/bn.json') return Buffer.from(JSON.stringify(data.paths[name.slice(11, 13)]));
  const contactLocale = /^i18n\/contacts\/(en|bn)\.json$/.exec(name);
  if (contactLocale) return Buffer.from(JSON.stringify(data.contacts[contactLocale[1]]));
  const seedLocale = /^i18n\/seeds\/(en|bn)\.json$/.exec(name);
  if (seedLocale) return Buffer.from(JSON.stringify(data.seeds[seedLocale[1]]));
  const deliveryLocale = /^i18n\/delivery\/(en|bn)\.json$/.exec(name);
  if (deliveryLocale) return Buffer.from(JSON.stringify(data.delivery[deliveryLocale[1]]));
  const bundleLocale = /^i18n\/bundles\/(en|bn)\.json$/.exec(name);
  if (bundleLocale) return Buffer.from(JSON.stringify(data.bundles[bundleLocale[1]]));
  const drillLocale = /^i18n\/drills\/(en|bn)\.json$/.exec(name);
  if (drillLocale) return Buffer.from(JSON.stringify(data.drills[drillLocale[1]]));
  if (['chat.js', 'sites.js', 'network.js', 'contacts.js', 'contacts.css', 'seeds.js', 'seeds.css', 'bundles.js', 'bundles.css', 'drills.js', 'drills.css'].includes(name)) return fs.readFile(path.join(__dirname, 'modules', name));
  if (name === 'beam.svg') return fs.readFile(path.join(__dirname, '../resources', name));
  if (['anek-latin.woff2', 'jetbrains-mono.woff2', 'OFL-Anek-Latin.txt', 'OFL-JetBrains-Mono.txt'].includes(name)) return fs.readFile(path.join(__dirname, '../resources/fonts', name));
  if (['app.js', 'app.css'].includes(name)) return fs.readFile(path.join(__dirname, 'assets', name));
  return null;
}
module.exports = { fixtureAsset };
