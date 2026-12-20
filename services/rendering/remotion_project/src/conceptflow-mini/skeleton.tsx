/**
 * conceptflow-mini/skeleton — bones, poses and motion for living things and
 * machines.
 *
 * A drawing declares WHERE its joints are (`<Bone name pivot>` around its
 * skin shapes); the rig decides HOW they turn:
 *
 *   - a named pose from the skeleton's library (`pose`), or a series of
 *     poses at moments of the shot (`actions`), eased with a small wind-up
 *     and overshoot, child bones trailing their parents by a few frames;
 *   - a repeating `cycle` (walk, run, fly, swim, crawl) and idle breathing;
 *   - two-bone IK (`reach`) so a hand arrives at a point, and `lookAt`;
 *   - `Eyes`, `Brows` and `Mouth` that follow `mood` and blink on their own.
 *
 * Angles are degrees, relative to the parent bone, 0 = the rest pose the
 * drawing was made in, positive = clockwise on screen. Sides are the viewer's:
 * `L` is on the left of the screen. A bone that hangs down at rest and
 * swings out to the left of the screen turns by a positive angle.
 *
 * `Mechanism` does the same for machines: named `Part`s that rotate, hinge or
 * slide, shown whole, in cut-away or exploded.
 */
import React from 'react';
import {useCurrentFrame, useVideoConfig} from 'remotion';
import {currentKit} from './kits';
import {useFigureFrame} from './material';
import skeletonTable from './skeletons.json';
import {CYCLE_NAMES, MECHANISM_VIEWS, MOODS, PART_MOTIONS, PERSON_VIEWS} from './vocabulary';

// --- skeletons ----------------------------------------------------------------

export type SkeletonName = 'humanoid' | 'quadruped' | 'bird' | 'fish' | 'insect' | 'worm';

/** Bone name -> its parent bone (`null` for the root). */
export type BoneTree = Record<string, string | null>;

const SEGMENTS = 6;

/**
 * Bones of each skeleton; every bone listed must be declared by the drawing.
 * The table lives in skeletons.json so the rendering service's drawing checks
 * read the same bones.
 */
export const SKELETONS = skeletonTable as Record<SkeletonName, BoneTree>;

/** Depth of a bone in its tree (root 0); child bones trail their parents by this many lags. */
export function boneDepth(tree: BoneTree, bone: string): number {
  let depth = 0;
  for (let b = tree[bone]; b; b = tree[b]) depth += 1;
  return depth;
}

// --- poses -----------------------------------------------------------------------

/** Angles per bone, plus how far the whole figure drops (`lower`) or lifts (`lift`) as a share of its height. */
export interface PoseDef {
  angles: Record<string, number>;
  lower?: number;
  lift?: number;
  /**
   * Degrees each bone sways by, slowly and out of step with the others, while the pose is held: a
   * body adrift. Off for a still frame.
   */
  drift?: Record<string, number>;
  /**
   * Share (0..1) by which the thighs point at the viewer, so a drawing seen from the front shortens
   * them: a person sitting, seen from the front.
   */
  foreshorten?: number;
}

/** Sway of a drifting pose in each view: hips, arms and thighs, in degrees. */
const FLOAT_DRIFT = {hips: 2, armL: 4, armR: 4, thighL: 3, thighR: 3};
/** Seconds of one slow sway of a drifting pose. */
const DRIFT_PERIOD = 3;

export const HUMANOID_POSES = {
  stand: {angles: {}},
  sit: {angles: {thighL: -8, thighR: 8, shinL: 8, shinR: -8}, lower: 0.28},
  wave: {angles: {armR: -150, foreArmR: -15, head: 4}},
  point: {angles: {armR: -85, foreArmR: 0, head: -3}},
  think: {angles: {armR: -35, foreArmR: -125, head: 6}},
  cheer: {angles: {armL: 160, armR: -160, foreArmL: -10, foreArmR: 10, head: -4}},
  ouch: {angles: {armL: 40, armR: -40, foreArmL: -105, foreArmR: 105, spine: 8, head: 10}},
  shrug: {angles: {armL: 35, armR: -35, foreArmL: -50, foreArmR: 50, head: 5}},
  hold: {angles: {armL: 25, armR: -25, foreArmL: -70, foreArmR: 70}},
  reach: {angles: {armR: -100, foreArmR: -10, spine: -4}},
  crouch: {angles: {thighL: 60, thighR: -60, shinL: -100, shinR: 100, spine: 6}, lower: 0.2},
  jump: {angles: {armL: 140, armR: -140, thighL: 20, thighR: -20, shinL: -35, shinR: 35}, lift: 0.14},
  lookUp: {angles: {head: -16, spine: -3}},
  float: {
    angles: {hips: -5, head: -6, armL: 95, foreArmL: 39, armR: -91, foreArmR: -33, thighL: 18, shinL: -24, thighR: -10, shinR: -48},
    drift: FLOAT_DRIFT,
  },
} satisfies Record<string, PoseDef>;

export type HumanoidPose = keyof typeof HUMANOID_POSES;

/** A view of a humanoid drawing: `three_quarter` and `side` face the right of the screen. */
export type HumanoidView = (typeof PERSON_VIEWS)[number];

/**
 * Pose library of the kit's person in each view (`RigMotion.view`). The rest pose of each view is that
 * view's standing drawing, so every angle is relative to it. `front` has the angles of
 * `HUMANOID_POSES`; only the drop of the poses that fold the legs is measured on the person's own
 * legs (soles on the floor), and seated thighs point at the viewer. In `three_quarter` and `side`
 * the `L` arm and leg are the near ones and one-handed poses use the near arm; a limb turned by a
 * negative angle swings forward (toward the face), a positive `spine` or `hips` leans forward and a
 * positive `head` nods down. `lower` of `sit` and `crouch` is measured so the soles rest on the floor.
 */
