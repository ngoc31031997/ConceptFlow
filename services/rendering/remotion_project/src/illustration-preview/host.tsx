/**
 * Preview host for one illustration of the library.
 *
 * An asset with several viewing angles is previewed as a turnaround sheet: the same component drawn once per
 * angle, given the angle as its `angle` prop (see ADR-0057). An asset with several states is previewed as a state
 * grid: the same component drawn once per state at the main angle, given the state as its `state` prop.
 *
 * Bundled ONCE by illustration_preview.mjs; each preview hands the figure in as
 * input props — already-compiled JavaScript for a library drawing, or the name
 * of a built-in kit component — so a preview costs a render, not a webpack build.
 */
import React from 'react';
import * as ReactNS from 'react';
import * as JSXRuntime from 'react/jsx-runtime';
import * as Remotion from 'remotion';
import {registerRoot, Composition, AbsoluteFill, getInputProps} from 'remotion';
import * as Kit from '../conceptflow-mini/illustration';
import * as SceneKit from '../conceptflow-mini/scene';
import * as Backdrops from '../conceptflow-mini/backdrops';
import * as FilmKit from '../conceptflow-mini/film';
import * as MaterialKit from '../conceptflow-mini/material';
import * as SkeletonKit from '../conceptflow-mini/skeleton';
import * as ProceduralKit from '../conceptflow-mini/procedural';
import * as ShaderKit from '../conceptflow-mini/shader';
import * as RigKit from '../conceptflow-mini/rig';
import * as KitsModule from '../conceptflow-mini/kits';
import {SampleCompositions} from '../gallery/language-sample';
import {LookProvider} from '../conceptflow-mini/film';
import {currentKit} from '../conceptflow-mini/kits';

export const PREVIEW_SIZE = 720;
/** A backdrop is previewed as a whole landscape frame, scaled down. */
const BACKDROP_PREVIEW = {width: 1280, height: 720};
const PREVIEW_FRAMES = 60;

type HostProps = {
  /** CommonJS output of esbuild for the asset's TSX; empty for a built-in. */
  js?: string;
  /** Exported component name to render. */
  name?: string;
  /** Extra props for the figure (mood, decay...). */
  props?: Record<string, unknown>;
  background?: string;
  /** "figure" (default) or "backdrop": a backdrop is drawn in a Scene's layers. */
  kind?: 'figure' | 'backdrop';
  /**
   * The asset's viewing angles, in order. Empty: one drawing without an `angle` prop (a library drawing).
   * One angle: one drawing given that `angle`. Several (figures only): a turnaround sheet, one cell per angle.
   */
  views?: string[];
  /**
   * The asset's state ids, in order. Empty: no `state` prop. One state: one drawing given that `state`. Several
   * (figures only): a state grid, one cell per state, drawn at the first of `views` (if any).
   */
  states?: string[];
};

/**
 * Closed vocabulary of the angle a drawing is seen from, passed to it as the `angle` prop (same table as
 * `ANGLES` in domain/project_asset.py). See ADR-0057.
 */
export const ANGLES = ['front', 'three_quarter', 'side', 'back', 'top'] as const;
export type Angle = (typeof ANGLES)[number];

/** Shape of a state id: ascii snake_case, as the asset's states are validated. */
const STATE_ID = /^[a-z][a-z0-9]*(_[a-z0-9]+)*$/;

/** Throws when `state` is not a valid state id. */
function checkState(state: string): string {
  if (!STATE_ID.test(state)) {
    throw new Error(`state '${state}' is not a snake_case state id`);
  }
  return state;
}

/** One cell of a sheet: the name shown under it and the props that make the drawing differ from the others. */
type SheetCell = {label: string; props: Record<string, unknown>};

/** Side of one square cell of a turnaround sheet. */
export const SHEET_CELL = 480;
/** Height of the strip under each cell that carries the angle's name. */
const SHEET_LABEL_HEIGHT = 44;
const SHEET_LABEL_FONT_SIZE = 22;
/** Share of a cell the drawing's `size` takes, as in the single preview. */
const PREVIEW_FILL = 0.8;

/** Throws when `angle` is not in the closed vocabulary `ANGLES`. */
function checkAngle(angle: string): Angle {
  if (!(ANGLES as readonly string[]).includes(angle)) {
    throw new Error(`angle '${angle}' is not in the closed vocabulary (${ANGLES.join(', ')})`);
  }
  return angle as Angle;
}

/**
 * Grid of a turnaround sheet of `count` cells: up to three cells fill one row, four make two rows of two, five
 * make a row of three over a row of two, so the rows stay as even as the count allows.
 */
