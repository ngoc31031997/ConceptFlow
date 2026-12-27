/**
 * conceptflow-mini/stage — layout of a storyboard frame, shared by the storyboard frame and the shot builder.
 *
 * A frame is a 1280x720 stage. Each drawing is rendered unseen once to measure its real painted box, then
 * sized to fit its cell of the closed position vocabulary by that box (larger for the hero of the shot,
 * by camera view) and kept inside the stage, so nothing is cut. Labels are placed by their target's box and
 * style and kept inside the stage; a label never shrinks below its `min_px`. Both the storyboard frame and
 * the first frame of a shot use these functions, so a shot starts on exactly the frame the Creator approved.
 * See ADR-0055 and ADR-0063.
 *
 * `loadDrawing` evaluates an asset's compiled TSX with the only imports a drawing may use.
 */
import React from 'react';
import * as ReactNS from 'react';
import * as JSXRuntime from 'react/jsx-runtime';
import * as Remotion from 'remotion';
import * as Kit from './illustration';
import * as SceneKit from './scene';
import * as Backdrops from './backdrops';
import * as FilmKit from './film';
import * as MaterialKit from './material';
import * as SkeletonKit from './skeleton';
import * as ProceduralKit from './procedural';
import * as ShaderKit from './shader';
import * as RigKit from './rig';
import * as KitsModule from './kits';

/** Size of the stage every frame and every shot is laid out on. */
export const FRAME_SIZE = {width: 1280, height: 720};

/** Closed vocabulary of a storyboard frame: cell centre as a share of the whole frame. */
export const POSITIONS = {
  upper_left: [1 / 6, 1 / 6], upper_center: [1 / 2, 1 / 6], upper_right: [5 / 6, 1 / 6],
  center_left: [1 / 6, 1 / 2], center: [1 / 2, 1 / 2], center_right: [5 / 6, 1 / 2],
  lower_left: [1 / 6, 5 / 6], lower_center: [1 / 2, 5 / 6], lower_right: [5 / 6, 5 / 6],
  split_left: [1 / 4, 1 / 2], split_right: [3 / 4, 1 / 2], full: [1 / 2, 1 / 2],
} as const;
export type FramePosition = keyof typeof POSITIONS;

/** Largest share of the frame a drawing's box may fill, by camera view and tier (hero = the subject of the shot). */
export const CAMERA_SCALE = {
  wide: {hero: 0.8, support: 0.55},
  medium: {hero: 0.9, support: 0.65},
  close: {hero: 1.0, support: 0.75},
  comparison: {hero: 0.85, support: 0.85},
} as const;
export type CameraView = keyof typeof CAMERA_SCALE;

/**
 * Closed vocabulary of how a label is drawn on its target drawing (same table as `LABEL_STYLES` in
 * domain/storyboard.py): `sign` a plate at the drawing's top edge, `print` text on the drawing's body,
 * `callout` text beside the drawing with a leader line to it. See ADR-0055.
 */
export const LABEL_STYLES = ['sign', 'print', 'callout'] as const;
export type LabelStyle = (typeof LABEL_STYLES)[number];

/**
 * Closed vocabulary of the angle a drawing is seen from, passed to it as the `angle` prop (same table as
 * `ANGLES` in domain/project_asset.py). See ADR-0057.
 */
export const ANGLES = ['front', 'three_quarter', 'side', 'back', 'top'] as const;
export type Angle = (typeof ANGLES)[number];

/** Shape of a state id: ascii snake_case, as the asset's states are validated. */
const STATE_ID = /^[a-z][a-z0-9]*(_[a-z0-9]+)*$/;

/** Throws when `angle` is not in the closed vocabulary `ANGLES`. */
export function checkAngle(angle: string): Angle {
  if (!(ANGLES as readonly string[]).includes(angle)) {
    throw new Error(`angle '${angle}' is not in the closed vocabulary (${ANGLES.join(', ')})`);
  }
  return angle as Angle;
}

