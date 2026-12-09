'use strict';

const crypto = require('crypto');
const fs = require('fs');
const fsp = require('fs/promises');
const os = require('os');
const path = require('path');
const multer = require('multer');

const { probeAudio: defaultProbeAudio } = require('../clients/mediaProbe');
const { UpstreamUnavailableError } = require('../clients/httpClient');
const { sharedFileHandler } = require('./sharedFileHandler');

/** The accepted formats: the MIME types a browser sends, the container ffprobe names and its codecs. */
const FORMATS = {
  wav: {
    mimes: ['audio/wav', 'audio/x-wav', 'audio/wave'],
    codecs: ['pcm_s16le', 'pcm_s24le', 'pcm_f32le'],
    contentType: 'audio/wav',
  },
  mp3: { mimes: ['audio/mpeg'], codecs: ['mp3'], contentType: 'audio/mpeg' },
  flac: { mimes: ['audio/flac', 'audio/x-flac'], codecs: ['flac'], contentType: 'audio/flac' },
};

const ASSET_ID = /^AUDLIB-[0-9]{4,}$/;
const MIN_SECONDS = 0.1;
const INTERNAL = '/internal/v1/audio-library';
const UPSTREAM = 'visual-service';

/** The format named by the upload's extension, when its MIME type agrees; otherwise null. */
function formatOf(file) {
  const ext = path.extname(file.originalname).slice(1).toLowerCase();
  const format = Object.prototype.hasOwnProperty.call(FORMATS, ext) ? FORMATS[ext] : null;
  return format && format.mimes.includes(file.mimetype) ? ext : null;
}

function refuse(res, status, error) {
  res.status(status).json({ error });
}

/**
 * Receives the multipart field "file" into a temporary file outside the shared
 * volume (never into memory), answering 413 and 415 itself.
 */
function receiveUpload(maxBytes) {
  const upload = multer({
    storage: multer.diskStorage({
      destination: os.tmpdir(),
      filename: (_req, _file, done) => done(null, `audio-library-${crypto.randomUUID()}`),
    }),
    limits: { fileSize: maxBytes, files: 1 },
    fileFilter: (_req, file, done) => {
      if (formatOf(file)) {
        done(null, true);
        return;
      }
      const err = new Error('Chỉ nhận wav, mp3, flac.');
      err.status = 415;
      done(err);
    },
  }).single('file');

  return (req, res, next) => {
    upload(req, res, (err) => {
      if (!err) {
        next();
      } else if (err.code === 'LIMIT_FILE_SIZE') {
        refuse(res, 413, `File lớn hơn giới hạn ${Math.floor(maxBytes / (1024 * 1024))} MB.`);
      } else if (err.status === 415) {
        refuse(res, 415, err.message);
      } else {
        refuse(res, 400, `Không đọc được dữ liệu tải lên: ${err.message}`);
      }
    });
  };
}

async function sha256File(filePath) {
  const hash = crypto.createHash('sha256');
  for await (const chunk of fs.createReadStream(filePath)) hash.update(chunk);
  return hash.digest('hex');
}

function assetDir(sharedDir, assetId) {
  return path.join(path.resolve(sharedDir), 'audio-library', assetId);
}

/**
 * Puts the temporary file at `source.<ext>` of the asset's directory: copied
 * beside the target, then renamed, so a reader never sees half a file.
 */
async function storeFile(sharedDir, assetId, format, tempPath) {
  const dir = assetDir(sharedDir, assetId);
  const staging = path.join(dir, `.source.${format}.tmp`);
  await fsp.mkdir(dir, { recursive: true });
  await fsp.copyFile(tempPath, staging);
  await fsp.rename(staging, path.join(dir, `source.${format}`));
}

