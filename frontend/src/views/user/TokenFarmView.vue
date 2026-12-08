<template>
  <AppLayout immersive>
    <div class="farm-page farm-game-shell">
      <section v-if="!parkName" class="farm-entry" aria-live="polite">
        <strong>{{ reading ? '正在读取玩家资料…' : profileFailed ? '暂时无法读取玩家资料' : '先为你的 TOKEN 乐园起个名字' }}</strong>
        <p v-if="!reading">{{ profileFailed ? '农场尚未打开，你的进度没有改变。' : '这个名字会显示在农场和排行榜中，不会改变原有存档。' }}</p>
        <button v-if="profileFailed && !reading" class="farm-primary" @click="load()">重新读取</button>
        <RouterLink v-if="!reading" to="/arcade">{{ profileFailed ? '返回乐园' : '去乐园起名 →' }}</RouterLink>
      </section>
      <section v-else class="farm-stage-card" :aria-busy="loading" aria-label="农场场景">
        <div class="farm-scene farm-scene-3d" :class="{ visiting: activeNeighbor }">
          <FarmScene3D ref="sceneView" :state="sceneState" :calendar="calendar" :disabled="loading || activity !== null || panel !== null" :preview="inPreview" :build-ghost="ghost" @build-anchor="buildAnchor = $event" @build-point="(x,z,tap,id)=>editor?.point(x,z,tap,id)" :selected-building="buildingPreview?.id" :owned-buildings="farm.buildings" :expansion="!activeNeighbor && !farm.layout && farm.unlocked < MAX_PLOTS ? { cost: unlockCost(farm), level: unlockLevel(farm) } : undefined" :effect="sceneEffect" @pick="pickScenePlot" @locate="changeView" @building="startBuildingPreview" @helper="openHelper()" @activity="openActivity">
            <template #hud="{ ready, navigation, setNavigation, zoom, reset }">
              <header class="farm-hud">
                <div class="farm-hud-left">
                  <div class="farm-identity farm-hud-panel">
                    <RouterLink class="farm-back" to="/arcade" aria-label="返回 TOKEN 乐园"><Icon name="arrowLeft" size="md" /></RouterLink>
                    <div class="farmer-level">
                      <span>Lv.{{ level }}</span>
                      <div>
                        <strong>{{ activeNeighbor ? activeNeighbor.name : `${parkName}的农场` }}</strong>
                        <div class="farm-xp" role="progressbar" aria-label="农场升级进度" :aria-valuenow="Math.round(levelProgress(farm) * 100)" aria-valuemin="0" aria-valuemax="100"><i :style="{ width: `${levelProgress(farm) * 100}%` }"></i></div>
                        <small>{{ placedPlotCount }} 块菜地 · 第 {{ calendar.day }} 天</small>
                      </div>
                    </div>
                  </div>
                  <div class="farm-climate">
                    <button v-if="!inPreview && !activeNeighbor" class="farm-weather-trigger farm-hud-panel" :data-weather="currentWeather.id" :disabled="loading" aria-label="查看天气预报" title="查看天气预报" @click="openActivity('weather')">
                      <img class="farm-weather-art" :src="`/games/token-farm/weather/${skyAppearance.art}.webp`" alt="" width="40" height="40" draggable="false" />
                      <span class="farm-weather-copy"><small>天气</small><strong>{{ skyAppearance.name }}</strong></span>
                    </button>
                    <div class="farm-clock farm-hud-panel" :data-phase="calendar.phase" aria-label="农场时钟" title="农场时间">
                      <Icon :name="calendar.phase === '夜间' ? 'moon' : 'sun'" size="md" />
                      <span><strong>{{ calendar.clock }}</strong><small>{{ calendar.season.name }} · {{ calendar.phase }}</small></span>
                    </div>
                  </div>
                </div>
                <div class="farm-resources farm-hud-panel"><span class="farm-coins"><Icon name="dollar" size="sm" /><b>{{ farm.coins.toLocaleString() }}</b><small>金币</small></span></div>
                <div class="farm-hud-right">
                  <div class="farm-hud-navigation">
                    <button v-if="!inPreview && !activeNeighbor" class="farm-rank-trigger farm-hud-panel" data-action="leaderboard" :disabled="loading" aria-label="查看农场排行榜" @click="openActivity('leaderboard')"><Icon name="trophy" size="sm" /><span>排行</span></button>
                    <FarmCameraControls class="farm-hud-panel" :navigation="navigation" :disabled="!ready" @navigation="setNavigation" @zoom="zoom" @reset="reset" />
                  </div>
                  <div class="farm-header-actions farm-hud-panel">
                    <span class="save-status" :class="{ pending: saveStatus === 'pending' }"><i></i>{{ loading ? '读取中' : saveStatus === 'conflict' ? '进度已更新' : saveStatus === 'pending' ? '待同步' : saveStatus === 'saving' ? '保存中' : '已保存' }}</span>
                    <button v-if="saveStatus === 'conflict'" class="farm-small-button" @click="reloadCloud">载入云端</button>
                    <button class="farm-round-button" :aria-label="soundEnabled ? '关闭音效' : '开启音效'" @click="toggleSound"><Icon :name="soundEnabled ? 'speaker' : 'speakerOff'" size="sm" /></button>
                    <button class="farm-round-button" aria-label="玩法说明" @click="openPanel('help')"><Icon name="questionCircle" size="sm" /></button>
                  </div>
                </div>
              </header>
            </template>
          </FarmScene3D>
          <button v-if="activeNeighbor" class="return-home" @click="visit(null)"><Icon name="home" size="sm" />回我的农场</button>
          <span v-else-if="farm.dog" class="dog-sign"><Icon name="shield" size="sm" />看门狗正在守护</span>
            <FarmVillageEditor v-if="editing" ref="editor" :items="villageItems" :farm="farm" :anchor="buildAnchor" :commit="commitVillage" :arrange="arrangeVillage" @layout-preview="arrangedLayout=$event" @preview="ghost=$event" @preview-gazebo="openGazebo" @close="closeEditor" />
            <div v-else-if="!activeNeighbor" class="field-interface">

              <section v-if="fieldPanel === 'seeds'" id="farm-seed-pouch" class="field-panel field-seeds" aria-label="种子选择" @keydown.esc.stop="closeFieldPanel">
                <div class="field-panel-heading"><span><Icon name="leaf" size="sm" /><strong>我的种子袋</strong></span><button aria-label="收起种子袋" @click="closeFieldPanel"><Icon name="x" size="sm" /></button></div>
                <div class="farm-seed-bar"><p class="seed-time-preview">{{ cropFor(selectedCrop).name }} · 约 {{ maturityTime(selectedCrop) }}成熟</p><div class="seed-bar-heading"><span>选择作物</span><button @click="openPanel('shop')">种子商店 <Icon name="arrowRight" size="sm" /></button></div><nav class="crop-categories" aria-label="种子分类"><button v-for="category in CROP_CATEGORIES" :key="category.id" :aria-pressed="cropCategory === category.id" @click="cropCategory = category.id">{{ category.name }}</button></nav><div class="seed-list" role="group" aria-label="选择种子"><button v-for="crop in filteredCrops" :key="crop.id" :data-seed="crop.id" :title="cropAccess[crop.id].unlocked ? crop.name : cropAccess[crop.id].label" :class="{ selected: selectedCrop === crop.id, unavailable: !cropAccess[crop.id].unlocked }" :aria-pressed="selectedCrop === crop.id" :aria-label="`${crop.name}，${!cropAccess[crop.id].unlocked ? `${cropAccess[crop.id].label}后解锁` : `剩余${farm.seeds[crop.id]}袋`}`" @click="selectSeed(crop.id)"><img :src="cropAsset(crop.id)" alt="" width="192" height="192" /><span>{{ crop.name }}</span><small v-if="!cropAccess[crop.id].unlocked"><Icon name="lock" size="xs" />{{ cropAccess[crop.id].shortLabel }}</small><small v-else>×{{ farm.seeds[crop.id] }}</small></button></div></div>
                <button class="field-plant-confirm" :disabled="loading || !farm.seeds[selectedCrop]" @click="closeFieldPanel">选好种子，开始播种 <Icon name="arrowRight" size="sm" /></button>
              </section>
              <FarmBuildingPreview v-if="buildingPreview" :id="buildingPreview.id" :stage="buildingPreview.stage" :farm="farm" :disabled="loading || saveStatus === 'conflict'" @upgrade="construct" @stage="buildingPreview.stage = $event" @close="stopBuildingPreview()" />
              <div v-if="!buildingPreview" class="field-console">
                <p v-if="!loading && !fieldPanel && !tray && !activity && !panel && selectedTool === 'plant' && farm.unlocked === 6 && !farm.harvested && !farm.helper && farm.seeds[selectedCrop] && farm.plots.slice(0, 6).every(p => !p.crop && p.residue === 'none')" class="first-plant-hint">点击一块空菜地，种下第一份{{ cropFor(selectedCrop).name }}种子。</p>
                <p v-if="selectedTool === 'fertilize' && !tray" class="field-tool-guidance"><Icon name="sparkles" size="sm" />可选加速 · 每块地每季 1 袋，最多提前 20% 生长时间</p>
                <nav class="farm-tools farm-dock" aria-label="农场操作栏">
                  <div class="dock-supplies" role="group" aria-label="商店与包裹">
                    <button class="dock-button dock-shop" :disabled="loading" aria-label="打开种子商店" @click="openPanel('shop')">
                      <svg class="dock-art" viewBox="0 0 40 40" fill="none" aria-hidden="true"><path d="M7 17h26v18H7z" fill="#ebd8aa" stroke="#98794f" stroke-width="1.5"/><path d="M5 16l4-10h22l4 10" fill="#dae4bc" stroke="#738753" stroke-width="1.5" stroke-linejoin="round"/><path d="M11 6l-2 10h7l1-10m6 0 1 10h7L29 6" fill="#7d9860"/><path d="M5 16v3c0 4 6 4 7 0 1 4 7 4 8 0 1 4 7 4 8 0 1 4 7 4 7 0v-3" fill="#dce6be" stroke="#738753" stroke-width="1.5"/><path d="M12 25h8v10h-8z" fill="#aa8155"/><rect x="24" y="25" width="6" height="6" rx="1" fill="#fff6d7"/><path d="M5 36h30" stroke="#98794f" stroke-width="2" stroke-linecap="round"/></svg>
                      <strong>商店</strong>
                    </button>
                    <button class="dock-button dock-bag" :disabled="loading" :aria-label="`打开包裹，${inventoryCount}份收成`" @click="openPanel('warehouse')">
                      <svg class="dock-art" viewBox="0 0 40 40" fill="none" aria-hidden="true"><path d="M14 11V8a6 6 0 0112 0v3" stroke="#8c6d46" stroke-width="3"/><rect x="7" y="10" width="26" height="27" rx="8" fill="#c7a36b" stroke="#927248" stroke-width="1.5"/><path d="M7 17c0 9 26 9 26 0v-2a5 5 0 00-5-5H12a5 5 0 00-5 5z" fill="#e4c48e" stroke="#927248" stroke-width="1.5"/><rect x="17" y="19" width="6" height="7" rx="2" fill="#778e58"/><path d="M12 29h16v3a2 2 0 01-2 2H14a2 2 0 01-2-2z" fill="#b38d57"/></svg>
                      <strong>包裹</strong><span v-if="inventoryCount" class="dock-badge">{{ inventoryCount > 99 ? '99+' : inventoryCount }}</span>
                    </button>
                  </div>
                  <button class="dock-button dock-tool-toggle" aria-controls="farm-tool-tray" :aria-expanded="tray === 'tools'" :disabled="loading" @click="toggleTray('tools')"><FarmToolIcon :tool="selectedTool" /><strong>工具 · {{ tools.find(t => t.id === selectedTool)?.name }}</strong></button>
                  <button v-for="item in destinations" :key="item.id" class="dock-button dock-destination" :disabled="loading" @click="openActivity(item.id)"><img :src="item.art" alt="" /><strong>{{ item.name }}</strong></button>
                  <div class="dock-services">
                    <button class="dock-button field-batch-toggle" :class="{ working: farm.helper, 'harvest-ready': readyCount && !farm.helper }" :disabled="loading" :aria-label="farm.helper ? `查看帮手进度，已完成${farm.helper.cursor}/${farm.helper.steps.length}块` : readyCount ? `雇佣帮手，${readyCount}块地待收获` : '雇佣帮手'" @click="openHelper(readyCount && !farm.helper ? 'harvest' : undefined)">
                      <span class="dock-helper-art"><img src="/games/token-farm/npcs/gardener.webp" alt="" width="40" height="48" /></span>
                      <strong>{{ farm.helper ? '工作中' : '雇佣' }}</strong><span v-if="farm.helper || readyCount" class="dock-badge">{{ farm.helper ? `${farm.helper.cursor}/${farm.helper.steps.length}` : readyCount }}</span>
                    </button>
                  </div>
                  <button ref="moreButton" class="dock-button" :disabled="loading" aria-controls="farm-more-tray" :aria-expanded="tray === 'more'" @click="toggleTray('more')"><Icon name="grid" size="lg" /><strong>更多</strong><span v-if="canDeliverOrder" class="dock-badge">可交单</span></button>
                </nav>
                <div v-show="tray === 'tools'" id="farm-tool-tray" class="tool-list dock-tray" role="group" aria-label="农场工具，可左右滑动">
                    <button v-for="tool in tools" :key="tool.id" class="dock-button" :data-tool="tool.id" :class="{ active: selectedTool === tool.id, 'field-seed-toggle': tool.id === 'plant' }" :aria-pressed="selectedTool === tool.id" :aria-label="tool.id === 'plant' ? `播种与选种，当前${cropFor(selectedCrop).name}，剩余${farm.seeds[selectedCrop]}袋，快捷键1` : `${tool.name}，快捷键${tool.key}`" :aria-controls="tool.id === 'plant' ? 'farm-seed-pouch' : undefined" :aria-expanded="tool.id === 'plant' ? fieldPanel === 'seeds' : undefined" :title="tool.id === 'plant' ? `${cropFor(selectedCrop).name} ×${farm.seeds[selectedCrop]} · 约${maturityTime(selectedCrop)}成熟 · 点击选种` : `${tool.name} · ${tool.key}`" :disabled="loading" @click="chooseTool(tool.id)">
                      <img v-if="tool.id === 'plant'" :src="cropAsset(selectedCrop)" alt="" width="34" height="34" draggable="false" />
                      <FarmToolIcon v-else :tool="tool.id" />
                      <strong>{{ tool.name }}<Icon v-if="tool.id === 'plant'" name="chevronDown" size="xs" /></strong>
                      <span v-if="tool.id === 'plant' || tool.id === 'fertilize'" class="dock-badge" :class="{ empty: tool.id === 'plant' && !farm.seeds[selectedCrop] }">{{ tool.id === 'plant' ? farm.seeds[selectedCrop] : farm.fertilizer }}</span>
                      <kbd>{{ tool.key }}</kbd>
                    </button>
                  </div>
                <div v-show="tray === 'more'" id="farm-more-tray" class="dock-tray more-tray" role="group" aria-label="更多农场活动">
                  <button data-action="build" :disabled="loading || saveStatus === 'conflict'" @click="openEditor"><Icon name="cube" size="sm" />建造</button>
                  <button v-for="item in destinations" :key="item.id" class="compact-destination" :data-action="item.id" @click="openActivity(item.id)"><Icon :name="item.icon" size="sm" />{{ item.name }}</button>
                  <button v-for="item in activityMenu" :key="item.id" :data-action="item.id" @click="openActivity(item.id)"><Icon :name="item.icon" size="sm" />{{ item.name }}<b v-if="item.id === 'orders' && canDeliverOrder" class="menu-ready">可交</b></button>
                </div>
              </div>
            </div>
            <div v-else class="visit-toolbar"><Icon name="users" size="sm" /><span>帮忙照料，也可以摘一份成熟的作物。</span><button @click="visit(null)">回家种菜 <Icon name="arrowRight" size="sm" /></button></div>
            <div v-if="reading" class="scene-loading"><span></span>正在打开农场…</div>
            <div v-else-if="readIssue" class="farm-read-warning" :class="{ blocking: loading }" role="alert"><div><strong>{{ readWarning }}</strong><button @click="reloadCloud">重新读取</button><RouterLink v-if="loading" to="/arcade">返回乐园</RouterLink></div></div>

          <div v-show="toastVisible" class="farm-notice" :class="{ error: noticeError }" role="status" aria-live="polite"><Icon :name="noticeError ? 'exclamationCircle' : 'leaf'" size="sm" />{{ announcement }}</div>
          <FarmGamePanel v-if="activity" :title="activityInfo.title" :person="activityInfo.person" :portrait="activityInfo.portrait" :subtitle="activityInfo.subtitle" @close="closeActivity">
            <FarmWeatherPanel v-if="activity === 'weather'" :now="now" :calendar="calendar" :farm-id="farm.id" :origin="farm.createdAt" :rich-weather="richWeather" @toggle-effects="toggleWeatherEffects" />
            <FarmLeaderboard v-if="activity === 'leaderboard'" :save-status="saveStatus" />
            <section v-if="activity === 'helper'" class="helper-panel" aria-label="雇佣园丁">
              <template v-if="farm.helper">
                <div class="helper-contract"><img src="/games/token-farm/npcs/gardener.webp" alt="园丁阿树" width="90" height="120" /><div><strong>{{ farm.helper.cursor === farm.helper.steps.length ? '阿树正在回家' : `阿树正在${HELPER_ACTIONS.find(item => item.id === farm.helper!.action)!.name}` }}</strong><p>已处理 {{ farm.helper.cursor }} / {{ farm.helper.steps.length }} 块地</p><div class="helper-progress"><i :style="{ width: `${farm.helper.cursor / farm.helper.steps.length * 100}%` }"></i></div><small>{{ farm.helper.cursor === farm.helper.steps.length ? '农活已完成，正在回家' : `约 ${remaining(farm.helper.homeAt)}后忙完` }}</small></div></div>
                <button class="farm-primary" @click="closeActivity">回农场看看</button>
              </template>
              <template v-else>
                <div class="helper-job-types" role="group" aria-label="选择农活"><button v-for="item in HELPER_ACTIONS" :key="item.id" :data-helper-action="item.id" :aria-pressed="helperAction === item.id" @click="helperAction = item.id"><FarmToolIcon :tool="item.tool" /><span>{{ item.name }}</span></button></div>
                <section v-if="helperAction === 'plant'" class="helper-crop-picker" aria-label="选择播种作物">
                  <div class="helper-crop-heading"><strong>选择作物</strong><span>可多选 · {{ helperEmptyCount }} 块空地</span></div>
                  <div class="helper-crop-categories" role="group" aria-label="播种作物分类"><button v-for="category in CROP_CATEGORIES" :key="category.id" :aria-pressed="helperCropCategory === category.id" @click="helperCropCategory = category.id">{{ category.name }}</button></div>
                  <div class="helper-crop-options" role="group" aria-label="可播种的作物">
                    <button v-for="crop in helperCropOptions" :key="crop.id" :data-helper-crop="crop.id" :aria-pressed="helperSelection.includes(crop.id)" :disabled="!cropAccess[crop.id].unlocked || (!farm.seeds[crop.id] && !helperSelection.includes(crop.id))" @click="toggleHelperCrop(crop.id)">
                      <img :src="cropAsset(crop.id)" alt="" width="36" height="36" /><span><strong>{{ crop.name }}</strong><small>{{ !cropAccess[crop.id].unlocked ? `${cropAccess[crop.id].label}后解锁` : `种子 ${farm.seeds[crop.id]} 袋` }}</small></span><i v-if="helperSelection.includes(crop.id)"><Icon name="check" size="xs" /></i><b v-if="helperOffer.allocations.find(item => item.crop === crop.id)?.count">种 {{ helperOffer.allocations.find(item => item.crop === crop.id)!.count }} 块</b>
                    </button>
                  </div>
                </section>
                <div class="helper-job-description"><strong>{{ helperAction === 'plant' ? '本次播种安排' : HELPER_ACTIONS.find(item => item.id === helperAction)!.description }}</strong><span v-if="helperAction === 'plant'">{{ helperPlantingSummary || '选好作物，阿树来安排。' }}</span><span v-else>{{ helperOffer.count }} 块菜地</span></div>
                <div class="helper-checkout">
                  <div class="helper-quote"><span>本次工钱<small>每趟 6 金币 · 每块地 2 金币</small></span><strong>{{ helperOffer.cost }}<small>金币</small></strong></div>
                  <div v-if="saveStatus === 'conflict'" class="helper-save-conflict" role="alert"><p>农场进度已更新，载入后再雇佣。</p><button class="farm-small-button" :disabled="helperReloading" @click="reloadHelperCloud">{{ helperReloading ? '正在载入…' : '载入最新进度' }}</button><small v-if="helperReloadError">{{ helperReloadError }}</small></div>
                  <p v-else-if="helperDisabledReason" id="helper-disabled-reason" class="helper-hint" role="status">{{ helperDisabledReason }}</p>
                  <button class="farm-primary helper-hire" :disabled="!!helperDisabledReason" :aria-describedby="helperDisabledReason && saveStatus !== 'conflict' ? 'helper-disabled-reason' : undefined" @click="startHelper">雇佣阿树 · {{ helperOffer.cost }} 金币</button>
                </div>
              </template>
            </section>
          <FarmBusinessPanel
            v-if="activity && ['market', 'workshop', 'collection', 'estate'].includes(activity)"
            :tab="businessTab"
            :farm="farm"
            :now="now"
            :disabled="loading"
            @navigate="openActivity"
            @open="openPanel"
            @collect="collectMastery"
            @produce="produce"
            @sell="sellMade"
            @deliver="deliverMarket"
            @irrigation="installIrrigation" @place-head="placeSprinkler"
            @decorate="decorate"
            @preview-gazebo="openGazebo"
            @expand="locateExpansion"
            @adopt="adopt"
          />
            <div v-if="activity === 'orders'" class="activity-single">          <section class="farm-card farm-order"><div class="card-heading"><div><span class="card-kicker">THE HARVEST FESTIVAL</span><h2>丰收节订单</h2></div><span class="order-badge">{{ farm.orders }} / {{ ORDER_COUNT }}</span></div>
            <div class="order-progress"><i :style="{ width: `${farm.orders / ORDER_COUNT * 100}%` }"></i></div>
            <template v-if="currentOrder"><div class="order-illustration"><img :src="cropAsset(currentOrder.crop)" alt="" width="192" height="192" /><span><small>订单 {{ String(farm.orders + 1).padStart(2, '0') }}</small><strong>{{ currentOrder.name }}</strong><span>需要 {{ currentOrder.amount }} 份{{ cropFor(currentOrder.crop).name }}</span></span></div><div class="order-stock"><span>包裹数量</span><b>{{ farm.inventory[currentOrder.crop] }} / {{ currentOrder.amount }}</b></div><div class="order-reward"><Icon name="dollar" size="sm" /><strong>{{ currentOrder.amount * cropFor(currentOrder.crop).price + currentOrder.bonus }}</strong><span>金币</span><small>+60 经验</small></div><button class="farm-primary" :disabled="loading || farm.inventory[currentOrder.crop] < currentOrder.amount" @click="deliver"><Icon name="check" size="sm" />提交订单</button></template>
            <div v-else class="festival-complete"><Icon name="trophy" size="xl" /><h3>丰收节圆满落幕</h3><p>12 份订单全部完成，继续经营你的农场吧。</p></div>
          </section>
