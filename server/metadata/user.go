package metadata

import (
	"fmt"

	"github.com/pilagod/gorm-cursor-paginator/v2/paginator"
	"gorm.io/gorm"

	"github.com/root-gg/plik/server/common"
)

// CreateUser create a new user in DB
func (b *Backend) CreateUser(user *common.User) (err error) {
	return b.db.Create(user).Error
}

// UpdateUser update only the fields that differ from before: another request may have changed the others,
// for example removed the admin rights
func (b *Backend) UpdateUser(before *common.User, user *common.User) (err error) {
	var fields []string
	for field, changed := range map[string]bool{
		"Password":    user.Password != before.Password,
		"Name":        user.Name != before.Name,
		"Email":       user.Email != before.Email,
		"IsAdmin":     user.IsAdmin != before.IsAdmin,
		"MaxFileSize": user.MaxFileSize != before.MaxFileSize,
		"MaxUserSize": user.MaxUserSize != before.MaxUserSize,
		"MaxTTL":      user.MaxTTL != before.MaxTTL,
	} {
		if changed {
			fields = append(fields, field)
		}
	}
	if len(fields) == 0 {
		return nil // GORM would save them all
	}
	return b.db.Model(user).Select(fields).Updates(user).Error
}

// UpdateUserProfile update only the fields that users can edit with PATCH /me
func (b *Backend) UpdateUserProfile(user *common.User) (err error) {
	return b.db.Model(user).Select("Name", "Email", "Theme", "Language").Updates(user).Error
}

// UpdateUserFromProvider update what the login provider says about the user, empty fields of the profile are left unchanged.
// The ID too: MySQL finds the user github:jane when GitHub says Jane.
func (b *Backend) UpdateUserFromProvider(user *common.User, profile *common.User) (err error) {
	return b.db.Model(user).Omit("ID").Updates(profile).Error
}

// GetUser return a user from DB ( return nil and no error if not found )
func (b *Backend) GetUser(ID string) (user *common.User, err error) {
	user = &common.User{}
	err = b.db.Where(&common.User{ID: ID}).Take(user).Error
	if err == gorm.ErrRecordNotFound {
		return nil, nil
	} else if err != nil {
		return nil, err
	}

	return user, err
}

// GetUserFromProvider return the user described by the login provider ( return nil and no error if not found ).
// Someone who changed their GitHub username or their Google address keeps their user: github:jane, even as jane-doe.
func (b *Backend) GetUserFromProvider(profile *common.User) (user *common.User, err error) {
	// OIDC and OVH have no provider user ID, their user ID never changes
	if profile.ProviderUserID != "" {
		user = &common.User{}
		// Plik 1.5 created a second user after a rename: the last one is the one in use
		err = b.db.Where(&common.User{Provider: profile.Provider, ProviderUserID: profile.ProviderUserID}).Order("created_at DESC").Take(user).Error
		if err == nil {
			return user, nil
		} else if err != gorm.ErrRecordNotFound {
			return nil, err
		}
	}

	return b.GetUser(profile.ID)
}

// UserFilters holds optional filters for querying users
type UserFilters struct {
	ID       string
	Provider string
	Admin    *bool // nil = no filter, true = admins only, false = non-admins only
}

func applyUserFilters(stmt *gorm.DB, f UserFilters) *gorm.DB {
	stmt = stmt.Where(&common.User{ID: f.ID, Provider: f.Provider}) // GORM ignores the empty ones
	if f.Admin != nil {
		stmt = stmt.Where("is_admin = ?", *f.Admin)
	}
	return stmt
}

// UserWithSize is a user with the total size of their uploaded files, the one that MaxUserSize limits
type UserWithSize struct {
	common.User
	TotalSize int64 `json:"totalSize"`
}

