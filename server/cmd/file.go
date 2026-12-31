package cmd

import (
	"fmt"
	"os"

	"github.com/root-gg/utils"

	"github.com/dustin/go-humanize"
	"github.com/spf13/cobra"

	"github.com/root-gg/plik/server/common"
)

type fileFlagParams struct {
	uploadID string
	fileID   string
	human    bool
	all      bool
}

var fileParams = fileFlagParams{}

// fileCmd represents all file command
var fileCmd = &cobra.Command{
	Use:   "file",
	Short: "Manipulate files",
}

// listFilesCmd represents the "file list" command
var listFilesCmd = &cobra.Command{
	Use:   "list",
	Short: "List files",
	Example: `  plikd file list
  plikd file list --upload abc123
  plikd file list --file def456
  plikd file list --human=false`,
	Run: listFiles,
}

// showFileCmd represents the "file show" command
var showFileCmd = &cobra.Command{
	Use:     "show",
	Short:   "Show file info",
	Example: `  plikd file show --file abc123`,
	Run:     showFile,
}

// deleteFileCmd represents the "file delete" command
var deleteFileCmd = &cobra.Command{
	Use:   "delete",
	Short: "Delete a file, an upload, or all uploads",
	Long: `Delete a file, an upload, or all uploads.

You must specify exactly one of --file, --upload, or --all.`,
	Example: `  plikd file delete --file abc123
  plikd file delete --upload def456
  plikd file delete --all`,
	Run: deleteFiles,
}

func init() {
	rootCmd.AddCommand(fileCmd)

	// Here you will define your flags and configuration settings.
	fileCmd.PersistentFlags().StringVar(&fileParams.uploadID, "upload", "", "upload ID")
	fileCmd.PersistentFlags().StringVar(&fileParams.fileID, "file", "", "file ID")

	fileCmd.AddCommand(listFilesCmd)
	listFilesCmd.Flags().BoolVar(&fileParams.human, "human", true, "human readable size")

	fileCmd.AddCommand(showFileCmd)

	fileCmd.AddCommand(deleteFileCmd)
	deleteFileCmd.Flags().BoolVar(&fileParams.all, "all", false, "delete ALL uploads (requires confirmation)")
}

// getUpload returns an upload from its ID or its short ID, and exits if there is none
func getUpload(uploadID string) *common.Upload {
	upload, err := metadataBackend.GetUpload(uploadID)
	if err != nil {
		exitWithError("Unable to get upload : %s", err)
	}
	if upload == nil {
		exitWithError("Upload %s not found", uploadID)
	}
	return upload
}

// getFile returns a file from its ID, and exits if there is none
func getFile(fileID string) *common.File {
	file, err := metadataBackend.GetFile(fileID)
	if err != nil {
		exitWithError("Unable to get file : %s", err)
	}
	if file == nil {
		exitWithError("File %s not found", fileID)
	}
	return file
}

// confirmOrExit asks a question, and exits if the answer isn't yes
func confirmOrExit(format string, args ...any) {
	ok, err := common.AskConfirmation(fmt.Sprintf(format, args...), false)
	if err != nil {
		exitWithError("%s", err)
	}
	if !ok {
		os.Exit(0)
	}
}

func listFiles(cmd *cobra.Command, args []string) {
	initializeMetadataBackend()

	display := func(file *common.File) (err error) {
		var size string
		if fileParams.human {
			size = humanize.Bytes(uint64(file.Size))
		} else {
			size = fmt.Sprintf("%d", file.Size)
		}
		fmt.Printf("%s %s %s %s %s %s\n", file.UploadID, file.ID, size, file.Status, file.Type, file.Name)
		return nil
	}

	if fileParams.fileID != "" {
		_ = display(getFile(fileParams.fileID))
		return
	}

	if fileParams.uploadID != "" {
		err := metadataBackend.ForEachUploadFiles(getUpload(fileParams.uploadID).ID, display)
		if err != nil {
			exitWithError("Unable to get upload files : %s", err)
		}
		return
	}

	err := metadataBackend.ForEachFile(display)
	if err != nil {
		exitWithError("Unable to get files : %s", err)
	}
}

func showFile(cmd *cobra.Command, args []string) {
	initializeMetadataBackend()

	if fileParams.fileID == "" {
		exitWithError("Missing file id")
	}

	file := getFile(fileParams.fileID)

	utils.Dump(file)

	upload, err := metadataBackend.GetUpload(file.UploadID)
	if err != nil {
		exitWithError("Unable to get upload : %s", err)
	}
	if upload == nil {
		return // The links of a deleted upload don't work anymore
	}
	fmt.Printf("Upload URL : %s%s\n", config.GetServerURL(), upload.GetURLPath())
	fmt.Printf("File URL   : %s\n", config.GetFileURL(upload, file))
}

func deleteFiles(cmd *cobra.Command, args []string) {
	// Require exactly one of --file, --upload, or --all
	flagCount := 0
	if fileParams.fileID != "" {
		flagCount++
	}
	if fileParams.uploadID != "" {
		flagCount++
	}
	if fileParams.all {
		flagCount++
	}

	if flagCount == 0 {
		fmt.Println("Please specify one of --file, --upload, or --all")
		_ = cmd.Usage()
		os.Exit(1)
	}
	if flagCount > 1 {
		exitWithError("Please specify only one of --file, --upload, or --all")
	}

	initializeMetadataBackend()

	if fileParams.fileID != "" {
		file := getFile(fileParams.fileID)

		confirmOrExit("Do you really want to remove this file %s %s ?", file.ID, file.Name)

		err := metadataBackend.RemoveFile(file)
		if err != nil {
			exitWithError("Unable to remove file %s : %s", fileParams.fileID, err)
		}

		fmt.Printf("File %s has been removed\n", fileParams.fileID)
	} else if fileParams.uploadID != "" {
		upload := getUpload(fileParams.uploadID)

		confirmOrExit("Do you really want to remove this upload %s ?", fileParams.uploadID)

		err := metadataBackend.RemoveUpload(upload.ID)
		if err != nil {
			exitWithError("Unable to remove upload %s : %s", fileParams.uploadID, err)
		}

		fmt.Printf("Upload %s has been removed\n", fileParams.uploadID)
	} else if fileParams.all {

		confirmOrExit("Do you really want to remove ALL uploads ?")

		deleteUpload := func(upload *common.Upload) error {
			return metadataBackend.RemoveUpload(upload.ID)
		}
		err := metadataBackend.ForEachUpload(deleteUpload)
		if err != nil {
			exitWithError("Unable to delete uploads : %s", err)
		}

		fmt.Println("All uploads have been removed")
	}

	initializeDataBackend()
	cleanBackends()
}
