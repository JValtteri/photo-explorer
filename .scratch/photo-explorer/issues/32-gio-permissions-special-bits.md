# 32: GIO adapter — show setuid/setgid/sticky in Permissions

**What to fix:** The prototype's GIO FileSystem adapter (`prototypes/gotk4/giofs.go`) builds Permissions without the setuid, setgid and sticky bits, so `/tmp` shows `drwxrwxrwx` where the Fyne UI (local adapter) shows `dtrwxrwxrwx` (user story 30). Found in ticket 30's parity review.

**Blocked by:** none.

**Status:** done

- [x] Permissions from the GIO adapter match the local adapter's text for the same file, including special bits (read `unix::mode`).
- [x] A unit test compares both adapters on a file and a sticky folder.

## Comments

- Fixed: `modeString` now converts the raw `unix::mode` (type bits plus setuid/setgid/sticky) to an `fs.FileMode` the way `os.Stat` does and formats it with `FileMode.String`, the same as the local adapter (which has no exported formatter, so nothing outside the prototype changed). `TestGioFSPermissionsMatchLocal` checks a setgid file and a sticky folder through Stat and List against `localfs`. `TestModeString` covers sticky and setuid+setgid. Note: Go drops the leading `-` for regular files with special bits (`grw-r--r--`); both adapters agree on that. `go.mod` gains `golang.org/x/sys` (indirect) because the test imports `localfs`.
