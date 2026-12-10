package http

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"orchestrator/internal/application"
	"orchestrator/internal/domain"
)

// The 4 interfaces below narrow each REST handler's dependency to exactly
// the use case method it calls, so router_test.go can wire in small fake
// use cases without depending on application's port fakes.

type startRenderSagaUseCase interface {
	Execute(ctx context.Context, input application.StartRenderSagaInput) (*application.StartRenderSagaOutput, error)
}

type startPublishSagaUseCase interface {
	Execute(ctx context.Context, input application.StartPublishSagaInput) (*application.StartPublishSagaOutput, error)
}

type reviewOutlineUseCase interface {
	Approve(ctx context.Context, projectID string) error
	Reject(ctx context.Context, projectID string) error
	EditNarration(ctx context.Context, projectID string, sceneIndex int, newText string) error
}

type retryStepUseCase interface {
	Execute(ctx context.Context, projectID string) (*application.RetryStepOutput, error)
}

type forkProjectUseCase interface {
	Execute(ctx context.Context, sourceID string, fromStep int) (*application.ForkProjectOutput, error)
}

// forkedFromReader is the optional lineage read on the project store.
type forkedFromReader interface {
	ForkedFrom(ctx context.Context, projectID string) (string, error)
}

type cancelStepUseCase interface {
	Execute(ctx context.Context, projectID string) (*application.CancelStepOutput, error)
}

// channelAssetsUseCase backs the two channel-asset endpoints. Normalize
// only publishes an AMQP command (no HTTP call to video-assembly); Preview
// only reads Orchestrator's own channel_asset_pointers projection.
type channelAssetsUseCase interface {
	Normalize(ctx context.Context, in application.NormalizeChannelAssetInput) error
	Preview(ctx context.Context) ([]domain.ChannelAssetPointer, error)
}

// createProjectDraftUseCase backs POST /v1/projects — the
// project row is created here, at wizard step 1, instead of at
// POST /v1/sagas/render.
type createProjectDraftUseCase interface {
	Execute(ctx context.Context, input application.CreateProjectDraftInput) (*application.CreateProjectDraftOutput, error)
}

// updateProjectTopicUseCase backs PATCH
// /v1/projects/{id}/topic.
type updateProjectTopicUseCase interface {
	Execute(ctx context.Context, input application.UpdateProjectTopicInput) (*application.UpdateProjectTopicOutput, error)
}

// patchWizardSettingsUseCase backs PATCH /v1/projects/{id}/settings (wizard step 2).
type patchWizardSettingsUseCase interface {
	Execute(ctx context.Context, projectID string, p domain.WizardSettingsPatch) error
}

// qcReportReader is the single read this router needs from the QC report
// store — narrower than domain.QCReportPort on purpose, so the GET endpoint
// cannot accidentally write.
type qcReportReader interface {
	LatestQCReport(ctx context.Context, projectID string) (*domain.QCReport, error)
}

// projectStore is the read/delete capability the project-list and
// project-detail/delete endpoints need; satisfied directly by
// domain.ProjectRepositoryPort.
type projectStore interface {
	ListVoiceCalibrations(ctx context.Context) ([]domain.VoiceCalibration, error)
	ListVideoFormats(ctx context.Context) ([]domain.VideoFormat, error)
	SaveVideoFormat(ctx context.Context, format domain.VideoFormat) (domain.VideoFormat, error)
	Get(ctx context.Context, projectID string) (*domain.Project, error)
	List(ctx context.Context) ([]domain.ProjectSummary, error)
	Delete(ctx context.Context, projectID string) error
	// The three below serve authoring-service's internal reads.
	GetStatus(ctx context.Context, projectID string) (domain.ProjectStatus, error)
	GetVideoFormat(ctx context.Context, formatID string, version int) (domain.VideoFormat, error)
	GetVoiceCalibration(ctx context.Context, voiceID string) (domain.VoiceCalibration, error)
	GetIdeaInput(ctx context.Context, projectID string) (string, domain.ContentLanguage, error)
}

type deleteProjectUseCase interface {
	Execute(ctx context.Context, projectID string) error
}

type draftVoiceUseCase interface {
	Dispatch(ctx context.Context, projectID string) error
}

// WithDraftVoice enables POST /internal/v1/projects/{id}/draft-voice, the call
// authoring-service makes when script lines wait to be read.
func (rt *Router) WithDraftVoice(d draftVoiceUseCase) *Router {
	rt.draftVoice = d
	return rt
}

type animaticUseCase interface {
	Dispatch(ctx context.Context, projectID string, buildNo int, plan map[string]interface{}) error
}

type shotRenderUseCase interface {
	Dispatch(ctx context.Context, projectID string, buildNo int, plan map[string]interface{}) error
}

type pictureLockUseCase interface {
	Dispatch(ctx context.Context, projectID string, buildNo int, plan map[string]interface{}) error
}

// WithPictureLock enables POST /internal/v1/projects/{id}/picture-lock, the
// call visual-service makes to have a picture lock built.
func (rt *Router) WithPictureLock(p pictureLockUseCase) *Router {
	rt.pictureLock = p
	return rt
}

type soundMixUseCase interface {
	Dispatch(ctx context.Context, projectID string, mixNo int, plan map[string]interface{}) error
}

// WithSoundMix enables POST /internal/v1/projects/{id}/sound-mix, the call
// visual-service makes to have the audio mixed.
func (rt *Router) WithSoundMix(s soundMixUseCase) *Router {
	rt.soundMix = s
	return rt
}

type finalQCMeasureUseCase interface {
	Dispatch(ctx context.Context, projectID string, measureNo int, plan map[string]interface{}) error
}

// WithFinalQCMeasure enables POST /internal/v1/projects/{id}/final-qc-measure,
// the call visual-service makes to have the final video measured.
func (rt *Router) WithFinalQCMeasure(m finalQCMeasureUseCase) *Router {
	rt.finalQCMeasure = m
	return rt
}

type deliveryExportUseCase interface {
	Dispatch(ctx context.Context, projectID string, exportNo int, plan map[string]interface{}) error
}

// WithDeliveryExport enables POST /internal/v1/projects/{id}/delivery-export,
// the call visual-service makes to have the delivery package exported.
func (rt *Router) WithDeliveryExport(e deliveryExportUseCase) *Router {
	rt.deliveryExport = e
	return rt
}

