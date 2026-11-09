package hub

import (
	"fmt"
	"unicode/utf8"
)

// clipTo keeps the head and the tail of out within about limit bytes, on rune boundaries.
func clipTo(out string, limit int) string {
	if len(out) <= limit {
		return out
	}
	half := limit/2 - 40
	if half < 1 {
		half = max(limit/2, 1)
	}
	head := out[:half]
	for !utf8.ValidString(head) && len(head) > 0 {
		head = head[:len(head)-1]
	}
	tail := out[len(out)-half:]
	for !utf8.ValidString(tail) && len(tail) > 0 {
		tail = tail[1:]
	}
	truncated := len(out) - len(head) - len(tail)
	return fmt.Sprintf("%s\n\n... [%d bytes omitted for efficiency] ...\n\n%s", head, truncated, tail)
}

// tailOf keeps the last limit bytes of out, on a rune boundary.
func tailOf(out string, limit int) string {
	if len(out) <= limit {
		return out
	}
	tail := out[len(out)-limit:]
	for !utf8.ValidString(tail) && len(tail) > 0 {
		tail = tail[1:]
	}
	return "... " + tail
}
