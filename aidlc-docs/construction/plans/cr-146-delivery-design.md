# CR-146 · Bước 21 Xuất & bàn giao (delivery-manifest): design (T2)

Trạng thái: **bản nháp, chờ Creator duyệt** · 2026-12-06 · nhánh tài liệu `docs/cr-141-146-design` (code sẽ ở `feature/cr-146-delivery`)
Mockup: [`cr-146-delivery-ui-mockup.html`](cr-146-delivery-ui-mockup.html) (T1). Contract: [`docs/contracts/delivery-manifest-v1.md`](../../../docs/contracts/delivery-manifest-v1.md). Quyết định kiến trúc: [ADR-0068](../../decisions/ADR-0068-delivery-package-by-video-assembly-lock-before-publish.md) (theo [ADR-0063](../../decisions/ADR-0063-visual-service-owns-steps-16-21-and-deterministic-shot-builder.md), [ADR-0060](../../decisions/ADR-0060-versions-table-holds-draft.md), [ADR-0061](../../decisions/ADR-0061-animatic-video-built-by-video-assembly.md), [ADR-0066](../../decisions/ADR-0066-sound-mix-from-picture-lock-and-licensed-audio-library.md), [ADR-0067](../../decisions/ADR-0067-final-qc-deterministic-gate-measured-by-video-assembly.md), [ADR-0026](../../decisions/ADR-0026-two-tier-oauth-apps-and-accounts.md)).

## 1. Mục tiêu

Bước 21 đóng gói video đã qua QC thành một bộ bàn giao cố định và đăng nó lên YouTube:

- **Gói** (video-assembly ghi): bản master (đúng byte video QC đã đo), bản theo nền tảng, thumbnail, phụ đề SRT, `video-description.md`, `credits.md` (kèm giấy phép audio), lưu trữ (`edit-project/`, `audio/`, `assets/`, `script-final.md`, `final-qc-report.md`), `checksums.sha256`, file zip.
- **Hồ sơ** (visual-service giữ): `delivery-manifest.json` liệt kê mọi file kèm SHA-256, metadata đã duyệt, credits, final-qc đã dùng, `Release status`; xuất thêm `delivery-manifest.md` đúng khuôn mẫu Creator.
- **Đăng** (publisher, OAuth YouTube hiện có): đọc **bản chốt** manifest qua visual-service, kiểm SHA-256 rồi mới tải lên.
- **Chặn**: mọi việc của bước 21 đóng khi `FinalQCGate` (CR-145) đóng; chặn ở server, không chỉ ở giao diện.
- **Không AI** ở bước này (§5). **Chưa làm**: sổ quyền asset hình (luôn báo `DL-RIGHTS-NOT-COVERED`), bản cắt dọc/nền tảng khác YouTube (§6.3).

Luồng màn hình chốt (sửa thứ tự mockup, §11): 1 Input → 2 Metadata và credits → 3 Phụ đề, thumbnail, nền tảng → 4 Gói bàn giao (nút "Xuất gói" dưới) → 5 Máy kiểm → 6 Chốt → 7 Đăng YouTube.

## 2. Phụ thuộc và chồng lấn

- **CR-145 (bước 20): chưa code.** Dùng `FinalQCGate` (cùng DB, domain visual-service) cho cổng vào, `can_run`, route đăng và route `release`; đọc bản chốt `final_qc_versions` (`video_path`, `decision`, `issues` `accepted`, `platform_spec`, `measurements`, `source_versions`); dựng `final-qc-report.md` bằng **cùng hàm** của 145-T6 (không viết lần hai). Mã `409 final_qc_not_passed` đã đặt sẵn trong `final-qc-v1.md`. **CR-146 code sau CR-145.**
- **CR-144 (bước 19): chưa code.** Đọc bản chốt sound-mix mà final-qc ghim: `audio_tracks[].license` (ảnh chụp lúc chốt) cho credits, `final_mix_path`, `mix.stems`, `mix.mix_project_path`, `source.file_path` của file kho cho `archive/audio/`. Câu hỏi Q6 của CR-144 ("bước 21 có kiểm lại hạn giấy phép lúc đăng không") được trả lời ở đây: **có**, lúc xuất, lúc chốt và lúc đăng (`DL-LICENSE`, `license_expired`).
- **CR-143 (bước 18):** đọc `narration` (`voice_id`, `lines[]` có `start_seconds`, `duration_seconds`), `edit_project_path`, `timeline.clips[]` (shot cho thumbnail và `archive/edit-project/shots/`). Nguồn lời dẫn N1 của CR-143 là "đề xuất, chưa chốt" ở contract README; nếu N1 đổi, phụ đề bước 21 đổi theo (§4).
- **CR-141, CR-140:** `source_versions.asset_production` của animation-production → `asset-production/v{p}/` cho `archive/assets/`.
- **Luồng publish cũ** (orchestrator `POST /v1/sagas/publish` → `StartPublishSagaUseCase` → `publish_video`; cổng QC cũ `QC_ENFORCE`/`acknowledge_qc`; `ThumbnailUpload`, `YoutubeChannels`, `PublishForm`, `QCReportPanel` ở web-gui): **giữ nguyên**, không dùng cho bước 21. Bước 21 có lệnh riêng `publish_delivery` (§8). Publisher dùng lại `PublishVideoUseCase` và OAuth; chỉ thêm handler.
- **orchestrator, video-assembly:** thêm hai cặp lệnh/sự kiện ngoài saga (`export_package` → video-assembly; `publish_delivery` → publisher) cùng file với CR-141/143/144/145: orchestrator `internal/adapters/amqp/consumer.go`, `adapters/http/router.go`, `adapters/visual/client.go`, `cmd/orchestrator/main.go`; video-assembly `adapters/messaging/consumer.py`, `main.py`, `adapters/storage/artifact_paths.py` (purge). Chỉ thêm nhánh; merge theo thứ tự CR.
- **api-gateway:** route proxy `/v1/projects/{id}/delivery…`, xuất file `documents/delivery-manifest.*`, phát file gói (đọc `/shared`); dùng lại `POST/GET /v1/projects/{id}/thumbnail` có sẵn.
- **web-gui:** `utils/flow.ts`, `context/ProjectFlowContext.tsx`, `App.tsx` cũng được CR-141..145 sửa. Cờ `finalQcPassed` và `screen: "delivery"` do **145-T8** thêm; 146-T7 chỉ thêm trang và route. Chưa có thì 146-T7 dừng và báo.
- **File dùng chung khi code:** `router.go`, `main.go`, `db.go` của visual-service, `api-gateway/src/server.js`, `docs/contracts/README.md`, `aidlc-docs/decisions/README.md`, `docs/contracts/shared-artifacts.md`.
- **Số ADR:** ADR-0068 (đã kiểm: số lớn nhất trong `aidlc-docs/decisions/` là 0067; không worktree nào khác có 0068).

