package archive

import (
	"errors"
	"io"

	"github.com/root-gg/plik/client/archive/tar"
	"github.com/root-gg/plik/client/archive/zip"
)

// Backend interface describe methods that the different
// types of archive backend must implement to work.
type Backend interface {
	Archive(files []string) (reader io.Reader, err error)
	Comments() (comments string)
	GetFileName(files []string) (name string)
}

// NewArchiveBackend creates the archive backend, "tar" or "zip", with the ArchiveOptions of the configuration
func NewArchiveBackend(name string, options map[string]any) (backend Backend, err error) {
	switch name {
	case "tar":
		backend, err = tar.NewTarBackend(options)
	case "zip":
		backend, err = zip.NewZipBackend(options)
	default:
		err = errors.New("Invalid archive backend")
	}
	return
}
