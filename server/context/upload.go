package context

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/dustin/go-humanize"

	"github.com/root-gg/plik/server/common"
)

// CreateUpload from params and context (check configuration and default values, generate upload and file IDs, ... )
func (ctx *Context) CreateUpload(params *common.Upload) (upload *common.Upload, err error) {
	upload = common.NewUpload()

	if ctx.GetSourceIP() != nil {
		upload.RemoteIP = ctx.GetSourceIP().String()
	}

	// Set user
	err = ctx.setUser(upload)
	if err != nil {
		return nil, err
	}

	// Set user configurable parameters
	err = ctx.setParams(upload, params)
	if err != nil {
		return nil, err
	}

	// Set TTL
	err = ctx.setTTL(upload, params)
	if err != nil {
		return nil, err
	}

	// Set password
	if params.ProtectedByPassword && params.Password == "" {
		return nil, fmt.Errorf("upload password is empty")
	}
	err = ctx.setPassword(upload, params.Login, params.Password)
	if err != nil {
		return nil, err
	}

	// Handle files
	err = ctx.setFiles(upload, params.Files)
	if err != nil {
		return nil, err
	}

	// Check user total uploaded size
	err = ctx.CheckUserFreeSpaceForUpload(upload)
	if err != nil {
		return nil, err
	}

	return upload, nil
}

// CheckUserTotalUploadedSize checks if the user has enough space to add this many bytes
func (ctx *Context) CheckUserTotalUploadedSize(user *common.User, adding int64) error {
	maxSize := ctx.GetMaxUserSize(user)

	// Unlimited
	if maxSize <= 0 {
		return nil
	}

	stats, err := ctx.GetMetadataBackend().GetUserStatistics(user.ID, nil)
	if err != nil {
		ctx.GetLogger().Criticalf("unable to get user statistics : %s", err)
		return errors.New("unable to get user statistics")
	}

	// Check user user upload size
	if stats.TotalSize+adding > maxSize {
		return fmt.Errorf("maximum user upload size reached. (%s)", humanize.Bytes(uint64(maxSize)))
	}

	return nil
}

// CheckUserFreeSpaceForUpload checks if context user has enough space to add this upload
func (ctx *Context) CheckUserFreeSpaceForUpload(upload *common.Upload) error {
	maxSize := ctx.GetMaxUserSize(ctx.GetUser())

	// Unlimited
	if maxSize <= 0 {
		return nil
	}

	// Compute upload size
	uploadSize := int64(0)
	if upload != nil {
		for _, file := range upload.Files {
			if file.Size > 0 {
				uploadSize += file.Size
			}
		}
	}

	// Check user user upload size
	if uploadSize > maxSize {
		return fmt.Errorf("maximum user upload size reached. (%s)", humanize.Bytes(uint64(maxSize)))
	}

	return ctx.CheckUserTotalUploadedSize(ctx.GetUser(), uploadSize)
}

// GetUploadOwner returns the user who created the upload, nil if it's anonymous.
// The files of an upload count for its owner, so their limits apply, even when someone else adds a file.
func (ctx *Context) GetUploadOwner(upload *common.Upload) (*common.User, error) {
	if upload.User == "" {
		return nil, nil // GetUser("") returns any user
	}
	return ctx.GetMetadataBackend().GetUser(upload.User)
}

// GetMaxUserSize returns the maximum total size of the user, or the one of the server
func (ctx *Context) GetMaxUserSize(user *common.User) int64 {
	if user == nil {
		return -1
	}
	if user.MaxUserSize > 0 {
		return user.MaxUserSize
	}
	if user.MaxUserSize < 0 {
		return -1
	}
	return ctx.GetConfig().MaxUserSize
}

func (ctx *Context) setUser(upload *common.Upload) (err error) {
	config := ctx.GetConfig()
	user := ctx.GetUser()
	token := ctx.GetToken()

	if config.FeatureAuthentication == common.FeatureForced && user == nil {
		return fmt.Errorf("anonymous uploads are disabled")
	}

	if config.FeatureAuthentication == common.FeatureDisabled && user != nil {
		return fmt.Errorf("authentication is disabled")
	}

	if user != nil {
		upload.User = user.ID
		if token != nil {
			upload.Token = token.Token
		}
	}

	return nil
}

func (ctx *Context) setParams(upload *common.Upload, params *common.Upload) (err error) {
	config := ctx.GetConfig()

	upload.OneShot = params.OneShot
	if upload.OneShot && config.FeatureOneShot == common.FeatureDisabled {
		return fmt.Errorf("one shot uploads are disabled")
	} else if !upload.OneShot && config.FeatureOneShot == common.FeatureForced {
		upload.OneShot = true
	}

	upload.Removable = params.Removable
	if upload.Removable && config.FeatureRemovable == common.FeatureDisabled {
		return fmt.Errorf("removable uploads are disabled")
	} else if !upload.Removable && config.FeatureRemovable == common.FeatureForced {
		upload.Removable = true
	}

	upload.Stream = params.Stream
	if upload.Stream && config.FeatureStream == common.FeatureDisabled {
		return fmt.Errorf("streaming uploads are disabled")
	} else if !upload.Stream && config.FeatureStream == common.FeatureForced {
		return fmt.Errorf("streaming uploads are required")
	}

	if params.ShortLink && config.FeatureShortLink == common.FeatureDisabled {
		return fmt.Errorf("short links are disabled")
	} else if params.ShortLink || config.FeatureShortLink == common.FeatureForced {
		upload.ShortID = new(common.GenerateShortID(config.ShortLinkLength))
	}

	if config.FeatureComments == common.FeatureDisabled {
		upload.Comments = ""
	} else if config.FeatureComments == common.FeatureForced && strings.TrimSpace(params.Comments) == "" {
		return fmt.Errorf("upload comments are required")
	} else {
		upload.Comments = params.Comments
	}

	if len(upload.Comments) > 32768 {
		return fmt.Errorf("comment is too long (max 32768 bytes)")
	}

	upload.E2EE = params.E2EE
	if upload.E2EE != "" && config.FeatureE2EE == common.FeatureDisabled {
		return fmt.Errorf("end-to-end encryption is disabled")
	}
	if upload.E2EE != "" && !common.IsValidE2EEScheme(upload.E2EE) {
		return fmt.Errorf("invalid e2ee scheme %q", upload.E2EE)
	}

	return nil
}

