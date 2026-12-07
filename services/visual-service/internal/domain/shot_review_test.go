package domain

import (
	"errors"
	"strings"
	"testing"
	"time"
)

var srAt = time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC)

func srShots(ids ...string) []AnimationShot {
	out := []AnimationShot{}
	for _, id := range ids {
		out = append(out, AnimationShot{ShotID: id, RenderPath: "animation/v1/shots/" + id + "_v1.mp4", Version: 1})
	}
	return out
}

func srDraft(ids ...string) (ShotReviewDraft, int) {
	d := ShotReviewDraft{}.Normalized()
	d.Repin(srShots(ids...), srAt)
	return d, 1
}

func reviewCodes(checks []ShotReviewCheck) map[string]ShotReviewCheck {
	out := map[string]ShotReviewCheck{}
	for _, c := range checks {
		out[c.Code] = c
	}
	return out
}

func srChecks(d ShotReviewDraft, ids ...string) map[string]ShotReviewCheck {
	return reviewCodes(ShotReviewChecks(ShotReviewCheckInput{Draft: d, Pinned: ShotReviewSourceVersions{AnimationProduction: 1, AssetProduction: 1, MotionSpec: 2},
		Chain: ShotReviewChain{LatestAnimation: 1, PinnedAssetProduction: 1, LatestAssetProduction: 1, PinnedMotionSpec: 2, LatestMotionSpec: 2}, PinnedShots: ids}))
}

