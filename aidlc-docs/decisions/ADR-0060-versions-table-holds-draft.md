# ADR-0060: Bảng `<tài liệu>_versions` giữ cả bản nháp và các bản chốt

## Status
Accepted

## Date
2026-12-05

## Stage
Construction (CR-137, bước 13 Thiết kế chuyển động)

## Context
Các bước 8–12 của visual-service lưu bản nháp trong bảng chung `review_units` (một dòng một phần: một unit, một beat, một tài sản) và bảng `<tài liệu>_versions` chỉ giữ các bản đã chốt. Cách này hợp với các bước duyệt từng phần.

Từ bước 13, mỗi tài liệu (motion-spec, animatic…) là một khối được duyệt một lần, sửa theo shot nhưng chốt cả tài liệu. Creator đã chốt quy ước cho bước 13–21: mỗi tài liệu có một service chủ, một bảng `<tài liệu>_versions` giữ `doc JSONB` nguyên khối và `input_refs` (các phiên bản input đã ghim).

## Options Considered
### Option A: Bản nháp ở `review_units`, bảng `_versions` chỉ giữ bản chốt
- Strengths: cùng khuôn bước 8–12.
- Trade-offs: phải chia tài liệu thành nhiều dòng rồi ghép lại mỗi lần đọc, chốt và xuất; trạng thái theo beat và bộ đếm action rải ra nhiều dòng; chốt phải chép dữ liệu sang bảng khác.

### Option B: Một bảng `_versions` giữ cả bản nháp (`status = 'draft'`) và các bản chốt
- Strengths: bản nháp và bản chốt cùng một hình dạng; chốt chỉ đổi `status` của dòng; xuất bản nháp hay bản chốt cùng một cách đọc; mở khoá là chép dòng chốt thành dòng nháp mới.
- Trade-offs: khác khuôn bước 8–12; cần ràng buộc tối đa một bản nháp mỗi dự án và cấm sửa dòng đã chốt.

## Decision
B. Bảng `motion_spec_versions` có khoá `(project_id, version)`, cột `status` (`draft`/`locked`), `doc`, `input_refs`, `creator_fields`, `next_action_seq`, `revision`, `note`, `locked_at`, `locked_by`. Chỉ mục duy nhất một phần `(project_id) WHERE status = 'draft'` giữ tối đa một bản nháp. Ghi bản nháp có điều kiện `revision` (khoá lạc quan). Code chỉ cập nhật dòng `draft`; dòng `locked` không bị sửa.

Không có event hay outbox khi chốt: bước sau ở cùng service so `input_refs` với bản chốt mới nhất khi đọc.

## Rationale
Tài liệu bước 13 trở đi được duyệt nguyên khối; giữ nó nguyên khối từ nháp đến chốt bỏ được bước ghép và chép, và cho một nơi duy nhất để đọc mọi phiên bản.

## Consequences
- **Positive**: một bảng, một hình dạng tài liệu; chốt và mở khoá là thao tác trên một dòng.
- **Negative / Accepted Trade-offs**: visual-service có hai khuôn lưu trữ (bước 8–12 và bước 13 trở đi). Không có trạng thái duyệt theo phần; trạng thái theo beat nằm trong `input_refs.beats`.
- **Follow-ups**: các bước 14–21 dùng cùng khuôn.

## Related
- Contract: `docs/contracts/motion-spec-v1.md`.
- Design: `aidlc-docs/construction/plans/cr-137-motion-planning-design.md` §6.
