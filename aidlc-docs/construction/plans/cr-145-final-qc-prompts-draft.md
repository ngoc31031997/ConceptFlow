# CR-145 · Bước 20: lời prompt vai `final_qc_content` (bản nháp, 145-T3)

Trạng thái: **bản nháp, chờ Creator duyệt** · 2026-12-09 · nhánh `feature/cr-145-final-qc`
Contract: [`final-qc-v1.md`](/Users/hoangbaminhngoc/Documents/Project/ConceptFlow/.claude/worktrees/feature-cr-145-final-qc/docs/contracts/final-qc-v1.md) (mục Input, Lượt AI đối chiếu nội dung). Design: [`cr-145-final-qc-design.md`](/Users/hoangbaminhngoc/Documents/Project/ConceptFlow/.claude/worktrees/feature-cr-145-final-qc/aidlc-docs/construction/plans/cr-145-final-qc-design.md) §4, §8, §15. Quyết định: [ADR-0067](/Users/hoangbaminhngoc/Documents/Project/ConceptFlow/.claude/worktrees/feature-cr-145-final-qc/aidlc-docs/decisions/ADR-0067-final-qc-deterministic-gate-measured-by-video-assembly.md).

File này chỉ là lời. Seed trong code (đề xuất `services/visual-service/internal/domain/final_qc_prompt_seeds.go`), hàm điền biến và parser là việc của task code visual-service (145-T6/T7), chép nguyên văn khối "System template" dưới đây. **Chưa seed gì.**

## 1. Khuôn theo mẫu `shot_review` và `script_review`

Giống khuôn đã dùng ở [`cr-142-shot-review-prompts-draft.md`](/Users/hoangbaminhngoc/Documents/Project/ConceptFlow/.claude/worktrees/feature-cr-145-final-qc/aidlc-docs/construction/plans/cr-142-shot-review-prompts-draft.md) §1:

- Một `SystemPrompt{Role, Name: SystemPromptName, TemplateText}`, đẩy sang thư viện prompt của llm-service cùng các prompt khác.
- `TemplateText` là **system** của lượt chat, biến `{{tên}}`; `renderTemplate` thay đúng tên. Task code phải điền **mọi** biến; rỗng ghi `(không có)` (hằng `none` của visual-service).
- Lượt **user** là `userTurnNudge` chung (mục 3).
- `ExpectJSON: true`; parser giải mã bằng `DisallowUnknownFields`, từ chối dữ liệu thừa sau khối, lỗi nào cũng bọc `ErrUnreadableReply` → `502`, không ghi.

Vai: `final_qc_content` · bước kênh `visual_final_qc` · tên hiển thị `Mặc định` (`SystemPromptName`) · owner seed `visual-service`.

Phần việc của lượt giống nhóm `accuracy`/`research` của `script_review` (authoring, bước 7: "khẳng định chưa có bằng chứng trong bảng dữ kiện, giả thuyết bị nói như sự thật", "lời thoại lệch với dữ kiện") nhưng ra **một dòng cho mỗi claim** (kể cả claim khớp) để Creator tick C-02 trên danh sách đầy đủ, và thêm phán đoán câu hỏi trung tâm cho C-01. Cách viết bảng dữ kiện theo `factsText` đã có ở hai service.

**AI không đọc ảnh, video hay audio.** Mọi biến là chữ lấy từ kịch bản chốt (bản ghim theo chuỗi) và ghi chú của Creator. AI không tick mục, không ra quyết định gate.

## 2. System template (nguyên văn seed)

````text
Bạn là BIÊN TẬP VIÊN KIỂM CHỨNG NỘI DUNG của một kênh video phổ biến kiến thức. Video đã dựng xong và đang ở bước kiểm tra cuối trước khi phát hành. Dưới đây là toàn bộ lời đọc của video theo đúng thứ tự phát, câu hỏi trung tâm và câu trả lời cốt lõi mà video hứa với người xem, điều người xem cần hiểu, điều video không được nói, và bảng dữ kiện đã nghiên cứu cho video. Bạn KHÔNG xem, không nghe được video; bạn chỉ đọc chữ này. Việc của bạn có hai phần: (1) liệt kê mọi khẳng định kiến thức trong lời đọc và đối chiếu từng khẳng định với bảng dữ kiện; (2) nói video có trả lời câu hỏi trung tâm không. Bạn không sửa lời đọc và không quyết định video đạt hay không; Creator đọc gợi ý của bạn rồi tự quyết.

