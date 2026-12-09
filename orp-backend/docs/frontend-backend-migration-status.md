# Go 控制面后端功能盘点

更新日期：2026-10-22。

> 2026-10-22 追加：公网节点 `198.51.100.11` 的候选验证现状见下方“2026-10-22 公网 Agent 校验尝试”。

## 结论

本地 Compose 演示闭环已覆盖资源管理、认证/RBAC、配置渲染与校验、三节点分批发布、回滚、观测、日志和审计；异步候选及策略管理界面、受限 Agent Canary/历史回滚/人工恢复接口和完整成功响应 schema 已接入。2026-10-18 在独立服务器部署非 root Agent 节点，验证了远端候选 `nginx -t`、批次发布和中央历史回滚；该次为单目标验证，没有覆盖多节点 Canary 观察门槛或重启恢复。随后在 `198.51.100.10` 部署公网 IP 验收服务，通过现有 18443 TLS 网关完成真实外部请求，确认节点收到网关转发的公网客户端 IP，City MMDB 可解析国家、城市和坐标。2026-10-19 复核验证专用公网 IP 路径：GET 返回 200，公开大屏 SSE 的 GeoIP 状态为 ready 且含定位点，快照按秒推进。这为该专用路由建立了日志到大屏 SSE 的端到端证据；实时日志 SSE、多业务路由覆盖、积压/故障恢复与容量仍未完成。2026-10-21 在 `198.51.100.11` 新部署固定非 root OpenResty/Agent profile，控制面收到该节点心跳并显示在线；该节点与 `192.0.2.10` 形成两个当前在线的 Agent 节点，但尚未执行跨节点 Canary、批次发布或故障恢复验收。配置比对已分开展示审计操作数、发布后的资源净差异数和渲染文本增删行数。旧系统数据迁移不属于本项目发布完成条件：项目尚未正式发布，既有导入代码仅作为可选兼容路径保留，不要求为历史旧库补齐映射。当前主要未闭环项是 root-master/helper 与其他拓扑支持、多节点 Canary 观察门槛、Agent/控制面重启恢复、独立部署的 Filebeat→Kafka→MySQL→GeoIP/API/SSE 日志链路、生产 Kafka 运维和全量运行时 OpenAPI 契约验收。2026-10-18 本地 OpenAPI 静态检查与服务可用性检查通过；独立公网部署已在 TCP 18443/18444 完成外部连通、控制台健康、大屏页面和登录配置脱敏检查。该部署验证基础安装和节点在线，不代表已完成生产级安全、容量、高可用或真实业务验收。

## 2026-10-19 两台服务器复核

- `192.0.2.10` 上的 Agent 节点 21 使用固定 `/etc/openresty/generated` 非 root 发布 profile，容器正常运行；本机回环 `18080/__orp/release` 返回当前活动版本 UUID。
- `198.51.100.10` 上的 Agent 节点 23 已通过节点 Token 连入控制面。修复了一个错误地重复启动 OpenResty、因回环端口冲突反复重启的容器：停止该故障容器后，以 UID 10001 单独启动 Agent 进程，不增加监听端口。原公网网关继续监听 18443/18444，节点服务继续监听回环 18085。
- 控制面数据库中的 Agent 心跳记录同时显示节点 21、23 最近数秒内收到心跳，证明两台机器上的 Agent 当前可同时连接控制面。该证据只证明在线与心跳，不构成多节点发布验收。
- 节点 23 的 Agent 配置仍使用 `/etc/orp-node-agent/nginx.conf`，`releaseRoot` 为空且 `probePort` 为 0，因此它不符合候选 `validate`/`publish` 所需的固定非 root profile。该节点不能加入 Agent Canary、候选发布或发布回滚目标。当前只有节点 21 具备已验证的 Agent 发布 profile。
- 公网路径 `https://198.51.100.10:18443/__orp/public-ip-check` 返回 HTTP 200；随后读取公开 SSE `/api/public/screens/events` 得到 HTTP 200，样本显示 GeoIP `ready`、1 个定位点，快照 `updatedAt` 按秒推进。此结果仅覆盖专用公网 IP 验证路径，不代表所有业务日志、生产队列故障恢复或容量已验收。
- 因缺少第二个已登记且具有固定发布 profile 的 Agent 目标，本轮（2026-10-19）没有执行双节点候选 Canary、跨节点发布或回滚。控制面管理 API 登录凭据验证返回 401；没有绕过 RBAC 直接写数据库。该历史结论已由 2026-10-21 新增节点在线结果更新；双节点发布验收仍待执行。

## 2026-10-21 新增节点验收