export const HUMANOID_VIEW_POSES: Record<HumanoidView, Record<HumanoidPose, PoseDef>> = {
  front: {
    ...HUMANOID_POSES,
    sit: {...HUMANOID_POSES.sit, lower: 0.1328, foreshorten: 0.72},
    crouch: {...HUMANOID_POSES.crouch, lower: 0.1318},
  },
  three_quarter: {
    stand: {angles: {}},
    sit: {angles: {thighL: -70, shinL: 70, thighR: -66, shinR: 66, armL: -20, foreArmL: -35, armR: -15, foreArmR: -35}, lower: 0.112},
    wave: {angles: {armL: 160, foreArmL: 15, head: -4}},
    point: {angles: {armL: -95, foreArmL: -5, head: -3}},
    think: {angles: {armL: -30, foreArmL: -125, head: 6}},
    cheer: {angles: {armL: 150, foreArmL: -10, armR: -150, foreArmR: 10, head: -6}},
    ouch: {angles: {spine: 8, head: 10, armL: -30, foreArmL: -100, armR: -25, foreArmR: -100, thighL: -8, shinL: 12}},
    shrug: {angles: {armL: 30, foreArmL: -55, armR: -25, foreArmR: 55, head: 5}},
    hold: {angles: {armL: -30, foreArmL: -60, armR: -15, foreArmR: -60}},
    reach: {angles: {armL: -105, foreArmL: -10, spine: 5}},
    crouch: {
      angles: {thighL: -80, shinL: 110, thighR: -70, shinR: 105, spine: 15, head: -8, armL: -40, foreArmL: -20, armR: -30, foreArmR: -20},
      lower: 0.1452,
    },
    jump: {angles: {armL: 140, armR: -140, thighL: -35, shinL: 60, shinR: 40}, lift: 0.14},
    lookUp: {angles: {head: -16, spine: -3}},
    float: {
      angles: {hips: 9, head: 6, armL: 104, foreArmL: 42, armR: -100, foreArmR: -24, thighL: 23, shinL: -35, thighR: -16, shinR: -51},
      drift: FLOAT_DRIFT,
    },
  },
  side: {
    stand: {angles: {}},
    sit: {angles: {thighL: -88, shinL: 88, thighR: -84, shinR: 84, armL: -25, foreArmL: -35, armR: -20, foreArmR: -35}, lower: 0.1552},
    wave: {angles: {armL: -150, foreArmL: -5, head: -4}},
    point: {angles: {armL: -88, foreArmL: 0, head: -3}},
    think: {angles: {armL: -20, foreArmL: -135, head: 6}},
    cheer: {angles: {armL: -150, foreArmL: 5, armR: -155, foreArmR: -10, head: -8}},
    ouch: {angles: {spine: 12, head: 10, armL: -35, foreArmL: -95, armR: -30, foreArmR: -95, thighL: -12, shinL: 18, thighR: -6, shinR: 12}},
    shrug: {angles: {armL: 8, foreArmL: -75, armR: 5, foreArmR: -75, spine: -2, head: -6}},
    hold: {angles: {armL: -25, foreArmL: -65, armR: -20, foreArmR: -65}},
    reach: {angles: {armL: -110, foreArmL: -10, spine: 8}},
    crouch: {
      angles: {thighL: -105, shinL: 125, thighR: -95, shinR: 120, spine: 22, head: -12, armL: -50, foreArmL: -20, armR: -40, foreArmR: -20},
      lower: 0.1955,
    },
    jump: {angles: {armL: -140, foreArmL: 5, armR: -145, foreArmR: -10, thighL: -45, shinL: 70, thighR: -5, shinR: 45}, lift: 0.14},
    lookUp: {angles: {head: -16, spine: -3}},
    float: {
      angles: {hips: 26, head: -14, armL: -131, foreArmL: 49, armR: 139, foreArmR: -25, thighL: -29, shinL: 53, thighR: 15, shinR: 54},
      drift: FLOAT_DRIFT,
    },
  },
};

/** Pose library of each skeleton; every skeleton has at least `rest`. */
export const POSES: Record<SkeletonName, Record<string, PoseDef>> = {
  humanoid: HUMANOID_POSES,
  quadruped: {
    rest: {angles: {}},
    graze: {angles: {neck: 45, head: 15}},
    alert: {angles: {neck: -20, head: -10}},
    sit: {angles: {hindUpperL: -50, hindUpperR: 50, hindLowerL: 80, hindLowerR: -80}, lower: 0.15},
  },
  bird: {
    rest: {angles: {wingL: 8, wingR: -8}},
    spread: {angles: {wingL: 80, wingR: -80}},
    peck: {angles: {neck: 40, head: 20}},
  },
  fish: {rest: {angles: {}}, turn: {angles: {body: 8, tail: 18, head: -6}}},
  insect: {rest: {angles: {}}, groom: {angles: {legL1: 40, legR1: -40, head: 6}}, spread: {angles: {wingL: 60, wingR: -60}}},
  worm: {rest: {angles: {}}, curl: {angles: {seg2: 25, seg3: 25, seg4: 25, seg5: 25, seg6: 25}}},
};

/** Name of the neutral pose of a skeleton. */
export function restPoseName(skeleton: SkeletonName): string {
  return skeleton === 'humanoid' ? 'stand' : 'rest';
}

// --- cycles -----------------------------------------------------------------------

export type CycleName = (typeof CYCLE_NAMES)[number];

export interface CycleSpec {
  name: CycleName;
  /** Seconds for one full cycle; defaults per cycle. */
  period?: number;
  /** Strength multiplier, 1 = default. */
  amount?: number;
}

const CYCLE_PERIOD: Record<CycleName, number> = {walk: 1, run: 0.6, fly: 0.35, swim: 1.2, crawl: 1.6};

const sin = (turns: number) => Math.sin(turns * 2 * Math.PI);

