import type { ReactNode } from "react";
import type { AngleOption } from "../../api/client";
import styles from "../airun/AiRun.module.css";
import { FactTags } from "./FactTags";
import storyStyles from "./story.module.css";

/** The labelled fields of one angle, in the order the Creator reads them. */
export function AngleOptionBody({ option }: { option: Omit<AngleOption, "id"> }) {
  const rows: [string, string][] = [
    ["Góc kể", option.angle],
    ["Tình huống mở", option.hook],
    ["Đường dây", option.throughLine],
    ["Lời hứa", option.promise],
    ["Bước ngoặt", option.turn],
  ];
  return (
    <dl className={storyStyles.angleFields}>
      {rows.map(([label, value]) => (
        <div key={label} className={storyStyles.angleRow}>
          <dt>{label}</dt>
          <dd>{value.trim() || "(trống)"}</dd>
        </div>
      ))}
      {option.facts.length > 0 && (
        <div className={storyStyles.angleRow}>
          <dt>Dữ kiện</dt>
          <dd>
            <FactTags ids={option.facts} />
          </dd>
        </div>
      )}
    </dl>
  );
}

/** A proposed angle as a small card; `actions` sits under it (the card's "Chọn góc này"). */
export function AngleOptionCard({
  option,
  current,
  actions,
  testId,
}: {
  option: AngleOption;
  current?: boolean;
  actions?: ReactNode;
  testId: string;
}) {
  return (
    <li className={`${storyStyles.angleOption} ${current ? storyStyles.angleOptionOn : ""}`} data-testid={testId}>
      <div className={storyStyles.angleOptionHead}>
        <span className={storyStyles.beatName}>Phương án {option.id.toUpperCase()}</span>
        {current && <span className={storyStyles.stale}>Đang dùng</span>}
      </div>
      <AngleOptionBody option={option} />
      {actions}
    </li>
  );
}

interface AnglesPreview {
  angle_options?: Array<{
    id?: string;
    angle?: string;
    hook?: string;
    through_line?: string;
    promise?: string;
    turn?: string;
    facts?: string[] | null;
  }>;
}

/**
 * What applying an angles run would store: the two or three proposed angles in full. Nothing is
 * chosen here; the Creator picks one on the story card after applying.
 */
export function StoryAnglePreview({ preview }: { preview: unknown }) {
  const raw = (preview as AnglesPreview | null)?.angle_options;
  const options = Array.isArray(raw) ? raw : [];
  return (
    <div className={styles.preview} data-testid="ai-run-preview">
      <p className={styles.previewHead}>
        Áp dụng chỉ lưu các phương án dưới đây; góc đang chọn và việc duyệt câu chuyện không đổi. Bạn chọn một phương án ở thẻ Câu chuyện.
      </p>
      <ul className={storyStyles.angleOptions}>
        {options.map((o, i) => (
          <AngleOptionCard
            key={o.id ?? i}
            testId={`story-angle-preview-${i}`}
            option={{
              id: o.id ?? `a${i + 1}`,
              angle: o.angle ?? "",
              hook: o.hook ?? "",
              throughLine: o.through_line ?? "",
              promise: o.promise ?? "",
              turn: o.turn ?? "",
              facts: o.facts ?? [],
            }}
          />
        ))}
      </ul>
    </div>
  );
}
