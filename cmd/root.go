package cmd

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"

	"github.com/lvthillo/gomodzip/pack"
)

var (
	output  string
	triplet bool
)

var rootCmd = &cobra.Command{
	Use:   "gomodzip <version> [<dir>]",
	Short: "Pack a local Go module into a Go module proxy compatible zip",
	Long: `gomodzip packs a local Go module directory into a zip file that conforms
to the Go module proxy protocol (<modpath>@<version>/...).

The resulting archive can be uploaded to any private Go module registry that
accepts Go module zips (e.g. Cloudsmith, Artifactory, GitLab).`,
	Args:          cobra.RangeArgs(1, 2),
	SilenceUsage:  true,
	SilenceErrors: true,
	RunE: func(cmd *cobra.Command, args []string) error {
		version := args[0]
		dir := "."
		if len(args) == 2 {
			dir = args[1]
		}
		return pack.Pack(pack.Options{
			Dir:     dir,
			Version: version,
			Output:  output,
			Triplet: triplet,
		})
	},
}

func init() {
	rootCmd.Flags().StringVarP(&output, "output", "o", "", "output zip path (default: <dir>/<version>.zip)")
	rootCmd.Flags().BoolVarP(&triplet, "triplet", "t", false, "also emit <version>.mod and <version>.info alongside the zip")
}

func Execute() {
	if err := rootCmd.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}
