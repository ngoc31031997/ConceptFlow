'use strict';

const express = require('express');
const { proxyHandler } = require('../handlers/proxyHandler');

/**
 * `GET /v1/asset-types` — the catalog of storyboard asset types (groups, types,
 * the drawer kind and default requirements of each), forwarded straight to
 * rendering, which owns it.
 *
 * @param {import('../clients/httpClient').HttpClient} renderingClient
 */
function assetTypesRouter(renderingClient) {
  const router = express.Router();
  router.get('/v1/asset-types', proxyHandler(renderingClient, 'rendering'));
  return router;
}

module.exports = { assetTypesRouter };
