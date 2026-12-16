package application

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"visual/internal/domain"
)

// DeliveryStep is the step of the prompt library and the AI channel step 21 runs on.
const DeliveryStep = "visual_delivery"

// Step 21's scope of the running register and its two AI parts.
const (
	RunScopeDelivery     = "delivery"
	DeliveryMetadataKey  = "metadata"
	DeliveryThumbnailKey = "thumbnail"
)

// DeliveryAIStorePort keeps the thumbnail's image prompt of a video, which is
// a working aid and not part of any delivery version, and reads the latest
// locked visual concept the prompt follows.
type DeliveryAIStorePort interface {
	// DeliveryThumbnailPrompt returns the video's image prompt; "" when none.
	DeliveryThumbnailPrompt(ctx context.Context, projectID string) (string, error)
	// SetDeliveryThumbnailPrompt saves the video's image prompt.
	SetDeliveryThumbnailPrompt(ctx context.Context, projectID, prompt string) error
	// LatestConceptVersion returns the latest locked visual concept, or domain.ErrNoVersion.
	LatestConceptVersion(ctx context.Context, projectID string) (VersionRecord, error)
}

// WithAI gives the desk the model, the prompt library and the model catalog
// the metadata and thumbnail prompt are written with, and the store of the
// thumbnail prompt.
func (d *DeliveryDesk) WithAI(llm LLMPort, prompts PromptLibraryPort, models ModelCatalogPort, ai DeliveryAIStorePort, maxTokens int) *DeliveryDesk {
	d.llm, d.prompts, d.models, d.ai, d.maxTokens = llm, prompts, models, ai, maxTokens
	return d
}

// WithRunRegistry shares the service's register of running AI commands; the
// two AI parts register under RunScopeDelivery.
func (d *DeliveryDesk) WithRunRegistry(r *RunRegistry) *DeliveryDesk {
	d.running = r.Scope(RunScopeDelivery)
	return d
}

func (d *DeliveryDesk) aiReady() error {
	if d.llm == nil || d.prompts == nil || d.models == nil || d.ai == nil {
		return ErrLLMNotConfigured
	}
	return nil
}

// withAI adds the thumbnail prompt and what the AI is writing now to the screen.
func (d *DeliveryDesk) withAI(ctx context.Context, projectID string, st *DeliveryState) error {
	if d.ai == nil {
		return nil
	}
	prompt, err := d.ai.DeliveryThumbnailPrompt(ctx, projectID)
	if err != nil {
		return err
	}
	st.ThumbnailPrompt = prompt
	if d.running != nil {
		st.MetadataRunning = d.running.has(projectID, DeliveryMetadataKey)
		st.ThumbnailRunning = d.running.has(projectID, DeliveryThumbnailKey)
	}
	return nil
}

// deliveryLanguageNames name the content languages in the prompt.
var deliveryLanguageNames = map[string]string{"vi": "tiếng Việt", "en": "tiếng Anh"}

// deliveryAIInput is what both AI parts read: the screen (a draft or a locked
// version must exist), the latest locked script and the content language.
type deliveryAIInput struct {
	st       *DeliveryState
	script   domain.ConceptInput
	language string
}

// aiInput reads the screen and the latest locked script. It needs
// FinalQCGate open and a draft or a locked version to write into.
func (d *DeliveryDesk) aiInput(ctx context.Context, projectID string) (deliveryAIInput, error) {
	st, err := d.State(ctx, projectID)
	if err != nil {
		return deliveryAIInput{}, err
	}
	if !st.gateOpen {
		return deliveryAIInput{}, &domain.FinalQCNotPassedError{Reason: st.gateReason}
	}
	if st.Document == nil {
		return deliveryAIInput{}, domain.ErrDeliveryNoDraft
	}
	sv, err := d.authoring.LatestScriptVersion(ctx, projectID)
	if err != nil {
		return deliveryAIInput{}, err
	}
	script, err := domain.NewConceptInput(sv, nil)
	if err != nil {
		return deliveryAIInput{}, err
	}
	lang := deliveryLanguageNames[st.Document.Metadata.Language]
	if lang == "" {
		lang = st.Document.Metadata.Language
	}
	return deliveryAIInput{st: st, script: script, language: lang}, nil
}

