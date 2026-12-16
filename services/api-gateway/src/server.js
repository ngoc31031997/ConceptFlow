'use strict';

const express = require('express');
const pino = require('pino');

const { loadConfig } = require('./config/config');
const { correlationMiddleware } = require('./middleware/correlation');
const { corsMiddleware } = require('./middleware/cors');
const { createHttpClient } = require('./clients/httpClient');
const { createAmqpClient } = require('./clients/amqpClient');
const { progressHandler } = require('./handlers/progressHandler');
const { voicesRouter } = require('./routes/voices');
const { sagasRouter } = require('./routes/sagas');
const { projectsRouter } = require('./routes/projects');
const { channelAssetsRouter } = require('./routes/channelAssets');
const { audioLibraryRouter } = require('./routes/audioLibrary');
const { promptsRouter } = require('./routes/prompts');
const { llmCallsRouter } = require('./routes/llmCalls');
const { fontsRouter } = require('./routes/fonts');
const { assetTypesRouter } = require('./routes/assetTypes');
const { illustrationsRouter } = require('./routes/illustrations');
const { referenceStylesRouter } = require('./routes/referenceStyles');
const { authRouter } = require('./routes/auth');
const { progressRouter } = require('./routes/progress');
const { healthRouter } = require('./routes/health');
const { visualConceptRouter } = require('./routes/visualConcept');
const { visualPlanRouter } = require('./routes/visualPlan');
const { visualSequenceRouter } = require('./routes/visualSequence');
const { visualStoryboardRouter } = require('./routes/visualStoryboard');
const { visualAssetManifestRouter } = require('./routes/visualAssetManifest');
const { visualMotionSpecRouter } = require('./routes/visualMotionSpec');
const { visualAnimaticReviewRouter } = require('./routes/visualAnimaticReview');
const { visualAssetProductionRouter } = require('./routes/visualAssetProduction');
const { visualAnimationProductionRouter } = require('./routes/visualAnimationProduction');
const { visualShotReviewRouter } = require('./routes/visualShotReview');
const { visualEditManifestRouter } = require('./routes/visualEditManifest');
const { visualSoundMixRouter } = require('./routes/visualSoundMix');
const { visualFinalQcRouter } = require('./routes/visualFinalQc');
const { visualDeliveryManifestRouter } = require('./routes/visualDeliveryManifest');

const logger = pino({ level: 'warn' });

/**
 * Composition root — wires config, clients, Express app, and the AMQP
 * consumer together, following the 6-step order in dependency-injection.md.
 * Only `httpClient` (×3) and `amqpClient` are injected via factory params;
 * Express `app`/router objects are constructed directly (they're framework
 * infrastructure, not business abstractions that need independent testing).
 */
