package application

import (
	"strings"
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

func TestPartsFor_CarriesOnlyThePartsBeforeTheOneBeingWritten(t *testing.T) {
	units := map[string]domain.ReviewUnit{}
	for _, u := range domain.ConceptUnits {
		units[u.Key] = domain.ReviewUnit{Key: u.Key, Content: []byte(`{"style_name":"nội dung ` + u.Key + `","layout_rules":["l"],"composition_rules":["c"],"examples":["e"]}`)}
	}

	got, err := partsFor(units, domain.UnitVisualLanguage)
	if err != nil {
		t.Fatal(err)
	}
	for _, earlier := range []string{domain.UnitCreativeDirection, domain.UnitColorSystem} {
		if !strings.Contains(got, string(units[earlier].Content)) {
			t.Errorf("part 3 should carry %s whole, got\n%s", earlier, got)
		}
	}
	for _, later := range domain.ConceptUnits[2:] {
		if strings.Contains(got, "nội dung "+later.Key) {
			t.Errorf("part 3 should not carry %s, which is written from it", later.Key)
		}
	}

	if got, _ := partsFor(units, domain.UnitCreativeDirection); got != "(chưa có phần nào)" {
		t.Errorf("part 1 has no earlier part to carry, got\n%s", got)
	}

	got, err = partsFor(units, domain.UnitTypography)
	if err != nil {
		t.Fatal(err)
	}
	for _, unread := range []string{domain.UnitRepresentationRules, domain.UnitMotionLanguage} {
		if strings.Contains(got, unread) {
			t.Errorf("part 5 should not carry %s, got\n%s", unread, got)
		}
	}
	if !strings.Contains(got, `"layout_rules":["l"]`) || strings.Contains(got, `"examples"`) {
		t.Errorf("part 5 should carry only the fields it reads of part 3, got\n%s", got)
	}
}
