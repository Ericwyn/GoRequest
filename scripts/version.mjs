#!/usr/bin/env node
// Read or update GoTo's single version source. Requires Node 22+.
import { readFileSync } from 'node:fs';
import { dirname, join, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';
import { projectVersion, writeProjectVersion } from './lib/release.mjs';

const root = resolve(dirname(fileURLToPath(import.meta.url)), '..');
const configPath = join(root, 'mygo.json');
const args = process.argv.slice(2);

try {
  if (args.includes('--help') || args.includes('-h')) {
    console.log('Usage: node scripts/version.mjs [VERSION]\n\nWithout VERSION, print the current version. With VERSION, validate it and update only mygo.json.');
  } else if (args.length === 0) {
    console.log(projectVersion(JSON.parse(readFileSync(configPath, 'utf8'))));
  } else if (args.length === 1 && !args[0].startsWith('-')) {
    const { previous, version } = writeProjectVersion(configPath, args[0]);
    console.log(`Updated GoTo version ${previous} -> ${version}`);
  } else {
    console.error('Usage: node scripts/version.mjs [VERSION]');
    process.exitCode = 2;
  }
} catch (error) {
  console.error(`error: ${error.message}`);
  process.exitCode = 1;
}
