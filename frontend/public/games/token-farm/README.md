# TOKEN 农场美术资源

## 2026-11-20 村口建筑与人物服饰

农舍的老虎窗使用已收录的 Quaternius 瓦顶、拱窗和百叶窗组件，阁楼圆窗、花槽、工坊布篷和风车帆由项目建模。三位角色沿用 KayKit 的骨骼动画，草编帽、格纹软帽和花头巾分别随各自的头部骨骼运动。原模型的作者与许可见 `models/manifest.json`。

草编、软呢、雏菊印花和青白条纹是用 Gugugaga `gpt-image-2.6` 生成的项目贴图。1024px 原图经过分区裁剪和缩放，输出四张 256px WebP。提示词、尺寸、处理脚本和 SHA-256 均在 `materials/village-lane/manifest.json` 中。游戏从本站加载这些素材。

## 2026-11-17 作物库存插画统一

新增的 48 种作物现改用用户授权的图片接口及 `gpt-image-2.6`，通过 imagegen skill 自带 CLI fallback 逐品种生成 1024×1024、high 的细节插画。蔬果使用采收后的果实、根茎或叶束，花卉使用花束或花枝；前面原有的 12 张插画保留。它们用于商店、仓库、种子选择、订单和收藏，不替换田间的 Three.js 六阶段植株模型。

当前 48 张图片的来源、参数、处理方法和 SHA-256 以 `crop-variety-manifest.json` 为准，完整提示词在 `crop-illustration-prompts.json`。原图保存在本机忽略目录 `output/imagegen/farm-crop-illustrations/sources/`。本轮生成跨越 11 月 16 日至 17 日，逐张裁去边缘连通的浅色背景后，保留浅色花瓣与根茎细节，统一为 320×320 透明 WebP（主体最长边 286px、quality 90）。处理脚本为 `frontend/tools/prepare-farm-crop-illustrations.py`，只读本地图片，不访问玩家或 API。

可复用接口技能安装在本机 `~/.codex/skills/gugugaga-imagegen/`；密钥仅存于仓库外的私密配置，未写入项目素材、提示词或文档。生图只发生在素材制作时，玩家游玩仍只读取本站静态文件，不调用图片 API。下方“原创 Three.js 渲染图”的条目记录旧版库存插画来源；其植株模型仍用于田间生长展示。

## 2026-11-16 扩充至 60 种作物

本次新增 32 种，包含 14 种蔬菜、10 种瓜果、8 种花卉。新增植物模型位于 `expandedCropModels.ts`，种子、叶型、花苞、果实和成熟外观均为项目原创，复用已有几何与材质缓存，不含外部下载或生图请求。

前次 16 种和本次 32 种共 48 张透明 WebP，由相同模型离线渲染，合计约 209 KiB，清单及 SHA-256 见 `crop-variety-manifest.json`。现有原始 12 种插画继续保留各自的来源记录。重建仍使用 `frontend/tools/render-farm-crops.mjs`，默认输出目录为 `output/farm-crop-library60/`，可用 `FARM_ART_OUTPUT` 改变；脚本拦截全部 API，不打开游戏或用户存档。

本次新增品种一览位于 `output/farm-crop-library60/new-32-species.png`，48 种六阶段对照位于同目录 `growth-stages.png`。作物商城图已改用下方 2026-11-17 生成的精细插画；这里提到的原模型渲染图现仅用于田间阶段和程序模型的来源记录。下方 28 种阶段的记录为此前实施过程。

## 2026-11-16 新作物插图与植株

新增生菜、白萝卜、土豆、豌豆、黄瓜、茄子、甜椒、西兰花，以及雏菊、金盏花、波斯菊、风信子、百合、绣球花、牡丹、大丽花。全部为项目原创的 Three.js 植株、种子、果实和花卉几何，具备六个生长阶段，复用场景中的几何与材质缓存。没有引入外部作品、下载素材或图片模型服务。

商店与仓库的 16 张 320×320 透明 WebP，由同一份植株模型离线渲染后以 Pillow 转换，合计约 124 KiB。文件、来源、生成脚本与 SHA-256 见 `crop-variety-manifest.json`；阶段对照在 `output/farm-crop-variety/growth-stages.png`。

重建需本地 Vite、Playwright 与 Chromium：用 `FARM_PLAYWRIGHT_MODULE` 指向 Playwright 的模块，`FARM_CHROME_PATH` 指向浏览器，执行 `node frontend/tools/render-farm-crops.mjs`。默认 Vite 为 `http://localhost:3000`，可用 `FARM_DEV_ORIGIN` 调整；脚本只打开独立绘图页面，拦截所有 API，不加载农场或登录态，导出 PNG 至 `output/farm-crop-variety/`，随后转换为同名 WebP。新增渲染图与原有授权美术分别保留原来源记录。

