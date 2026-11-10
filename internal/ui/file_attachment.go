package ui

import (
	"strings"
)

func formatSentFiles(text string) string {
	trimmed := strings.TrimSpace(text)
	if strings.HasPrefix(trimmed, "[imagen:") || strings.HasPrefix(trimmed, "[archivo:") ||
		strings.HasPrefix(trimmed, "[image:") || strings.HasPrefix(trimmed, "[file:") {
		return text
	}

	lines := strings.Split(text, "\n")
	formattedLines := make([]string, len(lines))
	changed := false

	for i, line := range lines {
		lTrimmed := strings.TrimSpace(line)
		if lTrimmed == "" {
			formattedLines[i] = line
			continue
		}
		if strings.HasPrefix(lTrimmed, "[imagen:") || strings.HasPrefix(lTrimmed, "[archivo:") ||
			strings.HasPrefix(lTrimmed, "[image:") || strings.HasPrefix(lTrimmed, "[file:") {
			formattedLines[i] = line
			continue
		}

		parts := strings.SplitN(lTrimmed, " ", 2)
		first := parts[0]
		cleanFirst := strings.Trim(first, `"'`)

		if FileExists(cleanFirst) || LooksLikeFilePath(cleanFirst) {
			rest := ""
			if len(parts) > 1 {
				rest = " " + parts[1]
			}
			badge := FormatPathBadge(cleanFirst)
			formattedLines[i] = badge + rest
			changed = true
		} else {
			formattedLines[i] = line
		}
	}

	if changed {
		return strings.Join(formattedLines, "\n")
	}
	return text
}

func looksLikeFilePath(s string) bool {
	return LooksLikeFilePath(s)
}
