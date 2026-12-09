'use strict';

const { execFileSync } = require('child_process');
const fs = require('fs');
const os = require('os');
const path = require('path');
const express = require('express');
const request = require('supertest');

const { audioLibraryRouter } = require('../../src/routes/audioLibrary');
const { probeAudio } = require('../../src/clients/mediaProbe');
const { UpstreamUnavailableError } = require('../../src/clients/httpClient');

const WAV = { formatName: 'wav', codec: 'pcm_s16le', durationSeconds: 2, sampleRate: 48000, channels: 2 };
const ID = 'AUDLIB-0001';

let sharedDir;
beforeEach(() => {
  sharedDir = fs.mkdtempSync(path.join(os.tmpdir(), 'audio-library-test-'));
});
afterEach(() => {
  fs.rmSync(sharedDir, { recursive: true, force: true });
});

const tempUploads = () => fs.readdirSync(os.tmpdir()).filter((n) => /^audio-library-[0-9a-f]{8}-/.test(n));

/** Waits for the temporary files to be gone: the handler removes them just after it has answered. */
async function expectNoTempUploads() {
  for (let i = 0; i < 100 && tempUploads().length; i += 1) await new Promise((r) => setTimeout(r, 10));
  expect(tempUploads()).toEqual([]);
}
const libraryDir = () => path.join(sharedDir, 'audio-library');

/** A visual-service double: answers by "METHOD path", recording every call. */
function fakeVisual(answers = {}) {
  const defaults = {
    'POST /internal/v1/audio-library': { status: 201, body: { asset_id: ID, file_path: `audio-library/${ID}/source.wav` } },
    [`POST /internal/v1/audio-library/${ID}/stored`]: { status: 200, body: { asset_id: ID, status: 'usable' } },
    [`DELETE /internal/v1/audio-library/${ID}`]: { status: 200, body: { removed_from_drafts: [] } },
  };
  const client = {
    calls: [],
    request: jest.fn(async (req) => {
      client.calls.push(req);
      const answer = { ...defaults, ...answers }[`${req.method} ${req.path}`];
      if (answer instanceof Error) throw answer;
      return { headers: new Headers(), ...answer };
    }),
  };
  return client;
}

function appWith(visual, { probe = async () => WAV, maxBytes = 1024 } = {}) {
  const app = express();
  app.use(express.json());
  app.use(audioLibraryRouter(visual, sharedDir, { maxBytes, maxSeconds: 60 }, { probeAudio: probe, logger: { error: jest.fn() } }));
  return app;
}

function upload(app, { name = 'theme.wav', type = 'audio/wav', content = 'RIFFdata' } = {}) {
  return request(app)
    .post('/v1/audio-library')
    .field('kind', 'music')
    .field('license_ref', 'LIC-001')
    .field('license_source', 'Artlist')
    .attach('file', Buffer.from(content), { filename: name, contentType: type });
}

describe('POST /v1/audio-library', () => {
  it('registers, writes the file under the asset id and reports it stored', async () => {
    const visual = fakeVisual();
    const res = await upload(appWith(visual));
    expect(res.status).toBe(201);
    expect(res.body.asset_id).toBe(ID);
    expect(fs.readdirSync(path.join(libraryDir(), ID))).toEqual(['source.wav']);
    expect(visual.calls[0].body).toMatchObject({
      kind: 'music',
      original_name: 'theme.wav',
      format: 'wav',
      codec: 'pcm_s16le',
      size_bytes: 8,
      license_ref: 'LIC-001',
      requires_attribution: false,
    });
    expect(visual.calls[0].body.sha256).toMatch(/^[0-9a-f]{64}$/);
    await expectNoTempUploads();
  });

  it.each([
    ['another extension', { name: 'a.ogg', type: 'audio/ogg' }, {}, 415],
    ['a MIME type that disagrees with the extension', { type: 'video/mp4' }, {}, 415],
    ['a file over the size limit', { content: 'x'.repeat(2000) }, {}, 413],
    ['an unreadable file', {}, { probe: async () => Promise.reject(new Error('file has no audio stream')) }, 422],
    ['content of another format', {}, { probe: async () => ({ ...WAV, formatName: 'mp3', codec: 'mp3' }) }, 422],
    ['an unsupported codec', {}, { probe: async () => ({ ...WAV, codec: 'pcm_u8' }) }, 422],
    ['a file that is too long', {}, { probe: async () => ({ ...WAV, durationSeconds: 61 }) }, 422],
  ])('refuses %s without writing to the shared volume', async (_name, file, options, status) => {
    const visual = fakeVisual();
    const res = await upload(appWith(visual, options), file);
    expect(res.status).toBe(status);
    expect(visual.request).not.toHaveBeenCalled();
    expect(fs.existsSync(libraryDir())).toBe(false);
    await expectNoTempUploads();
  });

  it('passes on the refusal of visual-service, such as a missing license_ref', async () => {
    const visual = fakeVisual({ 'POST /internal/v1/audio-library': { status: 400, body: { error: 'thiếu license_ref' } } });
    const res = await upload(appWith(visual));
    expect(res.status).toBe(400);
    expect(res.body.error).toBe('thiếu license_ref');
    expect(fs.existsSync(libraryDir())).toBe(false);
  });

  it('answers 502 and removes the temporary file when visual-service is unreachable', async () => {
    const visual = fakeVisual({ 'POST /internal/v1/audio-library': new UpstreamUnavailableError('down') });
    const res = await upload(appWith(visual));
    expect(res.status).toBe(502);
    await expectNoTempUploads();
  });

  it('aborts the registration and removes the file when it cannot be reported stored', async () => {
    const visual = fakeVisual({ [`POST /internal/v1/audio-library/${ID}/stored`]: { status: 500, body: {} } });
    const res = await upload(appWith(visual));
    expect(res.status).toBe(500);
    expect(visual.calls[2]).toMatchObject({ method: 'DELETE', query: { abort: 'true' } });
    expect(fs.existsSync(path.join(libraryDir(), ID))).toBe(false);
  });

  it('aborts the registration when the file cannot be written', async () => {
    fs.writeFileSync(libraryDir(), 'a file where the folder should be');
    const visual = fakeVisual();
    const res = await upload(appWith(visual));
    expect(res.status).toBe(500);
    expect(visual.calls[1]).toMatchObject({ method: 'DELETE', query: { abort: 'true' } });
  });
});

