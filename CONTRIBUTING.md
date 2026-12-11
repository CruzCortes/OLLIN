# Contributing to OLLIN

## License of contributions

By submitting a pull request, you agree that your contribution is licensed
under the GNU Affero General Public License, version 3, the same license
as OLLIN.

## Your changes

- Read, test and understand every line you submit, including AI-written code.
- Do not commit AI tool files, secrets, keys or private data.
- Keep each pull request to one change, and say what it does and why.

## Source file headers

Every Go source file starts with this header, followed by a blank line:

```go
// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Name

// Package splash draws the title screen: the globe, the dial
// and the four corner tables.
package splash
```

- Keep the blank line after the header. Without it, `go doc` shows the
  copyright lines instead of the package description.
- A `//go:build` line goes after the header, with a blank line on each side.
- The year is the year the file was first published. Do not update it each
  year. A new file takes the year it is added.
- The `Author:` line names the person who first wrote the file. Do not
  change or remove it when you edit a file.
- If you add a new file, put your own name on the `Author:` line. Do not
  use `@author`, `@file` or `@copyright` tags.
- Describe the file in a normal Go doc comment below the header.
- The Makefile and shell scripts take the same four lines, with `#` in place
  of `//`.
- Docs in `res/docs`, JSON and data files need no header.

## Data

New data sets must be added to [DATA_LICENSES.md](DATA_LICENSES.md) with
their source, license and citation.
