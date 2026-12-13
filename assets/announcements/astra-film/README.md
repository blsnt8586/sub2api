# GPT-6.3 Astra · 回声 · 遗失的最后一个音

前 45 秒为 9 幕独立评测，每幕 5 秒。后 60 秒为原创三维短片。八音盒在一个未完成的乐句上停下。一头鲸游出齿轮，穿越云层和倒悬的城市。在月下两头鲸相遇，音乐第一次出现缺失的高音。

## 离线渲染

在 Linux 上使用 Python 3.13 和支持 CUDA 12 的 NVIDIA GPU。字体使用 Inter、Noto Sans CJK、Noto Serif CJK 和 DejaVu Sans Mono，安装路径见 `film.py` 与 `cantabile.py`。六张材质和环境贴图已保存在 `cantabile/`，不需要运行用于打包原始 PNG 的 `prepare_cantabile.py`。

从仓库根目录在独立 Python 环境内执行以下命令。渲染不依赖服务或数据库。

```sh
python -m pip install 'cupy-cuda12x[ctk]==14.2.0' numpy==2.5.5 scipy==1.18.1 skia-python==144.1 opencv-python-headless==5.1.0.95 imageio-ffmpeg==0.8.2
python -B assets/announcements/astra-film/cantabile.py proof
python -B assets/announcements/astra-film/cantabile.py all
```

默认输出到 `output/astra-cantabile/`。重跑会覆盖同名文件，可加 `--out output/another-cut` 切换目录。`proof` 生成两张分镜图。`main` 和 `coda` 分别渲染测评与片尾，`mux` 为这两段合成配乐、拼接并转码。`all` 完整重建全片。

| 文件 | 用途 |
| --- | --- |
| `Echo-Cantabile-60s.mp4` | 独立片尾，1080p60 |
| `Astra-Cantabile-105s.mp4` | 全片母版，1080p60 |
| `Astra-Cantabile-105s-720p30.mp4` | 公告上传版，H.264 与 AAC，支持快速起播 |

在管理后台新建视频公告，拖入 720p30 文件，预览后发布。成片不进入 Git，也不打包进前端。

## 评测快照（2026-12-12）

各机构的榜单独立计分。动画为视觉演绎，费用以实际账单为准。

- [Arena.ai：Code Arena WebDev](https://x.com/arena/status/2131473765905363080)
- [Vals AI：Vals Index](https://x.com/ValsAI/status/2131467306358514022)；[Vals AI：ProgramBench 实测](https://x.com/ValsAI/status/2131520089258434907)
- [Artificial Analysis：Intelligence Index、科研、编程、成本与人格评测](https://x.com/ArtificialAnlys/status/2131467789378683090)
- [Artificial Analysis：AA-Robotics](https://x.com/ArtificialAnlys/status/2131542968603668871)
