package metadata

import (
	"context"
	"fmt"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/root-gg/logger"
	"github.com/stretchr/testify/require"

	"github.com/root-gg/plik/server/common"
)

// Default config
var metadataBackendConfig = &Config{Driver: "sqlite3", ConnectionString: "/tmp/plik.test.db", EraseFirst: true, Debug: false}

func TestMain(m *testing.M) {

	// Override config from env
	testConfigPath := os.Getenv("PLIKD_CONFIG")
	if testConfigPath != "" {
		fmt.Println("loading test config : " + testConfigPath)
		testConfig, err := common.LoadConfiguration(testConfigPath)
		if err != nil {
			fmt.Printf("Unable to load test configuration : %s\n", err)
			os.Exit(1)
		}
		metadataBackendConfig = NewConfig(testConfig.MetadataBackendConfig)
		metadataBackendConfig.EraseFirst = true
	}

	// Run tests
	code := m.Run()
	os.Exit(code)
}

func newTestMetadataBackend() *Backend {
	b, err := NewBackend(metadataBackendConfig, logger.NewLogger())
	if err != nil {
		panic(fmt.Sprintf("unable to create metadata backend : %s", err))
	}

	return b
}

func shutdownTestMetadataBackend(b *Backend) {
	err := b.Shutdown()
	if err != nil {
		fmt.Printf("Unable to shutdown metadata backend : %s\n", err)
	}
}

func TestNewConfig(t *testing.T) {
	params := make(map[string]any)
	params["Driver"] = "driver"
	params["ConnectionString"] = "connection string"
	params["EraseFirst"] = true

	config := NewConfig(params)
	require.Equal(t, "driver", config.Driver, "invalid driver")
	require.Equal(t, "connection string", config.ConnectionString, "invalid connection string")
	require.True(t, config.EraseFirst, "invalid erase first")
}

func TestMetadataInvalidBackend(t *testing.T) {
	metadataBackendConfig := &Config{Driver: "invalid"}
	b, err := NewBackend(metadataBackendConfig, logger.NewLogger())
	require.Error(t, err)
	require.Nil(t, b)
}

func TestMetadataBackendDebug(t *testing.T) {
	debugMetadataBackendConfig := *metadataBackendConfig
	debugMetadataBackendConfig.Debug = true
	b, err := NewBackend(&debugMetadataBackendConfig, logger.NewLogger())
	require.NoError(t, err)
	require.NotNil(t, b)
	_ = b.Shutdown()
}

func TestMetadataSlowQueryThreshold(t *testing.T) {
	slowQueryThresholdMetadataBackendConfig := *metadataBackendConfig
	slowQueryThresholdMetadataBackendConfig.SlowQueryThreshold = "60s"
	b, err := NewBackend(&slowQueryThresholdMetadataBackendConfig, logger.NewLogger())
	require.NoError(t, err)
	require.NotNil(t, b)
}

func TestMetadataInvalidSlowQueryThreshold(t *testing.T) {
	slowQueryThresholdMetadataBackendConfig := *metadataBackendConfig
	slowQueryThresholdMetadataBackendConfig.SlowQueryThreshold = "blah"
	b, err := NewBackend(&slowQueryThresholdMetadataBackendConfig, logger.NewLogger())
	require.Error(t, err)
	require.Nil(t, b)
}

func TestMetadataInvalidConnectionString(t *testing.T) {
	metadataBackendConfig := &Config{Driver: "mysql", ConnectionString: "!fo{o}b@r"}
	b, err := NewBackend(metadataBackendConfig, logger.NewLogger())
	require.Error(t, err)
	require.Nil(t, b)

	metadataBackendConfig = &Config{Driver: "postgres", ConnectionString: "!fo{o}b@r"}
	b, err = NewBackend(metadataBackendConfig, logger.NewLogger())
	require.Error(t, err)
	require.Nil(t, b)
}

func TestConnectionPoolParams(t *testing.T) {
	metadataBackendConfig := *metadataBackendConfig
	metadataBackendConfig.MaxIdleConns = 10
	metadataBackendConfig.MaxOpenConns = 50
	b, err := NewBackend(&metadataBackendConfig, logger.NewLogger())
	require.NoError(t, err)
	require.NotNil(t, b)
	_ = b.Shutdown()
}

func TestMetadataConcurrent(t *testing.T) {
	b := newTestMetadataBackend()
	defer shutdownTestMetadataBackend(b)

	uploadID := "azertiop"
	upload := &common.Upload{ID: uploadID}

	err := b.db.Create(upload).Error
	require.NoError(t, err, "unable to create upload")

	count := 30
	var wg sync.WaitGroup
	errors := make(chan error, count)
	for i := range count {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()

			errors <- b.db.Create(&common.File{ID: fmt.Sprintf("file_%d", i), UploadID: uploadID}).Error
		}(i)
	}

	wg.Wait()
	close(errors)
	for err := range errors {
		require.NoError(t, err, "unexpected error")
	}

	upload = &common.Upload{}
	err = b.db.Preload("Files").Take(upload, "id = ?", uploadID).Error
	require.NoError(t, err, "unable to fetch upload")
}

// A lost connection must not look like the end of the rows, e.g. in an export
func TestForEachInterrupted(t *testing.T) {
	b := newTestMetadataBackend()
	defer shutdownTestMetadataBackend(b)

	for range 10 {
		createUpload(t, b, &common.Upload{})
	}

	ctx, cancel := context.WithCancel(context.Background())
	err := forEach(b.db.WithContext(ctx), func(_ *common.Upload) error {
		cancel()
		time.Sleep(10 * time.Millisecond) // the rows are closed in the background
		return nil
	})
	require.ErrorIs(t, err, context.Canceled)
}

func TestGetMetricsCollectors(t *testing.T) {
	b := newTestMetadataBackend()
	require.NotNil(t, b.GetMetricsCollectors())
}
