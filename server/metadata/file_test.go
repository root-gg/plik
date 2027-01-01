package metadata

import (
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/root-gg/plik/server/common"
)

func TestBackend_CreateFile(t *testing.T) {
	b := newTestMetadataBackend()
	defer shutdownTestMetadataBackend(b)

	upload := &common.Upload{}

	createUpload(t, b, upload)

	file := upload.NewFile()
	err := b.CreateFile(file)
	require.NoError(t, err, "create file error")
}

func TestBackend_CreateFile_UploadNotFound(t *testing.T) {
	b := newTestMetadataBackend()
	defer shutdownTestMetadataBackend(b)

	upload := &common.Upload{}
	upload.ID = "nope"

	file := upload.NewFile()
	file.GenerateID()

	err := b.CreateFile(file)
	require.Error(t, err, "no create file error")
}

func TestBackend_GetFile(t *testing.T) {
	b := newTestMetadataBackend()
	defer shutdownTestMetadataBackend(b)

	upload := &common.Upload{}
	file := upload.NewFile()

	createUpload(t, b, upload)

	result, err := b.GetFile(file.ID)
	require.NoError(t, err, "create file error")

	require.NotNil(t, file, "missing file")
	require.Equal(t, file.ID, result.ID, "invalid file id")
}

func TestBackend_GetFile_NotFound(t *testing.T) {
	b := newTestMetadataBackend()
	defer shutdownTestMetadataBackend(b)

	file, err := b.GetFile("not found")
	require.NoError(t, err, "get file error")
	require.Nil(t, file, "file not nil")
}

func TestBackend_GetFiles(t *testing.T) {
	b := newTestMetadataBackend()
	defer shutdownTestMetadataBackend(b)

	// To spice the test
	upload := &common.Upload{}
	_ = upload.NewFile()
	createUpload(t, b, upload)

	upload = &common.Upload{}
	_ = upload.NewFile()
	_ = upload.NewFile()
	createUpload(t, b, upload)

	files, err := b.GetFiles(upload.ID)
	require.NoError(t, err, "create file error")
	require.Len(t, files, 2, "missing files")
}

func TestBackend_UpdateFile(t *testing.T) {
	b := newTestMetadataBackend()
	defer shutdownTestMetadataBackend(b)

	upload := &common.Upload{}
	file := upload.NewFile()

	createUpload(t, b, upload)

	file.Status = common.FileUploaded
	file.Name = "name"
	file.Md5 = "md5"
	err := b.UpdateFile(file, common.FileMissing)
	require.NoError(t, err, "update file error")

	result, err := b.GetFile(file.ID)
	require.NoError(t, err, "get file error")

	require.NotNil(t, file, "missing file")
	require.Equal(t, file.ID, result.ID, "invalid file id")
	require.Equal(t, file.Name, result.Name, "invalid file name")
	require.Equal(t, file.Md5, result.Md5, "invalid file md5")
	require.Equal(t, file.Status, result.Status, "invalid file md5")

	err = b.UpdateFile(file, common.FileMissing)
	require.Error(t, err, "update file error expected")
}

func TestBackend_IncrementFileDownloads(t *testing.T) {
	b := newTestMetadataBackend()
	defer shutdownTestMetadataBackend(b)

	upload := &common.Upload{}
	file := upload.NewFile()
	other := upload.NewFile()
	createUpload(t, b, upload)

	// A streamed file is downloaded before the end of its upload
	require.NoError(t, b.IncrementFileDownloads(file), "increment file downloads error")
	file.Status = common.FileUploaded
	require.NoError(t, b.UpdateFile(file, common.FileMissing), "update file error")
	require.NoError(t, b.IncrementFileDownloads(file), "increment file downloads error")

	result, err := b.GetFile(file.ID)
	require.NoError(t, err, "get file error")
	require.Equal(t, int64(2), result.Downloads, "invalid file downloads")
	require.WithinDuration(t, time.Now(), *result.LastDownloadedAt, time.Minute, "invalid last download date")

	result, err = b.GetFile(other.ID)
	require.NoError(t, err, "get file error")
	require.Zero(t, result.Downloads, "invalid file downloads")
	require.Nil(t, result.LastDownloadedAt, "invalid last download date")
}

func TestBackend_UpdateFileStatus(t *testing.T) {
	b := newTestMetadataBackend()
	defer shutdownTestMetadataBackend(b)

	upload := &common.Upload{}
	file := upload.NewFile()
	createUpload(t, b, upload)

	err := b.UpdateFileStatus(file, common.FileMissing, common.FileUploaded)
	require.NoError(t, err, "update file status error")

	f, err := b.GetFile(file.ID)
	require.NoError(t, err, "get file error")
	require.NotNil(t, f, "missing file")
	require.Equal(t, common.FileUploaded, f.Status, "invalid file status")

	err = b.UpdateFileStatus(file, common.FileMissing, common.FileUploaded)
	require.Error(t, err, "update file status error expected")
}

