<div align="center">
  <img src="docs/media/boltcode-icon.png" alt="BoltCode" width="84" height="84">
  <h1>BoltCode</h1>
  <p><strong>开源桌面编程 Agent，自选模型，保留项目里验证过的经验。</strong></p>
  <p>
    <a href="https://github.com/Stringadmin/BoltCode/releases">下载 Windows 版</a> ·
    <a href="https://github.com/Stringadmin/BoltCode/blob/v0.2.0-rc.7/desktop/README.md">桌面使用指南</a> ·
    <a href="#工作区记忆">工作区记忆</a> ·
    <a href="#english">English</a>
  </p>
</div>

打开一个本地文件夹，通过对话让 Agent 读代码、做改动、运行测试。每轮的计划、工具调用、文件改动和检查结果都可以在桌面端回看。

![BoltCode 桌面端。左侧是项目对话，中间是任务及验证过程，右侧是带行号的改动审查。](docs/media/boltcode-desktop.png)

<sub>开发版界面截图，使用示例项目。</sub>

## 下载与上手

Windows x64 预发布版提供安装程序和免安装 ZIP。免安装版解压后打开 `BoltCode.exe`。运行需要 Microsoft Edge WebView2 Runtime，使用 Git 工作区时还需要安装 Git。[Windows 下载与发行说明](https://github.com/Stringadmin/BoltCode/releases)

1. 打开一个本地文件夹。空文件夹也可直接使用。有提交的 Git 仓库会为对话建立独立 worktree。
2. 在「设置 → 模型与渠道」添加接口和 API Key。同一个渠道可以保存多个模型，按需设置思维强度与上下文大小。
3. 发起对话。先用「问答」理解代码，或用「构建」执行改动。完成后打开「改动」查看 Diff。

## 桌面工作流

| 功能 | 在桌面端怎么用 |
| --- | --- |
| 对话与任务队列 | Agent 工作时可以先写下一条消息，排队后仍可编辑、撤回或提到队首。任务中断时可从原对话继续。 |
| 改动审查与撤回 | 按文件查看 Diff。Git 工作区支持查看本轮改动、预览撤回和确认合并。普通文件夹支持预览和撤回文件工具记录的改动。 |
| 可复跑的修复证据 | 用同一个项目检查命令验证改前、改后两个 Git 快照。可查看日志、退出码和结论，也可按原配置复跑。 |
| 内置浏览器 | 授权 Agent 在本地开发页执行点击、填写、刷新和断言。验收会保留步骤、结果和截图，可从对话直接复跑。 |
| 文件与模型 | 对话可引用工作区文件，也可附上图片、文档、表格等资料。图片、PDF 和视频的发送方式取决于所选模型和渠道。 |

<sub>开发版已加入简体中文／English 切换、首次设置引导，以及继续任务后按顺序发送队列。公开下载包的功能以发行说明为准。</sub>

## 工作区记忆

BoltCode 会记录项目当前的构建和测试方式，也会从执行结果中保留可复用的经验。比如一次 PowerShell 查询误在 `cmd.exe` 中执行，随后用正确解释器重试成功。下次同项目、同模型渠道和工具环境出现匹配的单条只读查询时，BoltCode 可以在执行前补全解释器。限制访问下，确认框会展示实际命令。

在输入框旁打开「工作区记忆」，可以追溯失败记录、成功修正和后续复用结果，也可以删除某条经验。对于先失败、修复后通过的网页验收，项目记忆还能在新对话中找回原步骤供复跑。[工具记忆实测记录](https://github.com/Stringadmin/BoltCode/blob/v0.2.0-rc.7/docs/research/memory-lifecycle.md)

<details>
<summary>查看同模型对照实验</summary>

旧版 BoltCode 0.2.0-rc.4 和 OpenCode 1.19.6 使用同一个本地 Qwen3-Coder 模型，在三个小型 Windows 项目上各测了 9 轮。BoltCode 通过 6/9 轮，OpenCode 通过 5/9 轮。BoltCode 的输入 token 更少，OpenCode 的失败 Shell 调用更少。该结果仅反映这组选定任务。

![同模型实验。OpenCode 和 BoltCode 分别通过 5 和 6 轮，消耗 228649 和 106548 个输入 token，出现 1 次和 3 次失败 Shell 调用。](docs/research/harness-comparison/comparison.png)

[逐轮结果、评分与复现脚本](docs/research/harness-comparison/README.md) · [独立的记忆纠错对照](https://github.com/Stringadmin/BoltCode/blob/v0.2.0-rc.7/docs/research/shell-preflight.md)

</details>

## 源码与反馈

桌面端使用 Wails、Vue 和 Go。可从公开发布的标签检出对应源码并构建。[桌面源码](https://github.com/Stringadmin/BoltCode/tree/v0.2.0-rc.7/desktop) · [构建说明](https://github.com/Stringadmin/BoltCode/blob/v0.2.0-rc.7/desktop/README.md#构建) · [命令行手册](docs/manual.md)

欢迎提交问题和改进。[GitHub Issues](https://github.com/Stringadmin/BoltCode/issues) · [贡献指南](CONTRIBUTING.md) · [MIT 许可](LICENSE)

## English

BoltCode is an open-source Windows desktop coding agent. Open a local folder or Git repository, bring your own model endpoint, and work through a chat. You can queue follow-ups, review file diffs, preview an undo, and replay checks against the before and after snapshots of a Git change. The built-in browser can run approved acceptance steps against a local development site and save the results.

Project memory keeps verified tool repairs and reusable browser checks. Open **Workspace memory** to see where a lesson came from, how it worked on later uses, or remove it from the project.

Download the Windows x64 installer or portable ZIP. The portable build runs from `BoltCode.exe` after extraction and requires Microsoft Edge WebView2 Runtime. See the release notes for the feature set of each build. [Windows downloads](https://github.com/Stringadmin/BoltCode/releases) · [Desktop source and build guide](https://github.com/Stringadmin/BoltCode/blob/v0.2.0-rc.7/desktop/README.md) · [Benchmark and reproduction steps](docs/research/harness-comparison/README.md)