type deliveryPublishUseCase interface {
	Dispatch(ctx context.Context, projectID string, req application.DeliveryPublishRequest) error
}

// WithDeliveryPublish enables POST /internal/v1/projects/{id}/delivery-publish,
// the call visual-service makes to have the locked delivery published.
func (rt *Router) WithDeliveryPublish(p deliveryPublishUseCase) *Router {
	rt.deliveryPublish = p
	return rt
}

// WithShotRender enables POST /internal/v1/projects/{id}/shot-render, the call
// visual-service makes to have a shot rendered.
func (rt *Router) WithShotRender(a shotRenderUseCase) *Router {
	rt.shotRender = a
	return rt
}

// WithAnimatic enables POST /internal/v1/projects/{id}/animatic, the call
// visual-service makes to have an animatic built.
func (rt *Router) WithAnimatic(a animaticUseCase) *Router {
	rt.animatic = a
	return rt
}

// WithDeleteProject switches DELETE /v1/projects/{id} to the delete saga.
func (rt *Router) WithDeleteProject(d deleteProjectUseCase) *Router {
	rt.deleteProject = d
	return rt
}

// Router holds the REST handlers' use case dependencies.
type Router struct {
	startRenderSaga    startRenderSagaUseCase
	startPublishSaga   startPublishSagaUseCase
	retryStep          retryStepUseCase
	deleteProject      deleteProjectUseCase
	draftVoice         draftVoiceUseCase
	animatic           animaticUseCase
	shotRender         shotRenderUseCase
	pictureLock        pictureLockUseCase
	soundMix           soundMixUseCase
	finalQCMeasure     finalQCMeasureUseCase
	deliveryExport     deliveryExportUseCase
	deliveryPublish    deliveryPublishUseCase
	reviewOutline      reviewOutlineUseCase
	projects           projectStore
	channelAssets      channelAssetsUseCase
	qcReports          qcReportReader
	projectErrors      application.ProjectErrorLogPort
	projectEvents      domain.ProjectEventPort
	cancelStep         cancelStepUseCase
	forkProject        forkProjectUseCase
	saveWizardSettings patchWizardSettingsUseCase
	createProjectDraft createProjectDraftUseCase
	updateProjectTopic updateProjectTopicUseCase
	// authored says which authoring artefacts a draft holds — that lives in
	// authoring-service now. nil = none known.
	authored authoredContentReader
}

// authoredContentReader tells the flow position of a draft which of the three
// authoring outputs exist, from authoring-service.
type authoredContentReader interface {
	Summaries(ctx context.Context, projectIDs []string) (map[string]application.AuthoringSummary, error)
}

// WithAuthoredContent attaches the authoring-service reader used by flowFor.
func (rt *Router) WithAuthoredContent(a authoredContentReader) *Router {
	rt.authored = a
	return rt
}

// WithProjectErrors enables GET /v1/projects/{id}/errors, the read side of the
// project_errors trace.
func (rt *Router) WithProjectErrors(log application.ProjectErrorLogPort) *Router {
	rt.projectErrors = log
	return rt
}

func (rt *Router) handleListProjectErrors(w http.ResponseWriter, r *http.Request) {
	if rt.projectErrors == nil {
		writeJSON(w, http.StatusOK, []application.ProjectError{})
		return
	}
	errs, err := rt.projectErrors.ListProjectErrors(r.Context(), chi.URLParam(r, "project_id"))
	if err != nil {
		writeError(w, http.StatusInternalServerError, "không đọc được nhật ký lỗi")
		return
	}
	writeJSON(w, http.StatusOK, errs)
}

// WithProjectEvents enables the journey log endpoints (GET
// /v1/projects/{id}/events and GET /v1/events).
func (rt *Router) WithProjectEvents(events domain.ProjectEventPort) *Router {
	rt.projectEvents = events
	return rt
}

func (rt *Router) handleListProjectEvents(w http.ResponseWriter, r *http.Request) {
	if rt.projectEvents == nil {
		writeJSON(w, http.StatusOK, []domain.ProjectEvent{})
		return
	}
	events, err := rt.projectEvents.ListProjectEvents(r.Context(), chi.URLParam(r, "project_id"))
	if err != nil {
		writeError(w, http.StatusInternalServerError, "không đọc được nhật ký dự án")
		return
	}
	writeJSON(w, http.StatusOK, events)
}

func (rt *Router) handleListRecentEvents(w http.ResponseWriter, r *http.Request) {
	if rt.projectEvents == nil {
		writeJSON(w, http.StatusOK, []domain.ProjectEvent{})
		return
	}
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	events, err := rt.projectEvents.ListRecentProjectEvents(r.Context(), limit)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "không đọc được nhật ký dự án")
		return
	}
	writeJSON(w, http.StatusOK, events)
}

// WithForkProject enables POST /v1/projects/{id}/fork.
func (rt *Router) WithForkProject(f forkProjectUseCase) *Router {
	rt.forkProject = f
	return rt
}