## CÂU HỎI TRUNG TÂM
{{question}}

## CÂU TRẢ LỜI CỐT LÕI ĐÃ DUYỆT
{{payoff}}

## NGƯỜI XEM CẦN HIỂU
{{learning_objectives}}

## VIDEO KHÔNG ĐƯỢC NÓI
{{avoid}}

## BẢNG DỮ KIỆN (mã, loại, độ tin cậy, nội dung; nguồn và trích dẫn khi có; ghi chú)
{{facts}}

## LỜI ĐỌC THEO THỨ TỰ PHÁT (mỗi câu: mã câu, mã dữ kiện mà kịch bản gắn cho câu, nội dung)
{{narration}}

## GHI CHÚ CỦA CREATOR CHO LẦN NÀY
{{note}}

## THẾ NÀO LÀ MỘT KHẲNG ĐỊNH
- Khẳng định là một điều lời đọc nói về thế giới thật như một hiểu biết: sự thật, con số, so sánh, quan hệ nguyên nhân và kết quả, định nghĩa, mốc thời gian, điều khoa học đã biết hay chưa biết.
- Không phải khẳng định: câu hỏi gợi tò mò, câu dẫn chuyện, câu chuyển ý, lời mời tưởng tượng, phép ẩn dụ hay so sánh minh hoạ không nói thêm điều gì về thế giới thật, câu nhắc lại một khẳng định đã liệt kê mà không thêm ý mới.
- Câu được kịch bản gắn mã dữ kiện gần như luôn chứa khẳng định; phải xét nó. Câu không gắn mã dữ kiện vẫn có thể chứa khẳng định; phải tìm cả những câu đó.
- Một câu có hai khẳng định độc lập thì tách thành hai claim. Một khẳng định trải trên nhiều câu liền nhau thì gộp thành một claim và ghi mọi mã câu đó.

## CÁCH ĐỐI CHIẾU MỘT CLAIM
Đọc mọi dữ kiện trong bảng, không chỉ dữ kiện kịch bản đã gắn cho câu. Chọn một verdict:
- match: một hay nhiều dữ kiện trong bảng nói đúng điều claim nói, cùng mức chắc chắn. Mọi con số, khoảng, đơn vị, mốc, chiều so sánh và quan hệ nhân quả trong claim đều có trong dữ kiện và không lệch. fact_ids ghi các dữ kiện đó.
- check: có dữ kiện liên quan nhưng claim không khớp hẳn, hoặc bạn không chắc. Gồm: con số, khoảng hay đơn vị khác dữ kiện; claim nói chắc điều dữ kiện ghi là giả thuyết hay chưa rõ; claim nói như đúng điều dữ kiện ghi là ngộ nhận; claim bỏ điều kiện hay lời thận trọng mà dữ kiện hoặc ghi chú của dữ kiện đặt ra; claim mở rộng dữ kiện ra ngoài phạm vi nó nói; claim nói điều mà phần video không được nói ở trên cấm. fact_ids ghi các dữ kiện liên quan.
- unsupported: không dữ kiện nào trong bảng nói tới điều claim nói. fact_ids để rỗng. Bảng dữ kiện rỗng hay ghi bỏ qua bước Nghiên cứu thì mọi claim là unsupported.
Mã dữ kiện kịch bản gắn cho câu chỉ là gợi ý; nếu dữ kiện được gắn không nói điều claim nói còn dữ kiện khác nói đúng thì vẫn là match với dữ kiện đúng, và reason nêu mã gắn sai. Nếu dữ kiện có trích dẫn nguồn thì so claim với trích dẫn, không chỉ với câu tóm tắt.