/** How much of a full stride a turned view shows: the three-quarter view sees the legs swing a little foreshortened. */
const STRIDE_IN_VIEW: Record<Exclude<HumanoidView, 'front'>, number> = {three_quarter: 0.85, side: 1};

/**
 * Bone angles a cycle adds at `seconds`; empty when the skeleton cannot do that cycle. `view` is the
 * view of a humanoid drawing: from the front the legs swing out to the sides; in `three_quarter`
 * and `side` they step forward and back, each arm swinging against the leg of its side, the knee
 * folding only backward while the leg swings through.
 */
export function cycleAngles(skeleton: SkeletonName, cycle: CycleSpec, seconds: number, view?: HumanoidView): Record<string, number> {
  const turns = seconds / (cycle.period ?? CYCLE_PERIOD[cycle.name]);
  const k = cycle.amount ?? 1;
  const out: Record<string, number> = {};
  if (view !== undefined) checkView(skeleton, view);
  if (skeleton === 'humanoid' && view && view !== 'front' && (cycle.name === 'walk' || cycle.name === 'run')) {
    const run = cycle.name === 'run';
    const f = STRIDE_IN_VIEW[view];
    const s = sin(turns);
    const swing = (run ? 42 : 24) * k * f;
    const knee = (run ? 70 : 34) * k * f;
    const arms = (run ? 38 : 18) * k * f;
    out.thighL = -swing * s;
    out.thighR = swing * s;
    // The knee folds while its leg swings forward through the step, and is straight while it carries the body.
    out.shinL = knee * Math.max(0, sin(turns + 0.25));
    out.shinR = knee * Math.max(0, -sin(turns + 0.25));
    out.armL = arms * s;
    out.armR = -arms * s;
    out.foreArmL = run ? -50 * k : 0;
    out.foreArmR = run ? -50 * k : 0;
    out.spine = run ? 8 * k + 3 * k * sin(turns * 2) : 2 * k * sin(turns * 2);
    return out;
  }
  if (skeleton === 'humanoid' && (cycle.name === 'walk' || cycle.name === 'run')) {
    const swing = (cycle.name === 'run' ? 42 : 24) * k;
    const knee = (cycle.name === 'run' ? 70 : 34) * k;
    const arms = (cycle.name === 'run' ? 38 : 18) * k;
    out.thighL = swing * sin(turns);
    out.thighR = -swing * sin(turns);
    out.shinL = knee * Math.max(0, sin(turns + 0.25));
    out.shinR = knee * Math.max(0, -sin(turns + 0.25));
    out.armL = -arms * sin(turns);
    out.armR = -arms * sin(turns);
    out.foreArmL = cycle.name === 'run' ? -50 * k : 0;
    out.foreArmR = cycle.name === 'run' ? 50 * k : 0;
    out.spine = (cycle.name === 'run' ? 8 : 2) * k * sin(turns * 2);
    return out;
  }
  if (skeleton === 'quadruped' && (cycle.name === 'walk' || cycle.name === 'run')) {
    const swing = (cycle.name === 'run' ? 38 : 20) * k;
    out.foreUpperL = swing * sin(turns);
    out.hindUpperR = swing * sin(turns);
    out.foreUpperR = -swing * sin(turns);
    out.hindUpperL = -swing * sin(turns);
    out.foreLowerL = 30 * k * Math.max(0, sin(turns + 0.25));
    out.foreLowerR = 30 * k * Math.max(0, -sin(turns + 0.25));
    out.hindLowerL = 30 * k * Math.max(0, -sin(turns + 0.25));
    out.hindLowerR = 30 * k * Math.max(0, sin(turns + 0.25));
    out.head = 4 * k * sin(turns * 2);
    return out;
  }
  if (cycle.name === 'fly' && (skeleton === 'bird' || skeleton === 'insect')) {
    const flap = (skeleton === 'bird' ? 55 : 40) * k;
    out.wingL = flap * sin(turns);
    out.wingR = -flap * sin(turns);
    return out;
  }
  if (cycle.name === 'swim' && skeleton === 'fish') {
    out.body = 5 * k * sin(turns);
    out.tail = 24 * k * sin(turns - 0.2);
    out.head = -3 * k * sin(turns);
    out.finL = 14 * k * sin(turns * 2);
    out.finR = -14 * k * sin(turns * 2);
    return out;
  }
  if (cycle.name === 'crawl' && skeleton === 'worm') {
    for (let i = 1; i <= SEGMENTS; i += 1) out[`seg${i}`] = 14 * k * sin(turns - i * 0.12);
    return out;
  }
  if (cycle.name === 'crawl' && skeleton === 'insect') {
    for (const side of ['L', 'R'] as const) {
      const m = side === 'L' ? 1 : -1;
      [1, 2, 3].forEach((n, i) => {
        out[`leg${side}${n}`] = m * 22 * k * sin(turns + (i % 2 === 0 ? 0 : 0.5) + (side === 'R' ? 0.5 : 0));
      });
    }
    return out;
  }
  return out;
}

// --- two-bone IK ------------------------------------------------------------------

export type P2 = [number, number];

const deg = (rad: number) => (rad * 180) / Math.PI;

/** Joints of a limb in the drawing's rest pose, in drawing coordinates. */
export interface LimbJoints {
  root: P2;
  mid: P2;
  tip: P2;
}

/**
 * Rotations (degrees) of the upper bone and of the lower bone, relative to
 * the upper one, that bring the tip of a two-bone limb to `target`. A target
 * beyond the limb's reach is stretched toward as far as it goes; one closer
 * than the folded limb can get is met at the closest reach. `bend` (+1 or -1)
 * picks which way the middle joint points.
 */
