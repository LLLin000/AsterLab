package asterdoc

import (
	"fmt"
	"sort"
	"sync"

	coreasterdoc "github.com/LLLin000/AsterCore/asterdoc"
)

// ModuleSpec binds UI *View renderer callbacks to a core AsterDoc Descriptor & Validate func.
// All schema, descriptor, manifest, and validation contracts live in AsterCore/asterdoc.
type ModuleSpec struct {
	Descriptor
	Validate        func(data map[string]any) error
	Implementations map[string]RendererFunc
}

// RendererFunc renders a parsed module block onto a MyGo View.
type RendererFunc func(v *View, data map[string]any)

// Registry maps module kind@schema descriptors to MyGo View renderer callbacks.
type Registry struct {
	specs     map[string]ModuleSpec
	renderers map[string]RendererFunc
}

// NewRegistry creates an empty UI renderer registry.
func NewRegistry() *Registry {
	return &Registry{specs: map[string]ModuleSpec{}, renderers: map[string]RendererFunc{}}
}

func regKey(kind string, schema int) string { return fmt.Sprintf("%s@%d", kind, schema) }

func declaredRenderers(d Descriptor) map[string]string {
	out := map[string]string{}
	if d.Renderers == nil {
		return out
	}
	if d.Renderers.Design != "" {
		out["design"] = d.Renderers.Design
	}
	if d.Renderers.Document != "" {
		out["document"] = d.Renderers.Document
	}
	if d.Renderers.Run != "" {
		out["run"] = d.Renderers.Run
	}
	if d.Renderers.Static != "" {
		out["static"] = d.Renderers.Static
	}
	return out
}

// Register validates renderer contracts before registering a UI module spec.
func (r *Registry) Register(spec ModuleSpec) error {
	if spec.Kind == "" || spec.Schema <= 0 {
		return fmt.Errorf("module spec needs a kind and positive schema")
	}
	if spec.Validate == nil {
		return fmt.Errorf("module %s needs Validate", regKey(spec.Kind, spec.Schema))
	}
	id := regKey(spec.Kind, spec.Schema)
	if _, exists := r.specs[id]; exists {
		return fmt.Errorf("module %s is registered twice", id)
	}
	declared := map[string]bool{}
	for surface, rendererKey := range declaredRenderers(spec.Descriptor) {
		if rendererKey == "" {
			continue
		}
		declared[rendererKey] = true
		if spec.Implementations[rendererKey] == nil && r.renderers[rendererKey] == nil {
			return fmt.Errorf("module %s declares %s renderer %q without an implementation", id, surface, rendererKey)
		}
	}
	for rendererKey, fn := range spec.Implementations {
		if rendererKey == "" || fn == nil {
			return fmt.Errorf("module %s has an invalid renderer implementation", id)
		}
		if !declared[rendererKey] {
			return fmt.Errorf("module %s implements undeclared renderer %q", id, rendererKey)
		}
		if r.renderers[rendererKey] != nil {
			return fmt.Errorf("renderer key %q is already registered", rendererKey)
		}
	}
	r.specs[id] = spec
	for rendererKey, fn := range spec.Implementations {
		r.renderers[rendererKey] = fn
	}
	return nil
}

// RegisterRenderer installs a shared *View callback referenced by rendererKey.
func (r *Registry) RegisterRenderer(rendererKey string, fn RendererFunc) error {
	if rendererKey == "" || fn == nil {
		return fmt.Errorf("renderer key and implementation are required")
	}
	if r.renderers[rendererKey] != nil {
		return fmt.Errorf("renderer key %q is already registered", rendererKey)
	}
	r.renderers[rendererKey] = fn
	return nil
}

func (r *Registry) Renderer(rendererKey string) (RendererFunc, bool) {
	fn, ok := r.renderers[rendererKey]
	return fn, ok
}

func (r *Registry) HasRenderer(rendererKey string) bool {
	return rendererKey != "" && r.renderers[rendererKey] != nil
}

func (r *Registry) Lookup(kind string, schema int) (ModuleSpec, bool) {
	spec, ok := r.specs[regKey(kind, schema)]
	return spec, ok
}

func (r *Registry) Descriptors() []Descriptor {
	out := make([]Descriptor, 0, len(r.specs))
	for _, spec := range r.specs {
		out = append(out, spec.Descriptor)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Kind != out[j].Kind {
			return out[i].Kind < out[j].Kind
		}
		return out[i].Schema < out[j].Schema
	})
	return out
}

func (r *Registry) ManifestJSON() ([]byte, error) {
	return coreasterdoc.BuiltinRegistry().ManifestJSON()
}

func (r *Registry) toCoreRegistry() *coreasterdoc.Registry {
	if r == nil || r == builtin {
		return coreasterdoc.BuiltinRegistry()
	}
	cr := coreasterdoc.NewRegistry()
	noop := func(any, map[string]any) {}
	for key := range r.renderers {
		_ = cr.RegisterRenderer(key, noop)
	}
	for _, spec := range r.specs {
		impls := map[string]coreasterdoc.RendererFunc{}
		for rk := range spec.Implementations {
			impls[rk] = noop
		}
		_ = cr.Register(coreasterdoc.ModuleSpec{
			Descriptor:      spec.Descriptor,
			Validate:        spec.Validate,
			Implementations: impls,
		})
	}
	return cr
}

// ParseWith parses AsterML source against a UI Registry by bridging its descriptors/validators
// into AsterCore/asterdoc's single authoritative parser.
func ParseWith(source string, registry *Registry) (*Document, error) {
	if registry == nil {
		return coreasterdoc.Parse(source)
	}
	return coreasterdoc.ParseWith(source, registry.toCoreRegistry())
}

func parseModuleWith(body string, start, end int, registry *Registry) (Module, error) {
	if registry == nil {
		return coreasterdoc.ParseModuleWith(body, start, end, coreasterdoc.BuiltinRegistry())
	}
	return coreasterdoc.ParseModuleWith(body, start, end, registry.toCoreRegistry())
}

var (
	builtinOnce sync.Once
	builtin     *Registry
	builtinErr  error
)

func BuiltinError() error { return builtinErr }

// BuiltinRegistry returns the singleton UI registry binding MyGo *View renderers to
// AsterCore/asterdoc's single-source-of-truth module specs and validators.
func BuiltinRegistry() *Registry {
	builtinOnce.Do(func() {
		builtin = NewRegistry()
		if err := builtin.RegisterRenderer("generic.editor", func(v *View, data map[string]any) {
			moduleID, _ := data["id"].(string)
			v.GenericModuleEditor(moduleID, data)
		}); err != nil {
			builtinErr = err
			return
		}
		if err := builtin.RegisterRenderer("generic.run", func(v *View, data map[string]any) {
			v.GenericModuleSummary(data)
		}); err != nil {
			builtinErr = err
			return
		}
		if err := builtin.RegisterRenderer("step.viewer", renderStepSummary); err != nil {
			builtinErr = err
			return
		}
		specs := []ModuleSpec{
			plateSpec(),
			proseSpec(), groupTableSpec(), paramTableSpec(), figureSpec(),
			dataTableSpec(), checklistSpec(), calculatorSpec(), timerSpec(),
			attachmentSpec(), subflowSpec(),
			referenceSpec(), experimentSpec(), groupSpec(),
			assaySpec(), stepSpec(), workflowSpec(),
			instrumentProfileSpec(), materialSpec(), sampleSpec(), readoutSpec(),
		}
		for _, spec := range specs {
			if err := builtin.Register(spec); err != nil {
				builtinErr = err
				return
			}
		}
	})
	return builtin
}
