'use strict';

const express = require('express');
const { proxyHandler } = require('../handlers/proxyHandler');

/**
 * Step 20 "QC cuối" (docs/contracts/final-qc-v1.md), forwarded to visual-service.
 * Only the AI content review waits on a model, so it goes through `visualAiClient`
 * (no gateway timeout) and passes the `X-External-AI` header with the rest; every
 * other route is quick (a measurement is only queued) and uses `visualClient`.
 * The AI run routes (`/visual/ai-runs`) are mounted by the storyboard router. The
 * final video is served by the sound mix router (step 19); this step writes no file.
 *
 * @param {import('../clients/httpClient').HttpClient} visualClient
 * @param {import('../clients/httpClient').HttpClient} visualAiClient
 */
function visualFinalQcRouter(visualClient, visualAiClient) {
  const router = express.Router();
  const base = '/v1/projects/:id/final-qc';
  const plain = proxyHandler(visualClient, 'visual-service');
  const slow = proxyHandler(visualAiClient, 'visual-service');
  router.get(base, plain);
  router.post(`${base}/inputs/refresh`, plain);
  router.post(`${base}/measure`, plain);
  router.post(`${base}/measures/:measure/cancel`, plain);
  router.put(`${base}/items/:item`, plain);
  router.post(`${base}/items/:item/accept`, plain);
  router.post(`${base}/items/:item/unaccept`, plain);
  router.post(`${base}/issues`, plain);
  router.put(`${base}/issues/:issue`, plain);
  router.post(`${base}/issues/:issue/accept`, plain);
  router.delete(`${base}/issues/:issue`, plain);
  router.post(`${base}/content/review`, slow);
  router.put(`${base}/model`, plain);
  router.post(`${base}/lock`, plain);
  router.post(`${base}/unlock`, plain);
  router.get(`${base}/versions/:version`, plain);

  // The files of the step: latest locked version, `?version=n` or `?draft=true`.
  router.get('/v1/projects/:id/documents/final-qc.json', plain);
  router.get('/v1/projects/:id/documents/final-qc-report.md', plain);
  return router;
}

module.exports = { visualFinalQcRouter };
