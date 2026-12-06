'use strict';

const express = require('express');
const { proxyHandler } = require('../handlers/proxyHandler');

/**
 * Step 15 "Sản xuất hình" (docs/contracts/asset-production-v1.md), forwarded to
 * visual-service. The step draws nothing and calls no AI, so every route is
 * deterministic and uses the plain `visualClient`. The asset preview is a PNG
 * that visual-service reads from rendering; the proxy handler passes a binary
 * body through with its content type.
 *
 * @param {import('../clients/httpClient').HttpClient} visualClient
 */
function visualAssetProductionRouter(visualClient) {
  const router = express.Router();
  const base = '/v1/projects/:id/asset-production';
  const plain = proxyHandler(visualClient, 'visual-service');
  router.get(base, plain);
  router.post(`${base}/inputs/refresh`, plain);
  router.post(`${base}/assets/:aid/complete`, plain);
  router.post(`${base}/assets/:aid/uncomplete`, plain);
  router.get(`${base}/assets/:aid/preview`, plain);
  router.get(`${base}/assets/:aid/code`, plain);
  router.post(`${base}/lock`, plain);
  router.post(`${base}/unlock`, plain);
  router.get(`${base}/versions/:version`, plain);

  // The JSON file of the step: latest locked version, `?version=n` or `?draft=true`.
  router.get('/v1/projects/:id/documents/asset-production.json', plain);
  return router;
}

module.exports = { visualAssetProductionRouter };
