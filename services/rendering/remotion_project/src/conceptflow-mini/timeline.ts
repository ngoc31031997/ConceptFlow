/**
 * conceptflow-mini/timeline — where every asset and every driven Part of a shot is at a moment of the shot.
 *
 * Pure functions of the tracks (motion-spec actions with their timeline params) and the asset's box in the
 * storyboard frame; the shot builder draws what they return. The parameter table, its ranges and the sign
 * conventions are those of `domain/shot_timeline.py` (the parameters are checked there before a shot is
 * built):
 *
 * - stage px, x to the right, y down; `by.dx` > 0 moves right, `by.dy` > 0 moves down;
 * - `to_degrees` > 0 turns clockwise on screen, 0 = as in the frame;
 * - `arc` > 0 bulges the path toward the top of the frame (to the right for a straight vertical path), by
 *   `|arc|` x the distance travelled at its middle;
 * - `deform` `squash_stretch` > 0 makes the shape taller and narrower (area kept), `skew_x` > 0 moves its top
 *   edge to the right of its bottom edge, `skew_y` > 0 lifts its right edge above its left edge.
 *
 * Every property of an asset or Part rests at its value in the frame. An action moves it from its value
 * when the action starts to the action's target over [start, end], eased, then holds it; a `deform` without
 * `hold` peaks halfway and comes back. Before a `fade_in` starts the target is at its `from_opacity`.
 * Actions on one property of one (asset, Part) never overlap in time (the checker refuses it).
 * See ADR-0063.
 */
import {Easing} from 'remotion';
import {deformLinear, REST_PART_POSE, type PartPose} from './skeleton';
import {cellCentre, FRAME_SIZE, POSITIONS, type FramePosition} from './stage';

export type ShotEasing = 'linear' | 'ease-in' | 'ease-out' | 'ease-in-out';
export type ActionType = 'translate' | 'scale' | 'rotate' | 'fade_in' | 'fade_out' | 'deform' | 'state_change';

/** One action of the shot with its timeline params, as the builder receives it. */
export interface ShotTrack {
  action_id: string;
  target_asset_id: string;
  /** `''` = the whole asset; else the `name` of one of its `<Part>`s. */
  part: string;
  type: ActionType;
  start_time_seconds: number;
  end_time_seconds: number;
  easing: ShotEasing;
  to_state: string;
  params: Record<string, unknown>;
}

export type Vec2 = [number, number];
/** A 2D affine map as CSS/SVG `matrix(a, b, c, d, e, f)`: x' = a·x + c·y + e, y' = b·x + d·y + f. */
export type Affine = [number, number, number, number, number, number];

/** Where an asset sits in the storyboard frame: centre and half sizes of its box, in stage px. */
export interface RestBox {
  cx: number;
  cy: number;
  halfW: number;
  halfH: number;
}

/** One drawn copy of an asset: its state and how opaque it is (two copies while a crossfade runs). */
export interface StateLayer {
  state: string | undefined;
  opacity: number;
}

/** An asset at one moment: the map from its frame position to where it is now, its opacity and its copies. */
export interface AssetPose {
  matrix: Affine;
  /** Where the centre of its frame box is now; labels follow it. */
  centre: Vec2;
  opacity: number;
  layers: StateLayer[];
}

/** Closed vocabulary of the edge just outside which `off_*` puts an asset. */
const OFF_POSITIONS = ['off_left', 'off_right', 'off_top', 'off_bottom'] as const;
type OffPosition = (typeof OFF_POSITIONS)[number];
const EASE: Record<ShotEasing, (p: number) => number> = {
  linear: (p) => p,
  'ease-in': Easing.in(Easing.cubic),
  'ease-out': Easing.out(Easing.cubic),
  'ease-in-out': Easing.inOut(Easing.cubic),
};

/** `a ∘ b`: apply `b`, then `a`. */
export function compose(a: Affine, b: Affine): Affine {
  return [
    a[0] * b[0] + a[2] * b[1], a[1] * b[0] + a[3] * b[1],
    a[0] * b[2] + a[2] * b[3], a[1] * b[2] + a[3] * b[3],
    a[0] * b[4] + a[2] * b[5] + a[4], a[1] * b[4] + a[3] * b[5] + a[5],
  ];
}

/** `m` applied to the point `p`. */
export function apply(m: Affine, p: Vec2): Vec2 {
  return [m[0] * p[0] + m[2] * p[1] + m[4], m[1] * p[0] + m[3] * p[1] + m[5]];
}

