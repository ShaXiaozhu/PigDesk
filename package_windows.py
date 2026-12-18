"""Build a portable bundle using Cargo's actual cdylib output, not a deps guess."""
import json
from pathlib import Path
import shutil
import subprocess
import sys
import zipfile

REQUIRED = ('rustdesk.exe', 'librustdesk.dll', 'dylib_virtual_display.dll',
            'pigdesk.dll', 'pigupdate.exe', 'flutter_windows.dll', 'data/app.so', 'data/icudtl.dat')


def display_dll(lines, target):
    for line in lines:
        obj = json.loads(line)
        if obj.get('reason') != 'compiler-artifact':
            continue
        if obj['target']['name'] != 'dylib_virtual_display':
            continue
        for filename in obj['filenames']:
            file = Path(filename).resolve()
            if (file.name == 'dylib_virtual_display.dll'
                    and file.is_relative_to(target.resolve()) and file.is_file()):
                return file
    raise FileNotFoundError('Cargo did not emit the virtual display cdylib')


def bundle(dist, output):
    for name in REQUIRED:
        path = dist / name
        if not path.is_file() or not path.stat().st_size:
            raise FileNotFoundError(name)
    output.parent.mkdir(parents=True, exist_ok=True)
    with zipfile.ZipFile(output, 'w', zipfile.ZIP_DEFLATED) as archive:
        for file in sorted(dist.rglob('*')):
            if file.is_file() and file.suffix.lower() != '.pdb':
                archive.write(file, file.relative_to(dist))
    with zipfile.ZipFile(output) as archive:
        if archive.testzip() or not set(REQUIRED).issubset(archive.namelist()):
            raise RuntimeError('Invalid portable bundle')


def build(root):
    root = root.resolve()
    target = root / 'target'
    result = subprocess.run(
        ['cargo', 'build', '--release', '--target-dir', str(target),
         '--message-format=json-render-diagnostics'],
        cwd=root / 'libs/virtual_display/dylib', stdout=subprocess.PIPE,
        encoding='utf-8', check=True)
    dll = display_dll(result.stdout.splitlines(), target)
    print('Virtual display library:', dll, flush=True)
    subprocess.run(['cargo', 'build', '--features', 'hwcodec,vram,flutter',
                    '--lib', '--release', '--target-dir', str(target)], cwd=root, check=True)
    flutter = shutil.which('flutter')
    if not flutter:
        raise FileNotFoundError('flutter')
    subprocess.run([flutter, 'build', 'windows', '--release'], cwd=root / 'flutter', check=True)
    dist = root / 'flutter/build/windows/x64/runner/Release'
    for file in (dll, root.parent / 'stage/pigupdate.exe', root.parent / 'pigdesk.dll', target / 'release/librustdesk.dll'):
        shutil.copy2(file, dist / file.name)
    bundle(dist, root.parent / 'bundle/PigDesk-windows-x64.zip')


if __name__ == '__main__':
    build(Path(sys.argv[1]))
