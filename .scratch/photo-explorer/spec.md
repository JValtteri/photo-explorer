# Photo Explorer

Status: ready-for-agent

## Problem Statement

Linux users who browse local photo collections with a normal file explorer cannot see the camera settings that matter when organising photos. They have to open each image in a separate viewer to learn its Exposure Time, ISO, Aperture or Resolution, and ordinary file explorers do not show a useful preview for camera RAW files. The user wants a file explorer that keeps the familiar browsing, organising and file-management behaviour, but adds photo-aware Metadata Fields, sorting and a preview panel that works with RAW Photos from common cameras.

## Solution

Build a Linux desktop application in Go with Fyne. It is a single-window file explorer with a detail list view, a breadcrumb navigation bar with Back, Forward and Up, a collapsible folder tree on the left, a collapsible preview panel on the right, and a status bar at the bottom. The detail view shows every Entry — Folders, Photos and Non-photo files — and displays photo Metadata Fields where available, blank elsewhere. Users can choose and reorder the Metadata Fields for Photo Folders and Regular Folders, sort by any displayed field, and configure an independent field list for the preview panel. The preview panel shows a camera-rendered embedded JPEG for a single Photo, offers on-demand RAW development, and shows a Pile preview for multi-selection. All filesystem work goes through a port so network drives can be added later without changing the rest of the app.

## User Stories

