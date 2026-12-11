# 智能分组调度

一把 API key 可绑定多个分组，并主动启用 `cost`、`speed`、`balanced` 或 `sequential` 调度。旧密钥及 `legacy` / `priority` 配置保留原执行路径，不自动迁移。

## 使用

在「API 密钥」创建或编辑密钥，选择分组并调整顺序，再选择一种调度模式。窗口采用双栏布局，安全和用量限制在独立页签。已选分组展示平台图标、平台配色、倍率、用户专属倍率、高峰倍率和说明。选择分组即接受该组倍率，不设额外倍率上限；分组成员不主动测速。

| 模式 | 行为 |
| --- | --- |
| 成本 | 按用户实际倍率、有效首字延迟、用户顺序排序。慢但未超时的便宜组仍可能首选。 |
| 速度 | 优先有效首字延迟低的组，默认 5% 探索其他可用分组。 |
| 均衡 | 按 `(1-w) ln(max(rate,rate_floor)) + w ln(ttft_eff)` 排序，固定使用标准均衡 `w=0.5`，不提供二次偏好选择。 |
| 顺序 | 按绑定顺序尝试，跳过熔断组；恢复后新会话回到首选。 |

均衡模式默认启用 0.05 的滞回和平局带。探索和平局分流不改写稳定首选。`w=0` 和 `w=1` 分别完整委托成本与速度策略。超过延迟上限的组排到最后，但不删除。已有健康会话优先留在原组；账号粘性仍由原分组内调度器维护。

## 请求配置

`group_ids` 是有序的绑定列表，`group_id` 保留为兼容主分组。配置例子：

```json
{
  "name": "日常开发",
  "group_id": 1,
  "group_ids": [1, 2, 3],
  "group_routing": {
    "mode": "balanced",
    "params": {
      "first_token_timeout": 60
    }
  }
}
```

用户只配置调度模式和流式首字等待上限。其余参数使用系统策略，旧密钥已保存的高级参数不再覆盖系统默认，保存时一并清理。

| 参数 | 默认值 |
| --- | --- |
| `first_token_timeout` | 60 秒，仅流式 |
| `total_timeout` | 300 秒，从首次外发上游请求计时 |
| `deadline` | 首内容之前的跨组总预算：流式 120 秒、非流式 300 秒 |
| `max_switches` | 2（最多尝试 3 组） |
| `speed_weight` | 系统固定 0.5 |
| `ttft_floor` / `rate_floor` | 1 秒 / 0.01 |
| `hysteresis_margin` / `tie_band` | 0.05 / 0.05 |
| `ttft_cap` | 对应模型首字超时的一半 |
| `exploration_ratio` | 0.05 |
| `keepalive` | false |
| `model_timeouts` | 不接受用户覆盖 |

智能调度不再使用 `max_rate_multiplier` 筛选用户已选分组，旧的隐藏上限也不会生效。用户专属倍率和高峰因子仍正常参与排序与计费；模型、渠道价格表仍适用。非流式请求的总超时与总预算固定为系统默认的 300 秒，用户不能修改。

首内容包括文本、thinking 和工具调用内容；响应头、ping、SSE 注释及 `message_start` 不算。首内容前的协议帧缓冲，切换时丢弃。输出内容后不再跨组重试。最后一个可尝试候选没有短首字超时，但仍受剩余总预算约束；不保证遍历所有绑定组。

用户界面不提供 keepalive 及其他内部参数。系统 keepalive 默认为关闭；执行器仍支持系统开启后的 SSE 注释和错误返回。未发出 SSE 时返回 503 和各组失败摘要。参数、审核、用户余额和密钥权限错误直接结束；分组级额度不足可以尝试下一组但不污染全局健康。

显式 `X-Sub2API-Group-ID` 固定指定分组，不启用跨组切换，仍检查绑定权限。智能尝试禁止管理员 fallback 绕过绑定列表。

## 健康与可观测

统计来自实际请求，维度为「分组、客户端模型、端点、是否流式」。流式记录首内容延迟；非流式记录总延迟。样本窗口保留最近 10 分钟与最近 50 条的并集，默认按 120 秒半衰期衰减。样本不足使用历史均值，同组同端点同请求类型可共享先验；完全无历史时用 10 秒。

`ttft_eff=max(ttft_floor,0.7 P50+0.3 P90)+失败率×首字超时`。首字超时按当次超时值记录；客户端取消不增加健康失败数。

`config.yaml` 可配置共享健康阈值，对应环境变量使用 `GROUP_ROUTING_` 前缀：

```yaml
group_routing:
  window_seconds: 600
  window_samples: 50
  half_life_seconds: 120
  min_samples: 10
  prior_seconds: 10
  consecutive_failures: 3
  failure_rate: 0.5
  cooldown_seconds: 30
  max_cooldown_seconds: 300
  recovery_successes: 2
```