// run holds the video's part key in the running register for one model turn
// of role on vars and returns the reply; expectJSON asks for a JSON object.
func (d *DeliveryDesk) run(ctx context.Context, projectID, key, role string, vars map[string]string, expectJSON bool) (ChatResult, error) {
	model, err := d.models.StepDefaultModel(ctx, DeliveryStep)
	if err != nil {
		return ChatResult{}, err
	}
	template, err := d.prompts.ActiveTemplate(ctx, role)
	if err != nil {
		return ChatResult{}, err
	}
	runCtx, done := ctx, func() {}
	if d.running != nil {
		runCtx, done = d.running.start(ctx, projectID, key)
	}
	defer done()
	return d.llm.Chat(runCtx, ChatRequest{System: renderTemplate(template, vars), User: userTurnNudge, Model: model, MaxTokens: d.maxTokens,
		ProjectID: projectID, Role: role, Step: DeliveryStep, ExpectJSON: expectJSON})
}

// busy is the running register's refusal when the AI is already writing key.
func (d *DeliveryDesk) busy(projectID, key string) error {
	if d.running == nil {
		return nil
	}
	return d.running.busy(projectID, key)
}

// DeliveryMetadataPreview is what applying the AI's metadata writes.
type DeliveryMetadataPreview struct {
	Title       string   `json:"title"`
	Description string   `json:"description"`
	Tags        []string `json:"tags"`
}

// WriteMetadata has the AI write the title, description and tags from the
// latest locked script and the Creator's note, in one model turn. The reply
// is read strictly (domain.ParseDeliveryMetadataReply). Under an AI run the
// flow stops with the preview; applying it writes the three fields into the
// draft, opening the next draft when only a locked version exists, like any
// change of the Creator's.
func (d *DeliveryDesk) WriteMetadata(ctx context.Context, projectID, note string) (*DeliveryState, error) {
	if err := d.aiReady(); err != nil {
		return nil, err
	}
	if err := d.busy(projectID, DeliveryMetadataKey); err != nil {
		return nil, err
	}
	in, err := d.aiInput(ctx, projectID)
	if err != nil {
		return nil, err
	}
	res, err := d.run(ctx, projectID, DeliveryMetadataKey, domain.PromptRoleDeliveryMetadata, d.metadataVars(in, note), true)
	if err != nil {
		return nil, err
	}
	if len(res.JSON) == 0 {
		return nil, fmt.Errorf("%w: không có khối JSON", domain.ErrUnreadableReply)
	}
	reply, err := domain.ParseDeliveryMetadataReply(res.JSON)
	if err != nil {
		return nil, err
	}
	pv := DeliveryMetadataPreview{Title: reply.Title, Description: reply.Description, Tags: reply.Tags}
	if err := stopForPreview(ctx, pv); err != nil {
		return nil, err
	}
	return d.change(ctx, projectID, nil, func(_ *DeliveryState, draft *domain.DeliveryDraft) error {
		return domain.ApplyDeliveryMetadata(draft, domain.DeliveryMetadataPatch{Title: &pv.Title, Description: &pv.Description, Tags: &pv.Tags}, d.limits)
	})
}

