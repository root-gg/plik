package metadata

import (
	"gorm.io/gorm"

	"github.com/root-gg/plik/server/common"
)

// CreateSetting create a new setting in DB
func (b *Backend) CreateSetting(setting *common.Setting) (err error) {
	return b.db.Create(setting).Error
}

// GetSetting get a setting from DB
func (b *Backend) GetSetting(key string) (setting *common.Setting, err error) {
	setting = &common.Setting{}

	err = b.db.Take(setting, &common.Setting{Key: key}).Error
	if err == gorm.ErrRecordNotFound {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	return setting, nil
}
