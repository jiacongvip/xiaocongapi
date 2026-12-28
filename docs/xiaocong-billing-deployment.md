# 小葱收费与计费部署说明（原子计费安全模式）

本文档说明 `xiaocongapi-new-api` 当前**受支持的小葱收费部署模式**、Redis 模式限制、验证方式，以及各客户端入口真实的 `operation_id` 防重能力。

## 1. 受支持模式：计费安全模式（默认）

**适用：生产收费部署、小葱网关预扣/退款、IndexTTS / ComfyUI 按秒计费。**

硬性条件：

| 配置 | 要求 |
| --- | --- |
| `REDIS_CONN_STRING` | **不设置**（或为空） |
| `BATCH_UPDATE_ENABLED` | `false` |
| `MEMORY_CACHE_ENABLED` | 不开启（避免共用余额留在进程内存缓存） |
| 数据库 | 使用主库事务；余额、预扣、结算、退款都走 `withXiaocongBillingTx` |
| 部署形态 | 默认单实例 `new-api`（多实例/其他缓存模式当前未验证，按受限部署处理） |

仓库默认配置已经调整为该模式：

- `docker-compose.yml`：只声明镜像 `image: ${XIAOCONG_NEW_API_IMAGE:-xiaocongapi-new-api:local}`，**默认不包含 `build`**；默认不设置 `REDIS_CONN_STRING`，`BATCH_UPDATE_ENABLED=false`。Redis 服务本体已移出默认 compose，只在显式追加 `docker-compose.redis-cache.yml` 时创建，因此默认收费模式与实际启动行为一致。
- `docker-compose.build.yml`：仅用于从本仓库源码构建小葱定制镜像（`Dockerfile`，不再是上游 `calciumion/new-api:latest`），必须与 `docker-compose.yml` 叠加使用。生产镜像二选一，不要混用：

  **方式 A：源码构建（包含小葱当前源码改动）**
  ```bash
  docker compose -f docker-compose.yml -f docker-compose.build.yml up -d --build
  ```
  默认构建并运行 `xiaocongapi-new-api:local`。源码未变后的日常启动可去掉 `--build`：`docker compose -f docker-compose.yml -f docker-compose.build.yml up -d`。此方式不要设置 `XIAOCONG_NEW_API_IMAGE` 去指向已发布镜像（否则构建结果会按该变量打标签，容易与发布镜像混淆）。

  **方式 B：使用已发布的小葱预构建镜像（不构建本地源码）**
  ```bash
  export XIAOCONG_NEW_API_IMAGE='<你的小葱发布镜像>:<明确版本号>'
  docker compose pull new-api
  docker compose up -d
  ```
  不要追加 `docker-compose.build.yml`，也不要加 `--build`；默认 compose 没有 `build`，Compose 只会拉取/运行 `XIAOCONG_NEW_API_IMAGE` 指定的已发布镜像。若镜像已通过 `docker load` 导入本机，可跳过 `docker compose pull new-api`。确认镜像不是上游 `calciumion/new-api:latest`。
- `docker-compose.dev.yml`：同样默认不启用 Redis 缓存余额，Redis 服务本体只存在于 `docker-compose.dev.redis-cache.yml`。
- `.env.example`：已注明收费部署必须保持 `REDIS_CONN_STRING` 未设置、`BATCH_UPDATE_ENABLED=false`。

### 验证收费模式已生效

以管理员身份调用对账接口：

```http
GET /api/xiaocong/gateway/billing/reconciliation
```

响应中的 `atomic_billing_unavailable` 应为空字符串。若返回非空原因，说明当前进程仍启用了 Redis 缓存余额，小葱新原子计费入口会被拦截。

> 说明：原子计费拦截保留不变。如果当前进程启用了 `REDIS_CONN_STRING`，网关预扣/退款与 IndexTTS/ComfyUI 按秒计费会返回明确不可用（保留查询与历史账本，不会并行扣款）。请不要通过删除拦截或只改部分入口来绕过。

## 2. 非收费/缓存联调模式：Redis 缓存模式（明确拦截新收费）

仅当你不需要小葱新收费链路（只做缓存联调、历史查询或非小葱接口）时使用：

```bash
# 生产 compose（源码构建路径 + Redis overlay）
XIAOCONG_REDIS_CONN_STRING='redis://:你的密码@redis:6379' \
  docker compose -f docker-compose.yml -f docker-compose.build.yml -f docker-compose.redis-cache.yml up -d --build

# 生产 compose（已发布预构建镜像路径 + Redis overlay，不构建源码）
XIAOCONG_NEW_API_IMAGE='<你的小葱发布镜像>:<明确版本号>' \
XIAOCONG_REDIS_CONN_STRING='redis://:你的密码@redis:6379' \
  docker compose -f docker-compose.yml -f docker-compose.redis-cache.yml up -d

# 开发 compose
XIAOCONG_REDIS_CONN_STRING='redis://redis' \
  docker compose -f docker-compose.dev.yml -f docker-compose.dev.redis-cache.yml up -d
```

该 overlay 同时创建 `redis` 服务并设置 `REDIS_CONN_STRING`、`BATCH_UPDATE_ENABLED=true`；不追加该 overlay 时默认 compose 不会创建 `redis` 容器，也不会注入 Redis 环境变量。**默认配置不会让人误以为收费路径已可用**；启用 Redis 后：

