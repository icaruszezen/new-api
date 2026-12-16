# AI 开发工作流注意事项

本仓库通用 AI 协作规范，适用于 Antigravity、Claude Code、Cursor 等所有 AI 工具，须与 `AGENTS.md`、`web/AGENTS.md` 一并遵守。

## 1. 分支与 PR 开发规范（禁止直接在 `main` 开发）

- **适用范围**：所有修改仓库文件的任务（功能、修复、重构、配置、文档）均须拉独立分支开发，严禁直接在 `main` 修改或提交。
- **拉取分支**：开始新任务前先同步 `origin/main`，再切出不追踪 `origin/main` 的新分支：
  ```bash
  git fetch origin main
  git checkout --no-track -b <type>/<topic> origin/main
  ```
  前缀按语义选用 `feat/`、`fix/`、`refactor/`、`docs/`、`chore/`，主题用简短英文 kebab-case（如 `feat/user-quota-export`）。
- **状态保护**：
  - 若已在对应任务的非 `main` 分支（如续修同一 PR），继续在该分支开发。
  - 若当前在 `main` 且有未提交改动，严禁丢弃、覆盖或强行提交；先暂停向用户确认。
- **自动交付**：代码、测试、typecheck/lint 及 UI 验收（若涉及）全部通过后，依次执行：
  1. 检查 `git status` 与 `git diff`，确认无无关改动、临时库或截图产物后在当前分支 `git commit`。
  2. 推送到个人 fork：`git push -u origin <branch>`（严禁推送至 `upstream`）。
  3. 按 `.github/PULL_REQUEST_TEMPLATE.md` 创建 PR，目标显式锁定为个人 fork，**不自动合并**：
     ```bash
     gh pr create --repo icaruszezen/new-api --base main --head <branch> ...
     ```
  4. 遵守 `AGENTS.md` 的 PR 规则（保留模板结构、填写 `Proof of Work` 文字摘要、非核心维护者身份注明 AI 协助生成）。

## 2. UI 改动测试、截图检查与报告规范

- **触发条件**：涉及页面、组件、样式、布局、交互状态或文案/i18n 的界面改动，开发完成后必须拉起测试服务做真实渲染检查与截图，并以报告形式输出给用户。
- **测试服务与清理（轻量隔离优先）**：
  - 优先复用已运行的本地开发服务，但不得篡改用户自有数据与配置。
  - 若无运行中服务，默认启动隔离本地栈：
    - 后端：使用临时 SQLite（放 `/tmp/` 或 `.local-tests/`）+ `SESSION_COOKIE_SECURE=false` 启动 Go 服务（如 `SQLITE_PATH=/tmp/new-api-ui-test.db SESSION_COOKIE_SECURE=false go run main.go`，默认 `:3000`，冲突时换空闲端口）。
    - 前端：在 `web/` 执行 `bun run dev`（默认 `:5173`，自定义后端端口时配 `VITE_REACT_APP_SERVER_URL`）。
    - 依赖 Postgres/Redis 时：改用 `docker compose -f docker-compose.dev.yml up -d`（后端有改动时执行 `make dev-api-rebuild`）搭配 `cd web && bun run dev`。
  - 验收结束后关闭所有由 AI 临时拉起的进程并删除临时测试库。
- **登录态与测试数据**：
  - 隔离临时库下，AI 自动完成初始化向导创建临时 `root` 管理员并登录，按需造最小测试数据以验证受保护页面。
  - 复用用户服务且未登录时，暂停提示用户登录，切勿重置或修改用户数据。
- **检查维度与复检**：
  - 覆盖受影响页面及核心交互状态（正常态、弹窗/抽屉/表单、切换态、空态或错误态）。
  - 涉及样式/布局变更时，检查**桌面端 + 移动端**视口及**亮色 + 暗色**主题。
  - 核对排版无错位/溢出/遮挡、文字截断合理、无缺失/未翻译 i18n key、Console 无报错异常、Network 无意外 4xx/5xx。
  - 发现问题须先在当前分支修复并重新截图复检，直至全部通过。
- **报告输出与 PR 衔接**：
  - **支持图文 Artifact 的工具（如 Antigravity）**：将截图复制到 Artifact 目录，生成内嵌截图的 Markdown 验收报告（含受检页面、测试环境、检查清单、内嵌截图、问题与修复记录、结论），回复中指向该报告。
  - **CLI 工具（如 Claude Code 等）**：将截图与 `report.md` 存至 `.local-tests/ui-reports/<branch>/`（已 gitignore），回复中输出完整 Markdown 报告与本地截图路径。
  - **严禁提交截图或本地报告进 Git**。
  - UI 自检通过后，直接执行第 1 节自动 commit、push 与创建 PR（`Proof of Work` 填文字摘要），并输出完整图文报告；后续调整在同一分支追加提交。
- **受限环境与非 Web 客户端**：
  - 无浏览器或无法起服务的环境（如云端容器）**严禁假装通过**；须在报告与 PR 中明确说明未完成实机截图及原因，并完成 `bun run typecheck`、lint、相关单元测试与 `bun run build`。
  - `android/`、`electron/` UI 改动使用对应可用工具链构建测试；可运行截图时补充截图，否则同样如实说明验证边界。