export function ikTwoBone(joints: LimbJoints, target: P2, bend: 1 | -1 = 1): {upper: number; lower: number} {
  const u0: P2 = [joints.mid[0] - joints.root[0], joints.mid[1] - joints.root[1]];
  const f0: P2 = [joints.tip[0] - joints.mid[0], joints.tip[1] - joints.mid[1]];
  const l1 = Math.hypot(u0[0], u0[1]);
  const l2 = Math.hypot(f0[0], f0[1]);
  if (l1 < 1e-6 || l2 < 1e-6) throw new Error('Khớp trùng nhau: xương có độ dài 0');
  const t: P2 = [target[0] - joints.root[0], target[1] - joints.root[1]];
  const reach = Math.hypot(t[0], t[1]);
  const d = Math.min(l1 + l2 - 1e-6, Math.max(Math.abs(l1 - l2) + 1e-6, reach));
  const toTarget = Math.atan2(t[1], t[0]);
  const cosShoulder = (l1 * l1 + d * d - l2 * l2) / (2 * l1 * d);
  const shoulder = toTarget + bend * Math.acos(Math.max(-1, Math.min(1, cosShoulder)));
  const elbow: P2 = [l1 * Math.cos(shoulder), l1 * Math.sin(shoulder)];
  const aim: P2 = [d * Math.cos(toTarget), d * Math.sin(toTarget)];
  const foreWorld = Math.atan2(aim[1] - elbow[1], aim[0] - elbow[0]);
  const upper = deg(shoulder - Math.atan2(u0[1], u0[0]));
  const lower = deg(foreWorld - Math.atan2(f0[1], f0[0])) - upper;
  return {upper: wrap180(upper), lower: wrap180(lower)};
}

/** `point` turned by `degrees` around `pivot`, clockwise on screen. */
export function rotateAbout(point: P2, pivot: P2, degrees: number): P2 {
  const a = (degrees * Math.PI) / 180;
  const dx = point[0] - pivot[0];
  const dy = point[1] - pivot[1];
  return [pivot[0] + dx * Math.cos(a) - dy * Math.sin(a), pivot[1] + dx * Math.sin(a) + dy * Math.cos(a)];
}

/**
 * Position of the middle joint of a two-bone limb of lengths `l1` and `l2`
 * whose root is at `root` and whose tip must reach `target`; the tip is
 * stretched toward the target when it is out of reach. `bend` picks the side.
 */
export function elbowPosition(root: P2, target: P2, l1: number, l2: number, bend: 1 | -1 = 1): P2 {
  const t: P2 = [target[0] - root[0], target[1] - root[1]];
  const reach = Math.hypot(t[0], t[1]);
  const d = Math.min(l1 + l2 - 1e-6, Math.max(Math.abs(l1 - l2) + 1e-6, reach));
  const cosShoulder = (l1 * l1 + d * d - l2 * l2) / (2 * l1 * d);
  const a = Math.atan2(t[1], t[0]) + bend * Math.acos(Math.max(-1, Math.min(1, cosShoulder)));
  return [root[0] + l1 * Math.cos(a), root[1] + l1 * Math.sin(a)];
}

/** `angle` folded into (-180, 180]. */
export function wrap180(angle: number): number {
  const a = ((((angle + 180) % 360) + 360) % 360) - 180;
  return a === -180 ? 180 : a;
}

// --- motion over time ----------------------------------------------------------------

/** A pose reached at a moment of the shot. */
export interface RigAction {
  /** Moment as a fraction of the shot, 0..1. */
  at: number;
  pose: string;
  /** Fraction of the shot the pose is held after it is reached. */
  hold?: number;
}

const WIND_UP = 0.15;
const WIND_UP_DEPTH = 0.08;
const OVERSHOOT = 1.15;
/** Frames by which each level of the bone tree trails its parent. */
const DRAG_FRAMES = 2;

/** Ease with a small step back before moving off and a little overshoot on arrival. */
export function easeAction(p: number): number {
  if (p <= 0) return 0;
  if (p >= 1) return 1;
  if (p < WIND_UP) return -WIND_UP_DEPTH * Math.sin((Math.PI * p) / WIND_UP);
  const q = (p - WIND_UP) / (1 - WIND_UP);
  const c1 = OVERSHOOT;
  const c3 = c1 + 1;
  return 1 + c3 * Math.pow(q - 1, 3) + c1 * Math.pow(q - 1, 2);
}

/** A view is only for the humanoid skeleton, and must be one of its views. */
function checkView(skeleton: SkeletonName, view: HumanoidView): void {
  if (skeleton !== 'humanoid') throw new Error(`view chỉ dùng cho bộ xương humanoid, không dùng cho ${skeleton}`);
  if (!(view in HUMANOID_VIEW_POSES)) throw new Error(`Bộ xương humanoid không có góc "${String(view)}" (có: ${Object.keys(HUMANOID_VIEW_POSES).join(', ')})`);
}

/** The pose library a skeleton uses: a humanoid's in `view` when given, else the skeleton's own. */
function libraryOf(skeleton: SkeletonName, view?: HumanoidView): Record<string, PoseDef> {
  if (view === undefined) return POSES[skeleton];
  checkView(skeleton, view);
  return HUMANOID_VIEW_POSES[view];
}

function poseOf(skeleton: SkeletonName, name: string, view?: HumanoidView): PoseDef {
  const library = libraryOf(skeleton, view);
  const pose = library[name];
  if (!pose) throw new Error(`Dáng "${name}" không có ở bộ xương ${skeleton}${view ? ` góc ${view}` : ''} (có: ${Object.keys(library).join(', ')})`);
  return pose;
}

/** A pose's own fields between two poses: angles, drop, lift, sway and foreshortening, at `e` from `a` to `b`. */
export interface BlendedPose {
  angles: Record<string, number>;
  lower: number;
  lift: number;
  drift: Record<string, number>;
  foreshorten: number;
}

/** One pose's angles for every bone of the skeleton, 0 where the pose does not say. */
function fullAngles(skeleton: SkeletonName, pose: PoseDef): Record<string, number> {
  return Object.fromEntries(Object.keys(SKELETONS[skeleton]).map((b) => [b, pose.angles[b] ?? 0]));
}

