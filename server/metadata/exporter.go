package metadata

import (
	"database/sql"
	"encoding/gob"
	"io"
	"os"

	"github.com/golang/snappy"
	"gorm.io/gorm"

	"github.com/root-gg/plik/server/common"
)

type metadataType int

const (
	metadataTypeUpload metadataType = iota
	metadataTypeFile
	metadataTypeUser
	metadataTypeToken
	metadataTypeSetting
	metadataTypeDailyStats
)

type object struct {
	Type   metadataType
	Object any
}

type exporter struct {
	writer     io.WriteCloser
	compressor *snappy.Writer
	encoder    *gob.Encoder
}

func newExporter(path string) (e *exporter, err error) {
	e = &exporter{}

	// Open file for writing
	e.writer, err = os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0600)
	if err != nil {
		return nil, err
	}

	// Snappy compressor
	e.compressor = snappy.NewBufferedWriter(e.writer)

	// Gob encoder
	gob.Register(&common.Upload{})
	gob.Register(&common.File{})
	gob.Register(&common.User{})
	gob.Register(&common.Token{})
	gob.Register(&common.Setting{})
	gob.Register(&common.DailyStats{})
	e.encoder = gob.NewEncoder(e.compressor)

	return e, nil
}

func (e *exporter) close() (err error) {
	err = e.compressor.Close()
	if err != nil {
		return err
	}
	err = e.writer.Close()
	if err != nil {
		return err
	}
	return nil
}

// Export exports all metadata from the backend to a compressed binary file
func (b *Backend) Export(path string) (err error) {
	e, err := newExporter(path)
	if err != nil {
		return err
	}

	defer func() {
		closeErr := e.close()
		if err == nil {
			err = closeErr
		}
		if err != nil {
			_ = os.Remove(path) // it would import without an error
		}
	}()

	// Read all the tables at the same instant: files without their upload can't be imported
	snapshot := &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true}
	return b.db.Transaction(func(tx *gorm.DB) error {
		return b.export(e, tx)
	}, snapshot)
}

func (b *Backend) export(e *exporter, tx *gorm.DB) (err error) {
	err = exportRows[common.User](b, e, tx, metadataTypeUser, "users")
	if err != nil {
		return err
	}
	err = exportRows[common.Token](b, e, tx, metadataTypeToken, "tokens")
	if err != nil {
		return err
	}
	// The removed uploads too: their files can't be imported without them
	err = exportRows[common.Upload](b, e, tx.Unscoped(), metadataTypeUpload, "uploads")
	if err != nil {
		return err
	}
	err = exportRows[common.File](b, e, tx, metadataTypeFile, "files")
	if err != nil {
		return err
	}
	err = exportRows[common.Setting](b, e, tx, metadataTypeSetting, "settings")
	if err != nil {
		return err
	}
	return exportRows[common.DailyStats](b, e, tx.Order("day"), metadataTypeDailyStats, "daily statistics")
}

// exportRows writes each row of the query to the file, name is for the log
func exportRows[T any](b *Backend, e *exporter, query *gorm.DB, dataType metadataType, name string) error {
	count := 0
	err := forEach(query, func(row *T) error {
		count++
		return e.encoder.Encode(&object{Type: dataType, Object: row})
	})
	if err != nil {
		return err
	}
	b.log.Infof("exported %d %s", count, name)
	return nil
}
