package xmysql

import (
	"testing"
	"time"

	"gorm.io/gorm/logger"
)

func TestLogModeCopiesLogger(t *testing.T) {
	origin := &DbLog{LogLevel: logger.Warn, SlowThreshold: time.Second}
	got := origin.LogMode(logger.Info).(*DbLog)
	if origin.LogLevel != logger.Warn {
		t.Fatalf("original mutated: %v", origin.LogLevel)
	}
	if got.LogLevel != logger.Info || got.SlowThreshold != time.Second {
		t.Fatalf("copy = %+v", got)
	}
}

func TestClassifySQL(t *testing.T) {
	slow := 200 * time.Millisecond
	if got := classifySQL(logger.Info, logger.ErrRecordNotFound, 0, slow); got != sqlNotFound {
		t.Fatalf("record not found classified as %v", got)
	}
	if got := classifySQL(logger.Info, logger.ErrRecordNotFound, time.Second, slow); got != sqlNotFound {
		t.Fatalf("record not found should stay not-found, got %v", got)
	}
	if got := classifySQL(logger.Info, nil, 10*time.Millisecond, slow); got != sqlDebug {
		t.Fatalf("normal sql got %v", got)
	}
	if got := classifySQL(logger.Info, nil, time.Second, slow); got != sqlSlow {
		t.Fatalf("slow sql got %v", got)
	}
	if got := classifySQL(logger.Silent, errBoom(), 0, slow); got != sqlSkip {
		t.Fatalf("silent got %v", got)
	}
}

type boomError struct{}

func (boomError) Error() string { return "boom" }

func errBoom() error { return boomError{} }
