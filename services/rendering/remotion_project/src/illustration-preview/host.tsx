/**
 * Preview host for one illustration of the library, for storyboard frames and for the shot builder.
 *
 * An asset with several viewing angles is previewed as a turnaround sheet: the same component drawn once per
 * angle, given the angle as its `angle` prop (see ADR-0057). An asset with several states is previewed as a state
 * grid: the same component drawn once per state, given the state as its `state` prop. An asset with several
 * states and several angles is previewed as a matrix, a row per state and a column per angle: every declared
 * (angle, state) cell is drawn, an undeclared cell is left empty and marked as such.
 *
 * Bundled ONCE by illustration_preview.mjs; each preview hands the figure in as
 * input props — already-compiled JavaScript for a library drawing, or the name
 * of a built-in kit component — so a preview costs a render, not a webpack build.
 *
 * The storyboard frame and the shot builder (`shot`, see conceptflow-mini/shot) lay out the stage with the
 * same functions (conceptflow-mini/stage), so a shot starts on the frame the Creator approved.
 */
import React from 'react';
import * as Remotion from 'remotion';
import {registerRoot, Composition, AbsoluteFill, getInputProps} from 'remotion';
import * as Kit from '../conceptflow-mini/illustration';
import * as SceneKit from '../conceptflow-mini/scene';
import * as Backdrops from '../conceptflow-mini/backdrops';
import {SampleCompositions} from '../gallery/language-sample';
import {LookProvider} from '../conceptflow-mini/film';
import {currentKit} from '../conceptflow-mini/kits';
import {ShotScene} from '../conceptflow-mini/shot';
import {
  CAMERA_SCALE,
  checkAngle,
  checkState,
  FRAME_SIZE,
  LABEL_FONT,
  LABEL_STYLES,
  labelStyle,
  layoutBox,
  loadDrawing,
  luminance,
  measureBox,
  MEASURE_ANCHOR,
  MEASURE_SIZE,
  placeLabels,
  POSITIONS,
  type CameraView,
  type FrameBox,
  type FramePosition,
  type Label,
  type LabelSize,
  type UnitBox,
} from '../conceptflow-mini/stage';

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
   * (figures only): a state grid, one cell per state, drawn at the first of `views` (if any); with several
   * `views` too, a state × angle matrix.
   */
  states?: string[];
  /** The declared (angle, state) cells; the matrix draws these and leaves the others empty. */
  cells?: MatrixCell[];
};

/** One declared cell of the state × angle matrix. */
type MatrixCell = {view: string; state: string};

/** One cell of a sheet: the name shown under it and the props that make the drawing differ from the others. */
type SheetCell = {label: string; props: Record<string, unknown>};

/** Side of one square cell of a turnaround sheet. */
export const SHEET_CELL = 480;
/** Height of the strip under each cell that carries the angle's name. */
const SHEET_LABEL_HEIGHT = 44;
const SHEET_LABEL_FONT_SIZE = 22;
/** Share of a cell the drawing's `size` takes, as in the single preview. */
const PREVIEW_FILL = 0.8;

/** Width of the column of state names on the left of a state × angle matrix. */
const MATRIX_HEAD_WIDTH = 220;
/** Height of the row of angle names above a state × angle matrix. */
const MATRIX_HEAD_HEIGHT = 56;
/** Label of a matrix cell that the asset does not declare. */
export const UNDECLARED_LABEL = 'không khai';

