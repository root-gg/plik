package metadata

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/pilagod/gorm-cursor-paginator/v2/paginator"
	"github.com/stretchr/testify/require"

	"github.com/root-gg/plik/server/common"
)

func createUser(t *testing.T, b *Backend, user *common.User) {
	err := b.CreateUser(user)
	require.NoError(t, err, "create user error", err)
}

func TestBackend_CreateUser(t *testing.T) {
	b := newTestMetadataBackend()
	defer shutdownTestMetadataBackend(b)

	user := &common.User{ID: "user"}
	createUser(t, b, user)
	require.NotZero(t, user.ID, "missing user id")
	require.NotZero(t, user.CreatedAt, "missing creation date")
}

func TestBackend_CreateUser_Exist(t *testing.T) {
	b := newTestMetadataBackend()
	defer shutdownTestMetadataBackend(b)

	user := &common.User{ID: "user"}
	createUser(t, b, user)

	err := b.CreateUser(user)
	require.Error(t, err, "create user error")
}

func TestBackend_UpdateUser(t *testing.T) {
	b := newTestMetadataBackend()
	defer shutdownTestMetadataBackend(b)

	user := &common.User{ID: "user", Name: "foo"}
	createUser(t, b, user)
	require.NotZero(t, user.ID, "missing user id")
	require.NotZero(t, user.CreatedAt, "missing creation date")

	before := *user
	user.Name = "bar"
	err := b.UpdateUser(&before, user)
	require.NoError(t, err, "update user error")

	result, err := b.GetUser(user.ID)
	require.NoError(t, err, "get user error")
	require.Equal(t, user.ID, result.ID, "invalid user id")
	require.Equal(t, user.Name, result.Name, "invalid user name")
}

// The form of a user must not undo what changed since it was loaded
func TestBackend_UpdateUser_Concurrent(t *testing.T) {
	b := newTestMetadataBackend()
	defer shutdownTestMetadataBackend(b)

	user := &common.User{ID: "user", IsAdmin: true, MaxTTL: 42}
	createUser(t, b, user)

	// Three requests read the user, then one removes the admin rights, one changes the name and one changes nothing
	before, admin := *user, *user
	user.IsAdmin, user.MaxTTL = false, 0
	require.NoError(t, b.UpdateUser(&before, user))
	admin.Name = "new name"
	require.NoError(t, b.UpdateUser(&before, &admin))
	require.NoError(t, b.UpdateUser(&before, &before))

	result, err := b.GetUser(user.ID)
	require.NoError(t, err)
	require.False(t, result.IsAdmin, "the admin rights came back")
	require.Zero(t, result.MaxTTL)
	require.Equal(t, "new name", result.Name)

	// A deleted user doesn't come back
	_, err = b.DeleteUser(user.ID)
	require.NoError(t, err)
	require.NoError(t, b.UpdateUser(&before, user))
	result, err = b.GetUser(user.ID)
	require.NoError(t, err)
	require.Nil(t, result)
}

func TestBackend_UpdateUserFromProvider(t *testing.T) {
	b := newTestMetadataBackend()
	defer shutdownTestMetadataBackend(b)

	user := &common.User{ID: "github:foo", Provider: "github", Login: "foo", Name: "Foo", Email: "foo@example.com"}
	createUser(t, b, user)

	// The limits set by an administrator during the login are kept
	limited := *user
	limited.MaxTTL = 42
	require.NoError(t, b.UpdateUser(user, &limited))

	// MySQL finds the user in upper or lower case, the ID must not change
	profile := &common.User{ID: "github:Foo", Provider: "github", Login: "Foo", Name: "Bar", ProviderUserID: "1234"}
	require.NoError(t, b.UpdateUserFromProvider(user, profile))
	require.Equal(t, "1234", user.ProviderUserID, "the user in memory is not updated")

	result, err := b.GetUser("github:foo")
	require.NoError(t, err)
	require.Equal(t, "Bar", result.Name)
	require.Equal(t, "1234", result.ProviderUserID)
	require.Equal(t, "foo@example.com", result.Email, "an empty field erased the previous value")
	require.Equal(t, 42, result.MaxTTL)

	// MySQL reports 0 row when nothing changes
	require.NoError(t, b.UpdateUserFromProvider(user, profile))
}

