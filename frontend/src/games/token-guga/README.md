# 咕嘎突击队 · TOKEN 乐园

直接接入 Vue 的 Three.js 游戏，入口 `/arcade/guga`。沿用用户提供的游戏战斗规则，重做场景、企鹅模型、界面、输入和存档；没有增加 iframe 或放宽平台 CSP。

- `rules/`：来自原包 `src/reference/` 的战斗模拟、五章五十关配置、五种武器与音效管理。改动包含 50 关类型修正、同源音频地址和音频资源释放；`level.ts` 保留原始五关配置作为来源。
- `engine.ts`：固定 60 Hz 战斗步进、跨关继承、失败重试、通关保留与版本化存档。
- `scene.ts` / `models.ts`：Three.js PBR 材质、环境光、桌面阴影、海面着色器、悬索桥、岛屿、带关节动画的企鹅、机械敌人、武器与道具、粒子和科技光束。手机限制像素比与渲染频率。
- `progress.ts`：账号独立本地缓存、云端优先读取、精确修订号更新、离线缓存和 409 冲突保护。未来版本存档停止游玩与写入；重新载入云端前保留本地备份。
- `TokenGugaView.vue`：键盘 A/D 或方向键、拖动选位、触屏方向键，空格/按钮引爆；标准手柄左摇杆/十字键移动，A 引爆/开始、Start 暂停/继续。切换标签页自动暂停，退出释放 WebGL 和音频。

素材位于 `frontend/public/games/token-guga/`，生成与转换记录见该目录的 `assets-manifest.json`。开发原图和提示词保留在被忽略的 `output/imagegen/guga-assault-20261128/`。全部运行时资源使用同源地址。

后端沿用 TOKEN 乐园进度表，无数据库迁移。`guga` 仅开放练习进度，客户端得分或通关不能领取真实余额。管理端可以控制该游戏的显示。

上游署名、许可、资源说明和 `.vibehub.json` 保留于静态目录的 `upstream/`。其中 `ATTRIBUTION.md` 的 `src/reference/`、`assets/runtime/` 是原包路径，在此实现中分别对应 `rules/` 与静态 `models/` / `audio/`。原包仅嵌入 rifle、gatling、boss 三个模型，本次保留并转换这三项；没有声称加载原说明中未提供的载具模型。

上游 `VIBEHUB-COLLABORATION-LICENSE.md` 要求保留署名、在公开 GitHub 仓库发布对应衍生源码，并以协作开启的方式在 VibeHub 发布。当前工作仅本地实现与验收；对外发布前须由维护者完成这些条件或取得适用的单独授权。不要把本地构建当作已经完成这些发布条件。

验证：`pnpm exec vitest run src/games/token-guga/__tests__`；`pnpm typecheck`；`pnpm build`。后端 `go test -tags=unit ./internal/service -run 'Test(Guga|TokenPark)'`。PostgreSQL 并发修订测试只创建临时表，通过 `TOKEN_FARM_TEST_DSN` 启用。

战斗表现层：`enemies.ts` 为赤钳、重甲、疾行、浮游四种敌人分别建模，近处使用分件动作，32 个纵向单位以外切换到同轮廓的简模。`mesh-kit.ts` 合并彩绘零件和桥梁钢构，`harbor.ts` 包含独立的引航艇、码头、吊机、灯塔、岛岸和桥边设施。`field/` 的图鉴与装备像是本地实战模型的正交渲染。`rules/contact.ts` 在模拟坐标系中求有限弹道与箱体或椭圆的首次接触；模拟还处理移动靶的相对位移、最后一段射程和过门瞬间的横坐标。普通敌人越线扣血、原有五十关和存档格式均沿用原规则。


VFX 使用独立 AI 生成的枪口、弹头彗尾、撞击爆点和射速环形脉冲贴片。短寿命 sprite 不再用球体伪装子弹；每次齐射会按实际小队人数从枪口生成亮闪，子弹使用独立尾迹实例，击中发生时按命中坐标播放热核火花。正向射速门额外发出 `fireRateBoost` 事件，启动环形速度光纹。