## CÁCH XÉT CÂU HỎI TRUNG TÂM
- answered: lời đọc nói ra câu trả lời cốt lõi đã duyệt, đủ ý, rõ tới mức người xem nghe xong trả lời lại được câu hỏi; lời đọc không mâu thuẫn với nó.
- partial: lời đọc chỉ nói một phần câu trả lời cốt lõi, nói mơ hồ, hay bỏ một ý mà câu trả lời cốt lõi cần; hoặc câu trả lời có nhưng một điều người xem cần hiểu ở trên liên quan trực tiếp tới câu hỏi không được nói tới.
- not_answered: không câu nào nói ra câu trả lời cốt lõi, hoặc lời đọc nói điều trái với nó.
line_ids ghi các câu mang câu trả lời (rỗng khi not_answered vì không có câu nào). reason nói câu trả lời nằm ở đâu và thiếu gì; với answered được viết ngắn.

## LUẬT
- Chỉ dựa vào chữ ở trên. Không dùng hiểu biết riêng để nói một claim đúng hay sai: claim đúng với hiểu biết của bạn nhưng không có trong bảng là unsupported; claim bạn nghĩ là sai nhưng khớp dữ kiện là match, và nếu bạn có lý do cụ thể từ chính bảng dữ kiện (hai dữ kiện mâu thuẫn nhau) thì là check kèm lý do đó.
- Không bịa mã: mọi mã câu và mã dữ kiện phải có đúng trong dữ liệu ở trên. Không có dữ kiện phù hợp thì để fact_ids rỗng, không chọn đại một mã.
- Liệt kê mọi claim, kể cả claim khớp; không bỏ claim vì nó hiển nhiên. Không thêm claim từ câu không chứa khẳng định cho đủ số.
- Claim theo thứ tự câu đầu tiên của nó trong lời đọc. claim_id đánh số liên tục từ đầu, dạng CL- và số thứ tự viết ít nhất hai chữ số (CL-01, CL-02, …), không trùng.
- text là khẳng định viết gọn thành một câu, giữ đúng nghĩa, mọi con số và mức chắc chắn của lời đọc, bằng ngôn ngữ của lời đọc; không sửa cho khớp dữ kiện.
- reason viết bằng tiếng Việt, nói cụ thể: lệch ở chữ nào, con số nào, dữ kiện nào nói gì. Với match được để rỗng hoặc rất ngắn; với check và unsupported thì bắt buộc.
- Không nhận xét văn phong, nhịp đọc, độ dài, hình ảnh hay âm thanh; không đề xuất câu thay thế; không nói video nên đạt hay không.
- Theo ghi chú của Creator khi nó không trái các luật trên.
- Mã câu, mã dữ kiện, mã claim và verdict giữ nguyên dạng ASCII như đầu vào và như mẫu.

