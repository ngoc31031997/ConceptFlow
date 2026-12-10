# UX/UI design rules

## 1. Flow order: top-to-bottom, left-to-right

Every screen reads and operates from top to bottom and from left to right.

- Inputs and data selections come first (above or to the left).
- The action that consumes them (Run, Generate, Continue) comes after (below or to the right).
- Never place an action above or left of the data it needs. Otherwise the user can pick something lower/right and then press an action higher/left, and the action runs with stale or missing input.
- Settings that affect a run (engine, mode, format) sit before the run button, in that same order.

Example: on the script outline step, "1. Chủ đề" and "2. Dàn ý" come first and the engine/AI-run bar sits below them.

## 2. Visual style: Neubrutalism

The web-gui uses **Neubrutalism**: flat colour, thick black outline, hard offset shadow (no blur, no gradients). Tokens live in `services/web-gui/src/styles/theme.css`; use them instead of hard-coded values.

- Colour: `--accent` mustard yellow (primary action / active), `--accent2` pink (secondary highlight), `--run` purple (AI running), `--danger`, `--success`, `--warning`. Cream page background, white `--card` surfaces. Button fills follow rule 6.
- Outline: `--border-w` (2px) solid `--border-color` (near-black) on cards, buttons, inputs.
- Shadow: hard offset `--shadow` (4px 4px 0) for cards and selected items, `--shadow-sm` (2px 2px 0) for small controls.
- Radius: `--radius` (4px), small and square-ish.
- Type: `--font-display` (Space Grotesk) for titles, `--font-body` (Inter) for text, `--font-mono` (Space Mono) for code and prompts.
- Spacing: `--space-xs/sm/md/lg` (8/16/24/32px).
- Selected vs unselected: see `styles/selectable.module.css` (tinted fill, ring, bolder label, check badge). Long labels shrink to fit their box instead of overflowing.

## 3. Animation: slide out / slide in

Anything that shows or hides (collapsible blocks, panels, banners, revealed fields) slides out from where it was triggered and slides back in when dismissed. It never pops in or vanishes instantly.

- Use the shared `.reveal` (enter, ~0.22s) and `.revealOut` (exit, ~0.18s) classes in `services/web-gui/src/styles/glass.module.css`. They grow down from the top edge (`translateY` + `scaleY` + `clip-path`, fade).
- Keep the block mounted during the exit with `usePresence(open)` (`src/hooks/usePresence.ts`): render while `mounted`, add `.revealOut` while `closing`. See `components/Disclosure.tsx`.
- Do not write a new one-off animation for show/hide. Reuse the shared classes so every screen moves the same way.
- Respect `prefers-reduced-motion`: the shared classes already disable animation, and `usePresence` unmounts immediately in that case.
- Keep motion short (under ~0.25s) and subtle: no bounce, no long fades.
- Modals (rule 4) are the one exception to "slides out from where it was triggered": a modal fades in and rises a few pixels into the centre of the screen, and fades out when closed, within the same timing limits and with the same reduced-motion behaviour.

## 4. Modal for a task, inline reveal for a detail

A task the user starts from a button opens in a modal dialog over the screen. Inline reveal (rule 3) stays for read-only detail that belongs to the flow of the page. A task never expands a form into the middle of a list or table.

Open a modal for:

- Editing an item: "Sửa", "Sửa tay", "Sửa mô tả", "Sửa prompt", "Sửa màu". The modal holds the item's fields as a form; text on the page is never made editable in place.
- Adding an item: "Thêm dữ kiện", "Thêm thuật ngữ", "+ Ghi chú".
- Asking the AI to redo an item with a note ("Làm lại kèm ghi chú").
- Reviewing an AI proposal before it is applied (a pacing proposal, an edit plan, notes the AI will apply).
- Picking from a list or uploading a file to replace an item ("Thay từ thư viện", "Tải SVG lên").
- A generated text the user copies into another tool (a prompt to paste into an outside research or image tool).

