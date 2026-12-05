package application

import (
	"context"
	"errors"
	"testing"
	"time"

	"authoring/internal/domain"
)

func lockedScript(t *testing.T, version int, lines ...domain.ScriptLine) domain.ScriptVersion {
	t.Helper()
	part, err := domain.NewVersionPart(domain.PartScript+"b1", domain.ScriptBeat{Lines: lines, NextSeq: len(lines) + 1})
	if err != nil {
		t.Fatal(err)
	}
	return domain.ScriptVersion{ProjectID: "p1", Version: version, Parts: []domain.VersionPart{part}}
}

type ensureFixture struct {
	uc       *VoiceEnsureUseCase
	voices   *memVoices
	dispatch *countingDispatcher
}

func newEnsureFixture(t *testing.T, versions ...domain.ScriptVersion) ensureFixture {
	t.Helper()
	f := ensureFixture{voices: &memVoices{rows: map[string]domain.VoiceLine{}}, dispatch: &countingDispatcher{}}
	project := &briefProject{project: domain.Project{VoiceID: "vi-VN-HoaiMyNeural", ContentLanguage: "vi"}}
	f.uc = NewVoiceEnsureUseCase(&memVersions{all: versions}, project, f.voices, f.dispatch)
	return f
}

func TestEnsureReadsOnlyLinesWithoutCurrentFile(t *testing.T) {
	v := lockedScript(t, 2, domain.ScriptLine{ID: "b1.1", Text: "Câu một."}, domain.ScriptLine{ID: "b1.2", Text: "Câu hai.", Spoken: "Câu hai đọc."})
	f := newEnsureFixture(t, v)
	f.voices.rows["b1.1"] = domain.VoiceLine{LineID: "b1.1", TextSHA: domain.LineTextSHA("Câu một."), VoiceID: "vi-VN-HoaiMyNeural",
		Status: domain.VoiceLineReady, AudioPath: "/shared/p1/audio/b1-1_abc.wav", DurationSeconds: 2.5}

	out, err := f.uc.Ensure(context.Background(), "p1", VoiceEnsureRequest{ScriptVersion: 2, LineIDs: []string{"b1.1", "b1.2"}, Force: false})
	if err != nil {
		t.Fatal(err)
	}
	if out.VoiceID != "vi-VN-HoaiMyNeural" || len(out.Lines) != 2 {
		t.Fatalf("unexpected result %+v", out)
	}
	if got := out.Lines[0]; got.State != "ready" || got.AudioPath != "/shared/p1/audio/b1-1_abc.wav" || got.DurationSeconds != 2.5 {
		t.Errorf("a line read from its current wording should be reported ready with its file, got %+v", got)
	}
	if out.Lines[1].State != "pending" {
		t.Errorf("a line with no file should be asked for, got %+v", out.Lines[1])
	}
	if f.voices.rows["b1.2"].Text != "Câu hai đọc." {
		t.Errorf("the spoken wording of the locked version should be read, got %q", f.voices.rows["b1.2"].Text)
	}
	if f.dispatch.calls != 1 {
		t.Errorf("the orchestrator should be asked once, got %d", f.dispatch.calls)
	}
}

func TestEnsureRereadsLineReadFromOtherWordingOrVoice(t *testing.T) {
	v := lockedScript(t, 1, domain.ScriptLine{ID: "b1.1", Text: "Câu mới."}, domain.ScriptLine{ID: "b1.2", Text: "Câu hai."})
	f := newEnsureFixture(t, v)
	f.voices.rows["b1.1"] = domain.VoiceLine{LineID: "b1.1", TextSHA: domain.LineTextSHA("Câu cũ."), VoiceID: "vi-VN-HoaiMyNeural", Status: domain.VoiceLineReady}
	f.voices.rows["b1.2"] = domain.VoiceLine{LineID: "b1.2", TextSHA: domain.LineTextSHA("Câu hai."), VoiceID: "other-voice", Status: domain.VoiceLineReady}

	out, err := f.uc.Ensure(context.Background(), "p1", VoiceEnsureRequest{ScriptVersion: 1, LineIDs: []string{"b1.1", "b1.2"}, Force: false})
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range out.Lines {
		if l.State != "pending" {
			t.Errorf("%s read from other wording or voice should be asked again, got %s", l.LineID, l.State)
		}
	}
}

