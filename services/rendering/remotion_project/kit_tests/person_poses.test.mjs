// The person's poses in each view: the pose tables, drifting, cycles in the turned views, stretch,
// the held object, reach and lookAt through the whole bone chain, and the stool of the sitting pose.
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
const H = body.box[1];

/** The drifting pose of the approved prototype, in its absolute degrees (0 = down, +90 = screen right). */
const PROTOTYPE_FLOAT = {
  front: {tilt: -5, head: -6, armN: [-104, -138], armF: [100, 128], legN: [-20, 6], legF: [12, 58]},
  three_quarter: {tilt: 9, head: 6, armN: [-112, -146], armF: [108, 138], legN: [-26, 12], legF: [20, 68]},
  side: {tilt: 26, head: -14, armN: [136, 104], armF: [-148, -118], legN: [32, -24], legF: [-18, -70]},
};

/** A pose of the view table as the rig frame `posePerson` takes, `still` (no drift) and on its own. */
function rigFrame(def) {
  return {angles: def.angles, lower: def.lower ?? 0, lift: def.lift ?? 0, squash: 1, foreshorten: def.foreshorten ?? 0};
}

test('every pose of the vocabulary but walk is in the table of each view, and nothing else', async () => {
  const {HUMANOID_VIEW_POSES} = await load('skeleton.tsx');
  const {PERSON_POSES, PERSON_VIEWS} = await load('vocabulary.ts');
  assert.deepEqual(Object.keys(HUMANOID_VIEW_POSES).sort(), [...PERSON_VIEWS].sort());
  const poses = PERSON_POSES.filter((p) => p !== 'walk').sort();
  for (const view of VIEWS) assert.deepEqual(Object.keys(HUMANOID_VIEW_POSES[view]).sort(), poses, view);
});

test('the front table has the angles of HUMANOID_POSES, which keeps its values for every other rig', async () => {
  const {HUMANOID_VIEW_POSES, HUMANOID_POSES, POSES} = await load('skeleton.tsx');
  for (const [name, def] of Object.entries(HUMANOID_POSES)) assert.deepEqual(HUMANOID_VIEW_POSES.front[name].angles, def.angles, name);
  assert.equal(POSES.humanoid, HUMANOID_POSES);
  assert.equal(HUMANOID_POSES.sit.lower, 0.28);
  assert.equal(HUMANOID_POSES.crouch.lower, 0.2);
  assert.equal(HUMANOID_POSES.jump.lift, 0.14);
});

test('float is the prototype pose converted to rig angles relative to each view at rest', async () => {
  const {HUMANOID_VIEW_POSES} = await load('skeleton.tsx');
  const convert = (proto, rest) => [-(proto[0] - rest[0]), -((proto[1] - proto[0]) - (rest[1] - rest[0]))];
  for (const view of VIEWS) {
    const p = PROTOTYPE_FLOAT[view];
    const rest = body.views[view].rest;
    const a = HUMANOID_VIEW_POSES[view].float.angles;
    const expect = {
      hips: p.tilt,
      head: p.head,
      ...Object.fromEntries([['arm', 'foreArm', 'L', p.armN, rest.armL], ['arm', 'foreArm', 'R', p.armF, rest.armR], ['thigh', 'shin', 'L', p.legN, rest.legL], ['thigh', 'shin', 'R', p.legF, rest.legR]]
        .flatMap(([up, low, side, proto, r]) => {
          const [u, l] = convert(proto, r);
          return [[`${up}${side}`, u], [`${low}${side}`, l]];
        })),
    };
    for (const [bone, value] of Object.entries(expect)) near(a[bone] ?? 0, value, 1e-9);
  }
});

test('a view is only for the humanoid skeleton and must be one of its views', async () => {
  const {solveRig, poseAt, cycleAngles} = await load('skeleton.tsx');
  assert.throws(() => solveRig({skeleton: 'fish', view: 'side', still: true}, 0, 30), /view chỉ dùng cho bộ xương humanoid/);
  assert.throws(() => cycleAngles('quadruped', {name: 'walk'}, 0.2, 'side'), /view chỉ dùng cho bộ xương humanoid/);
  assert.throws(() => poseAt('humanoid', 'stand', [], 0, 'back'), /không có góc "back"/);
  assert.throws(() => poseAt('humanoid', 'moonwalk', [], 0, 'side'), /moonwalk.*góc side/);
  near(poseAt('humanoid', 'stand', [{at: 0.5, pose: 'wave'}], 1, 'side').angles.armL, -150);
});