/** Throws when `state` is not a valid state id. */
export function checkState(state: string): string {
  if (!STATE_ID.test(state)) {
    throw new Error(`state '${state}' is not a snake_case state id`);
  }
  return state;
}

/** Share of the frame's width one drawing may take, so two side-by-side drawings never touch. */
const WIDTH_SHARE = 0.42;
/** Clear space kept between a drawing and the edges of the frame. */
export const EDGE_MARGIN = 24;
/** Size a drawing is rendered at while its box is measured; the box scales linearly with `size`. */
export const MEASURE_SIZE = 100;
export const MEASURE_ANCHOR = 500;
/** Clear space kept between a label and the edges of the frame. */
const LABEL_MARGIN = 12;
/** Widest a label may be before its text wraps: the frame less its label margins. */
const LABEL_MAX_WIDTH = FRAME_SIZE.width - 2 * LABEL_MARGIN;
/** Gap between a sign plate's bottom and its drawing's top edge. */
const SIGN_GAP = 6;
/** Distance between a callout's text and the edge of its drawing; the leader line spans it. */
const CALLOUT_GAP = 56;
/** Charge (in px squared) for a leader line that runs through another label's text: worse than any plausible overlap. */
const CROSSING_COST = 1e9;
/** Space kept between a sign or print and the one it moves away from, and how many moves are tried each way. */
const CAPTION_SHIFT_GAP = 4;
const CAPTION_SHIFT_TRIES = 6;
export const LABEL_FONT = 'sans-serif';
const LABEL_LINE_HEIGHT = 1.15;

/** One label: `target` is the `asset_id` of the placement it names; it is drawn at `min_px`, never smaller. */
export type Label = {text: string; min_px: number; target: string; style: LabelStyle};
/** A drawing's painted box per unit of `size`: its width, height and centre offset from the anchor point (x, y). */
export type UnitBox = {w: number; h: number; dx: number; dy: number};
/** A drawing's box as placed on the frame: centre and half sizes in frame pixels. */
export type FrameBox = {cx: number; cy: number; halfW: number; halfH: number};
/** A label's rendered size in pixels. */
export type LabelSize = {w: number; h: number};
/** Where a placed drawing goes: its `size` prop and its box on the frame. */
export type LaidOut = {unit: UnitBox; size: number; frameBox: FrameBox};

/**
 * Union of the figure boxes (the `svg` elements a drawing renders, whose size follows `size`) under `root`, per
 * unit of size, relative to the anchor at (MEASURE_ANCHOR, MEASURE_ANCHOR). `screenScale` is how much the
 * stage is scaled on screen: the browser measures scaled boxes, the layout works in stage px.
 */
export function measureBox(root: HTMLElement, name: string, screenScale = 1): UnitBox {
  const origin = root.getBoundingClientRect();
  let left = Infinity; let top = Infinity; let right = -Infinity; let bottom = -Infinity;
  root.querySelectorAll('svg').forEach((el) => {
    const r = el.getBoundingClientRect();
    if (r.width <= 0 || r.height <= 0) return;
    left = Math.min(left, r.left - origin.left); top = Math.min(top, r.top - origin.top);
    right = Math.max(right, r.right - origin.left); bottom = Math.max(bottom, r.bottom - origin.top);
  });
  if (!Number.isFinite(left)) throw new Error(`component '${name}' renders no svg figure: its box cannot be measured`);
  return unitBoxOfRect({left: 0, top: 0}, {left, top, right, bottom}, screenScale);
}

/**
 * Centre of a box of half sizes `halfW` x `halfH` put in `position`'s cell, moved just enough to keep the
 * box `EDGE_MARGIN` inside the frame.
 */
export function cellCentre(position: FramePosition, halfW: number, halfH: number): [number, number] {
  const [cellX, cellY] = POSITIONS[position];
  const {width, height} = FRAME_SIZE;
  return [
    Math.min(Math.max(cellX * width, EDGE_MARGIN + halfW), width - EDGE_MARGIN - halfW),
    Math.min(Math.max(cellY * height, EDGE_MARGIN + halfH), height - EDGE_MARGIN - halfH),
  ];
}

