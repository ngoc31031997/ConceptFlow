'use strict';

const fs = require('fs');
const os = require('os');
const path = require('path');
const express = require('express');
const request = require('supertest');
const { visualEditManifestRouter } = require('../../src/routes/visualEditManifest');

const ok = () => ({
  request: jest.fn().mockResolvedValue({ status: 200, headers: new Map(), body: { ok: true } }),
});

function buildApp(client, sharedDir) {
  const app = express();
  app.use(express.json());
  app.use((req, _res, next) => {
    req.requestId = 'test-id';
    next();
  });
  app.use(visualEditManifestRouter(client, sharedDir));
  return app;
}

describe('edit manifest routing', () => {
  const base = '/v1/projects/test-ed-gw/edit-manifest';
  const exportPath = '/v1/projects/test-ed-gw/documents/edit-manifest.json';

  test.each([
    ['get', base],
    ['post', `${base}/inputs/refresh`],
    ['put', `${base}/clips/SH-001/transition`],
    ['post', `${base}/clips/SH-001/transition/reset`],
    ['post', `${base}/narration`],
    ['post', `${base}/build`],
    ['post', `${base}/builds/2/cancel`],
    ['put', `${base}/approval`],
    ['post', `${base}/lock`],
    ['post', `${base}/unlock`],
    ['get', `${base}/versions/1`],
    ['get', exportPath],
  ])('%s %s goes to visual-service', async (method, route) => {
    const client = ok();
    const res = await request(buildApp(client, os.tmpdir()))[method](route).send({});
    expect(res.status).toBe(200);
    expect(client.request).toHaveBeenCalledWith(
      expect.objectContaining({ method: method.toUpperCase(), path: route }),
    );
  });

  test('a refused build passes through with its checks', async () => {
    const body = { error: 'Chưa dựng được', code: 'checks_failed', checks: [{ code: 'ED-CHAIN' }] };
    const client = { request: jest.fn().mockResolvedValue({ status: 409, headers: new Map(), body }) };
    const res = await request(buildApp(client, os.tmpdir())).post(`${base}/build`).send({});
    expect(res.status).toBe(409);
    expect(res.body).toEqual(body);
  });
});

describe('picture lock file serving', () => {
  let sharedDir;
  const projectId = 'proj-ed';
  const payload = Buffer.from('0123456789abcdefghij');
  const root = `/v1/projects/${projectId}/edit/v1/b3`;

  beforeAll(() => {
    sharedDir = fs.mkdtempSync(path.join(os.tmpdir(), 'ed-gw-'));
    const dir = path.join(sharedDir, projectId, 'edit', 'v1', 'b3');
    fs.mkdirSync(path.join(dir, 'edit-project'), { recursive: true });
    fs.writeFileSync(path.join(dir, 'picture-lock-v1.mp4'), payload);
    fs.writeFileSync(path.join(dir, 'voiceover-v1.wav'), payload);
    fs.writeFileSync(path.join(dir, 'edit-project', 'timeline.json'), '{"build_no":3}');
    fs.writeFileSync(path.join(dir, 'secret.txt'), 'no');
  });

  afterAll(() => {
    fs.rmSync(sharedDir, { recursive: true, force: true });
  });

  const app = () => buildApp(ok(), sharedDir);

  test.each([
    ['picture-lock-v1.mp4', 'video/mp4'],
    ['voiceover-v1.wav', 'audio/wav'],
  ])('serves %s as %s', async (name, type) => {
    const res = await request(app()).get(`${root}/${name}`);
    expect(res.status).toBe(200);
    expect(res.headers['content-type']).toBe(type);
    expect(res.headers['accept-ranges']).toBe('bytes');
    expect(res.body.equals(payload)).toBe(true);
  });

  test('serves the timeline of the edit project', async () => {
    const res = await request(app()).get(`${root}/edit-project/timeline.json`);
    expect(res.status).toBe(200);
    expect(res.body).toEqual({ build_no: 3 });
  });

  test('a Range request returns 206 with the requested bytes', async () => {
    const res = await request(app()).get(`${root}/picture-lock-v1.mp4`).set('Range', 'bytes=2-5');
    expect(res.status).toBe(206);
    expect(res.headers['content-range']).toBe(`bytes 2-5/${payload.length}`);
    expect(res.body.equals(payload.subarray(2, 6))).toBe(true);
  });

  test.each([
    `${root}/secret.txt`,
    `${root}/picture-lock-v2.mp4`,
    `${root}/..%2Fb3%2Fpicture-lock-v1.mp4`,
    `${root}/edit-project/other.json`,
    `${root}/edit-project/..%2Fsecret.txt`,
    `/v1/projects/${projectId}/edit/v0/b3/picture-lock-v0.mp4`,
    `/v1/projects/${projectId}/edit/v1/..%2F..%2Fx/picture-lock-v1.mp4`,
  ])('rejects %s with 400', async (route) => {
    const res = await request(app()).get(route);
    expect(res.status).toBe(400);
  });

  test('a well-formed name with no file behind it returns 404', async () => {
    const res = await request(app()).get(`/v1/projects/${projectId}/edit/v1/b9/picture-lock-v1.mp4`);
    expect(res.status).toBe(404);
  });

  test('an unsafe project id returns 404', async () => {
    const res = await request(app()).get('/v1/projects/bad.id/edit/v1/b3/picture-lock-v1.mp4');
    expect(res.status).toBe(404);
  });
});
