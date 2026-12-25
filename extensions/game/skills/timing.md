# 哪些操作要计时，谁负责

通用做法见 `.desk/prompts/improve.md`。这里只写做游戏时该量什么。操作名固定用下表的，才能前后比较。

| 操作名 | 是什么 | 谁量 | 变慢时先看 |
|---|---|---|---|
| build-server | 编译服务端 | eng-server-core、eng-server-gameplay、eng-ai | 是否全量重编、是否有别的编译同时在跑 |
| build-client | 编译客户端 | eng-client-core、eng-client-gameplay、eng-ui、eng-graphics | 改了被到处引用的头文件 |
| test-server、test-client | 自动测试 | 改代码的岗位 | 是否跑了无关的用例，是否有用例在空等 |
| e2e | 两端联测 | qa-function | 启动和准备数据占了多少 |
| gen-data | 生成数据表 | eng-tools、design-balance | 没变的表是否也重新生成 |
| editor-open | 打开编辑器和世界 | env-assembly、env-terrain | 是否载入了不需要的区域 |
| import-assets | 批量导入 | 各美术岗位 | 一次导入多少，是否逐个保存 |
| shader-compile | 编译着色器 | tech-art、eng-graphics | 材质母版和开关的数量 |
| place-world | 批量摆放 | env-assembly | 分段是否太小，每段是否重复准备 |
| save-verify | 保存后读回核对 | env-assembly | 能否多线程读取、只核对变化的部分 |
| bake | 烘焙、生成分级模型 | tech-art、env-lighting | 是否重做了没变的内容 |
| package | 打包 | eng-tools | 是否带进了不用的内容 |
| perf-run | 性能测量 | qa-performance | 固定时长，不追求变快 |

- 除了用时，在 `note` 里写工作量，例如“摆放 2,600 件”。没有工作量，用时没法比较。
- **标准来自实测。** 跑过几次后，负责人把一般用时加一点余量，写进 `.desk/config.json` 的 `limits`，例如 `{"build-client": 300}`。超过时会自动提醒。没有实测前不编数字。
- 玩家感受到的时间，例如每帧用时、加载时间、服务端推进用时，由 qa-performance 按[测量](measure.md)来量，不放在这里。
- 各岗位只量和提建议。要改构建、测试或导入流程，由负责人立一项任务给 eng-tools 或 tech-art。
