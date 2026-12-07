'use strict';

const path = require('path');
const express = require('express');
const { proxyHandler } = require('../handlers/proxyHandler');
const { sharedFileHandler } = require('../handlers/sharedFileHandler');

const PROJECT_ID = /^[A-Za-z0-9_-]{1,64}$/;
const VERSION_DIR = /^v([1-9][0-9]*)$/;
const BUILD_DIR = /^b[1-9][0-9]*$/;
const TIMELINE = 'timeline.json';

/** The content type of a file in a build directory of version `n`; null when the name is not served. */
function buildFileType(n, name) {
  if (name === `picture-lock-v${n}.mp4`) return 'video/mp4';
  if (name === `voiceover-v${n}.wav`) return 'audio/wav';
  return null;
}

/**
 * Step 18 "Dựng & compositing" (docs/contracts/edit-manifest-v1.md), forwarded
 * to visual-service. No route asks the AI and a build is only queued, so all of
 * them use `visualClient`.
 *
 * The files video-assembly writes to `<sharedDir>/{id}/edit/v{n}/b{b}/` are
 * served here with HTTP Range support: the picture lock and the voice-over of
 * the directory's version, and `edit-project/timeline.json`. Any other name or
 * directory is a 400.
 *
 * @param {import('../clients/httpClient').HttpClient} visualClient
 * @param {string} sharedDir - root of the shared volume
 */
function visualEditManifestRouter(visualClient, sharedDir) {
  const router = express.Router();
  const base = '/v1/projects/:id/edit-manifest';
  const plain = proxyHandler(visualClient, 'visual-service');
  router.get(base, plain);
  router.post(`${base}/inputs/refresh`, plain);
  router.put(`${base}/clips/:shot/transition`, plain);
  router.post(`${base}/clips/:shot/transition/reset`, plain);
  router.post(`${base}/narration`, plain);
  router.post(`${base}/build`, plain);
  router.post(`${base}/builds/:build/cancel`, plain);
  router.put(`${base}/approval`, plain);
  router.post(`${base}/lock`, plain);
  router.post(`${base}/unlock`, plain);
  router.get(`${base}/versions/:version`, plain);

  // The JSON file of the step: latest locked version, `?version=n` or `?draft=true`.
  router.get('/v1/projects/:id/documents/edit-manifest.json', plain);

  /**
   * Serves the named file of a build directory (or of its `sub` folder) when
   * `typeOf(versionNumber, name)` gives it a content type.
   */
  const serve = (sub, typeOf) => (req, res, next) => {
    const { id, version, build, file } = req.params;
    if (!PROJECT_ID.test(id)) {
      res.status(404).json({ error: 'file_not_found' });
      return;
    }
    const versionDir = VERSION_DIR.exec(version);
    const contentType = versionDir && BUILD_DIR.test(build) ? typeOf(versionDir[1], file) : null;
    if (!contentType) {
      res.status(400).json({ error: 'invalid_file' });
      return;
    }
    const dir = path.join(sharedDir, id, 'edit', version, build, ...sub);
    // `typeOf` has already limited the name, so the pattern only keeps it a plain file name.
    sharedFileHandler(dir, { param: 'file', namePattern: /^[A-Za-z0-9_.-]+$/, contentType })(req, res, next);
  };

  router.get('/v1/projects/:id/edit/:version/:build/:file', serve([], buildFileType));
  router.get(
    '/v1/projects/:id/edit/:version/:build/edit-project/:file',
    serve(['edit-project'], (_n, name) => (name === TIMELINE ? 'application/json' : null)),
  );
  return router;
}

module.exports = { visualEditManifestRouter };
