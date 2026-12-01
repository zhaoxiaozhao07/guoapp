# Agent Note: mpv 播放性能改造与 Android 独立视频宿主

Status: implemented

## Problem

在 `media_kit 1.2.6` + `media_kit_video 2.0.1` 默认路径下，Android 视频帧经 Flutter 外部纹理（ImageReader 待消费队列上限 2 张）进入 Flutter raster 合成，叠加控制层高频 `setState`、弹幕无条件通知以及每 5 秒全量历史编码与全局 `LocalStore.notifyListeners()`，造成播放期周期性 build 尖峰（改造前实测超 16 ms 的 build 占比 2.0%）。需要解除 Flutter UI 与持久化负载对视频呈现的干扰，并完成 Android 独立视频宿主改造与直出评估。

## Decision

1. **MPV-1 共享播放状态与绘制减负（Android / Windows / TV 共享 Dart 层）**：
   - `lib/player_controls.dart` 与 `lib/television_controls.dart` 对 position / buffer 实施 240 ms 前沿+尾随节流，且仅在控制层可见时重建；duration / playing / buffering / volume 保持即时更新。
   - `lib/player_screen.dart` 将高频 position 订阅以约 50 ms 合并后再驱动弹幕同步、预取检查与推送确认。
   - `lib/danmaku_controller.dart` 仅在重同步、可见性翻转或弹幕进出时间窗时通知，保留文本测量缓存与 4 行 / 24 条上限。
2. **MPV-2 进度存储拆分与通知通道隔离（共享 Dart 层）**：
   - 进度保存键复用 `媒体标识:集数` 并设 0.5 秒位移阈值，保留 5 秒检查点与暂停 / 切集 / 退出强制落盘。
   - `lib/local_store.dart` 维护历史记录已编码行缓存，`saveWatch` 采用内存增量更新；`lib/local_encoder.dart` 与 `lib/local_snapshot.dart` 将大快照编码移至常驻 isolate，写入保持单一串行写者。
   - 拆出 `LocalStore.libraryChanges` 独立通知通道：`saveWatch` 仅在追剧状态实际变化时通知应用外壳（避免触发 `lib/main.dart` 重建整棵 `MaterialApp` 与 `HomeScreen`），其余进度保存仅通知 `libraryChanges` 订阅方，消除每 5 秒一次的全外壳重建尖峰。
3. **MPV-3 Android 独立视频宿主（Android 手机 / TV）**：
   - 因 `media_kit_video 2.0.1` 无 SurfaceView 宿主，在 `android/app/src/main/kotlin/com/duanju/duanju_app/VideoSurfaceHost.kt` 自建平台视图 `duanju/video_surface`（真实 `SurfaceView`，`setZOrderMediaOverlay(true)` 位于 Flutter 底层之上、控件与弹幕覆盖层之下）。
   - `lib/android_video_surface.dart` 通过 `PlatformViewsService.initSurfaceAndroidView` 走 Hybrid Composition，经反射调用 `MediaKitAndroidHelper.newGlobalObjectRef(Surface)` 取 Java `Surface` 全局引用，按 `android-surface-size → wid → vo=gpu` 顺序绑定给 mpv，主路径不再创建 `VideoController`。
   - 宿主不可用或引用失败时通过 `onUnavailable` 回退至原纹理后端 `VideoController`，同一 `Player` 实例仅由一个输出后端持有。
4. **MPV-4 默认输出后端保持 `vo=gpu`**：
   - 在 vivo V2453A（SM8735 / Android 15）同实例同素材每轮 `seek(0)` A/B 实测中，`vo=gpu` + `hwdec=auto-safe` 每 4 秒推进约 4.0 s，而 `mediacodec_embed`（三种 hwdec 组合）与 `vo=mediacodec` 推进均为 0 s。因此默认路线固定为独立 `SurfaceView` 上的 `vo=gpu` + `gpu-context=android`。

## Surface 生命周期与呈现判据

- **销毁顺序**：`surfaceDestroyed` 先通知 Flutter 将 mpv 设为 `vo=null`，再延迟 5 秒释放全局引用，避免后台切回时 mpv 继续向已销毁的 `ANativeWindow` 输出造成黑屏。
- **BufferQueue 与背景约束**：`surfaceCreated` 中不调用 `holder.lockCanvas()`（会与 mpv 争抢 buffer queue 导致 `eglCreateWindowSurface` 报错），且不给 `SurfaceView` 宿主设置不透明背景（会遮挡打洞后的视频画面导致纯黑）；进入播放页防透出上一路由由无淡入自定义 `playerRoute` 与纯黑加载遮罩处理。
- **呈现判据**：不单独依据 `player.stream.videoParams`、`state.position` 或 Android 15 上返回全零的 `dumpsys SurfaceFlinger --latency` 判定出画，需结合画面像素色数（`distinct`）与相邻帧 `diffbbox` 变化作为呈现证据。

## Alternatives considered

- **仅保留 Flutter 外部纹理并做高频节流** — 优点是无需编写 Android 原生 `PlatformView` 与 JNI 反射逻辑；但视频帧仍受限于 Flutter ImageReader 与 raster 合成管线，故在 MPV-1/2 基础上补齐 MPV-3 独立 Surface 宿主。
- **切换至 `mediacodec_embed` 直出** — 优点是理论上可绕过 mpv GPU 渲染；但真机 `seek(0)` 严格 A/B 实测现行 `libmpv.so` 推进恒为 0 s，且与 Flutter 弹幕层存在合成冲突，因此保留 `vo=gpu`。

## Consequences

- **收益**：Android 真机（vivo V2453A，1080×1920@30fps 45 秒 Release 实测）确认 `surfaceOutput = True`、`textureOutput = False`，超 16 ms 的 build 占比由 2.0% 降至 0.59%（`buildP50 = 763 µs`、`buildP99 = 4901 µs`、`rasterP99 = 6042 µs`），5 秒周期性尖峰消失，像素采样确认 `distinct` 在 24757–59823 之间持续变化。
- **代价与已知上限**：Android 侧依赖 `MediaKitAndroidHelper.newGlobalObjectRef` 反射，未来升级 `media_kit_video` 或 `libmpv` 时需复核 JNI 符号与属性写入顺序；Windows 与 Android TV 的实机帧节奏待集中验收。

## Verification

- 关键代码路径：`android/app/src/main/kotlin/com/duanju/duanju_app/VideoSurfaceHost.kt`、`lib/android_video_surface.dart`、`lib/player_screen.dart`、`lib/player_controls.dart`、`lib/danmaku_controller.dart`、`lib/local_store.dart`、`lib/local_encoder.dart`。
- 集成用例：`integration_test/playback_performance_test.dart`、`integration_test/surface_lifecycle_test.dart`、`integration_test/player_entry_test.dart`。
