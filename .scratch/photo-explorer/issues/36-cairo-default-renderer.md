# 36: Use the cairo renderer by default

**What to do:** With GTK 4.18's GPU renderer at fractional scale, the tops of letters are clipped. `GSK_RENDERER=cairo` fixes it, and the user confirmed it looks good. Set `GSK_RENDERER=cairo` at startup, before GTK initialises, unless the user has already set `GSK_RENDERER`.

**Blocked by:** 33

**Status:** done

- [x] The default is cairo, and a user-set `GSK_RENDERER` wins.
- [x] A unit test covers the env decision, and a code comment says why.
- [x] The MANUAL-CHECKS step about clipped text is updated.

## Comments

- Done. `rendererEnv` in `internal/gtkui/app.go` picks `cairo` unless `GSK_RENDERER` is already set (even empty); `Run` sets it before creating the GTK application, and its comment gives the fractional-scale clipping reason. `TestRendererEnv` in `pure_test.go` covers unset and user-set values. MANUAL-CHECKS step 16 now checks for crisp letter tops and notes how to override; the header note and step 45 mark the decision as made.