export function sheetGrid(count: number): {columns: number; rows: number; width: number; height: number} {
  const columns = count <= 3 ? count : Math.ceil(count / 2);
  const rows = Math.ceil(count / columns);
  return {columns, rows, width: columns * SHEET_CELL, height: rows * (SHEET_CELL + SHEET_LABEL_HEIGHT)};
}

/**
 * Sheet of one figure: the same component drawn once per cell (an angle of a turnaround sheet, a state of a
 * state grid), each in its own cell with the cell's name in a small strip under it. A shorter last row is
 * centred.
 */
function CellSheet({Figure, props, background, cells}: {
  Figure: React.ComponentType<Record<string, unknown>>; props: Record<string, unknown>; background: string;
  cells: SheetCell[];
}) {
  const {columns, rows} = sheetGrid(cells.length);
  const ink = luminance(background) > 0.5 ? '#1F2430' : '#F4F6FA';
  return (
    <AbsoluteFill style={{backgroundColor: background}}>
      {cells.map((cell, i) => {
        const row = Math.floor(i / columns);
        const inRow = row === rows - 1 ? cells.length - row * columns : columns;
        const left = (i % columns) * SHEET_CELL + ((columns - inRow) * SHEET_CELL) / 2;
        const top = row * (SHEET_CELL + SHEET_LABEL_HEIGHT);
        return (
          <div key={cell.label} style={{position: 'absolute', left, top, width: SHEET_CELL, height: SHEET_CELL + SHEET_LABEL_HEIGHT}}>
            <div style={{position: 'absolute', left: 0, top: 0, width: SHEET_CELL, height: SHEET_CELL, overflow: 'hidden'}}>
              <Figure x={SHEET_CELL / 2} y={SHEET_CELL / 2} size={SHEET_CELL * PREVIEW_FILL} {...props} {...cell.props} />
            </div>
            <div style={{
              position: 'absolute', left: 0, top: SHEET_CELL, width: SHEET_CELL, height: SHEET_LABEL_HEIGHT,
              display: 'flex', alignItems: 'center', justifyContent: 'center', fontFamily: LABEL_FONT,
              fontSize: SHEET_LABEL_FONT_SIZE, fontWeight: 700, color: ink,
            }}>
              {cell.label}
            </div>
          </div>
        );
      })}
    </AbsoluteFill>
  );
}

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

function load(js: string): Record<string, unknown> {
  const module = {exports: {} as Record<string, unknown>};
  const require = (id: string) => {
    if (!(id in MODULES)) throw new Error(`import '${id}' is not allowed in a library drawing`);
    return MODULES[id];
  };
  // eslint-disable-next-line no-new-func
  new Function('require', 'module', 'exports', js)(require, module, module.exports);
  return module.exports;
}

function Preview() {
  const {js = '', name = '', props = {}, background = '#FFF4D6', kind = 'figure', views = [], states = []} = getInputProps() as HostProps;
  const angles = views.map(checkAngle);
  const stateIds = states.map(checkState);
  if (kind === 'backdrop' && angles.length > 1) {
    throw new Error('a backdrop is previewed from one angle only; a turnaround sheet is drawn for figures');
  }
  if (kind === 'backdrop' && stateIds.length > 0) {
    throw new Error('a backdrop has no states; a state grid is drawn for figures');
  }
  const angleProp = angles.length === 1 ? {angle: angles[0]} : {};
  const stateProp = stateIds.length === 1 ? {state: stateIds[0]} : {};
  const builtin = {...(Kit as unknown as Record<string, unknown>), ...(Backdrops as unknown as Record<string, unknown>)};
  const kit = currentKit();
  const exports = js ? load(js) : builtin;
  const Figure = exports[name] as React.ComponentType<Record<string, unknown>> | undefined;
  if (typeof Figure !== 'function') {
    throw new Error(`component '${name}' is not exported`);
  }
  if (kind === 'backdrop') {
    // A loaded drawing's props are unknown to the type system; the style check
    // already required it to take `layer`.
    const backdrop = Figure as React.ComponentType<SceneKit.BackdropInput>;
    const colors = {...props, ...angleProp} as Omit<SceneKit.BackdropInput, 'layer'>;
    return (
      <LookProvider look={kit.previewLook}>
        <SceneKit.Scene duration={PREVIEW_FRAMES} backdrop={backdrop} backdropProps={colors} />
      </LookProvider>
    );
  }
  if (stateIds.length > 1) {
    const mainAngle = angles.length > 0 ? {angle: angles[0]} : {};
    const cells = stateIds.map((state) => ({label: state, props: {...mainAngle, state}}));
    return (
      <LookProvider look={kit.previewLook}>
        <CellSheet Figure={Figure} props={props} background={background} cells={cells} />
      </LookProvider>
    );
  }
  if (angles.length > 1) {
    const cells = angles.map((angle) => ({label: angle, props: {...stateProp, angle}}));
    return (
      <LookProvider look={kit.previewLook}>
        <CellSheet Figure={Figure} props={props} background={background} cells={cells} />
      </LookProvider>
    );
  }
  return (
    <LookProvider look={kit.previewLook}>
      <AbsoluteFill style={{backgroundColor: background}}>
        <Figure x={PREVIEW_SIZE / 2} y={PREVIEW_SIZE / 2} size={PREVIEW_SIZE * PREVIEW_FILL} {...props} {...angleProp} {...stateProp} />
      </AbsoluteFill>
    </LookProvider>
  );
}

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