/**
 * `POST /v1/audio-library`: measures the upload with ffprobe, registers it in
 * visual-service, writes it to the shared volume and reports it stored. A
 * refused file is never written to the shared volume, and the temporary file is
 * removed on every path. See docs/contracts/sound-mix-v1.md.
 *
 * @param {{ visualClient: object, sharedDir: string, maxSeconds: number,
 *   probeAudio?: typeof defaultProbeAudio, logger?: { error: Function } }} options
 */
function audioUploadHandler({ visualClient, sharedDir, maxSeconds, probeAudio = defaultProbeAudio, logger = console }) {
  const call = (req, method, urlPath, extra = {}) =>
    visualClient.request({
      method,
      path: urlPath,
      headers: { 'content-type': 'application/json', 'x-request-id': req.requestId },
      ...extra,
    });

  /**
   * Undoes an upload whose file could not be stored or reported. The row is
   * removed first: only then is it safe to remove the file. Returns false when
   * the row turned out to be ready already, so the upload did succeed.
   */
  async function rollBack(req, assetId) {
    let aborted;
    try {
      aborted = await call(req, 'DELETE', `${INTERNAL}/${assetId}`, { query: { abort: 'true' } });
    } catch (err) {
      logger.error({ assetId, err: err.message }, 'audio upload could not be aborted; the row stays for the Creator');
      return true;
    }
    if (aborted.status === 409) return false;
    if (aborted.status !== 200) {
      logger.error({ assetId, status: aborted.status }, 'audio upload could not be aborted');
      return true;
    }
    try {
      await fsp.rm(assetDir(sharedDir, assetId), { recursive: true, force: true });
    } catch (err) {
      logger.error({ assetId, err: err.message }, 'file of an aborted audio upload was left on the shared volume');
    }
    return true;
  }

  async function register(req, res) {
    const format = formatOf(req.file);
    let probed;
    try {
      probed = await probeAudio(req.file.path);
    } catch (err) {
      refuse(res, 422, `Không đọc được file audio: ${err.message}`);
      return;
    }
    if (probed.formatName !== format || !FORMATS[format].codecs.includes(probed.codec)) {
      refuse(res, 422, `Nội dung file (${probed.formatName}, ${probed.codec}) không dùng được cho đuôi .${format}.`);
      return;
    }
    if (!(probed.durationSeconds >= MIN_SECONDS && probed.durationSeconds <= maxSeconds)) {
      refuse(res, 422, `Thời lượng phải từ ${MIN_SECONDS} đến ${maxSeconds} giây.`);
      return;
    }

    const text = (name) => (typeof req.body[name] === 'string' ? req.body[name] : '');
    const attribution = text('requires_attribution');
    if (!['', 'true', 'false'].includes(attribution)) {
      refuse(res, 400, 'requires_attribution phải là true hoặc false.');
      return;
    }
    const created = await call(req, 'POST', INTERNAL, {
      body: {
        kind: text('kind'),
        // Multipart file names arrive as latin1 bytes; browsers send UTF-8.
        original_name: Buffer.from(req.file.originalname, 'latin1').toString('utf8'),
        format,
        codec: probed.codec,
        size_bytes: req.file.size,
        sha256: await sha256File(req.file.path),
        duration_seconds: probed.durationSeconds,
        sample_rate: probed.sampleRate,
        channels: probed.channels,
        title: text('title'),
        license_ref: text('license_ref'),
        license_source: text('license_source'),
        license_url: text('license_url'),
        expires_on: text('expires_on'),
        conditions: text('conditions'),
        requires_attribution: attribution === 'true',
        attribution_text: text('attribution_text'),
      },
    });
    if (created.status >= 500) {
      res.status(502).json({ error: 'upstream_unavailable', service: UPSTREAM });
      return;
    }
    if (created.status !== 201) {
      res.status(created.status).send(created.body);
      return;
    }
    const assetId = created.body && created.body.asset_id;
    if (!ASSET_ID.test(assetId)) {
      throw new Error(`visual-service returned an unusable asset id: ${assetId}`);
    }

    let stored;
    let failure;
    try {
      await storeFile(sharedDir, assetId, format, req.file.path);
      stored = await call(req, 'POST', `${INTERNAL}/${assetId}/stored`);
      if (stored.status !== 200) failure = `visual-service answered ${stored.status}`;
    } catch (err) {
      failure = err.message;
    }
    if (!failure) {
      res.status(201).json(stored.body);
      return;
    }
    logger.error({ assetId, err: failure }, 'audio upload failed after registration');
    if (await rollBack(req, assetId)) {
      refuse(res, 500, 'Không lưu được file vào kho audio.');
    } else {
      res.status(201).json({ asset_id: assetId, file_path: created.body.file_path, state: 'ready' });
    }
  }

  return async (req, res) => {
    if (!req.file) {
      refuse(res, 400, 'Thiếu file (trường "file").');
      return;
    }
    try {
      await register(req, res);
    } catch (err) {
      if (err instanceof UpstreamUnavailableError) {
        res.status(502).json({ error: 'upstream_unavailable', service: UPSTREAM });
      } else {
        logger.error({ err: err.message }, 'audio upload failed');
        refuse(res, 500, 'Không tải được file lên kho audio.');
      }
    } finally {
      await fsp
        .rm(req.file.path, { force: true })
        .catch((err) => logger.error({ err: err.message }, 'temporary audio upload was not removed'));
    }
  };
}