/** Size and box of a measured drawing put in `position` at `tier`, under `view`. */
export function layoutBox(box: UnitBox, position: FramePosition, tier: string | undefined, view: CameraView): LaidOut {
  if (!POSITIONS[position]) throw new Error(`position '${position}' is not in the closed vocabulary`);
  const scale = CAMERA_SCALE[view];
  if (!scale) throw new Error(`camera_view '${view}' is not in the closed vocabulary`);
  const {width, height} = FRAME_SIZE;
  const share = scale[tier === 'hero' ? 'hero' : 'support'];
  const full = position === 'full';
  const fitW = (width * (full ? 1 : WIDTH_SHARE) * share) / box.w;
  const fitH = (height * share) / box.h;
  const edgeW = (width - 2 * EDGE_MARGIN) / box.w;
  const edgeH = (height - 2 * EDGE_MARGIN) / box.h;
  const size = Math.min(fitW, fitH, edgeW, edgeH);
  const halfW = (box.w * size) / 2;
  const halfH = (box.h * size) / 2;
  const [cx, cy] = cellCentre(position, halfW, halfH);
  return {unit: box, size, frameBox: {cx, cy, halfW, halfH}};
}

/**
 * Closed vocabulary of where an attached asset sits on the part it hangs on (same table as `ATTACH_SIDES` in
 * domain/shot_timeline.py): `on` centred on the part's box, the others flush against that edge of it.
 */
export const ATTACH_SIDES = ['on', 'above', 'below', 'left', 'right'] as const;
export type AttachSide = (typeof ATTACH_SIDES)[number];
/** Clear space between an attached asset and the edge of the part box it sits next to (not used for `on`). */
export const ATTACH_GAP = 8;

/** The builder's error for an attach target whose part is not drawn: `attach_part_missing: <asset> has no part <part>`. */
export function attachPartMissingError(assetId: string, part: string): string {
  return `attach_part_missing: ${assetId} has no part ${part}`;
}

/**
 * Box of the element `[data-cf-part=<part>]` (a kit `<Part>`) or `[data-cf-bone=<part>]` (a bone of a
 * `<Person>`) under `root`, per unit of size relative to the anchor, as `measureBox` gives the whole drawing;
 * `root` is the probe the target was measured in. Throws `attachPartMissingError` when no such element paints
 * a box.
 */
export function measurePartBox(root: HTMLElement, assetId: string, part: string, screenScale = 1): UnitBox {
  const quoted = JSON.stringify(part);
  const el = root.querySelector(`[data-cf-part=${quoted}], [data-cf-bone=${quoted}]`);
  const rect = el?.getBoundingClientRect();
  if (!rect || rect.width <= 0 || rect.height <= 0) throw new Error(attachPartMissingError(assetId, part));
  return unitBoxOfRect(root.getBoundingClientRect(), rect, screenScale);
}

/** A screen rectangle measured inside a probe whose origin is `origin`, as a box per unit of size around the anchor. */
export function unitBoxOfRect(
  origin: {left: number; top: number}, rect: {left: number; top: number; right: number; bottom: number}, screenScale = 1,
): UnitBox {
  const [left, top, right, bottom] = [rect.left - origin.left, rect.top - origin.top, rect.right - origin.left, rect.bottom - origin.top]
    .map((v) => v / screenScale);
  return {
    w: (right - left) / MEASURE_SIZE, h: (bottom - top) / MEASURE_SIZE,
    dx: ((left + right) / 2 - MEASURE_ANCHOR) / MEASURE_SIZE, dy: ((top + bottom) / 2 - MEASURE_ANCHOR) / MEASURE_SIZE,
  };
}

/** Where a box measured per unit of size (`part`) lands on the frame for a drawing laid out as `laid`. */
export function partFrameBox(laid: LaidOut, part: UnitBox): FrameBox {
  const {unit, size, frameBox} = laid;
  const anchorX = frameBox.cx - unit.dx * size;
  const anchorY = frameBox.cy - unit.dy * size;
  return {cx: anchorX + part.dx * size, cy: anchorY + part.dy * size, halfW: (part.w * size) / 2, halfH: (part.h * size) / 2};
}

