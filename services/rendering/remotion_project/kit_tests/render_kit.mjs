// Renders kit components to SVG markup in Node, without a browser: the kit is bundled with
// esbuild and `remotion` is replaced by a stand-in that serves a fixed frame, video config and
// input props (the drawing tokens and material table of tests/fixtures). Used to check what a
// component draws (bones, filters, boxes), not how it looks.
// The drawings in kit_tests/fixtures/*.tsx are bundled with the kit (as `fixtures.<file name>`):
// they import './conceptflow-mini/…' as a drawing asset does, resolved to the kit's sources.
import {mkdirSync, readFileSync, readdirSync} from 'node:fs';
import path from 'node:path';
import {pathToFileURL, fileURLToPath} from 'node:url';
import {build} from 'esbuild';

const here = path.dirname(fileURLToPath(import.meta.url));
const kit = path.join(here, '..', 'src', 'conceptflow-mini');
const fixtures = path.join(here, '..', '..', 'tests', 'fixtures');
const drawings = path.join(here, 'fixtures');
const src = path.join(here, '..', 'src');

/** Stand-in for the `remotion` module: one frame of a 1920x1080, 30 fps video. */
const REMOTION_STUB = `
import React from 'react';
let frame = 0;
let inputProps = {};
export function setFrame(f) { frame = f; }
export function setInputProps(p) { inputProps = p; }
export const useCurrentFrame = () => frame;
export const useVideoConfig = () => ({width: 1920, height: 1080, fps: 30, durationInFrames: 300, id: 'kit-test'});
export const getInputProps = () => inputProps;
export const AbsoluteFill = ({children, style}) => React.createElement('div', {style}, children);
`;

const drawingFiles = readdirSync(drawings).filter((f) => f.endsWith('.tsx'));
const ENTRY = `
export * from './illustration';
export * as skeleton from './skeleton';
export * as person from './person';
export {LookProvider} from './film';
export {setFrame, setInputProps} from 'remotion';
${drawingFiles.map((f) => `import * as drawing_${f.replace(/\W/g, '_')} from ${JSON.stringify(path.join(drawings, f))};`).join('\n')}
export const fixtures = {${drawingFiles.map((f) => `${JSON.stringify(f.replace(/\.tsx$/, ''))}: drawing_${f.replace(/\W/g, '_')}`).join(', ')}};
`;

let loaded;

/**
 * The kit (illustration, skeleton, person, LookProvider), React and `render(element)` which returns
 * the static markup of `element` drawn in the kit's preview light at frame 0.
 */
export async function loadKitRenderer() {
  if (loaded) return loaded;
  // Inside node_modules so the externals ('react', '@remotion/*') resolve.
  const dir = path.join(here, '..', 'node_modules', '.kit-test');
  mkdirSync(dir, {recursive: true});
  const out = path.join(dir, 'kit_render.mjs');
  await build({
    stdin: {contents: ENTRY, resolveDir: kit, loader: 'ts'},
    outfile: out,
    bundle: true,
    format: 'esm',
    platform: 'node',
    jsx: 'automatic',
    external: ['react', 'react/jsx-runtime', 'react-dom', '@remotion/*'],
    logLevel: 'silent',
    plugins: [
      {
        name: 'drawing-imports',
        setup(b) {
          b.onResolve({filter: /^\.\/conceptflow-mini\//}, (args) =>
            args.importer.startsWith(drawings) ? b.resolve(args.path, {resolveDir: src, kind: args.kind}) : undefined,
          );
        },
      },
      {
        name: 'remotion-stub',
        setup(b) {
          b.onResolve({filter: /^remotion$/}, () => ({path: 'remotion-stub', namespace: 'remotion-stub'}));
          b.onLoad({filter: /.*/, namespace: 'remotion-stub'}, () => ({contents: REMOTION_STUB, loader: 'js', resolveDir: dir}));
        },
      },
    ],
  });
  const K = await import(pathToFileURL(out).href);
  const React = (await import('react')).default;
  const {renderToStaticMarkup} = await import('react-dom/server');
  const kitTokens = JSON.parse(readFileSync(path.join(fixtures, 'phatsang_kit.json'), 'utf8'));
  const materials = JSON.parse(readFileSync(path.join(fixtures, 'materials.json'), 'utf8'));
  K.setInputProps({kit: kitTokens, materials});
  const render = (element, frame = 0) => {
    K.setFrame(frame);
    return quietly(() => renderToStaticMarkup(React.createElement(K.LookProvider, {look: kitTokens.previewLook}, element)));
  };
  loaded = {K, React, h: React.createElement, render};
  return loaded;
}

/** Runs `fn` without React's server-render notice that layout effects do not run on the server. */
function quietly(fn) {
  const error = console.error;
  console.error = (...args) => {
    if (typeof args[0] === 'string' && args[0].includes('useLayoutEffect does nothing on the server')) return;
    error(...args);
  };
  try {
    return fn();
  } finally {
    console.error = error;
  }
}

/** How many times `needle` occurs in `text`. */
export function count(text, needle) {
  return text.split(needle).length - 1;
}
