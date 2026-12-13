'use strict';

const path = require('path');
const express = require('express');
const { proxyHandler } = require('../handlers/proxyHandler');
const { sharedFileHandler } = require('../handlers/sharedFileHandler');

const PROJECT_ID = /^[A-Za-z0-9_-]{1,64}$/;
const VERSION_DIR = /^v[1-9][0-9]*$/;
const SHOT_MP4 = /^SH-\d{3}_v\d+\.mp4$/;
const SHOT_PNG = /^SH-\d{3}_v\d+\.png$/;

/**
 * Step 16 "Sản xuất animation" (docs/contracts/animation-production-v1.md),
 * forwarded to visual-service. Only `generate` asks the AI, so it goes through
 * `visualAiClient` (no gateway timeout); the rest is deterministic and uses
 * `visualClient`. The `X-External-AI` header passes through with the rest. The
 * AI run routes (`/visual/ai-runs`) are mounted by the storyboard router.
 *
 * The shot videos and last frames that rendering writes to
 * `<sharedDir>/{id}/animation/v{n}/shots` are served here by name, with HTTP
 * Range support. Any other version folder or file name is a 400.
 *
 * @param {import('../clients/httpClient').HttpClient} visualClient
 * @param {import('../clients/httpClient').HttpClient} visualAiClient
 * @param {string} sharedDir - root of the shared volume
 */
function visualAnimationProductionRouter(visualClient, visualAiClient, sharedDir) {
  const router = express.Router();
  const base = '/v1/projects/:id/animation-production';
  const plain = proxyHandler(visualClient, 'visual-service');
  const ai = proxyHandler(visualAiClient, 'visual-service');
  router.get(base, plain);
  router.post(`${base}/inputs/refresh`, plain);
  router.put(`${base}/model`, plain);
  router.post(`${base}/shots/:shot/generate`, ai);
  router.put(`${base}/shots/:shot/timeline`, plain);
  router.post(`${base}/shots/:shot/confirm`, plain);
  router.post(`${base}/shots/:shot/render`, plain);
  router.post(`${base}/render`, plain);
  router.post(`${base}/builds/:build/cancel`, plain);
  router.post(`${base}/lock`, plain);
  router.post(`${base}/unlock`, plain);
  router.get(`${base}/versions/:version`, plain);

  // The files of the step: latest locked version, `?version=n` or `?draft=true`.
  router.get('/v1/projects/:id/documents/animation-production.json', plain);
  router.get('/v1/projects/:id/documents/shot-status.csv', plain);

  router.get('/v1/projects/:id/animation/:version/shots/:file', (req, res, next) => {
    const { id, version, file } = req.params;
    if (!PROJECT_ID.test(id)) {
      res.status(404).json({ error: 'file_not_found' });
      return;
    }
    const isVideo = SHOT_MP4.test(file);
    if (!VERSION_DIR.test(version) || (!isVideo && !SHOT_PNG.test(file))) {
      res.status(400).json({ error: 'invalid_file' });
      return;
    }
    const dir = path.join(sharedDir, id, 'animation', version, 'shots');
    sharedFileHandler(dir, {
      param: 'file',
      namePattern: isVideo ? SHOT_MP4 : SHOT_PNG,
      contentType: isVideo ? 'video/mp4' : 'image/png',
    })(req, res, next);
  });
  return router;
}

module.exports = { visualAnimationProductionRouter };
