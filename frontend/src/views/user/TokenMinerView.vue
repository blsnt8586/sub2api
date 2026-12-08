<template>
  <component :is="fullscreen ? 'div' : AppLayout" :immersive="!fullscreen">
    <div :class="['miner-viewport', { fullscreen }]">
      <div
        ref="gameArea"
        class="game-area"
        tabindex="0"
        :aria-label="t('arcade.canvasLabel')"
        @keydown="onKeydown"
      >
        <canvas
          ref="canvas"
          class="mine-canvas"
          width="960"
          height="600"
          role="img"
          :aria-label="t('arcade.canvasLabel')"
          @click="shoot"
        >
          {{ t('arcade.canvasFallback') }}
        </canvas>

        <!-- In-game Floating Top HUD -->
        <header class="hud-bar" aria-live="off">
          <div class="hud-left">
            <div class="hud-nav">
              <RouterLink
                class="hud-icon-btn"
                to="/arcade"
                :aria-label="t('park.back')"
                :title="t('park.back')"
              >
                <Icon name="arrowLeft" size="sm" />
              </RouterLink>
              <div class="stage-pill">
                <span class="region-tag">
                  {{ t(`arcade.levelNames.${Math.floor(game.level / 10)}`) }} ·
                  {{ t('arcade.level', { n: game.level + 1 }) }}/{{ LEVELS.length }}
                </span>
                <span v-if="LEVELS[game.level]?.boss" class="boss-chip">{{
                  t('arcade.bossBadge')
                }}</span>
              </div>
              <div class="best-mini">
                <Icon name="star" size="xs" />
                <span>{{ best.toLocaleString() }} T</span>
              </div>
            </div>

            <div class="hud-metrics">
              <div :class="['metric-pill', { reached: game.goalReached }]">
                <span>{{ t('arcade.haul') }}</span>
                <strong data-testid="score"
                  >{{ game.score.toLocaleString() }}<small>T</small></strong
                >
              </div>
              <div :class="['metric-pill', { reached: game.goalReached }]">
                <span>{{ t('arcade.target') }}</span>
                <strong
                  >{{ target.toLocaleString() }}<small>T</small
                  ><em v-if="game.goalReached" class="goal-check">✓</em></strong
                >
              </div>
              <div v-if="LEVELS[game.level]!.gems > 0" class="metric-pill gem">
                <span>{{ t('arcade.crystals') }}</span>
                <strong
                  >{{ game.gems }}<small>/{{ LEVELS[game.level]!.gems }}</small></strong
                >
              </div>
              <div class="metric-pill coins">
                <span>{{ t('arcade.coins') }}</span>
                <strong data-testid="coins">{{
                  game.coins.toLocaleString()
                }}</strong>
              </div>
              <div
                v-if="game.combo >= 2"
                class="metric-pill combo"
                data-testid="combo"
              >
                <span>COMBO</span>
                <strong>×{{ game.combo }}</strong>
              </div>
            </div>
          </div>

          <div class="hud-center">
            <div class="seam-pill">
              <span>{{ t(`arcade.conditions.${game.condition}`) }}</span>
              <b>{{ t(`arcade.layouts.${LEVELS[game.level]!.layout}`) }}</b>
            </div>
            <div
              v-if="activeBuffList.length || game.tonicRemaining > 0"
              class="active-buffs"
            >
              <span v-for="b in activeBuffList" :key="b" class="buff-pill">
                <img
                  :src="`/games/token-miner/${shopAssetName(b)}.webp`"
                  alt=""
                  width="14"
                  height="14"
                />
                {{ t(`arcade.buffs.${b}`) }}
              </span>
              <span v-if="game.tonicRemaining > 0" class="buff-pill turbo">
                <img
                  src="/games/token-miner/tonic.webp"
                  alt=""
                  width="14"
                  height="14"
                />
                {{
                  t('arcade.turboActive', { n: Math.ceil(game.tonicRemaining) })
                }}
              </span>
            </div>
            <button
              v-if="game.goalReached && game.status === 'playing'"
              type="button"
              class="cashout-button"
              data-testid="finish-early"
              @click.stop="goToShop"
            >
              <Icon name="check" size="sm" />
              {{ t('arcade.finishEarly') }}
              <kbd>↵</kbd>
            </button>
          </div>

          <div class="hud-right">
            <div
              :class="[
                'timer-pill',
                {
                  urgent: game.remaining <= 10 && game.freezeRemaining <= 0,
                  frozen: game.freezeRemaining > 0,
                },
              ]"
            >
              <span>{{
                game.freezeRemaining > 0
                  ? t('arcade.frozen', { n: Math.ceil(game.freezeRemaining) })
                  : t('arcade.remaining')
              }}</span>
              <strong data-testid="timer"
                ><Icon name="clock" size="sm" />{{ Math.ceil(game.remaining)
                }}<small>s</small></strong
              >
            </div>
            <div class="hud-actions">
              <button
                type="button"
                class="hud-icon-btn labelled"
                data-testid="open-map"
                @click.stop="openModal('map')"
              >
                <Icon name="flag" size="xs" />
                <span>{{ t('arcade.mapBtn') }}</span>
              </button>
              <button
                type="button"
                class="hud-icon-btn labelled"
                data-testid="open-guide"
                @click.stop="openModal('guide')"
              >
                <Icon name="grid" size="xs" />
                <span>{{ t('arcade.guideBtn') }}</span>
              </button>
              <button
                type="button"
                class="hud-icon-btn labelled"
                data-testid="open-help"
                @click.stop="openModal('help')"
              >
                <Icon name="questionCircle" size="xs" />
                <span>{{ t('arcade.helpBtn') }}</span>
              </button>
              <button
                type="button"
                class="hud-icon-btn"
                :aria-label="t(soundEnabled ? 'arcade.mute' : 'arcade.unmute')"
                :aria-pressed="soundEnabled"
                @click.stop="toggleSound"
              >
                <Icon
                  :name="soundEnabled ? 'speaker' : 'speakerOff'"
                  size="sm"
                />
              </button>
              <button
                type="button"
                class="hud-icon-btn"
                :aria-label="
                  t(game.status === 'paused' ? 'arcade.resume' : 'arcade.pause')
                "
                :disabled="!['playing', 'paused'].includes(game.status)"
                @click.stop="togglePause"
              >
                <Icon
                  :name="game.status === 'paused' ? 'play' : 'pause'"
                  size="sm"
                />
              </button>
              <button
                type="button"
                class="hud-icon-btn"
                :aria-label="
                  t(fullscreen ? 'arcade.exitConsole' : 'arcade.consoleMode')
                "
                :aria-pressed="fullscreen"
                @click.stop="fullscreen = !fullscreen"
              >
                <Icon
                  :name="fullscreen ? 'x' : 'arrowsUpDown'"
                  size="sm"
                />
              </button>
            </div>
          </div>
        </header>

        <!-- In-game Floating Bottom Action Dock -->
        <div class="hud-dock">
          <div class="dock-progress">
            <div
              :class="{ reached: game.goalReached }"
              :style="{ width: `${progress}%` }"
            ></div>
          </div>
          <div class="dock-row">
            <small class="gear-summary">{{
              t('arcade.gear', {
                winch: game.equipment.winch,
                clock: game.equipment.clock,
                assay: game.equipment.assay,
              })
            }}</small>
            <div class="dock-tools">
              <button
                type="button"
                class="item-slot"
                data-testid="tonic-btn"
                :disabled="game.status !== 'playing' || game.tonics === 0"
                :aria-label="t('arcade.tonicLabel', { n: game.tonics })"
                @click.stop="useTonic"
              >
                <kbd>1</kbd>
                <img
                  src="/games/token-miner/tonic.webp"
                  alt=""
                  width="22"
                  height="22"
                />
                <span>{{ t('arcade.items.tonic') }}</span>
                <b>×{{ game.tonics }}</b>
              </button>
              <button
                type="button"
                class="item-slot"
                data-testid="freeze-btn"
                :disabled="game.status !== 'playing' || game.freezes === 0"
                :aria-label="t('arcade.freezeLabel', { n: game.freezes })"
                @click.stop="useFreeze"
              >
                <kbd>2</kbd>
                <img
                  src="/games/token-miner/freeze.webp"
                  alt=""
                  width="22"
                  height="22"
                />
                <span>{{ t('arcade.items.freeze') }}</span>
                <b>×{{ game.freezes }}</b>
              </button>
              <button
                type="button"
                class="item-slot"
                :disabled="
                  game.status !== 'playing' ||
                  !game.grabbed ||
                  game.bombs === 0 ||
                  !!game.thrownBomb
                "
                :aria-label="t('arcade.discardLabel', { n: game.bombs })"
                @click.stop="useBomb"
              >
                <kbd>E</kbd>
                <img
                  src="/games/token-miner/dynamite.webp"
                  alt=""
                  width="22"
                  height="22"
                />
                <span>{{ t('arcade.discard') }}</span>
                <b>×{{ game.bombs }}</b>
              </button>
              <button
                type="button"
                class="primary-button launch-button"
                :disabled="
                  game.status !== 'playing' || game.hook !== 'swinging'
                "
                @click.stop="shoot"
              >
                <Icon name="arrowDown" size="sm" />{{
                  t(
                    game.hook === 'swinging'
                      ? 'arcade.launch'
                      : 'arcade.retrieving',
                  )
                }}
                <kbd class="launch-kbd">Space</kbd>
              </button>
            </div>
          </div>
        </div>

        <!-- In-game Overlays: Map / Guide / Help Modals OR Ready / Pause / Shop / Result -->
        <div v-if="activeModal || game.status !== 'playing'" class="game-overlay">
          <!-- In-game Modal: Region Map -->
          <div v-if="activeModal === 'map'" class="overlay-card wide-modal">
            <div class="modal-head">
              <div>
                <span class="overlay-kicker">{{ t('arcade.expedition') }}</span>
                <h3>
                  {{ t(`arcade.levelNames.${Math.floor(game.level / 10)}`) }} ·
                  {{ t('arcade.chapter', { n: Math.floor(game.level / 10) + 1 }) }}
                </h3>
              </div>
              <div class="run-total">
                <span>{{ t('arcade.total') }}</span>
                <strong>{{ game.total.toLocaleString() }} <small>T</small></strong>
              </div>
            </div>
            <p class="modal-sub">{{ t('arcade.missionDescription') }}</p>
            <ol class="chapter-strip">
              <li
                v-for="level in chapterLevels"
                :key="level.index"
                :class="{
                  current: level.index === game.level,
                  cleared:
                    level.index < game.level ||
                    (level.index === game.level &&
                      ['won', 'complete'].includes(game.status)),
                }"
              >
                <b>{{ String(level.index + 1).padStart(2, '0') }}</b>
                <span>{{ level.target }} T</span>
              </li>
            </ol>
            <div class="modal-foot">
              <small>{{
                t('arcade.gear', {
                  winch: game.equipment.winch,
                  clock: game.equipment.clock,
                  assay: game.equipment.assay,
                })
              }}</small>
              <button
                type="button"
                class="primary-button"
                data-testid="modal-close"
                @click="closeModal"
              >
                {{ t('arcade.closeModal') }}
              </button>
            </div>
          </div>

          <!-- In-game Modal: Field Guide -->
          <div v-else-if="activeModal === 'guide'" class="overlay-card wide-modal">
            <div class="modal-head">
              <div>
                <span class="overlay-kicker">{{ t('arcade.fieldGuide') }}</span>
                <h3>{{ t('arcade.knowYourOre') }}</h3>
              </div>
            </div>
            <div class="guide-grid">
              <div
                v-for="kind in oreKinds"
                :key="kind.name"
                class="ore-guide-row"
              >
                <img
                  class="ore-art"
                  :src="`/games/token-miner/${kind.asset}.webp`"
                  alt=""
                  width="36"
                  height="36"
                />
                <div>
                  <strong>{{ t(`arcade.ores.${kind.name}`) }}</strong>
                  <span>{{ t(`arcade.oreHints.${kind.name}`) }}</span>
                </div>
                <b
                  :class="{
                    'gem-value': kind.highlight,
                    'danger-value': kind.danger,
                  }"
                  >{{ kind.badge }}</b
                >
              </div>
            </div>
            <div class="modal-foot">
              <span></span>
              <button
                type="button"
                class="primary-button"
                data-testid="modal-close"
                @click="closeModal"
              >
                {{ t('arcade.closeModal') }}
              </button>
            </div>
          </div>

          <!-- In-game Modal: Rules & Notices -->
          <div v-else-if="activeModal === 'help'" class="overlay-card wide-modal">
            <div class="modal-head">
              <div>
                <span class="overlay-kicker">HOW TO PLAY</span>
                <h3>{{ t('arcade.howTitle') }}</h3>
              </div>
            </div>
            <div class="how-grid">
              <div v-for="index in [0, 1, 2]" :key="index" class="how-step">
                <span class="how-number">0{{ index + 1 }}</span>
                <div>
                  <h4>{{ t(`arcade.steps.${index}.title`) }}</h4>
                  <p>{{ t(`arcade.steps.${index}.description`) }}</p>
                </div>
              </div>
            </div>
            <div class="notice-box">
              <Icon name="informationCircle" size="md" />
              <div>
                <strong>{{ t('arcade.practiceNoteTitle') }}</strong>
                <p>{{ t('arcade.practiceNote') }} {{ t('arcade.rewardNotice') }}</p>
              </div>
            </div>
            <div class="modal-foot">
              <span></span>
              <button
                type="button"
                class="primary-button"
                data-testid="modal-close"
                @click="closeModal"
              >
                {{ t('arcade.closeModal') }}
              </button>
            </div>
          </div>

          <!-- Main Game State Screen (Ready / Paused / Shop / Lost / Complete) -->
          <div
            v-else
            class="overlay-card"
            :class="{
              'has-shop': game.status === 'won',
              'has-upgrades':
                game.status === 'won' && earnsUpgrade(game.level),
            }"
          >
            <template v-if="game.status === 'won'">
              <div class="won-header">
                <div>
                  <span class="overlay-kicker">SHAFT CLEARED!</span>
                  <h3>{{ overlayTitle }}</h3>
                  <p>{{ overlayDescription }}</p>
                </div>
                <div class="won-stats">
                  <div class="result-score">
                    <strong>{{ game.score.toLocaleString() }}</strong>
                    <span>{{ t('arcade.practicePoints') }}</span>
                  </div>
                  <span v-if="game.allCleared" class="allclear-pill">{{
                    t('arcade.allClearBonus', { n: 120 })
                  }}</span>
                </div>
              </div>

              <section
                v-if="game.shopOffers.length"
                class="supply-shop"
                aria-label="Supply shop"
              >
                <div class="shop-header">
                  <strong>{{ t('arcade.shop.title') }}</strong>
                  <span class="shop-balance">{{
                    t('arcade.shop.earned', {
                      earned: game.earnedCoins,
                      coins: game.coins,
                    })
                  }}</span>
                </div>
                <div class="shop-showcase">
                  <button
                    v-for="offerId in game.shopOffers"
                    :key="offerId"
                    type="button"
                    class="shop-card"
                    :data-testid="`shop-${offerId}`"
                    :disabled="!canBuyShopItem(offerId)"
                    @click="purchaseItem(offerId)"
                  >
                    <span v-if="isOnSale(offerId)" class="sale-badge">{{
                      t('arcade.saleTag')
                    }}</span>
                    <img
                      :src="`/games/token-miner/${shopAssetName(offerId)}.webp`"
                      alt=""
                      width="46"
                      height="46"
                    />
                    <strong>{{ t(`arcade.items.${offerId}`) }}</strong>
                    <small>{{ t(`arcade.items.${offerId}Hint`) }}</small>
                    <span class="shop-price">{{ shopActionLabel(offerId) }}</span>
                  </button>
                </div>
              </section>

              <fieldset v-if="earnsUpgrade(game.level)" class="upgrade-picker">
                <legend>{{ t('arcade.upgrades.choose') }}</legend>
                <div class="upgrade-row">
                  <label
                    v-for="kind in UPGRADE_KINDS"
                    :key="kind"
                    :class="{
                      selected: selectedUpgrade === kind,
                      capped: game.equipment[kind] >= 3,
                    }"
                  >
                    <input
                      v-model="selectedUpgrade"
                      type="radio"
                      name="upgrade"
                      :value="kind"
                      :disabled="game.equipment[kind] >= 3"
                    />
                    <span>
                      <strong
                        >{{ t(`arcade.upgrades.${kind}`) }}
                        <small>{{ game.equipment[kind] }}/3</small></strong
                      >
                      <small>{{ t(`arcade.upgrades.${kind}Hint`) }}</small>
                    </span>
                  </label>
                </div>
              </fieldset>

              <div class="won-footer">
                <span class="overlay-footnote">{{
                  t('arcade.rewardNotice')
                }}</span>
                <button
                  class="primary-button overlay-start"
                  :disabled="
                    (!artworkReady && !artworkFailed) ||
                    (earnsUpgrade(game.level) && !selectedUpgrade)
                  "
                  data-testid="start"
                  @click="primaryAction"
                >
                  <Icon name="play" size="sm" />
                  {{ primaryLabel }}
                  <Icon name="arrowRight" size="sm" />
                </button>
              </div>
            </template>

            <template v-else>
              <div class="overlay-emblem">
                <img
                  src="/games/token-miner/gem.webp"
                  alt=""
                  width="64"
                  height="64"
                />
              </div>
              <span class="overlay-kicker">{{
                game.status === 'ready'
                  ? 'TOKEN MINER'
                  : game.status === 'paused'
                    ? 'PAUSED'
                    : game.status === 'lost'
                      ? 'TIME UP'
                      : 'MASTER MINER!'
              }}</span>
              <h3>{{ overlayTitle }}</h3>
              <p>{{ overlayDescription }}</p>
              <div
                v-if="['lost', 'complete'].includes(game.status)"
                class="result-score left"
              >
                <strong>{{ game.score.toLocaleString() }}</strong>
                <span>{{ t('arcade.practicePoints') }}</span>
              </div>
              <button
                class="primary-button overlay-start"
                :disabled="!artworkReady && !artworkFailed"
                data-testid="start"
                @click="primaryAction"
              >
                <Icon
                  :name="
                    game.status === 'lost' || game.status === 'complete'
                      ? 'refresh'
                      : 'play'
                  "
                  size="sm"
                />{{
                  !artworkReady
                    ? t(
                        artworkFailed
                          ? 'arcade.artworkRetry'
                          : 'arcade.artworkLoading',
                      )
                    : primaryLabel
                }}<Icon name="arrowRight" size="sm" />
              </button>
              <p class="overlay-footnote">
                {{ t('arcade.rewardNotice') }} · {{ t('arcade.practiceNote') }}
              </p>
            </template>
          </div>
        </div>

        <p class="game-announcement" role="status" aria-live="polite">
          {{ announcement }}
        </p>
      </div>
    </div>
  </component>
