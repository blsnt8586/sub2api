export default {
  title: 'Quality score', window: 'Last 24 hours', loading: 'Loading', insufficient: 'Insufficient data', stabilityOnly: 'Stability only',
  unavailable: 'Score unavailable', stale: 'Refresh failed. Showing the previous result.', success: 'Observed success', stability: 'Stability',
  firstP95: 'Streaming TTFT P95', cache: 'Cache hits (separate)', accounts: 'Accounts', method: 'Scoring method',
  sampleCount: '{count} samples', failedCount: '{count} failed / {total} samples',
  auth: '{count} authentication failures', transport: '{count} network or stream failures',
  minimum: 'The combined score requires at least {count} samples each for stability and streaming TTFT.',
  methodDetail: 'The combined score is 75% stability and 25% time to first token. Stability falls from 100 to 0 as observed failures increase from 0% to 20%. Speed falls from 100 to 0 as TTFT P95 rises from 5 to 30 seconds. Provider figures pool requests across accounts and their model mix. Raw cache samples are displayed separately.',
}
