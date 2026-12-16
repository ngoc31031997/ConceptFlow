'use strict';

const fs = require('fs');
const os = require('os');
const path = require('path');
const express = require('express');
const request = require('supertest');
const { UpstreamUnavailableError } = require('../../src/clients/httpClient');
const { visualDeliveryManifestRouter } = require('../../src/routes/visualDeliveryManifest');

const ok = () => ({
  request: jest.fn().mockResolvedValue({ status: 200, headers: new Map(), body: { ok: true } }),
});

function buildApp(client, sharedDir, aiClient = client) {
  const app = express();
  app.use(express.json());
  app.use((req, _res, next) => {
    req.requestId = 'test-id';
    next();
  });
  app.use(visualDeliveryManifestRouter(client, aiClient, sharedDir));
  return app;
}

describe('delivery routing', () => {
  const base = '/v1/projects/test-dl-gw/delivery';
  const documents = '/v1/projects/test-dl-gw/documents';

  test.each([
    ['get', base],
    ['post', `${base}/inputs/refresh`],
    ['put', `${base}/metadata`],
    ['put', `${base}/credits`],
    ['put', `${base}/captions/b1.2`],
    ['put', `${base}/thumbnail`],
    ['put', `${base}/outputs`],
    ['post', `${base}/export`],
    ['post', `${base}/exports/3/cancel`],
    ['post', `${base}/lock`],
    ['post', `${base}/publish`],
    ['post', `${base}/publishes/1/cancel`],
    ['get', `${base}/versions/1`],
    ['get', `${documents}/delivery-manifest.json`],
    ['get', `${documents}/delivery-manifest.md`],
  ])('%s %s goes to visual-service', async (method, route) => {
    const client = ok();
    const res = await request(buildApp(client, os.tmpdir()))[method](route).send({});
    expect(res.status).toBe(200);
    expect(client.request).toHaveBeenCalledWith(
      expect.objectContaining({ method: method.toUpperCase(), path: route }),
    );
  });

  test.each([`${base}/metadata/ai`, `${base}/thumbnail/prompt`])(
    'the AI route %s goes to visual-service through the AI client with the external-AI header',
    async (route) => {
      const plain = ok();
      const ai = ok();
      const res = await request(buildApp(plain, os.tmpdir(), ai))
        .post(route)
        .set('X-External-AI', 'prompt')
        .send({ note: '' });
      expect(res.status).toBe(200);
      expect(plain.request).not.toHaveBeenCalled();
      expect(ai.request).toHaveBeenCalledWith(
        expect.objectContaining({
          method: 'POST',
          path: route,
          headers: expect.objectContaining({ 'x-external-ai': 'prompt' }),
        }),
      );
    },
  );

  test('a refused publication passes through with its code', async () => {
    const body = { error: 'Chưa chốt', code: 'delivery_not_locked' };
    const client = { request: jest.fn().mockResolvedValue({ status: 409, headers: new Map(), body }) };
    const res = await request(buildApp(client, os.tmpdir())).post(`${base}/publish`).send({});
    expect(res.status).toBe(409);
    expect(res.body).toEqual(body);
  });
});