</div>
            <div v-if="activity === 'neighbors'" class="activity-single">          <section class="farm-card"><div class="card-heading"><div><span class="card-kicker">GOOD NEIGHBORS</span><h2>去串个门</h2></div><Icon name="users" size="md" /></div><div class="neighbors"><button v-for="neighbor in NEIGHBORS" :key="neighbor.id" :class="{ active: activeNeighbor?.id === neighbor.id }" @click="visit(neighbor)"><span class="neighbor-avatar" :style="{ background: neighbor.color }">{{ neighbor.initial }}</span><span class="neighbor-details"><strong>{{ neighbor.name }}</strong><small>{{ availableNeighbor(neighbor) }} 块可摘 <span v-if="neighbor.dog">· 有看门狗</span></small></span><Icon name="chevronRight" size="sm" /></button></div><p class="npc-label">田园邻居 · 单人玩法</p></section>
</div>
            <div v-if="activity === 'rewards'" class="activity-rewards">          <section class="farm-card daily-wishes"><div class="card-heading"><div><span class="card-kicker">A LITTLE EVERY DAY</span><h2>今日小心愿</h2></div><Icon name="sun" size="md" /></div><ul><li v-for="task in todaysTasks" :key="task.key"><span>{{ task.name }}</span><b>{{ Math.min(task.target, farm.daily[task.key]) }} / {{ task.target }}</b></li></ul><button class="farm-primary" :disabled="loading || farm.daily.claimed || !dailyComplete(farm)" @click="dailyReward">{{ farm.daily.claimed ? '今日心愿已完成' : '领取 40 金币 · 2 袋肥料' }}</button></section>
          <section class="farm-card farm-weekly"><div class="card-heading"><div><span class="card-kicker">THIS WEEK IN THE VALLEY</span><h2>{{ thisWeek.name }}</h2></div><span class="weekly-token"><Icon name="leaf" size="md" /></span></div><p>{{ thisWeek.description }}</p><div class="weekly-score"><strong>{{ farm.weekly.score }}<small>点耕耘</small></strong><span>{{ farm.weekly.claimed }} / 3 档已领取</span></div><div class="order-progress"><i :style="{ width: `${Math.min(100, farm.weekly.score / (WEEKLY_TARGETS[farm.weekly.claimed] ?? 120) * 100)}%` }"></i></div><div class="weekly-milestones"><span v-for="(target, i) in WEEKLY_TARGETS" :key="target" :class="{ claimed: farm.weekly.claimed > i }">{{ farm.weekly.claimed > i ? '✓' : target }}<small>{{ [80, 180, 300][i] }} 金币</small></span></div><button class="farm-primary" :disabled="loading || farm.weekly.claimed >= 3 || farm.weekly.score < (WEEKLY_TARGETS[farm.weekly.claimed] ?? Infinity)" @click="weeklyReward">{{ farm.weekly.claimed >= 3 ? '本周目标已完成' : '领取本档奖励' }}</button><p class="weekly-keepsake">完成三档可收藏「{{ thisWeek.decoration }}」</p></section>
