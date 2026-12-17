import { createContext, useCallback, useContext, useEffect, useMemo, useRef, useState, type ReactNode } from "react";
import {
  aiRunReplyRequest,
  cancelAiRun,
  getAiChannelSetting,
  listAiRuns,
  startAiRun,
  type AiChannel,
  type AiRun,
  type AiRunService,
  type ExternalRequest,
} from "../../api/client";
import { useAiQueue, type AiQueue } from "../../hooks/useAiQueue";
import type { AiBridgeProvider } from "../../hooks/useAiBridge";
import { DEFAULT_AI_MODES } from "../../hooks/useQueuedExternalRun";

/** How often open runs are read back while one waits on the model or the extension. */
const POLL_MS = 2500;

/** A run that still waits for a reply or for the Creator to apply or drop it. */
export function isOpen(run: AiRun | undefined): run is AiRun {
  return !!run && ["waiting", "running", "ready", "unreadable", "failed"].includes(run.status);
}

/** What the AI run dialogs and pills of one step share. */
export interface AiRuns {
  service: AiRunService;
  projectId: string;
  /** The step's channel from Settings, until the Creator picks another for one run. */
  defaultChannel: AiChannel;
  /** The newest run of each AI action, by the path of the step request it replays. */
  runs: Record<string, AiRun>;
  /** The AI Bridge extension's queue, for runs on the extension channel. */
  queue: AiQueue;
  /** The extension queue item that carries each run, by run id. */
  queueItems: Record<string, string>;
  /**
   * Starts a run of the request; on the extension channel it also queues the prompt, on `provider`
   * when given, else on the extension's default. Rejects with the reason.
   */
  start: (request: ExternalRequest, channel: AiChannel, label: string, provider?: AiBridgeProvider | null) => Promise<AiRun>;
  /**
   * Puts a run that waits on the extension back in its queue, for a run whose item is gone (the
   * queue was cleared or the page reloaded). The extension holds one item per prompt, so a run
   * whose item is still there is not queued twice. Rejects with the reason.
   */
  requeue: (run: AiRun, provider?: AiBridgeProvider | null) => Promise<void>;
  /** Puts a run read back from the server in place. */
  put: (run: AiRun) => void;
  refresh: () => Promise<void>;
  /**
   * Why an action's run was dropped without the Creator pressing anything (auto-apply drops a run
   * that failed, could not be read or could not be applied), by run path. It stays until the Creator
   * closes the notice or a new run of that action starts.
   */
  dropped: Record<string, string>;
  /** Records why the run at `path` was dropped on its own. */
  noteDropped: (path: string, reason: string) => void;
  /** Forgets why the run at `path` was dropped. */
  clearDropped: (path: string) => void;
}

const AiRunsContext = createContext<AiRuns | null>(null);

/** The runs of the step the dialogs below it run in. */
export function useAiRuns(): AiRuns {
  const ctx = useContext(AiRunsContext);
  if (!ctx) throw new Error("useAiRuns needs an AiRunsProvider");
  return ctx;
}

interface AiRunsProviderProps {
  projectId: string;
  /** The step's id in Settings (`idea`, `visual_storyboard`…), whose channel the run buttons use. */
  step: string;
  /** The service that owns the step's AI routes. */
  service: AiRunService;
  children: ReactNode;
}

/**
 * Keeps the AI runs of one step (docs/contracts/ai-runs-v1.md): reads them on open and, while one
 * waits on the system's model or the extension, every few seconds, so a closed dialog's run keeps
 * going and its pill shows where it stands. A run on the extension channel is queued as a
 * fixed-prompt item whose answer the extension posts to the run's reply route.
 */
