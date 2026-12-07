/**
 * conceptflow-mini/shot — the deterministic shot builder: one shot of the motion spec as a scene.
 *
 * The first frame of a shot is its storyboard frame: the same layout as the storyboard frame (`stage`), the
 * asset components from the files locked at the asset production step, the same backdrop and labels. From
 * there each track moves its asset or one of the asset's `<Part>`s as `timeline` computes. Transforms of a
 * whole asset wrap the component, so they work whatever props it takes; Parts are driven through the kit's
 * `PartControlProvider`. Nothing here draws a shape of its own and nothing is free code: the shot is a pure
 * function of its input props and the frame number, so the same input renders the same video.
 *
 * The stage is 1280x720; the whole stage is scaled evenly to the video's size. Labels follow their target's
 * position and opacity but never turn, scale or deform. The backdrop stands still; there is no camera move.
 * See ADR-0063.
 */
import React from 'react';
import {AbsoluteFill, continueRender, delayRender, getInputProps, Sequence, useCurrentFrame, useVideoConfig} from 'remotion';
import {LookProvider} from './film';
import {currentKit} from './kits';
import type {BackdropInput} from './scene';
import {Scene} from './scene';
import {PartControlProvider, type PartControl} from './skeleton';
import {
  CAMERA_SCALE,
  checkAngle,
  checkState,
  drawingComponent,
  FRAME_SIZE,
  LABEL_STYLES,
  labelStyle,
  layoutBox,
  measureBox,
  MEASURE_ANCHOR,
  MEASURE_SIZE,
  placeLabel,
  POSITIONS,
  type CameraView,
  type FrameBox,
  type FramePosition,
  type Label,
  type LabelSize,
  type LaidOut,
  type UnitBox,
} from './stage';
import {assetPoseAt, cssMatrix, partPoseAt, type AssetPose, type ShotTrack} from './timeline';

/** One asset on the stage at the start of the shot. */
export interface ShotPlacement {
  asset_id: string;
  /** CommonJS output of esbuild for the asset's locked TSX. */
  js: string;
  /** Exported component name. */
  name: string;
  position: FramePosition;
  tier?: string;
  angle?: string;
  state?: string;
  /** `storyboard` (placed by the approved frame) or `timeline` (placed by the shot's timeline). */
  source?: string;
}

/** Input props of the `shot` composition. */
export interface ShotSceneProps {
  background: {color: string; backdrop?: {js: string; name: string; props: Omit<BackdropInput, 'layer'>} | null};
  placements: ShotPlacement[];
  camera_view: CameraView;
  on_screen_text: Label[];
  text_color: string;
  tracks: ShotTrack[];
}

const ACTION_TYPES = ['translate', 'scale', 'rotate', 'fade_in', 'fade_out', 'deform', 'state_change'];

/** Throws when the input props are outside what the builder can build. */
function checkScene(props: ShotSceneProps): void {
  if (!CAMERA_SCALE[props.camera_view]) throw new Error(`camera_view '${props.camera_view}' is not in the closed vocabulary`);
  const ids = new Set(props.placements.map((pl) => pl.asset_id));
  props.placements.forEach((pl) => {
    if (!POSITIONS[pl.position]) throw new Error(`position '${pl.position}' is not in the closed vocabulary`);
    if (pl.angle !== undefined) checkAngle(pl.angle);
    if (pl.state !== undefined) checkState(pl.state);
  });
  props.on_screen_text.forEach((label) => {
    if (!LABEL_STYLES.includes(label.style)) throw new Error(`label style '${label.style}' is not in the closed vocabulary`);
    if (!ids.has(label.target)) throw new Error(`label '${label.text}' targets '${label.target}', which is not on the stage`);
  });
  props.tracks.forEach((track) => {
    if (!ACTION_TYPES.includes(track.type)) throw new Error(`${track.action_id}: the builder cannot do '${track.type}'`);
    if (!ids.has(track.target_asset_id)) throw new Error(`${track.action_id}: '${track.target_asset_id}' is not on the stage`);
    if (track.type === 'state_change' && track.part !== '') throw new Error(`${track.action_id}: a state change is for the whole asset, not a part`);
    if (track.type === 'state_change') checkState(track.to_state);
  });
}

