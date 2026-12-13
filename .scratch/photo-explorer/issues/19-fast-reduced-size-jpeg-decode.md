# 19: Decode large embedded previews at reduced size

**What to build:** Cut the time to show a RAW Photo's embedded preview from about 1.2 s to well under 0.3 s for a 20 MP camera.

**Blocked by:** None.

**Status:** needs-triage

After tickets 12 and 13, rendering portrait.CR2 reads only 4.5 MB but still takes about 1.2 s, nearly all of it spent fully decoding the 5472x3648 embedded JPEG with Go's `image/jpeg`, which has no reduced-size decoding. A Pile preview of three such Photos takes about 3.6 s.

Options to evaluate:
- libjpeg-turbo through cgo with DCT scaling (`scale_num/scale_denom` 1/2–1/8): decodes straight to around the 2048 px target at a fraction of the cost. cgo is already required for LibRaw; it adds a packaging dependency (see 16).
- Choose the smallest candidate that still covers `maxEdge` instead of the largest (helps NEF/ARW/CR3, whose medium previews are close to 2048 px; does not help CR2).
- For Pile tiles, use the small IFD1 thumbnail when it covers the tile size.

- [ ] Measure the options on test-data CR2s and the CR3 fixture, and pick one.
- [ ] Rendering a 20 MP embedded preview at 2048 px takes under 0.3 s on the developer machine; output dimensions and orientation are unchanged.
- [ ] Builds without cgo or with `-tags ci` fall back to the current pure-Go path.
