// The kit's person: body numbers, the map into the box, the three views, the bones it draws
// (some more than once, to layer limbs between body parts) and the face pieces it uses.
import assert from 'node:assert/strict';
import {readFileSync} from 'node:fs';
import path from 'node:path';
import {fileURLToPath} from 'node:url';
import {test} from 'node:test';
import {load, near} from './load_kit.mjs';
import {count, loadKitRenderer} from './render_kit.mjs';

const here = path.dirname(fileURLToPath(import.meta.url));
const body = JSON.parse(readFileSync(path.join(here, '..', 'src', 'conceptflow-mini', 'person-body.json'), 'utf8'));
const VIEWS = ['front', 'three_quarter', 'side'];
const BONES = ['hips', 'spine', 'head', 'armL', 'foreArmL', 'armR', 'foreArmR', 'thighL', 'shinL', 'thighR', 'shinR'];

/** The `viewBox` of the figure's own <svg> (the first one in the markup). */
const viewBox = (markup) => /<svg[^>]*viewBox="([^"]+)"/.exec(markup)[1].split(' ').map(Number);

test('the views of the body table are the views of the vocabulary, each with the same joints and limbs', async () => {
  const {PERSON_VIEWS} = await load('vocabulary.ts');
  assert.deepEqual(Object.keys(body.views), [...PERSON_VIEWS]);
  for (const view of VIEWS) {
    const v = body.views[view];
    assert.deepEqual(Object.keys(v.joints).sort(), ['head', 'hipL', 'hipR', 'neck', 'root', 'shoulderL', 'shoulderR', 'waist'], view);
    assert.deepEqual(Object.keys(v.rest).sort(), ['armL', 'armR', 'legL', 'legR'], view);
    assert.ok(v.torso.length >= 3 && v.pants.length >= 3 && v.collar.length >= 3, view);
  }
  assert.equal(body.views.front.farBehind, false);
  assert.equal(body.views.three_quarter.farBehind, true);
  assert.equal(body.views.side.farBehind, true);
});

test('the sole and the top in the body table are the measured ones of an adult seen from the front', async () => {
  const {personFrame} = await load('person.tsx');
  const front = personFrame('front', 'adult');
  near(front.sole, body.sole, 0.5);
  near(front.crown, body.top, 0.5);
});

test('every view and age stands on the floor of the box; an adult reaches the top of the box', async () => {
  const {personFrame, PERSON_SCALE} = await load('person.tsx');
  near(PERSON_SCALE, (body.floor - body.boxTop) / (body.sole - body.top));
  for (const view of VIEWS) {
    for (const age of ['child', 'adult', 'elder']) {
      const g = personFrame(view, age);
      near(g.toBox([0, g.sole])[1], body.floor, 1e-9);
      near(g.toBox([0, 0])[0], body.box[0] / 2, 1e-9);
    }
    near(personFrame(view, 'adult').toBox([0, personFrame(view, 'adult').crown])[1], body.boxTop, 3);
  }
});

test('a child is shorter than an adult, with the head lower in the box and the feet on the same floor', async () => {
  const {personFrame} = await load('person.tsx');
  const adult = personFrame('front', 'adult');
  const child = personFrame('front', 'child');
  const top = (g) => g.toBox([0, g.crown])[1];
  assert.ok(top(child) > top(adult) + 30, `child top ${top(child)}, adult top ${top(adult)}`);
  assert.ok(Math.abs(top(child) - 90) < 15, `child top ${top(child)}`);
});

test('the limbs at rest follow the rest angles of the body table', async () => {
  const {personFrame, limbDirection} = await load('person.tsx');
  for (const view of VIEWS) {
    const g = personFrame(view, 'adult');
    const [upper, lower] = body.views[view].rest.armL;
    const elbow = g.arms.L.mid;
    const shoulder = body.views[view].joints.shoulderL;
    near(elbow[0], shoulder[0] + limbDirection(upper)[0] * body.lengths.upperArm, 1e-9);
    near(elbow[1], shoulder[1] + limbDirection(upper)[1] * body.lengths.upperArm, 1e-9);
    near(Math.hypot(g.arms.L.tip[0] - elbow[0], g.arms.L.tip[1] - elbow[1]), body.lengths.foreArm, 1e-9);
    near(g.arms.L.lowerDir[0], limbDirection(lower)[0], 1e-9);
  }
});

