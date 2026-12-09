'use strict';

const express = require('express');
const { proxyHandler } = require('../handlers/proxyHandler');
const {
  receiveUpload,
  audioUploadHandler,
  audioDeleteHandler,
  audioFileHandler,
} = require('../handlers/audioLibraryHandler');

/**
 * The licensed audio library shared by every video (docs/contracts/sound-mix-v1.md).
 * Listing and editing a licence are forwarded to visual-service; uploading,
 * deleting and playing involve the files, which this gateway owns.
 *
 * @param {import('../clients/httpClient').HttpClient} visualClient
 * @param {string} sharedDir
 * @param {{ maxBytes: number, maxSeconds: number }} limits
 * @param {{ probeAudio?: Function, logger?: { error: Function } }} [deps]
 */
function audioLibraryRouter(visualClient, sharedDir, limits, deps = {}) {
  const router = express.Router();
  const plain = proxyHandler(visualClient, 'visual-service');
  router.get('/v1/audio-library', plain);
  router.put('/v1/audio-library/:asset_id', plain);
  router.post(
    '/v1/audio-library',
    receiveUpload(limits.maxBytes),
    audioUploadHandler({ visualClient, sharedDir, maxSeconds: limits.maxSeconds, ...deps }),
  );
  router.delete('/v1/audio-library/:asset_id', audioDeleteHandler({ visualClient, sharedDir, ...deps }));
  router.get('/v1/audio-library/:asset_id/file', audioFileHandler(sharedDir));
  return router;
}

module.exports = { audioLibraryRouter };