## 3. Mẫu của Creator và danh mục gói

`docs/document/animation_pipeline_realistic_io_example.md` mục 22 "Export & delivery":

| Dòng mẫu | Schema | File thật (trong `delivery/v{n}/e{e}/`) | Mã mục (danh mục chốt) |
|---|---|---|---|
| `Final master: - final-video.mp4` | `final_master` | `final-video.mp4` (hard link/chép byte-giống video QC) | DL-001 |
| — (plan: "bản theo nền tảng") | `platform_outputs[]` **mở rộng** | `youtube` trỏ cùng file master | DL-002 |
| `Captions: - subtitles/vi-VN.srt` | `captions[]` | `subtitles/vi-VN.srt` | DL-003 |
| `Publishing: - thumbnail.png` | `publishing.thumbnail` | `publishing/thumbnail.png` (`.jpg` khi png quá giới hạn) | DL-004 |
| `- video-description.md` | `publishing.video_description` | `publishing/video-description.md` | DL-005 |
| `- credits.md` | `publishing.credits` | `publishing/credits.md` | DL-006 |
| `Archive: - edit-project/` | `archive.edit_project` | `archive/edit-project/` (`timeline.json`, `shots/`) | DL-007 |
| `- audio/` | `archive.audio` | `archive/audio/` | DL-007 |
| `- assets/` | `archive.assets` | `archive/assets/` | DL-007 |
| `- script-final.md` | `archive.script_final` | `archive/script-final.md` | DL-007 |
| `- final-qc-report.md` | `archive.final_qc_report` | `archive/final-qc-report.md` | DL-007 |
| — (plan: "checksum SHA-256") | `files[]`, `package.checksums_*` **mở rộng** | `checksums.sha256` | DL-008 |
| — (mockup DL-008, plan: "gói archive") | `package.zip_*` **mở rộng** | `{project_id}-delivery-v{n}.zip` | DL-009 |
| `Release status: Approved after final QC.` | `release_status` | (trong manifest) | — |

Mã `DL-001`…`DL-009` là mã dòng của bảng "Gói bàn giao" trên màn hình (không nằm trong JSON; JSON đi theo khối của mẫu). So với mockup: bỏ DL-003 "YouTube Shorts" (§6.3), thay DL-006 `metadata.json` bằng hai file mẫu `video-description.md` + `credits.md`, thêm dòng Archive (mockup không có), nên số dòng dịch (§11).

Mở rộng ghi rõ trong contract: `platform_outputs`, `metadata`, `credits`, `package`, `files`, `version`, `locked_at`, `source_versions`; trường file `sha256`, `size_bytes`, `source`, thông số master; trường `release_status` ngoài `status`/`text`; `checksums.sha256`, file zip, `archive/audio/licenses.json`, `archive/edit-project/shots/`.

## 4. Input, phiên bản, phát hiện đổi

| # | Input | Bước | Chủ | Đọc thế nào | Dùng để |
|---|---|---|---|---|---|
| 1 | `final-qc.json` | 20 | visual-service | cùng DB, bản chốt mới nhất (qua `FinalQCGate`) | video QC, gate, ghi chú, `final-qc-report.md`, platform-spec đã chụp |
| 2 | `sound-mix.json` | 19 | visual-service | cùng DB, đúng bản final-qc ghim | giấy phép, file audio lưu trữ |
| 3 | `edit-manifest.json` | 18 | visual-service | cùng DB, đúng bản sound-mix ghim | mốc câu, `voice_id`, edit-project, shot |
| 4 | `animation-production.json` → `asset-production.json` | 16 → 15 | visual-service | cùng DB, theo chuỗi | `archive/assets/` |
| 5 | kịch bản chốt | 2–7 | authoring | `GET /internal/v1/authoring/{id}/script-versions/latest`, dùng khi = bản chuỗi ghim | chữ phụ đề, metadata mặc định, `script-final.md` |
| 6 | cài đặt dự án | — | orchestrator | `GET /internal/v1/projects/{id}` (`ContentLanguage`, `RenderQuality`, `VideoFormatID`, `VideoFormatVersion`, `VideoOutputMode`) + `GET /internal/v1/formats/{id}` | ngôn ngữ phụ đề; so platform-spec với bản QC |

**`input_refs`**: `{"final_qc":1, "sound_mix":1, "edit_manifest":1, "shot_review":1, "animation_production":1, "asset_production":1, "motion_spec":2, "script":4, "platform_spec":"<băm>", "content_language":"vi"}`. Chỉ `final_qc` là chọn.

Mockup có ô `approved-final-video.mp4` và `metadata v1`: video nằm trong bản chốt final-qc (một bản chốt, không lệch); metadata là phần của chính tài liệu này, không phải input. Ô `platform-spec` "YouTube 1080p, Shorts 9:16" → "YouTube · {RenderQuality} · {định dạng}".

Phát hiện đổi (không xoá gì):

- **final-qc chốt bản mới** → `DL-INPUT-STALE`, nút "Dùng v{m}"; refresh giữ metadata (phải duyệt lại), credits thêm, sửa phụ đề theo `line_id`, chọn thumbnail; gói cũ thành `DL-EXPORT-STALE`. Bản chốt manifest cũ vẫn là hồ sơ nhưng **không đăng được** (`delivery_stale`).
- **Mở khoá QC** (bản nháp final-qc) → `FinalQCGate` `reopened` → bước 21 khoá: route ghi/đăng `409 final_qc_not_passed`; gói, bản chốt và lịch sử đăng giữ nguyên. Đây là hành vi CR-145 đã chốt (Q4 của CR-145).
- **Chuỗi 13–19 đổi sau QC** → `FinalQCGate` `stale_sound_mix`/`stale_chain` → như trên.
- **Cài đặt dự án đổi sau QC** (chất lượng render, định dạng) → `DL-SPEC-STALE`: `FinalQCGate` không so platform-spec (CR-145 chỉ so ở bản nháp QC), nên bước 21 tự so; master không còn đúng thông số mà QC đã kiểm.
- **Kịch bản chốt bản mới** → `DL-CHAIN` (thường đã thành `stale_chain`; giữ luật vì chữ phụ đề đọc từ kịch bản).
- **Giấy phép hết hạn theo ngày** → `DL-LICENSE` kiểm mỗi lần đọc, lúc chốt, lúc đăng (giấy phép không nằm trong file, chỉ là ngày).

## 5. Phụ đề, metadata, credits, thumbnail: nguồn và vì sao không có AI

Đã kiểm code thật:

