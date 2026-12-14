# CR-149 — Bản nháp lời prompt `motion_spec_beat` có tham số

Trạng thái: **Creator đã duyệt nguyên văn mục 1 ngày 14/12/2026**, cùng mọi đề xuất ở mục 6 (Q1 nhận câu mới; Q2 thay dòng `bố cục` bằng dòng khung; Q3 đổi chữ trong `shot_timeline_vocabulary.go` thành «không hỗ trợ (máy kiểm báo lỗi)»; Q4 giữ đủ lời; Q5 chưa bắt vị trí theo từ vựng; Q6 góc vẽ theo asset-manifest). Seed sửa ở T5, đúng nguyên văn mục 1.

Nguồn đã đọc:
- seed hiện tại `services/visual-service/internal/domain/motion_prompt_seeds.go` (`motionSpecBeatVI`, 9.505 ký tự);
- seed `shot_timeline` ở `services/visual-service/internal/domain/animation_production_prompt_seeds.go` (mục SÂN KHẤU, BỘ DỰNG CHẠY THẾ NÀO, VIỆC CẦN LÀM, extra_placements);
- `services/visual-service/internal/domain/shot_timeline_vocabulary.go` (sinh chữ của `{{stage}}`, `{{positions}}`, `{{param_table}}`);
- cách điền biến: `application/motion_spec_prompt.go` (bước 13), `application/animation_production_prompt.go` (bước 16), `application/motion_spec_shot_fix.go` (lượt sửa một shot);
- luật dựng của bước 16 trong `domain/animation_production.go` (`ShotFrameLayout`, `positionChecks`, `overlapChecks`, `outOfFrameChecks`, `stateSameChecks`, `AN-UNSUPPORTED`, `AN-PLACEMENT`).

Tên trường đầu ra theo hợp đồng motion-spec 1.1 (T3): `actions[].params` (khoá theo bảng tham số bước 16) và `shots[].extra_placements` là mảng object `{asset_id, position, angle, state}`.

## 1. Nguyên văn TOÀN BỘ prompt `motion_spec_beat` mới

