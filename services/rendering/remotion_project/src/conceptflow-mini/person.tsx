/**
 * conceptflow-mini/person — the kit's person: one rigged figure drawn from
 * the front, three-quarter and side, with ages, hair styles, glasses and
 * plain clothes (shirt, coat, dress).
 *
 * The figure's numbers (joints per view, bone lengths, radii, body outlines)
 * live in `person-body.json`, in body units: hips at (0, 0), y down, +x to the
 * right of the screen, which is also where the face looks in the
 * three-quarter and side views. `toBox` maps them once into the 260 x 420
 * box every `Person` is drawn in, so `Rig`, `Bone`, `HeldAt`, `reach` and the
 * bust framing work on box coordinates like every other kit figure.
 * Light, shadow and rim come from `<Shape material>`; nothing is hand-shaded.
 * Other clothes are drawn by the caller as `<Wear>` pieces attached to slots
 * (head, torso, forearm…): each piece rides the bone of its slot, so it
 * follows every pose and view. See ADR-0082.
 */
import React from 'react';
import {useCurrentFrame, useVideoConfig} from 'remotion';
import {FigureFrameProvider, GroundShadow, Shape, useFigureFrame} from './material';
import {
  Bone,
  Brows,
  Eyes,
  HUMANOID_VIEW_POSES,
  Mouth,
  Rig,
  isBlinking,
  rotateAbout,
  solveRig,
  type CycleSpec,
  type FaceSide,
  type LimbJoints,
  type Mood,
  type P2,
  type RigAction,
  type RigFrame,
  type RigMotion,
} from './skeleton';
import {currentKit} from './kits';
import {
  HAIR_STYLES,
  PERSON_AGES,
  PERSON_FRAMINGS,
  PERSON_LIMB_SLOTS,
  PERSON_OUTFITS,
  PERSON_POSES,
  PERSON_SIDES,
  PERSON_SLOTS,
  PERSON_VIEWS,
  WEAR_LAYERS,
} from './vocabulary';
import {Figure, HeldAt, figurePoint, phaseOf, shadeOf, useSvgId, type FigureProps} from './illustration';
import bodyTable from './person-body.json';

// --- resting face --------------------------------------------------------------

/** A light smile of `width` centred on `at`: the corners sit at `at`, the middle dips by a fifth of the width. */
function restingSmile(at: P2, width: number): string {
  return `M${at[0] - width / 2} ${at[1]} Q${at[0]} ${at[1] + width * 0.44} ${at[0] + width / 2} ${at[1]}`;
}

/** A gently arched brow of half-width `size` centred on `at`; the end toward the nose sits a little higher than the outer end. */
function restingBrow(at: P2, size: number, side: FaceSide): string {
  const dir = side === 'L' ? 1 : -1;
  const outer = at[0] - dir * size;
  const inner = at[0] + dir * size;
  return `M${outer} ${at[1] + size * 0.15} Q${at[0]} ${at[1] - size * 0.85} ${inner} ${at[1] - size * 0.1}`;
}

// --- body numbers -------------------------------------------------------------

export type PersonView = (typeof PERSON_VIEWS)[number];
export type PersonAge = (typeof PERSON_AGES)[number];
export type PersonPose = (typeof PERSON_POSES)[number];

/** Joints of the figure at rest, in body units. */
export type PersonJoint = 'neck' | 'head' | 'shoulderL' | 'shoulderR' | 'hipL' | 'hipR' | 'root' | 'waist';

/** Upper and lower bone of a limb, in the prototype's absolute degrees: 0 points down, +90 to the screen's right. */
export type LimbAngles = [number, number];

/** What `person-body.json` holds for one view. */
export interface PersonBodyView {
  joints: Record<PersonJoint, P2>;
  rest: Record<'armL' | 'armR' | 'legL' | 'legR', LimbAngles>;
  /** Which side of the forearm (+1 / -1 across it) the thumb is on. */
  thumb: Record<FaceSide, 1 | -1>;
  torso: P2[];
  pants: P2[];
  collar: P2[];
  /** The `R` arm and leg are the far ones, drawn behind the body and darker. */
  farBehind: boolean;
}

/** Scale factors of an age, applied to the adult numbers. */
export interface PersonAgeScale {
  /** Torso, pants and collar, vertically around the waist. */
  torso: number;
  /** Length and radius of arms and legs. */
  limbs: number;
  /** Hands and shoes. */
  ends: number;
  head: number;
}

/** The figure's numbers, shared with the rendering service's drawing checks and prompts. */
export interface PersonBody {
  units: 'body';
  box: [number, number];
  bustBox: [number, number];
  /** Box y of the floor the soles stand on. */
  floor: number;
  /** Box y of the top of an adult's hair. */
  boxTop: number;
  /** Body y of an adult's soles (front view) and of the top of the hair: they set the body-to-box scale. */
  sole: number;
  top: number;
  lengths: {upperArm: number; foreArm: number; thigh: number; shin: number};
  radii: {upperArm: [number, number]; foreArm: [number, number]; thigh: [number, number]; shin: [number, number]};
  hand: {rx: number; ry: number; reach: number; thumb: {rx: number; ry: number; reach: number; side: number; turn: number}; cuff: {from: number; to: number; r: number}};
  shoe: {
    front: {rx: number; ry: number; reach: number; outward: number};
    profile: {rx: number; ry: number; reach: number; toe: number; sole: {reach: number; half: number; r: number}};
  };
  head: {rx: number; ry: number};
  neck: {r: number; length: number};
  ages: Record<PersonAge, PersonAgeScale>;
  views: Record<PersonView, PersonBodyView>;
}

export const PERSON_BODY = bodyTable as unknown as PersonBody;

/** Box units per body unit: an adult's soles on the floor and the top of the hair at `boxTop`. */
export const PERSON_SCALE = (PERSON_BODY.floor - PERSON_BODY.boxTop) / (PERSON_BODY.sole - PERSON_BODY.top);

/** Height of a hairline above the head centre, in head units: the top of every hair style but a bun. */
const CROWN = 60;
/** Room left above the crown by the bust framing, in box units. */
const BUST_HEADROOM = 24;

// --- geometry helpers -------------------------------------------------------------

const round = (n: number) => Math.round(n * 100) / 100;
const rad = (a: number) => (a * Math.PI) / 180;
/** Unit vector of a prototype angle: 0 points down, +90 to the screen's right. */
export const limbDirection = (a: number): P2 => [Math.sin(rad(a)), Math.cos(rad(a))];
const along = (p: P2, v: P2, k = 1): P2 => [p[0] + v[0] * k, p[1] + v[1] * k];
const across = (v: P2): P2 => [-v[1], v[0]];
const degreesOf = (v: P2) => (Math.atan2(v[1], v[0]) * 180) / Math.PI;

/** Closed catmull-rom path through `points`; `tension` 1 is the plain spline, lower is tighter. */
export function smoothPath(points: P2[], tension = 1): string {
  const n = points.length;
  if (n < 3) throw new Error(`smoothPath cần ít nhất 3 điểm, nhận ${n}`);
  let d = `M${round(points[0][0])},${round(points[0][1])}`;
  for (let i = 0; i < n; i += 1) {
    const p0 = points[(i - 1 + n) % n];
    const p1 = points[i];
    const p2 = points[(i + 1) % n];
    const p3 = points[(i + 2) % n];
    const c1: P2 = [p1[0] + ((p2[0] - p0[0]) / 6) * tension, p1[1] + ((p2[1] - p0[1]) / 6) * tension];
    const c2: P2 = [p2[0] - ((p3[0] - p1[0]) / 6) * tension, p2[1] - ((p3[1] - p1[1]) / 6) * tension];
    d += `C${round(c1[0])},${round(c1[1])} ${round(c2[0])},${round(c2[1])} ${round(p2[0])},${round(p2[1])}`;
  }
  return d + 'Z';
}

/** A capsule from `a` to `b` whose radius goes from `r1` to `r2`: a limb that tapers. */
export function taperPath(a: P2, b: P2, r1: number, r2: number): string {
  const len = Math.hypot(b[0] - a[0], b[1] - a[1]) || 1;
  const n = across([(b[0] - a[0]) / len, (b[1] - a[1]) / len]);
  const a1 = along(a, n, r1);
  const b1 = along(b, n, r2);
  const b2 = along(b, n, -r2);
  const a2 = along(a, n, -r1);
  const pt = (p: P2) => `${round(p[0])},${round(p[1])}`;
  return `M${pt(a1)}L${pt(b1)}A${round(r2)},${round(r2)} 0 0 0 ${pt(b2)}L${pt(a2)}A${round(r1)},${round(r1)} 0 0 0 ${pt(a1)}Z`;
}

/** `points` pushed away from `centre` by the factor `k` (above 1 puffs a shape out, below 1 pulls it in). */
export function puffPoints(points: P2[], k: number, centre: P2): P2[] {
  return points.map((p) => [centre[0] + (p[0] - centre[0]) * k, centre[1] + (p[1] - centre[1]) * k]);
}

/** An ellipse centred on `c`, turned by `turn` degrees (clockwise on screen). */
export function ellipsePath(c: P2, rx: number, ry: number, turn = 0): string {
  const u: P2 = [Math.cos(rad(turn)) * rx, Math.sin(rad(turn)) * rx];
  const s = `${round(c[0] + u[0])},${round(c[1] + u[1])}`;
  const e = `${round(c[0] - u[0])},${round(c[1] - u[1])}`;
  const arc = `A${round(rx)},${round(ry)} ${round(turn)} 1 0`;
  return `M${s}${arc} ${e}${arc} ${s}Z`;
}

