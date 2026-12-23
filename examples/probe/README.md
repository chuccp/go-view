# Media probe example

读取本地文件或 URL 的媒体信息，并输出 JSON。

```sh
go run ./examples/probe /path/video.mp4
go run ./examples/probe https://example.com/video.mp4
```

输出包括：

- duration
- streams
- video/audio codec
- resolution
- sample rate / channel count

示例直接使用：

```go
media.ProbeURL(context.Background(), source)
```

不支持格式返回 `media.ErrProbeUnsupported`。
