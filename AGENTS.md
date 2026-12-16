# 项目与分支约定

本仓库同时承载 Dora2API 和 DomiAPI，不能按当前页面名称推断部署目标。

- Dora2API 的功能修复先在 `dora2api` 分支开发、测试并提交，再合并到 `main`。Dora2API 的发布包从 `dora2api` 分支构建。
- `main` 是集成主分支，并含 DomiAPI 的前端定制。合并共用功能时保留 DomiAPI 的品牌、首页及已有功能，不把这些前端差异反向覆盖到 Dora2API。
- 提交前检查分支、工作树和已有未提交改动；只提交本次任务的文件。发布记录必须写明项目、分支、提交和服务器容器名。
- 详细目标对应关系与合并流程见 [docs/PROJECT_VARIANTS.md](docs/PROJECT_VARIANTS.md)。