function blend(a: PoseDef, b: PoseDef, e: number, skeleton: SkeletonName): BlendedPose {
  const fa = fullAngles(skeleton, a);
  const fb = fullAngles(skeleton, b);
  const angles = Object.fromEntries(Object.keys(fa).map((k) => [k, fa[k] + (fb[k] - fa[k]) * e]));
  const da = fullAngles(skeleton, {angles: a.drift ?? {}});
  const db = fullAngles(skeleton, {angles: b.drift ?? {}});
  const drift = Object.fromEntries(Object.keys(da).map((k) => [k, da[k] + (db[k] - da[k]) * e]));
  const mix = (x = 0, y = 0) => x + (y - x) * e;
  return {angles, lower: mix(a.lower, b.lower), lift: mix(a.lift, b.lift), drift, foreshorten: mix(a.foreshorten, b.foreshorten)};
}

/**
 * Pose at fraction `t` of the shot: `base` until the first action, then each action in turn. `view`
 * picks a humanoid's pose library of that view.
 */
export function poseAt(skeleton: SkeletonName, base: string, actions: RigAction[], t: number, view?: HumanoidView): BlendedPose {
  const sorted = [...actions].sort((x, y) => x.at - y.at);
  let from = poseOf(skeleton, base, view);
  let fromEnd = 0;
  for (const action of sorted) {
    const to = poseOf(skeleton, action.pose, view);
    const reachedAt = action.at;
    if (t < reachedAt) {
      const span = Math.max(1e-6, reachedAt - fromEnd);
      return blend(from, to, easeAction((t - fromEnd) / span), skeleton);
    }
    from = to;
    fromEnd = reachedAt + (action.hold ?? 0);
    if (t < fromEnd) return blend(from, from, 0, skeleton);
  }
  return blend(from, from, 0, skeleton);
}

/** Specification of a rig's motion. */
export interface RigMotion {
  skeleton: SkeletonName;
  pose?: string;
  actions?: RigAction[];
  cycle?: CycleSpec;
  /** Shot length in frames; required when `actions` is given. */
  duration?: number;
  /** Moves from `pose` toward another pose: `t` 0 = `pose`, 1 = `pose.to`. */
  blendTo?: {pose: string; t: number};
  /** Idle breathing and head drift; off for a held frame. */
  still?: boolean;
  /** View of a humanoid drawing: its poses and cycles are those of that view. Only for `humanoid`. */
  view?: HumanoidView;
}

/** Everything the rig puts on the drawing at one frame. */
export interface RigFrame {
  angles: Record<string, number>;
  lower: number;
  lift: number;
  /** Vertical squash of the whole figure just after a landing, 1 = none. */
  squash: number;
  breath: number;
  /** Share by which the thighs point at the viewer (see `PoseDef.foreshorten`). */
  foreshorten: number;
}

const LANDING_SQUASH = 0.07;
const LANDING_FRAMES = 6;

/** The angles of every bone at `frame`, with trailing child bones, cycles and breathing. */
export function solveRig(motion: RigMotion, frame: number, fps: number): RigFrame {
  const {skeleton, actions = [], cycle, still = false, view} = motion;
  if (view !== undefined) checkView(skeleton, view);
  const base = motion.pose ?? restPoseName(skeleton);
  if (actions.length > 0 && !motion.duration) throw new Error('Rig có actions thì phải có duration (số khung của shot)');
  const tree = SKELETONS[skeleton];
  const duration = motion.duration ?? 1;
  const blendTo = motion.blendTo;
  const at = (f: number) =>
    blendTo
      ? blend(poseOf(skeleton, base, view), poseOf(skeleton, blendTo.pose, view), Math.max(0, Math.min(1, blendTo.t)), skeleton)
      : poseAt(skeleton, base, actions, Math.max(0, Math.min(1, f / duration)), view);

  const angles: Record<string, number> = {};
  for (const bone of Object.keys(tree)) {
    const lagged = at(frame - DRAG_FRAMES * boneDepth(tree, bone));
    angles[bone] = lagged.angles[bone];
  }
  const now = at(frame);
  if (cycle) {
    const add = cycleAngles(skeleton, cycle, frame / fps, view);
    for (const [bone, value] of Object.entries(add)) if (bone in angles) angles[bone] += value;
  }
  if (!still) {
    const bones = Object.keys(tree);
    bones.forEach((bone, i) => {
      const amplitude = now.drift[bone] ?? 0;
      if (amplitude !== 0) angles[bone] += amplitude * sin(frame / fps / DRIFT_PERIOD + i / bones.length);
    });
  }
  const breath = still ? 0 : sin(frame / fps / 3.2);
  if (!still) {
    const chest = skeleton === 'humanoid' ? 'spine' : Object.keys(tree)[0];
    angles[chest] += breath * 0.8;
  }
  let squash = 1;
  for (let k = 0; k < LANDING_FRAMES; k += 1) {
    const before = at(frame - k - 1).lift;
    const after = at(frame - k).lift;
    if (before - after > 0.004 && after < 0.01) {
      squash = 1 - LANDING_SQUASH * (1 - k / LANDING_FRAMES);
      break;
    }
  }
  return {angles, lower: now.lower, lift: now.lift, squash, breath, foreshorten: now.foreshorten};
}

// --- Rig and Bone components -------------------------------------------------------------

interface RigContextValue {
  skeleton: SkeletonName;
  frame: RigFrame;
  parent: string | null;
  declared: Set<string>;
  mood: Mood;
  blinkPhase: number;
  still: boolean;
}

const RigContext = React.createContext<RigContextValue | null>(null);

export type Mood = (typeof MOODS)[number];

