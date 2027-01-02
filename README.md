# Actility ThingPark connector preview

## 安装前检查

在 [ThingsPanel 资源中心](https://r.thingspanel.cn/marketplace/plugins/device/actility-thingpark) 核对 **Actility ThingPark 0.1.0**。下方检查工具仅适用于该版本的指定镜像。资源中心的镜像索引列出 Linux AMD64 和 ARM64。仓库里的 `device-connector.yaml` 使用 ARM64 示例标签，安装时应以目标环境的签名目录和资源中心固定摘要为准。

先准备独立的 webhook_id、至少 32 个字符的高熵令牌和允许的 DevEUI。安装后绑定设备，通过受控 HTTPS 代理只转发 POST /thingpark/{webhook_id} 到运行端口 9002，保留 9001 为内部端口。安装器不会自动开放回调端口。向已绑定设备发送已知上行并核对遥测，HTTP 204 也可能表示忽略了未绑定设备的消息。

如需提前核对本机镜像，可在有 Docker 和 Go 1.22 或更高版本的 Linux 主机取得含检查工具（`cmd/check-image`）的源码。固定使用提交 `a23f40148a845cb61e2ad2edc95dcb66041ba528`，不要用浮动的分支或标签代替：

```bash
git clone https://github.com/ThingsPanel/thingspanel-connector-actility-thingpark.git
cd thingspanel-connector-actility-thingpark
git checkout a23f40148a845cb61e2ad2edc95dcb66041ba528
```

按目标平台设置 `platform`，ARM64 主机改为 `linux/arm64`。拉取步骤需要访问镜像仓库，检查程序只读取标准输入，不启动容器；输入超过 4 MiB 会被拒绝。脚本须开启 Bash `pipefail`，避免管道前段失败被后段掩盖。Docker API 1.49 或更高版本应显式用 `docker image inspect --platform` 指定平台：

```bash
set -o pipefail
platform=linux/amd64
image='ghcr.io/thingspanel/thingspanel-connector-actility-thingpark@sha256:d7ad97a59b7b9f84e55f9ff377c683f4930a3d69bb42ddd8ced945c9861a4365'
go build -o ./check-image ./cmd/check-image
docker pull --platform "$platform" "$image"
docker image inspect --platform "$platform" "$image" | ./check-image "$platform"
echo '本机镜像记录与目标平台和索引摘要匹配'
```

旧版 Docker 若不支持 `inspect --platform`，只可在与目标相同架构的主机上、且 inspect 输出的 `Os`/`Architecture` 明确与目标一致时去掉该参数使用；跨架构记录或平台信息不明确时不要据此判断。

退出码 0 表示本机记录匹配。非零时暂停安装，核对平台、版本及 `RepoDigests` 中的完整仓库名和索引摘要。如果 Docker 只记录了某个平台的子清单摘要，工具也会拒绝；子清单摘要不足以通过检查，但这本身不能断言镜像损坏，此时应核实索引与子清单的对应关系。不要把镜像 ID 或子清单摘要当作索引摘要。检查结果不证明镜像来源、签名、实机连通性或安装成功。

通过当前环境的 ThingsPanel 插件安装入口选择该版本。若安装目录没有该版本，请联系维护者核对签名目录。安装后从服务所在内网检查 `/health`，再按上面的步骤验证设备数据。不要公开 SDK 管理端口。

## Protocol and configuration

Apache-2.0. Receives official ThingParkX IoT Flow HTTPS connector uplinks in DevEUI_uplink JSON envelope; optional decoded payload field. Setup: choose a unique webhook_id, generate a high-entropy route token at least 32 characters and separately configure device_euis explicitly. Bind the approved devices in ThingsPanel. A deployment operator must publish only HTTPS POST /thingpark/{webhook_id} through an authorized TLS reverse proxy to runtime port 9002 (SDK port 9001 remains private; the installer does not automatically publish the webhook port). Configure ThingParkX HTTP Destination URL to that HTTPS URL; add custom header Authorization: Bearer YOUR_TOKEN. Keep Basic HTTP compliance OFF and raw decoded format OFF. Enable Strict Mode if retry on transmission failure is desired; retries can produce duplicates, no durable deduplication. The connector rejects invalid token/ambiguous shared tenant route and forwards only exact bound EUI (case is normalized uppercase). Non-uplink or absent-unbound accepted messages return 204 and are ignored; malformed returns 400; forwarding failure returns 503. No proprietary tunnel token synthesis, direct LoRaWAN radio management, live discovery, location notifications or downlink. Scope only official typed/untyped JSON uplink (numeric values may be numbers/quoted canonical numeric strings), with flat scalar decoded fields. HTTPS termination, firewall allow rules, authorization token and route uniqueness are deployment prerequisites; external data does not assert online.

References: https://docs.thingpark.com/thingpark-x/latest/Connector/HTTP/ ; https://docs.thingpark.com/thingpark-x/1.3/Message/UplinkMessage_without_using_driver/ ; https://docs.thingpark.com/thingpark-x/1.3/Message/Uplink_Message_with_Decoded_payload/ . Run go test ./... . Local official-shaped HTTP fixture exercises route auth, tenant ambiguity and device mapping. Not real ThingPark cloud or externally exposed installation.

验收、干净重建与清理见 [docs/acceptance-and-rebuild.md](docs/acceptance-and-rebuild.md)，脱敏配置与 inspect 样本见 `examples/`。
