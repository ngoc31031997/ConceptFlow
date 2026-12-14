# CR-149 — Bước 13 viết luôn tham số chuyển động, bước 16 chỉ kiểm và render

Trạng thái: Creator đã trả lời Q1–Q6 (2026-12-13, qua `/analyze`), xem [`cr-149-requirement-questions.md`](cr-149-requirement-questions.md) và mục «Quyết định». Nhánh `feature/cr-149-motion-params-at-step-13`.

## Vấn đề

Một hành động chuyển động hiện được AI viết qua **hai lượt ở hai bước**:

| Bước | Vai AI | Lượt | AI viết gì cho một hành động |
|---|---|---|---|
| 13 Thiết kế chuyển động | `motion_spec_beat` | mỗi beat một lượt | loại, tài sản đích, bộ phận, giây bắt đầu–kết thúc, easing, trạng thái đích, mô tả bằng lời («nhân vật di chuyển về phía hố đen») |
| 16 Sản xuất animation | `shot_timeline` | mỗi shot một lượt | tham số số học của chính hành động đó (`to_position: center`, `arc: 0`) và chỗ đặt tài sản khung chưa đặt (`extra_placements`) |

Số liệu dự án 335da643 (67 unit, 71 shot): bước 13 có 38 lượt AI, bước 16 có **129 lượt AI** (82 lượt chạy, 64 áp dụng) chỉ để đổi mô tả bằng lời thành số. Mỗi shot ở bước 16 lại là một vòng xem trước, áp dụng, rồi tự gửi render; 53 bản render bị huỷ vì AI chạy lại cùng shot.

Lượt bước 13 đã có đủ đầu vào để chọn tham số: bố cục khung storyboard của từng shot (vị trí, góc, trạng thái của chủ thể và vật chính), bộ phận và điểm xoay, trạng thái, trạng thái đầu và cuối do chính nó viết. Lượt bước 16 không biết thêm điều gì ngoài từ vựng vị trí và bảng tham số.

## Mục tiêu

- Một lượt AI theo beat ở bước 13 viết trọn hành động: ý đồ, thời gian **và** tham số, cùng chỗ đặt tài sản mà khung chưa đặt.
- Bước 16 không cần AI cho shot bình thường: vào bước là timeline đã đủ, chỉ còn kiểm và render.
- Lỗi dựng (hai hành động chồng nhau, tài sản chưa được đặt, vị trí đã có người, hành động bộ dựng chưa làm được) được thấy và sửa ở bước 13, trước khi chốt, không phải đợi tới bước 16.

## Yêu cầu chức năng

**FR-1. Tài liệu motion-spec có tham số.**
- Mỗi `actions[]` thêm `params`: object theo đúng bảng tham số hiện có của bước 16 (`translate`, `scale`, `rotate`, `fade_in`, `fade_out`, `deform`, `state_change`; cột cả tài sản và cột bộ phận). Cùng khoảng cho phép, cùng mặc định.
- Mỗi `shots[]` thêm `extra_placements`: `[{asset_id, position, angle, state}]`, cùng luật bước 16.
- Lên schema `"1.1"`. Bản chốt `"1.0"` đọc ra với `params` rỗng và `extra_placements: []`, không chuyển đổi.

**FR-2. Lượt AI bước 13 trả tham số.**
- Prompt `motion_spec_beat` thêm: sân khấu, từ vựng vị trí, bảng tham số (cùng chữ do `shot_timeline_vocabulary.go` sinh), các vị trí còn trống của khung, cách bộ dựng chạy. Lời chính xác soạn riêng để Creator duyệt trước khi sửa seed.
- Lượt sửa một shot (`/shots/{shot}/fix`) cũng trả tham số.
- Sửa tay ở bước 13: `params` của từng hành động và `extra_placements` sửa được như các trường khác và thành trường của Creator.
- Đổi loại hay bộ phận của một hành động thì `params` cũ của nó bị bỏ (không còn hợp loại mới).

**FR-3. Kiểm tham số ở bước 13.**
- Kiểm hình dạng và khoảng bằng chính `ValidateTrackParams` / `ValidateTimeline` của bước 16.
- Các luật dựng của bước 16 chạy ở bước 13 thành mục máy kiểm của motion-spec: chồng thuộc tính, hành động bộ dựng chưa làm được, đích chưa được đặt, vị trí đã có tài sản, tâm ra ngoài khung, đổi sang chính trạng thái đang có. Mức lỗi hay cảnh báo giữ như bước 16. Reply có tham số sai: theo Q6.

