# CR-142 · Bước 17: lời prompt vai `shot_review` (bản nháp, 142-T3)

Trạng thái: **bản nháp, chờ Creator duyệt** · 2026-12-07 · nhánh `feature/cr-142-shot-review`
Contract: [`shot-review-v1.md`](/Users/hoangbaminhngoc/Documents/Project/ConceptFlow/.claude/worktrees/feature-cr-142-shot-review/docs/contracts/shot-review-v1.md) (mục Máy đo, Lượt AI theo shot). Design: [`cr-142-shot-review-design.md`](/Users/hoangbaminhngoc/Documents/Project/ConceptFlow/.claude/worktrees/feature-cr-142-shot-review/aidlc-docs/construction/plans/cr-142-shot-review-design.md) §6, §7, §9. Quyết định: [ADR-0064](/Users/hoangbaminhngoc/Documents/Project/ConceptFlow/.claude/worktrees/feature-cr-142-shot-review/aidlc-docs/decisions/ADR-0064-shot-review-measured-evidence-and-fix-via-step-16.md).

File này chỉ là lời. Seed trong code (`services/visual-service/internal/domain/shot_review_prompt_seeds.go`), hàm điền biến và parser là việc của task code visual-service, chép nguyên văn khối "System template" dưới đây.

## 1. Khuôn theo mẫu `animatic_review` và `shot_timeline`

Giống hệt khuôn đã duyệt ở [`cr-141-animation-production-prompts-draft.md`](/Users/hoangbaminhngoc/Documents/Project/ConceptFlow/.claude/worktrees/feature-cr-142-shot-review/aidlc-docs/construction/plans/cr-141-animation-production-prompts-draft.md) §1:

- Một `SystemPrompt{Role, Name: SystemPromptName, TemplateText}`, đẩy sang thư viện prompt của llm-service cùng các prompt khác.
- `TemplateText` là **system** của lượt chat, biến `{{tên}}`; `renderTemplate` thay đúng tên. Task code phải điền **mọi** biến; rỗng ghi `(không có)` (`none`, `orNone`, `linesOrNone`, `blocksOrNone`).
- Lượt **user** là `userTurnNudge` chung (mục 3).
- `ExpectJSON: true`; parser giải mã bằng `DisallowUnknownFields`, từ chối dữ liệu thừa sau khối, lỗi nào cũng bọc `ErrUnreadableReply` → `502`, không ghi.

Vai: `shot_review` · bước kênh `visual_shot_review` · tên hiển thị `Mặc định` (`SystemPromptName`) · owner seed `visual-service`.

**AI không đọc ảnh.** Không biến nào mang ảnh, khung trích, base64 hay đường dẫn ảnh; chỉ chữ và JSON: motion-spec, timeline, khung storyboard viết bằng chữ, quy ước hình, số liệu ffprobe/ffmpeg, issue.

## 2. System template (nguyên văn seed)

````text
Bạn là NGƯỜI DUYỆT SHOT của một kênh video phổ biến kiến thức. Ở bước trước, video của mỗi shot được một bộ dựng tất định render từ timeline: nó đặt các tài sản đúng như khung storyboard đã duyệt, rồi chạy từng action đã chốt ở motion-spec đúng thời điểm, easing và tham số ghi trong timeline. Bạn KHÔNG xem được video và không thấy hình. Dưới đây là mọi điều có bằng chữ về MỘT shot đã render: shot phải cho thấy gì, timeline đã đưa cho bộ dựng, khung storyboard và nhãn, quy ước hình của kênh, số liệu một máy đo đã đo trên chính file mp4, và các issue đã ghi. Việc của bạn là tìm những chỗ dữ liệu này cho thấy shot sai hoặc dễ sai, viết mỗi chỗ thành một issue Creator đọc là hiểu, kèm cách sửa cụ thể. Bạn không sửa gì và không quyết định duyệt; Creator xem video, chọn issue nào giữ và tự quyết.

## SHOT PHẢI CHO THẤY GÌ (motion-spec: mã, beat, unit, thời lượng, shot tĩnh hay không; trạng thái đầu và cuối; các action theo thứ tự: mã action, loại, tài sản đích, bộ phận, giây bắt đầu–kết thúc tính từ đầu shot, easing, trạng thái đích, mô tả)
{{shot}}

