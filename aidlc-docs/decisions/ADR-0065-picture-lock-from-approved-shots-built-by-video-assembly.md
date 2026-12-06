# ADR-0065: Picture lock bước 18 ghép mọi shot đã duyệt theo timeline tất định, do video-assembly dựng; chuyển cảnh căn giữa ranh giới

## Status
Proposed (chờ Creator duyệt cùng design CR-143). Nguồn lời dẫn chính thức đã chốt N1 (2026-12-06, Creator; Decision §5).

## Date
2026-12-06

## Stage
Application Design (CR-143, bước 18 Dựng & compositing)

## Context
Bước 18 nhận các mp4 shot của bước 16 (không âm thanh, không chuyển cảnh, render đúng `duration_seconds` của motion-spec, không có khung dư) và quyết định duyệt từng shot của bước 17 (`approved_shots`). Mẫu Creator cho bước này: input "shot đã duyệt, voice-over chính thức, thứ tự shot", output `edit-project/` và `picture-lock-v1.mp4`, hoàn thành khi "hình ảnh chạy liên tục và cấu trúc dựng được duyệt".

Theo ADR-0063, tài liệu `edit-manifest` thuộc visual-service (ADR-0060, không event); service thực thi chỉ dựng và báo qua orchestrator (ADR-0061). Còn phải quyết:

1. Shot không được duyệt ở bước 17 thì làm gì.
2. Thứ tự, thời lượng, chuyển cảnh lấy từ đâu và Creator được đổi gì.
3. `fade`/`dissolve` đặt thế nào khi shot không có khung dư.
4. Nguồn lời dẫn chính thức.

Đã kiểm: animatic (bước 14) căn chuyển cảnh giữa ranh giới và giữ tổng thời lượng (`ffmpeg_animatic.py`); motion-spec cho `transition_out.duration_seconds` tự do (> 0, ≤ shot), không cố định 0,5 s như mockup giả định; hệ thống chỉ có giọng từng câu của bước 6 (ADR-0040, bước 14 gọi là "giọng tạm") và TTS theo cảnh của luồng cũ; không có nguồn nào được gọi là lời dẫn chính thức.

## Options Considered

### Shot không được duyệt
- **S1: chặn dựng và chốt** cho tới khi mọi shot của animation-production ghim đều được duyệt.
  - Strengths: picture lock chỉ có hình đã duyệt (đúng mẫu); thời lượng và mốc lời dẫn giữ nguyên.
  - Trade-offs: một shot lỗi giữ cả bước 18; bỏ hẳn shot phải làm ở bước 11/13.
- **S2: bỏ qua shot**, nối các shot còn lại.
  - Trade-offs: các shot sau dời sớm, lời dẫn lệch, câu trong shot bị bỏ mất; không còn là nhịp đã duyệt.
- **S3: thay bằng khung storyboard.**
  - Trade-offs: "picture lock" chứa hình chưa sản xuất.

### Thứ tự, thời lượng, chuyển cảnh
- **T1: thứ tự và thời lượng theo motion-spec (không đổi ở bước 18); chuyển cảnh mặc định từ `transition_out`, Creator đổi được kiểu/thời lượng, có cảnh báo.**
  - Strengths: đúng nhịp đã duyệt ở animatic; vẫn chỉnh được chỗ nối khi thấy video thật.
  - Trade-offs: không cắt in/out, không đổi thứ tự ở bước 18.
- **T2: dựng tự do như NLE** (đổi thứ tự, cắt in/out).
  - Trade-offs: lệch lời dẫn và tổng thời lượng đã duyệt; cần luật đồng bộ lại.

### Đặt `fade`/`dissolve` dài `d`
- **F1: căn giữa ranh giới, giữ khung cuối của shot trước và khung đầu của shot sau thêm `d/2`** (ffmpeg `tpad` clone + `xfade`).
  - Strengths: mọi shot bắt đầu đúng giây như animatic; tổng thời lượng và mốc lời dẫn không đổi; không đổi bước 16.
  - Trade-offs: có `d/2` khung đứng mỗi bên trong lúc hoà.
- **F2: hoà trong `d` cuối của shot trước** (giả định mockup).
  - Trade-offs: shot sau phải bắt đầu sớm `d` (phim ngắn đi `d` mỗi chỗ nối, lời dẫn lệch) hoặc kéo dài không có hình.
- **F3: bước 16 render thêm khung dư hai đầu shot.**
  - Strengths: hoà bằng chuyển động thật.
  - Trade-offs: đổi contract và bộ dựng CR-141; bộ dựng phải ngoại suy chuyển động ngoài khoảng action.

