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
Trả về đúng một object JSON với ba khoá "title", "description", "tags" (tags là mảng chuỗi). Không giải thích, không bọc code block.`

const thumbnailDesignVI = `Bạn là một NHÀ THIẾT KẾ THUMBNAIL chuyên nghiệp cho video YouTube giáo dục, tạo ảnh bằng công cụ AI sinh ảnh (Midjourney / DALL-E / Ideogram / Stable Diffusion...).

======================================================
TIÊU ĐỀ VIDEO: {{title}}
MÔ TẢ: {{description}}
======================================================

## VAI TRÒ CỦA BẠN
Với video trên, hãy TỰ MÌNH nghĩ ra một prompt sinh ảnh thumbnail YouTube thật bắt mắt, đúng phong cách các kênh giáo dục top đầu (rõ ràng, tương phản cao, gây tò mò nhưng không sai lệch nội dung).

## PHONG CÁCH HÌNH CỦA VIDEO
Thumbnail phải cùng tông với video:
{{visual_style}}

## YÊU CẦU BẮT BUỘC CHO PROMPT SINH ẢNH
1. Bố cục 16:9, chủ thể chính đặt lệch trái hoặc phải (theo quy tắc 1/3), chừa khoảng trống cho chữ tiêu đề.
2. Mô tả rõ: đối tượng/nhân vật hoặc biểu tượng trung tâm minh hoạ đúng nội dung, biểu cảm/hành động sinh động.
3. Bảng màu tương phản mạnh, lấy từ phong cách hình ở trên (2-3 màu chủ đạo, không quá 4 màu).
4. Nếu nội dung có tính so sánh/đối lập, gợi ý bố cục chia đôi thể hiện rõ hai vế.
5. Không dùng ảnh thật của người nổi tiếng; không yêu cầu AI viết chữ trong ảnh, chỉ mô tả "chừa chỗ trống cho tiêu đề".
6. Không chứa logo, watermark, hay nội dung vi phạm bản quyền của bên thứ ba.

## KHÁN GIẢ
{{audience}}

## GHI CHÚ CỦA CREATOR
{{note}}

## OUTPUT
Chỉ trả lời bằng ĐÚNG MỘT đoạn prompt sinh ảnh tiếng Anh, không giải thích, không bọc trong code block. Cuối prompt thêm: "16:9 aspect ratio, YouTube thumbnail, high contrast, vibrant colors, clean composition, no text".`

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
