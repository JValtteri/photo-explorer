# GTK4 prototype: manual checks (ticket 17)

The prototype is its own Go module, so the main module's `go build ./...` and `go test ./...` never build it. It needs the GTK 4 and GLib dev packages, which are already installed here. gotk4 v0.3.1 is pinned because v0.4.x needs GLib 2.86, and this machine has 2.84. The first build compiles all of gotk4 and takes about 10 minutes, mostly one serial C compile of the GTK bindings. Later builds take about 5 seconds.

Each run prints `drop:`, `paste:`, `clipboard formats:` and `status:` lines on stdout. Keep the terminal visible: these lines show what the app saw.

1. **Build and smoke test.**
   ```sh
   cd prototypes/gotk4
   export PKG_CONFIG_PATH=$PWD/pkgconfig   # or: sudo apt install libgirepository1.0-dev
   go test . && go build -o gotk4-proto .
   ./gotk4-proto -smoke ~/Pictures          # any Folder with 3+ Entries
   ```
   Pass: the tests print `ok`. The smoke run briefly shows a window and then prints `SMOKE PASS`.

2. **Make a scratch Folder.** Run `mkdir -p ~/pe-proto/{in,out}; touch ~/pe-proto/{a,b,c}.jpg; ./gotk4-proto ~/pe-proto`. Keep it out of `/tmp`: GIO refuses to trash on tmpfs ("system internal mounts").

3. **Sorting and multi-selection.** Click the Name, Size and Modified headers. Then Ctrl-click two rows, and Shift-click to select a range.
   Pass: an arrow shows on the clicked header and the rows re-order. Folders stay first, as in the Fyne app, because core does the sorting. Ctrl and Shift selection behave as in Dolphin or Nautilus, and the selection survives a re-sort.

4. **Internal move.** Select `a.jpg` and `b.jpg`, then drag them onto the `in/` row.
   Pass: both Files vanish from the list. Double-click `in/` and they are there. Backspace goes up.

5. **Internal Ctrl-copy.** Drag `c.jpg` onto `out/` while holding Ctrl.
   Pass: `c.jpg` stays in the list and a copy appears in `out/`. The `drop:` log line shows `action=Copy`; a move shows `action=Move`. The action comes from the `offered=` actions, not from reading Ctrl. While dragging, the Folder row under the pointer is highlighted. Also check that the terminal shows no `gtk_drop_target` criticals.

6. **Drop in from Dolphin or Nautilus.** Drag a File from Dolphin onto empty space in the prototype, and again onto a Folder row.
   Pass: the File is **copied**, not moved: it is still in Dolphin. It lands in the current Folder or in the Folder you dropped on.

7. **Drag out to Dolphin or Nautilus.** Select one or more Entries and drag them into a Dolphin window.
   Pass: Dolphin shows its Copy/Move/Link menu, or copies the Files. Pick Move, and after the drag ends the prototype refreshes and the Files are gone.

8. **Clipboard, other app to prototype.** In Dolphin, Ctrl+C a File, then focus the prototype's list and press Ctrl+V (or the Paste button). Repeat with Ctrl+X in Dolphin.
   Pass: the copy is pasted and the original stays in Dolphin. After the cut, the original is gone from Dolphin's Folder. The log line `clipboard formats:` shows what Dolphin offered.

9. **Clipboard, prototype to other app.** Select Entries in the prototype, press Ctrl+C, then paste in Dolphin. Repeat with Ctrl+X.
   Pass: Dolphin pastes copies. After Ctrl+X, Dolphin moves the Files (KDE reads `application/x-kde-cutselection`). If Nautilus is installed, repeat with it (it reads `x-special/gnome-copied-files`).

10. **Trash.** Select an Entry and press Delete (or the Trash button).
    Pass: the Entry disappears from the list and shows up in Dolphin's `trash:/` with Restore available. Restore puts it back.

11. **GVfs location.** Type `sftp://user@host/some/folder` (or `davs://host/path`) in the location bar and press Enter. Alternatively, start with that URI as the argument.
    Pass: a GTK password dialog appears if the location is not mounted yet. Then the remote Folder lists, and sorting and double-click navigation work. Optionally, copy a File into it with Ctrl+C / Ctrl+V and trash a remote File (many sftp servers have no trash, which is reported in the status line).

12. **Look and feel (subjective).** Try fonts, dark mode (`GTK_THEME=Adwaita:dark ./gotk4-proto`), HiDPI scaling, and scrolling a Folder of 5,000+ Files.
    Pass: the window looks at home on your desktop and scrolling stays smooth.

When you are done, record which steps passed in the ticket's Comments, tick the boxes, and choose between the two outcomes in the recommendation.