/** An egg-shaped head outline of `rx` x `ry` around `c`: the jaw narrows toward the chin. */
function eggHead(c: P2, rx: number, ry: number): P2[] {
  const points: P2[] = [];
  const n = 20;
  for (let i = 0; i < n; i += 1) {
    const t = (i / n) * Math.PI * 2;
    const x = Math.sin(t);
    const y = -Math.cos(t);
    const jaw = y > 0 ? 1 - 0.16 * y : 1;
    points.push([c[0] + rx * x * jaw, c[1] + ry * y]);
  }
  return points;
}

// --- the figure in box units ------------------------------------------------------------

/** A limb at rest, in body units: its three joints and the direction of its lower bone. */
interface RestLimb {
  top: P2;
  mid: P2;
  tip: P2;
  upperDir: P2;
  lowerDir: P2;
}

/** The figure of one view and age at rest, in body units, and the map into the box. */
export interface PersonFrame {
  view: PersonView;
  age: PersonAge;
  scale: PersonAgeScale;
  joints: Record<PersonJoint, P2>;
  torso: P2[];
  pants: P2[];
  collar: P2[];
  arms: Record<FaceSide, RestLimb>;
  legs: Record<FaceSide, RestLimb>;
  /** Body y of the lowest point of the shoes. */
  sole: number;
  /** Body y of the top of the hair. */
  crown: number;
  /** Body y of a point of the torso region after the age's vertical scale. */
  torsoY: (y: number) => number;
  /** Body units to box units. */
  toBox: (p: P2) => P2;
}

/** Lowest y of an ellipse of `rx` x `ry` around `c` turned by `turn` degrees. */
function ellipseBottom(c: P2, rx: number, ry: number, turn: number): number {
  const t = rad(turn);
  return c[1] + Math.hypot(rx * Math.sin(t), ry * Math.cos(t));
}

/** A shoe at rest, in body units: its ellipse, and for a profile view the direction the toe points. */
interface ShoeShape {
  c: P2;
  rx: number;
  ry: number;
  turn: number;
  toe?: P2;
}

/** Where a shoe sits on a leg at rest. */
function shoeAt(view: PersonView, leg: RestLimb, side: FaceSide, ends: number): ShoeShape {
  const d = leg.lowerDir;
  if (view === 'front') {
    const s = PERSON_BODY.shoe.front;
    const outward = side === 'L' ? -1 : 1;
    return {c: along(along(leg.tip, d, s.reach * ends), [outward, 0], s.outward * ends), rx: s.rx * ends, ry: s.ry * ends, turn: degreesOf(d) - 90};
  }
  const s = PERSON_BODY.shoe.profile;
  const toe: P2 = [d[1], -d[0]];
  return {c: along(along(leg.tip, d, s.reach * ends), toe, s.toe), rx: s.rx * ends, ry: s.ry * ends, turn: degreesOf(toe), toe};
}

/** The figure of `view` and `age` at rest, measured and mapped into the box. */
export function personFrame(view: PersonView, age: PersonAge): PersonFrame {
  const body = PERSON_BODY.views[view];
  if (!body) throw new Error(`Person không có góc "${String(view)}" (có: ${PERSON_VIEWS.join(', ')})`);
  const scale = PERSON_BODY.ages[age];
  if (!scale) throw new Error(`Person không có tuổi "${String(age)}" (có: ${PERSON_AGES.join(', ')})`);
  const waist = body.joints.waist[1];
  const torsoY = (y: number) => waist + (y - waist) * scale.torso;
  const lift = (p: P2): P2 => [p[0], torsoY(p[1])];
  const joints = {} as Record<PersonJoint, P2>;
  for (const name of Object.keys(body.joints) as PersonJoint[]) joints[name] = lift(body.joints[name]);
  const neck = joints.neck;
  joints.head = [neck[0] + (body.joints.head[0] - body.joints.neck[0]) * scale.head, neck[1] + (body.joints.head[1] - body.joints.neck[1]) * scale.head];

  const L = PERSON_BODY.lengths;
  const limb = (top: P2, angles: LimbAngles, upper: number, lower: number): RestLimb => {
    const upperDir = limbDirection(angles[0]);
    const lowerDir = limbDirection(angles[1]);
    const mid = along(top, upperDir, upper * scale.limbs);
    return {top, mid, tip: along(mid, lowerDir, lower * scale.limbs), upperDir, lowerDir};
  };
  const arms = {
    L: limb(joints.shoulderL, body.rest.armL, L.upperArm, L.foreArm),
    R: limb(joints.shoulderR, body.rest.armR, L.upperArm, L.foreArm),
  };
  const legs = {
    L: limb(joints.hipL, body.rest.legL, L.thigh, L.shin),
    R: limb(joints.hipR, body.rest.legR, L.thigh, L.shin),
  };
  const sole = Math.max(
    ...(['L', 'R'] as FaceSide[]).map((side) => {
      const s = shoeAt(view, legs[side], side, scale.ends);
      return ellipseBottom(s.c, s.rx, s.ry, s.turn);
    }),
  );
  const crown = joints.head[1] - CROWN * scale.head;
  const k = PERSON_SCALE;
  const cx = PERSON_BODY.box[0] / 2;
  const floor = PERSON_BODY.floor;
  return {
    view,
    age,
    scale,
    joints,
    torso: body.torso.map(lift),
    pants: body.pants.map(lift),
    collar: body.collar.map(lift),
    arms,
    legs,
    sole,
    crown,
    torsoY,
    toBox: (p: P2): P2 => [cx + k * p[0], floor - k * (sole - p[1])],
  };
}

// --- the figure posed ----------------------------------------------------------------------

/** How far `stretch` 1 narrows the figure across its body and lengthens it along it. */
const STRETCH = {across: 0.28, along: 0.38};

/** What of the rig's frame places the figure: bone angles, drop, lift, landing squash, foreshortened thighs. */
export type PersonRigFrame = Pick<RigFrame, 'angles' | 'lower' | 'lift' | 'squash' | 'foreshorten'>;

/** How a posed figure is placed in its box, on top of the bone angles. */
export interface PersonPlacement {
  /** 0..1: how far the figure is stretched along its body. */
  stretch: number;
  /** The stretch is anchored at the soles (on the ground) or at the middle of the body (adrift). */
  ground: boolean;
}

/** `stretch` checked and kept within 0..1; not a number is an error. */
export function stretchAmount(stretch: number): number {
  if (typeof stretch !== 'number' || Number.isNaN(stretch)) throw new Error(`stretch của Person phải là số 0..1, nhận ${String(stretch)}`);
  return Math.max(0, Math.min(1, stretch));
}

/**
 * The stretch of a figure, in box units: scale factors and the point that stays put. On the ground it is
 * the soles (in the figure's own frame, before the rig drops it by `lower`); adrift it is the middle of
 * the body. It applies inside the hips bone, so a tilted figure stretches along its own body.
 */
export function stretchOf(g: PersonFrame, rig: Pick<RigFrame, 'lower'>, placement: PersonPlacement): {sx: number; sy: number; anchor: P2} {
  const t = stretchAmount(placement.stretch);
  const anchor: P2 = placement.ground ? [PERSON_BODY.box[0] / 2, PERSON_BODY.floor - rig.lower * PERSON_BODY.box[1] * g.scale.limbs] : g.toBox(g.joints.root);
  return {sx: 1 - STRETCH.across * t, sy: 1 + STRETCH.along * t, anchor};
}

/**
 * How far the figure is lifted back after the rig's drop: a pose's `lower` is measured on an adult's
 * legs, and shorter legs (a child) fold up less, so they drop by their own share of it.
 */
export function shortLegsLift(g: PersonFrame, rig: Pick<RigFrame, 'lower'>): number {
  return rig.lower * PERSON_BODY.box[1] * (1 - g.scale.limbs);
}

/** A leg of `g` at rest with its thigh shortened by `foreshorten` (a thigh pointing at the viewer). */
function foreshortenedLeg(g: PersonFrame, side: FaceSide, foreshorten: number): RestLimb {
  const l = g.legs[side];
  if (foreshorten <= 0) return l;
  const back = -PERSON_BODY.lengths.thigh * g.scale.limbs * Math.min(1, foreshorten);
  return {...l, mid: along(l.mid, l.upperDir, back), tip: along(l.tip, l.upperDir, back)};
}

/** Where the main points of a posed figure are, in box units, after every bone, the stretch and the rig's drop. */
export interface PersonPosed {
  head: P2;
  hips: Record<FaceSide, P2>;
  elbow: Record<FaceSide, P2>;
  wrist: Record<FaceSide, P2>;
  hand: Record<FaceSide, P2>;
  knee: Record<FaceSide, P2>;
  ankle: Record<FaceSide, P2>;
  /** Lowest y of each shoe. */
  soleY: Record<FaceSide, number>;
  /** A point of the figure's frame in the box, from the given bones outward (`spine`, `hips` and the rest). */
  place: (p: P2, bones: string[]) => P2;
  /** The reverse of `place` through `spine`: a box point in the frame the arms are drawn in at rest. */
  unplaceArm: (p: P2) => P2;
}

/**
 * The points of figure `g` posed by `rig` and placed by `placement`, through the same chain the drawing
 * goes through: lower bone, upper bone, `spine`, stretch, `hips`, then the rig's landing squash and drop.
 */
