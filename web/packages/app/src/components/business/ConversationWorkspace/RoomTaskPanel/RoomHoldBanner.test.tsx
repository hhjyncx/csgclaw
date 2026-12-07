import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";
import { RoomHoldBanner } from "./RoomHoldBanner";
import type { RoomHold } from "@/api/tasks";
import type { TranslateFn } from "@/models/conversations";

const t = ((key: string) => key) as TranslateFn;
const hold: RoomHold = { reason: "paused", acted_by: "human", at: "2026-12-07T08:23:40Z" };

describe("RoomHoldBanner", () => {
  it("renders the paused notice and the resume action", async () => {
    const onResume = vi.fn();
    render(<RoomHoldBanner hold={hold} resuming={false} error="" locale="en" t={t} onResume={onResume} />);
    expect(screen.getByLabelText("roomHoldTitle")).toBeTruthy();
    expect(screen.getByText("roomHoldPausedHint")).toBeTruthy();
    await userEvent.click(screen.getByRole("button", { name: "roomHoldResume" }));
    expect(onResume).toHaveBeenCalledTimes(1);
  });

  it("shows the stopped hint and the resume failure", () => {
    render(
      <RoomHoldBanner
        hold={{ ...hold, reason: "stopped", at: "" }}
        resuming={false}
        error="boom"
        locale="en"
        t={t}
        onResume={() => {}}
      />,
    );
    expect(screen.getByText("roomHoldStoppedHint")).toBeTruthy();
    expect(screen.getByRole("alert").textContent).toContain("boom");
  });
});
