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

func editYAML(path string, mutate func(root *yaml.Node) error) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	var doc yaml.Node
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return fmt.Errorf("parse %s: %w", path, err)
	}
	if doc.Kind != yaml.DocumentNode || len(doc.Content) != 1 || doc.Content[0].Kind != yaml.MappingNode {
		return fmt.Errorf("%s is not a YAML mapping", path)
	}
	if err := mutate(doc.Content[0]); err != nil {
		return err
	}
	out, err := yaml.Marshal(&doc)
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
