package errstack_test

import (
	"errors"
	"fmt"
	"os"
	"runtime"
	"testing"

	"github.com/LukeEuler/dolly/errstack"
)

type stackTracer interface {
	StackTrace() []runtime.Frame
}

func TestCaptureCaller(t *testing.T) {
	cases := []struct {
		name      string
		makeError func() (int, error)
	}{
		{"New", func() (int, error) {
			_, _, line, _ := runtime.Caller(0)
			err := errstack.New("failed")
			return line + 1, err
		}},
		{"Errorf", func() (int, error) {
			_, _, line, _ := runtime.Caller(0)
			err := errstack.Errorf("failed %d", 42)
			return line + 1, err
		}},
		{"WithStack", func() (int, error) {
			_, _, line, _ := runtime.Caller(0)
			err := errstack.WithStack(errors.New("failed"))
			return line + 1, err
		}},
		{"Wrap", func() (int, error) {
			_, _, line, _ := runtime.Caller(0)
			err := errstack.Wrap(errors.New("failed"), "load account")
			return line + 1, err
		}},
		{"Wrapf", func() (int, error) {
			_, _, line, _ := runtime.Caller(0)
			err := errstack.Wrapf(errors.New("failed"), "load account %d", 42)
			return line + 1, err
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			line, err := tc.makeError()
			var st stackTracer
			if !errors.As(err, &st) {
				t.Fatal("missing stack")
			}
			frames := st.StackTrace()
			_, file, _, _ := runtime.Caller(0)
			if len(frames) == 0 || frames[0].File != file || frames[0].Line != line {
				t.Fatalf("caller mismatch: got %v, want %s:%d", frames, file, line)
			}
			first := frames[0]
			frames[0] = runtime.Frame{}
			if st.StackTrace()[0] != first {
				t.Fatal("returned frames share mutable state")
			}
		})
	}
}

func TestWrap(t *testing.T) {
	cases := []struct {
		name string
		wrap func(error) error
	}{
		{"Wrap", func(err error) error { return errstack.Wrap(err, "load 100%") }},
		{"Wrapf", func(err error) error { return errstack.Wrapf(err, "load %d%%", 100) }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if tc.wrap(nil) != nil {
				t.Fatal("nil must remain nil")
			}
			cause := &os.PathError{Op: "open", Path: "config", Err: os.ErrNotExist}
			original := errstack.WithStack(cause)
			for _, inner := range []error{cause, original, fmt.Errorf("inner: %w", original), errors.Join(errors.New("other"), original)} {
				err := tc.wrap(inner)
				if err.Error() != "load 100%: "+inner.Error() || !errors.Is(err, os.ErrNotExist) {
					t.Fatalf("lost message or cause: %v", err)
				}
				var target *os.PathError
				if !errors.As(err, &target) || target != cause {
					t.Fatal("lost concrete error")
				}
				var before, after stackTracer
				if !errors.As(err, &after) {
					t.Fatal("missing stack")
				}
				if errors.As(inner, &before) && before != after {
					t.Fatal("replaced existing stack")
				}
				outer := tc.wrap(err)
				var outerStack stackTracer
				if !errors.As(outer, &outerStack) || outerStack != after {
					t.Fatal("repeated wrapping added a new stack")
				}
			}
		})
	}
}

func TestStandardErrorChain(t *testing.T) {
	cause := &os.PathError{Op: "open", Path: "config.json", Err: os.ErrNotExist}
	err := fmt.Errorf("start: %w", errstack.Errorf("read config: %w", cause))
	if !errors.Is(err, os.ErrNotExist) {
		t.Fatal("lost sentinel error")
	}
	var target *os.PathError
	if !errors.As(err, &target) || target != cause {
		t.Fatal("lost concrete error")
	}
	if err.Error() != "start: read config: "+cause.Error() {
		t.Fatalf("unexpected message: %s", err)
	}
	wrapped := errstack.WithStack(cause)
	if errors.Unwrap(wrapped) != cause || wrapped.Error() != cause.Error() {
		t.Fatal("WithStack changed underlying error or message")
	}
	joined := errstack.Errorf("multiple: %w; %w", cause, os.ErrPermission)
	if !errors.Is(joined, os.ErrNotExist) || !errors.Is(joined, os.ErrPermission) {
		t.Fatal("lost one of multiple wrapped errors")
	}
}

func TestWithStackPreservesExistingStack(t *testing.T) {
	if errstack.WithStack(nil) != nil {
		t.Fatal("WithStack(nil) must return nil")
	}
	original := errstack.New("failed")
	for _, err := range []error{
		original,
		fmt.Errorf("outer: %w", original),
		errors.Join(errors.New("other"), original),
	} {
		if errstack.WithStack(err) != err {
			t.Fatal("WithStack replaced error with existing stack")
		}
	}
	// Errorf always records a new stack, even if the cause already has one.
	outer := errstack.Errorf("outer: %w", original)
	var innerStack, outerStack stackTracer
	if !errors.As(original, &innerStack) || !errors.As(outer, &outerStack) || innerStack == outerStack {
		t.Fatal("Errorf did not capture a new stack")
	}
}
