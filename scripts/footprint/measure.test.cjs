const assert = require('node:assert/strict');
const test = require('node:test');
const fs = require('node:fs/promises');
const os = require('node:os');
const { parseResident, checkServices, checkPeople, summarize, run } = require('./measure.cjs');

test('resident parsing refuses absent, negative, overflow and zero samples', () => {
  assert.equal(parseResident('linux', 'Name:\tbeacon\nVmRSS:\t12345 kB\n'), 12345 * 1024);
  assert.equal(parseResident('win32', ' 12345678\r\n'), 12345678);
  for (const [platform, value] of [['linux', 'VmSize: 100 kB'], ['linux', 'VmRSS: -1 kB'], ['linux', 'VmRSS: 0 kB'], ['linux', 'VmRSS: 99999999999999999 kB'], ['win32', ''], ['win32', '-5'], ['win32', '0'], ['win32', '1\n2'], ['darwin', '123']]) assert.throws(() => parseResident(platform, value));
});

test('service counters cannot hide a recovering, restarted or absent area', () => {
  const services = Object.fromEntries(['sites', 'links', 'events', 'ui'].map(name => [name, { Enabled: true, State: 'running', Starts: 1, Failures: 0 }]));
  checkServices(services);
  for (const update of [{ State: 'backoff' }, { Starts: 2 }, { Failures: 1 }, { Enabled: false }]) assert.throws(() => checkServices({ ...services, links: { ...services.links, ...update } }));
  assert.throws(() => checkServices({ sites: services.sites }));
});

test('an idle supervisor does not prove a real Links host is ready', () => {
  const people = { available: true, discovery_available: true, identity: { public_key: 'a'.repeat(64) }, people: [] };
  checkPeople(people, 'lan');
  assert.throws(() => checkPeople({ ...people, discovery_available: false }, 'lan'));
  assert.throws(() => checkPeople({ ...people, available: false }, 'lan'));
  assert.throws(() => checkPeople({ ...people, identity: {} }, 'lan'));
  checkPeople({ ...people, discovery_available: false }, 'loopback');
  assert.throws(() => checkPeople(people, 'loopback'));
});

test('the report distinguishes recorded peaks, median and final residency', () => {
  assert.deepEqual(summarize([100, 300, 200, 400]), { minimum: 100, median: 250, maximum: 400, final: 400 });
  assert.throws(() => summarize([]));
});

test('a real child startup failure is joined and its owned fixture is removed', async () => {
  const roots = async () => (await fs.readdir(os.tmpdir())).filter(name => name.startsWith('beacon-footprint-')).sort();
  const before = await roots();
  // Node is deliberately not a Beacon executable and exits on the serve input.
  await assert.rejects(run({ binary: process.execPath, profile: 'lan', seconds: '10', warmup: '1' }));
  assert.deepEqual(await roots(), before);
});