- **Phụ đề cũ**: orchestrator `subtitleCues()` (`handle_step_event.go`) dựng một cue mỗi cảnh từ `NarrationText` + offset; video-assembly `adapters/assembly/srt_file.py` ghi SRT (`HH:MM:SS,mmm`). Không chia câu dài.
- **Thumbnail cũ**: video-assembly `ffmpeg_assembler.py::_write_thumbnail_candidate` lấy khung ở `0,25 × thời lượng`, `scale…force_original_aspect_ratio=increase,crop=1280:720`, jpg `-q:v 3`, ghi `/shared/{id}/thumbnail/auto.jpg`; api-gateway `thumbnailUploadHandler.js` nhận ảnh Creator (jpeg/png, 2 MB) vào `/shared/{id}/thumbnail/thumbnail.(jpg|png)`, ảnh Creator thắng `auto.jpg`.
- **Metadata cũ**: `PublishForm.tsx` (tiêu đề ≤ 100 ký tự) có nút "Gợi ý AI" gọi `POST /v1/projects/{id}/suggest-metadata` → authoring → llm-service `/v1/suggest-metadata` với `script_content` của luồng cũ.

Chốt:

- **Phụ đề** = câu lời dẫn của edit-manifest ghim (mốc đặt trên timeline cuối) + chữ câu cùng `line_id` của kịch bản ghim. Không cần voice-lines riêng: edit-manifest đã chứa đúng mốc câu trong video cuối; sound-mix không dời hình hay lời (chỉ thêm nhạc, chuẩn hoá loudness). Chia câu dài theo luật tất định (contract §Phụ đề). Creator sửa chữ được (không sửa giờ), cảnh báo `DL-SRT-EDITED`.
- **Metadata** mặc định từ kịch bản chốt (`story.question` làm tiêu đề, `question` + `payoff` làm mô tả); Creator sửa và bấm "Duyệt metadata" (plan: "metadata đã duyệt").
- **Credits** dựng máy từ ảnh chụp giấy phép trong bản chốt sound-mix (không đọc kho: kho có thể đã sửa sau chốt) + dòng giọng đọc từ `narration.voice_id`; Creator chỉ thêm dòng. `append_credits` (mặc định bật) chép credits vào cuối mô tả, vì điều kiện giấy phép thường là "ghi công trong mô tả" (ví dụ `conditions` của sound-mix).
- **Thumbnail** = khung của chính **master** (mặc định 25 % như `auto.jpg`, Creator chọn shot/giây) hoặc ảnh tải lên bằng route có sẵn. Không dùng `auto.jpg` cũ: nó lấy từ `video/final.mp4` của luồng cũ, không phải video đã qua QC bước 20.
- **Không prompt AI ở CR-146.** Mọi phần đều dựng được tất định từ tài liệu đã chốt; route `suggest-metadata` cũ đọc `script_content` của luồng cũ (không phải kịch bản chốt) và không theo mẫu chạy AI một nút có xem trước (CR-119), nên dùng lại nó là sai input lẫn sai mẫu. Gợi ý tiêu đề/mô tả/tag bằng AI theo đúng mẫu là việc riêng (Q3).

## 6. Gói: thư mục, master, nền tảng, zip, kích thước

### 6.1 Thư mục và tính nguyên tử

Mỗi lượt xuất ghi thư mục mới `delivery/v{n}/e{e}/` (không ghi đè): video-assembly ghi vào `.e{e}.tmp/` rồi đổi tên cả thư mục, như picture lock và sound-mix. Lượt cũ giữ nguyên (bản chốt manifest trỏ tới đúng lượt của nó). Không có "Xuất lại một mục" (mockup có): mọi file chữ rẻ, master và file lớn là hard link, nên xuất cả gói không đắt hơn đáng kể mà giữ một `checksums.sha256` và một zip nhất quán.

### 6.2 Master

Master = **cùng byte** video QC (`video_path` của final-qc = `video-with-final-audio.mp4` của sound-mix), đặt tên `final-video.mp4` theo mẫu. Không mã lại: QC bước 20 đo đúng file này; file mã lại là file QC chưa đo. `DL-MASTER-IDENTICAL` so SHA-256 hai file trong cùng lượt.

Hard link (`os.link`) thay chép: cùng volume `shared_artifacts` nên không tốn thêm đĩa cho master, shot, wav; lỗi (`EXDEV`/`EPERM`) thì chép. Hệ quả: xoá `sound/` sau này không làm mất master trong gói.

### 6.3 Bản theo nền tảng

Đã kiểm: publisher chỉ đăng YouTube; `video_formats` chỉ có `name/min/max_seconds/beats`; độ phân giải/fps từ `RenderQuality`; platform-spec bước 20 cố định `platform: "youtube"`. Vì vậy v1 có **một** mục `youtube` với `transform: none` trỏ cùng file master. Không làm "YouTube Shorts 9:16 cắt dọc" của mockup:

- bước 16 chỉ dựng `long` 16:9; cắt dọc một video 16:9 làm mất chữ và đối tượng ngoài khung an toàn mà không bước nào kiểm (QC bước 20 đo bản 16:9);
- Shorts là video ≤ 60 s (giới hạn chính xác chưa xác minh trong task này) trong khi định dạng của hệ thống là 3–9 phút;
- luồng cũ đã có "bản short" là **dự án riêng** (`MakeShortButton`: "kịch bản riêng, không cắt từ video này").

Contract để chỗ cho `transform` khác `none` (mã lại theo nền tảng) nhưng mỗi mục mới cần luật đo riêng → Q2.

### 6.4 Zip và kích thước

- Zip `ZIP_STORED` (mp4/wav nén deflate gần như không giảm, chỉ tốn CPU), ZIP64; gồm cả cây; Creator tắt được (`zip: false`) khi chỉ cần thư mục trên máy.
- Kích thước (ước lượng, **chưa đo**): ví dụ bước 20 có video 240 s ≈ 61 MB (2 Mb/s); video 9 phút 1080p60 ước 150–800 MB tuỳ bitrate (bitrate thật của đường dựng bước 18 chưa đo); wav 48 kHz 24 bit stereo ≈ 17 MB/phút mỗi file × 3 (final-mix, voiceover, bed) ≈ 460 MB cho 9 phút; shot render ≈ cỡ master. Thư mục (hard link) gần như không tốn thêm; zip nhân đôi phần đó (≈ 1–2 GB cho video 9 phút).
- Kiểm đĩa trước khi ghi: còn trống ≥ `DELIVERY_MIN_FREE_FACTOR` (đề xuất 1,2) × (nguồn × 2 khi zip); không đủ → lỗi rõ, không ghi dở.
- Không có giới hạn cứng kích thước zip ở v1 (không có lý do đo được); `DELIVERY_EXPORT_TIMEOUT` đề xuất 30 phút (chưa đo; băm hai lần + zip vài GB).

