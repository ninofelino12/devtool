package cmd

import (
	"fmt"
	"os"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/spf13/cobra"

	"devtool/internal/config"
	"devtool/internal/tui"
)

var rootCmd = &cobra.Command{
	Use:   "devtool",
	Short: "DevTool CLI - SSH-friendly developer toolkit",
	RunE: func(cmd *cobra.Command, args []string) error {
		cfg, err := config.Load()
		if err != nil {
			return err
		}
		m := tui.NewModel(cfg)
		p := tea.NewProgram(m, tea.WithAltScreen())
		tui.Program = p
		if _, err := p.Run(); err != nil {
			return err
		}
		return nil
	},
}

func Execute() {
	if err := rootCmd.Execute(); err != nil {
		fmt.Println(err)
		os.Exit(1)
	}
}
