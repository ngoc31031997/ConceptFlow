# ADR-0062: Bước 15 không vẽ; chốt chép code và ảnh của tài nguyên ra bộ file cố định

## Status
Proposed (chờ Creator duyệt cùng design CR-140). Hướng đã được Creator chốt ngày 06/12/2026 qua câu hỏi và mockup.

## Date
2026-12-06

## Stage
Application Design (CR-140)

## Context
Pipeline của Creator đặt bước 15 "Sản xuất hình" là nơi hoàn thiện asset thành file thật. Trong app, tài nguyên là component tsx do AI vẽ ở bước 11, nằm trong `project_assets.code` ở rendering. Mỗi tài sản chỉ giữ code và ảnh của phiên bản hiện tại. Những tài nguyên đó đã được duyệt và dùng cho khung storyboard (11), manifest (12, có `render.code_version`), motion-spec (13) và animatic (14), và các bước này đều đã chốt. Bước 16 cần một bộ file cố định, không đổi khi ai đó vẽ lại ở bước 11.

## Options Considered
### Option A: bước 15 chỉ kiểm + Creator hoàn tất; vẽ lại ở bước 11; chốt chép file
- **Là gì:** visual-service kiểm code hiện tại so với manifest, motion-spec, storyboard và visual-concept. Creator bấm Hoàn tất theo từng phiên bản. Khi chốt, rendering chép code và ảnh ra `asset-production/v{n}/`.
- **Điểm mạnh:** một nơi vẽ duy nhất; không có hai bản code của cùng một tài sản; bước 16 có file thật, cố định.
- **Đánh đổi:** sửa tài nguyên phải chốt lại chuỗi 11 → 14.

### Option B: bản sản xuất riêng ở bước 15
- **Là gì:** vẽ lại ở bước 15 tạo phiên bản sản xuất riêng, không đụng bản đã dùng ở 11–14.
- **Đánh đổi:** hai luồng vẽ; animatic đã duyệt không còn khớp hình cuối.

### Option C: vẽ lại ghi đè `project_assets` từ bước 15
- **Đánh đổi:** như A về chuỗi chốt lại, nhưng có thêm luồng vẽ thứ hai.

### Chủ tài liệu
- **C1:** visual-service làm chủ (cùng DB với manifest, motion-spec, animatic); rendering chỉ kiểm code và ghi file.
- **C2:** rendering làm chủ (như trang backend 05/12).

## Decision
Option A với C1 (Creator chốt 06/12/2026). Ô "Đúng ngôn ngữ hình" đạt khi máy kiểm (luật style, bảng màu) không có lỗi **và** Creator đã bấm Hoàn tất.

## Rationale
Animatic là thứ Creator duyệt tiền kỳ, nên hình trong video phải đúng là hình đã duyệt. Giữ một nơi vẽ (bước 11) bảo đảm điều đó. Visual-service đã có đủ input trong DB của mình và đã giữ mẫu `_versions` (ADR-0060). Rendering là nơi có code và luật style, nên kiểm code và chép file ở đó.

## Consequences
- **Tích cực:** `file_path` trỏ file thật, không bao giờ sửa; bước 15 không có prompt hay lượt AI; Hoàn tất gắn với phiên bản, nên vẽ lại tự bắt xem lại.
- **Tiêu cực / chấp nhận:** sửa một tài nguyên phải chốt lại 11 → 14 và duyệt lại animatic; rendering có thêm hai route nội bộ (`production-check`, `snapshot`); trang backend 05/12 (rendering làm chủ bước 15, bảng `asset_production`) không còn đúng cho bước 15.