</div>
          </FarmGamePanel>
        </div>
      </section>
      <Teleport v-if="parkName" to="body"><dialog ref="dialog" class="farm-modal" :class="{ 'warehouse-modal': panel === 'warehouse', 'shop-modal': panel === 'shop' }" aria-labelledby="farm-modal-title" @cancel.prevent="closePanel" @click="dismissBackdrop"><div class="modal-heading"><div><span class="card-kicker">TOKEN FARM</span><h2 id="farm-modal-title">{{ panel === 'shop' ? '种子商店' : panel === 'warehouse' ? '我的包裹' : panel === 'expand' ? '开垦新土地' : '农场小手册' }}</h2></div><button class="farm-round-button" aria-label="关闭弹窗" @click="closePanel"><Icon name="x" size="sm" /></button></div>
        <template v-if="panel === 'shop'">
          <div class="seed-shop-controls">
            <div class="seed-shop-purchase"><div class="shop-wallet"><Icon name="dollar" size="sm" />{{ farm.coins.toLocaleString() }} 金币</div><label class="shop-quantity">每次购买<select v-model="buyQuantity"><option :value="1">1 袋</option><option :value="5">5 袋</option><option :value="12">12 袋</option></select></label></div>
            <div class="fertilizer-shop"><span><strong>生长肥料</strong><small>本季提前 20% · 库存 {{ farm.fertilizer }}</small></span><button :disabled="loading || farm.coins < 30" @click="buyFeed">30 金币 / 3 袋</button></div>
            <div class="shop-catalog-heading"><span>已解锁 {{ cropProgress.unlocked }} / {{ cropProgress.total }} 种</span><label class="seed-shop-search"><Icon name="search" size="sm" /><input v-model="seedSearch" type="search" placeholder="搜索作物" aria-label="搜索作物" /></label></div>
            <nav class="crop-categories shop-categories" aria-label="商店作物分类"><button v-for="category in CROP_CATEGORIES" :key="category.id" :aria-pressed="cropCategory === category.id" @click="cropCategory = category.id">{{ category.name }}</button></nav>
          </div>
          <div class="seed-shop-scroll" tabindex="0" aria-label="种子列表"><div class="shop-grid">
            <article v-for="crop in shopCrops" :key="crop.id" :data-crop="crop.id" :class="{ locked: !cropAccess[crop.id].unlocked }">
              <img :src="cropAsset(crop.id)" alt="" width="192" height="192" /><h3>{{ crop.name }}</h3>
              <p>约 {{ remainingDuration(plantingDuration(crop.id, 'steady') / 1000) }}成熟 · {{ seasonsFor(crop.id) }} 季</p><span>种子 {{ farm.seeds[crop.id] }} 袋 · 收购价 {{ crop.price }}</span>
              <p v-if="!cropAccess[crop.id].unlocked" class="crop-unlock-rule"><Icon name="lock" size="xs" />{{ cropAccess[crop.id].label }}</p>
              <button :disabled="loading || !cropAccess[crop.id].unlocked || farm.coins < crop.seed * buyQuantity" @click="buy(crop.id)">{{ !cropAccess[crop.id].unlocked ? '尚未解锁' : `${crop.seed * buyQuantity} 金币 / ${buyQuantity} 袋` }}</button>
            </article>
          </div><div v-if="!shopCrops.length" class="seed-shop-empty">没有找到这种作物<button @click="seedSearch = ''; cropCategory = 'all'">查看全部品种</button></div></div>
        </template>
        <FarmWarehouse v-else-if="panel === 'warehouse'" :farm="farm" :loading="loading" @sell="sellCrop" />
        <template v-else-if="panel === 'expand'"><div class="expand-art"><Icon name="grid" size="xl" /></div><p class="modal-intro">开垦你选中的这块荒地。</p><div class="expand-summary"><span>正在开垦 <strong>{{ farm.unlocked < MAX_PLOTS ? `第 ${farm.unlocked + 1} 块地` : '土地已全部开垦' }}</strong></span><span>总土地 <strong>{{ farm.unlocked }} / {{ MAX_PLOTS }}</strong></span><span>所需等级 <strong>Lv.{{ unlockLevel(farm) }}</strong></span><span>开垦费用 <strong>{{ unlockCost(farm) }} 金币</strong></span></div><button class="farm-primary" :disabled="loading || farm.unlocked >= MAX_PLOTS || level < unlockLevel(farm) || farm.coins < unlockCost(farm)" @click="expand">{{ level < unlockLevel(farm) ? `Lv.${unlockLevel(farm)} 可开垦` : `支付 ${unlockCost(farm)} 金币，确认开垦` }}</button></template>
        <template v-else><div class="farm-help">
          <p><Icon name="leaf" size="md" /><span><strong>种下一片立体菜园</strong>点开画面里的种子袋，选好作物，再点击空地播种。作物离线也会继续成长。拖动场景可以平移，用画面内的视角按钮切换旋转、拉近或复位。</span></p>
          <p><Icon name="droplet" size="md" /><span><strong>浇水、除草、除虫</strong>作物生长途中会出现照料提示，每项照料能增加 1 份收成。直接点有提示的菜地即可，作物会照常生长。</span></p>
          <p><Icon name="users" size="md" /><span><strong>雇佣园丁</strong>点阿树或“雇佣帮手”，安排播种、照料、清理和收获。每趟 6 金币，每块地另付 2 金币；阿树会逐块干活，收成放入包裹。播种使用你选中的作物和种子。</span></p>
          <p><Icon name="sparkles" size="md" /><span><strong>施肥是可选加速</strong>每块地每季可用 1 袋，推进整季 20% 的生长进度。例如 12 分钟成熟的胡萝卜，最多提前约 2 分钟。先处理当前照料提示，再点施肥工具和菜地。</span></p>
          <p><Icon name="cloud" size="md" /><span><strong>本农场的天气</strong>农场里的 1 天相当于现实 {{ FARM_DAY_MINUTES }} 分钟，春夏秋冬一轮约 7–10 个现实日。每座农场的换季时刻和天气各有不同。下雨和冬季融雪都会为正在生长的作物补水，离线也会计算。成熟作物等你回来收获。番茄可收 2 季，草莓 3 季。</span></p>
          <p><Icon name="inbox" size="md" /><span><strong>丰收节与集市</strong>收成放入包裹，可以卖金币或交订单。完成 12 份订单即完成丰收节，之后仍可经营。成熟作物会等你回来收获。集市还有持续更新的小镇委托。</span></p>
          <p><Icon name="users" size="md" /><span><strong>邻里互助与偷菜</strong>这里的邻居是单人玩法。点未成熟菜地帮忙照料，获得 3 金币和 3 经验；成熟菜地每轮可摘一份，有狗的农场可能会被拦下。</span></p>
          <p><Icon name="shield" size="md" /><span><strong>守护与升级</strong>成熟 90 秒后邻居可能摘走一份。看门狗可以保护收成。开垦可增加一块种植用地，最多 400 块。空地可升到 3 级，每级增产 1 份、生长时间减少 12%。</span></p>
          <p><Icon name="grid" size="md" /><span><strong>开垦与建造</strong>从“更多 → 建造”进入。点图选物件，或点场上的物件选择移动。点地面预览，再点物件旁的对勾确认；也可另选位置、旋转或取消。菜地优先免费摆回，全部摆回后可选址、付金币开垦下一块。智能整理会把场上的喷灌器和菜地一起排布。浅青色菜地表示能浇到，确认前不会改动农场。</span></p>
          <p><Icon name="sparkles" size="md" /><span><strong>加工、收藏与建设</strong>蔬菜、瓜果和花卉都能种植，把收成做成面粉、果酱、南瓜汤或花束，出售或交委托。亲手收获可推进种植收藏。点击小屋、工坊、风车、荷塘、果园或已建好的凉亭可预览并升级；凉亭与果园分别升级，互不影响。</span></p><p><Icon name="sun" size="md" /><span><strong>每日小心愿</strong>每天的小心愿会变化，完成后领取金币和肥料；本周耕耘还可以推进主题活动，收藏庄园装饰。</span></p>
        </div></template>
        <p class="modal-status" role="status">{{ modalNotice }}</p>
      </dialog></Teleport>
    </div>
  </AppLayout>
