# 上游管理扩大审查后的本地修复

日期：2026-12-01，Asia/Shanghai。

## 范围和边界

承接 45 服务器上一轮只读审查，修复确认的五类缺口。生产样本用于错误结构和频率判断；所有新增测试使用合成正文、凭据和本地 httptest/miniredis/PostgreSQL 临时表或独立测试容器。

- 保留进入本轮前的脏工作树；没有 reset、覆盖现有二开、push、生产写入、重启或部署。
- 没有调用真实付费模型，没有重放生产用户上下文，没有自动改 Provider 绑定或手动账号策略。
- 没有生成新的正式嵌入式发布二进制；后端编译产物仅用于本地 smoke 验证。

## 1. 流内传输错误的安全恢复

与历史 #38092 同结构的平铺 `type:error/code:upstream_stream_read_error`，以及嵌套的 `upstream_http2_stream_error`、`upstream_stream_truncated`，纳入结构化服务端错误分类。

- 原生、透传和 SSE 转 JSON 使用相同分类；WebSocket 解析支持实际 error 信封的平铺、嵌套形式，HTTP bridge 首轮可在未输出时内部恢复。
- 明确 4xx、参数、上下文窗口、安全/内容策略等失败优先，不能因为同时带 server/transport 标记就无条件重试；不从 request 回显或消息中的 JSON 字符串提取信号。
- 已有语义或工具输出、可信正用量、图片/搜索工作或已取消的客户端不能为了换号重放。桥接和原生 WS 的新分支保留观察到的用量保护。
- 后续 WS 轮次没有被无条件跨账号重放；仍遵守既有当前轮历史完整性、工具配对和账号归属约束。

入口：`openai_stream_server_failure.go`、`openai_ws_forwarder_logutil.go`、`openai_ws_forwarder_support.go`、`openai_ws_forwarder_v2.go`、`openai_ws_http_bridge.go`。

## 2. 短有效期管理凭据不再成功后马上重刷

提前量为 `min(15 分钟, 持久化有效期 × 20%)`；持久化有效期由 `access_token_expires_at - last_token_refresh_at` 计算。保存有效期 14 分钟的 token，主动续期点约为成功后的 11 分 12 秒，而非下一个 15 秒扫描周期。

- 有效期内先使用已经成功续期的凭据；真实过期仍可触发续期。
- 尚无成功续期时间的导入凭据继续按原有认领期限处理。
- 获取 Provider 操作门后再次读取 token、成功时间和持久失败状态；过时快照不能重复旋转刷新 cookie。
- 管理端 429/撤销的持久退避与模型账号调度继续分离，不把管理 token 的刷新失败当成模型 API Key 失效。

入口：`sub2api_provider_probe_service.go`；回归包含实际 runner 连续两次扫描、短有效期边界、过期与首次导入，以及操作门内发现另一个操作已完成刷新的场景。

## 3. 连续恢复失败的持久退避

新增 `probe_failures` 与 `probe_failure_class`。失败类别为有限集合：余额、配额、凭据、权限、限流、配置、延迟、超时和其他上游错误，不把任意 provider message 或请求 ID 作为持久化分类键。

- 默认 60 秒基准下：60、120、240、480、960、1800 秒，之后保持 1800 秒；已有更长的管理员间隔不被缩短。
- 下一次成功探测重置失败退避，但仍需达到原有连续成功次数和后续真实流量试运行标准才恢复。
- 失败类别改变、相关健康配置改变、绑定代际改变或重新进入隔离时重置。
- 连续次数和下次时间均落库，重启不重置；重复完成、旧 revision/token/admin generation 的结果不生效。
- 手动停用优先；仅减少长期失败时的探测频率，不自动解除隔离。
- 没有新增可能误判账号余额的 provider-wide 余额查询；充值但未修改绑定/策略时仍由后续到期探测确认恢复。

入口：`provider_recovery_probe_backoff.go`、`sub2api_provider_hybrid_health.go`；新增迁移 `281_provider_recovery_probe_backoff.sql`。已有迁移未改写。

## 4. 明示托管与手动账号的策略覆盖

完整与 lite 账号 DTO 同步返回 `provider_id` 和只读 `provider_health`。账号页新增托管/手动标识和解释：

- 托管账号显示上游名称、健康策略启用/关闭/未配置/读取未知状态；启用时展示当前去重用户阈值、窗口与用户避让时长。
- 策略读取失败不能显示为已经启用，管理页只做一次批量查询，不按每个账号回源。
- 手动账号明确使用自己的错误码停用、限流及独立会话避让规则，不宣称享有托管的两级健康策略。

入口：`provider_health_policy_summary.go`、admin account handler、account DTO/mappers、`AccountHealthPolicyBadge.vue`。

## 5. 历史选号证据与总耗时/错误码

