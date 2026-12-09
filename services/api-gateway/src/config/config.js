'use strict';

/**
 * Loads Gateway configuration from environment variables.
 *
 * Kept as a single small module (rather than scattering `process.env` reads
 * across the codebase) so every consumer sees the same defaults and so
 * tests can construct a config object without touching real env vars.
 *
 * @returns {{
 *   orchestratorUrl: string,
 *   publisherUrl: string,
 *   rabbitmqUrl: string,
 *   port: number,
 *   webGuiOrigin: string,
 *   sharedDir: string,
 *   authoringServiceUrl: string,
 *   llmServiceUrl: string,
 *   visualServiceUrl: string,
 *   renderingUrl: string,
 *   audioLibrary: { maxBytes: number, maxSeconds: number },
 * }}
 */
function loadConfig(env = process.env) {
  return {
    orchestratorUrl: env.ORCHESTRATOR_URL || 'http://orchestrator:8000',
    authoringServiceUrl: env.AUTHORING_SERVICE_URL || 'http://authoring-service:8000',
    llmServiceUrl: env.LLM_SERVICE_URL || 'http://llm-service:8000',
    visualServiceUrl: env.VISUAL_SERVICE_URL || 'http://visual-service:8000',
    renderingUrl: env.RENDERING_URL || 'http://rendering:8000',
    publisherUrl: env.PUBLISHER_URL || 'http://publisher:8000',
    rabbitmqUrl: env.RABBITMQ_URL || 'amqp://guest:guest@rabbitmq:5672/',
    port: Number(env.PORT) || 8080,
    webGuiOrigin: env.WEB_GUI_ORIGIN || 'http://localhost:3000',
    sharedDir: env.SHARED_DIR || '/shared',
    // 200 MB holds a 10 minute 48 kHz 24-bit stereo wav.
    audioLibrary: {
      maxBytes: Number(env.AUDIO_LIBRARY_MAX_BYTES) || 200 * 1024 * 1024,
      maxSeconds: Number(env.AUDIO_LIBRARY_MAX_SECONDS) || 1800,
    },
  };
}

module.exports = { loadConfig };
