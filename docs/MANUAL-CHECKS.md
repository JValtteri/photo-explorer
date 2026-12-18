# GTK4 UI: manual checks (tickets 17, 21–27, 29, 30, 33)

These steps were written for the GTK4 prototype. Since ticket 33 the GTK4 UI is the app's UI: it lives in `internal/gtkui/` and `cmd/photo-explorer` launches it. "The prototype" below means that app. The old Fyne UI was removed in ticket 34; steps below that compared against it now only check the GTK4 app. Run the commands from the repository root.

**Human-checked so far** (ticket 17, KDE Plasma Wayland, GTK 4.18.6): steps 5, 6, 7 and 10 passed. Step 11 failed only because `gvfs-backends` was not installed; retest it with GVfs installed. The clipped text tops in step 16 were seen; the user then chose the cairo default (ticket 36). **Every other step (1–4, 8, 9, 11–45) is still unchecked by a human.** Ticket 30's Comments map each spec user story to these steps.

The GTK4 UI is part of the main module, so `go build ./...` and `go test ./...` build it. It needs the GTK 4 and GLib dev packages (`libgtk-4-dev`). gotk4 v0.3.1 is pinned because v0.4.x needs GLib 2.86, and this machine has 2.84. gotk4 v0.3.1 asks pkg-config for `gobject-introspection-1.0`, which `build/pkgconfig/` shims: put it on `PKG_CONFIG_PATH` (or install `libgirepository1.0-dev`). The first build compiles all of gotk4 and takes about 10 minutes, mostly one serial C compile of the GTK bindings. Later builds take about 5 seconds.

Since ticket 23 the prototype reads Photo metadata through `internal/adapters/metadata`, whose cgo build links LibRaw like the main app. A cold build needs the LibRaw headers (`sudo apt install libraw-dev`, or the same `PKG_CONFIG_PATH` you use for the main module). Without them, build with `go build -tags ci -o photo-explorer ./cmd/photo-explorer`: metadata then comes from standard EXIF only (still enough for Canon CR2 and JPEG). Preferences (columns, widths, sort) are read from and saved to the XDG `preferences.json`; the window size and the folder tree's state go to `~/.config/photo-explorer/gtk4-window.json`, which only the prototype uses. `-smoke` uses a throwaway config (and cache) directory instead.

Each run prints `drop:`, `paste:`, `clipboard formats:` and `status:` lines on stdout (`status:` lines echo the message on the left of the status bar). Keep the terminal visible: these lines show what the app saw.

1. **Build and smoke test.**
   ```sh
   export PKG_CONFIG_PATH=$PWD/build/pkgconfig   # or: sudo apt install libgirepository1.0-dev
   go test ./... && go build -o photo-explorer ./cmd/photo-explorer
   ./photo-explorer -smoke                        # opens the project checkout
   ```
   Pass: the tests print `ok`. The start Folder can also be given as `-folder <Folder>`; without either, the saved start Folder (or home) opens. A `-smoke` run with no start Folder opens the project checkout (the Folder with go.mod) when the binary or the working directory is inside one, else the saved start Folder (or home): a smoke run never writes to its start Folder, and the checkout is smaller and static, so the run settles faster. The checks that need Photos in the start Folder (grid thumbnails, preview image, `portrait.CR2` orientation) skip on a Folder without them; run `-smoke test-data/` for that coverage. The smoke run briefly shows a window and then prints `SMOKE PASS`. With a child Folder in the start Folder, the smoke log also shows `open Folder`, `back`, `forward` and `up` steps; otherwise `navigation skipped`. The `columns` and `sort` lines check that the columns match core's profile (fields, order, widths, numeric alignment, blank fields) after every navigation, the ascending → descending → default header cycle and its arrow, the column chooser (show, move, hide), a header drag, a debounced width save, that a second Explorer on the same config sees the sort, fields and widths, that background Photo metadata has reached every row (each smoke step waits for it), and that a refresh updates rows in place. Run it once on a Folder with Photos (`test-data/`) and once on a Regular Folder. The `tree` lines check that the folder tree selects the current Folder, that selecting a child row navigates, drop hit-testing on tree rows, that empty Folders have no expander, and the tree toggle. The `preview` lines check that the panel opens at the stored width, that a quickly replaced selection shows only the newest render, a Photo's image (upright for `portrait.CR2`) and fields, Develop RAW (or its failure keeping the embedded preview), the placeholder, a Pile preview with "multiple selected" fields, collapse/restore, and that a dragged width is saved. The `prefs` lines (ticket 26) check that Ctrl+, opens a non-modal preferences window on the page of the Folder in view, that on each of the four pages showing, moving and hiding a field and Restore defaults change core and the stored configuration and, for the profiles in view, the columns or the preview fields at once, and that the menu item reopens the window. The ticket 27 lines check that Tab cycles tree → list → preview and skips a hidden tree, type-ahead find, that the window state is saved and read back, the app icon and title, that a cancelled navigation and a preview's own status message leave the status bar alone, and (with a RAW in the Folder) that adding a preview field to a developed RAW updates the field list without rendering again. The ops lines (ticket 25) run in a throwaway Folder made under `$TMPDIR`, never in the start Folder: the context menu on empty space, on a row and on a multi-selection (selection and greyed-out items), New Folder and New File through the name popover, an invalid name reported in the status bar, Rename, Copy/Cut then Paste into a child Folder with the new Entries selected, Ctrl+A, Open, and Delete. Run it with `TMPDIR` on a tmpfs (for example `TMPDIR=/dev/shm ./photo-explorer -smoke …`) so the trash is unavailable: the smoke run then cancels and then accepts the permanent-delete confirmation. Elsewhere the Delete step is skipped, so nothing lands in your trash. Without real key presses the compositor gives the popovers no keyboard focus and may drop the clipboard; the smoke log says so where it then checks less (stem selection) or pastes the copied URIs directly.