/**
 * Size and box of a measured drawing (`unit`) attached on `side` of `part`, the box of the target's part on
 * the frame (`target` its whole box). Its longer edge is the target's longer edge x `ratio` when `ratio` > 0
 * (the asset's scale is defined against the target), else the part box's longer edge; it never outgrows the
 * frame less its margins. `on` centres it on the part box; another side puts it `ATTACH_GAP` beyond that edge,
 * centred on the other axis. The centre is then moved just enough to keep the box `EDGE_MARGIN` inside the
 * frame, as `cellCentre` does. Coordinates are those of the target at rest: the builder draws the attached
 * asset inside the target's pose, so it follows the target from there.
 */
export function attachBox(unit: UnitBox, part: FrameBox, target: FrameBox, side: AttachSide, ratio: number): LaidOut {
  if (!(ATTACH_SIDES as readonly string[]).includes(side)) throw new Error(`attach side '${side}' is not in the closed vocabulary`);
  const longest = ratio > 0 ? 2 * Math.max(target.halfW, target.halfH) * ratio : 2 * Math.max(part.halfW, part.halfH);
  const {width, height} = FRAME_SIZE;
  const size = Math.min(longest / Math.max(unit.w, unit.h), (width - 2 * EDGE_MARGIN) / unit.w, (height - 2 * EDGE_MARGIN) / unit.h);
  const halfW = (unit.w * size) / 2;
  const halfH = (unit.h * size) / 2;
  const [x, y] = {
    on: [part.cx, part.cy],
    above: [part.cx, part.cy - part.halfH - ATTACH_GAP - halfH],
    below: [part.cx, part.cy + part.halfH + ATTACH_GAP + halfH],
    left: [part.cx - part.halfW - ATTACH_GAP - halfW, part.cy],
    right: [part.cx + part.halfW + ATTACH_GAP + halfW, part.cy],
  }[side];
  const cx = Math.min(Math.max(x, EDGE_MARGIN + halfW), width - EDGE_MARGIN - halfW);
  const cy = Math.min(Math.max(y, EDGE_MARGIN + halfH), height - EDGE_MARGIN - halfH);
  return {unit, size, frameBox: {cx, cy, halfW, halfH}};
}

/**
 * Largest share of the smaller of two boxes an asset placed by the shot's timeline may cover of another asset
 * at the start of the shot. Cells of the frame vocabulary overlap (`upper_center` spans both halves that
 * `split_left` and `split_right` fill), so a distinct cell name does not keep a wide drawing off the drawings
 * already there; a quarter lets boxes touch and their empty corners meet, but not hide one another.
 */
export const OVERLAP_SHARE = 0.25;

/** Area where two frame boxes intersect, as a share of the smaller box's area (0 when either box is empty). */
export function overlapShare(a: FrameBox, b: FrameBox): number {
  const w = Math.min(a.cx + a.halfW, b.cx + b.halfW) - Math.max(a.cx - a.halfW, b.cx - b.halfW);
  const h = Math.min(a.cy + a.halfH, b.cy + b.halfH) - Math.max(a.cy - a.halfH, b.cy - b.halfH);
  const smaller = Math.min(4 * a.halfW * a.halfH, 4 * b.halfW * b.halfH);
  if (w <= 0 || h <= 0 || smaller <= 0) return 0;
  return (w * h) / smaller;
}

/**
 * Share of `own`'s area covered by the union of `others` (each clipped to `own`); overlapping others count
 * once, so this is the exact union area, not a sum. 0 when `own` is empty.
 */
