// Writes src/conceptflow-mini/vocabulary.json from vocabulary.ts, so Python
// reads the same closed value lists the kit types are derived from.
//
// Run: npm run vocabulary   (the kit test fails when the JSON is stale)
import {mkdirSync, writeFileSync} from 'node:fs';
import path from 'node:path';
import {fileURLToPath, pathToFileURL} from 'node:url';
import {build} from 'esbuild';

const here = path.dirname(fileURLToPath(import.meta.url));
const kit = path.join(here, 'src', 'conceptflow-mini');

/** The lists exported by vocabulary.ts, as plain JSON text. */
export async function vocabularyJson() {
  const dir = path.join(here, 'node_modules', '.kit-test');
  mkdirSync(dir, {recursive: true});
  const out = path.join(dir, 'vocabulary_generate.mjs');
  await build({entryPoints: [path.join(kit, 'vocabulary.ts')], outfile: out, bundle: true, format: 'esm', platform: 'node', logLevel: 'silent'});
  const {VOCABULARY} = await import(pathToFileURL(out).href + `?t=${Date.now()}`);
  return JSON.stringify(VOCABULARY, null, 2) + '\n';
}

if (process.argv[1] && path.resolve(process.argv[1]) === fileURLToPath(import.meta.url)) {
  writeFileSync(path.join(kit, 'vocabulary.json'), await vocabularyJson());
}