test('an unknown view or age is an error naming the ones that exist', async () => {
  const {personFrame} = await load('person.tsx');
  assert.throws(() => personFrame('back', 'adult'), /góc "back" \(có: front, three_quarter, side\)/);
  assert.throws(() => personFrame('front', 'baby'), /tuổi "baby" \(có: child, adult, elder\)/);
});

test('the shape helpers close their paths: a tapered capsule, a smooth outline through its points, a turned ellipse', async () => {
  const {taperPath, smoothPath, ellipsePath} = await load('person.tsx');
  const taper = taperPath([0, 0], [0, 100], 10, 6);
  assert.equal(taper, 'M-10,0L-6,100A6,6 0 0 0 6,100L10,0A10,10 0 0 0 -10,0Z');
  const smooth = smoothPath([[0, 0], [10, 0], [10, 10], [0, 10]]);
  assert.ok(smooth.startsWith('M0,0C') && smooth.endsWith(' 0,0Z'), smooth);
  for (const p of ['10,0', '10,10', '0,10']) assert.ok(smooth.includes(` ${p}C`) || smooth.includes(` ${p}Z`), p);
  assert.throws(() => smoothPath([[0, 0], [1, 1]]), /ít nhất 3 điểm/);
  assert.equal(ellipsePath([0, 0], 5, 3, 90), 'M0,5A5,3 90 1 0 0,-5A5,3 90 1 0 0,5Z');
});

test('a bone may be drawn more than once under the same parent, turned by the same angle each time', async () => {
  const {h, render, K} = await loadKitRenderer();
  const {Rig, Bone} = K.skeleton;
  const limb = (side) =>
    h(Bone, {name: `arm${side}`, pivot: [0, 0]}, h(Bone, {name: `foreArm${side}`, pivot: [0, 10]}));
  const leg = (side) => h(Bone, {name: `thigh${side}`, pivot: [0, 50]}, h(Bone, {name: `shin${side}`, pivot: [0, 70]}));
  const markup = render(
    h(
      'svg',
      null,
      h(
        Rig,
        {skeleton: 'humanoid', pose: 'ouch', height: 100, still: true},
        h(
          Bone,
          {name: 'hips', pivot: [0, 50]},
          h(Bone, {name: 'spine', pivot: [0, 40]}, limb('R')),
          leg('R'),
          leg('L'),
          h(Bone, {name: 'spine', pivot: [0, 40]}, h(Bone, {name: 'head', pivot: [0, 20]}), limb('L')),
        ),
      ),
    ),
  );
  const spines = [...markup.matchAll(/data-cf-bone="spine" transform="([^"]+)"/g)].map((m) => m[1]);
  assert.equal(spines.length, 2);
  assert.equal(spines[0], spines[1]);
  assert.equal(spines[0], 'rotate(8 0 40)');
});

test('a bone drawn under the wrong parent is still refused', async () => {
  const {h, render, K} = await loadKitRenderer();
  const {Rig, Bone} = K.skeleton;
  assert.throws(
    () => render(h('svg', null, h(Rig, {skeleton: 'humanoid', height: 100, still: true}, h(Bone, {name: 'hips', pivot: [0, 0]}, h(Bone, {name: 'head', pivot: [0, 0]}))))),
    /Xương "head" phải nằm trong xương "spine", không phải "hips"/,
  );
});

test('a person draws every bone of the humanoid skeleton in each view, layering spine and head more than once', async () => {
  const {h, render, K} = await loadKitRenderer();
  for (const view of VIEWS) {
    const markup = render(h(K.Person, {view, still: true}));
    for (const bone of BONES) assert.ok(markup.includes(`data-cf-bone="${bone}"`), `${view}: ${bone}`);
    assert.ok(count(markup, 'data-cf-bone="spine"') >= 2, view);
    assert.equal(count(markup, 'data-cf-bone="head"'), 2, view);
    assert.equal(count(markup, 'data-cf-bone="hips"'), 1, view);
  }
});