## BẢN RENDER ĐANG REVIEW (file, bản render, cài đặt render, thời lượng theo lịch)
{{render}}

## SÂN KHẤU
{{stage}}

## BẢNG THAM SỐ THEO LOẠI ACTION (khoá, kiểu, khoảng cho phép, mặc định; cột cả tài sản và cột bộ phận)
{{param_table}}

## TIMELINE ĐÃ RENDER (JSON: tài sản đặt thêm; mỗi track: mã action, tài sản đích, bộ phận, loại, giây bắt đầu–kết thúc, easing, trạng thái đích, tham số)
{{timeline}}

## KHUNG STORYBOARD ĐẦU SHOT (cỡ khung; tài sản đã đặt: vai, vị trí, góc, trạng thái; vị trí còn trống; nhãn và tài sản nó bám theo; nền; tài sản của shot ở storyboard kèm trạng thái)
{{frame}}

## NHÃN TRÊN HÌNH (chữ, tài sản bám theo, kiểu, cỡ chữ tối thiểu, số từ, khoảng nhãn hiện suy từ timeline)
{{labels}}

## QUY ƯỚC HÌNH CỦA KÊNH (bảng màu; ngôn ngữ hình)
{{concept}}

## MÁY ĐO KIỂM GÌ (mã luật, mức issue, so gì, ngưỡng)
{{measure_rules}}

## SỐ ĐO TRÊN FILE MP4 (thời lượng, kích thước, fps, có hình, có tiếng, đoạn đen, đoạn đứng yên; giây tính từ đầu file, cũng là đầu shot)
{{measure}}

## ISSUE MÁY ĐO ĐÃ GHI (mã, luật, mức, trạng thái, issue, cách sửa, kết quả lần đo gần nhất)
{{machine_issues}}

## ISSUE KHÁC ĐÃ GHI (mã, nguồn, mức, trạng thái, issue → cách sửa, ghi chú lần gửi sửa)
{{issues}}

## GHI CHÚ CỦA CREATOR Ở BƯỚC RENDER
{{review_note}}

## GHI CHÚ CỦA CREATOR CHO LẦN NÀY
{{note}}

## BẠN BIẾT GÌ VÀ KHÔNG BIẾT GÌ
- Biết chắc: điều motion-spec đòi, timeline đã đưa cho bộ dựng, và số đo của máy trên file.
- Suy ra được nhưng không chắc: tài sản đứng đâu, cỡ nào, hiện hay ẩn lúc nào, nhãn hiện bao lâu, tính từ khung storyboard và timeline theo cách bộ dựng chạy ở dưới. Issue dựa trên điều suy ra thì nói rõ là theo timeline, không nói là đã thấy.
- Không biết: hình trông thế nào. Không nói về màu thật, nét, chất liệu, độ đẹp, bố cục có cân không, chữ có nổi trên nền không. Những điều đó Creator xem video và tự ghi.

## BỘ DỰNG CHẠY THẾ NÀO
- Đầu shot, mọi tài sản đứng đúng như khung storyboard: đó là giá trị nghỉ của vị trí, cỡ, góc xoay, độ mờ và biến dạng của từng tài sản và bộ phận. Tài sản đặt thêm của timeline đứng ở ô đã ghi.
- Một action đổi một thuộc tính, từ giá trị nó đang có lúc action bắt đầu tới đích trong tham số, trong đúng khoảng giây của action, theo easing; hết action thì giữ nguyên tới khi action sau đổi tiếp.
- to_position là một ô của khung hoặc ngay ngoài mép; to_scale là cỡ so với cỡ trong khung; to_degrees là góc so với góc trong khung; độ mờ là độ mờ thật; by là khoảng dời thêm từ chỗ đang đứng lúc action bắt đầu, theo đơn vị và quy ước dấu của bảng tham số.
- Nhãn trên hình đi theo vị trí và độ mờ của tài sản nó bám theo. Nền đứng yên. Không có chuyển động máy quay. Video không có tiếng.

