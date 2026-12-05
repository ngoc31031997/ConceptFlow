package application

import (
	"context"
	"fmt"
	"strings"
	"time"

	"authoring/internal/domain"
)

// VoiceStateNone is the state of a line with no reading of its wording and voice.
const VoiceStateNone = "none"

// VoiceEnsureLine is where the reading of one line of a locked script stands.
// State is VoiceStateNone or one of the domain.VoiceLineStatus values.
type VoiceEnsureLine struct {
	LineID          string  `json:"line_id"`
	State           string  `json:"state"`
	AudioPath       string  `json:"audio_path"`
	DurationSeconds float64 `json:"duration_seconds"`
	Error           string  `json:"error"`
}

// VoiceEnsureResult is the project's voice and the reading of every line asked for.
type VoiceEnsureResult struct {
	VoiceID string            `json:"voice_id"`
	Lines   []VoiceEnsureLine `json:"lines"`
}

// VoiceEnsureUseCase gets the lines of a locked script read with the project's
// voice, for the steps after the script that need a voice-over (the animatic).
// It reuses the reading of the script step and asks the orchestrator to read
// only the lines without a current file.
type VoiceEnsureUseCase struct {
	versions   ScriptVersionPort
	projects   ProjectReaderPort
	voices     VoiceLinePort
	dispatcher VoiceDispatcherPort
	now        func() time.Time
}

// NewVoiceEnsureUseCase wires the use case; voices or dispatcher nil turns it
// off with ErrVoiceNotConfigured.
func NewVoiceEnsureUseCase(versions ScriptVersionPort, projects ProjectReaderPort, voices VoiceLinePort, dispatcher VoiceDispatcherPort) *VoiceEnsureUseCase {
	return &VoiceEnsureUseCase{versions: versions, projects: projects, voices: voices, dispatcher: dispatcher, now: time.Now}
}

// VoiceEnsureRequest names the lines of a locked script version to get read.
// Force asks every line again; ReportOnly asks nothing and only reports.
type VoiceEnsureRequest struct {
	ScriptVersion int
	LineIDs       []string
	Force         bool
	ReportOnly    bool
}

// Ensure reports the reading of each line of the locked script version and,
// unless ReportOnly, asks for the lines whose file is missing, was read from
// other wording or another voice, failed, or, with Force, every line. The
// wording comes from that version; a line with no reading of it is reported
// "none". An unknown version is domain.ErrNoLockedVersion; a line id the
// version does not hold is domain.ErrInvalidUnitEdit.
func (uc *VoiceEnsureUseCase) Ensure(ctx context.Context, projectID string, req VoiceEnsureRequest) (VoiceEnsureResult, error) {
	if uc.voices == nil || uc.dispatcher == nil {
		return VoiceEnsureResult{}, ErrVoiceNotConfigured
	}
	scriptVersion, lineIDs := req.ScriptVersion, req.LineIDs
	if len(lineIDs) == 0 {
		return VoiceEnsureResult{}, fmt.Errorf("%w: chưa nêu câu nào", domain.ErrInvalidUnitEdit)
	}
	text, err := uc.versionLines(ctx, projectID, scriptVersion)
	if err != nil {
		return VoiceEnsureResult{}, err
	}
	project, err := uc.projects.Get(ctx, projectID)
	if err != nil {
		return VoiceEnsureResult{}, fmt.Errorf("load project: %w", err)
	}
	voiceID, lang := project.VoiceID, string(project.ContentLanguage)
	rows, err := uc.voices.ListVoiceLines(ctx, projectID)
	if err != nil {
		return VoiceEnsureResult{}, err
	}
	byLine := make(map[string]domain.VoiceLine, len(rows))
	for _, r := range rows {
		byLine[r.LineID] = r
	}
	out := VoiceEnsureResult{VoiceID: voiceID, Lines: make([]VoiceEnsureLine, 0, len(lineIDs))}
	var asked []string
	for _, id := range lineIDs {
		t, ok := text[id]
		if !ok {
			return VoiceEnsureResult{}, fmt.Errorf("%w: kịch bản v%d không có câu %s", domain.ErrInvalidUnitEdit, scriptVersion, id)
		}
		row, has := byLine[id]
		current := has && audioIsCurrent(row, t, voiceID)
		if req.ReportOnly {
			state := VoiceEnsureLine{LineID: id, State: VoiceStateNone}
			if current {
				state = lineState(row)
			}
			out.Lines = append(out.Lines, state)
			continue
		}
		if !req.Force && current && uc.stillGood(row) {
			out.Lines = append(out.Lines, lineState(row))
			continue
		}
		line := domain.VoiceLine{ProjectID: projectID, LineID: id, Text: strings.TrimSpace(t), TextSHA: domain.LineTextSHA(t),
			VoiceID: voiceID, Language: lang, Status: domain.VoiceLinePending}
		if err := uc.voices.RequestVoiceLine(ctx, line); err != nil {
			return VoiceEnsureResult{}, err
		}
		asked = append(asked, id)
		out.Lines = append(out.Lines, VoiceEnsureLine{LineID: id, State: string(domain.VoiceLinePending)})
	}
	if len(asked) == 0 {
		return out, nil
	}
	if err := uc.dispatcher.DispatchDraftVoice(ctx, projectID); err != nil {
		reason := "không gửi được lệnh đọc giọng: " + err.Error()
		if markErr := uc.voices.FailVoiceLines(ctx, projectID, asked, reason); markErr != nil {
			return VoiceEnsureResult{}, fmt.Errorf("gửi lệnh đọc giọng: %w (và không ghi được lỗi vào các câu: %v)", err, markErr)
		}
		return VoiceEnsureResult{}, fmt.Errorf("gửi lệnh đọc giọng: %w", err)
	}
	return out, nil
}

// stillGood reports whether a reading of the current wording needs no new
// request: it is ready, waiting, or sent recently enough to still be answered.
func (uc *VoiceEnsureUseCase) stillGood(row domain.VoiceLine) bool {
	switch row.Status {
	case domain.VoiceLineReady, domain.VoiceLinePending:
		return true
	case domain.VoiceLineRunning:
		return uc.now().Sub(row.RequestedAt) < voiceRetryAfter
	}
	return false
}

// versionLines reads the spoken wording of every line of one locked version.
func (uc *VoiceEnsureUseCase) versionLines(ctx context.Context, projectID string, version int) (map[string]string, error) {
	versions, err := uc.versions.ListScriptVersions(ctx, projectID)
	if err != nil {
		return nil, err
	}
	for _, v := range versions {
		if v.Version == version {
			return v.SpokenLines()
		}
	}
	return nil, fmt.Errorf("%w: không có bản kịch bản chốt v%d", domain.ErrNoLockedVersion, version)
}

func lineState(row domain.VoiceLine) VoiceEnsureLine {
	out := VoiceEnsureLine{LineID: row.LineID, State: string(row.Status)}
	switch row.Status {
	case domain.VoiceLineReady:
		out.AudioPath, out.DurationSeconds = row.AudioPath, row.DurationSeconds
	case domain.VoiceLineFailed:
		out.Error = row.Error
	}
	return out
}
