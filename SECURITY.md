# Keys and diagnostic data

This repository does not contain signing certificates, private keys, Samsung credentials, DUIDs, personal signed widgets or access tokens. Generate your own signing profile in Samsung Certificate Manager. Keep it outside Git; never upload it to an issue or pull request.

Run `python3 scripts/check-publication.py` before committing, and add `--package dist/TorrServer-Tizen-ARM-1.5.0-unsigned.wgt` to inspect the unsigned release archive. The check is a guard against common accidental leaks; it cannot prove that every possible secret is absent. It recognizes the public React prop-types protocol sentinel as a non-credential. Review the staged diff too. `.gitignore` excludes private signing formats, local environment files, logs, SDK/build output and WGT files.

The pinned upstream frontend contains a Firebase analytics key and SDK initialization. `prepare.py` removes those three script blocks before building embedded frontend assets; the public package does not include that analytics integration.

The API and diagnostic services are intended for a trusted local network. Diagnostics18091/18092 have no separate authentication and may contain file names and network addresses. Do not forward these ports to the internet. Enable the upstream TorrServer authentication options if needed for your LAN; configuring them is separate from Samsung package signing.

When reporting a defect, redact serial numbers, DUIDs, private tracker passkeys, authentication headers and personal network information. If a real credential is ever committed, revoke/rotate it as well as removing it from history.
