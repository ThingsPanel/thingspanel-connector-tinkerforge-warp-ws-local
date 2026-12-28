# ThingsPanel Tinkerforge WARP WS local (P059)

TP-819-v2 免费、独立 service 连接器，SDK v1.1.0。WARP1/2/3/4 Smart/Pro 和 WARP2+独立 Energy Manager 设备信息和遥测。1.0.2 增加可选的充电停止控制，仅在设备支持厂家 HTTPS Digest API 和手动停止槽位且由租户明确启用时使用。不实现远程启动、解除停止、限流、自动相切换、继电器、用户认证或安全设置变更。官方 ThingsPanel 1.4.10 Linux 合成设备平台已通过源版本与精确镜像应用验收；amd64/arm64 不可变镜像及安装归档已核验，正式签名目录 plugin-connectors-v1.0.11/catalog 1.6.7 已生效，精确原包在官方 1.4.10 Linux AMD64 合成设备监测验收通过；资源中心新版待发布，原 1.0.1 记录及封面保留。真机、ARM64/containerd 实机安装和原位版本升级未验。

## 安装和配置
- 先核查设备本机 HTTP(S)/WebSocket API 支持，保持真实设备既有授权和控制策略。默认仅允许明确批准的本地 IP/CIDR，`WARP_ALLOWED_CIDRS` 必须由管理员配置，不能 /0。文档保留地址 192.0.2.10/11 **不是实际设备**。
- 构建 `go build ./...`，或 `docker build -t local/tp819-warp:1.0.2 .`（管理平台真实安装需通过经批准签名目录且 image_id 为实际不可变镜像，详见 Kit 安装流程）。仓库示例 catalog image_id 是占位符，不可用于安装；请勿手动使用候选镜像替换正式安装包。
- 管理平台通过 SDK 注入 `TP_PLUGIN_RUNTIME_TOKEN`、`CONNECTOR_SERVICE_IDENTIFIER=tinkerforge-warp-ws-local`、`CONNECTOR_INSTANCE_ID`、连接地址 `THINGSPANEL_BACKEND_URL`、MQTT broker `TP_MQTT_BROKER`。端口 9001，/health；`SERVICE_SYNC_INTERVAL` 代码默认 60s，正式目录安装参数为 10s。
- 租户接入凭证表单：`endpoint` 为 HTTP(S) origin，不含路径、URL凭据或查询。HTTPS 使用操作系统证书验证；HTTP仅限经批准本地网络，Digest MD5/SHA-256 qop auth（旧无 qop也支持），无 Basic 或自动降级。Digest 在 HTTP 下不加密数据，优先使用 HTTPS 并核对设备固件支持。仅需配置设备已有账号，不自动启用任何认证选项。不向重定向目标发送凭据。凭证字段 username/password 非 URL；Digest 凭证本身由 ThingsPanel 受控凭证流程保存，不在日志、设备发现响应或模型字段输出。
- 可选独立 WEM：`energy_manager_endpoint`、`energy_manager_username`、`energy_manager_password`；验证 WEM 独立 UID/类型，主连接与 WEM 角色隔离，不把 WEM 电表/EVSE 数据混入充电桩。仅当存在独立设备且授权时使用。若任一要求的端点失败，整次采样失败，不构造零值。
- `meter_index` 默认0（0–31），选中已配置电表；`timeout_seconds` 2–30默认10；`interval_seconds` 5–3600默认15。每次采样 GET /info/name、/info/features、只读 /ws WebSocket 初始事件快照，限制消息大小、事件数、超时，失败退避并重连。未收到合法状态/所声明电表字段时不上报，保留真实零。已发新电表 ID 后废弃旧映射，数组长度不等/重复 ID 拒绝。
- 服务发现以设备 UID 稳定 hash 为身份（非原始 UID），protocol_config 同时保留原始发现 `device_number` 和 `remote_id`；绑定外层平台命名空间 ID 不覆盖。每个设备单独 MQTT token 会话，埋点按 SDK 默认主题，解绑取消 worker。

## 设备控制（真实平台同应用合成设备验收通过；正式原包未做控制、真机待验）

