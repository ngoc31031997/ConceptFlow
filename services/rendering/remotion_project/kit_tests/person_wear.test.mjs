// Clothes pieces on the kit's person (`<Wear slot>`): which bone carries each slot, the frame a piece
// is drawn in and how it follows every pose and view, replacing or adding to the kit's own layers,
// the far side darkened by the kit, the numbers a piece gets, and the errors of a misplaced piece.
// The astronaut and the doctor of kit_tests/fixtures are drawings written the way an asset would.
import assert from 'node:assert/strict';
import {test} from 'node:test';
import {load} from './load_kit.mjs';
import {count, loadKitRenderer} from './render_kit.mjs';

const VIEWS = ['front', 'three_quarter', 'side'];
const SLOTS = ['head', 'hair', 'back', 'torso', 'hips', 'hipHem', 'upperArm', 'foreArm', 'wrist', 'hand', 'thigh', 'shin', 'foot'];
const LIMB_SLOTS = ['upperArm', 'foreArm', 'wrist', 'hand', 'thigh', 'shin', 'foot'];
/** The bone that carries each slot (limb slots: the bone of the side drawn). */
const BONE_OF = {
  head: 'head', hair: 'head', back: 'spine', torso: 'spine', hips: 'hips', hipHem: 'hips',
  upperArm: 'arm', foreArm: 'foreArm', wrist: 'foreArm', hand: 'foreArm', thigh: 'thigh', shin: 'shin', foot: 'shin',
};

// --- reading the markup -----------------------------------------------------------------------------

const IDENTITY = [1, 0, 0, 1, 0, 0];
const multiply = (m, n) => [
  m[0] * n[0] + m[2] * n[1], m[1] * n[0] + m[3] * n[1],
  m[0] * n[2] + m[2] * n[3], m[1] * n[2] + m[3] * n[3],
  m[0] * n[4] + m[2] * n[5] + m[4], m[1] * n[4] + m[3] * n[5] + m[5],
];
const apply = (m, [x, y]) => [m[0] * x + m[2] * y + m[4], m[1] * x + m[3] * y + m[5]];

/** The matrix of an SVG `transform` attribute (translate, rotate, scale, matrix). */
function parseTransform(text) {
  let m = IDENTITY;
  for (const [, op, args] of text.matchAll(/(\w+)\(([^)]*)\)/g)) {
    const a = args.split(/[\s,]+/).filter(Boolean).map(Number);
    if (op === 'translate') m = multiply(m, [1, 0, 0, 1, a[0], a[1] ?? 0]);
    else if (op === 'scale') m = multiply(m, [a[0], 0, 0, a[1] ?? a[0], 0, 0]);
    else if (op === 'matrix') m = multiply(m, a);
    else if (op === 'rotate') {
      const r = (a[0] * Math.PI) / 180;
      const [cx, cy] = [a[1] ?? 0, a[2] ?? 0];
      m = multiply(m, [1, 0, 0, 1, cx, cy]);
      m = multiply(m, [Math.cos(r), Math.sin(r), -Math.sin(r), Math.cos(r), 0, 0]);
      m = multiply(m, [1, 0, 0, 1, -cx, -cy]);
    } else throw new Error(`transform ${op} not handled`);
  }
  return m;
}

/**
 * Every `<Wear>` piece group of the figure's markup, in drawing order: its slot and side, the matrix
 * from the piece's frame to the figure's box, the bones around it (innermost last) and whether it
 * is inside the kit's darkening filter.
 */
function wearGroups(markup) {
  const svg = markup.indexOf('<svg');
  const stack = [];
  const groups = [];
  for (const [, close, name, attrs, selfClose] of markup.slice(svg).matchAll(/<(\/?)([a-zA-Z][\w:-]*)([^>]*?)(\/?)>/g)) {
    if (close) {
      stack.pop();
      continue;
    }
    const parent = stack[stack.length - 1] ?? {m: IDENTITY, bones: [], dark: false, depth: 0};
    const attr = (k) => new RegExp(`\\s${k}="([^"]*)"`).exec(attrs)?.[1];
    const t = name === 'svg' ? null : attr('transform');
    const node = {
      m: t ? multiply(parent.m, parseTransform(t)) : parent.m,
      bones: attr('data-cf-bone') ? [...parent.bones, attr('data-cf-bone')] : parent.bones,
      dark: parent.dark || (attr('filter') ?? '').includes('person-far'),
    };
    if (attr('data-cf-wear')) groups.push({slot: attr('data-cf-wear'), side: attr('data-cf-side') ?? null, ...node});
    if (!selfClose) stack.push(node);
  }
  return groups;
}