// SetTTL adjust TTL parameters accordingly to default and max TTL
func (ctx *Context) setTTL(upload *common.Upload, params *common.Upload) (err error) {
	config := ctx.GetConfig()

	// When ExtendTTL is enabled the upload expiration date will be extended by TTL
	// each time an upload file is downloaded
	if params.ExtendTTL && config.FeatureExtendTTL == common.FeatureDisabled {
		return fmt.Errorf("extend TTL is disabled")
	} else if config.FeatureExtendTTL == common.FeatureForced {
		upload.ExtendTTL = true
	} else {
		upload.ExtendTTL = params.ExtendTTL
	}

	if config.FeatureSetTTL == common.FeatureDisabled {
		upload.TTL = config.DefaultTTL
	} else {
		TTL := params.TTL
		// TTL = Time in second before the upload expiration
		// >0 	-> TTL specified
		// 0 	-> No TTL specified : default value from configuration
		// <0	-> No expiration
		if TTL == 0 {
			TTL = config.DefaultTTL
		}

		maxTTL := config.MaxTTL

		// Override maxTTL with user specific limit
		user := ctx.GetUser()
		if user != nil && user.MaxTTL != 0 {
			maxTTL = user.MaxTTL
		}

		if maxTTL > 0 {
			if TTL <= 0 {
				return fmt.Errorf("cannot set infinite TTL (maximum allowed is : %d)", maxTTL)
			}
			if TTL > maxTTL {
				return fmt.Errorf("invalid TTL. (maximum allowed is : %d)", maxTTL)
			}
		}

		upload.TTL = TTL
	}

	upload.CreatedAt = time.Now()
	upload.ExtendExpirationDate()

	return nil
}

func (ctx *Context) setPassword(upload *common.Upload, login string, password string) (err error) {
	config := ctx.GetConfig()
	if config.FeaturePassword == common.FeatureDisabled && password != "" {
		return fmt.Errorf("upload password protection is disabled")
	} else if config.FeaturePassword == common.FeatureForced && password == "" {
		return fmt.Errorf("server only accept uploads protected by password")
	}

	if password == "" {
		return nil
	}

	if len(login) > 128 {
		return fmt.Errorf("login too long (max 128 characters)")
	}
	if len(password) > 128 {
		return fmt.Errorf("password too long (max 128 characters)")
	}

	if login != "" {
		upload.Login = login
	} else {
		upload.Login = "plik"
	}

	upload.ProtectedByPassword = true

	// Hash credentials with bcrypt(sha256(base64(login:password)))
	// SHA-256 pre-hash removes bcrypt's 72-byte input limit
	upload.Password, err = common.HashUploadPassword(upload.Login, password)
	if err != nil {
		return fmt.Errorf("unable to generate password hash : %s", err)
	}

	return nil
}

func (ctx *Context) setFiles(upload *common.Upload, files []*common.File) (err error) {
	config := ctx.GetConfig()

	// Limit number of files per upload
	if len(files) > config.MaxFilePerUpload {
		return fmt.Errorf("too many files. maximum is %d", config.MaxFilePerUpload)
	}

	// Create and check files
	maxFileSize := ctx.GetMaxFileSize(ctx.GetUser())
	for _, fileParams := range files {
		file, err := ctx.CreateFile(upload, fileParams)
		if err != nil {
			return err
		}
		if maxFileSize > 0 && file.Size > maxFileSize {
			return fmt.Errorf("file is too big (%s), maximum file size is %s", humanize.Bytes(uint64(file.Size)), humanize.Bytes(uint64(maxFileSize)))
		}
		upload.Files = append(upload.Files, file)
	}

	return nil
}

// CreateFile prepares a new file object to be persisted in DB ( create file ID, link upload ID, check name, ... )
// upload.Files must hold the files already in the upload, as two of them can't have the same name
func (ctx *Context) CreateFile(upload *common.Upload, params *common.File) (file *common.File, err error) {
	if upload.ID == "" {
		return nil, fmt.Errorf("upload not initialized")
	}

	file = common.NewFile()
	file.Status = common.FileMissing
	file.UploadID = upload.ID

	file.Name = params.Name
	file.Type = params.Type
	file.Size = params.Size
	file.Reference = params.Reference

	if file.Name == "" {
		return nil, fmt.Errorf("missing file name")
	}

	// Check file name length
	if len(file.Name) > 1024 {
		return nil, fmt.Errorf("file name %s... is too long, maximum length is 1024 characters", file.Name[:20])
	}

	if upload.GetFileByName(file.Name) != nil {
		return nil, fmt.Errorf("a file named %q is already in this upload", file.Name)
	}

	return file, nil
}

// GetMaxFileSize returns the maximum file size of the user, or the one of the server
func (ctx *Context) GetMaxFileSize(user *common.User) int64 {
	if user != nil && user.MaxFileSize != 0 {
		return user.MaxFileSize
	}

	return ctx.GetConfig().MaxFileSize
}
