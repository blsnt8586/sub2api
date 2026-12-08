# 账号模型准入与内部换号

## 本轮规则

本轮按用户要求替代“普通账号映射未命中也向上游尝试”的旧策略，不新增分组开关、数据库字段或账号迁移。

1. 普通账号存在有效白名单/映射时，请求必须命中白名单项（同名映射）、映射源键或通配符。映射目标本身不授予公开模型权限。
2. 未命中只排除当前候选，继续查找同一候选池的其他合格账号；不调用该账号上游，不为此标记账号健康故障。
3. 合格账号仍可能因上游配置变化、限流或传输异常失败；原有安全内部换号保留，重选仍遵守模型规则，不因其他账号失败而突破限制。
4. 没有配置任何模型规则的账号保留平台默认能力/原生协议限制。Antigravity 等平台已有的默认目录与模型归一化继续有效。
5. 自动透传未开启“透传时按账号模型筛选”时，页面已有模型限制禁用语义保持不变；开启后按源模型筛选，不应用映射目标改写透传请求。
6. Compact 专属映射只准入对应 Compact 请求，不授权普通 Responses 请求；普通映射和 Compact 映射均按转发一致的请求模式检查。
7. 分组白名单继续控制整个请求是否允许进入；账号模型限制控制该请求可使用哪些账号。二者不相互替代。
8. 客户端取消、已输出真实内容/工具活动、不可迁移的上游状态等重放安全边界不变。

## 实现入口

- `backend/internal/service/account.go`：通用模型准入，非空规则不命中不再宽松放行。
- `backend/internal/service/openai_model_retirement.go`：OpenAI 新旧选号器共享模型规则和拒绝原因。
- `backend/internal/service/gateway_scheduling.go`：复合账号归属按公开模型名检查，避免把映射目标误当源权限。
- `backend/internal/service/openai_gateway_scheduling.go`：旧版粘性、候选过滤与新鲜/数据库复查传递正确的 Compact 请求模式，保留 Compact 能力拒绝诊断。
- `backend/internal/service/gateway_model_availability.go` 与模型目录的既有调用点共用上述规则；不把未授权模型误判为存在可用账号。
- 账号编辑/创建页现有中英文说明更新为“未命中跳过账号”；不新增开关或改变保存格式。

## 回归覆盖

- 跨渠道白名单、精确映射、通配符命中与未命中；映射目标不泄露为公开权限。
- OpenAI 两套调度器、批量/非批量、旧粘性、高优先级图片账号混池；排除最后一个合格账号后不能回退图片账号。
- 调度缓存仍含旧映射时，数据库新规则使账号退出候选并选择备用账号。
- Compact 映射只在 Compact 请求生效；原有 Compact 能力拒绝仍返回对应诊断。
- HTTP 完整 handler：同组高优先级图片账号零次接收对话请求；其他五个合格账号遇到模型拒绝仍逐个内部尝试，普通换号上限为三也不截断明确模型拒绝恢复。
- Claude/Gemini 原生、兼容 handler 的真实上游拒绝恢复、全部失败、已输出后的不重放边界继续测试；测试夹具改为显式匹配的账号，不依靠已移除的宽松准入。
- 模型目录、发现缓存复用、图片尺寸诊断、批量图片初选与普通选号保持一致。

## 验证证据和边界

验证日志及修改前源码快照位于 `/tmp/sub2api-model-admission-20261208/`。新增准入/混池用例在修改前失败，在修复后通过；这是本地模拟测试，不是真实生产请求重放。

未调用真实付费模型，未修改生产服务、账号、分组或上游策略，未构建发布二进制、push 或部署。

## 实际验证结果

测试数量含 Go 子用例；不把 package 结果重复计入。

- 新增准入、Compact、数据库复查、混池/粘性测试全部通过；改动前的白名单/映射漏拦截和混池旧粘性用例先失败，修改后通过。
- `go test -race -tags=unit` 对新增用例、全渠道模型准入/拒绝换号及透传混池筛选的专项通过。
- 完整 `handler`：2,738 通过、1 项按环境跳过；包含同组图片账号零对话尝试、五个合格账号逐个模型拒绝恢复。
- 完整 `server/middleware`：491 通过。
- 广泛 `service`：24,662 通过、37 项跳过；另外预先排除了 34 个已由修改前源码复现的既有失败测试。剩余一个顶层失败为 `TestCanonicalOpenAIAccountSchedulingModelMatchesForwardSemantics` 的 Grok 默认映射共享状态断言（含父/子两个失败事件），也已在修改前源码的完整对照运行中复现。故 **不声明整个 service 或全仓 CI 全绿**；本次模型准入、选号及安全换号回归无新增失败。
- `go vet -tags=unit ./internal/service ./internal/handler` 通过。
- `go test -tags=integration -run '^$' ./internal/service ./internal/handler ./internal/server/middleware` 编译通过；此项仅为 integration 标签编译，不是实际集成测试执行。
- 前端 `pnpm typecheck` 与改动中英文 locale 文件 ESLint 通过；`git diff --check` 通过。

修改前对照使用 Go `-overlay` 指向本轮编辑前保存的源码/测试，而非重置工作树。日志包括 `regression-latest.jsonl`、`baseline-comparison.jsonl`、`baseline-full.jsonl`、`race-latest.log`；保留原有未提交改动。
