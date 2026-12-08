<template>
  <section ref="surface" class="farm-business" :aria-label="titles[tab]">
    <nav class="business-tabs" aria-label="农场经营分区"><button v-for="item in tabs" :key="item.id" :aria-current="tab === item.id ? 'page' : undefined" :class="{ active: tab === item.id }" @click="$emit('navigate', item.id)"><Icon :name="item.icon" size="sm" />{{ item.name }}<span v-if="item.id === 'workshop' && farm.jobs.length">{{ farm.jobs.length }}</span></button></nav>
    <template v-if="tab === 'collection'">
      <div class="collection-overview">
        <span><b>{{ discovered }}</b> / {{ CROPS.length }} <small>已收获品种</small></span>
        <span><b>{{ mastered }}</b><small>三星收藏</small></span>
        <button :aria-pressed="collectionStatus === 'ready'" @click="showReady"><Icon name="gift" size="sm" /><b>{{ claimable }}</b> 项可领取</button>
      </div>
      <div class="collection-toolbar">
        <div class="catalog-search-row"><label class="catalog-search"><Icon name="search" size="sm" /><input v-model="search" type="search" placeholder="找一种作物…" aria-label="搜索收藏作物" /></label><select v-model="collectionStatus" aria-label="收藏状态"><option value="all">全部状态</option><option value="ready">可领取奖励</option><option value="growing">继续收集</option><option value="complete">三星已完成</option></select></div>
        <nav class="catalog-categories" aria-label="收藏分类"><button v-for="category in CROP_CATEGORIES" :key="category.id" :aria-pressed="collectionCategory === category.id" @click="collectionCategory = category.id">{{ category.name }}</button><span>{{ filteredCollection.length }} 种</span></nav>
      </div>
      <div v-if="filteredCollection.length" class="collection-grid">
        <article v-for="crop in filteredCollection" :key="crop.id" :data-collection="crop.id" :class="{ claimable: canClaim(crop.id), mastered: farm.collectionClaims[crop.id] === 3 }">
          <div class="collection-card-top"><span class="crop-category">{{ categoryName(crop.category) }}</span><span class="collection-stars" :aria-label="`已领取 ${farm.collectionClaims[crop.id]} 星，共 3 星`">{{ '★'.repeat(farm.collectionClaims[crop.id]) }}<span>{{ '☆'.repeat(3 - farm.collectionClaims[crop.id]) }}</span></span></div>
          <div class="collection-crop"><img :src="cropAsset(crop.id)" alt="" width="80" height="80" loading="lazy" /><div><h3>{{ crop.name }}</h3><p>累计亲手收获 <b>{{ farm.collection[crop.id].toLocaleString() }}</b> 份</p><small>{{ farm.collectionClaims[crop.id] === 3 ? '三段收藏，全部达成' : `下一颗星 · ${target(crop.id)} 份` }}</small></div></div>
          <progress :value="Math.min(farm.collection[crop.id], target(crop.id))" :max="target(crop.id)" :aria-label="`${crop.name}收藏进度`" />
          <div class="collection-reward"><span v-if="farm.collectionClaims[crop.id] < 3"><b>{{ 50 * (farm.collectionClaims[crop.id] + 1) }} 金币</b><small>种子 ×2 · 肥料 ×2</small></span><span v-else class="completed-label"><Icon name="check" size="sm" />收藏已完成</span><button v-if="farm.collectionClaims[crop.id] < 3" :disabled="disabled || !canClaim(crop.id)" :aria-label="`领取${crop.name}收藏奖励`" @click="$emit('collect', crop.id)">{{ canClaim(crop.id) ? '领取奖励' : `还差 ${target(crop.id) - farm.collection[crop.id]} 份` }}</button></div>
        </article>
      </div>
      <div v-else class="business-empty" role="status"><Icon name="book" size="lg" /><strong>{{ collectionStatus === 'ready' && !search ? '当前筛选下没有待领取奖励' : '没有找到符合条件的作物' }}</strong><p>试试其他分类，或继续收获积累收藏。</p><button @click="resetCollection">查看全部收藏</button></div>
      <p class="business-footnote">亲手收获计入图鉴。每种作物在 20、60、150 份时各有一档奖励，领取后点亮一颗星。</p>
    </template>

    <template v-else-if="tab === 'market'">
      <div class="business-intro"><div><h3>把丰收带到小镇</h3><p>出售收成、补充种子，也为邻居捎上一份好物。</p></div><span class="soft-badge">已完成 {{ farm.marketRound }} 份委托</span></div>
      <div class="merchant-actions"><button :disabled="disabled" @click="$emit('open', 'warehouse')"><span class="service-icon"><Icon name="inbox" size="lg" /></span><span><strong>出售收成</strong><small>包裹里有 {{ inventoryCount.toLocaleString() }} 份收成与商品</small></span><Icon name="chevronRight" size="sm" /></button><button :disabled="disabled" @click="$emit('open', 'shop')"><span class="service-icon"><Icon name="leaf" size="lg" /></span><span><strong>购买种子</strong><small>为下一季挑选蔬果与花卉</small></span><Icon name="chevronRight" size="sm" /></button></div>
      <section class="market-special" aria-label="今日加价收购"><img :src="cropAsset(special.id)" alt="" width="80" height="80" /><div><span class="eyebrow">今日加价收购 <b>+25%</b></span><h3>{{ special.name }}</h3><p>包裹中有 {{ farm.inventory[special.id] }} 份 · 加价已计入售价</p></div><div class="special-price"><strong>{{ cropSellPrice(farm, special.id) }} <small>金币 / 份</small></strong><button :disabled="disabled" @click="$emit('open', 'warehouse')">去出售 <Icon name="arrowRight" size="sm" /></button></div></section>
      <section class="market-board" aria-label="小镇委托"><div class="section-heading"><h3>小镇委托</h3><span>第 {{ String(farm.marketRound + 1).padStart(2, '0') }} 份</span></div><div class="market-order-main"><img :src="order.crop ? cropAsset(order.crop) : productAsset(order.product!)" alt="" width="100" height="100" /><div><h3>{{ order.name }}</h3><p>收购 {{ order.amount }} 份{{ order.crop ? cropFor(order.crop).name : recipeFor(order.product!).name }}</p><div class="stock-line"><span>包裹现有</span><b>{{ orderStock }} / {{ order.amount }}</b></div><progress :value="Math.min(orderStock, order.amount)" :max="order.amount" aria-label="委托备货进度" /></div><div class="order-prize"><small>完成后获得</small><strong>{{ order.coins }} <small>金币</small></strong><span>+{{ order.xp }} 经验</span></div></div><div class="order-footer"><p>{{ orderStock >= order.amount ? '货物备齐了，可以交付。' : `还需 ${order.amount - orderStock} 份，收获或加工后再来。` }}</p><button class="primary-action" :disabled="disabled || orderStock < order.amount" @click="$emit('deliver')">交付货物</button></div></section>
    </template>

    <template v-else-if="tab === 'workshop'">
      <section class="workshop-queue" aria-label="加工队列"><div class="section-heading"><div><h3>制作中的好物</h3><p>按顺序加工，完成后自动放进包裹。</p></div><span class="soft-badge">{{ farm.jobs.length }} / {{ workshopCapacity(farm) }} 个工位</span></div><ol v-if="farm.jobs.length"><li v-for="(job, i) in farm.jobs" :key="`${job.readyAt}-${i}`"><img :src="productAsset(job.product)" alt="" width="48" height="48" /><div><strong>{{ recipeFor(job.product).name }}</strong><small>{{ i === 0 ? '制作中' : '排队中' }} · {{ duration(Math.max(0, (job.readyAt - now) / 1000)) }}后完成</small></div><span>{{ String(i + 1).padStart(2, '0') }}</span></li></ol><p v-else class="queue-empty"><Icon name="sparkles" size="sm" />工位空闲，选一份配方开始制作吧。</p></section>
      <div class="section-heading recipe-heading"><h3>工坊配方 <small>{{ RECIPES.length }} 种好物</small></h3><label class="ready-filter"><input v-model="readyRecipes" type="checkbox" />只看可制作</label></div>
      <div v-if="recipes.length" class="recipe-grid"><article v-for="recipe in recipes" :key="recipe.id" :data-recipe="recipe.id"><div class="recipe-identity"><img :src="productAsset(recipe.id)" alt="" width="72" height="72" /><div><small>{{ recipe.station }}</small><h3>{{ recipe.name }}</h3><p>{{ duration(productionSeconds(farm, recipe.id)) }} · 售价 {{ recipe.price }} 金币</p></div></div><ul class="recipe-ingredients"><li v-for="(amount, crop) in recipe.ingredients" :key="crop" :class="{ missing: farm.inventory[crop] < amount! }"><span>{{ cropFor(crop).name }}</span><b>{{ farm.inventory[crop] }} / {{ amount }}</b></li></ul><button :disabled="disabled || !!recipeBlock(recipe.id)" @click="$emit('produce', recipe.id)">{{ recipeBlock(recipe.id) || '开始制作' }}</button><div class="product-stock"><span>库存 {{ farm.products[recipe.id] }} 份</span><button :disabled="disabled || !farm.products[recipe.id]" :aria-label="`出售全部${recipe.name}`" @click="$emit('sell', recipe.id)">出售全部<span v-if="farm.products[recipe.id]"> · {{ farm.products[recipe.id] * recipe.price }} 金币</span></button></div></article></div>
      <div v-else class="business-empty" role="status"><strong>暂时没有可制作的配方</strong><p>{{ farm.jobs.length >= workshopCapacity(farm) ? '工位已满，等一份商品做好再来。' : '先收集原料，或提升农场等级解锁配方。' }}</p><button @click="readyRecipes = false">查看全部配方</button></div>
    </template>

    <template v-else>
      <section class="estate-milestone" aria-label="庄园成长"><div class="section-heading"><div><span class="eyebrow">庄园成长</span><h3>{{ milestone ? `下个目标 · ${milestone.name}` : '晨光大庄园' }}</h3></div><strong>{{ farm.unlocked }} <small>/ {{ milestone?.plots ?? MAX_PLOTS }} 块地</small></strong></div><progress :value="farm.unlocked" :max="milestone?.plots ?? MAX_PLOTS" aria-label="庄园扩建进度" /><p v-if="milestone">扩建奖励 <b>{{ milestone.coins.toLocaleString() }} 金币</b> · 胡萝卜、向日葵种子各 {{ milestone.seeds }} 份</p><p v-else>菜园已全部开垦，继续打造你喜欢的庄园吧。</p></section>
      <div class="estate-services"><button class="upgrade-row" :disabled="disabled || farm.unlocked >= MAX_PLOTS" @click="$emit('expand')"><Icon name="grid" size="lg" /><span><strong>开垦新土地</strong><small>{{ farm.unlocked }} / {{ MAX_PLOTS }} 块已开垦</small></span><b>{{ farm.unlocked >= MAX_PLOTS ? '已完成' : `${unlockCost(farm).toLocaleString()} 金币` }}</b></button><button class="upgrade-row" :disabled="disabled || farm.dog || farm.coins < 400" @click="$emit('adopt')"><Icon name="shield" size="lg" /><span><strong>{{ farm.dog ? '看门狗在家' : '领养看门狗' }}</strong><small>{{ farm.dog ? '守护成熟后的收成' : farm.coins < 400 ? '金币不足，攒够 400 金币再来' : '守住成熟后的收成' }}</small></span><b>{{ farm.dog ? '守护中' : '400 金币' }}</b></button></div>
      <div class="section-heading estate-section-heading"><div><h3>田间喷灌</h3><p>场上 {{ coverage.units }} 台 · 待摆 {{ coverage.stored }} 台 · 已覆盖 {{ coverage.wet }} / {{ coverage.beds }} 块菜地</p><button v-if="coverage.stored" :disabled="disabled" @click="$emit('placeHead')">摆放库存喷灌器</button></div><label class="ready-filter"><input v-model="uninstalledOnly" type="checkbox" />只看未购入</label></div>
      <div v-if="irrigation.length" class="estate-panel"><article v-for="region in irrigation" :key="region.id" :data-irrigation="region.id"><span class="estate-symbol"><Icon name="droplet" size="lg" /></span><div><h3>喷灌设备 {{ region.id + 1 }}</h3><p>独占一格草地，浇灌周围 {{ SPRINKLER_RADIUS }} 格。点喷灌器查看范围。</p><small>{{ farm.irrigation[region.id] ? '可在建造中摆放、移动或收起' : `${irrigationCost(region.id).toLocaleString()} 金币 · Lv.3 解锁` }}</small></div><button :disabled="disabled || farm.irrigation[region.id] || level < 3 || farm.coins < irrigationCost(region.id)" :aria-label="`购入喷灌设备 ${region.id + 1}`" @click="$emit('irrigation', region.id)">{{ farm.irrigation[region.id] ? '已购入' : level < 3 ? '等级未到' : farm.coins < irrigationCost(region.id) ? '金币不足' : '购入' }}</button></article></div><p v-else class="inline-empty" role="status">当前可解锁的喷灌设备已全部购入。</p>
      <div class="section-heading estate-section-heading"><h3>田园装饰</h3><span>让庄园更像家</span></div><div class="estate-panel decorations"><article v-for="item in DECORATIONS" :key="item.id"><span class="estate-symbol ornament"><Icon :name="item.id === 'flowerbeds' ? 'leaf' : 'home'" size="lg" /></span><div><h3>{{ item.name }}</h3><p>{{ item.description }}</p><small v-if="item.id === 'gazebo' && farm.decorations.gazebo">凉亭 Lv.{{ farm.buildings.gazebo }} · {{ farm.buildings.gazebo === 3 ? '已满级' : '可独立升级' }}</small><small v-else>{{ item.cost }} 金币 · Lv.{{ item.level }} 解锁</small></div><button v-if="item.id === 'gazebo' && farm.decorations.gazebo" :disabled="disabled" @click="$emit('previewGazebo')">{{ farm.buildings.gazebo === 3 ? '查看外观' : '查看升级' }}</button><button v-else :disabled="disabled || farm.decorations[item.id] || level < item.level || farm.coins < item.cost" @click="$emit('decorate', item.id)">{{ farm.decorations[item.id] ? '已建成' : level < item.level ? '等级未到' : farm.coins < item.cost ? '金币不足' : '建造' }}</button></article></div>
    </template>
  </section>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import Icon from '@/components/icons/Icon.vue'
