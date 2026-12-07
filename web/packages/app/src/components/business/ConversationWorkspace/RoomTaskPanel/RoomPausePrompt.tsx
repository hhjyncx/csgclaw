import { PauseCircle } from "lucide-react";
import { Button } from "@/components/ui";
import type { TranslateFn } from "@/models/conversations";
import styles from "./RoomTaskPanel.module.css";

type RoomPausePromptProps = {
  pausing: boolean;
  error: string;
  t: TranslateFn;
  onPause: () => void;
};

/** Always-visible entry point so a human can pause the room without composing a message. */
export function RoomPausePrompt({ pausing, error, t, onPause }: RoomPausePromptProps) {
  return (
    <section className={styles.pausePrompt} aria-label={t("roomHoldPause")}>
      <PauseCircle className={styles.holdBannerIcon} aria-hidden="true" />
      <div className={styles.holdBannerText}>
        <span>{t("roomHoldPauseHint")}</span>
        {error ? (
          <span className={styles.holdBannerError} role="alert">
            {t("roomHoldPauseFailed")} {error}
          </span>
        ) : null}
      </div>
      <Button variant="ghost" size="sm" disabled={pausing} onClick={onPause} aria-label={t("roomHoldPause")}>
        {pausing ? t("roomHoldPausing") : t("roomHoldPause")}
      </Button>
    </section>
  );
}