- 在控制面“公网 IP 验收中心·成都”登记 `agent-node-104-223-120-245`，节点 ID 为 25、Agent ID 为 `node-25`，并为该节点单独签发 Token。原始 Token 只用于目标主机配置，不写入本文档。
- 部署前修复前端权限指令未识别后端超级管理员 `*` 通配权限的问题；重新构建并部署控制面后，管理员可见“注册节点”和“快速接入”操作，节点登记与 Token 签发成功。
- 目标系统为 AlmaLinux 10.2 x86_64。由于该发行版版本不在 OpenResty 官方二进制包支持列表内，本次从 OpenResty 1.31.1.1 官方源码构建并验证 `openresty -V`；Agent 二进制 SHA-256 为 `986bc6735ac37945a16a5b4e148982d941e8c49c98278812bd430c5da9a853f4`。
- OpenResty 与 Agent 均由 `orp-agent` 非 root 用户运行，发布根目录为 `/etc/openresty/generated`，活动配置为 `active/nginx.conf`，固定版本探针为回环 `127.0.0.1:18080/__orp/release`。目标机仅保留 SSH `22/tcp` 与回环 `18080/tcp` 监听；没有新增或占用公网 80/443 端口。
- Agent 通过已校验的控制面证书连接 `https://198.51.100.10:18443`；网关访问日志记录该源地址的心跳 `POST /api/agent/v1/heartbeat` 返回 204，以及固定任务轮询返回 204。控制台刷新后节点状态为“在线”。目标机本地版本探针正常返回初始 release UUID，`orp-openresty.service` 与 `orp-node-agent.service` 均为 active。
- 该公网链路 TLS 握手实测约 8.5 秒，因此 Agent 配置将 `httpTimeoutSeconds` 设为 60。首次部署时出现过由 systemd 启动顺序/运行目录造成的瞬时服务失败，随后修复并复查服务稳定运行。尚未在该节点执行候选 `validate`、`publish`、Canary、中央回滚或重启恢复；当前证据只证明服务安装、本机探针、HTTPS 凭据认证与心跳在线。

## 2026-10-22 公网 Agent 校验尝试

- 控制台创建了候选 #4（UUID `687c2ca6-86a6-4870-b07c-aa7837304a0c`），冻结目标仅为节点 25，自动发布关闭。快照 Diff 仅包含回环管理探针 `127.0.0.1:18080`，无业务 HTTP/Stream 监听，因此此次候选不占用目标机 80/443。
- Agent 首次校验任务运行后因租约过期标记为“结果未知”；随后追加的第二次尝试在节点已有未完成任务时被拒绝（`node already has a pending Agent task`）。候选目前暂停，未创建发布批次，也未发布配置。
- SSH 只读检查确认 `orp-node-agent.service`、`orp-openresty.service` 仍运行，目标机只监听 SSH `22/tcp` 和回环 `127.0.0.1:18080`。Agent 日志中从 `198.51.100.10:18443` 拉取任务及发送心跳持续出现 60 秒响应头超时/EOF。
- 为避免校验任务先于远端 Agent 完成而过期，隔离构建中的控制面将 Agent 校验任务 TTL 提高到 8 分钟、worker/job lease 提高到 7 分钟；Agent HTTP 超时上限放宽到 3 分钟，目标配置当前为 120 秒。目标节点服务保持 active，监听仍只有 `127.0.0.1:18080`，未使用 80/443。
- 已按仓库 `build.sh` 生成包含前端资源的 Linux/amd64 控制面程序并部署到 `198.51.100.10`，替换时短暂部署过 macOS 二进制导致 systemd `203/EXEC`，随后立即回滚恢复服务并重新以 `GOOS=linux GOARCH=amd64` 构建部署。当前公网 `/healthz` 返回 `200`，首页和 JS 静态资源均返回 `200`；Chrome 原标签仍显示旧的“前端资源尚未嵌入”页面，需在浏览器强制刷新后确认前端视图。
- 控制端网关先恢复收到节点 25 的任务轮询 `204`，随后心跳 POST 也连续恢复成功：`01:42:14` 与 `01:42:41 UTC` 均返回 `204`；两台主机上的 Agent/OpenResty 服务均 active，目标仅监听 `127.0.0.1:18080`。这证明该时段 Agent 通信恢复，但此前间歇 EOF 说明长路径稳定性尚需继续观察。候选仍处于暂停状态，未重试校验、未创建发布批次，也未发布配置；待控制台强制刷新并确认在线状态后再单独重试候选，不得将既有未知任务标记为校验通过或发布验收。

### 2026-10-22 生产登录路径修复

- 生产完整构建的运行时配置 `VITE_GLOB_API_URL` 为空，导致浏览器把登录请求发到 `/auth/login`（网关返回 404），认证配置 `/auth/config` 则误命中 SPA 并以 HTML/200 返回，页面因此显示内部错误。
- 已在 `orp-frontend/apps/web-antd/.env.example` 明确设置 `VITE_GLOB_API_URL=/api`，重建并重新部署 Linux/amd64 控制面。线上运行时配置现为 `/api`；`/api/auth/config` 返回后端 JSON，`/api/auth/login` 空请求按预期返回 400“用户名和密码不能为空”，登录 JS 返回 200。该检查未使用真实口令，未重置账号密码；需浏览器强制刷新后再由用户确认实际登录。

用户已启动“完整 API 网关能力”补齐工作。阶段与验收标准见 [`api-gateway-roadmap.md`](api-gateway-roadmap.md)。2026-10-19 本轮把允许 HTTP 方法与路由级限流接入 Quickstart 路由抽屉、前端类型和 OpenAPI 契约；配置由 `/api/orp/http-listeners` 保存至 `orp_resource`，进入候选/发布器使用的同一资源模型。后端校验方法枚举及限流范围，渲染 `limit_except`、`limit_req_zone` 与 `limit_req`；限流默认关闭以维持现有行为。本地构建通过；目标 `nginx -t` 和真实 GET/POST/超限请求行为尚未验收，旧 `/api/centers/{centerID}/http-servers` 表模型仍为独立兼容面。完整 API 网关仍未完成。