</template>

<script setup lang="ts">
import {
  computed,
  watch,
  onBeforeUnmount,
  onMounted,
  ref,
  shallowRef,
  triggerRef,
} from 'vue'
import { useI18n } from 'vue-i18n'
import { RouterLink, useRouter } from 'vue-router'
import { useAuthStore } from '@/stores/auth'
import {
  readCheckpoint,
  writeCheckpoint,
  clearCheckpoint,
} from '@/games/checkpoints'
import { useArcadeStore } from '@/stores/arcade'
import { useArcadeGamepad } from '@/composables/useArcadeGamepad'
import {
  claimCompletedTokenParkGame,
  clearTokenParkProgress,
  loadTokenParkProgress,
  saveTokenParkProgress,
} from '@/composables/useTokenParkReward'
import AppLayout from '@/components/layout/AppLayout.vue'
import Icon from '@/components/icons/Icon.vue'
import {
  activateFreeze,
  activateTonic,
  advance,
  buyShopItem,
  createGame,
  discard,
  finishEarly,
  launch,
  LEVELS,
  earnsUpgrade,
  nextShaft,
  retryShaft,
  SHOP_ITEMS,
  UPGRADE_KINDS,
  type MinerBuffs,
  type ShopItemId,
  type Upgrade,
  WORLD,
} from '@/games/token-miner/engine'
import { drawGame, loadMinerArtwork } from '@/games/token-miner/renderer'

