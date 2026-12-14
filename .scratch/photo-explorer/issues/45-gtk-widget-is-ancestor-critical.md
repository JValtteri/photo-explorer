# 45: `gtk_widget_is_ancestor` critical near the end of smoke runs

**What to fix:** Some smoke runs log `ERROR gtk_widget_is_ancestor` (a GTK critical assertion) near the end. Builds from before ticket 43 log it too. It often means a focus or popover call on a widget that has been unparented or destroyed, such as a popover closing after its parent row was recycled, or focus being restored to a removed widget.

**Blocked by:** none.

**Status:** ready-for-agent

- [ ] Find the cause. A `G_DEBUG=fatal-criticals` run under gdb, or bisecting the smoke steps, shows which call it is. Write the cause here.
- [ ] Fix it, so that repeated smoke runs log no `gtk_widget_is_ancestor`.

## Comments
