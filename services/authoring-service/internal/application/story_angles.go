package application

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"authoring/internal/domain"
)

// ErrAngleOptionNotFound is returned when the Creator chooses an angle option
// the story does not hold.
var ErrAngleOptionNotFound = errors.New("không có phương án góc kể này; chạy AI đề xuất lại")

// anglesPreview is what a run of ProposeAngles shows before it is applied, and
// what applying it stores.
type anglesPreview struct {
	AngleOptions []domain.AngleOption `json:"angle_options"`
}

// ProposeAngles has the AI propose two or three angles to tell the story from,
// reading the approved brief, the kept facts with their use and the angle
// already chosen; note is the Creator's instruction for this run. Applying the
// proposal stores only the options: the chosen angle and the approval stay as
// they are. A reply that cannot be read, that holds too few or too many
// options or that cites a fact the table does not hold stores nothing.
func (uc *StoryDeskUseCase) ProposeAngles(ctx context.Context, projectID, note string) (domain.StoredStory, error) {
	if err := uc.requireAI(ctx); err != nil {
		return domain.StoredStory{}, err
	}
	if err := checkAuthoringUnlocked(ctx, uc.locks, projectID); err != nil {
		return domain.StoredStory{}, err
	}
	in, err := uc.inputs(ctx, projectID)
	if err != nil {
		return domain.StoredStory{}, err
	}
	project, err := uc.projects.Get(ctx, projectID)
	if err != nil {
		return domain.StoredStory{}, fmt.Errorf("load project: %w", err)
	}
	models, err := uc.store.GetAuthoringModels(ctx, projectID)
	if err != nil {
		return domain.StoredStory{}, fmt.Errorf("load authoring models: %w", err)
	}
	current, exists, err := uc.current(ctx, projectID)
	if err != nil {
		return domain.StoredStory{}, err
	}
	prompt, err := uc.prompts.GetActive(ctx, domain.RoleStoryAngles)
	if err != nil {
		return domain.StoredStory{}, fmt.Errorf("load story angles prompt: %w", err)
	}
	system := domain.RenderPromptTemplate(prompt.TemplateText, map[string]string{
		"brief_language": briefLanguageName(briefLanguage(project.ContentLanguage)),
		"brief":          in.brief.Section(),
		"research":       researchText(in.facts, in.skipped),
		"current_angle":  current.Story.AngleSection(),
		"redo_note":      noteText(note),
	})
	result, err := uc.provider.Chat(ctx, ChatRequest{
		System:      system,
		User:        userTurnNudge,
		MaxTokens:   uc.maxOutputTokens,
		Temperature: 0.7,
		Model:       models.ModelFor("story_frame"),
		OnProgress:  ProgressFrom(ctx),
		ProjectID:   projectID,
		Role:        string(domain.RoleStoryAngles),
		Step:        "story",
		ExpectJSON:  true,
	})
	if err != nil {
		return domain.StoredStory{}, err
	}
	options, err := domain.ParseStoryAnglesReply(string(result.JSON), knownStoredFact(in.facts))
	if err != nil {
		return domain.StoredStory{}, err
	}
	if err := stopForPreview(ctx, anglesPreview{AngleOptions: options}); err != nil {
		return domain.StoredStory{}, err
	}
	if !exists {
		current.BriefHash = in.brief.Hash()
		current.ResearchHash = domain.ResearchHash(in.facts)
	}
	current.AngleOptions = options
	current.UpdatedAt = uc.now()
	if err := uc.store.SaveProjectStory(ctx, current); err != nil {
		return domain.StoredStory{}, err
	}
	return current, nil
}

// AngleChoice is the Creator's choice of angle: either Option, the id of one
// of the proposed options, or a hand edit of the angle fields where a nil
// field is left alone and an empty one is cleared.
type AngleChoice struct {
	Option      string
	Angle       *string
	Hook        *string
	ThroughLine *string
	Promise     *string
	Turn        *string
}

