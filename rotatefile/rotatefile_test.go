package rotatefile

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// Disable the asynchronous worker so retention tests can run it deterministically.
func testLogger(t *testing.T) *Logger {
	t.Helper()
	l := &Logger{Filename: filepath.Join(t.TempDir(), "app.log"), MaxSize: 1}
	l.startMill.Do(func() { l.millCh = make(chan struct{}, 1) })
	t.Cleanup(func() {
		if err := l.Close(); err != nil {
			t.Error(err)
		}
	})
	return l
}

func readFile(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func writeFile(t *testing.T, name string, data []byte) {
	t.Helper()
	if err := os.WriteFile(name, data, 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestAppendRotateAndReopen(t *testing.T) {
	l := testLogger(t)
	writeFile(t, l.Filename, []byte("existing\n"))
	if _, err := l.Write([]byte("next\n")); err != nil {
		t.Fatal(err)
	}
	if got := string(readFile(t, l.Filename)); got != "existing\nnext\n" {
		t.Fatalf("unexpected append: %q", got)
	}
	if err := l.Rotate(); err != nil {
		t.Fatal(err)
	}
	backups, err := l.oldLogFiles()
	if err != nil || len(backups) != 1 {
		t.Fatalf("backups=%v, err=%v", backups, err)
	}
	if got := string(readFile(t, filepath.Join(l.dir(), backups[0].Name()))); got != "existing\nnext\n" {
		t.Fatalf("unexpected backup: %q", got)
	}
	if len(readFile(t, l.Filename)) != 0 {
		t.Fatal("rotation did not create an empty active file")
	}
	for range 2 {
		if err := l.Close(); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := l.Write([]byte("reopened\n")); err != nil {
		t.Fatal(err)
	}
	if got := string(readFile(t, l.Filename)); got != "reopened\n" {
		t.Fatalf("unexpected reopened file: %q", got)
	}
}

func TestSizeLimits(t *testing.T) {
	for _, existing := range []bool{false, true} {
		t.Run(map[bool]string{false: "new", true: "existing"}[existing], func(t *testing.T) {
			l := testLogger(t)
			payload := bytes.Repeat([]byte("x"), 1024*1024)
			if existing {
				writeFile(t, l.Filename, payload)
			} else if n, err := l.Write(payload); err != nil || n != len(payload) {
				t.Fatalf("write at limit: n=%d err=%v", n, err)
			}
			if n, err := l.Write([]byte("new")); err != nil || n != 3 {
				t.Fatalf("rotate on overflow: n=%d err=%v", n, err)
			}
			if got := string(readFile(t, l.Filename)); got != "new" {
				t.Fatalf("unexpected active file: %q", got)
			}
			backups, err := l.oldLogFiles()
			if err != nil || len(backups) != 1 {
				t.Fatalf("backups=%v err=%v", backups, err)
			}
			if !bytes.Equal(readFile(t, filepath.Join(l.dir(), backups[0].Name())), payload) {
				t.Fatal("rotation lost data")
			}
			if n, err := l.Write(append(payload, 'x')); err == nil || n != 0 {
				t.Fatalf("oversized record accepted: n=%d err=%v", n, err)
			}
			if string(readFile(t, l.Filename)) != "new" {
				t.Fatal("oversized record changed active file")
			}
		})
	}
}

func TestRetentionAndCompression(t *testing.T) {
	l := testLogger(t)
	l.MaxBackups, l.MaxAge, l.Compress = 3, 7, true
	now := time.Now().UTC()
	var names []string
	for _, age := range []time.Duration{time.Hour, 2 * time.Hour, 10 * 24 * time.Hour, 11 * 24 * time.Hour} {
		name := "app-" + now.Add(-age).Format(backupTimeFormat) + ".log"
		writeFile(t, filepath.Join(l.dir(), name), []byte(name))
		names = append(names, name)
	}
	unrelated := filepath.Join(l.dir(), "app-unrelated.log")
	writeFile(t, unrelated, []byte("keep"))
	if err := l.millRunOnce(); err != nil {
		t.Fatal(err)
	}
	for i, name := range names {
		path := filepath.Join(l.dir(), name)
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatalf("uncompressed backup remains: %s, %v", path, err)
		}
		if i >= 2 {
			if _, err := os.Stat(path + ".gz"); !os.IsNotExist(err) {
				t.Fatalf("expired or excess backup remains: %s, %v", path, err)
			}
			continue
		}
		f, err := os.Open(path + ".gz")
		if err != nil {
			t.Fatal(err)
		}
		gz, err := gzip.NewReader(f)
		if err != nil {
			_ = f.Close()
			t.Fatal(err)
		}
		data, readErr := io.ReadAll(gz)
		_ = gz.Close()
		_ = f.Close()
		if readErr != nil || string(data) != name {
			t.Fatalf("invalid gzip: data=%q err=%v", data, readErr)
		}
	}
	if string(readFile(t, unrelated)) != "keep" {
		t.Fatal("cleanup touched an unrelated file")
	}
}

func TestRetentionCountsCompressedPairOnce(t *testing.T) {
	l := testLogger(t)
	l.MaxBackups = 1
	newer := "app-" + time.Now().UTC().Format(backupTimeFormat) + ".log"
	older := "app-" + time.Now().UTC().Add(-time.Hour).Format(backupTimeFormat) + ".log"
	for _, name := range []string{newer, newer + ".gz", older} {
		writeFile(t, filepath.Join(l.dir(), name), nil)
	}
	if err := l.millRunOnce(); err != nil {
		t.Fatal(err)
	}
	files, err := l.oldLogFiles()
	if err != nil || len(files) != 2 {
		t.Fatalf("files=%v err=%v", files, err)
	}
	if _, err := os.Stat(filepath.Join(l.dir(), older)); !os.IsNotExist(err) {
		t.Fatalf("old backup not removed: %v", err)
	}
}

func TestConcurrentWrites(t *testing.T) {
	l := testLogger(t)
	var wg sync.WaitGroup
	for range 16 {
		wg.Go(func() {
			for range 100 {
				if _, err := l.Write([]byte("record\n")); err != nil {
					t.Error(err)
					return
				}
			}
		})
	}
	wg.Wait()
	if got := bytes.Count(readFile(t, l.Filename), []byte("record\n")); got != 1600 {
		t.Fatalf("got %d records, want 1600", got)
	}
}

func TestDefaultsAndLazyOpen(t *testing.T) {
	l := &Logger{}
	if l.max() != 100*1024*1024 || l.filename() != filepath.Join(os.TempDir(), filepath.Base(os.Args[0])+"-lumberjack.log") {
		t.Fatal("unexpected default configuration")
	}
	l = testLogger(t)
	l.Filename = filepath.Join(l.dir(), "subdir", "app.log")
	if _, err := os.Stat(l.Filename); !os.IsNotExist(err) {
		t.Fatalf("file created before Write: %v", err)
	}
	if _, err := l.Write([]byte("ok")); err != nil {
		t.Fatal(err)
	}
	blocker := filepath.Join(t.TempDir(), "not-a-directory")
	writeFile(t, blocker, nil)
	bad := &Logger{Filename: filepath.Join(blocker, "app.log")}
	bad.startMill.Do(func() { bad.millCh = make(chan struct{}, 1) })
	if _, err := bad.Write([]byte("fail")); err == nil {
		t.Fatal("invalid path accepted")
	}
}

func TestJSONConfiguration(t *testing.T) {
	var l Logger
	if err := json.Unmarshal([]byte(`{"filename":"app.log","maxsize":10,"maxage":7,"maxbackups":3,"localtime":true,"compress":true}`), &l); err != nil {
		t.Fatal(err)
	}
	if l.Filename != "app.log" || l.MaxSize != 10 || l.MaxAge != 7 || l.MaxBackups != 3 || !l.LocalTime || !l.Compress {
		t.Fatal("configuration fields changed")
	}
}

func TestBackupName(t *testing.T) {
	for _, local := range []bool{false, true} {
		name := backupName(filepath.Join("logs", "app.log"), local)
		base := filepath.Base(name)
		stamp := strings.TrimSuffix(strings.TrimPrefix(base, "app-"), ".log")
		zone := time.UTC
		if local {
			zone = time.Local
		}
		parsed, err := time.ParseInLocation(backupTimeFormat, stamp, zone)
		if err != nil || time.Since(parsed).Abs() > time.Minute {
			t.Fatalf("invalid backup name: %s (%v)", name, err)
		}
	}
}

func TestBackgroundCompression(t *testing.T) {
	l := &Logger{Filename: filepath.Join(t.TempDir(), "app.log"), Compress: true}
	done := make(chan struct{})
	// Observe worker completion during cleanup without changing the public lifecycle.
	l.startMill.Do(func() {
		l.millCh = make(chan struct{}, 1)
		go func() {
			defer close(done)
			l.millRun()
		}()
	})
	t.Cleanup(func() {
		if err := l.Close(); err != nil {
			t.Error(err)
		}
		close(l.millCh)
		<-done
	})
	if _, err := l.Write([]byte("compressed record\n")); err != nil {
		t.Fatal(err)
	}
	if err := l.Rotate(); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for {
		files, err := os.ReadDir(l.dir())
		if err != nil {
			t.Fatal(err)
		}
		for _, f := range files {
			if !strings.HasSuffix(f.Name(), ".gz") {
				continue
			}
			name := filepath.Join(l.dir(), f.Name())
			// The original disappears only after gzip has been closed successfully.
			if _, err := os.Stat(strings.TrimSuffix(name, ".gz")); !os.IsNotExist(err) {
				continue
			}
			gz, err := gzip.NewReader(bytes.NewReader(readFile(t, name)))
			if err != nil {
				t.Fatal(err)
			}
			data, err := io.ReadAll(gz)
			_ = gz.Close()
			if err != nil || string(data) != "compressed record\n" {
				t.Fatalf("invalid compressed data: %q, %v", data, err)
			}
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("background compression did not finish")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestCompressionFailurePreservesSource(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "app.log")
	writeFile(t, src, []byte("keep on failure"))
	// A directory cannot be opened as the compressed destination.
	if err := compressLogFile(src, dir); err == nil {
		t.Fatal("expected compression failure")
	}
	if string(readFile(t, src)) != "keep on failure" {
		t.Fatal("compression failure damaged source")
	}
}
