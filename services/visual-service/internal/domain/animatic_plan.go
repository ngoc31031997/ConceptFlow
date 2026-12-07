package domain

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"math"
	"path"
	"sort"
	"strings"
	"time"
)

// The frame size and rate of an animatic: it is for judging pace, not the final picture.
const (
	AnimaticHeight = 480
	AnimaticFPS    = 30
)

// SharedRoot is where every service mounts the shared file store (ADR-0041).
const SharedRoot = "/shared"

// Build statuses of animatic_builds.
const (
	BuildPending = "pending"
	BuildRunning = "running"
	BuildReady   = "ready"
	BuildFailed  = "failed"
)

// AnimaticBuildTimeout is how long a build may wait for its outcome before the
// screen treats it as failed and lets the Creator build again.
const AnimaticBuildTimeout = 10 * time.Minute

// Voice states of a line, as authoring-service reports them.
const (
	VoiceReady   = "ready"
	VoicePending = "pending"
	VoiceRunning = "running"
)

// VoiceLineState is where the temporary voice of one line stands.
type VoiceLineState struct {
	LineID          string  `json:"line_id"`
	State           string  `json:"state"`
	AudioPath       string  `json:"audio_path"`
	DurationSeconds float64 `json:"duration_seconds"`
	Error           string  `json:"error"`
}

// VoiceReport is the project's voice and the state of every line asked about.
type VoiceReport struct {
	VoiceID string           `json:"voice_id"`
	Lines   []VoiceLineState `json:"lines"`
}

// Ready counts the lines with a voice file.
func (v VoiceReport) Ready() int {
	n := 0
	for _, l := range v.Lines {
		if l.State == VoiceReady {
			n++
		}
	}
	return n
}

// Reading counts the lines waiting for or being read.
func (v VoiceReport) Reading() int {
	n := 0
	for _, l := range v.Lines {
		if l.State == VoicePending || l.State == VoiceRunning {
			n++
		}
	}
	return n
}

// Hash identifies the set of voice files: it changes when a line is read
// again or the voice changes. It is "" unless every line is ready.
func (v VoiceReport) Hash() string {
	if len(v.Lines) == 0 || v.Ready() != len(v.Lines) {
		return ""
	}
	parts := make([]string, 0, len(v.Lines))
	for _, l := range v.Lines {
		parts = append(parts, l.LineID+"|"+l.AudioPath)
	}
	sort.Strings(parts)
	sum := sha256.Sum256([]byte(v.VoiceID + "\n" + strings.Join(parts, "\n")))
	return hex.EncodeToString(sum[:])
}

// AnimaticLineIDs lists the lines the motion-spec's shots read, in viewing
// order, each once.
func AnimaticLineIDs(m MotionSpec) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, s := range m.Shots {
		for _, id := range s.ScriptRefs {
			if !seen[id] {
				seen[id] = true
				out = append(out, id)
			}
		}
	}
	return out
}

// AnimaticPlanOutput is where a build writes and at what size and rate.
type AnimaticPlanOutput struct {
	VideoPath string `json:"video_path"`
	VoicePath string `json:"voice_path"`
	Height    int    `json:"height"`
	FPS       int    `json:"fps"`
}

// AnimaticPlanTransition is how a shot passes into the next.
type AnimaticPlanTransition struct {
	Type            string  `json:"type"`
	DurationSeconds float64 `json:"duration_seconds"`
}

// AnimaticPlanShot holds one frame from StartSeconds for DurationSeconds.
type AnimaticPlanShot struct {
	ShotID          string                  `json:"shot_id"`
	FramePath       string                  `json:"frame_path"`
	StartSeconds    float64                 `json:"start_seconds"`
	DurationSeconds float64                 `json:"duration_seconds"`
	TransitionOut   *AnimaticPlanTransition `json:"transition_out"`
}

// AnimaticPlanLine starts a line's voice file StartSeconds into the animatic.
// ShotID and DurationSeconds are for the checks and the AI; video-assembly
// reads the rest.
type AnimaticPlanLine struct {
	LineID          string  `json:"line_id"`
	ShotID          string  `json:"shot_id"`
	AudioPath       string  `json:"audio_path"`
	StartSeconds    float64 `json:"start_seconds"`
	DurationSeconds float64 `json:"duration_seconds"`
}

// EndSeconds is when the line has been read.
func (l AnimaticPlanLine) EndSeconds() float64 { return l.StartSeconds + l.DurationSeconds }

// AnimaticPlan is what video-assembly builds, exactly. See ADR-0061.
type AnimaticPlan struct {
	Output AnimaticPlanOutput `json:"output"`
	Shots  []AnimaticPlanShot `json:"shots"`
	Lines  []AnimaticPlanLine `json:"lines"`
	Labels bool               `json:"labels"`
}