Size of a modal follows how much it holds, set with the dialog's `size`:

- `sm` (480px): a confirmation, one or two lines of text.
- `md` (640px): a form of one to four short fields (the default).
- `lg` (900px): one long block of text, or a form of five to eight fields.
- `xl` (1200px): a form of many long text fields ("Sửa tay · Creative brief", "Sửa ngôn ngữ hình").
- Previewing one item's media (a 480p shot preview).
- Every confirmation required by rule 5.

Keep inline (rule 3): a collapsible section, "Xem toàn bộ" of a long text that is part of the step itself, a status or warning banner, a hint under a field.

How a modal behaves:

- The title names the item and the task ("Sửa dữ kiện F08", "Xoá beat B3?"). The body follows rule 1: fields first, then the impact (rule 5), then the buttons at the bottom right, "Huỷ" on the left and the main action on the right, coloured by rule 6.
- Focus moves into the modal (the first field, or the main action of a confirmation), Tab stays inside it, Esc, "×" and "Huỷ" close it, and focus returns to the button that opened it. The page behind does not scroll.
- Clicking the backdrop closes a modal that holds no input (a confirmation, a preview). A modal with a form closes only by "Huỷ", "×" or Esc, so a stray click does not lose typed text.
- Text typed into a modal survives a refresh of the screen behind it (for example an AI job finishing).
- One modal at a time. When saving a form changes later steps, the impact list sits inside the same modal above the save button; it is not a second modal on top.
- Reuse the dialog behaviour already in `components/ConfirmModal.tsx` (portal, focus trap, Esc, scroll lock). The first screen that needs a modal with a form extracts a shared dialog shell from it; screens do not each write their own.

## 5. Confirm a change that deletes data or makes later steps redo

Before running an action that does any of the following, ask for confirmation in a modal that says what will happen to the workflow:

- (a) deletes data;
- (b) sends work that a later step has already approved or already run back to "cần làm lại" or back to review;
- (c) discards text the user wrote;
- (d) publishes outside the app.

The confirmation shows:

- What is changed or deleted, by name ("beat B3 “Cửa hẹp”", "dữ kiện F08").
- The impact: each later step that has to redo something and how much ("Lời thoại của beat B3"; "Storyboard, giọng, animatic, hình, code, render của cảnh 3, ở những bước đã chạy"), and what stays as it is ("Các beat khác giữ nguyên"). The list comes from the server's dependency tracker, not from text written into the screen.
- Whether it can be undone: a delete says it cannot be restored; an edit after a version is locked says it creates a new draft and later steps keep using the locked version until the next lock.
- Two buttons: "Huỷ" and an action named by what it does ("Xoá beat", "Đổi góc", "Lưu và làm lại"), never "OK" or "Có".

A change made through a select or a checkbox that falls under (a)–(c) shows the same confirmation and puts the control back if the user cancels.

No confirmation for an action that only moves forward or is easy to undo and touches nothing downstream: approve, save something no later step uses yet, open, filter, copy, play.

When the action's own modal already shows the impact (an edit form, a redo with a note), that modal is the confirmation; do not ask twice.

## 6. Button colour shows how far an action reaches

A button's fill tells how much the action changes before the user reads its label. Pick the highest level that applies.

