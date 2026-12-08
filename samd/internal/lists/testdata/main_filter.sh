#!/bin/bash
# main's filter_list steps (MiSTer_SAM_on.sh), copied command for command,
# reading the list on stdin. One deliberate difference: the ratings step
# filters the working file, where main filters the session list and then
# overwrites it (so on main the ratings never take effect).
# Env: PATHFILTER DISC ARCADE ARCADEORIENT DUPE CATEX USEREX RATING RATED EXCLUDE BLACKLIST
set -u
tmpfile=$(mktemp); trap 'rm -f "$tmpfile" "$tmpfile.filtered"' EXIT
cat > "$tmpfile"
if [ -n "${PATHFILTER}" ]; then
    grep -F "${PATHFILTER}" "${tmpfile}" > "${tmpfile}.filtered" && mv -f "${tmpfile}.filtered" "${tmpfile}"
fi
if [ "$DISC" = 1 ]; then
    grep -vi "\.zip" "${tmpfile}" > "${tmpfile}.filtered" && mv -f "${tmpfile}.filtered" "${tmpfile}" || true
fi
if [ "$ARCADE" = 1 ] && [ -n "${ARCADEORIENT}" ]; then
    grep -Fi "${ARCADEORIENT}" "${tmpfile}" > "${tmpfile}.filtered"
    if [ -s "${tmpfile}.filtered" ]; then mv -f "${tmpfile}.filtered" "${tmpfile}"; fi
fi
if [ "$DUPE" = "strict" ]; then
    awk -F'/' '
    {
        full = $0; lowpath = tolower(full)
        if ( lowpath ~ /\/[^\/]*(hack|beta|proto)[^\/]*\// ) next
        fname = $NF; if ( tolower(fname) ~ /\([^)]*(hack|beta|proto)[^)]*\)/ ) next
        name = fname; sub(/\.[^.]+$/, "", name); sub(/\s*\(.*/, "", name)
        sub(/^([0-9]{4}(-[0-9]{2}(-[0-9]{2})?)?|[0-9]+)[^[:alnum:]]*/, "", name)
        key = tolower(name); gsub(/^[ \t]+|[ \t]+$/, "", key)
        if (!seen[key]++) print full
    }' "${tmpfile}" > "${tmpfile}.filtered" && mv -f "${tmpfile}.filtered" "${tmpfile}"
else
    awk -F'/' '!seen[$NF]++' "${tmpfile}" > "${tmpfile}.filtered" && mv -f "${tmpfile}.filtered" "${tmpfile}"
fi
if [ -s "$CATEX" ]; then
    awk 'FNR==NR{a[$0];next} !($0 in a)' "$CATEX" "${tmpfile}" > "${tmpfile}.filtered" && mv -f "${tmpfile}.filtered" "${tmpfile}"
fi
if [ -f "$USEREX" ]; then
    awk -v EXCL="$USEREX" 'BEGIN{while(getline line<EXCL){raw[line]=1;name=line;sub(/\.[^.]*$/,"",name);sub(/^.*\//,"",name);names[name]=1}close(EXCL)}{file=$0;base=file;sub(/\.[^.]*$/,"",base);sub(/^.*\//,"",base);if(file in raw||base in names)next;print}' \
    "${tmpfile}" > "${tmpfile}.filtered" && mv -f "${tmpfile}.filtered" "${tmpfile}"
fi
if [ "$RATING" = kids ]; then
    fgrep -f "$RATED" "${tmpfile}" | awk -F "/" '{split($NF,a," \\("); if (!seen[a[1]]++) print $0}' > "${tmpfile}.filtered"; mv -f "${tmpfile}.filtered" "${tmpfile}"
elif [ "$RATING" = mature ]; then
    mapfile -t rated_list <"$RATED"; : > "${tmpfile}.filtered"; declare -A seen
    readarray -t games < "$tmpfile"
    for line in "${games[@]}"; do
        name="${line##*/}"; name="${name%.*}"; name_lc="${name,,}"
        for entry in "${rated_list[@]}"; do
            entry_lc="${entry,,}"
            if [[ "$name_lc" == *"$entry_lc"* ]]; then
                if [[ -z "${seen[$name_lc]:-}" ]]; then seen[$name_lc]=1; printf '%s\n' "$line" >> "${tmpfile}.filtered"; fi
                break
            fi
        done
    done
    mv -f "${tmpfile}.filtered" "${tmpfile}"
fi
for e in $EXCLUDE; do
    grep -viw "$e" "${tmpfile}" > "${tmpfile}.filtered" && mv -f "${tmpfile}.filtered" "${tmpfile}" || true
done
if [ -f "$BLACKLIST" ]; then
    awk "BEGIN{while(getline<\"$BLACKLIST\"){a[\$0]=1}} {gamelistfile=\$0;sub(/\\.[^.]*\$/,\"\",gamelistfile);sub(/^.*\\//,\"\",gamelistfile);if(!(gamelistfile in a))print}" \
    "${tmpfile}" > "${tmpfile}.filtered"
    if [ -s "${tmpfile}.filtered" ]; then mv -f "${tmpfile}.filtered" "${tmpfile}"; fi
fi
cat "$tmpfile"
