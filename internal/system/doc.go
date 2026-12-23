// Package system defines the narrow boundary between the Window core and a
// native window backend. Concrete backends live directly under internal, such
// as internal/win32 and internal/cocoa; the core does not import OS APIs.
package system