</template>

<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { RouterLink } from 'vue-router'
import FarmGamePanel from '@/games/token-farm/FarmGamePanel.vue'
import FarmBuildingPreview from '@/games/token-farm/FarmBuildingPreview.vue'
import FarmWeatherPanel from '@/games/token-farm/FarmWeatherPanel.vue'
import { weatherAt, weatherAppearance, farmCalendar, FARM_DAY_MINUTES } from '@/games/token-farm/weather'
import { frontierPlots } from '@/games/token-farm/worldLayout'
import FarmScene3D from '@/games/token-farm/FarmScene3D.vue'
import FarmVillageEditor from '@/games/token-farm/FarmVillageEditor.vue'
import { initialVillage, type BuildAnchor, type BuildGhost, type VillageItem, type VillageLayout } from '@/games/token-farm/villageLayout'
import { wateringReceipt } from '@/games/token-farm/irrigation'
import { applyFieldPlan, type FieldPlan, type FieldShape } from '@/games/token-farm/smartField'
import { editVillage } from '@/games/token-farm/villageActions'
import FarmCameraControls from '@/games/token-farm/FarmCameraControls.vue'
import FarmWarehouse from '@/games/token-farm/FarmWarehouse.vue'
import FarmLeaderboard from '@/games/token-farm/FarmLeaderboard.vue'
import FarmBusinessPanel from '@/games/token-farm/FarmBusinessPanel.vue'
import type { FarmSceneState } from '@/games/token-farm/scene'
import AppLayout from '@/components/layout/AppLayout.vue'
import Icon from '@/components/icons/Icon.vue'
import { useAuthStore } from '@/stores/auth'
import { useArcadeStore } from '@/stores/arcade'
import { getTokenParkProfile, getTokenParkProgress, saveTokenParkProgress } from '@/api/tokenPark'
import { decodeProgress, encodeProgress } from '@/games/token-farm/localProgress'
import FarmToolIcon from '@/games/token-farm/FarmToolIcon.vue'
import { upgradeBuilding, initialBuildings, BUILDINGS, startProduction, recipeFor, sellProduct, marketOrder, deliverMarketOrder, claimMastery, buyIrrigation, DECORATIONS, buyDecoration, type ProductId, type BuildingId } from '@/games/token-farm/engine'
import { HELPER_ACTIONS, helperQuote, hireHelper, settleHelper, type HelperAction } from '@/games/token-farm/farmHelper'
import { plotTool } from '@/games/token-farm/interaction'
import { CROPS, NEIGHBORS, ORDERS, ORDER_COUNT, createFarm, cropFor, cropUnlock, unlockedCrops, levelFor, levelProgress, plotPhase, careNeeded, seasonsFor, plant, water, tend, weed, fertilize, clearPlot, upgradeLand, buyFertilizer, helpNeighbor, claimDaily, harvest, settle, buySeeds, sell, submitOrder, unlockCost, unlockPlot, buyDog, landUpgradePrice, reachedEstateMilestone, neighborPlots, steal, restoreFarm, MAX_PLOTS, unlockLevel, plantingDuration, dailyTasks, dailyComplete, WEEKLY_TARGETS, weeklyTheme, claimWeekly, type CropCategory, CROP_CATEGORIES, SCENE_PLOTS, type CropId, type FarmTool, type Neighbor } from '@/games/token-farm/engine'

