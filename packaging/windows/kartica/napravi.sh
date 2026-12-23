#!/bin/sh
# Pravi drajver za Chrome i Edge. Traži mingw i zlib za mingw.
cd "$(dirname "$0")" && mkdir -p ../../../bin &&
	x86_64-w64-mingw32-gcc -O2 -s -shared -static -Wall -Wextra -Werror -D_WIN32_WINNT=0x0A00 -DUNICODE \
		-Wl,--dynamicbase,--nxcompat,--high-entropy-va minidrajver.c ../../mac/kartica/kartica.c kartica.def \
		-lz -lwinscard -lcrypt32 -lbcrypt -ladvapi32 -o ../../../bin/racunbox-kartica.dll
