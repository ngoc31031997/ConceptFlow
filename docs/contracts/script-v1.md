# Viết kịch bản: API của bước 6 (`/v1`) và đường đọc giọng từng câu

Bước Viết kịch bản (authoring-service) viết lời thoại cho từng beat đã duyệt, kiểm lời thoại và đưa từng câu đi đọc để nghe thử. Mọi đường dẫn công khai nằm dưới `/v1` (ADR-0008) qua api-gateway; chỉ thêm trường thì giữ `/v1`. Mã tương ứng: `services/authoring-service/internal/domain/script.go`, `internal/application/script_*.go`, `voice_lines.go`, `internal/adapters/http/script.go`; `services/orchestrator/internal/application/draft_voice.go`; `services/tts/application/synthesize_lines.py`.

## Đơn vị duyệt

| Kind | Key | Nội dung (`content`) |
|---|---|---|
| `script_beat` (bảng `project_script`: `lines` jsonb, `next_seq`, `status`, `creator_fields`, `redo_count`, `input_ref`, `input_sha`; khoá `project_id` + `beat_key`) | khoá của beat (`b1`, `b2`…) | `{lines:[{id,text,facts[],mine?}], next_seq}`; `mine` (bool, bỏ khi `false`) là câu Creator viết hay sửa tay; `id` là `<khoá beat>.<n>`, không dùng lại trong beat; `facts` là mã dữ kiện của câu |

Dựng từ `beat:{key}` (`input_ref`): beat đổi thì lời thoại của beat đó `stale`, beat khác giữ nguyên. Bước xong khi mọi beat có lời thoại và mọi `script_beat` đã duyệt (`status` của màn). Sửa, làm lại, duyệt qua API đơn vị chung: `PUT /v1/projects/{id}/units/script_beat/{key}` với `{"fields":{…}}`: `line:<id>` là chữ của câu (rỗng thì bỏ câu), `facts:<id>` là `"F01, F02"`, `add:<id>` thêm câu mới sau câu `<id>` (`add:start` thêm lên đầu; beat chưa có lời thoại có thể tự viết bằng đường này); `POST …/redo` (AI viết lại cả lời thoại của beat, đánh số câu tiếp tục); `POST …/approve` (cần có ít nhất một câu). Sửa xong beat về chờ duyệt và thành của Creator (`mine: ["lines"]`).

## Đường dẫn công khai

| Phương thức | Đường dẫn | Việc |
|---|---|---|
| GET | `/v1/projects/{id}/script` | Toàn màn: `status`, `beats_approved`, `beats[]` (`key`, `number`, `fn`, `title`, `goal`, `target_seconds`, `written`, `status`, `mine[]`, `stale`, `seconds`, `join`, `lines[]`), `checks[]` (`{ok,text}`: câu mở, câu kết, câu dài hoặc khó nghe, chỗ nối), `stats`, `target_label`, `in_range`, `voice_id` |
| POST | `/v1/projects/{id}/script/generate` | AI viết lời thoại cho các beat chưa có, lần lượt từng beat, mỗi beat đọc lời thoại của beat liền trước và sau; body `{"beat":"","note":""}` tuỳ chọn, `beat` chỉ định một beat (phải chưa có lời thoại); trả state |
| POST | `/v1/projects/{id}/script/suggest/{kind}/{line_id}` | AI gợi ý một câu thay (`kind` là `line` hoặc `join`, `line_id` như `b2.1`; không có body); trả `{"text":"…"}`, không lưu gì (áp dụng bằng sửa câu) |
| POST | `/v1/projects/{id}/script/speak` | Đưa câu vào hàng chờ đọc: `{"line_ids":["b1.1"]}`; câu đã có file đúng chữ và giọng thì bỏ qua; trả state |
| POST | `/v1/projects/{id}/script/replace` | Tìm và thay một từ trong lời thoại: `{"find","replace","field":"spoken"\|"text","match_case","apply"}`. Khớp nguyên từ (ký tự liền kề không phải chữ hoặc số). `field = spoken` ghi vào lời đọc (câu chưa có lời đọc riêng thì lời đọc lấy chữ hiển thị đã thay); `text` ghi vào chữ hiển thị. `apply = false` chỉ trả danh sách; `true` ghi mọi beat chưa duyệt, mỗi beat về chờ duyệt như một lần sửa tay. Beat đã duyệt không bị đổi, chỉ đếm. Trả `{"matches":[{"beat","line","before","after"}],"skipped_approved":[{"beat","lines"}],"applied"}`; `400` khi từ rỗng, `field` sai, hoặc có câu trống / không hợp lệ sau khi thay (khi đó không ghi gì) |
| POST | `/v1/projects/{id}/script/polish` | "Đọc lại cả bài": AI đọc cả bài một lượt và đề xuất từng thay đổi kèm lý do; body `{"note":""}` tuỳ chọn; qua lượt chạy, không lưu gì. `409` khi Beat sheet chưa duyệt hay có beat chưa có lời thoại, `400` khi bài vượt context của model, `502` khi trả lời không đọc được, `503` khi chưa có AI |
| POST | `/v1/projects/{id}/script/polish/apply` | Áp dụng các thay đổi đã chọn: `{"run_id":"…","line_ids":["b3.2"]}`; trả `{"applied":n,"skipped":[{"line_id","reason"}],"state":<như GET /script>}` |
| GET | `/v1/projects/{id}/audio/{file}` | Phát file giọng (`audio/wav`, có Range) từ `/shared/{id}/audio/`; chỉ tên dạng `b1-2_<12 hex>.wav` |

