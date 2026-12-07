package config

import (
	"os"
	"strings"
)

// ResumeAfterRestartEnv selects what happens to room tasks that were running
// when the service restarted. It is read at startup only, so a restart is
// required to change the behavior of recovery.
const ResumeAfterRestartEnv = "CSGCLAW_RESUME_AFTER_RESTART"

const (
	// ResumeAfterRestartAsk requires a human to resume a held room before the
	// manager may recover interrupted tasks. This is the product default.
	ResumeAfterRestartAsk = "ask"
	// ResumeAfterRestartAuto keeps the historical behavior: the manager is
	// notified and continues without a human decision.
	ResumeAfterRestartAuto = "auto"
	// ResumeAfterRestartNever never recovers automatically; the room stays held
	// until a human resumes it.
	ResumeAfterRestartNever = "never"
)

// ResumeAfterRestart returns the configured restart policy, defaulting to ask.
func ResumeAfterRestart() string {
	switch v := strings.ToLower(strings.TrimSpace(os.Getenv(ResumeAfterRestartEnv))); v {
	case ResumeAfterRestartAuto, ResumeAfterRestartNever:
		return v
	default:
		return ResumeAfterRestartAsk
	}
}
