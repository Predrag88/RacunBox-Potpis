#!/bin/sh
# Pravi ikonicu, podatke o verziji i manifest koje Go sam ugrađuje u .exe.
cd "$(dirname "$0")"
v=$(tr -d '\r\n' < ../../VERSION)
${WINDRES:-x86_64-w64-mingw32-windres} -c 65001 -DVER_COMMA="$(echo "$v" | tr . ,),0" -DVER_TEXT="\\\"$v\\\"" -i app.rc -o ../../rsrc_windows_amd64.syso
