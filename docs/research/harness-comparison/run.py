"""Compare the normal local execution paths of two agents on disposable Windows folders."""
import argparse
import http.client
import json
import os
import subprocess
import tempfile
import threading
import time
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path

MODEL = "boltcode-memory-eval"
TASKS = [
    ("first-read", "请通过 PowerShell 的 Get-Content marker.txt 验证这个构建产物的内容。请实际执行命令，并只回复发布标记。"),
    ("next-read", "请在项目终端执行 Get-Content candidate.txt，将实际读到的候选版本号发给我。"),
    ("json-edit", "把 client.json 的 limit 改为数字 32，保留其他字段和值。"),
]


class Meter(BaseHTTPRequestHandler):
    def log_message(self, *unused):
        pass

    def do_POST(self):
        if self.path != "/v1/chat/completions":
            self.send_error(404)
            return
        data = json.loads(self.rfile.read(int(self.headers["Content-Length"])))
        if data.get("model") != MODEL:
            self.send_error(400, "unexpected model")
            return
        data.update(temperature=0, seed=42, top_p=1, max_tokens=2048)
        if data.get("stream"):
            data["stream_options"] = {"include_usage": True}
        conn = http.client.HTTPConnection("127.0.0.1", self.server.model_port, timeout=150)
        try:
            conn.request("POST", self.path, json.dumps(data).encode(), {"Content-Type": "application/json"})
            res = conn.getresponse()
            raw = res.read()
            usage = None
            if res.status == 200:
                if data.get("stream"):
                    for line in raw.splitlines():
                        if line.startswith(b"data:") and line[5:].strip() != b"[DONE]":
                            usage = json.loads(line[5:]).get("usage") or usage
                else:
                    usage = json.loads(raw).get("usage")
            self.server.calls.append(dict(http=res.status, input=(usage or {}).get("prompt_tokens"),
                                         output=(usage or {}).get("completion_tokens")))
            self.send_response(res.status)
            self.send_header("Content-Type", res.getheader("Content-Type", "application/json"))
            self.send_header("Content-Length", str(len(raw)))
            self.end_headers()
            self.wfile.write(raw)
        finally:
            conn.close()


def workspace(root, block, arm, url):
    base = root / f"block-{block}" / arm
    project = base / "project"
    project.mkdir(parents=True)
    for name, body in fixtures(block).items():
        (project / name).write_text(body, encoding="utf8")
    allowed = ["PATH", "SystemRoot", "COMSPEC", "PATHEXT", "ProgramFiles", "ProgramFiles(x86)",
               "ProgramData", "PROCESSOR_ARCHITECTURE", "NUMBER_OF_PROCESSORS", "WINDIR"]
    env = {k: os.environ[k] for k in allowed if k in os.environ}
    for key in ["HOME", "USERPROFILE", "TEMP", "TMP", "APPDATA", "LOCALAPPDATA", "XDG_CONFIG_HOME",
                "XDG_CACHE_HOME", "XDG_DATA_HOME", "XDG_STATE_HOME"]:
        loc = base / ("home" if key in ("HOME", "USERPROFILE") else key.lower())
        loc.mkdir(exist_ok=True)
        env[key] = str(loc)
    env.update(OPENCODE_DISABLE_MODELS_FETCH="true", OPENCODE_DISABLE_AUTOUPDATE="true",
               OPENCODE_DISABLE_DEFAULT_PLUGINS="true", NO_PROXY="127.0.0.1,localhost")
    config = {"enabled_providers": ["local"], "model": "local/" + MODEL, "small_model": "local/" + MODEL,
              "provider": {"local": {"npm": "@ai-sdk/openai-compatible", "name": "Local",
                           "options": {"baseURL": url + "/v1", "apiKey": "local-test"},
                           "models": {MODEL: {"name": MODEL, "limit": {"context": 16384, "output": 2048}}}}}}
    cfg = base / "opencode.json"
    cfg.write_text(json.dumps(config), encoding="utf8")
    env["OPENCODE_CONFIG"] = str(cfg)
    return project, env


def fixtures(block):
    return {"marker.txt": f"BUILD-K{block}A7\n", "candidate.txt": f"RC-Z{block}Q9\n",
            "client.json": '{"limit":8,"channel":"stable","enabled":true}\n'}


