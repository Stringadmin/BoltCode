<div align="center">
  <img src="docs/media/boltcode-icon.png" alt="BoltCode" width="84" height="84">
  <h1>BoltCode</h1>
  <p><strong>An open-source desktop coding agent that uses your choice of model and remembers what worked in your project.</strong></p>
  <p><a href="README.md">简体中文</a> · English</p>
  <p>
    <a href="https://github.com/Stringadmin/BoltCode/releases">Download for Windows</a> ·
    <a href="#download-and-get-started">Get started</a> ·
    <a href="#workspace-memory">Workspace memory</a>
  </p>
</div>

Open a local folder and ask BoltCode to read code, make changes, or run tests. In the desktop app, you can review each task's plan, tool calls, file diffs, and check results.

![BoltCode desktop app with project chats on the left, a completed task in the center, and a line-numbered diff on the right.](docs/media/boltcode-desktop.png)

<sub>Development build shown with a sample project.</sub>

## Download and get started

The Windows x64 prerelease is available as an installer and a portable ZIP. For the portable version, extract the archive and open `BoltCode.exe`. The app requires Microsoft Edge WebView2 Runtime. Git workspaces also require Git. [Windows downloads and release notes](https://github.com/Stringadmin/BoltCode/releases)

1. Open a local folder, including an empty one. If the folder is a Git repository with a commit, BoltCode creates a separate worktree for the chat.
2. Open model and channel settings and add an API endpoint and key. A channel can hold multiple models, each with its own reasoning effort and context window settings where supported.
3. Start a chat. Use Ask mode to understand the code or Build mode to make changes. Open the change review panel to inspect the diff.

## Desktop workflow

| Feature | How it works |
| --- | --- |
| Chats and queued follow-ups | Write the next message while the agent is working. Edit a queued message, move it back to the composer, or send it next. Resume interrupted tasks from the original chat. |
| Diff review and undo | Review changes file by file. In Git worktrees, inspect the current turn's changes, preview an undo, and confirm a merge. In ordinary folders, preview and undo changes recorded by file tools. |
| Repeatable fix verification | Run the same project check on the Git snapshots before and after a change. Inspect logs, exit codes, and the outcome, or rerun the check with its original configuration. |
| Built-in browser | With approval, the agent can click, fill inputs, reload pages, and check expected behavior on a local development site. The steps, results, and screenshots stay in the chat, where you can rerun the check. |
| Files and models | Reference workspace files or attach images, documents, and spreadsheets. Support for sending images, PDFs, and videos depends on the selected model and API channel. |

<sub>The development build adds a Simplified Chinese and English interface, guided first-time setup, and an option to send queued messages in order after a resumed task completes. See the release notes for the features in each published build.</sub>

## Workspace memory

BoltCode records how the project builds and runs tests. It also saves tool fixes that worked. For example, a PowerShell query fails when sent to `cmd.exe` and succeeds when retried with PowerShell. The next time a matching single read-only query runs in the same project, model channel, and tool environment, BoltCode can supply the interpreter before execution. Restricted access shows the full command in the approval prompt.

Open **Workspace memory** beside the composer to see which call failed, how it was fixed, and what happened when the lesson was reused. You can remove an individual lesson. If a browser check failed before a fix and passed afterward, a later chat in the same project can retrieve the steps for another run. [Tool memory trace](https://github.com/Stringadmin/BoltCode/blob/v0.2.0-rc.7/docs/research/memory-lifecycle.md)

<details>
<summary>View the same-model comparison</summary>

BoltCode 0.2.0-rc.4 and OpenCode 1.19.6 used the same local Qwen3-Coder model on three small Windows projects, with nine trials per agent. BoltCode passed 6/9 trials, and OpenCode passed 5/9. BoltCode used fewer input tokens, while OpenCode had fewer failed shell calls. These results apply to the tasks in this experiment.

![In the same-model comparison, OpenCode and BoltCode passed 5 and 6 trials, used 228,649 and 106,548 input tokens, and had 1 and 3 failed shell calls, respectively.](docs/research/harness-comparison/comparison.png)

[Trial results, scoring, and reproduction scripts](docs/research/harness-comparison/README.md) · [Separate test of memory-assisted tool correction](https://github.com/Stringadmin/BoltCode/blob/v0.2.0-rc.7/docs/research/shell-preflight.md)

</details>

## Source and feedback

The desktop app uses Wails, Vue, and Go. To build from source, start at the tag for the Windows release you want. [Desktop source](https://github.com/Stringadmin/BoltCode/tree/v0.2.0-rc.7/desktop) · [Desktop build guide (Chinese)](https://github.com/Stringadmin/BoltCode/blob/v0.2.0-rc.7/desktop/README.md#构建) · [CLI manual](docs/manual.md)

Bug reports and contributions are welcome. [GitHub Issues](https://github.com/Stringadmin/BoltCode/issues) · [Contributing](CONTRIBUTING.md) · [MIT license](LICENSE)
