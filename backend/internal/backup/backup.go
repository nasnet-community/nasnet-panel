// Package backup saves the router backups the panel makes by itself and removes the old ones.
package backup

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strconv"
	"strings"
	"time"

	"nasnet-panel/internal/db"
	"nasnet-panel/pkg/routeros"

	"github.com/jmoiron/sqlx"
)

// FileTimeLayout is the time in the name of a backup file.
const FileTimeLayout = "2006-01-02_15-04-05"

// SettingKeyKeep is the app setting for how many automatic backups stay on the router.
const SettingKeyKeep = db.SettingKeyAutoBackupKeep

const (
	automaticPrefix = "auto_"
	fileExtension   = ".backup"
	exportExtension = ".rsc"

	defaultKeep = 5
)

// MaxKeep is the largest number of automatic backups that can be kept.
const MaxKeep = 100

// Router is what the package needs of a router.
type Router interface {
	EnsureNasnetPanelDir() error
	EnsureDir(dir string) error
	BackupSystem(name string) error
	ListBackupFiles() ([]routeros.FileInfo, error)
	FileExists(name string) (bool, error)
	DeleteFile(name string) error
}

// AutomaticName returns the name, without extension, of an automatic backup made at t. The prefix
// tells it apart from the backups users make, which are never removed.
func AutomaticName(t time.Time) string {
	return automaticPrefix + t.Format(FileTimeLayout)
}

// Save saves a backup under name, without extension, in the backups directory and returns its path.
func Save(router Router, name string) (string, error) {
	if err := router.EnsureNasnetPanelDir(); err != nil {
		return "", fmt.Errorf("failed to prepare the backups directory: %w", err)
	}
	if err := router.EnsureDir(routeros.NasnetBackupsDir); err != nil {
		return "", fmt.Errorf("failed to prepare the backups directory: %w", err)
	}
	path := routeros.NasnetBackupsDir + "/" + name
	if err := router.BackupSystem(path); err != nil {
		return "", err
	}
	return path + fileExtension, nil
}

// SaveAutomatic saves an automatic backup of the router at host and then removes the oldest ones
// beyond keep. It returns a *ConflictError when another backup operation is running there. Old
// backups that cannot be removed don't fail it.
func SaveAutomatic(router Router, host string, keep int) error {
	if running := Begin(host, OperationBackup); running != "" {
		return &ConflictError{Running: running}
	}
	defer End(host)

	name := AutomaticName(time.Now())
	if _, err := Save(router, name); err != nil {
		return err
	}
	if err := removeOld(router, name, keep); err != nil {
		log.Printf("[backup] failed to remove old automatic backups on %s: %v", host, err)
	}
	return nil
}

// Prune removes the oldest automatic backups of the router at host beyond keep, but never the one
// called newest, which was just made. It does nothing while another backup operation runs there.
func Prune(router Router, host, newest string, keep int) {
	if running := Begin(host, OperationDelete); running != "" {
		log.Printf("[backup] old automatic backups on %s were not removed: a %s is in progress", host, running)
		return
	}
	defer End(host)

	if err := removeOld(router, newest, keep); err != nil {
		log.Printf("[backup] failed to remove old automatic backups on %s: %v", host, err)
	}
}

func removeOld(router Router, newest string, keep int) error {
	files, err := router.ListBackupFiles()
	if err != nil {
		return err
	}

	var old []string
	left := keep
	for i := range files {
		name := strings.TrimSuffix(strings.TrimPrefix(files[i].Name, routeros.NasnetBackupsDir+"/"), fileExtension)
		switch {
		case name == newest:
			left--
		case isAutomatic(name):
			old = append(old, name)
		}
	}
	// The files come newest first.
	if len(old) <= left {
		return nil
	}

	var errs []error
	for _, name := range old[left:] {
		path := routeros.NasnetBackupsDir + "/" + name
		errs = append(errs, router.DeleteFile(path+fileExtension))

		// The wizard saves an export next to its backup.
		exists, err := router.FileExists(path + exportExtension)
		if err == nil && exists {
			err = router.DeleteFile(path + exportExtension)
		}
		errs = append(errs, err)
	}
	return errors.Join(errs...)
}

// isAutomatic is strict, so a file a user named auto_something stays.
func isAutomatic(name string) bool {
	stamp, ok := strings.CutPrefix(name, automaticPrefix)
	if !ok {
		return false
	}
	_, err := time.Parse(FileTimeLayout, stamp)
	return err == nil
}

// Keep returns how many automatic backups stay on the router whose database conn is: the stored
// setting, or the default when there is no valid one. When the setting cannot be read it returns
// MaxKeep, so no backup the user asked to keep is removed.
func Keep(ctx context.Context, conn *sqlx.DB) int {
	setting, err := db.GetSetting(ctx, conn, SettingKeyKeep)
	if errors.Is(err, db.ErrSettingNotFound) {
		return defaultKeep
	}
	if err != nil {
		log.Printf("[backup] failed to read how many automatic backups to keep: %v", err)
		return MaxKeep
	}
	return parseKeep(setting.Value)
}

func parseKeep(value string) int {
	keep, err := strconv.Atoi(strings.TrimSpace(value))
	if err != nil || keep < 1 || keep > MaxKeep {
		return defaultKeep
	}
	return keep
}