// handleFork creates a new project from this one, starting again at from_step
// (2..5). The original is untouched.
func (rt *Router) handleFork(w http.ResponseWriter, r *http.Request) {
	if rt.forkProject == nil {
		writeError(w, http.StatusNotFound, "fork is not enabled")
		return
	}
	var req struct {
		FromStep int `json:"from_step"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	out, err := rt.forkProject.Execute(r.Context(), chi.URLParam(r, "project_id"), req.FromStep)
	if err != nil {
		if errors.Is(err, application.ErrForkStepInvalid) {
			writeError(w, http.StatusBadRequest, "Chỉ tạo bản mới được từ bước Cấu hình đến bước Code.")
			return
		}
		writeUseCaseError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]interface{}{
		"project_id": out.ProjectID, "from_step": out.FromStep, "needs_music_reselect": out.NeedsMusicReselect,
	})
}

// WithCancelStep enables POST /v1/projects/{id}/cancel.
func (rt *Router) WithCancelStep(c cancelStepUseCase) *Router {
	rt.cancelStep = c
	return rt
}

// handleCancel stops the step a project is running and leaves it at that step
// (failed, marked cancelled) so the Creator can retry it.
func (rt *Router) handleCancel(w http.ResponseWriter, r *http.Request) {
	if rt.cancelStep == nil {
		writeError(w, http.StatusNotFound, "cancel is not enabled")
		return
	}
	out, err := rt.cancelStep.Execute(r.Context(), chi.URLParam(r, "project_id"))
	if err != nil {
		if errors.Is(err, domain.ErrInvalidStatus) {
			writeError(w, http.StatusConflict, "Không có bước nào đang chạy để huỷ.")
			return
		}
		writeUseCaseError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"step": string(out.Step), "status": string(out.Status)})
}

// WithProjectDrafts attaches the early-draft use cases, enabling
// POST /v1/projects and PATCH /v1/projects/{project_id}/topic.
func (rt *Router) WithProjectDrafts(createProjectDraft createProjectDraftUseCase, updateProjectTopic updateProjectTopicUseCase) *Router {
	rt.createProjectDraft = createProjectDraft
	rt.updateProjectTopic = updateProjectTopic
	return rt
}

// WithWizard attaches the wizard's per-step saves, enabling
// PATCH /v1/projects/{project_id}/settings.
func (rt *Router) WithWizard(saveSettings patchWizardSettingsUseCase) *Router {
	rt.saveWizardSettings = saveSettings
	return rt
}

// WithQCReports attaches the QC report store, enabling
// GET /v1/projects/{project_id}/qc-report. Without it
// the route answers 404, the same way the channel-asset routes do when unwired.
func (rt *Router) WithQCReports(qcReports qcReportReader) *Router {
	rt.qcReports = qcReports
	return rt
}

// NewRouter constructs the Router with its dependencies (module-structure.md).
// channelAssets may be nil in tests that do not exercise the channel-asset routes.
func NewRouter(startRenderSaga startRenderSagaUseCase, startPublishSaga startPublishSagaUseCase, retryStep retryStepUseCase, projects projectStore, reviewOutline reviewOutlineUseCase, channelAssets channelAssetsUseCase) *Router {
	return &Router{startRenderSaga: startRenderSaga, startPublishSaga: startPublishSaga, retryStep: retryStep, projects: projects, reviewOutline: reviewOutline, channelAssets: channelAssets}
}

// Handler builds the chi.Router with all routes (health + REST endpoints).
func (rt *Router) Handler() http.Handler {
	r := chi.NewRouter()
	r.Get("/health", rt.handleHealth)
	// Internal — called by authoring-service only (never routed by the gateway).
	r.Get("/internal/v1/projects/{project_id}", rt.handleInternalGetProject)
	r.Get("/internal/v1/projects/{project_id}/status", rt.handleInternalProjectStatus)
	r.Get("/internal/v1/projects/{project_id}/idea-input", rt.handleInternalIdeaInput)
	r.Get("/internal/v1/formats/{format_id}", rt.handleInternalGetFormat)
	r.Get("/internal/v1/voices/{voice_id}/calibration", rt.handleInternalVoiceCalibration)
	r.Post("/internal/v1/projects/{project_id}/draft-voice", rt.handleInternalDraftVoice)
	r.Post("/internal/v1/projects/{project_id}/animatic", rt.handleInternalAnimatic)
	r.Post("/internal/v1/projects/{project_id}/shot-render", rt.handleInternalShotRender)
	r.Post("/internal/v1/projects/{project_id}/picture-lock", rt.handleInternalPictureLock)
	r.Post("/internal/v1/projects/{project_id}/sound-mix", rt.handleInternalSoundMix)
	r.Post("/internal/v1/projects/{project_id}/final-qc-measure", rt.handleInternalFinalQCMeasure)
	r.Post("/internal/v1/projects/{project_id}/delivery-export", rt.handleInternalDeliveryExport)
	r.Post("/internal/v1/projects/{project_id}/delivery-publish", rt.handleInternalDeliveryPublish)
	r.Post("/internal/v1/projects/{project_id}/errors", rt.handleInternalAppendError)
	r.Post("/internal/v1/projects/{project_id}/events", rt.handleInternalAppendEvent)
	r.Post("/v1/sagas/render", rt.handleStartRenderSaga)
	r.Post("/v1/sagas/publish", rt.handleStartPublishSaga)
	r.Get("/v1/projects", rt.handleListProjects)
	// The project row now exists from wizard step 1.
	r.Post("/v1/projects", rt.handleCreateProjectDraft)
	r.Patch("/v1/projects/{project_id}/topic", rt.handleUpdateProjectTopic)
	r.Get("/v1/voice-calibration", rt.handleVoiceCalibration)
	r.Get("/v1/formats", rt.handleListFormats)
	r.Post("/v1/formats", rt.handleSaveFormat)
	r.Get("/v1/projects/{project_id}", rt.handleGetProject)
	r.Post("/v1/projects/{project_id}/retry", rt.handleRetry)
	r.Post("/v1/projects/{project_id}/cancel", rt.handleCancel)
	r.Post("/v1/projects/{project_id}/fork", rt.handleFork)
	r.Post("/v1/projects/{project_id}/approve", rt.handleApproveOutline)
	r.Post("/v1/projects/{project_id}/reject", rt.handleRejectOutline)
	r.Post("/v1/projects/{project_id}/narration", rt.handleEditNarration)
	r.Delete("/v1/projects/{project_id}", rt.handleDeleteProject)
	r.Get("/v1/operations/{operation_id}", rt.handleGetOperation)
	r.Post("/v1/channel-assets/{kind}", rt.handleNormalizeChannelAsset)
	r.Get("/v1/channel-assets/preview", rt.handleChannelAssetPreview)
	r.Get("/v1/projects/{project_id}/qc-report", rt.handleQCReport)
	// Prompt wording moved to the DB. Public read (web-gui's wizard
	// fetches the current template at runtime); admin list/update (the
	// PromptSettingsPage editor). No auth guard exists on this router today —
	// same "add plainly, don't invent auth" posture the plan called for; see
	// the router_test.go note and the final report's followup item.
	// The prompt with every {{variable}} already filled in.
	// Run a step with the API, and tell the GUI whether
	// that option exists at all before it draws the button.
	r.Get("/v1/projects/{project_id}/errors", rt.handleListProjectErrors)
	r.Get("/v1/projects/{project_id}/events", rt.handleListProjectEvents)
	r.Get("/v1/events", rt.handleListRecentEvents)
	// The step-1 working mode, remembered per project.
	r.Patch("/v1/projects/{project_id}/settings", rt.handlePatchWizardSettings)
	return r
}

func (rt *Router) handleHealth(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(`{"status":"ok"}`))
}

func (rt *Router) handleStartRenderSaga(w http.ResponseWriter, r *http.Request) {
	var req startRenderSagaRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.ProjectID == "" || req.ScriptContent == "" {
		writeError(w, http.StatusBadRequest, "project_id and script_content are required")
		return
	}
	lang := domain.ContentLanguage(req.ContentLanguage)
	if lang != domain.LanguageVietnamese && lang != domain.LanguageEnglish {
		writeError(w, http.StatusBadRequest, "voice_language must be 'vi' or 'en'")
		return
	}

	ttsEnabled := true
	if req.TTSEnabled != nil {
		ttsEnabled = *req.TTSEnabled
	}

	out, err := rt.startRenderSaga.Execute(r.Context(), application.StartRenderSagaInput{
		ProjectID:             req.ProjectID,
		ScriptContent:         req.ScriptContent,
		PluginID:              req.PluginID,
		VideoFormatID:         req.VideoFormatID,
		ReviewEnabled:         req.ReviewEnabled,
		CategoryHint:          req.CategoryHint,
		ContentLanguage:       lang,
		BackgroundMusicPath:   req.BackgroundMusicPath,
		TTSEnabled:            ttsEnabled,
		VoiceID:               req.VoiceID,
		SubtitlesEnabled:      req.SubtitlesEnabled,
		SubtitleMode:          domain.SubtitleMode(req.SubtitleMode),
		SubtitleStyle:         req.SubtitleStyle,
		RenderQuality:         domain.RenderQuality(req.RenderQuality),
		BackgroundMusicVolume: req.BackgroundMusicVolume,
		VideoFont:             req.VideoFont,
		VideoOutputMode:       domain.VideoOutputMode(req.VideoOutputMode),
		CompanionProjectID:    req.CompanionProjectID,
	})
	if err != nil {
		writeUseCaseError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, sagaStartedResponse{SagaID: out.SagaID, Status: string(out.Status)})
}

func (rt *Router) handleStartPublishSaga(w http.ResponseWriter, r *http.Request) {
	var req startPublishSagaRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.ProjectID == "" || req.YoutubeTitle == "" {
		writeError(w, http.StatusBadRequest, "project_id and youtube_title are required")
		return
	}
	visibility := domain.Visibility(req.Visibility)
	switch visibility {
	case domain.VisibilityPublic, domain.VisibilityUnlisted, domain.VisibilityPrivate:
	default:
		writeError(w, http.StatusBadRequest, "visibility must be 'public', 'unlisted' or 'private'")
		return
	}
	if req.PublishAt != nil && visibility != domain.VisibilityPrivate {
		writeError(w, http.StatusBadRequest, "publish_at requires visibility 'private' (YouTube schedules it public at that time)")
		return
	}

	out, err := rt.startPublishSaga.Execute(r.Context(), application.StartPublishSagaInput{
		ProjectID:     req.ProjectID,
		Title:         req.YoutubeTitle,
		Description:   req.Description,
		Tags:          req.Tags,
		Visibility:    visibility,
		PublishAt:     req.PublishAt,
		ThumbnailPath: req.ThumbnailPath,
		ChannelID:     req.ChannelID,
		AcknowledgeQC: req.AcknowledgeQC,
	})
	if err != nil {
		writeUseCaseError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, sagaStartedResponse{SagaID: out.SagaID, Status: string(out.Status)})
}

// handleCreateProjectDraft backs POST /v1/projects, called by wizard step 1
// as soon as the Creator finishes typing a topic.
func (rt *Router) handleCreateProjectDraft(w http.ResponseWriter, r *http.Request) {
	if rt.createProjectDraft == nil {
		writeError(w, http.StatusNotFound, "project drafts are not enabled")
		return
	}
	var req createProjectDraftRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	lang := domain.ContentLanguage(req.ContentLanguage)
	if lang != domain.LanguageVietnamese && lang != domain.LanguageEnglish {
		writeError(w, http.StatusBadRequest, "content_language must be 'vi' or 'en'")
		return
	}
	out, err := rt.createProjectDraft.Execute(r.Context(), application.CreateProjectDraftInput{
		ProjectID:       req.ProjectID,
		Topic:           req.Topic,
		ContentLanguage: lang,
		ShortOf:         req.ShortOf,
	})
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, createProjectDraftResponse{
		ProjectID:       out.ProjectID,
		SimilarProjects: toSimilarProjectsResponse(out.SimilarProjects),
	})
}

// handleUpdateProjectTopic backs PATCH
// /v1/projects/{project_id}/topic, called when the Creator returns to step 1
// and edits the topic of a draft they already created. 409s once render has
// started (same lock as the authoring saves).
func (rt *Router) handleUpdateProjectTopic(w http.ResponseWriter, r *http.Request) {
	if rt.updateProjectTopic == nil {
		writeError(w, http.StatusNotFound, "project drafts are not enabled")
		return
	}
	projectID := chi.URLParam(r, "project_id")
	var req updateProjectTopicRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	out, err := rt.updateProjectTopic.Execute(r.Context(), application.UpdateProjectTopicInput{
		ProjectID: projectID,
		Topic:     req.Topic,
	})
	if err != nil {
		writeUseCaseError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, updateProjectTopicResponse{SimilarProjects: toSimilarProjectsResponse(out.SimilarProjects)})
}

func (rt *Router) handleGetProject(w http.ResponseWriter, r *http.Request) {
	projectID := chi.URLParam(r, "project_id")
	project, err := rt.projects.Get(r.Context(), projectID)
	if err != nil {
		writeUseCaseError(w, err)
		return
	}
	resp := toProjectResponse(project)
	resp.FlowStep, resp.RunState = rt.flowFor(r.Context(), project)
	if fr, ok := rt.projects.(forkedFromReader); ok {
		resp.ForkedFrom, _ = fr.ForkedFrom(r.Context(), projectID)
	}
	writeJSON(w, http.StatusOK, resp)
}

// flowFor places a project in the 13-step flow. A draft needs the authoring
// content to tell step 1 from 2 (brief approved or not) and 3/4/5/6 apart.
func (rt *Router) flowFor(ctx context.Context, p *domain.Project) (int, string) {
	var content domain.AuthoredContent
	if p.Status == domain.StatusDraft && rt.authored != nil {
		if sums, err := rt.authored.Summaries(ctx, []string{p.ProjectID}); err == nil {
			if st, ok := sums[p.ProjectID]; ok {
				content = st.Content()
			}
		}
	}
	fs := domain.FlowStateFor(p.Status, domain.EffectiveWizardStep(p), content)
	return fs.Step, string(domain.RunStateOf(p.Status, p.ErrorMessage))
}

// handleListProjects serves the whole list, or one page of it when the
// request carries ?page (page, page_size, filter, steps).
func (rt *Router) handleListProjects(w http.ResponseWriter, r *http.Request) {
	query, paged, err := parseProjectListQuery(r.URL.Query())
	if err != nil {
		writeErrorCode(w, http.StatusBadRequest, err.Error(), "invalid_query")
		return
	}
	summaries, err := rt.projects.List(r.Context())
	if err != nil {
		writeUseCaseError(w, err)
		return
	}
	if !paged {
		domain.FillForkedFromTopics(summaries)
		writeJSON(w, http.StatusOK, toProjectListResponse(summaries))
		return
	}
	writeJSON(w, http.StatusOK, toProjectPageResponse(domain.PageProjects(summaries, query)))
}

// parseProjectListQuery reads the paging query; paged is false when there is
// no ?page, which keeps the full-list answer other screens rely on.
func parseProjectListQuery(v url.Values) (domain.ProjectListQuery, bool, error) {
	q := domain.ProjectListQuery{PageSize: domain.DefaultProjectPageSize}
	if v.Get("page") == "" {
		return q, false, nil
	}
	page, err := strconv.Atoi(v.Get("page"))
	if err != nil || page < 1 {
		return q, true, errors.New("page phải là số nguyên từ 1")
	}
	q.Page = page
	if s := v.Get("page_size"); s != "" {
		size, err := strconv.Atoi(s)
		if err != nil || size < 1 || size > domain.MaxProjectPageSize {
			return q, true, fmt.Errorf("page_size phải từ 1 đến %d", domain.MaxProjectPageSize)
		}
		q.PageSize = size
	}
	if q.Filter, err = domain.ParseListFilter(v.Get("filter")); err != nil {
		return q, true, errors.New("filter phải là all, running, waiting, problem hoặc done")
	}
	for _, part := range strings.Split(v.Get("steps"), ",") {
		if part = strings.TrimSpace(part); part == "" {
			continue
		}
		step, err := strconv.Atoi(part)
		if err != nil || step < 1 || step > domain.FlowStepsTotal {
			return q, true, fmt.Errorf("steps phải là các số từ 1 đến %d, cách nhau bằng dấu phẩy", domain.FlowStepsTotal)
		}
		q.Steps = append(q.Steps, step)
	}
	return q, true, nil
}

func (rt *Router) handleDeleteProject(w http.ResponseWriter, r *http.Request) {
	projectID := chi.URLParam(r, "project_id")
	// The delete saga answers 202 — the project disappears once
	// every service has removed its own files.
	if rt.deleteProject != nil {
		if err := rt.deleteProject.Execute(r.Context(), projectID); err != nil {
			writeUseCaseError(w, err)
			return
		}
		writeJSON(w, http.StatusAccepted, map[string]string{"status": "deleting"})
		return
	}
	if err := rt.projects.Delete(r.Context(), projectID); err != nil {
		writeUseCaseError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// deleteProgressReader is the optional progress side of the delete saga.
type deleteProgressReader interface {
	Progress(ctx context.Context, projectID string) (application.DeleteProgress, error)
}

// handleGetOperation serves GET /v1/operations/{id} for the
// operations the orchestrator owns: `delete:<project_id>` is the delete saga,
// reported as done/total purge owners. Anything else is authoring-service's.
func (rt *Router) handleGetOperation(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "operation_id")
	projectID, ok := strings.CutPrefix(id, "delete:")
	reader, hasReader := rt.deleteProject.(deleteProgressReader)
	if !ok || !hasReader {
		writeError(w, http.StatusNotFound, "operation not found")
		return
	}
	p, err := reader.Progress(r.Context(), projectID)
	if err != nil {
		writeUseCaseError(w, err)
		return
	}
	status := "running"
	switch {
	case p.Gone:
		status = "succeeded"
	case p.Failed != "":
		status = "failed"
	}
	body := map[string]any{
		"kind": "delete_project", "phase": "purge", "reasoning_chars": 0, "content_chars": 0,
		"done": p.Done, "total": p.Total, "elapsed_ms": 0, "status": status, "error": nil,
	}
	if p.Failed != "" {
		body["error"] = p.Failed
	}
	writeJSON(w, http.StatusOK, body)
}

func (rt *Router) handleRetry(w http.ResponseWriter, r *http.Request) {
	projectID := chi.URLParam(r, "project_id")
	out, err := rt.retryStep.Execute(r.Context(), projectID)
	if err != nil {
		writeUseCaseError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, retryResponse{SagaID: out.SagaID, Status: string(out.Status)})
}

// handleNormalizeChannelAsset triggers video-assembly to normalize a
// Creator-uploaded intro/outro file. api-gateway
// has already written the file to the shared volume and computed its hash;
// this handler only publishes the normalize_channel_asset AMQP command — it
// never calls video-assembly over HTTP (no such server exists).
func (rt *Router) handleNormalizeChannelAsset(w http.ResponseWriter, r *http.Request) {
	if rt.channelAssets == nil {
		writeError(w, http.StatusNotFound, "channel assets are not enabled")
		return
	}
	kind := chi.URLParam(r, "kind")
	if kind != "intro" && kind != "outro" {
		writeError(w, http.StatusBadRequest, "kind must be 'intro' or 'outro'")
		return
	}

	var req struct {
		FilePath      string `json:"file_path"`
		SourceHash    string `json:"source_hash"`
		RenderQuality string `json:"render_quality"`
		AssetRole     string `json:"asset_role"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	if req.FilePath == "" {
		writeError(w, http.StatusBadRequest, "file_path is required")
		return
	}
	// asset_role tells video-assembly whether file_path is the sting clip or
	// its music bed. Absent means "video".
	role := req.AssetRole
	if role == "" {
		role = application.AssetRoleVideo
	}
	if role != application.AssetRoleVideo && role != application.AssetRoleMusic {
		writeError(w, http.StatusBadRequest, "asset_role must be 'video' or 'music'")
		return
	}
	quality := domain.RenderQuality(req.RenderQuality)
	if req.RenderQuality == "" {
		quality = domain.DefaultRenderQuality
	}

	err := rt.channelAssets.Normalize(r.Context(), application.NormalizeChannelAssetInput{
		Kind:          kind,
		FilePath:      req.FilePath,
		SourceHash:    req.SourceHash,
		RenderQuality: quality,
		AssetRole:     role,
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not queue normalize")
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]string{"kind": kind, "status": "queued"})
}

// handleChannelAssetPreview serves Orchestrator's own channel_asset_pointers
// projection (no HTTP call to
// video-assembly, whose full channel_assets table Orchestrator never sees).
func (rt *Router) handleChannelAssetPreview(w http.ResponseWriter, r *http.Request) {
	if rt.channelAssets == nil {
		writeError(w, http.StatusNotFound, "channel assets are not enabled")
		return
	}
	pointers, err := rt.channelAssets.Preview(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not read channel assets")
		return
	}
	type pointerResponse struct {
		Kind          string `json:"kind"`
		RenderQuality string `json:"render_quality"`
		AssetID       string `json:"asset_id"`
		Version       int    `json:"version"`
	}
	out := make([]pointerResponse, 0, len(pointers))
	for _, p := range pointers {
		out = append(out, pointerResponse{Kind: p.Kind, RenderQuality: string(p.RenderQuality), AssetID: p.AssetID, Version: p.Version})
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"assets": out})
}

