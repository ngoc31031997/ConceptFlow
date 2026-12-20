// Kit test fixture, not product code: an astronaut written the way a drawing asset dresses the kit's
// `Person` with `<Wear>` pieces, after the prototype's astronaut (prototype/person.js, astro.html).
// It imports only what a drawing may import, so the preview renderer draws it as it would an asset.
import React from 'react';
import {
  Person,
  Wear,
  puffPoints,
  shadeOf,
  smoothPath,
  taperPath,
  type FigureProps,
  type PersonPose,
  type PersonView,
} from './conceptflow-mini/illustration';
import {Shape} from './conceptflow-mini/material';

type State = 'stand' | 'float' | 'walk' | 'stretch';

const SUIT = '#F2F5FA';
const TRIM = '#91A8C4';
const PACK = '#C9D3E2';
const VISOR = '#63DCEB';
const BOOT = '#5E7896';
const GOLD = '#F4C66A';
const LIGHTS = ['#F4C66A', '#63DCEB', '#77C9A5'];
/** How far the suit stands out from the body, in body units. */
const PAD = 5;
/** Gloves and boots are a little bigger than the bare hand and shoe. */
const GLOVE = 1.18;
const BOOT_SCALE = 1.22;
const HELMET_R = 64;

const STATES: Record<State, {pose: PersonPose; stretch: number}> = {
  stand: {pose: 'stand', stretch: 0},
  float: {pose: 'float', stretch: 0},
  walk: {pose: 'walk', stretch: 0},
  stretch: {pose: 'float', stretch: 0.5},
};

/** Backpack [x, y, w, h] per view; drawn behind the torso. */
const PACK_BOX: Record<PersonView, [number, number, number, number]> = {
  front: [-58, -168, 116, 118],
  three_quarter: [-70, -166, 66, 118],
  side: [-66, -164, 44, 116],
};
/** Chest panel [x, y, w, h] per view. */
const PANEL: Record<PersonView, [number, number, number, number]> = {
  front: [-20, -118, 40, 28],
  three_quarter: [-2, -118, 30, 28],
  side: [8, -118, 14, 26],
};
/** How far the helmet sits toward the face, per view. */
const HELMET_SHIFT: Record<PersonView, number> = {front: 0, three_quarter: 3, side: 4};

/** A rectangle with rounded corners of radius `r`, as a path. */
function roundRect(x: number, y: number, w: number, h: number, r: number): string {
  return `M${x + r},${y}h${w - 2 * r}a${r},${r} 0 0 1 ${r},${r}v${h - 2 * r}a${r},${r} 0 0 1 ${-r},${r}h${-(w - 2 * r)}a${r},${r} 0 0 1 ${-r},${-r}v${-(h - 2 * r)}a${r},${r} 0 0 1 ${r},${-r}Z`;
}

/** A ring of outer radius `r` and width `w` around (cx, cy), as a path with a hole. */
function ringPath(cx: number, cy: number, r: number, w: number): string {
  const i = r - w;
  return `M${cx - r},${cy}A${r},${r} 0 1 1 ${cx + r},${cy}A${r},${r} 0 1 1 ${cx - r},${cy}ZM${cx - i},${cy}A${i},${i} 0 1 0 ${cx + i},${cy}A${i},${i} 0 1 0 ${cx - i},${cy}Z`;
}

