// From frontend, pipe stdout to psql on the LOCAL dev DB (see docs/token-farm-storage.md).
// Only reads table metadata. All inserts specify id (never advance the real sequence).
import assert from 'node:assert/strict'
import { createRequire } from 'node:module'
import { realpathSync } from 'node:fs'
import { mkdtemp, rm } from 'node:fs/promises'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { fileURLToPath, pathToFileURL } from 'node:url'

const root = fileURLToPath(new URL('../src/games/token-farm/', import.meta.url))
const vite = createRequire(realpathSync(createRequire(import.meta.url).resolve('vite/package.json')))
const tmp = await mkdtemp(join(tmpdir(), 'farm-size-'))
let game
try {
  const outfile = join(tmp, 'fixtures.mjs')
  await vite('esbuild').build({ stdin: { contents: "export * from './engine';export {hireHelper} from './farmHelper'", resolveDir: root }, outfile, bundle: true, platform: 'node', format: 'esm' })
  game = await import(pathToFileURL(outfile))
} finally { await rm(tmp, { recursive: true, force: true }) }

function fixture(count, helper, seed) {
  const now = Date.UTC(2026, 10, 16, 6) + seed * 395123
  let entropy = seed + 1
  const random = n => ((entropy = (Math.imul(entropy, 1664525) + 1013904223) >>> 0) % n)
  const f = game.createFarm(now - 3 * 86400000)
  if (count > 6) {
    f.coins = 20000; f.xp = 200000; f.dog = true
    f.unlocked = count; f.landSlots = Array.from({ length: count }, (_, i) => i)
    for (const c of game.CROPS) { f.seeds[c.id] = 500; f.inventory[c.id] = random(500); f.collection[c.id] = random(10000) }
    const crops = game.unlockedCrops(f)
    for (let i = 0; i < count; i++) {
      if (count === 48 && i % 4 === 0) continue
      f.plots[i].landLevel = random(3) + 1
      const at = now - (helper ? 86400000 : 0) - random(8 * 3600000)
      assert.equal(game.plant(f, i, crops[random(crops.length)].id, at), null)
    }
  }
  game.settle(f, now)
  if (helper) { assert.equal(game.hireHelper(f, 'harvest', 'carrot', now), null); assert.equal(f.helper.steps.length, count) }
  const raw = JSON.stringify(f)
  assert.ok(game.restoreFarm(raw, now)); return raw
}
console.log(`\\set ON_ERROR_STOP on
BEGIN;
CREATE TEMP TABLE fixtures (raw text) ON COMMIT DROP;
CREATE TEMP TABLE farm_size (LIKE public.token_park_progress INCLUDING ALL) ON COMMIT DROP;
SHOW server_version; SHOW block_size; SHOW default_toast_compression;`)
for (const [name, count, helper] of [['new', 6, false], ['mixed48', 48, false], ['full400', 400, false], ['harvest400', 400, true]]) {
  console.log('TRUNCATE pg_temp.fixtures, pg_temp.farm_size;\nCOPY pg_temp.fixtures(raw) FROM STDIN;')
  for (let variant = 0; variant < 8; variant++) console.log(fixture(count, helper, variant).replaceAll('\\', '\\\\'))
  console.log(`\\.
INSERT INTO pg_temp.farm_size(id, user_id, game_id, campaign_version, state)
SELECT i,i,'farm','v1',jsonb_set(raw::jsonb,'{id}',to_jsonb(gen_random_uuid()::text))
FROM (SELECT row_number() OVER () AS i, raw FROM pg_temp.fixtures CROSS JOIN generate_series(1,32)) rows;
SELECT '${name}' AS scenario, count(*) AS players, (SELECT round(avg(octet_length(raw))) FROM pg_temp.fixtures) AS payload_bytes,
round(avg(pg_column_size(state))) AS state_bytes, pg_total_relation_size('pg_temp.farm_size') / count(*) AS disk_bytes_per_player FROM pg_temp.farm_size;`)
}
console.log('ROLLBACK;')
