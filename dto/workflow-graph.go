package dto

import (
	"encoding/json"
	"fmt"

	"github.com/cermuel/outpost/model"
	"github.com/cermuel/outpost/validation"
	"github.com/gin-gonic/gin/binding"
)

type GraphError struct {
	Message string
	Details map[string]string
}

func (e *GraphError) Error() string { return e.Message }

func ValidateGraph(raw json.RawMessage, trigger model.WorkflowTrigger, strict bool) error {
	details := map[string]string{}
	fail := func() error {
		if len(details) == 0 {
			return nil
		}
		return &GraphError{Message: "Workflow graph is invalid", Details: details}
	}

	var g WorkflowGraph
	if len(raw) > 0 && string(raw) != "null" {
		if err := json.Unmarshal(raw, &g); err != nil {
			details["graph"] = "must be an object with nodes and edges"
			return fail()
		}
	}

	nodes := make(map[string]WorkflowNode, len(g.Nodes))
	var triggerID string
	triggers := 0

	for i, n := range g.Nodes {
		if n.ID == "" {
			details[fmt.Sprintf("nodes.%d.id", i)] = "is required"
			continue
		}
		key := "nodes." + n.ID
		if _, dup := nodes[n.ID]; dup {
			details[key+".id"] = "must be unique"
			continue
		}
		nodes[n.ID] = n

		cfg := configFor(n.Kind)
		if cfg == nil {
			details[key+".kind"] = "must be one of: trigger, wait, condition, email, webhook"
			continue
		}
		if n.Kind == model.NodeTrigger {
			triggers++
			triggerID = n.ID
		}

		rawCfg := n.Config
		if len(rawCfg) == 0 || string(rawCfg) == "null" {
			rawCfg = json.RawMessage("{}")
		}
		if err := json.Unmarshal(rawCfg, cfg); err != nil {
			details[key+".config"] = "has the wrong shape for a " + string(n.Kind) + " node"
			continue
		}

		if !strict {
			continue
		}
		if err := binding.Validator.ValidateStruct(cfg); err != nil {
			_, fields := validation.Explain(err)
			for f, msg := range fields {
				details[key+".config."+f] = msg
			}
		}
		if tc, ok := cfg.(*TriggerConfig); ok && tc.Event != "" && tc.Event != trigger {
			details[key+".config.event"] = "must match the workflow trigger (" + string(trigger) + ")"
		}
	}

	if triggers > 1 {
		details["graph.trigger"] = "only one trigger node is allowed"
	}

	edgeIDs := make(map[string]bool, len(g.Edges))
	usedPorts := map[string]bool{}
	next := map[string][]string{}

	for i, e := range g.Edges {
		key := fmt.Sprintf("edges.%d", i)
		if e.ID != "" {
			key = "edges." + e.ID
			if edgeIDs[e.ID] {
				details[key+".id"] = "must be unique"
				continue
			}
			edgeIDs[e.ID] = true
		} else {
			details[key+".id"] = "is required"
			continue
		}

		from, okFrom := nodes[e.From]
		to, okTo := nodes[e.To]
		if !okFrom {
			details[key+".from"] = "must reference an existing node"
		}
		if !okTo {
			details[key+".to"] = "must reference an existing node"
		}
		if !okFrom || !okTo {
			continue
		}
		if e.From == e.To {
			details[key+".to"] = "a node cannot connect to itself"
			continue
		}
		if to.Kind == model.NodeTrigger {
			details[key+".to"] = "nothing can connect into the trigger"
			continue
		}

		if from.Kind == model.NodeCondition {
			if e.Port != model.PortYes && e.Port != model.PortNo {
				details[key+".port"] = "must be yes or no for a condition node"
				continue
			}
		} else if e.Port != model.PortOut {
			details[key+".port"] = "must be out"
			continue
		}

		portKey := e.From + ":" + string(e.Port)
		if usedPorts[portKey] {
			details[key+".port"] = "this port is already connected"
			continue
		}
		usedPorts[portKey] = true
		next[e.From] = append(next[e.From], e.To)
	}

	if !strict || len(details) > 0 {
		return fail()
	}

	if triggers == 0 {
		details["graph.trigger"] = "add a trigger node"
		return fail()
	}
	if len(nodes) < 2 {
		details["graph.nodes"] = "add at least one step after the trigger"
		return fail()
	}
	if hasCycle(nodes, next) {
		details["graph.edges"] = "workflow cannot contain a loop"
		return fail()
	}

	reached := map[string]bool{triggerID: true}
	queue := []string{triggerID}
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		for _, nxt := range next[cur] {
			if !reached[nxt] {
				reached[nxt] = true
				queue = append(queue, nxt)
			}
		}
	}
	for id := range nodes {
		if !reached[id] {
			details["nodes."+id] = "is not connected to the trigger"
		}
	}

	return fail()
}

func configFor(kind model.NodeKind) any {
	switch kind {
	case model.NodeTrigger:
		return &TriggerConfig{}
	case model.NodeWait:
		return &WaitConfig{}
	case model.NodeCondition:
		return &ConditionConfig{}
	case model.NodeEmail:
		return &EmailConfig{}
	case model.NodeWebhook:
		return &WebhookConfig{}
	}
	return nil
}

func hasCycle(nodes map[string]WorkflowNode, next map[string][]string) bool {
	const (
		unvisited = iota
		visiting
		done
	)
	state := make(map[string]int, len(nodes))
	var visit func(id string) bool
	visit = func(id string) bool {
		state[id] = visiting
		for _, nxt := range next[id] {
			if state[nxt] == visiting {
				return true
			}
			if state[nxt] == unvisited && visit(nxt) {
				return true
			}
		}
		state[id] = done
		return false
	}
	for id := range nodes {
		if state[id] == unvisited && visit(id) {
			return true
		}
	}
	return false
}