export function posePerson(g: PersonFrame, rig: PersonRigFrame, placement: PersonPlacement): PersonPosed {
  const B = g.toBox;
  const a = rig.angles;
  const h = PERSON_BODY.box[1];
  const {sx, sy, anchor} = stretchOf(g, rig, placement);
  const shortLegs = shortLegsLift(g, rig);
  const pivots: Record<string, P2> = {spine: B(g.joints.waist), head: B(g.joints.neck)};
  for (const side of ['L', 'R'] as FaceSide[]) {
    const leg = foreshortenedLeg(g, side, rig.foreshorten);
    pivots[`arm${side}`] = B(g.arms[side].top);
    pivots[`foreArm${side}`] = B(g.arms[side].mid);
    pivots[`thigh${side}`] = B(leg.top);
    pivots[`shin${side}`] = B(leg.mid);
  }
  const outer = (q: P2): P2 => {
    const stretched: P2 = [anchor[0] + (q[0] - anchor[0]) * sx, anchor[1] + (q[1] - anchor[1]) * sy];
    const turned = rotateAbout(stretched, B(g.joints.root), a.hips ?? 0);
    return [turned[0], h + (turned[1] - shortLegs - h) * rig.squash + (rig.lower - rig.lift) * h];
  };
  const place = (p: P2, bones: string[]): P2 => {
    let q = p;
    for (const bone of bones) q = rotateAbout(q, pivots[bone], a[bone] ?? 0);
    return outer(q);
  };
  const unplaceArm = (p: P2): P2 => {
    const dropped: P2 = [p[0], h + (p[1] - (rig.lower - rig.lift) * h - h) / rig.squash + shortLegs];
    const unturned = rotateAbout(dropped, B(g.joints.root), -(a.hips ?? 0));
    const unstretched: P2 = [anchor[0] + (unturned[0] - anchor[0]) / sx, anchor[1] + (unturned[1] - anchor[1]) / sy];
    return rotateAbout(unstretched, pivots.spine, -(a.spine ?? 0));
  };
  const each = <T,>(fn: (side: FaceSide) => T): Record<FaceSide, T> => ({L: fn('L'), R: fn('R')});
  const armChain = (side: FaceSide, lower: boolean) => [...(lower ? [`foreArm${side}`] : []), `arm${side}`, 'spine'];
  const legChain = (side: FaceSide, lower: boolean) => [...(lower ? [`shin${side}`] : []), `thigh${side}`];
  const ends = g.scale.ends;
  return {
    head: place(B(g.joints.head), ['head', 'spine']),
    hips: each((side) => place(B(g.legs[side].top), [])),
    elbow: each((side) => place(B(g.arms[side].mid), armChain(side, false))),
    wrist: each((side) => place(B(g.arms[side].tip), armChain(side, true))),
    hand: each((side) => place(B(along(g.arms[side].tip, g.arms[side].lowerDir, PERSON_BODY.hand.reach * ends)), armChain(side, true))),
    knee: each((side) => place(B(foreshortenedLeg(g, side, rig.foreshorten).mid), legChain(side, false))),
    ankle: each((side) => place(B(foreshortenedLeg(g, side, rig.foreshorten).tip), legChain(side, true))),
    soleY: each((side) => {
      const leg = foreshortenedLeg(g, side, rig.foreshorten);
      const shoe = shoeAt(g.view, leg, side, ends);
      const turn = shoe.turn + (a[`thigh${side}`] ?? 0) + (a[`shin${side}`] ?? 0) + (a.hips ?? 0);
      const c = place(B(shoe.c), legChain(side, true));
      // The ellipse's lowest point, then the vertical stretch and squash of the figure around it.
      const k = PERSON_SCALE;
      return c[1] + (ellipseBottom([0, 0], shoe.rx * k, shoe.ry * k, turn) * sy) * rig.squash;
    }),
    place,
    unplaceArm,
  };
}

/** Rest joints of one arm of `g` in box units, for reaching with it. */
export function armJoints(g: PersonFrame, side: FaceSide): LimbJoints {
  const arm = g.arms[side];
  return {root: g.toBox(arm.top), mid: g.toBox(arm.mid), tip: g.toBox(arm.tip)};
}

// --- hair -----------------------------------------------------------------------------------

type HairStyle = (typeof HAIR_STYLES)[number];

/** Hair outlines per view and style, in head units around the head centre (face looking right). */
interface HairDrawing {
  /** Drawn behind the head (and the body, in front view). */
  back: P2[][];
  /** Drawn over the face. */
  front: P2[][];
  /** Round pieces (a bun) behind the head: centre and radius. */
  buns?: {c: P2; r: number}[];
}

const SHORT_FRONT: Record<PersonView, P2[]> = {
  front: [[-43, 0], [-45, -22], [-36, -44], [-14, -55], [10, -55], [32, -46], [44, -26], [44, -4], [38, -16], [30, -26], [14, -28], [0, -24], [-14, -30], [-28, -24], [-36, -12]],
  three_quarter: [[-40, 4], [-44, -24], [-30, -46], [-6, -56], [20, -54], [38, -42], [44, -22], [42, -6], [34, -18], [22, -26], [8, -24], [-6, -28], [-20, -22], [-28, -6], [-32, 8]],
  side: [[-42, 26], [-48, -6], [-42, -36], [-18, -54], [10, -56], [32, -46], [40, -28], [38, -16], [26, -24], [10, -24], [-4, -18], [-12, -4], [-20, 14], [-28, 30]],
};

const SHORT_BACK: Record<PersonView, P2[][]> = {
  front: [[[-46, 6], [-48, -24], [-36, -48], [0, -60], [36, -48], [48, -24], [46, 6], [30, -10], [-30, -10]]],
  three_quarter: [[[-44, 14], [-48, -20], [-38, -46], [-8, -60], [24, -54], [42, -34], [44, -10], [20, -20], [-20, -8], [-34, 20]]],
  side: [],
};

const HAIR: Record<HairStyle, Record<PersonView, HairDrawing>> = {
  short: {
    front: {back: SHORT_BACK.front, front: [SHORT_FRONT.front]},
    three_quarter: {back: SHORT_BACK.three_quarter, front: [SHORT_FRONT.three_quarter]},
    side: {back: [], front: [SHORT_FRONT.side]},
  },
  long: {
    front: {
      back: [[[-48, 6], [-52, -26], [-38, -50], [0, -62], [38, -50], [52, -26], [52, 24], [56, 66], [44, 80], [24, 62], [-24, 62], [-44, 80], [-56, 66], [-52, 24]]],
      front: [[[-44, 14], [-46, -22], [-36, -46], [-12, -56], [12, -56], [34, -46], [46, -24], [46, 16], [40, 6], [36, -14], [24, -28], [6, -30], [-10, -26], [-26, -18], [-36, -2], [-40, 12]]],
    },
    three_quarter: {
      back: [[[-46, 14], [-50, -20], [-40, -48], [-8, -62], [26, -56], [44, -34], [46, -6], [40, 26], [24, 54], [-6, 70], [-34, 76], [-52, 60], [-52, 30]]],
      front: [[[-42, 28], [-46, -22], [-30, -46], [-6, -56], [20, -54], [38, -42], [45, -22], [44, 8], [38, 16], [36, -6], [30, -20], [18, -26], [2, -26], [-12, -26], [-22, -16], [-30, 0], [-34, 20]]],
    },
    side: {
      back: [[[-30, -30], [-46, -14], [-54, 20], [-52, 56], [-42, 78], [-22, 76], [-16, 48], [-18, 16]]],
      front: [SHORT_FRONT.side],
    },
  },
  bun: {
    front: {
      back: SHORT_BACK.front,
      front: [[[-43, 2], [-45, -22], [-34, -46], [-12, -56], [12, -56], [34, -46], [45, -22], [43, 2], [36, -14], [22, -26], [0, -29], [-22, -26], [-36, -14]]],
      buns: [{c: [0, -62], r: 18}],
    },
    three_quarter: {
      back: SHORT_BACK.three_quarter,
      front: [SHORT_FRONT.three_quarter],
      buns: [{c: [-30, -50], r: 17}],
    },
    side: {back: [], front: [SHORT_FRONT.side], buns: [{c: [-46, -30], r: 17}]},
  },
  bald: {
    front: {
      back: [],
      front: [
        [[-44, 8], [-47, -8], [-43, -24], [-36, -16], [-37, 2]],
        [[44, 8], [47, -8], [43, -24], [36, -16], [37, 2]],
      ],
    },
    three_quarter: {
      back: [],
      front: [
        [[-36, -4], [-44, -14], [-42, -28], [-34, -24], [-28, -10]],
        [[40, 4], [44, -10], [42, -22], [38, -12]],
      ],
    },
    side: {
      back: [],
      front: [[[-16, -8], [-30, -18], [-44, -8], [-42, 14], [-28, 18], [-20, 6]]],
    },
  },
};

// --- clothes ----------------------------------------------------------------------------------

/** Colour of a coat; the shirt colour shows at its opening. */
const COAT = '#F3F6FB';

/** Shirt showing at the opening of a coat, in body units per view. */
const COAT_OPENING: Record<PersonView, P2[]> = {
  front: [[-15, -160], [15, -160], [7, -112], [0, -104], [-7, -112]],
  three_quarter: [[-6, -160], [22, -158], [17, -114], [12, -106], [7, -114]],
  side: [[4, -160], [20, -158], [22, -120], [18, -113], [14, -122]],
};
/** Where the two fronts of a coat meet, from the bottom of the opening to the hem of the torso. */
const COAT_SEAM: Record<PersonView, [P2, P2]> = {
  front: [[0, -104], [0, -32]],
  three_quarter: [[12, -106], [10, -32]],
  side: [[18, -113], [20, -32]],
};
/** The part of a coat below the waist, open at the front, in body units per view; it covers the top of the pants. */
const COAT_TAIL: Record<PersonView, P2[]> = {
  front: [[-42, -48], [42, -48], [45, -10], [48, 34], [8, 38], [0, 12], [-8, 38], [-48, 34], [-45, -10]],
  three_quarter: [[-37, -48], [36, -48], [39, -10], [42, 34], [16, 38], [10, 14], [4, 38], [-40, 34], [-39, -10]],
  side: [[-28, -48], [24, -48], [26, -10], [30, 34], [-30, 36], [-30, -10]],
};
/** The skirt of a dress, waist to below the knees, flaring toward the hem, in body units per view. */
const SKIRT: Record<PersonView, P2[]> = {
  front: [[-38, -48], [0, -50], [38, -48], [44, -10], [52, 40], [60, 88], [30, 96], [0, 98], [-30, 96], [-60, 88], [-52, 40], [-44, -10]],
  three_quarter: [[-34, -48], [2, -50], [34, -48], [40, -10], [48, 40], [56, 88], [28, 96], [0, 98], [-28, 96], [-56, 88], [-48, 40], [-40, -10]],
  side: [[-26, -48], [0, -50], [22, -46], [27, -10], [36, 40], [46, 88], [20, 95], [-6, 97], [-30, 94], [-44, 86], [-36, 40], [-29, -10]],
};

