#!/usr/bin/env bash
set -euo pipefail
sudo apt-get update -qq
sudo apt-get install -y gcc-multilib g++-multilib libc6-dev clang llvm-dev libclang-dev nasm ninja-build libgtk-3-dev libasound2-dev libpulse-dev libxdo-dev libxcb-randr0-dev libxcb-shape0-dev libxcb-xfixes0-dev openjdk-17-jdk-headless unzip zip xz-utils pkg-config cmake
export JAVA_HOME=/usr/lib/jvm/java-17-openjdk-amd64
export ANDROID_HOME="${ANDROID_HOME:-${ANDROID_SDK_ROOT:?}}"
export ANDROID_SDK_ROOT="$ANDROID_HOME"
export ANDROID_NDK_HOME="$ANDROID_HOME/ndk/27.2.12479018"
export ANDROID_NDK_ROOT="$ANDROID_NDK_HOME" ANDROID_NDK="$ANDROID_NDK_HOME"
export PATH="$JAVA_HOME/bin:$HOME/.cargo/bin:$HOME/go-sdk/go/bin:$ANDROID_HOME/cmdline-tools/latest/bin:$PATH"
mkdir -p "$HOME/go-sdk"
sdkmanager --sdk_root="$ANDROID_HOME" "platforms;android-34" "platforms;android-35" "build-tools;34.0.0" "ndk;27.2.12479018" "cmake;3.22.1" </dev/null
test -x "$ANDROID_NDK_HOME/toolchains/llvm/prebuilt/linux-x86_64/bin/clang"
curl -fsSL --retry 3 https://go.dev/dl/go1.25.5.linux-amd64.tar.gz | tar -xz -C "$HOME/go-sdk"
if ! command -v rustup >/dev/null; then curl -fsSL https://sh.rustup.rs | sh -s -- -y --profile minimal; fi
rustup toolchain install stable --profile minimal
rustup default stable
rustup component add rustfmt
rustfmt --version
python3 .circleci/build.py
