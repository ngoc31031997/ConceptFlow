'use strict';

const express = require('express');
const { proxyHandler } = require('../handlers/proxyHandler');

/**
 * Step 13 "Thiết kế chuyển động" (motion spec), forwarded straight to
 * visual-service (docs/contracts/motion-spec-v1.md). Only
 * `beats/:beat/generate` asks the AI, so it goes through `visualAiClient`,
 * which has no gateway timeout; the rest is deterministic and uses
 * `visualClient`. The `X-External-AI` header passes through with the rest.
 * The AI run routes (`/visual/ai-runs`) are shared with steps 8 to 12 and
 * mounted by the storyboard router.
 *
 * @param {import('../clients/httpClient').HttpClient} visualClient
 * @param {import('../clients/httpClient').HttpClient} visualAiClient
 */
function visualMotionSpecRouter(visualClient, visualAiClient) {
  const router = express.Router();
  const base = '/v1/projects/:id/motion-spec';
  const plain = proxyHandler(visualClient, 'visual-service');
  const ai = proxyHandler(visualAiClient, 'visual-service');
  router.get(base, plain);
  router.get(`${base}/inputs/impact`, plain);
  router.post(`${base}/inputs/refresh`, plain);
  router.put(`${base}/model`, plain);
  router.post(`${base}/beats/:beat/generate`, ai);
  router.post(`${base}/beats/:beat/confirm`, plain);
  router.put(`${base}/shots/:shot`, plain);
  router.post(`${base}/lock`, plain);
  router.post(`${base}/unlock`, plain);
  router.get(`${base}/versions/:version`, plain);

  // The JSON file of the step: latest locked version, `?version=n` or `?draft=true`.
  router.get('/v1/projects/:id/documents/motion-spec.json', plain);
  return router;
}

module.exports = { visualMotionSpecRouter };
