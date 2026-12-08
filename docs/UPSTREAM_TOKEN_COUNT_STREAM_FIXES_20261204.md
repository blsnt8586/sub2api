# 计数换号与 Claude 远端断流修复

日期：2026-12-04，北京时间。本次修改和验证均在本地完成，没有修改 45 服务器配置、部署、重启、push 或调用真实付费模型。保留工作区原有未提交修改，没有增加数据库迁移。

## 问题与依据

只读审查保留的数据窗口截至 `2026-12-04 01:29:02.702772+08`，前 24 小时有 112 条错误历史，其中 24 条为 `/v1/messages/count_tokens` 的上游忙碌 503。旧代码只选择一次账号，转发器直接写出错误，无法进入生成请求已有的内部换号循环。OpenAI 兼容计数和原生 `/v1/responses/input_tokens` 也存在相同遗漏。

Claude 错误 #38584 的上游流内事件为：

```json
{"error":{"message":"upstream stream disconnected: unexpected EOF","type":"stream_read_error"},"type":"error"}
```

旧分类会把它归为 403；输出后虽然保留部分结果，没有触发托管用户避让。修复前的临时复现使用启用健康策略的合成托管账号，证明该错误格式即使在托管场景也会漏掉健康记录。生产该条记录自身的账号当时没有托管，因此没有将其说成生产健康缓存故障。

数据和只读审查报告保留在 `/tmp/sub2api-server45-audit-20261204/`。本轮只使用错误结构和合成内容模拟，没有重放真实收费会话。

## 计数请求行为

- Claude 原生、Claude API Key 透传、OpenAI 兼容计数和 OpenAI 原生计数共用 `handler/token_count_failover.go`。401、402、403、408、429、5xx、可恢复网络/读取失败及明确模型不可用，在尚未写客户端响应时进入已有 `FailoverState`。
- 当前请求的失败账号集合只增加。托管候选沿用 Provider 有限集合遍历，不因默认切换次数漏掉后面的合格账号，也不清空集合反复等待；非托管账号保留现有切换预算。客户端取消即结束，包括健康观察过程中发生取消的边界。
- 中间错误不写客户端；无剩余合格账号或预算耗尽后只写一次最终错误。没有放开平台、分组、归属、鉴权、模型路由或资源限制。
- 每次尝试从原始请求重新做账号模型映射、OAuth 规范化和签名处理，防止前一个账号的改写污染后一个账号。失败的 Claude 会话注册及时释放，不使用同账号重试耗尽后的全局惩罚。
- 保留请求参数错误、真正超上下文、明确端点不支持以及原有本地估算回退。预处理失败即使未写响应也会有最终错误，避免空 HTTP 200。
- 计数仍不占用生成并发、不生成用量结算记录。计数失败复用 Provider 健康观察；成功计数不作为生成试运行成功证据。两个计数选号器均应用用户避让，避免新会话又回到同一个故障账号。
- 错误事件保留失败账号、请求 ID、实际端点和透传标记；端点去掉 query/fragment，不记录 URL 凭据。OpenAI 计数响应读取改用已有的有界读取工具。

本轮没有将文本生成的 60 秒首输出硬期限扩大到计数接口；计数仍使用已有 HTTP 请求超时。生成的 30 秒软避让和 60 秒硬熔断配置保持在原有托管框架中。

## Claude 流内故障行为

明确的 `stream_read_error`、`stream_timeout`、`stream_incomplete`、`upstream_disconnected`、`upstream_http2_stream_error`、`upstream_stream_read_error`、`upstream_stream_truncated` 与 `api_error` 归为传输/上游故障 502。过载按输出边界保留 529/503，不再误记为权限 403。

托管请求无有效输出且无可信用量时可内部换号；已有输出、工具工作或可信用量时不重跑当前生成，保留部分结果和用量，并让后续用户请求避开该账号。仍沿用先隔离用户/账号、多个不同用户达到策略阈值后才隔离整个账号的规则。

分类依据明确的错误类型与结构，不根据任意错误文案匹配“unexpected EOF”等字样。请求、模型或 Provider 范围的失败不累计为账号全局故障。

## 验证

