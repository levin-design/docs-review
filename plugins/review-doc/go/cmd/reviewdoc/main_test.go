package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestBuildScreenNoServerDoesNotWaitForServer(t *testing.T) {
	t.Setenv("REVIEW_DOC_HOME", t.TempDir())
	t.Setenv("REVIEW_DOC_ROOT", filepath.Clean("../../.."))
	source := filepath.Join(t.TempDir(), "page.md")
	if err := os.WriteFile(source, []byte("# Page\n\nBody.\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	done := make(chan int, 1)
	go func() {
		done <- runBuildScreen([]string{"doc", source, "--no-open", "--no-server"})
	}()
	select {
	case code := <-done:
		if code != 0 {
			t.Fatalf("runBuildScreen returned %d", code)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("runBuildScreen blocked with --no-server")
	}
}
