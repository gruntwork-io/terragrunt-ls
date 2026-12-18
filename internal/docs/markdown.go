package docs

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"unicode"
)

// MaxIndexItems is the most items [ParseIndex] reads from an index page.
const MaxIndexItems = 1000

var (
	// ErrEmptyIndex is returned by [ParseIndex] and [ParseVariable] for a page that lists no items.
	ErrEmptyIndex = errors.New("index page lists no HCL items")
	// ErrTooManyItems is returned by [ParseIndex] and [ParseVariable] for a page that lists more
	// than [MaxIndexItems] items.
	ErrTooManyItems = fmt.Errorf("index page lists more than %d HCL items", MaxIndexItems)
)

// indexRow matches a table row of an index page, e.g.
// | [`get_env`](/reference/hcl/functions/get_env/) | Returns the value of an environment variable. |
var indexRow = regexp.MustCompile(
	"^\\|\\s*\\[`([a-z][a-z0-9_]{0,127})`\\]\\(/reference/hcl/(blocks|attributes|functions)/([a-z][a-z0-9_]{0,127})/?\\)" +
		"\\s*\\|\\s*(.*?)\\s*\\|\\s*$",
)

// fieldRow matches a row of the Fields list of a variable's page, e.g. "- [`path.unit`](...): ...".
var fieldRow = regexp.MustCompile(
	"^-\\s+\\[`([a-z][a-z0-9_]{0,127})\\.([a-z][a-z0-9_]{0,127})`\\]" +
		"\\(/reference/hcl/variables/([a-z][a-z0-9_]{0,127})/([a-z][a-z0-9_]{0,127})/?\\):\\s*(.*?)\\s*$",
)

// memberHeading matches the heading of an attribute or a nested block, e.g. "### `config_path`".
var memberHeading = regexp.MustCompile("^### `([a-z][a-z0-9_]{0,127})`$")

// itemName matches the name of a block, an attribute, or a function.
var itemName = regexp.MustCompile(`^[a-z][a-z0-9_]{0,127}$`)

// goesInside matches the sentence that places a nested block in another block.
var goesInside = regexp.MustCompile("Goes inside an? `([a-z][a-z0-9_]{0,127})` block")

// alsoInside matches a second block that accepts the same member.
var alsoInsidePattern = regexp.MustCompile("In an `([a-z][a-z0-9_]{0,127})` block")

// listedAttr matches one row of an Attributes list under a nested block.
var listedAttr = regexp.MustCompile("^- `([a-z][a-z0-9_]{0,127})` \\(.*\\): (.*)$")

// listingLine matches one item on a Blocks, Functions, or Attributes page.
var listingLine = regexp.MustCompile(
	`^\[([a-z][a-z0-9_]{0,127})\]\(/reference/hcl/(blocks|attributes|functions)/` +
		`([a-z][a-z0-9_]{0,127})/?\)\s*(.*?)\s*$`,
)

// maxMemberLines is the most lines [ParseBlockMembers] keeps from one attribute or nested block.
const maxMemberLines = 8

const (
	sectionAttributes = "Attributes"
	sectionBlocks     = "Blocks"
)

// markdownEscape matches a backslash escape of ASCII punctuation.
var markdownEscape = regexp.MustCompile(`\\([!-/:-@\[-` + "`" + `{-~])`)

// ParseIndex returns the items an index page lists, such as
// `/reference/hcl/units.md`, in page order.
//
// Returns [ErrEmptyIndex] when the page lists none, and [ErrTooManyItems]
// when it lists more than [MaxIndexItems].
func ParseIndex(page []byte) ([]Item, error) {
	var items []Item

	scanner := bufio.NewScanner(bytes.NewReader(page))
	for scanner.Scan() {
		m := indexRow.FindStringSubmatch(scanner.Text())
		if m == nil || m[1] != m[3] {
			continue
		}

		if len(items) == MaxIndexItems {
			return nil, ErrTooManyItems
		}

		items = append(items, Item{
			Kind:        Kind(m[2]),
			Name:        m[1],
			Description: markdownEscape.ReplaceAllString(m[4], "$1"),
		})
	}

	if err := scanner.Err(); err != nil {
		return nil, err
	}

	if len(items) == 0 {
		return nil, ErrEmptyIndex
	}

	return items, nil
}

