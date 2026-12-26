#!/bin/bash
# Сборка из исходников. Нужны Go 1.27+ и файл lithium.gguf рядом (его можно взять с сайта проекта).
set -e
sum=$(sha256sum lithium.gguf | cut -d' ' -f1)
go build -trimpath -ldflags "-s -w -X main.lithiumSHA=$sum" -o out/dofamin-linux .
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -tags lith -trimpath -ldflags "-s -w -H=windowsgui -X main.lithiumSHA=$sum" -o out/Dofamin.exe .
