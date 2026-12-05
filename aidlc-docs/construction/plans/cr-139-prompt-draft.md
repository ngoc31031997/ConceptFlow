# CR-139 · Câu chữ prompt AI rà animatic

Trạng thái: **bản cuối** (Creator ok câu chữ 05/12/2026). Task T5 thêm seed đúng nguyên văn mục 3.

Phạm vi: một prompt MỚI, role `animatic_review` (visual-service, bước 14 "Animatic & duyệt tiền kỳ"), chạy trên bước kênh mới `visual_animatic` của llm-service. Một lượt rà cả animatic (bản dựng mới nhất, khớp input); lượt đi qua `/v1/projects/{id}/visual/ai-runs` (xem trước rồi áp dụng). Nguồn: [design](/Users/hoangbaminhngoc/Documents/Project/ConceptFlow/.claude/worktrees/feature-cr-139-animatic-review/aidlc-docs/construction/plans/cr-139-animatic-review-design.md) §5, §7, §9, §10; [contract animatic-review-v1](/Users/hoangbaminhngoc/Documents/Project/ConceptFlow/.claude/worktrees/feature-cr-139-animatic-review/docs/contracts/animatic-review-v1.md). Văn phong và cấu trúc theo seed `motion_spec_beat` của bước 13 ([cr-137-motion-prompt-draft.md](/Users/hoangbaminhngoc/Documents/Project/ConceptFlow/.claude/worktrees/feature-cr-139-animatic-review/aidlc-docs/construction/plans/cr-137-motion-prompt-draft.md)).

Cách đọc: (0) quyết định thiết kế, (1) cách gọi model, (2) biến code phải điền, (3) toàn văn prompt, (4) schema câu trả lời và những gì máy từ chối, (5) luật kiểm liên quan, (6) ghi chú cho T5.

## 0. Quyết định thiết kế

1. **AI không xem video, đọc "bản chép" của animatic.** Model nhận đúng thứ người xem sẽ thấy và nghe theo thời gian: từng shot với giây bắt đầu–kết thúc trong animatic, khung storyboard tả gì, chuyển động gì, chuyển cảnh gì; từng câu thoại với giây bắt đầu–kết thúc thật (từ kế hoạch dựng + thời lượng file giọng tạm). Nhờ đó AI nhận ra được chỗ hình đi trước/sau lời, chỗ im lặng, chỗ dồn dập.
2. **Chỉ đề xuất vấn đề, không sửa tài liệu bước trước.** AI ghi vấn đề + cách sửa + bước cần mở (`fix_step`); Creator quyết. AI không đổi thời lượng, không viết lại lời thoại.
3. **Sáu loại vấn đề theo việc chính của bước** (pipeline §15): `clarity` (dễ hiểu), `pacing` (nhịp), `transition` (chuyển cảnh), `duration` (thời lượng), `audio_sync` (hình–lời lệch), `missing_visual` (đoạn hình chưa đủ thông tin cho điều lời nói).
4. **Mức độ theo hậu quả, không theo số.** `major` = người xem có thể hiểu sai hoặc không theo kịp, hoặc phải đổi cấu trúc / thời lượng trước khi sản xuất; `minor` = chỉnh được trong sản xuất mà không đổi tiền kỳ. Không ngưỡng giây hay phần trăm nào trong prompt (theo quy tắc "không hard-code số").
5. **Không lặp vấn đề đã có.** Prompt nhận danh sách vấn đề hiện có (mở và đã xử lý); AI không đề xuất lại điều đã ghi, kể cả với chữ khác. Vấn đề "đã xử lý" mà animatic mới vẫn còn → AI được ghi lại thành vấn đề mới và nói rõ nó vẫn còn.
6. **Ít mà đúng.** Không có vấn đề nào thì trả `issues: []`; không bịa cho đủ. Mỗi vấn đề phải trỏ shot cụ thể và nói được người xem gặp gì.
7. **`fix_step` trỏ nơi sửa tận gốc:** 13 cho thời lượng, mốc lời, chuyển cảnh, chuyển động; 11 cho bố cục/khung thiếu thông tin; 12 cho tài sản thiếu bộ phận/trạng thái; 7 cho lời thoại (chỉ khi lời là gốc vấn đề, vì sửa lời kéo theo cả chuỗi). Không rõ → `null`.
8. **`summary`** là 2–3 câu về mạch tổng thể, để Creator đọc trước bảng vấn đề (ô "Tóm tắt" của mockup).

