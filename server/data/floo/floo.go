package floo

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
	"github.com/root-gg/utils"

	"github.com/root-gg/plik/server/common"
	"github.com/root-gg/plik/server/data"
)

// Ensure Floo Data Backend implements data.Backend interface
var _ data.Backend = (*Backend)(nil)

// Floo file storage is S3-compatible : buckets are provisioned by Floo
// ( declare a storage service in floo.app.toml ) and exposed through the
// Google Cloud Storage S3 interoperability endpoint using HMAC access keys.
// See https://getfloo.com/docs/guides/cloud-storage
const defaultEndpoint = "storage.googleapis.com"

// Config describes configuration for Floo data backend
//
// When Plik itself runs on Floo, the storage service credentials are
// injected in the environment ( STORAGE_BUCKET, STORAGE_S3_ENDPOINT,
// STORAGE_S3_ACCESS_KEY_ID, STORAGE_S3_SECRET_ACCESS_KEY, STORAGE_S3_REGION )
// and are used as defaults for the corresponding fields.
type Config struct {
	Endpoint        string
	AccessKeyID     string
	SecretAccessKey string
	Bucket          string
	Location        string
	Prefix          string
	PartSize        int64
}

// NewConfig instantiate a new default configuration
// and override it with configuration passed as argument
func NewConfig(params map[string]any) (config *Config) {
	config = new(Config)
	config.Endpoint = endpointFromEnv()
	config.AccessKeyID = os.Getenv("STORAGE_S3_ACCESS_KEY_ID")
	config.SecretAccessKey = os.Getenv("STORAGE_S3_SECRET_ACCESS_KEY")
	config.Bucket = os.Getenv("STORAGE_BUCKET")
	config.Location = "auto" // Floo storage region is "auto"
	if region := os.Getenv("STORAGE_S3_REGION"); region != "" {
		config.Location = region
	}
	config.PartSize = 16 * 1024 * 1024 // 16MiB
	utils.Assign(config, params)
	return
}

// endpointFromEnv returns the S3 endpoint injected by Floo without scheme
// ( the minio client expects a host, the scheme is derived from UseSSL )
func endpointFromEnv() string {
	endpoint := os.Getenv("STORAGE_S3_ENDPOINT")
	endpoint = strings.TrimPrefix(endpoint, "https://")
	endpoint = strings.TrimPrefix(endpoint, "http://")
	if endpoint == "" {
		return defaultEndpoint
	}
	return endpoint
}

// Validate check config parameters
func (config *Config) Validate() error {
	if config.Endpoint == "" {
		return fmt.Errorf("missing endpoint")
	}
	if config.AccessKeyID == "" {
		return fmt.Errorf("missing access key ID")
	}
	if config.SecretAccessKey == "" {
		return fmt.Errorf("missing secret access key")
	}
	if config.Bucket == "" {
		return fmt.Errorf("missing bucket name")
	}
	if config.PartSize < 5*1024*1024 {
		return fmt.Errorf("invalid part size: must be at least 5MiB")
	}
	return nil
}

// Backend object
type Backend struct {
	config *Config
	client *minio.Client
}

// NewBackend instantiate a new Floo Data Backend
// from configuration passed as argument
func NewBackend(config *Config) (b *Backend, err error) {
	b = new(Backend)
	b.config = config

	err = b.config.Validate()
	if err != nil {
		return nil, fmt.Errorf("invalid floo data backend config : %s", err)
	}

	b.client, err = minio.New(config.Endpoint, &minio.Options{
		Creds:  credentials.NewStaticV4(config.AccessKeyID, config.SecretAccessKey, ""),
		Secure: true,
		Region: config.Location,
	})
	if err != nil {
		return nil, err
	}

	// Floo buckets are provisioned by Floo when the storage service is
	// declared ( floo.app.toml ) and cannot be created through the S3 API,
	// so only check that the configured bucket exists.
	exists, err := b.client.BucketExists(context.TODO(), config.Bucket)
	if err != nil {
		return nil, fmt.Errorf("unable to check if bucket %s exists : %s", config.Bucket, err)
	}
	if !exists {
		return nil, fmt.Errorf("bucket %s does not exist : declare a storage service on Floo to provision it", config.Bucket)
	}

	return b, nil
}

// GetFile implementation for Floo Data Backend
func (b *Backend) GetFile(file *common.File) (reader io.ReadSeekCloser, err error) {
	objectName := b.getObjectName(file.UploadID, file.ID)

	obj, err := b.client.GetObject(context.TODO(), b.config.Bucket, objectName, minio.GetObjectOptions{})
	if err != nil {
		return nil, fmt.Errorf("unable to get floo object %s : %s", objectName, err)
	}

	// Peek to check if the object exists (GetObject does only basic checking)
	if _, err := obj.Stat(); err != nil {
		_ = obj.Close()
		return nil, fmt.Errorf("unable to get floo object %s : %s", objectName, err)
	}

	return obj, nil
}

// AddFile implementation for Floo Data Backend
//
// Same buffer-then-decide strategy as the S3 backend :
//   - Read up to PartSize bytes from the stream
//   - If EOF is reached: single PUT with the exact size
//   - If more data remains: multipart upload
func (b *Backend) AddFile(file *common.File, fileReader io.Reader) (err error) {
	putOpts := minio.PutObjectOptions{ContentType: file.Type}

	objectName := b.getObjectName(file.UploadID, file.ID)
	partSize := uint64(b.config.PartSize)

	var buf bytes.Buffer
	n, readErr := io.CopyN(&buf, fileReader, int64(partSize)+1)

	switch {
	case readErr == io.EOF:
		// File fits in a single part
		_, err = b.client.PutObject(context.TODO(), b.config.Bucket, objectName,
			bytes.NewReader(buf.Bytes()), n, putOpts)

	case readErr == nil:
		// More data to come : multipart upload
		putOpts.PartSize = partSize
		combined := io.MultiReader(&buf, fileReader)
		_, err = b.client.PutObject(context.TODO(), b.config.Bucket, objectName,
			combined, -1, putOpts)

	default:
		err = readErr
	}

	if err != nil {
		return fmt.Errorf("unable to write floo object %s : %s", objectName, err)
	}

	return nil
}

// RemoveFile implementation for Floo Data Backend
func (b *Backend) RemoveFile(file *common.File) (err error) {
	objectName := b.getObjectName(file.UploadID, file.ID)

	// DeleteObject returns success even for non-existent objects on
	// S3-compatible APIs, and RemoveFile should not fail if the file
	// is not found, so a plain delete is enough here.
	err = b.client.RemoveObject(context.TODO(), b.config.Bucket, objectName, minio.RemoveObjectOptions{})
	if err != nil {
		return fmt.Errorf("unable to remove floo object %s : %s", objectName, err)
	}

	return nil
}

func (b *Backend) getObjectName(uploadID, fileID string) string {
	name := fmt.Sprintf("%s.%s", uploadID, fileID)
	if b.config.Prefix != "" {
		return fmt.Sprintf("%s/%s", b.config.Prefix, name)
	}
	return name
}
