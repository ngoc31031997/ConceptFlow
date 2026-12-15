# CR-151: Thiết kế kịch bản hay hơn ở bước 1-7

Giai đoạn: Application Design. Chẩn đoán và P1-P6: [README](../../plans/cr-151-script-quality/README.md). Quyết định: [ADR-0072](../../decisions/ADR-0072-script-quality-story-material-and-polish.md). Không có mockup HTML: giao diện theo mục 10 ("Màn hình") và `docs/ux-ui-design-rules.md`. Prompt do T2 viết ở `aidlc-docs/plans/cr-151-script-quality/prompts-draft.md`; file này chỉ chốt tên vai, biến và hợp đồng.

Quy ước: mọi thay đổi chỉ thêm. Dự án cũ đọc ra với giá trị mặc định ở mỗi bảng dưới; không có bước chuyển đổi dữ liệu thủ công. Chú thích trong code mô tả code làm gì và vì sao, không ghi số CR.

## 1. Mô hình dữ liệu

Cột mới thêm bằng `ALTER TABLE … ADD COLUMN IF NOT EXISTS` trong `services/authoring-service/internal/adapters/postgres/db.go`, cạnh `CREATE TABLE` hiện có.

### 1.1 `project_research` (dữ kiện)

| Trường | Kiểu | Mặc định dữ liệu cũ | Ý nghĩa | Nơi đọc |
|---|---|---|---|---|
| `use` | cột text, `NOT NULL DEFAULT 'explain'` | `explain` | Dữ kiện làm việc gì trong câu chuyện: `explain` (giải thích), `case` (sự cố hay chuyện có thật), `everyday` (ví dụ đời thường), `surprising_number` (con số gây bất ngờ), `analogy` (phép ví). Khác `type` (mức chắc chắn: `fact`, `hypothesis`, `unknown`, `misconception`). Khoá `use` nằm trong `creator_fields` khi Creator sửa | bảng dữ kiện (bước 3); prompt `story_angles`, `story_frame`, `beat_sheet`, `script_writer` (cột `use` trong khối dữ kiện); `GET /story` và `GET /beats` (`facts[].use`); phần `facts` của phiên bản chốt (bên đọc cũ bỏ qua trường lạ) |
| `duplicate_of` | chuỗi, không có cột, tính khi đọc | `""` | Mã dữ kiện đứng trước mà dữ kiện này có thể trùng; rỗng khi không trùng. Chỉ có ở `GET /research` | bảng dữ kiện (huy hiệu "Có thể trùng Fxx" và nút Gộp) |

`duplicate_of` không lưu: máy tính lại mỗi lần tải từ chữ hiện tại, nên sửa chữ dữ kiện tự xoá hay thêm huy hiệu.

### 1.2 `project_story` (câu chuyện)

| Cột | Kiểu | Mặc định dữ liệu cũ | Ý nghĩa | Nơi đọc |
|---|---|---|---|---|
| `angle` | text | `''` | Góc kể đã chọn, một hai câu ("Kể qua một vụ mất tiền vì mật khẩu đoán được") | `story_frame`; tóm tắt câu chuyện của `beat_sheet`, `script_writer`, `script_review`, `script_polish`; phần `story` của phiên bản chốt |
| `angle_hook` | text | `''` | Tình huống mở của góc đã chọn (sao chép từ phương án khi chọn) | `story_frame` |
| `angle_turn` | text | `''` | Bước ngoặt của góc đã chọn | `story_frame`, `beat_sheet` (để dựng cao trào) |
| `promise` | text | `''` | Lời hứa với người xem ở hook: xem xong sẽ hiểu hay làm được gì | tóm tắt câu chuyện của mọi prompt từ bước 5; phần `story` của phiên bản chốt |
| `through_line` | text | `''` | Đường dây xuyên suốt: hình ảnh, phép ví hay tình huống quay lại ở mỗi beat | như `promise` |
| `angle_options` | jsonb, mảng | `[]` | 2-3 phương án AI đề xuất: `[{id, angle, hook, through_line, promise, turn, facts[]}]`, `id` là `a1`, `a2`, `a3`, tạo lại mỗi lần AI đề xuất | màn bước 4 (chọn góc) |

`creator_fields` của câu chuyện thêm các khoá `angle`, `promise`, `through_line` (ô Creator tự viết hay sửa; lần AI viết lại không ghi đè). `angle_hook` và `angle_turn` đi theo khoá `angle`.

Câu chuyện cũ không có góc: bốn ô chữ rỗng, `angle_options` rỗng; bước 4 hiện khối "Chọn góc kể" ở trạng thái "chưa chọn" và chọn góc không bắt buộc để duyệt (mục 5.1).

### 1.3 `project_beat` (beat)

| Cột | Kiểu | Mặc định dữ liệu cũ | Ý nghĩa | Nơi đọc |
|---|---|---|---|---|
| `viewer_question` | text | `''` | Câu hỏi người xem mang sang beat sau, một câu hỏi thật chứ không phải tóm tắt. Beat Payoff cuối được để trống | `BeatCard`, `BeatInputModal`; `{{beat}}`, `{{outline}}`, `{{previous}}`, `{{following}}` của `script_writer`; `script_review`, `script_polish` |

`viewer_question` là trường Creator sửa được và vào `creator_fields` của beat khi Creator viết, như các trường chữ khác.

### 1.4 `project_script` (lời thoại)