// handleQCReport serves the project's latest automated QC report —
// what the GUI's ResultPage renders above the publish button.
//
// A project that was never scored answers 200 with status "not_scored" and no
// findings, rather than 404. The GUI needs to draw something either way, and
// "we have not measured this" is an answer, not a missing resource.
func (rt *Router) handleQCReport(w http.ResponseWriter, r *http.Request) {
	projectID := chi.URLParam(r, "project_id")
	if rt.qcReports == nil {
		writeError(w, http.StatusNotFound, "quality checks are not enabled")
		return
	}

	report, err := rt.qcReports.LatestQCReport(r.Context(), projectID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not read the qc report")
		return
	}
	if report == nil {
		writeJSON(w, http.StatusOK, qcReportResponse{
			ProjectID: projectID,
			Status:    string(domain.QCStatusNotScored),
			Findings:  []qcFindingResponse{},
		})
		return
	}

	findings := make([]qcFindingResponse, 0, len(report.Findings))
	for _, f := range report.Findings {
		findings = append(findings, qcFindingResponse{
			Rule: f.Rule, Severity: f.Severity, Message: f.Message, TimestampSeconds: f.TimestampSeconds,
		})
	}
	out := qcReportResponse{
		ProjectID: report.ProjectID,
		Status:    string(report.Status),
		Reason:    report.Reason,
		Findings:  findings,
	}
	if !report.CreatedAt.IsZero() {
		created := report.CreatedAt.Format(time.RFC3339)
		out.CreatedAt = &created
	}
	if report.OverriddenAt != nil {
		overridden := report.OverriddenAt.Format(time.RFC3339)
		out.OverriddenAt = &overridden
	}
	writeJSON(w, http.StatusOK, out)
}