/** Share of the frame's width one drawing may take, so two side-by-side drawings never touch. */
const WIDTH_SHARE = 0.42;
/** Clear space kept between a drawing and the edges of the frame. */
const EDGE_MARGIN = 24;
/** Size a drawing is rendered at while its box is measured; the box scales linearly with `size`. */
const MEASURE_SIZE = 100;
const MEASURE_ANCHOR = 500;
/** Clear space kept between a label and the edges of the frame. */
const LABEL_MARGIN = 12;
/** Widest a label may be before its text wraps: the frame less its label margins. */
const LABEL_MAX_WIDTH = FRAME_SIZE.width - 2 * LABEL_MARGIN;
/** Gap between a sign plate's bottom and its drawing's top edge. */
const SIGN_GAP = 6;
/** Distance between a callout's text and the edge of its drawing; the leader line spans it. */
const CALLOUT_GAP = 56;
const LABEL_FONT = 'sans-serif';
const LABEL_LINE_HEIGHT = 1.15;

type Placement = {
  asset_id: string; js?: string; name: string; props?: Record<string, unknown>;
  position: FramePosition; tier?: string;
  /** Angle the drawing is seen from, passed to it as the `angle` prop; absent for a drawing without angles. */
  angle?: string;
  /** State the drawing is in, passed to it as the `state` prop; absent for a drawing without states. */
  state?: string;
};
/** One label: `target` is the `asset_id` of the placement it names; it is drawn at `min_px`, never smaller. */
type Label = {text: string; min_px: number; target: string; style: LabelStyle};
type FrameProps = {
  kit?: unknown;
  background: {color: string; backdrop?: {js: string; name: string; props: Omit<SceneKit.BackdropInput, 'layer'>} | null};
  placements: Placement[];
  camera_view: CameraView;
  on_screen_text: Label[];
  text_color: string;
};
/** A drawing's painted box per unit of `size`: its width, height and centre offset from the anchor point (x, y). */
type UnitBox = {w: number; h: number; dx: number; dy: number};
/** A drawing's box as placed on the frame: centre and half sizes in frame pixels. */
type FrameBox = {cx: number; cy: number; halfW: number; halfH: number};
/** A label's rendered size in pixels. */
type LabelSize = {w: number; h: number};

/**
 * Union of the figure boxes (the `svg` elements a drawing renders, whose size follows `size`) under `root`, per unit
 * of size, relative to the anchor at (MEASURE_ANCHOR, MEASURE_ANCHOR). */
function measureBox(root: HTMLElement, name: string): UnitBox {
  const origin = root.getBoundingClientRect();
  let left = Infinity; let top = Infinity; let right = -Infinity; let bottom = -Infinity;
  root.querySelectorAll('svg').forEach((el) => {
    const r = el.getBoundingClientRect();
    if (r.width <= 0 || r.height <= 0) return;
    left = Math.min(left, r.left - origin.left); top = Math.min(top, r.top - origin.top);
    right = Math.max(right, r.right - origin.left); bottom = Math.max(bottom, r.bottom - origin.top);
  });
  if (!Number.isFinite(left)) throw new Error(`component '${name}' renders no svg figure: its box cannot be measured`);
  return {
    w: (right - left) / MEASURE_SIZE, h: (bottom - top) / MEASURE_SIZE,
    dx: ((left + right) / 2 - MEASURE_ANCHOR) / MEASURE_SIZE, dy: ((top + bottom) / 2 - MEASURE_ANCHOR) / MEASURE_SIZE,
  };
}