### 6.5 Checksum

SHA-256 tính bởi video-assembly trên file đã ghi, đọc lại lần hai (`verified`) trước khi đổi tên thư mục. `checksums.sha256` theo định dạng `sha256sum` để người nhận gói kiểm bằng công cụ chuẩn. Manifest giữ `files[]` (đường dẫn, băm, kích thước) và băm của `checksums.sha256` và zip. Publisher băm lại file trước khi đăng (§8). visual-service không mount `/shared` nên không băm; nó kiểm tính đầy đủ và nhất quán của kết quả (`DL-EXPORT-MISSING`, `DL-CHECKSUM`).

### 6.6 `script-final.md`

visual-service dựng từ kịch bản ghim (tất định): `# Script final v{n}`, khối brief (khán giả, thời lượng, giọng điệu, mục tiêu, cần tránh), câu hỏi trung tâm và câu trả lời cốt lõi (`story`), rồi từng beat theo `order` (`## {key} · {title}`) và mỗi câu `- [{id}] {text}` (kèm mã dữ kiện `(F03)` khi có), cuối cùng danh sách dữ kiện (`ID`, `claim_vi`). Tên file theo mẫu; nội dung theo dữ liệu thật của kịch bản chốt (không có trường nguồn nào không có trong `facts`).

## 7. Luồng xuất (visual-service → orchestrator → video-assembly)

```text
web-gui ─ POST /v1/projects/{id}/delivery/export ─▶ visual-service
visual-service: máy kiểm (mã chặn xuất), dựng plan + nội dung file chữ, ghi delivery_exports(pending)
visual-service ─ POST /internal/v1/projects/{id}/delivery-export {export_no, plan} ─▶ orchestrator
orchestrator ─ export_package (commands.direct / video_assembly) ─▶ video-assembly
video-assembly: kiểm plan, link/chép, ffmpeg thumbnail, ghi chữ, băm ×2, zip, đổi tên thư mục
video-assembly ─ package_exported | package_export_failed (outbox) ─▶ orchestrator
orchestrator ─ POST /internal/v1/visual/{id}/delivery/exports/{e}/result ─▶ visual-service
```

- **visual-service dựng nội dung chữ** (SRT, mô tả, credits, `licenses.json`, `script-final.md`, `final-qc-report.md`) vì nó có dữ liệu và luật; video-assembly chỉ ghi nguyên văn. Một nơi dựng chữ → `export_hash` tính trên đúng nội dung sẽ ghi.
- **Topology đã kiểm** (`infra/rabbitmq/definitions.json`): `commands.direct` có binding `video_assembly` → `video_assembly.commands` và `publisher` → `publisher.commands`; `events.direct` `orchestrator` → `orchestrator.events`; DLQ cho cả bốn hàng lệnh và hàng sự kiện (`x-message-ttl` 24 h). **Không đổi.**
- **Huỷ saga nuốt lệnh** (đã kiểm `consumer.py` của video-assembly: `REGISTRY.is_cancelled(project_id, command_ts)` → `ack` và "run nothing and report nothing"): `export_package` phải nằm trong danh sách lệnh ngoài saga của CR-141/143/144/145; bị bỏ thì phát `package_export_failed`. Publisher không có registry huỷ (đã kiểm), nên `publish_delivery` không có rủi ro này.
- Một lượt xuất mỗi bản nháp một lúc (`409 export_running`); "Huỷ xuất" chỉ đánh `cancelled` (ffmpeg không dừng, giống các bước trước).

Nơi cần sửa: video-assembly (146-T4) `adapters/messaging/delivery_export.py` (handler inbox/outbox như `AssembleAnimaticCommandHandler`), `adapters/assembly/delivery_package.py` (link/chép, thumbnail ffmpeg, băm, zip), đăng ký trong dispatcher, `purge_project_artifacts` xoá `delivery/`, `artifact_paths.py`; orchestrator (146-T5) `application/delivery.go` (`Dispatch`, `HandleEvent`, `FailUndelivered` cho cả hai lệnh), route, nhánh consumer + DLQ, client visual.

## 8. Đăng (publisher đọc bản chốt)

### 8.1 Thứ tự: chốt TRƯỚC, đăng SAU

Mockup đặt "Đăng YouTube" (khối 6) trước "Chốt" (khối 7); mockup v2 chỉ có một khối "Bàn giao". Chốt: **chốt manifest trước, đăng sau**, đăng chỉ từ bản chốt. Lý do:

1. Đăng YouTube công khai và **không rút lại được** từ app; thứ đã đăng phải có hồ sơ bất biến (file nào, SHA-256 nào, QC nào, metadata nào). Đăng từ bản nháp thì bản nháp có thể đổi sau khi đăng và hồ sơ không còn nói đúng thứ đã lên kênh.
2. Publisher cần một nguồn cố định để zero-trust: băm file so với manifest chốt. Bản nháp không có băm ổn định.
3. Mẫu Creator: "Release status: Approved after final QC" là trạng thái của gói được duyệt; phát hành là việc sau duyệt.
4. Không mất gì: mở khoá (`unlock`) luôn được khi không có lượt đăng đang chạy; bước 21 là bước cuối nên không bước nào phải làm lại.

Đăng lại cùng bản chốt (sau lỗi) là lượt đăng mới; đã có lượt `published` thì phải `confirm_republish` vì sẽ tạo video thứ hai (`DL-PUBLISHED`).

### 8.2 Ai đọc manifest

Plan (146-T6) đặt "publisher đọc bản chốt delivery-manifest qua visual-service". Đã kiểm: hôm nay publisher **không** đọc gì, nó nhận đủ đường dẫn và chữ trong payload `publish_video` do orchestrator dựng từ `domain.Project` (`VideoPath`, `CaptionPath`, `YoutubeTitle`…, `start_publish_saga.go`), và chỉ chạy khi `projects.status = ready_to_publish` (đặt bởi saga `assemble_video` cũ). Dự án 21 bước không đi qua saga đó.

Chốt (ADR-0068 P1): lệnh mới `publish_delivery` chỉ mang `{publish_no, manifest_version, output_id, channel_id, visibility, publish_at}`; publisher gọi `GET /internal/v1/visual/{id}/delivery-manifest/release` để lấy đường dẫn, băm, chữ, và visual-service kiểm lại cổng **lúc đăng** (QC mở lại, giấy phép hết hạn giữa lúc bấm và lúc lệnh tới). Publisher băm file, so, rồi gọi `PublishVideoUseCase.publish` hiện có. Vì sao không để orchestrator đọc manifest và nhét vào payload như cũ: payload mang đường dẫn tự do là đúng lỗ hổng plan muốn bịt ("dùng đúng file của bản chốt"); kiểm ở chính bên đăng ngay trước khi tải lên là chỗ chặn cuối cùng.