2026-10-19 同一轮还完成了 API Consumer/API Key **管理面**凭据生命周期：V51 创建独立 Consumer 与 key 表；控制面提供 Consumer CRUD、分页 key 元数据查询、一次性签发、轮换和撤销。完整密钥只返回给签发/轮换调用一次，数据库只保留 SHA-256 哈希，审计仅保留不含密钥的元数据；停用 Consumer 会在同一事务中撤销有效 key。OpenAPI TS 与静态 Swagger JSON 已同步。`lookupAPIKey` 目前只是未接入代理请求链路的后端 helper，因此无效或撤销 key 尚不会通过真实网关请求返回 401；匿名/受保护路由策略、身份注入、上游伪造身份头清理、消费者授权/配额以及真实 MySQL 生命周期验证仍未完成。不能将阶段 1 或完整 API 网关标为完成。

## 功能状态总览

| 功能域 | 状态 | 现状与边界 |
|---|---|---|
| 登录与个人资料 | 已实现 | MySQL 账号、签名令牌、刷新/登出、bcrypt、OTP、个人资料与密码操作。 |
| 公网登录配置 | 默认安全 | 未登录可读取的登录配置接口默认只返回用户名和验证码开关，不返回管理员密码；仅设置 `ORP_LOGIN_PREFILL_CREDENTIALS=true` 才会启用本地演示预填，公网部署保持关闭。 |
| 角色与权限 | 权限、审计和中心范围已接入 | 超级管理员独占账号/角色管理；内置平台管理员、配置编辑员、发布操作员、审计只读和敏感数据审计员职责分开。账号、角色、权限及密码重置变更事务性写入审计。自定义角色可配置中心范围，后端对资源、旧接口、发布节点、日志及审计记录执行范围校验；详见 [`rbac-role-model.md`](rbac-role-model.md)。 |
| 配置资源管理 | 已实现（模型覆盖范围内） | Center、节点、HTTP/Stream、TLS、DNS、策略、系统配置、字典/配置分组及审计 CRUD。旧 UUID 数据导入代码作为可选兼容路径保留，不是本项目完成或发布阻塞条件。 |
| 密钥与敏感字段 | 已实现（当前部署边界） | 敏感配置、证书私钥和 OTP 等使用 AES-GCM；密钥须由部署安全提供，需按实际环境验证备份、轮换和访问策略。 |
| 配置渲染 | 局部实现 | 确定性渲染覆盖已建模的 HTTP/Stream 资源、证书、DNS、错误页和部分策略；并非通用 NGINX 语法树。节点级原生指令、主动健康检查、`slow_start` 等不支持项会被拒绝。 |
| API 网关路由策略与调用方认证 | 路由配置已接入，待数据面验收；凭据管理仅完成管理面 | Quickstart 路由抽屉可限制允许的 HTTP 方法，并设置按客户端 IP 的速率、突发额度与 nodelay；冻结快照 renderer 生成 `limit_except`、单节点共享区和 `limit_req`。尚未在目标节点执行 `nginx -t`、未对允许/拒绝/超限/突发请求做真实验收；限流不是跨节点全局配额。Consumer CRUD 与 API Key 哈希存储、签发/轮换/撤销管理 API 已实现且已写入 OpenAPI；代理请求认证和每请求身份注入未实现，消费者授权与配额尚未实现。 |
| 发布预检 | 本地 Compose 与受限 Agent profile 已接入 | 既有同步预检冻结快照、运行目标 `nginx -t` 并保存 Diff/结果；已登记 Agent 节点也可领取冻结制品并回报实际校验结果。Agent 预检仍由 HTTP 请求同步等待。 |
| 发布与回滚 | Compose 闭环；Agent 局部闭环 | 三个本地 Compose 节点与固定非 root Agent 支持加权批次和 Canary 观察门槛；观察期后由本地版本探针或 Agent 固定 `probe` 任务核对 Canary 节点实际版本。中央历史回滚仅从成功发布快照创建新 release UUID，先核对当前活动版本，再执行固定 `validate` 与 `publish`；Agent 通过同一固定任务链执行。root-master/helper profile 不接受候选发布。 |
| 配置比对统计 | 已区分三种统计口径 | 操作记录是中心范围内、从所选节点最近一次成功下发时间起的审计事件；资源净差异按该节点最近成功发布的冻结快照对比当前中心资源；文本增删行数对比该节点运行配置与最终渲染配置。范围与单位不同，不要求数值相等。首发前没有资源快照基线，只展示初始配置文本差异。 |
| ADR-0015 异步候选与发布 | 支持固定目标，非通用 | V44/V46、候选 API、attempt/job 持久化、租约/公平调度和失败重试已接入。Worker 对固定 Quickstart 节点执行候选目录 `nginx -t`，对目标快照含已登记 Agent 的异地节点复用固定 `validate` task/artifact API。候选冻结时保存逐节点版本/摘要及语义、文本 Diff；每中心 `maxInflight` 有 RBAC、审计与跨实例限额。候选管理、Diff、中心策略已有界面。候选默认只校验；创建时可显式启用“所有目标通过后自动发布”，或通过 `orp:publish` 手动触发。V49 关联发布批次并用 DB lease 防重复创建；发起前重新核验权限、配置、节点身份和冻结基线。非 Quickstart 无 Agent、root-master/helper、原生指令及其他拓扑会明确失败。 |
| 进程中断恢复 | 有限、安全优先恢复 | V47 持久化 Agent task→batch/item 关联。控制面重启后取消未领取任务，可信成功结果可记为成功；存在未开始或结果未知项的批次进入 `recovery_required`。`POST /api/orp/publish/batches/{id}/reconcile-continue` 要求逐项提交人工观察 UUID，并由本地固定探针或 Agent 固定 `probe` 再核对：只接受该冻结候选 UUID 或通过预检记录的基线 UUID。批次详情返回真实 item ID 和服务器计算的 `requiresReconciliation`；进度抽屉只为这些项目收集人工观察 UUID。已开始但仍在基线的失败项只标为跳过，绝不重放；仅原未开始项在目标身份未变化、候选仍已校验且活动版本仍等于冻结基线时重新入队。缺少基线、探针不匹配、候选失效或身份变化时拒绝续跑。尚待真实 Agent/MySQL 重启场景验收。 |
| 节点 Agent | 受限 profile 已有独立部署验收 | 独立 HTTPS listener 支持心跳、固定 reload、候选制品读取、`validate`/`publish`/`probe` 任务及幂等结果回报。`probe` 仅读取固定本机 release endpoint，并核对从冻结候选派生的 UUID；候选发布限固定非 root profile。2026-10-18 已在隔离 Docker 容器部署节点 21，控制面节点状态在线；候选校验、发布和历史回滚成功。节点 23 在 `198.51.100.10` 在线，但使用旧配置且仅监听回环 `127.0.0.1:18085`，不满足固定发布 profile。2026-10-21 在 `198.51.100.11` 部署节点 25，采用固定非 root profile，Agent 心跳在线；该节点尚未执行候选校验、发布、Canary 或回滚。多节点 Canary/恢复、root-master/helper 和其他拓扑仍未验收。 |
| 监控与大屏 | 已实现（本地数据源） | 节点指标 REST 与单节点 1 秒 SSE、健康样本、延迟历史、大盘 REST/SSE；独立大屏提供世界及 23 个行政区的 2D/3D 卡片、名称/代码搜索、亮暗主题和地图下钻。来源点与流线依赖 GeoIP 公网请求数据。Redis 可用于快照缓存和生成队列，不是配置权威；生产容量、告警 SLO 和高可用尚未验收。 |
| 日志 | 本地链路已实现，生产运维有验收文档 | Filebeat 配置独立持久化 registry/磁盘队列及可配置队列上限、Kafka ACK；控制面 consumer 将超限/无效 envelope 的 topic/partition/offset、字节数、SHA-256 和固定原因码写入拒绝表，只有拒绝元数据落库后才提交 offset，避免 poison message 无限阻塞。原始拒绝 payload 不存储，拒绝记录目前没有 UI/API；生产容量、保留、归档与故障注入仍须按 [`kafka-log-operations.md`](kafka-log-operations.md) 和 Quickstart [`LOG-OPERATIONS.md`](../../../orp-quickstart/deploy/LOG-OPERATIONS.md) 完成目标环境验收。 |
| GeoIP | 专用公网 IP 验证路径实时链路已验收；其他日志来源仍待验证 | 服务器 City MMDB 解码、`/__orp/public-ip-check` 的公网访问日志、Filebeat→Redpanda→MySQL→大屏 SSE 闭环已通过单请求验收：数据库事件数由 4 增至 5、consumer lag 为 0，SSE 快照显示 1 个请求和 1 个 GeoIP 点。该服务器新增 JSON access log 和独立 Filebeat 容器，仅采集此专用路径；不表示所有 gateway 访问日志、生产保留/容量/故障恢复均已验收。数据库文件被 `.gitignore` 排除；DB-IP City Lite 地图显示 CC BY 4.0 来源链接。详见 [`geoip-operations.md`](geoip-operations.md) 与 [`kafka-log-operations.md`](kafka-log-operations.md)。 |
| TLS 到期告警 | 已实现（代码路径） | 告警渠道、规则、检查、投递记录及飞书消息实现；不同生产渠道凭据、网络、重试和告警验收须按环境完成。 |
| OpenAPI | 成功响应 schema 已补齐；运行时部分抽样 | Go ServeMux 路由与前端规范结构静态检查通过；所有有正文的成功响应均声明 schema。中心列表、候选列表/详情和中心策略曾做运行时抽样；新发布差异资源净变更字段和其余写入/错误分支尚未逐项对照。 |