## 2026-11-16 扩展庄园

连续农田扩展至 400 块、20×20，前 144 个位置与既有模型素材保持兼容。地界、围栏、道路、花篱、两侧树木和喷灌立杆随种植范围调整，没有新增外部素材或运行时网络资源。满图与手机验收截图位于 `output/farm-organic-growth/`，经营数值见 `frontend/src/games/token-farm/GAMEPLAY.md`。

## 2026-11-16 原生工具光标

八种工具光标由已有授权的工具 WebP 渲染图缩制为 48×48 透明 PNG，并添加项目原创指针，热点为 `(4, 4)`。浏览器直接绘制光标，不再用随场景帧更新位置的浮动图片。没有新增下载或生图请求，既有工具的作者、许可与 CC BY 署名继续保留。

素材、派生来源和 SHA-256 见 `tools/cursors/manifest.json`、`tools/cursors/README.md`；重建脚本为 `frontend/tools/generate-farm-cursors.py`，仅准备素材时需要 Pillow。

## 2026-11-15 雇佣园丁

增加 Kay Lousberg 的 KayKit Adventurers Character Pack 1.0 CC0 绑定骨骼人物，约 499 KiB。本地裁去武器/披风、保留行走和交互动画，添加项目原创草帽与农具，作为场景中可雇佣的园丁阿树。来源、许可与哈希见 `models/kaykit-gardener/README.md`、`LICENSE.txt`、`manifest.json`，总清单同步登记；此前鸡和工具的 CC BY 署名继续保留。

园丁在田间步行、干活并返回，显示实际进度；动作、路线和游戏结算在浏览器运行。此次没有图片生成请求，面板沿用既有园丁肖像。本地模型加载失败时保留任务结算和底部雇佣入口，不阻塞玩家种植。

## 2026-11-15 连续农田布局

复用现有本地模型与材质，没有新增图片生成或下载。农田改为连续相邻的 144 块布局，北侧保留建筑与农具，两侧安置树木、灯具和喷灌立杆；石径不穿过种植区。边缘荒地使用现有程序几何表现草丛、石块和虚线边界，开垦时播放土粒和田床出现动画。地界按农田需要延伸；规则见 `docs/token-farm-continuous-land.md`。

## 2026-11-14 鸡与农具模型

鸡由本地下载的完整母鸡模型替换，添加轻微漫步、低头啄食和步态摆腿。种子、浇水、除草、除虫、施肥、收获、清理和升级工具统一显示对应的 3D 模型渲染图，点击工具后也以相同图像做动作动画；部分模型放在三维农场中作为道具。

