package log

import (
	"io"
	"os"
	"runtime"
	"strings"
	"testing"

	"github.com/sirupsen/logrus"

	"github.com/LukeEuler/dolly/nestedformatter"
)

func TestConsoleHookUsesLocalFormatter(t *testing.T) {
	hook := newConsoleHook(int(logrus.InfoLevel))
	f, ok := hook.formatter.(*nestedformatter.Formatter)
	if !ok || !f.NoFieldsColors || f.CustomCallerFormatter == nil {
		t.Fatal("console hook configuration changed")
	}
	f.NoColors = true
	f.TimestampFormat = "-"
	logger := logrus.New()
	logger.SetReportCaller(true)
	entry := &logrus.Entry{
		Logger: logger, Level: logrus.InfoLevel, Message: "message",
		Data:   logrus.Fields{"stack": "first\nsecond"},
		Caller: &runtime.Frame{Function: "main.run", File: "100%/app.go", Line: 42},
	}
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	previous := os.Stdout
	os.Stdout = w
	t.Cleanup(func() { os.Stdout = previous })
	t.Cleanup(func() { _ = r.Close() })
	t.Cleanup(func() { _ = w.Close() })
	if err := hook.Fire(entry); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	data, err := io.ReadAll(r)
	want := "- [INFO] [stack:first\nsecond] message @main.run 100%/app.go:42\n"
	if err != nil || string(data) != want {
		t.Fatalf("unexpected console output: %q, want %q, err=%v", data, want, err)
	}
	for _, level := range hook.Levels() {
		if level > logrus.InfoLevel {
			t.Fatalf("unexpected enabled level %s", level)
		}
	}
	if strings.Contains(string(data), "%!") {
		t.Fatal("caller formatting corrupted percent signs")
	}
}
