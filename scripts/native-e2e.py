#!/usr/bin/env python3
"""Exercise the compiled native app against an isolated home and real Git repo.

Build first: ./scripts/go build -tags e2e -o .artifacts/fast-skills-e2e .
            ./scripts/go build -o .artifacts/fast-skills ./cmd/fast-skills
"""
import base64
import json
import os
from pathlib import Path
import socket
import subprocess
import tempfile
import time

PROJECT = Path(__file__).resolve().parent.parent
ARTIFACTS = PROJECT / ".artifacts"
ROOT = Path(tempfile.mkdtemp(prefix="fast-skills-e2e-")).resolve()
HOME_DIR = ROOT / "home"
STATE = ROOT / "state"
SOCKET = f"/tmp/fast-skills-e2e-{os.getpid()}.sock"
ENV = dict(os.environ, FAST_SKILLS_HOME=str(STATE),
           FAST_SKILLS_USER_HOME=str(HOME_DIR), MYGO_AUTOMATION=SOCKET)
APP = None
REQUEST_ID = 0
STEPS = []


def step(message):
    STEPS.append(message)
    print(message, flush=True)


def wait(predicate, description, timeout=15):
    deadline = time.monotonic() + timeout
    while time.monotonic() < deadline:
        if APP is not None and APP.poll() is not None:
            raise AssertionError(f"app exited {APP.returncode}: {description}")
        result = predicate()
        if result:
            return result
        time.sleep(0.1)
    raise AssertionError(f"timed out: {description}")


def call(method, **params):
    global REQUEST_ID
    REQUEST_ID += 1
    with socket.socket(socket.AF_UNIX, socket.SOCK_STREAM) as client:
        client.settimeout(12)
        client.connect(SOCKET)
        client.sendall((json.dumps({"id": REQUEST_ID, "method": method,
                                   "params": params}) + "\n").encode())
        response = json.loads(client.makefile("rb").readline())
        if "error" in response:
            raise AssertionError(f"{method} {params}: {response['error']}")
        return response.get("result", {})


def tree():
    return call("tree").get("nodes", [])


def node(key):
    return next((item for item in tree() if item.get("key") == key), None)


def press(key):
    if key.startswith("nav-"):
        key = key.removeprefix("nav-")
    item = wait(lambda: node(key), key)
    assert "disabled" not in item.get("states", []), (key, item)
    call("act", key=key, action="press")
    call("idle", timeout=5000)


def fill(key, value):
    wait(lambda: node(key), key)
    call("act", key=key, action="setValue", text=value)
    call("idle", timeout=5000)


def choose(key, label):
    item = wait(lambda: node(key), key)
    box = item["bounds"]
    call("input", events=[{"type": "click", "x": box["x"] + box["width"] / 2,
                           "y": box["y"] + box["height"] / 2}])
    call("idle", timeout=5000)
    item = wait(lambda: next((item for item in tree()
                             if item.get("role") in ("option", "listItem")
                             and item.get("label") == label), None), label)
    call("act", id=item["id"], action="press")
    call("idle", timeout=5000)


def settled():
    wait(lambda: node("busy-status") is None, "background operation finishes", 70)
    errors = [n for n in tree() if n.get("key") == "error-status"]
    assert not errors, errors


def config():
    return json.loads((STATE / "config.json").read_text())


def cli(*args):
    command = [str(ARTIFACTS / "fast-skills"), *args, "--json"]
    result = subprocess.run(command, env=ENV, text=True, capture_output=True, timeout=30)
    assert result.returncode == 0, (command, result.stderr)
    return json.loads(result.stdout)


def capture(name):
    result = call("capture")
    (ARTIFACTS / name).write_bytes(base64.b64decode(result["png"]))


def skill(directory, name, version):
    directory = directory / name
    directory.mkdir(parents=True, exist_ok=True)
    (directory / "SKILL.md").write_text(
        f"---\nname: {name}\ndescription: Example {name} skill\n---\n{version}\n")
    return directory


def git(*args):
    env = dict(ENV, GIT_AUTHOR_NAME="Test", GIT_AUTHOR_EMAIL="test@localhost",
               GIT_COMMITTER_NAME="Test", GIT_COMMITTER_EMAIL="test@localhost")
    result = subprocess.run(["git", "-C", str(ROOT / "remote"), *args], env=env,
                            text=True, capture_output=True, timeout=30)
    assert result.returncode == 0, result.stderr
    return result.stdout.strip()


