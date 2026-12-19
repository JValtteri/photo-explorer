# 57: Release Verify fails: folder-size test assumes a non-root user

**What to do:** Make `go test ./...` pass in the release job's Verify step after the move to the `debian:trixie` container (ticket 56).

**Status:** done

## Comments

- Diagnosis. GitHub Actions runs container steps as root. `TestGioFSFolderSizeSkipsLinksAndUnreadableFolders` creates a mode-0 folder holding a 6-byte `secret` and expects the folder-size scan to skip it. Root has CAP_DAC_OVERRIDE, so it lists the folder and counts the secret: 13 + 6 = 19 bytes, exactly the CI failure. The neighbouring `TestGioFSListPermissionDenied` already skips under root; this test did not account for euid.
- Feedback loop. `unshare -Ur go test ./internal/gtkui -run '^TestGioFSFolderSizeSkipsLinksAndUnreadableFolders$' -count=1` reproduces the exact 19-vs-13 failure locally in ~0.03 s, while the same command as uid 1000 passes. Temporarily growing the secret to 12 bytes produced 25 bytes (13 + 12), confirming the surplus is the locked folder's contents, not the `z:` symlink.
- Fix. Keep the test running under root so the GIO symlink assertion still gets CI coverage, but add the secret's length to the expected total when `os.Geteuid() == 0`. The fake-Filesystem core test `TestFolderSizeSkipsUnreadableChildFolders` continues to cover the skip logic without relying on OS permissions.
- Verification. The focused test and `go test ./...` pass both as uid 1000 and under `unshare -Ur`; `go vet ./...` is clean. The next CI run will confirm the container case.
