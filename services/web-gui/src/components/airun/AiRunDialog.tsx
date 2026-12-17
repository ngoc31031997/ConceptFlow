import { useEffect, useRef, useState, type ReactNode } from "react";
import {
  ApiError,
  applyAiRun,
  cancelAiRun,
  cancelRunningWork,
  replyAiRun,
  type AiChannel,
  type AiRun,
  type ExternalRequest,
  type RunningWork,
} from "../../api/client";
import { messageOf } from "../../hooks/useQueuedExternalRun";
import { providerName, type AiBridgeProvider } from "../../hooks/useAiBridge";
import { Button, CopyBox, Dialog, Dropdown, FormField, TextArea } from "../ui";
import { isOpen, useAiRuns } from "./AiRunsContext";
import { usePresence } from "../../hooks/usePresence";
import glass from "../../styles/glass.module.css";
import styles from "./AiRun.module.css";

/** How each channel is named on buttons, chips and the menu. */
export const CHANNEL_LABEL: Record<AiChannel, string> = {
  api: "API",
  extension: "Extension",
  manual: "Thủ công",
};

const CHANNEL_HINT: Record<AiChannel, string> = {
  api: "Model của hệ thống (đặt ở thẻ Chạy AI)",
  extension: "DeepSeek, Gemini, Grok hoặc Copilot qua AI Bridge",
  manual: "Tự chép prompt, dán câu trả lời",
};

const CHANNELS: AiChannel[] = ["api", "extension", "manual"];

/** The dropdown value for "the extension's own default provider". */
const DEFAULT_PROVIDER = "";

/** The server's reason, or the reason the page itself gave (no extension, queue refused). */
function reasonOf(err: unknown): string {
  return err instanceof Error && err.message && !(err instanceof TypeError) ? err.message : messageOf(err);
}

/** The hour and minute an AI command started, as the Creator reads it. */
function startedAt(iso: string): string {
  const at = new Date(iso);
  return Number.isNaN(at.getTime()) ? "" : at.toLocaleTimeString("vi-VN", { hour: "2-digit", minute: "2-digit" });
}

/** What the page says after a stop, from whether the server saw the work let go. */
function stopNotice(stopped: boolean | undefined): string | null {
  if (stopped === false) return "Lượt AI chưa dừng hẳn sau thời gian chờ. Đợi vài giây rồi thử lại.";
  return null;
}

/** The run's status in a few words, with a tone for its colour. */
export function statusOf(run: AiRun): { text: string; tone: "run" | "ok" | "warn" | "bad" } {
  switch (run.status) {
    case "running":
      return { text: "Đang gọi API…", tone: "run" };
    case "waiting":
      return run.channel === "extension"
        ? { text: "Đang chờ extension trả lời…", tone: "run" }
        : { text: "Chờ bạn dán câu trả lời", tone: "warn" };
    case "ready":
      return { text: "Đã có kết quả, xem rồi bấm Áp dụng", tone: "ok" };
    case "unreadable":
      return { text: "Câu trả lời chưa dùng được", tone: "bad" };
    case "failed":
      return { text: "Lỗi, chưa có câu trả lời", tone: "bad" };
    case "applied":
      return { text: "Đã áp dụng", tone: "ok" };
    default:
      return { text: "Đã huỷ", tone: "warn" };
  }
}

/** Why auto-apply dropped a run that failed or whose reply could not be read, for the notice by its button. */
function droppedReason(run: AiRun): string {
  const lead =
    run.status === "unreadable"
      ? "AI đã trả lời nhưng câu trả lời không dùng được nên chưa lưu gì."
      : "Lượt chạy AI bị lỗi nên chưa lưu gì.";
  return run.error ? `${lead} ${run.error}` : lead;
}

export function ChannelChip({ channel }: { channel: AiChannel }) {
  return (
    <span className={styles.chip}>
      <span className={styles.dot} />
      {CHANNEL_LABEL[channel]}
    </span>
  );
}

interface ChannelButtonProps {
  channel: AiChannel;
  label: string;
  onRun: (channel: AiChannel) => void;
  disabled?: boolean;
  /** Channels that cannot run this task, with the reason shown in the menu. */
  unavailable?: Partial<Record<AiChannel, string>>;
  /** `impact` when the run redoes work that already exists (docs/ux-ui-design-rules.md, rule 6). */
  variant?: "run" | "impact";
  testId: string;
}

