// Placement overlap: an asset the shot's timeline places may not hide another asset at the start of the shot.
import assert from 'node:assert/strict';
import {test} from 'node:test';
import {load, near} from './load_kit.mjs';

const box = (cx, cy, halfW, halfH) => ({cx, cy, halfW, halfH});

test('overlapShare is the intersection over the smaller box', async () => {
  const {overlapShare} = await load('stage.tsx');
  const a = box(100, 100, 50, 50);
  near(overlapShare(a, a), 1);
  near(overlapShare(a, box(300, 100, 50, 50)), 0);
  near(overlapShare(a, box(150, 100, 50, 50)), 0.5);
  near(overlapShare(box(100, 100, 10, 10), box(100, 100, 200, 200)), 1, 1e-9);
  near(overlapShare(box(100, 100, 200, 200), box(100, 100, 10, 10)), 1, 1e-9);
  near(overlapShare(a, box(200, 100, 50, 50)), 0, 1e-9);
  near(overlapShare(a, box(100, 100, 0, 50)), 0);
});

test('storyboard placements are never compared with each other', async () => {
  const {placementOverlaps} = await load('stage.tsx');
  const placements = [{asset_id: 'AST-A-001', source: 'storyboard'}, {asset_id: 'AST-B-001', source: 'storyboard'}, {asset_id: 'AST-C-001'}];
  const same = box(640, 360, 200, 200);
  assert.deepEqual(placementOverlaps(placements, [same, same, same]), []);
});

test('a timeline placement is compared with every other placement, a pair of two timeline placements once', async () => {
  const {placementOverlaps} = await load('stage.tsx');
  const placements = [
    {asset_id: 'AST-FRAME-001', source: 'storyboard'},
    {asset_id: 'AST-EXTRA-001', source: 'timeline'},
    {asset_id: 'AST-EXTRA-002', source: 'timeline'},
  ];
  const same = box(640, 360, 200, 200);
  const found = placementOverlaps(placements, [same, same, same]).map((o) => [o.asset_id, o.other_asset_ids.join('+')]);
  assert.deepEqual(found, [
    ['AST-EXTRA-001', 'AST-FRAME-001'],
    ['AST-EXTRA-001', 'AST-EXTRA-002'],
    ['AST-EXTRA-001', 'AST-FRAME-001+AST-EXTRA-002'],
    ['AST-EXTRA-002', 'AST-FRAME-001'],
    ['AST-EXTRA-002', 'AST-FRAME-001+AST-EXTRA-001'],
  ]);
});

test('a share of exactly OVERLAP_SHARE is allowed, anything above it is reported', async () => {
  const {placementOverlaps, OVERLAP_SHARE} = await load('stage.tsx');
  assert.equal(OVERLAP_SHARE, 0.25);
  const placements = [{asset_id: 'AST-FRAME-001', source: 'storyboard'}, {asset_id: 'AST-EXTRA-001', source: 'timeline'}];
  const frame = box(100, 100, 50, 50);
  assert.deepEqual(placementOverlaps(placements, [frame, box(175, 100, 50, 50)]), []);
  const [found] = placementOverlaps(placements, [frame, box(170, 100, 50, 50)]);
  near(found.share, 0.3);
});

test('a placement attached to another asset is left out on both sides', async () => {
  const {placementOverlaps} = await load('stage.tsx');
  const attach = {asset_id: 'AST-PERSON-001', part: 'hand_right', side: 'right', ratio: 0.5};
  const placements = [
    {asset_id: 'AST-PERSON-001', source: 'storyboard'},
    {asset_id: 'AST-ARROW-001', source: 'timeline', attach},
    {asset_id: 'AST-EXTRA-001', source: 'timeline'},
  ];
  const same = box(640, 360, 200, 200);
  assert.deepEqual(placementOverlaps(placements, [same, same, box(2000, 2000, 10, 10)]), []);
});

