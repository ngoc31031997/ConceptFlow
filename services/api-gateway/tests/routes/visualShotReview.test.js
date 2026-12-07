'use strict';

const express = require('express');
const request = require('supertest');
const { visualShotReviewRouter } = require('../../src/routes/visualShotReview');

const answering = (status = 200, body = { ok: true }) => ({
  request: jest.fn().mockResolvedValue({ status, headers: new Map(), body }),
});

function buildApp(plain, ai = answering()) {
  const app = express();
  app.use(express.json());
  app.use((req, _res, next) => {
    req.requestId = 'test-id';
    next();
  });
  app.use(visualShotReviewRouter(plain, ai));
  return app;
}

describe('shot review routing', () => {
  const base = '/v1/projects/test-sr-gw/shot-review';
  const documents = '/v1/projects/test-sr-gw/documents';

  test.each([
    ['get', base],
    ['put', `${base}/model`],
    ['put', `${base}/shots/SH-001/decision`],
    ['post', `${base}/shots/SH-001/fix`],
    ['post', `${base}/issues`],
    ['put', `${base}/issues/SR-001`],
    ['post', `${base}/issues/SR-001/close`],
    ['post', `${base}/issues/SR-001/reopen`],
    ['delete', `${base}/issues/SR-001`],
    ['post', `${base}/lock`],
    ['post', `${base}/unlock`],
    ['get', `${base}/versions/1`],
    ['get', `${documents}/shot-review.json`],
    ['get', `${documents}/shot-review-log.csv`],
  ])('%s %s goes to visual-service', async (method, route) => {
    const plain = answering();
    const ai = answering();
    const res = await request(buildApp(plain, ai))[method](route).send({});
    expect(res.status).toBe(200);
    expect(ai.request).not.toHaveBeenCalled();
    expect(plain.request).toHaveBeenCalledWith(
      expect.objectContaining({ method: method.toUpperCase(), path: route }),
    );
  });

  test.each([`${base}/inputs/refresh`, `${base}/shots/SH-001/measure`])(
    'post %s waits without a gateway timeout',
    async (route) => {
      const plain = answering();
      const ai = answering();
      await request(buildApp(plain, ai)).post(route).send({ revision: 1 });
      expect(plain.request).not.toHaveBeenCalled();
      expect(ai.request).toHaveBeenCalledWith(expect.objectContaining({ path: route }));
    },
  );

  test('the AI review goes through the AI client with the X-External-AI header', async () => {
    const plain = answering();
    const ai = answering();
    const route = `${base}/shots/SH-002/review`;
    await request(buildApp(plain, ai))
      .post(route)
      .set('X-External-AI', 'prompt')
      .send({ note: 'n' });
    expect(plain.request).not.toHaveBeenCalled();
    expect(ai.request).toHaveBeenCalledWith(
      expect.objectContaining({
        method: 'POST',
        path: route,
        body: { note: 'n' },
        headers: expect.objectContaining({ 'x-external-ai': 'prompt' }),
      }),
    );
  });

  test('the export keeps its query', async () => {
    const plain = answering();
    await request(buildApp(plain)).get(`${documents}/shot-review-log.csv?draft=true`);
    expect(plain.request).toHaveBeenCalledWith(
      expect.objectContaining({ query: expect.objectContaining({ draft: 'true' }) }),
    );
  });

  test('a refusal from visual-service passes through with its body', async () => {
    const body = { error: 'chưa chốt được', code: 'checks_failed', blockers: ['x'] };
    const res = await request(buildApp(answering(409, body))).post(`${base}/lock`).send({});
    expect(res.status).toBe(409);
    expect(res.body).toEqual(body);
  });
});