// TotalSeconds is the animatic's length: the sum of the shots.
func (p AnimaticPlan) TotalSeconds() float64 {
	if len(p.Shots) == 0 {
		return 0
	}
	last := p.Shots[len(p.Shots)-1]
	return last.StartSeconds + last.DurationSeconds
}

// Spans is when each shot is on screen.
func (p AnimaticPlan) Spans() []AnimaticShotSpan {
	out := make([]AnimaticShotSpan, 0, len(p.Shots))
	for _, s := range p.Shots {
		out = append(out, AnimaticShotSpan{ShotID: s.ShotID, StartSeconds: s.StartSeconds, EndSeconds: round3(s.StartSeconds + s.DurationSeconds)})
	}
	return out
}

func round3(v float64) float64 { return math.Round(v*1000) / 1000 }

// SharedPath is the absolute path of a file kept under the project's shared
// folder; an absolute path is returned as it is.
func SharedPath(projectID, p string) string {
	if strings.HasPrefix(p, "/") {
		return p
	}
	return path.Join(SharedRoot, projectID, p)
}

// ProjectRelativePath is p relative to the project's shared folder, as the
// documents keep paths; a path outside it is returned as it is.
func ProjectRelativePath(projectID, p string) string {
	return strings.TrimPrefix(p, path.Join(SharedRoot, projectID)+"/")
}

// AnimaticVideoFile and AnimaticVoiceFile are the files of build n, relative to
// the project's shared folder.
func AnimaticVideoFile(n int) string { return fmt.Sprintf("animatic/animatic-v%d.mp4", n) }

// AnimaticVoiceFile is the temporary voice-over of build n.
func AnimaticVoiceFile(n int) string { return fmt.Sprintf("animatic/voiceover-temp-v%d.wav", n) }

// BuildAnimaticPlan lays the motion-spec's shots end to end and places each
// line's voice: a line with a narration sync mark starts at the shot's start
// plus the mark; any other line starts when the line before it has been read,
// and never before its shot starts. A line is placed at the first shot that
// reads it. A shot with no frame is a *FramesMissingError, a line with no
// ready voice a *VoiceNotReadyError; a line that would start after the
// animatic ends is ErrInvalidEdit.
func BuildAnimaticPlan(projectID string, buildNo int, m MotionSpec, voice VoiceReport) (AnimaticPlan, error) {
	plan := AnimaticPlan{
		Output: AnimaticPlanOutput{VideoPath: SharedPath(projectID, AnimaticVideoFile(buildNo)),
			VoicePath: SharedPath(projectID, AnimaticVoiceFile(buildNo)), Height: AnimaticHeight, FPS: AnimaticFPS},
		Shots: []AnimaticPlanShot{}, Lines: []AnimaticPlanLine{}, Labels: true,
	}
	var noFrame []string
	start := 0.0
	for _, s := range m.Shots {
		if strings.TrimSpace(s.FramePath) == "" {
			noFrame = append(noFrame, s.ShotID)
		}
		var t *AnimaticPlanTransition
		if s.TransitionOut != nil {
			t = &AnimaticPlanTransition{Type: s.TransitionOut.Type, DurationSeconds: s.TransitionOut.DurationSeconds}
		}
		plan.Shots = append(plan.Shots, AnimaticPlanShot{ShotID: s.ShotID, FramePath: SharedPath(projectID, s.FramePath),
			StartSeconds: round3(start), DurationSeconds: s.DurationSeconds, TransitionOut: t})
		start += s.DurationSeconds
	}
	if len(noFrame) > 0 {
		return AnimaticPlan{}, &FramesMissingError{Shots: noFrame}
	}
	byLine := map[string]VoiceLineState{}
	for _, l := range voice.Lines {
		byLine[l.LineID] = l
	}
	var notReady []string
	for _, id := range AnimaticLineIDs(m) {
		if l, ok := byLine[id]; !ok || l.State != VoiceReady {
			notReady = append(notReady, id)
		}
	}
	if len(notReady) > 0 {
		return AnimaticPlan{}, &VoiceNotReadyError{Lines: notReady}
	}
	total := plan.TotalSeconds()
	shots := make([]NarrationShot, 0, len(m.Shots))
	for i, s := range m.Shots {
		shots = append(shots, NarrationShot{ShotID: s.ShotID, StartSeconds: plan.Shots[i].StartSeconds, ScriptRefs: s.ScriptRefs, NarrationSync: s.NarrationSync})
	}
	for _, p := range PlaceNarration(shots, voice) {
		if p.StartSeconds >= total {
			return AnimaticPlan{}, fmt.Errorf("%w: câu %s bắt đầu ở %s s, sau khi animatic hết (%s s)", ErrInvalidEdit, p.LineID, viSeconds(p.StartSeconds), viSeconds(total))
		}
		plan.Lines = append(plan.Lines, AnimaticPlanLine{LineID: p.LineID, ShotID: p.ShotID, AudioPath: SharedPath(projectID, p.AudioPath),
			StartSeconds: p.StartSeconds, DurationSeconds: p.DurationSeconds})
	}
	return plan, nil
}

