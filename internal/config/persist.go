package config

import (
	"fmt"
	"os"
	"path/filepath"

	"gopkg.in/yaml.v3"
)

// AppendAgent adds one agent to the file's agents list, leaving the rest of the file as it is.
func AppendAgent(path string, agent AgentConfig) error {
	return editYAML(path, func(root *yaml.Node) error {
		var node yaml.Node
		if err := node.Encode(agent); err != nil {
			return err
		}
		agents := mapValue(root, "agents", yaml.SequenceNode)
		agents.Content = append(agents.Content, &node)
		return nil
	})
}

// SaveOrchestrator stores the chosen orchestrator so the next launch starts with it.
func SaveOrchestrator(path, agentID, model string) error {
	return editYAML(path, func(root *yaml.Node) error {
		section := mapValue(root, "orchestrator", yaml.MappingNode)
		setScalar(section, "agent_id", agentID)
		setScalar(section, "model", model)
		return nil
	})
}

// SaveRules persists the rules section (general rules and tool rules) to the config file.
func SaveRules(path string, rules RulesConfig) error {
	return editYAML(path, func(root *yaml.Node) error {
		var node yaml.Node
		if err := node.Encode(rules); err != nil {
			return err
		}
		setNode(root, "rules", &node)
		return nil
	})
}

// UpdateAgent replaces an existing agent entry by ID in the config file.
func UpdateAgent(path string, agent AgentConfig) error {
	return editYAML(path, func(root *yaml.Node) error {
		agents := mapValue(root, "agents", yaml.SequenceNode)
		var encoded yaml.Node
		if err := encoded.Encode(agent); err != nil {
			return err
		}
		for i, item := range agents.Content {
			if scalarValue(item, "id") == agent.ID {
				agents.Content[i] = &encoded
				return nil
			}
		}
		agents.Content = append(agents.Content, &encoded)
		return nil
	})
}

func setNode(root *yaml.Node, key string, value *yaml.Node) {
	for i := 0; i+1 < len(root.Content); i += 2 {
		if root.Content[i].Value == key {
			root.Content[i+1] = value
			return
		}
	}
	root.Content = append(root.Content, &yaml.Node{Kind: yaml.ScalarNode, Value: key}, value)
}

func scalarValue(mapping *yaml.Node, key string) string {
	if mapping == nil || mapping.Kind != yaml.MappingNode {
		return ""
	}
	for i := 0; i+1 < len(mapping.Content); i += 2 {
		if mapping.Content[i].Value == key {
			return mapping.Content[i+1].Value
		}
	}
	return ""
}

func readYAMLDoc(path string) (*yaml.Node, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var doc yaml.Node
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return nil, fmt.Errorf("parse %s: %w", path, err)
	}
	if doc.Kind != yaml.DocumentNode || len(doc.Content) != 1 || doc.Content[0].Kind != yaml.MappingNode {
		return nil, fmt.Errorf("%s is not a YAML mapping", path)
	}
	return &doc, nil
}

func editYAML(path string, mutate func(root *yaml.Node) error) error {
	doc, err := readYAMLDoc(path)
	if err != nil {
		return err
	}
	if err := mutate(doc.Content[0]); err != nil {
		return err
	}
	out, err := yaml.Marshal(doc)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".agents-*.yaml")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(out); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmp.Name(), 0o600); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

// mapValue returns the value node for key, creating an empty node of kind when missing.
func mapValue(root *yaml.Node, key string, kind yaml.Kind) *yaml.Node {
	for i := 0; i+1 < len(root.Content); i += 2 {
		if root.Content[i].Value == key {
			return root.Content[i+1]
		}
	}
	root.Content = append(root.Content, &yaml.Node{Kind: yaml.ScalarNode, Value: key}, &yaml.Node{Kind: kind})
	return root.Content[len(root.Content)-1]
}

func setScalar(section *yaml.Node, key, value string) {
	for i := 0; i+1 < len(section.Content); i += 2 {
		if section.Content[i].Value == key {
			section.Content[i+1] = &yaml.Node{Kind: yaml.ScalarNode, Value: value}
			return
		}
	}
	section.Content = append(section.Content, &yaml.Node{Kind: yaml.ScalarNode, Value: key}, &yaml.Node{Kind: yaml.ScalarNode, Value: value})
}
