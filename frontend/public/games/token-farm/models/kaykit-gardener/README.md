# 园丁三维人物

- 作者：Kay Lousberg / KayKit。
- 来源：[KayKit Adventurers Character Pack 1.0](https://github.com/KayKit-Game-Assets/KayKit-Character-Pack-Adventures-1.0)。
- 原始文件：`addons/kaykit_character_pack_adventures/Characters/gltf/Rogue.glb`。
- 许可：CC0-1.0，允许商用和修改；原文见 `LICENSE.txt`。
- 下载日期、原始 SHA-256、本地文件大小和 SHA-256 见 `manifest.json`。

`gardener.glb` 由官方 GLB 裁剪：去除武器与披风的网格链接，保留身体、骨骼、原贴图和 Idle、Walking_A、Interact、PickUp、Use_Item、Cheer 六段动画，清理未使用网格、accessor、bufferView 并重排二进制。运行时由 `farmGardener.ts` 添加原创草帽和种子袋、水壶、锄头、收获篮，不包含第三方付费素材。

发布文件 511,292 字节（约 499 KiB），由本站静态加载。运行时仅在浏览器播放动画；雇佣收费、存档和逐地任务由独立游戏逻辑负责。GLTFLoader 会把 `handslot.r` 等骨骼名称标准化为 `handslotr`，工具需附在加载后的实际骨骼名称上。


## 阿禾与小满

`farmVillagers.ts` 复用同一个 `gardener.glb`，通过 SkeletonUtils 分别克隆两人的骨骼、播放独立 Idle 动画。身高与阿树一致（模型 1.85 世界单位、地面高度 0.27），人物本体参与光照、阴影、深度遮挡和射线点击。阿禾增加暖棕衣服、小帽与收成篮；小满使用浅绿衣服、花饰与礼物。只在头顶投影小功能牌，场景不再显示全身人物图片。

`merchant-palette.webp` 与 `hostess-palette.webp` 由 `frontend/tools/prepare-farm-villager-palettes.py` 从原模型内嵌贴图派生，只替换绿色衣服的色相，保留肤色、头发与鞋子。派生贴图仍来自上述 CC0 资产；大小、SHA-256 记录在 `manifest.json`。不额外下载两份模型，不增加农场存档字段。


## 2026-11-17 人物外观更新

`farmCharacterLook.ts` 保留上述 CC0 骨骼、手臂/腿部网格与原动画，替换原来的 Rogue 头部和上衣可见网格。新的圆润脸型、分角色发型、软帽/草帽、编发、围裙及裙摆是项目原创三维造型，绑定到原来的 head/chest 骨骼；手臂按原 T-pose 顶点位置区分袖子、袖口与肤色，保留蒙皮权重。阿树使用亚麻衬衫和鼠尾草绿围裙，阿禾使用软帽和米色围裙，小满使用双编发、小花与碎花裙。

面部表情与三种布料由用户指定的 Gugugaga `gpt-image-2.6` 生成，属于 AI 项目素材；它们不是 KayKit 原作者的贴图，也不以其 CC0 许可冒充第三方素材。六张 256px WebP、生成提示词、处理步骤和 SHA-256 见 `look/manifest.json` 与 `look/prompt.txt`，重建脚本为 `frontend/tools/prepare-farm-character-look.py`。面部贴图贴合曲面头部，会随骨骼转动、遮挡和受光，不使用全身平面立绘。若面部贴图下载失败，保留原始完整角色；离开页面后的延迟贴图加载会被释放。

减少动态效果时，将园丁动画直接采样到固定姿态并完成淡入，避免停在 T-pose。角色外观不写入玩家存档，也不改变雇佣和作物结算。