Mỗi câu trong `lines` (jsonb) thêm `mine` (bool, mặc định `false`, bỏ khỏi JSON khi `false`): câu do Creator viết hay sửa tay. "Đọc lại cả bài" cần biết câu nào của Creator; hiện chỉ có `creator_fields = ["lines"]` cho cả beat. Dữ liệu cũ: beat có `lines` trong `creator_fields` mà không câu nào có `mine` thì mọi câu của beat đó coi là của Creator (không đoán được câu nào), nên "Đọc lại cả bài" không đụng vào. Từ đây mỗi lần sửa tay hay thêm câu đặt `mine = true` đúng cho câu đó; AI viết lại cả beat xoá mọi `mine` cùng `creator_fields` như hiện nay.

### 1.5 Bảng mới

Không có bảng mới. Đề xuất của "Đọc lại cả bài" nằm trong `preview` của lượt chạy (`ai_runs`), không lưu thêm.

## 2. Dữ kiện trùng (máy, không gọi AI)

Bước 3 chỉ đánh dấu, Creator quyết gộp.

**Chuẩn hoá chữ** (`claim_vi`): Unicode NFKC, chữ thường, mọi ký tự không phải chữ hay số thành khoảng trắng (giữ dấu tiếng Việt), tách theo khoảng trắng thành các tiếng; bỏ tiếng chỉ có một ký tự. Không có danh sách từ dừng. Kết quả là một tập tiếng.

**Độ giống** của hai dữ kiện A và B (`|X|` là số phần tử của tập):
- `jaccard = |A ∩ B| / |A ∪ B|`;
- `contain = |A ∩ B| / min(|A|, |B|)`.

**Có thể trùng** khi cả ba điều kiện đúng:
1. hai dữ kiện cùng `question_id` và cùng đang giữ (`keep = true`);
2. mỗi bên có ít nhất 6 tiếng;
3. `jaccard ≥ 0,28` hoặc `contain ≥ 0,80`.

Dữ kiện đã bỏ không được so và không bị đánh dấu. Mã đứng sau (số lớn hơn) mang `duplicate_of` = mã đứng trước giống nhất; mã đứng trước không bị đánh dấu. So theo cặp, không bắc cầu. Ngưỡng đặt thấp có chủ ý: đánh dấu không đổi dữ liệu, nên bắt thừa còn hơn sót. Đã đo trên chữ thật của dự án mẫu (tiếng Việt tách theo âm tiết nên điểm thấp): F01/F02 jaccard 0,324 contain 0,55; F02/F03 0,282 và 0,44; F01/F03 0,216 và 0,40; F04/F06 0,224 và 0,379. Ngưỡng 0,55 không đánh dấu cặp nào; 0,28 là mức cao nhất vẫn đánh dấu F02 và F03. F04/F06 (cùng câu hỏi Q2) chưa được đánh dấu ở mức này; muốn bắt cần jaccard ≤ 0,22. Code đặt ngưỡng thành hằng số có tên trong `domain`.

**Gộp** là thao tác của Creator bằng cờ `keep` đã có (`PUT /research/facts/{fid}` `{keep:false}`), không thêm route. Giao diện gộp ở mục 10.1.

## 3. Câu lặp giữa các beat (máy kiểm bước 7)

Chạy cùng nơi các máy kiểm hiện có của `GET /script-lock`; tính lại mỗi lần tải, không lưu.

- Mỗi câu lời thoại chuẩn hoá như mục 2 (dùng chữ hiển thị `text`). Bỏ qua câu dưới 8 tiếng.
- Chỉ so cặp câu **thuộc hai beat khác nhau**.
- Hai câu **lặp** khi `jaccard ≥ 0,70` hoặc `contain ≥ 0,85` (cả hai tính như mục 2; `contain` chia cho câu ngắn hơn, câu ngắn hơn có ít nhất 8 tiếng).
- Mỗi cặp báo một mục: `source = "machine"`, `group = "repetition"`, `state = "open"`, tiêu đề "Hai beat nói cùng một câu", `detail` chứa chữ hai câu, `line` là mã câu đứng sau, và `lines: [mã câu đứng trước, mã câu đứng sau]` (trường mới của mục, mảng rỗng với mục cũ). `id` ổn định theo cặp mã câu (`m-rep-b6.2-b10.1`); quyết định "đã sửa" hay "chấp nhận" của Creator gắn dấu vân tay chữ hai câu như các mục máy khác.
- Tối đa 10 mục, xếp theo `jaccard` giảm dần; còn nữa thì thêm một mục `info` "còn N cặp lặp nữa".
- Danh sách "máy đã kiểm" đưa cho AI (`{{machine_checked}}`, mục 7) thêm dòng "câu lặp gần nguyên văn giữa hai beat (máy kiểm)", để AI rà soát không báo lại; AI chỉ báo lặp **ý** (cùng điều nói bằng chữ khác) ở nhóm `repetition`.

Mục máy `repetition` giữ nút chốt như mọi mục `open`: Creator sửa câu, đọc lại cả bài để AI sửa, hay chấp nhận kèm lý do.

## 4. Route mới

Dưới `/v1/projects/{id}/…` qua api-gateway. Lượt AI chạy qua lượt chạy có xem trước (`ai-runs-v1.md`): `stopForPreview` ngay sau khi đọc và kiểm câu trả lời, trước mọi lần ghi. Phản hồi lỗi theo bảng mã lỗi hiện có của từng bước.

### 4.1 `POST /story/angles` (AI, xem trước)

Body: `{"note": ""}` tuỳ chọn. Điều kiện như `POST /story/generate`: brief đã duyệt và Nghiên cứu đã duyệt hay bỏ qua (`409` khi chưa), `502` khi trả lời không đọc được, `503` khi chưa có AI. Vai `story_angles`, khoá kênh `story`.