/** Props of a drawing: its angle and the state of this copy. */
function figureProps(pl: ShotPlacement, state: string | undefined): Record<string, unknown> {
  return {...(pl.angle !== undefined ? {angle: pl.angle} : {}), ...(state !== undefined ? {state} : {})};
}

/** The tracks of each Part of an asset, by Part name. */
function partTracks(tracks: ShotTrack[], assetId: string): Map<string, ShotTrack[]> {
  const byPart = new Map<string, ShotTrack[]>();
  tracks.filter((track) => track.target_asset_id === assetId && track.part !== '').forEach((track) => {
    byPart.set(track.part, [...(byPart.get(track.part) ?? []), track]);
  });
  return byPart;
}

/** The shot builder's composition: reads its input props, draws the shot at the current frame. */
export function ShotScene() {
  const props = getInputProps() as unknown as ShotSceneProps;
  const {background, placements, camera_view, on_screen_text, text_color, tracks} = props;
  const frame = useCurrentFrame();
  const {fps, width, height, durationInFrames} = useVideoConfig();
  const t = frame / fps;
  const kit = currentKit();
  const scale = Math.min(width / FRAME_SIZE.width, height / FRAME_SIZE.height);
  const loaded = React.useMemo(() => {
    checkScene(props);
    const figures = placements.map((pl) => drawingComponent(pl.js, pl.name));
    const backdrop = background.backdrop ? drawingComponent(background.backdrop.js, background.backdrop.name) : undefined;
    return {figures, backdrop: backdrop as React.ComponentType<BackdropInput> | undefined};
  }, []);
  const drawnParts = React.useRef(new Set<string>());
  drawnParts.current.clear();

  const probes = React.useRef<(HTMLDivElement | null)[]>([]);
  const labelProbes = React.useRef<(HTMLDivElement | null)[]>([]);
  const [measured, setMeasured] = React.useState<{boxes: UnitBox[]; labels: LabelSize[]} | null>(null);
  const [handle] = React.useState(() => delayRender('measure shot drawings and labels'));
  React.useLayoutEffect(() => {
    setMeasured({
      boxes: placements.map((pl, i) => measureBox(probes.current[i] as HTMLDivElement, pl.name, scale)),
      labels: on_screen_text.map((_, i) => {
        const r = (labelProbes.current[i] as HTMLDivElement).getBoundingClientRect();
        return {w: Math.ceil(r.width / scale) + 1, h: Math.ceil(r.height / scale)};
      }),
    });
  }, []);
  React.useEffect(() => {
    if (measured) continueRender(handle);
  }, [measured]);
  React.useLayoutEffect(() => {
    if (!measured) return;
    const missing = tracks.filter((track) => track.part !== '' && !drawnParts.current.has(`${track.target_asset_id}/${track.part}`));
    if (missing.length > 0) {
      throw new Error(missing.map((track) => `${track.action_id}: <Part name="${track.part}"> of ${track.target_asset_id} was not drawn`).join('; '));
    }
  });

  const laidOut: LaidOut[] | null = measured
    ? placements.map((pl, i) => layoutBox(measured.boxes[i], pl.position, pl.tier, camera_view))
    : null;
  const poses: AssetPose[] | null = laidOut
    ? placements.map((pl, i) => {
      const {frameBox} = laidOut[i];
      const own = tracks.filter((track) => track.target_asset_id === pl.asset_id);
      return assetPoseAt(own, t, frameBox, pl.state);
    })
    : null;

  const drawn = laidOut && poses ? placements.map((pl, i) => {
    const Figure = loaded.figures[i];
    const {unit, size, frameBox} = laidOut[i];
    const pose = poses[i];
    const driven = partTracks(tracks, pl.asset_id);
    const control: PartControl = {
      pose: (name) => {
        const own = driven.get(name);
        return own ? partPoseAt(own, t) : null;
      },
      drawn: (name) => {
        drawnParts.current.add(`${pl.asset_id}/${name}`);
      },
    };
    return (
      <div key={pl.asset_id} data-cf-asset={pl.asset_id} style={{
        position: 'absolute', left: 0, top: 0, width: FRAME_SIZE.width, height: FRAME_SIZE.height,
        transformOrigin: '0 0', transform: cssMatrix(pose.matrix), opacity: pose.opacity,
      }}>
        <PartControlProvider control={control}>
          {pose.layers.map((layer, j) => (
            <div key={j} style={{position: 'absolute', left: 0, top: 0, width: FRAME_SIZE.width, height: FRAME_SIZE.height, opacity: layer.opacity}}>
              <Figure x={frameBox.cx - unit.dx * size} y={frameBox.cy - unit.dy * size} size={size} {...figureProps(pl, layer.state)} />
            </div>
          ))}
        </PartControlProvider>
      </div>
    );
  }) : null;

  const targets = new Map<string, {box: FrameBox; opacity: number}>();
  laidOut?.forEach((entry, i) => {
    const pose = (poses as AssetPose[])[i];
    targets.set(placements[i].asset_id, {
      box: {...entry.frameBox, cx: pose.centre[0], cy: pose.centre[1]}, opacity: pose.opacity,
    });
  });
  const placedLabels = measured ? on_screen_text.map((label, i) => {
    const size = measured.labels[i];
    const target = targets.get(label.target) as {box: FrameBox; opacity: number};
    return {label, size, opacity: target.opacity, ...placeLabel(label, size, target.box)};
  }) : [];
  const leaders = placedLabels.filter((placed) => placed.leader);
  const labels = (
    <>
      {leaders.length > 0 ? (
        <svg width={FRAME_SIZE.width} height={FRAME_SIZE.height} style={{position: 'absolute', left: 0, top: 0}}>
          {leaders.map(({leader, opacity}, i) => leader ? (
            <g key={i} stroke={text_color} fill={text_color} opacity={opacity} style={{filter: 'drop-shadow(0 1px 2px rgba(0,0,0,0.6))'}}>
              <line x1={leader.x1} y1={leader.y1} x2={leader.x2} y2={leader.y2} strokeWidth={3} strokeLinecap="round" />
              <circle cx={leader.x2} cy={leader.y2} r={5} />
            </g>
          ) : null)}
        </svg>
      ) : null}
      {placedLabels.map(({label, size, left, top, opacity}, i) => (
        <div key={i} style={{...labelStyle(label.style, label.min_px, text_color), position: 'absolute', left, top, width: size.w, opacity}}>
          {label.text}
        </div>
      ))}
    </>
  );
  const probe = (
    <div style={{position: 'absolute', left: 0, top: 0, width: 0, height: 0, visibility: 'hidden'}}>
      {placements.map((pl, i) => {
        const Figure = loaded.figures[i];
        return (
          <div key={i} ref={(el) => { probes.current[i] = el; }} style={{position: 'absolute', left: 0, top: 0}}>
            <Figure x={MEASURE_ANCHOR} y={MEASURE_ANCHOR} size={MEASURE_SIZE} {...figureProps(pl, pl.state)} />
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
  const backdrop = background.backdrop;
  const Backdrop = loaded.backdrop;
  return (
    <LookProvider look={kit.previewLook}>
      <AbsoluteFill style={{backgroundColor: background.color}}>
        <div style={{
          position: 'absolute', left: (width - FRAME_SIZE.width * scale) / 2, top: (height - FRAME_SIZE.height * scale) / 2,
          width: FRAME_SIZE.width, height: FRAME_SIZE.height, transformOrigin: '0 0', transform: `scale(${scale})`, overflow: 'hidden',
        }}>
          <Sequence width={FRAME_SIZE.width} height={FRAME_SIZE.height} layout="none">
            {Backdrop && backdrop ? (
              <Scene duration={durationInFrames} backdrop={Backdrop} backdropProps={backdrop.props}>{drawn}</Scene>
            ) : drawn}
            {labels}
            {measured ? null : probe}
          </Sequence>
        </div>
      </AbsoluteFill>
    </LookProvider>
  );
}