| 素材 | 作者与许可 | 来源 | 用途 |
| --- | --- | --- | --- |
| Hen | Poly by Google，CC BY 3.0 | [Poly Pizza](https://poly.pizza/m/8Unya0rw9tR) | 三只散养母鸡 |
| Watering Can | CreativeTrio，CC0 | [Poly Pizza](https://poly.pizza/m/b2R90QehIt) | 工具图、农场道具 |
| Hand Rake | Jarlan Perez，CC BY 3.0 | [Poly Pizza](https://poly.pizza/m/b5lg0YPzWCu) | 除草工具图、农场道具 |
| Spray Bottle | J-Toastie，CC BY 3.0 | [Poly Pizza](https://poly.pizza/m/uQ6VGKpkWm) | 除虫工具图 |
| Shovel、Basket、Sack、Hammer | Avramania，CC0 | [免费模型合集](https://avramania.itch.io/free-collection) | 铲子、收获篮、种子袋和升级锤 |

作者、许可和归一化后模型 SHA-256 记录在 `tools/manifest.json`；CC BY 素材的署名文件与模型保存在 `models/poly-google/`、`models/jarlan-perez/`、`models/j-toastie/`。Avramania 的许可原文在 `models/avramania/License.txt`。工具 WebP 是从本地模型在 Three.js 中渲染的缩略图，玩家页面只加载本站资源。

新增 3D 模型和工具缩略图共约 0.56 MiB。没有使用生图服务。鸡、树木、作物和工具动作都在浏览器内运行；模型读取失败不会阻断种植操作。

## 2026-11-13 连续庄园与建设外观

本轮在既有素材基础上扩建三维场景，没有新增下载模型或图片生成请求。`terrain.ts` 用共享几何和材质构建连续地表、围栏及石径，随土地开垦向南延伸；`sceneryAssets.ts` 复用下方已列来源的本地 CC0 自然模型，在新增地界两侧配置树木。

`estateModels.ts` 为五类建筑各增加两个可购买的外观阶段：小屋门廊、窗台花箱及玻璃花房；工坊仓棚、货架和侧屋；风车木台、栏杆和粮仓；荷塘石岸、荷花与拱形木桥；果园花篱、长椅、果树与路灯。新增部分由项目程序几何和共享材质组成，玻璃花房使用局部半透明材质，与既有不透明窗户分别处理。果园开花树和果树复用现有自然模型。

新增地表与建设模型按材质合批；远景减少作物实例，离开页面释放新增几何、玻璃材质与树木实例。建设等级保存在 v6 农场 JSON 中，旧 v1–v5 存档补入五类一级建筑。模型与动画在浏览器运行，玩家游玩不调用图片 API。

## 基础美术版本：2026-11-12 全面细化

场景使用统一的柔和田园配色、真实 Three.js 几何与本地贴图。基础素材以本节为准，最新建设增量见上节；下面保留前几轮资源的历史来源，旧 KayKit 木屋、旧白桦和 Kenney 花丛已经不再加载。

### 当前导入的免费 CC0 模型

| 素材包 | 使用内容 | 本地目录 |
| --- | --- | --- |
| [Quaternius Stylized Nature MegaKit](https://quaternius.com/packs/stylizednaturemegakit.html) / [免费下载页](https://quaternius.itch.io/stylized-nature-megakit) | CommonTree 1/3/5 替换六棵树；花灌木、蕨类、两组野花、石头 | `models/nature-megakit/` |
| [Quaternius Medieval Village MegaKit](https://quaternius.com/packs/medievalvillagemegakit.html) / [免费下载页](https://quaternius.itch.io/medieval-village-megakit) | 陶瓦屋顶、拱门、木窗和百叶窗、砖烟囱、爬藤、木车；房屋墙体和山墙由项目组合生成 | `models/village-megakit/` |
| [Kenney Food Kit 2.0](https://kenney.nl/assets/food-kit) | 市场摊位的五种蔬果 | `models/kenney/` |
| [Avramania Free Low-Poly Medieval Collection](https://avramania.itch.io/free-collection) | CC0 独轮车模型，1:1 米制，1,736 三角面 | `models/avramania/` |

下载的是两个 MegaKit 的 **STANDARD 免费版**，没有购买或使用 PRO/SOURCE 包。包内 CC0 原文分别保存为 `LICENSE.txt`。两个新包的所选模型及贴图合计约 2.1 MiB；所有模型文件和 SHA-256 在 `models/manifest.json`。

独轮车从 Avramania 免费合集单独提取，包内 `License.txt` 与 `ReadMe.txt` 一并保留。鸡不是该合集的一部分；场景里的三只鸡由 `src/games/token-farm/farmChicken.ts` 使用项目几何生成，并带有轻微呼吸、摆身和啄食动作。

原始几何保留，配套颜色/法线/粗糙度贴图压为最长边 512 的 WebP。自然包的顶点颜色属于原引擎的动画控制数据，在 Three.js 中禁用，以免当作颜色变黑。树叶保留透明遮罩，改为柔和灰绿配色、向外的树冠法线和双面一致照明，关闭叶片自身接收阴影避免黑斑，仍投影到地面；树干、建筑与作物接收场景阴影。窗户在模型层改成青绿色不透明玻璃以避免叠层排序。原始下载包只留本机临时目录，不随应用发布。

### 本轮生成并接入的图片

使用用户已授权的 API、`gpt-image-2.6`、imagegen skill 自带 CLI fallback，三次生成均为 1024×1024、high。完整提示词与参数保存在 [`polish-prompts.json`](polish-prompts.json)，不含凭据。处理记录：

- `materials/meadow.webp`：柔和手绘草地原图缩至 512×512；地面重复由 16×14 降为 5×4.5。
- `materials/{painted-roof,painted-wood,plaster,garden-soil}.webp`：建筑/土壤图精确按 2×2 裁成 512×512。木纹、陶瓦、灰泥及泥土用于实际三维几何。
- `{sunflower,tulip,rose,lavender}.webp`：花卉图按 2×2 裁剪并缩为 256×256，用于种子袋、商店、仓库、订单、收藏，替换之前的花卉 SVG。
- 原始 PNG 保存在本地 `output/imagegen/token-farm-polish/{meadow,cottage-materials,flower-icons}-source.png`；运行时仅使用本目录内已持久化的 WebP。

图像只在制作过程中生成，玩家进入游戏不调用图片 API。模型和贴图从本站静态目录加载，渲染、风车/树木动画、作物阶段由浏览器执行。模型失败时保留可操作的程序几何；离开页面释放加载资源，加载期间离开也会清理迟到的资源。

菜地提示对齐三维土壤表面的中心。空地和正常生长的作物默认不显示常驻图标；浇水、除草、除虫、收获与残株清理提示在需要时显示，完成后隐藏。鼠标悬停或键盘聚焦可查看菜地编号、作物名称与倒计时，以及可用操作；可用画面点选或菜地列表操作。保留减少动态效果支持。2026-11-12 这一轮美术改动未改变当时的 v5 存档、成长周期、金币或 144 块地扩建规则；当前连续地图和 v6 建设状态见上节。

## 以下为历史制作记录


## 2026-11-12 菜园扩建与在线素材筛选

新增本地三维模型约 0.7 MiB。运行时只请求本站静态文件，不请求作者网站。所有导入模型的来源页与包内许可都已核对为 CC0；许可原文保留在 `models/` 各作者目录中，所选文件与 SHA-256 见 `models/manifest.json`。

| 来源 | 已采用内容 | 处理 |
| --- | --- | --- |
| [Quaternius Ultimate Stylized Nature](https://quaternius.com/packs/ultimatestylizednature.html) | BirchTree_1、BirchTree_4 两棵带贴图的白桦树 | 保留原始几何与二进制文件；树皮与透明叶片贴图压到最长边 512 的 WebP；省略原包约 22 MB 的树皮法线图；叶片改为 alpha mask 以避免透明排序错误。包内通用 License.txt 的标题写有 Ultimate Platformer Pack，下载源自然素材页本身也明确标 CC0，原文未修改。 |
| [KayKit Medieval Builder Pack](https://kaylousberg.itch.io/kaykit-medieval-builder-pack) | house 木屋 | 使用免费包，不含付费素材；按场景高度归一化，成功加载后隐藏程序木屋。 |
| [Kenney Food Kit 2.0](https://kenney.nl/assets/food-kit) | carrot、pumpkin、strawberry、tomato、watermelon | 五种蔬果放在集市摊位，保留配套 colormap；种植中的作物继续使用各阶段的原创模型。 |
| [Kenney Nature Kit](https://kenney.nl/assets/nature-kit) | flower_purpleA、flower_redA、flower_yellowA | 三种花丛用于木屋前的花径，不冒充新种植作物的整套阶段。 |

另核对了 [Kenney Building Kit](https://kenney.nl/assets/building-kit) 与 [KayKit Resource Bits](https://kaylousberg.itch.io/resource-bits)。Building Kit 主要是模块化墙体、门窗和平屋顶，未选入当前田园；Resource Bits 的食物属于额外付费档，本轮未下载或采用。

新增 `sunflower.svg`、`tulip.svg`、`rose.svg`、`lavender.svg` 与 `products/bouquet.svg` 是本项目原创矢量库存插画；对应可种植植株由 `cropModels.ts` 原创生成，具有种子、发芽、幼株、花苞、初花和盛开外观。没有从第三方截取作物图，也没有新增图片生成请求。

模型渐进加载：首次进入可先操作程序场景，外部模型加载成功才替换对应物件；失败保留原场景。离开页面释放模型几何、材质、纹理和动画引用。


## 2026-11-12 新增材质与工坊商品

使用用户此前授权的图像 API 与 `gpt-image-2.6`，通过 imagegen skill 自带 `image_gen.py` CLI（fallback API 模式）生成。没有保存 API 密钥。图像不复制其他农场游戏素材。

- `materials/{grass,soil,wood,sandstone,roof,stone}.webp`：1536×1024 原图按精确三列两行裁为六张 512×512 材质，草地饱和度降到 72%，其余降到 85%，WebP quality 85。用于真实三维几何的颜色贴图，RepeatWrapping，纹理颜色空间为 sRGB。模型由项目代码生成。
- `products/{flour,popcorn,jam,soup}.webp`：1024×1024 原图按二列两行裁图，缩至 256×256，WebP quality 89。用于工坊和集市委托商品展示。
- 原图为本地构图产物：`output/imagegen/token-farm-v3/materials-source.png` 与 `products-source.png`（output 是本地忽略目录）；页面只引用本目录持久化的 WebP 文件。

### 材质图完整提示词

```text
Use case: stylized-concept
Asset type: original game material texture atlas for a cozy three-dimensional farming game, 1536 by 1024 pixels, exact 3 columns by 2 rows of equally sized 512-pixel square tiles, no gutters, no borders and absolutely no text.
Primary request: six hand-painted albedo material tiles, seen directly from above, flat diffuse lighting, no cast shadows, no perspective, no objects. Top left: lush meadow grass with small varied blades in natural sage and olive greens, restrained contrast. Top middle: rich warm brown cultivated garden soil with fine grains, small clods and occasional tiny stones. Top right: aged honey-colored wooden planks, clear restrained wood grain. Bottom left: pale warm cream sandstone slabs with worn edges. Bottom middle: warm muted terracotta roof tiles with nuanced natural mottling. Bottom right: mossy weathered stone with soft gray-green speckling. Each individual square should tile seamlessly across opposite edges. Consistent high-quality hand-painted game art, fine material detail, organic surface variation, warm morning atmosphere, not photographic, not pixel art, not glossy plastic. The entire image must be occupied by the six tiles only, no captions, no logos, no frame or watermark.
```

### 商品图完整提示词

```text
Use case: stylized-concept
Asset type: four original inventory icons for a cozy farming game, 1024 by 1024 pixels, exact two columns by two rows of square 512 by 512 tiles, no frame, no borders, no text.
Primary request: a consistent set of high quality softly painted 3D game item illustrations. Center each object entirely within its own tile with generous empty margin, pastel warm cream background (#fffcf5), soft contact shadow, matching light from upper left. Top left: a small open linen sack of flour with a wooden scoop and two golden wheat stalks, no lettering. Top right: a charming kraft paper tub filled with caramel popcorn, a small maize cob beside it, no lettering. Bottom left: a glass jar of rich red strawberry jam with a gingham fabric lid, two strawberries beside it, blank jar, no lettering. Bottom right: a rustic cream ceramic bowl of golden pumpkin soup with a small herb leaf and a spoon, a little pumpkin wedge beside it. Refined natural materials, charming crafted shapes, crisp detailed edges, warm saturated produce, appealing isometric item portraits. Absolutely no captions, labels, letters, logos, watermarks, interface, or extra objects outside each quadrant. Consistent size and visual weight across the four items.
```

## 既有资源

`farm-scene.webp` 是游戏库封面，八张作物 WebP 用于种子/仓库；这些是此前用户授权生成的素材。`playfield.webp` 是旧平面场景，当前 Three.js 页面不再引用。

## 网上参考

Farm Together 2、Stardew Valley、Hay Day 的公开介绍仅用于研究玩法，没有复制图像、地图或源码。Kenney Nature Kit 页面确认提供 CC0 模型，但本轮没有引入其文件。详见 `frontend/src/games/token-farm/GAMEPLAY.md`。


## 树木材质与几何（2026-11-12）

新树木的分枝、根系、折面叶片均在 `frontend/src/games/token-farm/trees.ts` 原创生成；树皮裂纹与叶脉用 CanvasTexture 生成，保留近距离的叶片立体形状与细枝空隙。叶片实例化并在 GPU 随风摆动，阴影同步形变。没有额外树木位图/模型文件，也未新增图片 API 请求。之前的场景材质与商品插画仍按本说明来源使用。

## Weather HUD artwork (2026-11-17)

Eight AI-generated weather cutouts replace the camera-attached primitive ornament and the forecast's generic weather icons. Generated with the user's saved Gugugaga `gpt-image-2.6` CLI configuration, then cropped, background-extracted and optimized into 192×192 transparent WebP (about 80 KiB total). These are shared static assets, with no per-player storage. Full prompt, provenance and hashes are in `weather/prompt.txt` and `weather/manifest.json`; rebuild from the ignored source sheet with `python frontend/tools/prepare-farm-weather-art.py`. No credentials are stored in project assets. The weather button owns its image's layout space, so camera transforms cannot shift it underneath resource controls.

## 阿树与田园小屋的建模样板

阿树使用 `models/ashu/ashu.glb`。角色网格和顶点配色为项目原创，骨骼与动作沿用 KayKit Adventurers 的 CC0 资源。材质来源、面数和文件摘要见 `models/ashu/manifest.json`，可用 `python frontend/tools/build-farm-gardener-study.py` 从仓库根目录重新生成。

小屋的墙体、门窗拱洞、拱石、石基和台阶由 `frontend/src/games/token-farm/cottageMasonry.ts` 构建，与已有瓦顶、门窗模型一起在场景中渲染。

阿禾和小满分别使用 `models/ahe/ahe.glb` 和 `models/xiaoman/xiaoman.glb`。每个模型目录的 `manifest.json` 登记了服装材质、骨骼来源和摘要。重新生成时给同一脚本传入 `ashu`、`ahe` 或 `xiaoman`。