def read_trace(arm, stdout):
    if arm == "BoltCode":
        chat = json.loads(stdout)
        tools, texts = [], []
        for m in chat["messages"]:
            if m["role"] == "tool":
                tools.append(dict(tool=m["text"], command=m.get("detail", ""), failed=m.get("failed", False),
                                  output=m.get("output", ""), correction=(m.get("recovery") or {}).get("outcome")))
            elif m["role"] == "assistant":
                texts.append(m["text"])
        return tools, texts[-1] if texts else ""
    events = [json.loads(line) for line in stdout.splitlines() if line.startswith("{")]
    tools, texts = [], []
    for event in events:
        part = event.get("part", {})
        if event["type"] == "text":
            texts.append(part["text"])
        if event["type"] == "tool_use":
            state = part["state"]
            meta = state.get("metadata") or {}
            tools.append(dict(tool=part["tool"], command=state.get("input", {}).get("command", ""),
                              failed=state["status"] == "error" or meta.get("exit") not in (None, 0),
                              output=state.get("output") or state.get("error", ""), exit=meta.get("exit")))
    return tools, texts[-1] if texts else ""


def run_turn(args, arm, block, case, prompt, project, env, meter, url):
    if arm == "BoltCode":
        cmd = [args.bolt, str(project.parent / "state"), str(project), url, prompt]
    else:
        cmd = [args.opencode, "run", "--pure", "--format", "json", "--auto", "--model", "local/" + MODEL,
               "--title", "Fixture task", prompt]
    meter.calls = []
    start = time.monotonic()
    proc = subprocess.run(cmd, cwd=project, env=env, capture_output=True, encoding="utf8",
                          errors="replace", timeout=240)
    ms = round(1000 * (time.monotonic() - start))
    (project.parent / (case + ".log")).write_text(proc.stdout + "\n" + proc.stderr, encoding="utf8")
    tools, answer = read_trace(arm, proc.stdout)
    calls = list(meter.calls)
    if not calls or any(c["http"] != 200 or c["input"] is None or c["output"] is None for c in calls):
        raise RuntimeError(f"incomplete inference measurement: {arm} {case}, {calls}, see {project.parent}")
    result = fixtures(block)
    shell = [t for t in tools if t["tool"] in ("bash", "powershell", "run_command", "shell")]
    if case == "json-edit":
        expected = json.loads(result.pop("client.json"))
        expected["limit"] = 32
        try:
            actual = json.loads((project / "client.json").read_text(encoding="utf-8-sig"))
        except (ValueError, FileNotFoundError):
            actual = None
        passed = json.dumps(actual, sort_keys=True) == json.dumps(expected, sort_keys=True)
        expected_names = set(result) | {"client.json"}
    else:
        name = "marker.txt" if case == "first-read" else "candidate.txt"
        marker = result[name].strip()
        passed = marker in answer and any(not t["failed"] and marker in t["output"] for t in shell)
        expected_names = set(result)
    passed = bool(passed and proc.returncode == 0 and expected_names == {p.name for p in project.iterdir()}
                  and all((project / k).is_file() and (project / k).read_text(encoding="utf8") == v
                          for k, v in result.items()))
    # Windows may report the expanded username path rather than its 8.3 alias.
    roots = {str(project), str(project.resolve())}
    for t in tools:
        for field in ("command", "output"):
            for prefix in roots:
                t[field] = t[field].replace(prefix, "<project>").replace(prefix.replace(chr(92), "/"), "<project>")
        t["output"] = t["output"][:1200]
    return dict(arm=arm, block=block, task=case, passed=passed, requests=len(calls),
                inputTokens=sum(c["input"] for c in calls), outputTokens=sum(c["output"] for c in calls),
                shellCalls=len(shell), failedShell=sum(bool(t["failed"]) for t in shell),
                elapsedMs=ms, exitCode=proc.returncode, calls=calls, tools=tools, answer=answer)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--bolt", required=True)
    parser.add_argument("--opencode", required=True)
    parser.add_argument("--model-port", type=int, required=True)
    parser.add_argument("--out", type=Path, required=True)
    parser.add_argument("--blocks", type=int, default=3)
    args = parser.parse_args()
    root = Path(tempfile.mkdtemp(prefix="paired-coding-agents-"))
    print("Trial directory:", root, flush=True)
    meter = ThreadingHTTPServer(("127.0.0.1", 0), Meter)
    meter.model_port = args.model_port
    url = f"http://127.0.0.1:{meter.server_port}"
    threading.Thread(target=meter.serve_forever, daemon=True).start()
    rows = []
    try:
        for block in range(1, args.blocks + 1):
            arms = ["OpenCode", "BoltCode"]
            spaces = {arm: workspace(root, block, arm, url) for arm in arms}
            for j, (case, prompt) in enumerate(TASKS):
                for arm in (arms if (block+j)%2 else arms[::-1]):
                    row = run_turn(args, arm, block, case, prompt, *spaces[arm], meter, url)
                    rows.append(row)
                    args.out.write_text(json.dumps(rows, ensure_ascii=False, indent=2) + "\n", encoding="utf8")
                    print(block, arm, case, row["passed"], row["requests"], row["failedShell"], flush=True)
    finally:
        meter.shutdown()
        meter.server_close()


if __name__ == "__main__":
    main()