func (c AngleChoice) hasFields() bool {
	return c.Angle != nil || c.Hook != nil || c.ThroughLine != nil || c.Promise != nil || c.Turn != nil
}

// ChooseAngle stores the angle the story is told from: a proposed option
// copied whole, or the Creator's hand edit of the fields sent. The fields that
// change become the Creator's (the opening situation and the turn go with the
// angle) and a field cleared goes back to empty. Like any edit of the story, a
// change of its content sends an approved story back to waiting for approval;
// the arc is kept. Choosing before any story exists creates one.
func (uc *StoryDeskUseCase) ChooseAngle(ctx context.Context, projectID string, choice AngleChoice) (domain.StoredStory, error) {
	option := strings.TrimSpace(choice.Option)
	switch {
	case option != "" && choice.hasFields():
		return domain.StoredStory{}, fmt.Errorf("%w: chọn một phương án hoặc tự viết góc, không cả hai", domain.ErrInvalidUnitEdit)
	case option == "" && !choice.hasFields():
		return domain.StoredStory{}, fmt.Errorf("%w: không có ô góc kể nào để lưu", domain.ErrInvalidUnitEdit)
	}
	if err := checkAuthoringUnlocked(ctx, uc.locks, projectID); err != nil {
		return domain.StoredStory{}, err
	}
	stored, exists, err := uc.current(ctx, projectID)
	if err != nil {
		return domain.StoredStory{}, err
	}
	next := stored.Story
	if option != "" {
		picked, ok := domain.FindAngleOption(stored.AngleOptions, option)
		if !ok {
			return domain.StoredStory{}, fmt.Errorf("%w: %s", ErrAngleOptionNotFound, option)
		}
		next = next.WithOption(picked)
	} else {
		for _, f := range []struct {
			value *string
			dst   *string
		}{
			{choice.Angle, &next.Angle}, {choice.Hook, &next.AngleHook}, {choice.Turn, &next.AngleTurn},
			{choice.Promise, &next.Promise}, {choice.ThroughLine, &next.ThroughLine},
		} {
			if f.value == nil {
				continue
			}
			v := strings.TrimSpace(domain.SanitizeIdeaText(*f.value))
			if len([]rune(v)) > domain.MaxAngleFieldRunes {
				return domain.StoredStory{}, fmt.Errorf("%w: mỗi ô góc kể tối đa %d ký tự", domain.ErrInvalidUnitEdit, domain.MaxAngleFieldRunes)
			}
			*f.dst = v
		}
	}
	next = next.Normalized()
	before := stored.Story.Normalized()
	if !exists {
		facts, err := uc.keptResearchFacts(ctx, projectID)
		if err != nil {
			return domain.StoredStory{}, err
		}
		if err := uc.stampInputs(ctx, &stored, facts); err != nil {
			return domain.StoredStory{}, err
		}
	}
	if next.Angle != before.Angle || next.AngleHook != before.AngleHook || next.AngleTurn != before.AngleTurn {
		stored.CreatorFields = markCreatorField(stored.CreatorFields, domain.StoryFieldAngle, next.Angle != "" || next.AngleHook != "" || next.AngleTurn != "")
	}
	if next.Promise != before.Promise {
		stored.CreatorFields = markCreatorField(stored.CreatorFields, domain.StoryFieldPromise, next.Promise != "")
	}
	if next.ThroughLine != before.ThroughLine {
		stored.CreatorFields = markCreatorField(stored.CreatorFields, domain.StoryFieldThroughLine, next.ThroughLine != "")
	}
	stored.Story = next
	if next.Hash() != before.Hash() || !exists {
		stored.Status = domain.StoryPending
	}
	stored.UpdatedAt = uc.now()
	if err := uc.store.SaveProjectStory(ctx, stored); err != nil {
		return domain.StoredStory{}, err
	}
	return stored, nil
}
