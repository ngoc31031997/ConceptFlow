'use strict';

const express = require('express');
const request = require('supertest');
const { UpstreamUnavailableError } = require('../../src/clients/httpClient');
const { visualAssetProductionRouter } = require('../../src/routes/visualAssetProduction');

const ok = () => ({
  request: jest.fn().mockResolvedValue({ status: 200, headers: new Map(), body: { ok: true } }),
});

function buildApp(client) {
  const app = express();
  app.use(express.json());
  app.use((req, _res, next) => {
    req.requestId = 'test-id';
    next();
  });
  app.use(visualAssetProductionRouter(client));
  return app;
}

describe('asset production routing', () => {
  const base = '/v1/projects/test-ap-gw/asset-production';
  const exportPath = '/v1/projects/test-ap-gw/documents/asset-production.json';

  test.each([
    ['get', base],
    ['post', `${base}/inputs/refresh`],
    ['post', `${base}/assets/AST-OBS-001/complete`],
    ['post', `${base}/assets/AST-OBS-001/uncomplete`],
    ['get', `${base}/assets/AST-OBS-001/code`],
    ['post', `${base}/lock`],
    ['post', `${base}/unlock`],
    ['get', `${base}/versions/2`],
    ['get', exportPath],
  ])('%s %s goes to visual-service', async (method, path) => {
    const client = ok();
    const res = await request(buildApp(client))[method](path).send({});
    expect(res.status).toBe(200);
    expect(client.request).toHaveBeenCalledWith(
      expect.objectContaining({ method: method.toUpperCase(), path }),
    );
  });

  test('the export keeps its query (draft or version)', async () => {
    const client = ok();
    await request(buildApp(client)).get(`${exportPath}?version=2`);
    expect(client.request).toHaveBeenCalledWith(
      expect.objectContaining({ path: exportPath, query: expect.objectContaining({ version: '2' }) }),
    );
  });

  test('the asset preview passes the PNG through with its content type', async () => {
    const png = Buffer.from([0x89, 0x50, 0x4e, 0x47]);
    const client = {
      request: jest.fn().mockResolvedValue({
        status: 200,
        headers: new Map([['content-type', 'image/png']]),
        body: png,
      }),
    };
    const res = await request(buildApp(client))
      .get(`${base}/assets/AST-OBS-001/preview`)
      .buffer(true)
      .parse((r, cb) => {
        const chunks = [];
        r.on('data', (c) => chunks.push(c));
        r.on('end', () => cb(null, Buffer.concat(chunks)));
      });
    expect(res.status).toBe(200);
    expect(res.headers['content-type']).toBe('image/png');
    expect(Buffer.compare(res.body, png)).toBe(0);
  });

  test('the export keeps its Content-Disposition', async () => {
    const client = {
      request: jest.fn().mockResolvedValue({
        status: 200,
        headers: new Map([
          ['content-type', 'application/json'],
          ['content-disposition', 'attachment; filename="asset-production.json"'],
        ]),
        body: Buffer.from('{}'),
      }),
    };
    const res = await request(buildApp(client)).get(exportPath);
    expect(res.headers['content-disposition']).toBe('attachment; filename="asset-production.json"');
  });

  test('a 409 from visual-service passes through with its code', async () => {
    const body = { error: 'Còn lỗi máy kiểm', code: 'checks_failed', blockers: ['x'] };
    const client = {
      request: jest.fn().mockResolvedValue({ status: 409, headers: new Map(), body }),
    };
    const res = await request(buildApp(client)).post(`${base}/lock`).send({ note: '' });
    expect(res.status).toBe(409);
    expect(res.body).toEqual(body);
  });

  test('visual-service down is a 502', async () => {
    const client = { request: jest.fn().mockRejectedValue(new UpstreamUnavailableError('down')) };
    const res = await request(buildApp(client)).get(base);
    expect(res.status).toBe(502);
    expect(res.body).toEqual({ error: 'upstream_unavailable', service: 'visual-service' });
  });
});
