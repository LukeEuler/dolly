package nestedformatter_test

import (
	"fmt"
	"runtime"
	"strings"
	"sync"
	"testing"

	"github.com/sirupsen/logrus"

	"github.com/LukeEuler/dolly/nestedformatter"
)

func TestColors(t *testing.T) {
	cases := []struct {
		name  string
		level logrus.Level
		color int
		label string
	}{
		{"trace", logrus.TraceLevel, 37, "TRAC"},
		{"debug", logrus.DebugLevel, 37, "DEBU"},
		{"info", logrus.InfoLevel, 36, "INFO"},
		{"warn", logrus.WarnLevel, 33, "WARN"},
		{"error", logrus.ErrorLevel, 31, "ERRO"},
		{"fatal", logrus.FatalLevel, 31, "FATA"},
		{"panic", logrus.PanicLevel, 31, "PANI"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			entry := &logrus.Entry{Level: tc.level, Message: "message", Data: logrus.Fields{"key": "value"}}
			f := &nestedformatter.Formatter{TimestampFormat: "-"}
			data, err := f.Format(entry)
			want := fmt.Sprintf("-\x1b[%dm [%s] [key:value] \x1b[0mmessage\n", tc.color, tc.label)
			if err != nil || string(data) != want {
				t.Fatalf("got %q, want %q, err=%v", data, want, err)
			}
			f.NoFieldsColors = true
			data, err = f.Format(entry)
			want = fmt.Sprintf("-\x1b[%dm [%s] \x1b[0m[key:value] message\n", tc.color, tc.label)
			if err != nil || string(data) != want {
				t.Fatalf("level-only color: got %q, want %q, err=%v", data, want, err)
			}
		})
	}
}

func TestMultilineFields(t *testing.T) {
	f := &nestedformatter.Formatter{NoColors: true, TimestampFormat: "-"}
	entry := &logrus.Entry{Level: logrus.InfoLevel, Message: "message", Data: logrus.Fields{"stack": "first\nsecond"}}
	data, err := f.Format(entry)
	if err != nil || string(data) != "- [INFO] [stack:first\nsecond] message\n" {
		t.Fatalf("multiline field changed: %q, %v", data, err)
	}
	if entry.Data["stack"] != "first\nsecond" || entry.Message != "message" {
		t.Fatal("formatter mutated entry")
	}
}

func TestCustomCallerIsLiteral(t *testing.T) {
	logger := logrus.New()
	logger.SetReportCaller(true)
	entry := &logrus.Entry{Logger: logger, Level: logrus.InfoLevel, Message: "message", Caller: &runtime.Frame{File: "100%/app.go"}}
	for _, first := range []bool{false, true} {
		f := &nestedformatter.Formatter{
			NoColors: true, TimestampFormat: "-", CallerFirst: first,
			CustomCallerFormatter: func(frame *runtime.Frame) string { return " @" + frame.File + " %s" },
		}
		data, err := f.Format(entry)
		want := "- [INFO] message @100%/app.go %s\n"
		if first {
			want = "- @100%/app.go %s [INFO] message\n"
		}
		if err != nil || string(data) != want {
			t.Fatalf("caller text interpreted as format: %q, %v", data, err)
		}
	}
}

func TestConcurrentFormat(t *testing.T) {
	f := &nestedformatter.Formatter{NoColors: true, TimestampFormat: "-", FieldsOrder: []string{"b"}}
	entry := &logrus.Entry{Level: logrus.InfoLevel, Message: "message", Data: logrus.Fields{"a": 1, "b": 2, "c": 3}}
	var wg sync.WaitGroup
	for range 16 {
		wg.Go(func() {
			for range 100 {
				data, err := f.Format(entry)
				if err != nil || string(data) != "- [INFO] [b:2] [a:1] [c:3] message\n" {
					t.Errorf("unexpected output %q, %v", data, err)
					return
				}
			}
		})
	}
	wg.Wait()
}

func TestEmptyFieldOrderSortsAllFields(t *testing.T) {
	f := &nestedformatter.Formatter{NoColors: true, TimestampFormat: "-", FieldsOrder: []string{}, NoFieldsSpace: true}
	entry := &logrus.Entry{Level: logrus.InfoLevel, Message: "message", Data: logrus.Fields{"b": 2, "a": 1}}
	data, err := f.Format(entry)
	if err != nil || !strings.Contains(string(data), "[a:1][b:2] message") {
		t.Fatalf("unexpected fields order: %q, %v", data, err)
	}
}
