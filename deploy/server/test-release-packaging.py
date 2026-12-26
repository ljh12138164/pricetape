"""Exercise the production SSH release reader and web-dist extractor without invoking Docker."""

import io
from pathlib import Path
import subprocess
import tarfile
import tempfile
import unittest

ROOT = Path(__file__).resolve().parents[2]


class ReleasePackagingTest(unittest.TestCase):
    def test_streaming_release_accepts_only_complete_regular_files(self):
        deploy = (ROOT / 'deploy/server/deploy-pricetape').read_text(encoding='utf-8')
        script = 'set -euo pipefail\nTEMP=$1\n' + deploy[deploy.index('FILES=('):deploy.index('bash -n "$TEMP/')]
        names = [
            'api-image.tar',
            'web-dist.tar',
            'deploy/compose.yaml',
            'deploy/server/deploy-pricetape',
            'deploy/server/pricetape-deploy-gate',
            'deploy/server/pricetape-deploy.sudoers',
            'deploy/server/price.ljhboard.cn.conf',
        ]
        for case in ['ok', 'missing', 'duplicate', 'extra', 'link', 'truncated']:
            with self.subTest(case=case), tempfile.TemporaryDirectory() as directory:
                payload = io.BytesIO()
                with tarfile.open(fileobj=payload, mode='w:gz') as archive:
                    members = names[:-1] if case == 'missing' else names[:]
                    if case == 'duplicate':
                        members.append(names[0])
                    if case == 'extra':
                        members.append('../unexpected')
                    for name in members:
                        entry = tarfile.TarInfo(name)
                        if case == 'link' and name == 'api-image.tar':
                            entry.type = tarfile.SYMTYPE
                            entry.linkname = 'compose.yaml'
                        data = b'' if entry.issym() else b'x' * (200000 if name == 'api-image.tar' else 1)
                        entry.size = len(data)
                        archive.addfile(entry, io.BytesIO(data))
                bundle = payload.getvalue()
                result = subprocess.run(
                    ['bash', '-c', script, 'test', directory],
                    input=bundle[:-4] if case == 'truncated' else bundle,
                    capture_output=True,
                )
                if case == 'ok':
                    self.assertEqual(result.returncode, 0, result.stderr)
                    self.assertEqual((Path(directory) / 'api-image.tar').read_bytes(), b'x' * 200000)
                    self.assertFalse((Path(directory) / 'bundle.tar.gz').exists())
                else:
                    self.assertNotEqual(result.returncode, 0)

    def test_web_dist_extractor_rejects_unsafe_entries(self):
        deploy = (ROOT / 'deploy/server/deploy-pricetape').read_text(encoding='utf-8')
        fn_src = deploy[deploy.index('extract_web_dist() {'):deploy.index('NEW_WEB_RELEASE=')]
        script = 'set -euo pipefail\n' + fn_src + '\nextract_web_dist "$1" "$2"\n'

        for case in ['ok', 'traversal', 'absolute', 'symlink', 'missing_sitemap']:
            with self.subTest(case=case), tempfile.TemporaryDirectory() as directory:
                tar_path = Path(directory) / 'web-dist.tar'
                out_dir = Path(directory) / 'out'
                with tarfile.open(tar_path, mode='w') as archive:
                    files = [
                        ('index.html', b'<html>ok</html>'),
                        ('404.html', b'<html>404</html>'),
                        ('robots.txt', b'User-agent: *\nAllow: /\n'),
                        ('sitemap.xml', b'<urlset></urlset>'),
                    ]
                    if case == 'missing_sitemap':
                        files = files[:-1]
                    for fname, content in files:
                        info = tarfile.TarInfo(fname)
                        info.size = len(content)
                        archive.addfile(info, io.BytesIO(content))
                    if case == 'traversal':
                        bad = tarfile.TarInfo('../evil.txt')
                        bad.size = 3
                        archive.addfile(bad, io.BytesIO(b'bad'))
                    elif case == 'absolute':
                        bad = tarfile.TarInfo('/etc/evil.txt')
                        bad.size = 3
                        archive.addfile(bad, io.BytesIO(b'bad'))
                    elif case == 'symlink':
                        bad = tarfile.TarInfo('link.html')
                        bad.type = tarfile.SYMTYPE
                        bad.linkname = '/etc/passwd'
                        archive.addfile(bad, io.BytesIO(b''))

                result = subprocess.run(
                    ['bash', '-c', script, 'test', str(tar_path), str(out_dir)],
                    capture_output=True,
                )
                if case == 'ok':
                    self.assertEqual(result.returncode, 0, result.stderr)
                    self.assertEqual((out_dir / 'index.html').read_bytes(), b'<html>ok</html>')
                    self.assertEqual((out_dir / 'sitemap.xml').read_bytes(), b'<urlset></urlset>')
                else:
                    self.assertNotEqual(result.returncode, 0)

    def test_compose_attaches_default_and_shared_pg_networks(self):
        compose = (ROOT / 'deploy/compose.yaml').read_text(encoding='utf-8')
        # rss-site_database is an internal-only Docker network; omitting default breaks host port binding and egress DNS.
        self.assertIn('- default', compose)
        self.assertIn('- shared-pg', compose)

    def test_nginx_supports_markdown_negotiation_without_cache_collision(self):
        nginx = (ROOT / 'deploy/server/price.ljhboard.cn.conf').read_text(encoding='utf-8')
        self.assertIn('~*text/markdown 1;', nginx)
        self.assertIn('location @pricetape_md', nginx)
        self.assertIn('add_header Vary "Accept" always;', nginx)
        self.assertIn('index\\.md', nginx)


if __name__ == '__main__':
    unittest.main()