Việc ở publisher (146-T6): consumer chọn handler theo `event_type` (`publish_video`/thiếu → handler cũ; `publish_delivery` → handler mới); client HTTP tới visual-service (biến `VISUAL_SERVICE_URL`; publisher hiện **không có** thư viện HTTP client trong `requirements.txt` → dùng `urllib` thư viện chuẩn hoặc thêm `httpx`, chọn khi code); băm SHA-256 theo khối (file vài trăm MB); outbox `delivery_published`/`delivery_publish_failed` kèm `publish_no`. OAuth, kênh, `caption_status`, `MissingCredentialError` giữ nguyên.

### 8.3 Orchestrator

`POST /internal/v1/projects/{id}/delivery-publish` → gửi `publish_delivery` ngoài saga (không đổi `projects.status`: `FlowStateFor` ánh xạ `publishing`/`published` vào bước chạy cũ, đổi status sẽ làm thanh bước 21 bước nhảy sai). Sự kiện tên riêng (`delivery_published`…) như mọi lệnh ngoài saga (`animatic_assembled`…), không dùng lại `video_published` (gắn với saga và đổi status). Đề xuất ghi `YoutubeVideoURL`, `CaptionStatus` lên dự án để danh sách video hiện link (Q6).

## 9. Màn hình: gắn ResultPage và PublishPage

Đã kiểm `App.tsx`: `/projects/:id/result` và `/projects/:id/publish` hiện là `CurrentStepRedirect`; `ResultPage.tsx`, `PublishPage.tsx` **không được route** (chỉ còn file, không ai import ngoài chính chúng). Bước 21 trên `flow.ts` (`n: 21`, `output: "delivery-manifest.json"`) đang mở trang "coming".

Chốt: **một trang** `/projects/:id/delivery` (`DeliveryStepPage`), không giữ hai route riêng. Lý do: rule 1 của `docs/ux-ui-design-rules.md` (input trên, hành động dưới, một màn mỗi bước), mockup đã gộp "Kết quả + Publish cũ" vào bước 21, và hai trang cũ đọc `domain.Project` của luồng cũ (`video_path`, `status`) không có ở dự án 21 bước. Dùng lại component, không dùng lại trang:

| Phần cũ | Ở bước 21 |
|---|---|
| `VideoPlayer` (xem video) | xem master và các file mp4 trong gói |
| `YoutubeChannels` (kết nối/chọn kênh, OAuth) | khối 7 Đăng, nguyên vẹn |
| `ThumbnailUpload` (route upload có sẵn) | khối 3, nguồn `upload`; sau upload gọi `PUT /delivery/thumbnail` |
| `PublishForm` (tiêu đề/mô tả/tag + AI) | **không dùng**: metadata là phần của manifest (khối 2), không có AI ở v1 |
| `QCReportPanel` (QC cũ của orchestrator) | **không dùng**: thay bằng "Xem báo cáo" `final-qc-report.md` của bước 20 |
| trạng thái "Đang tải lên", "Đăng thất bại / Thử đăng lại", "Đã đăng + cảnh báo phụ đề" | khối 7, đọc `publications[]` (không đọc `project.status`) |
| "Dựng lại chất lượng khác" (`startRenderSaga` cũ) | **bỏ**: ở luồng 21 bước, đổi chất lượng = đổi cài đặt + render lại từ bước 16 (`DL-SPEC-STALE` chỉ đường) |
| "Làm bản short" (`MakeShortButton`, dự án đồng hành luồng cũ) | **bỏ ở v1** (Q2) |
| `ProjectInputPanel` | **bỏ** (input của luồng cũ) |
| "Xoá video" (`DeleteProgressCard`) | giữ ở "Thao tác khác" cuối trang |

`/result`, `/publish` giữ `CurrentStepRedirect` (đưa tới bước dự án đang đứng, là bước 21 khi tới đó). Xoá hẳn `ResultPage.tsx`/`PublishPage.tsx` và các component chỉ chúng dùng là dọn dẹp riêng (Q7), không làm lẫn trong 146-T7.

## 10. Schema, lưu trữ, API, test

Theo contract. Tóm tắt:

```text
delivery-manifest.json
├─ schema_version "1.0", project_id, document_id "delivery-manifest-v{n}", status in_progress|locked
├─ final_master {path ".../final-video.mp4", sha256, size_bytes, source, *thông số}   ← Final master
├─ captions [{path ".../subtitles/vi-VN.srt", language, format, cue_count, sha256, …}] ← Captions
├─ publishing {thumbnail, video_description, credits}                                   ← Publishing
├─ archive {edit_project/, audio/, assets/, script_final, final_qc_report}             ← Archive
├─ release_status {status, text "Approved after final QC.", *final_qc_version, …}     ← Release status
└─ *platform_outputs, *metadata, *credits, *package, *files, *version, *locked_at, *source_versions
```

- Bảng: `delivery_manifest_versions` (ADR-0060), `delivery_exports`, `delivery_publishes`. Không event, không outbox của tài liệu.
- Route công khai/nội bộ, mã lỗi: contract.

### Test case (mô tả; dữ liệu giả, không gọi service thật, không gọi YouTube)

Domain visual-service:

