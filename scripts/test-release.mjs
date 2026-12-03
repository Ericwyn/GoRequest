import test from 'node:test';
import assert from 'node:assert/strict';
import { mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { spawnSync } from 'node:child_process';
import { assetNames, projectVersion, targets, versionOf, writeProjectVersion } from './lib/release.mjs';
const cli = fileURLToPath(new URL('./release.mjs', import.meta.url));
const versionCli = fileURLToPath(new URL('./version.mjs', import.meta.url));
const projectConfig = fileURLToPath(new URL('../mygo.json', import.meta.url));
test('strict SemVer, including Debian ordering and build identifiers', () => {
  for (const value of ['1.2.3', 'v1.2.3-beta.1', 'v1.2.3-beta-test+build-hyphen']) assert.equal(versionOf(value), value.replace(/^v/, ''));
  for (const value of ['1.2', '01.2.3', '1.2.3-01', '1.2.3-', '1.2.3\n', '1.2.3/evil', '1.2.3;id', '--help']) assert.throws(() => versionOf(value));
  assert.equal(assetNames('v1.2.3+build-test', 'linux/arm64')[1], 'goto-desktop_1.2.3+build-test_arm64.deb');
  assert.equal(assetNames('v1.2.3-beta-test+build-test', 'linux/amd64')[1], 'goto-desktop_1.2.3~beta-test+build-test_amd64.deb');
  assert.throws(() => assetNames('1.2.3', 'linux/386'));
});
test('complete release, deterministic hashes, missing/extra/empty guards', () => {
  const output = mkdtempSync(join(tmpdir(), 'goto release test '));
  const invoke = (command = 'verify', extra = []) => spawnSync(process.execPath, [cli, command, '--version', 'v1.2.3', '--output', output, ...extra], { encoding: 'utf8', cwd: tmpdir() });
  try {
    const names = targets.flatMap(target => assetNames('1.2.3', target));
    assert.equal(names.length, 12);
    assert.equal(new Set(names).size, 12);
    for (const name of names) writeFileSync(join(output, name), 'abc');
    assert.equal(invoke().status, 0);
    const first = readFileSync(join(output, 'SHA256SUMS'), 'utf8');
    assert.equal(first.split('\n').filter(Boolean).length, 12);
    assert.ok(first.split('\n').filter(Boolean).every(line => line.startsWith('ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad  ')));
    assert.equal(invoke().status, 0);
    assert.equal(readFileSync(join(output, 'SHA256SUMS'), 'utf8'), first);
    writeFileSync(join(output, names[0]), '');
    assert.notEqual(invoke().status, 0);
    rmSync(join(output, names[0]));
    assert.notEqual(invoke().status, 0);
    writeFileSync(join(output, names[0]), 'abc');
    writeFileSync(join(output, 'extra.exe'), 'abc');
    assert.notEqual(invoke().status, 0);
    assert.notEqual(invoke('verify', ['--unknown', 'x']).status, 0);
    assert.notEqual(invoke('build', ['--platform', 'linux/386']).status, 0);
  } finally { rmSync(output, { recursive: true, force: true }); }
});

test('project version is validated and updated in one source', () => {
  const config = JSON.parse(readFileSync(projectConfig, 'utf8'));
  assert.equal(projectVersion(config), versionOf(config.version));

  const dir = mkdtempSync(join(tmpdir(), 'goto-version-test-'));
  const path = join(dir, 'mygo.json');
  try {
    writeFileSync(path, JSON.stringify({ name: 'GoTo', version: '0.1.0', out: 'bin/release' }, null, 2) + '\n');
    assert.deepEqual(writeProjectVersion(path, 'v0.2.0-beta.1'), { previous: '0.1.0', version: '0.2.0-beta.1' });
    assert.deepEqual(JSON.parse(readFileSync(path, 'utf8')), { name: 'GoTo', version: '0.2.0-beta.1', out: 'bin/release' });
    assert.throws(() => writeProjectVersion(path, '01.2.3'));
    assert.equal(JSON.parse(readFileSync(path, 'utf8')).version, '0.2.0-beta.1');
  } finally { rmSync(dir, { recursive: true, force: true }); }
});

test('release-facing metadata does not hardcode another version', () => {
  const read = path => readFileSync(new URL(path, import.meta.url), 'utf8');
  const macApp = read('./make-macos-app.sh');
  const readme = read('../README.md');
  assert.match(macApp, /mygo\.json/);
  assert.match(macApp, /CFBundleShortVersionString<\/key>\s*<string>\$\{VERSION\}<\/string>/);
  assert.doesNotMatch(macApp, /CFBundleShortVersionString<\/key>\s*<string>\d+\.\d+\.\d+/);
  assert.doesNotMatch(readme, /goto-desktop_\d+\.\d+\.\d+_[a-z0-9]+\.deb/);
});

test('version CLI prints and protects the single source', () => {
  const before = readFileSync(projectConfig, 'utf8');
  const current = spawnSync(process.execPath, [versionCli], { encoding: 'utf8' });
  assert.ifError(current.error);
  assert.equal(current.status, 0, current.stderr);
  assert.equal(current.stdout.trim(), projectVersion(JSON.parse(before)));
  const invalid = spawnSync(process.execPath, [versionCli, '01.2.3'], { encoding: 'utf8' });
  assert.ifError(invalid.error);
  assert.notEqual(invalid.status, 0);
  assert.match(invalid.stderr, /Expected SemVer/);
  assert.equal(readFileSync(projectConfig, 'utf8'), before);

  const mismatch = spawnSync(process.execPath, [cli, 'verify', '--output', tmpdir()], {
    encoding: 'utf8',
    env: { ...process.env, RELEASE_TAG: 'v9.9.9' },
  });
  assert.ifError(mismatch.error);
  assert.notEqual(mismatch.status, 0);
  assert.match(mismatch.stderr, /does not match mygo\.json version/);
});
