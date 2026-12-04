'use strict';

const express = require('express');
const request = require('supertest');
const { assetTypesRouter } = require('../../src/routes/assetTypes');
const { UpstreamUnavailableError } = require('../../src/clients/httpClient');

function buildApp(client) {
  const app = express();
  app.use((req, _res, next) => {
    req.requestId = 'test-id';
    next();
  });
  app.use(assetTypesRouter(client));
  return app;
}

describe('asset types routing', () => {
  test('the catalog is forwarded from rendering unchanged', async () => {
    const body = { groups: [{ group_id: 'prop', label: 'Đạo cụ' }], types: [{ type_id: 'device', group_id: 'prop', kind: 'prop', label: 'Máy', needs_articulation: true, needs_states: true, layer_hints: '' }] };
    const client = { request: jest.fn().mockResolvedValue({ status: 200, headers: new Map(), body }) };

    const res = await request(buildApp(client)).get('/v1/asset-types');

    expect(res.status).toBe(200);
    expect(res.body).toEqual(body);
    expect(client.request).toHaveBeenCalledWith(expect.objectContaining({ method: 'GET', path: '/v1/asset-types' }));
  });

  test('a rendering error is mirrored with its status and body', async () => {
    const client = { request: jest.fn().mockResolvedValue({ status: 500, headers: new Map(), body: { error: 'asset catalog unavailable' } }) };

    const res = await request(buildApp(client)).get('/v1/asset-types');

    expect(res.status).toBe(500);
    expect(res.body).toEqual({ error: 'asset catalog unavailable' });
  });

  test('an unreachable rendering is a 502 naming it', async () => {
    const client = { request: jest.fn().mockRejectedValue(new UpstreamUnavailableError('down')) };

    const res = await request(buildApp(client)).get('/v1/asset-types');

    expect(res.status).toBe(502);
    expect(res.body).toEqual({ error: 'upstream_unavailable', service: 'rendering' });
  });
});