// writeUseCaseError maps domain sentinel errors to the HTTP status codes
// specified in interface-contracts.md (404 for not found, 409 for invalid
// status preconditions); anything else is a 500.
func writeUseCaseError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, domain.ErrProjectNotFound):
		writeError(w, http.StatusNotFound, err.Error())
	case errors.Is(err, domain.ErrInvalidWizardInput):
		writeError(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, domain.ErrInvalidStatus), errors.Is(err, domain.ErrProjectBusy):
		writeError(w, http.StatusConflict, err.Error())
	// 409 rather than 422: nothing about the request is malformed, the project
	// is simply in a state that does not allow publishing yet — and the message
	// tells the Creator the one field that changes that.
	case errors.Is(err, domain.ErrQCBlocked):
		writeErrorCode(w, http.StatusConflict, err.Error(), ErrorCodeQCBlocked)
	default:
		writeError(w, http.StatusInternalServerError, "internal error")
	}
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, errorResponse{Error: message})
}

func writeErrorCode(w http.ResponseWriter, status int, message string, code string) {
	writeJSON(w, status, errorResponse{Error: message, Code: code})
}

func writeJSON(w http.ResponseWriter, status int, body interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

// handleVoiceCalibration serves the measured reading rate of every voice that
// has enough samples.
//
// The Web GUI uses it to make the authoring-time estimate match what the
// Creator's own voice actually does, instead of a constant that was never
// checked against anything. Voices below the sample threshold are omitted
// rather than reported with a low-confidence number — the GUI falls back to the
// language default for those, which is the honest answer.
func (rt *Router) handleVoiceCalibration(w http.ResponseWriter, r *http.Request) {
	rows, err := rt.projects.ListVoiceCalibrations(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not read voice calibration")
		return
	}

	out := make(map[string]float64, len(rows))
	for _, row := range rows {
		if wpm, ok := row.WordsPerMinute(); ok {
			out[row.VoiceID] = wpm
		}
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"words_per_minute": out})
}

