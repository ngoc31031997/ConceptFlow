'use strict';

const fs = require('fs');
const os = require('os');
const path = require('path');
const express = require('express');
const request = require('supertest');
const { visualAnimaticReviewRouter } = require('../../src/routes/visualAnimaticReview');

const ok = () => ({
  request: jest.fn().mockResolvedValue({ status: 200, headers: new Map(), body: { ok: true } }),
});

function buildApp(plain, ai = ok(), sharedDir) {
  const app = express();
  app.use(express.json());
  app.use((req, _res, next) => {
    req.requestId = 'test-id';
    next();
  });
  app.use(visualAnimaticReviewRouter(plain, ai, sharedDir));
  return app;
}

describe('animatic review routing', () => {
  const base = '/v1/projects/test-ar-gw/animatic-review';
  const exportPath = '/v1/projects/test-ar-gw/documents/animatic-review.json';

  test.each([
    ['get', base],
    ['post', `${base}/inputs/refresh`],
    ['post', `${base}/voice`],
    ['post', `${base}/build`],
    ['put', `${base}/summary`],
    ['post', `${base}/issues`],
    ['put', `${base}/issues/ANI-001`],
    ['delete', `${base}/issues/ANI-001`],
    ['put', `${base}/decision`],
    ['post', `${base}/lock`],
    ['post', `${base}/unlock`],
    ['get', `${base}/versions/1`],
    ['put', `${base}/model`],
    ['get', exportPath],
  ])('%s %s goes to visual-service', async (method, path) => {
    const plain = ok();
    const ai = ok();
    const res = await request(buildApp(plain, ai, os.tmpdir()))[method](path).send({});
    expect(res.status).toBe(200);
    expect(ai.request).not.toHaveBeenCalled();
    expect(plain.request).toHaveBeenCalledWith(
      expect.objectContaining({ method: method.toUpperCase(), path }),
    );
  });

  test('the export keeps its query (draft or version)', async () => {
    const plain = ok();
    await request(buildApp(plain, ok(), os.tmpdir())).get(`${exportPath}?draft=true`);
    expect(plain.request).toHaveBeenCalledWith(
      expect.objectContaining({ path: exportPath, query: expect.objectContaining({ draft: 'true' }) }),
    );
  });

  test('POST review goes through the AI client with the X-External-AI header', async () => {
    const plain = ok();
    const ai = ok();
    const path = `${base}/review`;
    const res = await request(buildApp(plain, ai, os.tmpdir()))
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
    const res = await request(buildApp(plain, ok(), os.tmpdir())).post(`${base}/lock`).send({});
    expect(res.status).toBe(409);
    expect(res.body).toEqual(body);
  });
});

describe('animatic file serving', () => {
  let sharedDir;
  const projectId = 'proj-ar';
  const payload = Buffer.from('0123456789abcdefghij');

  beforeAll(() => {
    sharedDir = fs.mkdtempSync(path.join(os.tmpdir(), 'ar-gw-'));
    const dir = path.join(sharedDir, projectId, 'animatic');
    fs.mkdirSync(dir, { recursive: true });
    fs.writeFileSync(path.join(dir, 'animatic-v1.mp4'), payload);
    fs.writeFileSync(path.join(dir, 'voiceover-temp-v2.wav'), payload);
  });

  afterAll(() => {
    fs.rmSync(sharedDir, { recursive: true, force: true });
  });

  const app = () => buildApp(ok(), ok(), sharedDir);

  test('serves the animatic video as video/mp4', async () => {
    const res = await request(app()).get(`/v1/projects/${projectId}/animatic/animatic-v1.mp4`);
    expect(res.status).toBe(200);
    expect(res.headers['content-type']).toBe('video/mp4');
    expect(res.headers['accept-ranges']).toBe('bytes');
    expect(res.body.equals(payload)).toBe(true);
  });

  test('serves the temporary voice-over as audio/wav', async () => {
    const res = await request(app()).get(`/v1/projects/${projectId}/animatic/voiceover-temp-v2.wav`);
    expect(res.status).toBe(200);
    expect(res.headers['content-type']).toBe('audio/wav');
  });

  test('a Range request returns 206 with the requested bytes', async () => {
    const res = await request(app())
      .get(`/v1/projects/${projectId}/animatic/animatic-v1.mp4`)
      .set('Range', 'bytes=2-5');
    expect(res.status).toBe(206);
    expect(res.headers['content-range']).toBe(`bytes 2-5/${payload.length}`);
    expect(res.body.equals(payload.subarray(2, 6))).toBe(true);
  });

  test.each([
    'animatic-v0.mp4',
    'animatic-v1.mov',
    'animatic-v01.mp4',
    'voiceover-temp-v1.mp3',
    '..%2Fanimatic-v1.mp4',
    'other.wav',
  ])('rejects the name %s with 400', async (name) => {
    const res = await request(app()).get(`/v1/projects/${projectId}/animatic/${name}`);
    expect(res.status).toBe(400);
  });

  test('a well-formed name with no file behind it returns 404', async () => {
    const res = await request(app()).get(`/v1/projects/${projectId}/animatic/animatic-v9.mp4`);
    expect(res.status).toBe(404);
  });

  test('an unsafe project id returns 404', async () => {
    const res = await request(app()).get('/v1/projects/bad.id/animatic/animatic-v1.mp4');
    expect(res.status).toBe(404);
  });
});