func mustAdd(t *testing.T, d *ShotReviewDraft, seq *int, shot, severity, action string) string {
	t.Helper()
	id, err := d.AddIssue(ShotIssueInput{ShotID: shot, Severity: severity, Issue: "lỗi thấy được", Action: action}, IssueSourceCreator, seq, srAt)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func TestShotReviewInputChecks(t *testing.T) {
	d, _ := srDraft("SH-001")
	base := ShotReviewCheckInput{Draft: d, Pinned: ShotReviewSourceVersions{AnimationProduction: 1}, PinnedShots: []string{"SH-001"},
		Chain: ShotReviewChain{LatestAnimation: 1, PinnedAssetProduction: 1, LatestAssetProduction: 1, PinnedMotionSpec: 2, LatestMotionSpec: 2}}
	got := reviewCodes(ShotReviewChecks(base))
	if _, ok := got[RVInputStale]; ok {
		t.Error("pinned = latest is not stale")
	}
	if _, ok := got[RVChain]; ok {
		t.Error("the chain is current")
	}
	stale := base
	stale.Chain.LatestAnimation = 2
	c, ok := reviewCodes(ShotReviewChecks(stale))[RVInputStale]
	if !ok || c.Level != ShotReviewLevelError || !strings.Contains(c.Text, "v2") || !strings.Contains(c.Text, "Dùng v2") {
		t.Errorf("a newer animation-production: %+v", c)
	}
	chain := base
	chain.Chain.LatestAssetProduction = 2
	c, ok = reviewCodes(ShotReviewChecks(chain))[RVChain]
	if !ok || c.Level != ShotReviewLevelError || !strings.HasPrefix(c.Text, "asset-production.json đã chốt v2, animation-production v1 render theo v1.") {
		t.Errorf("a newer asset-production: %+v", c)
	}
	chain = base
	chain.Chain.LatestMotionSpec = 3
	if c := reviewCodes(ShotReviewChecks(chain))[RVChain]; !strings.HasPrefix(c.Text, "motion-spec.json đã chốt v3") {
		t.Errorf("a newer motion-spec: %+v", c)
	}
}

func TestShotReviewIssueChecks(t *testing.T) {
	d, seq := srDraft("SH-001", "SH-004")
	id := mustAdd(t, &d, &seq, "SH-004", ShotIssueMinor, "Lùi vào trong.")
	if got := srChecks(d, "SH-001", "SH-004"); got[RVShotRef].Code != "" || got[RVNoAction].Code != "" {
		t.Errorf("a known shot with an action: %+v", got)
	}
	// The next animation-production drops SH-004: its open issue points nowhere.
	d.Repin(srShots("SH-001"), srAt)
	c := srChecks(d, "SH-001")[RVShotRef]
	if c.Level != ShotReviewLevelError || c.IssueID != id || c.Text != id+" gắn với SH-004, shot này không có trong animation-production v1." {
		t.Errorf("issue of a dropped shot: %+v", c)
	}
	if err := d.CloseIssue(id, "shot đã bỏ", srAt); err != nil {
		t.Fatal(err)
	}
	if _, ok := srChecks(d, "SH-001")[RVShotRef]; ok {
		t.Error("a closed issue of a dropped shot is not reported")
	}

	d, seq = srDraft("SH-001")
	id = mustAdd(t, &d, &seq, "SH-001", ShotIssueMinor, "  ")
	if c := srChecks(d, "SH-001")[RVNoAction]; c.Level != ShotReviewLevelError || c.Text != id+" (SH-001) chưa có cách sửa." {
		t.Errorf("blank action: %+v", c)
	}
	if err := d.CloseIssue(id, "", srAt); err != nil {
		t.Fatal(err)
	}
	if _, ok := srChecks(d, "SH-001")[RVNoAction]; ok {
		t.Error("a closed issue with no action is fine")
	}
}

func TestShotReviewDecisionChecks(t *testing.T) {
	d, seq := srDraft("SH-001", "SH-002")
	got := srChecks(d, "SH-001", "SH-002")
	if c := got[RVUnreviewed]; c.Level != ShotReviewLevelPending || c.Text != "SH-001, SH-002 chưa có quyết định." {
		t.Errorf("pending shots: %+v", c)
	}
	if c := got[RVNoneApproved]; c.Level != ShotReviewLevelWarn {
		t.Errorf("nothing approved: %+v", c)
	}
	major := mustAdd(t, &d, &seq, "SH-001", ShotIssueMajor, "Sửa.")
	if err := d.CloseIssue(major, "", srAt); err != nil {
		t.Fatal(err)
	}
	if err := d.SetDecision("SH-001", ShotApprove, "", srAt); err != nil {
		t.Fatal(err)
	}
	if err := d.SetDecision("SH-002", ShotApprove, "", srAt); err != nil {
		t.Fatal(err)
	}
	got = srChecks(d, "SH-001", "SH-002")
	for _, code := range []string{RVApproveBlocked, RVUnreviewed, RVBlockingOpen, RVNoneApproved, RVRenderChanged, RVNotApproved} {
		if _, ok := got[code]; ok {
			t.Errorf("approved shots with only closed issues: %s reported", code)
		}
	}
	// A critical issue added after the approval.
	crit := mustAdd(t, &d, &seq, "SH-001", ShotIssueCritical, "Sửa.")
	got = srChecks(d, "SH-001", "SH-002")
	if c := got[RVApproveBlocked]; c.Level != ShotReviewLevelError || c.Text != "SH-001 “Duyệt” nhưng còn "+crit+" (critical) chưa đóng." {
		t.Errorf("approved with a critical issue: %+v", c)
	}
	if c := got[RVBlockingOpen]; c.Level != ShotReviewLevelPending || c.Text != "1 issue critical/major chưa đóng: "+crit+"." {
		t.Errorf("blocking open: %+v", c)
	}
	if err := d.RequestFix("SH-001", []string{crit}, "sửa", srAt); err != nil {
		t.Fatal(err)
	}
	if _, ok := srChecks(d, "SH-001", "SH-002")[RVBlockingOpen]; !ok {
		t.Error("a fixing major issue still blocks")
	}
	if err := d.CloseIssue(crit, "", srAt); err != nil {
		t.Fatal(err)
	}
	minor := mustAdd(t, &d, &seq, "SH-002", ShotIssueMinor, "Sửa.")
	got = srChecks(d, "SH-001", "SH-002")
	if c := got[RVMinorOpen]; c.Level != ShotReviewLevelWarn || c.Text != "SH-002 đã duyệt, còn "+minor+" (minor) chưa đóng." {
		t.Errorf("approved with a minor: %+v", c)
	}
	if _, ok := got[RVBlockingOpen]; ok {
		t.Error("only a minor open does not block")
	}

	if err := d.SetDecision("SH-002", ShotRevise, "", srAt); err != nil {
		t.Fatal(err)
	}
	if err := d.CloseIssue(minor, "", srAt); err != nil {
		t.Fatal(err)
	}
	got = srChecks(d, "SH-001", "SH-002")
	if c := got[RVNotApproved]; c.Level != ShotReviewLevelWarn || c.Text != "SH-002 không vào approved_shots; bước 18 sẽ không nhận." {
		t.Errorf("revise shot: %+v", c)
	}
	if c := got[RVNoIssue]; c.Level != ShotReviewLevelWarn || c.Text != "SH-002 “Cần sửa” nhưng không có issue nào chưa đóng giải thích." {
		t.Errorf("revise with no issue: %+v", c)
	}
	if s := ComputeApprovalSummary(d); len(s.ApprovedShots) != 1 || s.ApprovedShots[0] != "SH-001" || s.DecisionCounts.Revise != 1 {
		t.Errorf("summary: %+v", s)
	}
	if err := d.SetDecision("SH-002", ShotBlocked, "", srAt); err != nil {
		t.Fatal(err)
	}
	mustAdd(t, &d, &seq, "SH-002", ShotIssueMinor, "Sửa.")
	if _, ok := srChecks(d, "SH-001", "SH-002")[RVNoIssue]; ok {
		t.Error("a blocked shot with an open issue is explained")
	}
}

func TestShotReviewRenderChangedAndFixRendered(t *testing.T) {
	d, seq := srDraft("SH-001")
	id := mustAdd(t, &d, &seq, "SH-001", ShotIssueMinor, "Sửa.")
	if err := d.RequestFix("SH-001", []string{id}, "lùi vào", srAt); err != nil {
		t.Fatal(err)
	}
	if _, ok := srChecks(d, "SH-001")[RVFixRendered]; ok {
		t.Error("the render is the one the fix was sent on")
	}
	next := srShots("SH-001")
	next[0].Version, next[0].RenderPath = 2, "animation/v2/shots/SH-001_v2.mp4"
	d.Repin(next, srAt)
	if c := srChecks(d, "SH-001")[RVFixRendered]; c.Level != ShotReviewLevelWarn || c.Text != "SH-001 đã có render v2; xem lại rồi bấm “Đã xử lý” cho "+id+"." {
		t.Errorf("fix rendered: %+v", c)
	}
	if is := d.Issues[0]; is.Status != ShotIssueFixing || is.History[len(is.History)-1].Event != IssueRendered || is.History[len(is.History)-1].RenderVersion != 2 {
		t.Errorf("a new render keeps the issue fixing and logs it: %+v", is)
	}

	// An unlocked draft with a decision made on v1 while v2 is pinned (built by hand).
	v1 := 1
	d.Shots[0].Decision, d.Shots[0].ReviewedRenderVersion = ShotRevise, &v1
	if c := srChecks(d, "SH-001")[RVRenderChanged]; c.Level != ShotReviewLevelError || c.Text != "SH-001 được quyết định trên render v1, đang có render v2. Xem lại bản mới." {
		t.Errorf("render changed: %+v", c)
	}
}

func TestShotReviewDraftEdits(t *testing.T) {
	d, seq := srDraft("SH-001", "SH-002")
	if _, err := d.AddIssue(ShotIssueInput{ShotID: "SH-001", Severity: "huge", Issue: "x"}, IssueSourceCreator, &seq, srAt); !errors.Is(err, ErrInvalidEdit) {
		t.Errorf("unknown severity: %v", err)
	}
	if _, err := d.AddIssue(ShotIssueInput{ShotID: "SH-001", Severity: ShotIssueMinor, Issue: "  "}, IssueSourceCreator, &seq, srAt); !errors.Is(err, ErrInvalidEdit) {
		t.Errorf("empty issue: %v", err)
	}
	if _, err := d.AddIssue(ShotIssueInput{ShotID: "SH-009", Severity: ShotIssueMinor, Issue: "x"}, IssueSourceCreator, &seq, srAt); !errors.Is(err, ErrInvalidEdit) {
		t.Errorf("unknown shot: %v", err)
	}
	a := mustAdd(t, &d, &seq, "SH-001", ShotIssueMajor, "Sửa.")
	b := mustAdd(t, &d, &seq, "SH-001", ShotIssueMinor, "")
	if a != "SR-001" || b != "SR-002" || seq != 3 {
		t.Fatalf("ids %s %s seq %d", a, b, seq)
	}
	is := d.Issues[0]
	if is.Status != ShotIssueOpen || is.Source != IssueSourceCreator || is.Rule != "" || is.RenderVersion != 1 || len(is.History) != 1 || is.History[0].Event != IssueCreated {
		t.Errorf("new issue: %+v", is)
	}

	var blocked *ShotBlockingIssueError
	if err := d.SetDecision("SH-001", ShotApprove, "", srAt); !errors.As(err, &blocked) || err.Error() != "SH-001 còn SR-001 chưa đóng." {
		t.Errorf("approve with a major open: %v", err)
	}
	if err := d.SetDecision("SH-001", "maybe", "", srAt); !errors.Is(err, ErrInvalidEdit) {
		t.Errorf("unknown decision: %v", err)
	}
	if err := d.SetDecision("SH-404", ShotRevise, "", srAt); !errors.Is(err, ErrUnknownReviewShot) {
		t.Errorf("unknown shot: %v", err)
	}
	if err := d.SetDecision("SH-001", ShotRevise, " chờ sửa ", srAt); err != nil {
		t.Fatal(err)
	}
	if s := d.Shots[0]; s.Decision != ShotRevise || s.Note != "chờ sửa" || s.ReviewedRenderVersion == nil || *s.ReviewedRenderVersion != 1 || s.DecidedAt == nil {
		t.Errorf("decision: %+v", s)
	}
	if err := d.SetDecision("SH-001", ShotPending, "", srAt); err != nil || d.Shots[0].ReviewedRenderVersion != nil || d.Shots[0].DecidedAt != nil {
		t.Errorf("back to pending: %+v %v", d.Shots[0], err)
	}

	sev, act := ShotIssueMinor, "Làm lại."
	if err := d.EditIssue(a, ShotIssueEdit{Severity: &sev, Action: &act}, srAt); err != nil {
		t.Fatal(err)
	}
	if is := d.Issues[0]; is.Severity != ShotIssueMinor || is.Action != "Làm lại." || is.IssueID != a || is.Status != ShotIssueOpen ||
		is.History[1].Event != IssueEdited || is.History[1].Note != "đổi severity, action" {
		t.Errorf("edited: %+v", is)
	}
	bad := "SH-404"
	if err := d.EditIssue(a, ShotIssueEdit{ShotID: &bad}, srAt); !errors.Is(err, ErrInvalidEdit) {
		t.Errorf("move to an unknown shot: %v", err)
	}
	if err := d.EditIssue(a, ShotIssueEdit{}, srAt); !errors.Is(err, ErrInvalidEdit) {
		t.Errorf("nothing to edit: %v", err)
	}
	if err := d.EditIssue("SR-999", ShotIssueEdit{Action: &act}, srAt); !errors.Is(err, ErrUnknownShotIssue) {
		t.Errorf("unknown issue: %v", err)
	}

	if err := d.RequestFix("SH-001", nil, "", srAt); !errors.Is(err, ErrInvalidEdit) {
		t.Errorf("empty fix list: %v", err)
	}
	if err := d.RequestFix("SH-002", []string{a}, "", srAt); !errors.Is(err, ErrInvalidEdit) {
		t.Errorf("issue of another shot: %v", err)
	}
	if err := d.RequestFix("SH-404", []string{a}, "", srAt); !errors.Is(err, ErrUnknownReviewShot) {
		t.Errorf("unknown shot: %v", err)
	}
	if err := d.RequestFix("SH-001", []string{"SR-999"}, "", srAt); !errors.Is(err, ErrUnknownShotIssue) {
		t.Errorf("unknown issue: %v", err)
	}
	if err := d.RequestFix("SH-001", []string{a}, " lùi vào trong ", srAt); err != nil {
		t.Fatal(err)
	}
	if is := d.Issues[0]; is.Status != ShotIssueFixing || is.FixNote != "lùi vào trong" || is.History[len(is.History)-1].Event != IssueFixRequested {
		t.Errorf("fix requested: %+v", is)
	}
	if err := d.DeleteIssue(a); !errors.Is(err, ErrShotIssueHasHistory) {
		t.Errorf("a fixing issue cannot be deleted: %v", err)
	}
	if err := d.ReopenIssue(a, "chưa hết", srAt); err != nil || d.Issues[0].Status != ShotIssueOpen {
		t.Fatalf("reopen fixing: %v", err)
	}
	if err := d.ReopenIssue(a, "", srAt); !errors.Is(err, ErrShotIssueOpen) {
		t.Errorf("reopen open: %v", err)
	}
	if err := d.DeleteIssue(a); !errors.Is(err, ErrShotIssueHasHistory) {
		t.Errorf("an issue once sent to fix cannot be deleted even when open: %v", err)
	}
	if err := d.CloseIssue(a, "đã xử lý", srAt); err != nil || d.Issues[0].ClosedAt == nil {
		t.Fatalf("close: %v", err)
	}
	if err := d.CloseIssue(a, "", srAt); !errors.Is(err, ErrShotIssueClosed) {
		t.Errorf("close closed: %v", err)
	}
	if err := d.RequestFix("SH-001", []string{a}, "", srAt); !errors.Is(err, ErrInvalidEdit) {
		t.Errorf("fix a closed issue: %v", err)
	}
	if err := d.DeleteIssue(b); err != nil || d.Issue(b) >= 0 {
		t.Errorf("delete an open issue: %v", err)
	}
	if id := mustAdd(t, &d, &seq, "SH-002", ShotIssueMinor, "x"); id != "SR-003" {
		t.Errorf("ids are never reused: %s", id)
	}
	if err := d.DeleteIssue("SR-999"); !errors.Is(err, ErrUnknownShotIssue) {
		t.Errorf("delete unknown: %v", err)
	}
}

func TestShotReviewRepin(t *testing.T) {
	d, seq := srDraft("SH-001", "SH-002")
	if err := d.SetDecision("SH-001", ShotApprove, "", srAt); err != nil {
		t.Fatal(err)
	}
	if err := d.SetDecision("SH-002", ShotRevise, "", srAt); err != nil {
		t.Fatal(err)
	}
	mustAdd(t, &d, &seq, "SH-002", ShotIssueMinor, "x")
	m := ShotMeasure{RenderVersion: 1}
	d.Shots[0].Measure = &m
	next := srShots("SH-001", "SH-002", "SH-003")
	next[1].Version, next[1].RenderPath = 3, "animation/v2/shots/SH-002_v3.mp4"
	d.Repin(next, srAt)
	if len(d.Shots) != 3 || d.Shots[2].ShotID != "SH-003" || d.Shots[2].Decision != ShotPending || !d.Shots[2].NeedsMeasure() {
		t.Fatalf("new shot: %+v", d.Shots)
	}
	if s := d.Shots[0]; s.Decision != ShotApprove || s.Measure == nil || s.NeedsMeasure() {
		t.Errorf("an unchanged shot keeps its decision and measure: %+v", s)
	}
	if s := d.Shots[1]; s.Decision != ShotPending || s.RenderVersion != 3 || s.ReviewedRenderVersion == nil || *s.ReviewedRenderVersion != 1 || !s.NeedsMeasure() {
		t.Errorf("a re-rendered shot is pending again with its reviewed render kept: %+v", s)
	}
	if h := d.Issues[0].History; h[len(h)-1].Event != IssueRendered || h[len(h)-1].RenderVersion != 3 {
		t.Errorf("rendered entry: %+v", h)
	}
}

func TestShotReviewRecordMeasure(t *testing.T) {
	d, seq := srDraft("SH-001")
	f := []MeasureFinding{{Rule: RVMBlack, Severity: ShotIssueMajor, Issue: "SH-001: khung đen 0–0,5 s.", Action: "x"}}
	if !d.RecordMeasure("SH-001", ShotMeasure{RenderVersion: 1}, f, &seq, srAt) {
		t.Fatal("measurement of the current render is kept")
	}
	if len(d.Issues) != 1 || d.Issues[0].Source != IssueSourceMachine || d.Issues[0].Rule != RVMBlack || d.Issues[0].Status != ShotIssueOpen ||
		d.Issues[0].History[0].By != IssueSourceMachine {
		t.Fatalf("machine issue: %+v", d.Issues)
	}
	// Measured again: no second issue, a measured entry instead.
	d.RecordMeasure("SH-001", ShotMeasure{RenderVersion: 1}, f, &seq, srAt)
	if len(d.Issues) != 1 || d.Issues[0].History[1].Event != IssueMeasured || d.Issues[0].History[1].Note != "máy đo vẫn thấy" {
		t.Fatalf("no duplicate: %+v", d.Issues)
	}
	// A new render without the black stretch: the issue stays open with a note.
	next := srShots("SH-001")
	next[0].Version = 2
	d.Repin(next, srAt)
	if d.RecordMeasure("SH-001", ShotMeasure{RenderVersion: 1}, nil, &seq, srAt) {
		t.Error("a measurement of an old render is dropped")
	}
	d.RecordMeasure("SH-001", ShotMeasure{RenderVersion: 2}, nil, &seq, srAt)
	h := d.Issues[0].History
	if d.Issues[0].Status != ShotIssueOpen || h[len(h)-1].Note != "máy đo không còn thấy" || h[len(h)-1].RenderVersion != 2 {
		t.Errorf("the machine never closes: %+v", d.Issues[0])
	}
	if !d.RecordMeasureError("SH-001", 2, "rendering không đo được") || d.Shots[0].Measure != nil || d.Shots[0].MeasureError == "" || len(d.Issues) != 1 {
		t.Errorf("a failed measurement adds no issue: %+v", d.Shots[0])
	}
}

func TestShotReviewLockAndSame(t *testing.T) {
	d, seq := srDraft("SH-001")
	mustAdd(t, &d, &seq, "SH-001", ShotIssueMinor, "x")
	if err := d.SetDecision("SH-001", ShotApprove, "", srAt); err != nil {
		t.Fatal(err)
	}
	refs := ShotReviewSourceVersions{AnimationProduction: 1, MotionSpec: 2, Storyboard: 3, VisualConcept: 1, AssetProduction: 1}
	doc := BuildShotReview("p1", 1, refs, d)
	if doc.Status != ShotReviewInReview || doc.DocumentID != "shot-review-v1" || doc.ApprovalSummary == nil || doc.ApprovalSummary.ApprovedBy != nil ||
		doc.ApprovalSummary.OpenIssueCounts.Minor != 1 {
		t.Fatalf("draft document: %+v", doc)
	}
	locked := LockShotReview(doc, srAt, "ok")
	if locked.Status != ShotReviewLocked || locked.LockedAt == nil || *locked.ApprovalSummary.ApprovedBy != ShotReviewer ||
		locked.ApprovalSummary.Note != "ok" || locked.ApprovalSummary.ApprovedShots[0] != "SH-001" {
		t.Fatalf("locked: %+v", locked.ApprovalSummary)
	}
	if !SameShotReview(refs, d, locked) {
		t.Error("an unchanged draft equals the lock")
	}
	blockers, only := ShotReviewLockBlockers(ShotReviewLockState{Draft: &d, Refs: refs, Previous: &locked})
	if !only || len(blockers) != 1 || blockers[0] != "Không có thay đổi so với v1." {
		t.Errorf("nothing changed: %v %v", blockers, only)
	}
	_ = d.CloseIssue(d.Issues[0].IssueID, "", srAt)
	if SameShotReview(refs, d, locked) {
		t.Error("a closed issue is a change")
	}
	refs2 := refs
	refs2.AnimationProduction = 2
	if SameShotReview(refs2, d, locked) {
		t.Error("another pin is a change")
	}
	blockers, only = ShotReviewLockBlockers(ShotReviewLockState{Draft: &d, Refs: refs, AIRunning: 1, RunBlocker: "x",
		Checks: []ShotReviewCheck{{Level: ShotReviewLevelError}, {Level: ShotReviewLevelPending, Text: "SH-002 chưa có quyết định."}, {Level: ShotReviewLevelWarn}}})
	if only || strings.Join(blockers, "|") != "x|Còn 1 lỗi máy kiểm.|SH-002 chưa có quyết định.|Còn 1 shot đang chạy lượt AI." {
		t.Errorf("blockers: %v", blockers)
	}
	if b, _ := ShotReviewLockBlockers(ShotReviewLockState{}); len(b) != 1 {
		t.Errorf("no draft: %v", b)
	}

	rows := ShotReviewCSVRows(locked)
	if len(ShotReviewCSVHeader) != 6 || len(rows) != 1 || len(rows[0]) != 6 || rows[0][0] != "SR-001" || rows[0][5] != ShotIssueOpen || rows[0][4] != "x" {
		t.Errorf("csv: %v %v", ShotReviewCSVHeader, rows)
	}
}
