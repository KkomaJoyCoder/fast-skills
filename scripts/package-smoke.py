#!/usr/bin/env python3
"""Verify a locally packaged macOS app starts a real native desktop window."""
import ctypes
import json
import os
from pathlib import Path
import plistlib
import subprocess
import sys
import tempfile
import time

if sys.platform != "darwin":
    raise SystemExit("This smoke test requires the macOS WindowServer.")

project = Path(__file__).resolve().parent.parent
bundle = project / "build/darwin-universal/Fast Skills.app"
binary = bundle / "Contents/MacOS/Fast Skills"
socket_path = f"/tmp/fast-skills-release-{os.getpid()}.sock"
fixture = Path(tempfile.mkdtemp(prefix="fast-skills-release-"))
env = dict(os.environ, FAST_SKILLS_HOME=str(fixture / "state"),
           FAST_SKILLS_USER_HOME=str(fixture / "home"), MYGO_AUTOMATION=socket_path)
subprocess.run(["codesign", "--verify", "--deep", "--strict", str(bundle)], check=True)
subprocess.run(["hdiutil", "verify", str(bundle.parent / "fast-skills-0.2.0.dmg")], check=True,
               stdout=subprocess.DEVNULL)

cf = ctypes.CDLL("/System/Library/Frameworks/CoreFoundation.framework/CoreFoundation")
cg = ctypes.CDLL("/System/Library/Frameworks/CoreGraphics.framework/CoreGraphics")
cg.CGWindowListCopyWindowInfo.argtypes = [ctypes.c_uint32, ctypes.c_uint32]
cg.CGWindowListCopyWindowInfo.restype = ctypes.c_void_p
cf.CFPropertyListCreateData.argtypes = [ctypes.c_void_p, ctypes.c_void_p, ctypes.c_long,
                                      ctypes.c_ulong, ctypes.c_void_p]
cf.CFPropertyListCreateData.restype = ctypes.c_void_p
cf.CFDataGetLength.argtypes = [ctypes.c_void_p]
cf.CFDataGetLength.restype = ctypes.c_long
cf.CFDataGetBytePtr.argtypes = [ctypes.c_void_p]
cf.CFDataGetBytePtr.restype = ctypes.c_void_p
cf.CFRelease.argtypes = [ctypes.c_void_p]


def windows():
    info = cg.CGWindowListCopyWindowInfo(1 | 16, 0)
    if not info:
        return []
    data = cf.CFPropertyListCreateData(None, info, 100, 0, None)
    try:
        assert data, "WindowServer data is unavailable"
        return plistlib.loads(ctypes.string_at(cf.CFDataGetBytePtr(data), cf.CFDataGetLength(data)))
    finally:
        if data:
            cf.CFRelease(data)
        cf.CFRelease(info)


with (project / ".artifacts/release-smoke.log").open("w") as log:
    app = subprocess.Popen([str(binary)], env=env, stdout=log, stderr=log)
    try:
        visible = []
        deadline = time.monotonic() + 15
        while time.monotonic() < deadline:
            assert app.poll() is None, f"release app exited: {app.returncode}"
            visible = [w for w in windows() if w.get("kCGWindowOwnerPID") == app.pid
                       and w.get("kCGWindowLayer") == 0
                       and w.get("kCGWindowBounds", {}).get("Width", 0) >= 980]
            if visible:
                break
            time.sleep(0.1)
        assert visible, "release app did not create a visible native window"
        assert not Path(socket_path).exists(), "release build exposed a test automation socket"
        assert not (fixture / "state/config.json").exists(), "startup changed user configuration"
        result = {"status": "passed", "bundle": str(bundle), "nativeWindow": visible[0],
                  "automationSocket": False, "configurationWritten": False,
                  "signatureVerified": True, "diskImageVerified": True}
        (project / ".artifacts/release-smoke.json").write_text(json.dumps(result, indent=2))
        print(json.dumps(result, indent=2), flush=True)
    finally:
        if app.poll() is None:
            app.terminate()
            try:
                app.wait(timeout=10)
            except subprocess.TimeoutExpired:
                app.kill(); app.wait()
