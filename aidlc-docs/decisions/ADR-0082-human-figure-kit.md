# ADR-0082: Người dựng một lần trong kit (`<Person>` 3 góc, nhiều dáng); AI chỉ chọn tham số và vẽ trang phục theo chỗ gắn

## Status
Accepted (Creator duyệt trước thiết kế 2026-12-20, hình mẫu đã chốt). Thiết kế chi tiết: `aidlc-docs/construction/plans/cr-163-human-character-kit/design.md`.

## Date
2026-12-20

## Stage
Application Design (CR-163, kit vẽ của rendering; bước 11 Tài sản)

## Context
Tài sản dự án loại `human` ở bước 11 do AI viết thành component TSX (props `angle`, `state`). Hôm nay AI tự dựng người bằng `<Rig skeleton="humanoid">` và tự vẽ thân, đầu, mặt cho từng góc và từng trạng thái (ví dụ FallingPerson). Kết quả: tỉ lệ người khác nhau giữa các tài sản và giữa các góc, mặt và tay chân lệch phong cách kênh, mỗi lần vẽ lại là một người khác, và số hình con tối thiểu (S4) đẩy AI vẽ thêm chi tiết vô nghĩa. `<Person>` có sẵn trong kit chỉ vẽ được góc thẳng, và không có cách mặc trang phục khác ngoài áo thường.

Creator đã chốt một hình mẫu người có xương, 3 góc (thẳng, ba phần tư, nghiêng), dáng trôi, kéo giãn, và một bộ phi hành gia dựng trên cùng xương.

## Options Considered
- **A (chọn): người dựng một lần trong kit, trang phục theo chỗ gắn.** Viết lại `<Person>` theo hình mẫu: `view` (3 góc), 14 dáng cũ + `float` ở mọi góc, `stretch` cho mọi dáng; kit chỉ làm sẵn áo thường; AI mặc trang phục mới bằng `<Wear slot view side layer replace>` con của `<Person>`, mỗi mảnh gắn vào một xương nên đi theo mọi dáng. Tài sản `human` bắt buộc dựng từ `<Person>`.
  - Strengths: mọi người trong mọi video cùng một tay vẽ, cùng tỉ lệ, đúng ở 3 góc; dáng, chu kỳ, IK, cầm vật đã kiểm một lần; AI chỉ chọn tham số và vẽ vài mảnh trang phục, ít chỗ sai hơn; máy kiểm đọc được (có `<Person`, mảnh `<Wear>` đúng chỗ gắn, đủ góc).
  - Trade-offs: chỉ có 3 góc (chưa có sau lưng, từ trên); chủ đề cần dáng lạ ngoài 15 dáng phải chờ kit thêm; mảnh trang phục vẽ sai khung toạ độ chỉ thấy ở ảnh xem trước.
- **B: làm sẵn nhiều bộ trang phục trong kit** (phi hành gia, bác sĩ, công nhân…).
  - Trade-offs: không bao giờ đủ cho mọi chủ đề của kênh; mỗi bộ là code kit phải duyệt; Creator đã chọn chỉ làm sẵn áo thường.
- **C: giữ cách cũ, chỉ cải thiện prompt** để AI tự dựng người tốt hơn.
  - Trade-offs: không giải quyết người khác nhau giữa các lần vẽ và giữa các góc; mỗi tài sản vẫn hàng trăm dòng tự vẽ thân.

## Decision
1. `<Person>` viết lại trong `src/conceptflow-mini/person.tsx` (re-export từ `illustration.tsx`): `view` = `front` | `three_quarter` | `side` (hai góc sau quay mặt sang phải, quay trái bằng `flip`), `pose` = 14 dáng cũ + `float`, `stretch` 0..1, `ground`, `shoe`; mọi prop cũ giữ nghĩa; hộp giữ 260×420 (bust 260×234).
2. Dáng nghỉ của mỗi góc là dáng đứng của hình mẫu, nên bảng góc thẳng giữ đúng `HUMANOID_POSES`; bảng góc ba phần tư và nghiêng ở `HUMANOID_VIEW_POSES` của `skeleton.tsx`, `RigMotion.view` chỉ dùng cho bộ xương `humanoid`.
3. Kit chỉ làm sẵn áo thường (`shirt`, `coat`, `dress`). Trang phục khác do AI vẽ bằng `<Wear>` theo 13 chỗ gắn (`head`, `hair`, `back`, `torso`, `hips`, `hipHem`, `upperArm`, `foreArm`, `wrist`, `hand`, `thigh`, `shin`, `foot`), thêm hay thay lớp làm sẵn, theo góc và bên; kit đặt mảnh vào xương, lo thứ tự vẽ và làm tối bên xa.
4. Số liệu thân người (khớp từng góc, độ dài, bán kính) có một nguồn `person-body.json`, TS dùng để vẽ, Python dùng để sinh bảng toạ độ trong prompt bộ vẽ; danh sách góc, dáng, chỗ gắn nằm ở `vocabulary.ts`.
5. Máy kiểm: tài sản `human` phải có `<Person` (H1), không tự dựng `<Rig skeleton="humanoid">` (H2), không khai góc ngoài 3 góc (H3); `<Wear>` nằm trong `<Person>` (W1), `side` chỉ ở tay chân (W2), đủ góc đã khai (W3), cảnh báo mảnh một hình cho mọi góc (W4); không áp số hình con (S4) và màu chính qua `color` (S12) cho code bọc `<Person>`; `<Person view={angle}>` thoả G1, `<Person>` thoả P2 và lo các bộ phận cử động là bộ phận cơ thể (P1).
6. Màu da và tóc là màu tự nhiên; màu trang phục mới lấy theo bảng màu.

## Rationale
Một người có xương dựng và duyệt một lần là cách duy nhất để mọi người trong kênh trông như cùng một tay vẽ ở mọi góc và mọi dáng; giống lý do kit có sẵn hình (`<Tooth>`, `<Person>` cũ): AI chọn tham số thì ổn định hơn AI tự vẽ. Trang phục là phần thật sự đổi theo chủ đề, nên để AI vẽ, nhưng gắn theo xương để nó không phá dáng và góc. Giữ bảng góc thẳng cũ và hộp cũ để cảnh, hình thư viện và tài sản đang có không đổi chỗ.

## Consequences
- **Positive**: người đồng nhất giữa tài sản, góc và lần vẽ lại; code tài sản người ngắn (chọn tham số + vài mảnh); dáng trôi và kéo giãn có sẵn cho chủ đề vũ trụ; máy kiểm bắt được tài sản người tự dựng.
- **Negative / Accepted Trade-offs**: chưa có góc sau lưng và từ trên cho người (H3 chặn, Creator bỏ góc ở bước 11); tài sản `human` đã vẽ theo cách cũ bị máy kiểm báo lỗi cho tới khi Creator vẽ lại; bảng góc ba phần tư và nghiêng là giá trị thiết kế, có thể phải chỉnh khi xem ảnh; prompt bộ vẽ dài thêm.
- **Follow-ups**: thêm góc `back` cho `<Person>`, hoặc để bước 11 (visual-service) chỉ đề xuất 3 góc cho loại `human`; thêm dáng khi chủ đề cần.
