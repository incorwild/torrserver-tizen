#!/usr/bin/env python3
"""Build an unsigned hybrid WGT; never reads certificates or private keys."""
import struct, zlib, zipfile, subprocess, sys
from pathlib import Path
ROOT = Path(__file__).resolve().parents[1]
dist = ROOT/'dist'
subprocess.run([sys.executable, str(ROOT/'scripts/check-elf.py'), str(dist/'libtorrserver.so')], check=True)
def chunk(kind, data):
    return struct.pack('>I', len(data))+kind+data+struct.pack('>I', zlib.crc32(kind+data)&0xffffffff)
def icon():
    # Original minimal icon generated from rectangles; no third-party artwork.
    rows = []
    for y in range(128):
        row = bytearray()
        for x in range(128):
            screen = 18 <= x <= 109 and 25 <= y <= 91
            border = screen and (x < 23 or x > 104 or y < 30 or y > 86)
            play = 46 <= x <= 78 and abs(y-58) <= (78-x)*0.65
            row.extend((124,214,255) if border or play else (17,25,35))
        rows.append(b'\0'+row)
    return b'\x89PNG\r\n\x1a\n'+chunk(b'IHDR',struct.pack('>IIBBBBB',128,128,8,2,0,0,0))+chunk(b'IDAT',zlib.compress(b''.join(rows)))+chunk(b'IEND',b'')
out = dist/'TorrServer-Tizen-ARM-1.5.0-unsigned.wgt'
with zipfile.ZipFile(out, 'w', zipfile.ZIP_DEFLATED) as z:
    for name in ['libtorrserver.so', 'torr_streaming.dll']:
        z.write(dist/name, 'bin/'+name)
    for name in ['config.xml', 'tizen-manifest.xml']:
        z.write(ROOT/'templates'/name, name)
    z.write(ROOT/'templates/config.xml', 'res/wgt/config.xml')
    z.write(ROOT/'web/index.html', 'res/wgt/index.html')
    for prefix in ['service/', 'res/wgt/service/']:
        z.write(ROOT/'web/service/watchdog.js', prefix+'watchdog.js')
    for prefix in ['shared/res/', 'res/wgt/']:
        z.writestr(prefix+'icon.png', icon())
    z.writestr('res/version', '1.5.0\n')
    z.writestr('res/SOURCE.txt', 'Source: https://github.com/incorwild/torrserver-tizen\nVersion: 1.5.0\nSee LICENSE and THIRD_PARTY.md in the source repository.\n')
    z.write(ROOT/'LICENSE','res/licenses/GPL-3.0.txt')
    for name in ['Go-LICENSE.txt','MPL-2.0.txt']:
        z.write(ROOT/'licenses'/name, 'res/licenses/'+name)
print(out.name+' created without signatures')
