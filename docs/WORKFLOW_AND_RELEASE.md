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

## 2. 四级本地验收门禁

1. **静态 UI 规范门禁（活跃包必须 0 违规）**：
   ```powershell
   python scripts/ci/check_ui_hygiene.py
   ```
2. **四仓单元测试全绿**：
   ```powershell
   # AsterCore / AsterUI / AsterNous
   go test ./...
   # AsterLab (Pure-Go Vault & GUI)
   cd prototypes/mygo-run && go test ./...
   ```
3. **实机 Direct3D 窗口像素验真（`mygo-automation`）**：
   - 构建自动化测试包（**必须带 `-tags e2e`**）：`cd prototypes/mygo-run && go build -tags e2e -o dist/mygo-run-e2e.exe .`
   - 启动时通过环境变量注入隔离目录与随机空闲回环端口：`MYGO_AUTOMATION=tcp:127.0.0.1:<port>`、`ASTERLAB_VAULT_DIR=<tmp>/vault`、`LABWORKBENCH_DATA_DIR=<tmp>/data`（临时 Vault 放在仓库 `tmp/` 下，避免低完整性令牌写系统目录受阻）。
   - 核查桌面宽屏、双侧栏同开与 `402×874` 移动视口截图，确认零截断、零溢出、零英文枚举漏出、零工程黑话。
4. **文档站点与 SDK 校验**：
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
