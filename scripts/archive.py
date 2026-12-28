"""Pack the published source tree from an explicit allowlist, then checksum all outputs."""
from hashlib import sha256
from pathlib import Path
import sys
import zipfile


def bundle(out: Path, version: str) -> None:
    name = f"nodehub-v{version}"
    patterns = [
        "*.go", "go.mod", "go.sum", "*.md", "LICENSE", "THIRD_PARTY_NOTICES.txt",
        ".dockerignore", ".gitignore", ".env.example", ".github/workflows/*.yml",
        "Dockerfile", "compose.yaml", "deploy/Dockerfile.release", "deploy/compose.ghcr.yaml", "deploy/nodehub.service",
        "deploy/Caddyfile", "deploy/data/.keep", "docs/*.md", "docs/images/*.png",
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
    images = [out / f"{name}-linux-{cpu}.docker.tar.gz" for cpu in ("amd64", "arm64")]
    if any(image.exists() for image in images):
        artifacts.extend(images)
    artifacts.append(out / f"{name}-source.zip")
    compose = out / "compose.yaml"
    if compose.read_bytes() != Path("compose.yaml").read_bytes() or f"image: nodehub:{version}\n" not in compose.read_text():
        raise ValueError("Compose file does not match the release version")
    registry = out / "compose.ghcr.yaml"
    expected = compose.read_text().replace("image: nodehub:", "image: ghcr.io/mini3535/nodehub:").replace("    build: .\n", "")
    if registry.read_text() != expected or registry.read_bytes() != Path("deploy/compose.ghcr.yaml").read_bytes():
        raise ValueError("Registry Compose settings must match the offline deployment")
    artifacts.extend((compose, registry))
    with (out / 'SHA256SUMS').open('w', encoding='utf-8') as checksum:
        for artifact in artifacts:
            digest = sha256(artifact.read_bytes()).hexdigest()
            print(f"{digest}  {artifact.name}", file=checksum)
            print(artifact.name)


if __name__ == '__main__':
    bundle(Path(sys.argv[1]), sys.argv[2])