const near2 = (a, b, eps, what) => assert.ok(Math.hypot(a[0] - b[0], a[1] - b[1]) < eps, `${what}: ${a} != ${b}`);

/** A person dressed with one small probe piece per slot; `seen` collects the numbers each piece got. */
function probe(K, h, props, seen = []) {
  const pieces = SLOTS.map((slot) =>
    h(K.Wear, {key: slot, slot}, (b) => {
      seen.push(b);
      return h('circle', {r: 1});
    }),
  );
  return h(K.Person, {still: true, ...props}, ...pieces);
}

// --- tests -------------------------------------------------------------------------------------------

test('the slot lists of the vocabulary: thirteen slots, the limb ones and the ones drawn per view among them', async () => {
  const V = await load('vocabulary.ts');
  assert.deepEqual([...V.PERSON_SLOTS], SLOTS);
  assert.deepEqual([...V.PERSON_LIMB_SLOTS], LIMB_SLOTS);
  assert.deepEqual([...V.PERSON_VIEW_SLOTS], ['head', 'hair', 'back', 'torso', 'hips', 'foot']);
  assert.deepEqual([...V.PERSON_SIDES], ['L', 'R']);
  assert.deepEqual([...V.WEAR_LAYERS], ['under', 'over']);
  for (const name of ['PERSON_SLOTS', 'PERSON_LIMB_SLOTS', 'PERSON_VIEW_SLOTS', 'PERSON_SIDES', 'WEAR_LAYERS']) assert.ok(name in V.VOCABULARY, name);
});

test('the shape helpers for pieces are exported from illustration; puffPoints scales points about a centre', async () => {
  const {K} = await loadKitRenderer();
  for (const name of ['Wear', 'smoothPath', 'taperPath', 'puffPoints', 'PERSON_BODY']) assert.ok(K[name], name);
  assert.deepEqual(K.puffPoints([[10, 0], [0, -20]], 1.5, [0, -10]), [[15, 5], [0, -25]]);
});

test('each slot rides its bone, a limb slot without side once on each limb, in every view', async () => {
  const {K, h, render} = await loadKitRenderer();
  for (const view of VIEWS) {
    const groups = wearGroups(render(probe(K, h, {view})));
    for (const slot of SLOTS) {
      const mine = groups.filter((g) => g.slot === slot);
      const sides = LIMB_SLOTS.includes(slot) ? ['L', 'R'] : [null];
      assert.deepEqual(mine.map((g) => g.side).sort(), [...sides].sort(), `${view} ${slot}`);
      for (const g of mine) {
        const bone = BONE_OF[slot] + (g.side ?? '');
        assert.equal(g.bones[g.bones.length - 1], bone, `${view} ${slot} ${g.side}: bones ${g.bones}`);
      }
    }
  }
});