/**
 * Eased progress of `track` at `t`: `null` before it starts, then 0..1, 1 from its end on. A track that
 * starts and ends at the same moment (a `cut`) is done the moment it starts.
 */
export function progress(track: ShotTrack, t: number): number | null {
  const {start_time_seconds: start, end_time_seconds: end} = track;
  if (t < start) return null;
  if (t >= end) return 1;
  const ease = EASE[track.easing];
  if (!ease) throw new Error(`${track.action_id}: easing '${track.easing}' is not in the closed vocabulary`);
  return ease((t - start) / (end - start));
}

function num(track: ShotTrack, key: string, fallback?: number): number {
  const value = track.params[key];
  if (typeof value === 'number' && Number.isFinite(value)) return value;
  if (value === undefined && fallback !== undefined) return fallback;
  throw new Error(`${track.action_id} (${track.type}): params.${key} must be a number`);
}

function byStart(tracks: ShotTrack[]): ShotTrack[] {
  return [...tracks].sort((a, b) => a.start_time_seconds - b.start_time_seconds);
}

/**
 * Offset, perpendicular to the path from `from` to `to`, of the point at progress `p` of an arc: 0 at both
 * ends, `arc` x the distance at the middle, toward the top of the frame for `arc` > 0 (to the right when
 * the path is vertical).
 */
export function arcOffset(from: Vec2, to: Vec2, arc: number, p: number): Vec2 {
  const dx = to[0] - from[0];
  const dy = to[1] - from[1];
  const length = Math.hypot(dx, dy);
  if (arc === 0 || length < 1e-9) return [0, 0];
  let normal: Vec2 = [dy / length, -dx / length];
  if (Math.abs(dx) < 1e-9) normal = [1, 0];
  else if (normal[1] > 0) normal = [-normal[0], -normal[1]];
  const height = arc * length * 4 * p * (1 - p);
  return [normal[0] * height, normal[1] * height];
}

/** Target centre of a whole-asset `translate` that starts at `from`, for a box of half sizes `half`. */
export function translateTarget(track: ShotTrack, from: Vec2, half: Vec2): Vec2 {
  const position = track.params.to_position as string | undefined;
  if (position === undefined) {
    const by = track.params.by as {dx?: unknown; dy?: unknown} | undefined;
    if (!by || typeof by.dx !== 'number' || typeof by.dy !== 'number') {
      throw new Error(`${track.action_id} (translate): params need to_position or by {dx, dy}`);
    }
    return [from[0] + by.dx, from[1] + by.dy];
  }
  if ((OFF_POSITIONS as readonly string[]).includes(position)) {
    const off = position as OffPosition;
    if (off === 'off_left') return [-half[0], from[1]];
    if (off === 'off_right') return [FRAME_SIZE.width + half[0], from[1]];
    if (off === 'off_top') return [from[0], -half[1]];
    return [from[0], FRAME_SIZE.height + half[1]];
  }
  if (!(position in POSITIONS)) throw new Error(`${track.action_id} (translate): to_position '${position}' is not in the closed vocabulary`);
  return cellCentre(position as FramePosition, half[0], half[1]);
}

/** Point of the frame box an action turns or scales around. */
function originPoint(track: ShotTrack, rest: RestBox): Vec2 {
  const origin = (track.params.origin as string | undefined) ?? 'center';
  if (origin === 'center') return [rest.cx, rest.cy];
  if (origin === 'top') return [rest.cx, rest.cy - rest.halfH];
  if (origin === 'bottom') return [rest.cx, rest.cy + rest.halfH];
  throw new Error(`${track.action_id}: origin '${origin}' is not in the closed vocabulary`);
}

/** Value of a deform channel: vertical stretch and the two shears. */
export interface DeformValue {
  stretch: number;
  skewX: number;
  skewY: number;
}

const NO_DEFORM: DeformValue = {stretch: 0, skewX: 0, skewY: 0};
const DEFORM_KEY = {squash_stretch: 'stretch', skew_x: 'skewX', skew_y: 'skewY'} as const;

function deformTarget(track: ShotTrack, from: DeformValue): DeformValue {
  const mode = track.params.mode as keyof typeof DEFORM_KEY;
  const key = DEFORM_KEY[mode];
  if (!key) throw new Error(`${track.action_id} (deform): mode '${String(mode)}' is not in the closed vocabulary`);
  return {...from, [key]: num(track, 'amount')};
}

