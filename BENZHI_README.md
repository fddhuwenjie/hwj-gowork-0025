# 本质评测环境说明

## 项目

- 项目编号：`hwj-gowork-0025`
- 项目名称：剧场服装洗护流转服务
- 项目说明：管理演出服装、演出场次、洗护批次、污损检查、返洗轮次和领用记录。

## 固定环境

- Go toolchain：`go1.26.5`
- go.mod language version：`go 1.21`
- GOTOOLCHAIN：`local`
- 支持平台：`linux/amd64`、`linux/arm64`
- Docker 基础镜像：`golang:1.26.5-bookworm`
- Docker manifest：`golang@sha256:53eeac89074db483fdf0ab3be1df32bf6e47562263d2d0d6baa7f26acb4957dd`

## 构建

```bash
./build_benzhi_docker.sh hwj-gowork-0025:benzhi-amd64 linux/amd64
./build_benzhi_docker.sh hwj-gowork-0025:benzhi-arm64 linux/arm64
```

## 运行

```bash
docker run --rm -it --network none hwj-gowork-0025:benzhi-amd64 bash
```

## 容器内验证

```bash
go version
go env GOTOOLCHAIN GOPROXY GOMODCACHE GOCACHE
go test ./...
go vet ./...
go build ./...
```

---

# 项目 README 同步内容

# 剧场服装洗护流转服务

本服务管理剧场演出服装从发放、回收检查、洗护组批、清洗复检到重新发放的完整流转过程。服务使用 Go 标准库实现 HTTP JSON API 和线程安全内存存储，无需外部依赖。

## 功能特性

- 演出服装、演出场次、洗护批次、污损检查、领用记录五类核心实体。
- 服装状态链：可领用 → 已领出 → 待洗护 → 洗护中 → 可领用（正常流转）；洗护中 → 返洗 → 洗护中 → 可领用（返洗流转）。
- 复合约束：
  - 存在未关闭污损的服装不能发放。
  - 服装不能同时进入洗护批次和领用记录。
  - 复检不合格保留原批次记录并进入返洗轮次。
  - 取消批次恢复全部服装原状态。
- 可领用查询同时考虑尺码、角色、场次时间和当前状态。
- 线程安全内存存储，适合开发与测试环境。

## 目录结构

```
.
├── cmd/server/main.go          # 服务入口
├── internal/model              # 领域模型与状态常量
├── internal/store              # 内存存储
├── internal/service            # 业务逻辑服务
├── internal/httpapi            # HTTP JSON API
├── docs/API.md                  # 完整接口与错误语义
├── go.mod
└── README.md
```

## 构建与运行

```bash
go build ./...
go run ./cmd/server
```

服务默认监听 `:8080`。

## 测试

```bash
go test ./...
go test -race ./...
go vet ./...
```

## API 说明

所有请求与响应均为 JSON 格式。

### 创建服装
`POST /costumes`

请求体：
```json
{
  "name": "王子斗篷",
  "size": "M",
  "role": "王子",
  "fabric": "丝绸",
  "wash_method": "干洗"
}
```

### 创建演出场次
`POST /shows`

请求体：
```json
{
  "name": "《哈姆雷特》第一场",
  "start_time": "2025-04-01T19:00:00Z",
  "end_time": "2025-04-01T22:00:00Z",
  "venue": "主剧场"
}
```

### 发放服装
`POST /loans`

请求体：
```json
{
  "costume_id": "1",
  "show_id": "1"
}
```

### 归还服装（回收检查）
`POST /returns`

请求体：
```json
{
  "loan_id": "1",
  "damage_description": "左侧袖口有污渍"
}
```
若不需登记污损，`damage_description` 可省略或置空。

### 关闭污损检查
`POST /damages/{damage_id}/close`

### 创建洗护批次
`POST /wash-batches`

请求体：
```json
{
  "fabric": "丝绸",
  "wash_method": "干洗"
}
```

### 将服装加入批次（组批）
`POST /wash-batches/{batch_id}/costumes`

请求体：
```json
{
  "costume_id": "1"
}
```

### 执行清洗
`POST /wash-batches/{batch_id}/wash`

### 复检
`POST /wash-batches/{batch_id}/inspect`

请求体（`results` 键为服装 ID，值为是否合格）：
```json
{
  "results": {
    "1": true,
    "2": false
  }
}
```

### 取消批次
`POST /wash-batches/{batch_id}/cancel`

### 查询可领用服装
`GET /costumes/available?show_id=1&size=M&role=王子`

响应包含符合条件的服装列表，结果按服装编号稳定排序；场次已经结束时返回错误。

### 查询服装洗护历史
`GET /costumes/{costume_id}/wash-history`

返回该服装在所有批次中的历史轮次记录。

复检必须一次提交当前轮次全部待检服装的结果，漏项或未知服装编号都会整体失败且不改变批次状态。复检不合格的服装必须重新执行清洗后才能再次复检；同批次仍有返洗服装时，已合格服装也保留在批次中，直至整批完成或取消。

## 状态说明

- `available`：可领用
- `in_use`：已领出
- `pending_wash`：待洗护
- `washing`：洗护中
- `rewash`：返洗中

## 容器化

仓库已提供 `Dockerfile`、`benzhi.Dockerfile`、`.dockerignore`、`build_docker.sh` 与 `build_benzhi_docker.sh`，可用于 linux/amd64 和 linux/arm64 构建。构建脚本支持无网络运行验收。