// --- face ---------------------------------------------------------------------------------------

/** Natural blush on the cheeks. */
const BLUSH = '#F08A73';
const BLUSH_OPACITY = 0.45;

/** Side face outline, in head units around the head centre: nose and chin to the right. */
const SIDE_FACE: P2[] = [
  [0, -47], [24, -41], [37, -22], [40, -6], [47, 7], [41, 14], [41, 20], [38, 25], [37, 33], [27, 42], [8, 45], [-14, 40], [-33, 24], [-40, 0], [-36, -26], [-20, -42],
];

/** One eye or brow, in head units around the head centre; `size` is in head units too. */
interface FaceMark {
  at: P2;
  size: number;
  side: FaceSide;
}

/** Where the features of a face are in each view, in head units around the head centre. */
interface FaceLayout {
  eyes: FaceMark[];
  brows: FaceMark[];
  mouth: {at: P2; width: number};
  /** Nose and ear lines: start, control, end of a quadratic stroke. */
  nose?: [P2, P2, P2];
  ears: {at: P2; inner?: [P2, P2, P2]}[];
  /** Ears drawn behind the head (front view) or over the face. */
  earsBehind: boolean;
  blush: {at: P2; rx: number; ry: number}[];
  glasses: {at: P2; rx: number; ry: number}[];
  /** Temple arm of the glasses, from the near lens to the ear. */
  temple?: [P2, P2];
}

const FACE: Record<PersonView, FaceLayout> = {
  front: {
    eyes: [{at: [-15, 4], size: 6.2, side: 'L'}, {at: [15, 4], size: 6.2, side: 'R'}],
    brows: [{at: [-15.5, -11], size: 6.5, side: 'L'}, {at: [15.5, -11], size: 6.5, side: 'R'}],
    mouth: {at: [0, 25], width: 16},
    nose: [[-2, 13], [0, 16], [2, 13]],
    ears: [{at: [-40, 6]}, {at: [40, 6]}],
    earsBehind: true,
    blush: [{at: [-22, 17], rx: 7, ry: 4}, {at: [22, 17], rx: 7, ry: 4}],
    glasses: [{at: [-15, 4], rx: 11, ry: 11}, {at: [15, 4], rx: 11, ry: 11}],
  },
  three_quarter: {
    eyes: [{at: [4, 4], size: 6, side: 'L'}, {at: [27, 4], size: 5.2, side: 'R'}],
    brows: [{at: [3.5, -11], size: 6.5, side: 'L'}, {at: [26.5, -11.5], size: 5.5, side: 'R'}],
    mouth: {at: [15, 26], width: 14},
    nose: [[17, 10], [21, 14], [16, 17]],
    ears: [{at: [-26, 6], inner: [[-27, 2], [-24, 6], [-27, 10]]}],
    earsBehind: false,
    blush: [{at: [-6, 17], rx: 7, ry: 4}, {at: [32, 17], rx: 4.5, ry: 3.6}],
    glasses: [{at: [4, 4], rx: 10.5, ry: 11}, {at: [27, 4], rx: 7.5, ry: 10.5}],
    temple: [[-6.5, 2], [-22, 2]],
  },
  side: {
    eyes: [{at: [25, 3], size: 5.2, side: 'L'}],
    brows: [{at: [24.5, -11.5], size: 6, side: 'L'}],
    mouth: {at: [35, 25], width: 9},
    ears: [{at: [-6, 8], inner: [[-7, 4], [-4, 8], [-7, 12]]}],
    earsBehind: false,
    blush: [{at: [20, 18], rx: 6, ry: 4}],
    glasses: [{at: [28, 3], rx: 5.5, ry: 10.5}],
    temple: [[22.5, 1], [-4, 3]],
  },
};

const EAR = {rx: 7.5, ry: 10.5};
/**
 * Characteristic length of each kind of form, in body units, that `Shape` sizes its rim and core
 * shadow by: about a limb's thickness, a hand's, the torso's width, the head's, an ear's.
 */
const SHADE_UNIT = {limb: 50, hand: 24, body: 104, head: 82, ear: 21};
/** How much darker the far arm and leg are: each colour channel times this. */
const FAR_SLOPE = 0.82;
/** Share of the eye's radius the catch-light is drawn at, and its offset toward the upper right. */
const CATCH_LIGHT = {r: 0.38, dx: 0.35, dy: -0.45};

// --- clothes pieces on slots --------------------------------------------------------------------

export type PersonSlot = (typeof PERSON_SLOTS)[number];
export type PersonSide = (typeof PERSON_SIDES)[number];
export type WearLayer = (typeof WEAR_LAYERS)[number];

/** Where the hem of a long garment hangs from and swings to, in the frame of the `hips` bone. */
export interface WearHem {
  /** The screen-left and screen-right ends of the waistband (in `side` view the back and the front). */
  waistL: P2;
  waistR: P2;
  /** The knees in the current frame of the shot: they move as the thighs turn. */
  kneeL: P2;
  kneeR: P2;
}

/**
 * The numbers a piece drawn as a function `(b) => …` gets, for the view, age, slot and side it is
 * drawn at. Body slots (`head`, `hair`, `back`, `torso`, `hips`, `hipHem`) are drawn in body units
 * of the view (hips at (0, 0), y down, +x to the screen's right) at rest; limb slots in the frame of
 * their bone (origin at the upper joint, +y along the bone, `length` long).
 */
export interface WearBody {
  view: PersonView;
  age: PersonAge;
  slot: PersonSlot;
  /** The limb's side; null on a body slot. */
  side: PersonSide | null;
  /** The far limb of a turned view: the kit darkens it, pieces included. */
  far: boolean;
  /** Joints at rest, in body units of the view, for the age. */
  joints: Record<PersonJoint, P2>;
  /** Outlines of the shirt, the trousers around the hips and the collar, in body units of the view. */
  torso: P2[];
  pants: P2[];
  collar: P2[];
  headSize: {rx: number; ry: number};
  /** Length of the slot's bone (wrist, hand: the forearm; foot: the shin); 0 on a body slot. */
  length: number;
  /** Radius of the bare limb at the bone's upper and lower end; 0 on a body slot. */
  r1: number;
  r2: number;
  /** On an arm: the side of the wrist frame's x the thumb is on. +1 elsewhere. */
  thumb: 1 | -1;
  /** On a limb: the screen side the limb is on in front view (L -1, R +1). +1 on a body slot. */
  outward: 1 | -1;
  /** Only at `hipHem`. */
  hem?: WearHem;
}

export interface WearProps {
  slot: PersonSlot;
  /** Only in this view; left out, in every view. */
  view?: PersonView;
  /** Only on this limb (limb slots only); left out, on both. */
  side?: PersonSide;
  /** Drawn just under or just over the kit's own layer of the slot. */
  layer?: WearLayer;
  /** Hides the kit's own layer of the slot, in the view and on the side this piece is for. */
  replace?: boolean;
  /** The piece, in the slot's frame; a function gets the slot's numbers (`WearBody`). */
  children: React.ReactNode | ((b: WearBody) => React.ReactNode);
}

/**
 * A piece of clothing on a slot of the `Person` it is a child of: a helmet on `head`, a backpack on
 * `back`, a suit on `torso`, `hips` and the limbs, gloves on `hand`, boots on `foot`. `Person` reads
 * its props and draws it on the slot's bone; drawn anywhere else it is an error.
 */
export function Wear({slot}: WearProps): React.ReactElement {
  throw new Error(`<Wear slot="${String(slot)}"> phải là con trực tiếp của <Person>`);
}

/** One `<Wear>` read and checked. */
interface WearPiece {
  slot: PersonSlot;
  view?: PersonView;
  side?: PersonSide;
  layer: WearLayer;
  replace: boolean;
  draw: WearProps['children'];
}

const isLimbSlot = (slot: PersonSlot) => (PERSON_LIMB_SLOTS as readonly string[]).includes(slot);

/** The props of one `<Wear>`, checked against the vocabulary. */
function wearPiece(props: WearProps): WearPiece {
  const {slot, view, side, layer = 'over', replace = false, children} = props;
  if (!PERSON_SLOTS.includes(slot)) throw new Error(`<Wear> không có chỗ gắn "${String(slot)}" (có: ${PERSON_SLOTS.join(', ')})`);
  if (view !== undefined && !PERSON_VIEWS.includes(view)) throw new Error(`<Wear slot="${slot}"> không có góc "${String(view)}" (có: ${PERSON_VIEWS.join(', ')})`);
  if (!WEAR_LAYERS.includes(layer)) throw new Error(`<Wear slot="${slot}"> không có lớp "${String(layer)}" (có: ${WEAR_LAYERS.join(', ')})`);
  if (side !== undefined) {
    if (!PERSON_SIDES.includes(side)) throw new Error(`<Wear slot="${slot}"> không có bên "${String(side)}" (có: ${PERSON_SIDES.join(', ')})`);
    if (!isLimbSlot(slot)) throw new Error(`<Wear slot="${slot}"> không nhận side: side chỉ dùng cho chỗ gắn ở tay chân (${PERSON_LIMB_SLOTS.join(', ')})`);
  }
  if (slot === 'hipHem' && typeof children !== 'function') {
    throw new Error('<Wear slot="hipHem"> phải có con dạng hàm (b) => …: vạt đi theo đùi ở khung hình hiện tại (b.hem)');
  }
  return {slot, view, side, layer, replace: replace === true, draw: children};
}

