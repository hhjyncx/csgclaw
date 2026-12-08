---
name: git-fork-pr-workflow
description: 团队 Git 协作规范：Fork 仓库后从上游 main 切分支、向上游 main 提 PR 的完整流程与硬规则（一需求一分支、一 PR 一分支、单 commit、评审期不换分支、fork main 不用管）。回答"怎么提 PR / 分支怎么开 / 代码怎么同步"时使用。
---

# Git Fork 与 PR 工作流

本技能定义团队对外部仓库贡献的标准流程。用户问"怎么提 PR、分支怎么开、代码怎么同步、PR 提到哪"时，按本技能回答，不要临场发挥。

## 硬规则（HARD）

1. **一需求一分支**：每个需求从**上游** `main` 最新提交切一个独立分支（`feat/xxx`、`fix/xxx`），不从个人 fork 的 `main` 切。
2. **一 PR 一分支**：一个分支只服务一个 PR；PR 合并前不要在它上面开始别的需求；PR 合并后分支退休。
3. **单 commit**：提 PR 前把该分支压成 1 个 commit（`git reset --soft upstream/main && git commit`，或 `git rebase -i upstream/main`，或合并时 Squash and merge）。
4. **评审期不换分支**：评审意见的修改继续提交到**同一分支**并 push，PR 自动更新；不要为修改另开分支。
5. **PR 目标永远是上游 main**：base 选上游仓库 `main`，head 选 `你的用户名:feat/xxx`；not fork 的 main。
6. **fork 的 main 不用管**：它只是跟随上游的副本，不用于开发，需要时 `git fetch upstream && git merge upstream/main` 同步即可。
7. **汇合点是上游 main**：各人分支分别合并进上游 `main`；不是所有人往同一个分支 push。
8. **commit message 用 Conventional Commits**：`feat(web): …`、`fix(api): …`、`docs: …`，小写类型 + 作用域。

## 标准流程

```bash
# 0. 一次性：Fork 仓库 → 克隆自己的 fork
git clone https://github.com/你的用户名/<repo>.git
cd <repo>

# 1. 一次性：关联上游
git remote add upstream https://github.com/OpenCSGs/<repo>.git
git fetch upstream

# 2. 每个需求：从上游 main 切分支
git switch -c feat/xxx upstream/main

# 3. 开发 + 自测（多次 commit 没问题）
git add -A && git commit -m "feat(web): …"

# 4. 提 PR 前压成 1 个 commit
git reset --soft upstream/main && git commit -m "feat(web): …"
#   或 git rebase -i upstream/main（第一个 pick，其余 squash）

# 5. 推到自己的 fork
git push -u origin feat/xxx

# 6. GitHub 开 PR：base=上游 main，head=你的用户名:feat/xxx

# 7. 冲突时：在**同一分支**上同步上游后重推
git fetch upstream && git rebase upstream/main
git push --force-with-lease origin feat/xxx

# 8. 合并后分支退休；fork 的 main 需要时再同步
git fetch upstream && git switch main && git merge upstream/main && git push origin main
```

## 常见误解（回答时主动纠正）

- 「搞到自己 fork 的仓库里就行」→ fork 只是中转，代码必须经 PR 合进**上游 main** 才算进正式代码。
- 「大家推同一个分支」→ 不。各人各分支，分别合并进上游 main；main 是汇合点。
- 「评审时要另开分支」→ 不。继续 push 同一分支，PR 自动更新。
- 「一个分支能挂多个 PR」→ GitHub 上同一 head 分支同时只能有一个 open PR；合并后复用会混历史。
- 「从 fork 的 main 切分支」→ 会把无关提交带进 PR，永不这么切。

## 仓库名注意

上游是 `OpenCSGs/csgclaw`（**OpenCSGs**，带 s）。`opencsg/csgclaw` 在 GitHub 上不存在；`hhjyncx/csgclaw` 是个人 fork，不能当上游写进规范。

## 培训材料

- `assets/git-flow.jpg`：三栏泳道图（上游仓库 / 本地开发 / 个人 Fork），可发给团队新人。
- `assets/training-message.md`：可直接转发的定稿说明。

回答用户时，优先给出的定稿口径：

> 每个需求从上游 `OpenCSGs/csgclaw` 的最新 main 切一个独立分支（一个 PR 对应一个分支），开发完推到自己的 fork，再向上游 main 提 PR。评审期间只在这个分支上提交修改，不要在它上面开始别的需求；提 PR 前把分支收成一个 commit。自己 fork 的 main 不用管。大家的代码不会推到同一个分支，而是各自的分支分别合并进上游 main，main 就是最终同步点。
