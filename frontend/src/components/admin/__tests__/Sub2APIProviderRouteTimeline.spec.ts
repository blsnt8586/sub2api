import { ref } from 'vue'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import type {
  ProviderHealthStatus,
  Sub2APIProviderHealthBucket,
  Sub2APIProviderProbeTargetHealth,
} from '@/api/admin/sub2apiProviders'
import Sub2APIProviderRouteTimeline from '../Sub2APIProviderRouteTimeline.vue'

vi.mock('vue-i18n', async () => {
  const actual = await vi.importActual<typeof import('vue-i18n')>('vue-i18n')
  return {
    ...actual,
    useI18n: () => ({
      t: (key: string, params?: Record<string, unknown>) => params?.count == null ? key : `${key}:${params.count}`,
      locale: ref('zh-CN'),
    }),
  }
})

const probeStart = new Date('2026-08-17T10:00:00Z')
const makeBucket = (
  index: number,
  status: ProviderHealthStatus = 'healthy',
  latency = 842,
  sampleCount = 1,
): Sub2APIProviderHealthBucket => ({
  started_at: new Date(probeStart.getTime() + index * 5 * 60 * 1000).toISOString(),
  ended_at: new Date(probeStart.getTime() + index * 5 * 60 * 1000 + latency).toISOString(),
  status,
  sample_count: sampleCount,
  healthy_samples: status === 'healthy' && sampleCount > 0 ? 1 : 0,
  degraded_samples: status === 'degraded' && sampleCount > 0 ? 1 : 0,
  unhealthy_samples: status === 'unhealthy' && sampleCount > 0 ? 1 : 0,
  max_health_latency_ms: sampleCount > 0 ? latency : null,
})

const makeRoute = (
  buckets: Sub2APIProviderHealthBucket[],
  status: Sub2APIProviderProbeTargetHealth['status'] = 'healthy',
): Sub2APIProviderProbeTargetHealth => ({
  id: 77,
  provider_id: 7,
  account_id: 5,
  account_name: 'OpenAI account',
  platform: 'openai',
  enabled: status !== 'disabled',
  interval_seconds: 300,
  test_model: 'gpt-5',
  allow_media_probe: false,
  timeout_seconds: 30,
  degraded_latency_ms: 5000,
  failure_threshold: 3,
  recovery_threshold: 2,
  status,
  consecutive_failures: 0,
  traffic_request_count: 0,
  buckets,
})

describe('Sub2APIProviderRouteTimeline', () => {
  const wrappers: ReturnType<typeof mount>[] = []
  beforeEach(() => { vi.useFakeTimers(); vi.setSystemTime(new Date('2026-08-17T10:05:30Z')) })
  afterEach(() => { wrappers.splice(0).forEach(wrapper => wrapper.unmount()); vi.useRealTimers() })
  const render = (buckets: Sub2APIProviderHealthBucket[] = [], minutes = 1, compact = false) => {
    const route = makeRoute(buckets)
    route.monitoring_source = 'user_requests'
    route.hybrid_health = { policy: { timeline_bucket_minutes: minutes } } as Sub2APIProviderProbeTargetHealth['hybrid_health']
    const wrapper = mount(Sub2APIProviderRouteTimeline, { props: { route, compact } })
    wrappers.push(wrapper)
    return wrapper
  }

  it('fills the last hour with time slots even without traffic', () => {
    const wrapper = render()
    const tiles = wrapper.findAll('[data-test="route-timeline-bucket"]')
    expect(tiles).toHaveLength(60)
    expect(tiles[59].attributes('data-start')).toBe('2026-08-17T10:05:00.000Z')
    expect(tiles[59].classes()).toContain('bg-gray-200')
    expect(tiles[59].attributes('title')).toContain('timelineIdle')
  })

  it('combines requests in the same minute and gives errors precedence', () => {
    const a = makeBucket(1, 'healthy', 730)
    const b = makeBucket(1, 'unhealthy', 900)
    const wrapper = render([a, b])
    const tile = wrapper.findAll('[data-test="route-timeline-bucket"]')[59]
    expect(tile.attributes('data-samples')).toBe('2')
    expect(tile.classes()).toContain('bg-red-500')
    expect(tile.attributes('title')).toContain('timelineCounts')
    expect(tile.attributes('title')).toContain('900 ms')
  })

  it('moves old results left and adds an empty current minute without a new response', async () => {
    const wrapper = render([makeBucket(1, 'healthy')])
    await vi.advanceTimersByTimeAsync(30_000)
    const tiles = wrapper.findAll('[data-test="route-timeline-bucket"]')
    expect(tiles[58].classes()).toContain('bg-green-500')
    expect(tiles[59].attributes('data-start')).toBe('2026-08-17T10:06:00.000Z')
    expect(tiles[59].attributes('data-samples')).toBe('0')
  })

  it('expires yesterday and out-of-window results instead of pinning them on the right', () => {
    const old = makeBucket(0, 'unhealthy')
    old.started_at = '2026-08-16T10:00:00Z'
    const wrapper = render([old])
    expect(wrapper.findAll('.bg-red-500')).toHaveLength(0)
  })

  it('uses twelve five-minute buckets with fixed clock boundaries', () => {
    const wrapper = render([makeBucket(0), makeBucket(1, 'degraded')], 5)
    const tiles = wrapper.findAll('[data-test="route-timeline-bucket"]')
    expect(tiles).toHaveLength(12)
    expect(tiles[10].attributes('data-samples')).toBe('1')
    expect(tiles[11].classes()).toContain('bg-amber-400')
    expect(tiles[11].attributes('data-start')).toBe('2026-08-17T10:05:00.000Z')
  })

  it('supports keyboard navigation and keeps compact cards free of extra text', async () => {
    const wrapper = render([makeBucket(1)])
    await wrapper.get('[role="img"]').trigger('keydown', { key: 'ArrowLeft' })
    expect(wrapper.get('[data-test="route-timeline-detail"]').text()).toContain('timelineIdle')
    const compact = render([], 1, true)
    expect(compact.find('[data-test="route-timeline-detail"]').exists()).toBe(false)
    expect(compact.findAll('[data-test="route-timeline-bucket"]')).toHaveLength(60)
  })

  it('advances recovery probe history by the same clock', async () => {
    const wrapper = render([makeBucket(1, 'unhealthy')])
    const route = { ...wrapper.props('route'), monitoring_source: 'recovery_probes' } as Sub2APIProviderProbeTargetHealth
    await wrapper.setProps({ route })
    await vi.advanceTimersByTimeAsync(60_000)
    expect(wrapper.findAll('[data-test="route-timeline-bucket"]')[58].classes()).toContain('bg-red-500')
  })
})
