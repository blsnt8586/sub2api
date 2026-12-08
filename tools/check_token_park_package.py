#!/usr/bin/env python3
"""Check TOKEN Park v1 submission structure without installing or running it."""
import argparse
import json
import re
import stat
import sys
from pathlib import PurePosixPath
from zipfile import BadZipFile, ZipFile

MIB = 1024**2
REQUIRED = {'game.json', 'README.md', 'ASSETS.md', 'host.d.ts', 'fixtures/cases.json'}


def require(ok, message):
    if not ok:
        raise ValueError(message)


def name_ok(name):
    parts = name.split('/')
    return (len(name) <= 240 and all(part not in {'', '.', '..'} and not part.startswith('.') for part in parts)
            and not re.search(r'[\\:\x00-\x1f]', name) and 'node_modules' not in parts)


def check(archive):
    with ZipFile(archive) as z:
        entries = z.infolist()
        require(len(entries) <= 2000 and sum(i.file_size for i in entries) <= 100*MIB, '最多 2000 项，解压后总量最多 100 MiB')
        names, seen = set(), set()
        for i in entries:
            name = i.filename.removesuffix('/')
            require(name_ok(name) and name.casefold() not in seen, f'非法或重复路径：{name!r}')
            seen.add(name.casefold())
            require(stat.S_IFMT(i.external_attr >> 16) in {0, stat.S_IFREG, stat.S_IFDIR} and not i.flag_bits & 1, f'不接受链接、特殊文件或加密文件：{name}')
            if not i.is_dir():
                names.add(name)
        require(REQUIRED <= names, f'根目录缺件：{sorted(REQUIRED - names)}')
        require(z.testzip() is None, 'ZIP 完整性检查失败')
        def read_json(path):
            require(z.getinfo(path).file_size <= MIB, f'{path} 大于 1 MiB')
            data = json.loads(z.read(path).decode('utf-8'))
            require(isinstance(data, dict), f'{path} 必须是 JSON 对象')
            return data
        m = read_json('game.json')
        require(type(m.get('specVersion')) is int and m['specVersion'] == 1, '不支持的 specVersion')
        for key, pattern in [('id', r'[a-z][a-z0-9-]{1,39}'), ('version', r'(?:0|[1-9]\d*)\.(?:0|[1-9]\d*)\.(?:0|[1-9]\d*)')]:
            require(isinstance(m.get(key), str) and re.fullmatch(pattern, m[key], re.ASCII), f'{key} 格式错误')
        for key in ('title', 'description'):
            require(isinstance(m.get(key), dict) and all(isinstance(m[key].get(k), str) and m[key][k].strip() for k in ('zh','en')), f'{key} 需要中英文')
        require(m.get('category') in ('action','relax') and m.get('rewardMode') in ('practice','review-requested'), '分类或奖励模式无效')
        require(type(m.get('saveVersion')) is int and m['saveVersion'] >= 1, 'saveVersion 应为正整数')
        for key, folder, suffixes in [('entry', 'src/', {'.ts','.js','.mjs'}), ('cover', 'assets/', {'.png','.jpg','.webp','.svg'})]:
            path = m.get(key)
            require(isinstance(path, str) and path.startswith(folder) and path in names and PurePosixPath(path).suffix in suffixes, f'{key} 未指向包内有效文件')
        cases = read_json('fixtures/cases.json')
        require({'fresh','resume','future'} <= cases.keys(), '缺少存档验收样例')
        if m['rewardMode'] == 'review-requested':
            require('REWARDS.md' in names and {'accept','reject'} <= cases.keys(), '申请奖励核验必须提交 REWARDS.md 和正反例')
        print(f"通过结构预检：{m['id']} {m['version']}（{m['rewardMode']}）。尚未审核源码、权利和奖励资格。")


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('zip')
    try:
        check(parser.parse_args().zip)
    except (OSError, BadZipFile, RuntimeError, ValueError, EOFError) as e:
        sys.exit(f'未通过：{e}')