// handleListFormats serves the video formats the Creator can pick from.
func (rt *Router) handleListFormats(w http.ResponseWriter, r *http.Request) {
	formats, err := rt.projects.ListVideoFormats(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not read video formats")
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"formats": formats})
}

// handleSaveFormat stores a format as a new version.
//
// Cloning and editing is the same operation as creating: post a format with a
// new id to clone, or with an existing id to add a version to it. There is no
// destructive edit, because a project rendered against version 3 has to keep
// reporting version 3's beats.
func (rt *Router) handleSaveFormat(w http.ResponseWriter, r *http.Request) {
	var format domain.VideoFormat
	if err := json.NewDecoder(r.Body).Decode(&format); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	if format.ID == "" || format.Name == "" {
		writeError(w, http.StatusBadRequest, "format id and name are required")
		return
	}
	if len(format.Beats) == 0 {
		writeError(w, http.StatusBadRequest, "a format needs at least one beat")
		return
	}
	if format.MinSeconds < 0 || format.MaxSeconds < format.MinSeconds {
		writeError(w, http.StatusBadRequest, "max_seconds must not be below min_seconds")
		return
	}

	saved, err := rt.projects.SaveVideoFormat(r.Context(), format)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not save the format")
		return
	}
	writeJSON(w, http.StatusCreated, saved)
}

