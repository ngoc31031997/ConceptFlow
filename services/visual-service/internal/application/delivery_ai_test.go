package application

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"visual/internal/domain"
)

// deliveryModels is a fake catalog that knows step 21.
type deliveryModels struct{ fakeModels }

func (deliveryModels) StepDefaultModel(_ context.Context, step string) (string, error) {
	if step != DeliveryStep {
		return "", ErrLLMFailed
	}
	return "ollama", nil
}

// dlAIStore keeps the thumbnail prompt in memory; no visual concept is locked.
type dlAIStore struct{ prompt string }

func (s *dlAIStore) DeliveryThumbnailPrompt(context.Context, string) (string, error) {
	return s.prompt, nil
}
func (s *dlAIStore) SetDeliveryThumbnailPrompt(_ context.Context, _, p string) error {
	s.prompt = p
	return nil
}
func (s *dlAIStore) LatestConceptVersion(context.Context, string) (VersionRecord, error) {
	return VersionRecord{}, domain.ErrNoVersion
}

const dlMetadataReply = `{"title":"Hố đen nuốt cả ánh sáng?","description":"Vì sao ánh sáng không thoát ra.","tags":["#hố đen","vũ trụ"]}`

const dlThumbReply = "A glowing black hole on the left third, empty space on the right for the title, 16:9 aspect ratio, YouTube thumbnail, no text"

type dlAIWorld struct {
	*dlWorld
	llm *fakeLLM
	ai  *dlAIStore
	reg *RunRegistry
}

// newDLAI is the step 21 desk with a draft, the shipped prompts and a fake
// model whose replies the test queues. No real model is called.
func newDLAI(t *testing.T) dlAIWorld {
	t.Helper()
	w := newDLWorld(t)
	llm := &fakeLLM{replies: map[string][]string{}}
	ai := &dlAIStore{}
	reg := NewRunRegistry(0)
	w.desk.WithAI(NewExternalAIProvider(llm, llm), seedPrompts{}, deliveryModels{}, ai, 0).WithRunRegistry(reg)
	if _, err := w.desk.Refresh(context.Background(), dlProject); err != nil {
		t.Fatal(err)
	}
	return dlAIWorld{dlWorld: w, llm: llm, ai: ai, reg: reg}
}

// preview runs call as a capture run and returns what it would write.
func preview(t *testing.T, call func(ctx context.Context) error) json.RawMessage {
	t.Helper()
	capture := NewExternalAIRun(ExternalAICapture, "")
	if err := call(WithExternalAI(context.Background(), capture)); !errors.Is(err, ErrExternalAIPreviewReady) {
		t.Fatalf("a capture run stops at the preview, got %v", err)
	}
	raw, ok := capture.Preview()
	if !ok {
		t.Fatal("no preview")
	}
	return raw
}

func TestDeliveryMetadataPreviewsThenWritesTheDraft(t *testing.T) {
	w := newDLAI(t)
	ctx := context.Background()
	w.llm.replies[domain.PromptRoleDeliveryMetadata] = []string{dlMetadataReply}
	raw := preview(t, func(ctx context.Context) error {
		_, err := w.desk.WriteMetadata(ctx, dlProject, "nhấn vào ánh sáng")
		return err
	})
	var pv DeliveryMetadataPreview
	if err := json.Unmarshal(raw, &pv); err != nil {
		t.Fatal(err)
	}
	if pv.Title != "Hố đen nuốt cả ánh sáng?" || strings.Join(pv.Tags, "|") != "hố đen|vũ trụ" {
		t.Fatalf("preview %+v", pv)
	}
	if st, _ := w.desk.State(ctx, dlProject); st.Document.Metadata.Title != "Hố đen là gì?" {
		t.Fatal("the preview must not write the draft")
	}
	req := w.llm.asked[0]
	if req.Step != DeliveryStep || req.Role != domain.PromptRoleDeliveryMetadata || req.Model != "ollama" || !req.ExpectJSON || strings.Contains(req.System, "{{") {
		t.Fatalf("request: step %s role %s model %s json %v\n%s", req.Step, req.Role, req.Model, req.ExpectJSON, req.System)
	}
	for _, want := range []string{"Câu hỏi trung tâm: Hố đen là gì?", "Khán giả: học sinh", "Hố đen là gì?\n", "toàn bộ bằng tiếng Việt",
		"không quá 100 ký tự", "## GHI CHÚ CỦA CREATOR\nnhấn vào ánh sáng"} {
		if !strings.Contains(req.System, want) {
			t.Errorf("prompt lacks %q", want)
		}
	}

	paste := NewExternalAIRun(ExternalAIPaste, dlMetadataReply).AfterPreview(raw)
	st, err := w.desk.WriteMetadata(WithExternalAI(ctx, paste), dlProject, "nhấn vào ánh sáng")
	if err != nil {
		t.Fatal(err)
	}
	m := st.Document.Metadata
	if m.Title != pv.Title || m.Description != pv.Description || strings.Join(m.Tags, "|") != "hố đen|vũ trụ" || !st.CanExport || len(w.reg.List(dlProject)) != 0 {
		t.Fatalf("applied %+v, can export %v", m, st.CanExport)
	}
}