/**
 * "▶ <label> (<kênh>)" with ▾ beside it: the main part runs on the step's channel from Settings,
 * the menu runs this once on another channel without changing the setting.
 */
export function ChannelButton({ channel, label, onRun, disabled, unavailable = {}, variant = "run", testId }: ChannelButtonProps) {
  const [menu, setMenu] = useState(false);
  const wrap = useRef<HTMLDivElement>(null);
  useEffect(() => {
    if (!menu) return;
    function close(e: MouseEvent) {
      if (!wrap.current?.contains(e.target as Node)) setMenu(false);
    }
    function esc(e: KeyboardEvent) {
      if (e.key === "Escape") {
        e.stopPropagation();
        setMenu(false);
      }
    }
    document.addEventListener("mousedown", close);
    document.addEventListener("keydown", esc, true);
    return () => {
      document.removeEventListener("mousedown", close);
      document.removeEventListener("keydown", esc, true);
    };
  }, [menu]);
  const main = unavailable[channel] ? CHANNELS.find((c) => !unavailable[c]) ?? channel : channel;
  return (
    <div className={styles.split} ref={wrap}>
      <Button variant={variant} onClick={() => onRun(main)} disabled={disabled} data-testid={testId}>
        ▶ {label} ({CHANNEL_LABEL[main]})
      </Button>
      <Button
        variant={variant}
        onClick={() => setMenu((m) => !m)}
        disabled={disabled}
        aria-haspopup="menu"
        aria-expanded={menu}
        aria-label="Chạy bằng kênh khác"
        data-testid={`${testId}-more`}
      >
        ▾
      </Button>
      {menu && (
        <div className={styles.menu} role="menu">
          <span className={styles.menuHint}>Chỉ cho lần chạy này, không đổi Cài đặt</span>
          {CHANNELS.map((c) => (
            <button
              key={c}
              type="button"
              role="menuitem"
              className={styles.menuItem}
              disabled={!!unavailable[c]}
              title={unavailable[c]}
              onClick={() => {
                setMenu(false);
                onRun(c);
              }}
              data-testid={`${testId}-${c}`}
            >
              <ChannelChip channel={c} />
              {unavailable[c] ?? CHANNEL_HINT[c]}
            </button>
          ))}
        </div>
      )}
    </div>
  );
}

/** An apply of the Creator's own choice among the preview's items, in place of "Áp dụng kết quả". */
export interface ApplyOverride {
  /** The button's text ("Áp dụng 7 thay đổi"). */
  label: string;
  /** The button cannot be pressed (nothing is chosen). */
  disabled?: boolean;
  /**
   * Applies what the Creator chose on the ready run; a thrown error stays in the dialog. The run is
   * not applied through the generic route, and the run is never applied on its own under auto-apply.
   */
  onApply: (run: AiRun) => Promise<void>;
}