| Mã | Đạt | Không đạt |
|---|---|---|
| `DL-GATE` | final-qc chốt `pass` | chưa chốt → `409 final_qc_not_passed` `not_locked` ở mọi route ghi; QC mở khoá → `reopened`; sound-mix chốt v2 sau QC → `stale_sound_mix`; `GET /` vẫn `200` với `can_run: false` |
| `DL-INPUT-STALE` | ghim final-qc v1 = mới nhất | QC chốt v2 → lỗi có "v2"; refresh giữ `title`, `approval` về `null`, giữ sửa phụ đề của câu còn tồn tại, bỏ câu đã mất |
| `DL-SPEC-STALE` | `RenderQuality` như lúc QC | đổi `1080p60` → `4k60` sau QC → lỗi "1080p60 → 4k60"; `POST /publish` → `409 delivery_stale` |
| `DL-LICENSE` | `expires_on` rỗng / sau hôm nay | hết hạn 2026-12-01 kiểm 2026-12-06 → lỗi; hết hạn đúng ngày giữa chốt và đăng → `409 license_expired` ở `/publish` và `release` |
| `DL-META-*` | tiêu đề 60 ký tự, mô tả 1.200, 5 tag | tiêu đề rỗng; 101 ký tự; chứa `<`; mô tả + credits 5.001; tag có dấu phẩy; chưa duyệt → `pending`; sửa mô tả sau duyệt → `pending` lại |
| `DL-CREDITS-DESC` | `append_credits: true` | `append_credits: false` và mô tả thiếu "Music: Theme — Artlist" → lỗi nêu `AUD-MUS-001` |
| credits | dòng máy theo `track_id`, dòng giọng `vi-VN-HoaiMyNeural`, dòng thêm | Creator gửi sửa dòng máy → `400` |
| `DL-SRT-*` | 24 câu → 24 cue đúng mốc; câu 120 ký tự → 2 cue chia ở ranh giới từ, thời gian theo tỷ lệ | lời dẫn rỗng; `line_id` không có chữ; b2.3 kết thúc 10,4 s, b2.4 bắt đầu 10,1 s → `DL-SRT-OVERLAP` `fix_step` 18; cue vượt thời lượng; 25 ký tự/giây → cảnh báo |
| SRT định dạng | `00:00:00,500 --> 00:00:03,700`, đánh số từ 1, UTF-8 | 59,9995 s làm tròn đúng sang giây sau (như `srt_file.py`) |
| `DL-THUMB` | `at_seconds` 60 trong 240 | 240 → `400`; `upload` với `path` `/shared/khac/...` → `400` |
| `DL-NO-EXPORT`, `DL-EXPORT-FAILED` | lượt `ready` | chưa xuất → `pending`; lượt mới nhất `failed` → thông điệp chứa đúng lỗi |
| `DL-EXPORT-STALE` | `export_hash` bằng | sửa tiêu đề sau xuất → "metadata"; đổi khung thumbnail → "thumbnail"; QC v2 → "final-qc" |
| `DL-EXPORT-MISSING`, `DL-CHECKSUM`, `DL-MASTER-IDENTICAL` | đủ file, `verified: true`, băm master = `source_sha256` | thiếu `archive/script-final.md`; băm 63 ký tự; `verified: false`; băm master khác |
| `DL-THUMB-SIZE` | 1280×720, 600 KB | 1280×719; 2,1 MB |
| khoá | đủ điều kiện → bản chốt có `release_status.text` "Approved after final QC." | `pass_with_notes` → "…with notes: QC-ISSUE-002."; còn lỗi → `409 checks_failed`; chốt lại không đổi → `nothing_changed` |
| đăng | bản chốt mới nhất, cổng mở | chưa chốt → `delivery_not_locked`; đang có bản nháp sau unlock → `delivery_not_locked`; đã `published` không `confirm_republish` → `409 republish_not_confirmed`; đang có lượt `pending` → `publish_running`; `unlock` khi đăng đang chạy → `409 publish_running` |
| kết quả | `ready` ghi đúng đường dẫn tương đối | lượt đã `cancelled` → `409 export_finished`; kết quả đăng `published` về sau khi `cancelled` → vẫn ghi `published` |
| xuất file | `delivery-manifest.md` khớp từng dòng mẫu (`# Delivery Manifest`, `Final master:`, `- final-video.mp4`, …, `Release status: Approved after final QC.`) | — |

video-assembly (ffmpeg thật nhỏ + giả cho chuỗi): video 2 s 1280×720 → gói có `final-video.mp4` cùng băm nguồn (hard link: cùng inode), thumbnail 1280×720 png, file chữ đúng nguyên văn, `checksums.sha256` qua được `sha256sum -c`, zip mở được và có đúng tập file; `output.dir` đã tồn tại → `package_export_failed`; `from` ngoài `/shared/{id}/` (trừ kho audio) → lỗi; `to` chứa `..` → lỗi; thiếu đĩa (giả `statvfs`) → lỗi, không để thư mục tạm; ảnh upload 4000×3000 → crop 1280×720; png giả lớn hơn giới hạn → jpg; bị bỏ do huỷ saga → vẫn có `package_export_failed`; purge xoá `delivery/`.

orchestrator: hai lệnh đúng envelope và routing key; sự kiện gọi đúng route `result`; dead-letter → `result` `failed`; `delivery_published` không đổi `projects.status`; `video_published` cũ vẫn đi nhánh saga.

publisher (YouTube giả): `publish_video` cũ không đổi hành vi; `publish_delivery` → gọi `release` giả → băm khớp → `publish` với đúng title/description/tags/caption/thumbnail; `release` `409 final_qc_not_passed` → `delivery_publish_failed` kèm thông điệp, YouTube giả không được gọi; băm lệch → không gọi YouTube; kênh không kết nối → `MissingCredentialError` như cũ.

## 11. Đối chiếu mockup (T1) và chỗ phải sửa khi code UI

| Mockup | Contract | Sửa |
|---|---|---|
| Khối 6 Đăng trước khối 7 Chốt | Chốt trước, đăng sau, đăng chỉ từ bản chốt (§8.1) | đổi thứ tự: 6 Chốt, 7 Đăng; nút đăng tắt tới khi có bản chốt ("Chốt bàn giao trước khi đăng") |
| DL-003 YouTube Shorts 1080×1920 cắt dọc | không có ở v1 (§6.3) | bỏ dòng, bỏ ô chọn |
| DL-002 YouTube 1080p mã lại | `youtube` = cùng file master | ghi "cùng file bản master" |
| Master "1920×1080 30 fps 26 s" | theo `platform_spec` (mặc định 1080p60) và thời lượng thật | số từ dữ liệu |
| DL-006 `metadata.json` | `publishing/video-description.md`, `publishing/credits.md` (mẫu) | hai dòng |
| Không có dòng Archive | DL-007 `archive/` (edit-project, audio, assets, script-final.md, final-qc-report.md) | thêm dòng, mở xem danh sách file |
| DL-007 Checksum, DL-008 zip | DL-008, DL-009 | đổi mã |
| "Xuất lại" từng mục; "Phạm vi: chỉ mục chưa xuất" | chỉ xuất cả gói (§6.1) | bỏ nút từng dòng và ô phạm vi |
| "Đang xuất · 3/8 xong · 60 %" | không có tiến độ từng mục (một sự kiện khi xong) | chỉ "Đang xuất", nút "Huỷ xuất" |
| Credits có "Dựng bằng ConceptFlow · black-hole-001" | dòng máy chỉ từ giấy phép + giọng đọc | Creator tự thêm nếu muốn |
| Credits "giấy phép đến 2027-06" | ngày đủ `dd/mm/yyyy` | sửa định dạng |
| "Thêm dòng ghi công" sửa `credits.txt` | dòng ghi công là máy, luôn có; lỗi thật là mô tả thiếu ghi công (`DL-CREDITS-DESC`) | đổi nút thành "Bật thêm credits vào mô tả" |
| Ô input `approved-final-video.mp4`, `metadata v1` | gộp vào final-qc; metadata không phải input | bỏ hai ô |
| Mã kiểm `DL-EXPORT`, `DL-SRT`, `DL-CREDITS`, `DL-META`, `DL-CHECKSUM`, `DL-GATE` | `DL-EXPORT-FAILED`, `DL-SRT-OVERLAP`…, `DL-CREDITS-DESC`, `DL-META-*`, `DL-CHECKSUM`, `DL-GATE` + 20 mã khác | danh sách theo contract |
| `DL-META` cảnh báo "4.812/5.000" | `DL-META-DESC-LONG` cảnh báo > 90 %, `DL-META-DESC` lỗi > giới hạn | như contract |
| Khối Publish "Báo cáo QC cuối … QC-001..QC-005" | mã mục bước 20 là `C-01`…`T-04`; mở `final-qc-report.md` | sửa chữ |
| Khối Publish: "Dùng bản YouTube 1080p, thumbnail, phụ đề và mô tả trong gói đã xuất" | đúng, từ **bản chốt** | thêm "Bản bàn giao v{n}" |
| Chưa vẽ "đã đăng", "đăng thất bại / Thử đăng lại" | `publications[]`, `DL-PUBLISHED`, `confirm_republish` | vẽ khi code theo màn cũ |
| "Thao tác khác": dựng lại chất lượng khác, làm short | bỏ (§9) | chỉ giữ xem video và xoá dự án |
| Unlock: "không bước nào khác phải làm lại" | đúng; thêm "lượt đã đăng giữ trong lịch sử" | thêm câu |
| — | `DL-SPEC-STALE`, `DL-LICENSE(-SOON)`, `DL-SRT-EDITED`, `DL-SRT-CPS`, `DL-MASTER-IDENTICAL`, `DL-RIGHTS-NOT-COVERED`, `DL-RELEASE-NOTES`, `DL-PUBLISHED` | thêm vào danh sách kiểm |

