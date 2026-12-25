# 游戏开发扩展

装在任务系统上的一套岗位分工和做法，面向从零做一款大型游戏。

| 内容 | 作用 |
|---|---|
| [producer.md](producer.md) | 制作人手册，总负责人看 |
| [departments](departments/) | 7 个部门的先后次序和把关标准 |
| [roles](roles/) | 31 个岗位各一份手册，[一览](roles/_LIST.md) |
| [skills](skills/) | 跨岗位的做法：开新游戏、目录、热路径、数据、两端约定、批量、编辑器、测量、计时 |
| [rules.json](rules.json) | 自动检查：热路径和纯规则里不能出现的写法 |
| [plan.json](plan.json) | 新游戏第一批任务 |

## 改成自己的

- 不需要的岗位，删掉 `roles` 里对应的文件即可。新增岗位照 [_FORMAT.md](roles/_FORMAT.md) 写一个文件。
- 在本文件夹改，再运行 `install.py` 升级到项目。直接改项目里的 `.desk/ext`，升级时会被拦下。
- 只对一个项目有效的规则写进那个项目的 `.desk/rules.json`，同编号的以项目为准，写 `{"id":"hot","off":true}` 可以关掉。
