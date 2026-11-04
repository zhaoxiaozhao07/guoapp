import argparse
import hashlib
import os
import platform
import plistlib
import re
import shutil
import subprocess
import sys
from pathlib import Path

from app_build import BuildVariant, add_variant_argument

root = Path(__file__).resolve().parents[1]
xcode_developer = Path('/Applications/Xcode.app/Contents/Developer')


def run(arguments, **kwargs):
    subprocess.run(arguments, cwd=kwargs.pop('cwd', root), check=True, **kwargs)


def developer_environment():
    environment = None
    try:
        subprocess.run(['xcodebuild', '-version'], capture_output=True, check=True)
    except (OSError, subprocess.CalledProcessError):
        if not xcode_developer.is_dir():
            raise SystemExit('macOS 构建需要完整 Xcode：' + str(xcode_developer))
        environment = {'DEVELOPER_DIR': str(xcode_developer)}
    return environment


def main():
    parser = argparse.ArgumentParser(description='构建红果鉴 / 真果鉴 macOS 核心和应用')
    parser.add_argument('--core-only', action='store_true')
    add_variant_argument(parser)
    options = parser.parse_args()
    if platform.system() != 'Darwin':
        raise SystemExit('macOS 构建需要 macOS 和完整 Xcode。')
    variant = BuildVariant(options.all_sources)
    environment = developer_environment() or {}
    run([sys.executable, str(root / 'scripts' / 'build_native.py'),
         '--platform', 'darwin', *variant.arguments], env={**os.environ, **environment})
    if options.core_only:
        return
    flutter = shutil.which('flutter')
    if not flutter:
        raise SystemExit('请安装 Flutter SDK。')
    build_environment = {**os.environ, **environment}
    run([flutter, 'pub', 'get', '--enforce-lockfile'], env=build_environment)
    run([flutter, 'build', 'macos', '--release', '--no-pub', *variant.flutter_arguments],
        env=build_environment)
    products = root / 'build' / 'macos' / 'Build' / 'Products' / 'Release'
    for stale in products.glob('hongguojian.app'):
        shutil.rmtree(stale)
    for stale in products.glob('zhenguojian.app'):
        shutil.rmtree(stale)
    applications = sorted(products.glob('*.app'))
    if len(applications) != 1:
        names = ', '.join(item.name for item in applications) or '未找到'
        raise SystemExit('期望唯一的 .app，实际：' + names)
    application = applications[0]
    library = root / 'native' / 'build' / 'darwin' / 'libduanju_core.dylib'
    if not library.is_file():
        raise SystemExit('缺少原生核心：' + str(library))
    symbols = subprocess.run(['nm', '-gU', str(library)], capture_output=True, text=True, check=True).stdout
    for symbol in ['_DuanjuRequest', '_DuanjuFree']:
        if symbol not in symbols:
            raise SystemExit('原生核心缺少 FFI 入口：' + symbol)
    frameworks = application / 'Contents' / 'Frameworks'
    frameworks.mkdir(parents=True, exist_ok=True)
    shutil.copy2(library, frameworks / 'libduanju_core.dylib')
    for junk in application.rglob('._*'):
        junk.unlink()
    info = application / 'Contents' / 'Info.plist'
    data = plistlib.loads(info.read_bytes())
    data['CFBundleDisplayName'] = variant.name
    data['CFBundleName'] = variant.slug
    info.write_bytes(plistlib.dumps(data, fmt=plistlib.FMT_XML))
    application = application.rename(products / f'{variant.slug}.app')
    run(['codesign', '--force', '--sign', '-', '--deep', str(application)], env=build_environment)
    run(['codesign', '--verify', '--deep', str(application)], env=build_environment)
    output = root / 'dist' / 'macos'
    output.mkdir(parents=True, exist_ok=True)
    match = re.search(r'^version:\s*([\w.+-]+)\s*$', (root / 'pubspec.yaml').read_text(), re.MULTILINE)
    if not match:
        raise SystemExit('pubspec.yaml 缺少合法版本号。')
    version = match.group(1)
    destination = output / f'{variant.slug}-{version}-macos-arm64-app.zip'
    run(['ditto', '-c', '-k', '--sequesterRsrc', '--keepParent', str(application), str(destination)])
    digest = hashlib.sha256()
    with destination.open('rb') as stream:
        for chunk in iter(lambda: stream.read(1024 * 1024), b''):
            digest.update(chunk)
    (output / 'SHA256SUMS.txt').write_text(
        f'{digest.hexdigest()}  {destination.name}\n', encoding='ascii')
    print(destination)


if __name__ == '__main__':
    main()
