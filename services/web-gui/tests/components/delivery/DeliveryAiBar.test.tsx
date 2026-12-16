import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import {
  deliveryMetadataAiPath,
  type AiChannel,
  type DeliveryState,
} from "../../../src/api/client";

type DialogProps = {
  open: boolean;
  testId: string;
  autoChannel?: AiChannel;
  onSettled?: () => void;
  onClose: () => void;
  onApplied: (state: unknown) => void | Promise<void>;
};

const h = vi.hoisted(() => ({ runs: {} as Record<string, unknown> }));

vi.mock("../../../src/components/airun/AiRunsContext", () => ({
  isOpen: () => false,
  useAiRuns: () => ({ defaultChannel: "api", runs: h.runs }),
}));

// The real dialog is covered by AiRunDialog.test.tsx; here it only exposes the props the bar gives it.
vi.mock("../../../src/components/airun/AiRunDialog", () => ({
  CHANNEL_LABEL: { api: "API", extension: "Extension", manual: "Thủ công" },
  AiRunPill: ({ testId }: { testId: string }) => <span data-testid={testId} />,
  AiRunDialog: (p: DialogProps) =>
    p.open ? (
      <div data-testid={p.testId} data-auto={p.autoChannel ?? ""}>
        <button onClick={() => void p.onApplied({})}>apply</button>
        <button onClick={() => p.onSettled?.()}>settle</button>
        <button onClick={p.onClose}>close</button>
      </div>
    ) : null,
}));

import { DeliveryAiBar } from "../../../src/components/delivery/DeliveryAiBar";

const state = {
  status: "draft",
  can_run: true,
  metadata_running: false,
  thumbnail_running: false,
  export: null,
  publications: [],
  document: { metadata: { title: "T" } },
} as unknown as DeliveryState;

function setup() {
  const delivery = { reload: vi.fn().mockResolvedValue(undefined) };
  render(
    <DeliveryAiBar delivery={delivery as never} state={state} projectId="p1" readOnly={false} />,
  );
  return delivery;
}

describe("DeliveryAiBar", () => {
  afterEach(cleanup);

  beforeEach(() => {
    h.runs = { [deliveryMetadataAiPath("p1")]: { channel: "extension" } };
  });

  it("has one AI button and the two status pills", () => {
    setup();
    expect(screen.getAllByRole("button")).toHaveLength(1);
    expect(screen.getByTestId("dl-ai-run")).toHaveTextContent("AI viết giúp");
    expect(screen.getByTestId("dl-ai-metadata-pill")).toBeInTheDocument();
    expect(screen.getByTestId("dl-ai-thumbnail-pill")).toBeInTheDocument();
  });

  it("opens the thumbnail dialog on the metadata run's channel once metadata was applied", async () => {
    const delivery = setup();
    fireEvent.click(screen.getByTestId("dl-ai-run"));
    expect(screen.queryByTestId("dl-ai-thumbnail-dialog")).not.toBeInTheDocument();
    fireEvent.click(screen.getByText("apply"));
    await vi.waitFor(() => expect(delivery.reload).toHaveBeenCalled());
    fireEvent.click(screen.getByText("settle"));
    expect(screen.queryByTestId("dl-ai-metadata-dialog")).not.toBeInTheDocument();
    expect(screen.getByTestId("dl-ai-thumbnail-dialog")).toHaveAttribute("data-auto", "extension");
  });

  it("does not open the thumbnail dialog when the metadata run was dropped", () => {
    setup();
    fireEvent.click(screen.getByTestId("dl-ai-run"));
    fireEvent.click(screen.getByText("settle"));
    expect(screen.queryByTestId("dl-ai-metadata-dialog")).not.toBeInTheDocument();
    expect(screen.queryByTestId("dl-ai-thumbnail-dialog")).not.toBeInTheDocument();
  });

  it("does not open the thumbnail dialog when the metadata dialog was only closed", () => {
    setup();
    fireEvent.click(screen.getByTestId("dl-ai-run"));
    fireEvent.click(screen.getByText("close"));
    expect(screen.queryByTestId("dl-ai-thumbnail-dialog")).not.toBeInTheDocument();
  });
});