export function AiRunsProvider({ projectId, step, service, children }: AiRunsProviderProps) {
  const [runs, setRuns] = useState<Record<string, AiRun>>({});
  const [defaultChannel, setDefaultChannel] = useState<AiChannel>("api");
  const [queueItems, setQueueItems] = useState<Record<string, string>>({});
  const [dropped, setDropped] = useState<Record<string, string>>({});
  const alive = useRef(true);
  const runsNow = useRef(runs);
  runsNow.current = runs;
  const itemsNow = useRef(queueItems);
  itemsNow.current = queueItems;

  const put = useCallback((run: AiRun) => {
    setRuns((before) => ({ ...before, [run.path]: run }));
  }, []);

  const noteDropped = useCallback((path: string, reason: string) => {
    setDropped((before) => ({ ...before, [path]: reason }));
  }, []);

  const clearDropped = useCallback((path: string) => {
    setDropped((before) => {
      if (!(path in before)) return before;
      const next = { ...before };
      delete next[path];
      return next;
    });
  }, []);


  const refresh = useCallback(async () => {
    const list = await listAiRuns(service, projectId);
    if (!alive.current) return;
    const next: Record<string, AiRun> = {};
    for (const r of list) next[r.path] = r;
    setRuns(next);
  }, [service, projectId]);

  // An item that left the extension's queue unfinished (dropped or cleared in its popup) carries the
  // reply route of its run; the run still waiting on the extension is cancelled, so nothing waits
  // for an answer that will not come. A run that was queued again under another item is kept.
  const onItemCancelled = useCallback(
    (itemId: string, path: string) => {
      const run = Object.values(runsNow.current).find(
        (r) =>
          r.status === "waiting" &&
          r.channel === "extension" &&
          aiRunReplyRequest(service, projectId, r.id).path === path,
      );
      if (!run) return;
      const heldBy = itemsNow.current[run.id];
      if (heldBy && heldBy !== itemId) return;
      cancelAiRun(service, projectId, run.id).then(
        (out) => alive.current && put(out),
        () => alive.current && void refresh().catch(() => undefined),
      );
    },
    [service, projectId, put, refresh],
  );
  const queue = useAiQueue(undefined, onItemCancelled);

  useEffect(() => {
    alive.current = true;
    void refresh().catch(() => undefined);
    getAiChannelSetting().then(
      (s) => alive.current && setDefaultChannel(s.effective[step] ?? s.defaultChannel),
      () => undefined,
    );
    return () => {
      alive.current = false;
    };
  }, [refresh, step]);

  const waiting = Object.values(runs).some(
    (r) => r.status === "running" || (r.status === "waiting" && r.channel === "extension"),
  );
  useEffect(() => {
    if (!waiting) return;
    const timer = setInterval(() => void refresh().catch(() => undefined), POLL_MS);
    return () => clearInterval(timer);
  }, [waiting, refresh]);

  /** Queues the run's prompt on the extension (on `provider`, else its default) and follows its item. */
  const queueOnExtension = useCallback(
    async (run: AiRun, provider?: AiBridgeProvider | null) => {
      const outcome = await queue.add(
        {
          label: run.label,
          project: projectId,
          kind: "prompt",
          prompt: run.prompt,
          request: aiRunReplyRequest(service, projectId, run.id),
          modes: DEFAULT_AI_MODES,
          provider: provider ?? null,
        },
        { watch: true },
      );
      if (!outcome.ok) throw new Error(`Không đưa được prompt vào hàng đợi của extension: ${outcome.message}`);
      setQueueItems((before) => ({ ...before, [run.id]: outcome.itemId }));
    },
    [service, projectId, queue],
  );

  const start = useCallback(
    async (request: ExternalRequest, channel: AiChannel, label: string, provider?: AiBridgeProvider | null) => {
      if (channel === "extension" && !queue.available) {
        throw new Error(
          queue.outdated
            ? "Extension ConceptFlow AI Bridge đã cũ; cập nhật lên bản mới rồi chạy lại, hoặc chọn kênh khác."
            : "Chưa thấy extension ConceptFlow AI Bridge trên trình duyệt này. Cài và bật nó, hoặc chọn kênh khác.",
        );
      }
      const run = await startAiRun(service, projectId, { label, request, channel });
      put(run);
      clearDropped(run.path);
      if (channel === "extension") await queueOnExtension(run, provider);
      return run;
    },
    [service, projectId, put, clearDropped, queue, queueOnExtension],
  );

  const requeue = useCallback(
    (run: AiRun, provider?: AiBridgeProvider | null) => queueOnExtension(run, provider),
    [queueOnExtension],
  );

  const value = useMemo(
    () => ({
      service,
      projectId,
      defaultChannel,
      runs,
      queue,
      queueItems,
      start,
      requeue,
      put,
      refresh,
      dropped,
      noteDropped,
      clearDropped,
    }),
    [
      service,
      projectId,
      defaultChannel,
      runs,
      queue,
      queueItems,
      start,
      requeue,
      put,
      refresh,
      dropped,
      noteDropped,
      clearDropped,
    ],
  );
  return <AiRunsContext.Provider value={value}>{children}</AiRunsContext.Provider>;
}
