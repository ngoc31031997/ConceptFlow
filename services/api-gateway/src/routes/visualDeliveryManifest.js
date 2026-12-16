'use strict';

const path = require('path');
const express = require('express');
const { UpstreamUnavailableError } = require('../clients/httpClient');
const { proxyHandler } = require('../handlers/proxyHandler');
const { sharedFileHandler } = require('../handlers/sharedFileHandler');

const PROJECT_ID = /^[A-Za-z0-9_-]{1,64}$/;
const VERSION_DIR = /^v[1-9][0-9]*$/;
const EXPORT_DIR = /^e([1-9][0-9]*)$/;
const PATH_SEGMENT = /^[A-Za-z0-9_.-]+$/;
const RELATIVE_PATH = /^[A-Za-z0-9_./-]+$/;

/** Content types of the files a delivery package holds, by extension. */
const CONTENT_TYPES = {
  '.mp4': 'video/mp4',
  '.wav': 'audio/wav',
  '.mp3': 'audio/mpeg',
  '.m4a': 'audio/mp4',
  '.ogg': 'audio/ogg',
  '.flac': 'audio/flac',
  '.png': 'image/png',
  '.jpg': 'image/jpeg',
  '.srt': 'application/x-subrip; charset=utf-8',
  '.md': 'text/markdown; charset=utf-8',
  '.json': 'application/json',
  '.tsx': 'text/plain; charset=utf-8',
  '.sha256': 'text/plain; charset=utf-8',
  '.zip': 'application/zip',
};
const DEFAULT_CONTENT_TYPE = 'application/octet-stream';

/** Whether `relative` is a plain path below a folder: no empty, `.` or `..` segment. */
function isPlainRelativePath(relative) {
  return relative
    .split('/')
    .every((segment) => PATH_SEGMENT.test(segment) && segment !== '.' && segment !== '..');
}

/**
 * Step 21 "Xuất & bàn giao" (docs/contracts/delivery-manifest-v1.md), forwarded
 * to visual-service. Only the AI that writes the metadata and the thumbnail's
 * image prompt waits on a model, so those two routes go through
 * `visualAiClient` (no gateway timeout) and pass the `X-External-AI` header;
 * exports and publications are only queued, so every other route uses
 * `visualClient`. The AI run routes (`/visual/ai-runs`) are mounted by the
 * storyboard router.
 *
 * The package video-assembly writes to `<sharedDir>/{id}/delivery/v{n}/e{e}/`
 * is served here with HTTP Range support. visual-service names the files of a
 * finished export, and only those (with its checksum list and zip) are read: a
 * malformed path is a 400, a path the export does not list is a 404. Thumbnail
 * uploads use the project's thumbnail route (projects.js).
 *
 * @param {import('../clients/httpClient').HttpClient} visualClient
 * @param {import('../clients/httpClient').HttpClient} visualAiClient
 * @param {string} sharedDir - root of the shared volume
 */
function visualDeliveryManifestRouter(visualClient, visualAiClient, sharedDir) {
  const router = express.Router();
  const base = '/v1/projects/:id/delivery';
  const plain = proxyHandler(visualClient, 'visual-service');
  const slow = proxyHandler(visualAiClient, 'visual-service');
  router.get(base, plain);
  router.post(`${base}/inputs/refresh`, plain);
  router.put(`${base}/metadata`, plain);
  router.post(`${base}/metadata/ai`, slow);
  router.post(`${base}/thumbnail/prompt`, slow);
  router.put(`${base}/credits`, plain);
  router.put(`${base}/captions/:line`, plain);
  router.put(`${base}/thumbnail`, plain);
  router.put(`${base}/outputs`, plain);
  router.post(`${base}/export`, plain);
  router.post(`${base}/exports/:export/cancel`, plain);
  router.post(`${base}/lock`, plain);
  router.post(`${base}/publish`, plain);
  router.post(`${base}/publishes/:publish/cancel`, plain);
  router.get(`${base}/versions/:version`, plain);

  // The files of the step: latest locked version, `?version=n` or `?draft=true`.
  router.get('/v1/projects/:id/documents/delivery-manifest.json', plain);
  router.get('/v1/projects/:id/documents/delivery-manifest.md', plain);

  router.get(`${base}/:version/:export/*`, async (req, res, next) => {
    const { id, version, export: exportDir } = req.params;
    const relative = req.params[0];
    if (!PROJECT_ID.test(id)) {
      res.status(404).json({ error: 'file_not_found' });
      return;
    }
    const exportMatch = EXPORT_DIR.exec(exportDir);
    if (!VERSION_DIR.test(version) || !exportMatch || !isPlainRelativePath(relative)) {
      res.status(400).json({ error: 'invalid_file' });
      return;
    }

    let listing;
    try {
      listing = await visualClient.request({
        method: 'GET',
        path: `/internal/v1/visual/${id}/delivery/exports/${exportMatch[1]}/files`,
        headers: { 'x-request-id': req.requestId },
      });
    } catch (err) {
      if (err instanceof UpstreamUnavailableError) {
        res.status(502).json({ error: 'upstream_unavailable', service: 'visual-service' });
        return;
      }
      next(err);
      return;
    }
    if (listing.status === 404) {
      res.status(404).json({ error: 'file_not_found' });
      return;
    }
    if (listing.status !== 200 || !Array.isArray(listing.body?.files)) {
      res.status(502).json({ error: 'upstream_unavailable', service: 'visual-service' });
      return;
    }
    const { files, checksums_path: checksums, zip_path: zip } = listing.body;
    const listed = [...files.map((f) => f.path), checksums, zip].includes(relative);
    if (!listed || `v${listing.body.version}` !== version) {
      res.status(404).json({ error: 'file_not_found' });
      return;
    }

    const extension = path.extname(relative).toLowerCase();
    if (extension === '.zip') {
      res.setHeader('Content-Disposition', `attachment; filename="${path.basename(relative)}"`);
    }
    sharedFileHandler(path.join(sharedDir, id, 'delivery', version, exportDir), {
      param: '0',
      namePattern: RELATIVE_PATH,
      contentType: CONTENT_TYPES[extension] || DEFAULT_CONTENT_TYPE,
    })(req, res, next);
  });
  return router;
}

module.exports = { visualDeliveryManifestRouter };
