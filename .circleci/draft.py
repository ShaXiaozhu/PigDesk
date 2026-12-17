"""Upload this pipeline's verified binaries to a private PigDesk draft only."""
import hashlib
import json
import os
from pathlib import Path
import re
import time
from urllib.error import HTTPError
from urllib.parse import quote
from urllib.request import Request, HTTPRedirectHandler, build_opener

REPO = "ShaXiaozhu/PigDesk"
API = "https://api.github.com/repos/" + REPO
UPLOAD = "https://uploads.github.com/repos/" + REPO
FILES = ("PigDesk-Directory.apk", "PigDesk-windows-x64.zip")


class NoRedirect(HTTPRedirectHandler):
    def redirect_request(self, *args):
        return None


def require(condition, message):
    if not condition:
        raise RuntimeError(message)


def request(path, payload=None):
    binary = isinstance(payload, bytes)
    data = payload if binary or payload is None else json.dumps(payload).encode()
    token = os.environ.get("PIGDESK_RELEASE_TOKEN")
    require(token, "Missing restricted PigDesk release credential")
    req = Request((UPLOAD if binary else API) + path, data=data, headers={
        "Authorization": "Bearer " + token,
        "Accept": "application/vnd.github+json",
        "Content-Type": "application/octet-stream" if binary else "application/json",
        "User-Agent": "PigDesk-CircleCI",
    })
    with build_opener(NoRedirect()).open(req, timeout=150) as response:
        return json.load(response)


def bundles(root):
    require(root.is_dir() and not root.is_symlink(), "Invalid workspace")
    result = {}
    for name in FILES:
        file = root / name
        side = root / (name + ".sha256")
        for p in (file, side):
            require(p.is_file() and not p.is_symlink(), "Missing or unsafe " + p.name)
        require(0 < file.stat().st_size <= 250_000_000 and side.stat().st_size < 512, "Invalid size")
        data = file.read_bytes()
        digest = hashlib.sha256(data).hexdigest()
        require(side.read_text().split() == [digest, name], "Checksum mismatch " + name)
        result[name] = (data, "sha256:" + digest)
    return result


def verify(asset, name, data, digest):
    require(asset.get("name") == name and asset.get("state") == "uploaded"
            and asset.get("size") == len(data) and asset.get("digest") == digest,
            "Unverified or conflicting asset, refusing replacement: " + name)


def deliver(root, sha, version, call=request):
    require(os.getenv("CIRCLE_BRANCH") == "main" and not os.getenv("CIRCLE_TAG"), "Only main")
    require(re.fullmatch("[0-9a-f]{40}", sha) and re.fullmatch(r"0\.1\.\d+\+1", version), "Invalid build")
    files = bundles(root)
    tag = "pigdesk-v" + version

    def guard():
        repo = call("")
        require(repo["private"] is True and repo["full_name"] == REPO, "Unexpected repository")

    guard()
    matches = []
    for page in range(1, 101):
        rows = call(f"/releases?per_page=100&page={page}")
        matches.extend(row for row in rows if row["tag_name"] == tag)
        if len(rows) < 100:
            break
    else:
        raise RuntimeError("Cannot rule out duplicate draft")
    require(len(matches) <= 1, "Ambiguous version")
    if not matches:
        body = ("从 Assets 下载两个附件。Windows 请完整解压后运行 rustdesk.exe。"
                "Android 使用临时测试签名。构建校验通过，真机连接效果待验证。\n\n"
                "源码 " + sha + "\n\n" +
                "\n".join(f"- {name} · {len(data)} 字节 · `{digest}`"
                          for name, (data, digest) in files.items()))
        matches.append(call("/releases", dict(tag_name=tag, target_commitish=sha,
            name="PigDesk " + version + " · Android / Windows 测试版",
            draft=True, prerelease=True, body=body)))
    path = "/releases/" + str(int(matches[0]["id"]))

    def fresh():
        guard()
        row = call(path)
        require(row["draft"] is True and row["target_commitish"] == sha and row["tag_name"] == tag,
                "Refusing non-draft or different source")
        require(row["upload_url"].split("{")[0] == UPLOAD + path + "/assets", "Wrong upload URL")
        return row

    for name, (data, digest) in files.items():
        for attempt in range(3):
            row = fresh()
            asset = next((v for v in row["assets"] if v["name"] == name), None)
            if asset is None:
                try:
                    asset = call(path + "/assets?name=" + quote(name), data)
                except (HTTPError, OSError) as exc:
                    if attempt == 2 or getattr(exc, "code", 500) not in (429, 500, 502, 503, 504):
                        raise
                    time.sleep(4 * (attempt + 1))
                    continue
            verify(asset, name, data, digest)
            print(name, len(data), digest, flush=True)
            break
    row = fresh()
    for name, args in files.items():
        verify(next((a for a in row["assets"] if a["name"] == name), {}), name, *args)
    print("Verified private draft", row["html_url"])


if __name__ == "__main__":
    deliver(Path("/tmp/pigdesk-out/bundle"), os.environ["CIRCLE_SHA1"],
            f"0.1.{int(os.environ['PIG_PIPELINE']) + 6}+1")