test('poses blend within one view, drop and lift included', async () => {
  const {solveRig, HUMANOID_VIEW_POSES} = await load('skeleton.tsx');
  const f = solveRig({skeleton: 'humanoid', view: 'side', pose: 'stand', blendTo: {pose: 'sit', t: 0.5}, still: true}, 0, 30);
  near(f.angles.thighL, HUMANOID_VIEW_POSES.side.sit.angles.thighL / 2);
  near(f.lower, HUMANOID_VIEW_POSES.side.sit.lower / 2);
});

test('a drifting pose sways slowly when not still, and holds its angles when still', async () => {
  const {solveRig, HUMANOID_VIEW_POSES} = await load('skeleton.tsx');
  const motion = {skeleton: 'humanoid', view: 'three_quarter', pose: 'float'};
  const held = solveRig({...motion, still: true}, 40, 30);
  for (const [bone, value] of Object.entries(HUMANOID_VIEW_POSES.three_quarter.float.angles)) near(held.angles[bone], value);
  const moving = [10, 40, 70].map((frame) => solveRig({...motion, still: false}, frame, 30).angles.hips);
  assert.ok(new Set(moving.map((v) => v.toFixed(3))).size === 3, `hips sway: ${moving}`);
  for (const v of moving) assert.ok(Math.abs(v - 9) <= 2 + 1e-9, `hips ${v} within 2 degrees of the pose`);
  // A pose without drift does not sway.
  const stand = [10, 40].map((frame) => solveRig({skeleton: 'humanoid', view: 'side', pose: 'stand'}, frame, 30).angles.hips);
  near(stand[0], 0);
  near(stand[1], 0);
});

test('the front walk is the one other humanoid rigs use; turned views step forward and back', async () => {
  const {cycleAngles} = await load('skeleton.tsx');
  for (const name of ['walk', 'run']) {
    for (let t = 0; t < 1.2; t += 0.05) assert.deepEqual(cycleAngles('humanoid', {name}, t, 'front'), cycleAngles('humanoid', {name}, t), `${name} ${t}`);
  }
  for (const view of ['three_quarter', 'side']) {
    for (const name of ['walk', 'run']) {
      const period = name === 'run' ? 0.6 : 1;
      for (let i = 0; i < 40; i += 1) {
        const t = (i / 40) * period;
        const a = cycleAngles('humanoid', {name}, t, view);
        near(a.thighL, -a.thighR);
        // Each arm swings against the leg of its side: opposite signs (or both zero).
        assert.ok(a.armL * a.thighL <= 1e-9 && a.armR * a.thighR <= 1e-9, `${view} ${name} ${t}`);
        // Knees fold only backward.
        assert.ok(a.shinL >= 0 && a.shinR >= 0, `${view} ${name} ${t}`);
        // The leg moving forward (its thigh angle falling) is the one whose knee folds.
        const next = cycleAngles('humanoid', {name}, t + period / 400, view);
        if (a.shinL > 1) assert.ok(next.thighL < a.thighL, `${view} ${name} ${t}: near knee folds while the near leg swings forward`);
        if (a.shinR > 1) assert.ok(next.thighR < a.thighR, `${view} ${name} ${t}: far knee folds while the far leg swings forward`);
        near(a.foreArmL, name === 'run' ? -50 : 0);
        near(a.foreArmR, name === 'run' ? -50 : 0);
      }
      near(cycleAngles('humanoid', {name}, 0.13, view).thighL, cycleAngles('humanoid', {name}, 0.13 + period, view).thighL);
    }
    const quarter = cycleAngles('humanoid', {name: 'walk'}, 0.25, view);
    near(quarter.thighL, -24 * (view === 'side' ? 1 : 0.85));
  }
});

