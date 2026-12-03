#!/usr/bin/env node
// The same entry point is used locally and by GitHub Actions. Requires Node 22+.
import { spawnSync } from 'node:child_process';
import { copyFileSync, existsSync, mkdtempSync, mkdirSync, readFileSync, readdirSync, rmSync, statSync, writeFileSync } from 'node:fs';
import { dirname, join, resolve, delimiter } from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';
import { assetNames, checksums, projectVersion, targets, versionOf } from './lib/release.mjs';
const root = resolve(dirname(fileURLToPath(import.meta.url)), '..');
function run(command, args, env = {}) {
  const result = spawnSync(command, args, { cwd: root, stdio: 'inherit', env: { ...process.env, ...env } });
  if (result.error) throw result.error;
  if (result.status !== 0) throw new Error(`${command} failed (${result.status ?? result.signal})`);
}
function capture(command, args) {
  const result = spawnSync(command, args, { cwd: root, encoding: 'utf8' });
  if (result.error) throw result.error;
  if (result.status !== 0) throw new Error(result.stderr || `${command} failed`);
  return result.stdout.trim();
}
const help = `Usage:
  node scripts/release.mjs build --platform linux/amd64 [--version v1.2.3] [--output bin/release-assets]
  node scripts/release.mjs verify --version v1.2.3 [--output bin/release-assets]
  node scripts/release.mjs publish --version v1.2.3 [--output bin/release-assets]

Targets: ${targets.join(', ')}
Build on the target OS (either supported architecture). macOS/Windows use the
MyGo CLI pinned in go.mod; Linux calls build-deb.sh (Go, python3, dpkg-dev).
Version defaults to mygo.json; change it only with node scripts/version.mjs VERSION.
Build never installs or publishes the application.
verify requires the complete 12-file release and writes SHA256SUMS.
publish verifies again, then uploads to an EXISTING GitHub release; set GH_REPO
and GH_TOKEN. Pass the exact release tag as --version. No release is created.
Do not run concurrent builds in one checkout: MyGo embeds mygo.json's version.
`;
async function main() {
  const [command, ...args] = process.argv.slice(2);
  if (!command || command === '--help' || command === '-h') { console.log(help); return; }
  if (!['build', 'verify', 'publish'].includes(command)) throw new Error(`Unknown command: ${command}`);
  const options = {};
  for (let i = 0; i < args.length; i += 2) {
    if (!['--platform', '--version', '--output'].includes(args[i]) || !args[i + 1] || args[i + 1].startsWith('--') || options[args[i]]) throw new Error(`Invalid argument: ${args[i]}`);
    options[args[i]] = args[i + 1];
  }
  const configPath = join(root, 'mygo.json');
  const original = readFileSync(configPath);
  const config = JSON.parse(original);
  const project = projectVersion(config);
  const releaseTag = process.env.RELEASE_TAG?.trim();
  if (releaseTag && versionOf(releaseTag) !== project) {
    throw new Error(`Release tag ${releaseTag} does not match mygo.json version ${project}`);
  }
  const tag = options['--version'] || project;
  const version = versionOf(tag);
  const output = resolve(root, options['--output'] || 'bin/release-assets');
  if (command !== 'build') {
    if (options['--platform']) throw new Error('--platform only applies to build');
    const names = targets.flatMap(target => assetNames(version, target));
    const actual = readdirSync(output).filter(name => name !== 'SHA256SUMS');
    if (actual.length !== names.length || actual.some(name => !names.includes(name)) || names.some(name => !statSync(join(output, name)).isFile() || statSync(join(output, name)).size === 0)) throw new Error('Release must contain exactly the 12 expected, nonempty assets');
    writeFileSync(join(output, 'SHA256SUMS'), checksums(pathToFileURL(output + '/'), names));
    console.log(`Verified ${names.length} assets; wrote SHA256SUMS`);
    if (command === 'publish') {
      if (!options['--version'] || !process.env.GH_REPO) throw new Error('publish requires --version (exact tag) and GH_REPO');
      run('gh', ['release', 'view', tag]);
      run('gh', ['release', 'upload', tag, '--clobber', ...names.map(name => join(output, name)), join(output, 'SHA256SUMS')]);
    }
    return;
  }
  const target = options['--platform'] || `${process.platform === 'win32' ? 'windows' : process.platform}/${process.arch === 'x64' ? 'amd64' : process.arch}`;
  const names = assetNames(version, target);
  const [os, arch] = target.split('/');
  const clean = capture('git', ['status', '--porcelain']) === '';
  const revision = clean ? capture('git', ['rev-parse', '--verify', 'HEAD']) : '';
  if (revision && !/^[0-9a-f]{40}$/.test(revision)) throw new Error('Invalid source revision');
  if ((os === 'windows' ? 'win32' : os) !== process.platform) throw new Error('Packaging must run on the target OS');
  mkdirSync(output, { recursive: true });
  const stage = mkdtempSync(join(output, '.release-'));
  try {
    if (os === 'linux') {
      const payload = join(stage, 'portable');
      mkdirSync(payload);
      run('go', ['build', '-trimpath', '-ldflags', `-s -w -X github.com/Ericwyn/goto/internal/desktop.buildVersion=${version} -X github.com/Ericwyn/goto/internal/desktop.buildSourceRevision=${revision}`, '-o', join(payload, 'goto-desktop'), './cmd/goto-desktop'], { GOOS: os, GOARCH: arch, CGO_ENABLED: '0' });
      for (const file of ['LICENSE', 'NOTICE']) copyFileSync(join(root, file), join(payload, file));
      writeFileSync(join(payload, 'README.txt'), 'GoTo native Linux build\nRun ./goto-desktop\nRuntime dependencies: GTK 3, Pango, Cairo, libepoxy, libsecret, CA certificates.\nFor desktop integration and dependency installation, use the matching .deb.\n');
      run('tar', ['-czf', join(stage, names[0]), '-C', payload, 'goto-desktop', 'LICENSE', 'NOTICE', 'README.txt']);
      run('sh', [join(root, 'scripts/build-deb.sh'), '--version', version, '--arch', arch, '--output', stage]);
    } else {
      const tools = join(stage, 'tools');
      mkdirSync(tools);
      const mygoVersion = capture('go', ['list', '-m', '-f', '{{.Version}}', 'github.com/egoist/mygo']);
      if (!/^v\d+\./.test(mygoVersion)) throw new Error('MyGo must be pinned to a module version');
      run('go', ['install', `github.com/egoist/mygo/cmd/mygo@${mygoVersion}`], { GOBIN: tools, GOOS: '', GOARCH: '', CGO_ENABLED: '0' });
      // Restore byte-for-byte even when compilation/packaging fails.
      writeFileSync(configPath, JSON.stringify({ ...config, version }, null, 2) + '\n');
      try {
        run(join(tools, os === 'windows' ? 'mygo.exe' : 'mygo'), ['build', '-platform', target, '-skip-notarize', '-o', join(stage, 'build')], { CGO_ENABLED: '0', MYGO_LDFLAGS: `-X github.com/Ericwyn/goto/internal/desktop.buildSourceRevision=${revision}`, PATH: tools + delimiter + process.env.PATH });
      } finally { writeFileSync(configPath, original); }
      const built = join(stage, 'build', `${os}-${arch}`);
      copyFileSync(join(built, names[0]), join(stage, names[0]));
      if (os === 'darwin') {
        run('tar', ['-czf', join(stage, names[1]), '-C', built, 'GoTo.app']);
      } else {
        // Pass paths as environment data rather than interpolating PowerShell code.
        run('pwsh', ['-NoProfile', '-Command', '$ErrorActionPreference="Stop"; Compress-Archive -LiteralPath @((Join-Path $env:PACKAGE_SOURCE "GoTo.exe"), (Join-Path $env:PACKAGE_SOURCE "LICENSE"), (Join-Path $env:PACKAGE_SOURCE "NOTICE")) -DestinationPath $env:PACKAGE_ZIP'], { PACKAGE_SOURCE: built, PACKAGE_ZIP: join(stage, names[1]) });
      }
    }
    for (const name of names) if (!existsSync(join(stage, name)) || statSync(join(stage, name)).size === 0) throw new Error(`Missing asset: ${name}`);
    for (const name of names) copyFileSync(join(stage, name), join(output, name));
    console.log(`Built ${target}:\n${names.join('\n')}`);
  } finally { rmSync(stage, { recursive: true, force: true }); }
}
main().catch(error => { console.error(`error: ${error.message}`); process.exitCode = 1; });
