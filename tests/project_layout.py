"""Repository-level consistency checks. Run from any path with Python and PyYAML."""
import json
from pathlib import Path
import re
from zipfile import ZipFile

import yaml


ROOT = Path(__file__).resolve().parents[1]
WEB = ROOT / "frontend"
SPEC = ROOT / "backend/internal/openapi/openapi.yaml"


def text(path):
    return path.read_text(encoding="utf-8")


def check_docs():
    for path in ROOT.rglob("*.md"):
        rel = path.relative_to(ROOT)
        if any(s.startswith(".") or s == "node_modules" for s in rel.parts):
            continue
        for url in re.findall(r"\]\(([^ )#]+)", text(path)):
            if "://" in url or url.startswith("mailto:"):
                continue
            assert (path.parent / url).exists(), (rel, url)
    with ZipFile(ROOT / "docs/presentation/PetMatch.pptx") as deck:
        assert deck.testzip() is None
        assert "ppt/slides/slide1.xml" in deck.namelist()
    for path in (ROOT / "research").rglob("*.ipynb"):
        if ".ipynb_checkpoints" in path.parts:
            continue
        for cell in json.loads(text(path))["cells"]:
            assert all(o["output_type"] != "error" for o in cell.get("outputs", [])), path


def check_runtime():
    compose = yaml.safe_load(text(ROOT / "docker-compose.yml"))["services"]
    assert {"web", "api", "ml"} <= set(compose)
    for service in compose.values():
        build = service["build"]
        context = ROOT / build["context"]
        dockerfile = text(context / build.get("dockerfile", "Dockerfile"))
        for line in dockerfile.splitlines():
            if line.startswith("COPY ") and "--from=" not in line:
                for source in line.split()[1:-1]:
                    assert list(context.glob(source)), (context, source)
        assert "HEALTHCHECK" in dockerfile
    assert "ports" not in compose["ml"]
    assert all(v.startswith("127.0.0.1:") for v in compose["api"]["ports"] + compose["web"]["ports"])
    for line in text(ROOT / ".env.example").splitlines():
        if line.startswith(("OPENROUTER_API_KEY=", "AUTH_SECRET=", "YANDEX_SECRET_ACCESS_KEY=", "YANDEX_ACCESS_KEY_ID=")):
            assert not line.split("=", 1)[1].strip(), "Example configuration must contain no secrets"
    version = yaml.safe_load(text(SPEC))["info"]["version"].rsplit(".", 1)[0]
    html = text(WEB / "index.html")
    assert f'data-ui-version="{version}"' in html
    assert f'X-PetMatch-UI "{version}"' in text(WEB / "nginx.conf")
    assert f'version="{version}"' in text(ROOT / "ml/api.py")
    assert f"версия {version}" in text(ROOT / "README.md")
    for url in re.findall(r'(?:src|href)="([^"]+)"', html):
        if not url.startswith(("https://", "#")):
            assert (WEB / url.lstrip("/")).is_file(), url
    for module in (WEB / "js").rglob("*.js"):
        for ref in re.findall(r"""(?:from\s+|import\s*\(?\s*)['"](\.[^'"]+)['"]""", text(module)):
            assert (module.parent / ref).is_file(), (module, ref)


if __name__ == "__main__":
    check_docs()
    check_runtime()
    print("PASS: local links, presentation, notebooks, build inputs, versions, JS modules")