interface AiRunDialogProps {
  open: boolean;
  onClose: () => void;
  /** Names the item and the task ("Viết shot cho VP-001"); also names the extension queue item. */
  title: string;
  /**
   * The path of the step request this action sends (`/v1/projects/p1/storyboard/units/VP-001/generate`):
   * the key of its run, known before the note is written. It must be the path `describe` returns.
   */
  runPath: string;
  /** Builds the step's own AI request with the note, without sending it (`describeAiRequest`). */
  describe: (note: string) => Promise<ExternalRequest>;
  /** The action takes no note: the form shows only the impact. */
  noNote?: boolean;
  /** The text the note box starts with when the dialog opens on the note form. */
  initialNote?: string;
  /** What applying changes for the rest of the step, shown under the note. */
  impact?: ReactNode;
  /** Shows what applying would store; without it the preview is shown as JSON. */
  renderPreview?: (preview: unknown) => ReactNode;
  /** The screen loads what an applied run stored; `state` is what the step's request answered. */
  onApplied: (state: unknown) => void | Promise<void>;
  /** Called after the Creator dropped the run ("Bỏ lượt này") and the server cancelled it. */
  onDropped?: () => void;
  /**
   * Shows a run's structured `error_detail`, with the actions that follow it, in place of the plain
   * error text; a run without `error_detail` keeps the plain text.
   */
  renderError?: (run: AiRun) => ReactNode;
  /**
   * Starts the first run at once on this channel, without showing the note form (a queue of runs);
   * an action that already has an open run shows that run instead.
   */
  autoChannel?: AiChannel;
  /**
   * Called once the run was applied or dropped, in place of closing the dialog after an apply, so a
   * queue can open the next run. Closing the dialog without either does not call it.
   */
  onSettled?: () => void;
  /**
   * Under auto-apply, a run whose reply could not be read is kept open instead of dropped, so its
   * error can be acted on later; the dialog then calls `onKeptUnreadable` when given (a queue moves
   * on) and otherwise shows the error and waits for the Creator. A run that got no reply is still
   * dropped.
   */
  keepUnreadable?: boolean;
  /** Called under auto-apply once a run that could not be read was kept open (see `keepUnreadable`). */
  onKeptUnreadable?: () => void;
  /**
   * Called when a ready run is about to be applied. It returns the reply the run is read again with
   * before the apply (the Creator's choice among the preview's items), or null to apply the reply as
   * it is. A reply that is then not `ready` stops the apply and its reason is shown.
   */
  replyBeforeApply?: (run: AiRun) => string | null;
  /** Replaces the apply button and the generic apply with the Creator's chosen subset of the preview. */
  applyOverride?: ApplyOverride;
  testId: string;
}

/** The preview as indented JSON, for an action with no preview of its own. */
function JsonPreview({ preview }: { preview: unknown }) {
  return (
    <pre className={`${styles.prompt} ${styles.preview}`} data-testid="ai-run-preview">
      {JSON.stringify(preview, null, 2)}
    </pre>
  );
}

/**
 * One AI action of a step in one modal (docs/ux-ui-design-rules.md, rule 4; ADR-0052). Before a
 * run: the note and the impact, and "▶ Chạy AI" on the step's channel with ▾ for another. During
 * and after it: where it stands, the prompt (to copy), the reply (pasted here on the manual channel,
 * or filled in by the system's model or the extension), what applying would store, and "Áp dụng
 * kết quả". Closing the dialog does not stop the run; the pill next to the action's button opens it
 * again. Needs an `AiRunsProvider` above it.
 */
