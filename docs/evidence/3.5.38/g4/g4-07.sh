set -o pipefail
TASK=docs/3.5.38-3.5.39-unattended-delivery-taskbook-R0.11.md
VER=${VER:-3.5.38}; EVD=docs/evidence/$VER/g4; mkdir -p "$EVD"
awk -F'|' '/^\| T38-[0-9][0-9] /{gsub(/[ `]/,"",$2); gsub(/[ `]/,"",$3); print $2"\t"$3}' "$TASK" > "$EVD/named-38.tsv"
awk -F'|' '/^\| T39-[0-9][0-9] /{gsub(/[ `]/,"",$2); gsub(/[ `]/,"",$3); print $2"\t"$3}' "$TASK" > "$EVD/named-39.tsv"
n38=$(cut -f2 "$EVD/named-38.tsv" | sort -u | wc -l); n39=$(cut -f2 "$EVD/named-39.tsv" | sort -u | wc -l)
test "$n38" -eq 24 && test "$n39" -eq 27 && test $((n38+n39)) -eq 51 || { echo "FAIL named-count n38=$n38 n39=$n39"; exit 1; }
"$GO" test -list '^Test' ./... 2>/dev/null | grep '^Test' | sort -u > "$EVD/test-names.txt"
cut -f2 "$EVD/named-38.tsv" | sort -u > "$EVD/named-38.names.txt"
cut -f2 "$EVD/named-39.tsv" | sort -u > "$EVD/named-39.names.txt"
comm -23 "$EVD/named-38.names.txt" "$EVD/test-names.txt" > "$EVD/missing-38.txt"
if [ -s "$EVD/missing-38.txt" ]; then echo "FAIL missing-38"; cat "$EVD/missing-38.txt"; exit 1; fi
if [ "$VER" = "3.5.39" ]; then
  comm -23 "$EVD/named-39.names.txt" "$EVD/test-names.txt" > "$EVD/missing-39.txt"
  if [ -s "$EVD/missing-39.txt" ]; then echo "FAIL missing-39"; cat "$EVD/missing-39.txt"; exit 1; fi
fi
echo "OK named n38=$n38 n39=$n39"
