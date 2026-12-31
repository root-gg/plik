package cmd

import (
	"fmt"

	"github.com/spf13/cobra"
)

// cleanCmd represents all clean command
var cleanCmd = &cobra.Command{
	Use:   "clean",
	Short: "Delete expired upload and files",
	Run:   clean,
}

func init() {
	rootCmd.AddCommand(cleanCmd)
}

func clean(cmd *cobra.Command, args []string) {
	initializeMetadataBackend()
	initializeDataBackend()

	fmt.Println("Cleaning expired uploads and files...")
	cleanBackends()
	fmt.Println("Cleaning completed")
}
