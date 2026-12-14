# 32: GIO adapter — show setuid/setgid/sticky in Permissions

**What to fix:** The prototype's GIO FileSystem adapter (`prototypes/gotk4/giofs.go`) builds Permissions without the setuid, setgid and sticky bits, so `/tmp` shows `drwxrwxrwx` where the Fyne UI (local adapter) shows `dtrwxrwxrwx` (user story 30). Found in ticket 30's parity review.

**Blocked by:** none.

**Status:** ready-for-agent

- [ ] Permissions from the GIO adapter match the local adapter's text for the same file, including special bits (read `unix::mode`).
- [ ] A unit test compares both adapters on a file and a sticky folder.

## Comments
