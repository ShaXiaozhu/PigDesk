"""Verify overlay against the tagged upstream sources, without running upstream code."""
from desktop import INPUTS
from release import EXTRA
import hashlib
import sys
import tempfile
import urllib.request
from pathlib import Path
from apply import TABS, SETTINGS, apply, MOBILE, WINDOWS, SERVER, OUT, MANIFEST, GRADLE, CLIENT, IO, CONN, ACTIVITY

REV = '7d06de00fb29fcc2cfc93a722a1fe506923b1f74'
with tempfile.TemporaryDirectory() as tmp:
    root = Path(tmp)
    for name in [MOBILE, WINDOWS, SERVER, MANIFEST, GRADLE, CLIENT, IO, CONN, ACTIVITY, TABS, *SETTINGS, *EXTRA, *INPUTS]:
        path = root / name
        path.parent.mkdir(parents=True, exist_ok=True)
        if len(sys.argv) > 1:
            data = (Path(sys.argv[1]) / name).read_bytes()
        else:
            url = f'https://raw.githubusercontent.com/rustdesk/rustdesk/{REV}/{name}'
            with urllib.request.urlopen(url, timeout=30) as response:
                data = response.read()
        path.write_bytes(data)
    apply(root)
    assert 'android:allowBackup="false"' in (root / MANIFEST).read_text()
    for name in SETTINGS:
        assert 'checkPigUpdate(context)' in (root/name).read_text()
        assert 'pigVersion' in (root/name).read_text()
    assert 'start_auto_update()' not in (root/SERVER).read_text()
    assert 'version_check_request(' not in (root/'src/common.rs').read_text()
    for name in [MOBILE, WINDOWS, 'flutter/lib/mobile/pages/connection_page.dart']:
        assert 'rustdesk.com/download' not in (root/name).read_text()
    version=(root/'flutter/pubspec.yaml').read_text().split('\nversion: ')[1].splitlines()[0]
    assert f'versionName "{version}"' in (root/GRADLE).read_text()
    assert f"const pigVersion = '{version}'" in (root/'flutter/lib/pig_update.dart').read_text()
    assert f'VERSION_AS_STRING "{version}"' in (root/'flutter/windows/runner/Runner.rc').read_text()
    update=(root/'flutter/lib/pig_update.dart').read_text()
    assert "Uri.https('api.github.com'" in update and 'followRedirects = false' in update
    assert "PigTray(hwnd" in (root/INPUTS[2]).read_text()
    assert "widget.desktopCard" in (root/INPUTS[0]).read_text()
    assert "REQUEST_INSTALL_PACKAGES" in (root/MANIFEST).read_text()
    assert "sha256.bind" in update and "launchUrl" not in update
    assert 'pigdesk-release-v1' in (root/OUT).read_text()
    assert 'pigdesk-release-v1' in (root/ACTIVITY).with_name("PigVault.kt").read_text()
    directory=(root/TABS).read_text()
    assert directory.count('PigDeskDirectory(')==2
    assert 'AddressBook(' not in directory and 'MyGroup(' not in directory
    for name in (MOBILE, WINDOWS):
        assert (root / name).read_text().count('const PigDeskButton()') == 1
    rust = (root / SERVER).read_text().split('async fn direct_server(')[1].split('enum Sink')[0]
    assert 'Ipv4Addr::LOCALHOST' in rust and 'listen_any' not in rust
    client = (root / CLIENT).read_text()
    assert client.index('handler.handle_frame(vf') < client.index('if paint {') < client.index('video_callback(')
    digest = hashlib.sha256((root / OUT).read_bytes()).digest()
    try:
        apply(root)
    except ValueError:
        pass
    else:
        raise AssertionError('duplicate patch accepted')
    assert digest == hashlib.sha256((root / OUT).read_bytes()).digest()
    print('RustDesk overlay OK', REV)