Preview, cũng là thứ sẽ lưu: `{"angle_options":[{"id":"a1","angle":"…","hook":"…","through_line":"…","promise":"…","turn":"…","facts":["F03","F07"]}]}`. Kiểm: 2 hay 3 phương án; năm trường chữ không rỗng, mỗi trường tối đa 600 ký tự; `facts` chỉ gồm mã dữ kiện đang giữ; `id` do code gán, không tin `id` AI trả. Áp dụng ghi `angle_options` và không đổi góc đang chọn hay trạng thái duyệt. Trả toàn màn như `GET /story`.

### 4.2 `POST /story/angle` (chọn hay sửa tay một góc, không AI)

Hai dạng body:
- chọn: `{"option": "a2"}`: sao chép `angle`, `hook`→`angle_hook`, `through_line`, `promise`, `turn`→`angle_turn` của phương án vào câu chuyện;
- sửa tay: `{"angle":"…","hook":"…","through_line":"…","promise":"…","turn":"…"}`: lưu đúng các ô gửi lên (mỗi ô tối đa 600 ký tự; ô để trống là xoá ô đó).

Cả hai tạo câu chuyện nếu chưa có (như `PUT /story`), đặt các ô đổi giá trị thành của Creator, và theo luật sửa ô hiện nay (mục 5.1): băm nội dung đổi thì câu chuyện về `pending`. `option` không có là `404`; gửi cả `option` lẫn ô riêng là `400`. Trả toàn màn như `GET /story`. Chọn góc không xoá `narrative_arc` đã có.

`GET /story` thêm vào `story`: `angle`, `angle_hook`, `angle_turn`, `promise`, `through_line`, `angle_options`, và `arc_before_angle` (bool: `narrative_arc` đã có và góc được chọn hay sửa sau lần viết mạch gần nhất).

### 4.3 `POST /script/polish` (AI, xem trước): "Đọc lại cả bài"

Body: `{"note": ""}` tuỳ chọn. Điều kiện: Beat sheet đã duyệt và mọi beat có lời thoại (`409`, kèm danh sách beat thiếu), `503` khi chưa có AI. Vai `script_polish`, khoá kênh và model như lượt viết lời thoại bước 6 (model khoá `story`). Một lượt gọi cho cả bài; nếu đầu vào vượt context của model thì trả `400` có nói rõ, không cắt lặng lẽ.

Câu trả lời AI: `{"changes":[{"line_id":"b3.2","text":"…","spoken":"…","why":"…"}]}`. `spoken` tuỳ chọn; `text` rỗng nghĩa là bỏ câu; `why` bắt buộc, tối đa 300 ký tự; tối đa 40 thay đổi một lượt.

**Luật kiểm** (một hàm dùng lúc xem trước và lúc áp dụng):
1. `line_id` không có trong bài: bỏ, lý do "AI nhắc tới câu không có".
2. Câu có `mine = true` (mục 1.4): bỏ, "câu của Creator, không đổi".
3. Cùng `line_id` hai lần: giữ lần đầu, bỏ các lần sau.
4. `text` mới giống chữ cũ sau chuẩn hoá: bỏ, "không đổi gì".
5. Mã dữ kiện của câu không bao giờ đổi: AI không có trường `facts` để trả; câu sửa giữ nguyên `facts`. Bỏ câu (`text` rỗng) chỉ chấp nhận khi mọi mã dữ kiện của câu vẫn còn ở câu khác trong bài và beat còn ít nhất một câu; không thì bỏ thay đổi, "câu này giữ dữ kiện mà không câu nào khác nhắc".
6. Câu có `spoken` riêng: bỏ thay đổi nếu AI không trả `spoken` kèm theo, "câu có lời đọc riêng".
7. Chữ mới qua cùng bộ kiểm câu của lượt viết: tối đa 600 ký tự, làm sạch như `SanitizeIdeaText`.

Thay đổi bị bỏ không làm hỏng cả reply: nó nằm ở preview kèm lý do. Reply không đọc được (JSON hỏng, thiếu `why`, không có mảng `changes`) là `502`, không lưu gì. Reply hợp lệ mà không còn thay đổi nào sau kiểm vẫn đọc được: preview ghi "AI không thấy chỗ nào cần đổi".

Preview (không lưu gì): `{"changes":[{"line_id":"b3.2","beat":"b3","before":"…","after":"…","spoken":"","why":"…","action":"edit"|"remove","dropped":false,"drop_reason":""}]}`; thay đổi bị bỏ vẫn có mặt với `dropped: true`.

### 4.4 `POST /script/polish/apply`: áp dụng các thay đổi đã chọn

Body: `{"run_id":"…","line_ids":["b3.2","b6.1"]}`. Server đọc `preview` của lượt `run_id`: lượt phải của dự án này, có `path` `/v1/projects/{id}/script/polish`, `status = ready`; không thì `409`. `line_ids` rỗng hay chứa mã không có trong preview (hay mã `dropped`) là `400`. Với mỗi câu được chọn, kiểm lại chữ hiện tại: nếu khác `before` (câu đã đổi từ lúc AI đọc) hay nay là câu `mine`, bỏ qua câu đó kèm lý do. Ngược lại sửa câu như một lần sửa tay (`PUT /units/script_beat/{key}`): beat về chờ duyệt, ghi chú bàn giao của beat thành `stale`, file giọng của câu mất hiệu lực. Khác sửa tay một điểm: câu không đặt `mine` và beat không thêm `lines` vào `creator_fields`, vì chữ do AI viết. Bỏ câu (`remove`) dùng luật bỏ câu của `line:<id>` rỗng hiện nay. Mỗi beat ghi một giao dịch. Cuối cùng lượt chạy chuyển `applied`; phần không chọn bị bỏ.