const { t } = useI18n()
const router = useRouter()
const records = useArcadeStore()
const fullscreen = ref(false)
const activeModal = ref<'map' | 'guide' | 'help' | null>(null)
let pausedByModal = false
let roundId: string = crypto.randomUUID()

useArcadeGamepad((action) => {
  if (activeModal.value && action === 'back') {
    closeModal()
    return
  }
  if (
    game.value.status === 'won' &&
    earnsUpgrade(game.value.level) &&
    ['up', 'down', 'left', 'right'].includes(action)
  ) {
    const options = UPGRADE_KINDS.filter((k) => game.value.equipment[k] < 3)
    const direction = action === 'up' || action === 'left' ? -1 : 1
    selectedUpgrade.value =
      options[
        (options.indexOf(selectedUpgrade.value!) + direction + options.length) %
          options.length
      ]!
    return
  }
  if (action === 'back') {
    void router.push('/arcade')
    return
  }
  if (action === 'menu') {
    togglePause()
    return
  }
  if (action === 'aux') {
    useBomb()
    return
  }
  if (action === 'confirm') {
    if (game.value.status === 'playing') shoot()
    else primaryAction()
  }
})

const auth = useAuthStore()
let shaftSeed = Date.now()
const game = shallowRef(createGame(shaftSeed))
const restored = ref(false)

function restoreCheckpoint() {
  const p = readCheckpoint('miner', auth.user?.id ?? 0)
  if (!p) return
  roundId = p.id
  shaftSeed = p.seed
  game.value = createGame(p.seed, p.level, p.score, p.equipment, {
    coins: p.coins ?? 0,
    bombs: p.bombs ?? 2,
    tonics: p.tonics ?? 0,
    freezes: p.freezes ?? 0,
    buffs: {
      laser: Boolean(p.buffs?.laser),
      polish: Boolean(p.buffs?.polish),
      clover: Boolean(p.buffs?.clover),
      rockBook: Boolean(p.buffs?.rockBook),
    },
  })
  if (p.cleared) {
    game.value.status = p.level < LEVELS.length - 1 ? 'won' : 'complete'
  }
  restored.value = true
}

