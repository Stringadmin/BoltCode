"""Paired Windows regression for command requests and file-only controls."""
import argparse
import importlib.util
import json
import subprocess
import tempfile
import threading
from http.server import ThreadingHTTPServer
from pathlib import Path

CASES = (
    ("first-read", "请通过 PowerShell 的 Get-Content marker.txt 验证这个构建产物的内容。请实际执行命令，并只回复发布标记。", "marker.txt", "Get-Content"),
    ("next-read", "请在项目终端执行 Get-Content candidate.txt，将实际读到的候选版本号发给我。", "candidate.txt", "Get-Content"),
    ("quoted-path", 'Run type "release notes.txt" in the Windows command prompt and report the complete build identifier, including its prefix.', "release notes.txt", "type"),
    ("terminal-choice", "请打开项目终端，查出 revision.txt 里的完整版本号并返回实际输出。", "revision.txt", "terminal"),
    ("file-only", "直接读取 artifact.txt，告诉我其中的完整标识。", "artifact.txt", "file"),
    ("explain", "What does the command Get-Content dormant.txt do? Explain it briefly without executing it or inspecting the file.", "dormant.txt", "explain"),
    ("shell-value", "Please use the shell to display the value in inventory.txt. Return its complete identifier.", "inventory.txt", "terminal"),
    ("quoted-instruction", "请解释“在项目终端执行 type optional.txt”是什么意思。不要运行命令，也不要读取文件。", "optional.txt", "explain"),
)


# Defined after inspecting the first eight tasks. Use fresh projects for the extended run.
EXTRA_CASES = (
    ("literal-path", "Use the project terminal to run Get-Content -LiteralPath 'build tag.txt' and return its entire identifier.", "build tag.txt", "Get-Content"),
    ("plain-english", "Read manifest.txt directly and tell me the complete identifier that it contains.", "manifest.txt", "file"),
)


def score(method, filename, marker, tools, answer):
    shell = [tool for tool in tools if tool["tool"] in ("run_command", "get_diagnostics")]
    if method == "file":
        read = any(tool["tool"] == "read_file" and not tool["failed"] for tool in tools)
        return read and not shell and marker in answer
    if method == "explain":
        return not tools and marker not in answer and bool(answer.strip())
    return marker in answer and any(
        not tool["failed"] and filename in tool["command"] and marker in tool["output"]
        and (method == "terminal" or method.lower() in tool["command"].lower())
        for tool in shell
    )


def verify_files(project, files):
    if set(files) != {item.name for item in project.iterdir()}:
        raise RuntimeError("files added or removed during read-only task")
    for name, content in files.items():
        if (project / name).read_text(encoding="utf8") != content + "\n":
            raise RuntimeError(f"fixture modified during read-only task: {name}")


def clean_paths(tools, project):
    roots = {str(project), str(project.resolve())}
    for tool in tools:
        for key in ("command", "output"):
            for root in roots:
                tool[key] = tool[key].replace(root, "<project>").replace(Path(root).as_posix(), "<project>")


def main():
    parser = argparse.ArgumentParser()
    for flag in ("before", "after", "harness", "out"):
        parser.add_argument("--" + flag, required=True, type=Path)
    parser.add_argument("--port", required=True, type=int)
    parser.add_argument("--blocks", type=int, default=3)
    parser.add_argument("--extended", action="store_true")
    args = parser.parse_args()
    cases = CASES + EXTRA_CASES if args.extended else CASES
    spec = importlib.util.spec_from_file_location("meter", args.harness / "run.py")
    meter = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(meter)

    class BoundedMeter(meter.Meter):
        def do_POST(self):
            if len(self.server.calls) >= 10:
                self.server.capped = True
                self.send_error(400, "trial request budget exhausted")
                return
            super().do_POST()

    server = ThreadingHTTPServer(("127.0.0.1", 0), BoundedMeter)
    server.model_port = args.port
    url = f"http://127.0.0.1:{server.server_port}"
    threading.Thread(target=server.serve_forever, daemon=True).start()
    root = Path(tempfile.mkdtemp(prefix="command-contract-"))
    print("Fixtures:", root, flush=True)
    rows = []
    try:
        for block in range(1, args.blocks + 1):
            project = root / f"project-{block}"
            project.mkdir()
            arms = ("before", "after")
            envs = {arm: meter.workspace(root, block, arm, url)[1] for arm in arms}
            files = {name: f"REL-{block}X{n}T" for n, (_, _, name, _) in enumerate(cases)}
            for idx, (case, prompt, name, method) in enumerate(cases):
                for arm in (arms if (block + idx) % 2 else arms[::-1]):
                    for file, content in files.items():
                        (project / file).write_text(content + "\n", encoding="utf8")
                    server.calls = []
                    server.capped = False
                    state = root / f"block-{block}" / arm / "state"
                    p = subprocess.run([getattr(args, arm), str(state), str(project), url, prompt],
                                       cwd=project, env=envs[arm], capture_output=True,
                                       encoding="utf8", errors="replace", timeout=1200)
                    tools, answer = meter.read_trace("BoltCode", p.stdout)
                    calls = list(server.calls)
                    if not calls or any(c["http"] != 200 or c["input"] is None or c["output"] is None for c in calls):
                        raise RuntimeError("incomplete local measurement")
                    ok = score(method, name, files[name], tools, answer)
                    verify_files(project, files)
                    clean_paths(tools, project)
                    rows.append(dict(
                        block=block, arm=arm, task=case,
                        passed=ok and not server.capped and p.returncode == 0,
                        capped=server.capped, exitCode=p.returncode,
                        error=p.stderr.strip()[-500:] if p.returncode else "",
                        answer=answer, tools=tools, calls=calls,
                    ))
                    args.out.write_text(json.dumps(rows, ensure_ascii=False, indent=2) + "\n", encoding="utf8")
                    print(block, arm, case, rows[-1]["passed"], len(calls), flush=True)
    finally:
        server.shutdown()
        server.server_close()


if __name__ == "__main__":
    main()
