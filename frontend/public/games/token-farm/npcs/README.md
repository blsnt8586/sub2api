# TOKEN Farm characters

Four original character illustrations generated on 2026-11-15 using the user-authorized image API and `gpt-image-2.6`, through the bundled imagegen CLI. No third-party game character art was copied.

| File | Role |
| --- | --- |
| `merchant.webp` | 阿禾：收购商人，打开集市、仓库出售和购种入口 |
| `steward.webp` | 林伯：丰收节订单和庄园设施面板头像 |
| `hostess.webp` | 小满：每日与每周奖励入口、种植收藏头像 |
| `gardener.webp` | 园丁：工坊和邻居面板头像 |

The 1024 × 1024 generated sheet was cropped into quadrants. Only pale background connected to the crop edges was made transparent. The assets were resized and encoded as WebP with alpha. The game loads these static local files; it never calls the image service during play.

场景角色现已改为与阿树一致的带骨骼 3D 人物，见 `models/kaykit-gardener/README.md`。本目录的四张 AI 头像继续用于弹层与工具栏；先前生成的全身贴图方案不再加载到场景中，原始生成记录保留在本地 `output/imagegen/token-farm-villagers/`。

Full generation prompt: [`prompt.txt`](prompt.txt). Output dimensions, model and SHA-256 hashes: [`manifest.json`](manifest.json). The unprocessed sheet is a local build artifact at `output/imagegen/token-farm-npcs/characters.png` and is not needed at runtime. No endpoint credentials are included in these assets or frontend code.