const auth = useAuthStore()
const records = useArcadeStore()
const farm = ref(createFarm(Date.now()))
const editing=ref(false), ghost=ref<BuildGhost|null>(null), editor=ref<InstanceType<typeof FarmVillageEditor>|null>(null)
const arrangedLayout = ref<VillageLayout | null>(null)
const buildAnchor = ref<BuildAnchor | null>(null)
const villageItems=computed(()=>farm.value.layout??initialVillage(farm.value))
const placedSlots=computed(()=>new Set(villageItems.value.filter(i=>i.kind==='plot').map(i=>Number(i.id.slice(5)))))
const placedPlotCount=computed(()=>farm.value.layout ? placedSlots.value.size : farm.value.unlocked)
function openEditor(){if(loading.value||activeNeighbor.value||saveStatus.value==='conflict')return;closeActivity();closePanel();tray.value=null;fieldPanel.value=null;stopBuildingPreview(false);editing.value=true}
function closeEditor(){editing.value=false;ghost.value=null;arrangedLayout.value=null;buildAnchor.value=null}
function arrangeVillage(shape: FieldShape, plan: FieldPlan) {
  if (!editing.value || loading.value || activeNeighbor.value || saveStatus.value === 'conflict') return '请先载入最新进度'
  const error = applyFieldPlan(farm.value, shape, plan)
  if (!error) markChanged()
  return error
}
function commitVillage(item:VillageItem,remove:boolean,confirmed:boolean,quotedPrice?:number){
  if(!editing.value||loading.value||activeNeighbor.value||saveStatus.value==='conflict')return '暂时无法更改布局，请先载入最新进度'
  const error=editVillage(farm.value,item,remove,confirmed,{quotedPrice});if(!error)markChanged();return error
}
const parkName = ref('')
const profileFailed = ref(false)
const now = ref(Date.now())
type FarmActivity = 'market' | 'workshop' | 'collection' | 'estate' | 'orders' | 'neighbors' | 'rewards' | 'helper' | 'weather' | 'leaderboard'
const activity = ref<FarmActivity | null>(null)
const activityMenu = [{ id: 'orders', name: '订单', icon: 'inbox' }, { id: 'rewards', name: '心愿', icon: 'sparkles' }, { id: 'workshop', name: '工坊', icon: 'cube' }, { id: 'collection', name: '图鉴', icon: 'book' }, { id: 'estate', name: '设施', icon: 'cog' }] as const
const destinations = [
  { id: 'market', name: '集市', icon: 'inbox', art: '/games/token-farm/npcs/merchant.webp' },
  { id: 'neighbors', name: '邻居', icon: 'users', art: '/games/token-farm/npcs/hostess.webp' },
] as const
const tray = ref<'tools' | 'more' | null>(null)
const moreButton = ref<HTMLButtonElement | null>(null)
function toggleTray(which: 'tools' | 'more') {
  fieldPanel.value = null
  tray.value = tray.value === which ? null : which
}
const activityDetails = {
  weather: { title: '晨光谷天气', person: '田间气象站', portrait: '', subtitle: '' },
  leaderboard: { title: '农场排行榜', person: '晨光谷', portrait: '', subtitle: '看看大家的耕耘、庄园和收成。' },
  helper: { title: '雇佣帮手', person: '园丁 · 阿树', portrait: '/games/token-farm/npcs/gardener.webp', subtitle: '你安排农活，我来慢慢打理。' },
  market: { title: '晨光集市', person: '收购商人 · 阿禾', portrait: '/games/token-farm/npcs/merchant.webp', subtitle: '新鲜收成，我都收。也可以接一份小镇委托。' },
  orders: { title: '丰收节订单', person: '小镇管家 · 林伯', portrait: '/games/token-farm/npcs/steward.webp', subtitle: '把你的好收成，送到需要它的人手里。' },
  rewards: { title: '田园小心愿', person: '活动向导 · 小满', portrait: '/games/token-farm/npcs/hostess.webp', subtitle: '今天也有值得期待的小收获。' },
  neighbors: { title: '去串个门', person: '晨光谷的邻居们', portrait: '/games/token-farm/npcs/gardener.webp', subtitle: '看看邻居的菜园，帮忙照料或摘一份收成。' },
  workshop: { title: '加工工坊', person: '晨光工坊', portrait: '/games/token-farm/npcs/gardener.webp', subtitle: '让农田的收成，变成小镇喜欢的商品。' },
  collection: { title: '种植图鉴', person: '你的种植收藏', portrait: '/games/token-farm/npcs/hostess.webp', subtitle: '每一份亲手收获，都会留下成长的印记。' },
  estate: { title: '农场设施', person: '庄园管理', portrait: '/games/token-farm/npcs/steward.webp', subtitle: '为菜地添些便利，也给田园添些风景。' },
} as const
const activityInfo = computed(() => activityDetails[activity.value ?? 'market'])
function openActivity(id: FarmActivity) {
  if (loading.value || activeNeighbor.value) return
  fieldPanel.value = null; tray.value = null; stopBuildingPreview(false)
  if (['market', 'workshop', 'collection', 'estate'].includes(id)) businessTab.value = id as typeof businessTab.value
  activity.value = id
}
function closeActivity() { activity.value = null }
const viewFocus = ref<0 | null>(0)
const cropCategory = ref<CropCategory>('all')
const seedSearch = ref('')
const cropAccess = computed(() => Object.fromEntries(CROPS.map(crop => [crop.id, cropUnlock(farm.value, crop.id)])) as Record<CropId, ReturnType<typeof cropUnlock>>)
const filteredCrops = computed(() => CROPS.filter(crop => cropCategory.value === 'all' || crop.category === cropCategory.value))
const shopCrops = computed(() => filteredCrops.value.filter(crop => !seedSearch.value.trim() || crop.name.includes(seedSearch.value.trim()) || crop.id.includes(seedSearch.value.trim().toLowerCase())))
const sceneEffect = computed(() => effect.value ? { ...effect.value, index: activeNeighbor.value ? effect.value.index : farm.value.landSlots[effect.value.index]! } : null)
const sceneView = ref<InstanceType<typeof FarmScene3D> | null>(null)
const buildingPreview = ref<{ id: BuildingId; key?: string; stage: number; farmId: string; owned: number; generation: number } | null>(null)
const inPreview = computed(() => editing.value || buildingPreview.value !== null)
function changeView(focus: number | null) { if (buildingPreview.value) stopBuildingPreview(false); fieldPanel.value = null; const target = focus === null ? null : 0; if (viewFocus.value === target) sceneView.value?.resetView(); else viewFocus.value = target }
function pickScenePlot(slot: number) {
  if (inPreview.value || loading.value || activity.value !== null || panel.value !== null) return
  tray.value = null
  if (activeNeighbor.value) { pickNeighbor(slot); return }
  if(farm.value.layout && !placedSlots.value.has(slot))return
  const index = farm.value.landSlots.indexOf(slot)
  if (index >= 0) workPlot(index)
  else if (frontierPlots(farm.value.landSlots).includes(slot)) { fieldPanel.value = null; void openPanel('expand', slot) }
}
function locateExpansion() {
  closeActivity()
  if(farm.value.layout){openEditor();void nextTick(()=>editor.value?.choose('plot'));return}
  if (activeNeighbor.value) visit(null)
  changeView(0)
  document.querySelector<HTMLElement>('.farm-scene')?.scrollIntoView?.({ block: 'center', behavior: 'smooth' })
}

