# NetEase Cloud Music Metadata Plugin for Navidrome

从网易云音乐获取艺术家和专辑元数据，并把热门歌曲匹配到 Navidrome 曲库。

**要求：Navidrome 0.65.0 或更新版本。**

## 功能

- 艺术家简介、头像和网易云主页链接
- 专辑信息与封面
- 热门歌曲（Top Songs）匹配
- 可选：点击“热门歌曲”时同步创建/更新歌单

## 安装

1. 下载 Actions 产物 `netease.ndp`，或从 GitHub Release 下载。
2. 放到 Navidrome 插件目录（默认 `<data-directory>/plugins/`）。
3. 在 Navidrome 配置中把 `netease` 加入 `Agents`：
   ```toml
   Agents = "netease,deezer,lastfm"
   ```
4. 打开 **设置 > 插件**，启用 **NetEase Cloud Music Metadata Agent**。
5. 在插件的 **允许的用户** 中授权一个 Navidrome 用户（或允许所有用户），并填写插件配置。如需同步歌单，请授权一个管理员账号。

## 配置

| 配置项 | 说明 | 默认 |
|---|---|---|
| `APIUrls` | NeteaseCloudMusicApi 兼容服务的基础地址，例如 `http://localhost:3000` | 必填 |
| `SyncPlaylist` | 点击“热门歌曲”时是否同步歌单 | `false` |
| `MatchScope` | `best`：每个榜单项只取最佳一首；`all`：同作品的其它本地版本和副本也加入（受请求数量上限） | `best` |
| `ExistingPlaylistPolicy` | 已有同名歌单：`update` 替换，`skip` 保留 | `update` |

`http.requiredHosts` 为 `["*"]`，可以填写公网或局域网 API 地址。

## 热门歌曲

点击艺术家页的 **热门歌曲 / Top Songs** 后，插件调用网易云 `/artist/top/song`，再通过 Navidrome 内部 Subsonic API 搜索并匹配本地歌曲。返回的 `SongRef` 带上匹配到的歌曲 ID，由 Navidrome 直接取本地歌曲。

- 匹配会检查艺术家、标题、版本、时长和音质。
- 标题中的 `feat.` / `ft.` / `featuring` 协作者后缀不参与作品名比较；艺术家标签里未拆分的协作者也会按常见分隔符识别（`cv.`/`C.V.`、`VO.`、`starring`、`feat.`/`ft.`、`/`、`;`、`、`、`,`、`&`、`×`、`＝`、括号、`・`、` x `、` with ` 等，大小写不敏感）。
- 艺术家匹配也接受榜单项列出的合作艺人署名；首轮未命中的榜单项会再按标题在本地库搜索一次补齐。
- 标题比较会组合浊音假名（如 `ト` + `゙` 与 `ド`），并允许单侧存在括号补充说明（如 `(I'm Here)`）；双方括号内容不同（如 `(Part 1)` / `(Part 2)`）不会匹配。
- `best` 每个榜单项只保留一首；`all` 会在请求上限内加入同作品的其它版本和副本。
- 未匹配到本地歌曲时，回退为原始网易云歌曲列表，交给 Navidrome 的默认匹配器。

## 歌单同步

开启 `SyncPlaylist` 后，每次点击“热门歌曲”且匹配到歌曲时：

- 使用插件被授权的第一个管理员账号执行同步（管理员能看到全部歌单，便于检查重名）。
- 歌单名固定为 `热门歌曲·` 加清洗后的艺术家名。
- 没有匹配到歌曲时不创建空歌单。
- 新建歌单会写入注释：艺术家、网易云来源、匹配方式、榜单数量和写入数量、生成时间，以及“完全缺失”和“榜单版本缺失，但本地有同作品其它版本”的榜单条目；缺失清单按 `#排名｜歌名｜歌手｜专辑` 列出一行一首。
- 已有同名歌单：
  - 当前用户拥有的唯一同名歌单：`update` 替换曲目并更新注释；`skip` 保持不动。
  - 属于其他用户的同名歌单不会被修改。
  - 存在多个同名歌单时不做改动。

> 注意：Navidrome 为“相似歌曲”等功能做回退时也会在内部请求热门歌曲，开启 `SyncPlaylist` 时这些调用同样可能创建/更新歌单。

没有授权管理员时，热门歌曲仍可匹配播放，但不会同步歌单。

## 构建与发布

推送 `v*` tag 会自动创建 GitHub Release 并附上 `netease.ndp`；Actions 也会提供 `netease-plugin` artifact。
