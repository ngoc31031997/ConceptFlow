// Attached placements: an asset hung on another asset's part is placed by that part's box and follows the target.
import assert from 'node:assert/strict';
import {test} from 'node:test';
import {load, near} from './load_kit.mjs';

const box = (cx, cy, halfW, halfH) => ({cx, cy, halfW, halfH});
const nearBox = (a, b) => ['cx', 'cy', 'halfW', 'halfH'].forEach((k) => near(a[k], b[k], 1e-6));
const inside = (inner, outer) =>
  inner.cx - inner.halfW >= outer.cx - outer.halfW - 1e-9 && inner.cx + inner.halfW <= outer.cx + outer.halfW + 1e-9 &&
  inner.cy - inner.halfH >= outer.cy - outer.halfH - 1e-9 && inner.cy + inner.halfH <= outer.cy + outer.halfH + 1e-9;

// A <Person> laid out in the centre of the frame and its measured head box (per unit of size).
const PERSON = {unit: {w: 1, h: 3, dx: 0, dy: 0}, size: 200, frameBox: box(640, 360, 100, 300)};
const HEAD_UNIT = {w: 0.6, h: 0.6, dx: 0, dy: -1.1};
const ARROW = {w: 1, h: 0.5, dx: 0, dy: 0};

test('partFrameBox puts a measured part where the laid-out drawing paints it', async () => {
  const {partFrameBox} = await load('stage.tsx');
  nearBox(partFrameBox(PERSON, HEAD_UNIT), box(640, 140, 60, 60));
  nearBox(partFrameBox(PERSON, PERSON.unit), PERSON.frameBox);
});

test('an arrow attached on the head of a person lies inside the head box', async () => {
  const {attachBox, partFrameBox} = await load('stage.tsx');
  const head = partFrameBox(PERSON, HEAD_UNIT);
  const {frameBox, size} = attachBox(ARROW, head, PERSON.frameBox, 'on', 0);
  near(frameBox.cx, head.cx);
  near(frameBox.cy, head.cy);
  near(size, 120);
  assert.ok(inside(frameBox, head), `arrow ${JSON.stringify(frameBox)} is not inside the head ${JSON.stringify(head)}`);
});

test('each side other than on puts the asset flush against that edge with ATTACH_GAP, centred on the other axis', async () => {
  const {attachBox, ATTACH_GAP} = await load('stage.tsx');
  const part = box(640, 360, 50, 40);
  const unit = {w: 1, h: 1, dx: 0, dy: 0};
  const at = (side) => attachBox(unit, part, part, side, 0).frameBox;
  nearBox(at('above'), box(640, 360 - 40 - ATTACH_GAP - 50, 50, 50));
  nearBox(at('below'), box(640, 360 + 40 + ATTACH_GAP + 50, 50, 50));
  nearBox(at('left'), box(640 - 50 - ATTACH_GAP - 50, 360, 50, 50));
  nearBox(at('right'), box(640 + 50 + ATTACH_GAP + 50, 360, 50, 50));
  nearBox(at('on'), box(640, 360, 50, 50));
});

test('a ratio sizes the attached asset by the target, without it by the part box', async () => {
  const {attachBox, partFrameBox} = await load('stage.tsx');
  const head = partFrameBox(PERSON, HEAD_UNIT);
  near(2 * attachBox(ARROW, head, PERSON.frameBox, 'on', 0.25).frameBox.halfW, 600 * 0.25);
  near(2 * attachBox(ARROW, head, PERSON.frameBox, 'on', 0).frameBox.halfW, 120);
});

test('an attached asset is kept inside the frame and never outgrows it', async () => {
  const {attachBox, EDGE_MARGIN, FRAME_SIZE} = await load('stage.tsx');
  const corner = box(30, 30, 10, 10);
  const {frameBox} = attachBox({w: 1, h: 1, dx: 0, dy: 0}, corner, corner, 'above', 0);
  near(frameBox.cy - frameBox.halfH, EDGE_MARGIN);
  const huge = attachBox({w: 1, h: 1, dx: 0, dy: 0}, corner, box(640, 360, 600, 300), 'on', 4).frameBox;
  assert.ok(2 * huge.halfH <= FRAME_SIZE.height - 2 * EDGE_MARGIN + 1e-9);
});

