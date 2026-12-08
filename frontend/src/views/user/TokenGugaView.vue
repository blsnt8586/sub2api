<template>
  <AppLayout immersive>
    <div ref="page" class="guga-page" @keydown="keydown" @keyup="keyup" @focusout="keys.clear()">
      <header class="guga-header">
        <RouterLink to="/arcade" class="guga-back" :aria-label="t('guga.back')"><Icon name="arrowLeft" size="sm" /><span>{{ t('guga.back') }}</span></RouterLink>
        <div class="guga-brand"><span class="guga-brand-symbol">G<span>G</span></span><div><h1>{{ t('guga.title') }}</h1><small>GUGA ASSAULT / TOKEN PARK</small></div></div>
        <div class="guga-header-actions"><button :aria-label="t('guga.credits')" @click="openDialog('credits')"><Icon name="informationCircle" size="sm" /></button><button v-if="canFullscreen" :aria-label="t('guga.fullscreen')" :title="t('guga.fullscreen')" @click="fullscreen"><Icon name="arrowsUpDown" size="sm" /></button></div>
      </header>

      <section ref="arena" class="guga-arena" :class="{ 'is-menu': snap.mode !== 'playing', 'has-error': !!sceneError }" :aria-label="t('guga.title')">
        <canvas :key="canvasVersion" ref="canvas" class="guga-world" tabindex="0" :aria-label="t('guga.drag')" @pointerdown="pointerDown" @pointermove="pointerMove" @pointerup="pointerEnd" @pointercancel="pointerEnd" @lostpointercapture="pointerEnd" @contextmenu.prevent></canvas>
        <div class="guga-vignette"></div>
        <div v-if="ready && !sceneError && playable" class="guga-hud" :class="{ 'hud-dim': snap.mode !== 'playing' }">
          <div class="guga-hud-top">
            <div class="guga-stage-card"><div class="guga-stage-meta"><b>GG / OPS</b><small>{{ Math.round(snap.progress * 100) }}%</small></div><span>{{ t(`guga.chapter${chapter}`) }}</span><strong>{{ String(snap.stage).padStart(2, '0') }}<small>/ 50</small></strong><progress :value="snap.progress" max="1" :aria-label="t('guga.progress')"></progress></div>
            <div class="guga-hud-tools">
              <div class="guga-life-card" :class="{ critical: snap.hp === 1 }"><div class="guga-hearts" role="img" :aria-label="t('guga.hearts', { n: snap.hp })"><span v-for="i in 4" :key="i" :class="{ lost: i > snap.hp }"><Icon name="heart" size="sm" /></span><i v-if="snap.shield" class="guga-shield-light" :title="t('guga.shield')"><Icon name="shield" size="sm" /></i></div><strong>{{ snap.score.toLocaleString() }}<small> PTS</small></strong></div>
              <button class="guga-icon-button" :aria-label="t(snap.muted ? 'guga.soundOn' : 'guga.soundOff')" :aria-pressed="!snap.muted" @click="toggleSound"><Icon :name="snap.muted ? 'speakerOff' : 'speaker'" size="sm" /></button>
              <button class="guga-icon-button" :aria-label="t('guga.pause')" :disabled="snap.mode !== 'playing'" @click="pause"><Icon name="pause" size="sm" /></button>
            </div>
          </div>
          <div v-if="snap.bossHealth !== null && snap.mode === 'playing'" class="guga-boss"><span>{{ t('guga.boss') }}</span><progress :value="snap.bossHealth" max="1"></progress></div>
          <div v-if="snap.bossWarning && snap.mode === 'playing'" class="guga-boss-warning" role="status"><span class="guga-lane-map" aria-hidden="true"><i v-for="i in 3" :key="i" :class="{ hot: snap.bossLanes.includes(i-1) }">{{ snap.bossLanes.includes(i-1) ? '×' : '·' }}</i></span>{{ t('guga.bossWarning') }}</div>
          <div class="guga-combo" :class="{ active: snap.combo > 1 }"><strong>{{ snap.combo }}</strong><span>COMBO</span></div>
          <div v-if="snap.mode === 'playing'" class="guga-loadout"><img :src="weaponArt" alt="" width="64" height="64" /><div><span>{{ t('guga.arsenal') }}</span><strong>{{ weaponName }}</strong><small>{{ t('guga.damage') }} {{ snap.damage }} · {{ t('guga.rate') }} {{ snap.rate }}/s</small></div></div>
          <div v-if="snap.mode === 'playing'" class="guga-gates" aria-hidden="true"><div v-for="label in labels.filter(l => l.visible)" :key="label.id" class="guga-gate-label" :class="{ positive: label.positive }" :style="{ left: `${label.x}px`, top: `${label.y}px` }"><strong>{{ label.text }}</strong><progress :value="label.charge" max="1"></progress><small>{{ label.detail ? t('guga.gateHits', { n: label.detail }) : t('guga.gateReady') }}</small></div></div>
          <div v-if="snap.mode === 'playing'" class="guga-hud-bottom">
            <div class="guga-squad"><img src="/games/token-guga/field/captain.webp" alt="" width="64" height="58" /><span>{{ t('guga.squad') }}</span><div><i v-for="i in 5" :key="i" :class="{ active: i <= snap.crew }"></i><strong>{{ snap.crew }}<small>/5</small></strong></div></div>
            <button class="guga-bomb" :disabled="snap.bombs < 1" :aria-label="`${t('guga.bomb')} ×${snap.bombs}`" @click="bomb"><img src="/games/token-guga/items/bomb.webp" alt="" width="56" height="56" /><span><strong>{{ t('guga.bomb') }} <b>×{{ snap.bombs }}</b></strong><small>SPACE</small></span></button>
          </div>
          <div v-if="snap.mode === 'playing'" class="guga-touch-controls"><button :aria-label="t('guga.left')" @pointerdown.prevent="hold(-1, $event)" @pointerup="releaseHold" @pointercancel="releaseHold" @lostpointercapture="releaseHold"><Icon name="chevronLeft" size="lg" /></button><button :aria-label="t('guga.right')" @pointerdown.prevent="hold(1, $event)" @pointerup="releaseHold" @pointercancel="releaseHold" @lostpointercapture="releaseHold"><Icon name="chevronRight" size="lg" /></button></div>
        </div>

        <div v-if="notice && snap.mode === 'playing'" class="guga-notice" role="status">{{ notice }}</div>
        <div v-if="!ready" class="guga-loading"><span></span><strong>{{ t('guga.loading') }}</strong><small>{{ t('guga.loadingHint') }}</small></div>
        <div v-else-if="sceneError" class="guga-blocking"><img src="/games/token-guga/cover.webp" alt="" /><div><Icon name="cube" size="xl" /><h2>{{ t('guga.rendererError') }}</h2><p>{{ t('guga.rendererHint') }}</p><button class="guga-primary" @click="retryScene">{{ t('guga.retryRenderer') }}</button><RouterLink to="/arcade">{{ t('guga.back') }}</RouterLink></div></div>
        <div v-else-if="!playable" class="guga-blocking"><div><Icon name="cloud" size="xl" /><h2>{{ t(`guga.${saveStatus}`) }}</h2><p>{{ t(saveStatus === 'unsupported' ? 'guga.unsupportedHint' : 'guga.conflictHint') }}</p><button class="guga-primary" @click="reloadCloud">{{ t('guga.reload') }}</button><RouterLink to="/arcade">{{ t('guga.back') }}</RouterLink></div></div>
        <div v-else-if="snap.mode !== 'playing'" class="guga-menu" :class="{ 'fresh-menu': fresh }">
          <div v-if="fresh" class="guga-key-art"><img src="/games/token-guga/cover.webp" alt="" width="1024" height="1024" /></div>
          <div class="guga-menu-shade"></div>
          <div class="guga-menu-content">
            <span class="guga-eyebrow"><i></i>{{ fresh ? 'THE BRIDGE IS CALLING' : snap.mode === 'won' ? 'EXPEDITION COMPLETE' : snap.mode === 'lost' ? 'RALLY. RELOAD. RETURN.' : 'YOUR SQUAD IS WAITING' }}</span>
            <template v-if="fresh"><h2>{{ t('guga.headline') }}<br /><em>{{ t('guga.headlineAccent') }}</em></h2><p>{{ t('guga.intro') }}</p><div class="guga-feature-tags"><span>3D {{ t('guga.subtitle') }}</span><span>{{ t('guga.campaign') }}</span></div></template>
            <template v-else><h2 class="guga-return-title">{{ t(snap.mode === 'won' ? 'guga.won' : snap.mode === 'lost' ? 'guga.lost' : 'guga.paused') }}</h2><p>{{ t(snap.mode === 'won' ? 'guga.wonHint' : snap.mode === 'lost' ? 'guga.lostHint' : 'guga.pausedHint') }}</p><div class="guga-result"><div><span>{{ t('guga.score') }}</span><strong>{{ snap.score.toLocaleString() }}</strong></div><div><span>{{ t('guga.best') }}</span><strong>{{ snap.best.toLocaleString() }}</strong></div></div></template>
            <div class="guga-menu-actions"><button class="guga-primary" data-testid="guga-start" @click="snap.mode === 'won' ? confirmRestart() : start()">{{ t(snap.mode === 'won' ? 'guga.again' : snap.mode === 'lost' ? 'guga.retry' : fresh ? 'guga.play' : 'guga.continue', { n: snap.stage }) }}<Icon name="arrowRight" size="sm" /></button><button class="guga-help-button" :aria-label="t('guga.help')" @click="openManual('loadoutTab')"><Icon name="questionCircle" size="lg" /></button><button class="guga-atlas-link" @click="openManual('contacts')">{{ t('guga.contacts') }} <span aria-hidden="true">↗</span></button></div>
            <button v-if="!fresh && snap.mode !== 'won'" class="guga-restart" @click="openDialog('restart')">{{ t('guga.restart') }}</button>
            <div class="guga-menu-controls"><span><kbd>A</kbd><kbd>D</kbd> {{ t('guga.move') }}</span><span><kbd>SPACE</kbd> {{ t('guga.bomb') }}</span><span class="guga-drag-hint">{{ t('guga.drag') }}</span></div>
            <div class="guga-route"><div v-for="i in 5" :key="i" :class="{ current: chapter === i - 1, complete: chapter > i - 1 || snap.completed }"><i>{{ chapter > i - 1 || snap.completed ? '✓' : String(i).padStart(2, '0') }}</i><small>{{ t(`guga.chapter${i - 1}`) }}</small></div></div>
          </div>
          <div v-if="fresh" class="guga-art-caption"><span>GUGA SQUAD</span><strong>SMALL SQUAD.<br />GREAT ADVENTURE.</strong><small>{{ t('guga.subtitle') }}</small></div>
        </div>
      </section>

      <footer class="guga-footer"><div><i></i><span>{{ t('guga.autoFire') }}</span><b>·</b><span>{{ t('guga.objective') }}</span></div><button class="guga-save-status" :class="saveStatus" :disabled="!['offline', 'conflict'].includes(saveStatus)" @click="reloadCloud"><span></span>{{ t(`guga.${saveStatus === 'loading' ? 'pending' : saveStatus}`) }}</button></footer>
      <p v-if="saveStatus === 'offline'" class="guga-offline-note" role="status">{{ t('guga.offlineHint') }}</p>

      <div v-if="dialog" class="guga-dialog-backdrop" @click.self="closeDialog" @keydown.esc.stop="closeDialog">
        <section ref="dialogPanel" class="guga-dialog" role="dialog" aria-modal="true" aria-labelledby="guga-dialog-title" tabindex="-1">
          <button class="guga-dialog-close guga-icon-button" :aria-label="t('guga.close')" @click="closeDialog"><Icon name="x" size="sm" /></button>
          <span class="guga-eyebrow">GUGA FIELD MANUAL</span>
          <h2 id="guga-dialog-title">{{ t(dialog === 'help' && manualTab === 'contacts' ? 'guga.contacts' : dialog === 'restart' ? 'guga.restartTitle' : dialog === 'credits' ? 'guga.creditsTitle' : 'guga.helpTitle') }}</h2>
          <template v-if="dialog === 'help'">
            <div class="guga-manual-switch"><button v-for="tab in manualTabs" :key="tab" :aria-pressed="manualTab === tab" @click="manualTab = tab">{{ t(`guga.${tab}`) }}</button></div>
            <div v-if="manualTab === 'contacts'" class="guga-dossier" :data-species="species">
              <div class="guga-specimen"><span>GG · FIELD ATLAS</span><img :src="`/games/token-guga/field/${species}.webp`" alt="" width="420" height="360" /><small>FIG. 0{{ speciesList.indexOf(species) + 1 }} / 04</small></div>
              <div class="guga-species-copy"><small>{{ t('guga.contactType') }} / 0{{ speciesList.indexOf(species) + 1 }}</small><h3>{{ t(`guga.${species}`) }}</h3><p>{{ t(`guga.${species}Hint`) }}</p></div>
              <div class="guga-species-grid"><button v-for="k in speciesList" :key="k" :aria-pressed="species === k" @click="species=k"><img :src="`/games/token-guga/field/${k}.webp`" alt="" width="84" height="72" /><span>{{ t(`guga.${k}`) }}</span></button></div>
            </div>
            <template v-else><p>{{ t('guga.helpIntro') }}</p><div class="guga-equipment-grid"><div v-for="item in ['rifle', 'gatling', 'shield', 'bomb']" :key="item"><img :src="`/games/token-guga/items/${item}.webp`" alt="" width="180" height="180" /><strong>{{ t(item === 'shield' ? 'guga.shieldItem' : item === 'bomb' ? 'guga.bombItem' : `guga.${item}`) }}</strong></div></div><ol><li>{{ t('guga.helpGates') }}</li><li>{{ t('guga.helpLives') }}</li><li>{{ t('guga.helpBoss') }}</li></ol></template></template>
          <template v-else-if="dialog === 'credits'"><p>{{ t('guga.creditsText') }}</p><a href="/games/token-guga/upstream/ATTRIBUTION.md" target="_blank" rel="noopener">{{ t('guga.source') }} <Icon name="arrowRight" size="sm" /></a></template>
          <template v-else><p>{{ t('guga.restartHint') }}</p><div class="guga-dialog-actions"><button class="guga-primary" @click="confirmRestart">{{ t('guga.confirmRestart') }}</button><button class="guga-secondary" @click="closeDialog">{{ t('guga.cancel') }}</button></div></template>
        </section>
      </div>
    </div>
  </AppLayout>
