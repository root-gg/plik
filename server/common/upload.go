package common

import (
	"fmt"
	"net/url"
	"slices"
	"time"

	"gorm.io/gorm"
)

// Upload object
type Upload struct {
	ID string `json:"id"`

	// ShortLink asks for a short link when creating the upload. The answer has a ShortID instead.
	ShortLink bool `json:"shortLink,omitempty" gorm:"-"`
	// ShortID is nil without a short link, because the unique index would refuse a second empty value.
	ShortID *string `json:"shortId,omitempty" gorm:"size:16;uniqueIndex:idx_upload_short_id"`

	TTL       int  `json:"ttl"`
	ExtendTTL bool `json:"extend_ttl"`

	DownloadDomain string `json:"downloadDomain" gorm:"-"`
	DownloadURL    string `json:"downloadURL,omitempty" gorm:"-"` // Computed: DownloadDomain + Path
	RemoteIP       string `json:"uploadIp,omitempty"`
	Comments       string `json:"comments"`
	E2EE           string `json:"e2ee,omitempty" gorm:"column:e2ee"`

	Files []*File `json:"files"`

	UploadToken string `json:"uploadToken,omitempty"`
	User        string `json:"user,omitempty" gorm:"index:idx_upload_user"`
	Token       string `json:"token,omitempty" gorm:"index:idx_upload_user_token"`

	IsAdmin bool `json:"admin" gorm:"-"`

	Stream    bool `json:"stream"`
	OneShot   bool `json:"oneShot"`
	Removable bool `json:"removable"`

	ProtectedByPassword bool   `json:"protectedByPassword"`
	Login               string `json:"login,omitempty"`
	Password            string `json:"password,omitempty"`

	CreatedAt time.Time      `json:"createdAt"`
	DeletedAt gorm.DeletedAt `json:"-" gorm:"index:idx_upload_deleted_at"`
	ExpireAt  *time.Time     `json:"expireAt" gorm:"index:idx_upload_expire_at"`
}

// validE2EESchemes is the whitelist of allowed e2ee scheme values
var validE2EESchemes = []string{"age"}

// IsValidE2EEScheme checks if the given scheme is a known E2EE encryption scheme
func IsValidE2EEScheme(scheme string) bool {
	return slices.Contains(validE2EESchemes, scheme)
}

// NewUpload creates a new upload object
func NewUpload() (upload *Upload) {
	upload = &Upload{}
	upload.GenerateID()
	upload.GenerateUploadToken()
	return upload
}

// GenerateID generate a new Upload ID and UploadToken
func (upload *Upload) GenerateID() {
	upload.ID = GenerateRandomID(16)
}

// GenerateUploadToken generate a new UploadToken
func (upload *Upload) GenerateUploadToken() {
	upload.UploadToken = GenerateRandomID(32)
}

// NewFile creates a new file and add it to the current upload
func (upload *Upload) NewFile() (file *File) {
	file = NewFile()
	upload.Files = append(upload.Files, file)
	file.UploadID = upload.ID
	return file
}

// GetFile get file with ID from upload files. Return nil if not found
func (upload *Upload) GetFile(ID string) (file *File) {
	for _, file := range upload.Files {
		if file.ID == ID {
			return file
		}
	}

	return nil
}

// GetFileByReference get file with Reference from upload files. Return nil if not found
func (upload *Upload) GetFileByReference(ref string) (file *File) {
	for _, file := range upload.Files {
		if file.Reference == ref {
			return file
		}
	}

	return nil
}

// GetFileByName get file with this exact name from upload files. Return nil if not found
// Removed and deleted files are ignored, so their name can be used again
func (upload *Upload) GetFileByName(name string) (file *File) {
	for _, file := range upload.Files {
		if file.Name == name && file.Status != FileRemoved && file.Status != FileDeleted {
			return file
		}
	}

	return nil
}

// GetURLPath returns the path of the page of the upload, the short link if it has one.
func (upload *Upload) GetURLPath() string {
	if upload.ShortID != nil {
		return "/" + *upload.ShortID
	}
	return "/#/?id=" + upload.ID
}

// GetFileURLPath returns the path of the download link of a file, the short link if the upload has one.
// A streamed file keeps its long link: with several servers, its IDs tell which one has the stream.
func (upload *Upload) GetFileURLPath(file *File) string {
	name := url.PathEscape(file.Name)
	if upload.Stream {
		return fmt.Sprintf("/stream/%s/%s/%s", upload.ID, file.ID, name)
	}
	if upload.ShortID != nil {
		return fmt.Sprintf("/%s/%s", *upload.ShortID, name)
	}
	return fmt.Sprintf("/file/%s/%s/%s", upload.ID, file.ID, name)
}

// Sanitize clear some fields to hide sensitive information from the API.
func (upload *Upload) Sanitize(config *Configuration) {
	upload.RemoteIP = ""
	upload.Login = ""
	upload.Password = ""
	upload.User = ""
	upload.Token = ""

	if !upload.IsAdmin {
		upload.UploadToken = ""
	}

	upload.DownloadDomain = config.DownloadDomain // kept for backward compatibility
	upload.DownloadURL = config.DownloadURL       // new: includes Path
	for _, file := range upload.Files {
		file.Sanitize()

		if !upload.IsAdmin {
			file.Downloads = 0
			file.LastDownloadedAt = nil
		}
	}
}

// ExtendExpirationDate extends the upload expiration date by TTL
func (upload *Upload) ExtendExpirationDate() {
	if upload.TTL > 0 {
		deadline := time.Now().Add(time.Duration(upload.TTL) * time.Second)
		upload.ExpireAt = &deadline
	}
}

// IsExpired check if the upload is expired
func (upload *Upload) IsExpired() bool {
	if upload.ExpireAt != nil {
		if time.Now().After(*upload.ExpireAt) {
			return true
		}
	}
	return false
}

// InitializeForTests initialize upload for database insert without config checks and override for testing purpose
func (upload *Upload) InitializeForTests() {
	if upload.ID == "" {
		upload.GenerateID()
	}

	upload.ExtendExpirationDate()

	for _, file := range upload.Files {
		if file.ID == "" {
			file.GenerateID()
		}
		file.UploadID = upload.ID
		if file.Status == "" {
			file.Status = FileMissing
		}
	}
}
