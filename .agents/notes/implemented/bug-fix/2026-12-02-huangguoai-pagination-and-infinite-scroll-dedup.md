# Agent Note: 黄果 AI 分页越界卡死与远程分类无限滚动重复回弹修复

Status: implemented

## Problem

在黄果 AI（`huangguoai`）站源浏览并持续下翻加载更多时，存在多处叠加的分页与列表状态缺陷，导致翻动数次后出现“列表回弹、持续加载重复短剧、底部不停转圈却无新剧”的现象：

1. **黄果 AI 原生子分类分页误判与越界 404 锁死页码**：
   - `original`（黄果原创）不支持 `/api/videos/category/original`（返回 `status: 0`），始终回退 HTML 分页 `/original/{page}/`（共 8 页 298 部，第 8 页有 25 部）。由于 `fetchHuangguoAICategoryItems` 在 HTML 回退中以 `len(items) >= 20` 粗暴推断 `hasMore`，第 8 页误报 `hasMore = true`；继续下翻请求第 9 页时返回 HTTP 404。
   - 在 `huangguoai` 的“全部”视图下，`fetchHuangguoAICatalogPage` 并发拉取 `original`、`ai-duanju`、`ai-manju` 同一页码且不记录各子分类总页数上限。第 9 页时 `original` 404 产生局部错误，与 `ai-duanju` 第 9 页 24 部剧合并后成为 `result.Warning != ""`。`saveCatalogCache` 见 `Warning != ""` 将 `result.Page` 回退为 `8` 并强制 `HasMore = true`，`CatalogBrowser` 见 `warning != ""` 将 `entry.nextPage` 锁死在 `9`。此后每次下翻均无限重复请求第 9 页同一批 24 部剧，后台“更新剧库”也会在第 9 页因该警告中断。
   - `/api/videos/category/{slug}` 明确返回 `data.pagination: {page, pages, size, total}`（如 `ai-duanju` 80 页 1919 部、`ai-manju` 6 页 125 部），原实现未解析该字段；HTML 回退页面（`/ai-duanju/`、`/ai-manju/`）的 `hg-list-page` 内同时包含 `latest` / `hot` / `random` 多个 `hg-card-grid` 与各自隐藏分页器，原实现全量抓卡并直接全局匹配 `rel="next"`，既在每页混入隐藏 `hot` 面板的 39 张重复卡片，又在末页被隐藏分页器中的 `rel="next"` 误导继续翻页；搜索分页 `searchHuangguoAI` 同样因 `len(items) >= 20` 在末页多打空页。
2. **远程分类快照混入 `_library` 全站缓存导致回弹与零新增重排**：
   - `CatalogBrowser.snapshot()` 对 `choice != null` 遍历整个 `group.sources` 将 `_library[source.id]` 中同名分类剧追加至末尾，未排除当前已在 `requests` 中独立远端分页的站源。用户只要此前看过“全部”或执行过剧库更新，切入“AI 短剧”第 1 页便会被提前拼入后续多页缓存；滑至底部加载第 2、3……页时，远端返回的新页剧集早已在列表中，放进 `entry.items` 后从尾部前移至前段，导致列表长度零增长、视口内剧目位移重排，呈现“回弹 / 反复加载重复剧”的体验。
3. **首页无限滚动失败静默重触与后台轮询误打断**：
   - `HomeScreen` 在 `_items.isNotEmpty` 时完全不展示 `_error`，且 `_onCatalogScroll` 未在 `_error != null` 时暂停自动加载；加载更多失败或出现警告时，用户每次轻微触底滚动都会静默重复发起同一失败页请求。
   - `LibraryUpdater._accept` 将会随前台翻页增长的 `status.count` 与 `status.updatedAt` 计入完成指纹 `revision`，只要历史上存在已完成的 `update`/`more` 站源任务记录，前台下翻增页就会触发 10 秒轮询误判为后台更新完成，回调 `_reloadUpdatedCache()` 执行 `_load(cacheOnly: true)` 并调用 `cancelCatalog()` 取消进行中的翻页。

## Decision

