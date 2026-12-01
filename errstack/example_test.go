package errstack_test

import (
	"errors"
	"fmt"
	"runtime"

	"github.com/LukeEuler/dolly/errstack"
)

func ExampleNew() {
	err := errstack.New("invalid state")
	fmt.Println(err)
	// Output: invalid state
}

func ExampleErrorf() {
	// 哨兵错误定义时不采集堆栈，在实际返回时记录失败位置。
	var errNotFound = errors.New("not found")
	err := errstack.Errorf("find user %q: %w", "alice", errNotFound)
	err = fmt.Errorf("handle request: %w", err)
	fmt.Println(err)
	fmt.Println(errors.Is(err, errNotFound))
	// Output:
	// handle request: find user "alice": not found
	// true
}

func ExampleWithStack() {
	// 接住外部错误时补充堆栈，上层继续用标准库添加上下文。
	err := errstack.WithStack(errors.New("connection refused"))
	err = fmt.Errorf("load account: %w", err)
	var st interface{ StackTrace() []runtime.Frame }
	if errors.As(err, &st) {
		fmt.Println("stack available:", len(st.StackTrace()) > 0)
	}
	fmt.Println(err)
	// Output:
	// stack available: true
	// load account: connection refused
}

func ExampleWrap() {
	err := errstack.Wrap(errors.New("connection refused"), "query database")
	err = errstack.Wrap(err, "load account")
	fmt.Println(err)
	fmt.Println(errstack.Wrap(nil, "load account"))
	// Output:
	// load account: query database: connection refused
	// <nil>
}

func ExampleWrapf() {
	errNotFound := errors.New("not found")
	err := errstack.Wrapf(errNotFound, "load account %s", "alice")
	fmt.Println(err)
	fmt.Println(errors.Is(err, errNotFound))
	// Output:
	// load account alice: not found
	// true
}
