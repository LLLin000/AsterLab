package asterdoc

import (
	"strings"

	coreasterdoc "github.com/LLLin000/AsterCore/asterdoc"
	"gopkg.in/yaml.v3"
)

func localPlateToCorePlate(p *Plate) *coreasterdoc.Plate {
	if p == nil {
		return nil
	}
	out := &coreasterdoc.Plate{
		Kind:          p.Kind,
		ID:            p.ID,
		Schema:        p.Schema,
		Title:         p.Title,
		Format:        p.Format,
		Topology:      p.Topology,
		Rows:          p.Rows,
		Columns:       p.Columns,
		Assay:         p.Assay,
		Timepoint:     p.Timepoint,
		SampleLinkage: p.SampleLinkage,
		ExcludedWells: append([]string(nil), p.ExcludedWells...),
		PinnedWells:   append([]string(nil), p.PinnedWells...),
	}
	if p.Groups != nil {
		out.Groups = make(map[string][]string, len(p.Groups))
		for k, v := range p.Groups {
			out.Groups[k] = append([]string(nil), v...)
		}
	}
	if p.Samples != nil {
		out.Samples = make(map[string]string, len(p.Samples))
		for k, v := range p.Samples {
			out.Samples[k] = v
		}
	}
	if p.Replicates != nil {
		out.Replicates = make(map[string]int, len(p.Replicates))
		for k, v := range p.Replicates {
			out.Replicates[k] = v
		}
	}
	if p.Roles != nil {
		out.Roles = make(map[string]string, len(p.Roles))
		for k, v := range p.Roles {
			out.Roles[k] = v
		}
	}
	if p.Factors != nil {
		out.Factors = make(map[string]map[string]string, len(p.Factors))
		for dim, m := range p.Factors {
			sub := make(map[string]string, len(m))
			for k, v := range m {
				sub[k] = v
			}
			out.Factors[dim] = sub
		}
	}
	if p.Layers != nil {
		out.Layers = make(map[string]map[string]string, len(p.Layers))
		for dim, m := range p.Layers {
			sub := make(map[string]string, len(m))
			for k, v := range m {
				sub[k] = v
			}
			out.Layers[dim] = sub
		}
	}
	return out
}

func corePlateToLocalPlate(p *coreasterdoc.Plate) *Plate {
	if p == nil {
		return nil
	}
	out := &Plate{
		Kind:          p.Kind,
		ID:            p.ID,
		Schema:        p.Schema,
		Title:         p.Title,
		Format:        p.Format,
		Topology:      p.Topology,
		Rows:          p.Rows,
		Columns:       p.Columns,
		Assay:         p.Assay,
		Timepoint:     p.Timepoint,
		SampleLinkage: p.SampleLinkage,
		ExcludedWells: append([]string(nil), p.ExcludedWells...),
		PinnedWells:   append([]string(nil), p.PinnedWells...),
	}
	if p.Groups != nil {
		out.Groups = make(map[string][]string, len(p.Groups))
		for k, v := range p.Groups {
			out.Groups[k] = append([]string(nil), v...)
		}
	}
	if p.Samples != nil {
		out.Samples = make(map[string]string, len(p.Samples))
		for k, v := range p.Samples {
			out.Samples[k] = v
		}
	}
	if p.Replicates != nil {
		out.Replicates = make(map[string]int, len(p.Replicates))
		for k, v := range p.Replicates {
			out.Replicates[k] = v
		}
	}
	if p.Roles != nil {
		out.Roles = make(map[string]string, len(p.Roles))
		for k, v := range p.Roles {
			out.Roles[k] = v
		}
	}
	if p.Factors != nil {
		out.Factors = make(map[string]map[string]string, len(p.Factors))
		for dim, m := range p.Factors {
			sub := make(map[string]string, len(m))
			for k, v := range m {
				sub[k] = v
			}
			out.Factors[dim] = sub
		}
	}
	if p.Layers != nil {
		out.Layers = make(map[string]map[string]string, len(p.Layers))
		for dim, m := range p.Layers {
			sub := make(map[string]string, len(m))
			for k, v := range m {
				sub[k] = v
			}
			out.Layers[dim] = sub
		}
	}
	return out
}

func corePlateToLocalMap(p *coreasterdoc.Plate) map[string]any {
	if p == nil {
		return nil
	}
	raw, err := yaml.Marshal(p)
	if err != nil {
		return nil
	}
	var out map[string]any
	if err := yaml.Unmarshal(raw, &out); err != nil {
		return nil
	}
	if norm, ok := normalizeYAMLValue(out).(map[string]any); ok {
		return norm
	}
	return out
}

// FlattenModules returns top-level and step-nested modules in document order.
func FlattenModules(doc *Document) []Module {
	if doc == nil {
		return nil
	}
	flat, _ := flattenModules(doc.Modules)
	return flat
}

func filterCorePlateGroupsToDoc(doc *Document, p *coreasterdoc.Plate) {
	if p == nil {
		return
	}
	declared := map[string]bool{}
	var sampleFallback, ctrlFallback string
	if doc != nil {
		for _, g := range doc.GroupList() {
			if g.ID == "" {
				continue
			}
			declared[g.ID] = true
			if g.Role == "negative_control" || strings.Contains(g.ID, "ctrl") {
				if ctrlFallback == "" {
					ctrlFallback = g.ID
				}
			} else if sampleFallback == "" {
				sampleFallback = g.ID
			}
		}
	}
	if len(declared) == 0 {
		p.Groups = map[string][]string{}
		p.Samples = nil
		return
	}
	if sampleFallback == "" {
		for gid := range declared {
			sampleFallback = gid
			break
		}
	}
	if ctrlFallback == "" {
		ctrlFallback = sampleFallback
	}
	filtered := map[string][]string{}
	for gid, ws := range p.Groups {
		target := gid
		if !declared[target] {
			if strings.Contains(gid, "ctrl") || strings.Contains(gid, "neg") {
				target = ctrlFallback
			} else {
				target = sampleFallback
			}
		}
		filtered[target] = append(filtered[target], ws...)
	}
	p.Groups = filtered
}
