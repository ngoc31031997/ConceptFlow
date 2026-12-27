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
 * Only the builder knows the measured boxes, so it also stops a shot whose timeline-placed asset overlaps
 * other assets at the start of the shot by more than `OVERLAP_SHARE`, one pair at a time or all of them
 * together (`placementOverlaps` in `stage`): the build fails with one
 * `placement_overlap: <asset> overlaps <other>[+<other>…] (<share>)` per finding.
 *
 * An asset may hang on another asset instead of taking a cell (`attach`): it is placed on or next to the box
 * of the target's part as the probe measures it at the start of the shot (`attachBox` in `stage`), drawn
 * inside the target's pose so it follows the target's moves and opacity, then moved by its own tracks. A part
 * the target does not draw fails the build with `attach_part_missing: <asset> has no part <part>`.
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
  ATTACH_SIDES,
  attachBox,
  CAMERA_SCALE,
  checkAngle,
  checkState,
  drawingComponent,
  FRAME_SIZE,
  LABEL_STYLES,
  labelStyle,
  layoutBox,
  measureBox,
  measurePartBox,
  MEASURE_ANCHOR,
  MEASURE_SIZE,
  placeLabels,
  placementOverlapError,
  partFrameBox,
  placementOverlaps,
  POSITIONS,
  type AttachSide,
  type CameraView,
  type FrameBox,
  type FramePosition,
  type Label,
  type LabelSize,
  type LaidOut,
  type UnitBox,
} from './stage';
import {assetPoseAt, attachedPose, cssMatrix, partPoseAt, type AssetPose, type ShotTrack} from './timeline';

/** One asset on the stage at the start of the shot. */
export interface ShotPlacement {
  asset_id: string;
  /** CommonJS output of esbuild for the asset's locked TSX. */
  js: string;
  /** Exported component name. */
  name: string;
  /** Cell of the frame; absent (and ignored) when the placement is attached. */
  position?: FramePosition;
  tier?: string;
  angle?: string;
  state?: string;
  /** `storyboard` (placed by the approved frame) or `timeline` (placed by the shot's timeline). */
  source?: string;
  /**
   * Set when the asset hangs on another asset on the stage instead of taking a cell: `asset_id` names that
   * asset (itself not attached), `part` the name of one of its `<Part>`s or `<Person>` bones (`''` = the whole
   * asset), `side` where on that part it sits, `ratio` its longer edge as a share of the target's longer edge
   * (0 = as large as the part's box). Such a placement is meant to sit on the other asset, so it is left out of
   * the placement overlap check.
   */
  attach?: ShotAttach;
}