function mixDeform(a: DeformValue, b: DeformValue, k: number): DeformValue {
  return {
    stretch: a.stretch + (b.stretch - a.stretch) * k,
    skewX: a.skewX + (b.skewX - a.skewX) * k,
    skewY: a.skewY + (b.skewY - a.skewY) * k,
  };
}

/**
 * Value of a deform channel at `t`. With `hold` the shape eases into the target and stays; without it, it
 * reaches the target halfway through the action and eases back to where it started.
 */
export function deformAt(tracks: ShotTrack[], t: number): DeformValue {
  let value = NO_DEFORM;
  for (const track of byStart(tracks)) {
    const p = progress(track, t);
    if (p === null) break;
    const target = deformTarget(track, value);
    if (track.params.hold === true) value = mixDeform(value, target, p);
    else if (p < 1) value = mixDeform(value, target, Math.sin(Math.PI * p));
  }
  return value;
}

/** A scalar channel (scale, angle, opacity) at `t`, from `rest`; `target` gives an action's end value. */
function scalarAt(tracks: ShotTrack[], t: number, rest: number, target: (track: ShotTrack) => number,
  startAt?: (track: ShotTrack, current: number) => number): number {
  let value = rest;
  for (const track of byStart(tracks)) {
    const p = progress(track, t);
    if (p === null) break;
    const from = startAt ? startAt(track, value) : value;
    value = from + (target(track) - from) * p;
  }
  return value;
}

/** Opacity at `t`: 1 in the frame, or the `from_opacity` of the first opacity action when it is a fade in. */
export function opacityAt(tracks: ShotTrack[], t: number): number {
  const sorted = byStart(tracks);
  const rest = sorted.length > 0 && sorted[0].type === 'fade_in' ? num(sorted[0], 'from_opacity') : 1;
  return scalarAt(sorted, t, rest, (track) => num(track, 'to_opacity'),
    (track, current) => (track.type === 'fade_in' ? num(track, 'from_opacity') : current));
}

/** Scale factor at `t` (1 = size in the frame). */
export function scaleAt(tracks: ShotTrack[], t: number): number {
  return scalarAt(tracks, t, 1, (track) => num(track, 'to_scale'));
}

/** Angle in degrees at `t`, clockwise on screen (0 = as in the frame). */
export function angleAt(tracks: ShotTrack[], t: number): number {
  return scalarAt(tracks, t, 0, (track) => num(track, 'to_degrees'));
}

/**
 * A linear map around a point that can change from one action to the next. The map is L(p − o) + o + shift;
 * when an action starts with another origin, `shift` takes up (I − L)(o_old − o_new), so the shape does
 * not jump.
 */
function aroundOrigins(tracks: ShotTrack[], t: number, rest: RestBox, linearAt: (t: number) => Affine): Affine {
  let origin: Vec2 = [rest.cx, rest.cy];
  let shift: Vec2 = [0, 0];
  for (const track of byStart(tracks)) {
    if (t < track.start_time_seconds) break;
    const next = originPoint(track, rest);
    const linear = linearAt(track.start_time_seconds);
    const moved = apply(linear, [origin[0] - next[0], origin[1] - next[1]]);
    shift = [shift[0] + (origin[0] - next[0]) - moved[0], shift[1] + (origin[1] - next[1]) - moved[1]];
    origin = next;
  }
  const linear = linearAt(t);
  const at = apply(linear, origin);
  return [linear[0], linear[1], linear[2], linear[3], origin[0] - at[0] + shift[0], origin[1] - at[1] + shift[1]];
}

function rotation(degrees: number): Affine {
  const a = (degrees * Math.PI) / 180;
  return [Math.cos(a), Math.sin(a), -Math.sin(a), Math.cos(a), 0, 0];
}

/** Tracks of one property of one target, sorted by start. */
function ofTypes(tracks: ShotTrack[], types: ActionType[]): ShotTrack[] {
  return byStart(tracks.filter((track) => types.includes(track.type)));
}

/** Centre of the asset's frame box at `t`, before turning, scaling and deforming around their origins. */
export function centreAt(tracks: ShotTrack[], t: number, rest: RestBox, scaleTracks: ShotTrack[]): Vec2 {
  let centre: Vec2 = [rest.cx, rest.cy];
  for (const track of ofTypes(tracks, ['translate'])) {
    const p = progress(track, t);
    if (p === null) break;
    const s = Math.abs(scaleAt(scaleTracks, track.end_time_seconds));
    const to = translateTarget(track, centre, [rest.halfW * s, rest.halfH * s]);
    const bend = arcOffset(centre, to, num(track, 'arc', 0), p);
    centre = [centre[0] + (to[0] - centre[0]) * p + bend[0], centre[1] + (to[1] - centre[1]) * p + bend[1]];
  }
  return centre;
}