Trả `{"applied": 3, "skipped": [{"line_id":"b6.1","reason":"…"}], "state": <như GET /script>}`.

## 5. Tác động và quan hệ với các bước khác

### 5.1 Chọn góc mới và việc duyệt câu chuyện

Hiện nay (`story_desk.go`, `Edit`): sửa ô nào của câu chuyện mà băm nội dung đổi thì `status` về `pending`; bước Beat sheet chỉ đọc câu chuyện đã duyệt (`ApprovedStory`), và beat viết từ câu chuyện đã đổi hiện "cũ" qua băm `story:main`. Chọn góc làm y như vậy:
- `StoryStructure.Hash()` thêm `angle`, `angle_hook`, `angle_turn`, `promise`, `through_line` **chỉ khi một trong chúng không rỗng**, nên băm của câu chuyện cũ không đổi và beat cũ không thành "cũ" chỉ vì nâng cấp. `angle_options` không vào băm.
- Chọn hay sửa góc trên câu chuyện đã duyệt: về `pending`, beat đã viết từ nó hiện "cũ". Màn hỏi xác nhận theo luật 5 (mục 10.2) với impact từ server.
- `POST /story/angles` chỉ đổi `angle_options` nên không về `pending`.
- `story_frame` viết mạch từ góc đã chọn; góc nằm trong `creator_fields` nên lần viết lại mạch không ghi đè. Chưa chọn góc thì `{{angle}}` ghi "chưa chọn góc" và `story_frame` tự chọn góc hợp lý (dự án cũ chạy như trước).
- Góc không bắt buộc để duyệt; `angle` rỗng thì màn chỉ cảnh báo, không chặn.

### 5.2 Phiên bản chốt

`story` của phiên bản chốt (`PartStory`) là bản đồ trường (`question`, `chain`, `payoff`, từ `StoryStructure.BeatFields()`). Thêm `angle`, `promise`, `through_line` vào cùng bản đồ **khi không rỗng**. Bên đọc cũ (visual-service) đọc theo khoá nên bỏ qua trường lạ; phiên bản đã chốt không đổi, và `sha` phần `story` của dự án cũ không đổi nên không bị báo "thay đổi so với bản chốt" chỉ vì nâng cấp. `facts` của phiên bản chốt thêm `use` và `beat:{k}` thêm `viewer_question`, cùng nguyên tắc (chỉ thêm khi có giá trị khác mặc định).

### 5.3 Beat

- `viewer_question` do AI viết cùng nội dung beat (`beat_sheet`), Creator sửa trong `BeatInputModal`, tối đa 300 ký tự. Sửa nó là sửa tay một trường: beat về chờ duyệt.
- Băm nội dung beat dùng cho `input_ref` của lời thoại hiện gồm tám trường; `viewer_question` được thêm vào băm **chỉ khi không rỗng**, để lời thoại của beat cũ không thành "cũ" khi nâng cấp.
- `checks[]` của giai đoạn nội dung (cảnh báo, không chặn) thêm: không quá 2 beat `Giải thích cơ chế` liền nhau mà không dữ kiện nào của chúng có `use` khác `explain`; beat `Cao trào` không giống beat `Payoff` (độ giống mục 3); chỉ một beat chứa `core_answer`. Cùng luật nằm trong prompt; `checks[]` là máy kiểm lại.
- Dự án cũ: `viewer_question` rỗng; `BeatCard` không hiện dòng đó.

### 5.4 Rà soát

Ba nhóm mới (mục 6) cộng vào `ReviewGroups` và nhãn.

## 6. Nhóm rà soát mới ở bước 7

| Khoá | Nhãn | Nguồn | Nội dung |
|---|---|---|---|
| `engagement` | Sức hút | AI | hook có tình huống hay không, đoạn nào quá hai beat chỉ giải thích, cao trào có là bước ngoặt không, câu hỏi người xem có được trả không, giọng của brief có thể hiện không |
| `repetition` | Lặp ý | máy (mục 3) và AI | máy: câu lặp gần nguyên văn giữa hai beat; AI: cùng một ý (kết luận, câu trả lời cốt lõi) nói ở nhiều beat bằng chữ khác |
| `jargon` | Thuật ngữ khó | AI | thuật ngữ hay chữ viết tắt mà khán giả mục tiêu của brief không biết và lời thoại chưa giải thích |

Thêm vào `ReviewGroups` (sau `clarity`, trước `production`) và `reviewGroupLabels`; `ParseScriptReview` nhận ba khoá mới, nhóm lạ vẫn bị từ chối. Mục cũ đã lưu giữ nguyên nhóm.

## 7. Prompt: vai và biến

Chữ prompt do T2 viết; Creator đã duyệt trước chữ của CR này. Bảng dưới là biến mỗi prompt nhận (mới ghi **đậm**). Chỗ dựng biến ở `application/research_questions.go`, `research_prompts.go`, `story_desk.go`, `beat_writer.go`, `script_writer.go`, `script_lock_ai.go`; seed ở `domain/prompt_seed_*.go` (seeder upsert, nên xây lại authoring-service trong cùng lượt và kiểm không có prompt Creator đang bật đè lên bản seed).

