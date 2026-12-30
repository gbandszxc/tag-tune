#!/usr/bin/env python3
import hashlib
import json
import shutil
import subprocess
import sys
import tempfile
from pathlib import Path


def gh(*args):
    return subprocess.check_output(["gh", *args], text=True)


def sha256(path):
    digest = hashlib.sha256()
    with path.open("rb") as file:
        for block in iter(lambda: file.read(1024 * 1024), b""):
            digest.update(block)
    return "sha256:" + digest.hexdigest()


def list_assets():
    data = gh("api", "--paginate", f"{api}/releases/{release_id}/assets?per_page=100")
    decoder = json.JSONDecoder()
    result = []
    while data.strip():
        page, offset = decoder.raw_decode(data.lstrip())
        result.extend(page)
        data = data.lstrip()[offset:]
    return result


def get_asset(name):
    return next((asset for asset in list_assets() if asset["name"] == name), None)


def uploaded(asset):
    return asset and asset["state"] == "uploaded" and asset["size"] > 0


def matches(asset, path, digest):
    if not uploaded(asset) or asset["size"] != path.stat().st_size:
        return False
    if asset.get("digest"):
        return asset["digest"] == digest
    with tempfile.TemporaryDirectory() as directory:
        gh("release", "download", tag, "--pattern", asset["name"], "--dir", directory)
        return sha256(Path(directory) / asset["name"]) == digest


def delete(asset):
    gh("api", "--method", "DELETE", f"{api}/releases/assets/{asset['id']}")


def rename(asset, name):
    gh("api", "--method", "PATCH", f"{api}/releases/assets/{asset['id']}", "-f", f"name={name}")


def clear_starter(asset):
    if asset and asset["state"] == "starter" and asset["size"] == 0:
        delete(asset)
        return None
    return asset


def backup_prefix(name):
    return name + ".tagtune-backup-"


def stage_prefix(name):
    return name + ".tagtune-stage-"


def restore_missing(names):
    for name in names:
        current = get_asset(name)
        if current and (current["state"] != "starter" or current["size"] != 0):
            continue
        backups = [
            asset for asset in list_assets()
            if asset["name"].startswith(backup_prefix(name)) and uploaded(asset)
        ]
        if backups:
            clear_starter(current)
            backup = max(backups, key=lambda asset: (asset.get("updated_at", ""), asset["id"]))
            rename(backup, name)
            print(f"恢复旧附件：{name}", flush=True)


def synchronize(paths):
    names = [path.name for path in paths]
    version = tag.removeprefix("v")
    restore_missing(dict.fromkeys(names + [f"tagtune-{version}.dmg", f"tagtune-{version}-arm64.dmg"]))
    pending = []
    for path in paths:
        digest = sha256(path)
        if matches(get_asset(path.name), path, digest):
            print(f"内容一致，无需替换：{path.name}", flush=True)
            continue
        staged_name = stage_prefix(path.name) + digest.split(":")[1]
        staged = clear_starter(get_asset(staged_name))
        if staged and not matches(staged, path, digest):
            raise RuntimeError(f"暂存附件校验失败：{staged_name}")
        if not staged:
            with tempfile.TemporaryDirectory() as directory:
                temporary = Path(directory) / staged_name
                shutil.copyfile(path, temporary)
                gh("release", "upload", tag, str(temporary))
            staged = get_asset(staged_name)
        if not matches(staged, path, digest):
            raise RuntimeError(f"暂存附件校验失败：{staged_name}")
        pending.append((path, digest, staged_name))

    try:
        for path, digest, staged_name in pending:
            current = clear_starter(get_asset(path.name))
            if current:
                if not uploaded(current):
                    raise RuntimeError(f"原附件状态异常：{path.name}")
                rename(current, backup_prefix(path.name) + str(current["id"]))
            staged = get_asset(staged_name)
            if not matches(staged, path, digest):
                raise RuntimeError(f"暂存附件校验失败：{staged_name}")
            rename(staged, path.name)
            print(f"替换附件：{path.name}", flush=True)
        verify(paths)
    except Exception:
        restore_missing(names)
        raise


def verify(paths):
    for path in paths:
        if not matches(get_asset(path.name), path, sha256(path)):
            raise RuntimeError(f"正式附件校验失败：{path.name}")


def cleanup(paths):
    verify(paths)
    prefixes = tuple(prefix for path in paths for prefix in (backup_prefix(path.name), stage_prefix(path.name)))
    for asset in list_assets():
        if asset["name"].startswith(prefixes):
            delete(asset)


if __name__ == "__main__":
    command, api, release_id, tag, *filenames = sys.argv[1:]
    paths = [Path(filename) for filename in filenames]
    if not paths or any(not path.is_file() or not path.stat().st_size for path in paths):
        raise SystemExit("没有有效发布附件")
    if command == "sync":
        synchronize(paths)
    elif command == "cleanup":
        cleanup(paths)
    else:
        raise SystemExit(f"未知命令：{command}")
