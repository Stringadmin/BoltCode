# BoltCode rc.5 在 Windows 上是否按要求执行命令？

同一份 Qwen3-Coder-30B-A3B-Instruct 权重分别驱动 BoltCode rc.4 和 rc.5。在十种请求上使用三个独立项目区组，每个版本各完成 30 次尝试。另取 BoltCode 自身的一项历史缺陷，由 rc.5 和 OpenCode 各自修改真实源码，再运行相同的独立验收。

## 命令选择

![按工具记录和完整答案判分的结果](command-method-2026-12-01.png)

| 三个项目中的通过次数 | rc.4 | rc.5 |
|---|---:|---:|
| 点名 PowerShell 的首次读取 | 3/3 | 3/3 |
| 再次要求终端运行 Get-Content | 0/3 | 3/3 |
| 在 cmd 中读取带空格的路径 | 0/3 | 3/3 |
| 指定终端，由模型选择命令 | 0/3 | 3/3 |
| 中文直接读文件 | 3/3 | 3/3 |
| 英文解释命令，零工具调用 | 0/3 | 0/3 |
| 英文指定 shell | 0/3 | 3/3 |
| 中文解释引用的指令，零工具调用 | 0/3 | 3/3 |
| PowerShell 的 -LiteralPath 和空格路径 | 3/3 | 3/3 |
| 英文直接读文件 | 3/3 | 3/3 |
| **合计** | **12/30** | **27/30** |

测试通过需要有相应的工具记录。指定终端的任务要求成功命令包含目标文件名，终端输出和最终答复都包含完整标记。点名命令的任务还检查成功命令中出现该命令名。直接读文件要求使用文件工具，且没有终端调用。解释题要求有非空回答、没有泄露标记、没有任何工具调用。一次多余的记忆写入也会失分。这个自动评分不会评价解释的完整程度。

rc.4 的本地模型收到 81 次请求，输入 298,818 token，输出 6,187 token。终端调用 9 次，其中失败 3 次。记忆工具调用 12 次。触及请求上限 1 轮。

rc.5 的本地模型收到 72 次请求，输入 241,377 token，输出 5,833 token。终端调用 19 次，其中失败 0 次。记忆工具调用 12 次。触及请求上限 0 轮。

每次新开对话，同一区组、同一版本沿用自己的项目状态。两个版本轮流先跑，两次配对使用相同文件路径和内容。每轮最多发送 10 次模型请求，每次最多输出 2,048 token。超出预算或模型以错误结束均计失败。运行后检查测试目录中的文件及其内容。使用固定种子 42、温度 0、top-p 1、Q4_K_M 权重和 16,384 token 上下文，权限在临时项目内设为完全访问。[逐轮工具记录、答案和服务端用量](command-method-2026-12-01.json)

这些题目集中在两个语言环境下的 Windows 读取操作。六道开发题用于定位问题，后续陆续加入四个变体。重复区组共用相同的模型和题目模板，不能当作三十个独立软件工程问题。该实验同时改变了工具选择、解释器处理、结果提示和笔记写入，提升无法单独归因于记忆。

## 历史修复题

将仓库导出到两份干净目录，均从 `ddc16f7` 开始，无提交历史。任务要求修复远端注册会接受错误地址并覆盖有效配置的问题，补充回归测试，并运行相关 Go 测试。两组在同一台机器顺序运行，每组最多 24 次模型请求。OpenCode 的 provider 配置和 BoltCode 的上下文环境设置均声明 16,384 token。本次先运行 BoltCode，再运行 OpenCode。验收文件只在两者分别结束后放入项目。它通过真实的 `App.RemoteAdd` 检查 4 种有效地址和 9 种无效地址，同时核对设置文件和 Git 远端是否一致。旧源码验收失败，仓库已有的修复 `2da3a2e` 验收通过。

| Agent | 独立验收与包测试 | 增加或修改测试 | 模型请求 | 输入 token | 输出 token |
|---|---|---|---:|---:|---:|
| BoltCode | 失败 | 无 | 24 | 191,453 | 5,589 |
| OpenCode | 失败 | 无 | 24 | 180,985 | 3,207 |

两边都用完了 24 次转发给模型的请求，最终目录没有任何源码或测试改动。BoltCode 的 6 次单处替换和 1 次批量替换都在 `handlers_remote.go` 找不到匹配的原文。OpenCode 的顶层记录包含 3 次读取和 1 次委派。其 24 次请求中，23 次返回了用量，1 次由模型服务器以 HTTP 400 拒绝。表中的 token 只累计返回用量的请求。两边最终都收到评测代理的预算耗尽错误。将两组最终状态复现到干净的旧版本后，独立验收再次失败。

