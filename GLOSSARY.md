# Photo Explorer

A Linux file explorer that shows photo metadata in its detail list view and previews images, including camera RAW files.

## Language

**Entry**:
A **File** or **Folder** shown in the detail view of a browsed location.
_Avoid_: Item, node, row

**Folder**:
An **Entry** that contains other **Entry** values.
_Avoid_: Directory

**File**:
An **Entry** that holds data rather than other **Entry** values.
_Avoid_: Document

**Photo**:
A **File** whose content is an image.
_Avoid_: Image, picture

**Non-photo file**:
A **File** that is not a **Photo**.

**Photo Folder**:
A **Folder** containing at least one **Photo** whose metadata was read successfully.
_Avoid_: Image folder

**Regular Folder**:
A **Folder** that is not a **Photo Folder**.

**Metadata Field**:
A named attribute of an **Entry**, such as **Exposure Time** or **Resolution**, displayed in the detail view or the preview panel.
_Avoid_: Column, property, tag

**Date Taken**:
The time a **Photo** was captured, distinct from the **Modified** time of its **File**.
_Avoid_: Capture time, creation date

**Exposure Time**:
The duration of a **Photo**'s exposure, canonically held as seconds and displayed as a fraction of a second.
_Avoid_: Shutter speed

**Aperture**:
The lens opening used for a **Photo**, canonically held as an f-number.
_Avoid_: F-stop

**Resolution**:
The full pixel dimensions of a **Photo**, not the dimensions of its preview.
_Avoid_: Preview size, pixel count

**Multiple selected**:
Text shown in the preview panel when the selected **Entry** values do not share a value for a **Metadata Field**.
_Avoid_: Mixed, various

**Pile preview**:
The visual shown in the preview panel when more than one **Entry** is selected, decoding up to three **Photo** values and representing any remaining **Entry** values as glyphs.
_Avoid_: Multi-preview, stacked preview