所有列出的命令均等待真实退出码。计数包含父测试与子用例，不能解读为生产请求数。

| 验证 | 结果 | 临时日志 |
| --- | --- | --- |
| 最终 Provider / failover / 计数 / 流错误定向单元回归，service、handler、repository | 2,989 项通过，18 项按环境条件跳过，退出 0 | `/tmp/sub2api-upstream-optimize-regression-final.jsonl` |
| 最终关键路径 `-race`，包含计数完整入口、远端错误和两阶段首输出轮换 | 139 项通过，无跳过、无数据竞争，退出 0 | `/tmp/sub2api-upstream-optimize-race-final.jsonl` |
| URL 诊断脱敏补充 `-race` | 1 项通过；用户名/密码、query、fragment 均移除，原出站请求保持不变，退出 0 | `/tmp/sub2api-upstream-optimize-url-diagnostics-race.jsonl` |
| 原始审查的 Claude `stream_read_error` 复现 | 修复前输出前/后两分支失败，修复后两分支通过 | `/tmp/sub2api-upstream-optimize-original-repro.jsonl` |
| 新计数完整入口使用修改前源码对照 | 四条路径均在首个失败账号结束，不能到达备用账号；修复后均可到达第五个账号 | `/tmp/sub2api-upstream-optimize-count-before.jsonl`、上述最终回归 |
| integration 标签的修改相关 SSE / 计数回归 | 9 项通过，退出 0 | `/tmp/sub2api-upstream-optimize-integration-final-focus.jsonl` |
| 完整 `go test -tags=unit ./...` 与 `go test -tags=integration ./...` | 均已执行；未过滤全量退出 1，见下方既有失败说明 | `/tmp/sub2api-upstream-optimize-unit-all.jsonl`、`/tmp/sub2api-upstream-optimize-integration-all.jsonl` |
| `go vet -tags=unit`，service、handler、repository | 退出 0 | `/tmp/sub2api-upstream-optimize-vet-final.log` |
| `go build ./cmd/server` | 退出 0，仅 `/tmp` 编译验收产物，未替换发布二进制 | `/tmp/sub2api-upstream-optimize-build-final.log` |
| integration 全仓编译 `-run '^$'` | 退出 0；与上面的实际集成执行分开记录 | `/tmp/sub2api-upstream-optimize-integration-compile.log` |
| `git diff --check`、相关 Go 文件格式 | 通过 | 本地检查 |

全量检查发现的非本次断流状态断言问题，已用修改前源码 overlay 对照，共涉及 42 个父测试：设置 API 合约、图片路由、Cline/CommandCode/OpenCode 适配、模型规则、UA、Kimi 显式策略等。Grok canonical 模型用例单独跑可能成功，先运行已有设置测试会因进程全局模型映射状态而失败；修改前同样复现，没有将其误判为本次换号回归。

断流相关旧用例原先固定断言过载为 403，本轮更新为正确的 503，并修正分类器保留调用方已计算的输出边界状态。更新后的相关用例已包含在最终普通、race 及 integration 定向检查。没有以排除既有失败后的结果冒充未过滤全仓通过。

对照证据：`/tmp/sub2api-upstream-optimize-baseline-service.jsonl`、`/tmp/sub2api-upstream-optimize-baseline-routes.jsonl`、`/tmp/sub2api-upstream-optimize-baseline-global-state.jsonl`。本机 PATH 未提供 `golangci-lint`，没有报告该检查通过。没有修改前端，本轮没有运行前端构建或测试。

## 生产侧仍需独立处理的条件

只读审查时，实际有文本流量但未托管的账号包括 542、544、507、511、540；Gemini 分组 35 只有账号 511。这些配置/资源条件不会因本地代码修改自动改变：未托管账号不自动获得 Provider 两级健康隔离和首输出硬期限，单候选分组没有备用账号可换。

审查时 45 运行的是 2026-12-02 的二进制，尚不包含 `first_output_timeout_ms`。本轮没有部署，不能把本地测试通过描述成生产已生效。已输出后的中断、客户端取消、真实上下文错误、所有合格候选耗尽也不能承诺自动恢复成功。
