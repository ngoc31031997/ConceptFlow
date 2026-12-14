package domain

import (
	"fmt"
	"strconv"
	"strings"
)

// The words of the shot_timeline and motion_spec_beat prompts that describe the
// stage, the position vocabulary and the parameter table. They are written from
// the same bounds ValidateTrackParams checks (the constants of
// animation_production.go), so
// the prompt, the parser and the shot builder cannot drift apart. The bounds,
// the stage and SignConventions mirror services/rendering/domain/shot_timeline.py
// (STAGE_WIDTH/HEIGHT, ASSET_SCALE_RANGE, PART_SCALE_RANGE, MAX_ARC,
// MAX_DEGREES, MAX_PART_SHIFT, MAX_DEFORM, SIGN_CONVENTIONS), which the shot
// builder computes with; a change on one side is made on the other in the
// same change, and shot_timeline_vocabulary_test.go pins the values. See ADR-0063.

// SignConvention is the direction of one parameter as the shot builder computes it.
type SignConvention struct {
	Key  string
	Text string
}

// SignConventions are the directions of the signed parameters, word for word
// as rendering's SIGN_CONVENTIONS, in its order.
var SignConventions = []SignConvention{
	{"dx", "dương = sang phải, âm = sang trái (px sân khấu; với bộ phận là phần của cạnh dài của hình)"},
	{"dy", "dương = xuống dưới, âm = lên trên (trục y của sân khấu hướng xuống)"},
	{"to_degrees", "dương = xoay theo chiều kim đồng hồ trên màn hình, âm = ngược chiều kim đồng hồ; " +
		"0 = góc như trong khung"},
	{"arc", "dương = đường đi vồng lên phía mép trên khung (như vật bị ném), âm = võng xuống phía mép dưới; " +
		"đi thẳng đứng thì dương vồng sang phải; độ vồng ở giữa đường = |arc| × quãng đường"},
	{"squash_stretch.amount", "dương = giãn dọc (cao lên và hẹp lại, giữ diện tích), âm = nén dọc " +
		"(thấp xuống và bè ra); amount 0,2 = cao thêm 20%"},
	{"skew_x.amount", "dương = mép trên lệch sang phải so với mép dưới (như bị đẩy ở đỉnh), âm = sang trái; " +
		"độ lệch = amount × chiều cao tính từ tâm"},
	{"skew_y.amount", "dương = mép phải nhô lên trên so với mép trái, âm = mép phải hạ xuống; " +
		"độ lệch = amount × chiều ngang tính từ tâm"},
}

// OffStagePositions are the translate targets just outside each edge of the stage.
func OffStagePositions() []string { return append([]string{}, offStagePositions...) }

// jsonNum writes a number as a JSON number (decimal point), the form the
// parser reads back.
func jsonNum(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }

func rangeText(lo, hi float64) string { return "[" + jsonNum(lo) + "; " + jsonNum(hi) + "]" }

// TimelineStageText is the {{stage}} variable: the stage's size, its origin
// and the direction of its axes.
func TimelineStageText() string {
	return fmt.Sprintf("sân khấu %d × %d đơn vị; gốc ở góc trên bên trái; x tăng sang phải, y tăng xuống dưới",
		AnimationStageWidth, AnimationStageHeight)
}

// TimelinePositionsText is the {{positions}} variable: the frame cells, then
// the off-stage cells only a translate may target.
func TimelinePositionsText() string {
	return "ô khung: " + strings.Join(ShotPositions, ", ") + "\n" +
		"ngoài khung (chỉ dùng cho to_position của translate, ngay ngoài mép tương ứng): " + strings.Join(offStagePositions, ", ")
}

// TimelineParamTableText is the {{param_table}} variable: for each action
// type the keys of the whole-asset column and of the part column, with type,
// range, whether required and default, then the sign conventions.
func TimelineParamTableText() string {
	origin := "origin (chuỗi: " + strings.Join(transformOrigins, ", ") + "; tuỳ chọn, mặc định center)"
	opacity := func(key string) string {
		return key + " (số, " + rangeText(0, 1) + ", bắt buộc; 0 = ẩn hẳn, 1 = hiện rõ)"
	}
	degrees := "to_degrees (số, " + rangeText(-maxDegrees, maxDegrees) + ", bắt buộc; 0 = góc như trong khung)"
	deform := "mode (chuỗi: " + strings.Join(deformModes, ", ") + "; bắt buộc); amount (số, " +
		rangeText(-maxDeformAmount, maxDeformAmount) + ", khác 0, bắt buộc); hold (true hoặc false, bắt buộc; false = đỉnh ở giữa action rồi về như cũ, true = giữ biến dạng từ cuối action)"
	blocks := []string{
		"translate\n" +
			"- cả tài sản: đúng một trong hai, bắt buộc: to_position (chuỗi; một ô khung hoặc một ô ngoài khung) HOẶC by {dx, dy} (số, đơn vị sân khấu; |dx| ≤ " +
			jsonNum(AnimationStageWidth) + ", |dy| ≤ " + jsonNum(AnimationStageHeight) + "); arc (số, " + rangeText(-maxArc, maxArc) +
			", tuỳ chọn, mặc định 0; 0 = đường thẳng)\n" +
			"- bộ phận: chỉ by {dx, dy} (số, tính theo cạnh dài của hình, mỗi số " + rangeText(-maxPartTranslateK, maxPartTranslateK) + "; bắt buộc)",
		"scale\n" +
			"- cả tài sản: to_scale (số, " + rangeText(minWholeScale, maxWholeScale) + ", bắt buộc; 1 = cỡ trong khung); " + origin + "\n" +
			"- bộ phận: to_scale (số, " + rangeText(minPartScale, maxPartScale) + ", bắt buộc; 1 = cỡ trong khung), quanh điểm xoay của bộ phận",
		"rotate\n" +
			"- cả tài sản: " + degrees + "; " + origin + "\n" +
			"- bộ phận: " + degrees + ", quanh điểm xoay của bộ phận",
		"fade_in\n" +
			"- cả tài sản: " + opacity("from_opacity") + "; " + opacity("to_opacity") + "; from_opacity nhỏ hơn to_opacity\n" +
			"- bộ phận: như cả tài sản, độ mờ của bộ phận",
		"fade_out\n" +
			"- cả tài sản: " + opacity("to_opacity") + "\n" +
			"- bộ phận: như cả tài sản, độ mờ của bộ phận",
		"deform\n" +
			"- cả tài sản: " + deform + "; " + origin + "\n" +
			"- bộ phận: " + deform + ", quanh điểm xoay của bộ phận",
		MotionActionStateChange + "\n" +
			"- cả tài sản: transition (chuỗi: " + strings.Join(stateTransitions, ", ") + "; bắt buộc; cut = đổi ngay ở giây bắt đầu, crossfade = hoà hai trạng thái suốt action)\n" +
			"- bộ phận: không hỗ trợ (máy kiểm báo lỗi)",
	}
	signs := make([]string, 0, len(SignConventions))
	for _, s := range SignConventions {
		signs = append(signs, "- "+s.Key+": "+s.Text)
	}
	return strings.Join(blocks, "\n\n") + "\n\nQuy ước chiều:\n" + strings.Join(signs, "\n")
}
