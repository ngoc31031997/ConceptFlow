'use strict';

const path = require('path');
const express = require('express');
const { proxyHandler } = require('../handlers/proxyHandler');
const { sharedFileHandler } = require('../handlers/sharedFileHandler');

const ANIMATIC_MP4 = /^animatic-v[1-9][0-9]*\.mp4$/;
const VOICEOVER_WAV = /^voiceover-temp-v[1-9][0-9]*\.wav$/;

/**
 * Step 14 "Animatic và duyệt tiền kỳ" (docs/contracts/animatic-review-v1.md),
 * forwarded to visual-service. Only `POST review` asks the AI, so it goes
 * through `visualAiClient` (no gateway timeout); the rest is deterministic and
 * uses `visualClient`. The `X-External-AI` header passes through with the rest.
 * The AI run routes (`/visual/ai-runs`) are shared with the earlier steps and
 * mounted by the storyboard router.
 *
 * The animatic files that video-assembly writes to `<sharedDir>/{id}/animatic`
 * are served here by name, with HTTP Range support. Only the two name patterns
 * are served; any other name is a 400.
 *
 * @param {import('../clients/httpClient').HttpClient} visualClient
 * @param {import('../clients/httpClient').HttpClient} visualAiClient
 * @param {string} sharedDir - root of the shared volume
 */
function visualAnimaticReviewRouter(visualClient, visualAiClient, sharedDir) {
  const router = express.Router();
  const base = '/v1/projects/:id/animatic-review';
  const plain = proxyHandler(visualClient, 'visual-service');
  const ai = proxyHandler(visualAiClient, 'visual-service');
  router.get(base, plain);
  router.post(`${base}/inputs/refresh`, plain);
  router.post(`${base}/voice`, plain);
  router.post(`${base}/build`, plain);
  router.put(`${base}/summary`, plain);
  router.post(`${base}/issues`, plain);
  router.put(`${base}/issues/:issue`, plain);
  router.delete(`${base}/issues/:issue`, plain);
  router.post(`${base}/review`, ai);
  router.put(`${base}/decision`, plain);
  router.post(`${base}/lock`, plain);
  router.post(`${base}/unlock`, plain);
  router.get(`${base}/versions/:version`, plain);
  router.put(`${base}/model`, plain);

  // The JSON file of the step: latest locked version, `?version=n` or `?draft=true`.
  router.get('/v1/projects/:id/documents/animatic-review.json', plain);

  // Animatic video and temporary voice-over, written by video-assembly. The
  // handler is picked by the file name, so a name outside both patterns is a 400.
  router.get('/v1/projects/:id/animatic/:file', (req, res, next) => {
    if (!/^[A-Za-z0-9_-]{1,64}$/.test(req.params.id)) {
      res.status(404).json({ error: 'file_not_found' });
      return;
    }
    const dir = path.join(sharedDir, req.params.id, 'animatic');
    const { file } = req.params;
    if (ANIMATIC_MP4.test(file)) {
      sharedFileHandler(dir, { param: 'file', namePattern: ANIMATIC_MP4, contentType: 'video/mp4' })(req, res, next);
      return;
    }
    if (VOICEOVER_WAV.test(file)) {
      sharedFileHandler(dir, { param: 'file', namePattern: VOICEOVER_WAV, contentType: 'audio/wav' })(req, res, next);
      return;
    }
    res.status(400).json({ error: 'invalid_file' });
  });
  return router;
}

module.exports = { visualAnimaticReviewRouter };
