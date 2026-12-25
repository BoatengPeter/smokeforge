package patch

import (
	"errors"
	"fmt"
	"slices"
	"strings"
)

const rowPrefix = "smokeforge:row "

// insertRow adds one Markdown table row above the anchor line. A comment line of
// its own would end the table, so the marker sits inside the row's last cell.
func insertRow(req insertRequest) (string, error) {
	if !isMarkdown(req.file) {
		return "", fmt.Errorf("insertRow needs a Markdown file, not %q", req.file)
	}

	if strings.TrimSpace(req.marker) == "" {
		return "", errors.New("marker must not be empty")
	}

	row := strings.TrimSpace(req.block)

	cells, closed := strings.CutSuffix(row, "|")
	if !closed || cells == "" || !isTableRow(row) || strings.HasSuffix(cells, `\`) || strings.Contains(row, "\n") {
		return "", fmt.Errorf("insertRow content for %q must be one Markdown table row: | cell | cell |", req.file)
	}

	if hasMarkerLine(req.content, rowPrefix, req.marker) {
		return req.content, nil
	}

	lines := strings.Split(req.content, "\n")

	anchor, err := findAnchor(lines, req.file, req.anchor)
	if err != nil {
		return "", err
	}

	if anchor == 0 || !isTableRow(lines[anchor-1]) {
		return "", fmt.Errorf("anchor %q in %q must be directly below a table row", req.anchor, req.file)
	}

	row = strings.TrimRight(cells, " \t") + " " + markerLine("<!--", "-->", rowPrefix+req.marker) + " |"

	return strings.Join(slices.Insert(lines, anchor, row), "\n"), nil
}

func isTableRow(line string) bool {
	return strings.HasPrefix(strings.TrimSpace(line), "|")
}

// removeRow deletes the row that carries the marker, if there is one.
func removeRow(content, marker string) (string, error) {
	lines := strings.Split(content, "\n")

	found, err := findRow(lines, marker)
	if err != nil || found == -1 {
		return content, err
	}

	return strings.Join(slices.Delete(lines, found, found+1), "\n"), nil
}

// findRow returns the index of the row that carries the marker, or -1.
func findRow(lines []string, marker string) (int, error) {
	found := -1

	for index, line := range lines {
		if token, ok := lineToken(line, rowPrefix); !ok || token != marker {
			continue
		}

		if found >= 0 {
			return -1, fmt.Errorf("row marker %q appears more than once", marker)
		}

		found = index
	}

	return found, nil
}