function openGazebo(key?: string) {
  closeActivity(); closeEditor()
  // Before the first layout edit, the builder uses generated ids but the regular scene uses fixed sites.
  void startBuildingPreview('gazebo', farm.value.layout ? key : undefined)
}
async function startBuildingPreview(id: BuildingId, key?: string) {
  if (loading.value || activity.value !== null || panel.value !== null || activeNeighbor.value || !BUILDINGS.some(item => item.id === id)) return
  if (id === 'gazebo' && !farm.value.decorations.gazebo) return
  fieldPanel.value = null
  const owned = farm.value.buildings[id]
  buildingPreview.value = { id, key, stage: owned, farmId: farm.value.id, owned, generation }
  await nextTick()
  if (buildingPreview.value?.id !== id) return
  if (id === 'gazebo') sceneView.value?.locateBuilding(id, key)
  document.querySelector<HTMLButtonElement>('.building-preview-panel .preview-close')?.focus({ preventScroll: true })
}
function stopBuildingPreview(returnFocus = true) {
  const selected = buildingPreview.value
  buildingPreview.value = null
  if (returnFocus && selected) void nextTick(() => {
    const buttons = Array.from(document.querySelectorAll<HTMLButtonElement>(`.three-building-actions [data-building="${selected.id}"]`))
    const button = buttons.find(b => b.dataset.buildingKey === selected.key) ?? buttons[0]
    button?.focus({ preventScroll: true })
  })
}
function construct() {
  const selected = buildingPreview.value
  if (loading.value || saveStatus.value === 'conflict' || !selected) return
  const { id } = selected
  if (selected.farmId !== farm.value.id || selected.owned !== farm.value.buildings[id] || selected.generation !== generation) { stopBuildingPreview(false); return }
  const error = upgradeBuilding(farm.value, id)
  if (error) { notify(error, true); return }
  buildingPreview.value = null
  const item = BUILDINGS.find(b => b.id === id)!
  changed(`${item.stages[farm.value.buildings[id] - 1]}建好了，去看看庄园的新变化。`)
}
const businessTab = ref<'market' | 'workshop' | 'collection' | 'estate'>('market')
const todaysTasks = computed(() => dailyTasks(farm.value))
const thisWeek = computed(() => weeklyTheme(farm.value))
const selectedTool = ref<FarmTool>('plant')
const fieldPanel = ref<'seeds' | null>(null)
const helperAction = ref<HelperAction>('plant')
const helperCrops = ref<CropId[] | null>(null)
const helperSelection = computed(() => helperCrops.value ?? [selectedCrop.value])
const helperCropCategory = ref<CropCategory>('all')
const helperCropOptions = computed(() => CROPS.filter(crop => helperCropCategory.value === 'all' || crop.category === helperCropCategory.value))
const helperOffer = computed(() => helperQuote(farm.value, helperAction.value, helperSelection.value, now.value))
const helperEmptyCount = computed(() => farm.value.plots.slice(0, farm.value.unlocked).filter((plot, index) => (!farm.value.layout || placedSlots.value.has(farm.value.landSlots[index]!)) && plotPhase(plot, now.value, index) === 'empty').length)
const helperPlantingSummary = computed(() => helperOffer.value.allocations.filter(item => item.count).map(item => `${cropFor(item.crop).name} ${item.count} 块`).join(' · '))
const helperDisabledReason = computed(() => loading.value ? '正在读取农场…' : helperReloading.value ? '正在载入最新进度…' : saveStatus.value === 'conflict' ? '农场进度已更新，载入后再雇佣。' : helperOffer.value.error)
const helperReloading = ref(false)
const helperReloadError = ref('')
const expansionQuote = ref<{ farmId: string; slot: number; count: number; generation: number } | null>(null)
const buyQuantity = ref(1)
const selectedCrop = ref<CropId>('carrot')
const activeNeighbor = ref<Neighbor | null>(null)
const reading = ref(true)
const readIssue = ref<'' | 'offline' | 'unreadable' | 'backup'>('')
const hasPlayableCache = ref(false)
const loading = computed(() => !parkName.value || reading.value || (readIssue.value !== '' && !(readIssue.value === 'offline' && hasPlayableCache.value)))
const readWarning = computed(() => readIssue.value === 'unreadable' ? '存档格式无法读取，已暂停游戏以保护进度。请刷新或使用新版。' : readIssue.value === 'backup' ? '无法备份本机进度，已暂停替换。请检查浏览器存储空间。' : hasPlayableCache.value ? '云端暂时无法连接，农活暂存本机。' : '尚未读到存档，连接恢复前不会新建农场。')
const saveStatus = ref<'saved' | 'saving' | 'pending' | 'conflict'>('saved')
let baseVersion: string | null = null
let revision = 0
let dirty = false
const toastVisible = ref(false)
let toastTimer = 0
const soundEnabled = ref(false)
const announcement = ref('点开种子袋选好作物，再点击空地播种。作物离线也会继续成长。')
const noticeError = ref(false)
const panel = ref<'shop' | 'warehouse' | 'expand' | 'help' | null>(null)
const dialog = ref<HTMLDialogElement | null>(null)
const modalNotice = ref('')
const effect = ref<{ index: number; text: string; key: number; kind: string } | null>(null)
const tools = [
  { id: 'plant', name: '播种', icon: 'leaf', key: '1' },
  { id: 'water', name: '浇水', icon: 'droplet', key: '2' },
  { id: 'weed', name: '除草', icon: 'leaf', key: '3' },
  { id: 'tend', name: '除虫', icon: 'shield', key: '4' },
  { id: 'fertilize', name: '施肥', icon: 'sparkles', key: '5' },
  { id: 'harvest', name: '收获', icon: 'inbox', key: '6' },
  { id: 'clear', name: '清理', icon: 'refresh', key: '7' },
  { id: 'upgrade', name: '升级', icon: 'arrowUp', key: '8' },
] as const
const cropAsset = (id: CropId) => `/games/token-farm/${id}.webp`
const level = computed(() => levelFor(farm.value.xp))
const cropProgress = computed(() => ({ unlocked: unlockedCrops(farm.value).length, total: CROPS.length }))
const calendar = computed(() => farmCalendar(now.value, farm.value.id, farm.value.createdAt))
const currentWeather = computed(() => weatherAt(now.value, farm.value.id, farm.value.createdAt))
const skyAppearance = computed(() => weatherAppearance(currentWeather.value, calendar.value.light.daylight))
const richWeather = ref(true)
try { richWeather.value = localStorage.getItem('farm-rich-weather') !== 'off' } catch { /* Private browsing. */ }
function toggleWeatherEffects() {
  richWeather.value = !richWeather.value
  try { localStorage.setItem('farm-rich-weather', richWeather.value ? 'on' : 'off') } catch { /* Session only. */ }
}
const readyCount = computed(() => farm.value.plots.slice(0, farm.value.unlocked).filter((p, i) => plotPhase(p, now.value, i) === 'ready').length)
const canDeliverOrder = computed(() => !!currentOrder.value && farm.value.inventory[currentOrder.value.crop] >= currentOrder.value.amount)
const hasReward = computed(() => (!farm.value.daily.claimed && dailyComplete(farm.value)) || (farm.value.weekly.claimed < 3 && farm.value.weekly.score >= (WEEKLY_TARGETS[farm.value.weekly.claimed] ?? Infinity)))
const inventoryCount = computed(() => [...Object.values(farm.value.inventory), ...Object.values(farm.value.products)].reduce((sum, n) => sum + n, 0))
const currentOrder = computed(() => ORDERS[farm.value.orders])
const visitingPlots = computed(() => activeNeighbor.value ? neighborPlots(activeNeighbor.value, now.value) : [])
let timer = 0
let debounce = 0
let effectTimer = 0
let alive = true
let generation = 0
let audio: AudioContext | null = null
let queue: Promise<unknown> = Promise.resolve()
const storageKey = () => `token-farm-v1:${auth.user?.id ?? 0}`
function remainingDuration(seconds: number): string { if (seconds >= 3600) { const hours = Math.floor(seconds / 3600), minutes = Math.ceil(seconds % 3600 / 60); return `${hours} 小时${minutes ? ` ${minutes} 分` : ''}` } return seconds < 60 ? `${Math.ceil(seconds)} 秒` : `${Math.floor(seconds / 60)} 分${Math.floor(seconds % 60) ? ` ${Math.floor(seconds % 60)} 秒` : ''}` }
function maturityTime(crop: CropId) { return remainingDuration(plantingDuration(crop, 'steady') / 1000).replace(' 分', ' 分钟') }
function remaining(timestamp: number) { return remainingDuration(Math.max(0, Math.ceil((timestamp - now.value) / 1000))) }
const liveSceneState = computed<FarmSceneState>(() => {
  const careNames = { water: '缺水 · 浇水', weed: '杂草 · 除草', tend: '虫害 · 除虫' }
  if (activeNeighbor.value) {
    const neighbor = activeNeighbor.value
    return { gardenPage: 0, weather: currentWeather.value.id, richWeather: richWeather.value, unlocked: 6, buildings: initialBuildings(), visiting: true, dog: neighbor.dog, focus: 0, badges: 0, irrigation: [false, false, false, false], decorations: { flowerbeds: false, gazebo: false }, plots: Array.from({ length: SCENE_PLOTS }, (_, i) => {
      const p = visitingPlots.value[i]
      if (!p) return { crop: null, phase: 'empty', wet: false, care: null, locked: true, action: null, level: 1, label: '休耕中' }
      const picked = farm.value.neighbors[p.key] === p.cycle, mature = now.value >= p.readyAt
      const helped = farm.value.helps[p.key] === p.cycle
      return { crop: p.crop, phase: mature ? 'ready' : 'young', wet: helped, care: !mature && !helped ? ['water', 'weed', 'tend'][i % 3]! : null, locked: false, action: mature ? picked ? null : 'harvest' : helped ? null : ['water', 'weed', 'tend'][i % 3]! as FarmTool, level: 1, label: mature ? picked ? '留给邻居' : `${cropFor(p.crop).name} · 摘一份` : helped ? '已帮忙照料' : '帮忙照料' }
    }) }
  }
  const layout=editing.value?(arrangedLayout.value ?? villageItems.value):farm.value.layout
  const frontier = new Set(layout?[]:frontierPlots(farm.value.landSlots))
  const owned = new Map(farm.value.landSlots.map((slot, index) => [slot, index]))
  return { layout, smartPreview: editing.value && !!arrangedLayout.value, editing:editing.value, gardenPage: 0, farmId: farm.value.id, weather: currentWeather.value.id, richWeather: richWeather.value, loading: loading.value, unlocked: farm.value.unlocked, helper: farm.value.helper, readyReward: hasReward.value, landSlots: farm.value.landSlots, buildings: buildingPreview.value ? { ...farm.value.buildings, [buildingPreview.value.id]: buildingPreview.value.stage } : farm.value.buildings, visiting: false, dog: farm.value.dog, focus: editing.value ? null : viewFocus.value, badges: farm.value.weeklyBadges, irrigation: farm.value.irrigation, decorations: farm.value.decorations, plots: Array.from({ length: MAX_PLOTS }, (_, slot) => {
    const i = layout && !placedSlots.value.has(slot) ? undefined : owned.get(slot)
    if (i === undefined) return { crop: null, phase: 'empty', wet: false, care: null, action: null, locked: true, expandable: frontier.has(slot), frontier: frontier.has(slot), selected: panel.value === 'expand' && expansionQuote.value?.slot === slot, level: 1, label: frontier.has(slot) ? `${unlockCost(farm.value)} 金币` : '待开垦' }
    const p = farm.value.plots[i]!
    const phase = plotPhase(p, now.value, i), care = careNeeded(p, now.value, i), locked = false
    const careLabel = care && p.plan !== 'quick' ? `${remaining(p.readyAt)} · 可${({ water: '浇水', weed: '除草', tend: '除虫' })[care]}` : care ? careNames[care] : ''
    const baseLabel = phase === 'spent' || phase === 'dead' ? phase === 'dead' ? '已枯萎 · 清理' : '残株 · 清理' : !p.crop ? `播种 · Lv.${p.landLevel}` : care ? careLabel : phase === 'ready' ? `${cropFor(p.crop).name} · 收获` : `${remaining(p.readyAt)}${seasonsFor(p.crop) > 1 ? ` · 第${p.season}季` : ''}`
    const label = baseLabel + (p.crop && p.rainWatered ? ' · 天然降水已浇灌' : '') + (p.crop && p.fertilized ? ' · 本季已施肥' : selectedTool.value === 'fertilize' && p.crop && phase !== 'ready' && !care ? ` · 施肥可提前${remainingDuration(Math.min(p.duration * .2, Math.max(0, p.readyAt - now.value)) / 1000)}` : '')
    return { crop: p.crop, phase, wet: p.watered, spray: wateringReceipt(p), care, action: plotTool({ phase, care, wet: p.watered, locked, fertilized: p.fertilized }, selectedTool.value), locked, number: i + 1, expandable: false, frontier: false, level: p.landLevel, upgradeCost: landUpgradePrice(i, p.landLevel), label }
  }) }
})
const sceneState = liveSceneState
function notify(message: string, error = false) {
  window.clearTimeout(toastTimer); toastVisible.value = true; toastTimer = window.setTimeout(() => { toastVisible.value = false }, 3800)
  announcement.value = message; noticeError.value = error; modalNotice.value = message
}
function tone() {
  if (!soundEnabled.value) return
  try {
    audio ??= new AudioContext(); void audio.resume()
    const osc = audio.createOscillator(), gain = audio.createGain()
    osc.type = 'sine'; osc.frequency.setValueAtTime(660, audio.currentTime); osc.frequency.exponentialRampToValueAtTime(990, audio.currentTime + .12)
    gain.gain.setValueAtTime(.045, audio.currentTime); gain.gain.exponentialRampToValueAtTime(.001, audio.currentTime + .2)
    osc.connect(gain); gain.connect(audio.destination); osc.start(); osc.stop(audio.currentTime + .21)
  } catch { soundEnabled.value = false }
}
function toggleSound() { soundEnabled.value = !soundEnabled.value; tone() }
function flash(index: number, text: string, kind: string = selectedTool.value) { window.clearTimeout(effectTimer); effect.value = { index, text, key: performance.now(), kind }; effectTimer = window.setTimeout(() => { effect.value = null }, 900) }
let knownCrops = new Set<CropId>()
function changed(message: string) {
  const available = unlockedCrops(farm.value), added = available.filter(crop => !knownCrops.has(crop.id))
  knownCrops = new Set(available.map(crop => crop.id))
  if (added.length) message += ` 新品种解锁：${added.map(crop => crop.name).join('、')}。`
  farm.value.lastSeen = Date.now(); notify(message); tone(); markChanged() }
