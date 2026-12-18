// Command snapshotgen updates the index pages and variable pages compiled into terragrunt-ls from
// the docs site. `go generate ./internal/docs` runs it from the docs package's
// directory.
package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode"

	"terragrunt-ls/internal/docs"
)

const (
	snapshotPerm    = 0o644
	snapshotDirPerm = 0o755
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run() error {
	base, err := url.Parse(docs.DefaultBaseURL)
	if err != nil {
		return err
	}

	client := &http.Client{Timeout: docs.FetchTimeout}
	membersOnly := slices.Contains(os.Args[1:], "-members")

	if !membersOnly {
		for _, cfg := range docs.Configs {
			if err := update(client, base, string(cfg), docs.ParseIndex); err != nil {
				return err
			}
		}

		for _, v := range docs.Variables {
			parse := func(page []byte) ([]docs.Item, error) { return docs.ParseVariable(v, page) }

			if err := update(client, base, string(docs.KindVariable)+"/"+v.Name, parse); err != nil {
				return err
			}
		}
	}

	if err := updateListings(client, base); err != nil {
		return err
	}

	return updateBlockMembers(client, base)
}

// update writes the page at `/reference/hcl/<name>.md` to `snapshot/<name>.md` once parse accepts it.
func update(client *http.Client, base *url.URL, name string, parse func(page []byte) ([]docs.Item, error)) error {
	urlPath := "/reference/hcl/" + name + ".md"

	page, err := docs.Fetch(context.Background(), client, base, urlPath, "")
	if err != nil {
		return err
	}

	if _, err := parse(page.Body); err != nil {
		return fmt.Errorf("%s: %w", urlPath, err)
	}

	return os.WriteFile(filepath.Join("snapshot", filepath.FromSlash(name)+".md"), page.Body, snapshotPerm)
}

func updateListings(client *http.Client, base *url.URL) error {
	for _, name := range []string{"blocks", "functions", "attributes"} {
		page, err := docs.Fetch(context.Background(), client, base, "/reference/hcl/"+name+".md", "")
		if err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}

		body := []byte(foldASCII(string(page.Body)))

		if _, err := docs.ParseListing(body); err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}

		if err := os.WriteFile(filepath.Join("snapshot", name+".md"), body, snapshotPerm); err != nil {
			return err
		}
	}

	return nil
}

func foldASCII(s string) string {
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

func updateBlockMembers(client *http.Client, base *url.URL) error {
	names, err := blockNames()
	if err != nil {
		return err
	}

	dir := filepath.Join("snapshot", "blocks")
	if err := os.MkdirAll(dir, snapshotDirPerm); err != nil {
		return err
	}

	for _, name := range names {
		if err := updateBlock(client, base, dir, name); err != nil {
			return err
		}
	}

	return nil
}

func blockNames() ([]string, error) {
	var names []string

	for _, cfg := range docs.Configs {
		body, err := os.ReadFile(filepath.Join("snapshot", string(cfg)+".md"))
		if err != nil {
			return nil, err
		}

		items, err := docs.ParseIndex(body)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", cfg, err)
		}

		for _, item := range items {
			if item.Kind == docs.KindBlock {
				names = append(names, item.Name)
			}
		}
	}

	listing, err := os.ReadFile(filepath.Join("snapshot", "blocks.md"))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}

	if err == nil {
		parsed, err := docs.ParseListing(listing)
		if err != nil {
			return nil, err
		}

		for _, items := range parsed {
			for _, item := range items {
				if item.Kind == docs.KindBlock {
					names = append(names, item.Name)
				}
			}
		}
	}

	slices.Sort(names)

	return slices.Compact(names), nil
}

func updateBlock(client *http.Client, base *url.URL, dir, name string) error {
	page, err := docs.Fetch(context.Background(), client, base, "/reference/hcl/blocks/"+name+".md", "")
	if err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}

	if len(bytes.TrimSpace(page.Body)) == 0 {
		return fmt.Errorf("%s: %w", name, docs.ErrEmptyIndex)
	}

	path := filepath.Join(dir, name+".md")
	excerpt := docs.MemberExcerpt(page.Body)

	if len(excerpt) == 0 {
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}

		return nil
	}

	if _, err := docs.ParseBlockMembers(name, excerpt); err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}

	return os.WriteFile(path, excerpt, snapshotPerm)
}
