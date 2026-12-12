from pathlib import Path
import hashlib, zipfile
root = Path(__file__).resolve().parent
archive = root / "Pretendard-1.3.9.zip"
assert hashlib.sha256(archive.read_bytes()).hexdigest() == "04be351a74d6bf7d60c480a3087e51d185485d35a52023142af1df19eb8c428a", "Unexpected font archive hash"
output = root / "font_assets"
output.mkdir(exist_ok=True)
with zipfile.ZipFile(archive) as z:
    for weight in ("Regular", "Medium", "SemiBold", "Bold"):
        name = "Pretendard-" + weight + ".ttf"
        (output / name).write_bytes(z.read("public/static/alternative/" + name))
    (output / "LICENSE.txt").write_bytes(z.read("LICENSE.txt"))