test('pieces follow the bones in every view and pose, walking, stretched and for a child', async () => {
  const {K, h, render} = await loadKitRenderer();
  const P = K.person;
  const B = P.PERSON_BODY;
  const cases = [
    {pose: 'stand'}, {pose: 'float'}, {pose: 'cheer'}, {pose: 'sit'}, {pose: 'crouch'},
    {pose: 'walk', frame: 8}, {pose: 'walk', frame: 20}, {pose: 'float', stretch: 0.5}, {pose: 'wave', age: 'child'},
  ];
  for (const view of VIEWS) {
    for (const c of cases) {
      const age = c.age ?? 'adult';
      const frame = c.frame ?? 0;
      const seen = [];
      const markup = render(probe(K, h, {view, pose: c.pose, age, stretch: c.stretch ?? 0}, seen), frame);
      const groups = wearGroups(markup);
      const g = P.personFrame(view, age);
      const walking = c.pose === 'walk';
      const motion = {skeleton: 'humanoid', view, pose: walking ? 'stand' : c.pose, cycle: walking ? {name: 'walk'} : undefined, still: true};
      const solved = K.skeleton.solveRig(motion, frame, 30);
      const posed = P.posePerson(g, solved, {stretch: c.stretch ?? 0, ground: c.pose !== 'float'});
      const box = (p) => g.toBox(p);
      const what = (slot, side) => `${view} ${c.pose}${c.stretch ? ' stretched' : ''} ${age} ${slot} ${side ?? ''}`;
      const at = (slot, side, local) => {
        const grp = groups.find((x) => x.slot === slot && x.side === side);
        return apply(grp.m, local);
      };
      const body = (slot, side) => seen.find((b) => b.slot === slot && b.side === side);
      const eps = 1e-6;
      near2(at('head', null, g.joints.head), posed.head, eps, what('head'));
      near2(at('hair', null, g.joints.head), posed.head, eps, what('hair'));
      near2(at('torso', null, g.joints.neck), posed.place(box(g.joints.neck), ['spine']), eps, what('torso'));
      near2(at('back', null, g.joints.shoulderR), posed.place(box(g.joints.shoulderR), ['spine']), eps, what('back'));
      near2(at('hips', null, g.joints.hipL), posed.hips.L, eps, what('hips'));
      for (const side of ['L', 'R']) {
        const hem = body('hipHem', null).hem;
        near2(at('hipHem', null, hem[`knee${side}`]), posed.knee[side], eps, what('hipHem knee', side));
        near2(at('upperArm', side, [0, body('upperArm', side).length]), posed.elbow[side], eps, what('upperArm', side));
        near2(at('foreArm', side, [0, 0]), posed.elbow[side], eps, what('foreArm', side));
        near2(at('foreArm', side, [0, body('foreArm', side).length]), posed.wrist[side], eps, what('foreArm end', side));
        near2(at('wrist', side, [0, 0]), posed.wrist[side], eps, what('wrist', side));
        near2(at('hand', side, [0, B.hand.reach * g.scale.ends]), posed.hand[side], eps, what('hand', side));
        near2(at('thigh', side, [0, body('thigh', side).length]), posed.knee[side], eps, what('thigh', side));
        near2(at('shin', side, [0, 0]), posed.knee[side], eps, what('shin', side));
        near2(at('shin', side, [0, body('shin', side).length]), posed.ankle[side], eps, what('shin end', side));
        near2(at('foot', side, [0, 0]), posed.ankle[side], eps, what('foot', side));
      }
    }
  }
});

test('the numbers a piece gets: view, age, side, far, rest joints and outlines, bone length and radii, thumb, outward, hem', async () => {
  const {K, h, render} = await loadKitRenderer();
  const P = K.person;
  const B = P.PERSON_BODY;
  for (const view of VIEWS) {
    for (const age of ['adult', 'child']) {
      const seen = [];
      render(probe(K, h, {view, age}, seen));
      const g = P.personFrame(view, age);
      const turned = view !== 'front';
      for (const b of seen) {
        assert.equal(b.view, view);
        assert.equal(b.age, age);
        assert.deepEqual(b.joints, g.joints);
        assert.deepEqual(b.torso, g.torso);
        assert.deepEqual(b.pants, g.pants);
        assert.deepEqual(b.collar, g.collar);
        assert.deepEqual(b.headSize, {rx: B.head.rx * g.scale.head, ry: B.head.ry * g.scale.head});
        assert.equal(b.far, turned && b.side === 'R', `${view} ${b.slot} ${b.side}`);
        assert.equal(b.hem !== undefined, b.slot === 'hipHem', b.slot);
        if (!LIMB_SLOTS.includes(b.slot)) {
          assert.equal(b.side, null);
          assert.deepEqual([b.length, b.r1, b.r2], [0, 0, 0]);
          continue;
        }
        const bone = {upperArm: 'upperArm', foreArm: 'foreArm', wrist: 'foreArm', hand: 'foreArm', thigh: 'thigh', shin: 'shin', foot: 'shin'}[b.slot];
        assert.ok(Math.abs(b.length - B.lengths[bone] * g.scale.limbs) < 1e-9, `${view} ${age} ${b.slot} length ${b.length}`);
        assert.deepEqual([b.r1, b.r2], B.radii[bone].map((r) => r * g.scale.limbs));
        assert.equal(b.outward, b.side === 'L' ? -1 : 1);
        const arm = ['upperArm', 'foreArm', 'wrist', 'hand'].includes(b.slot);
        // The kit's thumb across the forearm (+1) is the wrist frame's -x side.
        assert.equal(b.thumb, arm ? -B.views[view].thumb[b.side] : 1, `${view} ${b.slot} ${b.side}`);
      }
      const hem = seen.find((b) => b.slot === 'hipHem').hem;
      assert.deepEqual(hem.waistL, [Math.min(...g.pants.map((p) => p[0])), g.joints.waist[1]]);
      assert.deepEqual(hem.waistR, [Math.max(...g.pants.map((p) => p[0])), g.joints.waist[1]]);
      for (const side of ['L', 'R']) {
        assert.deepEqual(hem[`knee${side}`], g.legs[side].mid, `${view} ${age}: knees at rest when standing`);
      }
    }
  }
});

