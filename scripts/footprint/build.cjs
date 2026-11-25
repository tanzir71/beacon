// Rebuild the pre-integration foreground CLI and current source using the same module
// graph, toolchain and release-style flags. No checkout, tag or remote mutation.
const assert = require('node:assert/strict');
const fs = require('node:fs/promises');
const path = require('node:path');
const os = require('node:os');
const crypto = require('node:crypto');
const { execFile } = require('node:child_process');
const { promisify } = require('node:util');
const execute = promisify(execFile);
const sha256 = data => crypto.createHash('sha256').update(data).digest('hex');

(async () => {
  const root = path.resolve(__dirname, '../..'), output = path.join(root, 'bin/footprint');
  const temporary = await fs.mkdtemp(path.join(os.tmpdir(), 'beacon-footprint-build-'));
  const baseline = path.join(temporary, 'skeleton');
  await fs.mkdir(baseline); await fs.mkdir(output, { recursive: true });
  const command = async (name, args, cwd = root, env = process.env) => (await execute(name, args, { cwd, env, windowsHide: true, maxBuffer: 4 * 1024 * 1024 })).stdout.trim();
  try {
    const before = await command('git', ['rev-parse', '4c52a11^{commit}']);
    const current = await command('git', ['rev-parse', 'HEAD']);
    const archive = path.join(temporary, 'source.tar');
    await command('git', ['archive', '--format=tar', '--output', archive, before]);
    await command('tar', ['-xf', archive, '-C', baseline]);
    for (const name of ['go.mod', 'go.sum']) await fs.copyFile(path.join(root, name), path.join(baseline, name));
    // Replacement-module manifests are needed to load the current graph, but
    // none of their event/identity packages is imported by the old skeleton.
    await fs.cp(path.join(root, 'internal/events/upstream'), path.join(baseline, 'internal/events/upstream'), { recursive: true });
    const targets = [
      { os: 'linux', arch: 'amd64', name: 'linux-amd64', tags: '', gui: false },
      { os: 'windows', arch: 'amd64', name: 'windows-amd64-cli.exe', tags: '', gui: false },
      { os: 'windows', arch: 'amd64', name: 'windows-amd64-gui.exe', tags: 'tray', gui: true },
      { os: 'darwin', arch: 'arm64', name: 'darwin-arm64', tags: '', gui: false },
    ];
    const report = { toolchain: await command('go', ['version']), node_version: process.version, baseline_source: before, current_source: current, comparison: 'pre-integration Sites-only foreground CLI rebuilt with current module versions; the delta includes runtime, identity, messaging, networking and interface integration', module_file_sha256: sha256(await fs.readFile(path.join(root, 'go.mod'))), buildvcs: false, cgo_enabled: false, flags: ['-trimpath', '-buildvcs=false', '-s', '-w'], binaries: [] };
    for (const [label, directory, source] of [['skeleton', baseline, before], ['current', root, current]]) {
      for (const target of targets) {
        const environment = { ...process.env, GOOS: target.os, GOARCH: target.arch, CGO_ENABLED: '0', GOPROXY: 'off' };
        const deps = (await command('go', ['list', '-deps', './cmd/beacon'], directory, environment)).split('\n');
        const transports = deps.filter(name => name.startsWith('github.com/libp2p/go-libp2p/p2p/transport/')).sort();
        assert.equal(transports.some(name => name.endsWith('/tcp')), label === 'current');
        assert.equal(transports.some(name => name.endsWith('/quic')), label === 'current');
        const filename = `${label}-${target.name}`, destination = path.join(output, filename);
        const ldflags = `-s -w${target.gui ? ' -H=windowsgui' : ''} -X github.com/tanzir71/beacon/internal/platform/version.Version=0.0.0-s4 -X github.com/tanzir71/beacon/internal/platform/version.Commit=${source}`;
        const args = ['build', '-trimpath', '-buildvcs=false', '-ldflags', ldflags];
        if (target.tags) args.push('-tags', target.tags);
        args.push('-o', destination, './cmd/beacon');
        await command('go', args, directory, environment);
        const info = await command('go', ['version', '-m', destination]);
        for (const setting of [`CGO_ENABLED=0`, `GOOS=${target.os}`, `GOARCH=${target.arch}`]) assert.ok(info.split('\n').some(line => line.trim() === 'build\t' + setting), 'binary build info must prove ' + setting);
        const data = await fs.readFile(destination);
        report.binaries.push({ source: label, os: target.os, arch: target.arch, variant: target.gui ? 'gui-tray' : 'foreground', filename, bytes: data.length, sha256: sha256(data), libp2p_transport_packages_in_build_closure: transports });
        process.stdout.write(`S4 built ${filename}: ${data.length} bytes\n`);
      }
    }
    await fs.writeFile(path.join(output, 'binaries.json'), JSON.stringify(report, null, 2) + '\n');
  } finally {
    const relative = path.relative(await fs.realpath(os.tmpdir()), await fs.realpath(temporary));
    assert.ok(relative && relative !== '..' && !relative.startsWith('..' + path.sep) && !path.isAbsolute(relative) && path.basename(temporary).startsWith('beacon-footprint-build-'), 'build cleanup must stay in its owned temporary root');
    await fs.rm(temporary, { recursive: true });
  }
})().catch(error => { console.error('S4 build failed:', error.message); process.exitCode = 1; });
