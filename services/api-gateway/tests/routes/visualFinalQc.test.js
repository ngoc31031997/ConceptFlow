'use strict';

const express = require('express');
const request = require('supertest');
const { visualFinalQcRouter } = require('../../src/routes/visualFinalQc');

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
  app.use(visualFinalQcRouter(plain, ai));
  return app;
}

describe('final QC routing', () => {
  const base = '/v1/projects/test-fq-gw/final-qc';
  const documents = '/v1/projects/test-fq-gw/documents';

  test.each([
    ['get', base],
    ['post', `${base}/inputs/refresh`],
    ['post', `${base}/measure`],
    ['post', `${base}/measures/2/cancel`],
    ['put', `${base}/items/C-01`],
    ['post', `${base}/items/T-03/accept`],
    ['post', `${base}/items/T-03/unaccept`],
    ['post', `${base}/issues`],
    ['put', `${base}/issues/QC-ISSUE-001`],
    ['post', `${base}/issues/QC-ISSUE-001/accept`],
    ['delete', `${base}/issues/QC-ISSUE-001`],
    ['put', `${base}/model`],
    ['post', `${base}/lock`],
    ['post', `${base}/unlock`],
    ['get', `${base}/versions/1`],
    ['get', `${documents}/final-qc.json`],
    ['get', `${documents}/final-qc-report.md`],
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

  test('the AI content review goes through the AI client with the X-External-AI header', async () => {
    const plain = answering();
    const ai = answering();
    const route = `${base}/content/review`;
    await request(buildApp(plain, ai)).post(route).set('X-External-AI', 'prompt').send({ note: 'n' });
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
    await request(buildApp(plain)).get(`${documents}/final-qc-report.md?draft=true`);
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