test('the hem of a seated person reaches the knees as the thighs turn', async () => {
  const {K, h, render} = await loadKitRenderer();
  const P = K.person;
  for (const view of VIEWS) {
    const seen = [];
    render(probe(K, h, {view, pose: 'sit'}, seen));
    const g = P.personFrame(view, 'adult');
    const motion = {skeleton: 'humanoid', view, pose: 'sit', still: true};
    const solved = K.skeleton.solveRig(motion, 0, 30);
    const hem = seen.find((b) => b.slot === 'hipHem').hem;
    for (const side of ['L', 'R']) {
      const leg = g.legs[side];
      const short = solved.foreshorten > 0 ? P.PERSON_BODY.lengths.thigh * Math.min(1, solved.foreshorten) : 0;
      const mid = [leg.mid[0] - leg.upperDir[0] * short, leg.mid[1] - leg.upperDir[1] * short];
      const knee = K.skeleton.rotateAbout(mid, leg.top, solved.angles[`thigh${side}`]);
      near2(hem[`knee${side}`], knee, 1e-9, `${view} ${side}`);
    }
  }
});

test('the kit hangs its own skirt and coat tail from the waist and swings them with the thighs', async () => {
  const {K} = await loadKitRenderer();
  const P = K.person;
  for (const view of VIEWS) {
    const g = P.personFrame(view, 'adult');
    const pts = [[0, -40], [-40, 30], [40, 30], [-50, 90], [50, 90]];
    assert.equal(P.hemFollowingThighs(g, pts, {thighL: 0, thighR: 0}, 0), pts, 'at rest the outline is kept as it is');
    const moved = P.hemFollowingThighs(g, pts, {thighL: -30, thighR: -30}, 0);
    assert.deepEqual(moved[0], pts[0], 'the waist stays');
    // Both thighs turned alike: a point at knee height or lower turns with them.
    const low = K.skeleton.rotateAbout(pts[3], g.legs.L.top, -30);
    const lowR = K.skeleton.rotateAbout(pts[3], g.legs.R.top, -30);
    assert.ok(Math.hypot(moved[3][0] - low[0], moved[3][1] - low[1]) <= Math.hypot(low[0] - lowR[0], low[1] - lowR[1]) + 1e-9, view);
    assert.notDeepEqual(moved[3], pts[3]);
  }
  // In a turned view the front of the skirt follows the thigh that is further forward.
  const g = P.personFrame('side', 'adult');
  const front = [30, 90];
  const moved = P.hemFollowingThighs(g, [[-30, 90], front, [0, -40]], {thighL: -40, thighR: 20}, 0)[1];
  const withL = K.skeleton.rotateAbout(front, g.legs.L.top, -40);
  assert.ok(Math.hypot(moved[0] - withL[0], moved[1] - withL[1]) < 1e-9, `${moved} != ${withL}`);
});