/** States the asset is drawn in at `t`: one copy, or two while a `crossfade` runs. */
export function stateLayersAt(tracks: ShotTrack[], t: number, restState: string | undefined): StateLayer[] {
  let state = restState;
  for (const track of ofTypes(tracks, ['state_change'])) {
    const p = progress(track, t);
    if (p === null) break;
    const transition = track.params.transition;
    if (transition !== 'cut' && transition !== 'crossfade') {
      throw new Error(`${track.action_id} (state_change): transition '${String(transition)}' is not cut or crossfade`);
    }
    if (transition === 'crossfade' && p < 1) {
      return [{state, opacity: 1 - p}, {state: track.to_state, opacity: p}];
    }
    state = track.to_state;
  }
  return [{state, opacity: 1}];
}

/**
 * The whole asset at `t`: `tracks` are the asset's own tracks (no Part), `rest` its box in the frame. The
 * map deforms, then scales, then turns (each around its action's origin on the frame box), then moves.
 */
export function assetPoseAt(tracks: ShotTrack[], t: number, rest: RestBox, restState: string | undefined): AssetPose {
  const own = tracks.filter((track) => track.part === '');
  const scales = ofTypes(own, ['scale']);
  const turns = ofTypes(own, ['rotate']);
  const deforms = ofTypes(own, ['deform']);
  const deformMap = aroundOrigins(deforms, t, rest, (at) => {
    const value = deformAt(deforms, at);
    const [a, b, c, d] = deformLinear(value.stretch, value.skewX, value.skewY);
    return [a, b, c, d, 0, 0];
  });
  const scaleMap = aroundOrigins(scales, t, rest, (at) => {
    const s = scaleAt(scales, at);
    return [s, 0, 0, s, 0, 0];
  });
  const turnMap = aroundOrigins(turns, t, rest, (at) => rotation(angleAt(turns, at)));
  const shaped = compose(turnMap, compose(scaleMap, deformMap));
  const centre = centreAt(own, t, rest, scales);
  const moved = compose([1, 0, 0, 1, centre[0] - rest.cx, centre[1] - rest.cy], shaped);
  return {
    matrix: moved,
    centre: apply(moved, [rest.cx, rest.cy]),
    opacity: opacityAt(ofTypes(own, ['fade_in', 'fade_out']), t),
    layers: stateLayersAt(own, t, restState),
  };
}

/**
 * An asset attached to another at `t` as seen on the stage: `own` is its pose from its own tracks inside the
 * target, `target` the pose of the asset it hangs on. The builder draws it inside the target's pose, so its
 * map is the target's after its own, its opacity the product of both; it does not follow the motion of the
 * target's Parts.
 */
export function attachedPose(target: AssetPose, own: AssetPose): AssetPose {
  return {
    matrix: compose(target.matrix, own.matrix),
    centre: apply(target.matrix, own.centre),
    opacity: target.opacity * own.opacity,
    layers: own.layers,
  };
}

/** One driven Part at `t`: `tracks` are the tracks of that Part only. */
export function partPoseAt(tracks: ShotTrack[], t: number): PartPose {
  let shift: Vec2 = [0, 0];
  for (const track of ofTypes(tracks, ['translate'])) {
    const p = progress(track, t);
    if (p === null) break;
    const by = track.params.by as {dx?: unknown; dy?: unknown} | undefined;
    if (!by || typeof by.dx !== 'number' || typeof by.dy !== 'number') {
      throw new Error(`${track.action_id} (translate of a part): params need by {dx, dy}`);
    }
    const from = shift;
    shift = [from[0] + by.dx * p, from[1] + by.dy * p];
  }
  const deform = deformAt(ofTypes(tracks, ['deform']), t);
  return {
    ...REST_PART_POSE,
    dx: shift[0],
    dy: shift[1],
    rotate: angleAt(ofTypes(tracks, ['rotate']), t),
    scale: scaleAt(ofTypes(tracks, ['scale']), t),
    opacity: opacityAt(ofTypes(tracks, ['fade_in', 'fade_out']), t),
    stretch: deform.stretch,
    skewX: deform.skewX,
    skewY: deform.skewY,
  };
}

/** `matrix(...)` CSS of an affine map. */
export function cssMatrix(m: Affine): string {
  return `matrix(${m.join(', ')})`;
}