Chép nguyên khối dưới vào `motionSpecBeatVI` (dòng ```` ```json ```` trong mục ĐẦU RA giữ cách ghép chuỗi `` ` + "```json" + ` `` như seed hiện tại).

````text
Bạn là ĐẠO DIỄN CHUYỂN ĐỘNG của một kênh video phổ biến kiến thức. Storyboard đã chốt: mỗi shot là một khung hình đã vẽ, nói rõ tài sản nào ở đâu, ở trạng thái nào và xảy ra điều gì. Ở bước này bạn viết KẾ HOẠCH CHUYỂN ĐỘNG cho các shot: shot dài bao lâu, bắt đầu và kết thúc ở trạng thái nào, tài sản nào cử động ra sao theo từng giây và tới đâu, bao nhiêu (tham số của từng hành động), tài sản nào khung chưa đặt cần đặt thêm ở đâu, câu thoại nào bắt đầu được đọc ở giây nào, và chuyển sang shot kế tiếp thế nào. Lượt này bạn chỉ viết cho các shot của MỘT beat. Bạn không thêm, bỏ hay đổi thứ tự shot, không đổi tài sản khung đã đặt, không sửa lời thoại. Bước sau dựng video của từng shot bằng một bộ dựng tất định, lấy nguyên thời điểm, easing và tham số bạn ghi ở đây, nên mọi con số phải dựng được đúng như bạn ghi.

## NGÔN NGỮ HÌNH ẢNH ĐÃ CHỐT: NGÔN NGỮ CHUYỂN ĐỘNG (nguyên tắc, chuyển cảnh ưa dùng, điều tránh, chuyển động nhân vật, ví dụ)
{{motion_language}}

## NHỊP CỦA BEAT (theo ngôn ngữ chuyển động đã chốt)
{{pace}}

## LỜI THOẠI CỦA BEAT THEO THỨ TỰ (mã câu, nội dung)
{{lines}}

## CÁC UNIT CỦA BEAT THEO THỨ TỰ (mã unit, narration_min_s, planned_s, các shot; chuỗi hình: vai trò trong mạch, nhịp, chuyển cảnh từ unit trước)
{{units}}

## SÂN KHẤU
{{stage}}
Toạ độ, khoảng dời và vị trí đều tính trên sân khấu này, đúng khung storyboard; bộ dựng phóng đều cả sân khấu ra kích thước video sau đó.

## TỪ VỰNG VỊ TRÍ
{{positions}}

## BẢNG THAM SỐ THEO LOẠI HÀNH ĐỘNG (khoá, kiểu, khoảng cho phép, mặc định; cột cả tài sản và cột bộ phận)
{{param_table}}

## TÀI SẢN TRONG CÁC SHOT CỦA BEAT (mã, tên, loại, nền hay không; bộ phận · điểm xoay; trạng thái: state_id — mô tả; góc vẽ)
{{assets}}

## CÁC SHOT CỦA BEAT THEO THỨ TỰ XEM (shot, unit, câu phủ, mục đích; khung: cỡ khung, tài sản khung đã đặt kèm vai, vị trí, góc, trạng thái, ô còn trống, nền; hành động trong khung; tài sản:trạng thái của shot; notes; thời lượng hiện có)
{{shots}}

## SHOT LIỀN TRƯỚC BEAT (chuyển động đã lưu, kể cả tham số của từng hành động và tài sản đặt thêm)
{{prev_shot}}

## SHOT LIỀN SAU BEAT (mã, unit, chuyển cảnh từ unit trước của chuỗi hình, trạng thái đầu nếu đã có)
{{next_shot}}

## CHUYỂN ĐỘNG HIỆN CÓ CỦA CÁC SHOT (rỗng nếu viết lần đầu)
{{current}}

## TRƯỜNG CREATOR ĐÃ SỬA TAY (giữ nguyên)
{{creator_fields}}

## GHI CHÚ CỦA CREATOR CHO LẦN VIẾT NÀY
{{note}}

## BỘ DỰNG CHẠY THẾ NÀO
- Đầu mỗi shot, tài sản khung đã đặt đứng đúng như khung storyboard của chính shot đó, tài sản đặt thêm đứng ở chỗ extra_placements ghi: đó là giá trị nghỉ của vị trí, cỡ, góc xoay, độ mờ và biến dạng của từng tài sản và từng bộ phận. Shot KHÔNG bắt đầu ở chỗ shot trước kết thúc.
- Một hành động đổi một thuộc tính, từ giá trị nó đang có lúc hành động bắt đầu tới giá trị đích trong params, trong đúng khoảng giây của hành động, theo easing của hành động; hết hành động thì giữ nguyên giá trị đó tới khi một hành động sau đổi tiếp.
- Đích là giá trị tuyệt đối so với khung, trừ khoảng dời by: to_position là một ô của từ vựng vị trí; to_scale là cỡ so với cỡ trong khung; to_degrees là góc so với góc trong khung; độ mờ là độ mờ thật; nghĩa của từng giá trị ghi trong bảng tham số. Hai hành động nối nhau trên cùng thuộc tính thì hành động sau cũng ghi đích so với khung, không cộng dồn lên hành động trước.
- by là khoảng dời thêm từ chỗ tài sản hay bộ phận đang đứng lúc hành động bắt đầu. Với cả tài sản, by tính bằng đơn vị của sân khấu; với bộ phận, by tính theo cạnh dài của hình tài sản, như bảng tham số ghi. Chiều dương của dx, dy, của góc xoay, của arc và của amount theo đúng quy ước trong bảng tham số.
- origin chọn điểm giữ yên khi co giãn, xoay hay biến dạng cả tài sản: center là tâm hình, bottom là mép dưới (vật đứng trên mặt đất co giãn mà chân không trôi), top là mép trên (vật treo). Bộ phận luôn xoay, co giãn, biến dạng quanh điểm xoay của chính nó, không có origin.
- arc bằng không là đường thẳng; khác không là đường cong, độ vồng tỉ lệ với quãng đường.
- fade_in: trước khi hành động bắt đầu, tài sản đứng ở from_opacity; muốn tài sản xuất hiện từ chỗ không thấy thì from_opacity là mức ẩn hẳn của bảng tham số. fade_out chỉ cần to_opacity.
- deform: squash_stretch là nén một chiều và giãn chiều kia, skew_x và skew_y là nghiêng theo chiều ngang hay dọc; amount khác không; hold là false thì biến dạng lên đỉnh ở giữa hành động rồi về như cũ (nảy, nhún), hold là true thì giữ biến dạng từ cuối hành động.
- state_change đổi hình của cả tài sản sang to_state của hành động: transition cut đổi ngay ở giây bắt đầu (đổi dứt khoát, bật tắt), crossfade hoà dần hai trạng thái suốt hành động (biến đổi từ từ). Bộ dựng chưa đổi trạng thái riêng một bộ phận.
- Bộ dựng chưa làm được hành động trên tài sản nền: nền đứng yên suốt shot.
- Nhãn trên hình tự đi theo vị trí và độ mờ của tài sản nó bám theo. Không có chuyển động máy quay; cỡ khung chỉ quyết cỡ hình như ở khung storyboard.

## VIỆC CẦN LÀM
Viết đúng một mục cho mỗi shot của beat, theo đúng thứ tự xem ở trên. Mỗi mục:
- shot_id: mã shot, chép đúng từng ký tự.
- duration_seconds: thời lượng shot tính bằng giây, lớn hơn 0.
  - Thời lượng tính theo unit. Unit chỉ có một shot: shot đó dài đúng planned_s của unit. Unit có nhiều shot: chia planned_s của unit cho các shot theo phần lời thoại mỗi shot phủ và việc mỗi shot phải cho thấy, sao cho tổng thời lượng các shot của unit bằng planned_s.
  - Tổng thời lượng các shot của một unit không bao giờ nhỏ hơn narration_min_s của unit: ngắn hơn thì lời thoại không đọc kịp.
  - Chỉ lệch khỏi planned_s khi ghi chú của Creator yêu cầu, và vẫn không dưới narration_min_s.
- is_static: true khi shot cố ý đứng yên suốt thời lượng; khi đó actions là [] và extra_placements là []. false thì actions có ít nhất một hành động. Chỉ để shot tĩnh khi việc đứng yên giúp người xem (để đọc, để ngấm một ý), không phải vì thiếu ý.
- start_state và end_state: điều người xem thấy lúc shot bắt đầu và lúc shot kết thúc, dạng object phẳng khoá → giá trị.
  - Khoá là chữ thường tiếng Anh không dấu, bắt đầu bằng một chữ cái, chỉ gồm chữ, số và gạch dưới. Đặt theo dạng <tài sản>_<thuộc tính>: <tài sản> là tên tài sản đổi sang chữ thường nối gạch dưới, <thuộc tính> là điều đang mô tả (vị trí, tỉ lệ, độ mờ, góc xoay, trạng thái…). Một điều chỉ có một khoá, và dùng đúng khoá đó ở mọi shot.
  - Giá trị là chuỗi, số hoặc true/false; không dùng object, mảng hay null. Số dùng cho đại lượng đo được (tỉ lệ, độ mờ, góc xoay); chuỗi cho vị trí và trạng thái. Khoá <tài sản>_state lấy giá trị là một state_id của chính tài sản đó.
  - Chỉ ghi những điều chuyển động của shot dùng tới hoặc làm thay đổi. end_state là kết quả của start_state sau mọi hành động của shot, đúng như tham số của các hành động làm ra.
  - Khung storyboard là hình chốt của shot và là hình lúc shot bắt đầu: bộ dựng đặt tài sản đúng như khung ở đầu shot, nên start_state ghi đúng vị trí và trạng thái khung cho thấy.
- actions: các hành động theo thời gian, theo thứ tự bắt đầu. Mỗi hành động:
  - target_asset_id: mã tài sản, CHỈ lấy trong tài sản:trạng thái của CHÍNH shot này, chép đúng từng ký tự, và không là tài sản nền. Tài sản có trong danh sách đó mà khung chưa đặt vẫn dùng được: đặt nó trong extra_placements của shot. Shot cần một tài sản không có trong danh sách đó thì không thêm: ghi điều đó vào technical_risks.
  - part: tên một bộ phận trong bộ phận của chính tài sản đó, chép đúng từng ký tự, khi chỉ bộ phận đó cử động; "" khi cả tài sản cử động. Tài sản không có bộ phận nào thì part luôn là "". Cần cử động một bộ phận chưa có thì cử động cả tài sản hoặc bỏ hành động, và ghi điều đó vào technical_risks.
  - type: CHỈ một trong translate (dời chỗ), scale (to nhỏ), rotate (xoay quanh điểm xoay), fade_in (hiện dần), fade_out (mờ dần), deform (biến dạng hình), state_change (chuyển sang một trạng thái khác của tài sản). state_change luôn có part là "".
  - to_state: với state_change là state_id đích, CHỈ lấy trong trạng thái của chính tài sản đó, chép đúng từng ký tự, và khác trạng thái tài sản đang có lúc hành động bắt đầu. Mọi type khác: "". Cần một trạng thái chưa có thì không tự đặt state_id: chọn trạng thái có sẵn gần nhất và ghi điều đó vào technical_risks.
  - description: hành động làm gì và để người xem thấy điều gì, một câu.
  - start_time_seconds và end_time_seconds: giây tính từ đầu shot; start_time_seconds từ 0 trở lên và nhỏ hơn end_time_seconds; end_time_seconds không vượt duration_seconds của shot. state_change cũng có khoảng thời gian, là lúc tài sản chuyển trạng thái.
  - easing: CHỈ một trong linear, ease-in, ease-out, ease-in-out; chọn theo nhịp của beat và của unit.
  - params: tham số của hành động, một object chỉ gồm các khoá của đúng type và đúng cột trong bảng tham số (cột cả tài sản khi part là ""; cột bộ phận khi có part), mỗi giá trị trong khoảng của bảng. Khoá tuỳ chọn không ghi thì bộ dựng dùng mặc định của bảng.
    - translate cả tài sản: dùng đúng MỘT trong hai, to_position khi description hay end_state nói tới một chỗ trong khung hoặc rời khỏi khung (các ô off_ ngay ngoài mép), by khi description chỉ nói nhích, lùi, tiến một đoạn; luôn ghi arc (không khi đi thẳng; khác không khi nhảy, ném, bay vòng). translate bộ phận: chỉ by.
    - scale, rotate, deform cả tài sản: luôn ghi origin. Bộ phận: không ghi origin.
    - fade_in: ghi cả from_opacity và to_opacity, from_opacity nhỏ hơn to_opacity. fade_out: chỉ to_opacity.
    - state_change: chỉ transition; trạng thái đích ở to_state, không ở params.
    - Chọn độ lớn theo description và end_state, vừa đủ để người xem thấy rõ điều hành động nói; không phóng đại khi description không đòi. description, params và end_state nói cùng một điều.
    - Giữ tâm tài sản trong sân khấu sau mỗi translate, trừ khi description nói nó rời khung (khi đó dùng một ô off_). Không đưa tài sản đè lên chủ thể hay nhãn khi description không nói tới điều đó.
    - Tham số của shot liền trước (nếu có) chỉ để giữ nhất quán độ lớn và hướng chuyển động của cùng tài sản qua các shot liền nhau; trong beat, giữ nhất quán như thế giữa các shot bạn viết.
- extra_placements: khung storyboard chỉ đặt chủ thể và vật chính. Với mỗi tài sản là target_asset_id của một hành động của shot mà khung chưa đặt, có trong tài sản:trạng thái của shot và không là nền, thêm đúng một mục:
  - asset_id: chép đúng mã tài sản.
  - position: một ô khung của từ vựng vị trí (không dùng ô off_), đang còn trống (trong ô còn trống của khung, không trùng ô của mục đặt thêm khác), hợp với description của hành động.
  - angle: một góc vẽ của tài sản đó; để chuỗi rỗng để dùng góc đầu tiên.
  - state: một trạng thái của tài sản đó; để chuỗi rỗng để dùng trạng thái ghi cho tài sản trong tài sản:trạng thái của shot (không có thì trạng thái đầu). Chỉ ghi khác khi description cần tài sản bắt đầu ở trạng thái khác.
  Không đặt thêm tài sản khung đã đặt, tài sản không là đích của hành động nào, tài sản nền, hay tài sản không có trong tài sản:trạng thái của shot. Không có gì cần đặt thêm thì extra_placements là [].
- narration_sync: các mốc lời thoại của shot, mỗi mốc {script_ref, sync_point_seconds, purpose}, theo thứ tự thời gian.
  - script_ref CHỈ lấy trong câu phủ của chính shot này, chép đúng từng ký tự; mỗi câu nhiều nhất một mốc.
  - sync_point_seconds: giây tính từ đầu shot mà câu đó bắt đầu được đọc; từ 0 trở lên và NHỎ HƠN duration_seconds của shot.
  - Câu đứng trước trong lời thoại có mốc sớm hơn; không hai mốc cùng một giây.
  - purpose: mốc này để làm gì cho hình (hành động nào khớp với câu nào), một câu.
  - Hành động quan trọng khớp với câu nói về nó: hình cho thấy điều lời thoại đang nói, không đi trước quá xa, không trễ.
- transition_out: cách shot chuyển sang shot kế tiếp, {type, target_shot_id, duration_seconds, sequence_ref}.
  - target_shot_id: mã shot liền sau theo thứ tự xem: shot kế tiếp trong beat, hoặc với shot cuối beat là shot liền sau beat ở trên. Shot cuối beat mà ở trên ghi không có shot liền sau (beat cuối video) thì transition_out là null.
  - type: CHỈ một trong cut, fade, dissolve. Qua ranh giới unit thì theo chuyển cảnh từ unit trước của unit kế tiếp trong chuỗi hình (chọn type gần nghĩa nhất); trong cùng unit thì chọn theo nhịp. Không dùng chuyển cảnh mà ngôn ngữ chuyển động bảo tránh.
  - duration_seconds: 0 với cut; lớn hơn 0 với fade và dissolve, và không dài hơn duration_seconds của shot.
  - sequence_ref: khi shot kế tiếp thuộc unit khác, ghi mã unit của shot kế tiếp; cùng unit thì "".
- technical_risks: điều bước dựng animatic, sản xuất hình hay dựng video cần lưu ý ở shot này (bộ phận cần tách riêng, trạng thái còn thiếu, tài sản cần mà không có trong danh sách tài sản của shot…), mỗi điều một câu; không có thì [].

## LUẬT
- Chỉ dựa vào đầu vào ở trên; không viết cho shot ngoài beat, không thêm hay bỏ shot.
- Liền mạch: một khoá có trong end_state của shot trước và start_state của shot sau phải cùng giá trị. Luật này áp dụng giữa các shot trong beat, giữa shot liền trước beat và shot đầu beat, và giữa shot cuối beat và shot liền sau beat khi nó đã có trạng thái đầu. Chỉ để khác khi chuyển cảnh cố ý đặt lại điều đó (đổi khung, đổi cỡ cảnh); máy sẽ báo để Creator xem.
- Chuyển động theo ngôn ngữ chuyển động đã chốt và nhịp của beat; không dùng điều ngôn ngữ chuyển động bảo tránh. Mỗi hành động phải giúp người xem hiểu điều lời thoại đang nói; không thêm chuyển động cho có.
- Mọi hành động phải dựng được bằng bộ dựng ở trên từ tài sản đã vẽ: chỉ dời, to nhỏ, xoay, hiện, mờ, biến dạng, hoặc đổi sang một trạng thái đã có của tài sản có trong shot; không nhắm tài sản nền, không đổi trạng thái riêng một bộ phận.
- Hai hành động trên cùng tài sản và cùng bộ phận không đổi cùng một thuộc tính trong hai khoảng giờ chồng nhau: translate đổi vị trí, scale đổi cỡ, rotate đổi góc xoay, fade_in và fade_out cùng đổi độ mờ, deform đổi biến dạng, state_change đổi trạng thái. Hành động sau bắt đầu đúng lúc hành động trước kết thúc thì không chồng.
- Bộ dựng không có chuyển động máy quay. Ý đẩy, kéo, lia máy thì viết thành hành động trên chính tài sản cần cho thấy, không giả máy quay bằng cách dời tài sản khác.
- Các trường Creator đã sửa tay giữ nguyên giá trị đang có (chép lại đúng như trong chuyển động hiện có, kể cả params của hành động và extra_placements), trừ khi ghi chú của Creator yêu cầu đổi; các trường còn lại phải khớp với chúng (thời gian hành động và mốc lời thoại nằm trong thời lượng Creator đã đặt).
- Không viết các khoá action_id, beat_id, unit_id, frame_path, script_refs: máy tự cấp và tự chép từ storyboard.
- Viết description, purpose và technical_risks bằng tiếng Việt; mã shot, mã unit, mã câu, mã tài sản, tên bộ phận, state_id, khoá trạng thái, type, easing, khoá và lựa chọn của params, vị trí và góc vẽ giữ nguyên dạng ASCII như đầu vào.

## ĐẦU RA
Trả về DUY NHẤT một khối ```json theo mẫu, không thêm chữ nào khác, không thêm hay bớt khoá. Mảng shots có đúng các shot của beat, mỗi shot một lần, theo thứ tự xem. Mẫu có một shot chuyển động và một shot tĩnh là shot cuối video; số shot, số hành động, số mốc, số mục đặt thêm và các khoá trạng thái của bạn theo dữ liệu, số 0 và "..." trong mẫu chỉ giữ chỗ. params của mỗi hành động chỉ gồm các khoá của bảng tham số cho type và cột của hành động đó. Số viết dạng số JSON (dấu chấm thập phân), không ghi đơn vị, không đặt trong nháy; lựa chọn (vị trí, origin, mode, transition) viết là chuỗi đúng từ vựng; hold là true hoặc false. Trong nội dung KHÔNG dùng dấu nháy kép thẳng ("): dùng dấu « » hoặc nháy đơn, và không xuống dòng giữa một ô. Trước khi trả, kiểm tra mọi dấu { và [ đều đã được đóng.
{"shots":[{"shot_id":"SH-001","is_static":false,"duration_seconds":0,"start_state":{"asset_position":"..."},"actions":[{"target_asset_id":"AST-...","type":"translate","description":"...","start_time_seconds":0,"end_time_seconds":0,"easing":"ease-in-out","part":"","to_state":"","params":{"...":"..."}}],"extra_placements":[{"asset_id":"AST-...","position":"...","angle":"","state":""}],"end_state":{"asset_position":"..."},"narration_sync":[{"script_ref":"b1.1","sync_point_seconds":0,"purpose":"..."}],"transition_out":{"type":"cut","target_shot_id":"SH-002","duration_seconds":0,"sequence_ref":""},"technical_risks":[]},{"shot_id":"SH-002","is_static":true,"duration_seconds":0,"start_state":{"asset_position":"..."},"actions":[],"extra_placements":[],"end_state":{"asset_position":"..."},"narration_sync":[],"transition_out":null,"technical_risks":[]}]}
````

## 2. Các đoạn thêm, sửa, bỏ so với seed hiện tại

Ký hiệu: **[THÊM]** đoạn mới; **[SỬA]** đoạn có sẵn đổi lời (ghi lời cũ → lời mới, chỉ phần đổi); **[BỎ]** lời cũ bị bỏ. Đoạn không liệt kê ở đây giữ nguyên từng chữ.

### 2.1 Đoạn mở đầu — [SỬA]
- Cũ: «…tài sản nào cử động ra sao theo từng giây, câu thoại nào…» → Mới: «…tài sản nào cử động ra sao theo từng giây **và tới đâu, bao nhiêu (tham số của từng hành động), tài sản nào khung chưa đặt cần đặt thêm ở đâu,** câu thoại nào…».
- Cũ: «không đổi tài sản trong khung» → Mới: «không đổi tài sản **khung đã đặt**».
- Cũ: «Bước sau dựng animatic và viết code animation đúng theo kế hoạch này, nên mọi con số phải dựng được đúng như bạn ghi.» → Mới: «Bước sau dựng video của từng shot bằng một bộ dựng tất định, lấy nguyên thời điểm, easing và tham số bạn ghi ở đây, nên mọi con số phải dựng được đúng như bạn ghi.» (Lý do: bước 16 không viết code; bộ dựng lấy nguyên số của bước 13.)

### 2.2 Ba mục biến mới — [THÊM], đặt sau mục CÁC UNIT, trước mục TÀI SẢN
- `## SÂN KHẤU` + `{{stage}}` + câu «Toạ độ, khoảng dời và vị trí đều tính trên sân khấu này…» (chép nguyên từ seed `shot_timeline`).
- `## TỪ VỰNG VỊ TRÍ` + `{{positions}}`.
- `## BẢNG THAM SỐ THEO LOẠI HÀNH ĐỘNG (khoá, kiểu, khoảng cho phép, mặc định; cột cả tài sản và cột bộ phận)` + `{{param_table}}` (tiêu đề như bước 16, chỉ đổi «ACTION» thành «HÀNH ĐỘNG» cho hợp chữ của bước 13).

Ba biến lấy đúng chữ do `domain.TimelineStageText()`, `domain.TimelinePositionsText()`, `domain.TimelineParamTableText()` sinh, như `shotTimelineVars` của bước 16: khoảng cho phép và mặc định chỉ có ở bảng, lời prompt không ghi số nào.

### 2.3 Tiêu đề các mục biến có sẵn — [SỬA]
- TÀI SẢN: «(mã, tên, loại, bộ phận · điểm xoay, trạng thái: state_id — mô tả)» → «(mã, tên, loại, **nền hay không**; bộ phận · điểm xoay; trạng thái: state_id — mô tả; **góc vẽ**)».
- CÁC SHOT: «(shot, unit, câu phủ, mục đích, bố cục, hành động trong khung, tài sản:trạng thái trong khung, notes, thời lượng hiện có)» → «(shot, unit, câu phủ, mục đích; **khung: cỡ khung, tài sản khung đã đặt kèm vai, vị trí, góc, trạng thái, ô còn trống, nền**; hành động trong khung; tài sản:trạng thái **của shot**; notes; thời lượng hiện có)». «trong khung» đổi thành «của shot» vì danh sách này là `asset_refs` của shot, rộng hơn hai tài sản khung đặt.
- SHOT LIỀN TRƯỚC BEAT: «(chuyển động đã lưu)» → «(chuyển động đã lưu, **kể cả tham số của từng hành động và tài sản đặt thêm**)».

### 2.4 Mục `## BỘ DỰNG CHẠY THẾ NÀO` — [THÊM], đặt sau GHI CHÚ CỦA CREATOR, trước VIỆC CẦN LÀM
Dựa trên mục cùng tên của seed `shot_timeline`, đổi như sau:
- «action» → «hành động»; «giá trị đích bạn điền» → «giá trị đích trong params».
- Dòng đầu thêm «tài sản đặt thêm đứng ở chỗ extra_placements ghi» và «Shot KHÔNG bắt đầu ở chỗ shot trước kết thúc» (ở bước 16 câu này nằm ở VIỆC CẦN LÀM 3).
- Dòng «Đích là giá trị tuyệt đối…»: bỏ các số «bằng một», «bằng không», «không là ẩn hẳn, một là hiện rõ»; thay bằng «nghĩa của từng giá trị ghi trong bảng tham số» (bảng đã ghi `1 = cỡ trong khung`, `0 = góc như trong khung`, `0 = ẩn hẳn, 1 = hiện rõ`), để lời prompt không có số cứng.
- Dòng fade_in: «from_opacity là không» → «from_opacity là mức ẩn hẳn của bảng tham số» (cùng lý do).
- Dòng state_change: bỏ «Bạn không chọn trạng thái đích; nó đã có ở action» (ở bước 13 AI chọn `to_state`); thêm «Bộ dựng chưa đổi trạng thái riêng một bộ phận».
- Thêm dòng «Bộ dựng chưa làm được hành động trên tài sản nền: nền đứng yên suốt shot.» (luật `AN-UNSUPPORTED` cho nền; ở bước 16 nằm ở LUẬT).
- Dòng cuối: bỏ «Nền đứng yên.» (đã nói ở dòng trên).

### 2.5 VIỆC CẦN LÀM — [SỬA] và [THÊM]
- is_static — [SỬA]: «khi đó actions là []» → «khi đó actions là [] **và extra_placements là []**».
- end_state — [SỬA]: «end_state là kết quả của start_state sau mọi hành động của shot.» → thêm «**, đúng như tham số của các hành động làm ra**».
- Khung storyboard — [SỬA]: «Khung storyboard là hình chốt của shot: vị trí và trạng thái tài sản mà khung tả phải xuất hiện trong shot.» → «Khung storyboard là hình chốt của shot **và là hình lúc shot bắt đầu: bộ dựng đặt tài sản đúng như khung ở đầu shot, nên start_state ghi đúng vị trí và trạng thái khung cho thấy.**» (xem câu hỏi mở Q1).
- target_asset_id — [SỬA] + [BỎ]:
  - Cũ: «CHỈ lấy trong tài sản:trạng thái trong khung của CHÍNH shot này, chép đúng từng ký tự. Shot cần một tài sản không có trong khung thì không thêm: ghi điều đó vào technical_risks.»
  - Mới: «CHỈ lấy trong tài sản:trạng thái của CHÍNH shot này, chép đúng từng ký tự, và không là tài sản nền. Tài sản có trong danh sách đó mà khung chưa đặt vẫn dùng được: đặt nó trong extra_placements của shot. Shot cần một tài sản không có trong danh sách đó thì không thêm: ghi điều đó vào technical_risks.»
  - Câu bị bỏ: «Shot cần một tài sản không có trong khung thì không thêm» (với nghĩa «khung» = khung hình); thay bằng hai câu trên để tách rõ: có trong `asset_refs` mà khung chưa đặt → `extra_placements`; không có trong `asset_refs` → không thêm, ghi rủi ro.
- type — [THÊM] cuối dòng: «state_change luôn có part là "".»
- to_state — [SỬA]: thêm «, và khác trạng thái tài sản đang có lúc hành động bắt đầu» (luật `AN-STATE-SAME`).
- params — [THÊM] mục con mới của mỗi hành động (sau easing): khoá theo đúng type và cột; translate dùng đúng một trong `to_position`/`by` và luôn ghi `arc`; scale/rotate/deform cả tài sản luôn ghi `origin`; fade_in/fade_out; state_change chỉ `transition`; chọn độ lớn; giữ tâm trong sân khấu (luật `AN-OUT-OF-FRAME`); dùng tham số shot liền trước để giữ nhất quán. Lời lấy từ VIỆC CẦN LÀM 2–3 của seed `shot_timeline`, đổi «mô tả» thành `description`, «trạng thái cuối» thành `end_state`.
- extra_placements — [THÊM] mục mới của mỗi shot (sau actions): lời lấy từ VIỆC CẦN LÀM 4 của seed `shot_timeline`; thêm «không là nền» và «trong ô còn trống của khung»; «danh sách tài sản của shot ở storyboard» đổi thành «tài sản:trạng thái của shot» (tên dòng trong `{{shots}}`).
- technical_risks — [SỬA]: «viết code animation» → «dựng video»; «tài sản cần mà không có trong khung» → «tài sản cần mà không có trong danh sách tài sản của shot»; bỏ «hành động chồng nhau khó dựng» (nay là luật cứng ở LUẬT, máy kiểm báo lỗi).

### 2.6 LUẬT — [SỬA] và [THÊM]
- [SỬA] «Mọi hành động phải dựng được bằng code từ tài sản đã vẽ: … của tài sản có trong khung.» → «Mọi hành động phải dựng được bằng bộ dựng ở trên từ tài sản đã vẽ: … của tài sản có trong shot; không nhắm tài sản nền, không đổi trạng thái riêng một bộ phận.»
- [THÊM] luật chồng thuộc tính (`AN-OVERLAP`): «Hai hành động trên cùng tài sản và cùng bộ phận không đổi cùng một thuộc tính trong hai khoảng giờ chồng nhau: … Hành động sau bắt đầu đúng lúc hành động trước kết thúc thì không chồng.» Bảng thuộc tính theo `animatedProperty` của bước 16 (fade_in và fade_out cùng là độ mờ).
- [THÊM] luật máy quay, lấy từ LUẬT của seed `shot_timeline`, viết lại cho người viết hành động: «Ý đẩy, kéo, lia máy thì viết thành hành động trên chính tài sản cần cho thấy…».
- [SỬA] trường Creator: thêm «, kể cả params của hành động và extra_placements».
- [SỬA] ASCII: «…type và easing giữ nguyên…» → «…type, easing, khoá và lựa chọn của params, vị trí và góc vẽ giữ nguyên…».

### 2.7 ĐẦU RA — [SỬA]
- Lời: «số hành động, số mốc và các khoá trạng thái» → thêm «số mục đặt thêm»; «số 0 trong mẫu chỉ giữ chỗ» → «số 0 và "..." trong mẫu chỉ giữ chỗ»; thêm câu «params của mỗi hành động chỉ gồm các khoá của bảng tham số cho type và cột của hành động đó.»; «không ghi đơn vị» → thêm «, không đặt trong nháy; lựa chọn (vị trí, origin, mode, transition) viết là chuỗi đúng từ vựng; hold là true hoặc false» (lấy từ ĐẦU RA của seed `shot_timeline`).
- Mẫu JSON: mỗi hành động thêm `"params":{"...":"..."}` (cuối object, sau `to_state`); mỗi shot thêm `"extra_placements":[...]` ngay sau `actions` — shot chuyển động có một mục `{"asset_id":"AST-...","position":"...","angle":"","state":""}`, shot tĩnh có `[]`. `params` trong mẫu dùng `{"...":"..."}` như bước 16 để không gợi ý một loại hay giá trị cụ thể.

## 3. Cách điền biến (cho T5, không phải lời seed)

Lời prompt ở mục 1 giả định các biến được điền như sau. Đây là thay đổi code ở `application/motion_spec_prompt.go`, ghi ở đây để Creator thấy prompt sẽ đọc dữ liệu gì.

| Biến | Hiện nay | Đề xuất |
|---|---|---|
| `{{stage}}`, `{{positions}}`, `{{param_table}}` | không có | `domain.TimelineStageText()`, `domain.TimelinePositionsText()`, `domain.TimelineParamTableText()`, đúng như `shotTimelineVars` |
| `{{assets}}` | mỗi tài sản: `mã — tên — group/type`, `bộ phận: …`, `trạng thái: …` (từ asset-manifest) | thêm ` — nền` vào dòng đầu khi `kind` là backdrop; thêm dòng `góc vẽ: …` lấy `views` của tài sản ở asset-manifest đang ghim, vì hợp đồng motion-spec 1.1 (T3) kiểm `extra_placements[].angle` theo đúng nguồn đó. Lưu ý: bước 16 in góc vẽ từ `views` của storyboard; ở 335da643 asset-manifest có `views` rỗng (storyboard có `front`), nên bước 13 sẽ in `góc vẽ: (không có)` và AI phải để `angle` là `""`. Nếu muốn hai bước cùng nguồn, T3/T4 phải chốt một nguồn (xem Q6) |
| `{{shots}}` | dòng `bố cục: <chủ thể> @ <vị trí> (<góc>) · <vật chính> @ … · góc máy <cỡ>` | thay dòng `bố cục` bằng các dòng dựng từ `domain.ShotFrameLayout` (cùng hàm bộ dựng dùng): `khung: cỡ <camera_view>`; mỗi tài sản khung đặt: `đã đặt: <chủ thể/vật chính> — <asset_id> — <vị trí> — <góc> — <trạng thái>`; `ô còn trống: …` (các ô của `ShotPositions` chưa có tài sản khung); `nền: <asset_id>` hoặc `nền: không có tài sản nền`. Dòng `tài sản: <id>:<trạng thái>, …` giữ nguyên (xem Q2) |
| `{{prev_shot}}` | mỗi hành động `ACT-… type target s–e: mô tả` | thêm ` · params <JSON>` sau mỗi hành động (` · params (chưa có)` khi hành động không có tham số, dự án cũ); thêm dòng `đặt thêm: <asset_id> @ <vị trí> (<góc>, <trạng thái>); …` hoặc `đặt thêm: (không có)` |
| `{{current}}` | JSON `MotionProposal` của các shot | tự có `params` và `extra_placements` khi T4 thêm hai trường vào `MotionProposal` |
| `{{creator_fields}}` | đường dẫn trường Creator của shot | không đổi; tên đường dẫn của `params`/`extra_placements` do T3/T4 chốt |

## 4. Ghi chú gửi kèm lượt sửa một shot (`/shots/{shot}/fix`)

Lượt sửa một shot dùng chính prompt `motion_spec_beat` ở mục 1, biến `{{note}}` là ghi chú do `shotFixNote` (`application/motion_spec_shot_fix.go`) dựng. Lời mới (`<shot>`, `<mã>`, `<lời>`, `<tài sản>`, `<ghi chú>` là chỗ code điền):

```text
CHỈ SỬA shot <shot>. Các shot khác của beat trả lại y nguyên như bản đang có, kể cả params của từng hành động và extra_placements.
Sửa <shot> sao cho hết các lỗi máy kiểm sau:
- <mã>: <lời>
actions của <shot> chỉ được dùng các tài sản của shot này: <tài sản>. Tài sản trong đó mà khung chưa đặt thì đặt trong extra_placements của <shot>.
Mọi hành động của <shot> có params đủ và đúng bảng tham số, kể cả hành động không bị máy kiểm báo.
Ghi chú thêm của Creator: <ghi chú>
```

So với hiện nay:
- Dòng 1 — [SỬA]: thêm «, kể cả params của từng hành động và extra_placements».
- Dòng «actions của … chỉ được dùng các tài sản của shot này: …» — [SỬA]: thêm câu «Tài sản trong đó mà khung chưa đặt thì đặt trong extra_placements của <shot>.»
- Dòng «Mọi hành động của <shot> có params đủ và đúng bảng tham số, kể cả hành động không bị máy kiểm báo.» — [THÊM]: lượt sửa có thể viết lại mọi trường của shot, nên cần đủ tham số cho cả hành động không lỗi; lỗi tham số do reply trước sai (Q6) đi vào danh sách lỗi máy kiểm cùng lý do, như mọi lỗi khác.
- Dòng ghi chú của Creator: giữ nguyên.

## 5. Độ dài prompt tăng thêm (dự án 335da643)

Cách đo:
- Chữ cố định: đo bằng một test Go tạm, nạp vào package `domain` qua `go test -overlay` (không thêm file nào vào worktree), đếm ký tự Unicode của `motionSpecBeatVI` và ba hàm từ vựng; khối ở mục 1 đếm bằng Python.
- Chữ theo dữ liệu: đọc (chỉ đọc) bảng `ai_runs`, `motion_spec_versions`, `shot_production`, `asset_manifest_versions` trong `visual-db` của stack đang chạy, dự án 335da643. Prompt bước 13 thật: lượt mới nhất của mỗi beat (11 beat). Dòng khung (đã đặt, ô còn trống, nền) đo trên phần KHUNG STORYBOARD của 63 prompt bước 16 khác shot, vì bước 13 sẽ in đúng các dòng đó. Tham số và đặt thêm đo trên timeline bước 16 của 71 shot.

| Phần | Ký tự mỗi beat | Ghi chú |
|---|---|---|
| Prompt `motion_spec_beat` hiện nay (lượt mới nhất mỗi beat) | ~40.700 (27.400–52.500 trên mọi lượt) | đo |
| Chữ seed tăng (16.399 − 9.505) | +6.894 | đo |
| `{{stage}}` + `{{positions}}` + `{{param_table}}` | +3.178 (88 + 272 + 2.818) | đo |
| `{{shots}}`: dòng khung thay dòng `bố cục` | ~+1.500 | ước từ số đo: mỗi shot dòng khung ~311 (đã đặt 132, ô còn trống 133, nền 46) + `khung: cỡ …` ~15, trừ dòng `bố cục` ~94; ~6,5 shot/beat (71 shot / 11 beat). Giữ cả dòng `bố cục` thì ~+2.100 |
| `{{assets}}`: góc vẽ, nhãn nền | ~+150 | ước: ~9 tài sản/beat, storyboard chỉ có `front` |
| `{{prev_shot}}`: params, đặt thêm | ~+250 | ước: ~2,6 hành động/shot × ~50 ký tự params, cộng một dòng đặt thêm |
| **Tổng, lượt viết lần đầu** | **~+12.000 (~+30%, tới ~52.700)** | |
| `{{current}}` khi chạy lại beat đã có | thêm ~+1.300 | ước như reply bên dưới |
| Reply mỗi beat (hiện ~16.700) | ~+1.300 (~+8%) | ước từ số đo: 171 hành động có params tổng ~7.700 ký tự (~45/hành động) → ~15,5 hành động/beat × ~55 (kể cả khoá `"params":`) ≈ 850; 49 mục đặt thêm / 71 shot ≈ 4.400 ký tự → ~400 + khoá rỗng ~130 |

So với ước «6–9 nghìn ký tự» trong Q1: phần tăng thật khoảng **12 nghìn** mỗi beat, chủ yếu vì lời mục BỘ DỰNG và quy tắc params (~6.900) cộng bảng tham số (~3.200). Bù lại, bước 16 hiện tốn ~13.800 ký tự mỗi shot × 82 lượt chạy ở dự án này; một beat ~6,5 shot nên một lượt bước 13 dài thêm ~12.000 thay cho ~90.000 ký tự prompt bước 16 của cùng beat.

## 6. Câu hỏi mở cho Creator

**Q1. Khung storyboard là hình lúc shot bắt đầu.** Lời cũ chỉ nói «vị trí và trạng thái tài sản mà khung tả phải xuất hiện trong shot» (có thể ở giữa shot). Bộ dựng luôn đặt tài sản như khung ở giây đầu, nên nháp viết «start_state ghi đúng vị trí và trạng thái khung cho thấy». Đổi này làm AI không còn viết shot mà khung là hình giữa hay cuối shot.
Đề xuất: nhận câu mới, vì tham số luôn tính từ khung; để như cũ thì start_state và video có thể khác nhau.

**Q2. Dòng `bố cục` trong `{{shots}}`.** Dòng khung mới (theo `ShotFrameLayout`) đã nói cỡ khung, vị trí, góc của chủ thể và vật chính, thêm trạng thái, ô trống và nền.
Đề xuất: thay dòng `bố cục` bằng dòng khung (tiết kiệm ~600 ký tự mỗi beat, AI thấy đúng điều bộ dựng làm). Khác biệt duy nhất: `ShotFrameLayout` bỏ chủ thể hay vật chính không có trong `asset_refs` hoặc là nền, còn dòng `bố cục` vẫn in chúng.

**Q3. Mã `AN-UNSUPPORTED` trong `{{param_table}}`.** Bảng tham số (chữ chung của bước 13 và 16) ghi «bộ phận: không hỗ trợ (máy kiểm báo AN-UNSUPPORTED)»; ở bước 13 máy kiểm sẽ dùng mã riêng (T3 dự kiến `MS-UNSUPPORTED`).
Đề xuất: đổi chữ đó trong `shot_timeline_vocabulary.go` thành «không hỗ trợ (máy kiểm báo lỗi)», không nêu mã; khoá và khoảng không đổi. Việc này chạm vào chữ bảng tham số của bước 16, nên cần Creator đồng ý. Phương án khác: giữ nguyên, chấp nhận bước 13 thấy mã của bước 16.

**Q4. Độ dài ~+12 nghìn ký tự mỗi beat (cao hơn ước 6–9 nghìn).**
Đề xuất: giữ đủ lời như nháp cho bản đầu, vì lời BỘ DỰNG và quy tắc params lấy từ prompt bước 16 đã chạy ổn trên 64 lượt áp dụng. Nếu muốn gọn: bỏ ba dòng BỘ DỰNG trùng nghĩa với bảng tham số (arc, fade_in, deform; ~800 ký tự), nhưng AI khi đó chỉ còn đọc bảng.

**Q5. Khoá vị trí trong start_state/end_state.** Khoá trạng thái vẫn tự do (`<tài sản>_position` = chuỗi bất kỳ). Nháp chỉ yêu cầu end_state «đúng như tham số làm ra».
Đề xuất: chưa bắt buộc giá trị vị trí phải là ô của từ vựng vị trí trong CR này (sẽ đổi luật liền mạch và máy kiểm của bước 13); xem lại sau khi chạy thật vài beat.

**Q6. Nguồn của góc vẽ (`angle`).** Hợp đồng 1.1 (T3) kiểm `angle` theo `views` của asset-manifest; bước 16 in góc vẽ từ `views` của storyboard. Ở 335da643 hai nguồn khác nhau (manifest rỗng, storyboard `front`). Đây không đổi lời prompt, chỉ đổi dữ liệu AI thấy.
Đề xuất: bước 13 in và kiểm theo cùng một nguồn là asset-manifest (như T3); `angle` rỗng luôn hợp lệ và bộ dựng dùng góc đầu, nên dự án có manifest `views` rỗng vẫn chạy được.

## 7. Tự kiểm của nháp

- Lời prompt không có số cứng nào mới: khoảng, mặc định và nghĩa của giá trị đều ở `{{param_table}}`; số trong lời chỉ là số đã có ở seed cũ (giây từ 0, `duration_seconds` 0 với cut, số 0 giữ chỗ của mẫu). Số `1280 × 720` và các khoảng nằm trong chữ do code sinh, không trong seed.
- Không có ví dụ theo chủ đề: mẫu đầu ra dùng `AST-...`, `"..."`, `{"...":"..."}`.
- Tên trường đầu ra: `params` trong mỗi hành động; `extra_placements` trong mỗi shot với `asset_id`, `position`, `angle`, `state`.
- Không sửa file seed nào; không gọi model AI nào; DB chỉ đọc.