// GetUsers return users from DB sorted by creation date, or by total size
func (b *Backend) GetUsers(filters UserFilters, sortBySize bool, pagingQuery *common.PagingQuery) (users []*UserWithSize, cursor *paginator.Cursor, err error) {
	if pagingQuery == nil {
		return nil, nil, fmt.Errorf("missing paging query")
	}

	sizes := b.db.Table("files").
		Select("uploads.user AS user_id, SUM(files.size) AS total").
		Joins("JOIN uploads ON uploads.id = files.upload_id").
		Where("files.status = ?", common.FileUploaded).
		Group("uploads.user")

	stmt := b.db.Model(&common.User{}).
		Select("users.*, COALESCE(sizes.total, 0) AS total_size").
		Joins("LEFT JOIN (?) AS sizes ON sizes.user_id = users.id", sizes)
	stmt = applyUserFilters(stmt, filters)

	sort := paginator.Rule{Key: "CreatedAt", SQLRepr: "users.created_at"}
	if sortBySize {
		sort = paginator.Rule{Key: "TotalSize", SQLRepr: "COALESCE(sizes.total, 0)"}
	}
	p := pagingQuery.Paginator()
	p.SetRules(sort, paginator.Rule{Key: "ID", SQLRepr: "users.id"})

	result, c, err := p.Paginate(stmt, &users)
	if err != nil {
		return nil, nil, err
	}
	if result.Error != nil {
		return nil, nil, result.Error
	}

	return users, &c, err
}

// SearchUsers returns users matching a LIKE query on id, login, name, and email.
// Results are always sorted by login and hard-capped at limit (max 20).
func (b *Backend) SearchUsers(query string, filters UserFilters, limit int) (users []*common.User, err error) {
	if query == "" {
		return nil, fmt.Errorf("missing search query")
	}
	if limit <= 0 || limit > 20 {
		limit = 20
	}

	pattern := "%" + query + "%"
	stmt := b.db.Model(&common.User{}).
		Where("id LIKE ? OR login LIKE ? OR name LIKE ? OR email LIKE ?", pattern, pattern, pattern, pattern)

	err = applyUserFilters(stmt, filters).Order("login ASC").Limit(limit).Find(&users).Error
	if err != nil {
		return nil, err
	}

	if users == nil {
		users = []*common.User{}
	}

	return users, nil
}

// RemoveUserUploads soft-deletes the uploads of a user, or only those of one token, and removes their files
func (b *Backend) RemoveUserUploads(userID string, tokenStr string) (removed int, err error) {
	err = b.db.Transaction(func(tx *gorm.DB) (err error) {
		uploads := &common.Upload{User: userID, Token: tokenStr}

		err = removeFiles(tx.Where("upload_id IN (?)", tx.Model(&common.Upload{}).Select("id").Where(uploads)))
		if err != nil {
			return fmt.Errorf("unable to remove files : %s", err)
		}

		result := tx.Where(uploads).Delete(&common.Upload{})
		if result.Error != nil {
			return fmt.Errorf("unable to soft-delete uploads : %s", result.Error)
		}
		removed = int(result.RowsAffected)

		return nil
	})

	return removed, err
}

// DeleteUser delete a user from the DB
func (b *Backend) DeleteUser(userID string) (deleted bool, err error) {
	_, err = b.RemoveUserUploads(userID, "")
	if err != nil {
		return false, err
	}

	err = b.db.Transaction(func(tx *gorm.DB) (err error) {
		// Delete user tokens
		err = tx.Where(&common.Token{UserID: userID}).Delete(&common.Token{}).Error
		if err != nil {
			return fmt.Errorf("unable to delete tokens metadata : %s", err)
		}

		// Delete user
		result := tx.Where(&common.User{ID: userID}).Delete(common.User{})
		if result.Error != nil {
			return fmt.Errorf("unable to delete user metadata : %s", result.Error)
		}

		if result.RowsAffected > 0 {
			deleted = true
		}

		return nil
	})

	return deleted, err
}

// CountUsers count the number of users matching the optional filters
func (b *Backend) CountUsers(filters UserFilters) (count int64, err error) {
	err = applyUserFilters(b.db.Model(&common.User{}), filters).Count(&count).Error
	return count, err
}

// ForEachUsers execute f for every user in the database
func (b *Backend) ForEachUsers(f func(user *common.User) error) (err error) {
	return forEach(b.db, f)
}