test('a wide graphic put at upper_center over two large drawings at split_left and split_right is reported for both', async () => {
  const {layoutBox, placementOverlaps, placementOverlapError} = await load('stage.tsx');
  const hole = {w: 1, h: 1.4, dx: 0, dy: 0};
  const panel = {w: 3, h: 1, dx: 0, dy: 0};
  const placements = [
    {asset_id: 'AST-STELLARMASSBLACKHOLE-001', source: 'storyboard', position: 'split_left', tier: 'hero'},
    {asset_id: 'AST-SUPERMASSIVEBLACKHOLE-001', source: 'storyboard', position: 'split_right', tier: 'hero'},
    {asset_id: 'AST-TWOCLOCKRECONCILIATION-001', source: 'timeline', position: 'upper_center', tier: 'support'},
  ];
  const units = [hole, hole, panel];
  const boxes = placements.map((pl, i) => layoutBox(units[i], pl.position, pl.tier, 'comparison').frameBox);
  const found = placementOverlaps(placements, boxes);
  assert.deepEqual(found.map((o) => o.other_asset_ids.join('+')), [
    'AST-STELLARMASSBLACKHOLE-001', 'AST-SUPERMASSIVEBLACKHOLE-001', 'AST-STELLARMASSBLACKHOLE-001+AST-SUPERMASSIVEBLACKHOLE-001']);
  assert.ok(found.every((o) => o.asset_id === 'AST-TWOCLOCKRECONCILIATION-001'));
  assert.match(placementOverlapError(found), new RegExp('^' + [
    'AST-STELLARMASSBLACKHOLE-001', 'AST-SUPERMASSIVEBLACKHOLE-001', 'AST-STELLARMASSBLACKHOLE-001\\+AST-SUPERMASSIVEBLACKHOLE-001',
  ].map((others) => `placement_overlap: AST-TWOCLOCKRECONCILIATION-001 overlaps ${others} \\(0\\.\\d\\d\\)`).join('; ') + '$'));
});

const fromEdges = (left, top, right, bottom) => box((left + right) / 2, (top + bottom) / 2, (right - left) / 2, (bottom - top) / 2);

test('coveredShare counts the union of the other boxes once, clipped to the own box', async () => {
  const {coveredShare} = await load('stage.tsx');
  const own = fromEdges(0, 0, 100, 100);
  near(coveredShare(own, []), 0);
  near(coveredShare(own, [fromEdges(0, 0, 50, 100), fromEdges(0, 0, 50, 100)]), 0.5);
  near(coveredShare(own, [fromEdges(0, 0, 60, 100), fromEdges(40, 0, 100, 50)]), 0.8);
  near(coveredShare(own, [fromEdges(-500, -500, 500, 500)]), 1);
  near(coveredShare(own, [fromEdges(200, 0, 300, 100)]), 0);
});

test('SH-023 as rendered: neither pair covers a quarter, the two frame assets together do', async () => {
  const {placementOverlaps, placementOverlapError, overlapShare, coveredShare} = await load('stage.tsx');
  const placements = [
    {asset_id: 'AST-STELLARMASSBLACKHOLE-001', source: 'storyboard'},
    {asset_id: 'AST-SUPERMASSIVEBLACKHOLE-001', source: 'storyboard'},
    {asset_id: 'AST-TWOCLOCKRECONCILIATION-001', source: 'timeline'},
  ];
  const boxes = [fromEdges(257, 273, 747, 720), fromEdges(737, 137, 1183, 580), fromEdges(412, 23, 868, 328)];
  near(overlapShare(boxes[2], boxes[0]), 0.132, 0.001);
  near(overlapShare(boxes[2], boxes[1]), 0.180, 0.001);
  near(coveredShare(boxes[2], [boxes[0], boxes[1]]), 0.308, 0.001);
  const found = placementOverlaps(placements, boxes);
  assert.equal(found.length, 1);
  assert.equal(placementOverlapError(found),
    'placement_overlap: AST-TWOCLOCKRECONCILIATION-001 overlaps AST-STELLARMASSBLACKHOLE-001+AST-SUPERMASSIVEBLACKHOLE-001 (0.31)');
});
