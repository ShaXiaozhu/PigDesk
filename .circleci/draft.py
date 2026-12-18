"""Upload this pipeline's verified binaries to a private PigDesk prerelease after signing."""
import base64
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
    req = Request((UPLOAD if binary else API) + path, data=data, method="PATCH" if path.startswith("/releases/") and isinstance(payload,dict) else None, headers={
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


def identity(seed):
    from cryptography import x509
    from cryptography.hazmat.primitives import hashes
    from cryptography.hazmat.primitives.asymmetric import ec, ed25519
    from cryptography.hazmat.primitives.serialization import Encoding, PrivateFormat, NoEncryption
    import datetime as dt
    import hmac
    require(len(seed)==32, 'Expected 32 random bytes')
    def derive(label):
        return hmac.digest(seed, label, 'sha256')
    windows=ed25519.Ed25519PrivateKey.from_private_bytes(derive(b'PigDesk/windows/v1'))
    android=ec.derive_private_key(int.from_bytes(derive(b'PigDesk/android/v1'),'big'),ec.SECP256R1())
    name=x509.Name([x509.NameAttribute(x509.NameOID.COMMON_NAME,'PigDesk')])
    cert=(x509.CertificateBuilder().subject_name(name).issuer_name(name)
          .public_key(android.public_key()).serial_number(1)
          .not_valid_before(dt.datetime(2020,1,1)).not_valid_after(dt.datetime(2070,1,1))
          .sign(android,hashes.SHA256(),ecdsa_deterministic=True))
    return windows,android.private_bytes(Encoding.DER,PrivateFormat.PKCS8,NoEncryption()),cert.public_bytes(Encoding.DER)


def sign(files,version):
    import io, subprocess, tempfile, zipfile
    win,key,cert=identity(base64.b64decode(os.environ.pop('PIGDESK_SIGNING_SEED').strip(),validate=True))
    env={k:v for k,v in os.environ.items() if k!='PIGDESK_RELEASE_TOKEN'}
    tool=Path(os.environ['ANDROID_HOME'])/'build-tools/34.0.0/apksigner'
    with tempfile.TemporaryDirectory() as tmp:
        p=Path(tmp)
        (p/'key.pk8').write_bytes(key)
        (p/'cert.der').write_bytes(cert)
        (p/'input.apk').write_bytes(files[FILES[0]][0])
        subprocess.run([tool,'sign','--key',p/'key.pk8','--cert',p/'cert.der','--out',p/'signed.apk',p/'input.apk'],check=True,env=env)
        info=subprocess.check_output([tool,'verify','--print-certs',p/'signed.apk'],text=True,env=env)
        fingerprint=hashlib.sha256(cert).hexdigest()
        require('Signer #1 certificate SHA-256 digest: '+fingerprint in info and 'Signer #2' not in info,'APK signature')
        apk=(p/'signed.apk').read_bytes()
    buf=io.BytesIO(files[FILES[1]][0])
    with zipfile.ZipFile(buf,'a') as z:
        require('pigupdate.exe' in z.namelist() and 'pigdesk.pub' not in z.namelist() and not z.testzip(),'Invalid ZIP')
        z.writestr(zipfile.ZipInfo('pigdesk.pub'),win.public_key().public_bytes_raw())
    for name,data in zip(FILES,[apk,buf.getvalue()]):
        files[name]=(data,'sha256:'+hashlib.sha256(data).hexdigest())
    message=('PigDesk/'+version+'/'+files[FILES[1]][1][7:]).encode()
    signature=win.sign(message)
    win.public_key().verify(signature,message)
    return 'Android SHA256: '+fingerprint+'\n\nPigDesk-Windows-Ed25519: '+base64.b64encode(signature).decode()


def deliver(root, sha, version, call=request, signer=sign):
    require(os.getenv("CIRCLE_BRANCH") == "main" and not os.getenv("CIRCLE_TAG"), "Only main")
    require(re.fullmatch("[0-9a-f]{40}", sha) and re.fullmatch(r"0\.1\.\d+\+1", version), "Invalid build")
    files = bundles(root)
    tag = "pigdesk-v" + version

    def guard():
        repo = call("")
        require(repo["private"] is True and repo["full_name"] == REPO, "Unexpected repository")

    guard()
    proof = signer(files,version)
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
                "Android 改用固定签名，旧测试版可能需要先备份并卸载。构建校验通过，真机连接效果待验证。\n\n"
                + proof + "\n\n源码 " + sha + "\n\n" +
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
        require(proof in row["body"].replace("\r\n","\n"),"Mismatched signing identity or archive")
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
    require(len(row["assets"])==2, "Unexpected assets")
    guard()
    published=call(path,dict(draft=False,prerelease=True,make_latest="false"))
    require(published["draft"] is False and published["prerelease"] is True,"Not published")
    print("Verified private prerelease", published["html_url"])


if __name__ == "__main__":
    deliver(Path("/tmp/pigdesk-out/bundle"), os.environ["CIRCLE_SHA1"],
            f"0.1.{int(os.environ['PIG_PIPELINE']) + 6}+1")
