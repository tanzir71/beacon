// S4: observe an owned, compiled production process, never the observer's RSS.
const assert = require('node:assert/strict');
const fs = require('node:fs/promises');
const os = require('node:os');
const path = require('node:path');
const crypto = require('node:crypto');
const { spawn, execFile } = require('node:child_process');
const { promisify, parseArgs } = require('node:util');
const execute = promisify(execFile);
const delay = ms => new Promise(resolve => setTimeout(resolve, ms));
const memoryLimit = 60 * 1024 * 1024;

function parseResident(platform, value) {
  const match = platform === 'linux' ? /^VmRSS:\s+(\d+) kB\s*$/m.exec(value) : platform === 'win32' ? /^\s*(\d+)\s*$/.exec(value) : null;
  const bytes = match ? Number(match[1]) * (platform === 'linux' ? 1024 : 1) : NaN;
  assert.ok(Number.isSafeInteger(bytes) && bytes > 0, 'resident memory is absent, invalid or unsupported');
  return bytes;
}

async function resident(pid) {
  assert.ok(Number.isSafeInteger(pid) && pid > 0, 'only an owned child PID may be sampled');
  if (process.platform === 'linux') return parseResident('linux', await fs.readFile(`/proc/${pid}/status`, 'utf8'));
  if (process.platform === 'win32') {
    const { stdout } = await execute('powershell.exe', ['-NoProfile', '-NonInteractive', '-Command', `(Get-Process -Id ${pid} -ErrorAction Stop).WorkingSet64`], { windowsHide: true, timeout: 5000 });
    return parseResident('win32', stdout);
  }
  throw new Error('S4 residency is supported on Linux and Windows; cross-build proof is separate');
}

function checkServices(services) {
  for (const name of ['sites', 'links', 'events', 'ui']) {
    const value = services?.[name];
    assert.ok(value?.Enabled === true && value.State === 'running' && value.Starts === 1 && value.Failures === 0, `${name} must be running without a failed/restarted invocation`);
  }
}

function checkPeople(value, profile) {
  assert.ok(value?.available === true && /^[a-f0-9]{64}$/i.test(value.identity?.public_key), 'the actual installation identity must be available');
  assert.equal(value.discovery_available, profile === 'lan', 'Links readiness does not match the measured profile');
  assert.ok(Array.isArray(value.people) && value.people.every(person => person.legacy), 'the isolated idle profile must not have an authenticated remote peer');
}

function summarize(values) {
  assert.ok(values.length && values.every(value => Number.isSafeInteger(value) && value > 0), 'samples must be positive byte counts');
  const sorted = [...values].sort((a, b) => a - b), middle = Math.floor(sorted.length / 2);
  return { minimum: sorted[0], median: sorted.length % 2 ? sorted[middle] : (sorted[middle - 1] + sorted[middle]) / 2, maximum: sorted.at(-1), final: values.at(-1) };
}

