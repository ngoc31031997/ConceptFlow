package domain

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
)

// AnimaticReviewProposal is the AI's reading of the animatic: a summary of the
// whole flow and the issues it found.
type AnimaticReviewProposal struct {
	Summary string               `json:"summary"`
	Issues  []AnimaticIssueInput `json:"issues"`
}

// ParseAnimaticReply reads the AI's review strictly. An unknown key at any
// level (issue_id, status or source among them), a wrong type, trailing data,
// an empty summary, or an issue outside the lists, with no shot, or with an
// empty description or recommended action is ErrUnreadableReply. A shot the
// motion-spec does not have is kept; the checks report it.
func ParseAnimaticReply(raw []byte) (AnimaticReviewProposal, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	var p AnimaticReviewProposal
	if err := dec.Decode(&p); err != nil {
		return p, fmt.Errorf("%w: %v", ErrUnreadableReply, err)
	}
	if dec.More() {
		return p, fmt.Errorf("%w: có dữ liệu thừa sau khối JSON", ErrUnreadableReply)
	}
	p.Summary = strings.TrimSpace(p.Summary)
	if p.Summary == "" {
		return p, fmt.Errorf("%w: thiếu summary", ErrUnreadableReply)
	}
	if p.Issues == nil {
		return p, fmt.Errorf("%w: thiếu issues", ErrUnreadableReply)
	}
	for i, is := range p.Issues {
		if err := is.Validate(true); err != nil {
			return p, fmt.Errorf("%w: issues[%d]: %v", ErrUnreadableReply, i, err)
		}
	}
	return p, nil
}
