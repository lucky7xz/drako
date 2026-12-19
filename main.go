// Drako represents a new species of terminal tool: the customizable
// Command-Deck Launcher. It is not just a menu, but a spatial framework for
// any CLI-based workflow.
//
// Documentation: https://chronyx.xyz/docs/drako
package main

import (
	"os"

	"github.com/lucky7xz/drako/internal/app"
)

func main() {
	os.Exit(app.Run())
}
