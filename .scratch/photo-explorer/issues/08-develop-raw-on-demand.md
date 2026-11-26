# 08: Develop RAW on demand

**What to build:** An explicit action that replaces the embedded JPEG with a true RAW development for the focused Photo.

**Blocked by:** 07: Preview a single Photo.

**Status:** resolved

- [x] The preview panel offers an explicit Develop RAW action for a focused RAW Photo.
- [x] Development uses camera white balance, the camera colour matrix, sRGB output, correct orientation and half-size processing.
- [x] CR2, CR3, NEF, ARW, DNG, RAF, RW2, ORF and PEF Photos can be developed; JPEG, PNG, WebP and GIF Photos continue to use their normal previews.
- [x] A development failure leaves the placeholder or embedded preview visible and reports a non-modal status message.
- [x] Development options and success or failure behaviour are tested with representative RAW fixtures at the adapter seam, and the action is smoke-tested in the UI.

## Comments

- Added `internal/adapters/preview/raw`: a `core.Previewer` implementation using the verified `github.com/strawberryworks/go-libraw v0.3.0` binding with round-tripped `OutputParams` (avoids the LibRaw 0.21.4 zero crop-box error). Defaults are camera WB, camera colour matrix, sRGB, camera orientation (`UserFlip: -1`) and half size; the 8-bit bitmap is JPEG-encoded for core/UI. Wired through `preview.New(preview.WithDeveloper(raw.New()))` in `cmd/photo-explorer`, so the ticket 07 Develop RAW button now performs a real development.
- Adapter tests use the checked-in CC0 CR3 fixture: expected half-size output is 1703x1135 (LibRaw's own adjusted size for the 3584x2386 raw area, not the 1704x1136 embedded-preview dimensions in the research notes). Tests also prove each colour/WB option changes pixels, accept all nine RAW extensions by routing copies of the CR3 fixture through the adapter, reject ordinary image extensions, and check corrupt input, cancellation and failure preservation of the embedded preview via `core.PreviewPanel.Develop`. Only CR3 decoding is verified with a real fixture; the other eight formats are delegated to LibRaw without checked-in fixtures.
- `go.mod` now targets Go 1.26 as required by the binding. Real development needs cgo plus LibRaw 0.21+ discovery via `pkg-config`; `go build -tags ci` and non-cgo builds use `preview.ErrDevelopmentUnavailable` while embedded previews continue to work. README documents the shim and licensing caveat.
- Verified `go test ./...`, `go test -race ./...`, `go build ./...`, `go build -tags ci ./...`, `go vet ./...`, `go test -tags ci ./...` and a headless `go run ./cmd/photo-explorer -folder ...` smoke run. Fyne widget tests remain out of scope; the Develop action was smoke-checked through the core preview panel and headless shell.