func TestBackend_RemoveFile(t *testing.T) {
	b := newTestMetadataBackend()
	defer shutdownTestMetadataBackend(b)

	for status, expected := range map[string]string{
		common.FileMissing:   common.FileRemoved,
		common.FileUploading: common.FileRemoved,
		common.FileUploaded:  common.FileRemoved,
		common.FileRemoved:   common.FileRemoved,
		common.FileDeleted:   common.FileDeleted,
	} {
		upload := &common.Upload{}
		file, other := upload.NewFile(), upload.NewFile()
		file.Status, other.Status = status, status
		createUpload(t, b, upload)

		require.NoError(t, b.RemoveFile(file), "remove file error")
		require.Equal(t, expected, file.Status, "invalid status for a %s file", status)

		f, err := b.GetFile(file.ID)
		require.NoError(t, err, "get file error")
		require.Equal(t, expected, f.Status, "invalid saved status for a %s file", status)

		// The same rule applies when the whole upload is removed
		f, err = b.GetFile(other.ID)
		require.NoError(t, err, "get file error")
		require.Equal(t, status, f.Status, "the other file has changed")

		require.NoError(t, b.RemoveUpload(upload.ID), "remove upload error")
		f, err = b.GetFile(other.ID)
		require.NoError(t, err, "get file error")
		require.Equal(t, expected, f.Status, "invalid status for a %s file of a removed upload", status)
	}

}

// The upload of a file can end or fail while the user removes it
func TestBackend_RemoveFileStatusChanged(t *testing.T) {
	b := newTestMetadataBackend()
	defer shutdownTestMetadataBackend(b)

	upload := &common.Upload{}
	file := upload.NewFile()
	file.Status = common.FileMissing
	createUpload(t, b, upload)

	file.Status = common.FileUploading
	require.NoError(t, b.RemoveFile(file), "remove file error")

	f, err := b.GetFile(file.ID)
	require.NoError(t, err, "get file error")
	require.Equal(t, common.FileRemoved, f.Status, "invalid file status")
}

func TestBackend_ForEachUploadFiles(t *testing.T) {
	b := newTestMetadataBackend()
	defer shutdownTestMetadataBackend(b)

	upload := &common.Upload{}
	upload.NewFile()
	upload.NewFile()
	createUpload(t, b, upload)

	var files []*common.File
	f := func(file *common.File) error {
		files = append(files, file)
		return nil
	}

	err := b.ForEachUploadFiles(upload.ID, f)
	require.NoError(t, err, "for each upload file error")
	require.Len(t, files, 2, "file count mismatch")

	f = func(file *common.File) error {
		return fmt.Errorf("expected")
	}
	err = b.ForEachUploadFiles(upload.ID, f)
	require.Error(t, err, "for each upload file error expected")
}

func TestBackend_ForEachRemovedFiles(t *testing.T) {
	b := newTestMetadataBackend()
	defer shutdownTestMetadataBackend(b)

	upload := &common.Upload{}
	upload.NewFile()
	upload.NewFile().Status = common.FileRemoved
	upload.NewFile().Status = common.FileRemoved
	createUpload(t, b, upload)

	var files []*common.File
	f := func(file *common.File) error {
		files = append(files, file)
		return nil
	}

	err := b.ForEachRemovedFile(f)
	require.NoError(t, err, "for each upload file error")
	require.Len(t, files, 2, "file count mismatch")

	f = func(file *common.File) error {
		return fmt.Errorf("expected")
	}
	err = b.ForEachRemovedFile(f)
	require.Error(t, err, "for each upload file error expected")
}

func TestBackend_ForEachFile(t *testing.T) {
	b := newTestMetadataBackend()
	defer shutdownTestMetadataBackend(b)

	upload := &common.Upload{}
	file := upload.NewFile()
	file.Size = 42
	createUpload(t, b, upload)

	count := 0
	f := func(file *common.File) error {
		count++
		require.Equal(t, int64(42), file.Size, "invalid file size")
		return nil
	}
	err := b.ForEachFile(f)
	require.NoError(t, err, "for each file error : %s", err)
	require.Equal(t, 1, count, "invalid file count")

	f = func(file *common.File) error {
		return fmt.Errorf("expected")
	}
	err = b.ForEachFile(f)
	common.RequireError(t, err, "expected")
}

func TestBackend_NextProcessingFile(t *testing.T) {
	b := newTestMetadataBackend()
	defer shutdownTestMetadataBackend(b)

	now := time.Now()
	upload := &common.Upload{}
	for _, age := range []int64{10, 20, -60} {
		file := upload.NewFile()
		file.Status = common.FileProcessing
		file.WebhookAt = now.Unix() - age
	}
	upload.NewFile().Status = common.FileUploaded
	createUpload(t, b, upload)

	// The oldest first, and nobody gets the same file again before the end of its reservation
	for _, expected := range []*common.File{upload.Files[1], upload.Files[0]} {
		file, err := b.NextProcessingFile(now.Add(time.Hour))
		require.NoError(t, err)
		require.Equal(t, expected.ID, file.ID)
	}
	file, err := b.NextProcessingFile(now.Add(time.Hour))
	require.NoError(t, err)
	require.Nil(t, file)

	require.NoError(t, b.UpdateFileWebhookAt(upload.Files[0], now))
	file, err = b.NextProcessingFile(now.Add(time.Hour))
	require.NoError(t, err)
	require.Equal(t, upload.Files[0].ID, file.ID)
}
