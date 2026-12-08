# 团队 Git 协作规则（可直接转发）

> 每个需求从上游 `OpenCSGs/csgclaw` 的最新 main 切一个独立分支（一个 PR 对应一个分支），开发完推到自己的 fork，再向上游 main 提 PR。评审期间只在这个分支上提交修改，不要在它上面开始别的需求；提 PR 前把分支收成一个 commit。自己 fork 的 main 不用管。大家的代码不会推到同一个分支，而是各自的分支分别合并进上游 main，main 就是最终同步点。

## 六条规则

1. **一需求一分支**：从上游 `upstream/main` 切 `feat/xxx`，不从 fork 的 main 切。
2. **一 PR 一分支**：一个分支只对应一个 PR，合并后退休，下个需求换新分支。
3. **单 commit**：提 PR 前把分支压成 1 个 commit（squash）。
4. **评审期不换分支**：修改继续 push 到同一分支，PR 自动更新。
5. **PR 目标 = 上游 main**：base 选上游 main，head 选 `你的用户名:feat/xxx`。
6. **汇合点 = 上游 main**：各人分支分别合并进 main，不是所有人推同一个分支。

## 速查命令

```bash
git remote add upstream https://github.com/OpenCSGs/csgclaw.git   # 一次性
git fetch upstream

git switch -c feat/xxx upstream/main        # 切分支
git add -A && git commit -m "feat(web): …"  # 开发（可多次）
git reset --soft upstream/main && git commit -m "feat(web): …"  # 收成一条
git push -u origin feat/xxx                 # 推到你的 fork

# 冲突：同一分支上 rebase，再 force-with-lease 推回
git fetch upstream && git rebase upstream/main
git push --force-with-lease origin feat/xxx

# 需要时同步 fork 的 main
git fetch upstream && git switch main && git merge upstream/main && git push origin main
```

## 常见误解

- 「搞到自己 fork 的仓库里就行」→ fork 只是中转，PR 合进上游 main 才算正式代码。
- 「大家推同一个分支」→ 各人各分支，最终都合并进上游 main。
- 「评审时要另开分支」→ 不，继续 push 同一分支。
- 「一个分支挂多个 PR」→ 同一分支同时只能有一个 open PR。
- 「从 fork 的 main 切分支」→ 会带进无关提交。

> 上游仓库名是 `OpenCSGs/csgclaw`（带 s）；`opencsg/csgclaw` 不存在，`hhjyncx/csgclaw` 是个人 fork，不要写进规范。