export function coveredShare(own: FrameBox, others: FrameBox[]): number {
  const area = 4 * own.halfW * own.halfH;
  if (area <= 0) return 0;
  const [left, top, right, bottom] = [own.cx - own.halfW, own.cy - own.halfH, own.cx + own.halfW, own.cy + own.halfH];
  const clipped = others
    .map((b) => ({
      left: Math.max(left, b.cx - b.halfW), right: Math.min(right, b.cx + b.halfW),
      top: Math.max(top, b.cy - b.halfH), bottom: Math.min(bottom, b.cy + b.halfH),
    }))
    .filter((r) => r.right > r.left && r.bottom > r.top);
  const xs = [...new Set(clipped.flatMap((r) => [r.left, r.right]))].sort((a, b) => a - b);
  let covered = 0;
  for (let k = 0; k + 1 < xs.length; k += 1) {
    const [x0, x1] = [xs[k], xs[k + 1]];
    const spans = clipped.filter((r) => r.left <= x0 && r.right >= x1).map((r) => [r.top, r.bottom]).sort((a, b) => a[0] - b[0]);
    let length = 0;
    let end = -Infinity;
    spans.forEach(([y0, y1]) => {
      if (y1 <= end) return;
      length += y1 - Math.max(y0, end);
      end = y1;
    });
    covered += length * (x1 - x0);
  }
  return covered / area;
}

/** What `placementOverlaps` reads of a placement: its id, who placed it, and whether it hangs on another asset. */
export type OverlapCandidate = {asset_id: string; source?: string; attach?: unknown};
/**
 * One asset placed by the timeline that is covered too much. A pair names one other asset and `share` is as
 * `overlapShare` gives it; a union names every other asset that touches it (`other_asset_ids`, in placement
 * order) and `share` is the share of its own box they cover together (`coveredShare`).
 */
export type PlacementOverlap = {asset_id: string; other_asset_ids: string[]; share: number};

/**
 * What an asset the timeline placed (`source` `timeline`) covers or is covered by at the start of the shot,
 * `boxes[i]` being the box of `placements[i]`:
 * - every pair with another asset whose `overlapShare` is above `OVERLAP_SHARE`, listed once under the first of
 *   the two placements that the timeline placed;
 * - once per such asset, the union of the other assets touching its box when two or more touch it and together
 *   they cover more than `OVERLAP_SHARE` of its own box. With a single other asset the union never exceeds
 *   that pair's share, so the pair rule already covers it.
 * The storyboard frame's own placements are never compared with each other: the approved frame already decided
 * how they sit. A placement attached to another asset's part is left out on both sides: it is meant to sit on
 * that asset.
 */
export function placementOverlaps(placements: OverlapCandidate[], boxes: FrameBox[]): PlacementOverlap[] {
  const free = (pl: OverlapCandidate) => pl.attach === undefined;
  const extra = (pl: OverlapCandidate) => pl.source === 'timeline' && free(pl);
  const found: PlacementOverlap[] = [];
  placements.forEach((pl, i) => {
    if (!extra(pl)) return;
    const touching: number[] = [];
    placements.forEach((other, j) => {
      if (j === i || !free(other)) return;
      const share = overlapShare(boxes[i], boxes[j]);
      if (share > 0) touching.push(j);
      if (extra(other) && j < i) return;
      if (share > OVERLAP_SHARE) found.push({asset_id: pl.asset_id, other_asset_ids: [other.asset_id], share});
    });
    if (touching.length < 2) return;
    const share = coveredShare(boxes[i], touching.map((j) => boxes[j]));
    if (share > OVERLAP_SHARE) {
      found.push({asset_id: pl.asset_id, other_asset_ids: touching.map((j) => placements[j].asset_id), share});
    }
  });
  return found;
}

/**
 * The builder's error for overlapping placements: one `placement_overlap: <asset> overlaps <others> (<share>)`
 * per entry joined by `; `, `<others>` the other asset ids joined by `+`, share with two decimals; the rendering
 * service reads it back into issues.
 */
export function placementOverlapError(overlaps: PlacementOverlap[]): string {
  return overlaps
    .map((o) => `placement_overlap: ${o.asset_id} overlaps ${o.other_asset_ids.join('+')} (${o.share.toFixed(2)})`)
    .join('; ');
}

