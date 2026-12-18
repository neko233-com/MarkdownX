# 性能

MarkdownX 目前没有发布官方性能数字。仓库里的基准测试可以复现本机结果：

```sh
go test ./internal/app -run '^$' -bench . -benchmem
```

- `BenchmarkDocumentFrame`：大文档一帧的完整构建（200 / 1000 / 3000 块）。
- `BenchmarkWorkspaceScan`：2 万个文件的目录树扫描。

数字取决于机器和文档，发布前应在 Windows x64 与 macOS arm64 上各跑一遍，不要
把单机结果当成通用结论。

## 已经确定的范围

- 构建是纯 Go、`CGO_ENABLED=0`；桌面应用是一个几 MB 到十几 MB 的单二进制。
- 编辑器把文档解析成块列表，渲染只读文档；没有 webview 和 JavaScript 运行时。
- 原生界面由 MyGo 绘制，Windows 走 Direct3D 11、macOS 走 Metal。
- 目录扫描在窗口存在时放到后台线程，结果通过 `Window.Update` 回到界面线程。
- 导入是纯 Go 解析；docx、xlsx、epub、ofd 按 ZIP + XML 读取所需条目。
- 协作服务器内嵌网页资源，单进程运行；历史操作走本机 Git。

## 自己测量

```sh
go test ./...
go tool mygo build -platform windows/amd64 -o dist
```

需要帧时间或内存数据时，用系统性能工具对 `dist/windows-amd64/MarkdownX.exe`
采样，并在 issue 里附上机器、文档大小和操作步骤。