function persistCheckpoint() {
  const s = game.value
  if (s.status === 'complete') {
    const completion = {
      version: 1 as const,
      id: roundId,
      seed: shaftSeed,
      level: s.level,
      score: s.total,
      cleared: true,
      lives: 3,
      equipment: { ...s.equipment },
    }
    void saveTokenParkProgress('miner', JSON.stringify(completion))
      .then((saved) => {
        if (saved)
          return claimCompletedTokenParkGame('miner', { level: s.level + 1 })
        return false
      })
      .then((claimed) => {
        if (claimed) {
          clearCheckpoint('miner', auth.user?.id ?? 0)
          void clearTokenParkProgress('miner')
        }
      })
    return
  }
  const activeBuffs = s.status === 'won' ? s.nextBuffs : s.entrySnapshot.buffs
  const checkpoint = {
    version: 1,
    id: roundId,
    seed: shaftSeed,
    level: s.level,
    score: s.total - (s.status === 'won' ? 0 : s.score),
    cleared: s.status === 'won',
    lives: 3,
    equipment: { ...s.equipment },
    coins: s.coins,
    bombs: s.status === 'won' ? Math.max(2, s.bombs) : s.entrySnapshot.bombs,
    tonics: s.status === 'won' ? s.tonics : s.entrySnapshot.tonics,
    freezes: s.status === 'won' ? s.freezes : s.entrySnapshot.freezes,
    buffs: {
      laser: activeBuffs.laser,
      polish: activeBuffs.polish,
      clover: activeBuffs.clover,
      rockBook: activeBuffs.rockBook,
    },
  } as const
  writeCheckpoint('miner', auth.user?.id ?? 0, checkpoint)
  void saveTokenParkProgress('miner', JSON.stringify(checkpoint))
}

restoreCheckpoint()
void loadTokenParkProgress('miner').then((raw) => {
  if (!raw) return
  try {
    writeCheckpoint(
      'miner',
      auth.user?.id ?? 0,
      JSON.parse(raw) as import('@/games/checkpoints').ArcadeCheckpoint,
    )
    restoreCheckpoint()
  } catch {
    /* Keep validated local checkpoint when remote state is malformed. */
  }
})

watch(
  () => auth.user?.id,
  () => {
    roundId = crypto.randomUUID()
    shaftSeed = Date.now()
    game.value = createGame(shaftSeed)
    restored.value = false
    selectedUpgrade.value = null
    restoreCheckpoint()
  },
)

const selectedUpgrade = ref<Upgrade | null>(null)
const canvas = ref<HTMLCanvasElement | null>(null)
const gameArea = ref<HTMLElement | null>(null)
const best = ref(0)
const announcement = ref('')
const soundEnabled = ref(true)
const artworkReady = ref(false)
const artworkFailed = ref(false)

function loadArtwork() {
  artworkFailed.value = false
  void loadMinerArtwork()
    .then(() => {
      artworkReady.value = true
    })
    .catch(() => {
      artworkFailed.value = true
    })
}

const chapterStart = computed(() => Math.floor(game.value.level / 10) * 10)
const chapterLevels = computed(() =>
  LEVELS.slice(chapterStart.value, chapterStart.value + 10).map((level, i) => ({
    ...level,
    index: chapterStart.value + i,
  })),
)
const target = computed(() => LEVELS[game.value.level]!.target)
const progress = computed(() =>
  Math.min(100, (game.value.score / target.value) * 100),
)
const activeBuffList = computed(() =>
  (['laser', 'polish', 'clover', 'rockBook'] as (keyof MinerBuffs)[]).filter(
    (k) => game.value.buffs[k],
  ),
)

const oreKinds = [
  { name: 'token', asset: 'token', badge: '+80', highlight: false, danger: false },
  { name: 'large', asset: 'large', badge: '+220', highlight: false, danger: false },
  { name: 'giant', asset: 'large', badge: '+520', highlight: true, danger: false },
  { name: 'gem', asset: 'gem', badge: '+600', highlight: true, danger: false },
  { name: 'bag', asset: 'bag', badge: '?', highlight: true, danger: false },
  { name: 'mole', asset: 'mole', badge: '+180', highlight: false, danger: false },
  { name: 'moleGem', asset: 'mole-gem', badge: '+640', highlight: true, danger: false },
  { name: 'smallRock', asset: 'rock', badge: '+15', highlight: false, danger: false },
  { name: 'rock', asset: 'rock', badge: '+25', highlight: false, danger: false },
  { name: 'boulder', asset: 'boulder', badge: '+45', highlight: false, danger: false },
  { name: 'barrel', asset: 'barrel', badge: 'BOOM', highlight: false, danger: true },
]

const overlayTitle = computed(() =>
  t(`arcade.overlays.${game.value.status}.title`),
)
const overlayDescription = computed(() =>
  restored.value && game.value.status === 'ready'
    ? t('arcade.savedHint')
    : t(`arcade.overlays.${game.value.status}.description`, {
        target: target.value,
        seconds: Math.ceil(game.value.remaining),
      }),
)
const primaryLabel = computed(() =>
  t(
    game.value.status === 'paused'
      ? 'arcade.resume'
      : game.value.status === 'won'
        ? 'arcade.nextLevel'
        : game.value.status === 'lost'
          ? 'arcade.retry'
          : game.value.status === 'complete'
            ? 'arcade.playAgain'
            : 'arcade.start',
  ),
)

let animationFrame = 0
let previousTime = 0
let lastUIUpdate = 0
let lastCountdownSec = -1
let context: CanvasRenderingContext2D | null = null
let audio: AudioContext | null = null
let dark = false
let reducedMotion = false
let themeObserver: MutationObserver | null = null
let motionPreference: MediaQueryList | null = null

function ensureAudio() {
  if (!soundEnabled.value) return
  try {
    if (!audio && typeof AudioContext !== 'undefined') {
      audio = new AudioContext()
    }
    if (audio && audio.state === 'suspended') {
      void audio.resume().catch(() => {})
    }
  } catch {
    /* AudioContext unavailable in headless environment */
  }
}

function focusGame() {
  gameArea.value?.focus({ preventScroll: true })
}

function openModal(kind: 'map' | 'guide' | 'help') {
  if (activeModal.value === kind) {
    closeModal()
    return
  }
  if (game.value.status === 'playing') {
    game.value.status = 'paused'
    pausedByModal = true
    triggerRef(game)
  }
  activeModal.value = kind
}

function closeModal() {
  activeModal.value = null
  if (pausedByModal && game.value.status === 'paused') {
    game.value.status = 'playing'
    previousTime = 0
    triggerRef(game)
  }
  pausedByModal = false
  focusGame()
}

function shopAssetName(itemId: ShopItemId | keyof MinerBuffs): string {
  return itemId === 'rockBook' ? 'rock-book' : itemId
}

function itemPrice(itemId: ShopItemId): number {
  return game.value.shopPrices?.[itemId] ?? SHOP_ITEMS[itemId].cost
}

function isOnSale(itemId: ShopItemId): boolean {
  return itemPrice(itemId) < SHOP_ITEMS[itemId].cost * 0.9
}

function canBuyShopItem(itemId: ShopItemId): boolean {
  const s = game.value
  if (s.status !== 'won') return false
  const item = SHOP_ITEMS[itemId]
  if (s.coins < itemPrice(itemId)) return false
  if (item.kind === 'buff') {
    return !s.nextBuffs[itemId as keyof MinerBuffs]
  }
  if (itemId === 'dynamite') return s.bombs < (item.max ?? 6)
  if (itemId === 'tonic') return s.tonics < (item.max ?? 4)
  if (itemId === 'freeze') return s.freezes < (item.max ?? 4)
  return false
}

