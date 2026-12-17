# Third-party sources and licenses

The project preserves the licenses of its components. New port/host integration code is provided under GPL-3.0; this does not replace the original licenses of Go or the torrent engine.

| Component | Source | License / use |
| --- | --- | --- |
| TorrServer | https://github.com/YouROK/TorrServer commit4bfe69e8962cf01d8578aca57b2c16b8a5859603 | GPL-3.0; pinned base plus tracked server-overlay; `assets/icon.png` is its `logo.png` on a dark tile |
| Torrent engine | https://github.com/tsynik/torrent v1.2.34, based on https://github.com/anacrolix/torrent | MPL-2.0; complete modified local module and original license retained in torrent-engine-pipeline |
| ARM ELF loader | https://github.com/iqui27/nuvio-native-legacy, tizen-tpk/NuvioTpk40/Program40.cs | GPL-3.0; AnonymousElf.cs adapts the loader for this host |
| Go runtime/toolchain | https://go.dev/ Go1.25.7 | Go BSD-style license in licenses/Go-LICENSE.txt; tracked Tizen ARM TLS patch |
| Tizen.NET SDK reference assemblies | https://www.nuget.org/packages/Tizen.NET/4.0.0 | Build dependency; not redistributed here |
| Roslyn compiler | https://www.nuget.org/packages/Microsoft.Net.Compilers.Toolset/4.8.0 | Build dependency; not redistributed here |
| Zig | https://ziglang.org/ Zig0.14.1 | Build dependency; not redistributed here |
| Apps2Samsung CLI | https://github.com/Apps2Samsung/Apps2Samsung v3.3.1 | GPL-3.0; external tool for creating the Samsung certificate, signing and installing (docs/SIGNING.md); not bundled or redistributed |

Original copyright headers and module licenses are retained. Transitive Go dependencies are pinned in go.mod/go.sum and fetched by the Go toolchain. Their individual licenses continue to apply.

Lampa is an independent application: https://github.com/yumata/lampa. It is not bundled or modified by this repository. Samsung/Tizen names identify the target platform and do not imply endorsement.
