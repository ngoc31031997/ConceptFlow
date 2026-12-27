// Command visual-service is visual-service's composition root. It owns the
// visual steps 8–21 and their database (ADR-0049, ADR-0063, ADR-0068).
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"visual/internal/adapters/authoring"
	httpadapter "visual/internal/adapters/http"
	"visual/internal/adapters/llm"
	"visual/internal/adapters/orchestrator"
	"visual/internal/adapters/postgres"
	"visual/internal/adapters/rendering"
	"visual/internal/application"
	"visual/internal/config"
	"visual/internal/domain"
)

// storyboardRenderingTimeout bounds one call of step 11 to rendering: drawing an
// asset runs up to three turns of the drawing AI.
const storyboardRenderingTimeout = 20 * time.Minute

// shotMeasureTimeout bounds one measurement of a shot's mp4 at rendering
// (ffprobe and one ffmpeg pass that decodes the whole file), unless
// SHOT_MEASURE_TIMEOUT says otherwise.
const shotMeasureTimeout = 60 * time.Second

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	cfg, err := config.Load()
	if err != nil {
		logger.Error("failed to load config", "error", err)
		os.Exit(1)
	}

	pool, err := postgres.NewPool(ctx, cfg.DatabaseURL, cfg.DatabaseMaxConns)
	if err != nil {
		logger.Error("failed to connect to database", "error", err)
		os.Exit(1)
	}
	defer pool.Close()

	// Step 11 draws and locks at rendering; an asset draws on the AI for minutes, so
	// its client waits longer than the one that lists fonts.
	storyboardRendering := rendering.NewClient(cfg.RenderingURL, storyboardRenderingTimeout)
	referenceLibrary := application.NewReferenceLibraryUseCase(postgres.NewReferenceStyleRepository(pool))
	deleteProject := application.NewDeleteProjectUseCase(postgres.NewProjectDataRepository(pool)).WithStoryboardPurge(storyboardRendering, logger)
	router := httpadapter.NewRouter(deleteProject)
	router.WithReferenceLibrary(referenceLibrary)
	router.WithAudioLibrary(application.NewAudioLibrary(postgres.NewLicensedAudioRepository(pool)))

	runRegistry := application.NewRunRegistry(time.Duration(cfg.RunCancelWaitSeconds) * time.Second)
	llmClient := llm.NewClient(cfg.LLMServiceURL, time.Duration(cfg.LLMTimeoutSeconds)*time.Second)
	conceptRepo := postgres.NewConceptRepository(pool)
	conceptDesk := application.NewConceptDesk(
		authoring.NewClient(cfg.AuthoringServiceURL, 30*time.Second),
		conceptRepo, conceptRepo,
		application.NewExternalAIProvider(llmClient, llmClient),
		llmClient, llmClient, rendering.NewClient(cfg.RenderingURL, 10*time.Second), cfg.MaxOutputTokens,
	).WithRunRegistry(runRegistry)
	router.WithConcept(conceptDesk)
	router.WithPlan(application.NewPlanDesk(authoring.NewClient(cfg.AuthoringServiceURL, 30*time.Second), postgres.NewPlanRepository(pool)).
		WithAI(application.NewExternalAIProvider(llmClient, llmClient), llmClient, llmClient, cfg.MaxOutputTokens).WithRunRegistry(runRegistry))
	router.WithSequence(application.NewSequenceDesk(authoring.NewClient(cfg.AuthoringServiceURL, 30*time.Second), postgres.NewSequenceRepository(pool)).
		WithAI(application.NewExternalAIProvider(llmClient, llmClient), llmClient, llmClient, cfg.MaxOutputTokens).WithRunRegistry(runRegistry))
	storyboardDesk := application.NewStoryboardDesk(authoring.NewClient(cfg.AuthoringServiceURL, 30*time.Second), postgres.NewStoryboardRepository(pool),
		storyboardRendering, referenceLibrary).
		WithAI(application.NewExternalAIProvider(llmClient, llmClient), llmClient, llmClient, cfg.MaxOutputTokens).
		WithRunRegistry(runRegistry)
	router.WithStoryboard(storyboardDesk)
	manifestRepo := postgres.NewAssetManifestRepository(pool)
	manifestDesk := application.NewAssetManifestDesk(manifestRepo, storyboardRendering)
	proposalDesk := application.NewAssetProposalDesk(manifestRepo, storyboardDesk, manifestDesk)
	manifestDesk.WithLockGate(proposalDesk)
	storyboardDesk.WithDetailNotes(proposalDesk)
	router.WithAssetManifest(manifestDesk)
	router.WithAssetProposals(proposalDesk)
	router.WithMotionSpec(application.NewMotionSpecDesk(postgres.NewMotionSpecRepository(pool), storyboardRendering,
		authoring.NewClient(cfg.AuthoringServiceURL, 30*time.Second), storyboardRendering, referenceLibrary).
		WithAI(application.NewExternalAIProvider(llmClient, llmClient), llmClient, llmClient, cfg.MaxOutputTokens).WithRunRegistry(runRegistry))
	authoringVoice := authoring.NewClient(cfg.AuthoringServiceURL, 30*time.Second)
	router.WithAnimaticReview(application.NewAnimaticReviewDesk(postgres.NewAnimaticReviewRepository(pool), storyboardRendering,
		authoringVoice, authoringVoice, orchestrator.NewClient(cfg.OrchestratorURL, 30*time.Second)).
		WithAI(application.NewExternalAIProvider(llmClient, llmClient), llmClient, llmClient, cfg.MaxOutputTokens).WithRunRegistry(runRegistry))
	router.WithAssetProduction(application.NewAssetProductionDesk(postgres.NewAssetProductionRepository(pool), storyboardRendering, referenceLibrary))
	animationBuildTimeout, err := durationEnv("ANIMATION_BUILD_TIMEOUT", domain.AnimationBuildTimeout)
	if err != nil {
		logger.Error("failed to load config", "error", err)
		os.Exit(1)
	}
	animationOrchestrator := orchestrator.NewClient(cfg.OrchestratorURL, 30*time.Second)
	router.WithAnimationProduction(application.NewAnimationProductionDesk(postgres.NewAnimationProductionRepository(pool), storyboardRendering,
		referenceLibrary, animationOrchestrator, animationOrchestrator).WithBuildTimeout(animationBuildTimeout).
		WithAI(application.NewExternalAIProvider(llmClient, llmClient), llmClient, llmClient, cfg.MaxOutputTokens).WithRunRegistry(runRegistry))
	measureTimeout, err := durationEnv("SHOT_MEASURE_TIMEOUT", shotMeasureTimeout)
	if err != nil {
		logger.Error("failed to load config", "error", err)
		os.Exit(1)
	}
	router.WithShotReview(application.NewShotReviewDesk(postgres.NewShotReviewRepository(pool),
		rendering.NewClient(cfg.RenderingURL, measureTimeout), cfg.ShotMeasure).
		WithAI(application.NewExternalAIProvider(llmClient, llmClient), llmClient, llmClient, cfg.MaxOutputTokens).WithRunRegistry(runRegistry))
	editBuildTimeout, err := durationEnv("EDIT_BUILD_TIMEOUT", domain.EditBuildTimeout)
	if err != nil {
		logger.Error("failed to load config", "error", err)
		os.Exit(1)
	}
	router.WithEditManifest(application.NewEditManifestDesk(postgres.NewEditManifestRepository(pool), authoringVoice, authoringVoice,
		orchestrator.NewClient(cfg.OrchestratorURL, 30*time.Second)).WithBuildTimeout(editBuildTimeout))
	soundMixTimeout, err := durationEnv("SOUND_MIX_TIMEOUT", domain.SoundMixTimeout)
	if err != nil {
		logger.Error("failed to load config", "error", err)
		os.Exit(1)
	}
	router.WithSoundMix(application.NewSoundMixDesk(postgres.NewSoundMixRepository(pool), authoringVoice,
		orchestrator.NewClient(cfg.OrchestratorURL, 30*time.Second)).WithThresholds(cfg.SoundMix).WithMixTimeout(soundMixTimeout))
	finalQCMeasureTimeout, err := durationEnv("FINAL_QC_MEASURE_TIMEOUT", domain.FinalQCMeasureTimeout)
	if err != nil {
		logger.Error("failed to load config", "error", err)
		os.Exit(1)
	}
	finalQCOrchestrator := orchestrator.NewClient(cfg.OrchestratorURL, 30*time.Second)
	finalQCDesk := application.NewFinalQCDesk(postgres.NewFinalQCRepository(pool), authoringVoice, finalQCOrchestrator, finalQCOrchestrator).
		WithThresholds(cfg.FinalQC).WithMeasureTimeout(finalQCMeasureTimeout).
		WithAI(application.NewExternalAIProvider(llmClient, llmClient), llmClient, llmClient, cfg.MaxOutputTokens).WithRunRegistry(runRegistry)
	router.WithFinalQC(finalQCDesk)
	deliveryExportTimeout, err := durationEnv("DELIVERY_EXPORT_TIMEOUT", domain.DeliveryExportTimeout)
	if err != nil {
		logger.Error("failed to load config", "error", err)
		os.Exit(1)
	}
	deliveryRepo := postgres.NewDeliveryRepository(pool)
	router.WithDelivery(application.NewDeliveryDesk(deliveryRepo, finalQCDesk, authoringVoice,
		orchestrator.NewClient(cfg.OrchestratorURL, 30*time.Second)).WithLimits(cfg.Delivery).WithExportTimeout(deliveryExportTimeout).
		WithAI(application.NewExternalAIProvider(llmClient, llmClient), llmClient, llmClient, deliveryRepo, cfg.MaxOutputTokens).
		WithRunRegistry(runRegistry))
	aiRunRepo := postgres.NewAIRunRepository(pool)
	if n, err := aiRunRepo.FailRunningAIRuns(ctx, application.AIRunInterrupted); err != nil {
		logger.Error("mark interrupted AI runs", "err", err)
	} else if n > 0 {
		logger.Info("marked interrupted AI runs as failed", "count", n)
	}
	router.WithAIRuns(application.NewAIRuns(router, aiRunRepo).WithRunRegistry(runRegistry))
	router.WithRunning(runRegistry)
	go pushSystemPrompts(ctx, logger, llmClient)

	server := &http.Server{Addr: ":" + cfg.HTTPPort, Handler: router.Handler(), ReadHeaderTimeout: 10 * time.Second}
	go func() {
		logger.Info("visual-service http server starting", "port", cfg.HTTPPort)
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("http server error", "error", err)
			os.Exit(1)
		}
	}()

	<-ctx.Done()
	logger.Info("shutting down")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := server.Shutdown(shutdownCtx); err != nil {
		logger.Error("http server shutdown error", "error", err)
	}
}

// durationEnv reads a positive Go duration ("45m") from the environment, or
// fallback when the variable is unset.
func durationEnv(name string, fallback time.Duration) (time.Duration, error) {
	v := os.Getenv(name)
	if v == "" {
		return fallback, nil
	}
	d, err := time.ParseDuration(v)
	if err != nil || d <= 0 {
		return 0, fmt.Errorf("%s must be a positive duration such as 30m, got %q", name, v)
	}
	return d, nil
}

// pushSystemPrompts sends the shipped prompts of steps 8 to 17 to llm-service,
// retrying with a growing pause until it accepts them or the process stops.
func pushSystemPrompts(ctx context.Context, logger *slog.Logger, client *llm.Client) {
	pause := 2 * time.Second
	for {
		err := client.PushSystemPrompts(ctx, domain.PromptOwner, domain.SystemPrompts())
		if err == nil {
			logger.Info("system prompts pushed to llm-service", "count", len(domain.SystemPrompts()))
			return
		}
		logger.Error("could not push the system prompts to llm-service; retrying", "error", err.Error(), "in", pause.String())
		select {
		case <-ctx.Done():
			return
		case <-time.After(pause):
		}
		if pause < time.Minute {
			pause *= 2
		}
	}
}
