// Package skills embeds the Claude Code skill for ufi, so the binary can
// print and install the skill that matches its own version (`ufi skill`).
// skills/ufi/SKILL.md stays a plain file for `make skill` and for reading.
package skills

import _ "embed"

// UFI is skills/ufi/SKILL.md.
//
//go:embed ufi/SKILL.md
var UFI []byte
