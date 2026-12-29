package cmd

import (
	"fmt"

	"github.com/spf13/cobra"
)

// exportCmd to export metadata
var exportCmd = &cobra.Command{
	Use:   "export [output-file]",
	Short: "Export metadata",
	Run:   exportMetadata,
}

func init() {
	rootCmd.AddCommand(exportCmd)
}

func exportMetadata(cmd *cobra.Command, args []string) {
	if len(args) != 1 {
		exitWithError("Missing metadata export file")
	}

	initializeMetadataBackend()

	fmt.Printf("Exporting metadata from %s to %s\n", metadataBackend.Config.Driver, args[0])

	err := metadataBackend.Export(args[0])
	if err != nil {
		exitWithError("%s", err)
	}
}