// metadataVars fills every variable of the metadata prompt; an empty one is "(không có)".
func (d *DeliveryDesk) metadataVars(in deliveryAIInput, note string) map[string]string {
	s := in.script
	var beats []string
	for _, b := range s.Beats {
		beats = append(beats, fmt.Sprintf("%d. %s: %s", b.Number, strings.TrimSpace(b.Title), strings.TrimSpace(b.Goal)))
	}
	var narration []string
	for _, k := range s.BeatKeys() {
		for _, l := range s.Lines[k] {
			if t := strings.TrimSpace(l.Text); t != "" {
				narration = append(narration, t)
			}
		}
	}
	return map[string]string{
		"question":              orNone(strings.TrimSpace(s.Story["question"].Text)),
		"payoff":                orNone(strings.TrimSpace(s.Story["payoff"].Text)),
		"audience":              orNone(strings.TrimSpace(s.Brief.Audience)),
		"tone":                  orNone(strings.TrimSpace(s.Brief.Tone)),
		"learning_objectives":   orNone(bulletList(s.Brief.LearningObjectives)),
		"beats":                 orNone(strings.Join(beats, "\n")),
		"narration":             orNone(strings.Join(narration, "\n")),
		"avoid":                 orNone(bulletList(s.Brief.Avoid)),
		"language":              orNone(in.language),
		"title_max_chars":       strconv.Itoa(d.limits.TitleMaxChars),
		"description_max_chars": strconv.Itoa(d.limits.DescriptionMaxChars),
		"tags_max_chars":        strconv.Itoa(d.limits.TagsMaxChars),
		"note":                  orNone(strings.TrimSpace(note)),
	}
}

// DeliveryThumbnailPromptPreview is what applying the AI's thumbnail prompt saves.
type DeliveryThumbnailPromptPreview struct {
	Prompt string `json:"prompt"`
}

// WriteThumbnailPrompt has the AI write an image-generation prompt for the
// thumbnail from the title and description on screen, the latest locked
// visual concept, the audience and the Creator's note, in one model turn. The
// reply is the prompt as text. Under an AI run the flow stops with the
// preview; applying it saves the prompt for the video, replacing the previous
// one. No delivery version changes: the Creator makes the image elsewhere and
// uploads it.
func (d *DeliveryDesk) WriteThumbnailPrompt(ctx context.Context, projectID, note string) (*DeliveryState, error) {
	if err := d.aiReady(); err != nil {
		return nil, err
	}
	if err := d.busy(projectID, DeliveryThumbnailKey); err != nil {
		return nil, err
	}
	in, err := d.aiInput(ctx, projectID)
	if err != nil {
		return nil, err
	}
	style, err := d.visualStyle(ctx, projectID)
	if err != nil {
		return nil, err
	}
	meta := in.st.Document.Metadata
	vars := map[string]string{
		"title":        orNone(strings.TrimSpace(meta.Title)),
		"description":  orNone(strings.TrimSpace(meta.Description)),
		"visual_style": style,
		"audience":     orNone(strings.TrimSpace(in.script.Brief.Audience)),
		"note":         orNone(strings.TrimSpace(note)),
	}
	res, err := d.run(ctx, projectID, DeliveryThumbnailKey, domain.PromptRoleThumbnailDesign, vars, false)
	if err != nil {
		return nil, err
	}
	prompt, err := domain.ParseThumbnailPromptReply(res.Content)
	if err != nil {
		return nil, err
	}
	pv := DeliveryThumbnailPromptPreview{Prompt: prompt}
	if err := stopForPreview(ctx, pv); err != nil {
		return nil, err
	}
	if err := d.ai.SetDeliveryThumbnailPrompt(ctx, projectID, pv.Prompt); err != nil {
		return nil, err
	}
	return d.State(ctx, projectID)
}

// visualStyle is the palette and the visual-language rules of the latest
// locked visual concept, or a line saying the video has none.
func (d *DeliveryDesk) visualStyle(ctx context.Context, projectID string) (string, error) {
	cv, err := d.ai.LatestConceptVersion(ctx, projectID)
	if errors.Is(err, domain.ErrNoVersion) {
		return "(Video chưa chốt ngôn ngữ hình ở bước 8.)", nil
	}
	if err != nil {
		return "", err
	}
	var doc domain.Document
	if err := json.Unmarshal(cv.Document, &doc); err != nil {
		return "", fmt.Errorf("đọc ngôn ngữ hình chốt v%d: %w", cv.Version, err)
	}
	return reviewConceptText(doc), nil
}
