# Actility ThingPark 0.1.0 验收、重建与清理

本页是可移交的测试包说明，只覆盖本版本已交付内容，不代表整版结项或
平台/真机验收通过。

## 制品核对

- 资源中心条目版本 0.1.0，镜像固定为
  `ghcr.io/thingspanel/thingspanel-connector-actility-thingpark@sha256:d7ad97a59b7b9f84e55f9ff377c683f4930a3d69bb42ddd8ced945c9861a4365`，架构 linux/amd64 与 linux/arm64。
- 安装前按 README 的 `cmd/check-image` 步骤核对本机镜像记录；子清单
  摘要不足以通过检查，也不能据此断言镜像损坏。
- 仓库当前无版本 tag/Release 可核对时，以资源中心固定摘要与签名安装
  目录为准，不要用浮动标签代替。

## 脱敏配置与样本

- `examples/config.example.json` 为脱敏示例，地址/令牌/EUI 均为占位，
  部署时替换为隔离环境的值，禁止把真实凭据提交进仓库。
- `examples/inspect-amd64.json`、`examples/inspect-arm64.json` 为正常
  inspect 样本；`examples/inspect-invalid-null.json` 为必须拒绝的反例。
- 依赖由 `go.mod`/`go.sum` 锁定，构建使用 `-mod=readonly`。

## 干净重建与冒烟

在干净检出目录运行：

```bash
bash examples/smoke.sh
```

脚本只在自建临时目录构建，依次做 `go vet ./...`、
`go test -count=1 ./...`（含协议正常/异常用例与样本测试）、构建
check-image 并跑正常/反例样本；结束时仅删除该临时目录。

协议范围：ThingParkX HTTPS 上行：正常用例为本地 httptest 官方形状 DevEUI_uplink 且令牌与绑定 EUI 匹配；异常用例覆盖令牌错误、租户路由歧义、未绑定 EUI 忽略与畸形 JSON（见 http_test.go）。

## 平台验收（需隔离 ThingsPanel）

有隔离平台时再做：从签名目录安装本版本、检查 `/health`、创建物模型
与设备、绑定数据源/订阅、发送已知样本并读回遥测。无平台时以上为
未验项，不得用本地模拟结果替代。

## 定向清理

仅清理本次 test/temporary 资源：脚本临时目录、本地构建产物与测试
进程；保留源码、文档与验收证据。不删除共享卷、正式资源或未知对象。
