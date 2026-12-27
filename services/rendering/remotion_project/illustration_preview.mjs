#!/usr/bin/env node
/**
 * Long-lived preview renderer for the illustration library.
 *
 * Bundles src/illustration-preview/host.tsx and opens the browser once, then
 * answers one JSON request per stdin line with one JSON reply per stdout line:
 *
 *   -> {"id", "kit": {drawing tokens}, "materials": [material profiles], "code"?: TSX source, "name": component, "props"?: {...}, "gif"?: bool, "kind"?: "figure" or "backdrop",
 *       "views"?: [angle...], "states"?: [state_id...], "cells"?: [{view, state}...]}
 *       (several views: a turnaround sheet, one labelled cell per angle; several states: a grid, one labelled
 *       cell per state; several states and several views: a matrix with a row per state and a column per
 *       angle, where only the declared `cells` are drawn; one state: a single drawing given that `state`)
 *   <- {"id", "ok": true, "png": base64, "gif"?: base64}
 *   -> {"id", "op": "still", "kit": {drawing tokens}, "materials", "composition": id of a sample composition, "frame"?: n, "output": path}
 *   <- {"id", "ok": true, "path": output}
 *   -> {"id", "op": "frame", "kit", "materials", "background": {color, backdrop?: {code, name, props}},
 *       "placements": [{asset_id, code?, name, props?, position, tier?, angle?, state?}], "camera_view",
 *       "on_screen_text": [{text, min_px, target: asset_id of a placement, style: sign|print|callout}],
 *       "text_color", "output": path}   (1280x720 storyboard frame)
 *   <- {"id", "ok": true, "path": output}
 *   -> {"id", "op": "shot", "kit", "materials", "background", "placements": [{asset_id, code, name, position | attach,
 *       tier, angle?, state?, source}], "camera_view", "on_screen_text", "text_color", "tracks",
 *       "width", "height", "fps", "frames", "frame", "output": path}   (one frame of a shot, see ShotScene)
 *   <- {"id", "ok": true, "path": output}
 *   -> {"id", "op": "shot_video", ...as "shot" without "frame", "output": mp4 path, "poster": png path}
 *       (the whole shot as an h264 mp4 without audio, and its last frame as a png)
 *   <- {"id", "ok": true, "path": output}
 *   -> {"op": "cancel", "id"}   (stop the `shot_video` request `id`; read at once, even while it renders)
 *   <- {"id", "ok": false, "cancelled": true, "error": "..."}   (the reply of the stopped request)
 *   <- {"id", "ok": false, "error": "..."}
 *
 * Every request carries `kit` and `materials` (the material table rendering
 * reads from its database); a request without either is refused.
 *
 * An angle (one of `views`, or a placement's `angle`) reaches the drawing as its `angle` prop, a placement's `state` as its `state` prop.
 *
 * `code` absent means a built-in kit component. The TSX is compiled here with
 * esbuild (CommonJS, automatic JSX) and evaluated by the host inside the page.
 * Rendering the same frame twice gives the same pixels: every motion in a
 * figure is driven by the frame number.
 */
import {bundle} from '@remotion/bundler';
import {makeCancelSignal, openBrowser, renderMedia, renderStill, selectComposition} from '@remotion/renderer';
import {transform} from 'esbuild';
import {readFileSync, rmSync, mkdtempSync} from 'node:fs';
import {tmpdir} from 'node:os';
import {join} from 'node:path';
import {createInterface} from 'node:readline';
import {fileURLToPath} from 'node:url';

const browserExecutable = process.env.REMOTION_BROWSER || null;
const entry = fileURLToPath(new URL('./src/illustration-preview/host.tsx', import.meta.url));
const serveUrl = await bundle({entryPoint: entry});
// `gl: null` leaves Chrome to raster the page on the CPU, with WebGL (the kit's shader backdrops) on its
// software fallback. Forcing SwiftShader as the GPU (`swangle`) makes Chrome raster the page on it: slower by
// about 4x, and a page dense with masked, blurred forms then loses whole raster tiles of a layer on some
// frames (the drawing is cut at a horizontal line).
const browser = await openBrowser('chrome', {browserExecutable, chromiumOptions: {enableMultiProcessOnLinux: true, gl: null}});
const out = (msg) => process.stdout.write(JSON.stringify(msg) + '\n');

/** A render needs the drawing tokens and the material table; without either nothing is drawn. */
function requireDrawingProps(req) {
  if (!req.kit) throw new Error('thiếu kit: lượt vẽ không nhận được bộ thông số vẽ');
  if (!req.materials) throw new Error('thiếu materials: lượt vẽ không nhận được bộ vật liệu');
}
out({ready: true});

