# 咕嘎突击队素材

TOKEN 乐园的咕嘎突击队使用 Three.js 实时渲染角色和场景。`cover.webp`、`horizon.webp` 和 `items/*.webp` 为本次使用 Gugugaga 的 `gpt-image-2.6` 生成并优化的图片；不将这些生成图标为第三方授权作品。

`models/` 的三个 GLB 由用户提供游戏包的内嵌网格转为标准 glTF 2.0。原包提供的法线图抽取为同源 `*-normal.webp`，按法线用途加载，并重新制作金属与发光材质。`audio/` 保留该游戏的 22 段音频；相关音效许可和原始说明在 `upstream/`，原始路径与当前路径的对应关系见源码目录 `frontend/src/games/token-guga/README.md`。

`assets-manifest.json` 记录非敏感的模型、提示词、转换方式和文件 SHA-256。来源包和上游署名适用随附的 VibeHub Collaboration License；发布义务见 `upstream/VIBEHUB-COLLABORATION-LICENSE.md`。

`field/*.webp` 是实战 Three.js 模型的透明正交渲染：四种海域敌人、队长、手枪、霰弹枪和科技枪。图鉴与武器栏使用这些同源图片，无需为菜单再创建一个 WebGL 上下文。


`vfx/` 包含 Gugugaga `gpt-image-2.6` 生成的枪口爆闪、弹头彗尾、命中火花和射速强化能量环纹理图集切片；生成提示词与原图保存在被忽略的 `output/imagegen/guga-vfx-20261129/`。通过暗部 alpha 提取处理为透明 WebP，在桌面与手机共用的 instanced planes 上叠加播放。
