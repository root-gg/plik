package common

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestHashUploadPassword(t *testing.T) {
	hash, err := HashUploadPassword("login", "password")
	require.NoError(t, err)
	require.True(t, len(hash) > 0)
	require.Equal(t, "$2", hash[:2], "hash should be bcrypt format")
}

func TestCheckUploadPassword(t *testing.T) {
	// 128-char login and password should work (bcrypt's 72-byte limit is removed by SHA-256 pre-hash)
	for _, c := range [][2]string{{"login", "password"}, {strings.Repeat("a", 128), strings.Repeat("b", 128)}} {
		hash, err := HashUploadPassword(c[0], c[1])
		require.NoError(t, err)

		upload := &Upload{Login: c[0], Password: hash}
		require.True(t, CheckUploadPassword(upload, c[1]))
		require.False(t, CheckUploadPassword(upload, c[1]+"x"))
	}
}