| Vai | Biến | Thay đổi |
|---|---|---|
| `research_questions` (đã có) | `{{idea}}`, `{{brief}}`, `{{brief_language}}`, `{{kept_questions}}`, `{{redo_note}}` | chỉ chữ: câu hỏi phải tìm cả chất liệu kể chuyện (sự cố có thật, ví dụ đời thường, con số bất ngờ, ngộ nhận, phép ví), không chỉ cơ chế |
| `research_prompt` (đã có) | `{{brief_language}}`, `{{topic}}`, `{{central_question}}`, `{{audience}}`, `{{target_duration}}`, `{{questions_heading}}`, `{{questions}}`, `{{extra}}`, `{{answer_note}}` | chỉ chữ: mẫu JSON thêm `use` kèm giải thích năm giá trị; mỗi câu hỏi nên có ít nhất một dữ kiện không phải `explain` khi có thể |
| `story_angles` (**mới**) | `{{brief}}`, `{{research}}` (khối dữ kiện có cột `use`), `{{brief_language}}`, **`{{current_angle}}`** (góc đang chọn hay "chưa chọn"), `{{redo_note}}` | trả `{"angle_options":[…]}` (mục 4.1); khoá kênh `story` |
| `story_frame` (đã có) | `{{brief}}`, `{{research}}`, `{{brief_language}}`, `{{current_story}}`, `{{kept_fields}}`, `{{redo_note}}`, **`{{angle}}`** | `{{angle}}` là góc, tình huống mở, bước ngoặt, đường dây, lời hứa đã chọn, hay "chưa chọn góc"; mạch đi từ tình huống mở, giữ đường dây ở mỗi nhịp, không bỏ tình huống mở giữa chừng |
| `beat_sheet` (đã có) | `{{task}}`, `{{topic}}`, `{{brief_language}}`, `{{target}}`, `{{brief}}`, `{{story}}`, `{{facts}}`, `{{current_beats}}`, `{{kept_beats}}`, `{{redo_note}}` | `{{story}}` thêm góc, đường dây, lời hứa, bước ngoặt; `{{facts}}` thêm cột `use`; reply mỗi beat thêm `viewer_question`; luật mục 5.3 |
| `script_writer` (đã có) | `{{task}}`, `{{topic}}`, `{{brief_language}}`, `{{target}}`, `{{brief}}`, `{{story}}`, `{{facts}}`, `{{outline}}`, `{{beat}}`, `{{previous}}`, `{{following}}`, `{{current_lines}}`, `{{redo_note}}` | **ngữ cảnh gọn**: `{{facts}}` chỉ dữ kiện của beat này (kèm `use`); `{{story}}` chỉ tóm tắt (câu hỏi trung tâm, câu trả lời cốt lõi, góc, đường dây, lời hứa); `{{beat}}` thêm `viewer_question`; `{{outline}}` giữ để thấy vị trí beat. Luật viết: kể lại dữ kiện thành lời nói; thuật ngữ theo khán giả của brief; giọng của brief bắt buộc; không trả lời câu không ai hỏi; không nhắc lại kết luận đã nói |
| `script_review` (đã có) | `{{topic}}`, `{{brief_language}}`, `{{target}}`, `{{brief}}`, `{{story}}`, `{{facts}}`, `{{outline}}`, `{{script}}`, `{{previous_findings}}`, **`{{machine_checked}}`** | ba nhóm mới (mục 6); `{{machine_checked}}` liệt kê những gì máy đã kiểm, kể cả câu lặp (mục 3). Vai `script_handoff` không đổi |
| `script_polish` (**mới**) | `{{topic}}`, `{{brief_language}}`, `{{target}}`, `{{brief}}`, `{{story}}`, `{{outline}}`, **`{{script}}`** (mọi câu: mã, chữ, mã dữ kiện, cờ `mine`), **`{{machine_findings}}`** (mục máy đang mở, nhất là `repetition`), **`{{open_findings}}`** (mục AI đang mở của lần rà soát gần nhất, có thể rỗng), `{{redo_note}}` | trả `{"changes":[…]}` (mục 4.3); không đổi câu `mine`, không thêm khẳng định ngoài mã dữ kiện của câu, ưu tiên bỏ lặp và sửa giọng |

`{{story}}` của `script_writer` hiện là toàn bộ khối trường câu chuyện; bản gọn chỉ năm ý nêu trên. `{{facts}}` hiện là toàn bảng dữ kiện; bản gọn chỉ mã trong `facts` của beat. Cả hai bỏ phần lớn trong 24.700 ký tự mỗi lượt.

## 8. Dữ kiện: nhập và sửa

- Mẫu `conceptflow.research.v1` thêm trường tuỳ chọn `use`. Thiếu `use` đọc thành `explain`; giá trị lạ là dòng bị bỏ kèm lý do (như `type` lạ). Gộp theo mã: `use` chưa do Creator sửa thì được cập nhật như các ô chữ khác.
- `PUT /research/facts/{fid}` nhận thêm `use?` (cạnh `type`, `must`, `keep`); `POST /research/facts` nhận `use`.
- `GET /research`: mỗi dữ kiện thêm `use` và `duplicate_of`; `coverage` thêm đếm theo `use` để màn nói "chưa có sự cố hay ví dụ đời thường nào".

## 9. Kiểm thử cần có (cho các task code)

Mọi test giả AI, không gọi model thật. Ngưỡng dữ kiện trùng và câu lặp có test bằng chữ thật của dự án mẫu (F01-F03, F04/F06; câu "bộ sinh có quy luật vẫn qua được bài kiểm tra phân bố đều" ở beat 6 và 10); `Hash()` câu chuyện cũ không đổi; từng luật kiểm của 4.3; áp dụng một phần khi câu đã đổi giữa chừng; dự án cũ đọc ra đúng giá trị mặc định.

## 10. Màn hình