test('in every view, sitting and crouching rest the soles on the floor, for an adult and a child', async () => {
  const {personFrame, posePerson} = await load('person.tsx');
  const {HUMANOID_VIEW_POSES} = await load('skeleton.tsx');
  for (const view of VIEWS) {
    for (const age of ['adult', 'child']) {
      for (const pose of ['stand', 'sit', 'crouch', 'wave', 'ouch', 'lookUp']) {
        const p = posePerson(personFrame(view, age), rigFrame(HUMANOID_VIEW_POSES[view][pose]), {stretch: 0, ground: true});
        near(Math.max(p.soleY.L, p.soleY.R), body.floor, 1.5);
      }
    }
  }
});

test('with stretch 0 every pose keeps hands, elbows, knees and feet in the box, but for jump and float', async () => {
  const {personFrame, posePerson} = await load('person.tsx');
  const {HUMANOID_VIEW_POSES} = await load('skeleton.tsx');
  // Measured allowance outside the box: jump rises above it by its lift (the head and hands); the
  // prototype's float spreads a hand (front) and the far foot (side) up to about 12 box units past the
  // sides; the front point and reach (angles kept from HUMANOID_POSES) put the hand about 17 and 1
  // past the right side.
  const SIDES = {float: 15, point: 20, reach: 5};
  for (const view of VIEWS) {
    for (const age of ['adult', 'child']) {
      for (const [pose, def] of Object.entries(HUMANOID_VIEW_POSES[view])) {
        const p = posePerson(personFrame(view, age), rigFrame(def), {stretch: 0, ground: pose !== 'float'});
        const points = ['L', 'R'].flatMap((s) => [p.hand[s], p.elbow[s], p.knee[s], p.ankle[s]]);
        const sides = SIDES[pose] ?? 0;
        const above = (def.lift ?? 0) * H;
        for (const [x, y] of points) {
          assert.ok(x >= -sides && x <= body.box[0] + sides, `${view} ${age} ${pose}: x ${x}`);
          assert.ok(y >= -above && y <= body.floor, `${view} ${age} ${pose}: y ${y}`);
        }
        assert.ok(Math.max(p.soleY.L, p.soleY.R) <= body.floor + 1.5, `${view} ${age} ${pose}: soles ${p.soleY.L} ${p.soleY.R}`);
      }
    }
  }
});

test('stretch lengthens and narrows the body: on the ground from the soles, adrift from mid-body', async () => {
  const {personFrame, posePerson, stretchAmount} = await load('person.tsx');
  const {HUMANOID_VIEW_POSES} = await load('skeleton.tsx');
  assert.equal(stretchAmount(-1), 0);
  assert.equal(stretchAmount(3), 1);
  assert.throws(() => stretchAmount(NaN), /stretch của Person phải là số 0\.\.1/);
  for (const view of VIEWS) {
    const g = personFrame(view, 'adult');
    const stand = rigFrame(HUMANOID_VIEW_POSES[view].stand);
    const at = (stretch, ground, frame = stand) => posePerson(g, frame, {stretch, ground});
    // On the ground the soles stay on the floor and the head rises by 0.38 of its height above them.
    near(Math.max(at(1, true).soleY.L, at(1, true).soleY.R), body.floor, 1e-6);
    near(body.floor - at(1, true).head[1], (body.floor - at(0, true).head[1]) * 1.38, 1e-6);
    near(body.floor - at(0.5, true).head[1], (body.floor - at(0, true).head[1]) * 1.19, 1e-6);
    // Adrift the middle of the body stays put: the head rises and the feet sink by the same share.
    const root = g.toBox(g.joints.root);
    near(root[1] - at(1, false).head[1], (root[1] - at(0, false).head[1]) * 1.38, 1e-6);
    near(at(1, false).ankle.L[1] - root[1], (at(0, false).ankle.L[1] - root[1]) * 1.38, 1e-6);
    // Narrower across the body.
    near(at(1, true).hips.R[0] - at(1, true).hips.L[0], (at(0, true).hips.R[0] - at(0, true).hips.L[0]) * 0.72, 1e-6);
    // A tilted body stretches along itself: the hips' tilt turns the stretched figure.
    const float = rigFrame(HUMANOID_VIEW_POSES[view].float);
    const a = posePerson(g, float, {stretch: 1, ground: false});
    const tilt = (float.angles.hips * Math.PI) / 180;
    const axis = [-Math.sin(tilt), Math.cos(tilt)];
    const along = (p) => (p[0] - root[0]) * axis[0] + (p[1] - root[1]) * axis[1];
    const b = posePerson(g, float, {stretch: 0, ground: false});
    near(along(a.head), along(b.head) * 1.38, 1e-6);
  }
});