/** Where a slot's pieces are drawn: the map from the slot's frame into the box. */
interface SlotFrame {
  transform: string;
  /** Degrees the frame is turned by in the box (clockwise on screen). */
  turn: number;
  /** Size of the slot's form in the slot's frame, that the shading of a piece is sized by. */
  unit: number;
}

/**
 * Re-provides the figure's placement to the shapes of a piece: shading sized to the slot's form
 * (a `Shape` without `unit` takes the frame's box size), and the light turned into the slot's frame
 * so a piece on a turned bone frame is lit from the same side as the body.
 */
function WearFrame({frame, children}: {frame: SlotFrame; children: React.ReactNode}) {
  const placed = useFigureFrame();
  if (!placed) return <>{children}</>;
  const rotate = placed.flip ? placed.rotate - frame.turn : placed.rotate + frame.turn;
  return <FigureFrameProvider value={{...placed, rotate, vw: frame.unit, vh: frame.unit}}>{children}</FigureFrameProvider>;
}

/** True when `node` holds a `<Wear>` anywhere among its plain children. */
function holdsWear(node: React.ReactNode): boolean {
  let found = false;
  React.Children.forEach(node, (child) => {
    if (found || !React.isValidElement(child)) return;
    const el = child as React.ReactElement<{children?: React.ReactNode}>;
    if (el.type === Wear || holdsWear(el.props.children)) found = true;
  });
  return found;
}

/**
 * The `<Wear>` children of a person (through arrays and fragments) and the rest, which is what the
 * person holds. A `<Wear>` nested deeper would not be dressed, so it is an error.
 */
function splitChildren(children: React.ReactNode): {pieces: WearPiece[]; held: React.ReactNode[]} {
  const pieces: WearPiece[] = [];
  const held: React.ReactNode[] = [];
  const walk = (node: React.ReactNode) => {
    for (const child of React.Children.toArray(node)) {
      if (React.isValidElement(child) && child.type === React.Fragment) {
        walk((child as React.ReactElement<{children?: React.ReactNode}>).props.children);
      } else if (React.isValidElement(child) && child.type === Wear) {
        pieces.push(wearPiece(child.props as WearProps));
      } else {
        if (React.isValidElement(child) && holdsWear((child as React.ReactElement<{children?: React.ReactNode}>).props.children)) {
          throw new Error('<Wear> phải là con trực tiếp của <Person>, không nằm trong phần tử khác');
        }
        held.push(child);
      }
    }
  };
  walk(children);
  return {pieces, held};
}

/** Ends of the waistband of `g`: the outline of the trousers at its left and right, at the waist. */
function waistEnds(g: PersonFrame): [P2, P2] {
  const xs = g.pants.map((p) => p[0]);
  const y = g.joints.waist[1];
  return [
    [Math.min(...xs), y],
    [Math.max(...xs), y],
  ];
}

/** The hem frame of `g` posed by thigh angles `angles`, in the frame of the `hips` bone. */
export function hemOf(g: PersonFrame, angles: Record<string, number>, foreshorten: number): WearHem {
  const [waistL, waistR] = waistEnds(g);
  const knee = (side: FaceSide): P2 => {
    const l = foreshortenedLeg(g, side, foreshorten);
    return rotateAbout(l.mid, l.top, angles[`thigh${side}`] ?? 0);
  };
  return {waistL, waistR, kneeL: knee('L'), kneeR: knee('R')};
}

/**
 * Points of a garment hanging from the waist (a skirt, the tail of a coat), in body units, moved
 * with the thighs: a point follows the thigh turns more the lower it hangs, fully from the knees
 * down. From the front each side follows its own thigh; in a turned view the front of the garment
 * follows the thigh that is further forward and the back the one further back, so both legs stay
 * inside it. With the thighs at rest the points are returned as they are.
 */
export function hemFollowingThighs(g: PersonFrame, points: P2[], angles: Record<string, number>, foreshorten: number): P2[] {
  const turn = {L: angles.thighL ?? 0, R: angles.thighR ?? 0};
  if (turn.L === 0 && turn.R === 0) return points;
  const legs = {L: foreshortenedLeg(g, 'L', foreshorten), R: foreshortenedLeg(g, 'R', foreshorten)};
  const top = g.joints.waist[1];
  const kneeY = (g.legs.L.mid[1] + g.legs.R.mid[1]) / 2;
  const centre = (legs.L.top[0] + legs.R.top[0]) / 2;
  const span = Math.abs(legs.R.top[0] - legs.L.top[0]) || 1;
  const xs = points.map((p) => p[0]);
  const half = (Math.max(...xs) - Math.min(...xs)) / 2 || 1;
  const clamp01 = (n: number) => Math.max(0, Math.min(1, n));
  return points.map((p) => {
    const w = clamp01((p[1] - top) / (kneeY - top));
    if (w === 0) return p;
    const moved = (side: FaceSide): P2 => {
      const q = rotateAbout(p, legs[side].top, turn[side]);
      return [q[0] - p[0], q[1] - p[1]];
    };
    const dL = moved('L');
    const dR = moved('R');
    let d: P2;
    if (PERSON_BODY.views[g.view].farBehind) {
      const [ahead, behind] = dL[0] >= dR[0] ? [dL, dR] : [dR, dL];
      const t = clamp01(0.5 + (p[0] - centre) / (2 * half));
      d = [ahead[0] * t + behind[0] * (1 - t), ahead[1] * t + behind[1] * (1 - t)];
    } else {
      const t = clamp01(0.5 - (p[0] - centre) / span);
      d = [dL[0] * t + dR[0] * (1 - t), dL[1] * t + dR[1] * (1 - t)];
    }
    return [p[0] + d[0] * w, p[1] + d[1] * w];
  });
}

// --- component ---------------------------------------------------------------------------------

/** Bringing one hand to a point of the drawing. */
export interface PersonReach {
  /** The arm: `L` or `R`; in `three_quarter` and `side` `L` is the near arm. */
  limb: FaceSide;
  /** The point, in box units. */
  to: P2;
  /** 0 = pose as is, 1 = fully reaching. */
  amount?: number;
  bend?: 1 | -1;
  /** Rest joints of the arm in box units; left out, the kit's own for the view. */
  joints?: LimbJoints;
}

export interface PersonProps extends FigureProps {
  /** `three_quarter` and `side` face the right of the screen; `flip` turns them to the left. */
  view?: PersonView;
  pose?: PersonPose;
  /** The pose the person is moving into; `poseT` runs 0 (`pose`) → 1 (`toPose`). */
  toPose?: PersonPose;
  poseT?: number;
  /** `bust`: a close-up from the chest up, the head and shoulders filling the box. */
  framing?: (typeof PERSON_FRAMINGS)[number];
  /**
   * `<Wear>` pieces dress the person; anything else is what the person holds in the `hold` pose,
   * its x/y measured from the point between the hands.
   */
  children?: React.ReactNode;
  mood?: Mood;
  age?: PersonAge;
  outfit?: (typeof PERSON_OUTFITS)[number];
  hairStyle?: HairStyle;
  /** Mouth moves as if speaking. */
  talking?: boolean;
  glasses?: boolean;
  shirt?: string;
  pants?: string;
  shoe?: string;
  /** Natural skin colour. */
  skin?: string;
  /** Natural hair colour. */
  hair?: string;
  /**
   * Stands on the floor of the box, with a shadow under the feet, and stretches from the soles. Off by
   * default when the pose (and `toPose`, if given) is `float`: no shadow, stretched from mid-body.
   */
  ground?: boolean;
  /** 0..1: stretched along the body (narrower and longer), in any pose. */
  stretch?: number;
  /** Poses at moments of the shot; needs `duration`. */
  actions?: RigAction[];
  /** A repeating motion; `pose="walk"` is `stand` plus the walk cycle. */
  cycle?: CycleSpec;
  /** The shot's length in frames, for `actions`. */
  duration?: number;
  /** Bring one hand to a point of the drawing (IK). */
  reach?: PersonReach;
  /** Turn the head toward a point of the drawing; `head` defaults to the head of the view. */
  lookAt?: {to: P2; head?: P2};
}

/** A quadratic stroke through three body-unit points, mapped by `map`. */
function strokePath(points: [P2, P2, P2], map: (p: P2) => P2): string {
  const [a, c, b] = points.map(map);
  return `M${round(a[0])},${round(a[1])}Q${round(c[0])},${round(c[1])} ${round(b[0])},${round(b[1])}`;
}

/**
 * A person in story-book proportions, built on the `humanoid` rig and drawn
 * from the front, three-quarter or side (`view`). Box aspect: 260 x 420
 * (standing adult; the soles on y 410, the top of the hair near y 40).
 * `pose`: stand, sit (on a small stool), wave, point (to the viewer's right —
 * flip to point left), think, cheer, ouch, shrug, hold (both hands in front
 * of the chest, holding `children`), reach, crouch, jump, lookUp, float
 * (adrift, limbs spread, no ground); `walk` is standing plus the walking
 * cycle. In `three_quarter` and `side` one-handed poses use the near arm.
 * `stretch` 0..1 lengthens and narrows the body in any pose.
 * Moving between poses: give `toPose` and animate `poseT` 0 → 1. A series of
 * poses over the shot: `actions` (needs `duration`, the shot's frames). A
 * repeating motion: `cycle` ('walk' | 'run'). `reach` brings one hand to a
 * point of the drawing with IK; `lookAt` turns the head.
 * `framing="bust"`: a close-up from the chest up, box 260 x 234.
 * Clothes: `outfit` shirt, coat or dress in the `shirt` colour, `pants`, `shoe`.
 * Any other clothes are `<Wear slot>` children, drawn on the slot's bone.
 */
