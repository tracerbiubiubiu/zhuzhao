# zhuzhao 文档入口

从[系统架构总览](architecture/system-overview.md)看清五仓分工，或从[当前能力和验收范围](review/11-project-control.md)确认某项功能在哪个版本得到验证。

| 要做的事 | 阅读入口 |
| --- | --- |
| 了解登录、工单和权限 | [模块索引](modules/README.md) · [安全架构与内网准入](architecture/security-architecture.md) |
| 跟踪一项风险的处置 | [风险与派单](modules/risk.md) · [工单](modules/ticket.md) · [文件证据](modules/storage.md) |
| 排查跨服务执行 | [受控联动](modules/b3-integration.md) · [通知](modules/notification.md) · [运维手册](ops/runbook.md) |
| 对接接口或准备变更 | [API](api/README.md) · [开发指南](guides/development.md) · [工程公约](standards.md) · [贡献约定](contributing.md) |
| 查契约、决策与后续范围 | [设计契约](design/README.md) · [决策记录](adr/README.md) · [路线图](roadmap.md) · [规划](planning/README.md) |
| 维护文档和工作资料 | [文档约定](documentation.md) · [模板](toolkit/README.md) · [材料目录](materials.md) |

## 查阅历史过程文档

**永久归档标签** `archive/phase1-6-process-docs-2026-12` 指向 `8139ba43`。在仓库根目录执行下列命令，将占位路径替换为归档中的实际路径。第一条只读，第二条恢复指定文件并暂存。

```sh
git show archive/phase1-6-process-docs-2026-12:docs/<path>
git checkout archive/phase1-6-process-docs-2026-12 -- docs/<path>
```

历史设计、批次报告和交接按当时版本查阅。主线维护现势说明、仍有效的设计及被程序、门禁消费的合同与证据。
