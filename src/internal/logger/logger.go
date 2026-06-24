package logger

import (
	"fmt"
	"log"
	"os"
)

var (
	dbLogger      *log.Logger
	handlerLogger *log.Logger
)

func Init() error {
	if err := os.MkdirAll("logs", 0755); err != nil {
		return fmt.Errorf("failed to create logs directory: %w", err)
	}
	dbFile, err := os.OpenFile("logs/db.log", os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
	if err != nil {
		return err
	}
	hFile, err := os.OpenFile("logs/handlers.log", os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
	if err != nil {
		return err
	}
	dbLogger = log.New(dbFile, "[DB] ", log.LstdFlags)
	handlerLogger = log.New(hFile, "[HANDLERS] ", log.LstdFlags)
	return nil
}

func Cleanup() {}

func LogDB(format string, args ...any) {
	if dbLogger != nil {
		dbLogger.Printf(format, args...)
	}
}

func LogHandler(format string, args ...any) {
	if handlerLogger != nil {
		handlerLogger.Printf(format, args...)
	}
}
