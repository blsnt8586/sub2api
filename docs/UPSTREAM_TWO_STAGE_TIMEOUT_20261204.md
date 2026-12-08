# 首响应软阈值与首输出硬熔断

日期：2026-12-04。本地源码调整；没有部署、重启生产、修改生产配置或调用真实付费模型。

2026-12-07 更新：用户侧后续换号使用持久待换号状态，直到备用账号成功且当前会话粘性完成迁移，不再五分钟到期。见 `UPSTREAM_PENDING_ROTATION_20261207.md`。

## 行为

每个启用健康策略的托管账号使用两个独立阈值：

| 配置 | 默认 | 行为 |
| --- | --- | --- |
| `timeout_ms` | 30,000 毫秒 | 首响应超过此值，当前请求继续；记录用户对账号的后续调度避让 |
| `first_output_timeout_ms` | 60,000 毫秒 | 满此期限仍未观测到有效输出、工具工作或可信正数用量，关闭该上游尝试，释放槽位并内部选择其他合格账号 |

30 秒至 60 秒之间返回首输出的请求不因软阈值被取消或重跑。真实首输出及时、后续生成耗时很长的请求不受这项首输出硬熔断影响。普通性能下降阈值、按不同用户统计的全账号隔离及恢复机制继续使用原来的规则。

硬熔断在实际向账号发起上游请求前开始计时，响应头等待和前导事件等待共用期限。HTTP 200、心跳、排队状态、空内容都不解除期限。已有内容、工具工作或可信用量后的请求继续沿用已有结算与禁止盲重放边界。

用户明确接受硬熔断的成本取舍：取消仍会被上游扣费，换号可能增加成本。不能把未收到用量当作没有费用，也不根据本地超时推算并向用户加收一笔费用。

## 配置与覆盖

管理页账号健康策略分别展示“首响应避让阈值”和“首输出硬熔断”，保存到现有 JSON 策略，无数据库迁移。已有保存策略的 `timeout_ms` 保留；没有新字段的策略从默认值加载 60 秒硬熔断。新建默认策略软阈值为 30 秒。

HTTP 与 WebSocket 复用同一硬期限解析，不按 high/xhigh/max effort 延长。OpenAI、Anthropic、Gemini、Antigravity、Grok 文本流继续走共用保护；生图、视频及其他媒体任务和直接非流式 JSON 不扩大重放范围。既有响应归属、工具调用、正数用量、客户端取消及协议歧义边界保留。

## 验证

使用缩短的模拟时间验证两档行为，避免真实付费请求。测试覆盖普通与透传、两套 OpenAI 调度器、响应头与响应体等待、同账号当前请求只执行一次及下一次实际选备用账号；真实 Anthropic/Gemini handler 覆盖多个候选的硬熔断、并发释放和候选耗尽。前端验证两项可独立保存，后端验证旧策略补充默认硬期限及参数校验。

最终相关路径回归通过 2,370 项测试及子用例，另有 21 项依赖环境的跳过；其中 service 1,974 项、handler 370 项、repository 26 项通过。定向 race 测试通过 91 项，无数据竞争。前端健康策略组件与 locale 完整性共通过 17 项测试，`pnpm typecheck` 和修改文件 ESLint 均通过。

扩大检查时的 `TestCNProviderBalanceCheckRunOnceProbesClineUsage` 失败，已使用修改前源码的 Go overlay 复现同一失败；最终相关路径回归明确排除此项，没有把全仓库测试描述为通过。初轮与最终结果分别保存在 `/tmp/sub2api-two-stage-timeout-regression.jsonl` 和 `/tmp/sub2api-two-stage-timeout-final-regression.jsonl`，修改前复现记录为 `/tmp/sub2api-two-stage-timeout-baseline.jsonl`。

`go vet ./internal/service ./internal/handler`、临时 server 编译、service/handler/repository 的 integration-tag 编译及 `git diff --check` 均通过。integration-tag 仅编译，没有执行真实数据库集成测试。编译产物仅写到 `/tmp/sub2api-two-stage-timeout-server`，没有构建发布二进制或替换运行服务。