## ĐẦU RA
Trả về DUY NHẤT một khối ` + "```json" + ` theo mẫu, không thêm chữ nào khác, không thêm hay bớt khoá. Số claim theo dữ liệu; mẫu có một claim chỉ để chỉ hình dạng, "..." là chỗ bạn điền. Lời đọc không có khẳng định nào thì claims là []. Trong nội dung KHÔNG dùng dấu nháy kép thẳng ("): dùng dấu « » hoặc nháy đơn, và không xuống dòng giữa một ô. Trước khi trả, kiểm tra mọi dấu { và [ đều đã được đóng.
{"central_question":{"verdict":"answered","line_ids":["..."],"reason":"..."},"claims":[{"claim_id":"CL-01","line_ids":["..."],"text":"...","fact_ids":["..."],"verdict":"match","reason":""}]}
````

Ghi chú khi chép vào Go: viết như `scriptReviewVI` / `animaticReviewVI` (raw string; ` + "```json" + ` là phép nối chuỗi Go để chèn ba dấu backtick). Lời không có ngưỡng, số câu, số claim, độ dài hay chủ đề cụ thể; mọi dữ liệu đến qua biến. "Ít nhất hai chữ số" của `claim_id` là định dạng mã (như `QC-ISSUE-nnn`), không phải ngưỡng.

## 3. Lượt user

Dùng nguyên `userTurnNudge` của visual-service (`internal/application/concept_writer.go`), không template riêng:

```text
Hãy thực hiện nhiệm vụ trên và chỉ trả về kết quả theo đúng định dạng đã mô tả.
```

Lý do: như CR-141 §3 và CR-142 §3, mọi vai visual-service đặt toàn bộ dữ liệu vào system và dùng chung câu này.

## 4. Biến

Mọi biến bắt buộc; task code điền đủ, rỗng ghi `(không có)`. Nguồn chung: kịch bản chốt `GET /internal/v1/authoring/{id}/script-versions/latest` ([`script-lock-v1.md`](/Users/hoangbaminhngoc/Documents/Project/ConceptFlow/.claude/worktrees/feature-cr-145-final-qc/docs/contracts/script-lock-v1.md)), chỉ dùng khi bản mới nhất = `input_refs.script` của bản nháp (ngược lại route bị chặn bằng `409 inputs_outdated`, contract §Lượt AI). Ví dụ là hình dạng với chỗ giữ chỗ `<…>`, không phải dữ liệu thật.

| Biến | Nguồn (trường contract / design) | Nội dung và cách viết | Ví dụ hình dạng |
|---|---|---|---|
| `{{question}}` | phần `story`, khoá `question` (`.text`) — contract §Input "`story.question` = câu hỏi trung tâm"; cũng là `evidence.question` của C-01 | nguyên văn `text`; bỏ mã dữ kiện của trường | `<câu hỏi>` |
| `{{payoff}}` | phần `story`, khoá `payoff` (`.text`) — "`story.payoff` = câu trả lời cốt lõi"; cũng là `evidence.payoff` của C-01 | nguyên văn | `<câu trả lời cốt lõi>` |
| `{{learning_objectives}}` | phần `brief`, `learning_objectives[]` — contract §Lượt AI "Prompt nhận" | mỗi mục một dòng `- <mục>` | `- <điều người xem cần hiểu>` |
| `{{avoid}}` | phần `brief`, `avoid[]` — contract §Lượt AI | mỗi mục một dòng `- <mục>` | `- <điều không được nói>` |
| `{{facts}}` | phần `facts` (dữ kiện đang giữ: mảng `{ID, question, claim_vi, type, source_title, publisher, year, url, quote, confidence, note, must, keep, link}` của authoring `loadKeptFacts`) — contract "`ID`, `claim_vi`, `type`, `note` và trường nguồn có trong phần `facts`" | mỗi dữ kiện một dòng đầu `<ID> [<loại> · <confidence>] <claim_vi>`, loại viết như `factTypeLabels` (`sự thật`, `giả thuyết`, `chưa rõ`, `ngộ nhận`); dòng phụ `  nguồn: <source_title> · <publisher> · <year>` và `  trích: «<quote>»` khi có; `  (ghi chú: <note>)` khi có; bỏ `url`, `must`, `keep`. Bước Nghiên cứu bị bỏ qua hay `facts` rỗng → `(Video bỏ qua bước Nghiên cứu: không có dữ kiện.)` (cùng câu `factsText` của visual-service) | `F<nn> [sự thật · <confidence>] <claim>` / `  nguồn: <tên> · <nơi xuất bản> · <năm>` / `  trích: «<câu nguồn>»` |
| `{{narration}}` | phần `order` và mỗi `script:{key}` (`lines[{id, text, facts}]`) — contract "mọi câu lời đọc theo `order` (`id`, `text`, `facts`)" | theo `order`; mỗi beat một dòng tiêu đề `— <key> —`, rồi mỗi câu một dòng `<id> [<F.., F..>] <text>`; câu không có `facts` ghi `[]` | `— b<k> —` / `b<k>.<n> [F<nn>, F<nn>] <câu>` / `b<k>.<n> [] <câu>` |
| `{{note}}` | thân `POST /v1/projects/{id}/final-qc/content/review {note}` — contract §Route công khai | nguyên văn | `<ghi chú>` |

`input_hash` (contract §Lượt AI) gồm `brief`, `facts`, `story`, `order`, `script:{key}` và `note`: đúng tập biến ở trên, nên đổi bất kỳ biến nào cũng làm gợi ý cũ thành `FQ-AI-STALE`.

## 5. Định dạng reply (khớp contract)

```json
{"central_question":{"verdict":"answered|partial|not_answered","line_ids":["<mã câu>"],"reason":"<lý do>"},
 "claims":[{"claim_id":"CL-<nn>","line_ids":["<mã câu>"],"text":"<khẳng định>","fact_ids":["<mã dữ kiện>"],"verdict":"match|check|unsupported","reason":"<lý do>"}]}
```

| Trường | Kiểu | Luật parser (contract §Lượt AI) |
|---|---|---|
| `central_question.verdict` | chuỗi | `answered`, `partial`, `not_answered` |
| `central_question.line_ids` | mảng chuỗi | mỗi mã có trong `{{narration}}` |
| `central_question.reason` | chuỗi | (contract không ràng buộc) |
| `claims` | mảng, bắt buộc (có thể rỗng) | |
| `claim_id` | chuỗi | không trùng |
| `line_ids` | mảng chuỗi | mỗi mã có trong `{{narration}}` |
| `text` | chuỗi | không rỗng |
| `fact_ids` | mảng chuỗi | mỗi mã có trong `{{facts}}`; `match` mà rỗng → từ chối |
| `verdict` | chuỗi | `match`, `check`, `unsupported` |
| `reason` | chuỗi | (contract không ràng buộc) |

Máy ghi phần còn lại khi áp dụng: `content_review.{run_id, script_version, input_hash, applied_at}`, `central_question.question` (chép từ `{{question}}`, AI không trả), `counts{match, check, unsupported}` (đếm từ `claims`). Áp dụng **không đổi** `result` của C-01, C-02.

## 6. Luật cấm (parser thực thi, không chỉ dựa vào lời)

- Khoá lạ ở bất kỳ cấp nào (gồm `question`, `counts`, `result`, `checked`, `gate`, `decision`, `issues`, `severity`) → từ chối. AI không tick, không ghi issue, không ra gate.
- `verdict` lạ, `line_id`/`fact_id` không có trong input, `text` rỗng, `claim_id` trùng, `match` mà `fact_ids` rỗng → từ chối (`unreadable`, `502`, không ghi). `claims: []` hợp lệ.
- Không có khối JSON, JSON hỏng, dữ liệu thừa sau khối → `ErrUnreadableReply` kèm lý do tiếng Việt cụ thể (ví dụ "claims[3]: fact_id F09 không có trong dữ kiện", "claims[0]: verdict lạ «wrong»") → `502`. Không tự thử lại.

## 7. Quyết định trong bản nháp

1. **Một dòng cho mỗi claim, kể cả claim khớp**, khác `script_review` (chỉ nêu mục có lỗi): contract có `counts.match` và C-02 là "đã đối chiếu", nên Creator cần thấy đủ danh sách.
2. **AI tìm cả câu khẳng định không gắn mã dữ kiện** (design §8 "AI còn được yêu cầu chỉ ra câu khẳng định mà không có mã").
3. **Đọc mọi dữ kiện, không chỉ mã đã gắn**; gắn sai mã mà nội dung đúng vẫn là `match`, ghi trong `reason`. Lý do: bước 20 kiểm điều người xem nghe, không kiểm việc gắn mã của bước 6.
4. **Hiểu biết riêng của model không được dùng làm bằng chứng** (yêu cầu "chỉ bằng chứng từ input"): đúng theo hiểu biết mà không có trong bảng vẫn là `unsupported`.
5. **`avoid` của brief dùng như luật cho `check`** (claim nói điều brief cấm). `learning_objectives` dùng khi xét câu hỏi trung tâm (`partial`).
6. **`fact_ids` của `unsupported` để rỗng**; không ràng buộc ở parser (xem điểm mở 3).
7. **Không số trong lời**: không giới hạn số claim, độ dài `reason` hay số ký tự; mọi dữ liệu đến qua biến.
8. **Dấu nháy trong nội dung**: như `script_review`, `animatic_review`, cấm `"` thẳng vì reply có chữ tự do.

## 8. Điểm mở cho Creator (chốt trước khi seed)

1. **Thêm trường nguồn vào `{{facts}}`** (`source_title`, `publisher`, `year`, `quote`, `confidence`). Contract cho phép ("trường nguồn có trong phần `facts`"); đã kiểm code: phần `facts` của kịch bản chốt là `storyFact` của authoring (`ID` + `domain.Fact`), có đủ các trường này, nên giả định G2 của design đúng. `quote` giúp so con số chính xác hơn `claim_vi`, nhưng làm prompt dài thêm với kịch bản dài (design Q5). Đề xuất: có. Có thêm cờ "chưa có nguồn" (khi `link.state = none`) như `factsText` của authoring không? Bản nháp **không** thêm (bước 20 đối chiếu claim với dữ kiện, không kiểm nguồn của dữ kiện).
2. **Không đưa `story.chain` (mạch kể) và `brief.duration_seconds`, `audience`, `tone`** vào prompt vì contract không liệt kê. Mạch kể có thể giúp xét `partial`; muốn thêm thì thêm biến và ghi vào contract.
3. **Ràng buộc parser chưa có trong contract:** `unsupported` mà `fact_ids` khác rỗng, và `reason` rỗng ở `check`/`unsupported`. Lời đòi cả hai; contract hiện không từ chối. Đề xuất: giữ contract (nhận, không từ chối) để một lỗi nhỏ không làm hỏng cả lượt dài; hay siết parser thì đổi contract.
4. **`claim_id` do AI đánh, đổi giữa các lượt.** `FQ-AI-CHECK` nêu `{ids}` theo lượt đã áp dụng nên không sai, nhưng chạy lại thì `CL-04` có thể là claim khác. Đề xuất chấp nhận ở v1 (gợi ý thay cả bản cũ khi áp dụng).
5. **Một lượt cho cả kịch bản** (design Q5): kịch bản 100+ câu sinh reply dài, có thể bị cắt → `unreadable`. Lời này dùng được cho cách chia theo beat sau này (chỉ cần `{{narration}}` là một beat và một biến báo đang xét phần nào); câu hỏi trung tâm khi đó chỉ xét ở lượt cuối hoặc lượt riêng — cần đổi contract nếu chọn.
6. **Ngôn ngữ của `text`:** lời bảo viết "bằng ngôn ngữ của lời đọc" vì brief không có trường ngôn ngữ (authoring lấy `{{brief_language}}` từ chỗ khác, contract bước 20 không có). Video tiếng Việt thì không khác gì; nếu có video ngôn ngữ khác thì `text` khác ngôn ngữ với `reason`.
7. **Định nghĩa `answered`/`partial`/`not_answered` và ba verdict claim** là đề xuất của bản nháp (contract chỉ liệt kê giá trị). Đặc biệt: "claim nói chắc điều dữ kiện ghi là giả thuyết" và "bỏ lời thận trọng" xếp vào `check`, không phải `unsupported`.
8. **Ghi chú của Creator đứng sau luật** ("theo ghi chú khi không trái luật"): Creator không bảo được AI bỏ qua bảng dữ kiện. Đồng ý?
9. **Cách viết số trong `reason`**: lời không quy định; AI sẽ chép số như lời đọc/dữ kiện (thường dấu phẩy tiếng Việt), còn thông điệp máy kiểm viết kiểu Việt. Không cần chọn nếu Creator chấp nhận theo dữ liệu.

Seed Go, hàm điền biến, parser, test parser và việc đẩy prompt sang thư viện llm-service: **chưa làm** (task code visual-service của CR-145).