describe('DELETE and file of /v1/audio-library/:asset_id', () => {
  const put = () => {
    fs.mkdirSync(path.join(libraryDir(), ID), { recursive: true });
    fs.writeFileSync(path.join(libraryDir(), ID, 'source.mp3'), '0123456789');
  };

  it('serves the stored file with Range support', async () => {
    put();
    const res = await request(appWith(fakeVisual())).get(`/v1/audio-library/${ID}/file`).set('Range', 'bytes=2-4');
    expect(res.status).toBe(206);
    expect(res.headers['content-type']).toBe('audio/mpeg');
    expect(res.headers['content-range']).toBe('bytes 2-4/10');
    expect((await request(appWith(fakeVisual())).get('/v1/audio-library/AUDLIB-0009/file')).status).toBe(404);
  });

  it('removes the file once visual-service removed the row, forwarding only confirm', async () => {
    put();
    const visual = fakeVisual();
    const res = await request(appWith(visual)).delete(`/v1/audio-library/${ID}?confirm=true&abort=true`);
    expect(res.status).toBe(200);
    expect(res.body).toEqual({ removed_from_drafts: [] });
    expect(visual.calls[0].query).toEqual({ confirm: 'true' });
    expect(fs.existsSync(path.join(libraryDir(), ID))).toBe(false);
  });

  it('keeps the file when the deletion is blocked', async () => {
    put();
    const visual = fakeVisual({
      [`DELETE /internal/v1/audio-library/${ID}`]: { status: 409, body: { code: 'audio_in_use_locked' } },
    });
    const res = await request(appWith(visual)).delete(`/v1/audio-library/${ID}`);
    expect(res.status).toBe(409);
    expect(res.body.code).toBe('audio_in_use_locked');
    expect(fs.existsSync(path.join(libraryDir(), ID, 'source.mp3'))).toBe(true);
  });
});

const hasFfprobe = (() => {
  try {
    execFileSync('ffprobe', ['-version'], { stdio: 'ignore' });
    return true;
  } catch {
    return false;
  }
})();

/** One second of silence as a mono 16-bit 8 kHz wav. */
function silentWav() {
  const data = Buffer.alloc(16000);
  const header = Buffer.alloc(44);
  header.write('RIFF', 0);
  header.writeUInt32LE(36 + data.length, 4);
  header.write('WAVEfmt ', 8);
  header.writeUInt32LE(16, 16);
  header.writeUInt16LE(1, 20);
  header.writeUInt16LE(1, 22);
  header.writeUInt32LE(8000, 24);
  header.writeUInt32LE(16000, 28);
  header.writeUInt16LE(2, 32);
  header.writeUInt16LE(16, 34);
  header.write('data', 36);
  header.writeUInt32LE(data.length, 40);
  return Buffer.concat([header, data]);
}

(hasFfprobe ? describe : describe.skip)('probeAudio with the real ffprobe', () => {
  it('measures a wav and rejects a broken file', async () => {
    const good = path.join(sharedDir, 'good');
    const bad = path.join(sharedDir, 'bad');
    fs.writeFileSync(good, silentWav());
    fs.writeFileSync(bad, 'this is not audio at all');
    await expect(probeAudio(good)).resolves.toEqual({
      formatName: 'wav',
      codec: 'pcm_s16le',
      durationSeconds: 1,
      sampleRate: 8000,
      channels: 1,
    });
    await expect(probeAudio(bad)).rejects.toThrow('ffprobe could not read the file');
  });
});