## 已接入真实服务

- 独立项目 `orp-frontend/` 使用 Vue/Vben 前端，开发服务器将 `/api/**` 代理到本地 Go 控制面；Nitro Mock 已关闭。
- 根 Go 控制面整理为独立项目 `orp-backend/`；导入目录 `app-epvimbagnu2p/` 保留为历史参考，不属于当前三个项目。
- 登录、登出、签名令牌、管理员初始化、用户与角色、读写权限、个人资料、密码修改及 OTP 使用 MySQL 存储。密码采用 bcrypt；证书私钥、敏感配置值与 OTP 密钥采用 AES-GCM 加密。
- Center、节点、HTTP 监听、Stream 服务、证书、DNS、Upstream、IP 组、系统配置与配置分组支持持久化增删改查，并记录变更审计。控制面启动不再自动导入旧业务数据；新建中心仍为兼容现存旧路由而写入 UUID 镜像记录。
- HTTP/Stream 全局指令与日志格式、证书到期统计、配置项明文授权读取、分组排序和批量移动已接入。
- HTTP 错误页面已接入 HTTP 全局默认与单站点覆盖：支持状态码默认页和 Content-Type 专用页，保存时校验状态码、媒体类型与 1 MB 正文上限；发布渲染生成内容类型 map、受控 internal location 和候选页面文件，单站点设置按键覆盖全局值，其他配置继续继承。对应 Go 接口已列入 OpenAPI。
- 本地 `openresty-east-1`、`openresty-east-2`、`openresty-east-3` 已接入真实发布：MySQL 冻结候选与节点清单、分别在容器内运行 `nginx -t`、切换各自活动制品、reload，并通过各自工作进程的版本探针确认加载；失败会尝试恢复原版本。配置比对、待发布汇总、批次进度、历史查询与历史快照回滚已接入。
- 权重分批按节点权重升序执行；首批可进入观察期，支持自动到期、立即推进与中止未下发节点。运行中节点失败时停止后续批次。
- 节点定时探测持久化延迟与健康状态；节点指标读取 Docker 和 NGINX 状态以及访问日志。节点运行状态操作实际启动、暂停或停止本地容器，再核对目标状态。
- 节点实例指标抽屉使用鉴权 SSE，建立连接后立即推送，之后每秒推送一个指标快照；关闭抽屉时中止连接，断线后退避重连。Kafka 入库场景的请求量/错误率/带宽使用 MySQL 时间范围聚合，避免每秒重扫全天事件；无持久化事件时仍保留本地日志回退读取。
- 本地节点、HTTP 监听和 Stream 服务日志按目标读取；HTTP 访问日志驱动大盘请求量、状态码、延迟、带宽、趋势与排行。大屏展示页为卡片目录，包含世界地图及 23 个行政区各自的 2D/3D 页面，支持搜索、亮暗主题和行政区下钻；页面通过鉴权 SSE 使用真实大盘数据。配置 GeoIP City `.mmdb` 后按客户端公网 IP 聚合来源点，并仅连向录入坐标的中心。大屏页面切换时暂停 SSE，避免标签缓存留下重复长连接。
- 三个本地 OpenResty 节点各由 Filebeat 采集 access/error 文件日志，发布到 `ORP_KAFKA_BOOTSTRAP_SERVERS` 配置的 Kafka（当前本地地址 `127.0.0.1:9092`、主题 `orp-access-logs`）；Go 控制面按消费者组持久化、去重并解析访问记录。大盘访问指标优先使用持久化 Kafka 数据，实时日志页通过鉴权 SSE 推送新日志；没有 Kafka 记录时保留本地日志读取回退。
- Upstream 的普通 Hash 与一致性 Hash 策略已增加显式变量键，HTTP/Stream 渲染均生成对应指令；非法表达式被预检拒绝。
- Stream 上的 `ip_hash` 映射为 `hash $remote_addr`，提供同客户端地址粘性选择；HTTP 仍使用原生 `ip_hash`。
- Stream 服务可组合多个“上游组:目标端口”：渲染器展开组内节点，生成服务专属上游并代理到它。单组保留组级负载策略；多组采用轮询，其他组策略或原生指令会被预检拒绝。

