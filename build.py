"""Build Sablin PC Detector installers for release packaging."""

from __future__ import annotations

import argparse
import json
import os
import plistlib
import re
import shutil
import struct
import subprocess
import sys
import tarfile
import tempfile
import zipfile
from pathlib import Path

SOURCE = Path(__file__).resolve().parent
ARCHITECTURES = ("amd64", "arm64")
PRODUCT_NAME = "Sablin PC Detector"
APP_NAME = f"{PRODUCT_NAME}.app"
EXECUTABLE = "sablin-pc-detector"
WINRES = "github.com/tc-hib/go-winres@v0.3.3"


def add_windows_resources(go: str, source: Path, version: str) -> None:
    numeric_version = version.split("-", 1)[0]
    env = {**os.environ, "GOTOOLCHAIN": "local", "GOWORK": "off", "CGO_ENABLED": "0"}
    env.pop("GOOS", None)
    env.pop("GOARCH", None)
    subprocess.run(
        [
            go, "run", WINRES, "simply", "--arch", ",".join(ARCHITECTURES),
            "--manifest", "gui", "--product-name", PRODUCT_NAME,
            "--file-description", PRODUCT_NAME, "--original-filename", "SablinPCDetector.exe",
            "--file-version", numeric_version, "--product-version", numeric_version,
        ],
        cwd=source, check=True, env=env,
    )


def build(go: str, source: Path, version: str, os_name: str, arch: str, output: Path) -> None:
    flags = f"-s -w -X main.detectorVersion={version}"
    if os_name == "windows":
        flags += " -H=windowsgui"
    subprocess.run(
        [go, "build", "-trimpath", "-buildvcs=false", "-ldflags", flags, "-o", str(output), "."],
        cwd=source, check=True,
        env={
            **os.environ, "GOOS": os_name, "GOARCH": arch,
            "CGO_ENABLED": "0", "GOTOOLCHAIN": "local", "GOWORK": "off",
        },
    )


def publish(source: Path, destination: Path) -> None:
    with tempfile.NamedTemporaryFile(dir=destination.parent, delete=False) as pending:
        temporary = Path(pending.name)
    try:
        shutil.copyfile(source, temporary)
        temporary.chmod(0o644)
        temporary.replace(destination)
    finally:
        temporary.unlink(missing_ok=True)


def universal_macho(slices: list[Path], target: Path) -> None:
    """Wrap the two ordinary Mach-O slices in an aligned FAT32 container."""
    blocks = [path.read_bytes() for path in slices]
    alignment = 1 << 14
    entries = []
    offset = alignment
    for data in blocks:
        magic, cpu, subtype = struct.unpack_from("<Iii", data)
        if magic != 0xFEEDFACF:
            raise ValueError("expected a little-endian 64-bit Mach-O binary")
        entries.append((cpu, subtype, offset, len(data), 14))
        offset += (len(data) + alignment - 1) & ~(alignment - 1)
    with target.open("wb") as output:
        output.write(struct.pack(">II", 0xCAFEBABE, len(entries)))
        for entry in entries:
            output.write(struct.pack(">iiIII", *entry))
        for entry, data in zip(entries, blocks):
            output.seek(entry[2])
            output.write(data)
    target.chmod(0o755)


def archive_app(app: Path, archive: Path) -> None:
    if sys.platform == "darwin":
        subprocess.run(["ditto", "-c", "-k", "--sequesterRsrc", "--keepParent", str(app), str(archive)], check=True)
        return
    with zipfile.ZipFile(archive, "w", compression=zipfile.ZIP_DEFLATED) as result:
        for entry in app.rglob("*"):
            if entry.is_file():
                member = zipfile.ZipInfo(entry.relative_to(app.parent).as_posix())
                member.create_system = 3
                member.external_attr = (0o100755 if entry.name == EXECUTABLE else 0o100644) << 16
                result.writestr(member, entry.read_bytes(), compress_type=zipfile.ZIP_DEFLATED)