2. **Make a scratch Folder.** Run `mkdir -p ~/pe-proto/{in,out}; touch ~/pe-proto/{a,b,c}.jpg; ./photo-explorer ~/pe-proto`. Keep it out of `/tmp`: GIO refuses to trash on tmpfs ("system internal mounts").

3. **Sorting and multi-selection.** Click the Name header three times, then the Size and Modified headers. Then Ctrl-click two rows, and Shift-click to select a range.
   Pass: Name goes ascending (arrow up), descending (arrow down), then back to the default order with no arrow; each click re-orders the rows. Folders stay first because core does the sorting. Ctrl and Shift selection behave as in Dolphin or Nautilus, and the selection survives a re-sort.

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

11. **GVfs location.** Press Ctrl+L, type `sftp://user@host/some/folder` (or `davs://host/path`) and press Enter. Alternatively, start with that URI as the argument.
    Pass: a GTK password dialog appears if the location is not mounted yet. Then the remote Folder lists, the first breadcrumb shows `sftp://user@host`, and sorting and double-click navigation work. Optionally, copy a File into it with Ctrl+C / Ctrl+V and trash a remote File (many sftp servers have no trash, which is reported in the status line). Then, while a remote Folder with many Photos is still filling in metadata, press Ctrl+L and open a local Folder (ticket 31): the local Folder lists at once, nothing from the remote Folder appears in the list, tree or status bar, and network activity to the host stops soon after.

12. **Toolbar and history (ticket 21).** In `~/pe-proto`, double-click `in/`, then use the Back, Forward and Up toolbar buttons, then Alt+Left, Alt+Right, Alt+Up and Backspace.
    Pass: Back and Forward are greyed out when there is no history in that direction, and Up is greyed out at `/`. Backspace and Alt+Up go to the parent. Each step updates the breadcrumbs and the window title.

