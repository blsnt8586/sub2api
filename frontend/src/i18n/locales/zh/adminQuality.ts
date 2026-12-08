export default {
  title: '体验评分', window: '近 24 小时', loading: '加载中', insufficient: '样本不足', stabilityOnly: '仅稳定性',
  unavailable: '评分暂不可用', stale: '刷新失败，仍显示上次结果', success: '观测成功率', stability: '稳定性',
  firstP95: '流式首字 P95', cache: '缓存命中（单列）', accounts: '账号明细', method: '评分口径',
  sampleCount: '{count} 个样本', failedCount: '{count} 次失败 / {total} 个样本',
  auth: '鉴权失败 {count} 次', transport: '网络或流式异常 {count} 次',
  minimum: '稳定性和流式首字各需至少 {count} 个样本，才显示综合分。',
  methodDetail: '综合分由 75% 稳定性和 25% 首字速度组成。观测失败率从 0% 到 20% 时，稳定性从 100 降到 0；首字 P95 从 5 秒到 30 秒时，速度从 100 降到 0。上游按请求汇总，包含其各账号的模型组合。缓存仅展示已采集的原始样本，不参与评分。',
}