1. As a Linux desktop user, I want a single-window file explorer, so that I can browse my local files without leaving the app.
2. As a user, I want a breadcrumb bar showing the current Folder path, so that I always know where I am.
3. As a user, I want Back, Forward and Up navigation buttons, so that I can retrace my browsing steps.
4. As a user, I want a collapsible folder tree on the left, so that I can jump between Folders without using the breadcrumb bar.
5. As a user, I want the detail list view to show every Entry in the current Folder, so that Photos and Non-photo files are not hidden from me.
6. As a user, I want Folders and Files shown together, so that I can organise them in one place.
7. As a user, I want Metadata Fields blank when an Entry does not have them, so that a text File or Folder is not given misleading photo values.
8. As a user, I want File types identified by their extension, so that the list can be populated quickly.
9. As a user, I want a new Folder action, so that I can create structure while browsing.
10. As a user, I want a new empty File action, so that I can create a File without leaving the app.
11. As a user, I want to rename an Entry, so that I can correct names in place.
12. As a user, I want to copy Entries, so that I can duplicate files and folders.
13. As a user, I want to move Entries, so that I can reorganise my collection.
14. As a user, I want to delete Entries to the trash, so that mistakes are recoverable.
15. As a user, I want a clear warning and a cancellation option when the XDG trash is unavailable, so that I know a deletion would be permanent before agreeing to it.
16. As a user, I want a right-click context menu for file operations, so that I can work without remembering shortcuts.
17. As a user, I want keyboard shortcuts for the common file operations, so that I can organise files quickly.
18. As a user, I want to drag an Entry onto a Folder inside the app to move it, so that I can reorganise by dragging.
19. As a user, I want to hold Ctrl while dragging to copy instead of move, so that one gesture covers both operations.
20. As a user, I want to drop files from my desktop or another file manager into the app to copy them, so that I can import files easily.
21. As a user, I want the status bar to show the number of selected Entries and their total size, so that I know what my next operation will affect.
22. As a user, I want the status bar to show the current Folder's Entry count and total size when nothing is selected, so that I get a quick summary of the Folder.
23. As a user, I want Folder total sizes calculated in the background, so that browsing never blocks while a large Folder is measured.
24. As a user, I want an abandoned Folder size calculation cancelled after five seconds away from that Folder, so that stale work does not continue.
25. As a user, I want a size calculation to continue if I return to the Folder within the five-second grace period, so that brief navigation does not restart expensive work.
26. As a user, I want an interrupted size calculation restarted when I return after cancellation, so that the status bar is eventually accurate.
27. As a user, I want "calculating…" while a Folder size is unknown and "—" if the calculation was cancelled, so that the status is honest.
28. As a photographer, I want Exposure Time, ISO, Aperture and Resolution available as Metadata Fields, so that I can compare camera settings at a glance.
29. As a user, I want common file Metadata Fields — Name, Type, Size, Created, Modified and Owner — so that the app remains useful for Non-photo files.
30. As a user, I want Permissions available as a Metadata Field, so that I can inspect local file access settings.
31. As a photographer, I want Date Taken available and distinct from a File's Modified time, so that I can organise by when a Photo was captured.
32. As a photographer, I want Camera, Lens and Focal Length available as Metadata Fields, so that I can compare equipment used across Photos.
33. As a user, I want Exposure Time stored numerically and displayed as a fraction of a second, so that sorting is correct while display stays familiar.
34. As a user, I want ISO and Aperture stored numerically and displayed in conventional form, so that sorting is correct while display stays familiar.
35. As a user, I want Resolution to mean the full image dimensions, so that it is not confused with the size of a preview.
36. As a user, I want Created left blank when the filesystem has no birth time, so that inode change time is not presented as creation time.
37. As a user, I want to sort by any displayed Metadata Field, so that I can arrange the detail view around what matters to me.
38. As a user, I want clicking a field header to sort ascending and clicking again to sort descending, so that sort direction is easy to change.
39. As a user, I want a third click on a field header to restore the default order, so that I can quickly get back to a familiar view.
40. As a user, I want Entries without a value for the sorted field placed last in both directions, so that missing data never dominates the view.
41. As a user, I want the default order to show Folders first and then Files, each sorted by Name ascending and case-insensitively, so that the view matches normal file-explorer expectations.
42. As a user, I want to choose which Metadata Fields are displayed in Regular Folders, so that the detail view stays uncluttered.
43. As a user, I want to choose which Metadata Fields are displayed in Photo Folders, so that camera settings are available where they matter.
44. As a user, I want to reorder the displayed Metadata Fields, so that my most-used information appears first.
45. As a user, I want column widths persisted, so that my layout survives restarts.
46. As a user, I want sort order persisted, so that I return to my preferred arrangement.
47. As a user, I want a Folder classified automatically as a Photo Folder when it contains at least one Photo whose metadata was read successfully, so that the right profile is selected without manual work.
48. As a user, I want a Folder without readable Photo metadata treated as a Regular Folder, so that ordinary folders keep the ordinary field set.
49. As a user, I want the default Regular Folder fields to be Name, Type, Size, Modified and Owner, so that the app is useful immediately.
50. As a photographer, I want the default Photo Folder fields to be Name, Type, Size, Date Taken, Camera, Exposure Time, ISO, Aperture and Resolution, so that camera settings are visible immediately.
51. As a user, I want field visibility controlled only by my Preferences profiles, so that there is no hidden automatic overriding of my choices.
52. As a user, I want the preview panel to be collapsible, so that I can reclaim space when I do not need it.
53. As a user, I want the preview panel's open or collapsed state and width persisted, so that it reopens as I left it.
54. As a user, I want to configure an independent ordered field list for the preview panel, so that it does not have to match the detail list.
55. As a user, I want separate preview field lists for Photo Folders and Regular Folders, so that each context shows relevant details.
56. As a photographer, I want the default preview fields for Photo Folders to be Date Taken, Camera, Lens, Exposure Time, ISO, Aperture and Resolution, so that the panel is useful without setup.
57. As a user, I want the default preview fields for Regular Folders to be Size, Created, Modified and Owner, so that Non-photo files are useful to inspect.
58. As a user, I want to add, remove and reorder fields in the preview configuration, so that I can tailor the panel.
59. As a user focusing a single Photo, I want the preview panel to show its camera-embedded JPEG, so that I get a quick, correctly rendered preview.
60. As a photographer, I want an explicit Develop RAW action, so that I can see a true RAW rendering when the embedded preview is not enough.
61. As a photographer, I want developed RAW previews to use camera white balance, the camera colour matrix, sRGB output, correct orientation and half-size processing, so that the result is interpreted correctly and stays fast.
62. As a photographer, I want RAW Photos from Canon CR2/CR3, Nikon NEF, Sony ARW, Adobe DNG, Fujifilm RAF, Panasonic RW2, Olympus ORF and Pentax PEF handled, so that common camera brands are covered.
63. As a user, I want JPEG, PNG, WebP and GIF Photos previewed, so that ordinary images work as well as RAW files.
64. As a user, I want unsupported or corrupt files to show a placeholder preview and blank Metadata Fields, so that one bad file does not block the list.
65. As a user selecting several Entries, I want a Pile preview, so that I can see that multiple items are selected at a glance.
66. As a user selecting several Photos, I want up to three of them decoded into the Pile preview, so that the selection is visually recognisable.
67. As a user selecting more than three Entries, I want the remaining Entries represented as glyphs, so that large selections stay cheap.
68. As a user selecting a mix of Photos and Non-photo files, I want the Pile preview to combine image and file glyphs, so that the selection composition is clear.
69. As a user with multiple Entries selected, I want the preview panel to show "multiple selected" for a Metadata Field when the selected Entries have different values, so that I am not shown a misleading shared value.
70. As a user with multiple Entries selected, I want a Metadata Field value shown when all selected Entries share the same value, so that common settings remain visible.
71. As a user, I want the detail list to show each Entry's own Metadata Fields even when several Entries are selected, so that aggregation only affects the preview panel.
72. As a user, I want metadata failures to leave fields blank and show a non-modal status message, so that I can continue browsing.
73. As a user, I want destructive confirmations to be the only modal dialogs, so that routine work is not interrupted.
74. As a user, I want preferences stored in the XDG configuration location, so that the app follows Linux conventions.
75. As a future network-drive user, I want all filesystem operations behind a port, so that an SFTP or WebDAV adapter can be added without changing the UI.
76. As a developer, I want core and UI code free of direct operating-system filesystem calls, so that a future adapter can replace the local one cleanly.
77. As a user with a large Folder, I want metadata and preview work done by bounded background workers, so that the UI remains responsive.
78. As a user navigating away, I want in-flight metadata and preview work cancelled, so that stale results do not appear.
79. As a user browsing repeatedly, I want thumbnails cached in memory by path, size and modification time, so that previews do not decode unnecessarily.
80. As a Linux user, I want a tar.gz package with a desktop entry and icon, so that I can install and run the app in v1.

