package domain

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"strings"
)

// ParseShotReviewReply reads the AI's review of shot shotID strictly:
// {"shot_id", "issues": [{"severity", "issue", "action"}]}. An unknown key at
// any level, a missing key, a wrong type, trailing data, another shot_id, a
// severity outside the list or an empty description is ErrUnreadableReply. An
// empty list is a valid reply; an empty action is kept and reported by the
// checks.
func ParseShotReviewReply(raw []byte, shotID string) ([]ShotIssueInput, error) {
	unreadable := func(format string, args ...any) ([]ShotIssueInput, error) {
		return nil, fmt.Errorf("%w: %s", ErrUnreadableReply, fmt.Sprintf(format, args...))
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	var reply struct {
		ShotID *string `json:"shot_id"`
		Issues *[]struct {
			Severity *string `json:"severity"`
			Issue    *string `json:"issue"`
			Action   *string `json:"action"`
		} `json:"issues"`
	}
	if err := dec.Decode(&reply); err != nil {
		return unreadable("%v", err)
	}
	if _, err := dec.Token(); err != io.EOF {
		return unreadable("có dữ liệu thừa sau khối JSON")
	}
	switch {
	case reply.ShotID == nil:
		return unreadable("thiếu shot_id")
	case *reply.ShotID != shotID:
		return unreadable("shot_id %s khác shot của lượt %s", *reply.ShotID, shotID)
	case reply.Issues == nil:
		return unreadable("thiếu issues")
	}
	out := make([]ShotIssueInput, 0, len(*reply.Issues))
	for i, is := range *reply.Issues {
		if is.Severity == nil || is.Issue == nil || is.Action == nil {
			return unreadable("issues[%d] cần đủ severity, issue, action", i)
		}
		in := ShotIssueInput{ShotID: shotID, Severity: *is.Severity, Issue: strings.TrimSpace(*is.Issue), Action: strings.TrimSpace(*is.Action)}
		if err := in.Validate(); err != nil {
			return unreadable("issues[%d]: %v", i, err)
		}
		out = append(out, in)
	}
	return out, nil
}
