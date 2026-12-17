package domain

import (
	"encoding/json"
	"fmt"
	"strings"
)

// --- Delivery prompts --------------------------------------------------------------------------
// The system prompts of step 21 "Xuất & bàn giao": one AI turn writes the
// YouTube title, description and tags from the locked script; another writes
// an image-generation prompt for the thumbnail, which the Creator runs in an
// image tool outside the system. visual-service pushes both to llm-service's
// prompt library with the other prompts; the variables are filled by the
// delivery desk in the application layer (delivery_ai.go). The wording is
// approved by the Creator.

// PromptRoleDeliveryMetadata is the role of the AI turn that writes the metadata.
const PromptRoleDeliveryMetadata = "delivery_metadata"

// PromptRoleThumbnailDesign is the role of the AI turn that writes the thumbnail's image prompt.
const PromptRoleThumbnailDesign = "thumbnail_design"

// deliveryPrompts lists the shipped prompts of step 21.
func deliveryPrompts() []SystemPrompt {
	return []SystemPrompt{
		{Role: PromptRoleDeliveryMetadata, Name: SystemPromptName, TemplateText: deliveryMetadataVI},
		{Role: PromptRoleThumbnailDesign, Name: SystemPromptName, TemplateText: thumbnailDesignVI},
	}
}

const deliveryMetadataVI = `Bạn là chuyên gia SEO YouTube cho kênh video giáo dục.

## VIDEO
Câu hỏi trung tâm: {{question}}
Điều người xem nhận được: {{payoff}}
Khán giả: {{audience}}
Giọng điệu: {{tone}}
Mục tiêu học:
{{learning_objectives}}
Các beat của video:
{{beats}}
Lời thoại:
{{narration}}
Không được nói tới:
{{avoid}}

## VIỆC CẦN LÀM
Viết metadata để đăng video này lên YouTube, toàn bộ bằng {{language}}:
1. "title": gây tò mò đúng câu hỏi trung tâm, có từ khoá chính ở nửa đầu, không quá {{title_max_chars}} ký tự, không dùng ký tự < hoặc >, không hứa điều video không có.
2. "description": 2–3 câu mở đầu nêu câu hỏi và điều người xem sẽ hiểu (phần YouTube hiện trước "Xem thêm"), sau đó một đoạn tóm tắt ngắn theo các beat. Không quá {{description_max_chars}} ký tự, không có ký tự < hoặc >, không chèn link, không chèn credits (máy tự thêm).
3. "tags": 5–12 từ khoá liên quan, không có dấu "#" hay dấu phẩy trong từng tag, tổng không quá {{tags_max_chars}} ký tự.

Chỉ dùng thông tin có trong video ở trên, không bịa số liệu.

## GHI CHÚ CỦA CREATOR
{{note}}

## OUTPUT
Trả về đúng một object JSON với ba khoá "title", "description", "tags" (tags là mảng chuỗi). Không giải thích; đặt object trong một khối ` + "```json" + `.`

