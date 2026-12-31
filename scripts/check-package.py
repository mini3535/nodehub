"""Check versioned release files against a clean checkout before publishing."""
from hashlib import sha256
from pathlib import Path, PurePosixPath
import stat
import subprocess
import sys
import tarfile
import zipfile


def verify(out: Path, version: str) -> None:
    name = f"nodehub-v{version}"
    targets = ("darwin-arm64", "linux-amd64", "linux-arm64")
    expected = {f"{name}-{target}.tar.gz" for target in targets}
    expected.update(f"{name}-{target}.docker.tar.gz" for target in targets if target.startswith("linux-"))
    expected.update(f"{name}-linux-{cpu}-cloudflare.docker.tar.gz" for cpu in ("amd64", "arm64"))
    expected.update((f"{name}-docker.zip", f"{name}-source.zip", "compose.yaml", "compose.ghcr.yaml", "Caddyfile.panel", "install-online.sh"))
    entries = (out / "SHA256SUMS").read_text().splitlines()
    if {f.name for f in out.iterdir()} != expected | {"SHA256SUMS"} or len(entries) != len(expected):
        raise ValueError("Unexpected set of release files")
    for row in entries:
        digest, filename = row.split("  ", 1)
        expected.remove(filename)
        if digest != sha256((out / filename).read_bytes()).hexdigest():
            raise ValueError(f"Checksum mismatch: {filename}")
    tracked = subprocess.check_output(["git", "ls-files", "-z"]).decode().split("\0")[:-1]
    with zipfile.ZipFile(out / f"{name}-source.zip") as archive:
        if sorted(archive.namelist()) != sorted(f"{name}/{path}" for path in tracked):
            raise ValueError("Source archive does not match the tracked files")
        for path in tracked:
            if archive.read(f"{name}/{path}") != Path(path).read_bytes():
                raise ValueError(f"Source mismatch: {path}")
            if path.endswith((".sh", ".command")) and not archive.getinfo(f"{name}/{path}").external_attr >> 16 & stat.S_IXUSR:
                raise ValueError(f"Script is not executable: {path}")
    with zipfile.ZipFile(out / f"{name}-docker.zip") as archive:
        root = f"{name}-docker/"
        checks = archive.read(root + "SHA256SUMS").decode().splitlines()
        if len(checks) + 1 != len(archive.namelist()) or root + "install.sh" not in archive.namelist():
            raise ValueError("Incomplete Docker bundle checksum file")
        for path in ("docs/PANEL.md", "docs/DEPLOY.md", "docs/BACKUP.md"):
            if root + path not in archive.namelist():
                raise ValueError(f"Missing offline instructions: {path}")
        installer = archive.read(root + "install.sh")
        if (installer.count(b"\noffline=true\n") != 1 or
                installer.replace(b"\noffline=true\n", b"\noffline=false\n") != (out / "install-online.sh").read_bytes()):
            raise ValueError("Offline and online menus differ")
        for row in checks:
            digest, path = row.split("  ", 1)
            entry = archive.read(root + path)
            if digest != sha256(entry).hexdigest():
                raise ValueError(f"Docker bundle mismatch: {path}")
            if path == "install.sh":
                continue
            disk = out / path if path.endswith(".docker.tar.gz") else Path(path)
            if disk.read_bytes() != entry:
                raise ValueError(f"Unexpected file in Docker bundle: {path}")
    for target in targets:
        folder = f"{name}-{target}"
        with tarfile.open(out / f"{folder}.tar.gz") as archive:
            for info in archive:
                path = PurePosixPath(info.name)
                if not (info.isfile() or info.isdir()) or path.parts[0] != folder or ".." in path.parts:
                    raise ValueError("Unexpected tar entry")
            binary = archive.getmember(f"{folder}/nodehub")
            if not binary.mode & stat.S_IXUSR or not binary.size:
                raise ValueError(f"Missing executable for {target}")
            files = ["README.md", "LICENSE", "SECURITY.md", "THIRD_PARTY_NOTICES.txt", "CHANGELOG.md"]
            files += [path for path in tracked if path.startswith(("docs/", "deploy/", "examples/", "cloudflare/"))]
            if target.startswith("linux-"):
                files += ["compose.yaml", ".env.example"]
            for path in files:
                if archive.extractfile(f"{folder}/{path}").read() != Path(path).read_bytes():
                    raise ValueError(f"Different contents in {folder}: {path}")
    print(f"Verified {len(entries)} file checksums, {len(tracked)} source files and all three archives")


if __name__ == "__main__":
    verify(Path(sys.argv[1]), sys.argv[2])