- 网关预扣/退款式新提交、IndexTTS / ComfyUI 按秒计费入口返回不可用原因；
- 普通查询、历史账本、素材同步、非小葱接口不受影响；
- 不要使用“只给部分入口开原子计费、其余仍走 Redis 缓存余额”的混合模式；缓存旧余额会覆盖或绕过数据库扣减，预扣/退款无法保证一致。

## 3. 各入口真实的 `operation_id` 防重能力

| 入口 | `operation_id` | 防重能力与返回字段 |
| --- | --- | --- |
| 小葱智能网关 `POST /v1/xiaocong/gateway/task` | 支持（放在请求体 `operation_id`/`operationId`；**建议必填**，不传则每次都是新提交） | 同用户同 `operation_id` + 相同请求指纹：返回原任务（提交/查询响应含 `task_id/status/acceptance_status/submit_stage/remote_task_id/line_code/billing_status/billing_round`；没有单独的 `existing_task` 文本标记）；处理中/待核对返回 `40902`、不同参数返回 `40901` 等明确业务码；任务级还带计费轮次与提交阶段：超时/断网/回执未知落 `submit_stage=pending_review` 保留预扣，不自动切线/重提/退款；已有远端任务号只续查；人工恢复接口 `POST /api/xiaocong/gateway/tasks/:id/resolve-pending-review`（`action=rebind|refund|settle`）。 |
| IndexTTS `POST /v1/xiaocong/digital-human/indextts` | 支持（`operation_id` / `operationId`） | 相同 `operation_id` + 相同参数：已提交返回 `acceptance_status=existing_task`、`task_id`、`operation_state`；处理中/待核对返回带 `error_code=code=XIAOCONG_OPERATION_PROCESSING / XIAOCONG_OPERATION_PENDING_REVIEW` 等字段；不同参数返回 `conflict` / `XIAOCONG_OPERATION_CONFLICT`。新提交成功返回 `acceptance_status=accepted`；错误响应含 `acceptance/acceptance_status/acceptance_state/error_code/code/retryable/not_accepted/pending_review/processing/already_submitted/conflict/may_have_accepted`。 |
| 通用 ComfyUI `POST /v1/xiaocong/digital-human/comfyui/run` | 支持（同上） | 同上；提交前先登记计费操作，5xx/超时/响应损坏、缺失/未知业务码、HTTP 408 与业务码 408 均归为待核对，只有明确拒绝白名单（如 400/401/402/403/404/422、429 限流等明确业务码）才允许按规则重试/切引擎或转分段。 |
| Niwa 配音 `POST /v1/xiaocong/digital-human/tts` | **不支持** | 同步直出接口，没有 `operation_id`、没有远端任务号可续查。仅提供受理分类字段：`acceptance_status=not_accepted`（解析失败/文本为空/渠道或密钥配置错误、上游明确 4xx 或业务拒绝）/`pending_review`（请求已发出后的超时、网络错误、5xx、响应读取/解码失败、无 data/audio_url）；不返回 `operation_id`。客户端对 `pending_review` 禁止自动重提、换引擎或拆段。 |
| 快速构建 `POST /v1/tasks/xiaocong-digital-human`（通用任务插件入口） | **不新增** | 没有云端口 `operation_id` 幂等，依赖客户端本地操作记录：本地生成并持久化 `operationId/inputFingerprint`，提交前先落盘，已有 `taskId` 只续查，已有音频只重下；异常未知或回执丢失时阻止自动重提。 |

> 索引：小葱客户端桌面端对 IndexTTS / Niwa 的“参考音频、整段、分段”配音请求均在 `dsh-newapi-fork/digital-human-studio/src/index.ts`，`DigitalHumanQuickBuild.tsx` 负责界面侧生成/保存稳定 `operation_id`、重试复用与明确确认入口。

## 4. 发布前/部署检查清单

1.  `REDIS_CONN_STRING` 未设置；`BATCH_UPDATE_ENABLED=false`；`MEMORY_CACHE_ENABLED` 未开启。
2.  镜像路径二选一：源码构建用 `docker compose -f docker-compose.yml -f docker-compose.build.yml up -d --build`；预构建镜像用 `XIAOCONG_NEW_API_IMAGE='<小葱发布镜像>:<版本>' docker compose pull new-api && XIAOCONG_NEW_API_IMAGE='<小葱发布镜像>:<版本>' docker compose up -d`（不加 `docker-compose.build.yml`）。两种方式都只启动 `new-api` + `postgres`；默认 compose 不定义 `redis` 服务，不会出现 `redis` 容器。确认镜像来自本项目构建或明确指定的小葱版本镜像，不是上游 `calciumion/new-api:latest`。
3.  先执行数据库增量迁移（AutoMigrate）以创建/补齐网关任务的 `submit_stage/submit_started_at/submit_finished_at` 等列；**不要在本次部署脚本中自动跑迁移**，按现有发布流程执行。
4.  调用对账接口确认 `atomic_billing_unavailable` 为空。
5.  网关调用方始终带唯一 `operation_id`；客户端 `DigitalHumanQuickBuild` 已支持复用原标识与确认重新生成/切换引擎。
6.  素材同步/配置保存前端由使用者自行编译发布。