新增 Ops `scheduling_diagnostics` JSONB，最多保留 128 条去重后的账号/原因判断：

- 本请求排除、用户健康隔离、会话避让、缓存恢复观察、平台/模型能力、窗口费用、配额、RPM、并发等既有判定。
- 已知到期时间及记录时剩余 TTL；没有证据则显示未知/不适用，不伪造 TTL。
- 每条候选是否有失败尝试记录。没有失败记录不等于已经尝试，候选池也不等于分组全部绑定账号；数据库/快照已提前过滤的账号不冒充本次遍历证据。
- 失败尝试数量、最后选中账号、确认完成时的最终成功账号、语义结果。失败尝试不包含成功尝试，不用 HTTP 200 冒充语义成功。

补写已有 `duration_ms`、`provider_error_code`、`provider_error_type` 字段：

- HTTP 时长从 Ops 中间件入口计至记录点；WS 在轮开始重置计时、在错误发生时冻结，不把后续轮或连接空闲时间算进旧错误。
- 错误码/类型仅从实际结构化错误信封提取并限长、过滤；认证阶段不继承先前推理账号错误码。
- 队列脱敏后释放 raw events，入库时从最后一条已脱敏事件重新验证错误码，避免异步链路丢码；新增端到端 middleware → queue → service 验证。
- 诊断不依赖会话正文采集开关，不额外保存请求内容、凭据、账号名称或会话标识；队列字节预算包含新增快照。
- 重用已有过滤/缓存结果，网关热路径不新增逐账号 DB/Redis 查询。Redis 返回现有 ZSET score 作为真实避让到期时间。

入口：`ops_scheduling_diagnostics.go`、`ops_upstream_context.go`、各调度器、`ops_error_logger.go`、`ops_service.go`、`ops_repo.go`、`OpsSchedulingDiagnostics.vue`。新增迁移 `282_ops_scheduling_diagnostics.sql`。

## 验证记录

以下数量均包含 Go 子用例，不将相关专项通过表述为全仓所有测试通过。

| 验证 | 结果 |
| --- | --- |
| 最终相关后端专项（service/handler/repository/admin/dto） | 854 项通过，9 项按独立缓存测试环境要求跳过；退出 0 |
| 最终相关竞态检测（service/repository/handler） | 108 项通过，1 项 PostgreSQL 凭据版本测试因未提供 DSN 跳过；退出 0 |
| 补齐本地 PostgreSQL 环境后复验前述跳过分支 | 13 项在 `-race` 下全部通过，无跳过；包含缓存保护、原始用量去重、凭据版本栅栏及恢复退避持久化；退出 0 |
| 新数据库迁移及真实 PostgreSQL 仓库读写 | 3 项通过，无跳过；退出 0 |
| 前端组件与账号页相关回归 | 5 个文件、36 项通过；退出 0 |
| 前端 vue-tsc 类型检查、改动文件 ESLint | 通过，退出 0 |
| 最终相关后端 go vet、server 编译 | 通过，退出 0；输出仅在 `/tmp/sub2api-audit-fix-server-20261201`，不是正式 embed 发布包 |
| git diff --check | 通过 |

另做更大范围单元回归：完整 handler 2,633 项、admin 882 项、dto 50 项、migrations 104 项通过；repository 1,274 项通过、26 项按环境跳过，另一个未改动的 `TestAliyunCaptchaVerifier_TransportError` 在这次批量运行中失败。该验证码测试单独重跑通过，尚未确认偶发原因；不把整个大范围回归写成全绿，也没有借本轮任务修改无关验证码模块。service 未重新跑不加筛选的全包套件，之前审查记录中的既有失败不因此宣称消失。

PostgreSQL 专项包含：恢复失败次数跨实例保存、重复完成无效、旧配置/绑定代际结果无效、成功重置且单次成功不直接恢复、隔离所有权/手动停用，以及 Ops 单条/批量 INSERT 与详情读取、既有会话快照 TTL 保持有效。

主要日志：

- `/tmp/sub2api-audit-fix-acceptance-20261201.jsonl`
- `/tmp/sub2api-audit-fix-race-final-20261201.jsonl`
- `/tmp/sub2api-audit-fix-integration-final-20261201.jsonl`
- `/tmp/sub2api-audit-fix-postgres-extra-20261201.jsonl`
- `/tmp/sub2api-audit-fix-frontend-final-20261201.log`
- `/tmp/sub2api-audit-fix-packages-20261201.jsonl`
- `/tmp/sub2api-audit-fix-unrelated-baseline-20261201.log`

本地日志前缀：`/tmp/sub2api-audit-fix-`，日期后缀 `20261201`。

上线需包含新的两条迁移和前端资源。尚未部署，生产历史缺失的正文、错误码和选号证据不能追溯补全。