def main():
    global APP
    HOME_DIR.mkdir()
    local = skill(ROOT / "collection", "alpha", "local original")
    skill(ROOT / "collection", "peer", "unmanaged peer")
    skill(HOME_DIR / ".qoder/skills", "alpha", "qoder original")
    remote = ROOT / "remote"
    skill(remote, "git-skill", "git v1")
    git("init", "-b", "main")
    git("add", "-A"); git("commit", "-m", "initial")
    with (ARTIFACTS / "native-e2e.log").open("w") as log:
        APP = subprocess.Popen([str(ARTIFACTS / "fast-skills-e2e")],
                               env=ENV, stdout=log, stderr=log)
        try:
            wait(lambda: Path(SOCKET).exists(), "native automation socket")
            windows = call("windows")["windows"]
            assert len(windows) == 1 and windows[0]["kind"] == "content", windows
            wait(lambda: node("add-skill") and "disabled" not in node("add-skill").get("states", []), "load")
            step("native content window starts with accessible Chinese controls")
            capture("ui-empty.png")

            press("add-skill"); fill("source-location", str(ROOT / "collection"))
            press("inspect-source"); settled()
            assert not (STATE / "config.json").exists(), "inspection persisted ownership"
            choose("source-skill", "alpha")
            capture("ui-add.png")
            press("dialog-submit"); settled()
            assert len(config()["sources"]) == 1
            assert (HOME_DIR / ".agents/skills/alpha/SKILL.md").exists()
            assert not (HOME_DIR / ".agents/skills/peer").exists()
            step("multi-skill inspection registers only alpha in shared storage")

            press("install-alpha"); press("target-claude"); press("target-qoder")
            press("preview-install"); settled()
            assert "disabled" in node("dialog-submit").get("states", [])
            press("adopt-conflicts"); capture("ui-install.png")
            press("dialog-submit"); settled()
            assert len(config()["installs"]) == 2 and len(config()["backups"]) == 1
            assert (HOME_DIR / ".claude/skills/alpha").is_symlink()
            assert (HOME_DIR / ".qoder/skills/alpha").is_symlink()
            (HOME_DIR / ".agents/skills/alpha/SKILL.md").write_text("---\nname: alpha\n---\nshared edit")
            assert "shared edit" in (HOME_DIR / ".claude/skills/alpha/SKILL.md").read_text()
            assert "local original" in (local / "SKILL.md").read_text()
            step("preview requires explicit adoption and links stay live")

            press("detail-alpha"); settled()
            assert "shared edit" in node("skill-content")["value"]
            press("detail-close")
            fill("skill-search", "no-result")
            assert any("没有匹配" in n.get("label", "") for n in tree())
            fill("skill-search", "")
            capture("ui-skills.png")

            press("nav-history"); press("restore-alpha"); press("dialog-submit"); settled()
            assert not (HOME_DIR / ".qoder/skills/alpha").is_symlink()
            assert "qoder original" in (HOME_DIR / ".qoder/skills/alpha/SKILL.md").read_text()
            assert len(config()["backups"]) == 0
            step("native backup restore recovers original Qoder copy")

            press("nav-agents"); press("uninstall-claude-alpha"); press("dialog-submit"); settled()
            assert not (HOME_DIR / ".claude/skills/alpha").exists()
            press("add-agent"); fill("agent-name", "Test Agent")
            fill("agent-path", str(HOME_DIR / ".test/skills")); press("dialog-submit"); settled()
            assert any(a["name"] == "Test Agent" for a in config()["agents"])
            step("native uninstall preserves source; Agent form persists custom path")

            press("nav-skills"); press("discover"); settled()
            assert node("discover-codex-alpha") is not None
            press("discovery-close")
            press("add-skill"); choose("source-kind", "Git 仓库")
            fill("source-location", str(remote)); fill("source-branch", "main")
            press("inspect-source"); settled(); press("source-auto")
            press("dialog-submit"); settled()
            assert len(config()["sources"]) == 2
            press("install-git-skill"); press("target-claude")
            press("preview-install"); settled(); press("dialog-submit"); settled()
            skill(remote, "git-skill", "git v2"); git("add", "-A"); git("commit", "-m", "v2")
            press("nav-sources"); press("check-git-skill"); settled()
            source = next(s for s in config()["sources"] if s["type"] == "git")
            assert source["status"] == "update-available"
            press("pin-git-skill"); settled()
            assert "disabled" in node("update-git-skill").get("states", [])
            press("pin-git-skill"); settled(); press("update-git-skill"); settled()
            linked = HOME_DIR / ".claude/skills/git-skill/SKILL.md"
            assert "git v2" in linked.read_text()
            capture("ui-sources.png")
            step("native Git add/check/pin/update changes all linked contents")

            # A real validation failure is visible and recoverable.
            press("nav-settings"); fill("interval", "0"); press("save-settings")
            wait(lambda: node("error-status"), "invalid setting feedback")
            fill("interval", "1"); press("save-settings"); settled()
            assert config()["settings"]["intervalMinutes"] == 1
            step("invalid settings show an error; correcting them succeeds")

            # Real background lifetime: hide the window, then publish a new
            # revision and wait for the configured one-minute scheduler.
            call("menu", path=["文件", "关闭窗口"])
            assert not call("windows")["windows"][0]["visible"]
            skill(remote, "git-skill", "git v3 background")
            git("add", "-A"); git("commit", "-m", "background")
            wait(lambda: "git v3 background" in linked.read_text(),
                 "automatic update while native window is hidden", timeout=95)
            call("menu", path=["Fast Skills", "显示管理窗口"])
            assert call("windows")["windows"][0]["visible"]
            step("tray background updates skills while main window is closed")
            call("menu", path=["Fast Skills", "退出 Fast Skills"])
            assert APP.wait(timeout=15) == 0
            assert not Path(SOCKET).exists(), "socket survived quit"
            cli("source", "set", source["id"], "--pin")  # requires the write lock
            assert next(s for s in config()["sources"] if s["id"] == source["id"])["pinned"]
            step("Quit stops background work, removes socket and releases CLI lock")
        except BaseException:
            if APP.poll() is None and Path(SOCKET).exists():
                try:
                    capture("ui-failure.png")
                    (ARTIFACTS / "ui-failure-tree.json").write_text(json.dumps(tree(), ensure_ascii=False, indent=2))
                except Exception:
                    pass
            raise
        finally:
            if APP.poll() is None:
                APP.terminate()
                try:
                    APP.wait(timeout=10)
                except subprocess.TimeoutExpired:
                    APP.kill(); APP.wait()
            print(f"isolated fixtures: {ROOT}", flush=True)
    (ARTIFACTS / "native-e2e-results.json").write_text(
        json.dumps({"platform": os.uname().sysname, "fixture": str(ROOT),
                    "steps": STEPS, "status": "passed"}, ensure_ascii=False, indent=2))


if __name__ == "__main__":
    main()
