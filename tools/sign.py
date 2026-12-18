"""Sign both verified build outputs. Never log signing material."""
import base64,hashlib,os,json
from pathlib import Path
FILES = ("PigDesk.apk", "PigDesk-windows-x64.zip")
def require(ok,message):
    if not ok: raise ValueError(message)

def bilingual_notes(raw):
    sections = {"简体中文": [], "English": []}
    current = None
    for line in raw.splitlines():
        if line.startswith("## "):
            current = sections.get(line[3:].strip())
        elif current is not None:
            current.append(line)
    rendered = []
    for language, lines in sections.items():
        body = "\n".join(lines).strip()
        require(body, "Missing release translation: " + language)
        rendered.append(f"## {language}\n\n{body}")
    return "\n\n".join(rendered)

def release_notes():
    raw=Path("RELEASE_NOTES.md").read_text(encoding="utf8")
    headers=[line.strip() for line in raw.splitlines() if line.startswith("## ")]
    require(headers==["## 简体中文","## English"],"Expected Simplified Chinese followed by English")
    text=bilingual_notes(raw)
    require(len(text)<16000,"Invalid release notes length")
    zh,en=text.split("\n\n## English\n\n")
    def items(body):
        return [line[2:].strip() for line in body.splitlines() if line.startswith("- ")]
    left,right=items(zh),items(en)
    require(left and len(left)==len(right),"Provide matching bilingual bullets")
    require(all(any("\u4e00"<=c<="\u9fff" for c in item) for item in left),"Missing Chinese text")
    require(all(any(c.isascii() and c.isalpha() for c in item) for item in right),"Missing English text")
    return text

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
    env={k:v for k,v in os.environ.items() if k!='GH_TOKEN'}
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
        require('pigdesk.manifest' not in z.namelist() and len(set(z.namelist()))==len(z.namelist()),'Ambiguous ZIP')
        hashes={name:hashlib.sha256(z.read(name)).hexdigest() for name in z.namelist()}
        manifest=json.dumps({'version':version,'files':hashes},sort_keys=True,separators=(',',':')).encode()
        manifest_sha=hashlib.sha256(manifest).hexdigest()
        z.writestr(zipfile.ZipInfo('pigdesk.manifest'),manifest)
    for name,data in zip(FILES,[apk,buf.getvalue()]):
        files[name]=(data,'sha256:'+hashlib.sha256(data).hexdigest())
    message=('PigDesk/'+version+'/'+files[FILES[1]][1][7:]).encode()
    signature=win.sign(message)
    win.public_key().verify(signature,message)
    return 'PigDesk-Manifest-SHA256: '+manifest_sha+'\n\nAndroid SHA256: '+fingerprint+'\n\nPigDesk-Windows-Ed25519: '+base64.b64encode(signature).decode()


if __name__=="__main__":
    files={}
    for name,expected in zip(FILES,["APK_SHA","ZIP_SHA"]):
        data=Path(name+".part").read_bytes()
        require(0<len(data)<250000000 and hashlib.sha256(data).hexdigest()==os.environ[expected],"Input digest")
        files[name]=(data,None)
    version=os.environ["VERSION"]
    proof=sign(files,version)
    out=Path("signed")
    out.mkdir()
    changes=release_notes()
    notes=[changes,"<details>\n<summary>SHA-256 · Signatures</summary>",proof]
    for name,(data,digest) in files.items():
        (out/name).write_bytes(data)
        notes.append(name+" · "+digest)
        signature=proof.split("PigDesk-Windows-Ed25519: ")[1].strip() if name.endswith(".zip") else "-"
        # Plain text, independently parseable even when the API is rate limited.
        notes.append(f"`PigDesk-Asset-v1 {version} {name} {len(data)} {digest[7:]} {signature}`")
    notes.append("</details>")
    Path("release.md").write_text("\n\n".join(notes),encoding="utf8")
