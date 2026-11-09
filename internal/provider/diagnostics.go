package provider

import (
	"fmt"
	"strings"
)

func diagnosticText(b *limitedBuffer) string {
	text := string(b.data)
	if b.overflow {
		text += "\n[diagnostic capture truncated]"
	}
	return text
}

func executionError(app string, cause error, stdout, stderr string) error {
	detail := ""
	for _, stream := range []struct{ name, text string }{{"stdout", stdout}, {"stderr", stderr}} {
		if strings.TrimSpace(stream.text) != "" {
			detail += "\n" + stream.name + ":\n" + stream.text
		}
	}
	return fmt.Errorf("provider %s failed: %w%s", app, cause, detail)
}

func executedCommand(command string, args []string) string {
	words := append([]string{command}, args...)
	for i, word := range words {
		words[i] = "'" + strings.ReplaceAll(word, "'", `'"'"'`) + "'"
	}
	return strings.Join(words, " ")
}
