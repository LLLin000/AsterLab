# AsterLab 工程工作流、验收门禁与发版指南（权威文档）

本文件合并并取代原 `HANDOFF-VPS.md`、`docs/engineering/*` 与 `docs/release/*` 中的冗余说明，规范日常研发、自动化验真、内测反馈与发版流程。

---

## 1. 工作区隔离与分支纪律

- 并行工作区（如 `integration/`、`product/`、`aci/`）内的四仓必须保持 `go.mod` `replace` 全部指向当前工作区同级目录；开工与提交前运行：
  ```powershell
  powershell -File scripts/verify_workspace_isolation.ps1
  ```
- 严禁直接推送 `main`；功能与修复在工作分支（如 `feat/megaswarm-unified-v1`、`agent/<ID>-<slug>`）完成验证后再合并。
- 严禁运行全仓 `git checkout -- <dir>/`（测试刷新截图时仅按 `*.png` 精确回退）。

---

## 2. 五级本地与 CI 验收门禁

1. **静态 UI 规范 + MyGo 响应式/线程安全门禁（均须 0 严重违规）**：
   ```powershell
   python scripts/ci/check_ui_hygiene.py
   python scripts/ci/check_mygo_vet.py
   ```
2. **统一 Go 构建、测试与 `MYGO_CHECK_DAMAGE=1` 渲染一致性门禁**：
   ```powershell
   # AsterCore / AsterUI / AsterNous
   go test ./...
   # AsterLab（含 pluginsdk -race、internal/cmd/e2e/root 全套测试与 MYGO_CHECK_DAMAGE=1 帧不变量门禁）
   cd pluginsdk && go test -race -count=1 ./...
   python scripts/ci/run_go_gate.py
   ```
3. **实机窗口与发版产物冒烟门禁（`mygo-automation`）**：
   - 构建正式发行版（`-tags=mygo_noinspector`）与自动化测试版（`-tags=e2e`），统一运行跨平台实机门禁：
     ```powershell
     python scripts/ci/smoke_real_app.py --release-bin <mygo-run-release> --e2e-bin <mygo-run-e2e>
     ```
   - 自动核验：Phase A 正式版冷启动不崩且已剥离自动化端口；Phase B 真实 OS 窗口（Linux Xvfb / Windows 桌面 / macOS）走通打开实验 → 实时日程 → 全屏日历/储藏室 → 设置切换 → 新建落盘 → 进程冷重启复现。
4. **五端发布包完整性校验（`publish-release` 前阻断）**：
   ```powershell
   python scripts/ci/verify_release_bundle.py --platform <windows|linux|macos|android|ios> --version <ver>
   ```
5. **文档站点与 SDK 校验**：
   ```powershell
   python scripts/sdk/check.py
   python scripts/docs/assemble_site.py tmp/site-check
   ```

---

## 3. 正式发版构建（Windows）

- 所有面向用户的正式发行版必须使用 `-tags=mygo_noinspector` 剥离底层 F12 检查器：
  ```powershell
  cd prototypes/mygo-run
  go build -tags=mygo_noinspector -o dist/mygo-run.exe .
  ```
- 若本机可执行文件从 `Low Mandatory Level` 目录构建运行并出现写盘 `Access is denied`，先排查并恢复令牌级别：`icacls <exe> /setintegritylevel Medium`。
- 内测直传密钥通过构建环境 `BETA_FEEDBACK_KEY` / `BETA_FEEDBACK_ENDPOINT` 注入，严禁硬编码进源码。

---

## 4. 内测反馈拉取与修复 SOP（`FB-YYYYMMDD-HHMMSS`）

1. 反馈源位于私有仓库 `LLLin000/asterlab-feedback` 的 `submissions/FB-*/`（含 `feedback.md`、`manifest.json`、`logs/recent.log` 与 `shots/*.png`）。
2. 将反馈仓库 clone/pull 至会话临时 `scratch` 目录读取 `feedback.md` 并**逐张查看全部原始截图**；严禁将反馈截图或真实 Key 提交进主仓库。
3. 修复完成后复现原场景并截对比图确认，在反馈单或回复中附上对应修复提交与验证结果。
