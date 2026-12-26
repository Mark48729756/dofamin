#!/bin/sh
# Ставит Дофамина для текущего пользователя, без sudo.
set -e
cd "$(dirname "$0")"
[ "$(id -u)" = 0 ] && [ -z "$DOFAMIN_ROOT_OK" ] && { echo "Запусти без sudo: Дофамин ставится только для тебя."; exit 1; }
case "$(uname -m)" in x86_64) ;; aarch64|arm64) [ -f dofamin-arm64 ] && bin=dofamin-arm64 ;; *) echo "Нужен 64-битный Linux, а здесь $(uname -m)."; exit 1 ;; esac
data="${XDG_DATA_HOME:-$HOME/.local/share}"
if pkill -TERM -u "$(id -u)" -x dofamin 2>/dev/null; then echo "Закрыл старую версию."; sleep 1; fi
mkdir -p "$HOME/.local/bin" "$data/applications" "$data/icons/hicolor/scalable/apps" "$data/Dofamin"
install -m 755 "${bin:-dofamin}" "$HOME/.local/bin/dofamin.new" && mv -f "$HOME/.local/bin/dofamin.new" "$HOME/.local/bin/dofamin"
install -m 644 icon.svg "$data/icons/hicolor/scalable/apps/dofamin.svg"
if [ -f lithium.gguf ]; then install -m 600 lithium.gguf "$data/Dofamin/lithium.gguf"; fi
run="$HOME/.local/bin/dofamin"
case "$run" in *[!a-zA-Z0-9/._-]*) run="\"$run\"" ;; esac # KDE сверяет путь буквально, поэтому кавычки только при нужде
cat > "$data/applications/dofamin.desktop" <<END
[Desktop Entry]
Type=Application
Name=Дофамин
Comment=ИИ-помощник на твоём компьютере
Exec=$run
Icon=dofamin
Terminal=false
Categories=Utility;
StartupWMClass=chrome-127.0.0.1__app.html-Default
X-KDE-DBUS-Restricted-Interfaces=org.kde.KWin.ScreenShot2
END
update-desktop-database "$data/applications" 2>/dev/null || true
for k in kbuildsycoca6 kbuildsycoca5; do command -v $k >/dev/null && { $k >/dev/null 2>&1 || true; break; }; done
echo "Готово. Ищи «Дофамин» в меню программ или запусти: ~/.local/bin/dofamin"
if command -v nvidia-smi >/dev/null && nvidia-smi >/dev/null 2>&1; then echo "Драйвер NVIDIA работает."
else echo "Внимание: драйвер NVIDIA не найден. Дофамин запустится, но думать будет на процессоре, медленнее."; fi
ldconfig -p 2>/dev/null | grep -q libvulkan.so.1 || echo "Внимание: нет Vulkan. В Ubuntu и Mint он ставится так: sudo apt install libvulkan1"
