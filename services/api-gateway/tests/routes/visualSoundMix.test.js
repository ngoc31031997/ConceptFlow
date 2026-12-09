'use strict';

const fs = require('fs');
const os = require('os');
const path = require('path');
const express = require('express');
const request = require('supertest');
const { visualSoundMixRouter } = require('../../src/routes/visualSoundMix');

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
  app.use(visualSoundMixRouter(client, sharedDir));
  return app;
}

describe('sound mix routing', () => {
  const base = '/v1/projects/test-sm-gw/sound-mix';
  const exportPath = '/v1/projects/test-sm-gw/documents/sound-mix.json';

  test.each([
    ['get', base],
    ['post', `${base}/inputs/refresh`],
    ['post', `${base}/tracks`],
    ['put', `${base}/tracks/AUD-MUS-001`],
    ['delete', `${base}/tracks/AUD-MUS-001`],
    ['put', `${base}/settings`],
    ['post', `${base}/mix`],
    ['post', `${base}/mixes/2/cancel`],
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

  test('a refused mix passes through with its checks', async () => {
    const body = { error: 'Chưa mix được', code: 'checks_failed', checks: [{ code: 'SM-LICENSE' }] };
    const client = { request: jest.fn().mockResolvedValue({ status: 409, headers: new Map(), body }) };
    const res = await request(buildApp(client, os.tmpdir())).post(`${base}/mix`).send({});
    expect(res.status).toBe(409);
    expect(res.body).toEqual(body);
  });
});

describe('mix file serving', () => {
  let sharedDir;
  const projectId = 'proj-sm';
  const payload = Buffer.from('0123456789abcdefghij');
  const root = `/v1/projects/${projectId}/sound/v1/m2`;

  beforeAll(() => {
    sharedDir = fs.mkdtempSync(path.join(os.tmpdir(), 'sm-gw-'));
    const dir = path.join(sharedDir, projectId, 'sound', 'v1', 'm2');
    fs.mkdirSync(path.join(dir, 'stems'), { recursive: true });
    fs.mkdirSync(path.join(dir, 'mix-project'), { recursive: true });
    for (const name of ['final-mix.wav', 'video-with-final-audio.mp4', 'stems/voiceover.wav', 'stems/bed.wav']) {
      fs.writeFileSync(path.join(dir, name), payload);
    }
    fs.writeFileSync(path.join(dir, 'mix-project', 'mix.json'), '{"mix_no":2}');
    fs.writeFileSync(path.join(dir, 'secret.txt'), 'no');
  });

  afterAll(() => {
    fs.rmSync(sharedDir, { recursive: true, force: true });
  });

  const app = () => buildApp(ok(), sharedDir);

  test.each([
    ['final-mix.wav', 'audio/wav'],
    ['video-with-final-audio.mp4', 'video/mp4'],
    ['stems/voiceover.wav', 'audio/wav'],
    ['stems/bed.wav', 'audio/wav'],
  ])('serves %s as %s', async (name, type) => {
    const res = await request(app()).get(`${root}/${name}`);
    expect(res.status).toBe(200);
    expect(res.headers['content-type']).toBe(type);
    expect(res.headers['accept-ranges']).toBe('bytes');
    expect(res.body.equals(payload)).toBe(true);
  });

  test('serves the mix project', async () => {
    const res = await request(app()).get(`${root}/mix-project/mix.json`);
    expect(res.status).toBe(200);
    expect(res.body).toEqual({ mix_no: 2 });
  });

  test('a Range request returns 206 with the requested bytes', async () => {
    const res = await request(app()).get(`${root}/video-with-final-audio.mp4`).set('Range', 'bytes=2-5');
    expect(res.status).toBe(206);
    expect(res.headers['content-range']).toBe(`bytes 2-5/${payload.length}`);
    expect(res.body.equals(payload.subarray(2, 6))).toBe(true);
  });

  test.each([
    `${root}/secret.txt`,
    `${root}/bed.wav`,
    `${root}/constructor`,
    `${root}/..%2Fm2%2Ffinal-mix.wav`,
    `${root}/stems/..%2Fsecret.txt`,
    `${root}/mix-project/other.json`,
    `/v1/projects/${projectId}/sound/v0/m2/final-mix.wav`,
    `/v1/projects/${projectId}/sound/v1/..%2F..%2Fx/final-mix.wav`,
  ])('rejects %s with 400', async (route) => {
    const res = await request(app()).get(route);
    expect(res.status).toBe(400);
  });

  test('a well-formed name with no file behind it returns 404', async () => {
    const res = await request(app()).get(`/v1/projects/${projectId}/sound/v1/m9/final-mix.wav`);
    expect(res.status).toBe(404);
  });

  test('an unsafe project id returns 404', async () => {
    const res = await request(app()).get('/v1/projects/bad.id/sound/v1/m2/final-mix.wav');
    expect(res.status).toBe(404);
  });
});
