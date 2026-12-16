set -euo pipefail
mkdir -p out
go mod tidy
go test -race ./mesh
go vet ./...
go build -buildmode=c-shared -o out/libpigdesk.so ./native
if [ -f overlay/check.py ]; then python3 overlay/check.py; fi
python3 - <<'PY'
import ctypes as c, json
lib = c.CDLL('./out/libpigdesk.so')
lib.PigStatus.restype = c.c_void_p
lib.PigFree.argtypes = [c.c_void_p]
ptr = lib.PigStatus()
assert json.loads(c.string_at(ptr)) == {}
lib.PigFree(ptr)
assert lib.PigStart(b'relative', 0) == 0
assert lib.PigSelect(b'unknown') == 0
lib.PigStop()
print('FFI smoke test OK')
PY
rustc --edition=2021 --test overlay/presentation.rs -o out/paint-test
out/paint-test