/** Where an attached placement hangs: see `ShotPlacement.attach`. */
export interface ShotAttach {
  asset_id: string;
  part: string;
  side: AttachSide;
  ratio: number;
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
  const byId = new Map(props.placements.map((pl) => [pl.asset_id, pl]));
  props.placements.forEach((pl) => {
    if (pl.attach) checkAttach(pl, byId);
    else if (!pl.position || !POSITIONS[pl.position]) throw new Error(`position '${pl.position}' is not in the closed vocabulary`);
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

/** Throws when an attached placement names a side outside the vocabulary, a target not on the stage, or a chain. */
function checkAttach(pl: ShotPlacement, byId: Map<string, ShotPlacement>): void {
  const attach = pl.attach as ShotAttach;
  if (!(ATTACH_SIDES as readonly string[]).includes(attach.side)) {
    throw new Error(`${pl.asset_id}: attach side '${attach.side}' is not in the closed vocabulary (${ATTACH_SIDES.join(', ')})`);
  }
  if (typeof attach.ratio !== 'number' || !Number.isFinite(attach.ratio) || attach.ratio < 0) {
    throw new Error(`${pl.asset_id}: attach ratio must be a number >= 0`);
  }
  const target = byId.get(attach.asset_id);
  if (!target || attach.asset_id === pl.asset_id) throw new Error(`${pl.asset_id}: attach target '${attach.asset_id}' is not on the stage`);
  if (target.attach) throw new Error(`${pl.asset_id}: attach target '${attach.asset_id}' is itself attached; attachments do not chain`);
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

/**
 * Where every placement goes at rest: placements with a cell first (`layoutBox`), then each attached one by
 * the box of its target's part (`parts[i]`, per unit of size) with `attachBox`.
 */
function layOut(
  placements: ShotPlacement[], boxes: UnitBox[], parts: (UnitBox | null)[], view: CameraView, indexOf: Map<string, number>,
): LaidOut[] {
  const laid = placements.map((pl, i) => (pl.attach ? null : layoutBox(boxes[i], pl.position as FramePosition, pl.tier, view)));
  return placements.map((pl, i) => {
    const own = laid[i];
    if (own) return own;
    const attach = pl.attach as ShotAttach;
    const target = laid[indexOf.get(attach.asset_id) as number] as LaidOut;
    return attachBox(boxes[i], partFrameBox(target, parts[i] as UnitBox), target.frameBox, attach.side, attach.ratio);
  });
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
  const [measured, setMeasured] = React.useState<{boxes: UnitBox[]; parts: (UnitBox | null)[]; labels: LabelSize[]} | null>(null);
  const [handle] = React.useState(() => delayRender('measure shot drawings and labels'));
  React.useLayoutEffect(() => {
    const boxes = placements.map((pl, i) => measureBox(probes.current[i] as HTMLDivElement, pl.name, scale));
    const index = new Map(placements.map((pl, i) => [pl.asset_id, i]));
    setMeasured({
      boxes,
      parts: placements.map((pl) => {
        if (!pl.attach) return null;
        const target = index.get(pl.attach.asset_id) as number;
        if (pl.attach.part === '') return boxes[target];
        return measurePartBox(probes.current[target] as HTMLDivElement, pl.attach.asset_id, pl.attach.part, scale);
      }),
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

  const indexOf = new Map(placements.map((pl, i) => [pl.asset_id, i]));
  const laidOut: LaidOut[] | null = measured ? layOut(placements, measured.boxes, measured.parts, camera_view, indexOf) : null;
  const overlaps = React.useMemo(() => {
    if (!laidOut) return [];
    const startBoxes = placements.map((pl, i) => {
      const {frameBox} = laidOut[i];
      const own = tracks.filter((track) => track.target_asset_id === pl.asset_id);
      const [cx, cy] = assetPoseAt(own, 0, frameBox, pl.state).centre;
      return {...frameBox, cx, cy};
    });
    return placementOverlaps(placements, startBoxes);
  }, [measured]);
  if (overlaps.length > 0) throw new Error(placementOverlapError(overlaps));
  // Each asset's pose from its own tracks; an attached asset's is relative to its target, which it is drawn in.
  const poses: AssetPose[] | null = laidOut
    ? placements.map((pl, i) => {
      const {frameBox} = laidOut[i];
      const own = tracks.filter((track) => track.target_asset_id === pl.asset_id);
      return assetPoseAt(own, t, frameBox, pl.state);
    })
    : null;
  const stagePoses: AssetPose[] | null = poses
    ? placements.map((pl, i) => (pl.attach ? attachedPose(poses[indexOf.get(pl.attach.asset_id) as number], poses[i]) : poses[i]))
    : null;

  const drawAsset = (i: number, attached: React.ReactNode[]): React.ReactNode => {
    const pl = placements[i];
    const Figure = loaded.figures[i];
    const {unit, size, frameBox} = (laidOut as LaidOut[])[i];
    const pose = (poses as AssetPose[])[i];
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
        {attached}
      </div>
    );
  };
  const drawn = laidOut && poses ? placements.map((pl, i) => {
    if (pl.attach) return null;
    const attached = placements.flatMap((other, j) => (other.attach?.asset_id === pl.asset_id ? [drawAsset(j, [])] : []));
    return drawAsset(i, attached);
  }) : null;

  const targets = new Map<string, {box: FrameBox; opacity: number}>();
  laidOut?.forEach((entry, i) => {
    const pose = (stagePoses as AssetPose[])[i];
    targets.set(placements[i].asset_id, {
      box: {...entry.frameBox, cx: pose.centre[0], cy: pose.centre[1]}, opacity: pose.opacity,
    });
  });
  const labelSpots = measured
    ? placeLabels(on_screen_text, measured.labels, new Map([...targets].map(([id, target]) => [id, target.box])))
    : [];
  const placedLabels = labelSpots.map((spot, i) => ({
    label: on_screen_text[i], size: (measured as {labels: LabelSize[]}).labels[i],
    opacity: (targets.get(on_screen_text[i].target) as {opacity: number}).opacity, ...spot,
  }));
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
