# 来源与改造说明

当前游戏的战斗模拟、武器射程、分队发射规则、强化门射击充能、护盾、掉落和伤害事件，改编自用户提供的 **火力冲刺 / Firepower Sprint** 项目。

- 上游项目：用户提供的 **火力冲刺 / Firepower Sprint**；来源信息见 `.vibehub.json`。
- 保留的来源标识：`.vibehub.json`
- 上游许可：`VIBEHUB-COLLABORATION-LICENSE.md`
- 衍生源码：`src/reference/`；原项目的 `level.ts` 保留用于说明来源。
- 新的 50 关配置：`src/reference/campaign.ts`
- 本项目新增：咕嘎角色、桥面环境、WebGL 渲染、界面、进度保存与运行时接入。

上游 VibeHub Collaboration License 还规定了对衍生作品的公开源码和 VibeHub 协作发布义务。本包保留了来源清单、许可和 `src/reference/` 对应源码；尚未向 GitHub 或 VibeHub 发布，对外发布时应履行随附许可的发布条件。

模型、贴图及音效已内嵌在 `assets/runtime/models.js` 与 `assets/runtime/audio.js` 中；资源来源见 `MODEL-ASSETS.md` 与 `AUDIO-CREDITS.md`，音效许可保留在 `assets/audio/`。来源说明中的 `public/models/`、`public/audio/` 为上游路径。