test('a pose that is float (and moves to float) is off the ground by default: no shadow', async () => {
  const {h, render, K} = await loadKitRenderer();
  const shadows = (markup) => count(markup, `cy="${body.floor}"`);
  for (const view of VIEWS) {
    assert.equal(shadows(render(h(K.Person, {view, pose: 'float', still: true}))), 0, view);
    assert.equal(shadows(render(h(K.Person, {view, pose: 'float', toPose: 'float', still: true}))), 0, view);
    assert.equal(shadows(render(h(K.Person, {view, pose: 'stand', toPose: 'float', poseT: 0.5, still: true}))), 1, view);
    assert.equal(shadows(render(h(K.Person, {view, pose: 'float', ground: true, still: true}))), 1, view);
  }
});

test('stretch is drawn inside the hips bone; out of range is kept to 0..1 and not a number is an error', async () => {
  const {h, render, K} = await loadKitRenderer();
  for (const view of VIEWS) {
    const markup = render(h(K.Person, {view, stretch: 1, still: true}));
    assert.match(markup, /data-cf-bone="hips"[^>]*><g transform="translate\(130 410\) scale\(0\.72 1\.38\) translate\(-130 -410\)"/, view);
    assert.ok(!render(h(K.Person, {view, still: true})).includes('scale(0.72'), view);
    assert.ok(render(h(K.Person, {view, stretch: 5, still: true})).includes('scale(0.72 1.38)'), view);
  }
  assert.throws(() => render(h(K.Person, {stretch: NaN})), /stretch của Person phải là số 0\.\.1/);
});

test('every pose draws in each view, stretched or not, adult and child', async () => {
  const {h, render, K} = await loadKitRenderer();
  const V = await load('vocabulary.ts');
  for (const view of VIEWS) {
    for (const pose of V.PERSON_POSES) {
      for (const stretch of [0, 0.5, 1]) render(h(K.Person, {view, pose, stretch, still: true}), 12);
      render(h(K.Person, {view, pose, age: 'child'}), 30);
    }
    for (const name of ['walk', 'run']) render(h(K.Person, {view, cycle: {name}}), 17);
  }
});

test('the held object sits between the hands in every view, stretched or not', async () => {
  const {personFrame, posePerson} = await load('person.tsx');
  const {HUMANOID_VIEW_POSES} = await load('skeleton.tsx');
  const {h, render, K} = await loadKitRenderer();
  for (const view of VIEWS) {
    for (const stretch of [0, 0.5, 1]) {
      const g = personFrame(view, 'adult');
      const p = posePerson(g, rigFrame(HUMANOID_VIEW_POSES[view].hold), {stretch, ground: true});
      const mid = [(p.hand.L[0] + p.hand.R[0]) / 2, (p.hand.L[1] + p.hand.R[1]) / 2];
      // The figure is drawn at its natural size (420) centred on (500, 500): box units map one to one.
      const markup = render(h(K.Person, {view, pose: 'hold', stretch, still: true, x: 500, y: 500, size: 420}, h('i', {id: 'held'})));
      const m = /left:([\d.]+)px;top:([\d.]+)px[^>]*><i id="held"/.exec(markup);
      assert.ok(m, `${view} ${stretch}: held object drawn`);
      near(Number(m[1]), 500 + mid[0] - 130, 1e-6);
      near(Number(m[2]), 500 + mid[1] - 210, 1e-6);
      // Between the hands.
      assert.ok(mid[1] < body.floor && mid[0] > 0 && mid[0] < body.box[0], `${view} ${stretch}`);
    }
  }
});