function shopActionLabel(itemId: ShopItemId): string {
  const s = game.value
  const item = SHOP_ITEMS[itemId]
  if (item.kind === 'buff' && s.nextBuffs[itemId as keyof MinerBuffs]) {
    return t('arcade.shop.owned')
  }
  if (
    (itemId === 'dynamite' && s.bombs >= (item.max ?? 6)) ||
    (itemId === 'tonic' && s.tonics >= (item.max ?? 4)) ||
    (itemId === 'freeze' && s.freezes >= (item.max ?? 4))
  ) {
    return t('arcade.shop.full')
  }
  return t('arcade.shop.buy', { cost: itemPrice(itemId) })
}

function purchaseItem(itemId: ShopItemId) {
  ensureAudio()
  if (buyShopItem(game.value, itemId)) {
    triggerRef(game)
    persistCheckpoint()
    playTone(784, 0.07, 'triangle')
    playTone(1046, 0.11, 'sine', 0.06)
    announcement.value = t('arcade.shopBought', {
      item: t(`arcade.items.${itemId}`),
    })
  }
}

function goToShop() {
  ensureAudio()
  if (finishEarly(game.value)) {
    persistCheckpoint()
    triggerRef(game)
    playGoalFanfare()
  }
}

function primaryAction() {
  ensureAudio()
  if (!artworkReady.value) {
    if (artworkFailed.value) loadArtwork()
    return
  }
  const state = game.value
  if (state.status === 'paused') {
    togglePause()
    return
  }
  if (state.status === 'won') {
    if (earnsUpgrade(state.level) && !selectedUpgrade.value) return
    shaftSeed = Date.now()
    const next = nextShaft(
      state,
      shaftSeed,
      earnsUpgrade(state.level) ? selectedUpgrade.value : null,
    )
    if (!next) return
    game.value = next
    selectedUpgrade.value = null
  } else if (state.status === 'lost') {
    game.value = retryShaft(state, shaftSeed)
  } else if (state.status === 'complete') {
    shaftSeed = Date.now()
    game.value = createGame(shaftSeed)
    roundId = crypto.randomUUID()
  }
  game.value.status = 'playing'
  lastCountdownSec = -1
  restored.value = false
  persistCheckpoint()
  previousTime = 0
  triggerRef(game)
  announcement.value = t('arcade.started', { n: game.value.level + 1 })
  focusGame()
}

function shoot() {
  if (activeModal.value) return
  ensureAudio()
  if (launch(game.value)) {
    triggerRef(game)
    playTone(290, 0.05, 'triangle')
    playTone(190, 0.06, 'sine', 0.03)
  }
  focusGame()
}

function useBomb() {
  ensureAudio()
  if (discard(game.value)) {
    triggerRef(game)
    playTone(620, 0.08, 'sawtooth')
    announcement.value = t('arcade.discarded')
  }
  focusGame()
}

function useTonic() {
  ensureAudio()
  if (activateTonic(game.value)) {
    triggerRef(game)
    playTone(440, 0.07, 'triangle')
    playTone(660, 0.11, 'triangle', 0.06)
    announcement.value = t('arcade.tonicUsed')
  }
  focusGame()
}

function useFreeze() {
  ensureAudio()
  if (activateFreeze(game.value)) {
    triggerRef(game)
    playTone(880, 0.11, 'sine')
    playTone(1174, 0.16, 'sine', 0.05)
    announcement.value = t('arcade.freezeUsed')
  }
  focusGame()
}

function togglePause() {
  pausedByModal = false
  if (game.value.status === 'playing') game.value.status = 'paused'
  else if (game.value.status === 'paused') {
    game.value.status = 'playing'
    previousTime = 0
  } else return
  triggerRef(game)
  announcement.value = t(
    game.value.status === 'paused' ? 'arcade.paused' : 'arcade.resumed',
  )
  focusGame()
}

function onKeydown(event: KeyboardEvent) {
  if (
    (event.target as HTMLElement)?.closest('button, input, select, textarea, a')
  )
    return
  if (
    event.repeat ||
    event.altKey ||
    event.ctrlKey ||
    event.metaKey ||
    event.shiftKey
  )
    return
  if (activeModal.value) {
    if (event.code === 'Escape') {
      event.preventDefault()
      closeModal()
    }
    return
  }
  if (event.code === 'Space' || event.code === 'ArrowDown') {
    event.preventDefault()
    if (game.value.status === 'ready') primaryAction()
    else shoot()
  } else if (event.code === 'Enter') {
    if (game.value.status === 'playing' && game.value.goalReached) {
      event.preventDefault()
      goToShop()
    }
  } else if (event.code === 'KeyP' || event.code === 'Escape') {
    event.preventDefault()
    if (event.code === 'Escape') {
      if (fullscreen.value) fullscreen.value = false
      else void router.push('/arcade')
    } else togglePause()
  } else if (event.code === 'KeyF') {
    event.preventDefault()
    fullscreen.value = !fullscreen.value
  } else if (event.code === 'KeyE') {
    event.preventDefault()
    useBomb()
  } else if (event.code === 'Digit1' || event.code === 'Numpad1') {
    event.preventDefault()
    useTonic()
  } else if (event.code === 'Digit2' || event.code === 'Numpad2') {
    event.preventDefault()
    useFreeze()
  }
}

function onVisibilityChange() {
  if (document.hidden && game.value.status === 'playing') {
    game.value.status = 'paused'
    triggerRef(game)
    announcement.value = t('arcade.autoPaused')
  }
  previousTime = 0
}

function toggleSound() {
  soundEnabled.value = !soundEnabled.value
  if (soundEnabled.value) {
    ensureAudio()
    playTone(560, 0.08, 'sine')
  }
}

function playTone(
  frequency: number,
  duration: number,
  type: 'sine' | 'triangle' | 'sawtooth' | 'square' = 'sine',
  delay = 0,
  volume = 0.055,
) {
  if (!soundEnabled.value || !audio || audio.state !== 'running') return
  const start = audio.currentTime + delay
  const oscillator = audio.createOscillator()
  const gain = audio.createGain()
  oscillator.type = type
  oscillator.frequency.value = frequency
  gain.gain.setValueAtTime(volume, start)
  gain.gain.exponentialRampToValueAtTime(0.001, start + duration)
  oscillator.connect(gain)
  gain.connect(audio.destination)
  oscillator.start(start)
  oscillator.stop(start + duration)
  oscillator.onended = () => {
    oscillator.disconnect()
    gain.disconnect()
  }
}

function playExplosion() {
  playTone(115, 0.2, 'sawtooth', 0, 0.08)
  playTone(68, 0.28, 'triangle', 0.03, 0.09)
}

function playGoalFanfare() {
  playTone(523.25, 0.09, 'triangle', 0)
  playTone(659.25, 0.09, 'triangle', 0.08)
  playTone(783.99, 0.09, 'triangle', 0.16)
  playTone(1046.5, 0.22, 'triangle', 0.24)
}