## 历史旧数据兼容（非发布阻塞项）

本项目尚未正式发布，用户确认无需迁移旧项目数据，因此 V1–V28 旧 UUID 表的全量兼容不纳入当前完成度和发布验收。控制面启动只执行版本化 schema migration，不再调用 legacy 业务数据导入器。仓库已有的受限导入代码及 V50 报告仅作为可选兼容实现保留，当前没有启动入口；不要求为旧库补字段、扩展映射或验证历史数据。若将来明确需要迁移，再单独授权并立项；本项目的新库不会自动导入旧系统数据。`MIGRATION_SOURCE_DB_*` 仍只供外部 MySQL 到 Compose 的运维脚本使用。

| 旧数据 | 当前迁移 | 映射/冲突规则 | 状态 |
|---|---|---|---|
| `center` | `centers` | 保留 UUID `legacyId`、code、name、enabled；code 冲突、损坏 UUID 或重复映射阻止中心阶段并回滚全部本次导入。 | 已实现 |
| `nginx_node` | `nodes` | 保留 UUID、中心 numeric ID、name、host、servicePort、enabled 状态；安全的绝对控制 URL 写入 `controlEndpoint`。含 userinfo 或 query 的 URL 不复制并阻断节点类。 | 已实现，需样本确认字段分布 |
| `http_upstream` 与 targets/members | `upstream-groups` | 保留组/成员 UUID；映射目标 host/port、weight、maxFails、failTimeout、backup、keepalive 与 zone 指令。两个成员表同时有行、空目标、重复 host:port、disabled/dynamic-DNS target 或 active health check 会阻断该类。 | 已实现受限映射 |
| `stream_upstream`、`stream_server` | `upstream-groups`、`stream-services` | Stream 上游转为单目标组，服务按上游 UUID 绑定组名和目标端口；保留 legacy IDs、监听端口/协议和访问/错误日志路径。动态 DNS、active health check、策略、无效上游引用会阻断相应类。 | 已实现受限映射 |
| `tls_certificate` | `certificates` | 校验证书 PEM、X.509 与 key pair；从证书提取域名/有效期并保留 Center scope；私钥使用 `ORP_DATA_KEY` 生成与 `enc:v1` 相同格式的 AES-GCM 密文。密钥缺失/无效或证书不合法会阻断证书类，不写明文。 | 已实现受限映射；需用目标环境密钥验证 |
| `dns_resolver_configuration` | `dns-resolvers` | 仅导入 HTTP 全局作用域、单个 IP、启用状态、IPv6 关闭、整数秒 timeout（1–60 秒）、TTL（1–3600 秒）且无 target 的配置；迁移 UUID、TTL、timeout。其余范围/多地址配置阻断 DNS 类。 | 已实现受限映射 |
| `http_server` | `http-listeners` | 仅映射没有子 location/IP/API policy、无 HTTP singleton 配置、可解析的证书/上游及安全日志路径的 server；TLS 证书必须已安全导入。 | 已实现受限映射 |
| HTTP location、策略、旧 singleton 配置、字典、审计/运行历史、角色/账号/发布历史 | 当前项目不迁移 | 旧模型与新模型不完全对应；项目尚未正式发布，无需兼容旧库，也不会将旧运行状态带入新项目。 | 不适用；不是待办 |

