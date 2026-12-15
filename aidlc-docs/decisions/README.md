# Architecture Decision Records

| ADR | Title | Status | Stage | Date |
|-----|-------|--------|-------|------|
| [ADR-0001](ADR-0001-microservices-architecture.md) | Microservices Architecture (Macro Decomposition) | Accepted | High-Level Design | 2026-08-04 |
| [ADR-0002](ADR-0002-hexagonal-architectural-style.md) | Hexagonal / Ports & Adapters as Architectural Style | Accepted | High-Level Design | 2026-08-04 |
| [ADR-0003](ADR-0003-technology-stack-direction.md) | Technology Stack Direction (Python/FastAPI + React) | Accepted | High-Level Design | 2026-08-04 |
| [ADR-0004](ADR-0004-api-gateway-decision.md) | API Gateway Decision | Accepted | High-Level Design | 2026-08-04 |
| [ADR-0005](ADR-0005-orchestration-via-gateway.md) | Orchestration Pattern via API Gateway (No Message Broker) | Superseded by ADR-0007 | High-Level Design | 2026-08-04 |
| [ADR-0006](ADR-0006-dynamic-plugin-loading.md) | Dynamic Plugin Loading for Content Plugin Service | Superseded — Content Plugin Service đã gỡ ở CR-020 (commit 59cb813) | Application Design | 2026-08-04 |
| [ADR-0007](ADR-0007-saga-orchestrator-service-message-queue.md) | Saga Orchestration via Dedicated Orchestrator Service + Message Queue | Accepted | Application Design | 2026-08-04 |
| [ADR-0008](ADR-0008-uri-api-versioning.md) | URI-based API Versioning (System-wide, `/v1/...`) | Accepted | Low-Level Design (Unit 2: Content Plugin Service — decision applies system-wide) | 2026-08-05 |
| [ADR-0009](ADR-0009-selective-polyglot-tech-stack.md) | Selective Polyglot Tech Stack (Go: Orchestrator, Node.js: Gateway, Python: rest) | Accepted | NFR Requirements (Unit 2: Content Plugin Service — decision applies system-wide, refines ADR-0003) | 2026-08-05 |
| [ADR-0010](ADR-0010-tts-engine-selection.md) | TTS Engine Selection — Piper for MVP | Superseded by ADR-0024 | Low-Level Design (Unit 3: TTS Service) | 2026-08-05 |
| [ADR-0011](ADR-0011-script-markdown-syntax.md) | Script Syntax — Markdown with Scene Delimiters | Accepted | Low-Level Design (Unit 4: Script Processing Service) | 2026-08-07 |
| [ADR-0012](ADR-0012-content-plugin-integration-via-orchestrator.md) | Content Plugin Integration via Orchestrator (Not Direct REST) | Superseded — Content Plugin Service đã gỡ ở CR-020 (commit 59cb813) | Low-Level Design (Unit 4: Script Processing Service) | 2026-08-07 |
| [ADR-0013](ADR-0013-postgresql-per-service-inbox-outbox.md) | PostgreSQL Per Service for Inbox/Outbox Pattern | Accepted | Cross-cutting retrofit (initiated during Unit 4 Low-Level Design) | 2026-08-07 |
| [ADR-0014](ADR-0014-tts-service-message-driven.md) | TTS Service Becomes Message-Driven (Own Saga Step) | Accepted | Cross-cutting retrofit (initiated during Unit 4 Low-Level Design); supersedes the TTS interface decisions made in Application Design (`component-methods.md`) and Unit 3's original Low-Level Design/NFR Design. | 2026-08-07 |
| [ADR-0015](ADR-0015-rendering-dynamic-template-loading.md) | Dynamic Plugin Loading for Rendering Service Animation Templates | Accepted | Low-Level Design (Unit 5: Rendering Service) | 2026-08-07 |
| [ADR-0016](ADR-0016-oauth-credential-storage-plaintext.md) | OAuth Credential Storage — Plaintext for MVP | Accepted | Low-Level Design (Unit 7: Publisher Service) | 2026-08-24 |
| [ADR-0017](ADR-0017-progress-delivery-via-rabbitmq-fanout.md) | Saga Progress Delivery to Gateway via RabbitMQ Fanout Exchange | Accepted | Low-Level Design (Unit 8: Orchestrator Service) | 2026-08-24 |
| [ADR-0018](ADR-0018-orchestrator-service-go-stack-confirmation.md) | Orchestrator Service — Go Stack Confirmation (chi, pgx, amqp091-go) | Accepted | NFR Requirements (Unit 8: Orchestrator Service) | 2026-08-31 |
| [ADR-0019](ADR-0019-orchestrator-outbox-for-commands-not-events.md) | Orchestrator's Outbox Publishes Commands, Not Events | Accepted | NFR Design (Unit 8: Orchestrator Service) | 2026-08-31 |
| [ADR-0020](ADR-0020-api-gateway-node-express-stack.md) | API Gateway — Node.js + Express Stack | Accepted | NFR Requirements (Unit 9: API Gateway) | 2026-08-31 |
| [ADR-0021](ADR-0021-web-gui-vite-vitest-toolchain.md) | Web GUI — Vite + Vitest Toolchain | Accepted | NFR Requirements (Unit 10: Web GUI) | 2026-08-31 |
| [ADR-0022](ADR-0022-amqp-connection-recovery.md) | AMQP Connection Recovery via ConnectionManager | Accepted | Operations / Bug Fix (Unit 8: Orchestrator Service) | 2026-09-06 |
| [ADR-0023](ADR-0023-cloud-tts-engine.md) | Dùng Google Cloud Text-to-Speech làm engine giọng đọc chính, giữ Piper làm fallback | Accepted | - | 2026-09-08 |
| [ADR-0024](ADR-0024-edge-tts-replaces-piper.md) | Edge Read Aloud thay Piper làm engine giọng đọc nền | Accepted | Low-Level Design (Unit 3 — TTS Service) | 2026-09-09 |
| [ADR-0025](ADR-0025-azure-and-edge-as-separate-voice-options.md) | Azure và Edge là hai lựa chọn giọng riêng, không thay thế ngầm cho nhau | Accepted | Low-Level Design (Unit 3 — TTS Service) | 2026-09-09 |
| [ADR-0026](ADR-0026-two-tier-oauth-apps-and-accounts.md) | Tách OAuth app và tài khoản YouTube thành hai tầng độc lập | Proposed | Low-Level Design | 2026-09-09 |
| [ADR-0027](ADR-0027-subtitle-delivery-per-surface.md) | Cách giao phụ đề là thuộc tính của bề mặt phát hành, không phải một toggle toàn cục | Proposed | Low-Level Design (CR-015) | 2026-09-09 |
| [ADR-0028](ADR-0028-force-ssl-scope-and-degradation.md) | Nâng scope lên youtube.force-ssl, và suy giảm êm cho kênh chưa nối lại | Proposed | Low-Level Design (CR-015) | 2026-09-09 |
| [ADR-0029](ADR-0029-authoring-service-boundary.md) | Tách authoring-service khỏi orchestrator | Accepted | Requirements Analysis → Construction (CR-040 FR111) | 2026-09-26 |
| [ADR-0030](ADR-0030-code-segments-and-v2-code-contract.md) | Lưu từng đoạn của bước Code trong authoring-service, llm-service chạy không trạng thái (contract `/v2/code/*`) | Accepted | Application Design (CR-050 Unit 2) | 2026-09-30 |
| [ADR-0031](ADR-0031-frame-orientation-by-output-mode.md) | Khung hình theo chế độ đầu ra; short dựng dọc riêng từ đầu | Accepted | Application Design (CR-060) | 2026-10-01 |
| [ADR-0032](ADR-0032-narration-lines-time-remotion-shots.md) | Câu thoại là đơn vị thời gian của shot Remotion | Accepted | Application Design (CR-067) | 2026-10-03 |
| [ADR-0033](ADR-0033-remotion-only-render-engine.md) | Remotion là engine dựng video duy nhất | Accepted | Application Design (CR-071) | 2026-10-13 |
| [ADR-0034](ADR-0034-three-phase-flow-and-art-bible.md) | Luồng ba giai đoạn và bộ thiết kế mỹ thuật hai lượt | Superseded by ADR-0042 | Application Design (CR-072) | 2026-10-13 |
| [ADR-0035](ADR-0035-per-unit-review-and-input-fingerprints.md) | Khung sửa theo đơn vị và dấu đầu vào để chỉ làm lại phần bị ảnh hưởng | Accepted | Application Design (CR-072) | 2026-10-13 |
| [ADR-0036](ADR-0036-channel-visual-languages.md) | Ngôn ngữ hình của kênh: luật ở DB có phiên bản, rig là kit Remotion, một ngôn ngữ bật | Accepted | Application Design (CR-072) | 2026-10-13 |
| [ADR-0037](ADR-0037-topic-driven-worlds.md) | Phong cách theo thế giới của chủ đề, thay nền sáng bão hoà mặc định của CR-067 | Accepted | Application Design (CR-072) | 2026-10-13 |
| [ADR-0038](ADR-0038-per-scene-render-with-overlap.md) | Render theo cảnh, mỗi cảnh một lệnh, có đoạn chồng ở chỗ nối liền mạch | Accepted | Application Design (CR-072) | 2026-10-13 |
| [ADR-0039](ADR-0039-shared-still-api-and-browser-animatic.md) | Một API ảnh tĩnh chung ở rendering; animatic phát trong trình duyệt | Accepted | Application Design (CR-072) | 2026-10-13 |
| [ADR-0040](ADR-0040-draft-voice-over-rabbitmq-and-dictionary.md) | Giọng sơ bộ qua RabbitMQ ngoài saga render; từ điển phát âm ở authoring-service | Accepted | Application Design (CR-072) | 2026-10-13 |
| [ADR-0041](ADR-0041-shared-volume-as-file-store.md) | `/shared` là kho file; dữ liệu và lệnh chỉ giữ đường dẫn | Accepted | Application Design (CR-072) | 2026-10-13 |
| [ADR-0042](ADR-0042-21-step-flow-with-content-pre-production.md) | Luồng 21 bước, Tiền kỳ chia Nội dung và Hình ảnh (thay ADR-0034 phần luồng) | Accepted | Application Design (CR-072, Tiền kỳ · Nội dung) | 2026-10-17 |
| [ADR-0043](ADR-0043-pasted-research-with-source-verification.md) | Nghiên cứu có nguồn bằng prompt chép ra công cụ ngoài; backend kiểm đoạn trích và chặn địa chỉ nội bộ | Accepted | Application Design (CR-072, Tiền kỳ · Nội dung) | 2026-10-17 |
| [ADR-0044](ADR-0044-locked-script-versions-and-handoff.md) | Chốt phiên bản kịch bản; bước sau chỉ đọc bản đã chốt và bộ bàn giao trong DB | Accepted | Application Design (CR-072, Tiền kỳ · Nội dung) | 2026-10-17 |
| [ADR-0045](ADR-0045-llm-service-owns-call-log.md) | llm-service giữ DB riêng và là nơi duy nhất ghi và trả JSON của cuộc gọi AI | Proposed | Application Design (CR-100) | 2026-10-25 |
| [ADR-0047](ADR-0047-external-ai-through-the-chat-gate.md) | Chạy bước AI bằng AI ngoài qua cổng `Chat`; mỗi lượt đúng một prompt | Proposed | Construction (CR-102) | 2026-10-26 |
| [ADR-0052](ADR-0052-ai-runs-preview-before-apply.md) | Lượt chạy AI có xem trước trước khi lưu; kênh mặc định (API, extension, thủ công) ở Cài đặt; mọi bước | Proposed | Construction (CR-119, CR-120) | 2026-11-23 |
| [ADR-0053](ADR-0053-ai-fixes-one-shot-layout.md) | AI sửa bố cục của một shot: chỉ `composition` và `asset_refs`, xem trước bằng chữ, áp dụng dựng lại khung một lần | Proposed | Construction (CR-122) | 2026-11-29 |
| [ADR-0054](ADR-0054-ai-fixes-one-shot-from-review-finding.md) | AI sửa một shot theo một vấn đề rà soát: năm trường nội dung, xem trước, từ chối khi shot đã đổi | Proposed | Construction (CR-124) | 2026-11-30 |
| [ADR-0055](ADR-0055-on-screen-text-as-object-labels.md) | Chữ trên hình là nhãn gắn vào vật `{text, target, style}` (sign, print, callout), không phải dải phụ đề ở đáy khung | Proposed | Construction (CR-125) | 2026-11-30 |
| [ADR-0056](ADR-0056-material-profiles-and-drawer-guides-in-rendering-db.md) | Hồ sơ vật liệu mượn kênh kit và hướng dẫn bộ vẽ lưu ở rendering-db; rendering tiêm `materials` vào mọi lần dựng | Proposed | Construction (CR-127) | 2026-12-02 |
| [ADR-0057](ADR-0057-asset-breakdown-shot-size-interaction-views.md) | Bảng phân rã tài sản: loại (character/prop/graphic/backdrop), hạng, cỡ cảnh gần nhất, thao tác, bộ phận cử động, góc nhìn; mức chi tiết = max(hạng, cỡ cảnh) | Proposed | Construction (CR-128) | 2026-12-02 |
| [ADR-0059](ADR-0059-21-step-film-pipeline-view.md) | Luồng nhìn 21 bước theo quy trình làm phim; màn cũ rời khỏi luồng, backend cũ giữ lại để dùng lại (thay phần đánh số nhìn của ADR-0042) | Accepted | Application Design (CR-138) | 2026-12-05 |
| [ADR-0060](ADR-0060-versions-table-holds-draft.md) | Bảng `<tài liệu>_versions` giữ cả bản nháp và các bản chốt (bước 13 trở đi); không event khi chốt | Accepted | Construction (CR-137) | 2026-12-05 |
| [ADR-0061](ADR-0061-animatic-video-built-by-video-assembly.md) | Animatic là file mp4 do video-assembly dựng (lệnh `assemble_animatic` qua orchestrator); giọng tạm dùng giọng từng câu của bước 6 (thay phần animatic của ADR-0039) | Proposed | Application Design (CR-139) | 2026-12-05 |
| [ADR-0062](ADR-0062-asset-production-checks-only-and-snapshots-files.md) | Bước 15 không vẽ: kiểm code + Creator hoàn tất theo phiên bản, vẽ lại ở bước 11; chốt chép code và ảnh ra `asset-production/v{n}/`; visual-service làm chủ | Proposed | Application Design (CR-140) | 2026-12-06 |
| [ADR-0069](ADR-0069-azure-backs-up-edge-voices.md) | Câu Edge không đọc được thì cùng giọng đó trên Azure đọc thay; đọc song song tối đa 4 câu | Accepted | Low-Level Design (TTS Service) | 2026-12-10 |
| [ADR-0070](ADR-0070-asset-spec-appearance-scale-anchor-content-view-states.md) | Tài sản bước 11 có `appearance`, `scale`, `anchor`, `facing`, `content`, `backdrop_layout` và ma trận góc × trạng thái (`states[].views`); dữ liệu cũ có mọi trạng thái ở mọi góc; thiếu chỉ là cảnh báo | Proposed | Application Design (CR-148) | 2026-12-12 |
| [ADR-0071](ADR-0071-motion-params-written-at-step-13.md) | Tham số chuyển động (`actions[].params`, `extra_placements`) viết ở bước 13, motion-spec `"1.1"`; bước 16 chép khi làm mới input, kiểm và render bằng nút; AI bước 16 chỉ cho shot thiếu tham số hay lỗi; `params` sai trong reply chỉ bỏ tham số của action đó | Accepted | Application Design (CR-149) | 2026-12-13 |
| [ADR-0073](ADR-0073-final-qc-creator-decides-the-gate.md) | Bước 20 QC cuối: máy chỉ đề xuất gate (`machine_gate`), Creator chốt tự do `pass`/`pass_with_notes`/`fail`; chỉ lượt đo hay AI đang chạy chặn chốt; bước 21 cảnh báo khi chốt khác đề xuất (thay mục 4 của ADR-0067) | Accepted | Application Design (CR-152) | 2026-12-15 |
| [ADR-0074](ADR-0074-final-qc-accept-any-failed-item-with-note.md) | Bước 20 QC cuối: Creator chấp nhận kèm ghi chú mọi mục máy kiểm `fail` và mọi issue ở mọi mức (bỏ luật chỉ `minor`); T-04 lưu chấp nhận ở `items` theo câu báo lỗi; route `POST /items/{id}/accept\|unaccept` | Accepted | Application Design (CR-153) | 2026-12-15 |