按“源头精确分页 + 缓存边界隔离 + 无限滚动防死循环与错误显式反馈 + 前后台同步解耦”四层同时收敛：

1. **黄果 AI 精确分页与子分类页数上限缓存（`native/core/app_runtime.go`、`native/core/app_categories.go`、`native/core/provider_huangguo.go`、`native/core/provider_huangguo_cards.go`）**：
   - 在 `Downloader` 新增 `huangguoAIPages map[string]huangguoAIPageLimit`（15 分钟 TTL，复刻帝果 `dsdPageLimit` 模式）。`fetchHuangguoAICategoryItems` 在 `page > 1` 且命中 `page > limit` 时直接返回空列表且 `hasMore = false`，不再向已穷尽子分类发越界请求。
   - 新增 `parseHuangguoAIJSONPagination` 优先采信 API `data.pagination.pages`（`hasMore = len(items) > 0 && page < pages`）并记录上限；对不含 `pagination` 的合成或旧格式 JSON 平滑回退 `len(items) >= 24`。
   - 新增 `huangguoAIListHTMLForPath`（基于 `huangguoClassBlocks`）在包含 `data-channel-panel` 的页面中仅提取与 `data-first-url` / `data-jump-tpl` 匹配的目标 `hg-card-grid` 面板，排除隐藏 `hot`/`random` 面板重复卡；新增 `parseHuangguoAIHTMLPagination` 优先按路径匹配 `data-pages`，次之匹配 `<head>` 中的 `<link rel="next">` 或精确 `nextLink`，彻底移除目录与搜索页盲目的 `|| len(items) >= 20` 推断。
   - 当 HTML 分类页在 `page > 1` 返回 `HTTP 404`（如应用重启后内存页数缓存为空）时，探测第 1 页读取 `data-pages`；仅在确认第 1 页正常且 `page > firstPages` 时记录上限并返回无错空尾页，若第 1 页同样失败则照常暴露故障。
2. **远程分类与本地全站缓存隔离及重复页终止不变量（`lib/catalog_browser.dart`）**：
   - `CatalogBrowser.snapshot()` 在 `!choice.category.local && requests.containsKey(source.id)` 时跳过 `_library[source.id]` 拼接，保证远端分页分类严格按自身独立会话顺序递增；纯本地细分分类（`local:*`）与多站源聚合视图中未参与远端分类请求的站源仍保留 `_library` 补充。
   - 在 `_CatalogEntry` 新增 `stagnantPages` 计数：`more == true` 且无 `warning` 时，若上游返回空列表则立即 `hasMore = false`；若整页全部为已存在重复剧（新增为 0）则累加 `stagnantPages`，连续 2 页零新增时强制终止 `hasMore = false`，有新增或重置加载时清零。
3. **首页加载更多失败暂停自动重触与显式重试、后台任务指纹解耦（`lib/home_screen.dart`、`lib/library_updater.dart`）**：
   - `HomeScreen` 新增 `_failedMore` 与统一 `_catalogFooter`，在加载更多失败或返回警告（`_failedMore && _error != null`）时于列表底部展示紧凑错误信息与「重试加载」按钮，同时 `_onCatalogScroll` 在 `_failedMore` 时暂停自动滚动触发，避免静默死循环；首页缓存头部刷新失败时仍保持旧缓存静默可用。
   - `LibraryUpdater._accept` 的 `revision` 收窄为 `operation|startedAt|finishedAt|storageError`，移除随前台浏览变化的 `updatedAt` 与 `count`，避免前台下翻误触发后台缓存重载。

## Alternatives considered