describe('package file serving', () => {
  let sharedDir;
  const projectId = 'proj-dl';
  const payload = Buffer.from('0123456789abcdefghij');
  const root = `/v1/projects/${projectId}/delivery/v1/e3`;
  const zip = 'proj-dl-delivery-v1.zip';
  const listed = [
    'final-video.mp4',
    'subtitles/vi-VN.srt',
    'publishing/thumbnail.png',
    'archive/audio/library/AUDLIB-0001.wav',
    'archive/final-qc-report.md',
    'checksums.sha256',
    'gone.mp4',
  ];
  const listing = {
    version: 1,
    export_no: 3,
    dir: 'delivery/v1/e3',
    files: listed.map((p) => ({ path: p, size_bytes: payload.length })),
    checksums_path: 'checksums.sha256',
    zip_path: zip,
  };

  beforeAll(() => {
    sharedDir = fs.mkdtempSync(path.join(os.tmpdir(), 'dl-gw-'));
    const dir = path.join(sharedDir, projectId, 'delivery', 'v1', 'e3');
    for (const name of [...listed.filter((n) => n !== 'gone.mp4'), zip, 'unlisted.txt']) {
      fs.mkdirSync(path.dirname(path.join(dir, name)), { recursive: true });
      fs.writeFileSync(path.join(dir, name), payload);
    }
    fs.writeFileSync(path.join(sharedDir, projectId, 'secret.txt'), 'no');
  });

  afterAll(() => {
    fs.rmSync(sharedDir, { recursive: true, force: true });
  });

  const visual = (status = 200, body = listing) => ({
    request: jest.fn().mockResolvedValue({ status, headers: new Map(), body }),
  });
  const get = (route, client = visual()) => request(buildApp(client, sharedDir)).get(route);
  const binary = (res, done) => {
    const chunks = [];
    res.on('data', (c) => chunks.push(c));
    res.on('end', () => done(null, Buffer.concat(chunks)));
  };

  test.each([
    ['final-video.mp4', 'video/mp4'],
    ['subtitles/vi-VN.srt', 'application/x-subrip; charset=utf-8'],
    ['publishing/thumbnail.png', 'image/png'],
    ['archive/audio/library/AUDLIB-0001.wav', 'audio/wav'],
    ['archive/final-qc-report.md', 'text/markdown; charset=utf-8'],
    ['checksums.sha256', 'text/plain; charset=utf-8'],
    [zip, 'application/zip'],
  ])('serves %s as %s', async (name, type) => {
    const res = await get(`${root}/${name}`).buffer(true).parse(binary);
    expect(res.status).toBe(200);
    expect(res.headers['content-type']).toBe(type);
    expect(res.headers['accept-ranges']).toBe('bytes');
    expect(res.body.equals(payload)).toBe(true);
  });

  test('asks visual-service for the files of that export', async () => {
    const client = visual();
    await get(`${root}/final-video.mp4`, client);
    expect(client.request).toHaveBeenCalledWith(
      expect.objectContaining({
        method: 'GET',
        path: `/internal/v1/visual/${projectId}/delivery/exports/3/files`,
      }),
    );
  });

  test('the zip is offered as a download', async () => {
    const res = await get(`${root}/${zip}`);
    expect(res.headers['content-disposition']).toBe(`attachment; filename="${zip}"`);
  });

  test('a Range request returns 206 with the requested bytes', async () => {
    const res = await get(`${root}/final-video.mp4`).set('Range', 'bytes=2-5').buffer(true).parse(binary);
    expect(res.status).toBe(206);
    expect(res.headers['content-range']).toBe(`bytes 2-5/${payload.length}`);
    expect(res.body.equals(payload.subarray(2, 6))).toBe(true);
  });

  test.each([
    `${root}/..%2F..%2F..%2Fsecret.txt`,
    `${root}/archive%2F..%2F..%2Funlisted.txt`,
    `${root}/subtitles//vi-VN.srt`,
    `${root}/%2Fetc%2Fpasswd`,
    `${root}/a%5Cb`,
    `${root}/a%00b`,
    `/v1/projects/${projectId}/delivery/v0/e3/final-video.mp4`,
    `/v1/projects/${projectId}/delivery/v1/e0/final-video.mp4`,
    `/v1/projects/${projectId}/delivery/v1/x3/final-video.mp4`,
  ])('rejects %s with 400 without asking visual-service', async (route) => {
    const client = visual();
    const res = await get(route, client);
    expect(res.status).toBe(400);
    expect(client.request).not.toHaveBeenCalled();
  });

  test.each([
    ['a file the export does not list', `${root}/unlisted.txt`],
    ['a listed file that is not on disk', `${root}/gone.mp4`],
    ['another version than the export has', `/v1/projects/${projectId}/delivery/v2/e3/final-video.mp4`],
    ['an unsafe project id', '/v1/projects/bad.id/delivery/v1/e3/final-video.mp4'],
  ])('answers 404 for %s', async (_name, route) => {
    expect((await get(route)).status).toBe(404);
  });

  test('answers 404 when visual-service has no finished export', async () => {
    const res = await get(`${root}/final-video.mp4`, visual(404, { error: 'unknown' }));
    expect(res.status).toBe(404);
  });

  test('answers 502 when visual-service fails or cannot be reached', async () => {
    expect((await get(`${root}/final-video.mp4`, visual(500, { error: 'db' }))).status).toBe(502);
    const down = { request: jest.fn().mockRejectedValue(new UpstreamUnavailableError('down')) };
    expect((await get(`${root}/final-video.mp4`, down)).status).toBe(502);
  });
});