- 在**对应已发现设备的 protocol_config** 明确配置布尔值 `enable_stop_control: true`（每设备独立，默认 false，连接器不发送停止写请求；接入点 voucher 不授予控制权限），同时使用受信任证书 HTTPS 和用户已有 Digest 账号；默认关闭。地址需解析为唯一管理员许可 IP。
- 平台正式命令模型为 `stop_charging`（无参数）。按受控 MQTT 设备凭证订阅注册前缀 + 平台实际设备号；每次操作先核查服务运行身份、租户、设备绑定、凭证、启用和激活，再校验设备 UID。
- 仅一次 POST 官方 `/evse/stop_charging`，载荷 `null`；读取独立 GET `/evse/slots` 确认第 4 槽 active 且 max_current=0 后返回命令成功。已有停止状态则不重复写入。此命令控制的是手动充电允许槽位，不保证接触器即时断开，也不承诺具备紧急断电功能。
- 拒绝其他命令、保留消息、MQTT DUP 和有界两分钟进程内重复消息，原生平台幂等键复用同一回执；不宣称跨重启持久防重放。认证失败及绑定变更均不允许控制；不重新自动发出旧命令、不自动解除停止、不修改其他安全/用户/负载管理限制。重新开始充电由设备本身正常授权流程处理。
- 对缺少官方手动停止槽/HTTPS认证的固件保持监测能力；不伪造控制。独立 WEM 只监测。

## 字段
|字段|含义/单位|
|---|---|
|warp_type|设备 API 类型字符串|
|iec61851_state_raw|原始 CP 状态：0/1/2 上游表示 A/B/C，其他不自行解释|
|configured_external_current_a / configured_user_current_a|设定电流 mA→A，不代表实际充电电流|
|user_enabled|设备用户使能状态布尔，只读|
|active_power_w|有符号有功 W；保持原符号，不自行假定正负方向|
|import_energy_kwh / relative_energy_kwh|电表绝对/相对电能 kWh，relative 仅旧 meter/values API|
|voltage_l{1,2,3}_v / current_l{1,2,3}_a|相电压 V/电流 A，只报告实际收到|
|vehicle_soc_pct|已启用 ISO15118 的 WARP4 可选百分数，null/缺失不报；不采 MAC/RFID|
|pm_external_control_raw / pm_active_phases|独立 WEM / 集成 PM 的状态原始代码、1或3相状态，非控制命令|
|observed_at|采样 UTC 时间，不冒充设备时钟|

现代 meter IDs 74 功率，209 进口电能，13/17/21 相电流，1/2/3 相电压；旧 meter/all_values 前3电压、后3电流；legacy meter values 与现代接口互斥。来源固定 evcc 修订及厂家 API，见 docs/source-evidence.json。实际固件版本、机型功能、单位及符号必须由真机确认。WARP4 SoC 需要对应支持的固件和已启用设备功能，不自动更改配置。

## 测试和状态
`go test -race -v ./...`（本机有 mosquitto 会执行真实 wire 回放；没有则测试明确标记 skipped），`go vet ./...`。
覆盖 8 款 WARP Smart/Pro 以及 WARP2 两款+WEM、Digest 两端认证、模型身份、现代与旧 meter、0/负值、缺失字段、权限拒绝、TLS、重连/隔离及 SDK mock platform、MQTT wire。本机模拟并非平台验收或真机；真实 stock ThingsPanel v1.4.10 合成设备 [源验收 52348341125](https://github.com/ThingsPanel/thingspanel-connector-tinkerforge-warp-ws-local/actions/runs/52348341125) 与 [精确应用镜像验收 52353167136](https://github.com/ThingsPanel/thingspanel-connector-tinkerforge-warp-ws-local/actions/runs/52353167136) 均通过。后者使用原 AMD64 不可变镜像的临时仅测试 CA 派生层，校验 /app 与原包逐字一致、原包不含测试 CA；实际原生安装、参数、绑定、当前/历史、在线、WARP4 单次停止控制回执与独立槽位读回、无额外写入、解绑均通过。默认未授权同型号设备 ACK 超时且零尝试、零写入，不是权限拒绝回执。另有 [正式默认签名原包监测验收 52373958238](https://github.com/ThingsPanel/thingspanel-installer/actions/runs/52373958238)：原包从默认目录真实按需安装，核验运行 /app 与全部 19 许可、无测试 CA/信任覆盖，原生 WARP4 和 WARP2+WEM 发现、绑定、当前/历史、在线、解绑均通过。该原包测试仅监测，不含控制操作；前述同应用 CA 派生层停止验收单独成立，不能证明所有固件或物理停止。参见 docs/acceptance.md。

## 来源与权利
实现为本地协议监测字段和窄范围 stop-only 控制的新编写，SDK 生命周期参考本组织 Kit service-go 及 P010（3d8c99c4），不复制 evcc 对设备的控制实现。第三方模块许可文本在 licenses/；SDK v1.1.0 原始发布包未附 LICENSE；所有者 zjhong 已明确授权覆盖该版本（SDK PR #1 已合并，merge 01080bb994fe7c1f882da1a1d90f127b42854413，授权原 v1.1.0 tag fa39f24）。精确授权文本与 LICENSE_SCOPE、Go 工具链 LICENSE/PATENTS 在 licenses/。2026-12-28 所有者已明确授权免费插件第一方自有监测与本候选窄范围 stop-only 代码采用 Apache-2.0，范围详见 LICENSE_SCOPE.md；第三方条款不变。
