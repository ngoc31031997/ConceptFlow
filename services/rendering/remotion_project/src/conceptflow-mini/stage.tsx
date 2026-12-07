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
  [left, top, right, bottom] = [left, top, right, bottom].map((v) => v / screenScale);
  return {
    w: (right - left) / MEASURE_SIZE, h: (bottom - top) / MEASURE_SIZE,
    dx: ((left + right) / 2 - MEASURE_ANCHOR) / MEASURE_SIZE, dy: ((top + bottom) / 2 - MEASURE_ANCHOR) / MEASURE_SIZE,
  };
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

/** Where a label goes for its style, and for a callout the leader line from the label to the drawing's edge. */
export function placeLabel(label: Label, size: LabelSize, box: FrameBox): {left: number; top: number; leader?: Leader} {
  const top = box.cy - box.halfH;
  if (label.style === 'sign') return clampInFrame(label, size, box.cx - size.w / 2, top - SIGN_GAP - size.h);
  if (label.style === 'print') return clampInFrame(label, size, box.cx - size.w / 2, box.cy - size.h / 2);
  const side = freestSide(box);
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