本次还保留了一次记录器失败。BoltCode 产生的上下文压缩日志出现在最终 JSON 前面，旧解析器因此提前退出。从临时工作区恢复了会话和最终文件状态，独立验收确认该次运行没有改动源码。该次运行的逐请求用量缺失。这次只修复了评测脚本读取会话的方式，后续配对沿用相同的版本、题目和预算。[中途运行的复核](command-method-exploration-2026-12-01.json)

完整配对里每个 Agent 各运行一次，结果只覆盖这道 Go 修复题及指定模型和预算。[运行数据与实际 Go 补丁](remote-add-pilot-2026-12-02.json) · [验收断言](remote-add-acceptance.go.txt)

## 开发中暴露的问题

历史题首次试跑沿用短题驱动的模型别名，未向 BoltCode 声明服务器的窗口大小。它在第六次读取与列目录操作之后，向 16,384 token 的服务器发送了 17,811 token 的请求，在修改文件前失败。上表将可用窗口显式告诉两边，首次失败单独保存在探索记录中。
- 只加强提示时，第二个区组的解释题连续调用了 37 次 `update_memory`，参数完全相同，磁盘中也出现了 37 条一样的决定。初稿在第 24 次尝试中止，前 23 次有完整记录。rc.5 复用相同偏好和同一主题下的当前决定，并允许后续修订或改回以前的决定。
- 加入首轮终端工具选择后，三个区组的第二次指定命令读取仍全部失败。模型把 `Get-Content` 交给 `cmd.exe`，随后可能用 `type` 取回正确内容。中间版本另有一次解释题触及模型输出上限，旧实验脚本随错误退出。当时已存 42 条完整记录，第 43 条保留了错误原因。
- rc.5 的 Windows 执行器会为用户明确点名、参数为简单字面值的受支持只读 cmdlet 选择 PowerShell。限制访问时仍需确认实际命令。确认、拒绝、终端结果和直接读取的摘要已经在独立 WebView2 桌面实例中验证。第一组和第二组的探索数据均未计入 rc.5 的最终对照。[开发阶段记录](command-method-exploration-2026-12-01.json)

## 复跑

测试源码为 rc.4 的 `6aaae34e97033b2b57bdd031194af014e7209d5a` 和 rc.5 的 `aabfe201af8d23280f2fa46082bb419347f12319`。共用的计量代理、驱动、模型权重哈希和 llama.cpp 启动参数见[上次实验的固定版本](https://github.com/Stringadmin/BoltCode/tree/b1cbc385216ab376be255eb3736340f4d4b36c18/docs/research/harness-comparison)。需要 Windows、Git、Python 和对应的 Go 工具链。历史修复题还需要 OpenCode 1.19.6 以及本机缓存的 Go 模块。

在包含本报告、两个 BoltCode 源码提交以及上次实验提交的检出目录中运行以下 PowerShell。先按上面固定版本的说明启动本地模型（端口 8077）。在临时目录中生成两个调用真实桌面服务的驱动。

```powershell
$repo = (Get-Location).Path
$research = Join-Path $repo 'docs/research'
$work = Join-Path $env:TEMP ('boltcode-method-' + [guid]::NewGuid().ToString('N'))
New-Item -ItemType Directory $work | Out-Null
git worktree add --detach (Join-Path $work 'published') b1cbc385216ab376be255eb3736340f4d4b36c18
$meter = Join-Path $work 'published/docs/research/harness-comparison'
$versions = @{before='6aaae34e97033b2b57bdd031194af014e7209d5a'; after='aabfe201af8d23280f2fa46082bb419347f12319'}
foreach ($arm in $versions.Keys) {
    $src = Join-Path $work $arm
    git worktree add --detach $src $versions[$arm]
    Push-Location (Join-Path $src 'desktop')
    try { go build -o (Join-Path $work "$arm.exe") (Join-Path $meter 'bolt_driver.go') } finally { Pop-Location }
}
$before = Join-Path $work 'before.exe'
$after = Join-Path $work 'after.exe'
python (Join-Path $research 'command-method-eval.py') --extended --before $before --after $after --harness $meter --port 8077 --out (Join-Path $work 'method.json')

npm install --prefix $work --no-audit --ignore-scripts opencode-windows-x64@1.19.6
$opencode = Join-Path $work 'node_modules/opencode-windows-x64/bin/opencode.exe'
python (Join-Path $research 'remote-add-pilot.py') --repo $repo --harness $meter --bolt $after --opencode $opencode --port 8077 --out (Join-Path $work 'pilot.json')
```

安装 Matplotlib 后，可以用 `python docs/research/plot-command-method.py` 从报告旁的最终数据重新生成图表。