export function Person({
  view = 'front',
  pose: fromPose = 'stand',
  toPose,
  poseT = 0,
  framing = 'full',
  children,
  mood = 'neutral',
  age = 'adult',
  outfit = 'shirt',
  hairStyle,
  talking = false,
  glasses,
  shirt = '#2BB6A8',
  pants = '#2D3E73',
  shoe = '#2B2140',
  skin = '#E9B99A',
  hair,
  ground,
  stretch = 0,
  still = false,
  actions,
  cycle,
  duration,
  reach,
  lookAt,
  ...fig
}: PersonProps) {
  const frame = useCurrentFrame();
  const {fps} = useVideoConfig();
  const kit = currentKit();
  const farFilter = useSvgId('person-far');
  if (!PERSON_VIEWS.includes(view)) throw new Error(`Person không có góc "${String(view)}" (có: ${PERSON_VIEWS.join(', ')})`);
  if (!PERSON_OUTFITS.includes(outfit)) throw new Error(`Person không có trang phục "${String(outfit)}" (có: ${PERSON_OUTFITS.join(', ')})`);
  const walking = fromPose === 'walk';
  const basePose = walking ? 'stand' : fromPose;
  const target = toPose === 'walk' ? 'stand' : toPose;
  const motion: RigMotion = {
    skeleton: 'humanoid',
    view,
    pose: basePose,
    actions,
    duration,
    cycle: cycle ?? (walking ? {name: 'walk'} : undefined),
    blendTo: target ? {pose: target, t: poseT} : undefined,
    still,
  };
  const style: HairStyle = hairStyle ?? (age === 'elder' ? 'bald' : 'short');
  if (!HAIR[style]) throw new Error(`Person không có kiểu tóc "${String(style)}" (có: ${HAIR_STYLES.join(', ')})`);
  const hairColor = hair ?? (age === 'elder' ? '#B9B4C7' : '#2E2440');
  const wearGlasses = glasses ?? age === 'elder';

  const g = personFrame(view, age);
  const body = PERSON_BODY.views[view];
  const B = g.toBox;
  const k = PERSON_SCALE;
  const limbs = g.scale.limbs * k;
  const ends = g.scale.ends;
  const hs = g.scale.head;
  const R = PERSON_BODY.radii;
  const top = outfit === 'coat' ? COAT : shirt;
  const cx = PERSON_BODY.box[0] / 2;
  const floorY = PERSON_BODY.floor;
  const sit = fromPose === 'sit';
  const onGround = ground ?? !(fromPose === 'float' && (toPose === undefined || toPose === 'float'));
  const placement: PersonPlacement = {stretch: stretchAmount(stretch), ground: onGround};
  // The rig's frame, as the Rig below solves it: legs, stretch, held object and reach follow it.
  const solved = solveRig(motion, frame, fps);

  /** A point of the head, in head units around the head centre, to box units. */
  const H = (o: P2): P2 => B([g.joints.head[0] + o[0] * hs, g.joints.head[1] + o[1] * hs]);
  /** A torso-region point, given at adult scale, to box units. */
  const T = (p: P2): P2 => B([p[0], g.torsoY(p[1])]);
  // The light, shadow and rim of each form are sized to the form (`unit`), not to the whole box,
  // so a thin limb gets a thin rim as a wide torso gets a wide one.
  const unit = {
    limb: SHADE_UNIT.limb * limbs,
    hand: SHADE_UNIT.hand * ends * k,
    body: SHADE_UNIT.body * k,
    head: SHADE_UNIT.head * hs * k,
    ear: SHADE_UNIT.ear * hs * k,
  };
  const far = (side: FaceSide) => body.farBehind && side === 'R';
  const darkened = (side: FaceSide, node: React.ReactNode) => (far(side) ? <g filter={`url(#${farFilter})`}>{node}</g> : node);

  // --- clothes pieces. Each piece is drawn in its slot's frame, mapped into the box by a transform
  // inside the bone that carries the slot, so it turns with that bone in every pose.
  const {pieces: allPieces, held} = splitChildren(children);
  const pieces = allPieces.filter((p) => p.view === undefined || p.view === view);
  const onSide = (p: WearPiece, side: FaceSide | null) => side === null || p.side === undefined || p.side === side;
  /** Body units to the box: the frame of the body slots, whose forms are about `unit` across. */
  const bodyFrame = (unit: number): SlotFrame => ({transform: `translate(${B([0, 0]).join(' ')}) scale(${k})`, turn: 0, unit});
  /** The frame of a bone starting at `origin` (body units) and running along `dir` at rest. */
  const boneFrame = (origin: P2, dir: P2, unit: number): SlotFrame => {
    const turn = -(Math.atan2(dir[0], dir[1]) * 180) / Math.PI;
    return {transform: `translate(${B(origin).join(' ')}) rotate(${turn}) scale(${k})`, turn, unit};
  };
  // The size of each kind of form in body units, as the kit's own forms are shaded.
  const pieceUnit = {
    body: SHADE_UNIT.body,
    head: SHADE_UNIT.head * hs,
    limb: SHADE_UNIT.limb * g.scale.limbs,
    end: SHADE_UNIT.hand * ends,
  };
  const hem = hemOf(g, solved.angles, solved.foreshorten);
  const bodyFor = (slot: PersonSlot, side: FaceSide | null): WearBody => {
    const radius = (r: [number, number]) => r.map((n) => n * g.scale.limbs) as [number, number];
    const span = (a: P2, b: P2) => Math.hypot(b[0] - a[0], b[1] - a[1]);
    let length = 0;
    let r: [number, number] = [0, 0];
    if (side) {
      const a = g.arms[side];
      const l = foreshortenedLeg(g, side, solved.foreshorten);
      if (slot === 'upperArm') [length, r] = [span(a.top, a.mid), radius(R.upperArm)];
      else if (slot === 'foreArm' || slot === 'wrist' || slot === 'hand') [length, r] = [span(a.mid, a.tip), radius(R.foreArm)];
      else if (slot === 'thigh') [length, r] = [span(l.top, l.mid), radius(R.thigh)];
      else [length, r] = [span(l.mid, l.tip), radius(R.shin)];
    }
    const arms = slot === 'upperArm' || slot === 'foreArm' || slot === 'wrist' || slot === 'hand';
    const copy = (points: P2[]) => points.map((p): P2 => [p[0], p[1]]);
    return {
      view,
      age,
      slot,
      side,
      far: side ? far(side) : false,
      joints: {...g.joints},
      torso: copy(g.torso),
      pants: copy(g.pants),
      collar: copy(g.collar),
      headSize: {rx: PERSON_BODY.head.rx * hs, ry: PERSON_BODY.head.ry * hs},
      length,
      r1: r[0],
      r2: r[1],
      // The kit puts the thumb across the forearm, which in the wrist frame is the -x side for +1.
      thumb: side && arms ? (body.thumb[side] === 1 ? -1 : 1) : 1,
      outward: side === 'L' ? -1 : 1,
      hem: slot === 'hipHem' ? hem : undefined,
    };
  };
  /** The pieces of one slot (and side) on one layer, each in the slot's frame. */
  const drawn = (slot: PersonSlot, side: FaceSide | null, layer: WearLayer, frame: SlotFrame) =>
    pieces.flatMap((p, i) =>
      p.slot === slot && p.layer === layer && onSide(p, side)
        ? [
            <g key={`wear${i}${side ?? ''}`} data-cf-wear={slot} data-cf-side={side ?? undefined} transform={frame.transform}>
              <WearFrame frame={frame}>{typeof p.draw === 'function' ? p.draw(bodyFor(slot, side)) : p.draw}</WearFrame>
            </g>,
          ]
        : [],
    );
  /** A slot's pieces under and over the kit's own layer, and whether that layer stays. */
  const slotOf = (slot: PersonSlot, side: FaceSide | null, frame: SlotFrame) => ({
    under: drawn(slot, side, 'under', frame),
    over: drawn(slot, side, 'over', frame),
    keep: !pieces.some((p) => p.slot === slot && p.replace && onSide(p, side)),
  });

  // --- limbs
  const handCentre = (side: FaceSide): P2 => along(g.arms[side].tip, g.arms[side].lowerDir, PERSON_BODY.hand.reach * ends);
  const arm = (side: FaceSide) => {
    const a = g.arms[side];
    const d = a.lowerDir;
    const hand = PERSON_BODY.hand;
    const thumb = body.thumb[side];
    const turn = degreesOf(d);
    const thumbAt = along(along(a.tip, d, hand.thumb.reach * ends), across(d), thumb * hand.thumb.side * ends);
    const foreArm = (part: React.ReactNode) => (
      <Bone name={`foreArm${side}`} pivot={B(a.mid)}>
        {part}
      </Bone>
    );
    const upperSlot = slotOf('upperArm', side, boneFrame(a.top, a.upperDir, pieceUnit.limb));
    const foreSlot = slotOf('foreArm', side, boneFrame(a.mid, d, pieceUnit.limb));
    const wristSlot = slotOf('wrist', side, boneFrame(a.tip, d, pieceUnit.end));
    const handSlot = slotOf('hand', side, boneFrame(a.tip, d, pieceUnit.end));
    // The forearm's sleeve goes under the upper arm (the elbow shows the upper sleeve's end); its cuff,
    // and every piece on the forearm, wrist and hand, go over it.
    return darkened(
      side,
      <Bone name={`arm${side}`} pivot={B(a.top)}>
        {foreArm(
          <>
            {foreSlot.under}
            {foreSlot.keep ? <Shape material="fabric" color={top} unit={unit.limb} d={taperPath(B(a.mid), B(a.tip), R.foreArm[0] * limbs, R.foreArm[1] * limbs)} /> : null}
          </>,
        )}
        {upperSlot.under}
        {upperSlot.keep ? <Shape material="fabric" color={top} unit={unit.limb} d={taperPath(B(a.top), B(a.mid), R.upperArm[0] * limbs, R.upperArm[1] * limbs)} /> : null}
        {upperSlot.over}
        {foreArm(
          <>
            {foreSlot.keep ? (
              <Shape
                material="fabric"
                color={shadeOf(top, -0.12)}
                unit={unit.limb}
                d={taperPath(B(along(a.tip, d, -hand.cuff.from * g.scale.limbs)), B(along(a.tip, d, -hand.cuff.to * g.scale.limbs)), hand.cuff.r * limbs, hand.cuff.r * limbs)}
              />
            ) : null}
            {foreSlot.over}
            {wristSlot.under}
            {wristSlot.over}
            {handSlot.under}
            {handSlot.keep ? (
              <>
                <Shape material="skin" color={shadeOf(skin, -0.06)} unit={unit.hand} d={ellipsePath(B(thumbAt), hand.thumb.rx * ends * k, hand.thumb.ry * ends * k, turn + hand.thumb.turn * thumb)} />
                <Shape material="skin" color={skin} unit={unit.hand} d={ellipsePath(B(handCentre(side)), hand.rx * ends * k, hand.ry * ends * k, turn)} />
              </>
            ) : null}
            {handSlot.over}
          </>,
        )}
      </Bone>,
    );
  };
  const leg = (side: FaceSide) => {
    const l = foreshortenedLeg(g, side, solved.foreshorten);
    const s = shoeAt(view, l, side, ends);
    const profile = PERSON_BODY.shoe.profile.sole;
    const soleMid = s.toe ? along(s.c, l.lowerDir, profile.reach * ends) : null;
    const soleLine = s.toe ? (
      <Shape
        material="rubber"
        color={shadeOf(shoe, -0.35)}
        unit={unit.hand}
        d={taperPath(B(along(soleMid, s.toe, -profile.half * ends)), B(along(soleMid, s.toe, profile.half * ends)), profile.r * ends * k, profile.r * ends * k)}
      />
    ) : null;
    const thighSlot = slotOf('thigh', side, boneFrame(l.top, l.upperDir, pieceUnit.limb));
    const shinSlot = slotOf('shin', side, boneFrame(l.mid, l.lowerDir, pieceUnit.limb));
    const footSlot = slotOf('foot', side, boneFrame(l.tip, l.lowerDir, pieceUnit.end));
    const shin = (part: React.ReactNode) => (
      <Bone name={`shin${side}`} pivot={B(l.mid)}>
        {part}
      </Bone>
    );
    // The kit's shin and shoe go under the thigh (the knee shows the thigh's end); pieces on the shin
    // and foot go over the thigh, the foot's over the shin's.
    return darkened(
      side,
      <Bone name={`thigh${side}`} pivot={B(l.top)}>
        {shin(
          <>
            {shinSlot.under}
            {shinSlot.keep ? <Shape material="fabric" color={pants} unit={unit.limb} d={taperPath(B(l.mid), B(l.tip), R.shin[0] * limbs, R.shin[1] * limbs)} /> : null}
            {footSlot.under}
            {footSlot.keep ? (
              <>
                <Shape material="rubber" color={shoe} unit={unit.hand} d={ellipsePath(B(s.c), s.rx * k, s.ry * k, s.turn)} />
                {soleLine}
              </>
            ) : null}
          </>,
        )}
        {thighSlot.under}
        {thighSlot.keep ? <Shape material="fabric" color={pants} unit={unit.limb} d={taperPath(B(l.top), B(l.mid), R.thigh[0] * limbs, R.thigh[1] * limbs)} /> : null}
        {thighSlot.over}
        {shinSlot.over.length + footSlot.over.length > 0
          ? shin(
              <>
                {shinSlot.over}
                {footSlot.over}
              </>,
            )
          : null}
      </Bone>,
    );
  };

  // --- body
  const torsoSlot = slotOf('torso', null, bodyFrame(pieceUnit.body));
  const torsoBody = (
    <>
      <Shape material="fabric" color={top} unit={unit.body} d={smoothPath(g.torso.map(B))} />
      {outfit === 'coat' ? (
        <>
          <Shape material="fabric" color={shirt} unit={unit.body} d={smoothPath(COAT_OPENING[view].map(T), 0.4)} />
          <path
            d={`M${T(COAT_SEAM[view][0]).join(',')}L${T(COAT_SEAM[view][1]).join(',')}`}
            stroke={shadeOf(COAT, -0.18)}
            strokeWidth={2.5 * k}
            strokeLinecap="round"
            fill="none"
          />
        </>
      ) : null}
    </>
  );
  const torso = (
    <>
      {torsoSlot.under}
      {torsoSlot.keep ? torsoBody : null}
      {torsoSlot.over}
    </>
  );
  const backSlot = slotOf('back', null, bodyFrame(pieceUnit.body));
  const back = (
    <>
      {backSlot.under}
      {backSlot.over}
    </>
  );
  const last = g.pants[g.pants.length - 1];
  // A dress covers the hips with its skirt; trousers have a waist with a belt line.
  const hipsBuiltIn =
    outfit === 'dress' ? null : (
      <>
        <Shape material="fabric" color={pants} unit={unit.body} d={smoothPath(g.pants.map(B))} />
        <path
          d={`M${T([last[0] + 3, -36]).join(',')}Q${T([0, -33]).join(',')} ${T([g.pants[3][0] - 3, -36]).join(',')}`}
          stroke={shadeOf(pants, -0.3)}
          strokeWidth={4 * k}
          strokeLinecap="round"
          fill="none"
        />
      </>
    );
  const hipsSlot = slotOf('hips', null, bodyFrame(pieceUnit.body));
  const hipsBlock = (
    <>
      {hipsSlot.under}
      {hipsSlot.keep ? hipsBuiltIn : null}
      {hipsSlot.over}
    </>
  );
  // The coat's tail and the skirt hang from the waist and swing with the thighs.
  const hemPoints = (points: P2[]) => hemFollowingThighs(g, points.map((p): P2 => [p[0], g.torsoY(p[1])]), solved.angles, solved.foreshorten).map(B);
  const hemBuiltIn =
    outfit === 'coat' ? (
      <Shape material="fabric" color={COAT} unit={unit.body} d={smoothPath(hemPoints(COAT_TAIL[view]), 0.6)} />
    ) : outfit === 'dress' ? (
      <Shape material="fabric" color={shirt} unit={unit.body} d={smoothPath(hemPoints(SKIRT[view]))} />
    ) : null;
  const hemSlot = slotOf('hipHem', null, bodyFrame(pieceUnit.body));
  const hipHem = (
    <>
      {hemSlot.under}
      {hemSlot.keep ? hemBuiltIn : null}
      {hemSlot.over}
    </>
  );
  const collar = torsoSlot.keep ? <path d={smoothPath(g.collar.map(B), 0.6)} fill={shadeOf(top, -0.3)} /> : null;

  // --- head
  const face = FACE[view];
  const hairDrawing = HAIR[style][view];
  const ink = kit.ink;
  const skinLine = shadeOf(skin, -0.3);
  const phase = phaseOf(fig.x ?? 960, fig.y ?? 540);
  const blinking = isBlinking(frame, phase, still);
  const ear = (e: FaceLayout['ears'][number], i: number) => (
    <React.Fragment key={`ear${i}`}>
      <Shape material="skin" color={skin} unit={unit.ear} d={ellipsePath(H(e.at), EAR.rx * hs * k, EAR.ry * hs * k)} />
      {e.inner ? <path d={strokePath(e.inner, H)} stroke={shadeOf(skin, -0.28)} strokeWidth={1.8 * k} strokeLinecap="round" fill="none" /> : null}
    </React.Fragment>
  );
  const ears = face.ears.map(ear);
  const hairBack = (
    <>
      {(hairDrawing.buns ?? []).map((b, i) => (
        <Shape key={`bun${i}`} material="fur" color={hairColor} unit={unit.head} d={ellipsePath(H(b.c), b.r * hs * k, b.r * hs * k)} />
      ))}
      {hairDrawing.back.map((points, i) => (
        <Shape key={`back${i}`} material="fur" color={hairColor} unit={unit.head} d={smoothPath(points.map(H))} />
      ))}
    </>
  );
  const hairFront = hairDrawing.front.map((points, i) => <Shape key={`front${i}`} material="fur" color={hairColor} unit={unit.head} d={smoothPath(points.map(H))} />);
  const neckTop: P2 = [g.joints.head[0], g.joints.neck[1] - PERSON_BODY.neck.length * hs];
  const headShape = view === 'side' ? SIDE_FACE.map(H) : eggHead([0, 0], PERSON_BODY.head.rx, PERSON_BODY.head.ry).map(H);
  const eyeSize = (m: FaceMark) => m.size * hs * k;
  const features = (
    <>
      {mood !== 'angry' && mood !== 'pain'
        ? face.blush.map((b, i) => {
            const at = H(b.at);
            return <ellipse key={`blush${i}`} cx={at[0]} cy={at[1]} rx={b.rx * hs * k} ry={b.ry * hs * k} fill={BLUSH} opacity={BLUSH_OPACITY} />;
          })
        : null}
      {face.eyes.map((m) => {
        const at = H(m.at);
        const size = eyeSize(m);
        const r = mood === 'surprised' ? size * 1.15 : size * 0.8;
        return (
          <React.Fragment key={`eye${m.side}`}>
            <Eyes cx={at[0]} cy={at[1]} gap={0} size={size} only={m.side} mood={mood} phase={phase} still={still} />
            {blinking || mood === 'happy' ? null : (
              <circle cx={at[0] + r * CATCH_LIGHT.dx} cy={at[1] + r * CATCH_LIGHT.dy} r={r * CATCH_LIGHT.r} fill="#FFFFFF" />
            )}
          </React.Fragment>
        );
      })}
      {face.brows.map((m) => {
        const at = H(m.at);
        const size = m.size * hs * k;
        if (mood !== 'neutral') return <Brows key={`brow${m.side}`} cx={at[0]} cy={at[1]} gap={0} size={size} only={m.side} mood={mood} />;
        return <path key={`brow${m.side}`} d={restingBrow(at, size, m.side)} stroke={ink} strokeWidth={size * 0.4} strokeLinecap="round" fill="none" />;
      })}
      {face.nose ? <path d={strokePath(face.nose, H)} stroke={skinLine} strokeWidth={2 * k} strokeLinecap="round" fill="none" /> : null}
      {mood === 'neutral' && !talking ? (
        <path d={restingSmile(H(face.mouth.at), face.mouth.width * hs * k)} stroke={ink} strokeWidth={face.mouth.width * hs * k * 0.16} strokeLinecap="round" fill="none" />
      ) : (
        <Mouth cx={H(face.mouth.at)[0]} cy={H(face.mouth.at)[1]} width={face.mouth.width * hs * k} talking={talking} mood={mood} />
      )}
    </>
  );
  const spectacles = wearGlasses ? (
    <g stroke={ink} strokeWidth={2.2} fill="none" opacity={0.9}>
      {face.glasses.map((lens, i) => (
        <path key={`lens${i}`} d={ellipsePath(H(lens.at), lens.rx * hs * k, lens.ry * hs * k)} />
      ))}
      {face.glasses.length === 2 ? (
        <path d={`M${H([face.glasses[0].at[0] + face.glasses[0].rx, face.glasses[0].at[1]]).join(',')}L${H([face.glasses[1].at[0] - face.glasses[1].rx, face.glasses[1].at[1]]).join(',')}`} />
      ) : null}
      {face.temple ? <path d={`M${H(face.temple[0]).join(',')}L${H(face.temple[1]).join(',')}`} /> : null}
    </g>
  ) : null;
  const headSlot = slotOf('head', null, bodyFrame(pieceUnit.head));
  const hairSlot = slotOf('hair', null, bodyFrame(pieceUnit.head));
  const headBehind = (
    <Bone name="head" pivot={B(g.joints.neck)}>
      {headSlot.under}
      {headSlot.keep && face.earsBehind ? ears : null}
      {hairSlot.under}
      {hairSlot.keep ? hairBack : null}
    </Bone>
  );
  const headFront = (
    <Bone name="head" pivot={B(g.joints.neck)}>
      {headSlot.keep ? (
        <>
          <Shape material="skin" color={shadeOf(skin, -0.12)} unit={unit.ear} d={taperPath(B(g.joints.neck), B(neckTop), PERSON_BODY.neck.r * hs * k, PERSON_BODY.neck.r * hs * k)} />
          <Shape material="skin" color={skin} unit={unit.head} d={smoothPath(headShape)} />
          {!face.earsBehind && view !== 'side' ? ears : null}
          {features}
        </>
      ) : null}
      {hairSlot.keep ? hairFront : null}
      {headSlot.keep ? (
        <>
          {view === 'side' ? ears : null}
          {spectacles}
        </>
      ) : null}
      {hairSlot.over}
      {headSlot.over}
    </Bone>
  );

  // --- layering. The rig's tree is kept (spine and thighs in hips, head and arms in spine), but spine
  // and head are drawn more than once so a limb can sit between two parts of the body: in the turned
  // views the far arm and leg go behind the body and the near ones over it; from the front the legs
  // go over the trousers and the arms, face and collar over the shirt.
  const spine = (node: React.ReactNode) => (
    <Bone name="spine" pivot={B(g.joints.waist)}>
      {node}
    </Bone>
  );
  const layers = body.farBehind ? (
    <>
      {spine(arm('R'))}
      {leg('R')}
      {spine(
        <>
          {back}
          {headBehind}
          {torso}
        </>,
      )}
      {hipsBlock}
      {leg('L')}
      {hipHem}
      {spine(
        <>
          {headFront}
          {collar}
          {arm('L')}
        </>,
      )}
    </>
  ) : (
    <>
      {spine(
        <>
          {back}
          {headBehind}
          {torso}
        </>,
      )}
      {hipsBlock}
      {leg('R')}
      {leg('L')}
      {hipHem}
      {spine(
        <>
          {arm('R')}
          {arm('L')}
          {headFront}
          {collar}
        </>,
      )}
    </>
  );

  const bust = framing === 'bust';
  const basePoseDef = HUMANOID_VIEW_POSES[view][basePose];
  const poseShift = ((basePoseDef?.lower ?? 0) * g.scale.limbs - (basePoseDef?.lift ?? 0)) * PERSON_BODY.box[1];
  const headTop = B([0, g.crown])[1] + poseShift;
  const box = bust
    ? {vx: 0, vy: headTop - BUST_HEADROOM, vw: PERSON_BODY.bustBox[0], vh: PERSON_BODY.bustBox[1], clip: true}
    : {vx: 0, vy: 0, vw: PERSON_BODY.box[0], vh: PERSON_BODY.box[1], clip: false};
  const placed = {...fig, size: fig.size ?? (bust ? PERSON_BODY.bustBox[0] : PERSON_BODY.box[1]), ...box};

  // Where the hands end up, for what the person holds: the hand centres through the whole chain.
  const posed = posePerson(g, solved, placement);
  const holding: P2 = [(posed.hand.L[0] + posed.hand.R[0]) / 2, (posed.hand.L[1] + posed.hand.R[1]) / 2];
  // The rig solves reach in the frame the arm is drawn in, so the point is brought back through the
  // drop, hips, stretch and spine: the hand lands on it whatever the pose and stretch.
  const rigReach = reach
    ? {
        limb: reach.limb,
        to: posed.unplaceArm(reach.to),
        joints: reach.joints ?? armJoints(g, reach.limb),
        amount: reach.amount,
        bend: reach.bend,
      }
    : undefined;
  const rigLookAt = lookAt ? {to: lookAt.to, head: lookAt.head ?? B(g.joints.head)} : undefined;
  const stretched = stretchOf(g, solved, placement);
  const stretchTransform =
    placement.stretch > 0
      ? `translate(${stretched.anchor[0]} ${stretched.anchor[1]}) scale(${stretched.sx} ${stretched.sy}) translate(${-stretched.anchor[0]} ${-stretched.anchor[1]})`
      : undefined;

  return (
    <>
      <Figure {...placed}>
        <defs>
          <filter id={farFilter} x="-20%" y="-20%" width="140%" height="140%" colorInterpolationFilters="sRGB">
            <feComponentTransfer>
              <feFuncR type="linear" slope={FAR_SLOPE} />
              <feFuncG type="linear" slope={FAR_SLOPE} />
              <feFuncB type="linear" slope={FAR_SLOPE} />
            </feComponentTransfer>
          </filter>
        </defs>
        {bust || !onGround ? null : <GroundShadow cx={cx} cy={floorY} rx={sit ? 90 : 70} />}
        {sit && !bust ? <Stool view={view} seatY={seatOf(g, posed)} seatX={posed.hips.L[0] / 2 + posed.hips.R[0] / 2} floorY={floorY} /> : null}
        <Rig {...motion} reach={rigReach} lookAt={rigLookAt} mood={mood} height={PERSON_BODY.box[1]}>
          <g transform={`translate(0 ${-shortLegsLift(g, solved)})`}>
            <Bone name="hips" pivot={B(g.joints.root)}>
              {stretchTransform ? <g transform={stretchTransform}>{layers}</g> : layers}
            </Bone>
          </g>
        </Rig>
      </Figure>
      {fromPose === 'hold' ? <HeldAt at={figurePoint(placed, holding)}>{held.length === 0 ? undefined : held.length === 1 ? held[0] : held}</HeldAt> : null}
    </>
  );
}

