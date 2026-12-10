import { useEffect, useState } from "react";
import { readTextFile } from "../../api/client";
import { visualErrorText } from "../../hooks/useVisualConcept";
import researchStyles from "../research/research.module.css";
import { Button, CopyBox, Dialog } from "../ui";
import { VideoPlayer } from "../VideoPlayer";
import styles from "./delivery.module.css";

/** A file opened for reading: how to show it, where it is and what to call it. */
export interface PreviewFile {
  kind: "video" | "image" | "text";
  url: string;
  name: string;
}

/** The text of a file, read when it is shown. */
function TextContent({ file }: { file: PreviewFile }) {
  const [text, setText] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    let cancelled = false;
    setText(null);
    setError(null);
    readTextFile(file.url).then(
      (body) => !cancelled && setText(body),
      (err) => !cancelled && setError(visualErrorText(err)),
    );
    return () => {
      cancelled = true;
    };
  }, [file.url]);

  if (error) {
    return (
      <p className={researchStyles.error} role="alert" data-testid="dl-file-error">
        Không đọc được file: {error}
      </p>
    );
  }
  if (text === null) {
    return (
      <p className={researchStyles.hint} role="status">
        Đang tải…
      </p>
    );
  }
  return (
    <CopyBox text={text} what={file.name} copyTestId="dl-file-copy">
      <pre className={styles.text} data-testid="dl-file-text">
        {text}
      </pre>
    </CopyBox>
  );
}

/** Shows one file read-only: a video, an image or a text. */
export function DeliveryFileDialog({ file, onClose }: { file: PreviewFile | null; onClose: () => void }) {
  return (
    <Dialog
      open={file !== null}
      onClose={onClose}
      title={file?.name ?? ""}
      size={file?.kind === "video" ? "xl" : "lg"}
      testId="dl-file-dialog"
      footer={
        <Button variant="ghost" onClick={onClose} data-testid="dl-file-close">
          Đóng
        </Button>
      }
    >
      {file?.kind === "video" && <VideoPlayer videoSrc={file.url} />}
      {file?.kind === "image" && <img className={styles.media} src={file.url} alt={file.name} />}
      {file?.kind === "text" && <TextContent file={file} />}
    </Dialog>
  );
}
