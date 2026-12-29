package metadata

import (
	"testing"

	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"github.com/root-gg/plik/server/common"
)

func createMetadata(t *testing.T, b *Backend) {
	user := common.NewUser(common.ProviderLocal, "user")
	user.NewToken()
	createUser(t, b, user)

	upload := &common.Upload{}
	upload.NewFile().Downloads = 3
	upload.User = user.ID
	upload.Token = user.Tokens[0].Token
	createUpload(t, b, upload)

	setting := &common.Setting{Key: "foo", Value: "bar"}
	err := b.CreateSetting(setting)
	require.NoError(t, err)

	err = b.AddDailyStatistics(&common.DailyStats{Day: "2026-01-01", Downloads: 3})
	require.NoError(t, err)
}

func TestBackend_Export(t *testing.T) {
	b := newTestMetadataBackend()
	defer shutdownTestMetadataBackend(b)

	createMetadata(t, b)

	path := "/tmp/plik.metadata.test.snappy.gob"
	err := b.Export(path)
	require.NoError(t, err, "export error %s", err)

	b = newTestMetadataBackend()
	defer shutdownTestMetadataBackend(b)

	err = b.Import(path, &ImportOptions{})
	require.NoError(t, err, "import error %s", err)

	// Counters can't be computed again, they must survive the import
	stats, err := b.GetDailyStatistics()
	require.NoError(t, err)
	require.Equal(t, []*common.DailyStats{{Day: "2026-01-01", Downloads: 3}}, stats, "invalid daily statistics")

	tokens, _, err := b.GetTokens("local:user", common.NewPagingQuery())
	require.NoError(t, err)
	require.Len(t, tokens, 1, "invalid token count")

	setting, err := b.GetSetting("foo")
	require.NoError(t, err)
	require.NotNil(t, setting, "missing setting")

	err = b.ForEachFile(func(file *common.File) error {
		require.Equal(t, int64(3), file.Downloads, "invalid file downloads")
		return nil
	})
	require.NoError(t, err)
}

// An upload created during the export must not break the import
func TestBackend_ExportDuringUpload(t *testing.T) {
	b := newTestMetadataBackend()
	defer shutdownTestMetadataBackend(b)

	createMetadata(t, b)

	created := false
	err := b.db.Callback().Row().Before("gorm:row").Register("upload", func(tx *gorm.DB) {
		if tx.Statement.Table == "files" && !created {
			created = true
			upload := &common.Upload{}
			upload.NewFile()
			createUpload(t, b, upload)
		}
	})
	require.NoError(t, err)

	path := t.TempDir() + "/export"
	require.NoError(t, b.Export(path))
	require.True(t, created)

	b = newTestMetadataBackend()
	defer shutdownTestMetadataBackend(b)
	require.NoError(t, b.Import(path, &ImportOptions{}))
}

func TestBackend_ExportRemovedFiles(t *testing.T) {
	b := newTestMetadataBackend()
	defer shutdownTestMetadataBackend(b)

	upload := &common.Upload{}
	upload.NewFile()
	createUpload(t, b, upload)

	// Soft delete upload
	err := b.RemoveUpload(upload.ID)
	require.NoError(t, err, "unable to delete upload")

	path := "/tmp/plik.metadata.test.snappy.gob"
	err = b.Export(path)
	require.NoError(t, err, "export error %s", err)

	shutdownTestMetadataBackend(b)
	b = newTestMetadataBackend()
	defer shutdownTestMetadataBackend(b)

	err = b.Import(path, &ImportOptions{})
	require.NoError(t, err, "import error %s", err)

	upload, err = b.GetUpload(upload.ID)
	require.NoError(t, err)
	require.Nil(t, upload, "a removed upload must stay removed")
}
