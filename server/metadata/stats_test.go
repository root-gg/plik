package metadata

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/root-gg/plik/server/common"
)

func TestBackend_GetUploadStatistics(t *testing.T) {
	b := newTestMetadataBackend()
	defer shutdownTestMetadataBackend(b)

	createUploads := func(count int, user string, token string) {
		for range count {
			upload := &common.Upload{User: user, Token: token}
			for range 10 {
				file := upload.NewFile()
				file.Size = 2
				file.Status = common.FileUploaded
			}
			createUpload(t, b, upload)
		}
	}
	createUploads(1, "", "")
	createUploads(2, "user", "")
	createUploads(4, "user", "token")

	for _, test := range []struct {
		name    string
		user    *string
		token   *string
		uploads int
	}{
		{"all", nil, nil, 7},
		{"user", new("user"), nil, 6},
		{"token", new("user"), new("token"), 4},
		{"anonymous", new(""), new(""), 1},
	} {
		t.Run(test.name, func(t *testing.T) {
			uploads, files, totalSize, err := b.GetUploadStatistics(test.user, test.token)
			require.NoError(t, err, "unexpected error")
			require.Equal(t, test.uploads, uploads, "invalid upload count")
			require.Equal(t, 10*test.uploads, files, "invalid file count")
			require.Equal(t, int64(20*test.uploads), totalSize, "invalid file size")
		})
	}
}

func TestBackend_GetUploadNoFiles(t *testing.T) {
	b := newTestMetadataBackend()
	defer shutdownTestMetadataBackend(b)

	for i := 1; i <= 100; i++ {
		upload := &common.Upload{Comments: fmt.Sprintf("%d", i)}
		createUpload(t, b, upload)
	}

	uploads, files, totalSize, err := b.GetUploadStatistics(nil, nil)
	require.NoError(t, err, "unexpected error")
	require.Equal(t, 100, uploads, "invalid upload count")
	require.Equal(t, 0, files, "invalid file count")
	require.Equal(t, int64(0), totalSize, "invalid file size")
}

func TestBackend_GetUserStatistics(t *testing.T) {
	b := newTestMetadataBackend()
	defer shutdownTestMetadataBackend(b)

	for i := 1; i <= 100; i++ {
		upload := &common.Upload{User: "user_id", Comments: fmt.Sprintf("%d", i)}
		for j := 1; j <= 10; j++ {
			file := upload.NewFile()
			file.Size = 2
			file.Status = common.FileUploaded
		}
		createUpload(t, b, upload)
	}

	stats, err := b.GetUserStatistics("user_id", nil)
	require.NoError(t, err, "unexpected error")
	require.Equal(t, 100, stats.Uploads, "invalid upload count")
	require.Equal(t, 1000, stats.Files, "invalid file count")
	require.Equal(t, int64(2000), stats.TotalSize, "invalid file size")
}

func TestBackend_GetServerStatistics(t *testing.T) {
	b := newTestMetadataBackend()
	defer shutdownTestMetadataBackend(b)

	for i := 1; i <= 10; i++ {
		upload := &common.Upload{Comments: fmt.Sprintf("%d", i)}
		for j := 1; j <= 10; j++ {
			file := upload.NewFile()
			file.Size = 2
			file.Status = common.FileUploaded
		}
		createUpload(t, b, upload)
	}

	for i := 1; i <= 10; i++ {
		upload := &common.Upload{User: "user_id", Comments: fmt.Sprintf("%d", i)}
		for j := 1; j <= 10; j++ {
			file := upload.NewFile()
			file.Size = 2
			file.Status = common.FileUploaded
		}
		createUpload(t, b, upload)
	}

	stats, err := b.GetServerStatistics()
	require.NoError(t, err, "unexpected error")
	require.Equal(t, 20, stats.Uploads, "invalid upload count")
	require.Equal(t, 200, stats.Files, "invalid file count")
	require.Equal(t, int64(400), stats.TotalSize, "invalid file size")
}

func TestBackend_DailyStatistics(t *testing.T) {
	b := newTestMetadataBackend()
	defer shutdownTestMetadataBackend(b)

	for _, stats := range []*common.DailyStats{
		{Day: "2026-01-02", Files: 1, TotalSize: 10},
		{Day: "2026-01-01", Downloads: 1},
		{Day: "2026-01-02", Files: 1, TotalSize: 5, Downloads: 3},
	} {
		require.NoError(t, b.AddDailyStatistics(stats), "add daily statistics error")
	}

	stats, err := b.GetDailyStatistics()
	require.NoError(t, err, "get daily statistics error")
	require.Equal(t, []*common.DailyStats{
		{Day: "2026-01-01", Downloads: 1},
		{Day: "2026-01-02", Files: 2, TotalSize: 15, Downloads: 3},
	}, stats, "invalid daily statistics")
}