## Implementation Decisions

- The UI toolkit is Fyne, as recorded in the first ADR. Fyne supplies virtualized list/table primitives and split containers; header sorting, the Metadata Field chooser, and split collapse are application behaviour.
- The app is one window with one active Folder. Navigation consists of a breadcrumb bar, Back/Forward/Up, and a collapsible left folder tree. The detail list view is the only view in v1.
- A core module holds domain types, Metadata Field definitions, ports, sorting, aggregation, Folder classification, and command logic. It depends on no UI toolkit, no direct filesystem calls, and no decoder libraries.
- Adapters exist for the local filesystem, metadata extraction, preview generation, configuration storage, and the Fyne UI. Dependencies point inward toward core.
- A `FileSystem` port covers listing, stat, open, mkdir, create, rename, copy, move and trash, as recorded in the third ADR. Only the local adapter is implemented in v1.
- Type classification uses extensions only. Metadata and preview adapters still report failure for files whose extension does not match readable content; those Entries show blank Metadata Fields or a placeholder preview.
- Metadata Field values are canonical: Exposure Time in seconds with fraction display, ISO as an integer, Aperture as an f-number, Resolution as full width and height, Date Taken distinct from Modified.
- Metadata precedence is per field: standard EXIF from the pure-Go parser first, LibRaw-normalised values second, and no value otherwise. EXIF inside embedded preview JPEGs is ignored.
- Metadata Field catalog: Name, Type, Size, Created, Modified, Owner, Permissions, Date Taken, Camera, Lens, Focal Length, Exposure Time, ISO, Aperture and Resolution.
- Preview strategy is hybrid, as recorded in the second ADR: embedded JPEG by default, explicit on-demand RAW development via LibRaw with camera white balance, camera colour matrix, sRGB output, orientation and half-size processing.
- Supported formats in v1: CR2, CR3, NEF, ARW, DNG, RAF, RW2, ORF and PEF via LibRaw; JPEG, PNG, WebP and GIF via Go image libraries.
- Sorting is single-field: ascending, descending, then default; canonical numeric values are used where present; missing values sort last; Folders group before Files and Name sorting is case-insensitive.
- Folder classification is automatic: a Folder is a Photo Folder when at least one Photo in it yielded metadata; otherwise it is a Regular Folder. Classification selects the configured profile; there is no auto-hide rule beyond the profiles.
- Preferences hold two column profiles and two preview-field profiles, selected by Folder classification. Each profile stores field selection, ordering and widths; sort order and preview panel state are also persisted. Configuration is JSON under the XDG config location.
- Folder size scans are asynchronous and cancellable, with a five-second grace period after navigation away; returning within the grace period continues the scan, returning after cancellation restarts it.
- Multi-selection uses a Pile preview: up to three Photos are decoded, remaining Entries are glyphs, and "multiple selected" is display-only text used in the preview panel only.
- Delete-to-trash uses the XDG trash. When XDG trash is unavailable, a warning states the deletion is permanent and the user may cancel; an in-app trash fallback is not implemented.
- Drag and drop supports internal move, Ctrl-drag copy, and external drop-in as copy. Dragging out of the app is not implemented.
- Background metadata and preview work uses a bounded worker pool with cancellation on navigation, plus an in-memory LRU thumbnail cache keyed by path, size and modification time. There is no persistent thumbnail database.
- Packaging for v1 is a tar.gz with a `.desktop` file and icon.
- The project glossary and the three ADRs already exist in the repository and use the vocabulary and rationale above.

