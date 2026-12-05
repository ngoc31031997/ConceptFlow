'use strict';

const express = require('express');
const request = require('supertest');
const { visualMotionSpecRouter } = require('../../src/routes/visualMotionSpec');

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
  app.use(visualMotionSpecRouter(plain, ai));
  return app;
}

describe('motion spec routing', () => {
  const base = '/v1/projects/test-ms-gw/motion-spec';
  const exportPath = '/v1/projects/test-ms-gw/documents/motion-spec.json';

  test.each([
    ['get', base],
    ['get', `${base}/inputs/impact`],
    ['post', `${base}/inputs/refresh`],
    ['put', `${base}/model`],
    ['post', `${base}/beats/b1/confirm`],
    ['put', `${base}/shots/SH-001`],
    ['post', `${base}/lock`],
    ['post', `${base}/unlock`],
    ['get', `${base}/versions/1`],
    ['get', exportPath],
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

  test('the export keeps its query (draft or version)', async () => {
    const plain = ok();
    await request(buildApp(plain)).get(`${exportPath}?draft=true`);
    expect(plain.request).toHaveBeenCalledWith(
      expect.objectContaining({ path: exportPath, query: expect.objectContaining({ draft: 'true' }) }),
    );
  });

  test('POST beats/:beat/generate goes through the AI client with the X-External-AI header', async () => {
    const plain = ok();
    const ai = ok();
    const path = `${base}/beats/b2/generate`;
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
        body: { note: 'n' },
        headers: expect.objectContaining({ 'x-external-ai': 'prompt' }),
      }),
    );
  });

  test('a 409 from visual-service passes through with its code', async () => {
    const body = { error: 'Còn lỗi máy kiểm', code: 'checks_failed', blockers: ['x'] };
    const plain = {
      request: jest.fn().mockResolvedValue({ status: 409, headers: new Map(), body }),
    };
    const res = await request(buildApp(plain)).post(`${base}/lock`).send({});
    expect(res.status).toBe(409);
    expect(res.body).toEqual(body);
  });
});