// handleApproveOutline releases a saga waiting at the review gate.
func (rt *Router) handleApproveOutline(w http.ResponseWriter, r *http.Request) {
	rt.handleReviewDecision(w, r, rt.reviewOutline.Approve)
}

// handleRejectOutline ends the saga so the Creator can go and edit.
func (rt *Router) handleRejectOutline(w http.ResponseWriter, r *http.Request) {
	rt.handleReviewDecision(w, r, rt.reviewOutline.Reject)
}

func (rt *Router) handleReviewDecision(w http.ResponseWriter, r *http.Request, decide func(context.Context, string) error) {
	projectID := chi.URLParam(r, "project_id")
	if rt.reviewOutline == nil {
		writeError(w, http.StatusNotFound, "review gate is not enabled")
		return
	}

	switch err := decide(r.Context(), projectID); {
	case err == nil:
		writeJSON(w, http.StatusOK, map[string]string{"project_id": projectID})
	case errors.Is(err, application.ErrNotAwaitingReview):
		// 409 rather than 400: nothing about the request is malformed, the
		// project has simply moved on. Approving twice lands here, which is
		// what makes the second press harmless.
		writeError(w, http.StatusConflict, "project is not awaiting review")
	default:
		writeError(w, http.StatusInternalServerError, "could not record the decision")
	}
}

