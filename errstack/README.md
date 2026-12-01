# errstack

为 Go 标准库错误链补充调用堆栈，仅依赖标准库。

## 目的与参考

标准库的 `errors` 和 `fmt.Errorf` 支持错误包装、类型提取和身份判断，但不会自动记录普通错误的调用栈。`errstack` 在创建错误或接收外部错误时采集堆栈，便于定位失败位置。

API 命名和使用习惯参考 [pkg/errors](https://github.com/pkg/errors) 的 `New`、`Errorf`、`WithStack`、`Wrap` 和 `Wrapf`。与其不同，本包在 `Wrap`、`Wrapf` 时优先保留已有的本包堆栈，避免逐层重复采集。

实现使用 `runtime.Callers` 记录调用位置、`runtime.CallersFrames` 解析栈帧，通过 `Unwrap` 接入标准错误链。错误判断使用标准库，不提供 `Cause` 或自定义 `Is/As`。

## API

| 方法 | 用途 | 堆栈行为 |
| --- | --- | --- |
| `New(message)` | 创建错误 | 始终采集 |
| `Errorf(format, args...)` | 创建格式化错误，支持 `%w` | 始终采集 |
| `WithStack(err)` | 为已有错误补充堆栈 | 已有本包堆栈则返回原错误 |
| `Wrap(err, message)` | 添加普通字符串上下文 | 已有本包堆栈则保留，否则采集 |
| `Wrapf(err, format, args...)` | 添加格式化上下文 | 同 `Wrap` |

`WithStack`、`Wrap`、`Wrapf` 遇到 `nil` 都返回 `nil`。首次采集的第一帧指向调用这些方法的业务代码行。

## 使用

```go
import (
    "errors"
    "fmt"
    "os"
    "runtime"

    "github.com/LukeEuler/dolly/errstack"
)
```

创建业务错误：

```go
err := errstack.New("invalid state")
err = errstack.Errorf("invalid account %q", accountID)
```

接收外部错误时补充堆栈，上层逐步增加上下文，无需手写 `%w`：

```go
func loadConfig(path string) ([]byte, error) {
    data, err := os.ReadFile(path)
    if err != nil {
        return nil, errstack.Wrapf(err, "read config %q", path)
    }
    return data, nil
}

// 上层：保留 loadConfig 中采集的堆栈。
_, err := loadConfig("config.json")
if err != nil {
    return errstack.Wrap(err, "start service")
}
```

不需要上下文时使用 `errstack.WithStack(err)`。仍可用 `fmt.Errorf("context: %w", err)` 包装，原有堆栈保持不变。

使用标准库判断错误，避免比较错误消息：

```go
if errors.Is(err, os.ErrNotExist) {
    // 文件不存在。
}

if pathErr, ok := errors.AsType[*os.PathError](err); ok {
    fmt.Println(pathErr.Path)
}
```

通过接口提取堆栈，不依赖内部错误类型：

```go
var st interface {
    StackTrace() []runtime.Frame
}
if errors.As(err, &st) {
    for _, frame := range st.StackTrace() {
        fmt.Printf("%s\n\t%s:%d\n", frame.Function, frame.File, frame.Line)
    }
}
```

完整可运行示例见 [example_test.go](./example_test.go)。

## 注意事项

- 堆栈记录采集时当前 goroutine 的调用位置，不能恢复第三方函数已返回的内部调用栈，也不会自动跨 goroutine 关联。
- `Errorf` 总是采集新堆栈；逐层添加上下文优先使用 `Wrap`、`Wrapf`。
- `Wrapf` 的格式参数只用于上下文，按 `fmt.Sprintf` 处理；无需传入原错误，也不要使用 `%w`。
- 哨兵错误用标准库 `errors.New` 定义，在实际返回时用 `Wrap` 等方法采集，避免记录包初始化位置。
- 堆栈去重仅识别本包错误。对于 `errors.Join`，任一分支已有本包堆栈即跳过采集；`errors.As` 提取的是遍历中首个匹配的堆栈。
- 当前最多保存 64 个 PC，超出的调用位置会被截断。`StackTrace()` 每次返回独立的栈帧切片。
- `%+v` 不会自动输出堆栈，需显式提取。用 `fmt.Errorf` 包装时必须使用 `%w`，`%v` 只保留消息。
- `nil` 处理只针对空 error 接口，不检测接口中保存的带类型 nil 指针。
- 当前项目日志仍使用 `pkg/errors` 的堆栈协议，尚不能直接识别本包堆栈。