连续失败 3 次或至少 10 个样本中失败率达到 50% 后熔断；冷却指数退避。每个健康维度只允许一个半开探测租约，连续成功 2 次恢复。全部熔断时尝试获取一个受限的恢复租约；`Retry-After` 不可绕过。Redis 失败使用最多 4096 个维度、有效期 5 分钟的本地快照降级，trace 标记 `degraded`；降级时不放松权限、价格及时间预算。健康状态和样本在 Redis 24 小时无写入后过期。

管理员分组页的「调度健康」展示状态、P50/P95、失败率及样本数，支持手动重置：

- `GET /api/v1/admin/groups/:id/routing-health`
- `POST /api/v1/admin/groups/:id/routing-health/reset`，JSON 为 `{ "model":"…", "endpoint":"responses", "stream":true }`

重置由现有管理员认证和操作审计保护，状态代际阻止旧请求回写。成功用量与错误详情保存 `routing_trace`，可查看策略、候选评分、耗时和切换原因。不包含 prompt、密钥明文和原始上游错误体。

被放弃的尝试不扣用户费用；若上游返回了可计量用量，以独立失败尝试 ID 记录零用户费用和实际上游成本。最终成功或已输出内容的请求沿用现有计费去重。上游未返回用量时无法推算真实成本。

## 兼容与迁移

- 保持迁移 255、256；追加 257（倍率上限）和 258（用量、错误日志的 JSONB trace）。正常启动由现有迁移器执行，不批量改写旧密钥。
- 三层实现：`group_routing_strategy.go` 排序，`group_routing_executor.go` 统一尝试，`group_routing_health.go` / `group_routing_cache.go` 共享统计。沿用协议处理器和分组内账号选择；不重入主路由。
- 首期支持 Messages、Chat Completions、Responses、Gemini generateContent / streamGenerateContent 及现有文本别名。
- 图片、音视频、WebSocket、显式缓存、批任务、后台 Responses、compaction、含 `previous_response_id` 的续链保留旧流程。
- 未提供 session ID 时使用对话内容摘要作为尽力而为的会话锚点。需要严格会话隔离的客户端应提供现有显式 session 标识。
- 10 分钟窗口保留全部请求样本，极高 QPS 部署需要评估 Redis 内存。Redis 故障期间本地探测租约无法在实例间协调。

## 验证

后端定向测试：

```sh
cd backend
go test -tags unit ./internal/service ./internal/handler ./internal/handler/admin ./internal/repository ./internal/server/middleware ./internal/server/routes -run 'GroupRouting|APIKeyAuth|APIKeyGroup|UsageLogStatic|PrepareUsageLogInsert|ScanUsageLog|OpsInsert' -count=1
```

测试包括策略示例、端点等价、平局/探索比例、熔断/重置、并发租约、请求重放、真实 HTTP 取消、非流式等待、最后候选超时、首内容边界与失败尝试免扣费。时间语义使用缩短的测试参数。

可选本机集成测试：设置 `SUB2API_ROUTING_TEST_DSN`、`SUB2API_ROUTING_TEST_REDIS` 和 `SUB2API_ROUTING_TEST_REDIS_PASSWORD`，执行：

```sh
go test -tags routing_integration ./internal/repository -run 'TestGroupRouting(PostgresPersistence|RealRedis)' -count=1
```

PostgreSQL 测试用事务内临时表验证迁移及单条/批量写入，Redis 使用独立测试键并清理。没有真实模型服务调用，也没有生产负载压测。

## 首版交付记录（历史验证）

1. 健康层与执行器：接入可重放的逐组尝试、语义首字识别和 Redis 熔断租约。定向 HTTP 与 Redis 模拟测试通过。风险：协议转发继续依赖现有适配器，未访问真实模型上游。
2. 成本护栏：验证用户专属倍率、零倍率上限、显式组和 fallback 隔离。定向测试通过。倍率上限不等于最终美元费用上限。
3. 速度与均衡：验证 A/B 示例、端点等价、滞回、平局、探索、恢复和失败惩罚。种子随机测试通过。高 QPS 下 Redis 窗口成本仍需实际负载评估。
4. 界面与观测：四模式、参数、健康重置、请求链路和迁移落库完成。前端类型检查、生产构建和界面/语言测试通过；桌面、手机、深色截图完成。真实本机 PostgreSQL/Redis 测试以及实际 API 四模式保存、零上限和清空上限检查通过，临时密钥已删除。

当前界面简化：移除“最高可接受倍率”和高级设置；倍率评分下限、滞回、平局分流和探索比例等为系统内部策略。该改动不需要数据库迁移。

布局更新：短名称输入、紧凑分组调度和首字等待上限放在同一行，节省分组列表的高度；创建和编辑均展示品牌分类；已选分组采用图标、名称、倍率和操作对齐的列表；用量与安全按“用量管理”和“访问控制”组织。