// ParseVariable returns v and its fields from its page, or [ErrEmptyIndex] or [ErrTooManyItems] for a bad page.
func ParseVariable(v Variable, page []byte) ([]Item, error) {
	var (
		description, section string
		fields               []Item
	)

	scanner := bufio.NewScanner(bytes.NewReader(page))
	for scanner.Scan() {
		line := scanner.Text()

		if heading, ok := strings.CutPrefix(line, "## "); ok {
			section = strings.TrimSpace(heading)

			continue
		}

		if quote, ok := strings.CutPrefix(line, "> "); ok && section == "" && description == "" {
			description = markdownEscape.ReplaceAllString(strings.TrimSpace(quote), "$1")

			continue
		}

		if section != "Fields" {
			continue
		}

		m := fieldRow.FindStringSubmatch(line)
		if m == nil || m[1] != v.Name || m[3] != v.Name || m[2] != m[4] {
			continue
		}

		if len(fields) == MaxIndexItems {
			return nil, ErrTooManyItems
		}

		fields = append(fields, Item{
			Kind:        KindVariable,
			Name:        v.Name + "." + m[2],
			Description: markdownEscape.ReplaceAllString(m[5], "$1"),
			Experiment:  v.Experiment,
		})
	}

	if err := scanner.Err(); err != nil {
		return nil, err
	}

	if description == "" || len(fields) == 0 {
		return nil, ErrEmptyIndex
	}

	variable := Item{Kind: KindVariable, Name: v.Name, Description: description, Experiment: v.Experiment}

	return append([]Item{variable}, fields...), nil
}

// ParseBlockMembers returns the attributes and nested blocks that the page of block documents.
func ParseBlockMembers(block string, page []byte) ([]Item, error) {
	if !itemName.MatchString(block) {
		return nil, nil
	}

	lines := pageLines(page)

	var (
		items     []Item
		section   string
		mark      byte
		fenceLen  int
		sawMember bool
	)

	for i := 0; i < len(lines); i++ {
		line := strings.TrimSpace(lines[i])

		var fenceLine bool

		mark, fenceLen, fenceLine = nextFence(line, mark, fenceLen)
		if fenceLine || fenceLen > 0 {
			continue
		}

		if heading, ok := strings.CutPrefix(line, "## "); ok {
			section = heading

			continue
		}

		if section != sectionAttributes && section != sectionBlocks {
			continue
		}

		m := memberHeading.FindStringSubmatch(line)
		if m == nil {
			continue
		}

		sawMember = true

		if len(items) == MaxIndexItems {
			return nil, ErrTooManyItems
		}

		end := sectionEnd(lines, i+1)
		description, _ := memberDescription(lines, i+1)
		owner := memberOwner(block, description)
		kind := KindAttribute

		if section == sectionBlocks {
			kind = KindBlock
		}

		if description != "" {
			items = appendMember(items, Item{
				Kind:        kind,
				Name:        owner + "." + m[1],
				Description: description,
			})

			if other, ok := alsoInside(description); ok && other != owner {
				items = appendMember(items, Item{
					Kind:        kind,
					Name:        other + "." + m[1],
					Description: description,
				})
			}
		}

		if section == sectionBlocks {
			for _, attr := range listedAttributes(lines[i+1 : end]) {
				items = appendMember(items, Item{
					Kind:        KindAttribute,
					Name:        m[1] + "." + attr.name,
					Description: attr.desc,
				})
			}
		}

		if len(items) > MaxIndexItems {
			return nil, ErrTooManyItems
		}

		i = end - 1
	}

	if sawMember && len(items) == 0 {
		return nil, ErrEmptyIndex
	}

	return items, nil
}

// MemberExcerpt returns the Attributes and Blocks sections of a block page.
func MemberExcerpt(page []byte) []byte {
	lines := pageLines(page)

	var (
		out      []string
		section  string
		mark     byte
		fenceLen int
	)

	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		inside := fenceLen > 0

		var fenceLine bool

		mark, fenceLen, fenceLine = nextFence(trimmed, mark, fenceLen)
		if !inside && !fenceLine {
			if heading, ok := strings.CutPrefix(trimmed, "## "); ok {
				section = ""
				if heading == sectionAttributes || heading == sectionBlocks {
					section = heading
				}
			}
		}

		if section == "" {
			continue
		}

		out = append(out, line)
	}

	if len(out) == 0 {
		return nil
	}

	return []byte(asciiDocs(strings.Join(out, "\n") + "\n"))
}

func pageLines(page []byte) []string {
	return strings.Split(strings.ReplaceAll(string(page), "\r\n", "\n"), "\n")
}

// memberDescription returns the text of the member that starts at lines[start], and the line the caller reads next.
func memberDescription(lines []string, start int) (string, int) {
	var parts []string

	i := start

	for i < len(lines) && len(parts) < maxMemberLines {
		line := strings.TrimSpace(lines[i])

		if _, _, ok := fenceMark(line); ok || strings.HasPrefix(line, "##") {
			break
		}

		if line == "" {
			if len(parts) == 0 {
				i++

				continue
			}

			next := i + 1
			for next < len(lines) && strings.TrimSpace(lines[next]) == "" {
				next++
			}

			if next < len(lines) && isBullet(strings.TrimSpace(lines[next])) {
				i = next

				continue
			}

			break
		}

		parts = append(parts, line)
		i++
	}

	text := markdownEscape.ReplaceAllString(strings.Join(parts, "\n"), "$1")

	return asciiDocs(text), i
}