test('replace hides the kit layer of the slot in that view and on that side; a piece without replace adds to it', async () => {
  const {K, h, render} = await loadKitRenderer();
  const P = K.person;
  for (const view of VIEWS) {
    const g = P.personFrame(view, 'adult');
    const torso = P.smoothPath(g.torso.map(g.toBox));
    const collar = P.smoothPath(g.collar.map(g.toBox), 0.6);
    const pants = P.smoothPath(g.pants.map(g.toBox));
    const plain = render(h(K.Person, {view, still: true}));
    assert.ok(plain.includes(torso) && plain.includes(collar) && plain.includes(pants), view);
    const dot = () => h('circle', {r: 2});
    const added = render(h(K.Person, {view, still: true}, h(K.Wear, {slot: 'torso'}, dot())));
    assert.ok(added.includes(torso) && added.includes(collar), `${view}: added piece keeps the shirt`);
    const replaced = render(h(K.Person, {view, still: true}, h(K.Wear, {slot: 'torso', replace: true}, dot()), h(K.Wear, {slot: 'hips', replace: true}, dot())));
    assert.ok(!replaced.includes(torso) && !replaced.includes(collar) && !replaced.includes(pants), `${view}: replaced shirt, collar and trousers`);
    const otherView = VIEWS.find((v) => v !== view);
    const elsewhere = render(h(K.Person, {view, still: true}, h(K.Wear, {slot: 'torso', view: otherView, replace: true}, dot())));
    assert.ok(elsewhere.includes(torso), `${view}: a piece for ${otherView} neither draws nor hides here`);
    assert.equal(count(elsewhere, 'data-cf-wear'), 0);
  }
});

test('a limb piece with a side replaces and dresses only that limb', async () => {
  const {K, h, render} = await loadKitRenderer();
  const skin = '#E9B99A';
  const plain = render(h(K.Person, {view: 'front', still: true, skin}));
  const oneHand = render(h(K.Person, {view: 'front', still: true, skin}, h(K.Wear, {slot: 'hand', side: 'L', replace: true}, h('circle', {r: 3}))));
  const noHands = render(h(K.Person, {view: 'front', still: true, skin}, h(K.Wear, {slot: 'hand', replace: true}, h('circle', {r: 3}))));
  const hands = (m) => count(m, 'data-cf-bone="foreArmL"') + count(m, 'data-cf-bone="foreArmR"');
  assert.equal(hands(plain), hands(oneHand));
  const handShapes = (m) => count(m, 'stop-color="#ecc1a3"');
  assert.ok(handShapes(plain) > handShapes(oneHand) && handShapes(oneHand) > handShapes(noHands), 'skin shapes: both hands, one, none');
  assert.deepEqual(wearGroups(oneHand).map((g) => [g.slot, g.side]), [['hand', 'L']]);
});

test('under goes just before the kit layer and over just after; limbs keep upper, lower, wrist, hand order', async () => {
  const {K, h, render} = await loadKitRenderer();
  for (const view of VIEWS) {
    const g = K.person.personFrame(view, 'adult');
    const torso = K.person.smoothPath(g.torso.map(g.toBox));
    const dot = (id) => h('circle', {r: 2, 'data-probe': id});
    const markup = render(
      h(
        K.Person,
        {view, still: true},
        h(K.Wear, {slot: 'torso', layer: 'under'}, dot('torso-under')),
        h(K.Wear, {slot: 'torso'}, dot('torso-over')),
        ...['hand', 'wrist', 'foreArm', 'upperArm'].map((slot) => h(K.Wear, {key: slot, slot, side: 'L'}, dot(slot))),
        ...['foot', 'shin', 'thigh'].map((slot) => h(K.Wear, {key: slot, slot, side: 'L'}, dot(slot))),
        h(K.Wear, {slot: 'back'}, dot('back')),
      ),
    );
    const at = (id) => markup.indexOf(`data-probe="${id}"`);
    const shirt = markup.indexOf(torso);
    assert.ok(at('back') < at('torso-under') && at('torso-under') < shirt && shirt < at('torso-over'), view);
    assert.ok(at('upperArm') < at('foreArm') && at('foreArm') < at('wrist') && at('wrist') < at('hand'), `${view} arm`);
    assert.ok(at('thigh') < at('shin') && at('shin') < at('foot'), `${view} leg`);
  }
});

test('the kit darkens the far limb, pieces included, in the turned views only', async () => {
  const {K, h, render} = await loadKitRenderer();
  for (const view of VIEWS) {
    for (const g of wearGroups(render(probe(K, h, {view})))) {
      assert.equal(g.dark, view !== 'front' && g.side === 'R', `${view} ${g.slot} ${g.side}`);
    }
  }
});