func TestBackend_GetUserFromProvider(t *testing.T) {
	b := newTestMetadataBackend()
	defer shutdownTestMetadataBackend(b)

	for _, user := range []*common.User{
		{ID: "github:jane", Provider: "github", ProviderUserID: "1"},
		{ID: "github:bob", Provider: "github", ProviderUserID: "2", CreatedAt: time.Now().Add(-time.Hour)},
		{ID: "github:bobby", Provider: "github", ProviderUserID: "2"}, // Plik 1.5 created a second user after a rename
		{ID: "github:old", Provider: "github"},                        // no login since Plik 1.5
		{ID: "google:joe@example.com", Provider: "google", ProviderUserID: "3"},
		{ID: "oidc:1", Provider: "oidc"},
	} {
		createUser(t, b, user)
	}

	for _, test := range []struct {
		name           string
		ID             string
		providerUserID string
		expected       string // empty for none
	}{
		{"same name", "github:jane", "1", "github:jane"},
		{"renamed", "github:jane-doe", "1", "github:jane"},
		{"renamed to the name of someone else", "github:bob", "1", "github:jane"},
		{"someone else has the name", "github:jane", "4", "github:jane"}, // refused by AcceptsProviderUserID
		{"two users", "github:bobby", "2", "github:bobby"},
		{"no provider user ID yet", "github:old", "5", "github:old"},
		{"unknown", "github:new", "6", ""},
		{"same ID at another provider", "github:new", "3", ""},
		{"provider without user ID", "oidc:2", "", ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			provider, _, _ := strings.Cut(test.ID, ":")
			user, err := b.GetUserFromProvider(&common.User{ID: test.ID, Provider: provider, ProviderUserID: test.providerUserID})
			require.NoError(t, err)
			if test.expected == "" {
				require.Nil(t, user)
				return
			}
			require.NotNil(t, user)
			require.Equal(t, test.expected, user.ID)
		})
	}
}

func TestBackend_GetUser(t *testing.T) {
	b := newTestMetadataBackend()
	defer shutdownTestMetadataBackend(b)

	user := &common.User{ID: "user"}
	createUser(t, b, user)

	result, err := b.GetUser(user.ID)
	require.NoError(t, err, "get user error")
	require.Equal(t, user.ID, result.ID, "invalid user id")
}

func TestBackend_GetUser_NotFound(t *testing.T) {
	b := newTestMetadataBackend()
	defer shutdownTestMetadataBackend(b)

	user, err := b.GetUser("not found")
	require.NoError(t, err, "get user error")
	require.Nil(t, user, "user not nil")
}

func TestBackend_GetUsers(t *testing.T) {
	b := newTestMetadataBackend()
	defer shutdownTestMetadataBackend(b)

	for i := range 5 {
		user := common.NewUser(common.ProviderLocal, fmt.Sprintf("user_%d", i))
		createUser(t, b, user)
	}

	for i := range 5 {
		user := common.NewUser(common.ProviderGoogle, fmt.Sprintf("user_%d", i))
		createUser(t, b, user)
	}

	users, cursor, err := b.GetUsers(UserFilters{}, false, common.NewPagingQuery().WithLimit(100))
	require.NoError(t, err, "get user error")
	require.NotNil(t, cursor, "invalid nil cursor")
	require.Len(t, users, 10, "invalid user length")

	users, cursor, err = b.GetUsers(UserFilters{Provider: common.ProviderGoogle}, false, common.NewPagingQuery().WithLimit(100))
	require.NoError(t, err, "get user error")
	require.NotNil(t, cursor, "invalid nil cursor")
	require.Len(t, users, 5, "invalid user length")

	users, cursor, err = b.GetUsers(UserFilters{}, false, nil)
	require.Error(t, err, "get user error expected")
}