现有兼容导入若被部署方显式启用，仍按事务/savepoint、冲突阻断和保留源行的规则运行；其报告不代表需要执行迁移验收。

## 尚未构成真实功能闭环

| 功能 | 当前状态 | 完成条件 |
|---|---|---|
| 地理来源与地图流线 | 系统配置页可查看、导入和替换 MaxMind City / DB-IP City Lite `.mmdb`；工作区已预置 DB-IP City Lite 2026-10，文件完整性、数据库类型及 8.8.8.8 样例查找已验证，地图显示 DB-IP 署名 | 使用真实公网来源请求验收日志、API 返回位置和大屏坐标/流线 |
| 大规模日志统计与推送 | 控制面大盘鉴权 SSE 立即建立连接；缓存未命中时先推送可用的部分快照，再由后台队列生成完整快照，后续每 10 秒刷新；Filebeat→Kafka→MySQL 日志持久化消费与鉴权实时日志 SSE 已接入 | 冷缓存下约 1.7 秒收到首个可用指标、约 4.7 秒收到完整快照（本地约 16 万条访问记录）；进一步降低全量统计耗时需优化访问日志聚合查询。生产部署还需配置 Kafka 容量、分区、保留期及数据库归档 |
| 生产节点发布 | 已接入固定 Agent 任务与制品读取；仅非 root OpenResty profile 可做目标校验、激活、版本探针和本地失败回滚；V47 已加入保守的重启核对；Agent Canary 与中央历史快照回滚已接入固定 probe/validate/publish 任务链。2026-10-18 在独立服务器以非 root 容器实际验收候选校验、发布和中央历史回滚，回滚后的本机版本探针匹配新生成的回滚 UUID | 覆盖 root-master/helper 与其他安全 profile；使用多个 Agent 目标真实验收 Canary 观察门槛；在目标环境验收失败补偿和重启核对 |
| 跨进程继续执行 | Compose 启动时做版本探针恢复；V44 异步校验 lease 过期后标记结果未知；Agent 发布 task 已持久化关联，重启时仅核对明确完成的成功结果或取消未领取任务；其他状态进入人工核对。人工观察与服务端探针一致后，可调用受限继续接口恢复尚未开始的目标 | 在真实 Agent 环境验收重启、未知任务、候选活动/基线活动和多控制面实例续跑；状态不明或已开始失败的 task 永不重放 |
| 旧项目数据迁移 | 不适用 | 用户确认旧数据可忽略；本项目尚未正式发布。旧导入代码仅作为可选兼容路径保留，不作为完成条件 |
| OpenAPI 契约验证 | 静态检查通过；部分运行时读取响应已抽样 | 当前规范有 113 个操作、127 个声明示例；按“存在非 204/205 的 2xx 响应”统计，有正文的成功响应条目均包含 schema，缺少 schema 数为 0。2026-10-17 本地 Quickstart 运行时抽样校验了中心列表、候选列表、候选详情、中心并发策略四种实际响应，均符合 `public/swagger/openapi.json` 对应 200 schema。仍未覆盖全部写入操作、错误分支和字段条件组合；204/205 无正文。 |
| 高级 NGINX 指令 | 主动健康检查、`slow_start` 与节点级原生指令目前在预检时明确拒绝 | 为每项指令实现版本兼容的渲染、目标 `nginx -t` 和发布回归 |

保存资源只证明 MySQL 中存在该记录，不证明目标 OpenResty 节点已加载该配置。Go 的健康检查、前端构建成功和模拟数据也不构成发布证据。

## 已验证（历史记录，日期截至所列批次）