test('the far arm and leg are darkened by the kit in the turned views only', async () => {
  const {h, render, K} = await loadKitRenderer();
  const darkened = (markup) => count(markup, 'filter="url(#person-far');
  assert.equal(darkened(render(h(K.Person, {view: 'front', still: true}))), 0);
  for (const view of ['three_quarter', 'side']) {
    const markup = render(h(K.Person, {view, still: true}));
    assert.equal(darkened(markup), 2, view);
    assert.ok(markup.includes('<feFuncR type="linear" slope="0.82"'), view);
  }
});

test('the box is 260 x 420 standing, 260 x 234 in the bust framing from just above the hair', async () => {
  const {h, render, K} = await loadKitRenderer();
  const {personFrame} = K.person;
  assert.deepEqual(viewBox(render(h(K.Person, {still: true}))), [0, 0, 260, 420]);
  for (const view of VIEWS) {
    for (const age of ['adult', 'child']) {
      const g = personFrame(view, age);
      const [vx, vy, vw, vh] = viewBox(render(h(K.Person, {view, age, framing: 'bust', still: true})));
      assert.deepEqual([vx, vw, vh], [0, 260, 234], `${view} ${age}`);
      near(vy, g.toBox([0, g.crown])[1] - 24, 1e-9);
    }
  }
});

test('the ground shadow is drawn only for a person on the ground', async () => {
  const {h, render, K} = await loadKitRenderer();
  const shadows = (markup) => count(markup, `cy="${body.floor}"`);
  assert.equal(shadows(render(h(K.Person, {still: true}))), 1);
  assert.equal(shadows(render(h(K.Person, {still: true, ground: false}))), 0);
  assert.equal(shadows(render(h(K.Person, {still: true, framing: 'bust'}))), 0);
});

test('every pose, age, outfit, hair style and mood of the vocabulary draws in each view', async () => {
  const {h, render, K} = await loadKitRenderer();
  const V = await load('vocabulary.ts');
  for (const view of VIEWS) {
    for (const pose of V.PERSON_POSES) render(h(K.Person, {view, pose, still: true}), 12);
    for (const age of V.PERSON_AGES) render(h(K.Person, {view, age}));
    for (const outfit of V.PERSON_OUTFITS) render(h(K.Person, {view, outfit, still: true}));
    for (const hairStyle of V.HAIR_STYLES) render(h(K.Person, {view, hairStyle, glasses: true, still: true}));
    for (const mood of V.MOODS) render(h(K.Person, {view, mood, talking: true}), 40);
  }
});

test('a person with a view, outfit or hair style outside the vocabulary is an error naming the valid ones', async () => {
  const {h, render, K} = await loadKitRenderer();
  assert.throws(() => render(h(K.Person, {view: 'back'})), /góc "back" \(có: front, three_quarter, side\)/);
  assert.throws(() => render(h(K.Person, {outfit: 'suit'})), /trang phục "suit" \(có: shirt, coat, dress\)/);
  assert.throws(() => render(h(K.Person, {hairStyle: 'mohawk'})), /kiểu tóc "mohawk" \(có: short, long, bald, bun\)/);
});

test('a dress hides the trousers block and a coat adds its opening and tail', async () => {
  const {h, render, K} = await loadKitRenderer();
  const shirt = render(h(K.Person, {still: true}));
  const dress = render(h(K.Person, {outfit: 'dress', still: true}));
  const coat = render(h(K.Person, {outfit: 'coat', still: true}));
  // The trousers block carries the belt line, drawn in the default pants colour darkened by 0.3.
  const belt = `stroke="${K.shadeOf('#2D3E73', -0.3)}"`;
  assert.ok(shirt.includes(belt) && coat.includes(belt) && !dress.includes(belt));
  assert.ok(count(coat, '<path') > count(shirt, '<path'));
});

