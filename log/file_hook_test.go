package log

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sirupsen/logrus"
)

func TestAddFileOut(t *testing.T) {
	previous := Entry
	logger := logrus.New()
	logger.SetLevel(logrus.DebugLevel)
	logger.SetOutput(io.Discard)
	Entry = &PkgErrorEntry{Entry: logrus.NewEntry(logger)}
	t.Cleanup(func() { Entry = previous })
	filename := filepath.Join(t.TempDir(), "logs", "app.log")
	if err := AddFileOut(filename, int(logrus.InfoLevel), 1, 2, 7); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filename); !os.IsNotExist(err) {
		t.Fatalf("AddFileOut must preserve lazy open: %v", err)
	}
	// All hook levels share the same writer; close it once after assertions.
	hook := logger.Hooks[logrus.InfoLevel][0].(*fileHook)
	defer func() { _ = hook.writer.Close() }()
	logger.Info("local rotation writer")
	logger.Debug("filtered record")
	data, err := os.ReadFile(filename)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "local rotation writer") || strings.Contains(string(data), "filtered record") {
		t.Fatalf("unexpected file output: %s", data)
	}
}
