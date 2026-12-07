import { PauseCircle } from "lucide-react";
import { Button } from "@/components/ui";
import type { TranslateFn } from "@/models/conversations";
import type { RoomHold } from "@/api/tasks";
import styles from "./RoomTaskPanel.module.css";

type RoomHoldBannerProps = {
  hold: RoomHold;
  resuming: boolean;
  error: string;
  locale?: string;
  t: TranslateFn;
  onResume: () => void;
};

/** Always-visible strip so a paused room cannot hide behind a collapsed side panel. */
export function RoomHoldBanner({ hold, resuming, error, locale, t, onResume }: RoomHoldBannerProps) {
  return (
    <section className={styles.holdBanner} aria-label={t("roomHoldTitle")}>
      <PauseCircle className={styles.holdBannerIcon} aria-hidden="true" />
      <div className={styles.holdBannerText}>
        <strong>{t("roomHoldTitle")}</strong>
        <span>{hold.reason === "stopped" ? t("roomHoldStoppedHint") : t("roomHoldPausedHint")}</span>
        {hold.at ? (
          <time dateTime={hold.at}>
            {t("roomHoldSince")} {new Date(hold.at).toLocaleString(locale)}
          </time>
        ) : null}
        {error ? (
          <span className={styles.holdBannerError} role="alert">
            {t("roomHoldResumeFailed")} {error}
          </span>
        ) : null}
      </div>
      <Button variant="secondaryGray" size="sm" disabled={resuming} onClick={onResume} aria-label={t("roomHoldResume")}>
        {resuming ? t("roomHoldResuming") : t("roomHoldResume")}
      </Button>
    </section>
  );
}
