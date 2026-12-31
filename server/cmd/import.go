package cmd

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/root-gg/plik/server/metadata"
)

type importFlagParams struct {
	ignoreErrors bool
}

var importParams = importFlagParams{}

// importCmd to import metadata
var importCmd = &cobra.Command{
	Use:   "import [input-file]",
	Short: "Import metadata",
	Run:   importMetadata,
}

func init() {
	importCmd.Flags().BoolVar(&importParams.ignoreErrors, "ignore-errors", false, "ignore and logs errors")
	rootCmd.AddCommand(importCmd)
}

func importMetadata(cmd *cobra.Command, args []string) {
	if len(args) != 1 {
		exitWithError("Missing metadata import file")
	}

	initializeMetadataBackend()

	fmt.Printf("Importing metadata from %s to %s\n", args[0], metadataBackend.Config.Driver)

	importOptions := &metadata.ImportOptions{
		IgnoreErrors: importParams.ignoreErrors,
	}

	err := metadataBackend.Import(args[0], importOptions)
	if err != nil {
		exitWithError("%s", err)
	}
}
