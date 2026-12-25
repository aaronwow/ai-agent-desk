# 目录怎么放

由 eng-tools 在第 1 层建好，以后按这个放。已有工程的项目沿用原来的目录，只对照“每类东西只有一个家”这条。

```
项目/
├─ AGENTS.md            项目技术规范，加一小段 .desk 引用
├─ design/              策划文档，一个系统一个文件
│  └─ data/             数值和内容表，文本格式，是唯一来源
├─ contract/            两端约定：命令、事件、样例
├─ server/
│  ├─ rules/            纯规则：不联网、不读系统时间、不自己取随机数
│  ├─ host/             网络、存储、进程
│  └─ tests/
├─ client/              引擎工程
│  ├─ Source/           代码按功能分模块
│  └─ Content/
│     ├─ Characters/ Props/ Environment/ Animation/ VFX/ UI/ Audio/ Materials/
│     ├─ Maps/          Main/ 正式世界，Lab/ 样板和测试关卡
│     └─ ThirdParty/    外来素材，附许可
├─ art-source/          建模和贴图源文件
├─ tools/               生成、导入、检查脚本
└─ docs/                架构、验收记录、测量结果
```

- **每类东西只有一个家。** 正式内容不放测试目录，测试内容不被正式内容引用。
- 生成出来的文件写明由谁生成，不手改。
- 每帧运行的代码用文件名标出，见 [热路径](hot-path.md)。
- 命名由 tech-art 定一张表，用脚本检查。
- 大文件是否进版本库，由负责人在第 1 层定好，配 Git LFS 或单独存放。
