// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

//go:build !race

package gofasthtml

// raceSlowdown scales the time bounds of the worst-case tests: the race
// detector makes the code several times slower.
const raceSlowdown = 1
