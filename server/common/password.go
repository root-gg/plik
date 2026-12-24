package common

import (
	"crypto/sha256"
	"fmt"
	"strings"

	"github.com/root-gg/utils"
	"golang.org/x/crypto/bcrypt"
)

// HashUploadPassword hashes upload credentials using bcrypt(sha256(base64(login:password))).
// The SHA-256 pre-hash produces a fixed 32-byte (64-hex) digest, removing bcrypt's
// 72-byte input limit and allowing arbitrarily long credentials.
func HashUploadPassword(login string, password string) (string, error) {
	b64 := EncodeAuthBasicHeader(login, password)
	digest := sha256.Sum256([]byte(b64))
	hash, err := bcrypt.GenerateFromPassword(fmt.Appendf(nil, "%x", digest), bcrypt.DefaultCost)
	if err != nil {
		return "", err
	}
	return string(hash), nil
}

// CheckUploadPassword checks a password against the login and the hash saved with the upload.
func CheckUploadPassword(upload *Upload, password string) bool {
	b64 := EncodeAuthBasicHeader(upload.Login, password)

	if !strings.HasPrefix(upload.Password, "$2") {
		// Legacy MD5 hash (old uploads, will expire naturally)
		md5sum, err := utils.Md5sum(b64)
		return err == nil && md5sum == upload.Password
	}

	digest := sha256.Sum256([]byte(b64))
	err := bcrypt.CompareHashAndPassword([]byte(upload.Password), fmt.Appendf(nil, "%x", digest))
	return err == nil
}
