//go:build !embed_ui

package ui

import "github.com/ngamux/ngamux"

// RegisterSPA is a no-op unless built with -tags embed_ui.
func RegisterSPA(_ *ngamux.HttpServeMux) {}
