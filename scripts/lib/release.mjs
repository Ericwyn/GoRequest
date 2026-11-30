// Shared release naming and validation; no GitHub-specific state required.
import { createHash } from 'node:crypto';
import { readFileSync } from 'node:fs';
export const targets = ['darwin/amd64', 'darwin/arm64', 'windows/amd64', 'windows/arm64', 'linux/amd64', 'linux/arm64'];
export function versionOf(value) {
  const match = /^v?((0|[1-9]\d*)\.(0|[1-9]\d*)\.(0|[1-9]\d*)(?:-([\da-zA-Z-]+(?:\.[\da-zA-Z-]+)*))?(?:\+([\da-zA-Z-]+(?:\.[\da-zA-Z-]+)*))?)$/.exec(value);
  if (!match || match[0] !== value || match[5]?.split('.').some(x => /^0\d+$/.test(x))) throw new Error('Expected SemVer, such as v1.2.3 or v1.2.3-beta.1');
  return match[1];
}
export function assetNames(version, target) {
  version = versionOf(version);
  if (!targets.includes(target)) throw new Error(`Unsupported target: ${target}`);
  const [os, arch] = target.split('/');
  if (os === 'darwin') return [`gorequest-${version}-${arch}.dmg`, `gorequest-${version}-darwin-${arch}.tar.gz`];
  if (os === 'windows') return [`gorequest-setup-${version}-${arch}.exe`, `gorequest-${version}-windows-${arch}.zip`];
  return [`gorequest-${version}-linux-${arch}.tar.gz`, `gorequest_${version.replace(/^([^+]*?)-/, '$1~')}_${arch}.deb`];
}
export function checksums(dir, names) {
  return [...names].sort().map(name => `${createHash('sha256').update(readFileSync(new URL(name, dir))).digest('hex')}  ${name}\n`).join('');
}
