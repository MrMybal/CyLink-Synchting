// Copyright (C) 2026 The CyLink Authors.
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this file,
// You can obtain one at https://mozilla.org/MPL/2.0/.

package slogutil

import "io"

// SetOutput replaces the writer that receives formatted log lines (standard output by default).
// The writer must be safe for concurrent use. Call it before any service starts: the embedded
// CyLink library uses it so that a host process keeps its standard output.
func SetOutput(w io.Writer) {
	globalFormatter.out = w
}
