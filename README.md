<div align="center">

# ⚡ BoltCode

**A coding agent that remembers how a fix was verified in your project.**

[Desktop candidate](https://github.com/Stringadmin/BoltCode/blob/6aaae34e97033b2b57bdd031194af014e7209d5a/desktop/README.md) · [Memory](#how-project-memory-works) · [Benchmark](#same-model-two-agents) · [CLI quick start](#quick-start) · [中文简介](#中文简介)

</div>

## How project memory works

Open a folder and ask BoltCode to make a change. In the Windows desktop candidate, a verified tool repair can carry over to a new chat, even after you close and reopen the app. Open **Workspace memory** beside the composer to see the failed call, the successful retry and what happened on later uses.

For example, a model sent `Get-Content marker.txt` to `cmd.exe`. The call failed. The model retried with `powershell -Command "Get-Content marker.txt"` and read the expected marker. BoltCode saved that verified repair in the project. When a later chat proposed a similar bare PowerShell query in the same environment, BoltCode supplied the interpreter before execution. In restricted access mode, the approval shows the complete command and lets you expand the model's original proposal. [Three-chat desktop trace](https://github.com/Stringadmin/BoltCode/blob/6aaae34e97033b2b57bdd031194af014e7209d5a/docs/research/memory-lifecycle.md)

- **Recall has a scope.** Tool repairs are matched to the project, model, provider endpoint and tool environment. Parameter-format lessons supply hints. A verified Windows shell repair can also correct a supported single read-only query before execution.
- **Each use leaves evidence.** The panel counts turns with a selected hint separately from command corrections that succeeded, failed, were denied or were interrupted. You can inspect and delete a project lesson.
- **The effect can be tested.** In a separate controlled test, the same model received the same verified shell lesson. With hinting alone, its first command succeeded in **0/3** PowerShell reads. With pre-execution correction, it succeeded in **3/3**. Total model requests for those reads fell from **9 to 6**. Nine ordinary cmd control reads ran as submitted. [Controls, raw data and reproduction steps](https://github.com/Stringadmin/BoltCode/blob/6aaae34e97033b2b57bdd031194af014e7209d5a/docs/research/shell-preflight.md)

## Same model, two agents

OpenCode 1.19.6 and BoltCode 0.2.0-rc.4 used the same local Qwen3-Coder model and the same three Windows tasks. Each started with empty project memory. The chart totals nine trials per agent. [Model specification](https://huggingface.co/Qwen/Qwen3-Coder-30B-A3B-Instruct)

![OpenCode and BoltCode on identical tasks. Tasks passed 5/9 and 6/9, input tokens 228,649 and 106,548, and failed shell calls 1 and 3, respectively.](docs/research/harness-comparison/comparison.png)

BoltCode used fewer input tokens in this sample. OpenCode had fewer failed shell calls. On the second read, both agents returned the correct marker in all three projects but used a file tool despite an explicit request to run a terminal command. Neither earned credit for those turns. The head-to-head measures the complete agents. The controlled test above isolates the contribution of memory. [Scoring, tool traces and benchmark scripts](docs/research/harness-comparison/README.md)

## 中文简介

BoltCode 的桌面端会把一次真实的工具失败和随后验证成功的修复关联起来，作为当前项目的经验。重启后开新对话，仍能在匹配的模型和工具环境中复用。输入框旁的「工作区记忆」可查看学习来源、最近修正的命令和使用结果。提示被选入、命令实际成功、用户拒绝执行分别记录。[桌面使用指南](https://github.com/Stringadmin/BoltCode/blob/6aaae34e97033b2b57bdd031194af014e7209d5a/desktop/README.md)

The desktop results above use the pinned research candidate. The default branch also provides the CLI and Git worktree collaboration described below. [Tested source tree](https://github.com/Stringadmin/BoltCode/tree/6aaae34e97033b2b57bdd031194af014e7209d5a)

## CLI and team workflows

Use the CLI for a solo session or give each team task its own Git worktree and review the resulting changes before merging.

- **Built-in AI agent** — calls the LLM API directly (Anthropic / OpenAI-compatible), executes
  tools (read/write/edit/search/run), streams output. No external AI CLI required.
- **Git-native collaboration** — each task gets an isolated worktree + branch, so multiple AI
  agents work in parallel without stepping on each other. Team state syncs over plain git push/pull.
- **Human-in-the-loop, enforced** — AI never merges or pushes. The merge path exists only on the
  human command side; the agent's tool table has no merge/push tool. This is a code-level
  guarantee, not a prompt-level request.
- **Friendly to Chinese developers** — first-class support for domestic model gateways
  (Volcano Engine / 火山方舟, etc.), Chinese UI, and Gitee. Configure any OpenAI/Anthropic-compatible
  endpoint as a named profile and switch with `/profile`.

| Mode | Who | Core commands |
|------|-----|---------------|
| **Solo** (default) | 1 person + 1 AI, zero setup | `init` / `run` / `config` / `push` |
| **Team** | N people × N AI agents | `team init` → `task` / `review` / `sync` |

## Install

### One-line install (macOS / Linux)

```bash
curl -fsSL https://stringtest.top/install.sh | sh
```

### Windows

Download the latest `BoltCode_*_windows_amd64.zip` from the
[Releases page](https://github.com/Stringadmin/BoltCode/releases), unzip, and add `boltcode.exe`
to your `PATH`.

### Build from source

Requires [Go 1.26+](https://go.dev/dl/) and `git` on your `PATH`.

```bash
git clone https://github.com/Stringadmin/BoltCode.git
cd BoltCode
go build -o boltcode .
# optionally: go install .
```

The result is a single binary with no runtime dependencies.

## Quick Start

```bash
cd your-project          # must be a git repo
boltcode init            # set up BoltCode in this repo
boltcode                 # enter the interactive session
```

Inside the session, configure your API key once:

```
boltcode> config
```

Then launch the AI agent:

```
boltcode> run refactor the auth module to use argon2
```

The agent scans the project, plans, writes code in small steps, and verifies after each change.
Watch tool use inline, then review the diff with `/diff` before you commit.

### Upgrade to team collaboration

```
boltcode> team init
boltcode> task new "add JWT refresh endpoint"
boltcode> run t_a1b2c3        # agent works in the task's isolated worktree
boltcode> submit t_a1b2c3 "added refresh endpoint"
boltcode> review              # human reviews the proposal
boltcode> approve p_x1y2z3    # or `merge` to approve + merge in one step
```

AI agents work in parallel across separate worktrees; their output merges only when a human
approves. Team metadata (tasks, proposals, reviews) syncs over `git push`/`pull` — no server
beyond git.

## Slash Commands (inside an agent session)

```
/help        show all commands
/tokens      show token usage
/model       show / switch model
/profile     list / switch provider profiles
/diff        show uncommitted changes
/compact     summarize old messages to free context
/triage      review codebase, get prioritized action items
/sessions    list saved conversations
```

Conversations auto-save on exit — resume later with `boltcode --resume <id>`. History is
bounded to 500 sessions / 180 days by default; override with `BOLTCODE_SESSION_MAX` and
`BOLTCODE_SESSION_RETENTION_DAYS` (set either to `0` to disable that cleanup boundary).

## Documentation

Full guide (Chinese): [docs/manual.md](docs/manual.md)

## Contributing

PRs welcome. Before submitting:

```bash
go build ./...
go test ./...
```

Match the surrounding code style (gofmt, package-level doc comments). See
[CONTRIBUTING.md](CONTRIBUTING.md) for details.

## License

[MIT](LICENSE)