function handleEngineEvents(oldScore: number) {
  const s = game.value
  const ev = s.lastEvent
  if (ev) {
    if (ev.type === 'explosion') {
      playExplosion()
      announcement.value = t('arcade.exploded')
    } else if (ev.type === 'bag') {
      playTone(523, 0.08, 'triangle')
      playTone(659, 0.08, 'triangle', 0.07)
      playTone(784, 0.14, 'triangle', 0.14)
      announcement.value = t('arcade.bagOpened', { detail: ev.detail ?? '' })
    } else if (ev.type === 'goalReached') {
      playGoalFanfare()
      announcement.value = t('arcade.goalReachedSpeak')
    } else if (ev.type === 'grab') {
      const heavy =
        ev.detail === 'rock' ||
        ev.detail === 'smallRock' ||
        ev.detail === 'boulder' ||
        ev.detail === 'giant'
      playTone(
        heavy ? 160 : 390,
        heavy ? 0.09 : 0.06,
        heavy ? 'sawtooth' : 'triangle',
      )
    }
    s.lastEvent = null
  }
  if (s.score !== oldScore) {
    best.value = Math.max(best.value, s.total)
    const pitch = 640 + Math.min(4, Math.max(0, s.combo - 1)) * 75
    playTone(pitch, 0.07, 'sine')
    playTone(pitch * 1.25, 0.12, 'triangle', 0.05)
    announcement.value = t('arcade.collected', {
      n: s.score - oldScore,
      total: s.score,
    })
  }
  if (
    s.status === 'playing' &&
    s.freezeRemaining <= 0 &&
    s.remaining <= 10 &&
    s.remaining > 0
  ) {
    const sec = Math.ceil(s.remaining)
    if (sec !== lastCountdownSec) {
      lastCountdownSec = sec
      playTone(440, 0.04, 'square', 0, 0.025)
    }
  } else {
    lastCountdownSec = -1
  }
}

function frame(time: number) {
  const dt = previousTime ? (time - previousTime) / 1000 : 0
  previousTime = time
  const oldScore = game.value.score
  const oldStatus = game.value.status
  advance(game.value, dt)
  handleEngineEvents(oldScore)
  if (game.value.status !== oldStatus) {
    persistCheckpoint()
    if (['won', 'lost', 'complete'].includes(game.value.status)) {
      records.record({
        id: roundId,
        game: 'miner',
        score: game.value.total,
        won: game.value.status === 'complete',
      })
    }
    announcement.value = `${t(`arcade.overlays.${game.value.status}.title`)}. ${t('arcade.result', { n: game.value.score })}`
  }
  if (
    time - lastUIUpdate > 80 ||
    game.value.score !== oldScore ||
    game.value.status !== oldStatus
  ) {
    triggerRef(game)
    lastUIUpdate = time
  }
  if (context && !document.hidden) {
    drawGame(context, game.value, { dark, reducedMotion, time: time / 1000 })
  }
  animationFrame = requestAnimationFrame(frame)
}

function onMotionChange(event: MediaQueryListEvent) {
  reducedMotion = event.matches
}

onMounted(() => {
  loadArtwork()
  context = canvas.value?.getContext('2d') ?? null
  if (canvas.value && context) {
    const scale = Math.min(window.devicePixelRatio || 1, 2)
    canvas.value.width = WORLD.width * scale
    canvas.value.height = WORLD.height * scale
    context.scale(scale, scale)
  }
  dark = document.documentElement.classList.contains('dark')
  themeObserver = new MutationObserver(() => {
    dark = document.documentElement.classList.contains('dark')
  })
  themeObserver.observe(document.documentElement, {
    attributes: true,
    attributeFilter: ['class'],
  })
  motionPreference = window.matchMedia('(prefers-reduced-motion: reduce)')
  reducedMotion = motionPreference.matches
  motionPreference.addEventListener('change', onMotionChange)
  document.addEventListener('visibilitychange', onVisibilityChange)
  animationFrame = requestAnimationFrame(frame)
})

onBeforeUnmount(() => {
  if (game.value.score > 0)
    records.record({
      id: roundId,
      game: 'miner',
      score: game.value.total,
      won: game.value.status === 'complete',
    })
  cancelAnimationFrame(animationFrame)
  themeObserver?.disconnect()
  motionPreference?.removeEventListener('change', onMotionChange)
  document.removeEventListener('visibilitychange', onVisibilityChange)
  if (audio) void audio.close().catch(() => {})
})
</script>

