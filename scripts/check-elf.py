#!/usr/bin/env python3
"""Reject TLS constructs unsupported by the ARM anonymous loader."""
import struct, sys
from pathlib import Path
b = Path(sys.argv[1]).read_bytes()
assert b[:7] == b'\x7fELF\x01\x01\x01', 'Expected little-endian ELF32'
h = struct.unpack_from('<16sHHIIIIIHHHHHH', b)
assert h[2] == 40, 'Expected ARM'
assert all(struct.unpack_from('<I', b, h[5]+i*h[9])[0] != 7 for i in range(h[10])), 'PT_TLS unsupported'
for i in range(h[12]):
    s = struct.unpack_from('<IIIIIIIIII', b, h[6]+i*h[11])
    if s[1] in (4, 9):
        for off in range(s[4], s[4]+s[5], s[9] or (12 if s[1] == 4 else 8)):
            assert struct.unpack_from('<I', b, off+4)[0] & 255 not in (13,17,18,19,90,91,92,93,104,105,106,107,108,109,110,111), 'ARM TLS relocation unsupported'
print('ARM ELF compatibility checks passed')