export interface RigProps extends Omit<RigMotion, 'duration'> {
  /** Shot length in frames, for `actions`. */
  duration?: number;
  /** Two-bone IK: bring the tip of one arm to a point of the drawing. */
  reach?: ReachSpec;
  /** Turn the head toward a point of the drawing. */
  lookAt?: {to: P2; head: P2};
  mood?: Mood;
  /** Height of the drawing in its own units; `lower` and `lift` are shares of it. */
  height: number;
  children: React.ReactNode;
}

/** Reaching with a limb. */
export interface ReachSpec {
  /** The pair of bones: `armR` + `foreArmR`, `armL` + `foreArmL`. */
  limb: 'R' | 'L';
  to: P2;
  /** Rest-pose joints of that arm in the drawing. */
  joints: LimbJoints;
  /** 0 = pose as is, 1 = fully reaching. */
  amount?: number;
  bend?: 1 | -1;
}

const HEAD_LOOK_LIMIT = 30;
const HEAD_LOOK_SOFTNESS = 100;

/**
 * Head angle that turns toward `to` from `head`, capped. Seen from the front the head tilts toward
 * the side the point is on; in a turned view (`three_quarter`, `side`, facing right) it nods down
 * toward a point below and tips back toward a point above.
 */
export function lookAngle(head: P2, to: P2, view?: HumanoidView): number {
  const dx = to[0] - head[0];
  const dy = to[1] - head[1];
  const turned = view !== undefined && view !== 'front';
  const a = turned ? deg(Math.atan2(dy, Math.abs(dx) + HEAD_LOOK_SOFTNESS)) : deg(Math.atan2(dx, Math.abs(dy) + HEAD_LOOK_SOFTNESS));
  return Math.max(-HEAD_LOOK_LIMIT, Math.min(HEAD_LOOK_LIMIT, a));
}

/**
 * A skeleton around a drawing made of `<Bone>`s. All bones of the skeleton
 * must be declared; a missing one is an error, so a drawing cannot silently
 * lose a limb.
 */
export function Rig(props: RigProps) {
  const {skeleton, reach, lookAt, mood = 'neutral', height, children, still = false} = props;
  const frameNo = useCurrentFrame();
  const {fps} = useVideoConfig();
  const solved = solveRig(props, frameNo, fps);
  const angles = {...solved.angles};
  if (reach) {
    const amount = reach.amount ?? 1;
    const ik = ikTwoBone(reach.joints, reach.to, reach.bend ?? 1);
    const upper = `arm${reach.limb}`;
    const lower = `foreArm${reach.limb}`;
    if (!(upper in angles)) throw new Error(`reach cần xương ${upper}, bộ xương ${skeleton} không có`);
    angles[upper] += (ik.upper - angles[upper]) * amount;
    angles[lower] += (ik.lower - angles[lower]) * amount;
  }
  if (lookAt && 'head' in angles) angles.head = lookAngle(lookAt.head, lookAt.to, props.view);

  const declared = React.useMemo(() => new Set<string>(), []);
  declared.clear();
  const blinkPhase = React.useMemo(() => Math.abs(Math.round(height * 7)) % 97, [height]);
  const required = Object.keys(SKELETONS[skeleton]);
  React.useLayoutEffect(() => {
    const missing = required.filter((bone) => !declared.has(bone));
    if (missing.length > 0) throw new Error(`Rig ${skeleton} thiếu xương: ${missing.join(', ')}`);
  });

  const dy = (solved.lower - solved.lift) * height;
  return (
    <RigContext.Provider
      value={{skeleton, frame: {...solved, angles}, parent: null, declared, mood, blinkPhase, still}}
    >
      <g transform={`translate(0 ${dy}) translate(0 ${height}) scale(1 ${solved.squash}) translate(0 ${-height})`}>{children}</g>
    </RigContext.Provider>
  );
}

/**
 * A bone: everything inside turns around `pivot` (in the drawing's units) by
 * the angle the rig computed for `name`. Bones nest like the skeleton tree:
 * `foreArmR` goes inside `armR`.
 */
export function Bone({name, pivot, children}: {name: string; pivot: P2; children?: React.ReactNode}) {
  const rig = React.useContext(RigContext);
  if (!rig) throw new Error(`<Bone name="${name}"> phải nằm trong <Rig>`);
  const tree = SKELETONS[rig.skeleton];
  if (!(name in tree)) throw new Error(`Xương "${name}" không có ở bộ xương ${rig.skeleton} (có: ${Object.keys(tree).join(', ')})`);
  if (tree[name] !== rig.parent) {
    throw new Error(`Xương "${name}" phải nằm trong xương "${tree[name] ?? 'Rig (gốc)'}", không phải "${rig.parent ?? 'Rig (gốc)'}"`);
  }
  rig.declared.add(name);
  const angle = rig.frame.angles[name] ?? 0;
  return (
    <RigContext.Provider value={{...rig, parent: name}}>
      <g data-cf-bone={name} transform={`rotate(${angle} ${pivot[0]} ${pivot[1]})`}>
        {children}
      </g>
    </RigContext.Provider>
  );
}

// --- expression ----------------------------------------------------------------------------

/** Mood and blink state of a face: the rig's when inside a `Rig`, else the `mood` prop. */
function useFace(mood: Mood | undefined, phase: number | undefined, still: boolean | undefined): {mood: Mood; blinkPhase: number; still: boolean} {
  const rig = React.useContext(RigContext);
  return {mood: mood ?? rig?.mood ?? 'neutral', blinkPhase: phase ?? rig?.blinkPhase ?? 0, still: still ?? rig?.still ?? false};
}

/** Overrides for a face drawn outside a `Rig`: the mood, and the blink phase and stillness of the figure. */
export interface FaceProps {
  mood?: Mood;
  phase?: number;
  still?: boolean;
}

const BLINK_PERIOD = 96;
const BLINK_FRAMES = 5;

