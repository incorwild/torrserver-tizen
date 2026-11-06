#!/bin/sh
set -eu
exec "${ZIG:-zig}" cc -target arm-linux-gnueabi.2.24 -mcpu=cortex_a9 -mfpu=vfpv3-d16 -mfloat-abi=softfp "$@"
