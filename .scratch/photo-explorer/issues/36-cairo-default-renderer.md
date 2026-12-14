# 36: Use the cairo renderer by default

**What to do:** With GTK 4.18's GPU renderer at fractional scale, the tops of letters are clipped. `GSK_RENDERER=cairo` fixes it, and the user confirmed it looks good. Set `GSK_RENDERER=cairo` at startup, before GTK initialises, unless the user has already set `GSK_RENDERER`.

**Blocked by:** 33

**Status:** ready-for-agent

- [ ] The default is cairo, and a user-set `GSK_RENDERER` wins.
- [ ] A unit test covers the env decision, and a code comment says why.
- [ ] The MANUAL-CHECKS step about clipped text is updated.

## Comments
