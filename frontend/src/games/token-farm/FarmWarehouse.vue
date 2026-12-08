<template>
  <section class="farm-warehouse" aria-label="仓库收成">
    <div class="warehouse-summary">
      <div class="warehouse-stock"><Icon name="inbox" size="md" /><span><strong>{{ totalCount.toLocaleString() }}<small>份收成</small></strong><small>{{ stockedKinds }} 种作物</small></span></div>
      <div class="warehouse-value"><span>预计总价</span><strong>{{ totalValue.toLocaleString() }}<small>金币</small></strong></div>
    </div>
    <div class="warehouse-toolbar">
      <nav class="warehouse-categories" aria-label="仓库分类"><button v-for="item in CROP_CATEGORIES" :key="item.id" :aria-pressed="category === item.id" @click="category = item.id">{{ item.name }}</button></nav>
      <label class="warehouse-stock-filter"><input v-model="stockOnly" type="checkbox" />只看有货</label>
    </div>
    <div class="warehouse-scroll" tabindex="0" aria-label="仓库物品">
      <div v-if="visibleItems.length" class="warehouse-list">
        <article v-for="item in visibleItems" :key="item.id" class="warehouse-item" :class="{ empty: !item.count, special: item.special }" :data-crop="item.id">
          <div class="warehouse-item-heading"><img :src="`/games/token-farm/${item.id}.webp`" alt="" width="64" height="64" draggable="false" /><div><h3>{{ item.name }}</h3><p>库存 <strong>{{ item.count.toLocaleString() }}</strong> 份</p></div></div>
          <div class="warehouse-unit-price"><span>每份 <b>{{ item.price }}</b> 金币</span><small v-if="item.special" class="warehouse-special">今日 +25%</small></div>
          <button :disabled="loading || !item.count" :aria-label="`出售全部${item.name}`" @click="$emit('sell', item.id)"><span>{{ item.count ? '出售全部' : '暂无库存' }}</span><strong v-if="item.count">+{{ item.value.toLocaleString() }}<small>金币</small></strong></button>
        </article>
      </div>
      <div v-else class="warehouse-empty"><Icon name="inbox" size="lg" /><strong>这里还没有收成</strong><button @click="category = 'all'; stockOnly = false">查看全部作物</button></div>
    </div>
  </section>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import Icon from '@/components/icons/Icon.vue'
import { CROPS, CROP_CATEGORIES, cropSellPrice, marketSpecial, type CropCategory, type CropId, type Farm } from './engine'

const props = defineProps<{ farm: Farm; loading: boolean }>()
defineEmits<{ sell: [crop: CropId] }>()
const category = ref<CropCategory>('all'), stockOnly = ref(false)
const items = computed(() => {
  const special = marketSpecial(props.farm).id
  return CROPS.map(crop => {
    const count = props.farm.inventory[crop.id], price = cropSellPrice(props.farm, crop.id)
    return { ...crop, count, price, value: Math.round(count * price), special: crop.id === special }
  })
})
const totalCount = computed(() => items.value.reduce((sum, item) => sum + item.count, 0))
const totalValue = computed(() => items.value.reduce((sum, item) => sum + item.value, 0))
const stockedKinds = computed(() => items.value.filter(item => item.count > 0).length)
const visibleItems = computed(() => items.value.filter(item => (category.value === 'all' || item.category === category.value) && (!stockOnly.value || item.count > 0)))
</script>