func TestDeliveryMetadataOnTheDeliveredVersionOpensTheNextDraft(t *testing.T) {
	w := newDLAI(t)
	ctx := context.Background()
	if _, err := w.desk.Export(ctx, dlProject); err != nil {
		t.Fatal(err)
	}
	w.reportReady(t)
	w.llm.replies[domain.PromptRoleDeliveryMetadata] = []string{dlMetadataReply}
	st, err := w.desk.WriteMetadata(ctx, dlProject, "")
	if err != nil || st.Status != DeliveryStatusDraft || st.Version != 2 || st.Document.Metadata.Title != "Hố đen nuốt cả ánh sáng?" || st.LockedVersion != 1 {
		t.Fatalf("metadata after the export %v %+v", err, st)
	}
}

func TestDeliveryMetadataRefusesAnUnreadableReply(t *testing.T) {
	w := newDLAI(t)
	ctx := context.Background()
	for _, reply := range []string{`{"title":"","description":"x","tags":[]}`, `{"title":"a","description":"x","tags":[],"lý do":"y"}`} {
		w.llm.replies[domain.PromptRoleDeliveryMetadata] = []string{reply}
		if _, err := w.desk.WriteMetadata(ctx, dlProject, ""); !errors.Is(err, domain.ErrUnreadableReply) {
			t.Fatalf("%s: %v", reply, err)
		}
	}
	if st, _ := w.desk.State(ctx, dlProject); st.Document.Metadata.Title != "Hố đen là gì?" || st.Revision != 0 {
		t.Error("nothing is written")
	}
}

func TestDeliveryThumbnailPromptPreviewsThenSaves(t *testing.T) {
	w := newDLAI(t)
	ctx := context.Background()
	w.llm.replies[domain.PromptRoleThumbnailDesign] = []string{"```\n" + dlThumbReply + "\n```"}
	raw := preview(t, func(ctx context.Context) error {
		_, err := w.desk.WriteThumbnailPrompt(ctx, dlProject, "tông tối")
		return err
	})
	var pv DeliveryThumbnailPromptPreview
	if err := json.Unmarshal(raw, &pv); err != nil || pv.Prompt != dlThumbReply {
		t.Fatalf("preview %+v %v", pv, err)
	}
	if w.ai.prompt != "" {
		t.Fatal("the preview must not save the prompt")
	}
	req := w.llm.asked[0]
	if req.Step != DeliveryStep || req.Role != domain.PromptRoleThumbnailDesign || req.ExpectJSON || strings.Contains(req.System, "{{") {
		t.Fatalf("request: step %s role %s json %v\n%s", req.Step, req.Role, req.ExpectJSON, req.System)
	}
	for _, want := range []string{"TIÊU ĐỀ VIDEO: Hố đen là gì?", "Video chưa chốt ngôn ngữ hình ở bước 8.", "## KHÁN GIẢ\nhọc sinh", "tông tối"} {
		if !strings.Contains(req.System, want) {
			t.Errorf("prompt lacks %q", want)
		}
	}

	paste := NewExternalAIRun(ExternalAIPaste, dlThumbReply).AfterPreview(raw)
	st, err := w.desk.WriteThumbnailPrompt(WithExternalAI(ctx, paste), dlProject, "tông tối")
	if err != nil || st.ThumbnailPrompt != dlThumbReply || w.ai.prompt != dlThumbReply || st.Revision != 0 {
		t.Fatalf("applied %v %q, revision %d", err, st.ThumbnailPrompt, st.Revision)
	}
}

func TestDeliveryAINeedsTheGateAndAModel(t *testing.T) {
	w := newDLAI(t)
	ctx := context.Background()
	w.qc.gate = domain.FinalQCGateResult{Reason: domain.FQClosedReopened}
	var closed *domain.FinalQCNotPassedError
	if _, err := w.desk.WriteMetadata(ctx, dlProject, ""); !errors.As(err, &closed) {
		t.Errorf("metadata with QC reopened: %v", err)
	}
	if _, err := w.desk.WriteThumbnailPrompt(ctx, dlProject, ""); !errors.As(err, &closed) {
		t.Errorf("thumbnail with QC reopened: %v", err)
	}
	if len(w.llm.calls) != 0 {
		t.Error("no model turn with the gate closed")
	}
	bare := newDLWorld(t)
	if _, err := bare.desk.WriteMetadata(ctx, dlProject, ""); !errors.Is(err, ErrLLMNotConfigured) {
		t.Errorf("no model: %v", err)
	}
}
