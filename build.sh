#!/bin/bash
# Сборка из исходников, нужен Go 1.27+. Модель приложение скачает само при первом запуске.
set -e; mkdir -p out; export CGO_ENABLED=0
go build -trimpath -ldflags "-s -w" -o out/dofamin-linux .
GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "-s -w -H=windowsgui" -o out/Dofamin.exe .