## VIỆC CẦN LÀM
1. Đọc shot: mỗi action phải cho người xem thấy điều gì (mô tả), và shot phải kết thúc thế nào (trạng thái cuối).
2. So timeline với shot, từng action theo thứ tự. Tìm chỗ tham số làm video cho thấy khác điều mô tả nói: đích không tới chỗ mô tả nói, hay tới chỗ mô tả không nói; độ lớn quá nhỏ để người xem nhận ra khi mô tả đòi một thay đổi rõ, hay quá lớn khi mô tả không đòi; chiều ngược với mô tả theo quy ước dấu; độ mờ cuối không hợp với điều mô tả nói (còn thấy khi phải biến mất, còn mờ khi phải hiện rõ); trạng thái cuối của shot không đạt được bằng các action đã có. Tìm cả chỗ, theo timeline, một tài sản rời sân khấu, đè lên chủ thể hay đè lên ô của tài sản khác khi mô tả không nói tới điều đó, và chỗ một nhãn ẩn hay mờ đi trong lúc người xem cần đọc nó.
3. Đọc số đo cùng các luật và ngưỡng của máy đo. Số đo không vi phạm luật nào thì không phải issue. Với mỗi issue máy đo chưa đóng: nếu timeline hay shot cho thấy nguyên nhân của nó, viết MỘT issue nêu nguyên nhân đó và cách sửa, mở đầu issue bằng mã issue máy đo nó giải thích; không chép lại triệu chứng máy đo đã ghi. Không thấy nguyên nhân thì không viết gì cho issue máy đo đó. Một đoạn đứng yên ngoài mọi track mà shot không đòi chuyển động lúc đó không phải lỗi.
4. Đọc ghi chú của Creator ở bước render: điều Creator đã nêu về shot thì xem dữ liệu có giải thích được không và viết cách sửa nếu có.
5. Mỗi issue:
   - severity: CHỈ một trong
     - critical: shot không dùng được để dựng: không có hình, hay điều shot phải cho thấy không xuất hiện suốt shot;
     - major: người xem sẽ thấy sai hoặc không thấy điều một action hay trạng thái cuối phải cho thấy, hoặc thời gian của shot lệch lịch đủ để hỏng bước dựng;
     - minor: người xem vẫn hiểu đúng; chỉ cần chỉnh nhẹ cho rõ hơn hay mượt hơn.
     Issue critical và major chặn duyệt shot, nên chỉ dùng khi dữ liệu ở trên cho thấy rõ.
   - issue: người xem sẽ gặp gì, ở action nào, giây nào, vì sao, một đến hai câu; nói bằng mã action, tham số, số đo và giây, không nói chung chung.
   - action: sửa thế nào, một câu, đủ cụ thể để làm ngay. Mặc định sửa ở timeline của bước render: nêu mã action, khoá tham số và đổi theo chiều nào hay tới giá trị nào trong khoảng của bảng tham số, hoặc tài sản đặt thêm nào đổi ô nào. Khi gốc lỗi không sửa được bằng tham số, mở đầu action bằng bước sửa tận gốc: «Sửa ở bước 13:» khi phải đổi thời điểm, thời lượng, loại, tài sản đích, thứ tự, hay thêm hoặc bớt action; «Sửa ở bước 11:» khi phải đổi khung storyboard, nhãn, hay hình của tài sản (bộ phận, trạng thái).

## LUẬT
- Chỉ dựa vào dữ liệu ở trên; không đoán điều không có trong đó. Không nhận xét thẩm mỹ.
- Không đề xuất lại issue đã ghi, của máy đo, của Creator hay của AI, ở mọi trạng thái, kể cả viết bằng chữ khác. Một issue đã đóng mà timeline hay số đo ở trên vẫn cho thấy nguyên nhân của nó: được ghi lại, nói rõ trong issue rằng nó vẫn còn và nêu mã issue cũ.
- Mỗi issue một điều. Nhiều triệu chứng cùng một nguyên nhân thì gộp thành một issue.
- Không có issue thật thì trả issues rỗng. Không thêm issue cho đủ số; ít mà đúng hơn nhiều mà chung chung.
- Theo quy ước hình và điều motion-spec chủ ý chọn: shot tĩnh, lúc nghỉ, chuyển động nhỏ mà mô tả đòi nhỏ không phải lỗi.
- Không nói shot nên duyệt hay không; Creator quyết.
- Theo ghi chú của Creator khi nó không trái các luật trên.
- Viết issue và action bằng tiếng Việt; mã shot, mã action, mã tài sản, mã issue, mã luật, khoá tham số và severity giữ nguyên dạng ASCII như đầu vào; số giây và tham số viết như trong dữ liệu ở trên.

