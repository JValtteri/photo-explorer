# Third-Party Notices

The release binary statically links the native libraries listed below. Their
licence texts are in the `licenses/` folder next to this file. The GTK 4 and
GLib runtime libraries, and the other system libraries (glibc, libstdc++,
libgomp and the X11/Wayland and graphics stack), are linked dynamically from
the user's system and are not distributed here.

## LibRaw

- Upstream: https://www.libraw.org/ and https://github.com/LibRaw/LibRaw
- Copyright 2008-2025 LibRaw LLC.
- Licence: dual CDDL-1.0 or LGPL-2.1-or-later. Photo Explorer distributes
  LibRaw under the **CDDL-1.0** arm, which permits static linking without
  LGPL's relinking requirement. Both texts are included:
  `licenses/LibRaw-LICENSE.CDDL` and `licenses/LibRaw-LICENSE.LGPL`.
- Source code: LibRaw is used unmodified, as packaged by the build machine's
  distribution (version recorded under "Build information" below). The
  corresponding source is that distribution's `libraw` source package, for
  example via `apt-get source libraw`, and the matching upstream release at
  https://github.com/LibRaw/LibRaw/releases. On request, the maintainers of
  Photo Explorer will supply a copy of the exact LibRaw source used for a
  release.

## Little CMS 2 (lcms2)

- Upstream: https://www.littlecms.com/
- Copyright 1998-2024 Marti Maria Saguer.
- Licence: MIT. See `licenses/lcms2-copyright`. Only the MIT-licensed core
  library is linked; the GPL-3 `fast_float` and `threaded` plugins are not.

## libjpeg-turbo

- Upstream: https://libjpeg-turbo.org/
- Licence: IJG licence, Modified (3-clause) BSD licence and zlib licence. See
  `licenses/libjpeg-turbo-copyright`.
- This software is based in part on the work of the Independent JPEG Group.

## GTK 4 and GLib (run-time)

- Upstream: https://www.gtk.org/ and https://www.gnome.org/ (GLib).
- Licence: GNU Lesser General Public License version 2.1 or later. GTK 4,
  GLib and the rest of the GTK runtime are linked dynamically from the user's
  system; they are not distributed in the release archive, so no relinking or
  source obligation arises from this package. The user needs a GTK 4 runtime
  installed (for example the distribution's `libgtk-4-1` package).

## gotk4

- Upstream: https://github.com/diamondburned/gotk4
- Photo Explorer uses the `github.com/diamondburned/gotk4/pkg` module (v0.3.1,
  pinned in `go.mod`), licensed under the Mozilla Public License 2.0 (MPL-2.0:
  https://www.mozilla.org/en-US/MPL/2.0/). The module's code is compiled into
  the release binary; under the MPL-2.0 the corresponding source of the
  MPL-covered files must remain available, which upstream provides at
  https://pkg.go.dev/github.com/diamondburned/gotk4/pkg.
