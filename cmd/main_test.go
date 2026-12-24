package main

import "testing"

func TestRunVersionFlag(t *testing.T) {
	if err := run([]string{"--version"}); err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
}

func TestParseArgs(t *testing.T) {
	tests := []struct {
		name        string
		args        []string
		wantMode    uiMode
		wantVersion bool
		wantErr     bool
	}{
		{name: "default gui", args: nil, wantMode: modeGUI},
		{name: "explicit gui", args: []string{"--gui"}, wantMode: modeGUI},
		{name: "explicit tui", args: []string{"--tui"}, wantMode: modeTUI},
		{name: "version", args: []string{"-v"}, wantVersion: true},
		{name: "conflicting flags", args: []string{"--gui", "--tui"}, wantErr: true},
		{name: "unknown flag", args: []string{"--wat"}, wantErr: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			mode, ver, err := parseArgs(tc.args)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected error for args %v, got nil", tc.args)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error for args %v: %v", tc.args, err)
			}
			if ver != tc.wantVersion {
				t.Errorf("showVersion = %v, want %v", ver, tc.wantVersion)
			}
			if mode != tc.wantMode {
				t.Errorf("mode = %q, want %q", mode, tc.wantMode)
			}
		})
	}
}
