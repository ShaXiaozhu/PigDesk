set -euo pipefail
mkdir -p out
go mod tidy
go test -race ./mesh
go vet ./...
go build -buildmode=c-shared -o out/libpigdesk.so ./native
if [ -f overlay/check.py ]; then python3 overlay/check.py; fi
