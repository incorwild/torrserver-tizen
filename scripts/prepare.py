#!/usr/bin/env python3
"""Materialize the pinned upstream server and apply the tracked overlay."""
import argparse, hashlib, re, shutil, tarfile, urllib.request
from pathlib import Path, PurePosixPath

ROOT = Path(__file__).resolve().parents[1]
COMMIT = '4bfe69e8962cf01d8578aca57b2c16b8a5859603'
SHA256 = '0f159fbeb9fe4afa98f300652b5fd98b3e77dfe25e5bdd311c28d89f1d043950'

def main():
    parser = argparse.ArgumentParser()
    parser.add_argument('--archive', type=Path, help='Use an existing pinned archive offline')
    args = parser.parse_args()
    build = ROOT/'.build'
    build.mkdir(exist_ok=True)
    archive = args.archive or build/'upstream.tar.gz'
    if not archive.exists():
        with urllib.request.urlopen('https://codeload.github.com/YouROK/TorrServer/tar.gz/'+COMMIT, timeout=120) as r:
            archive.write_bytes(r.read())
    if hashlib.sha256(archive.read_bytes()).hexdigest() != SHA256:
        raise SystemExit('Upstream archive SHA256 mismatch')
    server = build/'server'
    if server.exists():
        shutil.rmtree(server)
    prefix = 'TorrServer-'+COMMIT+'/server/'
    with tarfile.open(archive) as tar:
        for member in tar:
            if not member.name.startswith(prefix):
                continue
            rel = PurePosixPath(member.name[len(prefix):])
            if rel.is_absolute() or '..' in rel.parts or member.issym() or member.islnk():
                raise SystemExit('Unsafe upstream archive member')
            target = server.joinpath(*rel.parts)
            if member.isdir():
                target.mkdir(parents=True, exist_ok=True)
            elif member.isfile():
                target.parent.mkdir(parents=True, exist_ok=True)
                with tar.extractfile(member) as src, target.open('wb') as dst:
                    shutil.copyfileobj(src, dst)
    shutil.copytree(ROOT/'server-overlay', server, dirs_exist_ok=True)
    # Upstream embeds a Firebase analytics project key in its HTML. Remove the
    # analytics SDK and initialization before Go embeds these frontend assets.
    page = server/'web/pages/template/pages/index.html'
    html = page.read_text()
    removed = []
    def remove_analytics(match):
        if 'firebase' in match.group(0).lower():
            removed.append(True)
            return ''
        return match.group(0)
    html = re.sub(r'<script\b[^>]*>.*?</script>', remove_analytics, html, flags=re.S|re.I)
    if len(removed) != 3 or 'firebaseConfig' in html:
        raise SystemExit('Pinned frontend analytics layout changed; review before building')
    page.write_text(html)
    print('Prepared pinned server with local torrent-engine replacement')

if __name__ == '__main__':
    main()
