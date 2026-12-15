package config

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"

	yaml "go.yaml.in/yaml/v3"
)

func mappingValue(m *yaml.Node, key string) *yaml.Node {
	if m != nil && m.Kind == yaml.MappingNode {
		for i := 0; i < len(m.Content); i += 2 {
			if m.Content[i].Value == key {
				return m.Content[i+1]
			}
		}
	}
	return nil
}

func lastLine(n *yaml.Node) int {
	end := n.Line
	for _, c := range n.Content {
		end = max(end, lastLine(c))
	}
	return end
}

// Work on raw lines so comments, placeholders and unrelated YAML stay intact.
// Verify the edited document against the intended node tree before replacing it.
func migrateLayer(m *yaml.Node, lines []string, changes *[]string) error {
	if m.Kind != yaml.MappingNode {
		return fmt.Errorf("expected publisher mapping on line %d", m.Line)
	}
	flow := m.Style&yaml.FlowStyle != 0
	vars := mappingValue(m, "variables")
	var keep, moved []*yaml.Node
	var block []string
	insert := -1
	indent := m.Column + 1
	if vars != nil && len(vars.Content) > 0 {
		indent = vars.Content[0].Column - 1
		insert = lastLine(vars) - 1
	}
	for i := 0; i < len(m.Content); i += 2 {
		k, v := m.Content[i], m.Content[i+1]
		if commonPublisherKey(k.Value) {
			keep = append(keep, k, v)
			continue
		}
		// Editing an anchored map would also change every alias outside this layer.
		if m.Anchor != "" || (vars != nil && vars.Anchor != "") {
			return fmt.Errorf("line %d uses a shared YAML anchor, migrate this mapping manually", m.Line)
		}
		// A nested merge can already supply this key. Moving the legacy
		// value into that map would reverse the precedence of the two.
		if mappingValue(vars, "<<") != nil {
			return fmt.Errorf("line %d inherits variables via a YAML merge, migrate this mapping manually", vars.Line)
		}
		if k.Value == "<<" || (!flow && ((vars != nil && (vars.Kind != yaml.MappingNode || vars.Style&yaml.FlowStyle != 0)) || strings.TrimSpace(lines[k.Line-1][:k.Column-1]) != "")) {
			return fmt.Errorf("line %d has a mixed or merged mapping, move settings into variables manually", k.Line)
		}
		if insert < 0 {
			insert = k.Line - 1
		}
		*changes = append(*changes, fmt.Sprintf("line %d: %s -> variables.%s", k.Line, k.Value, k.Value))
		shadowed := mappingValue(vars, k.Value) != nil
		if !shadowed {
			moved = append(moved, k, v)
		}
		if flow {
			continue
		}
		start := k.Line - 1
		if k.HeadComment != "" && !shadowed {
			for start > 0 && strings.HasPrefix(strings.TrimLeft(lines[start-1], " "), "#") && strings.HasPrefix(lines[start-1], strings.Repeat(" ", k.Column-1)) {
				start--
			}
		}
		for j := start; j < lastLine(v); j++ {
			if !shadowed {
				if strings.TrimSpace(lines[j]) == "" {
					block = append(block, lines[j])
					lines[j] = ""
					continue
				}
				if len(lines[j]) < k.Column-1 {
					return fmt.Errorf("unexpected indentation on line %d", j+1)
				}
				block = append(block, strings.Repeat(" ", indent)+lines[j][k.Column-1:])
			}
			lines[j] = ""
		}
	}
	if len(m.Content) == len(keep) {
		return nil
	}
	if vars == nil {
		vars = &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
		keep = append(keep, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: "variables"}, vars)
		newline := "\n"
		if strings.Contains(strings.Join(lines, ""), "\r\n") {
			newline = "\r\n"
		}
		block = append([]string{strings.Repeat(" ", m.Column-1) + "variables:" + newline}, block...)
	}
	vars.Content = append(vars.Content, moved...)
	m.Content = keep
	if flow {
		if lastLine(m) != m.Line {
			return fmt.Errorf("line %d spans several lines, move settings into variables manually", m.Line)
		}
		vars.Style = yaml.FlowStyle
		line := lines[m.Line-1]
		prefix := string([]rune(line)[:m.Column-1])
		if !strings.HasSuffix(strings.TrimSpace(prefix), "-") && !strings.HasSuffix(strings.TrimSpace(prefix), ":") {
			return fmt.Errorf("line %d has nested inline maps, move settings into variables manually", m.Line)
		}
		// Preserve comments outside the mapping on their original lines.
		copyNode := *m
		copyNode.HeadComment, copyNode.FootComment = "", ""
		encoded, err := yaml.Marshal(&copyNode)
		if err != nil {
			return err
		}
		if strings.HasSuffix(line, "\r\n") {
			encoded = bytes.ReplaceAll(encoded, []byte("\n"), []byte("\r\n"))
		}
		lines[m.Line-1] = prefix + string(encoded)
	} else {
		lines[insert] += strings.Join(block, "")
	}
	return nil
}

func modernised(raw []byte) ([]byte, []string, error) {
	var doc yaml.Node
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		return nil, nil, err
	}
	if len(doc.Content) == 0 {
		return raw, nil, nil
	}
	root := doc.Content[0]
	var layers []*yaml.Node
	if pubs := mappingValue(root, "publishers"); pubs != nil {
		layers = append(layers, pubs.Content...)
	}
	if envs := mappingValue(root, "environments"); envs != nil {
		for _, e := range envs.Content {
			if ovs := mappingValue(e, "overrides"); ovs != nil {
				for i := 1; i < len(ovs.Content); i += 2 {
					layers = append(layers, ovs.Content[i])
				}
			}
		}
	}
	source := string(raw)
	if !strings.HasSuffix(source, "\n") {
		source += "\n"
	}
	lines := strings.SplitAfter(source, "\n")
	var changes []string
	for _, layer := range layers {
		if err := migrateLayer(layer, lines, &changes); err != nil {
			return nil, nil, err
		}
	}
	if len(changes) == 0 {
		return raw, nil, nil
	}
	updated := []byte(strings.Join(lines, ""))
	if !bytes.HasSuffix(raw, []byte("\n")) {
		updated = bytes.TrimSuffix(updated, []byte("\n"))
	}
	var expected, actual any
	if doc.Decode(&expected) != nil || yaml.Unmarshal(updated, &actual) != nil || !reflect.DeepEqual(expected, actual) {
		return nil, nil, fmt.Errorf("cannot safely migrate this YAML layout, original file unchanged")
	}
	return updated, changes, nil
}

// Modernise is a preview unless apply is explicit. Never serialise a loaded
// Config, which would materialise environment values and discard comments.
func Modernise(root string, apply bool) ([]string, error) {
	path := filepath.Join(root, ConfigFile)
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("refusing to replace non-regular %s", path)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	updated, changes, err := modernised(raw)
	if err != nil || !apply || len(changes) == 0 {
		return changes, err
	}
	f, err := os.CreateTemp(root, ".colophon-config-*")
	if err != nil {
		return nil, err
	}
	defer func() { _ = os.Remove(f.Name()) }()
	if _, err = f.Write(updated); err == nil {
		err = f.Chmod(info.Mode().Perm())
	}
	closeErr := f.Close()
	if err != nil {
		return nil, err
	}
	if closeErr != nil {
		return nil, closeErr
	}
	current, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if !bytes.Equal(current, raw) {
		return nil, fmt.Errorf("config changed while migrating, retry")
	}
	return changes, os.Rename(f.Name(), path)
}
