# FloRa-Game-Server

FloRa-Game-Server 是参考 [Golang-Game-Server](https://github.com/zhanghanqing/Golang-Game-Server) 逐步重构的 Go 游戏服务器项目。当前聚焦基础框架，涵盖模块管理、配置、日志、Protobuf 消息和网络封包。

**当前进度**　项目还没有可启动的服务器入口。配置、日志、模块管理和消息编解码可以单独使用，网络包仍在开发中。下方示例可以在本地完成一次心跳响应的编码和解码，无需启动服务。

## 本地验证

使用 [go.mod](go.mod) 指定的 Go 1.27.4。仓库已包含生成的 Protobuf Go 代码，运行示例只需要 Go 和 Git。

```sh
git clone https://github.com/flora-ari/FloRa-Game-Server.git
cd FloRa-Game-Server
go mod download
go test ./framework/app ./framework/config ./framework/logx ./framework/message ./framework/pb/...
```

目前这 5 个包还没有测试文件。命令成功并显示 `[no test files]` 表示它们可以编译。全量构建的限制见[已知问题](#已知问题)。

### 心跳响应编解码示例

将以下代码保存为仓库根目录下的临时文件 `demo.go`，执行 `go run demo.go`。`message.Default()` 会创建一个已注册系统消息的注册表。编码时，注册表根据 Go 类型查找消息 ID。解码时，它用这个 ID 将字节还原为对应的 Protobuf 消息。

```go
package main

import (
    "fmt"
    "log"

    "flora-game-server/framework/message"
    "flora-game-server/framework/pb/syspb"
)

func main() {
    registry := message.Default()
    resp := &syspb.HeartbeatResp{ClientTimeMs: 1000, ServerTimeMs: 1008}
    id, body, err := registry.Encode(resp)
    if err != nil {
        log.Fatal(err)
    }

    msg, err := registry.Decode(id, body)
    if err != nil {
        log.Fatal(err)
    }
    got := msg.(*syspb.HeartbeatResp)
    fmt.Printf("id=%d client=%d server=%d\n", id, got.ClientTimeMs, got.ServerTimeMs)
}
```

预期输出为 `id=2 client=1000 server=1008`。

## 框架结构

| 目录 | 职责 |
| --- | --- |
| [framework/app](framework/app) | 通过 `Module` 管理模块。先按注册顺序初始化所有模块，再依次启动。 |
| [framework/config](framework/config) | 加载 YAML，支持 `${NAME:-default}`。遇到目标结构体未定义的字段会报错，解码成功后调用可选的 `Validate()`。 |
| [framework/logx](framework/logx) | 基于 `log/slog` 输出文本或 JSON 日志，可附带模块名和源码位置。 |
| [framework/message](framework/message) | 维护消息 ID 与 Protobuf 类型的双向映射，提供并发安全的注册、查询和编解码。 |
| [framework/network](framework/network) | 定义数据包格式、TCP 长度前缀和 WebSocket 二进制消息的读写接口。 |
| [proto/framework](proto/framework) | 定义心跳、错误响应、踢下线通知及相关枚举。生成的 Go 类型位于 [framework/pb/syspb](framework/pb/syspb)。 |

## 消息如何封包

注册表输出消息 ID 和序列化后的消息体。[Packet.Encode](framework/network/packet.go) 再将消息 ID、序列号和消息体拼成一个 `payload`。包头和 TCP 长度字段都使用大端序。

```text
payload     | msg_id (4 字节) | seq (4 字节) | Protobuf 消息体 |
TCP         | length (4 字节) | payload |
WebSocket   | 一条二进制消息承载一个 payload |
```

- `msg_id` 标识消息类型。协议将 1 到 999 留给框架，业务消息从 1000 开始分配。
- `seq` 由客户端指定，响应沿用请求序列号，服务端主动推送使用 0。
- `length` 只计算 `payload` 的字节数，包含 8 字节包头。连接默认读取上限为 64 KiB。

### 修改协议

将 Buf CLI 和 `protoc-gen-go` 加入 `PATH`。编辑 [sys.proto](proto/framework/sys.proto) 后，在仓库根目录执行以下命令。使用 Buf 1.76.0 和 protoc-gen-go 1.36.12 可以复现仓库中的生成文件。

```sh
buf generate
```

新增系统消息时，还需要在 [RegisterSystem](framework/message/registry.go) 中绑定消息 ID 和生成的 Go 类型。

## 已知问题

- **网络包编译**　[conn.go](framework/network/conn.go) 同时导入了两个名为 `websocket` 的包，`go.mod` 尚未声明这两个依赖，读写方法的调用也有待修正。当前 `go build ./...` 会失败。
- **模块停止**　[App.Start](framework/app/app.go) 尚未把启动成功的模块记入 `started`，导致 `Stop` 无法依次调用这些模块的停止方法。
- **心跳请求**　协议规定 `HeartbeatReq` 的 ID 为 1，默认注册表当前绑定为 0。上方示例使用的 `HeartbeatResp` 对应 ID 2。
- **协议检查**　`buf lint` 要求包名 `gs.sys` 对应目录 `gs/sys`，当前文件位于 `proto/framework`。此项检查未通过，`buf generate` 可以正常执行。
