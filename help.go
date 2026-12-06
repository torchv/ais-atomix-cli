package main

import (
	"crypto/sha256"
	_ "embed"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

//go:embed command-help.txt
var commandHelp string

var helpTopics = func() map[string]string {
	topics := make(map[string]string)
	for _, section := range strings.Split(strings.TrimPrefix(commandHelp, "## "), "\n## ") {
		name, body, _ := strings.Cut(section, "\n")
		topics[name] = strings.TrimSpace(body)
	}
	return topics
}()

func wantsHelp(args []string) bool {
	for _, arg := range args {
		switch arg {
		case "--":
			return false
		case "-h", "--help":
			return true
		}
	}
	return false
}

func localHelp(args []string) error {
	name := args[0]
	hasChild := len(args) > 1 && !strings.HasPrefix(args[1], "-")
	if hasChild {
		switch name {
		case "execute":
			return capabilityHelp(args[1])
		case "kb", "file", "capabilities", "config":
			child := args[1]
			if name == "kb" {
				switch child {
				case "dir":
					child = "ls"
				case "s":
					child = "search"
				case "sum":
					child = "summary"
				}
			}
			name += " " + child
		}
	}
	if page, ok := helpTopics[name]; ok {
		fmt.Println(page)
		return nil
	}
	if args[0] == "kb" && hasChild {
		return capabilityHelp("kb." + args[1])
	}
	return fail(2, "unknown help topic")
}

type capabilityDoc struct {
	Name        string          `json:"name"`
	Description string          `json:"description,omitempty"`
	Schema      json.RawMessage `json:"inputSchema"`
}

func docPath(name string) (string, error) {
	root := os.Getenv("ATOMIX_HELP_CACHE_DIR")
	if root == "" {
		userCache, err := os.UserCacheDir()
		if err != nil {
			return "", err
		}
		root = filepath.Join(userCache, "ais-atomix", "help-v1")
	}
	return filepath.Join(root, fmt.Sprintf("%x.json", sha256.Sum256([]byte(name)))), nil
}

// Each atomic replacement contains only one capability's documentation.
func cacheDoc(doc capabilityDoc) {
	if !capabilityName.MatchString(doc.Name) || len(doc.Schema) == 0 || doc.Schema[0] != '{' {
		return
	}
	path, err := docPath(doc.Name)
	if err != nil || os.MkdirAll(filepath.Dir(path), 0700) != nil {
		return
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".doc-*")
	if err != nil {
		return
	}
	defer os.Remove(tmp.Name())
	writeErr := json.NewEncoder(tmp).Encode(doc)
	closeErr := tmp.Close()
	if writeErr == nil && closeErr == nil {
		_ = os.Rename(tmp.Name(), path)
	}
}

func cacheDiscovery(kind string, data json.RawMessage) {
	if kind == "catalog" {
		var page struct{ Items []capabilityDoc }
		if json.Unmarshal(data, &page) == nil {
			for _, doc := range page.Items {
				cacheDoc(doc)
			}
		}
		return
	}
	if _, name, ok := strings.Cut(kind, "/"); ok {
		var doc capabilityDoc
		if json.Unmarshal(data, &doc) == nil && (doc.Name == "" || doc.Name == name) {
			doc.Name = name
			cacheDoc(doc)
		}
	}
}

func capabilityHelp(name string) error {
	if !capabilityName.MatchString(name) {
		return fail(2, "invalid capability name")
	}
	path, err := docPath(name)
	var doc capabilityDoc
	if err == nil {
		data, err := os.ReadFile(path)
		if err == nil {
			_ = json.Unmarshal(data, &doc)
		}
	}
	var schema struct {
		Properties map[string]struct {
			Type string
			Enum []any
		}
	}
	if doc.Name != name || json.Unmarshal(doc.Schema, &schema) != nil {
		return fail(2, "暂无本地参数定义。联网后运行 atomix capabilities describe "+name+" 更新缓存。")
	}
	example := make(map[string]any)
	for key, field := range schema.Properties {
		var value any = "示例"
		switch field.Type {
		case "integer", "number":
			value = 1
		case "boolean":
			value = true
		case "array":
			value = []any{}
		case "object":
			value = map[string]any{}
		}
		if len(field.Enum) > 0 {
			value = field.Enum[0]
		}
		example[key] = value
	}
	input, _ := json.Marshal(example)
	pretty, _ := json.MarshalIndent(doc.Schema, "", "  ")
	fmt.Printf("atomix execute %s --stdin\n%s\n参数定义\n%s\n示例（按实际参数填写）\n  atomix execute %s --stdin <<'JSON'\n%s\nJSON\n", name, strings.Map(func(r rune) rune {
		if r < 32 && r != '\n' && r != '\t' || r >= 127 && r <= 159 {
			return -1
		}
		return r
	}, doc.Description), pretty, name, input)
	return nil
}
