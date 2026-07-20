#!/usr/bin/env python3
"""建立含 go-ios CLI 與 iosgogo API 的 macOS .app。"""

from __future__ import annotations

import argparse
import os
import platform
import plistlib
import shutil
import subprocess
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
BUILD_DIR = ROOT / ".build"
DIST_DIR = ROOT / "dist"
APP_NAME = "iosgogo"
EXECUTABLE_NAME = "iosgogo"
ICON_DIR = ROOT / "assets"
ICON_FALLBACK = ROOT.parent / "ios-fake-gps" / "assets"
DEFAULT_SIGN_IDENTITY = "Developer ID Application: HSIANG Chou (S359P57HZ5)"
DEFAULT_NOTARY_PROFILE = "iosgogo-notary"


def run(*args: str | Path, cwd: Path | None = None, env: dict[str, str] | None = None) -> None:
    command = [str(arg) for arg in args]
    print("+", " ".join(command), flush=True)
    subprocess.run(command, cwd=cwd, check=True, env=env)


def ensure_go() -> None:
    if shutil.which("go") is None:
        raise SystemExit("找不到 go，請先安裝 Go 1.22+：brew install go")


def write_info_plist(destination: Path) -> None:
    info = {
        "CFBundleDevelopmentRegion": "zh_TW",
        "CFBundleDisplayName": APP_NAME,
        "CFBundleExecutable": EXECUTABLE_NAME,
        "CFBundleIconFile": "AppIcon",
        "CFBundleIdentifier": "tw.hchou.iosgogo",
        "CFBundleInfoDictionaryVersion": "6.0",
        "CFBundleName": APP_NAME,
        "CFBundlePackageType": "APPL",
        "CFBundleShortVersionString": "1.0.0",
        "CFBundleVersion": "1",
        "LSMinimumSystemVersion": "13.0",
        "NSHighResolutionCapable": True,
        "NSHumanReadableCopyright": "iosgogo",
        "NSRequiresAquaSystemAppearance": False,
    }
    with destination.open("wb") as file:
        plistlib.dump(info, file)


def prepare_icons() -> None:
    mask_script = ROOT / "scripts/mask_app_icon.py"
    if not mask_script.exists():
        return

    venv_python = BUILD_DIR / "icon-venv/bin/python3"
    if not venv_python.exists():
        print("建立 icon 處理環境…")
        run(sys.executable, "-m", "venv", BUILD_DIR / "icon-venv")
        run(venv_python, "-m", "pip", "install", "-q", "Pillow")

    run(venv_python, mask_script)


def copy_icon(resources_dir: Path) -> None:
    prepare_icons()

    icns_source = ICON_DIR / "AppIcon.icns"
    if not icns_source.exists():
        icns_source = ICON_FALLBACK / "AppIcon.icns"
    if not icns_source.exists():
        raise SystemExit(f"找不到 AppIcon.icns：{icns_source}")

    png_source = ICON_DIR / "AppIcon.png"
    if not png_source.exists():
        png_source = ICON_FALLBACK / "AppIcon.png"

    shutil.copy2(icns_source, resources_dir / "AppIcon.icns")
    if png_source.exists():
        shutil.copy2(png_source, resources_dir / "AppIcon.png")


def build_binaries(bin_dir: Path, architecture: str) -> None:
    bin_dir.mkdir(parents=True, exist_ok=True)
    env = os.environ.copy()
    env["CGO_ENABLED"] = "0"
    env["GOOS"] = "darwin"
    env["GOARCH"] = architecture

    print("編譯 iosgogo API…")
    run(
        "go",
        "build",
        "-trimpath",
        "-ldflags",
        "-s -w",
        "-o",
        bin_dir / "iosgogo",
        ".",
        cwd=ROOT,
        env=env,
    )

    print("編譯 go-ios CLI…")
    run(
        "go",
        "install",
        "-trimpath",
        "-ldflags",
        "-s -w",
        "github.com/danielpaulus/go-ios@latest",
        cwd=ROOT,
        env={**env, "GOBIN": str(bin_dir)},
    )
    installed = bin_dir / "go-ios"
    ios_bin = bin_dir / "ios"
    if installed.exists():
        installed.replace(ios_bin)
    if not ios_bin.exists():
        raise RuntimeError("go-ios 安裝失敗，找不到 bin/ios")


