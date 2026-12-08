package database

import (
	"context"
	"fmt"
	"log/slog"

	"xorm.io/xorm/log"
)

// XormSlog is the xorm log.Logger that writes through slog, as the "xorm"
// component. Its level is the handler's: SetLevel cannot change it.
type XormSlog struct {
	logger *slog.Logger
	isShow bool
}

var _ log.Logger = (*XormSlog)(nil)

// NewXormSlog returns the xorm logger of logger.
func NewXormSlog(logger *slog.Logger) *XormSlog {
	logger = logger.With(slog.String("component", "xorm"))
	return &XormSlog{logger: logger, isShow: true}
}

func (l *XormSlog) Debug(v ...any) {
	l.logger.Debug(fmt.Sprint(v...))
}

func (l *XormSlog) Debugf(format string, v ...any) {
	l.logger.Debug(fmt.Sprintf(format, v...))
}

// Error and Errorf log at Error: xorm reports through them errors it logs
// rather than returns, such as a failed sql.Scanner.Scan (xorm then falls
// back to its own conversion) or a failed version or auto-increment
// write-back after an insert.
func (l *XormSlog) Error(v ...any) {
	l.logger.Error(
		"xorm reported an error",
		slog.String("detail", fmt.Sprint(v...)),
	)
}

func (l *XormSlog) Errorf(format string, v ...any) {
	l.logger.Error(
		"xorm reported an error",
		slog.String("detail", fmt.Sprintf(format, v...)),
	)
}

func (l *XormSlog) Info(v ...any) {
	l.logger.Info(fmt.Sprint(v...))
}

func (l *XormSlog) Infof(format string, v ...any) {
	l.logger.Info(fmt.Sprintf(format, v...))
}

func (l *XormSlog) Warn(v ...any) {
	l.logger.Warn(fmt.Sprint(v...))
}

func (l *XormSlog) Warnf(format string, v ...any) {
	l.logger.Warn(fmt.Sprintf(format, v...))
}

// Level returns the most verbose level the handler enables, or LOG_OFF when
// it enables none.
func (l *XormSlog) Level() log.LogLevel {
	// The most verbose enabled level, so search from Debug up.
	for _, level := range []slog.Level{slog.LevelDebug, slog.LevelInfo, slog.LevelWarn, slog.LevelError} {
		if l.logger.Enabled(context.TODO(), level) {
			switch level {
			case slog.LevelDebug:
				return log.LOG_DEBUG
			case slog.LevelInfo:
				return log.LOG_INFO
			case slog.LevelWarn:
				return log.LOG_WARNING
			case slog.LevelError:
				return log.LOG_ERR
			}
		}
	}
	return log.LOG_OFF
}

func (l *XormSlog) SetLevel(level log.LogLevel) {
	l.logger.Warn("cannot set level for slog after created")
}

// ShowSQL turns SQL logging on, or sets it to show[0], as xorm's own
// loggers do.
func (l *XormSlog) ShowSQL(show ...bool) {
	l.isShow = len(show) == 0 || show[0]
}

func (l *XormSlog) IsShowSQL() bool {
	return l.isShow
}
