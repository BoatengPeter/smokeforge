package patch

import (
	"crypto/sha256"
	"encoding/hex"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// Block records one insert into a Markdown file, so the rest of the file can be
// edited freely.
type Block struct {
	File   string `json:"file"`
	Marker string `json:"marker"`
	// Row marks a table row from insertRow.
	Row bool `json:"row,omitempty"`
	// Project marks a file whose path starts at the project root, not at the target.
	Project bool `json:"project,omitempty"`
	// Hash is the digest of the inserted text, and empty when it is absent.
	Hash string `json:"hash"`
}

var checkedBox = regexp.MustCompile(`(?m)^([\s>]*(?:[-*+]|\d+[.)])\s+)\[[xX]\](\s|$)`)

// Digest hashes the block's text in content. It ignores whether checkboxes are
// ticked and how table cells are padded. It returns an empty digest when the block
// is absent, and an error when its markers are damaged.
func (b Block) Digest(content string) (string, error) {
	lines := strings.Split(content, "\n")

	text, err := b.text(lines)
	if err != nil || text == nil {
		return "", err
	}

	normalized := checkedBox.ReplaceAllString(strings.Join(text, "\n"), "${1}[ ]${2}")
	sum := sha256.Sum256([]byte(normalized))

	return "sha256:" + hex.EncodeToString(sum[:]), nil
}

// text returns the lines of the block, and nil when it is absent.
func (b Block) text(lines []string) ([]string, error) {
	if b.Row {
		index, err := findRow(lines, b.Marker)
		if err != nil || index == -1 {
			return nil, err
		}

		return []string{strings.Join(strings.Fields(lines[index]), " ")}, nil
	}

	begin, end, err := markerBounds(lines, b.Marker)
	if err != nil || begin == -1 {
		return nil, err
	}

	return lines[begin : end+1], nil
}

func isMarkdown(file string) bool {
	return strings.EqualFold(filepath.Ext(file), ".md")
}

func appendBlock(blocks []Block, block Block) []Block {
	if slices.Contains(blocks, block) {
		return blocks
	}

	return append(blocks, block)
}