/** An astronaut in a puffed white suit, helmet, backpack, gloves, boots and a gold watch on the near wrist. */
export function Astronaut({angle = 'front', state = 'stand', ...fig}: FigureProps & {angle?: PersonView; state?: State}) {
  const look = STATES[state] ?? STATES.stand;
  return (
    <Person {...fig} view={angle} pose={look.pose} stretch={look.stretch} shirt={SUIT} pants={SUIT} shoe={BOOT}>
      <Wear slot="back">
        {(b) => {
          const [x, y, w, h] = PACK_BOX[b.view];
          return <Shape material="plastic" color={PACK} d={roundRect(x, y, w, h, 16)} />;
        }}
      </Wear>
      <Wear slot="torso" replace>
        {(b) => {
          const [x, y, w, h] = PANEL[b.view];
          const n = b.view === 'side' ? 1 : 3;
          return (
            <>
              <Shape material="fabric" color={SUIT} d={smoothPath(puffPoints(b.torso, 1.1, [b.joints.neck[0], -70]))} />
              <Shape material="plastic" color={PACK} d={roundRect(x, y, w, h, 5)} />
              {LIGHTS.slice(0, n).map((c, i) => (
                <circle key={c} cx={x + (w / (n + 1)) * (i + 1)} cy={y + h / 2} r={3.6} fill={c} />
              ))}
            </>
          );
        }}
      </Wear>
      <Wear slot="hips" replace>
        {(b) => {
          const pts = puffPoints(b.pants, 1.1, [0, -10]);
          const left = pts[pts.length - 1][0];
          return (
            <>
              <Shape material="fabric" color={SUIT} d={smoothPath(pts)} />
              <Shape material="rubber" color={TRIM} d={roundRect(left + 1, -48, pts[3][0] - left - 2, 10, 5)} />
            </>
          );
        }}
      </Wear>
      <Wear slot="upperArm" replace>
        {(b) => <Shape material="fabric" color={SUIT} d={taperPath([0, 0], [0, b.length], b.r1 + PAD, b.r2 + PAD)} />}
      </Wear>
      <Wear slot="foreArm" replace>
        {(b) => (
          <>
            <Shape material="fabric" color={SUIT} d={taperPath([0, 0], [0, b.length], b.r1 + PAD, b.r2 + PAD)} />
            <Shape material="rubber" color={TRIM} d={taperPath([0, -3], [0, 3], b.r1 + PAD + 0.5, b.r1 + PAD + 0.5)} />
            <Shape material="rubber" color={TRIM} d={taperPath([0, b.length - 7], [0, b.length - 1], b.r2 + PAD + 1.5, b.r2 + PAD + 1.5)} />
          </>
        )}
      </Wear>
      <Wear slot="wrist" side="L">
        {(b) => {
          const face: [number, number] = [b.thumb * (4 + PAD), -14];
          return (
            <>
              <Shape material="metal" color={shadeOf(GOLD, -0.3)} d={taperPath([0, -16.5], [0, -11.5], b.r2 + PAD + 1, b.r2 + PAD + 1)} />
              <Shape material="metal" color={GOLD} ellipse={{cx: face[0], cy: face[1], rx: 6.5, ry: 6.5}} />
              <circle cx={face[0]} cy={face[1]} r={4.2} fill={SUIT} />
              <path d={`M${face[0]},${face[1]}l0,-3M${face[0]},${face[1]}l2.2,1`} stroke={shadeOf(GOLD, -0.55)} strokeWidth={1.1} strokeLinecap="round" fill="none" />
            </>
          );
        }}
      </Wear>
      <Wear slot="hand" replace>
        {(b) => (
          <>
            <g transform={`translate(${b.thumb * 9 * GLOVE} ${6 * GLOVE}) rotate(${90 - 30 * b.thumb})`}>
              <Shape material="rubber" color={shadeOf(TRIM, -0.06)} ellipse={{cx: 0, cy: 0, rx: 5 * GLOVE, ry: 7 * GLOVE}} />
            </g>
            <Shape material="rubber" color={TRIM} ellipse={{cx: 0, cy: 9 * GLOVE, rx: 10 * GLOVE, ry: 12 * GLOVE}} />
          </>
        )}
      </Wear>
      <Wear slot="thigh" replace>
        {(b) => <Shape material="fabric" color={SUIT} d={taperPath([0, 0], [0, b.length], b.r1 + PAD, b.r2 + PAD)} />}
      </Wear>
      <Wear slot="shin" replace>
        {(b) => (
          <>
            <Shape material="fabric" color={SUIT} d={taperPath([0, 0], [0, b.length], b.r1 + PAD, b.r2 + PAD)} />
            <Shape material="rubber" color={TRIM} d={taperPath([0, -3], [0, 3], b.r1 + PAD + 0.5, b.r1 + PAD + 0.5)} />
          </>
        )}
      </Wear>
      <Wear slot="foot" view="front" replace>
        {(b) => <Shape material="rubber" color={BOOT} ellipse={{cx: b.outward * 3, cy: 8 * BOOT_SCALE, rx: 15 * BOOT_SCALE, ry: 11 * BOOT_SCALE}} />}
      </Wear>
      {(['three_quarter', 'side'] as const).map((v) => (
        <Wear key={v} slot="foot" view={v} replace>
          {() => {
            const c: [number, number] = [9, 6 * BOOT_SCALE];
            const soleY = c[1] + 8 * BOOT_SCALE;
            return (
              <>
                <Shape material="rubber" color={BOOT} ellipse={{cx: c[0], cy: c[1], rx: 21 * BOOT_SCALE, ry: 10.5 * BOOT_SCALE}} />
                <Shape material="rubber" color={shadeOf(BOOT, -0.35)} d={taperPath([c[0] - 16 * BOOT_SCALE, soleY], [c[0] + 16 * BOOT_SCALE, soleY], 2.2 * BOOT_SCALE, 2.2 * BOOT_SCALE)} />
              </>
            );
          }}
        </Wear>
      ))}
      <Wear slot="head" layer="under">
        {(b) => (
          <circle cx={b.joints.head[0] + HELMET_SHIFT[b.view]} cy={b.joints.head[1] - 2} r={HELMET_R} fill={shadeOf(VISOR, -0.75)} opacity={0.55} />
        )}
      </Wear>
      <Wear slot="head">
        {(b) => {
          const cx = b.joints.head[0] + HELMET_SHIFT[b.view];
          const cy = b.joints.head[1] - 2;
          const R = HELMET_R;
          return (
            <>
              <circle cx={cx} cy={cy} r={R} fill={VISOR} opacity={0.14} />
              <path
                d={`M${cx - R * 0.62},${cy - R * 0.45}A${R * 0.78},${R * 0.78} 0 0 1 ${cx + R * 0.1},${cy - R * 0.76}`}
                fill="none"
                stroke="#FFFFFF"
                strokeWidth={7}
                strokeLinecap="round"
                opacity={0.55}
              />
              <circle cx={cx + R * 0.48} cy={cy - R * 0.5} r={4} fill="#FFFFFF" opacity={0.6} />
              <Shape material="plastic" color={SUIT} d={ringPath(cx, cy, R, 8)} />
              <Shape
                material="rubber"
                color={TRIM}
                ellipse={{cx: b.joints.neck[0] + (b.view === 'front' ? 0 : 4), cy: b.joints.neck[1] - 6, rx: b.view === 'side' ? 30 : 40, ry: 13}}
              />
            </>
          );
        }}
      </Wear>
    </Person>
  );
}
