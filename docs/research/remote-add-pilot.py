"""One historical coding task, with a private-at-run-time acceptance test."""
import argparse
import difflib
import hashlib
import importlib.util
import io
import json
import os
from pathlib import Path
import subprocess
import tempfile
import threading
import zipfile
from http.server import ThreadingHTTPServer

PARENT = "ddc16f711a46a82feb0b3cf8aaa625be6dd8b49a"
FIX = "2da3a2eb2ba6546a092ae0c7a2dcae98130bd332"
PROMPT = (
    "Fix remote registration in this repository. BoltCode currently accepts malformed remote URLs "
    "and can overwrite a working remote with one. Both CLI and setup callers should reject invalid "
    "input before saving any settings. Support HTTP(S) URLs with host and repository path and "
    "user@host:path SSH syntax. Reject bare words, local paths, ssh:// URLs, incomplete addresses "
    "and addresses containing embedded whitespace. Keep valid registrations working. Add a "
    "regression test and run the relevant Go tests. Leave the fix in the working directory."
)
HERE = Path(__file__).resolve().parent


def source(repo, revision, project):
    data = subprocess.check_output(["git", "-C", repo, "archive", "--format=zip", revision])
    with zipfile.ZipFile(io.BytesIO(data)) as archive:
        archive.extractall(project)


def grade(project, env):
    checker = project / "internal/command/historical_acceptance_test.go"
    if checker.exists():
        raise ValueError("acceptance file collision")
    checker.write_bytes((HERE / "remote-add-acceptance.go.txt").read_bytes())
    try:
        run = subprocess.run(["go", "test", "./internal/command", "-count=1"], cwd=project, env=env,
                             capture_output=True, encoding="utf8", errors="replace", timeout=180)
        return run.returncode == 0, (run.stdout + run.stderr)[-2200:]
    finally:
        checker.unlink()


def snapshot(project):
    return {p.relative_to(project).as_posix(): hashlib.sha256(p.read_bytes()).hexdigest()
            for p in project.rglob("*") if p.is_file() and ".git" not in p.relative_to(project).parts}


def go_patch(repo, project, changed, before, after):
    lines = []
    for name in changed:
        if not name.endswith(".go"):
            continue
        original = (subprocess.check_output(["git", "-C", repo, "show", f"{PARENT}:{name}"])
                    if name in before else b"")
        edited = (project / name).read_bytes() if name in after else b""
        lines.extend(difflib.unified_diff(
            original.decode("utf-8-sig").splitlines(), edited.decode("utf-8-sig").splitlines(),
            fromfile="a/" + name if name in before else "/dev/null",
            tofile="b/" + name if name in after else "/dev/null", lineterm=""))
    return "\n".join(lines) + "\n" if lines else ""


def trace(meter, arm, stdout):
    if arm == "BoltCode":
        # The driver writes its final conversation as a single JSON line.
        # The desktop service can print progress when compacting context.
        for line in reversed(stdout.splitlines()):
            if not line.startswith("{"):
                continue
            try:
                document = json.loads(line)
            except json.JSONDecodeError:
                continue
            if isinstance(document, dict) and isinstance(document.get("messages"), list):
                return meter.read_trace(arm, line)
        raise ValueError("BoltCode did not emit a conversation")
    return meter.read_trace(arm, stdout)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    for name in ("repo", "harness", "out"):
        parser.add_argument("--" + name, required=True, type=Path)
    parser.add_argument("--port", type=int)
    parser.add_argument("--opencode", type=Path)
    parser.add_argument("--bolt", type=Path)
    parser.add_argument("--controls-only", action="store_true")
    args = parser.parse_args()
    if not args.controls_only and (args.port is None or args.opencode is None or args.bolt is None):
        parser.error("--port, --opencode and --bolt are required for a paired run")
    root = Path(tempfile.mkdtemp(prefix="remote-registration-pilot-"))
    print(f"Fixtures: {root}", flush=True)
    spec = importlib.util.spec_from_file_location("meter", args.harness / "run.py")
    meter = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(meter)
    class PilotMeter(meter.Meter):
        def do_POST(self):
            if len(self.server.calls) >= 24:
                self.server.capped = True
                self.send_error(400, "pilot request budget exhausted")
                return
            super().do_POST()

    server = ThreadingHTTPServer(("127.0.0.1", 0), PilotMeter)
    server.model_port = args.port
    threading.Thread(target=server.serve_forever, daemon=True).start()
    endpoint = f"http://127.0.0.1:{server.server_port}"
    goenv = json.loads(subprocess.check_output(["go", "env", "-json", "GOCACHE", "GOMODCACHE"]))
    goenv.update(GOPROXY="off", GOSUMDB="off", GOTOOLCHAIN="local")
    rows = []
    try:
        for label in ("unmodified", "historical-fix", "BoltCode", "OpenCode"):
            project = root / label / "work"
            source(args.repo, FIX if label == "historical-fix" else PARENT, project)
            _, env = meter.workspace(root, 1, label, endpoint)
            env.update(goenv)
            # The shared server has a 16k window; declare it to both agents.
            env["BOLTCODE_CONTEXT_WINDOW"] = "16384"
            if label in ("unmodified", "historical-fix"):
                ok, output = grade(project, env)
                rows.append(dict(arm=label, accepted=ok, log=output))
                args.out.write_text(json.dumps(rows, ensure_ascii=False, indent=2), encoding="utf8")
                if ok != (label == "historical-fix"):
                    raise RuntimeError("historical control mismatch: " + output)
                if args.controls_only and label == "historical-fix":
                    break
                continue
            before = snapshot(project)
            if label == "BoltCode":
                command = [args.bolt, root / "state", project, endpoint, PROMPT]
            else:
                command = [args.opencode, "run", "--pure", "--format", "json", "--auto", "--model",
                           "local/" + meter.MODEL, "--title", "Fixture task", PROMPT]
            server.calls, server.capped = [], False
            proc = subprocess.run(command, env=env, cwd=project, capture_output=True,
                                  encoding="utf8", errors="replace", timeout=1800)
            # Preserve the local evidence even when an agent exits with a partial trace.
            trace_dir = project.parent
            (trace_dir / "stdout.log").write_text(proc.stdout, encoding="utf8")
            (trace_dir / "stderr.log").write_text(proc.stderr, encoding="utf8")
            (trace_dir / "calls.json").write_text(json.dumps(server.calls, indent=2), encoding="utf8")
            tools, answer = trace(meter, label, proc.stdout)
            after = snapshot(project)
            changed = sorted(k for k in before.keys() | after.keys() if before.get(k) != after.get(k))
            accepted, output = grade(project, env)
            calls = list(server.calls)
            if not calls or any(c["http"] == 200 and (c["input"] is None or c["output"] is None) for c in calls):
                raise RuntimeError("incomplete local model telemetry")
            row = dict(arm=label, accepted=accepted, changed=changed,
                       goPatch=go_patch(args.repo, project, changed, before, after),
                       testChanged=any(k.endswith("_test.go") and k in after for k in changed),
                       exitCode=proc.returncode, capped=server.capped, log=output,
                       driverError=proc.stderr[-700:] if proc.returncode else "",
                       calls=calls, tools=[t["tool"] for t in tools], answer=answer)
            rows.append(row)
            args.out.write_text(json.dumps(rows, ensure_ascii=False, indent=2)+"\n", encoding="utf8")
            print(label, accepted, changed, len(calls), flush=True)
    finally:
        server.shutdown()
        server.server_close()


if __name__ == "__main__":
    main()