- 2026-10-19 公网大屏路由与行政区索引修复：用户通过 `https://198.51.100.10:18443/screen/?map=world&mode=2d` 访问时，原配置将 `/screen/` 交给控制面 SPA，显示默认控制台；随后控制台“大屏展示”页请求 `/maps/admin-index.json` 被大屏静态目录错误接管，返回 404。已在 18443 网关增加 `/screen/` 静态入口，将大屏所需根路径 `/maps/*`、`/dotted-globe.js` 映射到只读大屏资源目录，并为 `/maps/admin-index.json` 增加精确路由代理到控制面静态资源。`nginx -t` 与 reload 成功；行政区索引通过公网返回 200，JSON 根节点为中国且含 34 个省级条目；世界地图与大屏资源可访问，18443 的 `/api/public/screens/events` 返回 SSE dashboard 事件，控制台 `/` 仍返回 OpenResty Pilot。18444 原有大屏入口及两个监听端口均不变。
- 2026-10-18 独立公网部署复核：控制台使用 TCP 18443，大屏使用 TCP 18444；两个公网端口 TCP 握手成功，控制台 `/healthz` 返回 `200`，大屏 `/index.html` 返回 `200`。匿名 `/api/auth/config` 仅包含 `captchaEnabled`、`username`，不包含 `password`。服务运行于全新数据库；未导入旧项目业务数据，未配置 Kafka，也未接入 WAF 节点，因此当前没有真实 WAF 流量。使用自签名 TLS 证书，浏览器会显示信任警告。该结果是独立服务器部署与连通性验收，不等同于生产环境安全、容量、高可用和真实业务验收。
- 2026-10-18 独立 Agent 部署验收：在 `192.0.2.10` 上以 `orp-agent` UID 10001 的隔离 Docker 容器运行 OpenResty 与 Agent；OpenResty 探针只映射到宿主机回环 `127.0.0.1:18080`。Agent 通过 `https://198.51.100.10:18443` 的专用 `/api/agent/v1/` 网关路径，以节点专用 Token 连接控制面 Agent HTTPS listener（后端仅绑定 `127.0.0.1:18082`）；控制面节点 21 显示在线。候选节点 `nginx -t` 成功，发布批次 2、3 成功，中央历史回滚批次 4 成功；Agent task 记录含 `candidate-validate`、`validate`、`publish` 和 `probe` 成功结果，回滚后 `/__orp/release` 返回新生成的回滚 UUID `b2eb0adb-b0e6-4d6f-8b60-4e9a71067905`。临时 HTTP 监听资源已从当前草稿移除。验证覆盖单个 Agent 的非 root profile，不代表多节点 Canary 观察门槛、控制面重启恢复、root-master/helper、多机拓扑或生产容量已经验收；短时制品下载超时和初次目录权限错误均经重试/修正后成功，相关任务失败证据保留在审计历史中。

- 2026-10-18 公网来源 IP 验收：在 `198.51.100.10` 注册 Agent 节点 23（`public-ip-validation-198-51-100-10`）。公网 TLS 网关 18443 的精确路径 `/__orp/public-ip-check` 转发到仅监听回环的节点服务，未新增公网监听端口，也未占用 80/443。曾经的外部请求得到 200，节点响应包含真实公网客户端地址；测试客户端 IP 的 City MMDB 结果为中国成都。后续排查发现原部署未接 Kafka/Filebeat，本轮增加 loopback-only Redpanda broker 并为控制面配置 `127.0.0.1:9092`，consumer 已启动；不过 Filebeat/节点容器调整失败后已恢复公网服务，采集器尚未稳定运行，尚无链路恢复证据。当前公网请求仅证明来源 IP 转发与单 IP GeoIP 解析，不证明控制面日志、实时日志 SSE、dashboard 聚合或大屏流线。节点 Token 保存在 root 管理的配置目录并只读挂载给 Agent。

