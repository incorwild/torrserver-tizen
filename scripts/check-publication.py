#!/usr/bin/env python3
"""Report file names/categories only; never echo suspected secret contents."""
import argparse, re, sys, zipfile
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
SKIP = {'.git', '.build', 'dist', '__pycache__', 'node_modules'}
PRIVATE = {'.p12', '.pfx', '.pem', '.key', '.cer', '.crt', '.wgt'}
PATTERNS = {
    'private PEM key': rb'-----BEGIN (?:RSA |EC |OPENSSH |ENCRYPTED )?PRIVATE KEY-----\s+[A-Za-z0-9+/=\r\n]{48,}-----END (?:RSA |EC |OPENSSH |ENCRYPTED )?PRIVATE KEY-----',
    'GitHub token': rb'(?:gh[pousr]_[A-Za-z0-9_]{20,}|github_pat_[A-Za-z0-9_]{30,})',
    'AWS access key ID': rb'AKIA[A-Z0-9]{16}',
    'Google API key': rb'AIza[0-9A-Za-z_-]{35}',
    'local home path': rb'(?:/Users/[A-Za-z0-9_.-]+/|C:\\Users\\[^\\\s]+\\)',
    'credential assignment': rb'(?i)(?:password|passwd|api_key|apikey|secret|access_token)\s*[:=]\s*[\"\']([A-Za-z0-9_+/=.-]{16,})[\"\']',
    'private tracker credential': rb'(?i)(?:passkey|authkey|torrent_pass)=[A-Za-z0-9]{16,}',
}

def findings(name, data):
    errors = []
    p = Path(name)
    if p.suffix.lower() in PRIVATE or p.name in {'profiles.xml', 'author-signature.xml', '.env'} or re.fullmatch(r'signature\d+\.xml', p.name):
        errors.append('private/signed/build artifact')
    for label, pattern in PATTERNS.items():
        matches = list(re.finditer(pattern, data))
        if label == 'credential assignment':
            # React prop-types uses this public protocol sentinel, not a key.
            matches = [m for m in matches if m.group(1) != b'SECRET_DO_NOT_PASS_THIS_OR_YOU_WILL_BE_FIRED']
        if matches:
            errors.append(label)
    return [(name, label) for label in errors]

def main():
    parser = argparse.ArgumentParser()
    parser.add_argument('--package', type=Path, help='Also inspect entries of an unsigned WGT')
    args = parser.parse_args()
    errors, count = [], 0
    for path in sorted(ROOT.rglob('*')):
        rel = path.relative_to(ROOT)
        if not path.is_file() or any(part in SKIP for part in rel.parts):
            continue
        count += 1
        errors.extend(findings(str(rel), path.read_bytes()))
    if args.package:
        with zipfile.ZipFile(args.package) as z:
            for member in z.infolist():
                if not member.is_dir():
                    count += 1
                    errors.extend(findings('package/'+member.filename, z.read(member)))
    for name, label in errors:
        print(name+': '+label+' (value redacted)')
    print(str(count)+' files checked; '+str(len(errors))+' findings')
    return 1 if errors else 0

if __name__ == '__main__':
    sys.exit(main())
