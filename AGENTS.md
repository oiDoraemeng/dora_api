# 项目与分支约定

本仓库同时承载 Dora2API 和 DomiAPI，不能按当前页面名称推断部署目标。

- Dora2API 只在 `dora2api` 分支开发、测试、提交和构建；按用户最新指令，不再合并到 `main`。
- Dora2API 首页保持原有风格，基线为原线上提交 `e6f0de535` 的 `frontend/src/views/HomeView.vue`。不能将其他产品的首页设计带入 Dora2API；用户未明确要求时不重做首页。
- `main` 含 DomiAPI 的前端定制，与 Dora2API 独立维护；不要修改或合并它来处理 Dora2API 任务。
- 提交前检查分支、工作树和已有未提交改动；只提交本次任务的文件。发布记录必须写明项目、分支、提交和服务器容器名。
- 详细目标对应关系与合并流程见 [docs/PROJECT_VARIANTS.md](docs/PROJECT_VARIANTS.md)。
