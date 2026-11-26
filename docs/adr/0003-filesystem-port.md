# Filesystem port for future network drives

The app is local-only in v1, but the brief asks for an architecture ready for network drives later. All filesystem operations therefore go through an internal `FileSystem` port, with a single local adapter implemented now; core and UI code never call `os.*` directly. This keeps operations cancellable and asynchronous from the start and lets a future SFTP/WebDAV adapter land without touching the UI. The cost is a thin abstraction layer for operations that are currently trivial local calls.
