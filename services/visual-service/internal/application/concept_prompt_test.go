package application

import (
	"testing"

	"visual/internal/domain"
)

func TestHandoffAccuracyText_KeepsWhatMustStayExactAndWhatIsUncertain(t *testing.T) {
	in := domain.ConceptInput{
		Beats: []domain.Beat{{Key: "b1", Number: 1, Title: "Mở"}, {Key: "b2", Number: 2, Title: "Giữa"}, {Key: "b3", Number: 3, Title: "Đóng"}},
		Handoff: map[string]domain.Handoff{
			"b1": {Must: []string{"F01 truyền đạt"}, Terms: []string{"hố đen"}, Exact: []string{"đỏ dần rồi mờ"}, Free: []string{"bố cục tự do"}},
			"b2": {Must: []string{"chỉ truyền đạt"}, Free: []string{"tự do"}},
			"b3": {Unsure: []string{"F10 chưa rõ"}},
		},
	}
	want := "b1 · B1 · Mở\n  Phải giữ chính xác:\n  - đỏ dần rồi mờ\n" +
		"b3 · B3 · Đóng\n  Điểm chưa chắc:\n  - F10 chưa rõ"
	if got := handoffAccuracyText(in); got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
	in.Handoff = map[string]domain.Handoff{"b1": {Must: []string{"x"}}}
	if got := handoffAccuracyText(in); got != none {
		t.Errorf("no exact or uncertain point at all reads as none: %q", got)
	}
}
