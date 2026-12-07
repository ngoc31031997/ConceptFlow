// Shot builder maths: each action type, easing, origins, sign conventions, state changes and driven Parts.
import assert from 'node:assert/strict';
import {test} from 'node:test';
import {load, near} from './load_kit.mjs';

const rest = {cx: 300, cy: 500, halfW: 100, halfH: 150};

/** A whole-asset track of `type` over 0..2 s, linear. */
function track(type, params, over = {}) {
  return {action_id: 'ACT-001', target_asset_id: 'AST-A-001', part: '', type, start_time_seconds: 0,
    end_time_seconds: 2, easing: 'linear', to_state: '', params, ...over};
}

test('translate moves the box centre from its frame position to the target and holds it', async () => {
  const {assetPoseAt} = await load('timeline.ts');
  const tracks = [track('translate', {by: {dx: 200, dy: 100}})];
  assert.deepEqual(assetPoseAt(tracks, 0, rest, undefined).centre, [300, 500]);
  near(assetPoseAt(tracks, 1, rest, undefined).centre[0], 400);
  near(assetPoseAt(tracks, 1, rest, undefined).centre[1], 550);
  assert.deepEqual(assetPoseAt(tracks, 2, rest, undefined).centre, [500, 600]);
  assert.deepEqual(assetPoseAt(tracks, 5, rest, undefined).centre, [500, 600]);
});

test('positive dy moves down and positive dx moves right on the stage', async () => {
  const {assetPoseAt} = await load('timeline.ts');
  const [x, y] = assetPoseAt([track('translate', {by: {dx: 10, dy: 10}})], 2, rest, undefined).centre;
  assert.ok(x > rest.cx && y > rest.cy);
});

test('to_position goes to the cell centre kept inside the frame, off_* just outside the edge', async () => {
  const {assetPoseAt} = await load('timeline.ts');
  assert.deepEqual(assetPoseAt([track('translate', {to_position: 'center'})], 2, rest, undefined).centre, [640, 360]);
  const corner = assetPoseAt([track('translate', {to_position: 'upper_right'})], 2, rest, undefined).centre;
  near(corner[0], (1280 * 5) / 6);
  near(corner[1], 24 + 150, 1e-9);
  assert.deepEqual(assetPoseAt([track('translate', {to_position: 'off_right'})], 2, rest, undefined).centre, [1380, 500]);
  assert.deepEqual(assetPoseAt([track('translate', {to_position: 'off_top'})], 2, rest, undefined).centre, [300, -150]);
});

test('a positive arc bulges toward the top of the frame by arc x distance at the middle', async () => {
  const {assetPoseAt, arcOffset} = await load('timeline.ts');
  const right = assetPoseAt([track('translate', {by: {dx: 400, dy: 0}, arc: 0.25})], 1, rest, undefined).centre;
  near(right[0], 500);
  near(right[1], 500 - 100);
  const left = assetPoseAt([track('translate', {by: {dx: -200, dy: 0}, arc: 0.5})], 1, rest, undefined).centre;
  near(left[1], 500 - 100);
  const down = assetPoseAt([track('translate', {by: {dx: 0, dy: 100}, arc: -0.5})], 1, rest, undefined).centre;
  near(down[1], 600 - 50);
  near(down[0], 300 - 50);
  for (const p of [0, 1]) {
    const [x, y] = arcOffset([0, 0], [100, 0], 0.5, p);
    near(x, 0);
    near(y, 0);
  }
});

test('easing curves follow the motion spec easing over the action', async () => {
  const {progress} = await load('timeline.ts');
  const at = (easing, t) => progress(track('rotate', {to_degrees: 90}, {easing}), t);
  near(at('linear', 0.5), 0.25);
  near(at('ease-in', 1), 0.125);
  near(at('ease-out', 1), 0.875);
  near(at('ease-in-out', 1), 0.5);
  near(at('ease-in-out', 0.5), 0.0625);
  assert.equal(at('linear', -0.1), null);
  assert.equal(at('ease-in', 3), 1);
  assert.throws(() => at('bounce', 1), /easing 'bounce'/);
});

