import { createHash } from 'node:crypto';
import { readdirSync, readFileSync, writeFileSync } from 'node:fs';
import { join, relative } from 'node:path';

/**
 * Writes dir/sw.js (#263): service-worker.js after the list of the files to keep and a version that changes with
 * them. The shell is one 200.html for every page; latest.json, which tells a new version came, is never kept.
 * @param {string} dir the generated app, .output/public
 * @param {string} root the web app's root, where service-worker.js is
 */
export function writeServiceWorker(dir, root) {
  const files = readdirSync(dir, { recursive: true, withFileTypes: true })
    .filter((entry) => entry.isFile())
    .map((entry) => '/' + relative(dir, join(entry.parentPath, entry.name)))
    .filter((path) => path === '/200.html' || !/\.html$|^\/sw\.js$|^\/_nuxt\/builds\/latest\.json$/.test(path))
    .sort();
  const hash = createHash('sha256');
  for (const path of files) hash.update(path).update(readFileSync(join(dir, path)));
  const head = `const VERSION = '${hash.digest('hex').slice(0, 16)}';\nconst SHELL = ${JSON.stringify(files)};\n`;
  writeFileSync(join(dir, 'sw.js'), head + readFileSync(join(root, 'service-worker.js'), 'utf8'));
}
