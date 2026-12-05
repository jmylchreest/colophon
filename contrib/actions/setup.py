"""Install a Colophon release on a GitHub Actions runner using Python 3."""

import hashlib
import json
import os
from pathlib import Path
import re
import shutil
import tarfile
import tempfile
from urllib.request import urlopen
import zipfile


def install():
    tag = os.environ["COLOPHON_VERSION"]
    if tag == "latest":
        url = "https://api.github.com/repos/jmylchreest/colophon/releases/latest"
        with urlopen(url, timeout=60) as response:
            release = json.load(response)
        if release["draft"] or release["prerelease"]:
            raise ValueError("Expected the latest published stable release")
        tag = release["tag_name"]
    if not re.fullmatch(r"v[0-9]+\.[0-9]+\.[0-9]+", tag):
        raise ValueError("version must be latest or a stable release tag such as v0.0.38")

    systems = {"Linux": "linux", "macOS": "darwin", "Windows": "windows"}
    arches = {"X64": "amd64", "ARM64": "arm64"}
    system = systems.get(os.environ["RUNNER_OS"])
    arch = arches.get(os.environ["RUNNER_ARCH"])
    if not system or not arch or (system, arch) == ("windows", "arm64"):
        raise ValueError("No Colophon release binary for this runner platform")

    windows = system == "windows"
    executable = "colophon.exe" if windows else "colophon"
    extension = "zip" if windows else "tar.gz"
    archive = f"colophon_{tag[1:]}_{system}_{arch}.{extension}"
    base = f"https://github.com/jmylchreest/colophon/releases/download/{tag}"
    with urlopen(f"{base}/checksums.txt", timeout=60) as response:
        manifest = response.read().decode("ascii")
    matches = re.findall(rf"^([a-fA-F0-9]{{64}}) [ *]{re.escape(archive)}$", manifest, re.M)
    if len(matches) != 1:
        raise ValueError(f"Expected one SHA-256 checksum for {archive}")

    runner_temp = os.environ["RUNNER_TEMP"]
    with tempfile.TemporaryDirectory(dir=runner_temp) as tmp:
        package = Path(tmp, archive)
        digest = hashlib.sha256()
        with urlopen(f"{base}/{archive}", timeout=60) as response, package.open("wb") as dest:
            while chunk := response.read(1024 * 1024):
                digest.update(chunk)
                dest.write(chunk)
        if digest.hexdigest() != matches[0].lower():
            raise ValueError(f"SHA-256 mismatch for {archive}")

        # Copy only the named binary. Archive paths never become filesystem paths.
        bin_dir = Path(tempfile.mkdtemp(prefix="colophon-bin-", dir=runner_temp))
        binary = bin_dir / executable
        if windows:
            with zipfile.ZipFile(package) as bundle, bundle.open(executable) as src, binary.open("xb") as dest:
                shutil.copyfileobj(src, dest)
        else:
            with tarfile.open(package, "r:gz") as bundle:
                member = bundle.getmember(executable)
                if not member.isfile():
                    raise ValueError(f"Expected a regular file named {executable}")
                with bundle.extractfile(member) as src, binary.open("xb") as dest:
                    shutil.copyfileobj(src, dest)
        binary.chmod(0o755)
    with open(os.environ["GITHUB_PATH"], "a", encoding="utf-8") as path:
        print(bin_dir, file=path)
    print(f"Installed Colophon {tag} ({system}/{arch})")


if __name__ == "__main__":
    install()
