package common

// ServerStats server statistics
type ServerStats struct {
	Users            int   `json:"users"`
	Uploads          int   `json:"uploads"`
	AnonymousUploads int   `json:"anonymousUploads"`
	Files            int   `json:"files"`
	TotalSize        int64 `json:"totalSize"`
	AnonymousSize    int64 `json:"anonymousTotalSize"`
}

// UserStats user statistics
type UserStats struct {
	Uploads   int   `json:"uploads"`
	Files     int   `json:"files"`
	TotalSize int64 `json:"totalSize"`
}

// DailyStats statistics of one day
// They are never deleted, unlike the uploads they were computed from
type DailyStats struct {
	Day       string `json:"day" gorm:"primaryKey;size:10"` // UTC, YYYY-MM-DD
	Files     int    `json:"files"`                         // uploaded files
	TotalSize int64  `json:"totalSize"`                     // size of the uploaded files
	Downloads int64  `json:"downloads"`
}

// CleaningStats cleaning statistics
type CleaningStats struct {
	RemovedUploads      int
	DeletedFiles        int
	DeletedUploads      int
	OrphanFilesCleaned  int
	OrphanTokensCleaned int
}
