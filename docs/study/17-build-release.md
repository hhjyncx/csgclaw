# 17 构建、发布与安装 —— 从源码到三平台产物

> 范围：`scripts/`（33 文件 ≈6.9k 行）、`.github/workflows/`（6 个）、`Dockerfile`、`Makefile` 发布相关 target、`install.sh/ps1`。

## 1. 本地构建

`Makefile` 与 `scripts/build.ps1`（`build.cmd` 仅转发）流程一致：

```
build-web        校验 Node 22.13–24 / pnpm 9–12 → web/packages/app pnpm build → web/static-dist
build-server-bin go build ./cmd/csgclaw 与 ./cmd/csgclaw-cli（-s -w）
                 LDFLAGS -X csgclaw/internal/version.{Version,Commit,BuildTime}
                 → fetch-codex-cli.sh 落到 bin/
package-release  bin/{csgclaw,csgclaw-cli,codex} + .csgclaw-bundle.json(layout:"official-bundle")
                 → dist/csgclaw_<ver>_<os>_<arch>.tar.gz|.zip（csgclaw-cli 单独出包）
desktop-backend-bundle → desktop/out/input/<os>-<arch>/backend/csgclaw（Windows 另编 update-helper.exe）
desktop-package  → electron-forge（见 16 卷）
```

**版本号**（`scripts/version.sh`）：tag 精确匹配 → `<tag>+local`；否则 `git describe --tags --always --dirty` + `+local`；无 git → `dev+local`。`package-release.sh` 强制要求 `web/static-dist/index.html`（未构建直接失败）。

## 2. Codex CLI 获取与校验

`fetch-codex-cli.sh <goos> <goarch> <outdir>`：

- 映射表 `codex-cli-platforms.txt`（linux/darwin/windows × amd64/arm64，darwin→macos x64/arm64）；
- 版本 `codex-cli-version.txt` = **0.167.1**，`codex-cli-checksums.txt` 存 6 个 sha256；
- URL：`${CODEX_CLI_DOWNLOAD_BASE_URL:-https://csgclaw.opencsg.com/codex-cli}/v<ver>/codex-package_<ver>_<goos>_<goarch>.tar.gz`，`curl --retry 3`，`sha256sum`/`shasum` 校验；
- 解包必须含 `bin/<binary>`、`codex-package.json`、`codex-resources`、`codex-path`；**resources/path/json 放在输出目录的父级**（保留官方布局），二进制 0755 入 outdir；
- **无本地缓存**：每次 `mktemp` 重下（只有 pnpm store 在 CI 缓存）。

## 3. release.yml 流水线

- 触发：tag `v*` 或 `workflow_dispatch`（`version`、`desktop_target`、`recovery_run_id`）。
- `prepare` 由 `release-platforms.txt` 生成矩阵：linux amd64/arm64、darwin arm64/amd64、windows amd64；runner 映射 ubuntu-24.04 / ubuntu-24.04-arm / macos-15 / macos-15-intel / windows-2025。
- `web`：构建 static-dist；`build`：矩阵调 `release-build-all.sh` 出 `dist-*`。
- `desktop-build`：macOS 导入 p12 → codesign + notarytool + stapler + `hdiutil verify` + `spctl`；Windows 配 pfx，并从远端取 `RELEASES` 做 Squirrel 增量；Linux 装 `dpkg/fakeroot`（DEB）。
- `collect-desktop-release-assets.mjs` 收 DMG、macOS ZIP、`*Setup.exe`、DEB 及 `updates/<platform>/<arch>` feed；`windows-store-build` 调 `windows-store-msix.yml` 产 MSIX。
- `merge-and-release`：softprops 上传 `dist/csgclaw*` 到 GitHub Release（beta 标 prerelease）；`publish-desktop-oss` 写 OSS `opencsg-public-resource/csgclaw-desktop`：`releases/<ver>/`（`--ignore-existing` 不可变）、`channels/<channel>/updates/`、`channels/<channel>/downloads.json`（`no-cache`）。

## 4. 桌面发布脚本（顺序即依赖）

```
desktop-oss-release.mjs        build/manifest/upload/upload-packages（build 只覆盖 darwin/windows）
macos-desktop-package.mjs      仅 macOS：校验 APPLE_* → 临时 keychain 导入证书 → 按 arch make desktop-package
                               → 签 DMG → 提交公证 → 并行验 app 与更新 ZIP → staple/validate → collect
collect-desktop-release-assets.mjs  forge out/make → 标准名 + updates feed
desktop-release-artifacts.mjs  命名表（dmg/zip/deb/exe）、通道推断、alpha 版本校验
```

**断点语义**：`release-recovery.mjs` 要求源 run 是本仓 tag push、beta 版本、conclusion=failure，且**只有目标桌面 job 失败、其余成功**；复用 `dist-*` 与成功的 `desktop-dist-*`，只重建指定平台。`release-retry.yml` 用 `reRunWorkflowFailedJobs` 最多 3 次；`republish-desktop-oss.yml` 从成功 run 的 artifacts 重发 OSS。

## 5. 安装脚本

| 平台 | 安装位置 | 入口 |
| --- | --- | --- |
| `install.sh` | `~/.local/lib/csgclaw/<ver>/` | 软链 `~/.local/bin/{csgclaw,csgclaw-cli}` |
| `install.ps1` | `%LOCALAPPDATA%\Programs\csgclaw\{bin,lib\csgclaw\<ver>}` | 优先符号链接，失败退 `.cmd`，写用户 PATH |

仅支持 darwin/arm64、linux/amd64、linux/arm64（sh）与 Windows（ps1）；`latest` 取 `/releases/latest` 的 `tag_name`。**升级 = 删同版本目录后重装**；两者都没有独立卸载命令。

## 6. Dockerfile

Alpine 三段式：`web`（node:22.13.0-alpine + pnpm 构建 static-dist）→ `build`（golang:1.26.10-alpine 交叉编译两二进制，`-trimpath -s -w`，仅 linux 取 Codex）→ runtime 复制 `/out` 到 `/opt/csgclaw`，建 `/usr/local/bin` 软链与 `.csgclaw-bundle.json`，`ENTRYPOINT /opt/csgclaw/bin/csgclaw`。

## 7. 其他 workflow

- `pr-message.yml`：校验 PR 标题/正文格式（Conventional Commits，禁 `Co-authored-by`）——与 `AGENTS.md` 的 Git 规则一致。
- `publish-csgclaw-ui.yml`：单独发布 `csgclaw-ui` 包。
- `release-retry.yml` / `republish-desktop-oss.yml`：见 §4。

## 8. 坑

1. `install.sh` 不支持 darwin/amd64 与 Windows（Intel Mac 用户无脚本可用）。
2. Codex CLI 无缓存，每次构建重下（CI 带宽与稳定性成本）。
3. 版本与校验和硬编码在两个 txt 文件，升版需同步修改。
4. `build.ps1` 内 release 平台表硬编码，易与 `release-platforms.txt` 漂移。
5. 资产收集依赖 forge 精确文件名，改名即断。
6. 恢复流程只允许单个桌面平台失败，多平台同时失败只能重跑整条流水线。
