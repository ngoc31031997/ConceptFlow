'use strict';

const express = require('express');
const request = require('supertest');
const { visualAssetManifestRouter } = require('../../src/routes/visualAssetManifest');

const ok = () => ({
  request: jest.fn().mockResolvedValue({ status: 200, headers: new Map(), body: { ok: true } }),
});

function buildApp(plain, ai = ok()) {
  const app = express();
  app.use(express.json());
  app.use((req, _res, next) => {
    req.requestId = 'test-id';
    next();
  });
  app.use(visualAssetManifestRouter(plain, ai));
  return app;
}

describe('asset manifest routing', () => {
  const base = '/v1/projects/test-am-gw/asset-manifest';

  test.each([
    ['get', base],
    ['post', `${base}/rebuild`],
    ['post', `${base}/findings/FND-001/accept`],
    ['post', `${base}/findings/accept-all`],
    ['post', `${base}/lock`],
    ['get', `${base}/versions/1`],
    ['get', `${base}/proposals`],
    ['get', `${base}/proposals/PRP-001/impact`],
    ['post', `${base}/proposals/PRP-001/drop`],
    ['post', `${base}/proposals/PRP-001/approve`],
  ])('%s %s goes to visual-service', async (method, path) => {
    const plain = ok();
    const ai = ok();
    const res = await request(buildApp(plain, ai))[method](path).send({});
    expect(res.status).toBe(200);
    expect(ai.request).not.toHaveBeenCalled();
    expect(plain.request).toHaveBeenCalledWith(
      expect.objectContaining({ method: method.toUpperCase(), path }),
    );
  });

  test('POST proposals/generate goes to visual-service through the AI client with the X-External-AI header', async () => {
    const plain = ok();
    const ai = ok();
    const path = `${base}/proposals/generate`;
    const res = await request(buildApp(plain, ai))
      .post(path)
      .set('X-External-AI', 'prompt')
      .send({ note: 'n' });
    expect(res.status).toBe(200);
    expect(plain.request).not.toHaveBeenCalled();
    expect(ai.request).toHaveBeenCalledWith(
      expect.objectContaining({
        method: 'POST',
        path,
        headers: expect.objectContaining({ 'x-external-ai': 'prompt' }),
      }),
    );
  });

  test('a 409 from visual-service passes through with its code', async () => {
    const body = { error: 'Chốt tài nguyên trước', code: 'manifest_not_ready' };
    const plain = {
      request: jest.fn().mockResolvedValue({ status: 409, headers: new Map(), body }),
    };
    const res = await request(buildApp(plain)).post(`${base}/lock`).send({});
    expect(res.status).toBe(409);
    expect(res.body).toEqual(body);
  });
});