Mỗi câu trong `lines[]`: `id`, `text`, `facts[]`, `seconds`, `estimated` (true khi chưa có file giọng cho đúng chữ hiện tại, thời lượng tính theo tốc độ đọc), `flag` (`null` hoặc `{kind:"Câu dài"|"Khó nghe", msg}`) và `audio` (`{state:"none"|"pending"|"running"|"ready"|"failed", file?, error?}`). Câu sửa chữ hoặc đổi giọng về `none`. Cờ và kiểm chỉ cảnh báo, không chặn duyệt; **do máy tính** bằng bảng luật cố định (câu quá 28 từ; có ngoặc; chữ trộn số; số dài; chữ viết tắt in hoa; ký hiệu như `%`), AI chỉ viết gợi ý khi được hỏi.

Lượt AI nhận header `X-Operation-Id` và ghi nhận dưới kind `script_beat`. Model AI của bước là model Creator chọn cho bước ở khoá `story` của `PUT /v1/projects/{id}/authoring/models` (bước Kịch bản dùng lại khoá này); mặc định theo bước đặt ở Cài đặt · Model AI, khoá `story`.

## Lượt chạy AI (ADR-0052)

Lượt AI một-prompt của bước chạy qua lượt chạy có xem trước của authoring-service, `/v1/projects/{id}/ai-runs`, theo [`ai-runs-v1.md`](ai-runs-v1.md). Điểm dừng xem trước của từng lượt: `POST /units/script_beat/{key}/redo` (viết lời thoại beat chưa có, hoặc viết lại) → `{lines:[{id,text,spoken?,facts[]}], next_seq}` đúng như sẽ lưu; `POST /script/suggest/{kind}/{line_id}` → `{text}` (áp dụng không lưu gì, chỉ trả `{text}`). `POST /script/generate` (mọi beat chưa có lời thoại, mỗi beat đọc lời thoại đã lưu của beat trước) không đi qua lượt chạy: lưu ngay từng beat.

## Mã lỗi

| Mã | Khi |
|---|---|
| `400` | Sửa trường lạ, câu trống hoặc quá 600 ký tự, mã dữ kiện không có, mã câu không có; duyệt beat không có lời thoại; viết một beat đã có lời thoại; xin gợi ý cho câu không có cờ |
| `404` | Beat hoặc câu không có |
| `409` | Beat sheet chưa duyệt, hoặc project không còn là bản nháp |
| `502` | Câu trả lời của AI không đọc được (JSON hỏng, câu rỗng, trích dữ kiện lạ); không lưu gì |
| `503` | Chưa cấu hình AI (viết, gợi ý) hoặc chưa nối đường đọc giọng (`speak`) |

## Đường đọc giọng (ADR-0040, ADR-0041)

```
authoring-service  ─ POST /internal/v1/projects/{id}/draft-voice ─▶ orchestrator
orchestrator       ─ POST /internal/v1/authoring/{id}/voice-lines/claim ─▶ authoring-service   (lấy câu chờ đọc, đánh dấu running)
orchestrator       ─ synthesize_lines (RabbitMQ, routing key tts, qua outbox) ─▶ tts
tts                ─ ghi /shared/{id}/audio/{line}_{cache_key}.wav ─ lines_synthesized ─▶ orchestrator (orchestrator.events)
orchestrator       ─ POST /internal/v1/authoring/{id}/voice-lines/results ─▶ authoring-service
```

