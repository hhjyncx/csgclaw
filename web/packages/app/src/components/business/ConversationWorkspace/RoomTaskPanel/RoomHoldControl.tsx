import { Pause, Play } from "lucide-react";
import { IconButton, Tooltip } from "@/components/ui";
import type { TranslateFn } from "@/models/conversations";

type RoomHoldControlProps = {
  held: boolean;
  busy: boolean;
  t: TranslateFn;
  onToggle: () => void;
};

/** Header control that pauses or resumes every task in a collaboration room. */
export function RoomHoldControl({ held, busy, t, onToggle }: RoomHoldControlProps) {
  const label = held ? t("roomHoldResume") : t("roomHoldPause");
  return (
    <Tooltip content={label} contentProps={{ side: "bottom" }}>
      <IconButton
        icon={held ? <Play /> : <Pause />}
        iconSize={18}
        markClassName="icon-button-mark"
        className="icon-button"
        size="lg"
        variant="secondaryGray"
        label={label}
        active={held}
        aria-pressed={held}
        disabled={busy}
        onClick={(event) => {
          event.preventDefault();
          event.stopPropagation();
          onToggle();
        }}
      />
    </Tooltip>
  );
}
