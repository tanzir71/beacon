// Called only in the isolated builder; output is a real production binary.
const fs = require('node:fs');
const cp = require('node:child_process');
fs.mkdirSync('/workspace', { recursive: true });
cp.execFileSync('tar', ['-xf', '/opt/source.tar', '-C', '/workspace']);
cp.execFileSync('tar', ['-xf', '/opt/source-git.tar', '-C', '/workspace']);
for (const entry of cp.execFileSync('git', ['ls-files', '--stage', '-z'], { encoding: 'utf8' }).split('\0').filter(Boolean)) {
  const match = /^(100644|100755) [a-f0-9]+ \d\t(.+)$/s.exec(entry);
  if (match && fs.existsSync(match[2])) fs.chmodSync(match[2], match[1] === '100755' ? 0o755 : 0o644);
}
const modules = cp.execFileSync('go', ['env', 'GOMODCACHE'], { encoding: 'utf8' }).trim();
fs.mkdirSync(modules, { recursive: true });
cp.execFileSync('tar', ['-xf', '/opt/new-modules.tar', '-C', modules]);
cp.execFileSync('go', ['build', '-o', '/lab-bin/beacon', './cmd/beacon'], { env: { ...process.env, CGO_ENABLED: '0' }, stdio: 'inherit' });
for (const name of ['wan-route.py', 'wan-endpoint.cjs', 'rendezvous-endpoint.cjs']) fs.copyFileSync('/workspace/scripts/lab/' + name, '/lab-bin/' + name);
console.log('Built production Beacon and copied the namespace fixture.');