/** Screen sides (-1 left, 1 right) a face pair draws: both, or the one `only` names. */
function faceSides(only: FaceSide | undefined): (-1 | 1)[] {
  if (only === undefined) return [-1, 1];
  if (only !== 'L' && only !== 'R') throw new Error(`only của mắt/lông mày phải là 'L' hoặc 'R', không phải "${String(only)}"`);
  return [only === 'L' ? -1 : 1];
}

/** Whether the eyes are closed at this frame of a blink cycle that is offset per figure. */
export function isBlinking(frame: number, phase: number, still: boolean): boolean {
  return !still && (frame + phase) % BLINK_PERIOD < BLINK_FRAMES;
}

/** One side of a face pair: `L` is the one on the left of the screen. A face turned away shows only one. */
export type FaceSide = 'L' | 'R';

/**
 * A pair of eyes centred on (`cx`, `cy`), `gap` apart; closed while blinking, arcs when happy.
 * `only` draws just that eye, at its place in the pair.
 */
export function Eyes({cx, cy, gap, size = 5, mood, phase, still, only}: FaceProps & {cx: number; cy: number; gap: number; size?: number; only?: FaceSide}) {
  const rig = useFace(mood, phase, still);
  const frame = useCurrentFrame();
  const ink = currentKit().ink;
  const closed = isBlinking(frame, rig.blinkPhase, rig.still);
  const happy = rig.mood === 'happy';
  const surprised = rig.mood === 'surprised';
  return (
    <g>
      {faceSides(only).map((side) => {
        const x = cx + (side * gap) / 2;
        if (closed || happy) {
          const up = happy && !closed ? -1 : 1;
          return (
            <path key={side} d={`M${x - size} ${cy} Q${x} ${cy + size * up} ${x + size} ${cy}`} stroke={ink} strokeWidth={size * 0.7} strokeLinecap="round" fill="none" />
          );
        }
        return <circle key={side} cx={x} cy={cy} r={surprised ? size * 1.15 : size * 0.8} fill={ink} />;
      })}
    </g>
  );
}

/** Eyebrows over eyes at (`cx`, `cy`), `gap` apart, tilted by mood; `only` draws just that brow. */
export function Brows({cx, cy, gap, size = 7, mood, only}: FaceProps & {cx: number; cy: number; gap: number; size?: number; only?: FaceSide}) {
  const rig = useFace(mood, undefined, undefined);
  const ink = currentKit().ink;
  // Positive tilt lifts the inner ends (sad, worried), negative lowers them (angry); `lift` raises both brows.
  const tilt: Record<Mood, number> = {neutral: 0, happy: 2, sad: 5, worried: 6, surprised: 2, pain: 5, angry: -6};
  const lift: Partial<Record<Mood, number>> = {surprised: -7, happy: -3};
  const t = tilt[rig.mood];
  const sides = faceSides(only);
  cy += lift[rig.mood] ?? 0;
  return (
    <g stroke={ink} strokeWidth={size * 0.4} strokeLinecap="round" fill="none">
      {sides.includes(-1) ? <path d={`M${cx - gap / 2 - size} ${cy + t} L${cx - gap / 2 + size} ${cy - t}`} /> : null}
      {sides.includes(1) ? <path d={`M${cx + gap / 2 - size} ${cy - t} L${cx + gap / 2 + size} ${cy + t}`} /> : null}
    </g>
  );
}

/** A mouth at (`cx`, `cy`) shaped by mood; opens and closes while `talking`. */
export function Mouth({cx, cy, width = 18, talking = false, mood}: FaceProps & {cx: number; cy: number; width?: number; talking?: boolean}) {
  const rig = useFace(mood, undefined, undefined);
  const frame = useCurrentFrame();
  const ink = currentKit().ink;
  const open = talking ? Math.abs(Math.sin(frame / 3)) : 0;
  const curve: Record<Mood, number> = {neutral: 0, happy: 0.5, sad: -0.4, worried: -0.2, surprised: 0, pain: -0.5, angry: -0.3};
  if (talking || rig.mood === 'surprised') {
    const h = (rig.mood === 'surprised' ? 0.7 : 0.2 + open * 0.6) * width * 0.5;
    return <ellipse cx={cx} cy={cy} rx={width * 0.32} ry={h} fill={ink} />;
  }
  const c = curve[rig.mood] * width * 0.5;
  return <path d={`M${cx - width / 2} ${cy} Q${cx} ${cy + c * 2} ${cx + width / 2} ${cy}`} stroke={ink} strokeWidth={width * 0.14} strokeLinecap="round" fill="none" />;
}

// --- machines ----------------------------------------------------------------------------------

export type PartMotion = (typeof PART_MOTIONS)[number];
export type MechanismView = (typeof MECHANISM_VIEWS)[number];

interface MechanismContextValue {
  view: MechanismView;
  seconds: number;
}

const MechanismContext = React.createContext<MechanismContextValue | null>(null);

/** Distance an exploded part moves from its place, as a multiple of `explode` units. */
const EXPLODE_STEP = 1;

/** Position and angle of a part at `seconds`, for the motion it declares. */
export function partTransform(
  motion: PartMotion,
  pivot: P2,
  seconds: number,
  opts: {speed?: number; angle?: number; offset?: P2},
): string {
  if (motion === 'rotate') return `rotate(${(opts.speed ?? 360) * seconds} ${pivot[0]} ${pivot[1]})`;
  if (motion === 'hinge') {
    const range = opts.angle ?? 30;
    return `rotate(${range * (0.5 + 0.5 * sin(seconds / 2))} ${pivot[0]} ${pivot[1]})`;
  }
  if (motion === 'slide') {
    const [ox, oy] = opts.offset ?? [0, 0];
    const k = 0.5 + 0.5 * sin(seconds / 2);
    return `translate(${ox * k} ${oy * k})`;
  }
  return '';
}

// --- parts driven from outside the drawing --------------------------------------------------------

