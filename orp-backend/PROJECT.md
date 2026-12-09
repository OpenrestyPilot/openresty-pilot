# ORP Backend — ORP Go Control Plane

Project identifier: `orp-backend`.

This directory is an independent Go project and can be built or deployed without the frontend workspace.

## Requirements

- Go 1.26.1
- MySQL 8.4 (schema is initialized/upgraded from `internal/store/migrations/`)
- Redis and Kafka are optional for core API availability; configure them when using dashboard snapshot queueing and Kafka log ingestion.

## Run locally

1. Copy `.env.example` to `.env`.
2. Set a strong `ORP_ADMIN_PASSWORD` and generate `ORP_DATA_KEY` with `openssl rand -hex 32`.
3. Configure a reachable MySQL instance, then load `.env` and run `go run ./cmd/control-plane`.

The API listens on `ORP_HTTP_ADDR` (default `:8081`) and exposes `/healthz`. To build the combined frontend/backend executable or its Docker image, use `build.sh` or `deploy/Dockerfile` from the monorepo root. Local MySQL/Redis/Kafka, OpenResty nodes, and Filebeat are started from the separate `orp-quickstart` repository.

To enable external Node Agent heartbeats and fixed reload tasks, configure the Agent HTTPS address, TLS certificate/key paths, client CA path, and public URL in **系统配置** (or set their corresponding `ORP_AGENT_*` environment variables to override them). This starts a dedicated HTTPS listener; nodes can authenticate using registered mTLS certificates or rotated per-node Bearer tokens. The node page's «快速接入» action issues a token and provides binary or Docker startup commands. See [Agent quick enrollment](docs/agent-quick-enrollment.md) and `../orp-node-agent/docs/protocol.md`.

Runtime options (HTTP/Agent listeners, Redis, Kafka, CAPTCHA and GeoIP paths) are seeded into **系统配置** at startup. Their priority is explicit process environment/`.env` value > enabled database setting > built-in default. Database settings are snapshotted during startup, so changes take effect after restarting the control plane. Keep MySQL connection credentials, `ORP_ADMIN_PASSWORD`, and `ORP_DATA_KEY` in the environment: they are needed before or while connecting to the settings database and must not be stored there. `.env.example` shows optional runtime overrides commented out.

Startup applies schema migrations only. It does not import business records from the previous project; the retained legacy importer is not called by the default startup path.

## 接入 OpenResty（向导与自检）

控制面不依赖同机 OpenResty，可以单独启动；OpenResty 由节点 Agent 主动心跳接入。首次启动（库中尚无节点）会自动打印接入向导，也可以随时手动运行：

```bash
go run ./cmd/control-plane onboard --guide-only                     # 只看步骤
go run ./cmd/control-plane onboard --node-host 10.0.0.21            # 步骤 + 连通性自检
go run ./cmd/control-plane onboard --node-host 10.0.0.21 --probe-port 18080
```

自检逐项输出通过/未通过与受阻环节：数据库连接与最新迁移、控制面 `/healthz`、Agent HTTPS listener 的 TLS 握手；指定 `--node-host` 后还会检查目标主机 OpenResty 探针端口是否可达。向导与自检都不阻断控制面运行。

## Checks

- `go test ./...`
- `go vet ./...`
- `go run ./cmd/openapi-check`

The frontend maintains the client OpenAPI document and its consistency check in the separate frontend project. It currently covers 81 routed paths and 113 operations; all non-empty success responses declare schemas. Four read-only responses have been sampled against their schemas, but full runtime payload conformance remains unverified. Publish comparison reports center-scoped audit events since the selected node's last successful publish, that node's net resource changes against its publish snapshot, and rendered NGINX text-line changes as separate measures.

## Node operations

The publish path supports the fixed local Docker nodes supplied by `orp-quickstart` and enrolled Agents using the fixed non-root release profile. Agent artifacts, `validate`/`publish`/read-only `probe`, Canary observation, central history rollback, and operator-confirmed batch reconciliation are implemented. V44/V46 provide asynchronous immutable candidates, validation jobs, diffs, center concurrency policy, and management UI; V49 adds an explicit manual publish endpoint and optional default-off automatic publish after every frozen target passes validation. Root-master/helper release and other node topologies remain unsupported because the current task contract has no signed authorization or root-owned replay ledger. See `docs/frontend-backend-migration-status.md` for migration and production-acceptance boundaries.