export function AiRunDialog({
  open,
  onClose,
  title,
  runPath,
  describe,
  noNote = false,
  initialNote = "",
  impact,
  renderPreview,
  onApplied,
  onDropped,
  renderError,
  autoChannel,
  onSettled,
  keepUnreadable = false,
  onKeptUnreadable,
  replyBeforeApply,
  applyOverride,
  testId,
}: AiRunDialogProps) {
  const ai = useAiRuns();
  const current = ai.runs[runPath];
  const [composing, setComposing] = useState(true);
  const [note, setNote] = useState("");
  const [reply, setReply] = useState("");
  const [tab, setTab] = useState<"prompt" | "reply">("reply");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  /** The AI command that holds the part when a run was refused as busy; the Creator can stop it. */
  const [holder, setHolder] = useState<RunningWork | null>(null);
  const [notice, setNotice] = useState<string | null>(null);
  const [lastChannel, setLastChannel] = useState<AiChannel | null>(null);
  const [provider, setProvider] = useState<string>(DEFAULT_PROVIDER);
  const [starting, setStarting] = useState(autoChannel !== undefined);
  const autoStarted = useRef(false);
  /** Runs this dialog already applied or skipped on its own, so each is handled once. */
  const autoHandled = useRef(new Set<string>());

  // Opening shows the open run if there is one, else the note form.
  useEffect(() => {
    if (!open) return;
    const showRun = isOpen(current);
    setComposing(!showRun);
    setNote(initialNote);
    setHolder(null);
    setNotice(null);
    setProvider(DEFAULT_PROVIDER);
    setError(null);
    setReply(current?.reply ?? "");
    setTab(showRun && current.channel === "manual" && current.status === "waiting" ? "prompt" : "reply");
    // Only on opening; later changes of the run are followed below.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [open]);

  // With an auto channel the first run starts on opening, unless the action already has an open run.
  // An open run that waits on the extension without an item of this page is queued again, so it
  // does not wait for an item the extension no longer holds (the extension keeps one item per prompt).
  useEffect(() => {
    if (!open || autoChannel === undefined || autoStarted.current) return;
    autoStarted.current = true;
    if (isOpen(current)) {
      if (current.channel === "extension" && current.status === "waiting" && !ai.queueItems[current.id]) {
        ai.requeue(current)
          .catch((err: unknown) => setError(reasonOf(err)))
          .finally(() => setStarting(false));
        return;
      }
      setStarting(false);
      return;
    }
    void run(autoChannel).finally(() => setStarting(false));
    // Only on opening.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [open]);

  // A reply that arrives from the model or the extension fills the reply box.
  useEffect(() => {
    if (current?.reply && current.status !== "waiting") setReply(current.reply);
  }, [current?.reply, current?.status]);

  // A structured error the server reports for the run replaces a message the page showed on its own.
  useEffect(() => {
    if (current?.error_detail) setError(null);
  }, [current?.error_detail]);

  // With "Tự áp dụng kết quả AI" on in the extension, a finished run of the system's model or the
  // extension is applied without the Creator pressing the button; a run that failed, cannot be read
  // or cannot be applied is dropped without storing anything, and why is noted for the notice next to
  // the action's button. Either way the dialog moves on. With keepUnreadable, a run that cannot be
  // read stays open: a queue moves on, a lone dialog shows it.
  useEffect(() => {
    if (!open || !ai.queue.autoApply || applyOverride || composing || busy || !current || current.channel === "manual") return;
    if (autoHandled.current.has(current.id)) return;
    if (current.status === "ready") {
      autoHandled.current.add(current.id);
      void apply(true);
    } else if (current.status === "unreadable" && keepUnreadable) {
      autoHandled.current.add(current.id);
      onKeptUnreadable?.();
    } else if (current.status === "unreadable" || current.status === "failed") {
      autoHandled.current.add(current.id);
      void skip(false, droppedReason(current));
    }
    // apply and skip read the current run when they are called.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [open, ai.queue.autoApply, composing, busy, current?.id, current?.status, current?.channel]);

  /** Moves on after a run was applied or dropped: the queue opens the next run, or the dialog closes. */
  function settle() {
    if (onSettled) onSettled();
    else onClose();
  }

  async function run(channel: AiChannel) {
    setBusy(true);
    setError(null);
    setHolder(null);
    setNotice(null);
    setLastChannel(channel);
    try {
      const r = await ai.start(await describe(note.trim()), channel, title, (provider || null) as AiBridgeProvider | null);
      setComposing(false);
      setReply("");
      setTab(r.channel === "manual" ? "prompt" : "reply");
    } catch (err) {
      setComposing(false);
      setError(reasonOf(err));
      if (err instanceof ApiError && err.code === "unit_running" && err.running) setHolder(err.running);
    } finally {
      setBusy(false);
    }
  }

  async function read() {
    if (!current) return;
    setBusy(true);
    setError(null);
    try {
      ai.put(await replyAiRun(ai.service, ai.projectId, current.id, reply));
    } catch (err) {
      setError(reasonOf(err));
    } finally {
      setBusy(false);
    }
  }

  /** Applies the run; on its own (`auto`) a refused apply drops the run and moves on instead of stopping. */
  async function apply(auto = false) {
    if (!current) return;
    setBusy(true);
    setError(null);
    try {
      if (applyOverride) {
        await applyOverride.onApply(current);
        await ai.refresh().catch(() => undefined);
        settle();
        return;
      }
      const edited = replyBeforeApply?.(current) ?? null;
      if (edited !== null) {
        const reread = await replyAiRun(ai.service, ai.projectId, current.id, edited);
        ai.put(reread);
        if (reread.status !== "ready") throw new Error(reread.error || "Câu trả lời đã chọn chưa dùng được.");
      }
      const out = await applyAiRun(ai.service, ai.projectId, current.id);
      ai.put(out.run);
      await onApplied(out.state);
      settle();
    } catch (err) {
      if (auto) {
        await skip(true, `Không áp dụng được kết quả AI nên chưa lưu gì. ${reasonOf(err)}`);
        return;
      }
      setError(reasonOf(err));
      await ai.refresh().catch(() => undefined);
    } finally {
      setBusy(false);
    }
  }

  /**
   * Drops a run the dialog cannot use on its own and moves on, storing nothing; `reason` is noted for
   * the notice next to the action's button. A drop the server refuses still moves on: the run stays
   * as it is and the Creator can open it from its pill.
   */
  async function skip(holdingBusy: boolean, reason: string) {
    if (!current) return;
    if (!holdingBusy) setBusy(true);
    try {
      ai.put(await cancelAiRun(ai.service, ai.projectId, current.id));
      ai.noteDropped(current.path, reason);
      onDropped?.();
    } catch {
      await ai.refresh().catch(() => undefined);
    } finally {
      if (!holdingBusy) setBusy(false);
    }
    settle();
  }

  async function drop() {
    if (!current) return;
    setBusy(true);
    try {
      const { stopped, ...run } = await cancelAiRun(ai.service, ai.projectId, current.id);
      ai.put(run);
      setNotice(stopNotice(stopped));
      setComposing(true);
      onDropped?.();
      onSettled?.();
    } catch (err) {
      setError(reasonOf(err));
    } finally {
      setBusy(false);
    }
  }

  /** Stops the command that holds the part; the Creator runs again by hand. */
  async function stopHolder() {
    if (!holder) return;
    setBusy(true);
    try {
      let stopped: boolean | undefined;
      if (holder.run_id) {
        const out = await cancelAiRun(ai.service, ai.projectId, holder.run_id);
        stopped = out.stopped;
        await ai.refresh().catch(() => undefined);
      } else {
        stopped = (await cancelRunningWork(ai.projectId, holder)).stopped;
      }
      if (stopped === false) {
        setNotice(stopNotice(stopped));
      } else {
        setHolder(null);
        setError(null);
        setNotice("Đã dừng lượt đó. Bấm Chạy AI để chạy lại.");
      }
    } catch (err) {
      setError(reasonOf(err));
      setHolder(null);
    } finally {
      setBusy(false);
    }
  }

  const showRun = !composing && !!current && current.status !== "cancelled";
  const queueItemId = current ? ai.queueItems[current.id] : undefined;
  const queueItem = queueItemId ? ai.queue.items[queueItemId] : undefined;
  const st = current ? statusOf(current) : null;
  const canEditReply = !!current && ["waiting", "unreadable", "failed", "ready"].includes(current.status) && current.status !== "running";
  const replyChanged = !!current && reply.trim() !== "" && reply.trim() !== current.reply.trim();
  const others = CHANNELS.filter((c) => c !== (current?.channel ?? lastChannel));

  const footer = showRun ? (
    <>
      <Button variant="ghost" onClick={onClose} data-testid={`${testId}-done`}>
        Đóng
      </Button>
      {current.status !== "applied" && (
        <Button variant="ghost" onClick={() => void drop()} disabled={busy} data-testid={`${testId}-drop`}>
          {current.status === "running" ? "Dừng lượt này" : "Bỏ lượt này"}
        </Button>
      )}
      <Button
        variant="ghost"
        onClick={() => {
          setComposing(true);
          setError(null);
        }}
        disabled={busy}
        data-testid={`${testId}-again`}
      >
        Chạy lại…
      </Button>
      {(current.status === "waiting" || current.status === "unreadable" || current.status === "failed" || replyChanged) &&
      current.status !== "running" ? (
        <Button
          variant="primary"
          onClick={() => void read()}
          disabled={busy || reply.trim() === ""}
          data-testid={`${testId}-read`}
        >
          {busy ? "Đang đọc…" : "Đọc kết quả"}
        </Button>
      ) : (
        <Button
          variant="primary"
          onClick={() => void apply()}
          disabled={busy || current.status !== "ready" || applyOverride?.disabled === true}
          data-testid={`${testId}-apply`}
        >
          {busy ? "Đang áp dụng…" : (applyOverride?.label ?? "Áp dụng kết quả")}
        </Button>
      )}
    </>
  ) : (
    <>
      <Button variant="ghost" onClick={onClose} data-testid={`${testId}-cancel`}>
        Huỷ
      </Button>
      <ChannelButton channel={ai.defaultChannel} label="Chạy AI" onRun={(c) => void run(c)} disabled={busy} testId={`${testId}-run`} />
    </>
  );

  return (
    <Dialog open={open} onClose={onClose} title={title} size="full" hasInput testId={testId} footer={footer}>
      {!showRun && starting && (
        <p className={styles.previewSub} role="status" data-testid={`${testId}-starting`}>
          Đang bắt đầu lượt chạy AI…
        </p>
      )}
      {!showRun && !starting && (
        <>
          {!noNote && (
            <FormField label="Ghi chú cho AI (không bắt buộc)">
              <TextArea
                value={note}
                onChange={(e) => setNote(e.target.value)}
                rows={4}
                placeholder="Viết điều chưa ổn và muốn đổi thế nào"
                data-testid={`${testId}-note`}
              />
            </FormField>
          )}
          {ai.queue.available && ai.queue.providers.length > 0 && (
            <FormField label="AI chạy khi dùng kênh Extension">
              <Dropdown
                aria-label="AI chạy khi dùng kênh Extension"
                value={provider}
                onChange={setProvider}
                data-testid={`${testId}-provider`}
                options={[
                  {
                    value: DEFAULT_PROVIDER,
                    label: ai.queue.defaultProvider
                      ? `Mặc định của extension (${providerName(ai.queue.defaultProvider)})`
                      : "Mặc định của extension",
                  },
                  ...ai.queue.providers.map((id) => ({ value: id, label: providerName(id) })),
                ]}
              />
            </FormField>
          )}
          {impact}
          <p className={styles.previewSub}>
            Kết quả chỉ được lưu khi bạn bấm “Áp dụng kết quả” sau khi xem. Đóng hộp thoại không huỷ lượt chạy.
          </p>
          {error && (
            <div className={styles.alert} role="alert" data-testid={`${testId}-error`}>
              <span>{holder ? `Đang có lượt AI khác chạy phần này từ ${startedAt(holder.started_at)}.` : error}</span>
              {holder && (
                <div className={styles.row}>
                  <Button variant="ghost" onClick={() => void stopHolder()} disabled={busy} data-testid={`${testId}-stop-holder`}>
                    {busy ? "Đang dừng…" : "Dừng lượt đó"}
                  </Button>
                </div>
              )}
            </div>
          )}
          {notice && (
            <p className={styles.previewSub} role="status" data-testid={`${testId}-notice`}>
              {notice}
            </p>
          )}
        </>
      )}
      {showRun && st && (
        <div className={styles.section}>
          <div className={`${styles.status} ${styles[st.tone === "run" ? "running" : st.tone]}`} role="status" data-testid={`${testId}-status`}>
            <span className={styles.dot} />
            {st.text}
            <ChannelChip channel={current.channel} />
            {queueItem && queueItem.state === "running" && queueItem.stage && (
              <span className={styles.previewSub}>
                {queueItem.provider} · {queueItem.stage}
              </span>
            )}
          </div>
          {!error && current.error_detail && renderError ? (
            renderError(current)
          ) : (error || current.error || queueItem?.error) && (
            <div className={styles.alert} role="alert" data-testid={`${testId}-error`}>
              <span>{error || current.error || queueItem?.error}</span>
              {(current.status === "failed" || (queueItem?.state === "failed" && current.status === "waiting") || error) && (
                <div className={styles.row}>
                  {others.map((c) => (
                    <Button key={c} variant="ghost" onClick={() => void run(c)} disabled={busy} data-testid={`${testId}-switch-${c}`}>
                      Chuyển sang {CHANNEL_LABEL[c]}
                    </Button>
                  ))}
                </div>
              )}
            </div>
          )}
          <div className={styles.tabs} role="tablist">
            <button type="button" role="tab" className={styles.tab} aria-selected={tab === "prompt"} onClick={() => setTab("prompt")} data-testid={`${testId}-tab-prompt`}>
              Prompt
            </button>
            <button type="button" role="tab" className={styles.tab} aria-selected={tab === "reply"} onClick={() => setTab("reply")} data-testid={`${testId}-tab-reply`}>
              Kết quả
            </button>
          </div>
          {tab === "prompt" ? (
            <div className={styles.section}>
              <CopyBox text={current.prompt} what="prompt" copyTestId={`${testId}-copy`}>
                <pre className={styles.prompt} data-testid={`${testId}-prompt`}>
                  {current.prompt}
                </pre>
              </CopyBox>
              {current.channel === "manual" && (
                <p className={styles.previewSub}>
                  Chép prompt sang AI bạn dùng, rồi dán toàn bộ câu trả lời vào tab Kết quả.
                </p>
              )}
            </div>
          ) : (
            <div className={styles.section}>
              {current.status === "ready" &&
                !replyChanged &&
                (renderPreview ? renderPreview(current.preview) : <JsonPreview preview={current.preview} />)}
              <FormField label={current.status === "ready" ? "Câu trả lời của AI (sửa được, rồi bấm Đọc kết quả)" : "Câu trả lời của AI"}>
                <TextArea
                  className={styles.reply}
                  value={reply}
                  onChange={(e) => setReply(e.target.value)}
                  readOnly={!canEditReply}
                  placeholder={
                    current.status === "running" || (current.status === "waiting" && current.channel === "extension")
                      ? "Câu trả lời sẽ tự hiện ở đây…"
                      : "Dán toàn bộ câu trả lời vào đây"
                  }
                  aria-label="Câu trả lời của AI"
                  data-testid={`${testId}-reply`}
                />
              </FormField>
            </div>
          )}
        </div>
      )}
    </Dialog>
  );
}

interface AiRunPillProps {
  /** The same `runPath` as the action's `AiRunDialog`. */
  runPath: string;
  onOpen: () => void;
  testId: string;
}

/**
 * Where the open run of an action stands, next to its button; a click opens its dialog again. With no
 * open run, a run that auto-apply dropped shows why in a small notice here instead.
 */
export function AiRunPill({ runPath, onOpen, testId }: AiRunPillProps) {
  const { runs, dropped, clearDropped } = useAiRuns();
  const run = runs[runPath];
  if (!isOpen(run)) {
    return (
      <AiRunDroppedNotice
        reason={dropped[runPath] ?? null}
        onRetry={() => {
          clearDropped(runPath);
          onOpen();
        }}
        onClose={() => clearDropped(runPath)}
        testId={`${testId}-dropped`}
      />
    );
  }
  const st = statusOf(run);
  return (
    <button
      type="button"
      className={`${styles.pill} ${styles[st.tone === "run" ? "running" : st.tone]}`}
      onClick={onOpen}
      title="Mở lượt chạy AI"
      data-testid={testId}
    >
      <span className={styles.dot} />
      {st.text} · {CHANNEL_LABEL[run.channel]}
    </button>
  );
}

interface AiRunDroppedNoticeProps {
  /** Why the run was dropped; null hides the notice. */
  reason: string | null;
  onRetry: () => void;
  onClose: () => void;
  testId: string;
}

/** A small banner that says a run was dropped without storing anything, and why; it slides in and out. */
function AiRunDroppedNotice({ reason, onRetry, onClose, testId }: AiRunDroppedNoticeProps) {
  // The last reason stays on screen while the notice slides out after it was cleared.
  const [shown, setShown] = useState(reason);
  if (reason !== null && reason !== shown) setShown(reason);
  const { mounted, closing } = usePresence(reason !== null);
  if (!mounted || shown === null) return null;
  return (
    <div
      className={`${styles.dropped} ${closing ? glass.revealOut : glass.reveal}`}
      role="alert"
      data-testid={testId}
    >
      <span className={styles.droppedText}>{shown}</span>
      <span className={styles.droppedActions}>
        <Button variant="ghost" onClick={onRetry} data-testid={`${testId}-retry`}>
          Chạy lại
        </Button>
        <button
          type="button"
          className={styles.droppedClose}
          onClick={onClose}
          aria-label="Đóng thông báo"
          title="Đóng thông báo"
          data-testid={`${testId}-close`}
        >
          ×
        </button>
      </span>
    </div>
  );
}
