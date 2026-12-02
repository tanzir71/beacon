// Production-binary proof on two routed, isolated Docker subnets. The shared
// volume contains public invites/results only; application keys stay private.
const assert = require('node:assert/strict');
const fs = require('node:fs');
const cp = require('node:child_process');
const path = require('node:path');
const net = require('node:net');

const role = process.argv[2];
if (role === 'router') {
  cp.execFileSync('python3', ['/lab-bin/wan-route.py', '--isolate'], { stdio: 'inherit', timeout: 5000 });
  const timer = setInterval(() => {}, 1000);
  process.on('SIGTERM', () => clearInterval(timer));
  process.on('SIGINT', () => clearInterval(timer));
} else {
  main().catch(error => { console.error(error.stack || error); process.exitCode = 1; });
}

async function main() {
  assert.ok(role === 'a' || role === 'b', 'unknown fixture role');
  cp.execFileSync('python3', ['/lab-bin/wan-route.py', process.argv[3], process.argv[4]], { stdio: 'inherit', timeout: 5000 });
  const other = role === 'a' ? 'b' : 'a';
  const control = '/lab-control';
  const directory = '/lab-state';
  const binary = '/lab-bin/beacon';
  fs.mkdirSync(directory, { recursive: true, mode: 0o700 });
  const state = path.join(directory, 'state.json');
  const config = path.join(directory, 'config.toml');
  const originalConfig = Buffer.from(`[people]\ndisplay_name = "WAN lab ${role}"\nlanguage = "en"\n[messages]\ndelivery_mode = "automatic"\n[network.discovery]\nmdns = false\ntailscale = false\n[network.updates]\ncheck = false\n`);
  fs.writeFileSync(config, originalConfig, { mode: 0o600, flag: 'wx' });
  const logPath = path.join(directory, 'beacon.log');
  const log = fs.openSync(logPath, 'wx', 0o600);
  const daemon = cp.spawn(binary, ['serve', '--config', config, '--state', state, '--listen', '0.0.0.0:0'], { stdio: ['ignore', log, log] });
  const probe = net.createServer(socket => socket.end('beacon-route-probe'));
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
    assert.ok(fs.statSync(file).size <= 64 * 1024, 'oversized fixture exchange');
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
  try {
    await new Promise((resolve, reject) => { probe.once('error', reject); probe.listen(0, '0.0.0.0', resolve); });
    const identity = await wait('production command readiness', () => cli('people', 'identity'), Date.now() + 15000);
    assert.match(identity.public_key, /^[a-f0-9]{64}$/);
    const invitation = await wait('signed invitation readiness', () => cli('people', 'invite', '--format', 'qr'), Date.now() + 5000);
    assert.equal(typeof invitation.text, 'string');
    write(role + '-public.json', { public_key: identity.public_key, invite: invitation.text, probe_port: probe.address().port });
    const peer = await wait('other public invite', () => read(other + '-public.json'));
    const peerIP = process.argv[3].split('/')[0].split('.').slice(0, 3).join('.') + '.2';
    await wait('fixture TCP routing', () => new Promise(resolve => {
      const socket = net.createConnection({ host: peerIP, port: peer.probe_port });
      let done = false;
      const finish = value => { if (!done) { done = true; socket.destroy(); resolve(value); } };
      socket.setTimeout(500, () => finish(false));
      socket.once('error', () => finish(false));
      socket.once('data', data => finish(data.toString() === 'beacon-route-probe'));
    }), Date.now() + 5000);
    const list = () => {
      const value = cli('messages', 'list', '--peer', peer.public_key);
      assert.ok(Array.isArray(value.messages));
      return value.messages;
    };
    const firstBody = 'Production route proof: original across separate subnets';
    const secondBody = 'Production route proof: queued during the Internet drill';
    if (role === 'a') {
      const first = cli('messages', 'send', '--to', peer.public_key, '--body', firstBody);
      assert.equal(first.status, 'queued');
      const paths = cli('network', 'paths');
      assert.equal(paths.dialing.connected_peers, 0);
      assert.equal(paths.dialing.counts.signed_record, 0);
      write('first-queued.json', { id: first.id });
    }
    const first = await wait('unintroduced queued message', () => read('first-queued.json'));
    assert.equal(cli('people', 'accept', '--invite', peer.invite, '--name', 'Fixture ' + other).accepted, true);
    const paths = await wait('actual wider-network connection', () => {
      const value = cli('network', 'paths');
      return value.dialing?.internet_peers > 0 && value;
    });
    assert.equal(paths.dialing.lan_peers, 0);
    const reach = cli('network', 'reach');
    assert.equal(reach.state, 'unknown', 'opaque buckets established false geography');
    assert.ok(reach.evidence.some(item => item.source === 'contact' && item.scope === '' && item.answered));
    await wait('first encrypted message commit', () => {
      const messages = list();
      return messages.length === 1 && messages[0].id === first.id && messages[0].status === 'delivered' && messages[0].path === 'internet';
    });
    if (role === 'a') {
      const accepted = cli('network', 'drill', 'start', '--duration', '5s');
      assert.ok(accepted.current?.id);
      const active = await wait('actual WAN cleanup', () => {
        const current = cli('network', 'drill', 'status').current;
        return current?.state === 'running' && current;
      }, Date.now() + 3000);
      assert.ok(active.internet_before > 0);
      const during = cli('network', 'paths');
      assert.equal(during.policy.internet_paused, true);
      assert.equal(during.dialing.internet_peers, 0);
      const second = cli('messages', 'send', '--to', peer.public_key, '--body', secondBody);
      assert.equal(second.status, 'queued');
      await new Promise(resolve => setTimeout(resolve, 300));
      assert.equal(list().find(item => item.id === second.id).status, 'queued');
      const ended = await wait('automatic drill expiry', () => {
        const current = cli('network', 'drill', 'status').current;
        assert.notEqual(current?.state, 'failed');
        return current?.state === 'completed' && current;
      }, Date.now() + 8000);
      assert.equal(ended.id, accepted.current.id);
      assert.equal(cli('network', 'paths').policy.internet_paused, false);
      assert.deepEqual(fs.readFileSync(config), originalConfig, 'drill changed saved configuration');
      await wait('queued encrypted delivery after expiry', () => {
        const messages = list();
        return messages.length === 2 && messages.every(item => item.status === 'delivered' && item.path === 'internet');
      });
      write('a-delivered.json', { ids: list().map(item => item.id), drill: { state: ended.state, internet_before: ended.internet_before } });
      await wait('recipient committed both messages', () => read('b-committed.json'));
    } else {
      const sent = await wait('sender completed the drill', () => read('a-delivered.json'));
      const messages = list();
      assert.equal(messages.length, 2);
      assert.deepEqual(new Set(messages.map(item => item.id)), new Set(sent.ids));
      assert.ok(messages.every(item => item.path === 'internet' && item.status === 'delivered'));
      write('b-committed.json', { ids: messages.map(item => item.id) });
    }
    for (const name of fs.readdirSync(directory).filter(name => /\.db(?:-wal|-shm)?$/.test(name))) {
      const bytes = fs.readFileSync(path.join(directory, name));
      assert.ok(!bytes.includes(Buffer.from(firstBody)) && !bytes.includes(Buffer.from(secondBody)), 'message plaintext appeared in durable database bytes');
    }
    write(role + '-result.json', { role, passed: true, path: 'internet', messages: list().length, reach: reach.state, dial_source_counts: paths.dialing.counts });
    await wait('both result files', () => read(other + '-result.json'));
    console.log(JSON.stringify({ role, passed: true, path: 'internet', messages: 2 }));
  } catch (error) {
    const diagnostics = { error: error.message, routes: fs.readFileSync('/proc/net/route', 'utf8'), snapshots: {} };
    for (const args of [['network', 'paths'], ['network', 'status'], ['network', 'reach']]) {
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
