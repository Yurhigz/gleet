package main

import "testing"

func TestRunVersionFlag(t *testing.T) {
	if err := run([]string{"--version"}); err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
}