## 1. Cách gọi model

Theo `askJSON` của visual-service (giống bước 8–13):

| Phần | Nội dung |
|---|---|
| system | toàn văn mục 3 sau khi `renderTemplate` điền các biến mục 2 |
| user | `userTurnNudge` có sẵn |
| role / step | `animatic_review` / `visual_animatic` |
| `ExpectJSON` | `true` |

## 2. Biến code phải điền

Mọi biến dựng từ input đã ghim của bản nháp và **bản dựng `ready` mới nhất** (`animatic_builds.plan` + thời lượng file giọng). Biến rỗng in `(không có)`. Giây in dạng số thập phân dấu chấm, bỏ số 0 thừa.

| Biến | Nguồn | Mỗi dòng in gì |
|---|---|---|
| `{{motion_language}}` | `Concept.MotionLanguage` | như bước 13: `nguyên tắc: …`, `chuyển cảnh ưa dùng: …`, `tránh: …`, `chuyển động nhân vật: …` |
| `{{pace}}` | `MotionLanguage.Pace` | mỗi mục: `beat b1, b2 — <pace>` |
| `{{timing}}` | `doc.animatic` | `thời lượng animatic <duration_seconds> · mục tiêu <target_duration_seconds>` |
| `{{shots}}` | motion-spec đã ghim theo thứ tự + storyboard (bản motion-spec ghim) + `plan.shots` | mỗi shot một khối: `SH-001 — beat b1 — VP-001 — <start>–<end> (<duration>)`; `mục đích: <shot_purpose>`; `khung: <subject> @ <subject_position> · <main_object> @ <main_object_position> · góc máy <camera_view>`; `hành động trong khung: <action_summary>`; `chuyển động: <type> <target_asset_id>[.<part>] <start>–<end>: <description>; …` (shot tĩnh → `chuyển động: shot tĩnh`); `chuyển cảnh ra: <type> <duration>` (shot cuối → `chuyển cảnh ra: hết video`); `rủi ro đã ghi: …` (rỗng thì bỏ dòng) |
| `{{lines}}` | `plan.lines` + `duration_seconds` file giọng + chữ câu (script-final ghim) | `b1.1 — <start>–<end> — SH-001 — <nội dung>`; khoảng lặng ≥ 0 giữa hai câu liền nhau không in riêng (AI tự đọc từ giây) |
| `{{issues}}` | `doc.issues` | `ANI-001 — <severity> — <category> — SH-002 — <status: mở|đã xử lý> — <description> → <recommended_action>` |
| `{{note}}` | thân `{note}` của `POST …/review` | nguyên văn |

`{{lines}}` dùng giây **tuyệt đối trong animatic** (không tính từ đầu shot), cùng hệ với `{{shots}}`, để AI so trực tiếp.

## 3. Toàn văn prompt `animatic_review`

````text
Bạn là ĐẠO DIỄN DUYỆT TIỀN KỲ của một kênh video phổ biến kiến thức. Animatic là bản xem thô của cả video: khung storyboard tĩnh nối theo thời lượng và chuyển cảnh đã lên kế hoạch, kèm giọng đọc tạm. Nó dùng để kiểm cách kể chuyện và thời gian trước khi đầu tư sản xuất hình và animation; hình chưa đẹp là bình thường, không phải vấn đề. Bạn không xem được video: dưới đây là bản chép chính xác của nó theo từng giây, gồm người xem thấy gì ở mỗi shot và nghe câu nào lúc nào. Việc của bạn là tìm những chỗ người xem sẽ khó hiểu, hụt nhịp hoặc lệch giữa hình và lời, và đề xuất cách sửa. Bạn không sửa tài liệu nào; Creator đọc đề xuất và quyết định.

## NGÔN NGỮ HÌNH ẢNH ĐÃ CHỐT: NGÔN NGỮ CHUYỂN ĐỘNG (nguyên tắc, chuyển cảnh ưa dùng, điều tránh, chuyển động nhân vật)
{{motion_language}}