test('scale grows around its origin: bottom keeps the feet on the ground', async () => {
  const {assetPoseAt, apply} = await load('timeline.ts');
  const pose = assetPoseAt([track('scale', {to_scale: 2, origin: 'bottom'})], 2, rest, undefined);
  assert.deepEqual(apply(pose.matrix, [300, 650]), [300, 650]);
  assert.deepEqual(apply(pose.matrix, [300, 350]), [300, 50]);
  const centred = assetPoseAt([track('scale', {to_scale: 0.5})], 2, rest, undefined);
  assert.deepEqual(apply(centred.matrix, [300, 500]), [300, 500]);
  assert.deepEqual(apply(centred.matrix, [400, 500]), [350, 500]);
});

test('positive to_degrees turns clockwise on screen around the origin', async () => {
  const {assetPoseAt, apply} = await load('timeline.ts');
  const pose = assetPoseAt([track('rotate', {to_degrees: 90})], 2, rest, undefined);
  const [x, y] = apply(pose.matrix, [400, 500]);
  near(x, 300);
  near(y, 600);
  const top = assetPoseAt([track('rotate', {to_degrees: 180, origin: 'top'})], 2, rest, undefined);
  const [fx, fy] = apply(top.matrix, [300, 650]);
  near(fx, 300);
  near(fy, 50);
});

test('fade_in starts at from_opacity before it begins, fade_out goes from where it is', async () => {
  const {assetPoseAt} = await load('timeline.ts');
  const fadeIn = [track('fade_in', {from_opacity: 0, to_opacity: 1}, {start_time_seconds: 1, end_time_seconds: 3})];
  assert.equal(assetPoseAt(fadeIn, 0, rest, undefined).opacity, 0);
  near(assetPoseAt(fadeIn, 2, rest, undefined).opacity, 0.5);
  assert.equal(assetPoseAt(fadeIn, 4, rest, undefined).opacity, 1);
  const out = [track('fade_out', {to_opacity: 0.2})];
  assert.equal(assetPoseAt(out, 0, rest, undefined).opacity, 1);
  near(assetPoseAt(out, 1, rest, undefined).opacity, 0.6);
  near(assetPoseAt(out, 9, rest, undefined).opacity, 0.2);
});

test('deform without hold peaks halfway and comes back; with hold it stays', async () => {
  const {deformAt} = await load('timeline.ts');
  const bounce = [track('deform', {mode: 'squash_stretch', amount: -0.3})];
  near(deformAt(bounce, 1).stretch, -0.3);
  near(deformAt(bounce, 0.5).stretch, -0.3 * Math.sin(Math.PI * 0.25));
  assert.equal(deformAt(bounce, 2).stretch, 0);
  const held = [track('deform', {mode: 'skew_x', amount: 0.2, hold: true})];
  near(deformAt(held, 1).skewX, 0.1);
  assert.equal(deformAt(held, 5).skewX, 0.2);
});

test('deform signs: stretch > 0 is taller and narrower, skew_x > 0 moves the top right, skew_y > 0 lifts the right', async () => {
  const {assetPoseAt, apply} = await load('timeline.ts');
  const tall = assetPoseAt([track('deform', {mode: 'squash_stretch', amount: 0.25, hold: true})], 2, rest, undefined);
  const [, topY] = apply(tall.matrix, [300, 350]);
  const [rightX] = apply(tall.matrix, [400, 500]);
  near(topY, 500 - 150 * 1.25);
  near(rightX, 300 + 100 / 1.25);
  const skewX = assetPoseAt([track('deform', {mode: 'skew_x', amount: 0.5, hold: true})], 2, rest, undefined);
  assert.ok(apply(skewX.matrix, [300, 350])[0] > 300);
  const skewY = assetPoseAt([track('deform', {mode: 'skew_y', amount: 0.5, hold: true})], 2, rest, undefined);
  assert.ok(apply(skewY.matrix, [400, 500])[1] < 500);
});