/** Relative luminance (0 dark .. 1 light) of a `#RGB` / `#RRGGBB` colour. */
export function luminance(color: string): number {
  const hex = color.replace('#', '');
  const full = hex.length === 3 ? hex.split('').map((c) => c + c).join('') : hex;
  const value = Number.parseInt(full, 16);
  if (full.length !== 6 || Number.isNaN(value)) throw new Error(`text_color '${color}' is not a #RGB or #RRGGBB colour`);
  const channel = (shift: number) => {
    const c = ((value >> shift) & 0xff) / 255;
    return c <= 0.03928 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4;
  };
  return 0.2126 * channel(16) + 0.7152 * channel(8) + 0.0722 * channel(0);
}

/** Text styling of a label: the sign gets a plate whose colour contrasts with the text, the others a halo. */
export function labelStyle(style: LabelStyle, fontSize: number, textColor: string): React.CSSProperties {
  const lightText = luminance(textColor) > 0.5;
  const contrast = lightText ? 'rgba(12,16,28,0.88)' : 'rgba(255,255,255,0.92)';
  const base: React.CSSProperties = {
    fontFamily: LABEL_FONT, fontWeight: 700, fontSize, lineHeight: LABEL_LINE_HEIGHT, color: textColor,
    textAlign: 'center', maxWidth: LABEL_MAX_WIDTH, boxSizing: 'border-box', overflowWrap: 'break-word',
  };
  if (style === 'sign') {
    return {...base, background: contrast, borderRadius: Math.round(fontSize * 0.35),
      padding: `${Math.round(fontSize * 0.2)}px ${Math.round(fontSize * 0.5)}px`,
      boxShadow: '0 3px 8px rgba(0,0,0,0.35)'};
  }
  const halo = lightText ? 'rgba(0,0,0,0.75)' : 'rgba(255,255,255,0.85)';
  return {...base, textShadow: `0 2px 6px ${halo}, 0 0 2px ${halo}`};
}

/** Keeps a label's left/top inside the frame; a label larger than the frame cannot be drawn honestly. */
function clampInFrame(label: Label, size: LabelSize, left: number, top: number): {left: number; top: number} {
  if (size.w > FRAME_SIZE.width - 2 * LABEL_MARGIN || size.h > FRAME_SIZE.height - 2 * LABEL_MARGIN) {
    throw new Error(`label '${label.text}' (${Math.ceil(size.w)}x${Math.ceil(size.h)}px at ${label.min_px}px) does not fit in the frame`);
  }
  return {
    left: Math.min(Math.max(left, LABEL_MARGIN), FRAME_SIZE.width - LABEL_MARGIN - size.w),
    top: Math.min(Math.max(top, LABEL_MARGIN), FRAME_SIZE.height - LABEL_MARGIN - size.h),
  };
}

type Side = 'left' | 'right' | 'above' | 'below';

/** The side of a drawing with the most free space between it and the frame's edge. */
function freestSide(box: FrameBox): Side {
  const space: [Side, number][] = [
    ['right', FRAME_SIZE.width - (box.cx + box.halfW)], ['left', box.cx - box.halfW],
    ['below', FRAME_SIZE.height - (box.cy + box.halfH)], ['above', box.cy - box.halfH],
  ];
  return space.reduce((best, next) => (next[1] > best[1] ? next : best))[0];
}

/** A leader line from a callout to its drawing's edge. */
export type Leader = {x1: number; y1: number; x2: number; y2: number};

type Placed = {left: number; top: number; leader?: Leader};

