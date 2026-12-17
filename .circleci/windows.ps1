$ErrorActionPreference = 'Stop'
function Install-BuildPackage([string]$package) {
    choco install $package -y --no-progress
    if ($LASTEXITCODE -notin 0,3010) { throw "Install failed: $package" }
    $env:Path = [Environment]::GetEnvironmentVariable('Path','Machine') + ';' + [Environment]::GetEnvironmentVariable('Path','User') + ';' + $env:Path
}
git config --global core.longpaths true
$vswhere = "${env:ProgramFiles(x86)}\Microsoft Visual Studio\Installer\vswhere.exe"
$vs = & $vswhere -latest -products '*' -requires Microsoft.VisualStudio.Component.VC.Tools.x86.x64 -property installationPath
if (!$vs) { Install-BuildPackage 'visualstudio2022-workload-vctools' }
if (!(Get-Command python -ErrorAction SilentlyContinue)) { Install-BuildPackage 'python312' }
if (!(Get-Command gcc -ErrorAction SilentlyContinue)) { Install-BuildPackage 'mingw' }
if (!(Get-Command go -ErrorAction SilentlyContinue)) { Install-BuildPackage 'golang' }
if (!(Get-Command rustup -ErrorAction SilentlyContinue)) { Install-BuildPackage 'rustup.install' }
if (!(Test-Path 'C:\Program Files\LLVM\bin\libclang.dll')) { Install-BuildPackage 'llvm' }
$env:LIBCLANG_PATH = 'C:\Program Files\LLVM\bin'
$env:Path = "$HOME\.cargo\bin;$env:LIBCLANG_PATH;$env:Path"
$env:GOTOOLCHAIN = 'go1.25.5+auto'
rustup default stable-x86_64-pc-windows-msvc
if ($LASTEXITCODE) { throw 'Rust toolchain unavailable' }
python .circleci/build.py
exit $LASTEXITCODE