// ParseListing returns the items a Blocks, Functions, or Attributes page lists, grouped by config.
func ParseListing(page []byte) (map[Config][]Item, error) {
	var configs []Config

	parsed := map[Config][]Item{}
	count := 0

	var (
		mark     byte
		fenceLen int
	)

	for _, line := range pageLines(page) {
		line = strings.TrimSpace(line)

		var fenceLine bool

		mark, fenceLen, fenceLine = nextFence(line, mark, fenceLen)
		if fenceLine || fenceLen > 0 {
			continue
		}

		if heading, ok := strings.CutPrefix(line, "## "); ok {
			configs = listingConfigs(heading)

			continue
		}

		if len(configs) == 0 {
			continue
		}

		m := listingLine.FindStringSubmatch(line)
		if m == nil || m[1] != m[3] {
			continue
		}

		if count == MaxIndexItems {
			return nil, ErrTooManyItems
		}

		count++

		item := Item{
			Kind:        Kind(m[2]),
			Name:        m[1],
			Description: asciiDocs(markdownEscape.ReplaceAllString(m[4], "$1")),
		}

		for _, cfg := range configs {
			parsed[cfg] = append(parsed[cfg], item)
		}
	}

	if count == 0 {
		return nil, ErrEmptyIndex
	}

	return parsed, nil
}

func listingConfigs(heading string) []Config {
	switch heading {
	case "Unit blocks", "Unit attributes":
		return []Config{ConfigUnit}
	case "Stack blocks":
		return []Config{ConfigStack}
	case "Terragrunt functions":
		return Configs
	default:
		return nil
	}
}

func sectionEnd(lines []string, start int) int {
	var (
		mark     byte
		fenceLen int
	)

	for i := start; i < len(lines); i++ {
		line := strings.TrimSpace(lines[i])

		var fenceLine bool

		mark, fenceLen, fenceLine = nextFence(line, mark, fenceLen)
		if fenceLine || fenceLen > 0 {
			continue
		}

		if strings.HasPrefix(line, "### ") || strings.HasPrefix(line, "## ") {
			return i
		}
	}

	return len(lines)
}

func memberOwner(pageBlock, description string) string {
	m := goesInside.FindStringSubmatch(description)
	if m == nil {
		return pageBlock
	}

	return m[1]
}

func alsoInside(description string) (string, bool) {
	m := alsoInsidePattern.FindStringSubmatch(description)
	if m == nil {
		return "", false
	}

	return m[1], true
}

type listedAttribute struct {
	name string
	desc string
}

func listedAttributes(lines []string) []listedAttribute {
	var attrs []listedAttribute

	inList := false

	var (
		mark     byte
		fenceLen int
	)

	for _, line := range lines {
		line = strings.TrimSpace(line)

		var fenceLine bool

		mark, fenceLen, fenceLine = nextFence(line, mark, fenceLen)
		if fenceLine || fenceLen > 0 {
			continue
		}

		if line == "Attributes:" {
			inList = true

			continue
		}

		if !inList {
			continue
		}

		m := listedAttr.FindStringSubmatch(line)
		if m != nil {
			attrs = append(attrs, listedAttribute{
				name: m[1],
				desc: asciiDocs(markdownEscape.ReplaceAllString(m[2], "$1")),
			})

			continue
		}

		if len(attrs) == 0 || line == "" {
			continue
		}

		last := &attrs[len(attrs)-1]
		last.desc += "\n" + asciiDocs(markdownEscape.ReplaceAllString(line, "$1"))
	}

	return attrs
}

func appendMember(items []Item, item Item) []Item {
	if item.Description == "" {
		return items
	}

	return append(items, item)
}

func isBullet(line string) bool {
	return strings.HasPrefix(line, "- ") || strings.HasPrefix(line, "* ")
}

const minFenceLen = 3

func nextFence(line string, mark byte, length int) (byte, int, bool) {
	char, n, ok := fenceMark(line)
	if length == 0 {
		if !ok {
			return 0, 0, false
		}

		return char, n, true
	}

	if ok && char == mark && n >= length && fenceOnly(line, mark) {
		return 0, 0, true
	}

	return mark, length, true
}

func fenceMark(line string) (byte, int, bool) {
	if line == "" {
		return 0, 0, false
	}

	mark := line[0]
	if mark != '`' && mark != '~' {
		return 0, 0, false
	}

	n := 0
	for n < len(line) && line[n] == mark {
		n++
	}

	if n < minFenceLen {
		return 0, 0, false
	}

	return mark, n, true
}

func fenceOnly(line string, mark byte) bool {
	if line == "" {
		return false
	}

	for i := range len(line) {
		if line[i] != mark {
			return false
		}
	}

	return true
}

func asciiDocs(s string) string {
	var b strings.Builder

	for _, r := range s {
		switch r {
		case '\u2018', '\u2019':
			b.WriteByte('\'')
		case '\u201c', '\u201d':
			b.WriteByte('"')
		case '\u2013', '\u2014':
			b.WriteByte('-')
		case '\u2026':
			b.WriteString("...")
		case '\u00a0':
			b.WriteByte(' ')
		default:
			if r <= unicode.MaxASCII {
				b.WriteRune(r)
			}
		}
	}

	return b.String()
}
