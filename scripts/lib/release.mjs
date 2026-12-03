// Shared release naming and validation; no GitHub-specific state required.
import { createHash } from 'node:crypto';
import { readFileSync, writeFileSync } from 'node:fs';
export const targets = ['darwin/amd64', 'darwin/arm64', 'windows/amd64', 'windows/arm64', 'linux/amd64', 'linux/arm64'];
export function versionOf(value) {
  const match = /^v?((0|[1-9]\d*)\.(0|[1-9]\d*)\.(0|[1-9]\d*)(?:-([\da-zA-Z-]+(?:\.[\da-zA-Z-]+)*))?(?:\+([\da-zA-Z-]+(?:\.[\da-zA-Z-]+)*))?)$/.exec(value);
  if (!match || match[0] !== value || match[5]?.split('.').some(x => /^0\d+$/.test(x))) throw new Error('Expected SemVer, such as v1.2.3 or v1.2.3-beta.1');
  return match[1];
}

// projectVersion validates the single version source, mygo.json. Packaging
// scripts must derive their display versions from this value instead of
// carrying another copy that can drift.
export function projectVersion(config) {
  if (!config || typeof config !== 'object' || Array.isArray(config)) throw new Error('Project config must be a JSON object');
  return versionOf(config.version);
}

// writeProjectVersion updates only the version field after validating the new
// value, so a failed bump cannot leave an invalid SemVer in mygo.json.
export function writeProjectVersion(configPath, value) {
  const version = versionOf(value);
  const config = JSON.parse(readFileSync(configPath, 'utf8'));
  const previous = projectVersion(config);
  config.version = version;
  writeFileSync(configPath, JSON.stringify(config, null, 2) + '\n');
  return { previous, version };
}
export function assetNames(version, target) {
  version = versionOf(version);
  if (!targets.includes(target)) throw new Error(`Unsupported target: ${target}`);
  const [os, arch] = target.split('/');
  if (os === 'darwin') return [`goto-${version}-${arch}.dmg`, `goto-${version}-darwin-${arch}.tar.gz`];
  if (os === 'windows') return [`goto-setup-${version}-${arch}.exe`, `goto-${version}-windows-${arch}.zip`];
  return [`goto-${version}-linux-${arch}.tar.gz`, `goto-desktop_${version.replace(/^([^+]*?)-/, '$1~')}_${arch}.deb`];
}
export function checksums(dir, names) {
  return [...names].sort().map(name => `${createHash('sha256').update(readFileSync(new URL(name, dir))).digest('hex')}  ${name}\n`).join('');
}
