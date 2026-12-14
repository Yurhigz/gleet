package main

import (
	"fmt"
	"os"

	tea "github.com/charmbracelet/bubbletea"

	"gleet/internal/config"
	"gleet/internal/tui"
)

const version = "0.1.0-dev"

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintf(os.Stderr, "gleet: %v\n", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	for _, arg := range args {
		if arg == "--version" || arg == "-v" {
			fmt.Printf("gleet %s\n", version)
			return nil
		}
	}

	cfgPath, err := config.DefaultConfigPath()
	if err != nil {
		return err
	}
	store := config.NewStore(cfgPath, config.NewKeyringSecretStore())

	program := tea.NewProgram(
		tui.NewAppModel(store),
		tea.WithAltScreen(),
		tea.WithMouseCellMotion(),
	)
	_, err = program.Run()
	return err
}