## 12. Rủi ro

- **Đĩa**: zip nhân đôi gói (≈ 1–2 GB cho video 9 phút, chưa đo); nhiều lượt xuất cộng dồn vì lượt cũ giữ lại. Chưa có route dọn lượt xuất cũ không được chốt nào trỏ tới (đề xuất làm sau khi đo, Q5).
- **Hard link** phụ thuộc volume Docker hỗ trợ (`local` trên Linux/VM Docker Desktop thì có; chưa thử trên máy Creator); không có thì chép, tốn đĩa gấp đôi.
- **Hàng lệnh video-assembly bị chiếm**: một lượt xuất (băm hai lần + zip vài GB) có thể giữ consumer vài phút, chặn mix/đo QC của dự án khác nếu consumer xử lý tuần tự (chưa kiểm prefetch của video-assembly: không tìm thấy `set_qos`/`prefetch_count` trong code).
- **Lệnh huỷ saga nuốt `export_package`** nếu 146-T4 quên (cùng rủi ro các lệnh ngoài saga khác).
- **Ảnh upload bị thay tại chỗ**: route upload ghi đè cùng đường dẫn; nếu Creator tải ảnh mới mà web-gui không gọi `PUT /thumbnail`, `export_hash` không đổi và gói cũ không bị báo cũ. 146-T7 phải gọi `PUT /thumbnail` sau mỗi lần upload.
- **Giới hạn YouTube** (tiêu đề 100, mô tả 5.000, tag 500, ký tự `<>`, thumbnail 2 MB): con số thường được nêu, **chưa xác minh** từ tài liệu chính thức trong task này; tiêu đề 100 và 2 MB trùng code hiện có. Sai thì đăng lỗi ở YouTube (báo lại qua `delivery_publish_failed`), không mất dữ liệu.
- **Đăng là không rút lại**: một lần bấm nhầm tạo video công khai; giữ hộp xác nhận của mockup, `confirm_republish` cho lần hai.
- **Cue chồng nhau**: nếu bước 18 cho phép câu đọc chồng (câu có mốc `narration_sync` bắt đầu trước khi câu trước hết), bước 21 báo lỗi và phải sửa ở bước 18 → chốt lại 18–20 (vòng dài).
- **Khoá JSON viết hoa của `domain.Project`** (`ContentLanguage`): như CR-145, đổi tên field Go gãy âm thầm; test ghim của 145-T4 phải thêm `ContentLanguage`.
- **Luồng publish cũ vẫn mở**: `POST /v1/sagas/publish` vẫn đăng `Project.VideoPath` (video luồng cũ) nếu dự án ở `ready_to_publish`; dự án 21 bước bình thường không tới trạng thái đó, nhưng chạy saga render cũ bằng API trên dự án 21 bước sẽ mở đường đăng bỏ qua bước 20 (Q8).
- **`timeline.json` trong `archive/edit-project/`** chứa đường dẫn tuyệt đối `/shared/{id}/…`; mở gói ở máy khác cần ánh xạ lại tới `shots/` (ghi rõ trong `delivery-manifest.md`? đề xuất để sau).

## 13. Giả định chưa xác minh và câu hỏi mở

Giả định (task code phải kiểm, sai thì báo lại):

- **G1.** `GET /internal/v1/projects/{id}` trả khoá `ContentLanguage` (giá trị `vi`, `en`) đúng tên field Go (suy từ `domain.Project` không có thẻ `json`, cùng suy luận G1 của CR-145; chưa gọi route thật).
- **G2.** Phần `script:{key}` của kịch bản chốt có `lines[{id, text, facts}]` và `story` có `question`, `payoff` (như CR-145 G2); brief có `audience`, `duration_seconds`, `tone`, `learning_objectives`, `avoid` (đã thấy struct `ProjectBrief` của authoring, chưa thấy JSON của phần `brief` trong `script_versions`).
- **G3.** `narration.lines[]` của edit-manifest là mốc câu trên timeline của **video cuối** (sound-mix không dời lời, `video-with-final-audio.mp4` chép nguyên luồng hình của picture lock) — theo contract CR-143/144, chưa có code.
- **G4.** Volume `shared_artifacts` cho phép `os.link` giữa các thư mục của nó; image video-assembly có `ffmpeg` (đã có) và Python `zipfile` ZIP64 (thư viện chuẩn).
- **G5.** Mọi ngưỡng, giới hạn và kích thước ở contract (`DELIVERY_*`, 30 phút, 1,2 ×, 42 ký tự/dòng, 20 ký tự/giây) là đề xuất, chưa đo.
- **G6.** YouTube nhận `captions.insert` với `language` mã chính (`vi`) như luồng hiện có; tên file `vi-VN.srt` chỉ là tên trong gói.
- **G7.** Publisher chạy được HTTP tới visual-service trong cùng mạng compose (`http://visual-service:<port>`; cổng thật kiểm khi code).