</template>

<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, shallowRef, watch } from 'vue'
import { RouterLink, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import AppLayout from '@/components/layout/AppLayout.vue'
import Icon from '@/components/icons/Icon.vue'
import { useAuthStore } from '@/stores/auth'
import { useArcadeStore } from '@/stores/arcade'
import { getTokenParkProgress, saveTokenParkProgress } from '@/api/tokenPark'
import { GugaEngine } from '@/games/token-guga/engine'
import { GugaProgress, type SaveStatus } from '@/games/token-guga/progress'
import { GameAudio } from '@/games/token-guga/rules/audio'
import { WEAPON_STATS } from '@/games/token-guga/rules/weapons'
import type { GameEvent } from '@/games/token-guga/rules/types'
import type { GateLabel, GugaScene } from '@/games/token-guga/scene'
import '@/games/token-guga/guga.css'

const { t } = useI18n(), auth = useAuthStore(), records = useArcadeStore(), router = useRouter()
const page = ref<HTMLElement>(), arena = ref<HTMLElement>(), canvas = ref<HTMLCanvasElement>(), dialogPanel = ref<HTMLElement>()
const canFullscreen = ref(false)
const canvasVersion = ref(0)
const ready = ref(false), playable = ref(false), sceneError = ref(false), saveStatus = ref<SaveStatus>('loading')
const dialog = ref<'help' | 'credits' | 'restart' | null>(null), notice = ref(''), labels = shallowRef<GateLabel[]>([])
let engine = new GugaEngine(), scene: GugaScene | null = null, progress: GugaProgress | null = null
let audio: GameAudio | null = null, observer: ResizeObserver | null = null, frameId = 0, disposed = false, last = 0, renderClock = 0, hudClock = 0, saveClock = 0
let pointer: number | null = null, held = 0, revision = 0, noticeTimer: ReturnType<typeof setTimeout> | undefined
const keys = new Set<string>(), ownerId = auth.user?.id, runId = `guga:${ownerId}:${Date.now()}`
let dialogTrigger: HTMLElement | null = null
let padButtons = new Set<number>()
const snapshot = () => {
  const g = engine.state, p = g.player, boss = g.enemies.find(e => e.boss && e.alive && e.z - p.z < 42)
  return { mode: engine.mode, stage: engine.stage, hp: p.hp, shield: p.shield, score: g.score, best: Math.max(engine.bestScore, g.score), bombs: p.bombCharges, crew: p.crewCount, weapon: p.weapon, muted: engine.muted, combo: g.comboTimer > 0 ? g.combo : 0, damage: Math.round(p.damage * WEAPON_STATS[p.weapon].damage), rate: (p.shotsPerSecond * WEAPON_STATS[p.weapon].rate).toFixed(1), progress: Math.max(0, Math.min(1, (p.z - 2) / (g.levelEnd - 2))), bossHealth: boss ? boss.hp / boss.maxHp : null, bossWarning: (boss?.bossAttackCountdown ?? 0) > 0, bossLanes: boss?.bossAttackLanes ?? [], completed: engine.completed, total: engine.total }
}
const manualTabs = ['loadoutTab', 'contacts'] as const, manualTab = ref<typeof manualTabs[number]>('loadoutTab')
const speciesList = ['grunt','tank','sprinter','flyer'] as const, species = ref<typeof speciesList[number]>('grunt')
const snap = shallowRef(snapshot())
const fresh = computed(() => snap.value.mode === 'ready' && snap.value.total === 0)
const chapter = computed(() => Math.floor((snap.value.stage - 1) / 10))
const weaponName = computed(() => t(`guga.weapon${snap.value.weapon[0]!.toUpperCase()}${snap.value.weapon.slice(1)}`))
const weaponArt = computed(() => `/games/token-guga/${['rifle','gatling'].includes(snap.value.weapon) ? 'items' : 'field'}/${snap.value.weapon}.webp`)
function refresh() { snap.value = snapshot() }
function persist(immediate = false) {
  if (!playable.value || ownerId !== auth.user?.id) return
  progress?.stage(engine.serialize()); if (immediate) void progress?.flush()
}
function syncAudio() {
  if (!audio || audio.isMuted === engine.muted) return
  audio.toggleMuted()
}
function start() {
  if (!ready.value || !playable.value || sceneError.value || dialog.value || ownerId !== auth.user?.id) return
  audio ??= new GameAudio()
  try { audio.start(); syncAudio() } catch { /* Gameplay remains available without audio. */ }
  engine.start(); refresh(); persist(true); canvas.value?.focus({ preventScroll: true })
  last = performance.now(); schedule()
}
function pause() {
  engine.pause(); keys.clear(); held = 0; pointer = null; audio?.run(false); refresh(); persist(true)
  if (ownerId === auth.user?.id) records.record({ id: runId, game: 'guga', score: engine.state.score, won: engine.completed })
}
function bomb() {
  if (engine.mode !== 'playing') return
  if (!engine.state.player.bombCharges) { announce(t('guga.noBomb')); return }
  consume(engine.bomb()); refresh(); persist(true)
}
function toggleSound() {
  engine.muted = !engine.muted
  audio ??= new GameAudio(); try { audio.start(); syncAudio() } catch { /* Unsupported audio. */ }
  refresh(); persist()
}
function consume(events: GameEvent[]) {
  scene?.consume(events, engine)
  for (const e of events) {
    if (e.type === 'shot') audio?.shot(engine.state.player.weapon, engine.state.player.crewCount)
    else if (e.type === 'enemyHit' || e.type === 'obstacleHit') audio?.hit()
    else if (e.type === 'enemyDefeated') audio?.defeat(e.boss)
    else if (e.type === 'playerHit' || e.type === 'bossAttackHit') {
      audio?.hurt()
      if(e.type==='playerHit' && e.source==='escape' && (e.healthDamage ?? e.amount)>0) announce(t('guga.breach', { n:e.healthDamage ?? e.amount }))
    }
    else if (e.type === 'gate') { audio?.gate(e.negative); announce(e.label) }
    else if (e.type === 'pickup') { audio?.upgrade(); announce(t(`guga.pickup_${e.pickupType}`)) }
    else if (e.type === 'obstacleReward') announce(e.label)
    else if (e.type === 'shieldHit') announce(t('guga.shieldBreak'))
    else if (e.type === 'bombDetonated') audio?.bomb()
  }
}
function announce(message: string) { notice.value = message; if (noticeTimer) clearTimeout(noticeTimer); noticeTimer = setTimeout(() => { notice.value = '' }, 1800) }
function schedule() { if (!frameId && !disposed && !document.hidden) frameId = requestAnimationFrame(loop) }
function gamepadInput() {
  const pad = navigator.getGamepads?.().find(p => p?.connected)
  if (!pad) { padButtons.clear(); return 0 }
  const pressed = new Set(pad.buttons.flatMap((b, i) => b.pressed ? [i] : []))
  const tapped = (i: number) => pressed.has(i) && !padButtons.has(i)
  const toggle = tapped(9), primary = tapped(0), back = tapped(1)
  padButtons = pressed
  if (dialog.value) { if (back) closeDialog(); return 0 }
  if (toggle) engine.mode === 'playing' ? pause() : start()
  else if (primary) engine.mode === 'playing' ? bomb() : start()
  else if (back && engine.mode === 'playing') pause()
  const axis = pad.axes[0] ?? 0
  return Number(pressed.has(15)) - Number(pressed.has(14)) || (Math.abs(axis) > 0.18 ? axis : 0)
}
function loop(time: number) {
  frameId = 0; if (disposed || document.hidden || !scene || ownerId !== auth.user?.id) return
  const delta = Math.min(0.1, Math.max(0, (time - (last || time)) / 1000)); last = time
  const pad = gamepadInput()
  const direction = held || Number(keys.has('d') || keys.has('arrowright')) - Number(keys.has('a') || keys.has('arrowleft')) || pad
  if (engine.mode === 'playing' && direction) engine.axis = Math.max(-1, Math.min(1, engine.axis + direction * delta * 1.6))
  consume(engine.tick(delta)); audio?.run(engine.mode === 'playing')
  if (revision !== engine.revision) {
    revision = engine.revision; refresh(); persist(true)
    if (engine.mode === 'won' || engine.mode === 'lost') { records.record({ id: runId, game: 'guga', score: engine.state.score, won: engine.completed }); engine.mode === 'won' ? audio?.victory() : audio?.lose() }
  }
  renderClock += delta; hudClock += delta; saveClock += delta
  if (hudClock >= 0.08) { refresh(); hudClock = 0 }
  if (saveClock >= 2 && engine.mode === 'playing') { persist(); saveClock = 0 }
  const interval = scene.mobile || engine.mode !== 'playing' ? 1 / 30 : 1 / 60
  if (renderClock >= interval) { labels.value = scene.render(engine, time / 1000, renderClock); renderClock = 0 }
  schedule()
}
function inputTarget(target: EventTarget | null) { return target instanceof HTMLElement && !!target.closest('input,textarea,select,[contenteditable="true"]') }
function keydown(e: KeyboardEvent) {
  if (e.defaultPrevented || e.ctrlKey || e.metaKey || e.altKey || inputTarget(e.target)) return
  if (dialog.value) {
    if (e.key === 'Escape') { e.preventDefault(); closeDialog() }
    if (e.key === 'Tab') {
      const elements = dialogPanel.value?.querySelectorAll<HTMLElement>('button:not(:disabled),a[href]')
      if (elements?.length) { const first = elements[0]!, end = elements[elements.length - 1]!; if (e.shiftKey && (document.activeElement === first || document.activeElement === dialogPanel.value)) { e.preventDefault(); end.focus() } else if (!e.shiftKey && document.activeElement === end) { e.preventDefault(); first.focus() } }
    }
    return
  }
  const key = e.key.toLowerCase()
  if (key === ' ' && e.target instanceof HTMLElement && e.target.closest('button,a')) return
  if (!['arrowleft', 'arrowright', 'a', 'd', ' ', 'escape'].includes(key)) return
  e.preventDefault()
  keys.add(key)
  if (!e.repeat && key === 'escape') engine.mode === 'playing' ? pause() : start()
  if (!e.repeat && key === ' ') bomb()
}
function keyup(e: KeyboardEvent) { keys.delete(e.key.toLowerCase()) }
function pointerDown(e: PointerEvent) {
  if (engine.mode !== 'playing' || pointer !== null) return
  pointer = e.pointerId; canvas.value?.setPointerCapture(e.pointerId); point(e)
}
function point(e: PointerEvent) { const bounds = canvas.value!.getBoundingClientRect(); engine.axis = Math.max(-1, Math.min(1, (e.clientX - bounds.left) / bounds.width * 2 - 1)) }
function pointerMove(e: PointerEvent) { if (pointer === e.pointerId && engine.mode === 'playing') point(e) }
function pointerEnd(e: PointerEvent) { if (pointer === e.pointerId) pointer = null }
function hold(direction: number, e: PointerEvent) { held = direction; (e.currentTarget as HTMLElement).setPointerCapture(e.pointerId) }
function releaseHold() { held = 0 }
function visibility() { if (document.hidden) { pause(); cancelAnimationFrame(frameId); frameId = 0 } else { last = performance.now(); schedule() } }
function blur() { if (!disposed) pause() }
function contextLost(e: Event) { e.preventDefault(); if (disposed) return; pause(); sceneError.value = true; cancelAnimationFrame(frameId); frameId = 0 }
async function makeScene() {
  if (!canvas.value || disposed) return
  try {
    const { GugaScene } = await import('@/games/token-guga/scene')
    if (disposed || !canvas.value) return
    scene = new GugaScene(canvas.value)
    const r = arena.value!.getBoundingClientRect(); scene.resize(r.width, r.height)
    observer = new ResizeObserver(entries => { if (scene && entries[0]) { scene.resize(entries[0].contentRect.width, entries[0].contentRect.height); schedule() } })
    observer.observe(arena.value!); sceneError.value = false; last = performance.now(); schedule()
  } catch (error) { console.warn('Guga scene initialization failed', error); sceneError.value = true }
}
async function retryScene() {
  observer?.disconnect(); canvas.value?.removeEventListener('webglcontextlost', contextLost)
  scene?.dispose(); scene = null; canvasVersion.value++
  await nextTick()
  if (disposed) return
  canvas.value?.addEventListener('webglcontextlost', contextLost)
  sceneError.value = false; await makeScene()
}
function openManual(tab: typeof manualTabs[number]) { manualTab.value=tab; void openDialog('help') }
async function openDialog(kind: 'help' | 'credits' | 'restart') { if (engine.mode === 'playing') pause(); dialogTrigger = document.activeElement as HTMLElement; dialog.value = kind; await nextTick(); dialogPanel.value?.focus() }
function closeDialog() { dialog.value = null; dialogTrigger?.focus() }
function confirmRestart() { closeDialog(); engine.restart(); refresh(); persist(true); start() }
async function reloadCloud() {
  if (!progress || saveStatus.value === 'loading' || saveStatus.value === 'saving') return
  pause()
  try { const local = localStorage.getItem(progress.key); if (local) localStorage.setItem(`${progress.key}:backup`, local) } catch { /* Backup storage may be unavailable. */ }
  const result = await progress.load(saveStatus.value === 'conflict' || saveStatus.value === 'unsupported')
  if (disposed || ownerId !== auth.user?.id) return
  engine = new GugaEngine(result.save); playable.value = result.playable; revision = engine.revision; refresh(); schedule()
}
async function fullscreen() {
  try { if (document.fullscreenElement) await document.exitFullscreen(); else await page.value?.requestFullscreen() } catch { /* Fullscreen is optional. */ }
}
watch(() => auth.user?.id, id => { if (id !== ownerId) { playable.value = false; engine.pause(); progress?.dispose(); audio?.dispose(); void router.replace('/arcade') } })
onMounted(async () => {
  canFullscreen.value = !!document.fullscreenEnabled
  window.addEventListener('blur', blur); window.addEventListener('pagehide', pause)
  document.addEventListener('visibilitychange', visibility); canvas.value?.addEventListener('webglcontextlost', contextLost)
  if (!ownerId) { void router.replace('/arcade'); return }
  // Read APIs only after the authenticated owner is captured; browser acceptance mocks them before navigation.
  progress = new GugaProgress({ userId: ownerId, currentUser: () => auth.user?.id, storage: localStorage, load: () => getTokenParkProgress('guga'), save: (state, version) => saveTokenParkProgress('guga', state, version), changed: status => {
    saveStatus.value = status
    if (status === 'conflict' || status === 'unsupported') { engine.pause(); playable.value = false; audio?.run(false); refresh() }
  } })
  const [loaded] = await Promise.all([progress.load(), makeScene()])
  if (disposed || ownerId !== auth.user?.id) return
  engine = new GugaEngine(loaded.save); playable.value = loaded.playable; revision = engine.revision; ready.value = true; refresh(); schedule()
})
onBeforeUnmount(() => {
  if (!disposed) { engine.pause(); persist(true) }
  disposed = true; cancelAnimationFrame(frameId); frameId = 0; observer?.disconnect(); audio?.dispose(); progress?.dispose(); scene?.dispose()
  if (noticeTimer) clearTimeout(noticeTimer)
  window.removeEventListener('blur', blur); window.removeEventListener('pagehide', pause)
  document.removeEventListener('visibilitychange', visibility); canvas.value?.removeEventListener('webglcontextlost', contextLost)
})
</script>
