package llm

import (
	"strings"
	"testing"
)

func TestLoadPromptExists(t *testing.T) {
	names := []string{"resume_system.txt", "interview_system.txt",
		"techreview_system.txt", "decision_system.txt"}

	for _, name := range names {
		content, err := LoadPrompt(name)
		if err != nil {
			t.Errorf("LoadPrompt(%s): unexpected error: %v", name, err)
			continue
		}
		if len(strings.TrimSpace(content)) == 0 {
			t.Errorf("LoadPrompt(%s): empty content", name)
		}
	}
}

func TestLoadPromptNotFound(t *testing.T) {
	_, err := LoadPrompt("nonexistent.txt")
	if err == nil {
		t.Fatal("expected error for nonexistent prompt, got nil")
	}
}
