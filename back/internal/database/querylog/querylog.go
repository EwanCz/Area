// Package querylog is the GORM logger of the back end, shared by package
// database and by the test databases of dbtest, which database's own tests
// import.
package querylog

import (
	"log/slog"
	"time"

	"gorm.io/gorm/logger"
)

// New logs failed and slow queries through the default slog logger, without
// the values bound to them: they hold password hashes, emails and workflow
// parameters that have no place in the logs. A read that finds no row is an
// answer, not a failure: an unknown username or another user's workflow is not
// logged as an error. The threshold and the level are GORM's defaults.
func New() logger.Interface {
	return logger.NewSlogLogger(slog.Default(), logger.Config{
		SlowThreshold:             200 * time.Millisecond,
		LogLevel:                  logger.Warn,
		ParameterizedQueries:      true,
		IgnoreRecordNotFoundError: true,
	})
}
