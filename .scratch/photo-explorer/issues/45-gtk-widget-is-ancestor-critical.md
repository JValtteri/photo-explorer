# 45: `gtk_widget_is_ancestor` critical near the end of smoke runs

**What to fix:** Some smoke runs log `ERROR gtk_widget_is_ancestor` (a GTK critical assertion) near the end. Builds from before ticket 43 log it too. It often means a focus or popover call on a widget that has been unparented or destroyed, such as a popover closing after its parent row was recycled, or focus being restored to a removed widget.

**Blocked by:** none.

**Status:** done

- [x] Find the cause. A `G_DEBUG=fatal-criticals` run under gdb, or bisecting the smoke steps, shows which call it is. Write the cause here.
  - Cause: the smoke's Copy + Paste step opens the empty Folder `sub` while a list row has the keyboard focus. The splice destroys every row. An empty list cannot take the focus, so after the next paint GtkWindow moves the focus Tab-forward from the window (`maybe_unset_focus_and_default`), and it lands on a selectable value label in the preview. `gtk_label_grab_focus` (gtklabel.c:1726, GTK 4.18.6) keeps the old focus, the destroyed row, as `prev_focus`. Setting the new focus drops the window's last reference to that row, and then the label calls `gtk_widget_is_ancestor(prev_focus, label)` on the freed row. That is a GTK use-after-free. It is intermittent because it depends on when the frame clock paints.
- [x] Fix it, so that repeated smoke runs log no `gtk_widget_is_ancestor`.

## Comments

- Fixed in `showRows` (detail.go). Before a listing that leaves the list empty, `dropListFocus` clears the window focus if it is in the list, so no destroyed row is the focus widget and GTK's Tab-forward fallback never runs. Before the fix it reproduced in 1 of 3 plain smoke runs and in 2 gdb runs. After it, 12 smoke runs in a row passed with no critical.
- Follow-up: clearing the focus left no widget with focus in an empty Folder, which broke the keyboard there. `focusEmptyList` now gives the focus back to the empty list view in an idle callback, so Backspace, Alt+Up, Ctrl+L and typing keep working. The smoke now checks that the list view has the focus after it opens the empty Folder `sub`.
