# nestedformatter

用于 logrus 的文本格式化组件，保留字段值中的换行，支持字段排序、颜色和 caller 信息。只依赖项目已有的 logrus 和 Go 标准库。

## 使用

```go
logger := logrus.New()
logger.SetFormatter(&nestedformatter.Formatter{
    NoFieldsColors: true,
    TimestampFormat: time.StampMilli,
})
logger.WithField("stack", "first\nsecond").Info("request failed")
```

导入路径：`github.com/LukeEuler/dolly/nestedformatter`。项目的 `log.AddConsoleOut(...)` 已使用此组件，调用方式不变。

## 配置

| 字段 | 含义 |
| --- | --- |
| `FieldsOrder` | 指定优先字段顺序，其余字段按名称排序；默认全部按名称排序 |
| `TimestampFormat` | 时间格式，默认 `time.StampMilli` |
| `HideKeys` | 字段只显示值，不显示键 |
| `NoColors` | 关闭所有 ANSI 颜色 |
| `NoFieldsColors` | 仅日志级别着色 |
| `NoFieldsSpace` | 字段之间不加空格 |
| `ShowFullLevel` | 显示完整级别名，默认截取前四个字符 |
| `NoUppercaseLevel` | 使用小写级别名 |
| `TrimMessages` | 去除消息首尾空白 |
| `CallerFirst` | 将 caller 放到级别之前，默认在消息之后 |
| `CustomCallerFormatter` | 自定义 caller 文本，按字面输出，支持 `%` 字符 |

## 注意事项

- 要显示 caller，需调用 `logger.SetReportCaller(true)`。
- 颜色默认开启，重定向到文件或不支持 ANSI 的终端时设置 `NoColors: true`。
- 字段值按 `%v` 输出，不做 JSON 编码或换行转义；每条日志末尾追加一个换行。
- `FieldsOrder` 不要包含重复字段名；配置完成后再使用，不要并发修改配置或日志字段。自定义 caller 回调需要自行保证并发安全。
- 第三方改编部分的许可文本见 [NOTICE](./NOTICE)。
