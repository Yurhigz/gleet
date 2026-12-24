package main

import (
	"errors"
	"fmt"
	"os"

	tea "github.com/charmbracelet/bubbletea"

	"gleet/internal/config"
	"gleet/internal/gui"
	"gleet/internal/tui"
)

const version = "0.1.0-dev"

type uiMode string

const (
	modeGUI uiMode = "gui"
	modeTUI uiMode = "tui"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintf(os.Stderr, "gleet: %v\n", err)
		os.Exit(1)
	}
}

func parseArgs(args []string) (uiMode, bool, error) {
	var wantGUI, wantTUI bool
	for _, arg := range args {
		switch arg {
		case "--version", "-v":
			return "", true, nil
		case "--gui":
			wantGUI = true
		case "--tui":
			wantTUI = true
		default:
			return "", false, fmt.Errorf("unknown argument %q (supported: --gui, --tui, --version)", arg)
		}
	}
	if wantGUI && wantTUI {
		return "", false, errors.New("cannot specify both --gui and --tui")
	}
	if wantTUI {
		return modeTUI, false, nil
	}
	return modeGUI, false, nil
}

func run(args []string) error {
	mode, showVersion, err := parseArgs(args)
	if err != nil {
		return err
	}
	if showVersion {
		fmt.Printf("gleet %s\n", version)
		return nil
	}

	cfgPath, err := config.DefaultConfigPath()
	if err != nil {
		return err
	}
	store := config.NewStore(cfgPath, config.NewKeyringSecretStore())

	if mode == modeTUI {
		program := tea.NewProgram(
			tui.NewAppModel(store),
			tea.WithAltScreen(),
			tea.WithMouseCellMotion(),
		)
		_, err = program.Run()
		return err
	}

	gui.NewApp(store).Run()
	return nil
}
