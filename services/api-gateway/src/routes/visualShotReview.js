'use strict';

const express = require('express');
const { proxyHandler } = require('../handlers/proxyHandler');

/**
 * Step 17 "Review shot & sửa" (docs/contracts/shot-review-v1.md), forwarded to
 * visual-service. Only a shot's `review` asks the AI, so it goes through
 * `visualAiClient` (no gateway timeout). Refreshing the inputs and measuring a
 * shot wait for rendering to read mp4 files one after another, so they use it
 * too; the rest is quick and uses `visualClient`. The `X-External-AI` header
 * passes through with the rest. The AI run routes (`/visual/ai-runs`) are
 * mounted by the storyboard router, and the shot videos are served by the
 * animation production router.
 *
 * @param {import('../clients/httpClient').HttpClient} visualClient
 * @param {import('../clients/httpClient').HttpClient} visualAiClient
 */
function visualShotReviewRouter(visualClient, visualAiClient) {
  const router = express.Router();
  const base = '/v1/projects/:id/shot-review';
  const plain = proxyHandler(visualClient, 'visual-service');
  const slow = proxyHandler(visualAiClient, 'visual-service');
  router.get(base, plain);
  router.post(`${base}/inputs/refresh`, slow);
  router.put(`${base}/model`, plain);
  router.post(`${base}/shots/:shot/review`, slow);
  router.put(`${base}/shots/:shot/decision`, plain);
  router.post(`${base}/shots/:shot/measure`, slow);
  router.post(`${base}/shots/:shot/fix`, plain);
  router.post(`${base}/issues`, plain);
  router.put(`${base}/issues/:issue`, plain);
  router.post(`${base}/issues/:issue/close`, plain);
  router.post(`${base}/issues/:issue/reopen`, plain);
  router.delete(`${base}/issues/:issue`, plain);
  router.post(`${base}/lock`, plain);
  router.post(`${base}/unlock`, plain);
  router.get(`${base}/versions/:version`, plain);

  // The files of the step: latest locked version, `?version=n` or `?draft=true`.
  router.get('/v1/projects/:id/documents/shot-review.json', plain);
  router.get('/v1/projects/:id/documents/shot-review-log.csv', plain);
  return router;
}

module.exports = { visualShotReviewRouter };