function chooseTool(tool: FarmTool) {
  tray.value = null
  selectedTool.value = tool
  fieldPanel.value = tool === 'plant' && fieldPanel.value !== 'seeds' ? 'seeds' : null
}
function closeFieldPanel() {
  const target = '.dock-tool-toggle'
  fieldPanel.value = null
  document.querySelector<HTMLButtonElement>(target)?.focus()
}
function selectSeed(id: CropId) {
  if (!cropAccess.value[id].unlocked) { notify(`${cropFor(id).name}：${cropAccess.value[id].label}后解锁。`, true); return }
  selectedCrop.value = id; selectedTool.value = 'plant'
  if (!farm.value.seeds[id]) openPanel('shop')
}
function workPlot(index: number) {
  if (loading.value) return
  fieldPanel.value = null
  now.value = Date.now()
  advanceHelper(now.value)
  settleClock(now.value)
  if (index < 0 || index >= farm.value.unlocked) return
  const plot = farm.value.plots[index]!
  const phase = plotPhase(plot, now.value, index)
  const tool = plotTool({ phase, care: careNeeded(plot, now.value, index), wet: plot.watered, locked: false, fertilized: plot.fertilized }, selectedTool.value)
  if (!tool) { notify(`${cropFor(plot.crop!).name}正在生长，距离成熟还有 ${remaining(plot.readyAt)}。`); return }
  if (tool === 'harvest') {
    const result = harvest(farm.value, index, now.value)
    if ('error' in result) { notify(result.error, true); return }
    flash(index, `+${result.amount}`); if (effect.value) effect.value.kind = 'harvest'
    changed(`收获 ${result.amount} 份${cropFor(result.crop).name}${farm.value.plots[index]!.crop ? '，下一季正在生长。' : '，清理残株后可重新播种。'}`)
  } else {
    const actions = { plant: () => plant(farm.value, index, selectedCrop.value, now.value, 'steady'), water: () => water(farm.value, index, now.value), weed: () => weed(farm.value, index, now.value), tend: () => tend(farm.value, index, now.value), fertilize: () => fertilize(farm.value, index, now.value), clear: () => clearPlot(farm.value, index, now.value), upgrade: () => upgradeLand(farm.value, index) }
    const error = actions[tool]()
    if (error) { notify(error, true); return }
    const messages = { plant: `${cropFor(selectedCrop.value).name}已种下，${wateringReceipt(plot) ? '喷灌器正在浇水' : plot.rainWatered ? '雨水已浇湿土地' : '记得浇水照料'}。`, water: plot.plan === 'quick' ? '土壤喝饱水，作物继续生长。' : '浇水完成，这一季会多一份收成。', weed: plot.plan === 'quick' ? '杂草清理完成，作物继续生长。' : '杂草已清理，这一季会多一份收成。', tend: plot.plan === 'quick' ? '虫害已清除，作物继续生长。' : '虫害已清除，这一季会多一份收成。', fertilize: '施肥完成，生长加速了。', clear: '菜地已清理，可以播种了。', upgrade: `土地升级到 ${plot.landLevel} 级，生长更快，收成更多。` }
    flash(index, tools.find(t => t.id === tool)!.name, tool); changed(tool === 'fertilize' ? `施肥完成，${plotPhase(plot, now.value, index) === 'ready' ? '作物已经成熟，可以收获了。' : `约 ${remaining(plot.readyAt)}后成熟。`}` : messages[tool])
  }
}

function buy(id: CropId) { if (loading.value) return; const error = buySeeds(farm.value, id, buyQuantity.value); if (error) notify(error, true); else changed(`买到 ${buyQuantity.value} 袋${cropFor(id).name}种子。`) }
function sellCrop(id: CropId) { if (loading.value) return; const coins = sell(farm.value, id, Date.now()); if (coins) changed(`已出售${cropFor(id).name}，获得 ${coins} 金币。`) }
function deliver() {
  if (loading.value) return
  const order = currentOrder.value; if (!order) return
  const error = submitOrder(farm.value, Date.now())
  if (error) { notify(error, true); return }
  changed(farm.value.completed ? '丰收节 12 份订单全部完成！你的农场通关了，继续种菜吧。' : `完成“${order.name}”，金币和经验已收入囊中。`)
  records.record({ id: farm.value.id, game: 'farm', score: farm.value.xp, won: farm.value.completed })
}
function expand() {
  if (loading.value || panel.value !== 'expand' || !expansionQuote.value) return
  const quote = expansionQuote.value
  if (quote.farmId !== farm.value.id || quote.count !== farm.value.unlocked || quote.generation !== generation) { closePanel(); return }
  const index = farm.value.unlocked, error = unlockPlot(farm.value, quote.slot)
  if (error) { notify(error, true); return }
  closePanel()
  flash(index, '新地开垦', 'expand')
  const milestone = reachedEstateMilestone(farm.value.unlocked)
  changed(milestone ? `${milestone.name}达成！获得 ${milestone.coins.toLocaleString()} 金币，胡萝卜、向日葵种子各 ${milestone.seeds} 份。` : `第 ${index + 1} 块菜地已开垦，可以播种了。`)
}
function adopt() { if (loading.value) return; const error = buyDog(farm.value); if (error) notify(error, true); else changed('看门狗已经到家，成熟后的作物有人守护了。') }
function visit(neighbor: Neighbor | null) { closeActivity(); tray.value = null; fieldPanel.value = null; activeNeighbor.value = neighbor; effect.value = null; notify(neighbor ? `来到${neighbor.name}，看看哪些作物成熟了。` : '回到自己的菜园了。') }
function availableNeighbor(neighbor: Neighbor) { return neighborPlots(neighbor, now.value).filter(p => now.value >= p.readyAt && farm.value.neighbors[p.key] !== p.cycle).length }
function pickNeighbor(index: number) {
  if (!activeNeighbor.value || loading.value) return
  const neighbor = activeNeighbor.value, current = Date.now(), plot = neighborPlots(neighbor, current)[index]
  if (!plot) { notify('这片土地正在休耕。'); return }
  if (current < plot.readyAt) {
    const error = helpNeighbor(farm.value, neighbor, index, current)
    if (error) notify(error, true)
    else { flash(index, '谢谢帮忙'); if (effect.value) effect.value.kind = ['water', 'weed', 'tend'][index % 3]!; changed(`帮${neighbor.name}${['浇水', '除草', '除虫'][index % 3]}，获得 3 金币和 3 经验。`) }
    return
  }
  const result = steal(farm.value, neighbor, index, current)
  if ('error' in result) { notify(result.error, true); return }
  if (result.caught) { notify('看门狗发现了你，这次空手而归。', true); markChanged() }
  else { flash(index, '+1'); if (effect.value) effect.value.kind = 'harvest'; changed(`从${neighbor.name}摘到 1 份${cropFor(result.crop).name}。`) }
}
function buyFeed() { if (loading.value) return; const error = buyFertilizer(farm.value); if (error) notify(error, true); else changed('买到 3 袋生长肥料。') }
function weeklyReward() { if (loading.value) return; const error = claimWeekly(farm.value, Date.now()); if (error) notify(error, true); else changed(farm.value.weekly.claimed === 3 ? `本周目标完成，「${thisWeek.value.decoration}」已装点庄园。` : '本周奖励已领取，金币、种子和肥料都收好了。') }
function dailyReward() { if (loading.value) return; const error = claimDaily(farm.value, Date.now()); if (error) notify(error, true); else changed('小心愿完成，获得 40 金币、2 袋肥料和 20 经验。') }

function produce(id: ProductId) { if (loading.value) return; const error = startProduction(farm.value, id, Date.now()); if (error) notify(error, true); else changed(`${recipeFor(id).name}已加入工坊，做好后会放入仓库。`) }
function sellMade(id: ProductId) { if (loading.value) return; const coins = sellProduct(farm.value, id); if (coins) changed(`售出${recipeFor(id).name}，获得 ${coins} 金币。`) }
function deliverMarket() { if (loading.value) return; const coins = marketOrder(farm.value).coins, error = deliverMarketOrder(farm.value, Date.now()); if (error) notify(error, true); else changed(`委托完成，获得 ${coins} 金币。集市又有新订单了。`) }
function collectMastery(id: CropId) { if (loading.value) return; const error = claimMastery(farm.value, id); if (error) notify(error, true); else changed(`${cropFor(id).name}收藏进阶，金币、种子和肥料已收好。`) }
async function placeSprinkler() {
  openEditor(); await nextTick(); editor.value?.choose('sprinkler')
}
function installIrrigation(region: number) {
  if (loading.value || saveStatus.value === 'conflict') return
  const error = buyIrrigation(farm.value, region, Date.now())
  if (error) return notify(error, true)
  changed('喷灌器已收入建造库存，请选一格空草地安装。'); void placeSprinkler()
}
function decorate(id: typeof DECORATIONS[number]['id']) { if (loading.value) return; const error = buyDecoration(farm.value, id); if (error) notify(error, true); else changed(`${DECORATIONS.find(d => d.id === id)!.name}已经建好，去庄园看看吧。`) }
function openHelper(action?: HelperAction) {
  if (helperCrops.value === null) {
    const available = CROPS.filter(crop => cropAccess.value[crop.id].unlocked && farm.value.seeds[crop.id] > 0)
    helperCrops.value = [available.find(crop => crop.id === selectedCrop.value)?.id ?? available[0]?.id].filter((id): id is CropId => !!id)
  }
  if (action) helperAction.value = action
  openActivity('helper')
}
function toggleHelperCrop(crop: CropId) {
  if (helperSelection.value.includes(crop)) helperCrops.value = helperSelection.value.filter(id => id !== crop)
  else if (cropAccess.value[crop].unlocked && farm.value.seeds[crop] > 0) helperCrops.value = [...helperSelection.value, crop]
}
async function reloadHelperCloud() {
  if (helperReloading.value) return
  helperReloading.value = true; helperReloadError.value = ''
  try {
    await reloadCloud()
    if (saveStatus.value === 'conflict') helperReloadError.value = '暂时未能载入，请稍后重试。'
  } finally { helperReloading.value = false }
}
function startHelper() {
  if (helperDisabledReason.value || activeNeighbor.value) return
  const error = hireHelper(farm.value, helperAction.value, helperSelection.value, Date.now())
  if (error) { notify(error, true); return }
  closeActivity()
  changed(`阿树接下了${farm.value.helper!.steps.length}块地的农活，正在出发。`)
}
function advanceHelper(time: number, announce = true) {
  const result = settleHelper(farm.value, time)
  if (result.changed) { markChanged() }
  if (result.finished && announce) notify(`阿树忙完了，完成 ${result.finished.worked} 块地${result.finished.refunded ? `，退回 ${result.finished.refunded} 金币` : ''}。`)
}

