package config

import "testing"

func TestResumeAfterRestart(t *testing.T) {
	tests := []struct {
		value string
		want  string
	}{
		{"", ResumeAfterRestartAsk},
		{"ask", ResumeAfterRestartAsk},
		{"ASK", ResumeAfterRestartAsk},
		{"auto", ResumeAfterRestartAuto},
		{" Auto ", ResumeAfterRestartAuto},
		{"never", ResumeAfterRestartNever},
		{"sometimes", ResumeAfterRestartAsk},
	}
	for _, test := range tests {
		t.Run(test.value, func(t *testing.T) {
			t.Setenv(ResumeAfterRestartEnv, test.value)
			if got := ResumeAfterRestart(); got != test.want {
				t.Fatalf("ResumeAfterRestart() = %q, want %q", got, test.want)
			}
		})
	}
}