Câu hỏi mở cho Creator:

- **Q1.** Đồng ý thứ tự **chốt manifest trước, đăng sau** (đăng chỉ từ bản chốt), khác mockup?
- **Q2.** v1 chỉ một nền tảng `youtube` dùng đúng file master (không mã lại), bỏ "YouTube Shorts cắt dọc" của mockup? Nếu cần Shorts: làm bản dọc thật (dự án riêng như luồng cũ) hay cắt dọc có bước QC riêng?
- **Q3.** Không AI ở bước 21 (metadata mặc định từ kịch bản, Creator sửa)? Có muốn lượt AI gợi ý tiêu đề/mô tả/tag theo mẫu một nút có xem trước (CR-119) như một CR sau không?
- **Q4.** Credits: dòng máy có thêm "Giọng đọc: giọng tổng hợp {voice_id}" (đề xuất) không? `append_credits` mặc định bật?
- **Q5.** Gói có `archive/edit-project/shots/` (render shot, để dựng lại được) và zip mặc định bật — chấp nhận kích thước (≈ gấp đôi gói)? Có cần nút dọn các lượt xuất cũ không được bản chốt nào dùng?
- **Q6.** Khi đăng xong, orchestrator ghi thêm link YouTube lên dự án để màn "Video của tôi" hiện link (đề xuất)?
- **Q7.** Xoá hẳn `ResultPage.tsx`, `PublishPage.tsx` (đã không được route) và component chỉ chúng dùng trong một việc dọn dẹp riêng?
- **Q8.** Chặn `POST /v1/sagas/publish` cũ cho dự án đi theo luồng 21 bước (để không ai đăng bỏ qua bước 20) — làm ở CR này hay việc riêng?
- **Q9** (kỹ thuật, người code 146-T7 chọn, không cần Creator): route phát file gói của api-gateway kiểm tên file bằng danh sách `files[]` lấy từ visual-service (thêm route nội bộ `GET /internal/v1/visual/{id}/delivery/exports/{e}/files`, chính xác) hay bằng mẫu đường dẫn cố định (không gọi thêm, nhưng `archive/` có tên file động)? Đề xuất: gọi visual-service.

## 14. Đề xuất chỉnh task trong plan

Task này không sửa `tasks.html`; người chạy plan quyết:

- **146-T3** (visual-service): thêm hai bảng `delivery_exports`, `delivery_publishes`; route nội bộ `release` và hai route `result`; dựng nội dung chữ (SRT, mô tả, credits, `script-final.md`, `licenses.json`) và dùng hàm `final-qc-report.md` của 145-T6; route công khai `/publish`. Phụ thuộc thêm **145-T6** (`FinalQCGate`, hàm report) và 144-T3, 143-T3 (đọc tài liệu chốt).
- **146-T4** (video-assembly): **bỏ** `infra/rabbitmq/definitions.json` khỏi danh sách file (không đổi topology); "transcode theo từng nền tảng" → v1 không mã lại (§6.3); thêm hard link, zip, kiểm đĩa, purge `delivery/`, cập nhật `docs/contracts/shared-artifacts.md` + `tests/contracts/test_shared_artifacts_contract.py`. Phụ thuộc thêm 145-T5 (cùng file `consumer.py`/`main.py`).
- **146-T5** (orchestrator): ngoài `export_package` còn **`publish_delivery`** (route `delivery-publish`, nhánh sự kiện `delivery_published`/`delivery_publish_failed`, DLQ của `publisher.commands`); thêm `ContentLanguage` vào test ghim khoá JSON. Phụ thuộc thêm 145-T4.
- **146-T6** (publisher): phụ thuộc thêm **146-T5** (tên lệnh/sự kiện) và route `release` của 146-T3 (đã có). Thêm client HTTP + biến `VISUAL_SERVICE_URL` vào `docker-compose.yml` (file ngoài danh sách hiện tại).
- **146-T7** (api-gateway + web-gui): một trang `DeliveryStepPage` dùng lại `VideoPlayer`, `YoutubeChannels`, `ThumbnailUpload`; **không** route lại `ResultPage`/`PublishPage` (§9); route gateway phát file `/v1/projects/{id}/delivery/v{n}/e{e}/…` và xuất `documents/delivery-manifest.*`. Phụ thuộc thêm **146-T6** chỉ cho kiểm tra đầu-cuối (UI không cần code publisher để build), 145-T8 (cờ `finalQcPassed`, `screen: "delivery"`).
- **146-T8** (smoke): không đăng thật; kiểm `sha256sum -c` trong thư mục lượt xuất; dọn `/shared/{test}/delivery/` và ba bảng.

## 15. Quyết định thiết kế

| # | Quyết định | Lý do |
|---|---|---|
| D1 | visual-service làm chủ `delivery-manifest`; `delivery_manifest_versions` + nhật ký `delivery_exports`, `delivery_publishes`; không event | ADR-0063, ADR-0060 |
| D2 | input tự chọn duy nhất là bản chốt final-qc; cổng vào bằng `FinalQCGate` ở mọi route ghi, route đăng, route `release` | QC là cổng phát hành; chặn ở server |
| D3 | gói do video-assembly ghi qua lệnh `export_package`; visual-service dựng nội dung chữ; thư mục mới mỗi lượt, đổi tên nguyên tử | visual-service không mount `/shared`; video-assembly không có HTTP; như ADR-0061/0065/0066 |
| D4 | master = cùng byte video QC (hard link), không mã lại; `youtube` trỏ cùng file | phát hành đúng file QC đã đo |
| D5 | SHA-256 do video-assembly tính và đọc lại; `checksums.sha256` theo `sha256sum`; publisher băm lại trước khi đăng | kiểm được bằng công cụ chuẩn; zero-trust ở bên đăng |
| D6 | chốt manifest trước, đăng sau, chỉ đăng bản chốt; đăng lại cần xác nhận | đăng không rút lại được; hồ sơ phải bất biến |
| D7 | lệnh `publish_delivery` riêng, publisher đọc manifest chốt qua `release` (kiểm lại cổng và giấy phép lúc đăng); luồng `publish_video` cũ giữ nguyên | đúng file của bản chốt; không đụng saga cũ |
| D8 | không AI; phụ đề, credits, mô tả mặc định dựng tất định từ tài liệu đã chốt | đủ dữ liệu; route AI cũ sai input và sai mẫu |
| D9 | một trang bước 21 dùng lại component của Kết quả/Publish; không route lại hai trang cũ | rule 1; hai trang cũ đọc dữ liệu luồng cũ |
| D10 | giấy phép audio kiểm lại lúc xuất, chốt và đăng; sổ quyền hình chưa làm, luôn báo | không phát hành khi giấy phép đã hết; không báo đạt giả |