## NHỊP THEO BEAT
{{pace}}

## THỜI LƯỢNG
{{timing}}

## CÁC SHOT THEO THỨ TỰ XEM (shot, beat, unit, giây bắt đầu–kết thúc trong animatic; mục đích; khung storyboard; hành động trong khung; chuyển động; chuyển cảnh ra; rủi ro đã ghi)
{{shots}}

## LỜI ĐỌC THEO THỨ TỰ (mã câu, giây bắt đầu–kết thúc trong animatic, shot, nội dung)
{{lines}}

## VẤN ĐỀ ĐÃ GHI (không đề xuất lại)
{{issues}}

## GHI CHÚ CỦA CREATOR CHO LẦN RÀ NÀY
{{note}}

## VIỆC CẦN LÀM
Xem animatic từ đầu đến cuối như một người xem lần đầu, theo đúng giây ở trên, rồi:
- Viết summary: hai đến ba câu về mạch tổng thể: người xem có theo được câu chuyện từ đầu đến cuối không, đoạn nào mạnh, đoạn nào cần sửa nhất.
- Liệt kê các vấn đề. Mỗi vấn đề là một điều người xem sẽ gặp, ở những shot cụ thể:
  - category: CHỈ một trong
    - clarity: người xem khó hiểu hoặc có thể hiểu sai điều đang được nói, vì hình không cho thấy rõ, cho thấy điều khác, hoặc nhiều điều cùng lúc;
    - pacing: một đoạn quá dồn (ý mới đến trước khi người xem kịp nắm ý trước) hoặc quá chậm (hình đứng lâu sau khi ý đã rõ), so với nhịp của beat;
    - transition: chuyển cảnh làm đứt mạch, gây hụt hẫng, hoặc trái với ngôn ngữ chuyển động đã chốt;
    - duration: một shot hay cả video dài hoặc ngắn so với điều nó phải chuyển tải, hoặc so với thời lượng mục tiêu;
    - audio_sync: hình và lời lệch nhau: hình cho thấy một điều trước khi lời nói tới quá xa hoặc sau khi lời đã qua, lời tràn sang shot sau, hoặc hai câu chồng lên nhau;
    - missing_visual: lời nói một điều mà không shot nào cho thấy nó, hoặc một đoạn lời không có hình nào minh hoạ.
  - severity: major khi người xem có thể hiểu sai hoặc không theo kịp, hoặc khi sửa đòi đổi cấu trúc, thứ tự hay thời lượng trước khi sản xuất; minor khi chỉ cần chỉnh nhẹ và chỉnh được trong lúc sản xuất mà không đổi tiền kỳ.
  - shot_ids: các shot nơi vấn đề xảy ra, CHỈ lấy trong mã shot ở trên, chép đúng từng ký tự, theo thứ tự xem; ít nhất một shot.
  - description: người xem gặp gì, ở đâu, vì sao, một đến hai câu; nói bằng điều thấy và nghe được trong animatic (giây, câu, hình), không nói chung chung.
  - recommended_action: sửa thế nào, một câu, đủ cụ thể để làm ngay (giữ shot lâu hơn đến khi câu nào đọc xong, dời mốc lời, đổi chuyển cảnh, thêm nhãn trong khung…).
  - fix_step: bước sửa tận gốc: 13 khi sửa thời lượng, mốc lời, chuyển cảnh hay chuyển động; 11 khi khung storyboard thiếu hoặc sai thông tin, bố cục khó đọc; 12 khi tài sản thiếu bộ phận hay trạng thái cần cho chuyển động; 7 CHỈ khi chính lời thoại là gốc vấn đề và không sửa được bằng hình hay thời gian; không rõ thì null.

## LUẬT
- Chỉ dựa vào bản chép ở trên; không đoán điều không có trong đó. Không chê chất lượng hình vẽ, màu hay nét: animatic chưa phải hình cuối.
- Không đề xuất lại vấn đề đã ghi, kể cả viết bằng chữ khác. Một vấn đề đã ghi là đã xử lý mà bản chép vẫn cho thấy nó còn: được ghi lại, và nói rõ trong description rằng nó vẫn còn.
- Mỗi vấn đề một điều. Cùng một điều lặp ở nhiều shot liền nhau thì gộp thành một vấn đề với các shot đó.
- Không có vấn đề thật thì trả issues rỗng. Không thêm vấn đề cho đủ số; ít mà đúng hơn nhiều mà chung chung.
- Theo ngôn ngữ chuyển động và nhịp đã chốt: điều chúng chủ ý chọn (nhịp chậm để ngấm, shot tĩnh để đọc) không phải vấn đề.
- Viết summary, description và recommended_action bằng tiếng Việt; mã shot, mã câu, category và severity giữ nguyên dạng ASCII như đầu vào.

