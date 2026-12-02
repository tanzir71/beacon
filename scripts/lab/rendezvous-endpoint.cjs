// Three real production apps on separate /24s. Clients can route only to B,
// never each other. Shared files contain public invitations and results only.
const assert = require('node:assert/strict');
const fs = require('node:fs');
const cp = require('node:child_process');
const path = require('node:path');
const net = require('node:net');
const zlib = require('node:zlib');

main().catch(error => { console.error(error.stack || error); process.exitCode = 1; });

async function main() {
  const role = process.argv[2];
  assert.ok(['a', 'b', 'c'].includes(role));
  const route = (destination, gateway) => cp.execFileSync('python3', ['/lab-bin/wan-route.py', destination, gateway], { stdio: 'inherit', timeout: 5000 });
  route(process.argv[3], process.argv[4]);
  if (role === 'b') route('10.86.3.0/24', '10.86.2.254');
  const control = '/lab-control';
  const directory = '/lab-state';
  const binary = '/lab-bin/beacon';
  fs.mkdirSync(directory, { recursive: true, mode: 0o700 });
  const state = path.join(directory, 'state.json');
  const config = path.join(directory, 'config.toml');
  const originalConfig = Buffer.from(`[people]\ndisplay_name = "Rendezvous lab ${role}"\nlanguage = "en"\n[messages]\ndelivery_mode = "internet"\n[network.discovery]\nmdns = false\ntailscale = false\n[network.updates]\ncheck = false\n`);
  fs.writeFileSync(config, originalConfig, { mode: 0o600, flag: 'wx' });
  const logPath = path.join(directory, 'beacon.log');
  const log = fs.openSync(logPath, 'wx', 0o600);
  const daemon = cp.spawn(binary, ['serve', '--config', config, '--state', state, '--listen', '0.0.0.0:0'], { stdio: ['ignore', log, log] });
  const probe = net.createServer(socket => socket.end('beacon-rendezvous-route'));
  let stopped = false;
  let canceled = false;
  const finished = new Promise((resolve, reject) => {
    daemon.once('error', reject);
    daemon.once('exit', (code, signal) => { stopped = true; resolve({ code, signal }); });
  });
  const stop = () => { canceled = true; daemon.kill('SIGTERM'); };
  process.on('SIGTERM', stop);
  process.on('SIGINT', stop);
  const deadline = Date.now() + 120000;
  const cli = (...args) => JSON.parse(cp.execFileSync(binary, [...args, '--state', state], { encoding: 'utf8', timeout: 7000, maxBuffer: 1024 * 1024 }));
  const write = (name, value) => {
    const target = path.join(control, name);
    const temporary = target + '.' + role + '.tmp';
    fs.writeFileSync(temporary, JSON.stringify(value), { flag: 'wx', mode: 0o600 });
    fs.renameSync(temporary, target);
  };
  const read = name => {
    const file = path.join(control, name);
    if (!fs.existsSync(file)) return null;
    assert.ok(fs.statSync(file).size <= 64 * 1024);
    return JSON.parse(fs.readFileSync(file, 'utf8'));
  };
  const wait = async (label, check, limit = deadline) => {
    let last;
    while (Date.now() < limit) {
      if (canceled || stopped) throw new Error('application stopped while waiting for ' + label);
      try { const result = await check(); if (result) return result; } catch (error) { last = error; }
      await new Promise(resolve => setTimeout(resolve, 100));
    }
    throw new Error(label + ' did not complete' + (last ? ': ' + last.message : ''));
  };
  const tcpProbe = (host, port) => new Promise(resolve => {
    const socket = net.createConnection({ host, port });
    let done = false;
    const finish = value => { if (!done) { done = true; socket.destroy(); resolve(value); } };
    socket.setTimeout(500, () => finish(false));
    socket.once('error', () => finish(false));
    socket.once('data', data => finish(data.toString() === 'beacon-rendezvous-route'));
  });
  // Only inspect our fixture's own publication here; each client subsequently
  // runs the production Go acceptance command to verify signature and binding.
  const inspectInvite = invitation => {
    assert.ok(invitation.text.startsWith('beacon:invite:v1:') && invitation.text.length <= 2200);
    const event = JSON.parse(zlib.inflateSync(Buffer.from(invitation.text.slice('beacon:invite:v1:'.length), 'base64url'), {maxOutputLength: 16384}));
    return JSON.parse(event.content);
  };
  try {
    await new Promise((resolve, reject) => { probe.once('error', reject); probe.listen(0, '0.0.0.0', resolve); });
    const identity = await wait('production readiness', () => cli('people', 'identity'), Date.now() + 15000);
    assert.match(identity.public_key, /^[a-f0-9]{64}$/);
    const initial = await wait('ordinary session owner', () => {
      const value = cli('network', 'lighthouse', 'status');
      return value.available && value;
    }, Date.now() + 5000);
    assert.equal(initial.enabled, false);
    assert.equal(initial.active, false);
    assert.equal(initial.connection_limit, 32);
    const before = cli('network', 'paths');
    assert.equal(before.lan.allowed, false);
    assert.equal(before.dialing.connected_peers, 0);
    assert.equal(before.dialing.counts.signed_record, 0);
    write(role + '-public.json', { public_key: identity.public_key, probe_port: probe.address().port });
    let paths;
    let facts;
    if (role === 'b') {
      cli('network', 'lighthouse', 'start', '--role', 'rendezvous', '--confirm', 'rendezvous');
      facts = await wait('actual signed rendezvous publication', () => {
        const value = cli('network', 'lighthouse', 'status');
        return value.active && value.wan_allowed && value.connection_limit === 512 && value;
      }, Date.now() + 5000);
      const invitation = cli('people', 'invite', '--format', 'qr');
      assert.deepEqual(inspectInvite(invitation).roles, ['rendezvous']);
      write('lighthouse-invite.json', { invite: invitation.text, public_key: identity.public_key });
      await wait('first client registered over WAN', () => cli('network', 'lighthouse', 'status').records.imported >= 1);
      write('first-registered.json', { registered: true });
      await wait('third node learned first client through rendezvous', () => read('c-discovered.json'));
      await wait('client attempted an unaccepted personal message', () => read('a-private-attempt.json'));
      assert.deepEqual(cli('messages', 'list', '--peer', read('a-public.json').public_key).messages, [], 'directory consent accepted a personal message');
      assert.deepEqual(cli('people', 'list').contacts, [], 'directory registration created a human contact');
      paths = cli('network', 'paths');
      assert.equal(paths.dialing.lan_peers, 0);
      assert.ok(paths.dialing.records.imported >= 2);
      cli('network', 'lighthouse', 'stop');
      const ended = await wait('revoked role joined and restored 32 slots', () => {
        const value = cli('network', 'lighthouse', 'status');
        return value.available && !value.enabled && !value.active && value.connection_limit === 32 && value.connections <= 32 && value;
      }, Date.now() + 5000);
      const withdrawal = cli('people', 'invite', '--format', 'qr');
      assert.deepEqual(inspectInvite(withdrawal).roles, []);
      write('lighthouse-stopped.json', { restored_limit: ended.connection_limit, invite: withdrawal.text });
      await wait('client A verified role withdrawal', () => read('a-withdrawal.json'));
      await wait('client C verified role withdrawal', () => read('c-withdrawal.json'));
      facts = { active_limit: facts.connection_limit, restored_limit: ended.connection_limit };
    } else {
      const server = await wait('explicit lighthouse invite', () => read('lighthouse-invite.json'));
      const serverPublic = read('b-public.json');
      await wait('actual routed TCP preflight', () => tcpProbe('10.86.2.2', serverPublic.probe_port), Date.now() + 5000);
      const other = role === 'a' ? 'c' : 'a';
      const otherPublic = await wait('other client probe', () => read(other + '-public.json'));
      assert.equal(await tcpProbe(role === 'a' ? '10.86.3.2' : '10.86.1.2', otherPublic.probe_port), false, 'fixture accidentally routed between clients');
      if (role === 'c') await wait('A registration before C is introduced', () => read('first-registered.json'));
      assert.equal(cli('people', 'accept', '--invite', server.invite, '--name', 'Fixture lighthouse').accepted, true);
      paths = await wait('actual signed WAN introduction', () => {
        const value = cli('network', 'paths');
        return value.dialing.internet_peers > 0 && value;
      });
      assert.equal(paths.dialing.lan_peers, 0);
      assert.ok(paths.dialing.counts.signed_record > 0);
      for (const [source, count] of Object.entries(paths.dialing.counts)) if (source !== 'signed_record') assert.equal(count, 0);
      if (role === 'a') {
        const message = cli('messages', 'send', '--to', server.public_key, '--body', 'A directory role is not private-message permission');
        assert.equal(message.status, 'queued');
        write('a-private-attempt.json', { id: message.id });
      }
      if (role === 'c') {
        paths = await wait('other authentic client record imported through B', () => {
          const value = cli('network', 'paths');
          return value.dialing.records.imported >= 1 && value;
        });
        // B's exact already accepted publication is unchanged; our own record
        // is skipped. A is the only possible new subject in this closed lab.
        write('c-discovered.json', { learned_another_client: true, imported: paths.dialing.records.imported });
      }
      const withdrawal = await wait('server explicit stop', () => read('lighthouse-stopped.json'));
      assert.deepEqual(inspectInvite({text: withdrawal.invite}).roles, []);
      assert.equal(cli('people', 'accept', '--invite', withdrawal.invite, '--name', 'Fixture lighthouse').accepted, true);
      if (role === 'a') {
        const message = cli('messages', 'list', '--peer', server.public_key).messages.find(value => value.id === read('a-private-attempt.json').id);
        assert.equal(message.status, 'queued', 'unaccepted directory operator received a personal message');
      }
      const own = cli('network', 'lighthouse', 'status');
      assert.equal(own.enabled, false);
      assert.equal(own.connection_limit, 32);
      facts = { learned_another_client: role === 'c' };
      write(role + '-withdrawal.json', { verified: true });
    }
    assert.deepEqual(fs.readFileSync(config), originalConfig, 'session role wrote saved configuration');
    write(role + '-result.json', { role, passed: true, dial_source_counts: paths.dialing.counts, records_imported: paths.dialing.records.imported, ...facts });
    await wait('all endpoint results', () => ['a', 'b', 'c'].every(peer => read(peer + '-result.json')));
    console.log(JSON.stringify({ role, passed: true, ...facts }));
  } catch (error) {
    const diagnostics = { error: error.message, routes: fs.readFileSync('/proc/net/route', 'utf8'), snapshots: {} };
    for (const args of [['network', 'paths'], ['network', 'lighthouse', 'status']]) {
      try { diagnostics.snapshots[args.join(' ')] = cli(...args); } catch (failure) { diagnostics.snapshots[args.join(' ')] = failure.message; }
    }
    write(role + '-failure.json', diagnostics);
    console.error(fs.readFileSync(logPath, 'utf8').slice(-8192));
    throw error;
  } finally {
    daemon.kill('SIGTERM');
    let timer;
    try {
      const result = await Promise.race([finished, new Promise((_, reject) => { timer = setTimeout(() => reject(new Error('production process did not join')), 5000); })]);
      assert.equal(result.code, 0, 'production process failed during cleanup');
    } finally {
      clearTimeout(timer);
      process.removeListener('SIGTERM', stop);
      process.removeListener('SIGINT', stop);
      fs.closeSync(log);
      await new Promise(resolve => probe.close(resolve));
    }
  }
}