Theo `docs/ux-ui-design-rules.md`: thẻ sắp từ trên xuống, tác vụ mở modal (mục 4), xác nhận theo mục 5, màu nút theo mục 6, mọi lượt AI qua `AiRunDialog` với "▶ Chạy AI (kênh mặc định)" và ▾ (`ChannelButton`, mục 10), nút gọi server có `loading` và nói đã làm gì (mục 11). Không dùng `ExternalAiDialog` hay `ConceptAiDialog`. Đường dẫn dưới tính từ `services/web-gui/src/`.

### 10.1 Bước 3: Nghiên cứu (`pages/ResearchStepPage.tsx`, `components/research/FactsCard.tsx`, `FactEditModal.tsx`, `FactAddModal.tsx`, `factTypes.ts`, `CoverageChip.tsx`, `api/client.ts`)

- **Bảng dữ kiện** (`FactsCard`): thêm cột **"Công dụng"** ngay sau cột loại. Ô hiện chip nhãn tiếng Việt (Giải thích, Chuyện có thật, Ví dụ đời thường, Con số bất ngờ, Ẩn dụ). `factTypes.ts` thêm `FACT_USE_NAMES` cạnh `FACT_TYPE_NAMES`; `api/client.ts` thêm kiểu `FactUse` và `FACT_USES` cạnh `FactType`.
- **Bộ lọc**: cạnh bộ lọc đang giữ/đã bỏ thêm lọc theo công dụng: Tất cả, năm giá trị, và "Có thể trùng". Lọc chỉ thu hẹp bảng, không gọi server.
- **Sửa**: `FactEditModal` và `FactAddModal` thêm ô chọn "Công dụng" (select hiện đủ nhãn, mặc định Giải thích) kèm một dòng gợi ý dưới ô ("Chuyện có thật, ví dụ đời thường, con số bất ngờ và ẩn dụ giúp các bước sau kể thành chuyện thay vì giải thích"). Lưu qua `PUT /research/facts/{fid}` (`use`) hoặc `POST /research/facts`.
- **Huy hiệu "Có thể trùng Fxx"** ở hàng có `duplicate_of`, cạnh mã dữ kiện; bấm huy hiệu làm hàng dữ kiện đứng trước sáng lên và cuộn tới nó (luật 12).
- **Nút "Gộp"** (nút trung tính, mở modal) ở hàng có huy hiệu. Modal "Gộp F03 vào F02?": hai dữ kiện cạnh nhau (mã, công dụng, nguồn, chữ); lựa chọn "Giữ dữ kiện nào" (mặc định dữ kiện đứng trước); khối impact từ server cho dữ kiện sẽ bỏ (nhịp câu chuyện, beat, câu lời thoại đang trích nó, bằng đường impact mà `ImpactConfirm` đã dùng) và câu "Dữ kiện bị bỏ chuyển sang mục Đã bỏ, có thể giữ lại sau". Nếu dữ kiện bỏ có nguồn mà dữ kiện giữ chưa có, modal cảnh báo (không tự chép). Hai nút "Huỷ" và "Gộp" (cam nếu có nơi đang trích, vàng nếu không). Gộp đặt `keep = false` cho dữ kiện còn lại qua `PUT /research/facts/{fid}`; sau đó thẻ nói "Đã gộp F03 vào F02".
- **`CoverageChip`**: thêm đếm theo công dụng ("0 sự cố, 1 ví dụ đời thường, 17 giải thích") để Creator thấy bảng nghèo chất liệu ngay.
- **`QuestionsCard`**: bố cục không đổi; chỉ prompt đổi (mục 7).

### 10.2 Bước 4: Câu chuyện (`pages/StoryStepPage.tsx`, `components/story/StoryCard.tsx`, `StoryRunPreview.tsx`, `StoryInputModal.tsx`; mới `StoryAnglesCard.tsx`, `StoryAnglesRunPreview.tsx`, `StoryAngleEditModal.tsx`)

Thứ tự từ trên xuống: đầu vào (như hiện nay) → **thẻ "Chọn góc kể"** → thẻ mạch kể (như hiện nay).

- **Thẻ "Chọn góc kể"** (`StoryAnglesCard`; mở khi brief đã duyệt và Nghiên cứu đã duyệt hay bỏ qua):
  - Hàng nút: **"▶ Chạy AI (kênh mặc định)"** ▾ (đề xuất 2-3 góc), `AiRunPill`, và "Tự viết góc" (mở `StoryAngleEditModal`).
  - Khi đã chọn: khối "Góc đang dùng" hiện `angle`, tình huống mở, bước ngoặt, **đường dây** (`through_line`) và **lời hứa** (`promise`), mỗi ô có sao chép nhanh (luật 8), nhãn "Do Creator" khi nằm trong `creator_fields`, và nút "Sửa" (mở `StoryAngleEditModal`). Chưa chọn: một dòng "Chưa chọn góc kể. Có thể bỏ qua nếu muốn AI tự chọn khi viết mạch."
  - Khi có `angle_options`: danh sách thẻ nhỏ, mỗi phương án có góc, tình huống mở, đường dây, lời hứa, bước ngoặt, mã dữ kiện (`FactTags`) và nút "Chọn góc này" (vàng; cam nếu câu chuyện đã duyệt hay đã có mạch, theo luật 6). Phương án đang dùng có dấu "Đang dùng" và không có nút chọn.
