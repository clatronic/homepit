#!/bin/sh
# Builds flypad-remote.exe and the installer. Needs Go, go-winres (github.com/tc-hib/go-winres) and NSIS.
# Expects this folder as <release>/quellcode/installer, next to LIESMICH.md and LICENSE in <release>.
set -e
cd "$(dirname "$0")/.."
version=$(sed -n 's/^const version = "\(.*\)"$/\1/p' main.go)
go-winres make --arch amd64 --in winres/winres.json --out rsrc
# Where it looks for newer versions, see update.go. UPDATE_URL= builds one that never looks.
: "${UPDATE_URL=https://api.github.com/repos/clatronic/homepit/releases/latest}"
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "-s -w -H windowsgui -X main.updateURL=$UPDATE_URL" -o ../flypad-remote.exe .
(cd cockpitfenster && CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "-s -w -H windowsgui" -o ../../Cockpitfenster.exe .)
# The licences of Go and of all libraries in the two programs ask to be passed on.
root=$(cd .. && pwd)
{
	cat installer/inhalte.txt # content that is not under our own licence, such as the parts by FlyByWire
	printf '%s\n' "HomePit uses these libraries. Their licences:"
	{
		echo "Go $(go env GOROOT)"
		for dir in . cockpitfenster; do (cd $dir && GOOS=windows GOARCH=amd64 go list -deps -f '{{with .Module}}{{if not .Main}}{{.Path}} {{.Dir}}{{end}}{{end}}' .); done
	} | sort -u | while read -r name dir; do
		for f in "$dir"/LICENSE* "$dir"/LICENCE* "$dir"/COPYING* "$dir"/NOTICE*; do
			if [ -f "$f" ]; then printf '\n\n===== %s, %s =====\n\n' "$name" "$(basename "$f")"; cat "$f"; fi
		done
	done
} > "$root/LIZENZEN-DRITTER.txt"
go run ./installer/worte "$version" > installer/worte.nsh
makensis -V2 -INPUTCHARSET UTF8 -DVERSION="$version" -DOUT="$(cd ../.. && pwd)/homepit-setup-$version.exe" installer/installer.nsi