func TestEnsureKeepsRecentRunningAndForceRereadsAll(t *testing.T) {
	v := lockedScript(t, 1, domain.ScriptLine{ID: "b1.1", Text: "Câu một."})
	f := newEnsureFixture(t, v)
	f.voices.rows["b1.1"] = domain.VoiceLine{LineID: "b1.1", TextSHA: domain.LineTextSHA("Câu một."), VoiceID: "vi-VN-HoaiMyNeural",
		Status: domain.VoiceLineRunning, RequestedAt: time.Now()}

	out, err := f.uc.Ensure(context.Background(), "p1", VoiceEnsureRequest{ScriptVersion: 1, LineIDs: []string{"b1.1"}, Force: false})
	if err != nil {
		t.Fatal(err)
	}
	if out.Lines[0].State != "running" || f.dispatch.calls != 0 {
		t.Errorf("a line sent a moment ago should wait for its answer, got %+v and %d dispatches", out.Lines[0], f.dispatch.calls)
	}
	out, err = f.uc.Ensure(context.Background(), "p1", VoiceEnsureRequest{ScriptVersion: 1, LineIDs: []string{"b1.1"}, Force: true})
	if err != nil {
		t.Fatal(err)
	}
	if out.Lines[0].State != "pending" || f.dispatch.calls != 1 {
		t.Errorf("force should ask every line again, got %+v and %d dispatches", out.Lines[0], f.dispatch.calls)
	}
}

func TestEnsureRefusesUnknownVersionAndLine(t *testing.T) {
	f := newEnsureFixture(t, lockedScript(t, 1, domain.ScriptLine{ID: "b1.1", Text: "Câu một."}))
	if _, err := f.uc.Ensure(context.Background(), "p1", VoiceEnsureRequest{ScriptVersion: 3, LineIDs: []string{"b1.1"}, Force: false}); !errors.Is(err, domain.ErrNoLockedVersion) {
		t.Errorf("an unknown version should be ErrNoLockedVersion, got %v", err)
	}
	if _, err := f.uc.Ensure(context.Background(), "p1", VoiceEnsureRequest{ScriptVersion: 1, LineIDs: []string{"b9.9"}, Force: false}); !errors.Is(err, domain.ErrInvalidUnitEdit) {
		t.Errorf("a line the version does not hold should be ErrInvalidUnitEdit, got %v", err)
	}
}

func TestEnsureMarksLinesFailedWhenDispatchFails(t *testing.T) {
	f := newEnsureFixture(t, lockedScript(t, 1, domain.ScriptLine{ID: "b1.1", Text: "Câu một."}))
	f.dispatch.err = errors.New("orchestrator down")
	if _, err := f.uc.Ensure(context.Background(), "p1", VoiceEnsureRequest{ScriptVersion: 1, LineIDs: []string{"b1.1"}, Force: false}); err == nil {
		t.Fatal("a failed dispatch should be reported")
	}
	if f.voices.rows["b1.1"].Status != domain.VoiceLineFailed {
		t.Errorf("the line should be marked failed, got %s", f.voices.rows["b1.1"].Status)
	}
}

func TestEnsureReportOnlyAsksNothing(t *testing.T) {
	v := lockedScript(t, 1, domain.ScriptLine{ID: "b1.1", Text: "Câu một."}, domain.ScriptLine{ID: "b1.2", Text: "Câu hai."})
	f := newEnsureFixture(t, v)
	f.voices.rows["b1.1"] = domain.VoiceLine{LineID: "b1.1", TextSHA: domain.LineTextSHA("Câu một."), VoiceID: "vi-VN-HoaiMyNeural",
		Status: domain.VoiceLineFailed, Error: "tts lỗi"}

	out, err := f.uc.Ensure(context.Background(), "p1", VoiceEnsureRequest{ScriptVersion: 1, LineIDs: []string{"b1.1", "b1.2"}, ReportOnly: true})
	if err != nil {
		t.Fatal(err)
	}
	if out.Lines[0].State != "failed" || out.Lines[0].Error != "tts lỗi" || out.Lines[1].State != VoiceStateNone {
		t.Errorf("report only should tell where each line stands, got %+v", out.Lines)
	}
	if f.dispatch.calls != 0 || f.voices.rows["b1.2"].LineID != "" {
		t.Errorf("report only should ask for nothing, got %d dispatches and rows %+v", f.dispatch.calls, f.voices.rows)
	}
}

func TestEnsureWithoutVoiceIsNotConfigured(t *testing.T) {
	uc := NewVoiceEnsureUseCase(&memVersions{}, &briefProject{}, nil, nil)
	if _, err := uc.Ensure(context.Background(), "p1", VoiceEnsureRequest{ScriptVersion: 1, LineIDs: []string{"b1.1"}, Force: false}); !errors.Is(err, ErrVoiceNotConfigured) {
		t.Errorf("no voice wired should be ErrVoiceNotConfigured, got %v", err)
	}
}
