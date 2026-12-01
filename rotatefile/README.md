# rotatefile

日志文件按大小轮转、备份清理和 gzip 压缩组件，仅依赖标准库，可用于任何接受 `io.Writer` 的日志库。

## 使用

```go
import (
    "log"

    "github.com/LukeEuler/dolly/rotatefile"
)

func main() {
    writer := &rotatefile.Logger{
        Filename:   "logs/app.log",
        MaxSize:    100, // MiB
        MaxBackups: 7,
        MaxAge:     30,  // 天，每天按 24 小时计算
        LocalTime:  true,
        Compress:   true,
    }
    defer func() { _ = writer.Close() }()

    log.SetOutput(writer)
    log.Print("service started")
    // 按需调用 writer.Rotate() 手动轮转，并检查其返回错误。
}
```

项目现有 `log.AddFileOut(...)` 已接入此组件，用法不变。

| 配置 | 含义与默认值 |
| --- | --- |
| `Filename` | 当前日志路径；为空时使用临时目录下基于进程文件名生成的路径 |
| `MaxSize` | 文件大小上限，单位 MiB（1024² 字节）；0 为 100 |
| `MaxBackups` | 最多保留的备份数量；0 不限制数量 |
| `MaxAge` | 备份保留天数，按文件名中的轮转时间计算；0 不限制时间 |
| `LocalTime` | 备份名使用本地时间；默认 UTC |
| `Compress` | 后台 gzip 压缩备份；默认关闭 |

`Write` 首次调用时打开或创建文件、自动创建目录。已有文件通常追加写入；文件溢出前轮转，单次写入超过上限时返回错误，不拆分记录。备份名为 `app-2006-01-02T15-04-05.000.log`，压缩后加 `.gz`。

清理在首次打开、轮转时触发；数量与时间限制同时生效，仅处理匹配本日志备份命名的文件。压缩与清理在后台执行，不是定时任务。

## 注意事项

- `Write`、`Rotate`、`Close` 可并发调用；同一路径只允许一个进程中的一个 Logger 独占使用。开始使用后不要修改配置或复制 Logger。
- `Close` 仅关闭当前文件，之后 `Write` 可以重新打开；它不等待或停止后台任务，也不报告后台压缩、清理错误。需要终止生命周期与错误反馈时，应另行设计 API。
- 大小边界：首次打开已有文件时，现有大小加本次写入量 **达到** 上限就轮转；已打开文件则在 **超过** 上限时轮转。
- 备份使用毫秒时间戳命名。极短时间内连续轮转可能重名，在允许覆盖重命名的平台上可能覆盖备份；不保证备份名唯一。
- Linux 轮转时尝试继承文件所有者；新文件默认权限为 `0600`，轮转时继承原文件权限。权限和所有者操作可能失败。
- 压缩失败时保留原始备份；直接写入 `.gz`，不提供崩溃恢复或原子发布保证。
- `AddFileOut` 仍为延迟打开；路径或权限错误通常由首次日志写入报告，而不是注册时报告。
