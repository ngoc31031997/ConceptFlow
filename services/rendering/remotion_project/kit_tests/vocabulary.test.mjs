// vocabulary.json (read by Python) must match the lists in vocabulary.ts.
import assert from 'node:assert/strict';
import {readFileSync} from 'node:fs';
import path from 'node:path';
import {fileURLToPath} from 'node:url';
import {test} from 'node:test';
import {vocabularyJson} from '../generate_vocabulary.mjs';

const here = path.dirname(fileURLToPath(import.meta.url));

test('vocabulary.json is the generated form of vocabulary.ts', async () => {
  const onDisk = readFileSync(path.join(here, '..', 'src', 'conceptflow-mini', 'vocabulary.json'), 'utf8');
  assert.equal(onDisk, await vocabularyJson(), 'vocabulary.json is stale: run `npm run vocabulary`');
});
