# Agent Note: 站源路由冻结、动态线路与分类清洗策略

Status: implemented

## Problem

全站源版接入的外部站源存在域名轮换、接口限频、CDN 封锁与上游分类脏数据膨胀问题：

1. 黄果分组中的 `huangguo-video` 全站返回 Cloudflare `HTTP 403 / error code 1007`，`cloudfront`（黄果旧版）频繁触发 `4007` 限频且集数与清晰度偏旧；直接删除枚举会导致老用户本地权限配置、历史记录与局域网同步无法兼容。
2. 黄豆旧域名 `tideember.cc` 停服、`xqjurgek.top` 证书过期，静态单域配置容易整体不可用；同时上游新增金币/积分付费类型（`money` / `coin` / `points`）。
3. 剧果 `/categories` 接口返回的脏标签数量超过 420 条，触发原生核心原先的 300 条硬编码上限而报错。
4. 网果搜索页启用安全验证导致在线搜索接口返回空，需要维持目录、详情与播放正常可用并提供本地搜索兜底。

## Decision

采用“路由级冻结 + 动态线路发现 + 有界清洗 + 本地检索回落”的分级维护结构：

1. **黄果旧路线路由级冻结（0.2.81 起）**：
   - 在 Go 核心（`isHuangguoProviderSource`、`app_runtime.go`、`app_categories.go`、`GetHuangguoChapters`）停用 `cloudfront` 与 `huangguo-video` 入口并由 `nativeAuthorizeInput` 统一拦截新请求；在 Flutter 侧将其从 `SourceSite.knownValues` 与 `pagedSearch` 移除，黄果分组仅展示新版 `huangguoai`。
   - 保留 `SourceSite.allValues` 枚举与底层协议代码，保证老用户配置、历史记录、备份恢复与局域网同步平滑兼容，并支持后续按需解冻。
2. **动态线路发现（0.2.80 / 0.2.82）**：
   - 黄果 AI（`huangguoai`）全链路动态采信导航页 `data-url` 下发的内容线路，适配 `POST /api/videos/{id}/episodes/{ep}/playback` 动态取流与 `providerMediaCredentials` 鉴权头透传，分类接口失败时回退网页 `hg-list-page` 分页。
   - 黄豆（`huangdou`）默认线路切换至 `https://lozmglzt.cc` 及 5 条兜底域名，新增 `discoverHuangdouRoutes` 解析官方镜像的 AES-256-GCM 线路清单并自动故障转移，忽略指向废弃旧域的本地残留配置；补齐 `money` / `coin` / `points` 付费类型解析。
3. **剧果分类清洗与有界截断（0.2.82）**：
   - 剧果（`huangju`）将 `/categories` 响应体上限放宽至 1 MB、数组上限放宽至 5000，过滤零剧集、含拼接逗号的超长脏标签及重复项后，按剧集数降序保留前 120 个有效主分类（加“全部”“最新”共 122 项）。
4. **网果搜索回落本机筛选（0.2.82）**：
   - 网果（`wangguo`）关闭 Go 侧 `duanjuProviderCatalog` 的 `Searcher` / `Paged` 标记并从 Flutter `SourceSite.duanjuPaged` 移除，`nativeCatalog` 对不支持在线搜索的短剧源平滑回落至 `LocalSearch`；目录浏览、详情与在线播放保持不变。

## Alternatives considered

- **直接物理删除失效站源的枚举与实现代码** — 优点是代码更精简；但会破坏既有用户的 `LocalStore` 权限配置、旧备份与局域网同步反序列化，且源站恢复时需重写协议，因此选择路由级冻结。
- **对剧果分类直接放开数组数量不做清洗截断** — 优点是改动更小；但上游脏标签会拖慢分类栏渲染并放大本地快照体积，因此采用清洗后保留 Top 120 的有界策略。

## Consequences

- **收益**：老用户升级、备份恢复与局域网同步保持兼容；黄果 AI 与黄豆支持源站换域自动适应；剧果分类解析恢复稳定（122 项）；网果浏览与播放不受搜索页异常影响。
- **代价与已知上限**：底层仍保留冻结路线的协议代码与枚举；网果当前仅筛选本机已加载剧库。第 1 条“黄果旧路线路由级冻结”已于 [2026-12-02 站源协议修复、启用与黄果冻结内容剔除](2026-12-02-source-recovery-and-frozen-removal.md) 中由彻底剔除方案部分取代，第 2 条中关于黄豆（`huangdou`）的策略已于 [2026-12-02 全站可播性剔除、全站集数补齐与桌面播放追剧模式](2026-12-02-site-audit-episode-count-and-desktop-follow.md) 中由彻底剔除取代，黄果 AI 分页上限与 `hg-list-page` 面板回退边界于 [2026-12-02 黄果 AI 分页越界卡死与远程分类无限滚动重复回弹修复](../bug-fix/2026-12-02-huangguoai-pagination-and-infinite-scroll-dedup.md) 中进一步细化，其余黄果 AI、剧果、网果决策仍持续生效。

## Verification

- Go 双版本（默认红果版与 `--all-sources` 全站源版 `-race`）定向测试及 `test/catalog_categories_test.dart` 双版本测试通过。
- 本机文本链路巡检确认黄果 AI、黄豆、剧果、网果目录/详情/播放/媒体 206 链路可用，剧果分类返回 122 项；设备端播放验收待集中验证阶段执行。
