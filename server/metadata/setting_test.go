package metadata

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/root-gg/plik/server/common"
)

func TestCreateSetting(t *testing.T) {
	b := newTestMetadataBackend()
	defer shutdownTestMetadataBackend(b)

	err := b.CreateSetting(&common.Setting{Key: "foo", Value: "bar"})
	require.NoError(t, err, "create setting error")

	err = b.CreateSetting(&common.Setting{Key: "foo", Value: "bar"})
	require.Error(t, err, "create setting error expected")
}

func TestGetSetting(t *testing.T) {
	b := newTestMetadataBackend()
	defer shutdownTestMetadataBackend(b)

	setting, err := b.GetSetting("foo")
	require.NoError(t, err, "get setting error")
	require.Nil(t, setting, "non nil setting")

	err = b.CreateSetting(&common.Setting{Key: "foo", Value: "bar"})
	require.NoError(t, err, "create setting error")

	setting, err = b.GetSetting("foo")
	require.NoError(t, err, "get setting error")
	require.NotNil(t, setting, "nil setting")
	require.Equal(t, "foo", setting.Key, "invalid setting key")
	require.Equal(t, "bar", setting.Value, "invalid setting value")
}
