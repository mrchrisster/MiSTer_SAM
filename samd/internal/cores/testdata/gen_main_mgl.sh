#!/bin/bash
# Emit main's MGL for every generic core, using main's own tables and code.
source <(sed -n '/^function init_vars() {/,/^}/p;/^function init_data() {/,/^}/p' MiSTer_SAM_on.sh)
init_vars >/dev/null 2>&1; init_data >/dev/null 2>&1
for core in $(printf '%s\n' "${!MGL_CORE[@]}" | sort); do
  case "$core" in arcade|stv|ao486|x68k|mgls|amiga|amigacd32) continue;; esac
  for rompath in "/media/fat/games/X/Tom & Jerry <\"Best\">.${CORE_EXT[$core]%%,*}" "/media/usb0/games/X/a.zip/b.sgx"; do
    [[ "$rompath" == *.sgx && "$core" != tgfx16 ]] && continue
    local_index="${MGL_INDEX[${core}]}"
    if [ "${core}" == "tgfx16" ] && [[ "${rompath,,}" == *.sgx ]]; then local_index=1; fi
    mgl_path=$(printf '%s' "../../../../..${rompath}" | sed -e 's/&/\&amp;/g' -e 's/</\&lt;/g' -e 's/>/\&gt;/g' -e 's/"/\&quot;/g')
    echo "== ${core} ${rompath}"
    echo "<mistergamedescription>"
    echo "    <rbf>${CORE_PATH_RBF[${core}]}/${MGL_CORE[${core}]}</rbf>"
    [ -n "${MGL_SETNAME[${core}]}" ] && echo "    <setname>${MGL_SETNAME[${core}]}</setname>"
    echo "    <file delay=\"${MGL_DELAY[${core}]}\" type=\"${MGL_TYPE[${core}]}\" index=\"${local_index}\" path=\"${mgl_path}\"/>"
    echo "</mistergamedescription>"
  done
done