test('state_change cut switches at its start; crossfade mixes the two states over the action', async () => {
  const {stateLayersAt} = await load('timeline.ts');
  const cut = [track('state_change', {transition: 'cut'}, {to_state: 'happy', start_time_seconds: 1, end_time_seconds: 1})];
  assert.deepEqual(stateLayersAt(cut, 0.9, 'idle'), [{state: 'idle', opacity: 1}]);
  assert.deepEqual(stateLayersAt(cut, 1, 'idle'), [{state: 'happy', opacity: 1}]);
  const fade = [track('state_change', {transition: 'crossfade'}, {to_state: 'happy'})];
  const mid = stateLayersAt(fade, 1, 'idle');
  assert.deepEqual(mid.map((l) => l.state), ['idle', 'happy']);
  near(mid[0].opacity, 0.5);
  near(mid[1].opacity, 0.5);
  assert.deepEqual(stateLayersAt(fade, 2, 'idle'), [{state: 'happy', opacity: 1}]);
});

test('changing the origin between two actions does not make the shape jump', async () => {
  const {assetPoseAt, apply} = await load('timeline.ts');
  const tracks = [
    track('scale', {to_scale: 2, origin: 'bottom'}),
    track('scale', {to_scale: 1, origin: 'top'}, {action_id: 'ACT-002', start_time_seconds: 2, end_time_seconds: 4}),
  ];
  const before = assetPoseAt(tracks, 2 - 1e-9, rest, undefined);
  const after = assetPoseAt(tracks, 2, rest, undefined);
  for (const point of [[300, 350], [400, 650]]) {
    const [ax, ay] = apply(before.matrix, point);
    const [bx, by] = apply(after.matrix, point);
    near(ax, bx, 1e-4);
    near(ay, by, 1e-4);
  }
});

test('actions follow one another: the second starts where the first ended', async () => {
  const {assetPoseAt} = await load('timeline.ts');
  const tracks = [
    track('translate', {by: {dx: 100, dy: 0}}),
    track('translate', {by: {dx: 0, dy: -100}}, {action_id: 'ACT-002', start_time_seconds: 3, end_time_seconds: 4}),
  ];
  assert.deepEqual(assetPoseAt(tracks, 2.5, rest, undefined).centre, [400, 500]);
  assert.deepEqual(assetPoseAt(tracks, 4, rest, undefined).centre, [400, 400]);
});

test('a driven Part shifts by a share of the long edge and turns, scales, fades around its pivot', async () => {
  const {partPoseAt} = await load('timeline.ts');
  const {partPoseTransform, REST_PART_POSE} = await load('skeleton.tsx');
  const part = (type, params) => track(type, params, {part: 'arm'});
  const pose = partPoseAt([
    part('translate', {by: {dx: 0.1, dy: -0.2}}), part('rotate', {to_degrees: 30}),
    part('scale', {to_scale: 2}), part('fade_out', {to_opacity: 0.5}),
  ], 1);
  near(pose.dx, 0.05);
  near(pose.dy, -0.1);
  near(pose.rotate, 15);
  near(pose.scale, 1.5);
  near(pose.opacity, 0.75);
  assert.deepEqual(partPoseAt([], 1), REST_PART_POSE);
  assert.equal(partPoseTransform({...REST_PART_POSE, dx: 0.5}, [10, 20], 200),
    'translate(100 0) translate(10 20) rotate(0) matrix(1 0 0 1 0 0) translate(-10 -20)');
});

test('the deform matrix stretches vertically and shears with the documented signs', async () => {
  const {deformLinear} = await load('skeleton.tsx');
  assert.deepEqual(deformLinear(0, 0, 0), [1, -0, -0, 1]);
  const [a, , , d] = deformLinear(0.25, 0, 0);
  near(a, 0.8);
  near(d, 1.25);
  const [, , c] = deformLinear(0, 0.5, 0);
  assert.ok(c * -10 > 0, 'a point above the centre (y < 0) moves right');
  assert.throws(() => deformLinear(-1, 0, 0), /flattens/);
});