test('a side outside the vocabulary throws', async () => {
  const {attachBox} = await load('stage.tsx');
  assert.throws(() => attachBox(ARROW, PERSON.frameBox, PERSON.frameBox, 'behind', 0), /attach side 'behind'/);
});

test('a measured part rectangle becomes a box per unit of size around the anchor, like the whole drawing', async () => {
  const {unitBoxOfRect, MEASURE_ANCHOR, MEASURE_SIZE} = await load('stage.tsx');
  const origin = {left: 10, top: 20};
  const rect = {left: 10 + MEASURE_ANCHOR - 30, top: 20 + MEASURE_ANCHOR - 150, right: 10 + MEASURE_ANCHOR + 30, bottom: 20 + MEASURE_ANCHOR - 90};
  const unit = unitBoxOfRect(origin, rect);
  near(unit.w, 60 / MEASURE_SIZE);
  near(unit.h, 60 / MEASURE_SIZE);
  near(unit.dx, 0);
  near(unit.dy, -120 / MEASURE_SIZE);
  const scaled = unitBoxOfRect({left: 0, top: 0}, {left: 0, top: 0, right: 120, bottom: 60}, 2);
  near(scaled.w, 60 / MEASURE_SIZE);
});

test('the attach_part_missing error names the target and its part', async () => {
  const {attachPartMissingError} = await load('stage.tsx');
  assert.equal(attachPartMissingError('AST-PERSON-001', 'head'), 'attach_part_missing: AST-PERSON-001 has no part head');
});

test('an attached asset follows its target: the person moves 200px, the arrow moves 200px', async () => {
  const {assetPoseAt, attachedPose} = await load('timeline.ts');
  const {attachBox, partFrameBox} = await load('stage.tsx');
  const arrow = attachBox(ARROW, partFrameBox(PERSON, HEAD_UNIT), PERSON.frameBox, 'on', 0).frameBox;
  const walk = {action_id: 'ACT-1', target_asset_id: 'AST-PERSON-001', part: '', type: 'translate', start_time_seconds: 0,
    end_time_seconds: 1, easing: 'linear', to_state: '', params: {by: {dx: 200, dy: 0}}};
  const own = assetPoseAt([], 1, arrow, undefined);
  const before = attachedPose(assetPoseAt([walk], 0, PERSON.frameBox, undefined), own);
  const after = attachedPose(assetPoseAt([walk], 1, PERSON.frameBox, undefined), own);
  near(after.centre[0] - before.centre[0], 200);
  near(after.centre[1] - before.centre[1], 0);
  near(after.matrix[4] - before.matrix[4], 200);
});

test('an attached asset multiplies its opacity with its target and keeps its own moves', async () => {
  const {assetPoseAt, attachedPose} = await load('timeline.ts');
  const fade = {action_id: 'ACT-1', target_asset_id: 'T', part: '', type: 'fade_out', start_time_seconds: 0,
    end_time_seconds: 1, easing: 'linear', to_state: '', params: {to_opacity: 0.5}};
  const hop = {action_id: 'ACT-2', target_asset_id: 'A', part: '', type: 'translate', start_time_seconds: 0,
    end_time_seconds: 1, easing: 'linear', to_state: '', params: {by: {dx: 0, dy: -30}}};
  const target = assetPoseAt([fade], 1, PERSON.frameBox, undefined);
  const own = assetPoseAt([hop], 1, box(640, 140, 60, 30), undefined);
  const pose = attachedPose(target, own);
  near(pose.opacity, target.opacity * own.opacity);
  near(pose.centre[1], 110);
});