| Level | Fill (token) | For | Examples |
|---|---|---|---|
| Delete | red `--danger` | Removes data that cannot be restored | Xoá beat, Xoá ngôn ngữ, Bỏ ảnh tham khảo |
| Redo later steps | orange `--impact` | Changes data so that approved or already-run work in later steps has to redo; starts something outside the app that cannot be taken back | Lưu bản sửa (when something depends on it), Đổi góc, Chốt phiên bản v2, Render lại, Đăng lên YouTube |
| Run AI or a long job | purple `--run` | Starts an AI or render job; nothing already done is lost | Gửi cho AI làm lại (when nothing depends on it yet), Bắt đầu render, Đọc lại câu này |
| Approve, save, check | yellow `--accent` | Moves the flow forward or saves; easy to undo; no later step has to redo | Duyệt, Sang bước sau, Đọc kết quả, Kiểm lại link, Chốt phiên bản v1 |
| View | blue tint `--info-soft` | Opens information without changing anything | Xem toàn bộ, Xem ở Cài đặt, Mở câu đó, Xem nhanh 480p |
| Neutral | white `--card` | Cancel, close, back, toggle, filter, copy, play | Huỷ, Đóng, ← Bước trước, Sao chép, ▶ Nghe |

- An action whose reach depends on the data takes the colour of what it will do this time: "Gửi cho AI làm lại" is orange when a later step already used the item and purple when nothing depends on it yet.
- Colour never carries the meaning alone: the label names the action, and every red or orange action goes through rule 5 (or shows its impact in its own modal).
- Text on a filled button keeps a 4.5:1 contrast in both themes. The dark theme puts dark text on the orange, red and purple fills (`--impact-ink`, `--danger-ink`, `--run-ink`).
- `components/ui/Button.tsx` has the `primary`, `ghost`, `danger` and `dangerGhost` variants today. The `impact`, `run` and `view` variants, and the `--impact`, `--impact-ink`, `--danger-ink` and `--run-ink` tokens in `theme.css`, are added under these names by the first change that needs them.

## 7. Every flow step page has the same width

The step pages of the flow (Ý tưởng, Cấu hình, Nghiên cứu, and every step after them) must look equally wide, so moving between steps does not make the content jump from full width to a narrow column.

- A step page passes `wide` to `<AppShell>`, as every existing step page does. Without it the content sits in a narrow centred column with empty space on both sides.
- Do not set a smaller `max-width` on a step's own body to get a narrower column; cards fill the `wide` main column.
- A new step page is checked against the previous step side by side at the same window size before it is done.
- The only pages that stay narrow are standalone forms and callbacks outside the flow (sign-in, OAuth callback, "Đang mở dự án"). A page that is part of the flow is never one of them.

## 8. Quick copy on every block of text worth pasting elsewhere

A block of text the Creator may paste into another tool or a ticket (a prompt, a script, code, an error trace, a style rule, a playbook) carries a small quick-copy button inside its box, at the top-left, so copying never needs a click to open a full view first.

