#!/usr/bin/env bash
# Dodaje aplikaciju u meni, samo za trenutnog korisnika (bez sudo).
# ./install.sh --ukloni je briše (npr. pre instalacije .rpm ili .deb paketa).
set -euo pipefail
cd "$(dirname "$(readlink -f "$0")")"

data="${XDG_DATA_HOME:-$HOME/.local/share}"
if [[ "${1:-}" == --ukloni ]]; then
  rm -f "$HOME/.local/bin/racunbox-potpis" "$HOME/.local/bin/racunbox-karta" \
    "$data/icons/hicolor/512x512/apps/rs.racunbox.karta.png" \
    "$data/applications/rs.racunbox.karta.desktop" \
    "$data/applications/rs.racunbox.karta.fakture.desktop"
  echo "Uklonjeno."
  exit
fi
install -Dm755 bin/racunbox-potpis "$HOME/.local/bin/racunbox-potpis"
install -Dm644 assets/icon.png "$data/icons/hicolor/512x512/apps/rs.racunbox.karta.png"
mkdir -p "$data/applications"
cat > "$data/applications/rs.racunbox.karta.desktop" <<EOF
[Desktop Entry]
Type=Application
Name=RačunBox Potpis
Comment=Lična karta, ePorezi, eUprava i potpis PDF-a
Exec="$HOME/.local/bin/racunbox-potpis"
Icon=rs.racunbox.karta
Terminal=false
Categories=Utility;Office;
EOF
echo "Instalirano. U meniju potraži: RačunBox Potpis"