test('reach brings the wrist to the point in every view, through spine, stretch, hips and drop', async () => {
  const {personFrame, posePerson, armJoints} = await load('person.tsx');
  const {HUMANOID_VIEW_POSES, ikTwoBone} = await load('skeleton.tsx');
  for (const view of VIEWS) {
    for (const pose of ['stand', 'sit', 'float', 'reach']) {
      for (const stretch of [0, 0.5, 1]) {
        for (const limb of ['L', 'R']) {
          const g = personFrame(view, 'adult');
          const frame = rigFrame(HUMANOID_VIEW_POSES[view][pose]);
          const placement = {stretch, ground: pose !== 'float'};
          const before = posePerson(g, frame, placement);
          // A point the arm can reach: from the posed shoulder, 70 % of the arm forward and up.
          const shoulder = before.place(g.toBox(g.arms[limb].top), ['spine']);
          const target = [shoulder[0] + 60, shoulder[1] - 50];
          const ik = ikTwoBone(armJoints(g, limb), before.unplaceArm(target), 1);
          const angles = {...frame.angles, [`arm${limb}`]: ik.upper, [`foreArm${limb}`]: ik.lower};
          const after = posePerson(g, {...frame, angles}, placement);
          // The arm is a rigid chain, so a stretched figure stretches it too: the wrist lands on the
          // point exactly when the figure is not stretched, and near it when it is.
          const miss = Math.hypot(after.wrist[limb][0] - target[0], after.wrist[limb][1] - target[1]);
          assert.ok(miss < (stretch === 0 ? 1e-6 : 40 * stretch), `${view} ${pose} ${stretch} ${limb}: missed by ${miss}`);
        }
      }
    }
  }
});

test('reach and lookAt need no joints or head: the kit takes those of the view', async () => {
  const {h, render, K} = await loadKitRenderer();
  const armAngle = (markup, bone) => Number(new RegExp(`data-cf-bone="${bone}" transform="rotate\\(([-\\d.e]+)`).exec(markup)[1]);
  for (const view of VIEWS) {
    const rest = render(h(K.Person, {view, still: true}));
    const reaching = render(h(K.Person, {view, still: true, reach: {limb: 'L', to: [240, 120]}}));
    assert.notEqual(armAngle(reaching, 'armL'), armAngle(rest, 'armL'), view);
    const up = armAngle(render(h(K.Person, {view, still: true, lookAt: {to: [250, 0]}})), 'head');
    const down = armAngle(render(h(K.Person, {view, still: true, lookAt: {to: [250, 400]}})), 'head');
    if (view === 'front') {
      assert.ok(up > 0 && down > 0, `front tilts toward the side: ${up} ${down}`);
    } else {
      assert.ok(up < 0 && down > 0, `${view} looks up (${up}) and down (${down})`);
    }
  }
});

test('lookAngle tilts from the front and nods in a turned view, capped at 30 degrees', async () => {
  const {lookAngle} = await load('skeleton.tsx');
  near(lookAngle([0, 0], [100, -200]), lookAngle([0, 0], [100, -200], 'front'));
  assert.ok(lookAngle([0, 0], [100, -200]) > 0);
  assert.ok(lookAngle([0, 0], [100, -200], 'side') < 0);
  assert.ok(lookAngle([0, 0], [100, 200], 'three_quarter') > 0);
  near(lookAngle([0, 0], [10, 5000], 'side'), 30);
});

test('the sitting person has a stool under the hips in every view, and only when sitting', async () => {
  const {h, render, K} = await loadKitRenderer();
  const {personFrame, posePerson} = K.person;
  const {HUMANOID_VIEW_POSES} = K.skeleton;
  // The stool's seat is the only 14 units tall rectangle of the drawing.
  const seats = (markup) => [...markup.matchAll(/<rect x="[^"]+" y="([\d.]+)" width="[^"]+" height="14"/g)].map((m) => Number(m[1]));
  for (const view of VIEWS) {
    for (const age of ['adult', 'child']) {
      const markup = render(h(K.Person, {view, age, pose: 'sit', still: true}));
      const g = personFrame(view, age);
      const p = posePerson(g, rigFrame(HUMANOID_VIEW_POSES[view].sit), {stretch: 0, ground: true});
      // The seat's top is just under the thighs at the hips, above the floor and below the hips.
      const hipY = Math.max(p.hips.L[1], p.hips.R[1]);
      const tops = seats(markup);
      assert.ok(tops.length > 0, `${view} ${age}: a seat`);
      for (const y of tops) assert.ok(y > hipY && y < hipY + 25 && y < body.floor, `${view} ${age}: seat at ${y}, hips at ${hipY}`);
    }
    assert.equal(seats(render(h(K.Person, {view, still: true}))).length, 0, view);
  }
});