/** Relative luminance (0 dark .. 1 light) of a `#RGB` / `#RRGGBB` colour. */
function luminance(color: string): number {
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
function labelStyle(style: LabelStyle, fontSize: number, textColor: string): React.CSSProperties {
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

/** Where a label goes for its style, and for a callout the leader line from the label to the drawing's edge. */
function placeLabel(label: Label, size: LabelSize, box: FrameBox):
  {left: number; top: number; leader?: {x1: number; y1: number; x2: number; y2: number}} {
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

/**
 * One storyboard frame: several drawings on a 3x3 grid (or split / full) of the whole 1280x720 frame, plus
 * labels each drawn on the drawing it names. Each drawing is first rendered unseen to measure its real painted
 * box (a Person is taller than wide, a Germ is square), then sized to fit its cell by that box and kept inside
 * the frame, so nothing is cut. Labels are measured in the same pass, then placed by their target's box and
 * style and kept inside the frame; a label never shrinks below its `min_px`. See ADR-0055.
 */
function StoryboardFrame() {
  const {background, placements, camera_view, on_screen_text, text_color} = getInputProps() as unknown as FrameProps;
  const kit = currentKit();
  const area = {w: FRAME_SIZE.width, h: FRAME_SIZE.height};
  const view = CAMERA_SCALE[camera_view];
  if (!view) throw new Error(`camera_view '${camera_view}' is not in the closed vocabulary`);
  const figures = placements.map((pl) => {
    if (!POSITIONS[pl.position]) throw new Error(`position '${pl.position}' is not in the closed vocabulary`);
    const Figure = (pl.js ? load(pl.js) : (Kit as unknown as Record<string, unknown>))[pl.name] as
      React.ComponentType<Record<string, unknown>> | undefined;
    if (typeof Figure !== 'function') throw new Error(`component '${pl.name}' is not exported`);
    if (pl.angle !== undefined) checkAngle(pl.angle);
    if (pl.state !== undefined) checkState(pl.state);
    return Figure;
  });
  /** A placement's own props plus its `angle` and `state`, the same for the measuring pass and the drawn frame. */
  const figureProps = (pl: Placement) => ({...(pl.props ?? {}), ...(pl.angle !== undefined ? {angle: pl.angle} : {}),
  ...(pl.state !== undefined ? {state: pl.state} : {})});
  on_screen_text.forEach((label) => {
    if (!LABEL_STYLES.includes(label.style)) throw new Error(`label style '${label.style}' is not in the closed vocabulary`);
    if (!placements.some((pl) => pl.asset_id === label.target)) {
      throw new Error(`label '${label.text}' targets '${label.target}', which is not the asset_id of a placement of this frame`);
    }
  });
  const probes = React.useRef<(HTMLDivElement | null)[]>([]);
  const labelProbes = React.useRef<(HTMLDivElement | null)[]>([]);
  const [measured, setMeasured] = React.useState<{boxes: UnitBox[]; labels: LabelSize[]} | null>(null);
  const [handle] = React.useState(() => Remotion.delayRender('measure storyboard drawings and labels'));
  React.useLayoutEffect(() => {
    setMeasured({
      boxes: placements.map((pl, i) => measureBox(probes.current[i] as HTMLDivElement, pl.name)),
      labels: on_screen_text.map((_, i) => {
        const r = (labelProbes.current[i] as HTMLDivElement).getBoundingClientRect();
        return {w: Math.ceil(r.width) + 1, h: Math.ceil(r.height)};
      }),
    });
  }, []);
  React.useEffect(() => {
    if (measured) Remotion.continueRender(handle);
  }, [measured]);

  const laidOut = measured ? placements.map((pl, i) => {
    const box = measured.boxes[i];
    const [cellX, cellY] = POSITIONS[pl.position];
    const share = view[pl.tier === 'hero' ? 'hero' : 'support'];
    const full = pl.position === 'full';
    const fitW = (area.w * (full ? 1 : WIDTH_SHARE) * share) / box.w;
    const fitH = (area.h * share) / box.h;
    const edgeW = (area.w - 2 * EDGE_MARGIN) / box.w;
    const edgeH = (area.h - 2 * EDGE_MARGIN) / box.h;
    const size = Math.min(fitW, fitH, edgeW, edgeH);
    const halfW = (box.w * size) / 2;
    const halfH = (box.h * size) / 2;
    const cx = Math.min(Math.max(cellX * area.w, EDGE_MARGIN + halfW), area.w - EDGE_MARGIN - halfW);
    const cy = Math.min(Math.max(cellY * area.h, EDGE_MARGIN + halfH), area.h - EDGE_MARGIN - halfH);
    return {unit: box, size, frameBox: {cx, cy, halfW, halfH}};
  }) : null;
  const drawn = laidOut ? placements.map((pl, i) => {
    const Figure = figures[i];
    const {unit, size, frameBox} = laidOut[i];
    return <Figure key={i} x={frameBox.cx - unit.dx * size} y={frameBox.cy - unit.dy * size} size={size} {...figureProps(pl)} />;
  }) : null;

  const placedBoxes = new Map<string, FrameBox>();
  laidOut?.forEach((entry, i) => {
    if (!placedBoxes.has(placements[i].asset_id)) placedBoxes.set(placements[i].asset_id, entry.frameBox);
  });
  const placedLabels = measured ? on_screen_text.map((label, i) => {
    const size = measured.labels[i];
    return {label, size, ...placeLabel(label, size, placedBoxes.get(label.target) as FrameBox)};
  }) : [];
  const leaders = placedLabels.filter((placed) => placed.leader);
  const labels = (
    <>
      {leaders.length > 0 ? (
        <svg width={FRAME_SIZE.width} height={FRAME_SIZE.height} style={{position: 'absolute', left: 0, top: 0}}>
          {leaders.map(({leader}, i) => leader ? (
            <g key={i} stroke={text_color} fill={text_color} style={{filter: 'drop-shadow(0 1px 2px rgba(0,0,0,0.6))'}}>
              <line x1={leader.x1} y1={leader.y1} x2={leader.x2} y2={leader.y2} strokeWidth={3} strokeLinecap="round" />
              <circle cx={leader.x2} cy={leader.y2} r={5} />
            </g>
          ) : null)}
        </svg>
      ) : null}
      {placedLabels.map(({label, size, left, top}, i) => (
        <div key={i} style={{...labelStyle(label.style, label.min_px, text_color), position: 'absolute', left, top, width: size.w}}>
          {label.text}
        </div>
      ))}
    </>
  );
  const backdrop = background.backdrop;
  const Backdrop = backdrop ? ((load(backdrop.js)[backdrop.name]) as React.ComponentType<SceneKit.BackdropInput> | undefined) : undefined;
  if (backdrop && typeof Backdrop !== 'function') throw new Error(`component '${backdrop.name}' is not exported`);
  const probe = (
    <div style={{position: 'absolute', left: 0, top: 0, width: 0, height: 0, visibility: 'hidden'}}>
      {placements.map((pl, i) => {
        const Figure = figures[i];
        return (
          <div key={i} ref={(el) => { probes.current[i] = el; }} style={{position: 'absolute', left: 0, top: 0}}>
            <Figure x={MEASURE_ANCHOR} y={MEASURE_ANCHOR} size={MEASURE_SIZE} {...figureProps(pl)} />
          </div>
        );
      })}
      {on_screen_text.map((label, i) => (
        <div key={`label-${i}`} ref={(el) => { labelProbes.current[i] = el; }}
          style={{...labelStyle(label.style, label.min_px, text_color), position: 'absolute', left: 0, top: 0, width: 'max-content'}}>
          {label.text}
        </div>
      ))}
    </div>
  );
  return (
    <LookProvider look={kit.previewLook}>
      <AbsoluteFill style={{backgroundColor: background.color}}>
        {Backdrop && backdrop ? (
          <SceneKit.Scene duration={PREVIEW_FRAMES} backdrop={Backdrop} backdropProps={backdrop.props}>{drawn}</SceneKit.Scene>
        ) : drawn}
        {labels}
        {measured ? null : probe}
      </AbsoluteFill>
    </LookProvider>
  );
}

registerRoot(() => (
  <>
  <Composition id="frame" component={StoryboardFrame} width={FRAME_SIZE.width} height={FRAME_SIZE.height} fps={30}
    durationInFrames={PREVIEW_FRAMES} />
  <SampleCompositions />
  <Composition
    id="asset"
    component={Preview}
    width={PREVIEW_SIZE}
    height={PREVIEW_SIZE}
    fps={30}
    durationInFrames={PREVIEW_FRAMES}
    calculateMetadata={({props}) => {
      const {kind, views = [], states = []} = props as HostProps;
      if (kind === 'backdrop') return BACKDROP_PREVIEW;
      const cellCount = states.length > 1 ? states.length : views.length;
      if (cellCount > 1) {
        const {width, height} = sheetGrid(cellCount);
        return {width, height};
      }
      return {width: PREVIEW_SIZE, height: PREVIEW_SIZE};
    }}
  />
  </>
));
