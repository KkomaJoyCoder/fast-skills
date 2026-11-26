#!/usr/bin/env python3
"""Install a checksum-verified Go SDK inside this repository only."""
import hashlib
import json
import pathlib
import platform
import subprocess
import tarfile

root = pathlib.Path(__file__).resolve().parent.parent
tools = root / '.tools'
tools.mkdir(exist_ok=True)
system = {'Darwin': 'darwin', 'Linux': 'linux'}[platform.system()]
arch = {'arm64': 'arm64', 'aarch64': 'arm64', 'x86_64': 'amd64'}[platform.machine()]
if (tools / 'go/bin/go').exists():
    installed = subprocess.check_output([str(tools / 'go/bin/go'), 'version'], text=True)
    if 'go1.27.4 ' in installed:
        print(installed.strip())
        raise SystemExit(0)
metadata = subprocess.check_output(['curl', '-fsSL', '--connect-timeout', '15', '--max-time', '60', 'https://go.dev/dl/?mode=json&include=all'])
release = next(item for item in json.loads(metadata) if item['version'] == 'go1.27.4')
asset = next(item for item in release['files'] if item['os'] == system and item['arch'] == arch and item['kind'] == 'archive')
archive = tools / asset['filename']
print(f'Downloading {asset["filename"]} into {tools}', flush=True)
subprocess.run(['curl', '-fL', '--retry', '2', '--connect-timeout', '15', '--max-time', '240', 'https://go.dev/dl/' + asset['filename'], '-o', str(archive)], check=True)
with archive.open('rb') as downloaded:
    digest = hashlib.file_digest(downloaded, 'sha256').hexdigest()
if digest != asset['sha256']:
    raise SystemExit('Go SDK checksum mismatch; extraction refused.')
with tarfile.open(archive) as content:
    content.extractall(tools, filter='data')
archive.unlink()
subprocess.run([str(tools / 'go/bin/go'), 'version'], check=True)
