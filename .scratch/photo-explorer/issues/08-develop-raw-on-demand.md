# 08: Develop RAW on demand

**What to build:** An explicit action that replaces the embedded JPEG with a true RAW development for the focused Photo.

**Blocked by:** 07: Preview a single Photo.

**Status:** ready-for-agent

- [ ] The preview panel offers an explicit Develop RAW action for a focused RAW Photo.
- [ ] Development uses camera white balance, the camera colour matrix, sRGB output, correct orientation and half-size processing.
- [ ] CR2, CR3, NEF, ARW, DNG, RAF, RW2, ORF and PEF Photos can be developed; JPEG, PNG, WebP and GIF Photos continue to use their normal previews.
- [ ] A development failure leaves the placeholder or embedded preview visible and reports a non-modal status message.
- [ ] Development options and success or failure behaviour are tested with representative RAW fixtures at the adapter seam, and the action is smoke-tested in the UI.
