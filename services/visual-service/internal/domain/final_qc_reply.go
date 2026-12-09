package domain

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"strings"
)

// Verdicts of the central question in the AI content review.
const (
	FQQuestionAnswered    = "answered"
	FQQuestionPartial     = "partial"
	FQQuestionNotAnswered = "not_answered"
)

// FinalQCContentReply is the AI's content review as read from its reply: the
// central question without the question text (the machine copies it) and the
// claims in reply order.
type FinalQCContentReply struct {
	CentralQuestion FinalQCCentralQuestion
	Claims          []FinalQCClaim
}

// Counts counts the claims per verdict.
func (r FinalQCContentReply) Counts() FinalQCClaimCounts {
	var c FinalQCClaimCounts
	for _, cl := range r.Claims {
		switch cl.Verdict {
		case FQClaimMatch:
			c.Match++
		case FQClaimCheck:
			c.Check++
		case FQClaimUnsupported:
			c.Unsupported++
		}
	}
	return c
}

// ParseFinalQCContentReply reads the AI's content review strictly:
// {"central_question": {"verdict", "line_ids", "reason"}, "claims": [{"claim_id",
// "line_ids", "text", "fact_ids", "verdict", "reason"}]}. lineIDs are the
// narration line ids the prompt showed, factIDs the fact ids. An unknown key at
// any level, a missing key, a wrong type, trailing data, a verdict outside its
// list, a line or fact id not in the input, an empty text or claim id, a
// repeated claim id, or a match with no fact id is ErrUnreadableReply. An
// empty claim list is valid; an unsupported claim with fact ids and an empty
// reason are kept.
func ParseFinalQCContentReply(raw []byte, lineIDs, factIDs map[string]bool) (FinalQCContentReply, error) {
	unreadable := func(format string, args ...any) (FinalQCContentReply, error) {
		return FinalQCContentReply{}, fmt.Errorf("%w: %s", ErrUnreadableReply, fmt.Sprintf(format, args...))
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	var reply struct {
		CentralQuestion *struct {
			Verdict *string   `json:"verdict"`
			LineIDs *[]string `json:"line_ids"`
			Reason  *string   `json:"reason"`
		} `json:"central_question"`
		Claims *[]struct {
			ClaimID *string   `json:"claim_id"`
			LineIDs *[]string `json:"line_ids"`
			Text    *string   `json:"text"`
			FactIDs *[]string `json:"fact_ids"`
			Verdict *string   `json:"verdict"`
			Reason  *string   `json:"reason"`
		} `json:"claims"`
	}
	if err := dec.Decode(&reply); err != nil {
		return unreadable("%v", err)
	}
	if _, err := dec.Token(); err != io.EOF {
		return unreadable("có dữ liệu thừa sau khối JSON")
	}
	cq := reply.CentralQuestion
	switch {
	case cq == nil:
		return unreadable("thiếu central_question")
	case cq.Verdict == nil || cq.LineIDs == nil || cq.Reason == nil:
		return unreadable("central_question cần đủ verdict, line_ids, reason")
	case reply.Claims == nil:
		return unreadable("thiếu claims")
	}
	switch *cq.Verdict {
	case FQQuestionAnswered, FQQuestionPartial, FQQuestionNotAnswered:
	default:
		return unreadable("central_question: verdict lạ «%s»", *cq.Verdict)
	}
	for _, id := range *cq.LineIDs {
		if !lineIDs[id] {
			return unreadable("central_question: line_id %s không có trong lời đọc", id)
		}
	}
	out := FinalQCContentReply{
		CentralQuestion: FinalQCCentralQuestion{Verdict: *cq.Verdict, LineIDs: append([]string{}, *cq.LineIDs...), Reason: strings.TrimSpace(*cq.Reason)},
		Claims:          make([]FinalQCClaim, 0, len(*reply.Claims)),
	}
	seen := map[string]bool{}
	for i, c := range *reply.Claims {
		if c.ClaimID == nil || c.LineIDs == nil || c.Text == nil || c.FactIDs == nil || c.Verdict == nil || c.Reason == nil {
			return unreadable("claims[%d] cần đủ claim_id, line_ids, text, fact_ids, verdict, reason", i)
		}
		cl := FinalQCClaim{ClaimID: strings.TrimSpace(*c.ClaimID), LineIDs: append([]string{}, *c.LineIDs...), Text: strings.TrimSpace(*c.Text),
			FactIDs: append([]string{}, *c.FactIDs...), Verdict: *c.Verdict, Reason: strings.TrimSpace(*c.Reason)}
		switch {
		case cl.ClaimID == "":
			return unreadable("claims[%d]: claim_id rỗng", i)
		case seen[cl.ClaimID]:
			return unreadable("claims[%d]: claim_id %s trùng", i, cl.ClaimID)
		case cl.Text == "":
			return unreadable("claims[%d]: text rỗng", i)
		}
		seen[cl.ClaimID] = true
		switch cl.Verdict {
		case FQClaimMatch, FQClaimCheck, FQClaimUnsupported:
		default:
			return unreadable("claims[%d]: verdict lạ «%s»", i, cl.Verdict)
		}
		for _, id := range cl.LineIDs {
			if !lineIDs[id] {
				return unreadable("claims[%d]: line_id %s không có trong lời đọc", i, id)
			}
		}
		for _, id := range cl.FactIDs {
			if !factIDs[id] {
				return unreadable("claims[%d]: fact_id %s không có trong dữ kiện", i, id)
			}
		}
		if cl.Verdict == FQClaimMatch && len(cl.FactIDs) == 0 {
			return unreadable("claims[%d]: verdict match cần ít nhất một fact_id", i)
		}
		out.Claims = append(out.Claims, cl)
	}
	return out, nil
}