func TestBackend_GetUsers_SortedBySize(t *testing.T) {
	b := newTestMetadataBackend()
	defer shutdownTestMetadataBackend(b)

	// Size of the uploaded files of each user, one upload per file
	sizes := map[string][]int64{"local:big": {300, 400}, "local:small": {500}, "local:none": {}}
	for id, files := range sizes {
		createUser(t, b, &common.User{ID: id, Provider: common.ProviderLocal})
		for _, size := range files {
			upload := &common.Upload{User: id}
			uploaded, removed := upload.NewFile(), upload.NewFile()
			uploaded.Status, uploaded.Size = common.FileUploaded, size
			removed.Status, removed.Size = common.FileRemoved, 10000
			createUpload(t, b, upload)
		}
	}

	requireUsers := func(filters UserFilters, query *common.PagingQuery, ids ...string) *paginator.Cursor {
		users, cursor, err := b.GetUsers(filters, true, query)
		require.NoError(t, err)
		require.Len(t, users, len(ids))
		for i, user := range users {
			require.Equal(t, ids[i], user.ID)
			stats, err := b.GetUserStatistics(user.ID, nil)
			require.NoError(t, err)
			require.Equal(t, stats.TotalSize, user.TotalSize, "not the size that counts for MaxUserSize")
		}
		return cursor
	}

	requireUsers(UserFilters{}, common.NewPagingQuery().WithOrder("asc"), "local:none", "local:small", "local:big")
	requireUsers(UserFilters{ID: "local:small"}, common.NewPagingQuery(), "local:small")

	cursor := requireUsers(UserFilters{Provider: common.ProviderLocal}, common.NewPagingQuery().WithLimit(2), "local:big", "local:small")
	requireUsers(UserFilters{Provider: common.ProviderLocal}, common.NewPagingQuery().WithLimit(2).WithAfterCursor(*cursor.After), "local:none")
}

func TestBackend_GetUsers_AdminFilter(t *testing.T) {
	b := newTestMetadataBackend()
	defer shutdownTestMetadataBackend(b)

	for i := range 3 {
		user := common.NewUser(common.ProviderLocal, fmt.Sprintf("admin_%d", i))
		user.IsAdmin = true
		createUser(t, b, user)
	}

	for i := range 5 {
		user := common.NewUser(common.ProviderLocal, fmt.Sprintf("user_%d", i))
		createUser(t, b, user)
	}

	// Filter admins only
	adminTrue := true
	users, _, err := b.GetUsers(UserFilters{Admin: &adminTrue}, false, common.NewPagingQuery().WithLimit(100))
	require.NoError(t, err, "get admin users error")
	require.Len(t, users, 3, "invalid admin user count")
	for _, u := range users {
		require.True(t, u.IsAdmin, "expected admin user")
	}

	// Filter non-admins only
	adminFalse := false
	users, _, err = b.GetUsers(UserFilters{Admin: &adminFalse}, false, common.NewPagingQuery().WithLimit(100))
	require.NoError(t, err, "get non-admin users error")
	require.Len(t, users, 5, "invalid non-admin user count")
	for _, u := range users {
		require.False(t, u.IsAdmin, "expected non-admin user")
	}

	// No filter (nil) returns all
	users, _, err = b.GetUsers(UserFilters{}, false, common.NewPagingQuery().WithLimit(100))
	require.NoError(t, err, "get all users error")
	require.Len(t, users, 8, "invalid total user count")
}