// --- the stool of the sitting pose ------------------------------------------------------------

/** Box y of the seat under a sitting figure: just under the thighs at the hips. */
function seatOf(g: PersonFrame, posed: PersonPosed): number {
  const thigh = PERSON_BODY.radii.thigh[0] * g.scale.limbs * PERSON_SCALE;
  return Math.max(posed.hips.L[1], posed.hips.R[1]) + thigh;
}

/** Half-width of the stool's seat and how far its legs stand in from the seat's ends, per view, in box units. */
const STOOL: Record<PersonView, {half: number; inset: number; seatX: number}> = {
  front: {half: 62, inset: 10, seatX: 0},
  three_quarter: {half: 50, inset: 8, seatX: -8},
  side: {half: 40, inset: 6, seatX: -10},
};
const STOOL_SEAT = 14;
const STOOL_LEG = 12;

/** A small wooden stool whose seat top is at `seatY`, centred near `seatX`, its legs down to the floor. */
function Stool({view, seatY, seatX, floorY}: {view: PersonView; seatY: number; seatX: number; floorY: number}) {
  const s = STOOL[view];
  const x = seatX + s.seatX;
  const legTop = seatY + STOOL_SEAT - 4;
  const legH = Math.max(0, floorY - legTop);
  return (
    <g>
      <Shape material="wood" color="#8E3F63" rect={{x: x - s.half + s.inset, y: legTop, w: STOOL_LEG, h: legH}} />
      <Shape material="wood" color="#8E3F63" rect={{x: x + s.half - s.inset - STOOL_LEG, y: legTop, w: STOOL_LEG, h: legH}} />
      <Shape material="wood" color="#B0567E" rect={{x: x - s.half, y: seatY, w: 2 * s.half, h: STOOL_SEAT}} />
    </g>
  );
}
