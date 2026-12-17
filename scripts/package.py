#!/usr/bin/env python3
"""Build an unsigned hybrid WGT; never reads certificates or private keys."""
import zipfile, subprocess, sys
from pathlib import Path
ROOT = Path(__file__).resolve().parents[1]
dist = ROOT/'dist'
subprocess.run([sys.executable, str(ROOT/'scripts/check-elf.py'), str(dist/'libtorrserver.so')], check=True)
out = dist/'TorrServer-Tizen-ARM-1.5.1-unsigned.wgt'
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
        z.write(ROOT/'assets/icon.png', prefix+'icon.png')
    z.writestr('res/version', '1.5.1\n')
    z.writestr('res/SOURCE.txt', 'Source: https://github.com/incorwild/torrserver-tizen\nVersion: 1.5.1\nSee LICENSE and THIRD_PARTY.md in the source repository.\n')
    z.write(ROOT/'LICENSE','res/licenses/GPL-3.0.txt')
    for name in ['Go-LICENSE.txt','MPL-2.0.txt']:
        z.write(ROOT/'licenses'/name, 'res/licenses/'+name)
print(out.name+' created without signatures')
