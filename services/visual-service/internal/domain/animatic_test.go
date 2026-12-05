package domain

import (
	"errors"
	"strings"
	"testing"
)

func animaticMotion() MotionSpec {
	return MotionSpec{Version: 2, Timing: MotionTiming{TotalPlannedSeconds: 8}, Shots: []MotionShot{
		{ShotID: "SH-001", FramePath: "storyboard/v3/SH-001.png", ScriptRefs: []string{"b1.1", "b1.2"}, DurationSeconds: 5,
			NarrationSync: []SyncMark{{ScriptRef: "b1.2", SyncPointSeconds: 3}},
			TransitionOut: &ShotTransition{Type: "fade", TargetShotID: "SH-002", DurationSeconds: 1}},
		{ShotID: "SH-002", FramePath: "storyboard/v3/SH-002.png", ScriptRefs: []string{"b1.2", "b2.1"}, DurationSeconds: 3},
	}}
}

func readyVoice(durations map[string]float64) VoiceReport {
	v := VoiceReport{VoiceID: "vi-VN-HoaiMyNeural"}
	for _, id := range []string{"b1.1", "b1.2", "b2.1"} {
		if d, ok := durations[id]; ok {
			v.Lines = append(v.Lines, VoiceLineState{LineID: id, State: VoiceReady, AudioPath: "/shared/p1/audio/" + id + ".wav", DurationSeconds: d})
		}
	}
	return v
}

func TestBuildAnimaticPlanLaysShotsEndToEndAndPlacesTheLines(t *testing.T) {
	plan, err := BuildAnimaticPlan("p1", 4, animaticMotion(), readyVoice(map[string]float64{"b1.1": 2, "b1.2": 1.5, "b2.1": 2}))
	if err != nil {
		t.Fatal(err)
	}
	if plan.Output.VideoPath != "/shared/p1/animatic/animatic-v4.mp4" || plan.Output.VoicePath != "/shared/p1/animatic/voiceover-temp-v4.wav" {
		t.Errorf("output paths = %+v", plan.Output)
	}
	if plan.Shots[1].StartSeconds != 5 || plan.Shots[0].FramePath != "/shared/p1/storyboard/v3/SH-001.png" || plan.TotalSeconds() != 8 {
		t.Errorf("shots = %+v", plan.Shots)
	}
	if plan.Shots[0].TransitionOut == nil || plan.Shots[0].TransitionOut.Type != "fade" || plan.Shots[1].TransitionOut != nil {
		t.Errorf("transitions = %+v %+v", plan.Shots[0].TransitionOut, plan.Shots[1].TransitionOut)
	}
	want := []AnimaticPlanLine{
		{LineID: "b1.1", ShotID: "SH-001", StartSeconds: 0, DurationSeconds: 2},
		{LineID: "b1.2", ShotID: "SH-001", StartSeconds: 3, DurationSeconds: 1.5},
		{LineID: "b2.1", ShotID: "SH-002", StartSeconds: 5, DurationSeconds: 2},
	}
	if len(plan.Lines) != len(want) {
		t.Fatalf("lines = %+v", plan.Lines)
	}
	for i, w := range want {
		got := plan.Lines[i]
		if got.LineID != w.LineID || got.ShotID != w.ShotID || got.StartSeconds != w.StartSeconds || got.DurationSeconds != w.DurationSeconds {
			t.Errorf("line %d = %+v, want %+v (a line read by two shots is placed at the first)", i, got, w)
		}
	}
}

func TestAnUnsyncedLineFollowsTheLineBeforeIt(t *testing.T) {
	m := animaticMotion()
	m.Shots[0].NarrationSync = nil
	plan, err := BuildAnimaticPlan("p1", 1, m, readyVoice(map[string]float64{"b1.1": 2, "b1.2": 4, "b2.1": 1}))
	if err != nil {
		t.Fatal(err)
	}
	if plan.Lines[1].StartSeconds != 2 || plan.Lines[2].StartSeconds != 6 {
		t.Errorf("b1.2 should follow b1.1 and b2.1 should wait for b1.2, got %+v", plan.Lines)
	}
}

