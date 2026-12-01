// Package errstack 为标准库错误链补充调用堆栈。
// 使用 Wrap、Wrapf 或 fmt.Errorf 的 %w 添加上下文，使用 errors.Is 和 errors.As 检查错误。
// 本包不对 %+v 提供特殊格式化；通过 StackTrace 方法读取堆栈。
package errstack

import (
	"errors"
	"fmt"
	"runtime"
)

const maxDepth = 64

type stackError struct {
	err error
	pcs []uintptr
}

func (e *stackError) Error() string { return e.err.Error() }

func (e *stackError) Unwrap() error { return e.err }

// StackTrace 返回采集时的调用栈，第一帧是创建或包装错误的位置。
// 每次返回独立的切片，调用者可以安全修改。
func (e *stackError) StackTrace() []runtime.Frame {
	frames := runtime.CallersFrames(e.pcs)
	result := make([]runtime.Frame, 0, len(e.pcs))
	for {
		frame, more := frames.Next()
		result = append(result, frame)
		if !more {
			return result
		}
	}
}

// New 创建错误，并记录调用者的堆栈。
func New(message string) error {
	return capture(errors.New(message))
}

// Errorf 创建格式化错误，并始终记录调用者的堆栈。
// 与 fmt.Errorf 一样，支持使用 %w 包装已有错误。
func Errorf(format string, args ...any) error {
	return capture(fmt.Errorf(format, args...))
}

// WithStack 为错误补充堆栈。nil 原样返回。
// 如果错误链（含 errors.Join 的任一分支）已有本包的堆栈，返回原错误。
// 它不检测其他库的堆栈，也不识别 error 接口中的带类型 nil 指针。
func WithStack(err error) error {
	if err == nil {
		return nil
	}
	if _, ok := errors.AsType[*stackError](err); ok {
		return err
	}
	return capture(err)
}

// Wrap 为错误添加上下文，并在错误链中没有本包堆栈时记录调用者的堆栈。
// nil 原样返回；message 按普通字符串处理，不解释格式化占位符。
func Wrap(err error, message string) error {
	if err == nil {
		return nil
	}
	wrapped := fmt.Errorf("%s: %w", message, err)
	if _, ok := errors.AsType[*stackError](err); ok {
		return wrapped
	}
	return capture(wrapped)
}

// Wrapf 为错误添加格式化上下文，堆栈行为与 Wrap 相同。nil 原样返回。
// format 和 args 用于 fmt.Sprintf 格式化上下文，原错误由本函数自动包装。
func Wrapf(err error, format string, args ...any) error {
	if err == nil {
		return nil
	}
	wrapped := fmt.Errorf("%s: %w", fmt.Sprintf(format, args...), err)
	if _, ok := errors.AsType[*stackError](err); ok {
		return wrapped
	}
	return capture(wrapped)
}

func capture(err error) error {
	var pcs [maxDepth]uintptr
	// 跳过 runtime.Callers、capture 和本包的公开函数。
	n := runtime.Callers(3, pcs[:])
	return &stackError{err: err, pcs: append([]uintptr(nil), pcs[:n]...)}
}
