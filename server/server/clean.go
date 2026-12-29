package server

import (
	"crypto/rand"
	"fmt"
	"math/big"
	"time"

	"github.com/root-gg/plik/server/common"
)

/*
  Plik cleaning design :
    - Uploads and files can be removed from the server by two actions :
      - Manually from the : UI / API / Command line
      - Automatically when the upload TTL expires

    - When this happens :
      - The upload is only soft deleted from the metadata database
      - All the upload files status are updated to Removed
      - From this moment the upload and its files won't be accessible anymore

    - The background cleaning routine :
      - Is triggered periodically by a running Plik server with IsAutoClean true
      - Can be triggered manually from the CLI

      1 Mark expired uploads and files as removed and ready to be cleaned
      2 Deletes all the removed files from the data backend
      3 Deletes the removed uploads and their files from the metadata backend
*/

// UploadsCleaningRoutine periodically remove expired uploads
func (ps *PlikServer) uploadsCleaningRoutine() {
	log := ps.config.NewLogger()
	for {
		ps.mu.Lock()
		done := ps.done
		ps.mu.Unlock()

		if done {
			break
		}
		// Sleep between 5 and 10 minutes
		// This is a dirty trick to avoid frontends doing this at the same time
		r, _ := rand.Int(rand.Reader, big.NewInt(int64(ps.cleaningRandomDelay)))
		randomSleep := r.Int64() + int64(ps.cleaningMinOffset)

		log.Infof("Will clean old uploads in %d seconds.", randomSleep)
		select {
		case <-time.After(time.Duration(randomSleep) * time.Second):
		case <-ps.close:
			return
		}
		log.Infof("Cleaning expired uploads...")

		ps.Clean()
	}
}

// Clean delete expired data and metadata
func (ps *PlikServer) Clean() {
	log := ps.config.NewLogger()

	start := time.Now()
	stats := &common.CleaningStats{}

	// 1 - soft delete expired uploads
	removed, err := ps.metadataBackend.RemoveExpiredUploads()
	if removed > 0 {
		log.Infof("removed %d expired uploads", removed)
	}
	if err != nil {
		log.Warning(err.Error())
	}
	stats.RemovedUploads = removed

	// 2 - delete removed files
	deleted, err := ps.DeleteRemovedFiles()
	if deleted > 0 {
		log.Infof("deleted %d removed files", deleted)
	}
	if err != nil {
		log.Warning(err.Error())
	}
	stats.DeletedFiles = deleted

	// 3 - delete removed uploads
	deletedUploads, err := ps.metadataBackend.DeleteRemovedUploads()
	if deletedUploads > 0 {
		log.Infof("deleted %d removed uploads", deletedUploads)
	}
	if err != nil {
		log.Warning(err.Error())
	}
	stats.DeletedUploads = deletedUploads

	// 4 - delete orphan files and tokens
	files, tokens, err := ps.metadataBackend.DeleteOrphans()
	if err != nil {
		log.Warning(err.Error())
	}
	stats.OrphanFilesCleaned = files
	stats.OrphanTokensCleaned = tokens

	// 5 - clean expired CLI auth sessions
	cliSessions, err := ps.metadataBackend.DeleteExpiredCLIAuthSessions()
	if cliSessions > 0 {
		log.Infof("cleaned %d expired CLI auth sessions", cliSessions)
	}
	if err != nil {
		log.Warning(err.Error())
	}

	elapsed := time.Since(start)
	ps.metrics.UpdateCleaningStatistics(stats, elapsed)
}

// DeleteRemovedFiles delete "removed" files from the data backend
func (ps *PlikServer) DeleteRemovedFiles() (deleted int, err error) {
	log := ps.config.NewLogger()

	var errors []error
	f := func(file *common.File) (err error) {
		err = ps.dataBackend.DeleteFile(file)
		if err != nil {
			errors = append(errors, err)
			log.Warningf("unable to delete file %s/%s : %s, will retry", file.UploadID, file.ID, err)
			return nil
		}

		err = ps.metadataBackend.UpdateFileStatus(file, common.FileRemoved, common.FileDeleted)
		if err != nil {
			errors = append(errors, err)
			log.Warningf("unable to update deleted file %s/%s : %s, will retry", file.UploadID, file.ID, err)
			return nil
		}

		deleted++
		return nil
	}

	err = ps.metadataBackend.ForEachRemovedFile(f)
	if err != nil {
		return deleted, err
	}
	if len(errors) > 0 {
		return deleted, fmt.Errorf("unable to delete %d files", len(errors))
	}
	return deleted, nil
}