def sign_app(app: Path, identity: str) -> None:
    print(f"使用 Developer ID 簽名：{identity}")
    targets = [
        app / "Contents/Resources/bin/iosgogo",
        app / "Contents/Resources/bin/ios",
        app / "Contents/MacOS" / EXECUTABLE_NAME,
        app,
    ]
    for target in targets:
        run(
            "codesign",
            "--force",
            "--options",
            "runtime",
            "--timestamp",
            "--sign",
            identity,
            target,
        )
    run("codesign", "--verify", "--deep", "--strict", "--verbose=2", app)


def zip_app(app: Path) -> Path:
    archive = app.with_suffix(".zip")
    if archive.exists():
        archive.unlink()
    run("ditto", "-c", "-k", "--keepParent", app, archive)
    return archive


def notarize_app(app: Path, profile: str) -> Path:
    archive = zip_app(app)
    print(f"提交公證：{archive.name}")
    run(
        "xcrun",
        "notarytool",
        "submit",
        archive,
        "--keychain-profile",
        profile,
        "--wait",
    )
    run("xcrun", "stapler", "staple", app)
    run("xcrun", "stapler", "validate", app)
    # 公證 ticket 釘在 .app 後，必須重新打包 zip 再發佈
    release = app.parent / f"{app.stem}-release.zip"
    if release.exists():
        release.unlink()
    run("ditto", "-c", "-k", "--keepParent", app, release)
    print(f"公證完成，發佈檔：{release}")
    return release


def build(clean: bool, sign_identity: str | None = None, notarize_profile: str | None = None) -> Path:
    if sys.platform != "darwin":
        raise SystemExit("此建置腳本僅支援 macOS")

    ensure_go()
    architecture = platform.machine()
    if architecture not in {"arm64", "x86_64"}:
        raise RuntimeError(f"不支援的 CPU 架構：{architecture}")

    if clean:
        shutil.rmtree(BUILD_DIR, ignore_errors=True)
        shutil.rmtree(DIST_DIR, ignore_errors=True)

    BUILD_DIR.mkdir(parents=True, exist_ok=True)
    DIST_DIR.mkdir(parents=True, exist_ok=True)

    app = DIST_DIR / f"{APP_NAME}.app"
    if app.exists():
        shutil.rmtree(app)

    macos_dir = app / "Contents/MacOS"
    resources_dir = app / "Contents/Resources"
    bin_dir = resources_dir / "bin"
    macos_dir.mkdir(parents=True)
    resources_dir.mkdir(parents=True)

    build_binaries(bin_dir, architecture)
    copy_icon(resources_dir)
    write_info_plist(app / "Contents/Info.plist")

    print("編譯原生 Swift GUI…")
    swift_target = f"{architecture}-apple-macos13.0"
    run(
        "xcrun",
        "swiftc",
        ROOT / "macos/IOSGoGoApp.swift",
        "-o",
        macos_dir / EXECUTABLE_NAME,
        "-target",
        swift_target,
        "-framework",
        "Cocoa",
    )

    if sign_identity:
        sign_app(app, sign_identity)
    else:
        print("進行 ad-hoc code signing…")
        run("codesign", "--force", "--deep", "--sign", "-", app)

    if notarize_profile:
        if not sign_identity:
            raise SystemExit("公證前必須先使用 Developer ID 簽名（--sign）")
        notarize_app(app, notarize_profile)

    print(f"\n完成：{app}")
    print(f"架構：{architecture}（產出的 APP 僅適用相同 CPU 架構）")
    return app


def main() -> None:
    parser = argparse.ArgumentParser()
    parser.add_argument("--clean", action="store_true", help="清除下載與建置快取")
    parser.add_argument(
        "--sign",
        nargs="?",
        const=DEFAULT_SIGN_IDENTITY,
        default=None,
        help="使用 Developer ID 簽名（可選擇性指定憑證名稱）",
    )
    parser.add_argument(
        "--notarize",
        nargs="?",
        const=DEFAULT_NOTARY_PROFILE,
        default=None,
        help="簽名後提交公證並 staple（需先設定 notarytool keychain profile）",
    )
    args = parser.parse_args()
    build(args.clean, sign_identity=args.sign, notarize_profile=args.notarize)


if __name__ == "__main__":
    main()
