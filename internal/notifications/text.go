package notifications

import (
	"encoding/json"
	"strconv"
	"strings"
	"unicode"
)

// part is a piece of a rich text document, with only what its text needs.
type part struct {
	Type    string          `json:"type"`
	Text    string          `json:"text"`
	Attrs   json.RawMessage `json:"attrs"`
	Content []part          `json:"content"`
}

// plainText returns a document as text for an email. Paragraphs have an empty
// line between them. A mention shows the name that was saved with it. note
// stands for each picture and for whatever else isn't text. A line between
// paragraphs is left out.
func plainText(doc []byte, note string) string {
	var root part
	if json.Unmarshal(doc, &root) != nil {
		return ""
	}
	return root.inside(note, "\n\n")
}

// inside returns the blocks in p that aren't empty, with this between them.
func (p part) inside(note, between string) string {
	var blocks []string
	for _, child := range p.Content {
		if text := child.block(note); text != "" {
			blocks = append(blocks, text)
		}
	}
	return strings.Join(blocks, between)
}

// block returns p as one or more lines.
func (p part) block(note string) string {
	text := ""
	switch p.Type {
	case "paragraph", "heading", "codeBlock":
		var line strings.Builder
		for _, child := range p.Content {
			line.WriteString(child.words(note))
		}
		text = line.String()
	case "blockquote":
		text = indent(p.inside(note, "\n\n"), "> ", "> ")
	case "bulletList", "orderedList":
		text = p.list(note)
	case "listItem":
		text = p.inside(note, "\n")
	case "table":
		text = p.table(note)
	case "rule":
		// A line between paragraphs has nothing to read, so it gets no note.
	default:
		text = p.words(note)
	}
	return strings.TrimSpace(text)
}

// table returns a line for each row that isn't empty, with " | " between its cells.
func (p part) table(note string) string {
	var rows []string
	for _, row := range p.Content {
		cells, filled := make([]string, len(row.Content)), false
		for i, cell := range row.Content {
			cells[i] = strings.Join(strings.Fields(cell.inside(note, "\n")), " ")
			filled = filled || cells[i] != ""
		}
		if filled {
			rows = append(rows, strings.TrimSpace(strings.Join(cells, " | ")))
		}
	}
	return strings.Join(rows, "\n")
}

// list returns the items of p below each other. Each begins with a dash or
// with its number, and what a list has inside an item moves to the right.
func (p part) list(note string) string {
	var attrs struct {
		Order *int `json:"order"`
	}
	first := 1
	if json.Unmarshal(p.Attrs, &attrs) == nil && attrs.Order != nil {
		first = *attrs.Order
	}
	var items []string
	for i, item := range p.Content {
		mark := "- "
		if p.Type == "orderedList" {
			mark = strconv.Itoa(first+i) + ". "
		}
		if text := item.block(note); text != "" {
			items = append(items, indent(text, mark, strings.Repeat(" ", len(mark))))
		}
	}
	return strings.Join(items, "\n")
}

// words returns p as part of a line: its text, or the text that a mention and
// some others carry. Everything else becomes the note.
func (p part) words(note string) string {
	switch p.Type {
	case "text":
		return p.Text
	case "hardBreak":
		return "\n"
	}
	var attrs struct {
		Text string `json:"text"`
	}
	// Attributes can be anything, so one that isn't text counts as none.
	if json.Unmarshal(p.Attrs, &attrs) != nil || attrs.Text == "" {
		return note
	}
	return attrs.Text
}

// indent puts first before the first line of text and rest before the others.
func indent(text, first, rest string) string {
	if text == "" {
		return ""
	}
	lines := strings.Split(text, "\n")
	for i, line := range lines {
		mark := rest
		if i == 0 {
			mark = first
		}
		lines[i] = strings.TrimRight(mark+line, " ")
	}
	return strings.Join(lines, "\n")
}

// shorten cuts text to this many characters at most, and ends what it cut with
// an ellipsis, which counts as one of them. It cuts between code points, and
// not between a letter and its marks, or where a joiner makes one sign of two.
func shorten(text string, most int) string {
	runes := []rune(text)
	if len(runes) <= most {
		return text
	}
	const joiner = '\u200d'
	end := most - 1
	for end > 0 && (unicode.Is(unicode.M, runes[end]) || runes[end] == joiner || runes[end-1] == joiner) {
		end--
	}
	return strings.TrimRightFunc(string(runes[:end]), unicode.IsSpace) + "…"
}