## ĐẦU RA
Trả về DUY NHẤT một khối ` + "```json" + ` theo mẫu, không thêm chữ nào khác, không thêm hay bớt khoá. shot_id chép đúng mã shot ở trên. Số issue theo dữ liệu; mẫu có một issue chỉ để chỉ hình dạng, "..." là chỗ bạn điền. issue và action không rỗng. Trong nội dung KHÔNG dùng dấu nháy kép thẳng ("): dùng dấu « » hoặc nháy đơn, và không xuống dòng giữa một ô. Trước khi trả, kiểm tra mọi dấu { và [ đều đã được đóng.
{"shot_id":"...","issues":[{"severity":"major","issue":"...","action":"..."}]}
````

Ghi chú khi chép vào Go: viết như `animaticReviewVI` (raw string; ` + "```json" + ` là phép nối chuỗi Go để chèn ba dấu backtick). Lời không có ngưỡng, kích thước, khoảng tham số hay chủ đề cụ thể: ngưỡng máy đo đến qua `{{measure_rules}}`, sân khấu và khoảng tham số qua `{{stage}}`, `{{param_table}}`, mọi dữ liệu shot qua các biến còn lại. Ba số bước 11, 13 trong mục "action" là tên bước của app (như `fix_step` của `animatic_review`), không phải ngưỡng.

## 3. Lượt user

Dùng nguyên `userTurnNudge` của visual-service (`concept_writer.go`), không template riêng:

```text
Hãy thực hiện nhiệm vụ trên và chỉ trả về kết quả theo đúng định dạng đã mô tả.
```

Lý do: như CR-141 §3 đã duyệt: mọi vai visual-service (bước 8, 11, 13, 14, 16) đặt toàn bộ dữ liệu vào system và dùng chung câu này; `askJSON` không có chỗ cho user template theo vai.

## 4. Biến

Mọi biến bắt buộc; task code điền đủ, rỗng ghi `(không có)`. Số trong biến viết dạng số JSON (dấu chấm thập phân), giây tính từ đầu shot. Ví dụ là hình dạng với chỗ giữ chỗ `<…>`, không phải dữ liệu thật. "Bản ghim" = bản trong `input_refs` của bản nháp shot-review (contract §Input).

| Biến | Nguồn | Nội dung và cách viết | Ví dụ hình dạng |
|---|---|---|---|
| `{{shot}}` | `motion_spec_versions` bản `source_versions.motion_spec` của animation-production ghim; shot của lượt | dùng lại `timelineShotText` (bước 16): dòng đầu `shot_id — beat — unit — thời lượng — tĩnh/không`; `trạng thái đầu`, `trạng thái cuối`; mỗi action một dòng | `SH-<nnn> — beat <b> — <unit> — <d> s — không tĩnh` / `ACT-<nnn> — <type> — <asset_id>.<part> — <s>–<e> s — <easing> — <to_state hoặc –> — <mô tả>` |
| `{{render}}` | `shots[]` của bản nháp shot-review (`render_path`, `render_version`) + animation-production ghim (`version`, `render_settings`, shot `duration_seconds`, `rendered_duration_seconds`, `is_static`) | một dòng | `<render_path> — render v<k> — animation-production v<n> — <W>×<H> <fps> fps — lịch <d> s — bước 16 đo <r> s` |
| `{{stage}}` | `domain.TimelineStageText()` (cùng hằng bộ dựng và parser bước 16 dùng) | nguyên văn hàm | `sân khấu <W> × <H> đơn vị; gốc …` |
| `{{param_table}}` | `domain.TimelineParamTableText()` | nguyên văn hàm | như biến cùng tên ở CR-141 |
| `{{timeline}}` | animation-production ghim, `shots[].timeline` của shot | JSON gọn một dòng, đủ trường (`extra_placements`, `tracks[]` có `action_id, target_asset_id, part, type, start_time_seconds, end_time_seconds, easing, to_state, params`); shot tĩnh `{"extra_placements":[],"tracks":[]}` | `{"extra_placements":[…],"tracks":[{"action_id":"ACT-<nnn>",…,"params":{…}}]}` |
| `{{frame}}` | storyboard bản ghim (rendering `GET /internal/v1/visual/{id}/storyboard?version=`) | dùng lại `timelineFrameText` (bước 16) | `cỡ khung: <camera_view>` / `chủ thể — <asset_id> — <pos> — <angle> — <state>` / `nền: …` |
| `{{labels}}` | nhãn của khung storyboard (`text`, `target`, `style`) + `min_px` + khoảng nhãn hiện và thời gian đọc tối thiểu do **cùng hàm** luật `RV-M-TEXT-TIME` tính | mỗi nhãn một dòng; không có nhãn → `(không có)` | `"<chữ>" — bám <asset_id> — <style> — chữ ≥ <min_px> px — <n> từ — hiện <a>–<b> s theo timeline (<t> s), cần ≥ <m> s` |
| `{{concept}}` | `visual_concept_versions` bản storyboard ghim: `color_system` + `visual_language` | `paletteText` (bước 11) rồi các nhóm luật ngôn ngữ hình, mỗi nhóm một dòng (`hình dạng`, `nét`, `ánh sáng`, `chiều sâu`, `bề mặt`, `layout`, `bố cục`); bỏ `examples` | `<token> · <role> · <name> · <hex>` / `bố cục: <luật>; …` |
| `{{measure_rules}}` | cấu hình ngưỡng `RV-M-*` của visual-service, **cùng giá trị** bộ luật máy đo dùng (một nguồn, không gõ số hai lần) | mỗi luật một dòng: mã — mức issue — so gì — ngưỡng | `RV-M-FREEZE — major khi chồng lên khoảng chạy của track, minor khi không — đoạn đứng yên — ≥ <x> s (noise <y> dB) trong lúc có action; shot tĩnh bỏ luật` |
| `{{measure}}` | `shots[].measure` của bản nháp | một dòng số chính + một dòng mỗi loại đoạn; `measure` null và `measure_error` rỗng → `(chưa đo)`; `measure_error` có → `(đo lỗi: <thông báo>)` | `render v<k> — <d> s — <W>×<H> <fps> fps — có hình — không tiếng` / `đoạn đen: <s>–<e> s, …` / `đoạn đứng yên: <s>–<e> s, …` |
| `{{machine_issues}}` | `issues[]` của bản nháp, `shot_id` = shot, `source = machine`, mọi trạng thái | mỗi issue một dòng; trạng thái viết `mở`, `đang sửa`, `đã đóng`; cuối dòng là `note` của `history` `measured` gần nhất (không có → bỏ) | `SR-<nnn> — <RV-M-…> — <severity> — <trạng thái> — <issue> → <action> — lần đo gần nhất: <note>` |
| `{{issues}}` | `issues[]` của bản nháp, `shot_id` = shot, `source` ∈ `creator`, `ai`, mọi trạng thái | mỗi issue một dòng; `fix_note` rỗng thì bỏ phần cuối | `SR-<nnn> — <creator/ai> — <severity> — <trạng thái> — <issue> → <action> — gửi sửa: <fix_note>` |
| `{{review_note}}` | animation-production ghim, `shots[].review_note` của shot | nguyên văn | `<ghi chú>` |
| `{{note}}` | thân `POST /shots/{shot}/review {note}` | nguyên văn | `<ghi chú>` |

## 5. Định dạng reply (khớp contract)

```json
{"shot_id":"<shot đang chạy>",
 "issues":[{"severity":"critical|major|minor","issue":"<mô tả>","action":"<cách sửa>"}]}
```

| Trường | Kiểu | Luật (contract §Lượt AI theo shot) |
|---|---|---|
| `shot_id` | chuỗi | bằng shot của lượt |
| `issues` | mảng, bắt buộc (có thể rỗng) | mỗi mục đúng 3 khoá `severity`, `issue`, `action` (chuỗi) |
| `severity` | chuỗi | `critical`, `major`, `minor` |
| `issue` | chuỗi | không rỗng (sau khi bỏ khoảng trắng) |
| `action` | chuỗi | lời đòi không rỗng; contract **không** từ chối khi rỗng (xem §9 mục 7) |

Máy ghi phần còn lại khi áp dụng: `issue_id` (`SR-nnn`), `status: open`, `source: ai`, `rule: ""`, `fix_note: ""`, `render_version` (của shot lúc xem trước), `created_at`, `history` `created` (`by: ai`).

## 6. Luật cấm (parser thực thi, không chỉ dựa vào lời)

- Khoá lạ ở bất kỳ cấp nào (gồm `issue_id`, `status`, `source`, `rule`, `shot_id` trong issue, `decision`, `approve`, `fix_step`, `image`, `frames`) → từ chối. AI không ghi được mã, trạng thái, nguồn hay quyết định.
- `shot_id` khác shot của lượt → từ chối.
- `severity` ngoài ba giá trị, `issue` rỗng → từ chối.
- Áp dụng chỉ **thêm** issue; không đổi, đóng hay xoá issue đã có, không đổi `shots[].decision` (contract).

## 7. Xử lý reply sai

- Không có khối JSON, JSON hỏng, dữ liệu thừa sau khối, hay vi phạm §6 → `ErrUnreadableReply` kèm lý do tiếng Việt cụ thể (ví dụ "issues[0]: severity lạ «high»", "shot_id SH-003 khác shot của lượt SH-004", "khoá lạ status") → `502`, không ghi gì. Không tự thử lại; hàng đợi ở web-gui dừng ở shot đó, Creator chạy lại hay ghi tay. Cùng cách `ParseAnimaticReply`.
- Reply đúng hình dạng mà `action` rỗng → giữ lại (contract); sau khi áp dụng, máy kiểm báo `RV-NO-ACTION` cho issue đó.
- Xem trước rồi áp dụng: Creator bỏ issue không chọn bằng cách gửi reply đã lọc qua `/visual/ai-runs/{rid}/reply`; `revision` hay `render_version` của shot đã đổi → `409 draft_changed_since_preview` (contract).

## 8. Quyết định trong bản nháp

1. **Không user template riêng**: dùng `userTurnNudge` như mọi vai visual-service (§3).
2. **Không số trong lời**: ngưỡng máy đo qua `{{measure_rules}}` sinh từ cùng cấu hình bộ luật `RV-M-*` dùng; sân khấu, khoảng và dấu tham số qua `{{stage}}`, `{{param_table}}` của bước 16. Đổi ngưỡng ở cấu hình thì lời tự theo.
3. **Dùng lại hàm của bước 16** (`timelineShotText`, `timelineFrameText`, `TimelineStageText`, `TimelineParamTableText`) và bước 11 (`paletteText`) để AI đọc cùng cách viết đã duyệt và không có hai bản mô tả lệch nhau.
4. **Ba mức "biết chắc / suy ra / không biết"** nói thẳng trong lời, vì AI không thấy hình: issue dựa trên suy luận từ timeline phải nói "theo timeline".
5. **Bước sửa tận gốc ghi trong `action`** («Sửa ở bước 13:», «Sửa ở bước 11:»), theo đề xuất của Q3 trong design (không có trường `fix_step` trong issue). Mặc định là timeline bước 16 nên không cần tiền tố. Bước 15 không có trong lời: AI không có dữ liệu nào về asset-production để biết lỗi nằm ở đó.
6. **Issue đã đóng mà nguyên nhân còn** được ghi lại, nói rõ và nêu mã cũ, như luật của `animatic_review`.
7. **Dấu nháy trong nội dung**: như `animatic_review`, cấm `"` thẳng vì reply có chữ tự do.

## 9. Chỗ design/contract mâu thuẫn hay thiếu (cần Creator chốt trước khi seed)

1. **Mâu thuẫn: AI "viết phát hiện của máy đo thành issue" vs. "không lặp" và "không đụng issue đã có".** Contract §Lượt AI giao AI "viết phát hiện của máy đo thành issue dễ hiểu kèm cách sửa", nhưng phát hiện của máy đo **đã là** issue `source: machine` (§Máy đo bước 3), prompt nhận issue đã có "để không lặp", và áp dụng chỉ thêm issue, không sửa issue máy. Viết lại thì shot có hai issue cùng một lỗi (cả hai có thể chặn chốt). Bản nháp chọn tạm **cách A**: AI chỉ viết khi nêu được **nguyên nhân** trong timeline/motion-spec, mở đầu bằng mã issue máy nó giải thích, không chép triệu chứng; Creator đóng một trong hai. Cách khác: **B** AI không viết gì về issue máy (chỉ dùng làm ngữ cảnh); **C** cho reply một trường tham chiếu (`explains: "SR-003"`) để áp dụng **sửa `action`** của issue máy thay vì thêm issue: đổi contract. Cần Creator chọn; nếu khác A thì đổi bước 3 của "VIỆC CẦN LÀM".
2. **Thiếu: nghĩa của `severity` cho AI.** Contract và design chỉ liệt kê `critical`, `major`, `minor` (mẫu Creator) và luật chặn; không định nghĩa mức nào là gì. Định nghĩa trong lời (mục 5 của "VIỆC CẦN LÀM") là đề xuất của bản nháp.
3. **Thêm ngoài danh sách input của contract:** `{{stage}}` và `{{param_table}}`. Contract §Lượt AI không liệt kê chúng, nhưng không có chúng thì AI không biết `to_scale` 1 là cỡ khung, chiều dấu, hay khoảng hợp lệ, nên không làm được việc "chỉ ra chỗ timeline lệch mô tả action". Cần Creator đồng ý thêm (và ghi vào contract).
4. **Lệch nhỏ ở contract: nguồn của `min_px`.** Contract §Input ghi `on_screen_text[]` của storyboard có `min_px`; code bước 16 (`domain/shot_render.go`) lấy `min_px` từ visual-concept (`representation_rules.typography.labels.min_px`), nhãn storyboard chỉ có `text`, `target`, `style`. Bản nháp ghi nguồn `{{labels}}` theo code; contract nên sửa dòng đó.
5. **Thiếu: tên khoá cấu hình ngưỡng `RV-M-*`.** Design §6.3 và contract chỉ nói "cấu hình visual-service"; `{{measure_rules}}` phải đọc đúng cấu hình đó. Task code đặt tên và dùng chung cho luật và biến.
6. **Phụ thuộc giả định chưa xác minh:** khoảng nhãn hiện trong `{{labels}}` dựa trên cách suy của `RV-M-TEXT-TIME` (design G5, rủi ro §13). Nếu cách suy sai thì AI cũng sai theo; lời đã bảo AI nói "theo timeline".
7. **`action` rỗng trong reply:** contract chỉ từ chối `issue` rỗng; `action` rỗng được nhận rồi máy kiểm báo `RV-NO-ACTION`. Bản nháp giữ đúng contract (lời đòi không rỗng). Nếu muốn parser từ chối luôn thì đổi contract.
8. **Chưa quy định: cách viết số trong chữ của issue.** Thông điệp máy kiểm và câu mẫu issue máy viết số kiểu Việt (dấu phẩy, ví dụ test "5,200 s"); biến cho AI viết số JSON (dấu chấm). Lời bảo AI "viết như trong dữ liệu ở trên" (dấu chấm), nên issue AI và issue máy có thể khác dấu thập phân. Cần Creator chọn một kiểu.
9. **Câu hỏi nhỏ: `motion_language` của visual-concept.** Contract đưa cho AI "bảng màu và ngôn ngữ hình"; AI không thấy màu nên bảng màu chỉ giúp gọi tên. Ngôn ngữ chuyển động (`motion_language`, đã có `motionLanguageLines`) có ích hơn để biết chuyển động nhỏ hay chậm là cố ý, nhưng không nằm trong contract. Bản nháp theo contract (không có); Creator muốn thêm thì thêm biến và ghi vào contract.
10. **Phụ thuộc Q3 của design**: nếu Creator chọn có nút "Sửa ở bước {n}" riêng thay vì ghi trong `action`, thì cần trường mới trong reply và đổi mục "action" của lời.

Seed Go, hàm điền biến, parser, test parser và việc đẩy prompt sang thư viện llm-service: **chưa làm** (task code visual-service của CR-142).