func TestBackend_SearchUsers(t *testing.T) {
	b := newTestMetadataBackend()
	defer shutdownTestMetadataBackend(b)

	// Create test users with varied logins / names / emails
	alice := common.NewUser(common.ProviderLocal, "alice")
	alice.Login = "alice"
	alice.Name = "Alice Wonderland"
	alice.Email = "alice@example.com"
	createUser(t, b, alice)

	bob := common.NewUser(common.ProviderLocal, "bob")
	bob.Login = "bob"
	bob.Name = "Bob Builder"
	bob.Email = "bob@example.com"
	createUser(t, b, bob)

	charlie := common.NewUser(common.ProviderGoogle, "charlie")
	charlie.Login = "charlie"
	charlie.Name = "Charlie Chaplin"
	charlie.Email = "charlie@example.com"
	charlie.IsAdmin = true
	createUser(t, b, charlie)

	// Search by login prefix
	users, err := b.SearchUsers("ali", UserFilters{}, 5)
	require.NoError(t, err)
	require.Len(t, users, 1)
	require.Equal(t, "alice", users[0].Login)

	// Search matches name
	users, err = b.SearchUsers("Builder", UserFilters{}, 5)
	require.NoError(t, err)
	require.Len(t, users, 1)
	require.Equal(t, "bob", users[0].Login)

	// Search matches email
	users, err = b.SearchUsers("charlie@", UserFilters{}, 5)
	require.NoError(t, err)
	require.Len(t, users, 1)
	require.Equal(t, "charlie", users[0].Login)

	// Search matches multiple — results sorted by login
	users, err = b.SearchUsers("example.com", UserFilters{}, 10)
	require.NoError(t, err)
	require.Len(t, users, 3)
	require.Equal(t, "alice", users[0].Login)
	require.Equal(t, "bob", users[1].Login)
	require.Equal(t, "charlie", users[2].Login)

	// No results
	users, err = b.SearchUsers("zzz_no_match", UserFilters{}, 5)
	require.NoError(t, err)
	require.Len(t, users, 0)

	// Empty query returns error
	_, err = b.SearchUsers("", UserFilters{}, 5)
	require.Error(t, err)
}

func TestBackend_SearchUsers_WithFilters(t *testing.T) {
	b := newTestMetadataBackend()
	defer shutdownTestMetadataBackend(b)

	alice := common.NewUser(common.ProviderLocal, "alice")
	alice.Login = "alice"
	createUser(t, b, alice)

	bob := common.NewUser(common.ProviderGoogle, "bob")
	bob.Login = "bob"
	bob.IsAdmin = true
	createUser(t, b, bob)

	// Both have "l" or "b" in their ID — search for common substring "local:" or just use broad search
	// Search all, filter by provider
	users, err := b.SearchUsers("alice", UserFilters{Provider: "local"}, 5)
	require.NoError(t, err)
	require.Len(t, users, 1)
	require.Equal(t, "alice", users[0].Login)

	users, err = b.SearchUsers("alice", UserFilters{Provider: "google"}, 5)
	require.NoError(t, err)
	require.Len(t, users, 0)

	// Search all, filter by admin
	adminTrue := true
	users, err = b.SearchUsers("bob", UserFilters{Admin: &adminTrue}, 5)
	require.NoError(t, err)
	require.Len(t, users, 1)
	require.Equal(t, "bob", users[0].Login)

	adminFalse := false
	users, err = b.SearchUsers("bob", UserFilters{Admin: &adminFalse}, 5)
	require.NoError(t, err)
	require.Len(t, users, 0)
}

func TestBackend_SearchUsers_Limit(t *testing.T) {
	b := newTestMetadataBackend()
	defer shutdownTestMetadataBackend(b)

	for i := range 10 {
		user := common.NewUser(common.ProviderLocal, fmt.Sprintf("user_%02d", i))
		user.Login = fmt.Sprintf("user_%02d", i)
		createUser(t, b, user)
	}

	// Limit 3
	users, err := b.SearchUsers("user_", UserFilters{}, 3)
	require.NoError(t, err)
	require.Len(t, users, 3)

	// Limit > 20 gets capped to 20
	users, err = b.SearchUsers("user_", UserFilters{}, 50)
	require.NoError(t, err)
	require.Len(t, users, 10) // only 10 exist
}

