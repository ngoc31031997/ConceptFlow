package domain

import "testing"

// The claims below are the real ones of a sample project whose script repeated
// itself: F01-F03 say the same thing three times, F04 and F07 do not.
var duplicateSampleClaims = map[string]Fact{
	"F01": {Question: "Q1", Keep: true, ClaimVI: "PRNG sinh số bằng một thuật toán xác định khởi từ seed, nên cùng seed và cùng thuật toán luôn tạo lại chính xác cùng một chuỗi số."},
	"F02": {Question: "Q1", Keep: true, ClaimVI: "Trạng thái của PRNG được cập nhật một cách xác định sau mỗi số, vì vậy khởi động lại từ cùng seed sẽ cho cùng chuỗi."},
	"F03": {Question: "Q1", Keep: true, ClaimVI: "Mỗi chuỗi PRNG hoàn toàn được quyết định bởi trạng thái ban đầu và quy tắc chuyển trạng thái, nên gieo cùng seed sẽ lặp lại cùng đầu ra."},
	"F04": {Question: "Q2", Keep: true, ClaimVI: "PRNG dùng thuật toán xác định để bắt chước thống kê phân bố của số ngẫu nhiên, còn TRNG lấy nguồn từ các sự kiện vật lý không dự đoán được."},
	"F06": {Question: "Q2", Keep: true, ClaimVI: "PRNG sinh số từ seed ngắn bằng thuật toán, TRNG đo một hiện tượng vật lý kỳ vọng là ngẫu nhiên, còn QRNG khai thác hiệu ứng lượng tử."},
	"F07": {Question: "Q3", Keep: true, ClaimVI: "Đầu ra của thuật toán xác định vẫn có thể trông ngẫu nhiên vì PRNG được thiết kế để qua kiểm định thống kê, nhưng NIST SP 800-22 nhấn mạnh kiểm định chỉ là bước đầu."},
}

func sampleIDs() []string { return []string{"F01", "F02", "F03", "F04", "F06", "F07"} }

func TestSimilarFactsOfOneQuestionAreMarked(t *testing.T) {
	got := ProbableDuplicates(sampleIDs(), duplicateSampleClaims)
	for _, id := range []string{"F02", "F03"} {
		if got[id] == "" {
			t.Errorf("%s should be marked as a probable duplicate: %v", id, got)
		}
	}
	if got["F01"] != "" {
		t.Errorf("the first fact of a pair is never marked, got %q", got["F01"])
	}
}

func TestFactsOfDifferentQuestionsAreNotCompared(t *testing.T) {
	got := ProbableDuplicates(sampleIDs(), duplicateSampleClaims)
	for _, id := range []string{"F04", "F06", "F07"} {
		if got[id] != "" {
			t.Errorf("%s must not be marked: %v", id, got)
		}
	}
	// Even the same words, under another question, are not a pair.
	moved := map[string]Fact{"F01": duplicateSampleClaims["F01"], "F02": duplicateSampleClaims["F01"]}
	f2 := moved["F02"]
	f2.Question = "Q2"
	moved["F02"] = f2
	if got := ProbableDuplicates([]string{"F01", "F02"}, moved); len(got) != 0 {
		t.Errorf("facts of two questions were compared: %v", got)
	}
}

func TestIdenticalClaimsAreMarkedAndDroppedFactsAreLeftOut(t *testing.T) {
	facts := map[string]Fact{
		"F01": {Question: "Q1", Keep: true, ClaimVI: duplicateSampleClaims["F01"].ClaimVI},
		"F02": {Question: "Q1", Keep: false, ClaimVI: duplicateSampleClaims["F01"].ClaimVI},
		"F10": {Question: "Q1", Keep: true, ClaimVI: duplicateSampleClaims["F01"].ClaimVI},
	}
	got := ProbableDuplicates([]string{"F10", "F02", "F01"}, facts)
	if got["F10"] != "F01" || len(got) != 1 {
		t.Errorf("want only F10 marked against F01 (F2 sorts before F10, dropped F02 ignored), got %v", got)
	}
}

func TestShortClaimsAreNotCompared(t *testing.T) {
	facts := map[string]Fact{
		"F01": {Question: "Q1", Keep: true, ClaimVI: "Cùng seed cùng chuỗi"},
		"F02": {Question: "Q1", Keep: true, ClaimVI: "Cùng seed cùng chuỗi"},
	}
	if got := ProbableDuplicates([]string{"F01", "F02"}, facts); len(got) != 0 {
		t.Errorf("claims under %d words were compared: %v", DuplicateMinWords, got)
	}
}

func TestWordSetNormalisesText(t *testing.T) {
	got := WordSet("PRNG, a Số-NGẪU nhiên 42!")
	for _, w := range []string{"prng", "số", "ngẫu", "nhiên", "42"} {
		if _, ok := got[w]; !ok {
			t.Errorf("word %q missing from %v", w, got)
		}
	}
	if _, ok := got["a"]; ok {
		t.Error("a one-character word was kept")
	}
}