/** A callout put on `side` of `box`, with the leader line from the label to the drawing's edge. */
function placeCallout(label: Label, size: LabelSize, box: FrameBox, side: Side): Placed {
  const top = box.cy - box.halfH;
  const wanted = {
    right: {left: box.cx + box.halfW + CALLOUT_GAP, top: box.cy - size.h / 2},
    left: {left: box.cx - box.halfW - CALLOUT_GAP - size.w, top: box.cy - size.h / 2},
    below: {left: box.cx - size.w / 2, top: box.cy + box.halfH + CALLOUT_GAP},
    above: {left: box.cx - size.w / 2, top: top - CALLOUT_GAP - size.h},
  }[side];
  const at = clampInFrame(label, size, wanted.left, wanted.top);
  const midX = at.left + size.w / 2;
  const midY = at.top + size.h / 2;
  const clampX = (x: number) => Math.min(Math.max(x, box.cx - box.halfW), box.cx + box.halfW);
  const clampY = (y: number) => Math.min(Math.max(y, top), box.cy + box.halfH);
  const leader = {
    right: {x1: at.left, y1: midY, x2: box.cx + box.halfW, y2: clampY(midY)},
    left: {x1: at.left + size.w, y1: midY, x2: box.cx - box.halfW, y2: clampY(midY)},
    below: {x1: midX, y1: at.top, x2: clampX(midX), y2: box.cy + box.halfH},
    above: {x1: midX, y1: at.top + size.h, x2: clampX(midX), y2: top},
  }[side];
  return {...at, leader};
}

/** A sign above or a print over `box`, `shift` pixels lower (negative: higher) than its natural spot. */
function placeCaption(label: Label, size: LabelSize, box: FrameBox, shift: number): Placed {
  const top = box.cy - box.halfH;
  const at = label.style === 'sign'
    ? clampInFrame(label, size, box.cx - size.w / 2, top - SIGN_GAP - size.h + shift)
    : clampInFrame(label, size, box.cx - size.w / 2, box.cy - size.h / 2 + shift);
  return at;
}

/** Where a label goes for its style, and for a callout the leader line from the label to the drawing's edge. */
export function placeLabel(label: Label, size: LabelSize, box: FrameBox): Placed {
  if (label.style === 'sign' || label.style === 'print') return placeCaption(label, size, box, 0);
  return placeCallout(label, size, box, freestSide(box));
}

type Rect = {left: number; top: number; right: number; bottom: number};

const labelRect = (at: Placed, size: LabelSize): Rect => ({left: at.left, top: at.top, right: at.left + size.w, bottom: at.top + size.h});
const boxRect = (box: FrameBox): Rect => ({left: box.cx - box.halfW, top: box.cy - box.halfH, right: box.cx + box.halfW, bottom: box.cy + box.halfH});

/** Area where two rectangles overlap (0 when they only touch or are apart). */
function overlapArea(a: Rect, b: Rect): number {
  const w = Math.min(a.right, b.right) - Math.max(a.left, b.left);
  const h = Math.min(a.bottom, b.bottom) - Math.max(a.top, b.top);
  return w > 0 && h > 0 ? w * h : 0;
}

/** Whether the segment `leader` passes through the interior of `rect` (Liang-Barsky clipping). */
function leaderCrosses(leader: Leader, rect: Rect): boolean {
  const dx = leader.x2 - leader.x1;
  const dy = leader.y2 - leader.y1;
  let t0 = 0;
  let t1 = 1;
  const edges: [number, number][] = [
    [-dx, leader.x1 - rect.left], [dx, rect.right - leader.x1], [-dy, leader.y1 - rect.top], [dy, rect.bottom - leader.y1],
  ];
  for (const [p, q] of edges) {
    if (p === 0) {
      if (q <= 0) return false;
    } else {
      const t = q / p;
      if (p < 0) t0 = Math.max(t0, t); else t1 = Math.min(t1, t);
      if (t0 >= t1) return false;
    }
  }
  return t1 > t0;
}

/** Cost of a candidate: overlap with placed labels and other drawings, plus a large charge for every leader crossing a label text. */
function collisionCost(at: Placed, size: LabelSize, others: Rect[], placed: {rect: Rect; leader?: Leader}[]): number {
  const rect = labelRect(at, size);
  let cost = 0;
  for (const other of others) cost += overlapArea(rect, other);
  for (const prior of placed) {
    cost += overlapArea(rect, prior.rect);
    if (at.leader && leaderCrosses(at.leader, prior.rect)) cost += CROSSING_COST;
    if (prior.leader && leaderCrosses(prior.leader, rect)) cost += CROSSING_COST;
  }
  return cost;
}