- Use `<CopyBox text=… what=…>` from `components/ui` around the `<pre>` or `<TextArea>`. It draws the one outline of the box, a thin bar inside it with the button at the left, and the text flush below (the text element's own border and fill are dropped). Use `<CopyButton>` alone only when the block already has its own header bar; do not write a one-off copy button or call `navigator.clipboard` in a screen. `hooks/useCopy.ts` owns the clipboard call.
- The button is small and neutral (rule 6, "copy" is a neutral action): a copy icon and "Sao chép", no confirmation (rule 5). After a click it shows a check and "Đã chép" for two seconds; when the browser refuses it shows "Không chép được", never a false success.
- `what` names the content ("prompt nghiên cứu", "chi tiết lỗi") so the accessible name and tooltip say what is copied.
- It copies the text exactly as the block shows it, and is disabled while that text is empty or still being built or out of date.
- Applies to read-only blocks and to long text fields alike, in cards and in modals. A modal that exists to copy a generated text (rule 4) keeps its footer "Sao chép" button as well.
- A new screen with such a block is checked for this button before it is done.

## 9. A dropdown never hides the text the Creator chooses by

When options are long sentences (a fact, a claim, a title), the Creator must be able to read each one in full before choosing it.

- Never cut an option's label in code (`slice`, a character limit plus "…"). Pass the whole text as `label`; the list wraps it over as many lines as it needs and stays scrollable.
- A short `label` with the long part in `hint` is fine, as long as the hint is also shown in full (the list never truncates either).
- The trigger shows the chosen option on one line with an ellipsis, so `<Dropdown>` puts the full label and hint in the trigger's `title` tooltip. Where the chosen text is the thing the Creator must re-read later, show it in full next to the trigger instead (as the fact tags beside "+ Gắn dữ kiện…" do).
- Give a dropdown with long options room: a trigger of at least 480px (or the full column) so lines stay short.
- A new dropdown is checked with its longest real option before it is done.

## 10. Every AI action runs through the AI run dialog

Every place that asks the AI, in every step, uses the same pattern (ADR-0052, `docs/contracts/ai-runs-v1.md`):

- One "▶ Chạy AI (<kênh>)" button with ▾ beside it (`ChannelButton`). The main part runs on the step's channel from Cài đặt · Kênh chạy AI; the menu runs this once on API, Extension or Thủ công without changing the setting.
- One modal (`AiRunDialog`): the note and the impact before the run; then where the run stands, the Prompt tab (with quick copy, rule 8), the Kết quả tab with the reply, a preview of what will be stored, and "Áp dụng kết quả" (yellow, rule 6). Nothing is stored before "Áp dụng kết quả".
- An unreadable reply stays in the box with the reason, so the Creator fixes it and presses "Đọc kết quả" again. A failed channel offers "Chuyển sang …" the others.
- Closing the modal never cancels the run. A pill next to the action's button (`AiRunPill`) shows where it stands and opens the modal again.
- A batch run whose items read the previous item's stored result stores each item at once, says so on its card, and has no manual channel.
- Do not build new AI dialogs with separate "Gửi cho AI", "Dùng AI ngoài" and "Thêm vào hàng đợi AI" buttons.

## 11. An action never reloads or flashes the whole page

Pressing a button changes only what that action touches. The page never reloads, never goes back to a full-page loading state, never jumps scroll, and the rest of the screen never blinks or locks.

- Loading and disabled state belong to the action or the component it acts on: the pressed button shows its spinner/"Đang …" text and is disabled; at most its own card or row is locked. Other buttons, cards and sections stay usable. Do not drive every control from one page-wide `busy` flag.
- Track pending work per item (e.g. a set of pending ids or one state per action) so two cards can be approved one after the other without waiting for each other. Block only actions that truly conflict (the same item, or a batch action that covers it).
- Update only what changed: merge the server's answer into the state so untouched components keep their identity (stable `key`s, no remount, images not refetched). A full-page loading view is only for the first load of the page.
- A quick toggle (approve, unapprove, select) may show its result at once and settle on the server's answer; when the server refuses, put the item back as it was and show the error beside that item, not across the page.
- An error from an action is shown next to the component it came from.
- Every button that calls the server shows loading while it runs (`<Button loading>`: spinner, disabled, "Đang …" text). If the answer comes back too fast to be seen, keep the button busy for a moment (about 0.4 s).
- When the action ends, the Creator can see that it ran: when it may leave the screen unchanged (rebuild, re-check, sync), say what it did next to the button, including "không có thay đổi".
- A new action is checked for this before it is done: press it and confirm that nothing outside its component flickers, locks or scrolls.

## 12. A button that points to an item makes that item light up

When a button takes the Creator to an item elsewhere on the page — "Mở <mã>", "Mở phần …", a pending unit, a finding's target — or changes an item from somewhere else ("Áp dụng gợi ý"), the page scrolls to that item and it glows like a selected choice (accent ring and soft accent fill) for at least 5 seconds, then fades, so the eye lands on it at once.

- Use `revealElement(id)` (`services/web-gui/src/utils/revealElement.ts`) with the `reveal-flash` style from `theme.css`; do not hand-roll `scrollIntoView` for this.
- "Áp dụng gợi ý" reveals its item only after the server accepted the change; on an error the item is left alone and the error shows by the finding (rule 11).
- The glow is temporary and never changes the item's real selected/approved state.
