// Package artwork embeds the original Aumn graphics used by both Field prototypes.
package artwork

import "embed"

//go:embed icons.json aumn.svg
var Files embed.FS