test('one eye or one brow of the pair is drawn where the pair puts it', async () => {
  const {h, render, K} = await loadKitRenderer();
  const {Eyes, Brows} = K.skeleton;
  const eyes = (only) => render(h('svg', null, h(Eyes, {cx: 100, cy: 50, gap: 40, size: 5, only, mood: 'neutral', still: true})));
  assert.equal(count(eyes(undefined), '<circle'), 2);
  assert.match(eyes('L'), /^<svg><g><circle cx="80" cy="50" r="4" fill="[^"]+"><\/circle><\/g><\/svg>$/);
  assert.match(eyes('R'), /^<svg><g><circle cx="120" cy="50" r="4" fill="[^"]+"><\/circle><\/g><\/svg>$/);
  const brows = (only) => render(h('svg', null, h(Brows, {cx: 100, cy: 30, gap: 40, size: 7, only, mood: 'neutral'})));
  assert.equal(count(brows(undefined), '<path'), 2);
  assert.match(brows('L'), /d="M73 30 L87 30"/);
  assert.equal(count(brows('R'), '<path'), 1);
  assert.match(brows('R'), /d="M113 30 L127 30"/);
  assert.throws(() => eyes('C'), /only của mắt\/lông mày phải là 'L' hoặc 'R'/);
  assert.throws(() => brows('C'), /only của mắt\/lông mày phải là 'L' hoặc 'R'/);
});

/** The `M x y Q cx cy x y` paths of `markup`: the face strokes (mouth, arched brows, closed eyes) are the only ones drawn this way. */
function quadraticStrokes(markup) {
  const out = [];
  for (const m of markup.matchAll(/ d="M(\S+) (\S+) Q(\S+) (\S+) (\S+) (\S+)"/g)) {
    const [, , y0, , cy, , y1] = m.map(Number);
    out.push({y0, cy, y1, d: m[0]});
  }
  return out;
}

test('a person at rest smiles lightly and arches the brows in every view; talking and other moods draw the kit face', async () => {
  const {h, render, K} = await loadKitRenderer();
  for (const view of VIEWS) {
    const rest = quadraticStrokes(render(h(K.Person, {view, still: true})));
    const smiles = rest.filter((s) => s.cy > s.y0 + 1);
    const arches = rest.filter((s) => s.cy < s.y0 - 1);
    assert.equal(smiles.length, 1, `${view}: one smile`);
    assert.equal(arches.length, view === 'front' ? 2 : view === 'three_quarter' ? 2 : 1, `${view}: arched brows`);
    // The kit's own neutral mouth is flat: the person draws something else.
    const flat = rest.filter((s) => Math.abs(s.cy - s.y0) <= 1 && s.y0 === s.y1);
    assert.equal(flat.length, 0, `${view}: no flat mouth`);
    for (const mood of ['happy', 'sad', 'worried', 'surprised', 'pain', 'angry']) {
      const strokes = quadraticStrokes(render(h(K.Person, {view, still: true, mood})));
      assert.equal(rest.some((r) => strokes.some((s) => s.d === r.d)), false, `${view} ${mood}: the resting face is not reused`);
    }
    const talking = quadraticStrokes(render(h(K.Person, {view, still: true, talking: true})));
    assert.equal(talking.filter((s) => s.cy > s.y0 + 1).length, 0, `${view}: talking opens the kit mouth instead of smiling`);
  }
});

test('the kit mouth and brows keep their neutral drawing for every other user', async () => {
  const {h, render, K} = await loadKitRenderer();
  const {Mouth, Brows} = K.skeleton;
  assert.match(render(h('svg', null, h(Mouth, {cx: 100, cy: 50, width: 18, mood: 'neutral'}))), /d="M91 50 Q100 50 109 50"/);
  assert.match(render(h('svg', null, h(Mouth, {cx: 100, cy: 50, width: 18, mood: 'sad'}))), /d="M91 50 Q100 42.8 109 50"/);
  assert.match(render(h('svg', null, h(Brows, {cx: 100, cy: 30, gap: 40, size: 7, mood: 'neutral'}))), /d="M73 30 L87 30"/);
});
