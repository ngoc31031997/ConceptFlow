import { useState } from "react";
import { cancelAiRun } from "../../api/client";
import { useAiRuns } from "../airun/AiRunsContext";
import type { RunQueue, RunQueueSession } from "./RunQueue";

/** What a queue's card says after "Dừng": a plain notice, or an error. */
export interface RunQueueNotice {
  tone: "ok" | "error";
  text: string;
}

/** The words a queue's stop notices use for its items. */
export interface RunQueueStopWords {
  /** The kind of item, as in "Đã dừng ở <item> 3/33 · …" ("tài sản", "vấn đề"). */
  item: string;
  /** The sentence saying what the runs already applied left stored. */
  kept: string;
  /** Where the item's status pill is, as in "mở nó ở nút trạng thái <pill>". */
  pill: string;
}

/** The "Dừng" of a run queue's card, with what the card shows while and after it stops. */
export interface RunQueueStop {
  /** The session being stopped while its run is cancelled; null otherwise. */
  stopping: RunQueueSession | null;
  notice: RunQueueNotice | null;
  setNotice: (notice: RunQueueNotice | null) => void;
  stop: () => Promise<void>;
}

/** Where a queue stands, as "3/33 · <item id>". */
export function queuePlace(session: RunQueueSession): string {
  return `${session.total - session.rest.length}/${session.total} · ${session.itemId}`;
}

/**
 * Stops a run queue from its card: ends the queue at once, then cancels the current item's run while it
 * still runs or waits for its reply, so no reply lands after "Dừng". A run that already has its reply is
 * left for the Creator to open from the item's pill. runPathOf gives the run path of an item.
 */
export function useRunQueueStop(
  queue: RunQueue | null,
  runPathOf: (itemId: string) => string,
  words: RunQueueStopWords,
): RunQueueStop {
  const ai = useAiRuns();
  const [stopping, setStopping] = useState<RunQueueSession | null>(null);
  const [notice, setNotice] = useState<RunQueueNotice | null>(null);

  async function stop() {
    const session = queue?.session ?? null;
    if (!queue || !session) return;
    const run = ai.runs[runPathOf(session.itemId)];
    queue.stop();
    const where = `Đã dừng ở ${words.item} ${queuePlace(session)}. ${words.kept}`;
    if (!run || (run.status !== "running" && run.status !== "waiting")) {
      setNotice({
        tone: "ok",
        text:
          run?.status === "ready" || run?.status === "unreadable"
            ? `${where} Lượt AI của ${session.itemId} chưa áp dụng; mở nó ở nút trạng thái ${words.pill}.`
            : where,
      });
      return;
    }
    setStopping(session);
    try {
      const { stopped, ...cancelled } = await cancelAiRun(ai.service, ai.projectId, run.id);
      ai.put(cancelled);
      setNotice(
        stopped === false
          ? {
              tone: "error",
              text: `Lượt AI của ${session.itemId} chưa dừng hẳn sau thời gian chờ. Đợi vài giây rồi xem lại.`,
            }
          : { tone: "ok", text: `${where} Lượt AI của ${session.itemId} đã huỷ.` },
      );
    } catch (err) {
      setNotice({
        tone: "error",
        text: `Không huỷ được lượt AI của ${session.itemId}: ${err instanceof Error ? err.message : "lỗi không rõ"}`,
      });
    } finally {
      setStopping(null);
    }
  }

  return { stopping, notice, setNotice, stop };
}
