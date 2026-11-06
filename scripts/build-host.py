#!/usr/bin/env python3
"""Compile the service without committing SDK/runtime/compiler binaries."""
import os, subprocess
from pathlib import Path
ROOT = Path(__file__).resolve().parents[1]
refs = Path(os.environ['TIZEN_REFS']).resolve()
csc = Path(os.environ['CSC_DLL']).resolve()
dotnet = os.environ.get('DOTNET', 'dotnet')
dist = ROOT/'dist'
dist.mkdir(exist_ok=True)
dlls = sorted(refs.glob('*.dll'))
assert dlls and any(p.name == 'Tizen.Applications.Service.dll' for p in dlls), 'Tizen.NET4.0.0 reference assemblies required'
args = ['-nostdlib+', '-target:exe', '-langversion:7.3', '-optimize+', '-out:"'+str(dist/'torr_streaming.dll')+'"']
args += ['-r:"'+str(p)+'"' for p in dlls]
args += ['"'+str(ROOT/'host'/p)+'"' for p in ['Program.cs', 'AnonymousElf.cs']]
rsp = ROOT/'.build/host.rsp'
rsp.parent.mkdir(exist_ok=True)
rsp.write_text('\n'.join(args)+'\n')
subprocess.run([dotnet, str(csc), '@'+str(rsp)], check=True)