async function openPanel(value: NonNullable<typeof panel.value>, slot?: number) {
  closeActivity(); tray.value = null; fieldPanel.value = null
  modalNotice.value = ''
  if (value === 'shop') seedSearch.value = ''
  const target = slot ?? frontierPlots(farm.value.landSlots)[0]
  if (value === 'expand' && (target === undefined || !frontierPlots(farm.value.landSlots).includes(target))) return
  expansionQuote.value = value === 'expand' ? { farmId: farm.value.id, slot: target!, count: farm.value.unlocked, generation } : null
  panel.value = value
  await nextTick()
  if (panel.value === value && !dialog.value?.open) dialog.value?.showModal()
}
function closePanel() { dialog.value?.close(); panel.value = null; expansionQuote.value = null }
function dismissBackdrop(event: MouseEvent) { const target = dialog.value; if (target && event.target === target) { const r = target.getBoundingClientRect(); if (event.clientX < r.left || event.clientX > r.right || event.clientY < r.top || event.clientY > r.bottom) closePanel() } }
function localSnapshot() { return encodeProgress(farm.value, baseVersion, dirty) }
function persistLocal() {
  try { localStorage.setItem(storageKey(), localSnapshot()); return true } catch { return false }
}
function markChanged() {
  dirty = true; revision++
  persistLocal()
  if (saveStatus.value !== 'conflict') {
    saveStatus.value = 'pending'
    window.clearTimeout(debounce); debounce = window.setTimeout(saveRemote, 800)
  }
}
function saveRemote() {
  const userId = auth.user?.id, stamp = generation
  const writable = () => userId && auth.user?.id === userId && stamp === generation && !loading.value && !readIssue.value && saveStatus.value !== 'conflict' && baseVersion !== null && dirty
  if (!writable()) return
  // Coalesce autosave/visibility/exit and take the snapshot when its turn starts.
  queue = queue.then(async () => {
    if (!writable()) return
    const sent = revision
    saveStatus.value = 'saving'
    try {
      const saved = await saveTokenParkProgress('farm', JSON.stringify(farm.value), baseVersion!)
      if (stamp !== generation || userId !== auth.user?.id) return
      if (!saved?.updated_at) throw new Error('Missing farm save revision')
      baseVersion = saved.updated_at; dirty = sent !== revision
      saveStatus.value = dirty ? 'pending' : 'saved'
      if (alive) persistLocal()
    } catch (error) {
      if (stamp !== generation || userId !== auth.user?.id) return
      if ((error as { status?: number })?.status === 409) {
        saveStatus.value = 'conflict'
        if (alive) notify('其他页面已更新农场。本机进度已保留，可载入云端继续。', true)
      } else saveStatus.value = 'pending'
    }
  })
}
function reloadCloud() { return load(true) }
async function load(retry = false) {
  if (retry && reading.value) return
  closeEditor()
  const userId = auth.user?.id, stamp = ++generation, key = storageKey()
  const current = () => alive && stamp === generation && userId === auth.user?.id
  const wasConflict = retry && saveStatus.value === 'conflict'
  const wasProtected = retry && (readIssue.value === 'unreadable' || readIssue.value === 'backup')
  const previousIssue = readIssue.value
  reading.value = true; window.clearTimeout(debounce)
  if (!retry) {
    hasPlayableCache.value = false; dirty = false; baseVersion = null; readIssue.value = ''; saveStatus.value = 'saved'
    parkName.value = ''; tray.value = null; fieldPanel.value = null
  }
  profileFailed.value = false
  if (!parkName.value) {
    try {
      const profile = await getTokenParkProfile()
      if (!current()) return
      parkName.value = profile.game_name
      if (!parkName.value) { reading.value = false; return }
    } catch {
      if (!current()) return
      profileFailed.value = true; reading.value = false
      return
    }
  }
  let raw: string | null = null
  if (retry && hasPlayableCache.value && !wasProtected) raw = localSnapshot()
  else { try { raw = localStorage.getItem(key) } catch { /* Cloud-only browsing. */ } }
  const local = decodeProgress(raw, Date.now())
  if (!retry) {
    farm.value = local?.farm ?? createFarm(Date.now()); hasPlayableCache.value = !!local
    activeNeighbor.value = null; helperCrops.value = null; helperReloadError.value = ''
  }
  try {
    if (!userId) throw new Error('No player')
    const progress = await getTokenParkProgress('farm')
    if (!current()) return
    const remote = progress && restoreFarm(progress.state, Date.now())
    if ((progress !== null && (!remote || !progress?.updated_at)) || (progress === null && raw !== null && !local)) {
      readIssue.value = 'unreadable'; return
    }
    // A blank token is permission to INSERT only after a confirmed empty GET.
    const token = progress?.updated_at ?? ''
    const useLocal = !!local && !wasConflict && (remote ? local.dirty && local.base === token && local.farm.id === remote.id : !local.base)
    if (!useLocal && raw !== null && (!local || local.dirty)) {
      // One bounded recovery copy; do not destroy the only copy if quota is full.
      try { localStorage.setItem(`${key}:backup`, raw) } catch { readIssue.value = 'backup'; return }
    }
    farm.value = useLocal ? local.farm : remote ?? createFarm(Date.now())
    baseVersion = token; dirty = useLocal || !remote || JSON.parse(progress!.state).version !== farm.value.version
    readIssue.value = ''; hasPlayableCache.value = true; saveStatus.value = dirty ? 'pending' : 'saved'
    activeNeighbor.value = null
    if (retry) notify('已载入云端农场，可以继续经营了。')
  } catch {
    if (!current()) return
    if (wasConflict || wasProtected) {
      readIssue.value = previousIssue; notify('云端暂时无法连接，本机进度仍然保留。', true); return
    }
    readIssue.value = 'offline'; saveStatus.value = 'pending'
    if (!local) return // No verified cache: never persist a placeholder.
    farm.value = local.farm; baseVersion = local.base; dirty = local.dirty; hasPlayableCache.value = true
  } finally { if (current()) reading.value = false }
  knownCrops = new Set(unlockedCrops(farm.value).map(crop => crop.id))
  advanceHelper(Date.now(), false); settleClock(Date.now()); persistLocal()
  if (dirty) { window.clearTimeout(debounce); debounce = window.setTimeout(saveRemote, 800) }
}
function settleClock(time: number) {
  const f = farm.value, day = f.daily.day, week = f.weekly.week, jobs = f.jobs.length
  const missed = settle(f, time)
  // Crop growth is reconstructed from timestamps. Advancing the screen clock
  // alone is not a reason to send the entire farm or invalidate another tab.
  if (missed || f.daily.day !== day || f.weekly.week !== week || f.jobs.length !== jobs) markChanged()
  if (missed) notify(`邻居摘走了 ${missed} 份成熟作物，其余收成还在地里。`)
}
function onKey(event: KeyboardEvent) {
  if (loading.value) return
  if(editing.value){if(event.key==='Escape')editor.value?.escape();return}
  if (activity.value) { if (event.key === 'Escape') closeActivity(); return }
  if (buildingPreview.value && !panel.value) { if (event.key === 'Escape') { stopBuildingPreview(); event.preventDefault() } return }
  if (event.key === 'Escape' && tray.value) {
    const trigger = tray.value === 'more' ? moreButton.value : document.querySelector<HTMLButtonElement>('.dock-tool-toggle')
    tray.value = null; trigger?.focus(); return
  }
  if (event.key === 'Escape' && fieldPanel.value && !panel.value) { closeFieldPanel(); event.preventDefault(); return }
  if (event.ctrlKey || event.metaKey || event.altKey || panel.value || ['INPUT', 'TEXTAREA', 'SELECT'].includes((event.target as HTMLElement)?.tagName)) return
  const tool = tools.find(t => t.key === event.key)
  if (tool) {
    selectedTool.value = tool.id; fieldPanel.value = null; tray.value = null; event.preventDefault()
    document.querySelector<HTMLElement>(`.farm-dock [data-tool="${tool.id}"]`)?.scrollIntoView?.({ block: 'nearest', inline: 'nearest' })
  }
}
function onHidden() { if (!loading.value && dirty) saveRemote() }
watch([viewFocus, activeNeighbor], () => { fieldPanel.value = null; if (buildingPreview.value) stopBuildingPreview(false) })
watch(() => auth.user?.id, () => { buildingPreview.value = null; closeActivity(); closePanel(); void load() }, { flush: 'sync' })
onMounted(() => {
  void load(); document.addEventListener('keydown', onKey); document.addEventListener('visibilitychange', onHidden)
  timer = window.setInterval(() => {
    now.value = Date.now()
    if (loading.value) return
    advanceHelper(now.value)
    settleClock(now.value)
    if (dirty && Math.floor(now.value / 1000) % 30 === 0) saveRemote()
  }, 1000)
})
onBeforeUnmount(() => { onHidden(); alive = false; window.clearInterval(timer); window.clearTimeout(debounce); window.clearTimeout(effectTimer); window.clearTimeout(toastTimer); document.removeEventListener('keydown', onKey); document.removeEventListener('visibilitychange', onHidden); dialog.value?.close(); void audio?.close() })
</script>
<style scoped src="@/games/token-farm/farm.css"></style>
