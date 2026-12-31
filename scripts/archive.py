"""Pack the published source tree from an explicit allowlist, then checksum all outputs."""
from hashlib import sha256
from pathlib import Path
import sys
import zipfile


def offline_installer() -> bytes:
    script = Path("scripts/install-online.sh").read_bytes()
    if script.count(b"\noffline=false\n") != 1:
        raise ValueError("Missing installer source switch")
    return script.replace(b"\noffline=false\n", b"\noffline=true\n")


def offline_bundle(out: Path, name: str, images: list[Path]) -> Path:
    root = f"{name}-docker"
    target = out / f"{root}.zip"
    files = {image.name: image for image in images}
    files.update({path: Path(path) for path in (
        "compose.yaml", ".env.example", "deploy/Caddyfile", "deploy/Caddyfile.panel", "docs/DEPLOY.md", "docs/BACKUP.md",
        "docs/PANEL.md", "docs/images/overview.png", "docs/images/chains.png", "docs/images/users.png",
        "docs/images/probes-mobile.png", "docs/images/portal-mobile.png",
        "SECURITY.md", "LICENSE", "THIRD_PARTY_NOTICES.txt",
    )})
    script = offline_installer()
    checksums = [f"{sha256(script).hexdigest()}  install.sh\n"]
    with zipfile.ZipFile(target, "w", zipfile.ZIP_DEFLATED, compresslevel=9) as archive:
        installer = zipfile.ZipInfo.from_file("scripts/install-online.sh", f"{root}/install.sh")
        archive.writestr(installer, script, compress_type=zipfile.ZIP_DEFLATED)
        for relative, path in files.items():
            checksums.append(f"{sha256(path.read_bytes()).hexdigest()}  {relative}\n")
            archive.write(path, f"{root}/{relative}", zipfile.ZIP_STORED if path in images else zipfile.ZIP_DEFLATED)
        archive.writestr(f"{root}/SHA256SUMS", "".join(checksums))
    return target


def bundle(out: Path, version: str) -> None:
    name = f"nodehub-v{version}"
    patterns = [
        "*.go", "*.sh", "go.mod", "go.sum", "*.md", "LICENSE", "THIRD_PARTY_NOTICES.txt",
        ".dockerignore", ".gitignore", ".env.example", ".github/workflows/*.yml",
        "cloudflare/package*.json", "cloudflare/Dockerfile", "cloudflare/README.md",
        "Dockerfile", "compose.yaml", "deploy/Dockerfile.release", "deploy/compose.ghcr.yaml", "deploy/nodehub.service",
        "deploy/Caddyfile", "deploy/Caddyfile.panel", "deploy/data/.keep", "docs/*.md", "docs/images/*.png",
        "examples/nodes.yaml", "internal/**/*.go", "cmd/browser/*.go", "scripts/*.sh", "scripts/*.py", "scripts/*.command",
        "scripts/loadcheck/*.go", "web/index.html", "web/tsconfig.json", "web/package*.json",
        "web/vite.config.ts", "web/.prettierrc.json", "web/src/*.ts", "web/src/*.vue",
        "web/src/*.css", "web/public/*.svg", "web/tests/*.mjs",
        "web/pages.config.ts", "web/site/*.html", "web/site/*.ts", "web/site/*.vue", "web/site/*.js", "web/site/*.css",
    ]
    files = sorted({f for pattern in patterns for f in Path('.').glob(pattern)})
    with zipfile.ZipFile(out / f"{name}-source.zip", "w", zipfile.ZIP_DEFLATED, compresslevel=9) as archive:
        for entry in files:
            if entry.is_symlink() or not entry.is_file():
                raise ValueError(f"Unexpected input {entry}")
            archive.write(entry, Path(name) / entry)
    platforms = ("darwin-arm64", "linux-amd64", "linux-arm64")
    artifacts = [out / f"{name}-{target}.tar.gz" for target in platforms]
    images = [out / f"{name}-linux-{cpu}{suffix}.docker.tar.gz" for suffix in ("", "-cloudflare") for cpu in ("amd64", "arm64")]
    if any(image.exists() for image in images):
        artifacts.extend(images)
        artifacts.append(offline_bundle(out, name, images))
    artifacts.append(out / f"{name}-source.zip")
    compose = out / "compose.yaml"
    if compose.read_bytes() != Path("compose.yaml").read_bytes() or f"image: nodehub:{version}\n" not in compose.read_text():
        raise ValueError("Compose file does not match the release version")
    registry = out / "compose.ghcr.yaml"
    expected = compose.read_text().replace("image: nodehub:", "image: ghcr.io/mini3535/nodehub:").replace("    build: .\n", "")
    if registry.read_text() != expected or registry.read_bytes() != Path("deploy/compose.ghcr.yaml").read_bytes():
        raise ValueError("Registry Compose settings must match the offline deployment")
    panel = out / "Caddyfile.panel"
    if panel.read_bytes() != Path("deploy/Caddyfile.panel").read_bytes():
        raise ValueError("Caddyfile does not match the deployment example")
    installer = out / "install-online.sh"
    if installer.read_bytes() != Path("scripts/install-online.sh").read_bytes() or (
            f"version={version}\n" not in installer.read_text() or
            f"compose_sha256={sha256(registry.read_bytes()).hexdigest()}\n" not in installer.read_text() or
            f"offline_sha256={sha256(compose.read_bytes()).hexdigest()}\n" not in installer.read_text()):
        raise ValueError("Installer version or Compose digest mismatch")
    artifacts.extend((compose, registry, panel, installer))
    with (out / 'SHA256SUMS').open('w', encoding='utf-8') as checksum:
        for artifact in artifacts:
            digest = sha256(artifact.read_bytes()).hexdigest()
            print(f"{digest}  {artifact.name}", file=checksum)
            print(artifact.name)


if __name__ == '__main__':
    bundle(Path(sys.argv[1]), sys.argv[2])
