package notifications

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestPlainText(t *testing.T) {
	t.Parallel()
	doc := func(content ...string) string {
		return `{"type":"doc","version":1,"content":[` + strings.Join(content, ",") + `]}`
	}
	in := func(kind string, content ...string) string {
		return `{"type":"` + kind + `","content":[` + strings.Join(content, ",") + `]}`
	}
	text := func(s string) string { return `{"type":"text","text":"` + s + `"}` }
	para := func(s string) string { return in("paragraph", text(s)) }
	item := func(content ...string) string { return in("listItem", content...) }
	const (
		line    = `{"type":"hardBreak"}`
		rule    = `{"type":"rule"}`
		mention = `{"type":"mention","attrs":{"id":"mei","text":"@Mei Tanaka","accessLevel":""}}`
		picture = `{"type":"mediaSingle","attrs":{"layout":"center"},"content":[{"type":"media","attrs":{"type":"file","id":"7","alt":"A chart"}}]}`
	)
	for _, test := range []struct{ name, doc, want string }{
		{"nothing", ``, ""},
		{"null", `null`, ""},
		{"not a document", `["One"]`, ""},
		{"empty", doc(), ""},
		{"empty paragraphs", doc(`{"type":"paragraph"}`, in("paragraph"), para("  ")), ""},
		{"paragraphs", doc(para("One"), in("paragraph"), para("Two")), "One\n\nTwo"},
		{"line breaks", doc(in("paragraph", text("One"), line, text("Two"), line)), "One\nTwo"},
		{"marks", doc(in("paragraph", `{"type":"text","text":"See ","marks":[{"type":"strong"}]}`,
			`{"type":"text","text":"this","marks":[{"type":"link","attrs":{"href":"https://example.com"}}]}`)), "See this"},
		{"mention", doc(in("paragraph", text("Ask "), mention, text(" today"))), "Ask @Mei Tanaka today"},
		{"mention without its text", doc(in("paragraph", text("Ask "), `{"type":"mention","attrs":{"id":"mei"}}`)), "Ask [not text]"},
		{"others with a text", doc(in("paragraph", `{"type":"status","attrs":{"text":"Done","color":"green"}}`, text(" "),
			`{"type":"emoji","attrs":{"shortName":":tada:","text":"🎉"}}`)), "Done 🎉"},
		{"others without one", doc(in("paragraph", text("See "), `{"type":"inlineCard","attrs":{"url":"https://example.com"}}`)), "See [not text]"},
		{"attributes of another kind", doc(in("paragraph", `{"type":"mention","attrs":"Mei"}`, `{"type":"mention","attrs":{"text":5}}`, `{"type":"mention"}`)),
			"[not text][not text][not text]"},
		{"picture", doc(para("Before"), picture, para("After")), "Before\n\n[not text]\n\nAfter"},
		{"table", doc(in("table", in("tableRow", in("tableHeader", para("Name")), in("tableHeader", para("Size"))),
			in("tableRow", in("tableCell"), in("tableCell", para("One"), para("Two"))), in("tableRow", in("tableCell"))), para("After")), "Name | Size\n| One Two\n\nAfter"},
		{"unknown block", doc(`{"type":"panel","content":[`+para("Cell")+`]}`, `{"type":"extension","attrs":{"extensionKey":"chart"}}`), "[not text]\n\n[not text]"},
		{"rule", doc(para("One"), rule, para("Two"), rule), "One\n\nTwo"},
		{"only a rule", doc(rule), ""},
		{"rule in a quote and in a list", doc(in("blockquote", para("One"), rule, para("Two")), in("bulletList", item(para("Three"), rule), item(rule))), "> One\n>\n> Two\n\n- Three"},
		{"heading and code", doc(`{"type":"heading","attrs":{"level":2},"content":[`+text("Title")+`]}`,
			`{"type":"codeBlock","attrs":{"language":"go"},"content":[`+text(`a := 1\nb := 2`)+`]}`), "Title\n\na := 1\nb := 2"},
		{"quote", doc(in("blockquote", para("One"), para("Two")), para("Three")), "> One\n>\n> Two\n\nThree"},
		{"list", doc(in("bulletList", item(para("One")), item(para("Two")))), "- One\n- Two"},
		{"numbers", doc(`{"type":"orderedList","attrs":{"order":9},"content":[` + item(para("One")) + `,` + item() + `,` + item(para("Three")) + `]}`), "9. One\n11. Three"},
		{"numbers from one", doc(in("orderedList", item(para("One")), item(para("Two")))), "1. One\n2. Two"},
		{"nested lists", doc(in("bulletList",
			item(para("One"), in("bulletList", item(para("Two"), in("orderedList", item(para("Three")), item(para("Four")))))),
			item(para("Five")))), "- One\n  - Two\n    1. Three\n    2. Four\n- Five"},
		{"item with more in it", doc(in("bulletList", item(para("One"), para("Two"), picture))), "- One\n  Two\n  [not text]"},
		{"list in a quote", doc(in("blockquote", in("bulletList", item(para("One")), item(para("Two"))))), "> - One\n> - Two"},
	} {
		if got := plainText([]byte(test.doc), "[not text]"); got != test.want {
			t.Errorf("%s: got %q, want %q", test.name, got, test.want)
		}
	}
}

func TestShorten(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		name, text string
		most       int
		want       string
	}{
		{"short", "One two", 7, "One two"},
		{"long", "One two", 6, "One t…"},
		{"no space before the ellipsis", "One two", 5, "One…"},
		{"characters, not bytes", strings.Repeat("\u00e4", 6), 6, strings.Repeat("\u00e4", 6)},
		{"more than one byte each", strings.Repeat("\u00e4", 7), 6, strings.Repeat("\u00e4", 5) + "…"},
		{"Hebrew", "\u05e9\u05dc\u05d5\u05dd \u05dc\u05db\u05d5\u05dc\u05dd", 5, "\u05e9\u05dc\u05d5\u05dd…"},
		{"a letter and its mark", "abe\u0301cd", 4, "ab…"},
		{"a Hebrew letter and its point", "\u05d0\u05d1\u05bc\u05d2\u05d3", 3, "\u05d0…"},
		{"before a joiner", "ab\U0001f469\u200d\U0001f4bbcd", 4, "ab…"},
		{"after a joiner", "a\U0001f469\u200d\U0001f4bbcd", 4, "a…"},
		{"whole", "ab\U0001f469\u200d\U0001f4bb", 5, "ab\U0001f469\u200d\U0001f4bb"},
	} {
		got := shorten(test.text, test.most)
		if got != test.want || !utf8.ValidString(got) || utf8.RuneCountInString(got) > test.most {
			t.Errorf("%s: got %q, want %q", test.name, got, test.want)
		}
	}
}