function main() {
  // 1. Load config from env vars.
  const config = loadConfig();

  // 2. Initialize httpClient for the 3 targets, plus a longer-timeout
  // variant of the orchestrator client for the AI routes (local LLM
  // generation can take up to ~2 minutes).
  //
  // TEMPORARY: timeoutMs 0 = no gateway timeout, so heavy system prompts can
  // wait on Hive as long as needed (pairs with HIVE_TIMEOUT_SECONDS=0).
  // With a finite timeout, it must outlast the orchestrator's own
  // HIVE_TIMEOUT_SECONDS (default 180) for the authoring-generate route: a gateway
  // that gave up first would show the Creator a timeout for a call that was
  // still going to succeed, after the tokens were already billed.
  const orchestratorClient = createHttpClient(config.orchestratorUrl);
  const orchestratorAiClient = createHttpClient(config.orchestratorUrl, { timeoutMs: 0 });
  // Prompts and the authoring chain are served by authoring-service.
  const authoringClient = createHttpClient(config.authoringServiceUrl);
  const authoringAiClient = createHttpClient(config.authoringServiceUrl, { timeoutMs: 0 });
  // The call log and its statistics are llm-service's own.
  const llmClient = createHttpClient(config.llmServiceUrl);
  // The fonts videos can use and the asset type catalog are listed by rendering; a quick lookup, short timeout.
  const renderingClient = createHttpClient(config.renderingUrl, { timeoutMs: 5_000 });
  // Drawing, previews and stills wait on a render or a model: no gateway timeout.
  const renderingAiClient = createHttpClient(config.renderingUrl, { timeoutMs: 0 });
  const publisherClient = createHttpClient(config.publisherUrl);
  // The visual pre-production steps and the reference library are visual-service's; its AI routes wait
  // on the model like authoring-service's.
  const visualClient = createHttpClient(config.visualServiceUrl);
  const visualAiClient = createHttpClient(config.visualServiceUrl, { timeoutMs: 0 });

  // 3. Connect to RabbitMQ (amqpClient), declare exclusive queue bound to progress.fanout.
  const progress = progressHandler();
  const amqpClient = createAmqpClient(config.rabbitmqUrl, progress.dispatch, { logger });
  amqpClient.start();

  // 4. Initialize Express app, register correlation middleware.
  const app = express();
  app.use(corsMiddleware(config.webGuiOrigin));
  // Default express.json() body limit is 100kb, which the Code step's
  // pasted code/storyboard/story text (often Vietnamese, multi-byte UTF-8)
  // can exceed — the gateway would 413 before the request ever reaches the
  // orchestrator, surfacing as a generic "save failed" in the UI.
  app.use(express.json({ limit: '10mb' }));
  app.use(correlationMiddleware());

  // 5. Register routes.
  app.use(voicesRouter(config.sharedDir));
  app.use(sagasRouter(orchestratorClient));
  app.use(projectsRouter(orchestratorClient, config.sharedDir, orchestratorAiClient, authoringClient, authoringAiClient));
  app.use(channelAssetsRouter(orchestratorClient, config.sharedDir));
  app.use(audioLibraryRouter(visualClient, config.sharedDir, config.audioLibrary, { logger }));
  app.use(promptsRouter(authoringClient, llmClient));
  app.use(llmCallsRouter(llmClient));
  app.use(fontsRouter(renderingClient));
  app.use(assetTypesRouter(renderingClient));
  app.use(illustrationsRouter(renderingClient, renderingAiClient, config.sharedDir));
  app.use(referenceStylesRouter(visualClient));
  app.use(authRouter(publisherClient));
  app.use(visualConceptRouter(visualClient, visualAiClient));
  app.use(visualPlanRouter(visualClient, visualAiClient));
  app.use(visualSequenceRouter(visualClient, visualAiClient));
  app.use(visualStoryboardRouter(visualClient, visualAiClient));
  app.use(visualAssetManifestRouter(visualClient, visualAiClient));
  app.use(visualMotionSpecRouter(visualClient, visualAiClient));
  app.use(visualAnimaticReviewRouter(visualClient, visualAiClient, config.sharedDir));
  app.use(visualAssetProductionRouter(visualClient));
  app.use(visualAnimationProductionRouter(visualClient, visualAiClient, config.sharedDir));
  app.use(visualShotReviewRouter(visualClient, visualAiClient));
  app.use(visualEditManifestRouter(visualClient, config.sharedDir));
  app.use(visualSoundMixRouter(visualClient, config.sharedDir));
  app.use(visualFinalQcRouter(visualClient, visualAiClient));
  app.use(visualDeliveryManifestRouter(visualClient, visualAiClient, config.sharedDir));
  app.use(progressRouter(progress));
  app.use(healthRouter());

  // 6. Start HTTP server (AMQP consumer loop was already started in step 3).
  const httpServer = app.listen(config.port, () => {
    logger.info({ port: config.port }, 'API Gateway listening');
  });

  // Without this, `docker stop` (SIGTERM) kills the process outright: the
  // AMQP connection drops uncleanly instead of amqpClient.stop() closing it,
  // and in-flight HTTP requests are cut instead of allowed to finish.
  let shuttingDown = false;
  async function shutdown(signal) {
    if (shuttingDown) return;
    shuttingDown = true;
    logger.info({ signal }, 'Shutdown signal received — draining API Gateway');
    httpServer.close();
    await amqpClient.stop();
    process.exit(0);
  }
  process.on('SIGTERM', () => shutdown('SIGTERM'));
  process.on('SIGINT', () => shutdown('SIGINT'));

  return app;
}

if (require.main === module) {
  main();
}

module.exports = { main };