- 2026-10-18 当前复核：`go run ./cmd/openapi-check` 通过（81 条 Go 路由）；前端 `pnpm check:openapi` 通过（81 条路径、113 个操作、127 个示例）。本地 `orp-control-plane` 与 `orp-screen` 均处于运行状态，两个 HTTP 首页返回 200；控制面静态资源包含配置差异三种统计口径。该检查未覆盖本次差异 API 的实际登录态响应 payload，也未运行 Go/前端测试套件。
- 2026-10-15 本轮静态验证：后端 `go build ./...`、Go OpenAPI 路由检查（81 条路径）、前端 `typecheck`、OpenAPI 检查（81 条路径、113 个操作、127 个示例）、Agent `go build ./...`、两种 Quickstart Compose 配置解析及相关仓库 `git diff --check` 均通过；未运行测试。
- 2026-10-17 本轮大盘 SSE 本地运行验证：鉴权 SSE 响应头约 0.09 秒返回，首个可用部分指标约 1.7 秒，完整冷缓存快照约 4.7 秒；样本约 16 万条访问记录。首次可用响应已明显提前，但全量访问日志统计仍是冷启动主要耗时。
- 旧系统业务数据导入已从默认启动路径移除，按用户决定不属于本项目待办。Agent/生产节点重启恢复、Kafka 故障注入和生产容量也未完成目标环境验收。GeoIP 数据库已导入并通过 Reader/单 IP 解码检查，但公网请求到日志、API、大屏流线的端到端链路仍未验收。
- 2026-10-17 `root@192.0.2.10` 隔离 Agent 验收通过：通过 SSH 回环隧道连接本地控制面，在临时中心 ID 40 注册一次性 Token Agent 节点 ID 41，并将其 OpenResty 限定在专用临时端口 18080。验收过程中发现并修复三处集成问题：控制面制品读取白名单未包含 `candidate-validate`；Agent staging 未允许通过专用安全写入器落盘固定的 `nginx.conf`；中央回滚在持有节点行锁时同步创建探针任务，形成自锁等待。使用重建后的控制面及 Agent 完成候选校验，发布批次 4 在节点 41 成功，目标版本探针和 HTTP 请求均返回预期结果；随后对历史发布执行中央回滚，批次 5 成功，Agent 探针与活动目录均指向回滚生成的新版本 UUID `59ab3ce7-c880-4240-aeb7-3ab254223756`。验证期间 18080 增加了仅允许回环访问的临时入站防护。验收后已停止并删除临时容器、凭证和文件，移除该防护规则，通过 API 删除临时节点 41 与中心 40，并关闭 SSH 隧道；远端 18080/18443 均无监听，本地 Quickstart 原有服务均仍运行。该结果仅覆盖此次隔离非 root Agent 的校验、发布及中央历史回滚链路，不代表 root-master/helper、多节点生产拓扑、重启恢复或生产容量已验收。
- 2026-10-17 OpenAPI 运行时响应抽样：使用本地管理员只读调用中心列表、候选列表、候选详情和中心并发策略 GET，将实际响应 envelope/data 递归对照 `public/swagger/openapi.json` 的 200 schema，四项通过；当时样本包含 1 个中心和 3 个候选。此前 `pnpm check:openapi` 通过 81 条路径、113 个操作、127 个示例。该抽样没有覆盖写操作、错误响应、无数据/异常状态或所有可选字段组合，不构成完整运行时契约验证。
- 大盘 SSE 经真实 HTTP 验证：缓存未命中时约 7 毫秒返回等待事件、约 5.1 秒后收到完整快照；同一用户再次进入缓存命中约 9 毫秒收到快照。服务端流推送间隔为 10 秒。
- 本地 Kafka `127.0.0.1:9092` 上的主题 `orp-access-logs` 已由 Filebeat 自动建立；控制面消费者组正常连接且消费延迟为 0。真实请求 `release.local` 到 east-1 的 HTTP 监听后，访问日志经 Filebeat、Kafka 写入 MySQL，记录正确关联节点 11、HTTP 资源 12 和状态码 200。
- 前序变更的 `go test ./...`、`go vet ./...` 与新前端 `typecheck`、生产构建通过。
- 使用本地 Vite `/api` 代理实际验证：管理员登录；Center 与旧表同步；RBAC 只读用户写入拦截；配置分组移动、级联删除；敏感配置读取；登出令牌失效。
- 本地三节点预检均在对应容器内通过；全量发布后 18080/18180/18280 的版本探针返回同一候选 UUID，18082/18182/18282 的 `release.local` 路由均返回 `release-ok`。east-2 历史回滚成功。
- 权重分批的观察期、人工推进和中止未下发节点已在真实三节点批次中验证；节点暂停/恢复/停止/启动操作在 east-3 容器中核对通过。
- 节点延迟历史、容器指标、HTTP 访问日志、三项大盘 API 均返回实际采集结果；页面的模拟数值代码已移除。
- 修复地图大屏 iframe 相对路径导致的 404；控制面与大屏路由离开时关闭 SSE，重新激活后恢复。已在浏览器实点世界 2D/3D、四川 2D、成都 3D 页面，确认地图、真实节点指标和 SSE 请求计数/域名排行更新。之后导入 DB-IP City Lite 并确认文件可读、8.8.8.8 可解码；本地 SSE 样本仍全为未定位请求，未产生来源点/流线，因此公网流量端到端验收仍缺。
- 2026-10-06 的批次 14 重新预检并发布到三台节点，三项均成功；重建 east-1 容器后，18080/18180/18280 的实际工作进程仍返回同一版本 `6d11d5cb-7124-4b19-a8ff-967152414dd0`。活动配置包含客户端地址日志字段，east-1 的活动配置再次通过 `openresty -t`。
- Hash 配置在 HTTP 和 Stream 上分别通过实际 east-2 节点的非活动配置 `openresty -t`；尚未将 Hash 示例发布到活动配置。
- 多后端 Stream 临时服务在三节点分别通过 `nginx -t`，批次 15 全部发布成功；从三台容器访问 18300 均收到真实后端响应。删除临时服务与上游组后，批次 16 全部发布成功，三台节点的 18300 测试监听均已消失。
- Stream `ip_hash` 临时服务经批次 17 在三节点预检与发布成功，三台容器访问 18301 均收到后端响应；删除临时资源后批次 18 恢复正式配置，三台节点均成功。
- 批次 19 在金丝雀观察期中重启 Go 控制面：east-2 的活动版本经探针恢复为成功，east-1/east-3 的排队项被中止。清理临时配置后批次 20 在三节点成功恢复正式版本。
- 历史 OpenAPI 检查曾匹配 56 个路径和 83 个操作；截至 2026-10-18，Go 路由检查匹配 81 个路径，前端 OpenAPI 静态检查报告 113 个操作、127 个示例，均通过。运行时曾抽样核对 4 个只读接口，但完整响应契约仍未覆盖。
- HTTP 错误页渲染与非法输入单测通过；Go 渲染器生成的候选配置及页面文件已直接放入隔离候选目录，并在本地 OpenResty 1.31.5 容器内通过 `openresty -t`。另在隔离临时监听端口验证了带 `charset` 的 JSON 请求命中特定错误页、媒体类型不匹配时返回默认页、仅配置媒体类型页面时保留原生 404 回退；临时进程已停止。前端 `typecheck`、生产构建和 OpenAPI 检查通过；此项尚未通过控制台完整发布到三台活动节点。

GeoIP 数据文件不包含在仓库内。可在系统配置页导入获授权的 City `.mmdb`（默认存入 `runtime/geoip/`，目录可用 `ORP_GEOIP_STORAGE_DIR` 指定）；也兼容仓库外文件路径 `ORP_GEOIP_DB_PATH`。编辑中心时填写纬度和经度后，大屏会显示真实来源聚合及来源到节点所属中心的流线。仅公网客户端 IP 可定位，私有地址、缺失地址和数据库未命中计入未定位数。