<style scoped>
.farm-warehouse{display:flex;flex-direction:column;flex:1;min-height:0;overflow:hidden;color:#405b40}.farm-warehouse *{box-sizing:border-box}.farm-warehouse button{font:inherit;cursor:pointer;transition:background .18s,border-color .18s}.farm-warehouse button:focus-visible,.warehouse-scroll:focus-visible,.warehouse-stock-filter input:focus-visible{outline:2px solid #b88c45;outline-offset:3px}
.warehouse-summary{display:flex;align-items:center;justify-content:space-between;flex:none;gap:16px;margin:14px 24px 0;padding:10px 16px;border:1px solid #e2e7d7;border-radius:13px;background:#f0f3e7}
.warehouse-stock{display:flex;align-items:center;gap:12px}.warehouse-stock>svg{width:22px;height:22px;color:#789164}.warehouse-stock>span{display:grid;gap:3px}.warehouse-stock strong{font-size:20px;line-height:1.2;font-weight:600;font-variant-numeric:tabular-nums}.warehouse-stock strong small{margin-left:6px;color:#65775d;font-size:11px;font-weight:400}.warehouse-stock>span>small{font-size:11px;color:#7a896c}
.warehouse-value{display:grid;gap:4px;text-align:right}.warehouse-value>span{font-size:11px;color:#7a896c}.warehouse-value strong{color:#a57c35;font-size:20px;font-weight:600;line-height:1.2;font-variant-numeric:tabular-nums}.warehouse-value strong small{margin-left:5px;font-size:11px;font-weight:400}
.warehouse-toolbar{display:flex;justify-content:space-between;align-items:center;flex:none;gap:12px;padding:10px 24px}
.warehouse-categories{display:flex;gap:4px}.warehouse-categories button{min-height:36px;padding:6px 14px;border:1px solid transparent;border-radius:9px;background:transparent;color:#7b896e;font-size:12px;white-space:nowrap}.warehouse-categories button:hover{background:#f0f3e6}.warehouse-categories button[aria-pressed=true]{background:#e8eedc;border-color:#cbd8b7;color:#506e40;font-weight:600}
.warehouse-stock-filter{display:flex;align-items:center;gap:6px;min-height:36px;color:#718166;font-size:11px;white-space:nowrap;cursor:pointer}.warehouse-stock-filter input{width:14px;height:14px;margin:0;accent-color:#668651;cursor:pointer}
.warehouse-scroll{flex:1;min-height:0;overflow-y:auto;overscroll-behavior:contain;scrollbar-width:thin;scrollbar-color:#c8d1bb transparent;padding:0 24px 20px;scroll-padding:12px;outline:none}
.warehouse-list{display:grid;grid-template-columns:repeat(4,minmax(0,1fr));gap:12px}
.warehouse-item{display:flex;flex-direction:column;min-width:0;gap:10px;padding:12px;border:1px solid #e4e7d9;border-radius:13px;background:#fffef8}.warehouse-item.special{border-color:#dfcc9d;background:#fffaf0}
.warehouse-item-heading{display:flex;align-items:center;gap:9px;min-width:0}.warehouse-item-heading img{flex:none;width:48px;height:48px;object-fit:contain}.warehouse-item-heading>div{min-width:0}.warehouse-item h3{margin:0 0 7px;color:#3f5940;font-size:13px;font-weight:600;white-space:nowrap}.warehouse-item-heading p{margin:0;color:#7d8b71;font-size:10px;white-space:nowrap}.warehouse-item-heading p strong{font-size:13px;font-weight:600;color:#59734b;font-variant-numeric:tabular-nums}
.warehouse-unit-price{display:flex;align-items:center;justify-content:space-between;flex-wrap:wrap;gap:5px;min-height:16px;color:#7c886f;font-size:10px}.warehouse-unit-price b{font-weight:500;color:#657958}.warehouse-special{padding:3px 5px;border-radius:5px;background:#f5e8c8;color:#a17a36;font-size:9px;line-height:1;white-space:nowrap}
.warehouse-item>button{display:flex;align-items:center;justify-content:space-between;flex-wrap:wrap;gap:3px;min-height:38px;width:100%;margin-top:auto;padding:7px 9px;border:1px solid #d4dfc2;border-radius:8px;background:#edf2e2;color:#557146;font-size:11px}.warehouse-item>button:hover:not(:disabled){background:#e2ebd3;border-color:#baca9f}.warehouse-item>button strong{font-size:12px;font-weight:600;font-variant-numeric:tabular-nums}.warehouse-item>button small{margin-left:3px;font-size:9px;font-weight:400}.warehouse-item>button:disabled{justify-content:center;border-color:#e6e8de;background:#f4f4ed;color:#9aa38f;cursor:default}
.warehouse-item.empty{background:#fafaf3}.warehouse-item.empty img{opacity:.5;filter:grayscale(.4)}
.warehouse-empty{display:flex;flex-direction:column;align-items:center;justify-content:center;gap:14px;min-height:220px;height:100%;color:#8a977c}.warehouse-empty>svg{color:#a1b08f}.warehouse-empty strong{font-size:14px;font-weight:500}.warehouse-empty button{min-height:40px;padding:8px 16px;border:1px solid #d8e0ca;border-radius:9px;background:#edf2e2;color:#5e784e;font-size:12px}
@media(max-width:760px){.warehouse-list{grid-template-columns:repeat(3,minmax(0,1fr))}}
@media(max-width:520px){
  .warehouse-summary{margin:12px 14px 0;padding:11px 12px;gap:10px}.warehouse-stock{gap:8px}.warehouse-stock strong,.warehouse-value strong{font-size:18px}.warehouse-stock>svg{width:19px;height:19px}.warehouse-stock strong small{font-size:10px}
  .warehouse-toolbar{padding:8px 14px;gap:4px}.warehouse-categories{gap:1px}.warehouse-categories button{min-height:44px;padding:6px 9px;font-size:11px}.warehouse-stock-filter{min-height:44px;font-size:10px;gap:4px}
  .warehouse-scroll{padding:0 14px 14px}.warehouse-list{grid-template-columns:repeat(2,minmax(0,1fr));gap:9px}.warehouse-item{padding:10px;gap:10px;border-radius:11px}.warehouse-item-heading{gap:7px}.warehouse-item-heading img{width:42px;height:46px}.warehouse-item h3{font-size:12px}.warehouse-item-heading p{font-size:9px}.warehouse-item-heading p strong{font-size:12px}.warehouse-item>button{min-height:44px;padding:6px;font-size:10px}.warehouse-item>button strong{font-size:11px}.warehouse-item>button small{font-size:8px}
}
@media(max-height:500px){.warehouse-summary{margin-top:8px;padding:8px 12px}.warehouse-toolbar{padding-top:6px;padding-bottom:6px}}
@media(prefers-reduced-motion:reduce){.farm-warehouse button{transition:none}}
</style>