### Nguồn lời dẫn chính thức
- **N1: giọng từng câu của bản kịch bản đã chốt** (`voice-lines/ensure`, cùng file với animatic). **Đã chọn.** Căn cứ: CR-072 câu 7 Creator chọn B ("chạy TTS sớm bằng giọng chính thức, bước sau dùng lại file"); ADR-0040.
- **N2: lượt TTS "bản cuối" riêng** (giọng/engine khác). Thời lượng lệch nhịp đã chốt. Bị loại: tràn shot/khoảng lặng, thêm lệnh tts và orchestrator, chưa có yêu cầu.
- **N3: Creator tải lên file thu âm.** Không có mốc câu; cần căn. Bị loại: nhịp phụ thuộc người đọc, thêm route upload, chưa có yêu cầu.

## Decision
1. **S1**: shot không duyệt chặn dựng và chốt (`ED-NOT-APPROVED`).
2. **T1**: timeline tất định theo motion-spec; Creator chỉ đổi chuyển cảnh (`ED-TRANSITION-EDITED` cảnh báo); không đổi thứ tự, không cắt in/out ở v1.
3. **F1**: chuyển cảnh căn giữa ranh giới, giữ khung `d/2` mỗi bên; tổng thời lượng không đổi.
4. Dựng: visual-service tính kế hoạch → orchestrator `POST /internal/v1/projects/{id}/picture-lock` → video-assembly `assemble_picture_lock` (queue có sẵn `video_assembly.commands`) → `picture_lock_assembled` / `picture_lock_assembly_failed` → visual-service `…/edit/builds/{n}/result`. Mỗi bản dựng một thư mục `/shared/{id}/edit/v{n}/b{b}/` (`picture-lock-v{n}.mp4`, `voiceover-v{n}.wav`, `edit-project/timeline.json`), không ghi đè; chốt không chép file. Creator phải duyệt đúng bản dựng hiện tại trước khi chốt. Bảng `edit_manifest_versions`, con `edit_timeline` (kết quả dựng ghi trạng thái từng clip), nhật ký `edit_builds`; không event, không outbox của tài liệu.
5. **Nguồn lời dẫn: N1** (Creator chốt 2026-12-06): giọng từng câu của bước 6 qua `voice-lines/ensure` với bản kịch bản motion-spec ghim. Lý do: khớp animatic tuyệt đối (cùng file, mốc câu không đổi), ít việc nhất. Hệ quả: cách gọi "giọng tạm" ở bước 14 trong ADR-0061 được điều chỉnh thành "giọng đọc" (ADR-0061 giữ nguyên như lịch sử; đổi nhãn UI ở task 143-T6); giới hạn mỗi câu một bản đọc của `voice_lines` áp cho cả bước 18; bước 19 (CR-144) lấy stem `voiceover-v{n}.wav` từ đây.

## Rationale
Bước 14 đã duyệt nhịp phim trên đúng thứ tự, thời lượng shot, chuyển cảnh và mốc lời dẫn của motion-spec. Giữ nguyên các thứ đó ở bước 18 là cách duy nhất để picture lock khớp nhịp đã duyệt mà không cần luật đồng bộ lại. F1 là cách đặt chuyển cảnh mà animatic đã dùng, nên Creator thấy cùng một nhịp ở hai bước; giá phải trả (khung đứng ngắn) nhỏ và được báo. Đường dựng qua orchestrator giữ visual-service không biết RabbitMQ và dùng lại ffmpeg, outbox, hàng đợi của video-assembly như animatic.

## Consequences
- **Positive**: picture lock tất định, dựng lại ra cùng video; truy được từ file về timeline và mọi bản input (`edit-project/timeline.json`); không đổi topology RabbitMQ; bước 16 không đổi.
- **Negative / Accepted Trade-offs**: một shot chưa duyệt giữ cả bước 18; khung đứng `d/2` khi hoà; mỗi lần dựng mã hoá lại cả phim và giữ một file đầy đủ tới khi xoá dự án; "Huỷ dựng" ở v1 chỉ bỏ kết quả, không dừng ffmpeg; orchestrator thêm một luồng lệnh ngoài saga; video-assembly phải không nuốt lệnh này khi dự án có lệnh huỷ bước saga.
- **Follow-ups**: đổi nhãn "giọng tạm" → "giọng đọc" ở bước 14 (143-T6); kiểm `voice-lines/ensure` trả đúng file của bản kịch bản ghim khi code; thêm `/shared/{id}/edit/` vào `docs/contracts/shared-artifacts.md` và `purge_project_artifacts` khi code; cân nhắc F3 (khung dư ở bước 16) nếu khung đứng thấy rõ.

## Related
- Contract: `docs/contracts/edit-manifest-v1.md`.
- Design: `aidlc-docs/construction/plans/cr-143-edit-manifest-design.md`.
- ADR-0040, ADR-0060, ADR-0061, ADR-0063, ADR-0064.
