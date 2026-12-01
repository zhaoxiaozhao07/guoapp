# Agent Note: 视频画质增强与超分方案（Windows 桌面端）

Status: implemented

## Problem

低清重压缩短剧在桌面端高分辨率屏幕放大时轮廓与字边发软，0.2.18 曾在 `media_kit` / `libmpv` 播放链路上接入跨平台实时画质增强。但在 Android 手机与 Android TV 实机测试中，该增强链路触发播放器卡死，且 Android MediaCodec 硬解产生 `RGB0 / external OES` 纹理导致 `HOOK LUMA` Shader 不可控，需要明确平台支持范围与渲染边界。

## Decision

1. **平台范围（0.2.24 起）**：实时画质增强入口与后端初始化仅在 Windows 桌面端启用；Android 手机、Android TV、iOS 与 macOS 隐藏入口并跳过后端初始化（`lib/video_enhancement.dart` 在非 Windows 平台提前返回）。用户偏好保留在本地配置与备份中供 Windows 端复用，不随局域网进度同步到其他设备。
2. **Windows 分档与内容策略**：提供关闭 / 自动 / 省电增强 / 清晰优先四档（默认关闭），内容模式分为跟随分类 / 通用真人 / 动漫 / AI 动漫，同一播放帧仅装载一种主增强算法：
   - 通用基础缩放使用 `spline36`，轻量学习型放大按有效 LUMA / RGB 路径选用 `ravu-lite-ar-r2.hook` 或 `ravu-r2-rgb.hook`。
   - Windows 清晰优先可使用 `FSRCNNX_x2_8-0-4-1.glsl`；动漫 / AI 动漫档使用 `Anime4K_Upscale_Denoise_CNN_x2_S.glsl`。
   - 当清晰优先、通用内容、插电、实际 D3D11 硬解与对应 GL 渲染器、满足版本要求的 libmpv 及 8-bit SDR 输入同时满足时，尝试带独立标签的 `d3d11vpp`（NVIDIA / Intel VSR）；HDR、Dolby Vision 与 10-bit 保持原播放器处理。
3. **输出尺寸与失败隔离**：`VideoOutputSizeAdapter` 分离原视频尺寸与目标物理输出尺寸；Shader 资源与 SHA-256 清单位于 `assets/video_enhancement/`，释放至应用私有目录校验后原子替换；编译失败或属性错误仅撤回增强配置并降级，与网络/站源切线逻辑解耦。
4. **Windows 原生库固定**：`packages/media_kit_libs_windows_video` 固定 x64 libmpv（`20261111 / bcde6b93cc`，原 `20260921` 上游已清理）与 ANGLE 1.0.1 并在下载与配置期校验 SHA-256，以支持 `d3d11vpp` 缩放扩展参数。

## Alternatives considered

- **在 Android 手机与 Android TV 上继续保留现有桌面 GLSL 增强链路** — 优点是跨端共用一套实现；但实机出现卡死且 MediaCodec 外部 RGB 纹理路径与 LUMA Shader 兼容性不佳，因此先收窄至 Windows 桌面端，移动端留待后续按单 pass 轻量方案单独评估。
- **在 Windows 直接套用独立 mpv 的 `vo=gpu-next` + `gpu-api=d3d11` 配置** — 优点是可直接沿用上游社区配置；但当前 `media_kit` Windows 端使用 `vo=libmpv` OpenGL Render API 经 ANGLE 与 D3D11 共享纹理交互，非独立原生窗口，配置无法直接套用。

## Consequences

- **收益**：规避了 Android 手机与 Android TV 因画质增强初始化造成的卡死问题；Windows 端具备完整的分档增强、原画对比、失败撤回与过载降档能力。
- **代价与已知上限**：移动端、TV 与 macOS 当前不提供画质增强；Windows 端画质表现、混合显卡一致性及长播负载性能尚处于开发快照状态，待真机集中验收。

## Verification

- 源码入口与平台门控：`lib/video_enhancement.dart`、`lib/video_enhancement_policy.dart`、`lib/video_enhancement_settings.dart`、`lib/player_screen.dart`、`packages/media_kit_libs_windows_video/`。
- 随包 Shader 与校验清单：`assets/video_enhancement/manifest.json`。
- Windows 画质对比、VPP 生效判定与长播稳定性待集中验证阶段在真机实测。