func TestBuildAnimaticPlanRefusesMissingFramesVoiceAndOverflow(t *testing.T) {
	m := animaticMotion()
	m.Shots[1].FramePath = ""
	_, err := BuildAnimaticPlan("p1", 1, m, readyVoice(map[string]float64{"b1.1": 1, "b1.2": 1, "b2.1": 1}))
	var frames *FramesMissingError
	if !errors.As(err, &frames) || frames.Shots[0] != "SH-002" || !errors.Is(err, ErrFramesMissing) {
		t.Errorf("a shot with no frame should be FramesMissingError, got %v", err)
	}

	_, err = BuildAnimaticPlan("p1", 1, animaticMotion(), readyVoice(map[string]float64{"b1.1": 1}))
	var voice *VoiceNotReadyError
	if !errors.As(err, &voice) || strings.Join(voice.Lines, ",") != "b1.2,b2.1" || !errors.Is(err, ErrVoiceNotReady) {
		t.Errorf("lines with no voice should be VoiceNotReadyError, got %v", err)
	}

	m = animaticMotion()
	m.Shots[0].NarrationSync = nil
	_, err = BuildAnimaticPlan("p1", 1, m, readyVoice(map[string]float64{"b1.1": 5, "b1.2": 4, "b2.1": 1}))
	if !errors.Is(err, ErrInvalidEdit) || !strings.Contains(err.Error(), "b2.1") {
		t.Errorf("a line starting after the end should be refused, got %v", err)
	}
}

func TestVoiceHashChangesWithAReadingAndNeedsEveryLine(t *testing.T) {
	a := readyVoice(map[string]float64{"b1.1": 1, "b1.2": 1})
	b := readyVoice(map[string]float64{"b1.1": 1, "b1.2": 1})
	if a.Hash() == "" || a.Hash() != b.Hash() {
		t.Fatal("the same files should give the same hash")
	}
	b.Lines[1].AudioPath = "/shared/p1/audio/b1.2-new.wav"
	if a.Hash() == b.Hash() {
		t.Error("a line read again should change the hash")
	}
	b.Lines[1].State = VoicePending
	if b.Hash() != "" || b.Ready() != 1 || b.Reading() != 1 {
		t.Errorf("a voice-over with a line not ready has no hash, got %q", b.Hash())
	}
}

func approve() *string { s := AnimaticApprove; return &s }
func revise() *string  { s := AnimaticRevise; return &s }

func codes(checks []AnimaticCheck) string {
	out := []string{}
	for _, c := range checks {
		out = append(out, c.Code)
	}
	return strings.Join(out, ",")
}

func TestAnimaticChecks(t *testing.T) {
	motion := animaticMotion()
	pinned := AnimaticSourceVersions{MotionSpec: 2, Storyboard: 3, Script: 4, VisualConcept: 1}
	plan, _ := BuildAnimaticPlan("p1", 1, motion, readyVoice(map[string]float64{"b1.1": 3.5, "b1.2": 1, "b2.1": 1}))
	build := &AnimaticBuild{BuildNo: 1, Plan: plan, InputRefs: AnimaticBuildRefs{MotionSpec: 2, VoiceHash: "h1"}}
	doc := NewAnimaticReview("p1", 1)
	doc.Animatic = &AnimaticInfo{BuildNo: 1, DurationSeconds: 8, TargetDurationSeconds: 8}
	in := AnimaticCheckInput{Doc: doc, Pinned: pinned, Latest: pinned, Motion: motion, Build: build, VoiceHash: "h1"}

	if got := codes(AnimaticChecks(in)); got != "AR-DECISION,AR-VOICE-OVERLAP" {
		t.Errorf("no decision and b1.2 starting at 3 s while b1.1 runs to 3,5 s: got %s", got)
	}

	in.Doc.Decision = approve()
	in.Doc.Issues = []AnimaticIssue{
		{IssueID: "ANI-001", Severity: IssueMajor, ShotIDs: []string{"SH-002"}, Status: IssueOpen},
		{IssueID: "ANI-002", Severity: IssueMinor, ShotIDs: []string{"SH-009"}, Status: IssueResolved},
	}
	in.Latest.MotionSpec = 3
	in.VoiceHash = "h2"
	in.Doc.Animatic.DurationSeconds = 9
	got := codes(AnimaticChecks(in))
	for _, want := range []string{"AR-INPUT-STALE", "AR-STALE", "AR-SHOT-REF", "AR-OPEN-MAJOR", "AR-DURATION"} {
		if !strings.Contains(got, want) {
			t.Errorf("checks %s should include %s", got, want)
		}
	}

	in = AnimaticCheckInput{Doc: NewAnimaticReview("p1", 1), Pinned: pinned, Latest: pinned, Motion: motion}
	in.Doc.Decision = revise()
	if got := codes(AnimaticChecks(in)); got != "AR-NO-ANIMATIC,AR-REVISE-EMPTY" {
		t.Errorf("no animatic and revise with no open issue: got %s", got)
	}
}