/** One frame of a sample composition (the visual language's sample scenes), written to `req.output`. */
async function handleStill(req) {
  requireDrawingProps(req);
  const inputProps = {...(req.props ?? {}), kit: req.kit, materials: req.materials};
  const composition = await selectComposition({serveUrl, id: req.composition, inputProps, puppeteerInstance: browser});
  await renderStill({composition, serveUrl, inputProps, frame: req.frame ?? 10, output: req.output, puppeteerInstance: browser});
  return {id: req.id, ok: true, path: req.output};
}

/** esbuild a drawing's TSX to CommonJS; a syntax error names the drawing and its line. */
async function compile(code, name) {
  try {
    return (await transform(code, {loader: 'tsx', format: 'cjs', jsx: 'automatic', sourcefile: `${name}.tsx`})).code;
  } catch (err) {
    const msgs = (err.errors ?? []).map((e) => `${e.location?.line}:${e.location?.column}: ${e.text}`);
    throw new Error(`syntax error in ${name}: ${msgs.join('; ') || err.message}`);
  }
}

/** One storyboard frame (several drawings on a grid, each label drawn on its target drawing), written to `req.output`. */
async function handleFrame(req) {
  requireDrawingProps(req);
  const placements = [];
  for (const pl of req.placements ?? []) {
    placements.push({asset_id: pl.asset_id, name: pl.name, props: pl.props ?? {}, position: pl.position, tier: pl.tier,
      ...(pl.angle ? {angle: pl.angle} : {}), ...(pl.state ? {state: pl.state} : {}), js: pl.code ? await compile(pl.code, pl.name) : ''});
  }
  const bd = req.background?.backdrop;
  const background = {color: req.background?.color ?? '#FFFFFF',
    backdrop: bd ? {js: await compile(bd.code, bd.name), name: bd.name, props: bd.props ?? {}} : null};
  const inputProps = {kit: req.kit, materials: req.materials, background, placements, camera_view: req.camera_view,
    on_screen_text: (req.on_screen_text ?? []).map((label) => ({text: label.text, min_px: label.min_px,
      target: label.target, style: label.style})),
    text_color: req.text_color ?? '#FFFFFF'};
  const composition = await selectComposition({serveUrl, id: 'frame', inputProps, puppeteerInstance: browser});
  await renderStill({composition, serveUrl, inputProps, frame: 20, output: req.output, puppeteerInstance: browser});
  return {id: req.id, ok: true, path: req.output};
}

/**
 * One frame of a shot built by the shot builder (`shot` composition) at `width`x`height`, `fps`, `frames`
 * long, written to `req.output`. Placements and backdrop carry their locked TSX as `code`.
 */
async function shotProps(req) {
  requireDrawingProps(req);
  const placements = [];
  for (const pl of req.placements ?? []) {
    placements.push({asset_id: pl.asset_id, name: pl.name, position: pl.position, tier: pl.tier, source: pl.source,
      ...(pl.attach ? {attach: pl.attach} : {}), ...(pl.angle ? {angle: pl.angle} : {}), ...(pl.state ? {state: pl.state} : {}), js: await compile(pl.code, pl.name)});
  }
  const bd = req.background?.backdrop;
  const background = {color: req.background?.color ?? '#FFFFFF',
    backdrop: bd ? {js: await compile(bd.code, bd.name), name: bd.name, props: bd.props ?? {}} : null};
  const inputProps = {kit: req.kit, materials: req.materials, background, placements, camera_view: req.camera_view,
    on_screen_text: req.on_screen_text ?? [], text_color: req.text_color ?? '#FFFFFF', tracks: req.tracks ?? [],
    width: req.width, height: req.height, fps: req.fps, frames: req.frames};
  const composition = await selectComposition({serveUrl, id: 'shot', inputProps, puppeteerInstance: browser});
  return {composition, inputProps};
}

async function handleShot(req) {
  const {composition, inputProps} = await shotProps(req);
  await renderStill({composition, serveUrl, inputProps, frame: req.frame, output: req.output, puppeteerInstance: browser});
  return {id: req.id, ok: true, path: req.output};
}

/** Error thrown when a `cancel` line stopped a request; its reply carries `cancelled: true`. */
class CancelledError extends Error {}

/**
 * Cancel state of each `shot_video` request read but not yet answered, by id: `cancel` stops the Remotion
 * render the request is in, `cancelled` tells the steps between renders to give up.
 */