test('pieces may come in fragments and arrays; anything else is still what the person holds', async () => {
  const {K, h, React, render} = await loadKitRenderer();
  const markup = render(
    h(
      K.Person,
      {pose: 'hold', still: true},
      h(React.Fragment, null, h(K.Wear, {slot: 'back'}, h('circle', {r: 1})), [h(K.Wear, {key: 'a', slot: 'torso'}, h('circle', {r: 1}))]),
      h('span', {id: 'held-thing'}, 'cup'),
    ),
  );
  assert.deepEqual(wearGroups(markup).map((g) => g.slot), ['back', 'torso']);
  const held = markup.slice(markup.lastIndexOf('</svg>'));
  assert.ok(held.includes('held-thing') && !held.includes('data-cf-wear'), held);
});

test('a misplaced or wrong piece is an error that says what is allowed', async () => {
  const {K, h, render} = await loadKitRenderer();
  const dress = (props, children = h('circle', {r: 1})) => () => render(h(K.Person, {still: true}, h(K.Wear, props, children)));
  assert.throws(dress({slot: 'tail'}), /<Wear> không có chỗ gắn "tail" \(có: head, hair, back/);
  assert.throws(dress({slot: 'head', view: 'back'}), /<Wear slot="head"> không có góc "back" \(có: front, three_quarter, side\)/);
  assert.throws(dress({slot: 'head', layer: 'top'}), /không có lớp "top" \(có: under, over\)/);
  assert.throws(dress({slot: 'hand', side: 'left'}), /không có bên "left" \(có: L, R\)/);
  assert.throws(dress({slot: 'torso', side: 'L'}), /<Wear slot="torso"> không nhận side: side chỉ dùng cho chỗ gắn ở tay chân \(upperArm, foreArm, wrist, hand, thigh, shin, foot\)/);
  assert.throws(dress({slot: 'hipHem'}), /<Wear slot="hipHem"> phải có con dạng hàm/);
  assert.doesNotThrow(dress({slot: 'hipHem'}, () => null));
  assert.throws(() => render(h(K.Wear, {slot: 'head'}, h('circle', {r: 1}))), /<Wear slot="head"> phải là con trực tiếp của <Person>/);
  assert.throws(
    () => render(h(K.Person, {still: true}, h('g', null, h(K.Wear, {slot: 'head'}, h('circle', {r: 1}))))),
    /<Wear> phải là con trực tiếp của <Person>/,
  );
});

test('the astronaut fixture dresses every slot it names in the three views, standing, adrift, walking and stretched', async () => {
  const {K, h, render} = await loadKitRenderer();
  const {Astronaut} = K.fixtures.astronaut;
  for (const angle of VIEWS) {
    const g = K.person.personFrame(angle, 'adult');
    const shirt = K.person.smoothPath(g.torso.map(g.toBox));
    for (const state of ['stand', 'float', 'walk', 'stretch']) {
      const markup = render(h(Astronaut, {angle, state}), 8);
      const groups = wearGroups(markup);
      const slots = (side) => groups.filter((x) => x.side === side).map((x) => x.slot);
      assert.deepEqual(slots(null), ['back', 'head', 'torso', 'hips', 'head'], `${angle} ${state}`);
      for (const side of ['L', 'R']) {
        const expected = ['upperArm', 'foreArm', ...(side === 'L' ? ['wrist'] : []), 'hand', 'thigh', 'shin', 'foot'];
        assert.deepEqual(slots(side).sort(), expected.sort(), `${angle} ${state} ${side}`);
      }
      assert.ok(!markup.includes(shirt), `${angle} ${state}: the suit replaces the shirt`);
    }
  }
});

test('the doctor fixture hangs its coat tail on hipHem from the hem numbers', async () => {
  const {K, h, render} = await loadKitRenderer();
  const {Doctor} = K.fixtures.doctor;
  for (const angle of VIEWS) {
    for (const state of ['stand', 'walk', 'sit']) {
      const groups = wearGroups(render(h(Doctor, {angle, state}), 12));
      assert.equal(groups.filter((x) => x.slot === 'hipHem').length, 1, `${angle} ${state}`);
    }
  }
});

test('without pieces the person draws no piece group', async () => {
  const {K, h, render} = await loadKitRenderer();
  for (const view of VIEWS) assert.equal(count(render(h(K.Person, {view, outfit: 'coat'})), 'data-cf-wear'), 0);
});
