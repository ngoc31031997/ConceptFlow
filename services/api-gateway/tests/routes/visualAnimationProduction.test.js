'use strict';

const fs = require('fs');
const os = require('os');
const path = require('path');
const express = require('express');
const request = require('supertest');
const { visualAnimationProductionRouter } = require('../../src/routes/visualAnimationProduction');

const answering = (status = 200, body = { ok: true }) => ({
  request: jest.fn().mockResolvedValue({ status, headers: new Map(), body }),
});

function buildApp(plain, ai = answering(), sharedDir = os.tmpdir()) {
  const app = express();
  app.use(express.json());
  app.use((req, _res, next) => {
    req.requestId = 'test-id';
    next();
  });
  app.use(visualAnimationProductionRouter(plain, ai, sharedDir));
  return app;
}

describe('animation production routing', () => {
  const base = '/v1/projects/test-an-gw/animation-production';
  const documents = '/v1/projects/test-an-gw/documents';

  test.each([
    ['get', base],
    ['post', `${base}/inputs/refresh`],
    ['put', `${base}/model`],
    ['put', `${base}/shots/SH-001/timeline`],
    ['post', `${base}/shots/SH-001/confirm`],
    ['post', `${base}/shots/SH-001/render`],
    ['post', `${base}/render`],
    ['post', `${base}/builds/7/cancel`],
    ['post', `${base}/lock`],
    ['post', `${base}/unlock`],
    ['get', `${base}/versions/1`],
    ['get', `${documents}/animation-production.json`],
    ['get', `${documents}/shot-status.csv`],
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

  test('generate goes through the AI client with the X-External-AI header', async () => {
    const plain = answering();
    const ai = answering();
    const route = `${base}/shots/SH-002/generate`;
    const res = await request(buildApp(plain, ai))
      .post(route)
      .set('X-External-AI', 'prompt')
      .send({ note: 'n' });
    expect(res.status).toBe(200);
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
    await request(buildApp(plain)).get(`${documents}/shot-status.csv?draft=true`);
    expect(plain.request).toHaveBeenCalledWith(
      expect.objectContaining({ query: expect.objectContaining({ draft: 'true' }) }),
    );
  });

  test.each([
    [409, { error: 'x', code: 'checks_failed', checks: [{ code: 'AN-OVERLAP' }] }],
    [502, { error: 'đã lưu timeline của SH-001 nhưng chưa render được' }],
  ])('a %s from visual-service passes through with its body', async (status, body) => {
    const res = await request(buildApp(answering(status, body)))
      .post(`${base}/shots/SH-001/render`)
      .send({});
    expect(res.status).toBe(status);
    expect(res.body).toEqual(body);
  });
});

describe('animation shot file serving', () => {
  let sharedDir;
  const projectId = 'proj-an';
  const payload = Buffer.from('0123456789abcdefghij');

  beforeAll(() => {
    sharedDir = fs.mkdtempSync(path.join(os.tmpdir(), 'an-gw-'));
    const dir = path.join(sharedDir, projectId, 'animation', 'v1', 'shots');
    fs.mkdirSync(dir, { recursive: true });
    fs.writeFileSync(path.join(dir, 'SH-001_v2.mp4'), payload);
    fs.writeFileSync(path.join(dir, 'SH-001_v2.png'), payload);
    fs.writeFileSync(path.join(dir, 'SH-001_v2.json'), payload);
    fs.writeFileSync(path.join(sharedDir, projectId, 'SH-001_v9.mp4'), payload);
  });

  afterAll(() => {
    fs.rmSync(sharedDir, { recursive: true, force: true });
  });

  const get = (route) => request(buildApp(answering(), answering(), sharedDir)).get(route);
  const shots = `/v1/projects/${projectId}/animation/v1/shots`;

  test.each([
    ['SH-001_v2.mp4', 'video/mp4'],
    ['SH-001_v2.png', 'image/png'],
  ])('serves %s as %s', async (name, type) => {
    const res = await get(`${shots}/${name}`);
    expect(res.status).toBe(200);
    expect(res.headers['content-type']).toBe(type);
    expect(res.headers['accept-ranges']).toBe('bytes');
  });

  test('a Range request returns 206 with the requested bytes', async () => {
    const res = await get(`${shots}/SH-001_v2.mp4`).set('Range', 'bytes=2-5');
    expect(res.status).toBe(206);
    expect(res.headers['content-range']).toBe(`bytes 2-5/${payload.length}`);
    expect(res.body.equals(payload.subarray(2, 6))).toBe(true);
  });

  test.each([
    `${shots}/SH-001_v2.json`,
    `${shots}/SH-1_v2.mp4`,
    `${shots}/..%2F..%2F..%2FSH-001_v9.mp4`,
    `/v1/projects/${projectId}/animation/v0/shots/SH-001_v2.mp4`,
    `/v1/projects/${projectId}/animation/v1%2F..%2F../shots/SH-001_v2.mp4`,
  ])('refuses %s with 400', async (route) => {
    const res = await get(route);
    expect(res.status).toBe(400);
  });

  test('a well-formed name with no file behind it returns 404', async () => {
    const res = await get(`${shots}/SH-001_v7.mp4`);
    expect(res.status).toBe(404);
  });

  test('an unsafe project id returns 404', async () => {
    const res = await get('/v1/projects/bad.id/animation/v1/shots/SH-001_v2.mp4');
    expect(res.status).toBe(404);
  });
});