**FR-4. Bước 16 lấy tham số từ motion-spec.**
- Khi làm mới input, mỗi hành động có `params` ở motion-spec thì track của timeline nhận đúng `params` đó, và shot nhận `extra_placements` của motion-spec. Shot đủ tham số và không lỗi là `timeline_ready` ngay, không cần lượt AI.
- `input_hash` của shot đã tính trên hành động của motion-spec (trừ `description`); tham số nằm trong hành động nên đổi tham số ở bước 13 làm timeline bước 16 cũ (`AN-TIMELINE-STALE`) như hiện nay.
- Vai `shot_timeline` ở bước 16 vẫn còn, cho các hành động chưa có tham số (dự án cũ) và để sửa shot lỗi (Q2, Q4).

**FR-5. Render ở bước 16.** Áp dụng lượt AI chỉ lưu timeline; render gửi bằng nút «Render N shot» đã có (Q5).

**FR-6. Ảnh xem trước ở bước 13.** Xem trước lượt AI theo beat (và lượt sửa một shot) kèm ảnh khung cuối mỗi shot từ `timeline-check`; shot dựng lỗi hiện lỗi của bộ dựng thay cho ảnh (Q3).

## Quyết định (Creator, 2026-12-13)

| # | Quyết định |
|---|---|
| Q1 | Gộp vào bước 13: lượt `motion_spec_beat` (và lượt sửa một shot) trả `params` và `extra_placements`. |
| Q2 | Bước 16 sửa tham số tại chỗ được: tham số từ bước 13 hiện nhãn «từ bước 13»; sửa ở bước 16 là trường Creator của bước 16, motion-spec không đổi. AI bước 16 chỉ còn để sửa shot lỗi và điền hành động thiếu tham số. |
| Q3 | Xem trước lượt AI bước 13 có ảnh khung cuối của mỗi shot, dựng bằng `timeline-check` của rendering (không ghi gì). |
| Q4 | Dự án cũ: hành động chưa có tham số vẫn được AI bước 16 điền theo shot như hiện nay; không chuyển đổi dữ liệu. |
| Q5 | Render chỉ bắt đầu từ nút «Render N shot» đã có ở bước 16; áp dụng lượt AI bước 16 chỉ lưu timeline, không tự gửi render nữa. |
| Q6 | Reply bước 13 có `params` sai (khoá lạ, ngoài khoảng, sai kiểu): chỉ bỏ `params` của hành động đó, lưu tham số rỗng, máy kiểm báo lỗi kèm lý do AI sai và chặn chốt; phần khác của reply sai hình dạng vẫn bị từ chối cả reply như cũ. |

## Ngoài phạm vi

- Bước 14 vẫn dựng animatic từ khung tĩnh của storyboard; không render chuyển động ở bước 14.
- Bước 15, 17–21 không đổi.
- Không đổi bộ dựng shot của rendering và lệnh `render_shot`: payload giữ nguyên, chỉ nguồn của `params` đổi.
- Không đổi từ vựng vị trí và bảng tham số.

## Ảnh hưởng (sơ bộ, chi tiết ở bước thiết kế)

| Nơi | Thay đổi |
|---|---|
| visual-service bước 13 | domain motion-spec (schema 1.1, `params`, `extra_placements`), đọc reply, máy kiểm, prompt seed `motion_spec_beat`, desk/AI, sửa tay |
| visual-service bước 16 | làm mới input lấy tham số từ motion-spec; nhãn nguồn tham số; hàng đợi AI chỉ cho shot thiếu tham số hoặc có lỗi |
| web-gui | màn bước 13: xem và sửa tham số từng hành động, vị trí đặt thêm, máy kiểm mới; màn bước 16: nguồn tham số, nút render hàng loạt. Mockup trước khi code |
| llm-db | seed prompt `motion_spec_beat` đổi lời (Creator duyệt nguyên văn trước) |
| Hợp đồng | `docs/contracts/motion-spec-v1.md`, `animation-production-v1.md`; ADR mới cho việc chuyển tham số về bước 13 |
| rendering, orchestrator | không đổi |

## Phụ thuộc

Ngày 2026-12-13 không còn nhánh nào chưa merge vào `main` và không có worktree CR khác đang mở: không phụ thuộc, không chồng lấn.

## Dự án đang chạy

Dự án 335da643 đã chốt motion-spec v1 (schema 1.0, không có tham số) và đang ở bước 16. Nếu không mở lại bước 13, dự án này chạy bước 16 như hiện nay (Q4).