- **Chạy AI**: `AiRunDialog` cho `POST /story/angles`. Trước khi chạy: ô ghi chú và dòng "Đề xuất không đổi gì cho tới khi bạn chọn". Preview (`StoryAnglesRunPreview`): 2-3 phương án đầy đủ, cùng bố cục thẻ nhỏ, không có nút chọn. "Áp dụng kết quả" lưu `angle_options`; dialog nói "Đã lưu 3 phương án; chọn một ở thẻ Chọn góc kể". Chọn là thao tác riêng ở thẻ, để Creator đọc kỹ.
- **Chọn một phương án** gọi `POST /story/angle {option}` và nút có `loading`. Nếu câu chuyện đang duyệt hay đã có mạch kể, hiện modal xác nhận "Đổi góc kể?" (luật 5): góc cũ → góc mới; "Câu chuyện về lại chờ duyệt"; danh sách impact từ server (beat, lời thoại đã viết từ câu chuyện này phải làm lại); "Mạch kể hiện có giữ nguyên; chạy lại AI viết mạch để mạch theo góc mới"; nút "Huỷ" và "Đổi góc" (cam). Chưa duyệt và chưa có mạch: không hỏi, nút vàng, sau đó dòng "Đã chọn góc a2".
- **`StoryAngleEditModal`** (size `lg`): các ô góc, tình huống mở, đường dây, lời hứa, bước ngoặt (mỗi ô có đếm ký tự, tối đa 600); dưới cùng impact nếu câu chuyện đang duyệt (một modal duy nhất, luật 5); "Huỷ" và "Lưu góc" (cam khi có impact, vàng khi không). Ô để trống là xoá ô đó.
- **Mạch kể** (`StoryCard`): một dòng "Mạch này viết từ góc: …" khi đã chọn góc; "▶ Chạy AI" viết mạch dùng `{{angle}}`. Khi `arc_before_angle` là true hiện cảnh báo "Mạch kể viết trước khi đổi góc".
- **Duyệt**: nút "Duyệt câu chuyện" như cũ; chưa chọn góc thì cảnh báo vàng cạnh nút, không chặn.

### 10.3 Bước 5: Beat sheet (`pages/BeatsStepPage.tsx`, `components/beats/BeatCard.tsx`, `BeatInputModal.tsx`, `BeatRunPreview.tsx`, `BeatSheetCard.tsx`)

- **`BeatCard`**: dưới mục tiêu và nội dung, dòng **"Câu hỏi người xem:"** với `viewer_question` (có sao chép nhanh; nhãn "Do Creator" khi nằm trong `mine`). Rỗng thì ẩn dòng; beat không phải Payoff đã có nội dung mà thiếu thì hiện nhãn cảnh báo "Chưa có câu hỏi người xem".
- **Sửa tay** (`BeatInputModal`): thêm ô "Câu hỏi người xem" (một đến hai dòng, tối đa 300 ký tự, gợi ý "Câu người xem sẽ hỏi trong đầu khi hết beat này, để beat sau trả lời") sau ô `next`; lưu qua `PUT /beats/{key}` với `fields.viewer_question`.
- **`BeatRunPreview`**: preview của lượt redo và thêm beat hiện thêm dòng câu hỏi người xem.
- **`BeatSheetCard`** (`checks[]`): hiện cảnh báo mới của mục 5.3 như các cảnh báo hiện có.
- **"Làm lại kèm ghi chú"** của từng beat: `BeatCard` đã mở `AiRunDialog`; chỉ bảo đảm dialog đó hiện đúng luật mới và preview có `viewer_question`.
- **"Viết lại cả bảng"** (`pages/BeatsStepPage.tsx`): vẫn mở `UnitRedoModal` (`components/units/UnitRedoModal.tsx`, dựng trên `ExternalAiDialog`) và gọi thẳng `beats.generate(note)`, không qua `AiRunDialog`. Chuyển hành động này sang mẫu một nút "▶ Chạy AI (kênh mặc định)" + ghi chú + preview + "Áp dụng kết quả" như các lượt AI khác; giữ phần liệt kê ảnh hưởng (`REWRITE_IMPACT`) trong dialog. Không xoá `UnitRedoModal` nếu nơi khác còn dùng.

### 10.4 Bước 6: Viết kịch bản (`pages/ScriptWriteStepPage.tsx`, `components/script/ScriptWriteCard.tsx`, `ScriptOverviewCard.tsx`, `ScriptBeatCard.tsx`, `ScriptRunPreview.tsx`; mới `ScriptPolishRunPreview.tsx`; `components/airun/AiRunDialog.tsx`)

