package guides

import (
	"crypto/sha1"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

// entry is one starter document: file stem, key, parent key and pin.
type entry struct {
	stem   string
	key    string
	parent string
	pinned bool
}

var entries = []entry{
	{"01-welcome", "welcome", "", false},
	{"02-writing", "writing", "", false},
	{"03-books", "books", "", false},
}

var namespace = [16]byte{0x6f, 0x7c, 0x1e, 0x9a, 0x9d, 0x0b, 0x4a, 0x51, 0x8c, 0x7e, 0x2a, 0x1d, 0x3b, 0x4c, 0x5e, 0x6f}

func uuid5(name string) string {
	h := sha1.New()
	h.Write(namespace[:])
	h.Write([]byte(name))
	sum := h.Sum(nil)[:16]
	sum[6] = sum[6]&0x0f | 0x50
	sum[8] = sum[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", sum[0:4], sum[4:6], sum[6:8], sum[8:10], sum[10:16])
}

func esc(s string) string {
	s = strings.ReplaceAll(s, "&", "&amp;")
	s = strings.ReplaceAll(s, "<", "&lt;")
	return strings.ReplaceAll(s, ">", "&gt;")
}

var (
	titleRE     = regexp.MustCompile(`(?s)<title[^>]*>(.*?)</title>`)
	tagRE       = regexp.MustCompile(`<[^>]+>`)
	docRE       = regexp.MustCompile(`\{\{doc:([a-z-]+)\}\}`)
	reminderRE  = regexp.MustCompile(`\{\{reminder:([0-9-]+ [0-9:]+)\}\}`)
	reminderDay = regexp.MustCompile(`\{\{reminder-day:([0-9-]+)\}\}`)
	countdownRE = regexp.MustCompile(`\{\{countdown:([0-9-]+ [0-9:]+)\}\}`)
	buttonRE    = regexp.MustCompile(`\{\{button:([^}]+)\}\}`)
	leftoverRE  = regexp.MustCompile(`\{\{[^}]*\}\}`)
	coverRE     = regexp.MustCompile(`cover="covers/([^"]+)"`)
)

func plainTitle(x string) string {
	match := titleRE.FindStringSubmatch(x)
	title := ""
	if match != nil {
		title = tagRE.ReplaceAllString(match[1], "")
	}
	title = strings.ReplaceAll(title, "&amp;", "&")
	title = strings.ReplaceAll(title, "&lt;", "<")
	return strings.ReplaceAll(title, "&gt;", ">")
}

func local(value string) time.Time {
	parsed, err := time.ParseInLocation("2006-01-02 15:04", value, time.Local)
	if err != nil {
		panic(err)
	}
	return parsed
}

// Build writes the starter library for one language into out.
func Build(root, out, language string) error {
	if language != "en" && language != "zh" {
		return fmt.Errorf("guide language must be en or zh")
	}
	here := filepath.Join(root, "shared-mock", "guides")
	out, err := filepath.Abs(out)
	if err != nil {
		return err
	}
	if entries, err := os.ReadDir(out); err == nil && len(entries) > 0 {
		return fmt.Errorf("%s is not empty", out)
	}
	ids := map[string]string{}
	for _, item := range entries {
		ids[item.key] = uuid5(item.key)
	}
	source := filepath.Join(here, "src")
	if language == "zh" {
		source = filepath.Join(here, "src-zh")
	}
	names, err := filepath.Glob(filepath.Join(source, "*.xml"))
	if err != nil {
		return err
	}
	sort.Strings(names)
	srcs := map[string]string{}
	for _, path := range names {
		stem := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
		key := ""
		for _, item := range entries {
			if item.stem == stem {
				key = item.key
			}
		}
		if key == "" {
			continue
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		srcs[key] = string(raw)
	}
	for _, item := range entries {
		if _, ok := srcs[item.key]; !ok {
			return fmt.Errorf("no source for %s", item.key)
		}
	}
	titles := map[string]string{}
	for key, x := range srcs {
		titles[key] = plainTitle(x)
	}
	now := time.Now().Unix()
	covers := map[string]bool{}
	fill := func(x string) (string, error) {
		x = docRE.ReplaceAllStringFunc(x, func(m string) string {
			key := docRE.FindStringSubmatch(m)[1]
			if _, ok := ids[key]; !ok {
				panic("unknown doc " + key)
			}
			return `<cite type="doc" doc-id="` + ids[key] + `" file-type="docx">` + esc(titles[key]) + `</cite>`
		})
		x = reminderRE.ReplaceAllStringFunc(x, func(m string) string {
			d := local(reminderRE.FindStringSubmatch(m)[1])
			ms := d.UnixMilli()
			return fmt.Sprintf(`<time expire-time="%d" notify-time="%d" should-notify="true">%s</time>`, ms, ms, d.Format("2006-01-02 15:04"))
		})
		x = reminderDay.ReplaceAllStringFunc(x, func(m string) string {
			day := reminderDay.FindStringSubmatch(m)[1]
			d, n := local(day+" 23:59"), local(day+" 09:00")
			return fmt.Sprintf(`<time expire-time="%d" notify-time="%d" should-notify="true" is-whole-day="true">%s</time>`,
				d.UnixMilli(), n.UnixMilli(), d.Format("2006-01-02"))
		})
		x = countdownRE.ReplaceAllStringFunc(x, func(m string) string {
			d := local(countdownRE.FindStringSubmatch(m)[1])
			start := now * 1000
			duration := floorDiv(d.UnixMilli()-start, 1000) + 1
			return fmt.Sprintf(`<countdown duration="%d" start-time="%d" notify="true" color="#4E83FD" timing="date" date="%s" time="%s"/>`,
				duration, start, d.Format("2006-01-02"), d.Format("15:04"))
		})
		x = buttonRE.ReplaceAllStringFunc(x, func(m string) string {
			parts := strings.SplitN(buttonRE.FindStringSubmatch(m)[1], "|", 4)
			for len(parts) < 4 {
				parts = append(parts, "")
			}
			action, url, text, color := parts[0], parts[1], parts[2], parts[3]
			src := ""
			if url != "" {
				src = ` src="` + esc(url) + `"`
			}
			return `<button action="` + action + `"` + src + ` background-color="` + color + `">` + esc(text) + `</button>`
		})
		if leftover := leftoverRE.FindString(x); leftover != "" {
			return "", fmt.Errorf("unfilled placeholder %s", leftover)
		}
		x = coverRE.ReplaceAllStringFunc(x, func(m string) string {
			name := coverRE.FindStringSubmatch(m)[1]
			covers[name] = true
			return `cover="assets/guides/covers/` + name + `"`
		})
		return x, nil
	}
	if err := os.MkdirAll(filepath.Join(out, "docs"), 0o755); err != nil {
		return err
	}
	index := map[string]any{}
	for i, item := range entries {
		filled, err := fill(srcs[item.key])
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(out, "docs", ids[item.key]+".xml"), []byte(filled), 0o644); err != nil {
			return err
		}
		modified := now - 60*int64(i)
		meta := map[string]any{"created": now - 3600 + int64(i), "modified": modified, "pinned": item.pinned, "opened": modified}
		if item.parent != "" {
			meta["parent"] = ids[item.parent]
		}
		index[ids[item.key]] = meta
	}
	data, err := jsonIndent(index)
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(out, "index.json"), data, 0o644); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(out, "format.json"), []byte("{\n  \"format\": 1\n}"), 0o644); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Join(out, "assets"), 0o755); err != nil {
		return err
	}
	if len(covers) > 0 {
		coverDir := filepath.Join(out, "assets", "guides", "covers")
		if err := os.MkdirAll(coverDir, 0o755); err != nil {
			return err
		}
		names := make([]string, 0, len(covers))
		for name := range covers {
			names = append(names, name)
		}
		sort.Strings(names)
		for _, name := range names {
			data, err := os.ReadFile(filepath.Join(root, "assets", "covers", name))
			if err != nil {
				return err
			}
			if err := os.WriteFile(filepath.Join(coverDir, name), data, 0o644); err != nil {
				return err
			}
		}
	}
	fmt.Println(out)
	return nil
}

func floorDiv(a, b int64) int64 {
	q := a / b
	if (a%b != 0) && ((a < 0) != (b < 0)) {
		q--
	}
	return q
}