- `claim` là `POST` (không phải `GET …?pending=1`) vì nó đổi trạng thái: trả `{"lines":[{line_id,text,language,voice_id,ref}]}`. `ref` là hash chữ của câu lúc gửi, được trả lại nguyên trong kết quả; kết quả có `ref` không còn khớp chữ hiện tại của câu (Creator vừa sửa) bị bỏ.
- `results`: `{"lines":[{line_id,ref,audio_path,duration_seconds,cache_key,cache_hit,error}]}` → `204`. Mỗi câu hoặc có file, hoặc có `error`; không có cả hai là `400`. `fail`: `{"reason":"…"}` → `204`, đánh `failed` các câu đang `running` (lệnh không tới được tts).
- Câu `running` quá 2 phút không có trả lời được gửi lại ở lần xin đọc kế tiếp.
- Lệnh `synthesize_lines`: envelope có `event_type` cấp trên cùng; `payload = {event_type:"synthesize_lines", lines:[{line_id,text,language,voice_id,ref}]}`. Trả lời `payload = {event_type:"lines_synthesized", lines:[{line_id,ref,audio_path,duration_seconds,cache_key,cache_hit,error}]}` (`tts` gửi một message cho mỗi câu ngay khi đọc xong, `lines` chứa đúng câu đó; một câu hỏng mang `error` còn các câu khác vẫn được đọc), hoặc `{event_type:"lines_synthesis_failed", error_message}` khi cả lệnh hỏng. Lệnh bị dead-letter chỉ đánh hỏng các câu của nó, không chạm saga.
- Mã câu hợp lệ là `b<n>.<m>`; tts từ chối mã khác trước khi tạo tên file. Giọng rỗng dùng giọng mặc định của ngôn ngữ.
- Bước sau kịch bản (animatic, bước 14) dùng lại đường đọc này qua `POST /internal/v1/authoring/{id}/voice-lines/ensure`: đọc chữ của một bản kịch bản đã chốt, chỉ gửi câu chưa có file đúng chữ và giọng; xem [`animatic-review-v1.md`](animatic-review-v1.md).

## Đọc lại cả bài (`script_polish`)

Vai `script_polish` (khoá kênh và model như lượt viết lời thoại) nhận `{{topic}}`, `{{brief_language}}`, `{{target}}`, `{{brief}}`, `{{story}}`, `{{outline}}`, `{{script}}`, `{{machine_findings}}`, `{{open_findings}}`, `{{redo_note}}` và trả `{"changes":[{"line_id","text","spoken?","why"}]}`; `text` rỗng là bỏ câu; tối đa 40 thay đổi.

Luật kiểm (cùng hàm lúc xem trước và lúc áp dụng): mã câu phải có; câu `mine` không đổi; mỗi câu một thay đổi; chữ phải khác chữ cũ; mã dữ kiện của câu không đổi (bỏ câu chỉ khi mọi mã của nó còn ở câu khác và beat còn một câu); câu có `spoken` riêng chỉ đổi khi reply có `spoken`; chữ mới tối đa 600 ký tự. Thay đổi vi phạm không làm hỏng reply: nằm ở preview với `dropped: true` và `drop_reason`.

Điểm dừng xem trước của `POST /script/polish`: `{changes:[{line_id, beat, before, after, spoken, why, action:"edit"|"remove", dropped, drop_reason}]}`. `POST /script/polish/apply` đọc preview của lượt `run_id` (phải là lượt `ready` của đường `/script/polish` trong dự án này, không thì `409`), bỏ qua câu đã đổi từ lúc AI đọc hay nay là câu `mine`, sửa mỗi câu như một lần sửa tay (beat về chờ duyệt, ghi chú bàn giao thành `stale`, file giọng của câu mất hiệu lực) nhưng không đặt `mine`, rồi chuyển lượt sang `applied`. `line_ids` rỗng hay mã ngoài preview là `400`.

Vai `script_writer` nhận ngữ cảnh gọn: `{{facts}}` chỉ dữ kiện của beat đang viết (kèm `use`), `{{story}}` chỉ tóm tắt (câu hỏi trung tâm, câu trả lời cốt lõi, góc, đường dây, lời hứa), `{{beat}}` có `viewer_question`. Dữ liệu cũ: beat có `lines` trong `creator_fields` mà không câu nào có `mine` thì mọi câu của beat coi là của Creator. Chỉ thêm trường và route nên giữ `/v1`. Thiết kế: [design](../../aidlc-docs/construction/plans/cr-151-script-quality-design.md); quyết định: [ADR-0072](../../aidlc-docs/decisions/ADR-0072-script-quality-story-material-and-polish.md).
