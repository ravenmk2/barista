# git 域详细设计

> 全局契约见 [../architecture.md](../architecture.md)；本文档是 git 域（`internal/gitrun` 及 git 命令组的行为规则）的详细设计，改动该域前必读。

## internal/gitrun 包职责

git 域：exec 封装、单仓库操作（含 Clone）、默认分支解析。

## 行为规则

- 进度面板被 q 或 Ctrl+C 中断后取消运行中的任务，等待 worker 退出并返回 1。

- 默认分支解析链（`internal/gitrun/branch.go`）：repo → top → origin-head → probe(main / master / trunk)，**逐级回退**——候选分支在该仓库无真实 ref 时落到下一级，而不是失败；全落空才报 DEFAULT_BRANCH_UNRESOLVED
- 批处理只操作检出根，普通子目录不会借用上级仓库。fetch 和 pull 显式 false 传入 --no-prune 或 --no-rebase，flag 与工作区偏好均缺省时沿用 Git 配置。空仓库首次 pull 按完整新历史统计提交。
- status 的 detail.aheadKnown 表示能否比较上游。push 遇已配置但本地跟踪引用缺失时报 UPSTREAM_MISSING（exit 1），先 fetch 刷新或传 --allow-missing-upstream 允许普通推送，可能重建分支。没有配置上游时仍自动建立跟踪，--tags 行为不变。
- checkout 分支解析：本地已有该分支直接 checkout；远端有同名分支时 `checkout --track origin/<branch>` 建本地跟踪分支；都没有才 `--no-track` 新建（否则 push.default=simple 推不上去）；push 在无 upstream 时自动 `-u origin <branch>`
- status 不静默联网，ahead / behind 基于本地缓存的远端引用
- fetch 报告更新靠 `git fetch` 前后 `for-each-ref refs/remotes` 快照 diff（不解析 git 人读输出），`kind: update` 的 ref 用 `rev-list --count OLD..NEW` 补提交数，new / delete 不计数；detail 键：`prune`、`updated`、`updates[]`
- pull 报告更新靠 `git pull` 前后 `rev-parse HEAD` 对比，HEAD 变化时 `rev-list --count` 计数并取 `log --format='%h %s'`（上限 20 条）进 `commitList`；detail 键：`rebase`、`updated`、`commits`、`commitList`
- fetch/pull 重试（通用循环在 `internal/retry`，git 专属分类在 `internal/gitrun/retry.go`）：分类用**永久性错误黑名单**（认证/权限、仓库不存在、HTTP 401/403/404、合并冲突、工作区脏、无 upstream、本地锁文件等），命中立即失败；**未命中黑名单的一律重试**——git 的兜底报错（如 `Could not read from remote repository`，网络抖动、sshd 并发限流、权限问题都汇聚成它）无法靠报文区分，探测远端可达性也不能（限流的 sshd 照样应答 ls-remote），所以宁可偶发"对永久错误多试几次"也不漏掉可恢复的瞬时失败。只重试网络命令本身（快照/rev-parse/rev-list 等本地操作不重试）；退避 `1s<<(attempt-1)` 封顶 30s、可被 ctx 取消打断；`--retries N` = 重试 N 次（总尝试 N+1），默认 10，flag 未给出时回退 `git.fetch.retries` / `git.pull.retries`（整数、非负才生效）。幂等性：fetch 无副作用，pull 失败后重跑等价于再执行一次 pull。成功与失败的 detail 均含 `attempts`（≥1）。重试过程可见性：gitrun 通过 `runner.WithProgress`/`Reportf`（context 携带的进度回调，缺省 no-op）上报每次重试；非 TTY 文本模式由 cli 接线到 stderr 即时打印（`barista: <repo>: attempt 1/11 failed (...); retrying in 1s`，不污染 stdout 结果流），TTY panel 与 `--json` 不展示中途进度（最终结果含 attempts）