## Testing Decisions

- A good test asserts externally observable behaviour — what Entries, values, order, summaries or errors the user sees — rather than internal function calls, cache internals, or implementation details.
- Primary seam: the core service boundary. Tests drive core with in-memory fakes for the FileSystem, metadata, preview and configuration ports. This single seam covers navigation, listing, sorting, Folder classification, profile selection, aggregation, file operations, Pile preview composition, Folder size cancellation and status-bar calculations.
- Secondary seam: the adapter boundary. Tests use a small checked-in corpus of real files, including EXIF JPEGs and representative RAW Photos, to verify metadata extraction precedence, canonical values, embedded preview extraction, and that unsupported or corrupt files fail gracefully.
- Core tests should cover: default ordering; ascending, descending and default restoration; missing values last; all-equal versus "multiple selected" aggregation in the preview panel; per-Entry values in the detail list; profile switching by Folder classification; preferences persistence contracts; folder-size grace-period cancellation and restart; trash-unavailable warning and cancellation; operation commands through the FileSystem port; and status-bar totals.
- Adapter tests should cover: standard EXIF first with LibRaw fallback; ignoring embedded preview EXIF; ISO, Aperture, Exposure Time, Resolution and Date Taken extraction; Created left blank when birth time is unavailable; embedded JPEG preview extraction; RAW development options; and graceful placeholders for unsupported or corrupt inputs.
- The Fyne UI remains thin and is checked by a manual smoke test. No automated widget-level tests are planned for v1.
- Prior art: none. The repository currently has no implementation or test suite, so these two seams are new. They are placed at the highest available boundaries so most behaviour is testable without the UI.

## Out of Scope

- Photo editing, tagging, ratings, colour adjustment and metadata writing.
- A database, library index, search, or virtual collections.
- Network or cloud backends; only the port that makes them possible later is built now.
- Icon/grid view, extra tabs, multiple windows, and dragging Entries out of the app to other applications.
- Permanent delete except the explicitly warned XDG-trash-unavailable path in which the user confirms the deletion.
- Magic-byte content detection; file type comes from the extension.
- HEIC/HEIF Photos.
- Persistent thumbnail caches or sidecar files.
- Automated Fyne widget tests and DEB/RPM/AppImage packaging.

## Further Notes

- The user explicitly clarified that "multiple selected" appears only in the preview panel. The detail list always shows each Entry's own values.
- The user explicitly removed auto-hide as a separate rule; configured profiles alone control visibility.
- Extension-only classification means a mislabelled File may show blank Metadata Fields or a placeholder preview. This is accepted for v1.
- The hybrid preview means the embedded JPEG preview and the on-demand developed RAW may differ in appearance; both are intentional.