const thumbnailDesignVI = `Bạn là một NHÀ THIẾT KẾ THUMBNAIL chuyên nghiệp cho video YouTube giáo dục, viết prompt cho công cụ AI sinh ảnh vẽ được chữ (Ideogram, GPT Image, Nano Banana, Midjourney...).

======================================================
TIÊU ĐỀ VIDEO: {{title}}
MÔ TẢ: {{description}}
======================================================

## VAI TRÒ CỦA BẠN
Viết MỘT prompt sinh ảnh thumbnail theo đúng khuôn mẫu bên dưới: chữ tiêu đề lớn phát sáng bên trái, một vật thể minh hoạ khái niệm bên phải, nền tối có nội dung của chủ đề làm mờ phía sau. Thumbnail phải rõ ràng, tương phản cao, gây tò mò nhưng không sai lệch nội dung.

## KHUÔN MẪU BỐ CỤC (bắt buộc)
1. Nền: màu tối (xanh than / xám đen). Phía sau là nội dung đặc trưng của chủ đề (mã nguồn, công thức, sơ đồ, chữ viết tay...) làm mờ như độ sâu trường ảnh, không đọc được, không lấn át phần chính.
2. Nửa trái là chữ tiêu đề hai tầng:
   - Tầng 1: TỪ KHOÁ CHÍNH của video, 1–3 từ, IN HOA, phông sans-serif đậm dạng condensed, rất lớn (khoảng 1/3 chiều cao ảnh), màu neon sáng có hiệu ứng phát sáng (glow).
   - Tầng 2: một cụm bổ nghĩa ngắn 2–4 từ ngay bên dưới, nhỏ hơn, phông đậm, màu ấm tương phản, glow nhẹ hoặc không glow.
   - Cả hai tầng lấy từ tiêu đề video, giữ đúng ngôn ngữ và dấu của tiêu đề. Trong prompt ghi chính xác từng chữ trong dấu ngoặc kép và nói rõ "exact text, spelled correctly".
3. Nửa phải là MỘT vật thể trung tâm thể hiện đúng khái niệm cốt lõi của video, dạng đồ hoạ UI phẳng pha 3D, sạch sẽ, bo góc, có bóng đổ và viền sáng nhẹ (ví dụ: cửa sổ trình soạn thảo với đoạn mã ngắn tô màu cú pháp, thẻ công thức, sơ đồ nhỏ, linh kiện...). Nếu vật thể có chữ hoặc mã thì chỉ 1–2 dòng ngắn, ghi chính xác trong ngoặc kép.
4. Quanh vật thể trung tâm có một chi tiết cho thấy cơ chế hoặc diễn tiến của khái niệm (ví dụ: chuỗi ô giá trị nối tiếp có ô cuối được tô sáng, mũi tên vòng, các bước xếp tầng, trước/sau...), kèm một bản mờ dần phía sau để gợi sự lặp lại hoặc tiến trình.
5. Góc dưới phải là một huy hiệu tròn nhỏ nền trắng, chứa logo chính thức của ngôn ngữ, công cụ hoặc công nghệ mà video nói đến (gọi đúng tên logo trong prompt). Nếu chủ đề không gắn với logo nào thì dùng một biểu tượng đơn giản gợi đến chủ đề.
6. Nếu nội dung có tính so sánh/đối lập, vật thể bên phải có thể chia đôi để thể hiện hai vế, chữ tiêu đề vẫn ở bên trái.

## MÀU SẮC
Nền tối và tối đa 2 màu nhấn: một màu neon lạnh cho chữ tầng 1 và điểm nhấn chính, một màu ấm cho chữ tầng 2. Ưu tiên lấy màu nhấn từ phong cách hình của video dưới đây, nếu màu đó đủ sáng trên nền tối:
{{visual_style}}

## CẤM
- Không người thật, không người nổi tiếng, không khuôn mặt.
- Không watermark; không logo nào ngoài logo trong huy hiệu góc dưới phải.
- Không thêm chữ nào khác ngoài hai tầng tiêu đề và dòng chữ ngắn trong vật thể trung tâm.

## KHÁN GIẢ
{{audience}}

## GHI CHÚ CỦA CREATOR
{{note}}

## OUTPUT
Chỉ trả lời bằng ĐÚNG MỘT đoạn prompt sinh ảnh tiếng Anh (chữ hiển thị trong ảnh giữ nguyên ngôn ngữ của tiêu đề), không giải thích, không bọc trong code block. Cuối prompt thêm: "16:9 aspect ratio, 1280x720, YouTube thumbnail, dark background, neon glow, high contrast, crisp sharp typography, clean composition".`

// DeliveryMetadataReply is the AI's metadata as read from its reply.
type DeliveryMetadataReply struct {
	Title       string   `json:"title"`
	Description string   `json:"description"`
	Tags        []string `json:"tags"`
}

// ParseDeliveryMetadataReply reads the AI's metadata: an object with a
// non-empty title, a description and a list of tags, with no other key. Text
// is trimmed, a leading "#" of a tag is dropped and empty tags are left out;
// whether YouTube takes the result is judged by DeliveryMetadataBlockers, as
// for the Creator's own text. Anything else is ErrUnreadableReply.
func ParseDeliveryMetadataReply(raw []byte) (DeliveryMetadataReply, error) {
	unreadable := func(format string, args ...any) (DeliveryMetadataReply, error) {
		return DeliveryMetadataReply{}, fmt.Errorf("%w: %s", ErrUnreadableReply, fmt.Sprintf(format, args...))
	}
	var r DeliveryMetadataReply
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&r); err != nil {
		return unreadable("cần object {title, description, tags}: %v", err)
	}
	r.Title, r.Description = strings.TrimSpace(r.Title), strings.TrimSpace(r.Description)
	if r.Title == "" {
		return unreadable("title trống")
	}
	tags := make([]string, 0, len(r.Tags))
	for _, t := range r.Tags {
		if t = strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(t), "#")); t != "" {
			tags = append(tags, t)
		}
	}
	r.Tags = tags
	return r, nil
}

// ParseThumbnailPromptReply reads the AI's image prompt: the reply text with
// a code fence around it removed and its lines kept. An empty one is
// ErrUnreadableReply.
func ParseThumbnailPromptReply(content string) (string, error) {
	text := strings.TrimSpace(content)
	if strings.HasPrefix(text, "```") {
		text = strings.TrimPrefix(text, "```")
		if i := strings.Index(text, "\n"); i >= 0 {
			text = text[i+1:]
		}
		text = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(text), "```"))
	}
	if text == "" {
		return "", fmt.Errorf("%w: không có prompt sinh ảnh", ErrUnreadableReply)
	}
	return text, nil
}