const videoCancels = new Map();

function cancelVideo(id) {
  const entry = videoCancels.get(id);
  if (!entry) return;
  entry.cancelled = true;
  entry.cancel();
}

/**
 * The whole shot as an h264 mp4 at `req.output` (no audio), and its last frame as a png at `req.poster`.
 * While it renders, a `{id, progress}` line (whole percent, 0-100) goes out each time the percent changes.
 * A `cancel` line for `req.id` stops it with CancelledError.
 */
async function handleShotVideo(req) {
  const entry = videoCancels.get(req.id);
  const check = () => {
    if (entry.cancelled) throw new CancelledError('Creator đã huỷ bản render trong lúc dựng');
  };
  check();
  const {composition, inputProps} = await shotProps(req);
  check();
  let percent = -1;
  const onProgress = ({progress}) => {
    const now = Math.floor(progress * 100);
    if (now === percent) return;
    percent = now;
    out({id: req.id, progress: now});
  };
  try {
    await renderMedia({composition, serveUrl, inputProps, codec: 'h264', muted: true, outputLocation: req.output,
      puppeteerInstance: browser, onProgress, cancelSignal: entry.signal});
    check();
    await renderStill({composition, serveUrl, inputProps, frame: composition.durationInFrames - 1, output: req.poster,
      puppeteerInstance: browser, cancelSignal: entry.signal});
  } catch (err) {
    check();
    throw err;
  }
  return {id: req.id, ok: true, path: req.output};
}

async function handle(req) {
  if (req.op === 'frame') return handleFrame(req);
  if (req.op === 'shot') return handleShot(req);
  if (req.op === 'shot_video') return handleShotVideo(req);
  if (req.op === 'still') return handleStill(req);
  requireDrawingProps(req);
  let js = '';
  if (req.code) {
    try {
      js = (await transform(req.code, {loader: 'tsx', format: 'cjs', jsx: 'automatic', sourcefile: `${req.name}.tsx`})).code;
    } catch (err) {
      const msgs = (err.errors ?? []).map((e) => `${e.location?.line}:${e.location?.column}: ${e.text}`);
      throw new Error(`syntax error: ${msgs.join('; ') || err.message}`);
    }
  }
  const inputProps = {kit: req.kit, materials: req.materials, js, name: req.name, props: req.props ?? {}, background: req.background, kind: req.kind ?? 'figure',
    views: req.views ?? [], states: req.states ?? [], cells: req.cells ?? []};
  const composition = await selectComposition({serveUrl, id: 'asset', inputProps, puppeteerInstance: browser});
  const dir = mkdtempSync(join(tmpdir(), 'asset-'));
  try {
    const png = join(dir, 'still.png');
    await renderStill({composition, serveUrl, inputProps, frame: 20, output: png, puppeteerInstance: browser});
    const reply = {id: req.id, ok: true, png: readFileSync(png).toString('base64')};
    if (req.gif) {
      const gif = join(dir, 'clip.gif');
      await renderMedia({composition, serveUrl, inputProps, codec: 'gif', outputLocation: gif, scale: 0.4,
        everyNthFrame: 3, puppeteerInstance: browser});
      reply.gif = readFileSync(gif).toString('base64');
    }
    return reply;
  } finally {
    rmSync(dir, {recursive: true, force: true});
  }
}

// One request at a time: the caller serialises, and one browser tab keeps memory flat.
let chain = Promise.resolve();
// A `cancel` line acts at once instead of queueing behind the request it stops.
createInterface({input: process.stdin}).on('line', (line) => {
  let req = null;
  try {
    req = JSON.parse(line);
  } catch {
    // An unreadable line still gets its error reply, in order, below.
  }
  if (req?.op === 'cancel') {
    cancelVideo(req.id);
    return;
  }
  if (req?.op === 'shot_video') {
    const {cancelSignal, cancel} = makeCancelSignal();
    videoCancels.set(req.id, {signal: cancelSignal, cancel, cancelled: false});
  }
  chain = chain.then(async () => {
    try {
      if (req === null) JSON.parse(line);
      out(await handle(req));
    } catch (err) {
      const reply = {id: req?.id ?? null, ok: false, error: String(err?.message ?? err).slice(0, 4000)};
      if (err instanceof CancelledError) reply.cancelled = true;
      out(reply);
    } finally {
      if (req?.op === 'shot_video') videoCancels.delete(req.id);
    }
  });
}).on('close', () => chain.then(() => browser.close({silent: true})).then(() => process.exit(0)));
