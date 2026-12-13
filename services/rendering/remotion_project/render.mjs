#!/usr/bin/env node
/**
 * Node driver for the real render pass — feature/remotion-engine.
 *
 * `remotion_renderer.py`'s dry_run() reads `narrations` straight off the
 * script's source text (no Node process at all — see that file's docstring),
 * so this script only ever runs for a REAL render: bundle -> selectComposition
 * -> renderMedia, exactly the three-step flow documented at
 * https://www.remotion.dev/docs/ssr-node.
 *
 * Args: --entry <path to the Creator's .tsx, already written to disk>
 *       --id <composition id, located by domain/script_locator.py>
 *       --props <path to a JSON file: {"segments": [{startFrame, durationInFrames}, ...],
 *                "kit": {drawing tokens}, "materials": [material profiles], "videoFont"?}>
 *       --out <path to write the .mp4>
 */
import {bundle} from '@remotion/bundler';
import {renderMedia, selectComposition} from '@remotion/renderer';
import {readFileSync} from 'node:fs';
import {fileURLToPath} from 'node:url';
import {transform} from 'esbuild';

function parseArgs(argv) {
  const out = {};
  for (let i = 0; i < argv.length; i += 2) {
    out[argv[i].replace(/^--/, '')] = argv[i + 1];
  }
  return out;
}

async function main() {
  const args = parseArgs(process.argv.slice(2));
  const inputProps = JSON.parse(readFileSync(args.props, 'utf-8'));

  // Fast syntax check before the (slow) bundle: a broken script fails here with
  // a precise, LLM-readable message instead of a webpack stack trace.
  try {
    await transform(readFileSync(args.entry, 'utf-8'), {
      loader: 'tsx',
      sourcefile: 'CreatorEntry.tsx',
    });
  } catch (err) {
    const msgs = (err.errors ?? []).map(
      (e) => `CreatorEntry.tsx:${e.location?.line}:${e.location?.column}: ${e.text}` +
        (e.location?.lineText ? `\n    ${e.location.lineText}` : ''),
    );
    console.error(`Script syntax error (esbuild):\n${msgs.join('\n') || err.message}`);
    process.exit(1);
  }

  // Lottie clips are served from ./public/lottie via staticFile(); the
  // entry file lives in src/, so the public dir has to be named explicitly.
  const serveUrl = await bundle({
    entryPoint: args.entry,
    publicDir: fileURLToPath(new URL('./public', import.meta.url)),
  });

  const composition = await selectComposition({
    serveUrl,
    id: args.id,
    inputProps,
  });

  // One stdout line per whole-percent change, read by remotion_renderer.py and
  // forwarded as the render's progress bar. `progress` is Remotion's own 0..1
  // across rendering and encoding, so it ends at 1 only when the file is done.
  let lastPercent = -1;
  await renderMedia({
    composition,
    serveUrl,
    codec: 'h264',
    outputLocation: args.out,
    inputProps,
    onProgress: ({progress}) => {
      const percent = Math.floor(progress * 100);
      if (percent === lastPercent) return;
      lastPercent = percent;
      process.stdout.write(`CF_PROGRESS ${percent}\n`);
    },
    // `gl: null` leaves Chrome to raster the page on the CPU, with WebGL (the
    // kit's shader backdrops) on its software fallback. Forcing SwiftShader as
    // the GPU (`swangle`) is about 4x slower per frame, and a page dense with
    // masked, blurred forms then loses whole raster tiles on some frames.
    chromiumOptions: {enableMultiProcessOnLinux: true, gl: null},
  });
}

main().catch((err) => {
  console.error(err);
  process.exit(1);
});
