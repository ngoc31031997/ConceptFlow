# CR-136 · Design: shots grid (by beat / whole film) with a shot modal

Mockup v2 (approved 2026-12-04): `aidlc-docs/construction/plans/cr-136-shots-grid-mockup.html`.
Scope: web-gui only (`services/web-gui`). No API, contract, DB or prompt change.

## Requirements (agreed with the Creator)

1. Block 3 "Shot theo từng unit" of step 11 shows shots as a grid of frame tiles; the list of full shot cards is removed.
2. Two views, switched by a segmented "Theo beat | Cả phim" control:
   - **Theo beat** (default): beat → unit headers, the unit's tiles in a grid, a "+ Thêm shot" tile at the end of each unit.
   - **Cả phim**: one flat grid of every shot in film order; each tile shows `unit · shot`.
3. A click on a tile opens a modal with everything the shot card has today: frame, fields, warnings (missing assets, frame error, machine-check problems, stale frame), and the actions Sửa / Vẽ lại khung / AI sửa bố cục / Duyệt or Bỏ duyệt / Xoá.
4. In the modal, ‹ › and ← → move to the previous / next shot in film order; Esc closes.
5. After "Duyệt" in the modal, the modal moves to the next unapproved shot after the current one (film order); if there is none, it stays on the current shot.
6. While the shots run queue runs, the view is forced to "Theo beat" and "Cả phim" is disabled.
7. The chosen view is remembered per project (browser `localStorage`).

## Design decisions

- **Reuse, not rewrite, the shot card.** The body of today's `ShotCard` (fields, notices, actions, its Edit / Fix / Delete dialogs, its error line) becomes `ShotDetail`, rendered inside the new `ShotModal`. All behaviour and test ids of the actions stay the same, so the existing per-action logic is not duplicated.
- **New `ShotTile`**: frame (`FrameImage`), id, camera view, purpose (2 lines), status chip, a corner badge (Khung cũ / Thiếu tài sản / ⚠ n problems), dashed warning outline when stale. It is a `<button>` that opens the modal.
- **Modal state lives in `StoryboardShotsTab`** (`openShotId`), so both views and the "open a shot" requests from block 4 findings (`focusShot`) use one modal. Navigation uses the existing `allShots(state)` order. When a refresh removes the open shot (deleted, unit rewritten), the modal closes.
- **Folding goes away in block 3.** Tiles are already one compact row, so approved shots / units / beats no longer fold. The unit- and beat-level "Bỏ duyệt" stay as buttons in the unit / beat header when approved (today they sit on the folded line). The `expanded` / `onToggle` props then only serve the other blocks; the shot-level toggles are dropped.
- **Unit-level AI dialogs stay in the unit header** (`UnitBlock`), which is why the run queue forces "Theo beat": the queue opens each unit's `AiRunDialog`, which lives in that header.
- **Nested dialogs.** Sửa, AI sửa bố cục and Xoá open their own dialog on top of the shot modal. Today `Dialog` listens to Esc / Tab on `document`, so two open dialogs would both close on one Esc. `Dialog` gets a small module-level stack: only the topmost open dialog handles Esc, the Tab trap and the backdrop click; the body scroll lock is released when the last one closes. This is a fix in the shared shell, covered by its own test.
- **Modal size `xl`**, two columns (frame + notices left, fields right), one column under 760px; actions in the footer, left to right as today.
- **View memory**: key `storyboard.shotsView.<projectId>` = `beat` | `film`; an unknown or missing value means `beat`.

## Files

- `services/web-gui/src/components/storyboard/StoryboardShotsTab.tsx` — views, tiles, modal state; `ShotCard` split into `ShotDetail`.
- `services/web-gui/src/components/storyboard/ShotModal.tsx` (new) — the modal shell with navigation.
- `services/web-gui/src/components/storyboard/storyboard.module.css` — tile, modal layout, segmented control; remove unused list/sheet styles.
- `services/web-gui/src/components/ui/Dialog.tsx` — topmost-only handling for stacked dialogs.
- `services/web-gui/src/pages/StoryboardStepPage.tsx` — only if prop changes need it.

## Tests

- Update `tests/pages/StoryboardStepPage.test.tsx` (about 145 references to shot cards / sheet / toggle): actions now run from the modal opened by a tile.
- New cases: default view is "Theo beat"; switching to "Cả phim" and back, remembered per project; tile opens modal; ‹ › / ← → navigation; approve moves to the next unapproved shot; queue running forces "Theo beat"; a finding opens the modal on its shot.
- `Dialog` test: Esc with two stacked dialogs closes only the top one.
- Tests fake the API as today; no AI call.

## Out of scope

Blocks 1, 2, 4 of step 11; any backend change.

## Addendum (2026-12-04): redrawing a frame takes back the approval

Asked by the Creator during review of CR-136. `POST /units/{vp}/shots/{sid}/frame` (visual-service `DrawFrame`) now sends an approved shot back to `pending` when the frame comes out different (a stale or failed frame drawn anew), since the Creator has not seen the new frame; the unit loses its approval with it. A frame already drawn from the shot as it is is not drawn again, so nothing changes and the approval stays. The "Vẽ lại khung" tooltip on an approved shot says so. Contract `docs/contracts/storyboard-v1.md` updated.

## Addendum (2026-12-04): bulk actions and "Tới VP-…"

- New `BulkShotActions`: "Vẽ lại khung cũ · n" (draws every stale frame whose assets are all approved, one shot after another through the existing per-shot endpoint, with progress and "Dừng sau khung này"; stops at the first failure) and "Duyệt tất cả shot còn lại · n". Shown in the shots block header and in a new "Dọn shot trước khi chốt" card at the top of block 4 (it used to sit below every finding, shown only while a unit was pending).
- "Tới VP-…" in block 4 opens the unit's first shot still waiting for approval in the shot modal; a unit with none switches block 3 to "Theo beat" and scrolls to it. Before, it scrolled to the unit block, which the "Cả phim" view does not render.