- **仅在 Flutter 前端按 ID 去重并在检测到重复页时静默跳过继续翻页** — 最强理由是改动集中在单一 Dart 文件、无需修改 Go 原生解析器。但无法解决黄果 AI `全部` 第 9 页因 `original` 404 导致 `Warning` 锁死页码、后台“更新剧库”中断，也无法消除远程分类被 `_library` 提前混入导致的视口位移回弹，且持续向已穷尽子分类发 404 请求会触发站源限频，因此放弃纯前端兜底。
- **遇到 HTML 分类页 `page > 1` 返回 HTTP 404 时无条件当作正常末页吞掉错误** — 最强理由是实现更短，省去一次第 1 页校验。但黄果 AI 存在动态域名轮换，过期域名在全站任意路径都可能返回 404，若无条件吞掉 404 会掩盖线路失效并误判为已看完全部剧集，因此改为在内存中缓存页数上限，仅冷启动直达越界页收到 404 时以第 1 页 `data-pages` 校验确认越界。
- **在 `CatalogBrowser.snapshot()` 中对所有分类完全移除 `_library` 回填** — 最强理由是状态模型最单一。但会破坏 `local:*` 本地细分分类（如红果缓存中的“都市”等标签）以及“全部站源”视图下未提供远端分类的站源展示，因此精确限定为仅隔离“当前已走远端分类分页的站源”。

## Consequences

- **收益**：
  - 黄果 AI“全部”视图可顺畅跨过 `ai-manju`（第 6 页）与 `original`（第 8 页）边界，继续稳定加载 `ai-duanju` 第 9~80 页且不再产生 404 警告或死循环；“黄果原创”在第 8 页、“AI 漫剧”在第 6 页、“AI 短剧”在第 80 页及搜索末页均可准确收敛至「已经看到这里的全部剧集」。
  - 所有站源的远程分类（含黄果 AI“AI 短剧”）不再因 `_library` 提前塞入未来页而发生下翻位移回弹或连续零新增；任意站源即便服务端翻页异常循环返回重复数据，也在连续 2 页零新增后自动止停。
  - 加载更多出错时用户可见明确提示与手动「重试加载」入口；前台下翻不再被 `LibraryUpdater` 的 10 秒轮询误取消。
- **代价与已知上限**：
  - `Downloader.huangguoAIPages` 仅存于内存（15 分钟 TTL）；应用重启后若从磁盘缓存第 8 页继续翻第 9 页，首次越界仍会发出 1 次 404 请求加 1 次第 1 页探测以重建上限。
  - 若某动态热榜接口在极短时间内整体替换超过 2 整页内容且连续 2 页返回 100% 已见剧集，`stagnantPages >= 2` 会保守终止本次自动翻页（用户下拉刷新可重新开始）。
- **对既有笔记的影响**：
  - 细化 [2026-12-01 站源路由冻结、动态线路与分类清洗策略](../architecture/2026-12-01-source-routing-freeze-and-downgrade.md) 第 2 条中关于黄果 AI 分类接口与网页 `hg-list-page` 分页回退的实现边界，两篇互链保留。

## Verification

- Go 双版本全量竞态测试通过：`cd native && go test -race ./...` 与 `go test -race -ldflags "-X duanjuapp/native/core.buildAllSources=true" ./...` 全部通过（含新增 `TestHuangguoAICatalogPaginationHonorsJSONPagesAndSkipsExhaustedSubcategories`、`TestHuangguoAIHTMLFallbackIsolatesMatchingChannelPanelAndPagination`、`TestHuangguoAISearchLastPageStopsWithoutFalseNext`）。
- Dart 静态检查通过：`dart format --output=none --set-exit-if-changed lib test integration_test test_driver` 0 改动，`dart analyze` 在本次修改文件无错误或警告。
- Flutter 双版本全量测试通过：`flutter test --dart-define=DISABLE_REMOTE_IMAGES=true`（168/168 通过，2 项全站源用例按预期跳过）与 `--dart-define=ALL_SOURCES=true`（170/170 全部通过）。
- 决策笔记三线校验全部通过（9 篇目录、格式与归档校验全部合格）。
- 原生核心线上纯文本复测（不请求任何图片）：黄果 AI `""`（全部）1~14 页全部成功且无 404 警告，`ai-duanju` 1~14 页每页 24 部 0 重复，`ai-manju` 第 6 页准确收敛 `hasMore=false`，`original` 第 8 页准确收敛 `hasMore=false`。设备端 UI 滚动验收待集中验证阶段执行。
