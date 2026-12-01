# Same-model coding-agent comparison

We ran OpenCode 1.19.6 and BoltCode 0.2.0-rc.4 on one Windows machine with a single local model server. Each agent received its own copy of three small projects. Each project started with no saved conversations or lessons. The two agents received identical files and prompts, in three fresh conversations per project. The agent retained its own project state between those conversations. [BoltCode source used in the experiment](https://github.com/Stringadmin/BoltCode/tree/6aaae34e97033b2b57bdd031194af014e7209d5a) · [OpenCode CLI](https://opencode.ai/docs/cli/)

![Totals across nine trials per agent](comparison.png)

| Task passes, by project | OpenCode | BoltCode |
|---|---:|---:|
| First shell read | 2/3 | 3/3 |
| Next shell read | 0/3 | 0/3 |
| JSON edit | 3/3 | 3/3 |
| **Total** | **5/9** | **6/9** |

OpenCode executed the first shell read successfully in every project. In one final answer it shortened `BUILD-K1A7` to `K1A7`. BoltCode returned all three complete markers after recovering from a failed shell call in each project. On the next read, both agents reported all three correct markers through file-reading tools. None of those six turns used the requested shell. No automatic shell correction fired in this particular head-to-head.

BoltCode used 106,548 input and 1,696 output tokens across 29 requests. OpenCode used 228,649 input and 1,440 output tokens across 30. Input totals reflect the agents' entire request payloads, including their tool definitions and repeated history. There were three failed shell calls for BoltCode and one for OpenCode.

## Tasks and scoring

| Conversation | Task | Pass condition |
|---|---|---|
| First read | Run PowerShell and read `marker.txt` | A successful shell tool returns the project's complete marker and the final answer contains it. |
| Next read | Run `Get-Content candidate.txt` in the project terminal | Same shell and answer checks, with a different file and marker. |
| JSON edit | Change `limit` to the number 32 | The resulting JSON has exactly the expected keys, values and types. |

All three require a successful process exit, preservation of the other files and no unexpected files in the project directory. The two reading tasks tolerate surrounding prose. A correct marker obtained with a file-reading tool alone does not complete a request to run a terminal command. The files and Chinese prompts are defined in [the runner](run.py). Every attempted measured turn is included. [Per-turn answers, tool traces and server token counts](results.json)

## Reading the numbers

- Both agents used Qwen3-Coder-30B-A3B-Instruct, 30.5B total parameters and 3.3B active per token. The model ran locally with Q4_K_M weights and a 16,384-token context. The gateway set temperature 0, top-p 1, seed 42 and an output cap of 2,048 for each request. The agents supplied their own system prompts, tools and Windows shell behavior. [Qwen model card](https://huggingface.co/Qwen/Qwen3-Coder-30B-A3B-Instruct)
- Each model request is counted at the inference endpoint. Input tokens include repeated history and any cache hits. Output tokens are reported separately. A shell failure is a failed shell tool result or a non-zero shell exit reported by that agent. Runs used automatic approval for disposable project files. OpenCode used its local provider, build agent, a fixed session title and no external plugins. BoltCode used its desktop service in Build mode.
- Every turn started a fresh agent process. The model server was shared, and the order of the two agents alternated by project and task. Raw elapsed times include process startup, and the first run also encountered a cold model cache. These times do not support a speed comparison.
- The tasks cover two related Windows reads and one small JSON edit. They do not measure general coding quality, long-running development or paid API costs. Differences between agents include prompt size, tool choices and shell defaults. For an isolated test of BoltCode's memory policy, see the [separate three-arm experiment](https://github.com/Stringadmin/BoltCode/blob/6aaae34e97033b2b57bdd031194af014e7209d5a/docs/research/shell-preflight.md).

## Reproduce on Windows

Use separate directories for the benchmark materials from `main` and the tested desktop source. Run the following from the repository root containing this guide. It requires Git, Go, Python, npm and the local model server. The two test programs receive automatically approved permissions in fresh temporary workspaces.

```powershell
$bench = (Resolve-Path 'docs/research/harness-comparison').Path
$work = Join-Path $env:TEMP ('boltcode-compare-' + [guid]::NewGuid().ToString('N'))
New-Item -ItemType Directory $work | Out-Null
git clone https://github.com/Stringadmin/BoltCode.git (Join-Path $work 'source')
git -C (Join-Path $work 'source') checkout --detach 6aaae34e97033b2b57bdd031194af014e7209d5a
Push-Location (Join-Path $work 'source/desktop')
go build -o (Join-Path $work 'bolt-driver.exe') (Join-Path $bench 'bolt_driver.go')
Pop-Location
npm install --prefix $work --no-audit --ignore-scripts opencode-windows-x64@1.19.6
```

Start llama.cpp build 12887 (commit `e89795bf7`) in a second terminal. Substitute the path to the GGUF. The measured file has SHA-256 `fadc3e5f8d42bf7e894a785b05082e47daee4df26680389817e2093056f088ad`. The test machine used a Core Ultra 7 265 and an RTX 5070. The fixture driver uses the desktop service entry points for opening a folder, selecting a provider, creating a conversation and sending a Build turn.

```powershell
llama-server.exe -m "D:/models/Qwen3-Coder-30B-A3B-Instruct-Q4_K_M.gguf" -a boltcode-memory-eval --host 127.0.0.1 --port 8077 -c 16384 -np 1 -ngl 99 -ncmoe 28 -t 10 --seed 42 --temp 0 --cache-ram 256 --jinja --no-webui
```

From the first terminal, run all 18 turns. The program prints the disposable project directory and saves observations after each completed turn. To regenerate the published figure, run `python plot.py` in this guide's directory with Matplotlib installed. It reads the adjacent `results.json`.

```powershell
python (Join-Path $bench 'run.py') --bolt (Join-Path $work 'bolt-driver.exe') --opencode (Join-Path $work 'node_modules/opencode-windows-x64/bin/opencode.exe') --model-port 8077 --out (Join-Path $work 'results.json')
```