/**
 * How the shot builder poses one named `<Part>` at the current frame. Shifts are shares of the drawing's
 * longer edge (x to the right, y down); `rotate` is degrees clockwise on screen; `scale`, `rotate` and the
 * deform turn around the Part's own `pivot`. Deform: `stretch` > 0 makes the part taller and narrower
 * (area kept), `skewX` > 0 moves its top edge to the right of its bottom edge, `skewY` > 0 lifts its right
 * edge above its left edge.
 */
export interface PartPose {
  dx: number;
  dy: number;
  rotate: number;
  scale: number;
  opacity: number;
  stretch: number;
  skewX: number;
  skewY: number;
}

/** The pose a Part takes when nothing drives it: where the drawing put it. */
export const REST_PART_POSE: PartPose = {dx: 0, dy: 0, rotate: 0, scale: 1, opacity: 1, stretch: 0, skewX: 0, skewY: 0};

/**
 * What drives Parts from outside a drawing. `pose` returns the pose of the Part `name`, or `null` for a
 * Part the builder leaves alone (it keeps its own `motion`); `drawn` is told every driven Part that was
 * drawn, so the builder can refuse a shot whose driven Part never appeared.
 */
export interface PartControl {
  pose(name: string): PartPose | null;
  drawn(name: string): void;
}

const PartControlContext = React.createContext<PartControl | null>(null);

/**
 * Drives the `<Part>`s of the drawings inside it. Without it every Part moves only by its own `motion`,
 * exactly as the drawing declares; with it a driven Part drops its own `motion` for the whole shot.
 */
export function PartControlProvider({control, children}: {control: PartControl; children: React.ReactNode}) {
  return <PartControlContext.Provider value={control}>{children}</PartControlContext.Provider>;
}

/**
 * Linear part of a deform as an SVG/CSS matrix `[a, b, c, d]` (x' = a·x + c·y, y' = b·x + d·y): vertical
 * stretch by `1 + stretch` with the width divided by the same factor, then the shears `skewX` (x' = x − k·y,
 * so with y down the top edge moves right) and `skewY` (y' = y − k·x, so the right edge moves up).
 */
export function deformLinear(stretch: number, skewX: number, skewY: number): [number, number, number, number] {
  const tall = 1 + stretch;
  if (tall <= 0) throw new Error(`stretch ${stretch} flattens the shape to nothing`);
  return [(1 + skewX * skewY) / tall, -skewY * tall, -skewX / tall, tall];
}

/** SVG transform of a driven Part around `pivot`, its shifts measured on a drawing whose longer edge is `long`. */
export function partPoseTransform(pose: PartPose, pivot: P2, long: number): string {
  const [a, b, c, d] = deformLinear(pose.stretch, pose.skewX, pose.skewY);
  const s = pose.scale;
  return `translate(${pose.dx * long} ${pose.dy * long}) translate(${pivot[0]} ${pivot[1]}) rotate(${pose.rotate}) `
    + `matrix(${a * s} ${b * s} ${c * s} ${d * s} 0 0) translate(${-pivot[0]} ${-pivot[1]})`;
}

/**
 * A machine made of `<Part>`s. `view` shows it whole (`outside`), with the
 * parts marked `inside` revealed and the casing parts hidden (`cutaway`), or
 * with every part moved apart along its `explode` direction (`exploded`).
 */
export function Mechanism({view = 'outside', children}: {view?: MechanismView; children: React.ReactNode}) {
  const frame = useCurrentFrame();
  const {fps} = useVideoConfig();
  return <MechanismContext.Provider value={{view, seconds: frame / fps}}>{children}</MechanismContext.Provider>;
}

/**
 * One part of a machine. `motion` says how it moves (rotate: `speed` deg/s
 * around `pivot`; hinge: swings up to `angle` deg; slide: travels `offset`).
 * `inside` marks parts that show only in the cut-away; `casing` marks parts
 * that the cut-away removes. `explode` is the direction the part moves in the
 * exploded view, in drawing units. Inside a `PartControlProvider` that drives `name`, the provider's pose
 * replaces `motion`.
 */
export function Part({
  name,
  pivot = [0, 0],
  motion = 'none',
  speed,
  angle,
  offset,
  inside = false,
  casing = false,
  explode = [0, 0],
  children,
}: {
  name: string;
  pivot?: P2;
  motion?: PartMotion;
  speed?: number;
  angle?: number;
  offset?: P2;
  inside?: boolean;
  casing?: boolean;
  explode?: P2;
  children?: React.ReactNode;
}) {
  const machine = React.useContext(MechanismContext);
  const control = React.useContext(PartControlContext);
  const figure = useFigureFrame();
  if (!machine) throw new Error(`<Part name="${name}"> phải nằm trong <Mechanism>`);
  if (inside && casing) throw new Error(`Bộ phận "${name}" không thể vừa nằm trong vừa là vỏ`);
  const pose = control ? control.pose(name) : null;
  if (pose) control?.drawn(name);
  const {view, seconds} = machine;
  if (view === 'outside' && inside) return null;
  if (view === 'cutaway' && casing) return null;
  let move = partTransform(motion, pivot, seconds, {speed, angle, offset});
  let opacity: number | undefined;
  if (pose) {
    if (!figure && (pose.dx !== 0 || pose.dy !== 0)) {
      throw new Error(`<Part name="${name}"> được dời nhưng không nằm trong một Figure: không biết cạnh dài của hình`);
    }
    move = partPoseTransform(pose, pivot, figure ? Math.max(figure.vw, figure.vh) : 1);
    opacity = pose.opacity;
  }
  const apart = view === 'exploded' ? `translate(${explode[0] * EXPLODE_STEP} ${explode[1] * EXPLODE_STEP})` : '';
  return (
    <g data-cf-part={name} transform={`${apart} ${move}`.trim()} opacity={opacity}>
      {children}
    </g>
  );
}