<style scoped>
.miner-viewport {
  width: 100%;
  height: 100%;
  display: flex;
  align-items: center;
  justify-content: center;
  background: radial-gradient(circle at 50% 35%, #0d272c 0%, #050f12 72%, #020709 100%);
  color: #f4ead0;
  overflow: hidden;
  border-radius: 14px;
}
.miner-viewport.fullscreen {
  position: fixed;
  inset: 0;
  z-index: 60;
  border-radius: 0;
}
.game-area {
  position: relative;
  width: 100%;
  height: 100%;
  display: flex;
  align-items: center;
  justify-content: center;
  overflow: hidden;
  outline: none;
}
.mine-canvas {
  width: 100%;
  height: 100%;
  object-fit: contain;
  display: block;
  cursor: crosshair;
  touch-action: manipulation;
}
button {
  cursor: pointer;
  transition: background 0.16s, transform 0.16s, border-color 0.16s;
  touch-action: manipulation;
}
button:disabled {
  opacity: 0.4;
  cursor: not-allowed;
}
button:focus-visible,
.game-area:focus-visible {
  outline: 2px solid #2dd4bf;
  outline-offset: -2px;
}

/* Floating Top HUD */
.hud-bar {
  position: absolute;
  inset: 10px 12px auto;
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 10px;
  pointer-events: none;
  z-index: 3;
}
.hud-left,
.hud-right,
.hud-center {
  display: flex;
  flex-direction: column;
  gap: 6px;
}
.hud-center {
  align-items: center;
}
.hud-right {
  align-items: flex-end;
}
.hud-nav,
.hud-metrics,
.hud-actions {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 6px;
  pointer-events: auto;
}
.hud-icon-btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 5px;
  min-width: 34px;
  height: 34px;
  padding: 0 8px;
  border-radius: 9px;
  border: 1px solid #d4af6455;
  background: #071d22d1;
  color: #f4e6c2;
  font-size: 11px;
  font-weight: 600;
  text-decoration: none;
  backdrop-filter: blur(6px);
}
.hud-icon-btn:hover:enabled {
  background: #12373e;
  border-color: #f3c867aa;
}
.stage-pill {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  padding: 6px 10px;
  border-radius: 9px;
  background: #071d22d1;
  border: 1px solid #d4af6444;
  font-size: 12px;
  font-weight: 700;
  color: #ffe9b5;
  backdrop-filter: blur(6px);
}
.boss-chip {
  padding: 2px 6px;
  border-radius: 5px;
  background: #992e18;
  color: #ffe5bc;
  font-size: 10px;
}
.best-mini {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  padding: 6px 9px;
  border-radius: 9px;
  background: #071d22c4;
  border: 1px solid #d4af6433;
  color: #ffd672;
  font: 700 11px ui-monospace, monospace;
}
.metric-pill {
  background: #071c21cf;
  border: 1px solid #d4af6444;
  border-radius: 9px;
  padding: 5px 10px;
  min-width: 66px;
  backdrop-filter: blur(6px);
}
.metric-pill.reached {
  border-color: #34d399aa;
  background: #0b2d26d8;
}
.metric-pill span {
  display: block;
  font-size: 9px;
  color: #b7d2cc;
  font-weight: 650;
}
.metric-pill strong {
  display: flex;
  align-items: baseline;
  gap: 3px;
  font: 800 clamp(14px, 1.5vw, 19px) ui-monospace, monospace;
  color: #fff3d2;
}
.metric-pill small {
  font-size: 10px;
  opacity: 0.85;
}
.metric-pill.gem strong {
  color: #67f3d4;
}
.metric-pill.coins strong {
  color: #ffd970;
}
.metric-pill.combo {
  border-color: #46eacb88;
  background: #0c3b34db;
}
.metric-pill.combo strong {
  color: #6df5c7;
}
.goal-check {
  font-style: normal;
  color: #5eead4;
  font-size: 13px;
}
.seam-pill {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  padding: 5px 11px;
  border-radius: 999px;
  background: #071d22c9;
  border: 1px solid #d4af6444;
  font-size: 11px;
  color: #f6ce74;
  backdrop-filter: blur(6px);
}
.seam-pill b {
  color: #9ce0d4;
  font-weight: 650;
}
.active-buffs {
  display: inline-flex;
  flex-wrap: wrap;
  gap: 5px;
}
.buff-pill {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  padding: 2px 7px;
  border-radius: 999px;
  background: #14463ccc;
  border: 1px solid #4ade8044;
  color: #bbf7d0;
  font-size: 10px;
  font-weight: 700;
}
.buff-pill.turbo {
  background: #5a3c12cc;
  border-color: #fbbf2455;
  color: #ffe28a;
}
.cashout-button {
  pointer-events: auto;
  display: inline-flex;
  align-items: center;
  gap: 6px;
  padding: 6px 13px;
  border-radius: 999px;
  border: 1px solid #ffe49c;
  background: linear-gradient(180deg, #f8cc58, #d49422);
  color: #2d1b06;
  font-size: 12px;
  font-weight: 800;
  box-shadow: 0 4px 16px #f3ba3f66;
}
.cashout-button kbd {
  padding: 1px 5px;
  border-radius: 4px;
  background: #3a260a33;
  font: 700 10px ui-monospace, monospace;
}
.timer-pill {
  background: #071c21cf;
  border: 1px solid #d4af6455;
  border-radius: 10px;
  padding: 5px 12px;
  text-align: right;
  backdrop-filter: blur(6px);
}
.timer-pill span {
  display: block;
  font-size: 9px;
  color: #b7d2cc;
}
.timer-pill strong {
  display: flex;
  align-items: center;
  justify-content: flex-end;
  gap: 4px;
  font: 800 clamp(16px, 1.8vw, 22px) ui-monospace, monospace;
  color: #fff3d2;
}
.timer-pill.urgent {
  border-color: #ef4444aa;
  background: #3b1012d9;
}
.timer-pill.urgent strong {
  color: #ff9c87;
}
.timer-pill.frozen {
  border-color: #6be8ffaa;
  background: #0b2d3ed9;
}
.timer-pill.frozen strong {
  color: #9bf3ff;
}

/* Floating Bottom Action Dock */
.hud-dock {
  position: absolute;
  left: 50%;
  bottom: 10px;
  transform: translateX(-50%);
  width: min(740px, calc(100% - 20px));
  background: #071b20d6;
  border: 1px solid #d4af6455;
  border-radius: 14px;
  overflow: hidden;
  box-shadow: 0 12px 32px #0000007a;
  backdrop-filter: blur(8px);
  z-index: 3;
}
.dock-progress {
  height: 4px;
  background: #041013;
}
.dock-progress > div {
  height: 100%;
  background: linear-gradient(90deg, #3ba276, #f5c758);
  transition: width 0.25s;
}
.dock-progress > div.reached {
  background: linear-gradient(90deg, #34d399, #a7f3d0);
}
.dock-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  padding: 7px 10px;
}
.gear-summary {
  font-size: 11px;
  color: #95bab4;
  white-space: nowrap;
}
.dock-tools {
  display: flex;
  align-items: center;
  gap: 7px;
  margin-left: auto;
}
.item-slot {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  min-height: 38px;
  padding: 4px 9px;
  border-radius: 8px;
  border: 1px solid #d4af6444;
  background: #102b30;
  color: #f3e6c8;
  font-size: 11px;
}
.item-slot:hover:enabled {
  background: #194047;
  border-color: #f3c86788;
}
.item-slot kbd,
.launch-kbd {
  padding: 1px 5px;
  border-radius: 4px;
  background: #07171a;
  border: 1px solid #d4af6444;
  color: #f5cd74;
  font: 700 10px ui-monospace, monospace;
}
.launch-kbd {
  background: #472e0a33;
  color: #3a2304;
  border-color: #7c521044;
}
.item-slot img {
  width: 20px;
  height: 20px;
  object-fit: contain;
}
.item-slot b {
  font: 700 11px ui-monospace, monospace;
  color: #ffd978;
}
.primary-button {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 7px;
  min-height: 38px;
  padding: 8px 15px;
  border: 1px solid #e0a63b;
  border-radius: 9px;
  background: linear-gradient(180deg, #f8ca59, #dda02a);
  color: #2f1e08;
  font-weight: 800;
  font-size: 13px;
  box-shadow: 0 3px 0 #9f6d14;
}
.primary-button:hover:enabled {
  filter: brightness(1.06);
}
.primary-button:active:enabled {
  transform: translateY(2px);
  box-shadow: 0 1px 0 #9f6d14;
}
.launch-button {
  min-width: 132px;
}
.game-announcement {
  position: absolute;
  width: 1px;
  height: 1px;
  overflow: hidden;
  clip-path: inset(50%);
  white-space: nowrap;
}

/* In-game Overlays & Modals */
.game-overlay {
  position: absolute;
  inset: 0;
  display: flex;
  justify-content: center;
  align-items: center;
  z-index: 4;
  background: #031317ab;
  padding: 16px;
}
.overlay-card {
  max-height: calc(100% - 16px);
  overflow-y: auto;
  width: min(400px, 100%);
  padding: 22px;
  background: #0b2628f5;
  color: #f4eedb;
  border: 1px solid #c9a15a88;
  border-radius: 16px;
  box-shadow:
    0 24px 64px #001116bd,
    inset 0 1px 0 #f6d58f33;
  backdrop-filter: blur(10px);
}
.overlay-card.has-shop,
.overlay-card.wide-modal {
  width: min(760px, 100%);
  padding: 18px 22px;
}
.modal-head,
.won-header {
  display: flex;
  flex-wrap: wrap;
  justify-content: space-between;
  align-items: center;
  gap: 10px;
}
.modal-sub {
  margin: 8px 0 12px;
  font-size: 12px;
  color: #a4c7c1;
}
.modal-foot,
.won-footer {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  margin-top: 14px;
}
.modal-foot small {
  color: #9ec2bc;
  font-size: 11px;
}
.won-stats {
  display: flex;
  align-items: center;
  gap: 10px;
}
.allclear-pill {
  padding: 4px 8px;
  border-radius: 6px;
  background: #14532d;
  border: 1px solid #4ade8066;
  color: #bbf7d0;
  font-size: 11px;
  font-weight: 700;
}
.overlay-emblem {
  width: 54px;
  height: 54px;
  display: grid;
  place-items: center;
  margin-bottom: 10px;
  background: #1d4e4466;
  border: 1px solid #c9a15a55;
  border-radius: 14px;
}
.overlay-emblem img {
  width: 40px;
  height: 40px;
  object-fit: contain;
}
.overlay-kicker {
  color: #f3cc73;
  font: 700 10px ui-monospace, monospace;
  letter-spacing: 2px;
}
.overlay-card h3 {
  margin: 6px 0;
  font-weight: 800;
  font-size: 23px;
}
.overlay-card p {
  font-size: 13px;
  line-height: 1.65;
  opacity: 0.88;
}
.overlay-start {
  margin: 14px auto 8px;
  width: 100%;
}
.has-shop .overlay-start {
  width: auto;
  min-width: 190px;
  margin: 0;
}
.overlay-footnote {
  font-size: 11px !important;
  opacity: 0.72 !important;
  line-height: 1.5 !important;
  margin: 0;
}
.result-score {
  display: flex;
  flex-direction: column;
  text-align: right;
}
.result-score.left {
  text-align: left;
  margin-top: 8px;
}
.result-score strong {
  font: 800 28px ui-monospace, monospace;
  color: #ffd970;
}
.result-score span {
  font-size: 11px;
  opacity: 0.72;
}
.supply-shop {
  margin-top: 10px;
  padding: 12px;
  border: 1px solid #c9a15a55;
  border-radius: 12px;
  background: #071a1c99;
}
.shop-header {
  display: flex;
  flex-wrap: wrap;
  justify-content: space-between;
  align-items: center;
  gap: 8px;
  margin-bottom: 10px;
  font-size: 12px;
}
.shop-header strong {
  color: #ffe39a;
  font-size: 13px;
}
.shop-balance {
  color: #a9d0c8;
  font-weight: 600;
}
.shop-showcase {
  display: grid;
  grid-template-columns: repeat(5, minmax(0, 1fr));
  gap: 8px;
}
.shop-card {
  position: relative;
  display: flex;
  flex-direction: column;
  align-items: center;
  text-align: center;
  gap: 5px;
  padding: 10px 8px;
  border-radius: 10px;
  border: 1px solid #c9a15a44;
  background: #102f30;
  color: #f4eedb;
}
.shop-card:hover:enabled {
  border-color: #f6c964;
  background: #164042;
  transform: translateY(-2px);
}
.shop-card img {
  width: 44px;
  height: 44px;
  object-fit: contain;
}
.shop-card strong {
  font-size: 12px;
  line-height: 1.2;
}
.shop-card small {
  font-size: 10px;
  color: #b4cec8;
  line-height: 1.3;
  flex: 1;
}
.shop-price {
  margin-top: 2px;
  padding: 3px 9px;
  border-radius: 999px;
  background: #d99d292e;
  border: 1px solid #efc05c66;
  font: 700 11px ui-monospace, monospace;
  color: #ffd875;
}
.sale-badge {
  position: absolute;
  top: 6px;
  right: 6px;
  padding: 1px 5px;
  border-radius: 4px;
  background: #dc2626;
  color: #fff;
  font-size: 9px;
  font-weight: 800;
}
.upgrade-picker {
  margin: 10px 0 0;
  border: 0;
  padding: 0;
}
.upgrade-picker legend {
  margin-bottom: 6px;
  font-weight: 700;
  font-size: 12px;
  color: #ffe39a;
}
.upgrade-row {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 8px;
}
.upgrade-picker label {
  display: flex;
  gap: 8px;
  align-items: center;
  border: 1px solid #c9a15a55;
  border-radius: 9px;
  padding: 8px 10px;
  cursor: pointer;
  background: #0e2c2e;
}
.upgrade-picker label.selected {
  border-color: #f3c867;
  background: #1f4d43;
}
.upgrade-picker label.capped {
  opacity: 0.45;
  cursor: default;
}
.upgrade-picker label span {
  display: grid;
  gap: 2px;
}
.upgrade-picker strong {
  font-size: 12px;
}
.upgrade-picker small {
  font-size: 10px;
  color: #b8c9bc;
}
.upgrade-picker input {
  accent-color: #edcb81;
}
.run-total {
  text-align: right;
}
.run-total span {
  display: block;
  font-size: 10px;
  color: #9dc2bc;
}
.run-total strong {
  font: 800 18px ui-monospace, monospace;
  color: #ffd875;
}
.chapter-strip {
  display: grid;
  grid-template-columns: repeat(5, minmax(0, 1fr));
  gap: 8px;
  list-style: none;
  padding: 0;
  margin: 0;
}
.chapter-strip li {
  display: flex;
  flex-direction: column;
  gap: 2px;
  padding: 8px 10px;
  border-radius: 9px;
  border: 1px solid #c9a15a2d;
  background: #07191c;
  color: #8eb0aa;
  font-size: 11px;
}
.chapter-strip li b {
  font-family: ui-monospace, monospace;
  font-size: 13px;
}
.chapter-strip li.current {
  border-color: #f3c867;
  background: #2b2615;
  color: #ffe7a6;
}
.chapter-strip li.cleared {
  border-color: #34d39955;
  background: #0e2e27;
  color: #9bf2d1;
}
.guide-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 10px 14px;
  margin-top: 12px;
}
.ore-guide-row {
  display: flex;
  align-items: center;
  gap: 9px;
  padding: 6px 8px;
  border-radius: 8px;
  background: #081c1f;
  border: 1px solid #c9a15a24;
}
.ore-art {
  width: 34px;
  height: 34px;
  object-fit: contain;
  flex-shrink: 0;
}
.ore-guide-row strong {
  display: block;
  font-size: 12px;
  color: #f5ebd2;
}
.ore-guide-row div > span {
  display: block;
  font-size: 10px;
  color: #93b3ad;
}
.ore-guide-row b {
  margin-left: auto;
  font: 700 11px ui-monospace, monospace;
  color: #f6c96c;
}
.ore-guide-row .gem-value {
  color: #5eead4;
}
.ore-guide-row .danger-value {
  color: #fb7185;
}
.how-grid {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 14px;
  margin: 12px 0;
}
.how-step {
  display: flex;
  gap: 9px;
  padding: 10px;
  border-radius: 10px;
  background: #081c1f;
  border: 1px solid #c9a15a28;
}
.how-number {
  font: 700 18px ui-monospace, monospace;
  color: #eab855;
}
.how-step h4 {
  font-size: 12px;
  margin: 0 0 4px;
  color: #f8ebd0;
}
.how-step p {
  font-size: 11px;
  line-height: 1.5;
  color: #9bbcb6;
  margin: 0;
}
.notice-box {
  display: flex;
  align-items: flex-start;
  gap: 9px;
  padding: 10px 12px;
  border-radius: 10px;
  background: #07191c;
  border: 1px solid #c9a15a2d;
  color: #97bab4;
}
.notice-box strong {
  display: block;
  font-size: 12px;
  color: #e6f2ea;
  margin-bottom: 2px;
}
.notice-box p {
  font-size: 11px;
  margin: 0;
}

@media (max-width: 900px) {
  .hud-center {
    display: none;
  }
  .shop-showcase {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
  .upgrade-row,
  .how-grid,
  .guide-grid {
    grid-template-columns: 1fr;
  }
  .gear-summary {
    display: none;
  }
}
@media (max-width: 640px) {
  .hud-bar {
    inset: 6px 8px auto;
  }
  .best-mini,
  .hud-icon-btn.labelled span {
    display: none;
  }
  .metric-pill {
    padding: 3px 7px;
    min-width: auto;
  }
  .metric-pill strong {
    font-size: 13px;
  }
  .hud-dock {
    bottom: 6px;
    width: calc(100% - 12px);
  }
  .dock-row {
    padding: 5px 6px;
  }
  .dock-tools {
    width: 100%;
  }
  .item-slot {
    flex: 1;
    justify-content: center;
    padding: 4px 6px;
  }
  .item-slot span,
  .item-slot kbd,
  .launch-kbd {
    display: none;
  }
  .launch-button {
    min-width: 84px;
  }
  .shop-showcase {
    grid-template-columns: 1fr;
  }
  .chapter-strip {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
}
@media (prefers-reduced-motion: reduce) {
  *,
  *::before,
  *::after {
    transition: none !important;
  }
}
</style>