/** Sides of `box` from the one with the most free space to the one with the least (ties keep right, left, below, above). */
function sidesByFreeSpace(box: FrameBox): Side[] {
  const space: [Side, number][] = [
    ['right', FRAME_SIZE.width - (box.cx + box.halfW)], ['left', box.cx - box.halfW],
    ['below', FRAME_SIZE.height - (box.cy + box.halfH)], ['above', box.cy - box.halfH],
  ];
  return space.map((entry, i) => ({entry, i})).sort((a, b) => b.entry[1] - a.entry[1] || a.i - b.i).map(({entry}) => entry[0]);
}

/** Vertical shifts tried for a sign or print that collides: 0, then alternately lower and higher by one label height. */
function captionShifts(size: LabelSize): number[] {
  const step = size.h + CAPTION_SHIFT_GAP;
  const shifts = [0];
  for (let k = 1; k <= CAPTION_SHIFT_TRIES; k += 1) shifts.push(k * step, -k * step);
  return shifts;
}

/**
 * Places the whole list of labels in one pass, in order. `boxes` maps each placed asset_id to its box.
 * A callout takes the first side (most free space first) where it overlaps no label placed before it and no
 * other drawing and its leader crosses no label text; a sign or print only moves vertically. When no
 * candidate is clean the one with the least overlap is used. A single label lands where `placeLabel` puts it.
 */
export function placeLabels(labels: Label[], sizes: LabelSize[], boxes: Map<string, FrameBox>): Placed[] {
  const placed: {rect: Rect; leader?: Leader}[] = [];
  return labels.map((label, i) => {
    const size = sizes[i];
    const box = boxes.get(label.target) as FrameBox;
    const others = [...boxes.entries()].filter(([id]) => id !== label.target).map(([, other]) => boxRect(other));
    const candidates: Placed[] = label.style === 'callout'
      ? sidesByFreeSpace(box).map((side) => placeCallout(label, size, box, side))
      : captionShifts(size).map((shift) => placeCaption(label, size, box, shift));
    // A sign or print sits on its own drawing on purpose, so only labels count against it.
    const against = label.style === 'callout' ? others : [];
    let best = candidates[0];
    let bestCost = Infinity;
    for (const candidate of candidates) {
      const cost = collisionCost(candidate, size, against, placed);
      if (cost < bestCost) { best = candidate; bestCost = cost; }
      if (cost === 0) break;
    }
    placed.push({rect: labelRect(best, size), leader: best.leader});
    return best;
  });
}

/** The modules a drawing may import, by the path it imports them from. */
const MODULES: Record<string, unknown> = {
  react: ReactNS,
  'react/jsx-runtime': JSXRuntime,
  remotion: Remotion,
  './conceptflow-mini/illustration': Kit,
  './conceptflow-mini/scene': SceneKit,
  './conceptflow-mini/backdrops': Backdrops,
  './conceptflow-mini/film': FilmKit,
  './conceptflow-mini/material': MaterialKit,
  './conceptflow-mini/skeleton': SkeletonKit,
  './conceptflow-mini/procedural': ProceduralKit,
  './conceptflow-mini/shader': ShaderKit,
  './conceptflow-mini/rig': RigKit,
  './conceptflow-mini/kits': KitsModule,
};

/** Exports of a drawing's compiled (CommonJS) TSX; an import outside `MODULES` throws. */
export function loadDrawing(js: string): Record<string, unknown> {
  const module = {exports: {} as Record<string, unknown>};
  const require = (id: string) => {
    if (!(id in MODULES)) throw new Error(`import '${id}' is not allowed in a library drawing`);
    return MODULES[id];
  };
  // eslint-disable-next-line no-new-func
  new Function('require', 'module', 'exports', js)(require, module, module.exports);
  return module.exports;
}

/** The component `name` exported by a compiled drawing; throws when it is not exported. */
export function drawingComponent(js: string, name: string): React.ComponentType<Record<string, unknown>> {
  const Figure = loadDrawing(js)[name];
  if (typeof Figure !== 'function') throw new Error(`component '${name}' is not exported`);
  return Figure as React.ComponentType<Record<string, unknown>>;
}