- **Nút "Đọc lại cả bài"** trên `ScriptWriteCard`, cạnh nút viết các beat chưa có: `ChannelButton` ("▶ Đọc lại cả bài (kênh mặc định)", tím) kèm `AiRunPill`. Chỉ bật khi mọi beat đã có lời thoại; tắt thì hiện lý do dưới nút "Còn B3, B7 chưa có lời thoại".
- **`AiRunDialog`** (`size="xl"`) cho `POST /script/polish`. Trước khi chạy: ô ghi chú và dòng "Chưa đổi gì cho tới khi bạn chọn và áp dụng. Câu bạn đã viết không bị đổi".
- **Preview** (`ScriptPolishRunPreview`): đầu danh sách một dòng "AI đề xuất 9 thay đổi ở 5 beat; 2 bị bỏ" và hai nút trung tính "Chọn tất cả", "Bỏ chọn tất cả". Mỗi thay đổi là một hàng, nhóm theo beat: ô tick (mặc định tick mọi thay đổi không bị bỏ), mã câu, **chữ cũ** (gạch ngang, nhạt) → **chữ mới** (đậm), hoặc "Bỏ câu này" khi xoá, và dòng **vì sao** (`why`). Thay đổi bị bỏ nằm cuối, xám, không có ô tick, kèm `drop_reason`.
- **Nút trong hộp thoại**: nút "Áp dụng kết quả" mặc định được thay bằng **"Áp dụng 7 thay đổi"** (số theo ô đang tick; tắt khi không tick câu nào), có `loading`, gọi `POST /script/polish/apply {run_id, line_ids}`. Màu cam khi có beat đã duyệt sẽ về chờ duyệt, vàng nếu không (luật 6). Phía trên nút có khối impact (hộp này là xác nhận, luật 5): "N beat sẽ về chờ duyệt; ghi chú bàn giao của beat đó thành cũ; giọng đọc của câu đổi phải tạo lại", kèm tên beat. `AiRunDialog` cần một prop để thay hành động áp dụng mặc định; lượt này không áp dụng bằng `/ai-runs/{rid}/apply`.
- **Sau khi áp dụng**: dialog đóng và `ScriptWriteCard` hiện dòng kết quả "Đã đổi 7 câu trong 4 beat; 2 câu bỏ qua vì câu đã đổi sau khi AI đọc" (luôn hiện, kể cả "Không có câu nào đổi"). Các `ScriptBeatCard` bị đổi cập nhật tại chỗ từ `state` trả về (không tải lại trang, luật 11) và hàng câu đã đổi sáng lên.
- **`ScriptBeatCard`**: hiện nhãn "Do Creator" cho từng câu `mine` (mục 1.4) để thấy câu nào AI không đụng; sửa tay một câu đặt `mine` cho câu đó.

### 10.5 Bước 7: Rà soát và chốt (`pages/LockStepPage.tsx`, `components/lock/LockReviewTab.tsx`, `LockRunPreview.tsx`, `roles.ts`)

- **Nhóm mới** hiện trong tab Rà soát cùng các nhóm cũ, nhãn "Sức hút", "Lặp ý", "Thuật ngữ khó", theo thứ tự `ReviewGroups` (mục 6); mỗi nhóm có đếm số mục đang mở.
- **Bộ lọc nhóm**: một hàng chip ở đầu tab (Tất cả, từng nhóm), chọn nhiều, lọc phía client, mặc định Tất cả; chip nhóm không có mục thì mờ.
- **Mục `repetition` của máy** (có `lines` hai mã): hiện hai câu cạnh nhau, mỗi câu kèm beat và mã; hai nút "Mở câu b6.2" và "Mở câu b10.1" mở bước 6 tới đúng câu và làm câu đó sáng lên (luật 12). Đường "Chấp nhận kèm lý do" hiện có dùng cho cả hai loại mục.
- **`LockRunPreview`**: preview lượt rà soát AI nhận ba nhóm mới.
- Mục `info` "còn N cặp lặp nữa" chỉ là dòng thông báo, không chặn chốt.

## 11. Liên quan giữa các thay đổi

CR-151 không cần CR nào đợi trước. Nó chạm bảng dữ kiện, câu chuyện, beat và rà soát (đều ở authoring-service) và không trùng với CR đang mở đã biết. visual-service đọc phiên bản chốt theo khoá nên chỉ nhận thêm trường (mục 5.2). Hợp đồng cập nhật cùng thay đổi này: `docs/contracts/research-v1.md`, `story-structure-v1.md`, `beat-sheet-v1.md`, `script-v1.md`, `script-lock-v1.md`.

## 12. Quyết định đã chốt trong thiết kế

1. `use` tách khỏi `type`; dữ kiện cũ là `explain`.
2. Góc kể chọn trước mạch; `angle_options` không vào băm; chọn góc là sửa ô (về `pending` khi băm đổi).
3. Viết từng beat giữ nguyên nhưng ngữ cảnh gọn; thêm một lượt đọc lại cả bài có xem trước từng câu, thay vì viết cả bài một lượt.
4. Dữ kiện trùng và câu lặp do máy, không do AI.
5. `mine` theo từng câu để "Đọc lại cả bài" biết câu của Creator (mục 1.4).

## 13. Điểm mở và chỗ đã tự quyết

- **Chỉ so dữ kiện cùng `question_id`**, theo yêu cầu. Nếu F13 và F18 của dự án mẫu thuộc hai câu hỏi khác nhau thì máy không đánh dấu. Muốn bắt cả cặp khác câu hỏi, thêm ngưỡng cao hơn (đề xuất `jaccard ≥ 0,70`) riêng cho cặp đó; chưa làm.
- **`angle_hook` và `angle_turn`** là hai cột ngoài bốn trường đã thoả thuận (`angle`, `promise`, `through_line`, `angle_options`): cần chỗ lưu tình huống mở và bước ngoặt của góc đã chọn cho `story_frame`. Có thể gộp vào `angle` thành một khối chữ nếu muốn ít cột hơn.
- **`mine` theo câu** (mục 1.4) và cờ **`arc_before_angle`** (mục 4.2) là trường mới ngoài yêu cầu. Không có `mine` thì "không đổi câu Creator viết" chỉ làm được theo cả beat.
- **`POST /script/polish/apply` đọc preview của lượt chạy và tự chuyển lượt sang `applied`**; khi làm code cần xác nhận kho `ai_runs` cho phép việc đó ngoài đường `/{rid}/apply` (không thì thêm một hàm đánh dấu).
- **Ngưỡng** (mục 2 và 3) là giá trị khởi đầu, chưa đo trên nhiều dự án; code để thành hằng số có tên.
- **Bài rất dài** vượt context của model thì "Đọc lại cả bài" báo `400` có lý do; chưa có chế độ chia nhóm beat.