// handleEditNarration rewrites one narration line while the project waits at
// the review gate.
func (rt *Router) handleEditNarration(w http.ResponseWriter, r *http.Request) {
	projectID := chi.URLParam(r, "project_id")
	if rt.reviewOutline == nil {
		writeError(w, http.StatusNotFound, "review gate is not enabled")
		return
	}

	var req struct {
		SceneIndex int    `json:"scene_index"`
		Text       string `json:"narration_text"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}

	switch err := rt.reviewOutline.EditNarration(r.Context(), projectID, req.SceneIndex, req.Text); {
	case err == nil:
		writeJSON(w, http.StatusAccepted, map[string]string{"project_id": projectID})
	case errors.Is(err, application.ErrNotAwaitingReview):
		writeError(w, http.StatusConflict, "project is not awaiting review")
	case errors.Is(err, domain.ErrNarrationNotEditable):
		// 422 rather than 400: the request is well formed, but this particular
		// line cannot be traced back to one place in the source — a loop or an
		// f-string produced it. The message says which, so the GUI can explain
		// instead of just refusing.
		writeError(w, http.StatusUnprocessableEntity, err.Error())
	default:
		writeError(w, http.StatusInternalServerError, "could not edit the narration")
	}
}

// handlePatchWizardSettings persists the project's settings one change at a
// time: only the fields in the body are written. `confirm: true` (the "Tiếp
// tục" press) also advances the project to step 3. 409 once the saga step that
// reads a field has run (domain.WizardPatchAllowed).
func (rt *Router) handlePatchWizardSettings(w http.ResponseWriter, r *http.Request) {
	if rt.saveWizardSettings == nil {
		writeError(w, http.StatusNotFound, "wizard settings is not enabled")
		return
	}
	var req patchWizardSettingsRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	err := rt.saveWizardSettings.Execute(r.Context(), chi.URLParam(r, "project_id"), domain.WizardSettingsPatch{
		ContentLanguage:       enumPtr[domain.ContentLanguage](req.ContentLanguage),
		TTSEnabled:            req.TTSEnabled,
		VoiceID:               req.VoiceID,
		SubtitleMode:          enumPtr[domain.SubtitleMode](req.SubtitleMode),
		SubtitleStyle:         req.SubtitleStyle,
		RenderQuality:         enumPtr[domain.RenderQuality](req.RenderQuality),
		VideoFormatID:         req.VideoFormatID,
		VideoOutputMode:       enumPtr[domain.VideoOutputMode](req.VideoOutputMode),
		BackgroundMusicPath:   req.BackgroundMusicPath,
		BackgroundMusicVolume: req.BackgroundMusicVolume,
		VideoFont:             req.VideoFont,
		Confirm:               req.Confirm,
	})
	if err != nil {
		writeUseCaseError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// enumPtr converts an optional wire string to an optional string-typed enum.
func enumPtr[T ~string](s *string) *T {
	if s == nil {
		return nil
	}
	v := T(*s)
	return &v
}

// --- internal API for authoring-service ----------------------

// handleInternalGetProject returns the whole Project — the settings, script and
// chapters the prompt renderer and the metadata suggester read.
func (rt *Router) handleInternalGetProject(w http.ResponseWriter, r *http.Request) {
	p, err := rt.projects.Get(r.Context(), chi.URLParam(r, "project_id"))
	if err != nil {
		writeUseCaseError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, p)
}

func (rt *Router) handleInternalProjectStatus(w http.ResponseWriter, r *http.Request) {
	status, err := rt.projects.GetStatus(r.Context(), chi.URLParam(r, "project_id"))
	if err != nil {
		writeUseCaseError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": string(status)})
}

// handleInternalIdeaInput returns the text the Creator typed on the idea step
// and the content language, which authoring-service has the AI write the idea
// from.
func (rt *Router) handleInternalIdeaInput(w http.ResponseWriter, r *http.Request) {
	subject, language, err := rt.projects.GetIdeaInput(r.Context(), chi.URLParam(r, "project_id"))
	if err != nil {
		writeUseCaseError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"subject": subject, "language": string(language)})
}

func (rt *Router) handleInternalGetFormat(w http.ResponseWriter, r *http.Request) {
	version, _ := strconv.Atoi(r.URL.Query().Get("version"))
	f, err := rt.projects.GetVideoFormat(r.Context(), chi.URLParam(r, "format_id"), version)
	if err != nil {
		writeUseCaseError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, f)
}

func (rt *Router) handleInternalVoiceCalibration(w http.ResponseWriter, r *http.Request) {
	c, err := rt.projects.GetVoiceCalibration(r.Context(), chi.URLParam(r, "voice_id"))
	if err != nil {
		writeUseCaseError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, c)
}

func (rt *Router) handleInternalAppendError(w http.ResponseWriter, r *http.Request) {
	if rt.projectErrors == nil {
		writeError(w, http.StatusNotFound, "project error log is not enabled")
		return
	}
	var e application.ProjectError
	if err := json.NewDecoder(r.Body).Decode(&e); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if err := rt.projectErrors.AppendProjectError(r.Context(), chi.URLParam(r, "project_id"), e); err != nil {
		writeUseCaseError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (rt *Router) handleInternalDraftVoice(w http.ResponseWriter, r *http.Request) {
	if rt.draftVoice == nil {
		writeError(w, http.StatusNotFound, "draft voice is not enabled")
		return
	}
	if err := rt.draftVoice.Dispatch(r.Context(), chi.URLParam(r, "project_id")); err != nil {
		writeUseCaseError(w, err)
		return
	}
	w.WriteHeader(http.StatusAccepted)
}

// handleInternalAnimatic queues the build visual-service planned.
func (rt *Router) handleInternalAnimatic(w http.ResponseWriter, r *http.Request) {
	if rt.animatic == nil {
		writeError(w, http.StatusNotFound, "animatic is not enabled")
		return
	}
	var body struct {
		BuildNo int                    `json:"build_no"`
		Plan    map[string]interface{} `json:"plan"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if err := rt.animatic.Dispatch(r.Context(), chi.URLParam(r, "project_id"), body.BuildNo, body.Plan); err != nil {
		if errors.Is(err, application.ErrInvalidAnimaticRequest) {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		writeUseCaseError(w, err)
		return
	}
	w.WriteHeader(http.StatusAccepted)
}

// handleInternalShotRender queues the shot render visual-service planned.
func (rt *Router) handleInternalShotRender(w http.ResponseWriter, r *http.Request) {
	if rt.shotRender == nil {
		writeError(w, http.StatusNotFound, "shot render is not enabled")
		return
	}
	var body struct {
		BuildNo int                    `json:"build_no"`
		Plan    map[string]interface{} `json:"plan"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if err := rt.shotRender.Dispatch(r.Context(), chi.URLParam(r, "project_id"), body.BuildNo, body.Plan); err != nil {
		if errors.Is(err, application.ErrInvalidShotRenderRequest) {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		writeUseCaseError(w, err)
		return
	}
	w.WriteHeader(http.StatusAccepted)
}

// handleInternalPictureLock queues the picture lock build visual-service planned.
func (rt *Router) handleInternalPictureLock(w http.ResponseWriter, r *http.Request) {
	if rt.pictureLock == nil {
		writeError(w, http.StatusNotFound, "picture lock is not enabled")
		return
	}
	var body struct {
		BuildNo int                    `json:"build_no"`
		Plan    map[string]interface{} `json:"plan"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if err := rt.pictureLock.Dispatch(r.Context(), chi.URLParam(r, "project_id"), body.BuildNo, body.Plan); err != nil {
		if errors.Is(err, application.ErrInvalidPictureLockRequest) {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		writeUseCaseError(w, err)
		return
	}
	w.WriteHeader(http.StatusAccepted)
}

// handleInternalSoundMix queues the sound mix visual-service planned.
func (rt *Router) handleInternalSoundMix(w http.ResponseWriter, r *http.Request) {
	if rt.soundMix == nil {
		writeError(w, http.StatusNotFound, "sound mix is not enabled")
		return
	}
	var body struct {
		MixNo int                    `json:"mix_no"`
		Plan  map[string]interface{} `json:"plan"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if err := rt.soundMix.Dispatch(r.Context(), chi.URLParam(r, "project_id"), body.MixNo, body.Plan); err != nil {
		if errors.Is(err, application.ErrInvalidSoundMixRequest) {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		writeUseCaseError(w, err)
		return
	}
	w.WriteHeader(http.StatusAccepted)
}

// handleInternalFinalQCMeasure queues the final-video measurement visual-service planned.
func (rt *Router) handleInternalFinalQCMeasure(w http.ResponseWriter, r *http.Request) {
	if rt.finalQCMeasure == nil {
		writeError(w, http.StatusNotFound, "final video measurement is not enabled")
		return
	}
	var body struct {
		MeasureNo int                    `json:"measure_no"`
		Plan      map[string]interface{} `json:"plan"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if err := rt.finalQCMeasure.Dispatch(r.Context(), chi.URLParam(r, "project_id"), body.MeasureNo, body.Plan); err != nil {
		if errors.Is(err, application.ErrInvalidFinalQCMeasureRequest) {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		writeUseCaseError(w, err)
		return
	}
	w.WriteHeader(http.StatusAccepted)
}

// handleInternalDeliveryExport queues the package export visual-service planned.
func (rt *Router) handleInternalDeliveryExport(w http.ResponseWriter, r *http.Request) {
	if rt.deliveryExport == nil {
		writeError(w, http.StatusNotFound, "delivery export is not enabled")
		return
	}
	var body struct {
		ExportNo int                    `json:"export_no"`
		Plan     map[string]interface{} `json:"plan"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if err := rt.deliveryExport.Dispatch(r.Context(), chi.URLParam(r, "project_id"), body.ExportNo, body.Plan); err != nil {
		if errors.Is(err, application.ErrInvalidDeliveryExportRequest) {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		writeUseCaseError(w, err)
		return
	}
	w.WriteHeader(http.StatusAccepted)
}

// handleInternalDeliveryPublish queues the publication of a locked delivery.
func (rt *Router) handleInternalDeliveryPublish(w http.ResponseWriter, r *http.Request) {
	if rt.deliveryPublish == nil {
		writeError(w, http.StatusNotFound, "delivery publish is not enabled")
		return
	}
	var body application.DeliveryPublishRequest
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if err := rt.deliveryPublish.Dispatch(r.Context(), chi.URLParam(r, "project_id"), body); err != nil {
		if errors.Is(err, application.ErrInvalidDeliveryPublishRequest) {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		writeUseCaseError(w, err)
		return
	}
	w.WriteHeader(http.StatusAccepted)
}

func (rt *Router) handleInternalAppendEvent(w http.ResponseWriter, r *http.Request) {
	if rt.projectEvents == nil {
		writeError(w, http.StatusNotFound, "project journal is not enabled")
		return
	}
	var e domain.ProjectEvent
	if err := json.NewDecoder(r.Body).Decode(&e); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	e.ProjectID = chi.URLParam(r, "project_id")
	if err := rt.projectEvents.AppendProjectEvent(r.Context(), e); err != nil {
		writeUseCaseError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
