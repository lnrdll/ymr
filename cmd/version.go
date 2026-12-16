package cmd

import (
	"github.com/lnrdll/ymr/internal/buildinfo"
	"github.com/spf13/cobra"
)

var versionCmd = &cobra.Command{
	Use:   "version",
	Short: "Print the ymr version",
	Run: func(cmd *cobra.Command, args []string) {
		if buildinfo.Commit != "none" && buildinfo.Date != "unknown" {
			cmd.Printf("ymr %s (%s %s)\n", buildinfo.Version, buildinfo.Commit, buildinfo.Date)
			return
		}

		cmd.Printf("ymr %s\n", buildinfo.Version)
	},
}

func init() {
	rootCmd.AddCommand(versionCmd)
}
