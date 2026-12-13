# 11: Random-access reads through the FileSystem port

**What to build:** Let preview and metadata adapters read only the bytes they need from a File, instead of reading whole RAW Photos into memory.

**Blocked by:** None.

**Status:** ready-for-agent

Today `FileSystem.Open` returns an `io.ReadCloser`, so `preview.readPhoto` reads up to 64 MiB and `metadata.readFilePrefix` reads up to 8 MiB of every Photo. On a Folder of 50 MB RAW files this costs memory and time, and over a future network adapter it would cost bandwidth.

- [ ] The `FileSystem` port offers random access to an Entry's content (for example an `OpenRandom` returning `io.ReaderAt` + size + `Close`, or `Open` returning a type that also implements `io.ReaderAt`). The shape works for local files, SFTP, and WebDAV with HTTP Range requests.
- [ ] The local adapter implements it with `*os.File`; the in-memory fake in core tests implements it too.
- [ ] The metadata adapter reads the EXIF/TIFF/ISOBMFF structures by offset rather than reading a fixed prefix; CR3 `moov` parsing keeps working.
- [ ] The existing adapter fixture tests still pass, and a test proves a large File is not read in full to extract metadata (for example a fake that counts bytes read).
- [ ] `ports.go` documents which reads a network adapter must support efficiently.
