'use strict';

const express = require('express');
const { proxyHandler } = require('../handlers/proxyHandler');

/**
 * Step 12 "Thiết kế tài nguyên" (asset manifest), forwarded straight to
 * visual-service (docs/contracts/asset-manifest-v1.md). Only
 * `proposals/generate` asks the AI, so it goes through `visualAiClient`, which
 * has no gateway timeout; the rest is deterministic and uses `visualClient`.
 * The `X-External-AI` header passes through with the rest.
 *
 * @param {import('../clients/httpClient').HttpClient} visualClient
 * @param {import('../clients/httpClient').HttpClient} visualAiClient
 */
function visualAssetManifestRouter(visualClient, visualAiClient) {
  const router = express.Router();
  const base = '/v1/projects/:id/asset-manifest';
  const plain = proxyHandler(visualClient, 'visual-service');
  const ai = proxyHandler(visualAiClient, 'visual-service');
  router.get(base, plain);
  router.post(`${base}/rebuild`, plain);
  router.post(`${base}/findings/accept-all`, plain);
  router.post(`${base}/findings/:finding/accept`, plain);
  router.post(`${base}/lock`, plain);
  router.get(`${base}/versions/:version`, plain);

  // Proposals: the list, the AI generation, the impact, drop and approve.
  router.get(`${base}/proposals`, plain);
  router.post(`${base}/proposals/generate`, ai);
  router.get(`${base}/proposals/:proposal/impact`, plain);
  router.post(`${base}/proposals/:proposal/drop`, plain);
  router.post(`${base}/proposals/:proposal/approve`, plain);
  return router;
}

module.exports = { visualAssetManifestRouter };
