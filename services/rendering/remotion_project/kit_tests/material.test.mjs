// The material table of a render (`materials` input prop) and how a profile paints with the kit.
// Fixtures: tests/fixtures/materials.json is generated from the system materials in
// domain/material.py (`python -m tests.material_fixtures`); a pytest checks it is not stale.
import assert from 'node:assert/strict';
import {readFileSync} from 'node:fs';
import path from 'node:path';
import {fileURLToPath} from 'node:url';
import {test} from 'node:test';
import {load} from './load_kit.mjs';

const here = path.dirname(fileURLToPath(import.meta.url));
const fixtures = path.join(here, '..', '..', 'tests', 'fixtures');
const readJson = (name) => JSON.parse(readFileSync(path.join(fixtures, name), 'utf8'));
const materials = () => readJson('materials.json');
const kit = () => readJson('phatsang_kit.json');

test('the system material table parses, in table order', async () => {
  const {parseMaterials} = await load('kits.ts');
  const table = parseMaterials(materials());
  assert.equal(table.size, 32);
  assert.deepEqual([...table.keys()].slice(0, 3), ['matte', 'glossy', 'plastic']);
});

test('a drawing may use paper; an unknown material is an error listing the valid names', async () => {
  const {parseMaterials, materialProfile} = await load('kits.ts');
  const table = parseMaterials(materials());
  assert.equal(materialProfile(table, 'paper').texture_channel, 'fabric');
  const names = materials().map((m) => m.name).join(', ');
  assert.throws(() => materialProfile(table, 'xyz'), {message: `Vật liệu "xyz" không có trong bộ vật liệu (có: ${names})`});
});

test('a render without a material table is refused', async () => {
  const {parseMaterials} = await load('kits.ts');
  assert.throws(() => parseMaterials(undefined), {message: 'Thiếu materials: lượt vẽ không nhận được input prop `materials`'});
  assert.throws(() => parseMaterials([]), /mảng hồ sơ vật liệu không rỗng/);
});

test('a broken profile names the entry and the field', async () => {
  const {parseMaterials} = await load('kits.ts');
  const broken = materials();
  broken[2].specular_channel = 'shiny';
  assert.throws(() => parseMaterials(broken), /materials\[2\]\.specular_channel phải là một trong none, glossy, metal, glass/);
  const outOfRange = materials();
  outOfRange[0].texture_scale = 3;
  assert.throws(() => parseMaterials(outOfRange), /materials\[0\]\.texture_scale phải là số trong khoảng 0\.\.2/);
  const missing = materials();
  delete missing[1].thin;
  assert.throws(() => parseMaterials(missing), /materials\[1\] thiếu trường thin/);
  const twice = materials();
  twice[1].name = 'matte';
  assert.throws(() => parseMaterials(twice), /hai vật liệu cùng tên "matte"/);
});

test('the thirteen original materials paint with the same numbers the painter used before profiles', async () => {
  const {parseMaterials, materialProfile, materialPaint} = await load('kits.ts');
  const table = parseMaterials(materials());
  const k = kit();
  const paint = (name) => materialPaint(materialProfile(table, name), k);
  const frequency = {fur: 0.7, fabric: 0.9, wood: 0.04, stone: 0.25, organic: 0.18, leaf: 0.3};
  const thin = new Set(['skin', 'leaf', 'organic']);
  for (const name of ['matte', 'glossy', 'metal', 'glass', 'skin', 'fur', 'fabric', 'wood', 'stone', 'organic', 'leaf', 'liquid', 'emissive']) {
    const p = paint(name);
    assert.equal(p.specular, ['glossy', 'metal', 'glass'].includes(name) ? k.specular[name] : 0, `${name} specular`);
    assert.equal(p.grain, k.texture[name] ?? 0, `${name} grain`);
    if (p.grain > 0) assert.equal(p.grainFrequency, frequency[name], `${name} grain frequency`);
    assert.equal(p.thin, thin.has(name), `${name} thin`);
    assert.equal(p.emissive, name === 'emissive', `${name} emissive`);
  }
});

test('a profile scales the kit channel it borrows', async () => {
  const {parseMaterials, materialProfile, materialPaint} = await load('kits.ts');
  const k = kit();
  const edited = materials().map((m) => (m.name === 'paper' ? {...m, texture_scale: 1.5, specular_channel: 'glossy', specular_scale: 0.5} : m));
  const p = materialPaint(materialProfile(parseMaterials(edited), 'paper'), k);
  assert.equal(p.grain, k.texture.fabric * 1.5);
  assert.equal(p.specular, k.specular.glossy * 0.5);
});

test('softness is required, 0..1, and reaches the paint; only smoke is soft in the system table', async () => {
  const {parseMaterials, materialProfile, materialPaint} = await load('kits.ts');
  const table = parseMaterials(materials());
  const k = kit();
  const soft = [...table.values()].filter((p) => p.softness > 0).map((p) => p.name);
  assert.deepEqual(soft, ['smoke']);
  assert.equal(materialPaint(materialProfile(table, 'smoke'), k).softness, materialProfile(table, 'smoke').softness);
  assert.equal(materialPaint(materialProfile(table, 'matte'), k).softness, 0);
  const missing = materials();
  delete missing[3].softness;
  assert.throws(() => parseMaterials(missing), /materials\[3\] thiếu trường softness/);
  const outOfRange = materials();
  outOfRange[0].softness = 1.5;
  assert.throws(() => parseMaterials(outOfRange), /materials\[0\]\.softness phải là số trong khoảng 0\.\.1/);
});