def macos_archive(
    go: str, source: Path, version: str, work: Path,
    identity: str | None, notary_profile: str | None,
) -> Path:
    app = work / APP_NAME
    contents = app / "Contents"
    macos = contents / "MacOS"
    macos.mkdir(parents=True)
    slices = []
    for arch in ARCHITECTURES:
        target = work / f"macos-{arch}"
        build(go, source, version, "darwin", arch, target)
        slices.append(target)
    universal_macho(slices, macos / EXECUTABLE)
    (contents / "Info.plist").write_bytes(plistlib.dumps({
        "CFBundleName": PRODUCT_NAME,
        "CFBundleDisplayName": PRODUCT_NAME,
        "CFBundleExecutable": EXECUTABLE,
        "CFBundleIdentifier": "tech.sablin.pcdetector",
        "CFBundlePackageType": "APPL",
        "CFBundleShortVersionString": version.split("-", 1)[0],
        "CFBundleVersion": version.split("-", 1)[0],
        "CFBundleURLTypes": [{"CFBundleURLName": "tech.sablin.pcdetector", "CFBundleURLSchemes": ["sablin-pc"]}],
        "LSUIElement": True,
    }))
    if not identity:
        archive = work / "macos-universal-preview.zip"
        archive_app(app, archive)
        return archive

    subprocess.run(["codesign", "--force", "--timestamp", "--options", "runtime", "--sign", identity, str(app)], check=True)
    submission = work / "macos-notary-submission.zip"
    archive_app(app, submission)
    result = subprocess.run(
        ["xcrun", "notarytool", "submit", str(submission), "--keychain-profile", str(notary_profile),
         "--wait", "--output-format", "json"], check=True, text=True, capture_output=True,
    )
    if json.loads(result.stdout).get("status") != "Accepted":
        raise RuntimeError("Apple did not accept the notarization submission")
    subprocess.run(["xcrun", "stapler", "staple", str(app)], check=True)
    subprocess.run(["xcrun", "stapler", "validate", str(app)], check=True)
    subprocess.run(["codesign", "--verify", "--strict", str(app)], check=True)
    archive = work / "macos-universal.zip"
    archive_app(app, archive)
    return archive


def main() -> None:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--output", type=Path, required=True)
    parser.add_argument("--version", required=True, help="release version, e.g. 0.1.0 or 0.1.0-preview.1")
    parser.add_argument("--go", default="go", help="Go compiler on this build machine")
    parser.add_argument("--skip-windows", action="store_true", help="Build Linux and macOS without Windows inputs")
    parser.add_argument("--macos-sign-identity")
    parser.add_argument("--notary-profile", help="Existing macOS Keychain profile for xcrun notarytool")
    parser.add_argument("--preview-macos", action="store_true", help="Also produce a macOS test archive")
    args = parser.parse_args()
    if not re.fullmatch(r"[0-9]+\.[0-9]+\.[0-9]+(?:-preview\.[0-9]+)?", args.version):
        parser.error("--version must be X.Y.Z or X.Y.Z-preview.N")
    if any(int(part) > 65535 for part in args.version.split("-", 1)[0].split(".")):
        parser.error("version components must fit a Windows version resource")
    if bool(args.macos_sign_identity) != bool(args.notary_profile):
        parser.error("macOS publication requires both a Developer ID signing identity and a notary profile")
    if args.macos_sign_identity and sys.platform != "darwin":
        parser.error("signing and notarization require a macOS build machine")
    if args.preview_macos and args.macos_sign_identity:
        parser.error("choose either a macOS preview or a notarized build")
    args.output.mkdir(parents=True, exist_ok=True)
    with tempfile.TemporaryDirectory(prefix="sablin-pc-build-") as temporary:
        work = Path(temporary)
        source = work / "source"
        source.mkdir()
        for path in [SOURCE / "go.mod", *SOURCE.glob("*.go")]:
            shutil.copyfile(path, source / path.name)
        if not args.skip_windows:
            add_windows_resources(args.go, source, args.version)
        releases = []
        for arch in ARCHITECTURES:
            if not args.skip_windows:
                windows = work / f"windows-{arch}.exe"
                build(args.go, source, args.version, "windows", arch, windows)
                releases.append(windows)
            binary = work / f"linux-{arch}"
            package = work / f"linux-{arch}.tar.gz"
            build(args.go, source, args.version, "linux", arch, binary)
            with tarfile.open(package, "w:gz") as archive:
                entry = archive.gettarinfo(str(binary), arcname=EXECUTABLE)
                entry.mode = 0o755
                with binary.open("rb") as executable:
                    archive.addfile(entry, executable)
            releases.append(package)
        if args.preview_macos or args.macos_sign_identity:
            releases.append(
                macos_archive(args.go, source, args.version, work, args.macos_sign_identity, args.notary_profile)
            )
        for artifact in releases:
            publish(artifact, args.output / artifact.name)
            print(artifact.name)


if __name__ == "__main__":
    main()