func TestVoiceOverrunWarnsWhenAShotsLastLineRunsPastIt(t *testing.T) {
	plan, err := BuildAnimaticPlan("p1", 1, animaticMotion(), readyVoice(map[string]float64{"b1.1": 1, "b1.2": 2.5, "b2.1": 1}))
	if err != nil {
		t.Fatal(err)
	}
	checks := voiceChecks(plan)
	if len(checks) != 1 || checks[0].Code != "AR-VOICE-OVERRUN" || checks[0].ShotID != "SH-001" || !strings.Contains(checks[0].Text, "5,5 s") {
		t.Errorf("b1.2 read from 3 s to 5,5 s runs past SH-001 (5 s): got %+v", checks)
	}
}

func TestParseAnimaticReply(t *testing.T) {
	good := `{"summary":"Mạch rõ.","issues":[{"severity":"major","category":"clarity","shot_ids":["SH-002"],"description":"Nhanh quá.","recommended_action":"Giữ lâu hơn.","fix_step":13}]}`
	p, err := ParseAnimaticReply([]byte(good))
	if err != nil || p.Summary != "Mạch rõ." || len(p.Issues) != 1 || *p.Issues[0].FixStep != 13 {
		t.Fatalf("a good reply should read, got %+v %v", p, err)
	}
	if p, err := ParseAnimaticReply([]byte(`{"summary":"Ổn.","issues":[]}`)); err != nil || len(p.Issues) != 0 {
		t.Errorf("no issues is a valid reply, got %v", err)
	}
	for name, raw := range map[string]string{
		"unknown key":   `{"summary":"x","issues":[{"issue_id":"ANI-1","severity":"major","category":"clarity","shot_ids":["SH-1"],"description":"d","recommended_action":"a","fix_step":null}]}`,
		"bad category":  `{"summary":"x","issues":[{"severity":"major","category":"art","shot_ids":["SH-1"],"description":"d","recommended_action":"a","fix_step":null}]}`,
		"no shot":       `{"summary":"x","issues":[{"severity":"minor","category":"pacing","shot_ids":[],"description":"d","recommended_action":"a","fix_step":null}]}`,
		"no action":     `{"summary":"x","issues":[{"severity":"minor","category":"pacing","shot_ids":["SH-1"],"description":"d","recommended_action":" ","fix_step":null}]}`,
		"bad fix step":  `{"summary":"x","issues":[{"severity":"minor","category":"pacing","shot_ids":["SH-1"],"description":"d","recommended_action":"a","fix_step":9}]}`,
		"empty summary": `{"summary":"","issues":[]}`,
		"no issues":     `{"summary":"x"}`,
	} {
		if _, err := ParseAnimaticReply([]byte(raw)); !errors.Is(err, ErrUnreadableReply) {
			t.Errorf("%s should be unreadable, got %v", name, err)
		}
	}
}

func TestCreatorIssueNeedsNoRecommendedAction(t *testing.T) {
	in := AnimaticIssueInput{Severity: IssueMinor, Category: "pacing", ShotIDs: []string{" SH-001 "}, Description: "Chậm."}
	if err := in.Validate(false); err != nil {
		t.Fatal(err)
	}
	is := in.Issue(AnimaticIssueID(7), IssueSourceCreator, IssueOpen)
	if is.IssueID != "ANI-007" || is.ShotIDs[0] != "SH-001" || is.Source != "creator" {
		t.Errorf("issue = %+v", is)
	}
}

func TestTheAnimaticReviewPromptIsShipped(t *testing.T) {
	for _, p := range SystemPrompts() {
		if p.Role == PromptRoleAnimaticReview {
			for _, v := range []string{"{{motion_language}}", "{{pace}}", "{{timing}}", "{{shots}}", "{{lines}}", "{{issues}}", "{{note}}"} {
				if !strings.Contains(p.TemplateText, v) {
					t.Errorf("the prompt misses %s", v)
				}
			}
			if !strings.Contains(p.TemplateText, "```json") {
				t.Error("the prompt should end with the json block")
			}
			return
		}
	}
	t.Fatal("animatic_review is not among the shipped prompts")
}