async function run(values) {
  assert.ok(values.binary && path.isAbsolute(values.binary), '--binary must be an absolute built executable path');
  assert.ok(['lan', 'loopback', 'skeleton'].includes(values.profile), '--profile must be lan, loopback or skeleton');
  const seconds = Number(values.seconds || 300), warmup = Number(values.warmup || 5);
  assert.ok(Number.isSafeInteger(seconds) && seconds >= 10 && seconds <= 3600 && Number.isSafeInteger(warmup) && warmup >= 1 && warmup <= 60, 'invalid measurement duration');
  const binary = await fs.realpath(values.binary);
  const directory = await fs.mkdtemp(path.join(os.tmpdir(), 'beacon-footprint-'));
  const sites = path.join(directory, 'sites'), stateDirectory = path.join(directory, 'state');
  let child, exitInfo, report, address, addressError, terminationRequested = false, stdout = '';
  let completion;
  try {
    await fs.mkdir(sites); await fs.mkdir(stateDirectory);
    const expected = new Map();
    for (let index = 0; index < 50; index++) {
      const slug = `app-${String(index).padStart(2, '0')}`, body = `<!DOCTYPE html><title>S4 ${index}</title><h1>Footprint app ${index}</h1>`;
      await fs.mkdir(path.join(sites, slug));
      await fs.writeFile(path.join(sites, slug, 'index.html'), body);
      expected.set(slug, body);
    }
    const config = path.join(directory, 'config.toml'), state = path.join(stateDirectory, 'state.json');
    await fs.writeFile(config, '[people]\ndisplay_name = "Footprint sample"\n[network.discovery]\nmdns = true\nmdns_name = "beacon"\ntailscale = false\n[network.updates]\ncheck = false\n');
    child = spawn(binary, ['serve', '--listen', values.profile === 'loopback' ? '127.0.0.1:0' : '0.0.0.0:0', '--root', sites, '--state', state, '--config', config], { windowsHide: true, stdio: ['ignore', 'pipe', 'pipe'] });
    child.stdout.on('data', data => {
      stdout = (stdout + data).slice(-8192);
      const match = /Beacon is ready at (http:\/\/[^\s]+)/.exec(stdout);
      if (match) {
        try {
          const candidate = new URL(match[1]);
          assert.ok(['localhost', '127.0.0.1', '[::1]'].includes(candidate.hostname), 'readiness must identify a local HTTP listener');
          candidate.hostname = '127.0.0.1';
          address = candidate.origin;
        } catch (error) { addressError = error; }
      }
    });
    // Drain diagnostics without printing potentially private runtime observations.
    child.stderr.on('data', () => {});
    completion = new Promise(resolve => {
      child.on('error', () => { exitInfo = { code: null, signal: null }; resolve(exitInfo); });
      child.on('close', (code, signal) => { exitInfo = { code, signal }; resolve(exitInfo); });
    });
    const get = async endpoint => {
      assert.equal(exitInfo, undefined, 'the observed process exited');
      const response = await fetch(address + endpoint, { signal: AbortSignal.timeout(5000), redirect: 'error' });
      assert.equal(response.status, 200, 'application response is unavailable');
      return response;
    };
    const validate = async () => {
      // The historical foreground CLI predates runtime integration and serves
      // Sites directly. It cannot supply the current four-service evidence.
      if (values.profile !== 'skeleton') checkServices(await (await get('/_beacon/api/services')).json());
      const apps = await (await get('/_beacon/api/apps')).json();
      assert.equal(apps.length, 50, 'all fifty actual Sites entries must be present');
      if (values.profile !== 'skeleton') {
        const { stdout: snapshot } = await execute(binary, ['people', 'list', '--state', state], { windowsHide: true, timeout: 5000, maxBuffer: 1024 * 1024 });
        const people = JSON.parse(snapshot);
        checkPeople(people, values.profile);
        const { stdout: conversation } = await execute(binary, ['messages', 'list', '--peer', people.identity.public_key, '--state', state], { windowsHide: true, timeout: 5000, maxBuffer: 1024 * 1024 });
        assert.ok(Array.isArray(JSON.parse(conversation).messages), 'the actual Events store must answer the conversation API');
      }
    };
    const readyDeadline = performance.now() + 15000;
    let ready = false;
    while (!ready && performance.now() < readyDeadline) {
      if (addressError) throw addressError;
      assert.equal(exitInfo, undefined, 'application exited before readiness');
      if (address) { try { await validate(); ready = true; } catch {} }
      if (!ready) await delay(20);
    }
    assert.ok(ready, 'the actual application did not establish all required services');
    let requests = 0;
    const requestSite = async () => {
      const index = requests % 50;
      const body = await (await get(`/app-${String(index).padStart(2, '0')}/`)).text();
      assert.ok(body.includes(`Footprint app ${index}`), 'fixture response changed');
      requests++;
      await delay(10);
    };
    const warmupDeadline = performance.now() + warmup * 1000;
    while (performance.now() < warmupDeadline) await requestSite();
    requests = 0;
    const started = performance.now(), samples = [];
    let nextSample = started, nextProgress = started + 30000, nextValidation = started;
    while (performance.now() - started < seconds * 1000) {
      await requestSite();
      if (performance.now() >= nextSample) {
        samples.push({ elapsed_seconds: (performance.now() - started) / 1000, bytes: await resident(child.pid) });
        nextSample += 1000;
      }
      if (performance.now() >= nextValidation) { await validate(); nextValidation += 15000; }
      if (performance.now() >= nextProgress) {
        process.stderr.write(`S4 ${values.profile}: ${Math.floor((performance.now() - started) / 1000)}s, child RSS ${samples.at(-1).bytes} bytes\n`);
        nextProgress += 30000;
      }
    }
    samples.push({ elapsed_seconds: (performance.now() - started) / 1000, bytes: await resident(child.pid) });
    await validate();
    const actualSlugs = (await fs.readdir(sites)).sort();
    assert.deepEqual(actualSlugs, [...expected.keys()].sort(), 'the application changed its site directory');
    for (const [slug, body] of expected) {
      assert.deepEqual(await fs.readdir(path.join(sites, slug)), ['index.html'], 'the application wrote inside a site');
      assert.equal(await fs.readFile(path.join(sites, slug, 'index.html'), 'utf8'), body, 'the application changed a site file');
    }
    const stats = summarize(samples.map(sample => sample.bytes));
    report = { profile: values.profile, platform: process.platform, arch: process.arch, node_version: process.version, binary_sha256: crypto.createHash('sha256').update(await fs.readFile(binary)).digest('hex'), binary_bytes: (await fs.stat(binary)).size, fixture_sites: 50, warmup_seconds: warmup, requested_seconds: seconds, elapsed_seconds: samples.at(-1).elapsed_seconds, requests, samples, rss_bytes: stats, first_minute_rss_bytes: summarize(samples.filter(sample => sample.elapsed_seconds <= 60).map(sample => sample.bytes)), retained_limit_bytes: memoryLimit, five_minute_floor_satisfied: values.profile === 'lan' && seconds >= 300 ? stats.final < memoryLimit : null, sites_unchanged: true, services_without_restarts: values.profile === 'skeleton' ? null : true, discovery_expected: values.profile === 'lan', storage_available_verified: values.profile === 'skeleton' ? null : true, gc_environment: { GOGC: process.env.GOGC || 'default', GOMEMLIMIT: process.env.GOMEMLIMIT || 'default', GOMAXPROCS: process.env.GOMAXPROCS || 'automatic' } };
  } finally {
    if (child && !exitInfo) {
      terminationRequested = child.kill(process.platform === 'win32' ? 'SIGTERM' : 'SIGINT');
      let timer;
      try { await Promise.race([completion, new Promise((_, reject) => { timer = setTimeout(() => { child.kill('SIGKILL'); reject(new Error('owned application failed to stop')); }, 10000); })]); }
      finally { clearTimeout(timer); }
    }
    const relative = path.relative(await fs.realpath(os.tmpdir()), await fs.realpath(directory));
    assert.ok(relative && relative !== '..' && !relative.startsWith('..' + path.sep) && !path.isAbsolute(relative) && path.basename(directory).startsWith('beacon-footprint-'), 'fixture cleanup must remain inside its owned temporary root');
    await fs.rm(directory, { recursive: true });
  }
  report.shutdown = process.platform === 'win32' ? 'owned process terminated after observation; not a graceful-shutdown proof' : exitInfo?.code === 0 ? 'SIGINT joined with exit 0' : 'unexpected exit';
  assert.ok(terminationRequested, 'the application exited before the observer requested shutdown');
  assert.ok(process.platform === 'win32' || exitInfo?.code === 0, 'application did not shut down cleanly');
  if (values.output) {
    await fs.writeFile(values.output, JSON.stringify(report, null, 2) + '\n');
    process.stdout.write(JSON.stringify({ profile: report.profile, seconds: report.elapsed_seconds, binary_sha256: report.binary_sha256, rss_bytes: report.rss_bytes, five_minute_floor_satisfied: report.five_minute_floor_satisfied, sites_unchanged: report.sites_unchanged }, null, 2) + '\n');
  }
  else process.stdout.write(JSON.stringify(report, null, 2) + '\n');
  assert.notEqual(report.five_minute_floor_satisfied, false, 'full-application final RSS exceeds the retained 60 MiB floor');
  return report;
}

module.exports = { parseResident, checkServices, checkPeople, summarize, run };
if (require.main === module) {
  const { values } = parseArgs({ options: Object.fromEntries(['binary', 'profile', 'seconds', 'warmup', 'output'].map(name => [name, { type: 'string' }])) });
  run(values).catch(error => { console.error('S4 footprint failed:', error.message); process.exitCode = 1; });
}