/**
 * `DELETE /v1/audio-library/:asset_id`: visual-service decides and removes the
 * row, then the file's directory is removed here. A directory that cannot be
 * removed is reported as `file_left: true`.
 *
 * @param {{ visualClient: object, sharedDir: string, logger?: { error: Function } }} options
 */
function audioDeleteHandler({ visualClient, sharedDir, logger = console }) {
  return async (req, res) => {
    const assetId = req.params.asset_id;
    if (!ASSET_ID.test(assetId)) {
      refuse(res, 404, 'không có file này trong kho audio');
      return;
    }
    let upstream;
    try {
      upstream = await visualClient.request({
        method: 'DELETE',
        path: `${INTERNAL}/${assetId}`,
        headers: { 'x-request-id': req.requestId },
        // Only `confirm` is the public's to send; aborting an upload is this gateway's own step.
        query: { confirm: req.query.confirm === 'true' ? 'true' : undefined },
      });
    } catch (err) {
      if (!(err instanceof UpstreamUnavailableError)) throw err;
      res.status(502).json({ error: 'upstream_unavailable', service: UPSTREAM });
      return;
    }
    if (upstream.status !== 200) {
      res.status(upstream.status).send(upstream.body);
      return;
    }
    const result = { removed_from_drafts: upstream.body.removed_from_drafts };
    try {
      await fsp.rm(assetDir(sharedDir, assetId), { recursive: true, force: true });
    } catch (err) {
      logger.error({ assetId, err: err.message }, 'file of a deleted audio asset was left on the shared volume');
      result.file_left = true;
    }
    res.status(200).json(result);
  };
}

/**
 * `GET /v1/audio-library/:asset_id/file`: the stored file, read from the shared
 * volume with HTTP Range support.
 *
 * @param {string} sharedDir
 */
function audioFileHandler(sharedDir) {
  return async (req, res) => {
    const assetId = req.params.asset_id;
    if (ASSET_ID.test(assetId)) {
      const dir = assetDir(sharedDir, assetId);
      for (const [ext, { contentType }] of Object.entries(FORMATS)) {
        const name = `source.${ext}`;
        if (fs.existsSync(path.join(dir, name))) {
          req.params.file = name;
          sharedFileHandler(dir, { param: 'file', namePattern: /^source\.(wav|mp3|flac)$/, contentType })(req, res);
          return;
        }
      }
    }
    res.status(404).json({ error: 'file_not_found' });
  };
}

module.exports = { receiveUpload, audioUploadHandler, audioDeleteHandler, audioFileHandler };
