'use strict';

const path = require('path');
const express = require('express');
const { proxyHandler } = require('../handlers/proxyHandler');
const { sharedFileHandler } = require('../handlers/sharedFileHandler');

const PROJECT_ID = /^[A-Za-z0-9_-]{1,64}$/;
const VERSION_DIR = /^v[1-9][0-9]*$/;
const MIX_DIR = /^m[1-9][0-9]*$/;

/** The files of a mix directory that may be read, by sub folder, with their content types. */
const MIX_FILES = {
  '': { 'final-mix.wav': 'audio/wav', 'video-with-final-audio.mp4': 'video/mp4' },
  stems: { 'voiceover.wav': 'audio/wav', 'bed.wav': 'audio/wav' },
  'mix-project': { 'mix.json': 'application/json' },
};

/**
 * Step 19 "Âm thanh & mix" (docs/contracts/sound-mix-v1.md), forwarded to
 * visual-service. The step asks no AI and a mix is only queued, so every route
 * uses `visualClient`.
 *
 * The files video-assembly writes to `<sharedDir>/{id}/sound/v{n}/m{m}/` are
 * served here with HTTP Range support. Only the names in MIX_FILES are read;
 * any other name or directory is a 400. The licensed library has its own
 * routes (audioLibrary.js).
 *
 * @param {import('../clients/httpClient').HttpClient} visualClient
 * @param {string} sharedDir - root of the shared volume
 */
function visualSoundMixRouter(visualClient, sharedDir) {
  const router = express.Router();
  const base = '/v1/projects/:id/sound-mix';
  const plain = proxyHandler(visualClient, 'visual-service');
  router.get(base, plain);
  router.post(`${base}/inputs/refresh`, plain);
  router.post(`${base}/tracks`, plain);
  router.put(`${base}/tracks/:track`, plain);
  router.delete(`${base}/tracks/:track`, plain);
  router.put(`${base}/settings`, plain);
  router.post(`${base}/mix`, plain);
  router.post(`${base}/mixes/:mix/cancel`, plain);
  router.put(`${base}/approval`, plain);
  router.post(`${base}/lock`, plain);
  router.post(`${base}/unlock`, plain);
  router.get(`${base}/versions/:version`, plain);

  // The JSON file of the step: latest locked version, `?version=n` or `?draft=true`.
  router.get('/v1/projects/:id/documents/sound-mix.json', plain);

  /** Serves a file of the mix directory's sub folder `sub` when MIX_FILES names it. */
  const serve = (sub) => (req, res, next) => {
    const { id, version, mix, file } = req.params;
    if (!PROJECT_ID.test(id)) {
      res.status(404).json({ error: 'file_not_found' });
      return;
    }
    const named = Object.prototype.hasOwnProperty.call(MIX_FILES[sub], file);
    if (!named || !VERSION_DIR.test(version) || !MIX_DIR.test(mix)) {
      res.status(400).json({ error: 'invalid_file' });
      return;
    }
    const dir = path.join(sharedDir, id, 'sound', version, mix, sub);
    // MIX_FILES has already limited the name, so the pattern only keeps it a plain file name.
    sharedFileHandler(dir, {
      param: 'file',
      namePattern: /^[A-Za-z0-9_.-]+$/,
      contentType: MIX_FILES[sub][file],
    })(req, res, next);
  };

  router.get('/v1/projects/:id/sound/:version/:mix/:file', serve(''));
  router.get('/v1/projects/:id/sound/:version/:mix/stems/:file', serve('stems'));
  router.get('/v1/projects/:id/sound/:version/:mix/mix-project/:file', serve('mix-project'));
  return router;
}

module.exports = { visualSoundMixRouter };