import { villageStock } from './villageStock'
import { fieldBeds, fieldHeads, reaches, SPRINKLER_RADIUS } from './irrigation'
import { CROPS, CROP_CATEGORIES, MASTERY_TARGETS, RECIPES, DECORATIONS, REGIONS, REGION_SIZE, MAX_PLOTS, levelFor, cropFor, recipeFor, marketSpecial, marketOrder, cropSellPrice, workshopCapacity, productionSeconds, nextEstateMilestone, unlockCost, irrigationCost, type Farm, type CropId, type CropCategory, type ProductId } from './engine'

type BusinessTab = 'market' | 'workshop' | 'collection' | 'estate'
const props = defineProps<{ tab: BusinessTab; farm: Farm; now: number; disabled?: boolean }>()
defineEmits<{ navigate: [tab: BusinessTab]; open: [panel: 'shop' | 'warehouse']; collect: [id: CropId]; produce: [id: ProductId]; sell: [id: ProductId]; deliver: []; irrigation: [id: number]; placeHead: []; decorate: [id: typeof DECORATIONS[number]['id']]; previewGazebo: []; expand: []; adopt: [] }>()
const surface = ref<HTMLElement | null>(null)
watch(() => props.tab, () => {
  const content = surface.value?.closest('.game-panel-content')
  if (content) content.scrollTop = 0
}, { flush: 'post' })
const titles = { market: '小镇集市', workshop: '加工工坊', collection: '种植图鉴', estate: '农场设施' }
const tabs = [{ id: 'market', name: '小镇集市', icon: 'inbox' }, { id: 'workshop', name: '加工工坊', icon: 'sparkles' }, { id: 'collection', name: '种植收藏', icon: 'book' }, { id: 'estate', name: '农场设施', icon: 'home' }] as const
const cropAsset = (id: CropId) => `/games/token-farm/${id}.webp`
const productAsset = (id: ProductId) => `/games/token-farm/products/${id}.${id === 'bouquet' ? 'svg' : 'webp'}`
const categoryName = (id: CropCategory) => CROP_CATEGORIES.find(c => c.id === id)?.name
const search = ref(''), collectionCategory = ref<CropCategory>('all')
const collectionStatus = ref<'all' | 'ready' | 'growing' | 'complete'>('all')
const target = (id: CropId) => MASTERY_TARGETS[props.farm.collectionClaims[id]] ?? 150
const canClaim = (id: CropId) => props.farm.collectionClaims[id] < 3 && props.farm.collection[id] >= target(id)
const discovered = computed(() => CROPS.filter(c => props.farm.collection[c.id] > 0).length)
const mastered = computed(() => CROPS.filter(c => props.farm.collectionClaims[c.id] === 3).length)
const claimable = computed(() => CROPS.filter(c => canClaim(c.id)).length)
const filteredCollection = computed(() => CROPS.filter(c => (collectionCategory.value === 'all' || c.category === collectionCategory.value) && c.name.includes(search.value.trim()) && (collectionStatus.value === 'all' || collectionStatus.value === 'ready' && canClaim(c.id) || collectionStatus.value === 'complete' && props.farm.collectionClaims[c.id] === 3 || collectionStatus.value === 'growing' && props.farm.collectionClaims[c.id] < 3 && !canClaim(c.id))))
function resetCollection() { search.value = ''; collectionCategory.value = 'all'; collectionStatus.value = 'all' }
function showReady() { const selected = collectionStatus.value === 'ready'; resetCollection(); collectionStatus.value = selected ? 'all' : 'ready' }
const level = computed(() => levelFor(props.farm.xp))
const inventoryCount = computed(() => [...Object.values(props.farm.inventory), ...Object.values(props.farm.products)].reduce((sum, count) => sum + count, 0))
const special = computed(() => marketSpecial(props.farm))
const order = computed(() => marketOrder(props.farm))
const orderStock = computed(() => order.value.crop ? props.farm.inventory[order.value.crop] : props.farm.products[order.value.product!])
const readyRecipes = ref(false)
function recipeBlock(id: ProductId) {
  const recipe = recipeFor(id)
  if (level.value < recipe.level) return `Lv.${recipe.level} 解锁`
  if (props.farm.jobs.length >= workshopCapacity(props.farm)) return '工位已满'
  if (Object.entries(recipe.ingredients).some(([crop, amount]) => props.farm.inventory[crop as CropId] < amount)) return '原料不足'
  return ''
}
const recipes = computed(() => RECIPES.filter(r => !readyRecipes.value || !recipeBlock(r.id)))
function duration(seconds: number) { const total = Math.ceil(seconds); return total < 60 ? `${total} 秒` : `${Math.floor(total / 60)} 分${total % 60 ? ` ${total % 60} 秒` : ''}` }
const milestone = computed(() => nextEstateMilestone(props.farm.unlocked))
const uninstalledOnly = ref(false)
const coverage = computed(() => {
  const {landSlots,layout} = props.farm
  const beds = fieldBeds(landSlots,layout), heads = fieldHeads(layout)
  return { units: heads.length, stored: villageStock(props.farm,'sprinkler',heads.length).available, wet: beds.filter(b => heads.some(h => reaches(h,b))).length, beds: beds.length }
})
const irrigation = computed(() => REGIONS.filter(r => r.id * REGION_SIZE < props.farm.unlocked && (!uninstalledOnly.value || !props.farm.irrigation[r.id])))
</script>

<style scoped src="./business.css"></style>