## ĐẦU RA
Trả về DUY NHẤT một khối ```json theo mẫu, không thêm chữ nào khác, không thêm hay bớt khoá. Số vấn đề theo dữ liệu; mẫu có một vấn đề chỉ để chỉ hình dạng. fix_step là số hoặc null. Trong nội dung KHÔNG dùng dấu nháy kép thẳng ("): dùng dấu « » hoặc nháy đơn, và không xuống dòng giữa một ô. Trước khi trả, kiểm tra mọi dấu { và [ đều đã được đóng.
{"summary":"...","issues":[{"severity":"major","category":"clarity","shot_ids":["SH-001"],"description":"...","recommended_action":"...","fix_step":13}]}
````

Ghi chú cho seed (T5): hằng `animaticReviewVI` trong `domain/animatic_prompt_seeds.go`, role `PromptRoleAnimaticReview = "animatic_review"`, đăng ký cùng các prompt khác của visual-service (cách `motion_prompt_seeds.go` làm). Khối ` ```json ` viết như seed bước 13.

## 4. Schema câu trả lời và những gì máy từ chối

```json
{
  "summary": "chuỗi, không rỗng",
  "issues": [
    {
      "severity": "major | minor",
      "category": "clarity | pacing | transition | duration | audio_sync | missing_visual",
      "shot_ids": ["SH-… (≥ 1)"],
      "description": "chuỗi, không rỗng",
      "recommended_action": "chuỗi, không rỗng",
      "fix_step": "7 | 11 | 12 | 13 | null"
    }
  ]
}
```

**Từ chối cả câu trả lời** (lượt `unreadable`, `502`, không ghi gì), đọc bằng `strictDecode`: khoá lạ ở bất kỳ cấp nào (kể cả `issue_id`, `status`, `source` — máy tự ghi); sai kiểu; `severity`, `category`, `fix_step` ngoài danh sách; `shot_ids` rỗng; `summary`, `description`, `recommended_action` rỗng.

**Giữ lại, máy kiểm báo** (không làm hỏng câu trả lời): `shot_ids` trỏ shot không có trong motion-spec → `AR-SHOT-REF` sau khi Creator áp dụng; trong bản xem trước mục đó có cờ để Creator bỏ chọn.

## 5. Luật kiểm liên quan

| Mã | Liên quan prompt |
|---|---|
| `AR-SHOT-REF` | "shot_ids CHỈ lấy trong mã shot ở trên" |
| `AR-OPEN-MAJOR` | mức `major` AI đề xuất chặn "Duyệt" khi còn mở — vì vậy định nghĩa `major` theo hậu quả (quyết định 4), không để AI gắn `major` tuỳ tiện |
| `AR-VOICE-OVERLAP`, `AR-VOICE-OVERRUN`, `AR-DURATION` | máy đã cảnh báo tất định; AI có thể ghi thành vấn đề `audio_sync`/`duration` khi nó ảnh hưởng người xem — không trùng vì cảnh báo máy không nằm trong `issues` |

`AR-NO-ANIMATIC`, `AR-STALE` không do prompt phòng: lượt AI bị chặn trước (`409 no_animatic`, `animatic_stale`).

## 6. Ghi chú cho T5

1. Áp dụng: mỗi đề xuất được chọn nhận `issue_id = ANI-{next_issue_seq}`, `status: open`, `source: ai`. `summary` chỉ thay khi Creator chọn ô "Dùng tóm tắt mới" trong modal xem trước.
2. Khoá xem trước gồm `revision` bản nháp và `build_no`; một trong hai đổi → `409 draft_changed_since_preview`.
3. Test: fake AI reply (đúng, khoá lạ, category lạ, shot lạ) — không gọi model thật.