// NarrationShot is one shot as line placement reads it: where it starts on the
// timeline, the lines it reads and its narration sync marks.
type NarrationShot struct {
	ShotID        string
	StartSeconds  float64
	ScriptRefs    []string
	NarrationSync []SyncMark
}

// PlacedLine is one line's voice file placed on a timeline. AudioPath is as
// the voice report gives it.
type PlacedLine struct {
	LineID          string
	ShotID          string
	AudioPath       string
	StartSeconds    float64
	DurationSeconds float64
}

// EndSeconds is when the line has been read.
func (l PlacedLine) EndSeconds() float64 { return l.StartSeconds + l.DurationSeconds }

// PlaceNarration places every line the shots read, in shot order, each once
// at the first shot that reads it: a line with a narration sync mark starts at
// the shot's start plus the mark; any other line starts when the line before
// it has been read, and never before its shot starts. Line lengths come from
// the voice report; a line it does not hold is placed with no length. The
// animatic (step 14) and the edit (step 18) both place lines with it, so their
// narration lines up exactly.
func PlaceNarration(shots []NarrationShot, voice VoiceReport) []PlacedLine {
	byLine := map[string]VoiceLineState{}
	for _, l := range voice.Lines {
		byLine[l.LineID] = l
	}
	out := []PlacedLine{}
	placed := map[string]bool{}
	prevEnd := 0.0
	for _, s := range shots {
		marks := map[string]float64{}
		for _, mk := range s.NarrationSync {
			marks[mk.ScriptRef] = mk.SyncPointSeconds
		}
		for _, id := range s.ScriptRefs {
			if placed[id] {
				continue
			}
			placed[id] = true
			at := math.Max(s.StartSeconds, prevEnd)
			if mark, ok := marks[id]; ok {
				at = s.StartSeconds + mark
			}
			v := byLine[id]
			line := PlacedLine{LineID: id, ShotID: s.ShotID, AudioPath: v.AudioPath, StartSeconds: round3(at), DurationSeconds: v.DurationSeconds}
			out = append(out, line)
			prevEnd = line.EndSeconds()
		}
	}
	return out
}

// AnimaticBuildRefs are the inputs a build was made from.
type AnimaticBuildRefs struct {
	MotionSpec int    `json:"motion_spec"`
	Storyboard int    `json:"storyboard"`
	Script     int    `json:"script"`
	VoiceHash  string `json:"voice_hash"`
	VoiceID    string `json:"voice_id"`
}

// AnimaticBuild is one row of animatic_builds.
type AnimaticBuild struct {
	BuildNo           int               `json:"build_no"`
	Status            string            `json:"status"`
	Plan              AnimaticPlan      `json:"plan"`
	InputRefs         AnimaticBuildRefs `json:"input_refs"`
	AnimaticPath      string            `json:"animatic_path"`
	VoiceoverTempPath string            `json:"voiceover_temp_path"`
	DurationSeconds   float64           `json:"duration_seconds"`
	Error             string            `json:"error"`
	RequestedAt       time.Time         `json:"requested_at"`
	FinishedAt        *time.Time        `json:"finished_at"`
}

// TimedOut reports whether an unfinished build waited longer than AnimaticBuildTimeout.
func (b AnimaticBuild) TimedOut(now time.Time) bool {
	return (b.Status == BuildPending || b.Status == BuildRunning) && now.Sub(b.RequestedAt) > AnimaticBuildTimeout
}

// Running reports whether the build still waits for its outcome.
func (b AnimaticBuild) Running(now time.Time) bool {
	return (b.Status == BuildPending || b.Status == BuildRunning) && !b.TimedOut(now)
}

// AnimaticBuildResult is the outcome video-assembly reported for a build.
type AnimaticBuildResult struct {
	Status            string  `json:"status"`
	AnimaticPath      string  `json:"animatic_path"`
	VoiceoverTempPath string  `json:"voiceover_temp_path"`
	DurationSeconds   float64 `json:"duration_seconds"`
	Error             string  `json:"error"`
}

// Validate checks a result is ready with both files and a length, or failed.
func (r AnimaticBuildResult) Validate() error {
	switch r.Status {
	case BuildReady:
		if strings.TrimSpace(r.AnimaticPath) == "" || strings.TrimSpace(r.VoiceoverTempPath) == "" || r.DurationSeconds <= 0 {
			return shapeError("bản dựng xong cần animatic_path, voiceover_temp_path và duration_seconds")
		}
	case BuildFailed:
	default:
		return shapeError("status %q phải là ready hoặc failed", r.Status)
	}
	return nil
}