13. **Breadcrumbs and location field (ticket 21).** Click a middle breadcrumb (for example your home Folder's name). Then click the empty space to the right of the last breadcrumb, type a path and press Enter. Press Ctrl+L, then Escape.
    Pass: the crumb click opens that Folder and Back returns. Clicking empty space or Ctrl+L shows an editable field with the current location, all selected so typing replaces it; Enter opens the typed path and returns to breadcrumbs, Escape returns without navigating, and clicking into the list also returns. Drag a File across the toolbar while the breadcrumbs show: the terminal shows no `gtk_drop_target_async` criticals.

14. **Icons and opening Files (ticket 21).** Look at the Name column in a Folder with Photos, RAW files, text files, PDFs and Folders. Double-click a JPEG, then select a text File and press Enter.
    Pass: each row shows an icon from your desktop icon theme (Breeze on KDE): a folder icon for Folders and a type icon for Files, as in Dolphin. The JPEG opens in your default image viewer and the text File in your default editor. A File type with no default application shows an error at the bottom left (or the desktop's "open with" chooser).

15. **Status bar (ticket 21).** Open a large Folder (your home Folder), then select one File, then several Entries with Ctrl-click, then Ctrl-click the selected rows until none is selected.
    Pass: the bottom right shows `N Entries, calculating…` until the background size scan ends, then `N Entries, <size>`. With a selection it shows `N selected, <size>`. Leaving a Folder before its scan ends and coming back later may show `—`. The text changes without freezing the window.

16. **Row height and text (ticket 21).** Compare the rows with Dolphin.
    Pass: rows have some padding above and below the text. Text is not cut off at the top: the tops of letters such as T, F, E and B are crisp, also at a fractional scale (for example 115 % on KDE Plasma Wayland). The app sets `GSK_RENDERER=cairo` when the variable is unset (ticket 36), because GTK 4.18's default GPU renderer clips these tops at fractional scales. A `GSK_RENDERER` you set yourself wins: `GSK_RENDERER=ngl ./photo-explorer` should show the faint, clipped tops again.

17. **Look and feel (subjective).** Try fonts, dark mode (`GTK_THEME=Adwaita:dark ./photo-explorer`), HiDPI scaling, and scrolling a Folder of 5,000+ Files.
    Pass: the window looks at home on your desktop and scrolling stays smooth.

18. **Folder tree (ticket 22).** Start in `~/pe-proto`. Look at the tree on the left, expand `/` and a few Folders, then click a tree row. Navigate with a breadcrumb, Back, Forward, Up and a double-click on `in/`.
    Pass: the roots are Home and `/`, with folder icons and expanders. Folders without child Folders lose their expander a moment after they show. Clicking a row opens that Folder. After every navigation the tree expands to the current Folder and selects it. Expanded Folders stay expanded while you navigate. For a GVfs location (step 11) the only root is the mount, named like `sftp://user@host`.

19. **Tree toggle (ticket 22).** Drag the divider to make the tree wider, then press F9 twice, then click the tree button at the left of the toolbar twice.
    Pass: the tree hides and comes back at the width you set, and the toolbar button shows the tree's state. Since ticket 27 the tree's visibility and width survive a restart (step 37).

20. **Drop on the tree (ticket 22).** In `~/pe-proto`, drag `a.jpg` onto the tree row of `out/`. Then drag `b.jpg` onto a tree row with Ctrl held. Then drag a File from Dolphin onto a tree row.
    Pass: the row under the pointer is highlighted during the drag. The first drop moves the File; the Ctrl drop and the drop from Dolphin copy it. The `drop:` log line names the tree Folder. Dropping on empty tree space is refused. The terminal shows no `gtk_drop_target` criticals, and a Folder that gets its first child Folder from a drop gains an expander.

21. **Profile columns (ticket 23).** Open a Folder with Photos (for example `test-data/`), then `~/pe-proto`.
    Pass: the Photo Folder shows Name, Type, Size, Date Taken, Camera, Exposure Time, ISO, Aperture and Resolution (or your saved Photo profile); `~/pe-proto` shows the Regular Folder columns. Size, ISO, Aperture, Exposure Time, Focal Length and Resolution are right-aligned. Folders and non-Photos show blank Photo fields, never `0`.

22. **Column chooser and reordering (ticket 23).** Right-click any column header. Tick a hidden field, untick a shown one, and use the up/down arrows. Close the popover, then drag a column header sideways onto another position. Right-click a row too.
    Pass: the popover lists the shown fields first, in column order, and the change shows in the list at once. The last shown field cannot be unticked. A header drag moves the column, and the chooser (opened again) shows the new order. Right-clicking a row does not open the chooser. The change applies only to the profile in view: the other Folder kind keeps its columns.

23. **Widths and persistence (ticket 23).** Drag a column border to resize it, set a non-default sort, then close and restart the prototype on the same Folder.
    Pass: the prototype comes back with the same columns, widths and sort arrow. Resizing does not stutter (the width is saved half a second after you stop).

24. **Refresh keeps your place (ticket 23).** In a Folder with more Entries than fit, scroll down, select two rows and press F5.
    Pass: the selection and scroll position stay.

25. **Preview panel (ticket 24).** Open `test-data/`. Click `portrait.CR2`, then `landscape.CR2`, then hold the Down arrow to run through the list, then select a Folder and a text File.
    Pass: the right-hand panel shows each Photo scaled to fit, upright, with Date Taken, Camera, Lens, Exposure Time, ISO, Aperture and Resolution below it (Size, Created, Modified, Owner for a Regular Folder). Holding Down never freezes the list, and the panel ends on the row you stopped at, never an earlier one. A Folder or a File without a preview shows "No preview available".

26. **Develop RAW (ticket 24).** Select a CR2 and click Develop RAW. Then select a JPEG.
    Pass: the panel says "Developing RAW…" while the list stays usable, then shows the LibRaw rendering (often slightly different colours) and the button greys out. The button is greyed out for JPEGs, Folders and multi-selections. In a build without LibRaw (`-tags ci`) the embedded preview stays and a status message explains the failure.

27. **Pile preview (ticket 24).** Ctrl-click two CR2s and a Folder, then press Ctrl+A in a Folder with many Entries.
    Pass: a "Pile preview — N Entries" grid shows at most three decoded Photos and icons for everything else. Fields where the selected Entries differ read "multiple selected" (greyed); fields they share show the shared value.

28. **Collapse, width and restart (ticket 24).** Drag the divider left of the panel, press F11 twice, click the image button at the right end of the toolbar twice, resize the window, then quit with the panel hidden and restart.
    Pass: the panel hides and comes back at the width you dragged; resizing the window changes the list, not the panel. After the restart the panel is still hidden; showing it restores the width. The width is limited to 200–640 pixels by core.

29. **Preview on a GVfs location (ticket 24).** Open an `sftp://` or `smb://` Folder with Photos (step 11) and select a Photo.
    Pass: the preview loads (slower than local) and the window stays responsive while it does.

30. **Context menu (ticket 25).** In `~/pe-proto`, right-click empty space below the rows, then right-click `a.jpg`, then Ctrl-click `b.jpg` and right-click it. Right-click a column header too.
    Pass: on empty space the selection clears and only New Folder, New File and (if the clipboard holds Files) Paste are available. On `a.jpg` the row gets selected first and everything except Paste-without-Files is available; with two rows selected the selection stays and Rename is greyed out. Each item shows its shortcut. The header still opens the column chooser. The toolbar's Copy, Cut, Paste and Trash buttons grey out together with the menu items.

31. **Name popover (ticket 25).** Select `a.jpg` and press F2. Type a new name and press Enter. Press Ctrl+Shift+N, type `new`, press Enter. Right-click empty space, choose New File…, then press Escape. Press Ctrl+Shift+N, type `x/y`, press Enter.
    Pass: a small popover opens next to the Name cell with `a` (the name without `.jpg`) selected, so typing replaces only the stem. After Enter the list shows the new name and it is selected. New Folder's popover opens below the header (or at the right-click position) and the new Folder appears selected. Escape or a click elsewhere closes the popover without creating anything; the window never blocks. `x/y` leaves the list as it was and the status bar says `invalid Entry name`.

32. **Shortcuts and selection after operations (ticket 25).** Press Ctrl+A, then click a single File and press Ctrl+C, open `in/`, press Ctrl+V. Then Ctrl+X a File in `in/`, Backspace, Ctrl+V. Select a few rows in the middle and press Delete. Ctrl-click two Files and press Enter.
    Pass: Ctrl+A selects every row. After each paste the pasted Entries are selected and scrolled into view. After Delete the row that took the first deleted row's place is selected. Enter on a multi-selection opens every selected File in its default application. Typing in the location field (Ctrl+L) or the name popover still uses Ctrl+A/C/X/V, Delete and Backspace for the text.

33. **Permanent-delete confirmation (ticket 25).** Run `mkdir -p /dev/shm/pe-proto && touch /dev/shm/pe-proto/{a,b}.txt; ./photo-explorer /dev/shm/pe-proto`. Select `a.txt` and press Delete; choose Cancel. Press Delete again and press Escape. Press Delete again and choose Delete Permanently.
    Pass: a modal dialog says the XDG trash is unavailable and deletion will be permanent, lists `a.txt` and focuses Cancel. While it is open the main window does not react. Cancel and Escape leave `a.txt` in place (status `deletion cancelled`); Delete Permanently removes it and selects `b.txt`. This is the only modal dialog; errors (for example pasting a File onto itself) show in the status bar only.

34. **Preferences window (ticket 26).** Open `test-data/` and select a Photo. Click the menu button at the right end of the toolbar and choose Preferences; close the window, then press Ctrl+, . On the Photo Folder columns page tick Lens and move it up; on the Photo Folder preview page untick Camera and move ISO up. Click Restore defaults on both pages. Then switch to the Regular Folder pages and repeat in `~/pe-proto`. Press Escape.
    Pass: a separate Preferences window opens with four tabs (Photo/Regular Folder columns and preview), on the columns tab of the Folder in view, and the main window stays usable while it is open (scroll, select, navigate). Every tick and arrow changes the list's columns or the preview fields at once; editing the other Folder kind's tabs leaves the view alone. The last column cannot be unticked; the preview may show no fields. Restore defaults is greyed out while a tab matches the spec's defaults and restores them (it restores fields and order only; column widths stay). Right-click a column header after an edit in the window: the chooser shows the same order, and a chooser edit shows in the open window. Restart the prototype: it shows the edited profiles. Escape or the close button hides the window. With a developed RAW selected, a preview field edit only changes the field list: the developed image stays and nothing is decoded again (ticket 27). With a Pile selected the Pile is rendered again.

35. **Metadata arrives after the listing (ticket 29).** Copy a few hundred Photos (for example the `test-data/` CR2s, many times) into a fresh Folder, start the prototype there, and at once scroll down and select a row. Then sort by ISO (or Date Taken) and press F5; then navigate away before the list has filled.
    Pass: the rows appear immediately with Name, Type and Size; the columns switch once to the Photo Folder profile when the first Photo has been read, and Photo fields fill in place without the list jumping or the selection being lost. Under an ISO sort, rows move into order as values arrive and the selected row stays selected. After navigating away, nothing from the old Folder shows up later. A second visit (or F5) shows the Photo fields at once, from core's cache.

36. **Keyboard focus and type-ahead (ticket 27).** Open `test-data/`. Click a row, then press Tab three times and Shift+Tab once; hide the tree (F9) and press Tab twice; show it again. Then click a row and type the first two or three letters of another Entry's Name; wait a second and type one letter several times.
    Pass: Tab moves the focus from the list to the preview panel (Develop RAW when it is clickable, otherwise the panel), then to the tree, then back to the list; Shift+Tab goes the other way, and a hidden tree is skipped. The toolbar and location field are not Tab stops from the panes (click them, or Ctrl+L); inside the location field and the popovers Tab behaves as usual. Typing selects the first Entry whose Name starts with the typed letters (case does not matter) and scrolls to it; after a one-second pause typing starts a new search, and pressing the same letter again steps through the Names starting with it. Space keeps its usual list meaning unless you are in the middle of typing a Name.

37. **Window state, icon and title (ticket 27).** Resize the window, drag the tree divider, hide the tree with F9, and close the window. Start it again. Then maximize it, close and start it again. Look at the title bar and the task bar.
    Pass: the window comes back at the size you left it, maximized after the second restart, with the tree hidden; F9 shows the tree at the width you dragged. The title is `<location> — Photo Explorer`. The app icon (the orange folder with a lens, from `assets/icon.png`) shows in the title bar or task switcher on X11. Known: on Wayland, KDE and GNOME take the icon from an installed desktop file whose name matches the application ID (`io.github.jvaltteri.PhotoExplorer`); the release archive carries that desktop entry, so installing it (for example into `~/.local/share/applications/`) gives the icon there.

38. **Themes and dark mode (ticket 27).** Run the prototype under KDE with the Breeze GTK theme (System Settings → Colours & Themes → Application Style → Configure GNOME/GTK Application Style), then with `GTK_THEME=Adwaita ./photo-explorer` and `GTK_THEME=Adwaita:dark ./photo-explorer`, and with Breeze Dark.
    Pass: in every theme the toolbar icons, the folder tree, the column headers, the preview panel and the status bar are readable; the drop highlight (step 5) and the selected row use the theme's selection colour; dim labels (placeholder, "multiple selected", field names) stay legible in dark mode.

39. **Status bar messages (ticket 27).** Copy a File (Ctrl+C), paste it (Ctrl+V) into `~/pe-proto`, then click a text File. In a large Folder, click a child Folder and at once press Back before it lists.
    Pass: the paste result stays in the bottom-left status after the text File is selected; the preview's own message ("No preview available", or why a preview failed) shows under the preview only. The quick Back never leaves `open: context canceled` in the status bar.

40. **Folder size grace period (stories 23–27).** Open a large Folder (for example `/usr`) and, while the status shows `calculating…`, double-click a child Folder and press Back within five seconds. Then open `/usr` again, go to another Folder, wait at least ten seconds and press Back.
    Pass: after the quick return the scan continues and finishes (it does not start over; it ends sooner than a fresh scan). After the long absence the summary shows `calculating…` again (the cancelled scan restarts) and then the total; `—` shows only for a cancelled scan that has not restarted yet. The window never freezes.

41. **Metadata Field values (stories 7, 28–36, 40, 71).** In `test-data/`, use the column chooser (step 22) to also show Created, Owner, Permissions, Lens and Focal Length. Sort by ISO twice (ascending, descending). Then Ctrl-click two CR2s.
    Pass: Exposure Time reads as a fraction (for example `1/250`), Aperture as `f/5.6`, Focal Length as `50 mm`, Resolution as the full sensor size (for example `5184 × 3456`, not the preview size), Date Taken differs from Modified. Created is blank on a filesystem without birth times, never the change time. Permissions read like `-rw-r--r--`. Folders and non-Photo Files (add a text File if the Folder has none) have blank Photo fields; Folders stay first, and Files without an ISO sort after the Photos in both directions. With two rows selected, each row still shows its own values; only the preview panel says "multiple selected".

42. **Preview formats, broken files and cache (stories 62–64, 72, 79).** Put a PNG, a WebP, a GIF and RAW files from other brands (NEF, ARW, DNG, RAF, RW2, ORF, PEF, CR3, if you have any) in a Folder, plus a text File renamed to `broken.jpg`. Select each, then select `broken.jpg`, then go back to an earlier Photo.
    Pass: every image shows a preview, and the RAW files show their embedded JPEG (Develop RAW works on each RAW). `broken.jpg` shows "No preview available", blank Photo fields, and a short non-modal message; the list keeps working. Going back to an earlier Photo shows it at once (core's in-memory cache).

43. **Preferences location and adapters (stories 74–76).** After step 23, look at `~/.config/photo-explorer/` (or `$XDG_CONFIG_HOME/photo-explorer/`). Then run `grep -n 'os\.' internal/gtkui/*.go | grep -v _test | grep -v smoke`.
    Pass: the preferences file is there; `gtk4-window.json` sits next to it. The grep shows only `app.go` (home Folder, exit, the smoke run's XDG folders) and `winstate.go` (window state and the app icon cache): every Entry operation goes through the GIO `FileSystem` adapter (`giofs.go`). Known difference: `winstate.go` uses `os` directly (ticket 30).

44. **Packaging (story 80, ticket 35).** Run `./scripts/package.sh [version]`; it builds `dist/photo-explorer-<version>.tar.gz` with the binary, the desktop entry (`io.github.jvaltteri.PhotoExplorer.desktop`, named after the GTK application ID), `icon.png`, `THIRD-PARTY-NOTICES.md` and `licenses/`. LibRaw, lcms2 and libjpeg are linked statically; GTK 4 and GLib stay dynamic (the user needs a GTK 4 runtime).
    Pass: the archive is produced and the extracted binary starts; the desktop entry matches the application ID, so Wayland can show the icon once the entry is installed (step 37).

45. **Renderer decision (decided).** The app now defaults to `GSK_RENDERER=cairo` (step 16, ticket 36). Nothing to decide here.

When you are done, record which steps passed in ticket 30's Comments, tick the boxes, and choose between the two outcomes in ticket 17's recommendation.
