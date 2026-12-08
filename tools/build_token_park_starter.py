#!/usr/bin/env python3
"""Bundle the first-party author template and guide in a flat-root ZIP."""
import argparse
from pathlib import Path
from zipfile import ZipFile, ZIP_DEFLATED

if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('output', type=Path)
    out = parser.parse_args().output
    docs = Path(__file__).resolve().parents[1] / 'docs' / 'token-park'
    starter = docs / 'starter'
    out.parent.mkdir(parents=True, exist_ok=True)
    if out.resolve().is_relative_to(starter):
        parser.error('输出位置不能在模板内')
    with ZipFile(out, 'w', compression=ZIP_DEFLATED) as z:
        for path in sorted(starter.rglob('*')):
            if path.is_file():
                z.write(path, path.relative_to(starter))
        z.write(docs / '投稿规范.md', '投稿规范.md')
    print(out)
