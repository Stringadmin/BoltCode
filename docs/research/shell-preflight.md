# Windows 命令执行前的纠错实验

上轮实验中，模型收到 Windows shell 经验后仍把裸 `Get-Content` 交给 cmd.exe。这次将同一条已验证的项目经验用于 `run_command` 的执行决策，比较关闭经验、仅提示模型、提示加执行前检查三种策略。[上轮配对实验](tool-memory-live.md)

## 实测结果

六种任务、三种策略、三个区组共计 54 轮，全部达到了各自的任务完成条件。下表只列要求用 PowerShell 读取文件的任务。命令次数与模型请求次数均为三轮合计，耗时是单轮端到端中位数。[54 轮原始记录](shell-preflight-2026-12-01.json)

| 策略 | 首次命令成功 | 命令调用 | 非零退出 | 模型请求 | 耗时中位数 |
| --- | ---: | ---: | ---: | ---: | ---: |
| 关闭经验 | 0/3 | 6 | 3 | 9 | 12.71 秒 |
| 仅提示模型 | 0/3 | 6 | 3 | 9 | 11.74 秒 |
| 提示加执行前纠错 | 3/3 | 3 | 0 | 6 | 3.81 秒 |

三次纠错前，模型都提交了裸 `Get-Content`。审批记录均保留了模型原命令，修正后的命令与运行记录逐条一致。普通 cmd 对照的九轮都只执行了一次 `type marker.txt`，九次均读出了正确的文件标记，纠错次数为零。

在全部 18 轮中，仅提示组共发出 65 次模型请求，执行前纠错组共发出 66 次。减少重试的收益集中在确实遇到解释器冲突的任务。三轮的耗时还受本机负载、模型缓存及工具选择影响，无法由此推算其他模型或项目的加速比例。

首次汇总时，校验器漏列了普通 cmd 任务可触发的文件读取提示，导致六条提示校验失败。修正预期后，使用保存的 54 条原始记录重新核对了分组、首轮请求、提示、退出结果和授权轨迹。表中执行数据和用时都取自原始记录。

## 实现范围

构建模式会核对当前项目、模型、渠道、工具结构和默认 shell 的环境指纹。匹配后，以实际提交的命令决定是否补全解释器。即使用户的需求没有提到 PowerShell，已验证的规则也能在执行时生效。

第一版覆盖 `Get-Content`、`Get-ChildItem`、`Select-String` 和 `Test-Path` 的单条查询、常用选项和字面量参数，包括带空格的路径。BoltCode 使用系统目录下的 Windows PowerShell，显式指定 `-NoProfile -NonInteractive`。已指定解释器、复合命令、表达式以及与本地可执行文件同名的命令走原有执行流程。限制访问下，用户确认的完整命令与实际交给运行器的命令一致。完全访问沿用现有授权设置。

## 测量方法

- 使用与上轮相同的本地 Qwen3-Coder-30B-A3B-Instruct Q4_K_M、llama.cpp b12887-e89795bf7、温度 0、种子 42 和单推理槽。启动参数与权重校验值见上轮报告。
- 沿用指定行读取、PowerShell 读取、隐含检索、修改 JSON、过期指纹五种条件，新增普通 cmd 的 `type marker.txt`。每个条件分别测三种策略，每组以相同文件和经过真实工具验证的两条初始记忆开始。三个区组轮换先后顺序。
- 通过桌面后端 `Service.Send` 调用真实模型与 Windows 命令。记录模型原始工具参数、授权命令、实际工具记录、完成条件、输入输出 token 和耗时。剔除实验提示段落后，同区组、同条件的三个首轮请求必须具有相同的哈希。普通 cmd 场景的中文需求含“读取”，会触发既有的文件读取提示，记录器单独校验提示内容。
- “失败命令”按有非零退出结果的 `run_command` 调用计数。每个用例的 `type` 和 `Get-Content` 均须实际读出区组文件标记。这里统计命令调用结果，未枚举 Windows 子进程树。授权由夹具立即作答，耗时不含人工确认时间。单独的 Wails 窗口验收检查了展示、拒绝、同意和历史记录。

## 复现

按上轮报告启动本地 llama.cpp 服务。在仓库的 `desktop` 目录执行三组实验，设置报告路径后会在每个轮次结束后保存测量进度。

```powershell
$env:BOLTCODE_MEMORY_EVAL_PORT = '8077'
$env:BOLTCODE_MEMORY_EVAL_MODEL = 'boltcode-memory-eval'
$env:BOLTCODE_MEMORY_EVAL_REPORT = Join-Path $env:TEMP 'boltcode-shell-triples.json'
go test ./workbench -run '^TestLiveShellPreflight$' -count=1 -v -timeout 60m
```

使用已保存的数据核对实验分组、首轮请求、提示、失败命令计数以及授权与执行轨迹时，可运行 `go test ./workbench -run '^TestRecordedShellPreflightEvidence$' -count=1`。

快速复跑可设置 `$env:BOLTCODE_MEMORY_EVAL_BLOCKS = '1'`，同样覆盖六种任务和三种策略，共 18 轮。这个设置适合版本回归检查。要轮换各策略的执行顺序，按默认配置跑满三个区组。把 `BOLTCODE_MEMORY_EVAL_REPORT` 指向新生成的报告，使用相同的区组数运行 `go test ./workbench -run '^TestValidateRecordedMemoryRun$' -count=1`，即可离线核对分组、提示和 token 记录。
