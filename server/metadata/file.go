package metadata

import (
	"fmt"
	"time"

	"gorm.io/gorm"

	"github.com/root-gg/plik/server/common"
)

// storedFiles are the files that count in the size of an upload or a user
var storedFiles = []string{common.FileUploaded, common.FileProcessing}

// CreateFile persist a new file to the database
func (b *Backend) CreateFile(file *common.File) (err error) {
	return b.db.Create(file).Error
}

// GetFile return a file from the database ( nil and no error if not found )
func (b *Backend) GetFile(fileID string) (file *common.File, err error) {
	file = &common.File{}
	err = b.db.Where(&common.File{ID: fileID}).Take(file).Error
	if err == gorm.ErrRecordNotFound {
		return nil, nil
	} else if err != nil {
		return nil, err
	}

	return file, err
}

// GetFiles return all files for the given upload ID
func (b *Backend) GetFiles(uploadID string) (files []*common.File, err error) {
	err = b.db.Where(&common.File{UploadID: uploadID}).Find(&files).Error
	if err != nil {
		return nil, err
	}
	return files, err
}

// UpdateFile update a file in DB. Status ensure the file status has not changed since loaded
func (b *Backend) UpdateFile(file *common.File, status string) error {
	// Without Select, Updates ignores zero values and an empty file would keep the size declared by the client
	result := b.db.Model(&common.File{}).
		Where(&common.File{ID: file.ID, Status: status}).
		Select("Name", "Status", "Md5", "Type", "Size", "IsText", "BackendDetails", "Reason", "WebhookAt").
		Updates(file)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != int64(1) {
		return fmt.Errorf("invalid file status")
	}

	return nil
}

// IncrementFileDownloads add one download to a file
func (b *Backend) IncrementFileDownloads(file *common.File) error {
	return b.db.Model(&common.File{ID: file.ID}).Updates(map[string]any{
		"downloads":          gorm.Expr("downloads + 1"),
		"last_downloaded_at": time.Now(),
	}).Error
}

// UpdateFileStatus update a file status in DB. oldStatus ensure the file status has not changed since loaded
func (b *Backend) UpdateFileStatus(file *common.File, oldStatus string, newStatus string) error {
	result := b.db.Model(&common.File{}).Where(&common.File{ID: file.ID, Status: oldStatus}).Update("status", newStatus)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != int64(1) {
		return fmt.Errorf("%s file not found", oldStatus)
	}

	file.Status = newStatus

	return nil
}

// RemoveFile marks a file as removed : it can't be downloaded anymore, then its content is deleted
func (b *Backend) RemoveFile(file *common.File) error {
	if file.Status == common.FileDeleted {
		return nil
	}

	err := removeFiles(b.db.Where("id = ?", file.ID))
	if err != nil {
		return err
	}

	file.Status = common.FileRemoved

	return nil
}

// removeFiles marks the selected files as removed, for example tx.Where("upload_id = ?", upload.ID)
func removeFiles(files *gorm.DB) error {
	return files.Model(&common.File{}).
		Where("status NOT IN ?", []string{common.FileRemoved, common.FileDeleted}).
		Update("status", common.FileRemoved).Error
}

// ForEachUploadFiles execute f for each file of the upload
func (b *Backend) ForEachUploadFiles(uploadID string, f func(file *common.File) error) (err error) {
	return forEach(b.db.Where(&common.File{UploadID: uploadID}), f)
}

// ForEachRemovedFile execute f for each file with the status "removed"
func (b *Backend) ForEachRemovedFile(f func(file *common.File) error) (err error) {
	return forEach(b.db.Where(&common.File{Status: common.FileRemoved}), f)
}

// NextProcessingFile returns the processing file that has waited the longest for the webhook ( nil and no error if not found )
// Nobody else gets it before the end of the reservation
func (b *Backend) NextProcessingFile(reserved time.Time) (*common.File, error) {
	for {
		file := &common.File{}
		err := b.db.Where("status = ? AND webhook_at BETWEEN 1 AND ?", common.FileProcessing, time.Now().Unix()).Order("webhook_at").Take(file).Error
		if err == gorm.ErrRecordNotFound {
			return nil, nil
		} else if err != nil {
			return nil, err
		}

		result := b.db.Model(&common.File{}).Where("id = ? AND webhook_at = ?", file.ID, file.WebhookAt).Update("webhook_at", reserved.Unix())
		if result.Error != nil {
			return nil, result.Error
		}
		if result.RowsAffected == 1 {
			return file, nil
		}
		// Someone else got it first
	}
}

// UpdateFileWebhookAt changes when a processing file can be sent to the webhook
func (b *Backend) UpdateFileWebhookAt(file *common.File, at time.Time) error {
	return b.db.Model(&common.File{}).Where(&common.File{ID: file.ID}).Update("webhook_at", at.Unix()).Error
}

// ForEachFile execute f for every file in the database
func (b *Backend) ForEachFile(f func(file *common.File) error) (err error) {
	return forEach(b.db, f)
}
