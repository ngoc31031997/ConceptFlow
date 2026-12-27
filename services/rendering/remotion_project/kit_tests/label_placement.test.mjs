// Label placement: labels never overlap each other, and a callout's leader never crosses another label's text.
import assert from 'node:assert/strict';
import {test} from 'node:test';
import {load} from './load_kit.mjs';

const rectOf = (at, size) => ({left: at.left, top: at.top, right: at.left + size.w, bottom: at.top + size.h});
const overlaps = (a, b) => Math.min(a.right, b.right) > Math.max(a.left, b.left) && Math.min(a.bottom, b.bottom) > Math.max(a.top, b.top);

/** Whether the segment passes through the interior of the rect, by dense sampling. */
function crosses(leader, rect) {
  for (let i = 1; i < 400; i += 1) {
    const t = i / 400;
    const x = leader.x1 + (leader.x2 - leader.x1) * t;
    const y = leader.y1 + (leader.y2 - leader.y1) * t;
    if (x > rect.left + 1 && x < rect.right - 1 && y > rect.top + 1 && y < rect.bottom - 1) return true;
  }
  return false;
}

const callout = (target, text) => ({text, target, style: 'callout', min_px: 40});

test('two callouts of two large assets side by side do not overlap and no leader crosses the other label', async () => {
  const {placeLabels, layoutBox} = await load('stage.tsx');
  const unit = {w: 1, h: 1, dx: 0, dy: 0};
  const left = layoutBox(unit, 'split_left', 'hero', 'comparison').frameBox;
  const right = layoutBox(unit, 'split_right', 'hero', 'comparison').frameBox;
  const boxes = new Map([['AST-A-001', left], ['AST-B-001', right]]);
  const labels = [callout('AST-A-001', 'Khối lượng sao'), callout('AST-B-001', 'Siêu nặng')];
  const sizes = [{w: 320, h: 56}, {w: 250, h: 56}];
  const spots = placeLabels(labels, sizes, boxes);
  const rects = spots.map((spot, i) => rectOf(spot, sizes[i]));
  assert.ok(!overlaps(rects[0], rects[1]), 'labels overlap');
  spots.forEach((spot, i) => {
    assert.ok(spot.leader);
    assert.ok(!crosses(spot.leader, rects[1 - i]), `leader ${i} crosses the other label`);
  });
});

test('a single label keeps exactly the position placeLabel gives', async () => {
  const {placeLabels, placeLabel} = await load('stage.tsx');
  const box = {cx: 600, cy: 500, halfW: 200, halfH: 180};
  const size = {w: 300, h: 60};
  for (const style of ['callout', 'sign', 'print']) {
    const label = {text: 'x', target: 'AST-A-001', style, min_px: 40};
    const [spot] = placeLabels([label], [size], new Map([['AST-A-001', box]]));
    assert.deepEqual(spot, placeLabel(label, size, box), style);
  }
});

test('two signs over the same asset are moved apart vertically', async () => {
  const {placeLabels} = await load('stage.tsx');
  const box = {cx: 960, cy: 600, halfW: 200, halfH: 200};
  const labels = [{text: 'a', target: 'AST-A-001', style: 'sign', min_px: 40}, {text: 'b', target: 'AST-A-001', style: 'sign', min_px: 40}];
  const sizes = [{w: 200, h: 60}, {w: 200, h: 60}];
  const [first, second] = placeLabels(labels, sizes, new Map([['AST-A-001', box]]));
  assert.ok(!overlaps(rectOf(first, sizes[0]), rectOf(second, sizes[1])));
  assert.equal(first.left, second.left);
});