/** Size of a state × angle matrix: a name column and a name row, then one cell (with its label strip) per pair. */
export function matrixSize(states: number, views: number): {width: number; height: number} {
  return {
    width: MATRIX_HEAD_WIDTH + views * SHEET_CELL,
    height: MATRIX_HEAD_HEIGHT + states * (SHEET_CELL + SHEET_LABEL_HEIGHT),
  };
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

/**
 * State × angle matrix of one figure: a row per state (in `states` order), a column per angle (in `angles`
 * order), names along the top and down the left. A declared cell draws the component given that `angle` and
 * `state`, labelled `state · angle`; an undeclared cell stays empty, labelled "không khai".
 */
function StateAngleMatrix({Figure, props, background, states, angles, cells}: {
  Figure: React.ComponentType<Record<string, unknown>>; props: Record<string, unknown>; background: string;
  states: string[]; angles: string[]; cells: MatrixCell[];
}) {
  const ink = luminance(background) > 0.5 ? '#1F2430' : '#F4F6FA';
  const declared = new Set(cells.map((cell) => `${cell.state}|${cell.view}`));
  const name = (text: string, style: React.CSSProperties) => (
    <div style={{
      position: 'absolute', display: 'flex', alignItems: 'center', justifyContent: 'center', fontFamily: LABEL_FONT,
      fontSize: SHEET_LABEL_FONT_SIZE, fontWeight: 700, color: ink, ...style,
    }}>
      {text}
    </div>
  );
  return (
    <AbsoluteFill style={{backgroundColor: background}}>
      {angles.map((angle, col) => (
        <React.Fragment key={`head-${angle}`}>
          {name(angle, {left: MATRIX_HEAD_WIDTH + col * SHEET_CELL, top: 0, width: SHEET_CELL, height: MATRIX_HEAD_HEIGHT})}
        </React.Fragment>
      ))}
      {states.map((state, row) => {
        const top = MATRIX_HEAD_HEIGHT + row * (SHEET_CELL + SHEET_LABEL_HEIGHT);
        return (
          <React.Fragment key={`row-${state}`}>
            {name(state, {left: 0, top, width: MATRIX_HEAD_WIDTH, height: SHEET_CELL})}
            {angles.map((angle, col) => {
              const left = MATRIX_HEAD_WIDTH + col * SHEET_CELL;
              const drawn = declared.has(`${state}|${angle}`);
              return (
                <div key={`${state}|${angle}`} style={{position: 'absolute', left, top, width: SHEET_CELL, height: SHEET_CELL + SHEET_LABEL_HEIGHT}}>
                  <div style={{position: 'absolute', left: 0, top: 0, width: SHEET_CELL, height: SHEET_CELL, overflow: 'hidden',
                    ...(drawn ? {} : {opacity: 0.35, border: `2px dashed ${ink}`, boxSizing: 'border-box'})}}>
                    {drawn ? <Figure x={SHEET_CELL / 2} y={SHEET_CELL / 2} size={SHEET_CELL * PREVIEW_FILL} {...props} angle={angle} state={state} /> : null}
                  </div>
                  {name(drawn ? `${state} · ${angle}` : UNDECLARED_LABEL, {left: 0, top: SHEET_CELL, width: SHEET_CELL, height: SHEET_LABEL_HEIGHT,
                    ...(drawn ? {} : {fontWeight: 400, opacity: 0.6})})}
                </div>
              );
            })}
          </React.Fragment>
        );
      })}
    </AbsoluteFill>
  );
}

/**
 * The declared cells of a state × angle matrix, checked against the asset's angles and states. A matrix
 * without declared cells cannot be drawn: every state is at least drawn at the first angle.
 */
function checkCells(cells: MatrixCell[], angles: string[], states: string[]): MatrixCell[] {
  if (cells.length === 0) {
    throw new Error('a state × angle matrix needs its declared cells; none were given');
  }
  for (const cell of cells) {
    if (!angles.includes(cell.view)) throw new Error(`cell angle '${cell.view}' is not one of the asset's views (${angles.join(', ')})`);
    if (!states.includes(cell.state)) throw new Error(`cell state '${cell.state}' is not one of the asset's states (${states.join(', ')})`);
  }
  return cells;
}

function Preview() {
  const {js = '', name = '', props = {}, background = '#FFF4D6', kind = 'figure', views = [], states = [], cells = []} = getInputProps() as HostProps;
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
  const exports = js ? loadDrawing(js) : builtin;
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
  if (stateIds.length > 1 && angles.length > 1) {
    return (
      <LookProvider look={kit.previewLook}>
        <StateAngleMatrix Figure={Figure} props={props} background={background} states={stateIds} angles={angles}
          cells={checkCells(cells, angles, stateIds)} />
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

type Placement = {
  asset_id: string; js?: string; name: string; props?: Record<string, unknown>;
  position: FramePosition; tier?: string;
  /** Angle the drawing is seen from, passed to it as the `angle` prop; absent for a drawing without angles. */
  angle?: string;
  /** State the drawing is in, passed to it as the `state` prop; absent for a drawing without states. */
  state?: string;
};
type FrameProps = {
  kit?: unknown;
  background: {color: string; backdrop?: {js: string; name: string; props: Omit<SceneKit.BackdropInput, 'layer'>} | null};
  placements: Placement[];
  camera_view: CameraView;
  on_screen_text: Label[];
  text_color: string;
};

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
  if (!CAMERA_SCALE[camera_view]) throw new Error(`camera_view '${camera_view}' is not in the closed vocabulary`);
  const figures = placements.map((pl) => {
    if (!POSITIONS[pl.position]) throw new Error(`position '${pl.position}' is not in the closed vocabulary`);
    const Figure = (pl.js ? loadDrawing(pl.js) : (Kit as unknown as Record<string, unknown>))[pl.name] as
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

  const laidOut = measured
    ? placements.map((pl, i) => layoutBox(measured.boxes[i], pl.position, pl.tier, camera_view))
    : null;
  const drawn = laidOut ? placements.map((pl, i) => {
    const Figure = figures[i];
    const {unit, size, frameBox} = laidOut[i];
    return <Figure key={i} x={frameBox.cx - unit.dx * size} y={frameBox.cy - unit.dy * size} size={size} {...figureProps(pl)} />;
  }) : null;

  const placedBoxes = new Map<string, FrameBox>();
  laidOut?.forEach((entry, i) => {
    if (!placedBoxes.has(placements[i].asset_id)) placedBoxes.set(placements[i].asset_id, entry.frameBox);
  });
  const labelSpots = measured ? placeLabels(on_screen_text, measured.labels, placedBoxes) : [];
  const placedLabels = labelSpots.map((spot, i) => ({label: on_screen_text[i], size: (measured as {labels: LabelSize[]}).labels[i], ...spot}));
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
  const Backdrop = backdrop ? ((loadDrawing(backdrop.js)[backdrop.name]) as React.ComponentType<SceneKit.BackdropInput> | undefined) : undefined;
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

/** Size, rate and length of a shot, from the `shot` composition's input props. */
type ShotSize = {width: number; height: number; fps: number; frames: number};

registerRoot(() => (
  <>
  <Composition id="frame" component={StoryboardFrame} width={FRAME_SIZE.width} height={FRAME_SIZE.height} fps={30}
    durationInFrames={PREVIEW_FRAMES} />
  <Composition id="shot" component={ShotScene} width={FRAME_SIZE.width} height={FRAME_SIZE.height} fps={30}
    durationInFrames={1}
    calculateMetadata={({props}) => {
      const {width, height, fps, frames} = props as unknown as ShotSize;
      return {width, height, fps, durationInFrames: frames};
    }} />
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
      if (states.length > 1 && views.length > 1) return matrixSize(states.length, views.length);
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
