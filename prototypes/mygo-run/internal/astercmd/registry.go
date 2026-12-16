// Package astercmd delegates directly to the canonical AsterCore/astercmd
// implementation so AsterLab UI, CLI, and AsterNous Agents share one source of truth.
package astercmd

import corecmd "github.com/LLLin000/AsterCore/astercmd"

// ExecMode distinguishes design/edit mode from anti-accidental-edit Lab Mode.
type ExecMode = corecmd.ExecMode

const (
	ModeEdit ExecMode = corecmd.ModeEdit
	ModeLab  ExecMode = corecmd.ModeLab
)

// FieldSpec describes one typed argument of a Semantic Command.
type FieldSpec = corecmd.FieldSpec

// CommandDescriptor is the single source of truth shared by Slash menus, `+` menus,
// context menus, mobile bottom bars, and Agent CLI / SDK discovery (`cmd.list` / `cmd.describe`).
type CommandDescriptor = corecmd.CommandDescriptor

// StepPreset describes one lightweight step composition preset (blocks + title).
type StepPreset = corecmd.StepPreset

// Registry holds all registered Semantic Commands.
type Registry = corecmd.Registry

// SlashEntry represents one actionable item shown in Slash menus, `+` menus, or mobile toolbars.
type SlashEntry = corecmd.SlashEntry

// StepPresetDefs returns the canonical lightweight step presets.
var StepPresetDefs = corecmd.StepPresetDefs

// DefaultRegistry returns the canonical AsterLab Command Registry.
var DefaultRegistry = corecmd.DefaultRegistry

// CleanStarterBlock constructs a scientifically clean starter block without fabricating data.
var CleanStarterBlock = corecmd.CleanStarterBlock