func TestBackend_DeleteUser(t *testing.T) {
	b := newTestMetadataBackend()
	defer shutdownTestMetadataBackend(b)

	user := &common.User{ID: "user"}

	deleted, err := b.DeleteUser(user.ID)
	require.NoError(t, err, "delete user error")
	require.False(t, deleted, "invalid deleted value")

	createUser(t, b, user)

	deleted, err = b.DeleteUser(user.ID)
	require.NoError(t, err, "delete user error")
	require.True(t, deleted, "invalid deleted value")

	user, err = b.GetUser(user.ID)
	require.NoError(t, err, "get user error")
	require.Nil(t, user, "user not nil")
}

func TestBackend_DeleteUserUploads(t *testing.T) {
	b := newTestMetadataBackend()
	defer shutdownTestMetadataBackend(b)

	user := common.NewUser(common.ProviderLocal, "user")
	token := user.NewToken()
	createUser(t, b, user)

	// Create uploads with files in various states
	var tokenUploadIDs []string
	for range 5 {
		upload := &common.Upload{}
		upload.User = user.ID
		upload.Token = token.Token
		createUpload(t, b, upload)
		tokenUploadIDs = append(tokenUploadIDs, upload.ID)
		// Add a file with "uploaded" status (has data on disk)
		file := upload.NewFile()
		file.Status = common.FileUploaded
		err := b.CreateFile(file)
		require.NoError(t, err)
		// Add a file with "missing" status (no data on disk)
		file2 := upload.NewFile()
		file2.Status = common.FileMissing
		err = b.CreateFile(file2)
		require.NoError(t, err)
	}

	var otherUploadIDs []string
	for range 2 {
		upload := &common.Upload{}
		upload.User = user.ID
		createUpload(t, b, upload)
		otherUploadIDs = append(otherUploadIDs, upload.ID)
	}

	otherUser := &common.Upload{User: "blah"}
	otherFile := otherUser.NewFile()
	otherFile.Status = common.FileUploaded
	createUpload(t, b, otherUser)

	// Delete only token uploads
	deleted, err := b.RemoveUserUploads(user.ID, token.Token)
	require.NoError(t, err, "remove user uploads error")
	require.Equal(t, 5, deleted, "invalid upload count")

	// Verify file statuses were batch-updated
	for _, id := range tokenUploadIDs {
		upload, err := b.GetUpload(id)
		require.NoError(t, err)
		require.Nil(t, upload, "upload should be soft-deleted")

		// Check file statuses via unscoped query
		var files []*common.File
		err = b.db.Where(&common.File{UploadID: id}).Find(&files).Error
		require.NoError(t, err)
		require.Len(t, files, 2, "expected 2 files per upload")
		for _, f := range files {
			require.Equal(t, common.FileRemoved, f.Status, "invalid file status")
		}
	}

	// Other user uploads should be unaffected
	deleted, err = b.RemoveUserUploads(user.ID, "")
	require.NoError(t, err, "remove user uploads error")
	require.Equal(t, 2, deleted, "invalid upload count")

	// No-op when nothing left
	deleted, err = b.RemoveUserUploads(user.ID, "")
	require.NoError(t, err, "remove user uploads error")
	require.Equal(t, 0, deleted, "should be zero")

	f, err := b.GetFile(otherFile.ID)
	require.NoError(t, err, "get file error")
	require.Equal(t, common.FileUploaded, f.Status, "the file of another user has been removed")
}

func TestBackend_CountUsers(t *testing.T) {
	b := newTestMetadataBackend()
	defer shutdownTestMetadataBackend(b)

	user := common.NewUser(common.ProviderLocal, "user")
	createUser(t, b, user)

	count, err := b.CountUsers(UserFilters{})
	require.NoError(t, err, "count users error")
	require.Equal(t, int64(1), count, "invalid user count")
}
