package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"asterlab-mygo-prototype/internal/astercmd"
	"asterlab-mygo-prototype/internal/astercore"
	"asterlab-mygo-prototype/internal/asterdoc"
	"asterlab-mygo-prototype/internal/vault"
)

const (
	exitOK       = 0
	exitUsage    = 2
	exitNotFound = 3
	exitBlocked  = 4
	exitInvalid  = 5
)

func main() {
	os.Exit(runCLIWithStdin(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

func runCLI(args []string, stdout, stderr io.Writer) int {
	return runCLIWithStdin(args, strings.NewReader(""), stdout, stderr)
}

func emitJSON(w io.Writer, v any) {
	enc := json.NewEncoder(w)
	_ = enc.Encode(v)
}

func emitError(w io.Writer, code int, msg string) int {
	emitJSON(w, map[string]any{
		"ok":    false,
		"code":  code,
		"error": msg,
	})
	return code
}

func resolveVaultDocPath(v *vault.Vault, arg string) (rel, abs string) {
	raw := strings.TrimSpace(arg)
	if raw == "" || v == nil {
		return raw, ""
	}
	if filepath.IsAbs(raw) {
		cleanAbs := filepath.Clean(raw)
		if r, err := filepath.Rel(v.Root, cleanAbs); err == nil && !strings.HasPrefix(r, "..") {
			return filepath.ToSlash(r), cleanAbs
		}
		return raw, cleanAbs
	}
	return filepath.ToSlash(filepath.Clean(raw)), v.AbsPath(raw)
}

func runCLIWithStdin(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("asterlab", flag.ContinueOnError)
	fs.SetOutput(stderr)
	vaultDir := fs.String("vault", "", "AsterLab Vault directory (defaults to local Vault)")
	fs.Usage = func() {
		fmt.Fprintf(stderr, "Usage: asterlab [--vault <dir>] <subcommand> [args...]\n\nSubcommands:\n"+
			"  tools                List available CLI tools as JSON\n"+
			"  cmd.list             List registered Semantic Commands\n"+
			"  cmd.describe <id>    Describe schema for one Semantic Command\n"+
			"  vault.list           List .asterml experiments (--status/--tag/--folder)\n"+
			"  vault.search <q>     Full-text search across .asterml files\n"+
			"  vault.today          Project today's 4-section experiment agenda (--now)\n"+
			"  vault.resource_refs  Reverse-lookup experiments by @pantry or @cage code\n"+
			"  asterdoc.read <f>    Parse frontmatter, steps & modules\n"+
			"  asterdoc.objects <f> List stable-ID scientific objects\n"+
			"  asterdoc.relations <f> Resolve inline ![[...]]{@...} relations\n"+
			"  asterdoc.validate <f> Validate AsterML syntax, schema & UCUM units\n"+
			"  asterdoc.suggest <f> Offline AI card suggestions & deterministic YAML compiler\n"+
			"  asterdoc.preview <f> Dry-run JSON BatchRequest (--ops or stdin)\n"+
			"  asterdoc.exec <f>    Atomically execute JSON BatchRequest (--ops or stdin)\n"+
			"  asterdoc.assess <f>  Run ARRIVE/control/dilution scientific readiness check\n"+
			"  asterdoc.analyze <f> Run deterministic CCK-8 / RT-qPCR / descriptive analysis\n\nFlags:\n")
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		return emitError(stdout, exitUsage, err.Error())
	}
	rest := fs.Args()
	if len(rest) == 0 {
		return emitError(stdout, exitUsage, "missing subcommand (try: tools | cmd.list | cmd.describe | vault.list | vault.search | vault.today | vault.resource_refs | asterdoc.read | asterdoc.objects | asterdoc.relations | asterdoc.validate | asterdoc.suggest | asterdoc.preview | asterdoc.exec | asterdoc.assess | asterdoc.analyze)")
	}
	cmd := rest[0]
	cmdArgs := rest[1:]

	resolvedVault := strings.TrimSpace(*vaultDir)
	if resolvedVault == "" {
		resolvedVault = vault.DefaultVaultDir()
	}

	if cmd == "tools" {
		emitJSON(stdout, map[string]any{
			"ok":    true,
			"vault": resolvedVault,
			"tools": []map[string]any{
				{"name": "tools", "description": "List available CLI tools as JSON"},
				{"name": "cmd.list", "description": "List all registered Semantic Commands (shared by UI Slash & Agent)"},
				{"name": "cmd.describe", "description": "Describe input schema and permissions for one Semantic Command"},
				{"name": "vault.list", "description": "List .asterml experiments with optional --status / --tag filters"},
				{"name": "vault.search", "description": "Full-text search across all .asterml files"},
				{"name": "vault.today", "description": "Project today's 4-section experiment agenda (TodayActions / OverdueIncomplete / Waiting / Unscheduled)"},
				{"name": "vault.resource_refs", "description": "Reverse-lookup .asterml experiments referencing a @pantry or @cage code (--pantry / --cage)"},
				{"name": "asterdoc.read", "description": "Parse and return AsterML frontmatter, docHash, steps & modules"},
				{"name": "asterdoc.objects", "description": "List all stable-ID scientific objects (groups, plates, steps, blocks) with docHash"},
				{"name": "asterdoc.relations", "description": "Extract and resolve all inline ![[...]]{@...} and attachment scientific relations"},
				{"name": "asterdoc.validate", "description": "Validate AsterML syntax, references, and inline relation diagnostics"},
				{"name": "asterdoc.suggest", "description": "Run built-in offline SciGraph + NL router + deterministic compiler to suggest interactive modules for natural-language steps"},
				{"name": "asterdoc.preview", "description": "Dry-run a JSON BatchRequest of Semantic Commands and return diff summary & warnings"},
				{"name": "asterdoc.exec", "description": "Atomically execute a JSON BatchRequest of Semantic Commands with expected_hash & idempotency"},
				{"name": "asterdoc.assess", "description": "Run Pure Go ARRIVE/control/dilution scientific diagnostics"},
				{"name": "asterdoc.analyze", "description": "Run deterministic CCK-8 / RT-qPCR / descriptive analysis"},
			},
		})
		return exitOK
	}

	if cmd == "cmd.list" {
		reg := astercmd.DefaultRegistry()
		emitJSON(stdout, map[string]any{
			"ok":          true,
			"commands":    reg.List(),
			"stepPresets": astercmd.StepPresetDefs(),
		})
		return exitOK
	}

	if cmd == "cmd.describe" {
		if len(cmdArgs) == 0 || strings.TrimSpace(cmdArgs[0]) == "" {
			return emitError(stdout, exitUsage, "cmd.describe requires a command_id")
		}
		desc, ok := astercmd.DefaultRegistry().Describe(cmdArgs[0])
		if !ok {
			return emitError(stdout, exitNotFound, fmt.Sprintf("unknown command %q", cmdArgs[0]))
		}
		emitJSON(stdout, map[string]any{
			"ok":      true,
			"command": desc,
		})
		return exitOK
	}

	v, err := vault.Open(resolvedVault)
	if err != nil {
		return emitError(stdout, exitNotFound, fmt.Sprintf("open vault %q: %v", resolvedVault, err))
	}
	idx := vault.NewVaultIndex(v)

	switch cmd {
	case "vault.list":
		sub := flag.NewFlagSet("vault.list", flag.ContinueOnError)
		sub.SetOutput(stderr)
		status := sub.String("status", "", "Filter by status (planned|in_progress|completed)")
		tag := sub.String("tag", "", "Filter by tag")
		folder := sub.String("folder", "", "Filter by folder prefix")
		if err := sub.Parse(cmdArgs); err != nil {
			return emitError(stdout, exitUsage, err.Error())
		}
		if err := idx.Refresh(); err != nil {
			return emitError(stdout, exitNotFound, err.Error())
		}
		rows := idx.QueryBases(vault.BasesQuery{
			FolderPrefix: *folder,
			Status:       *status,
			Tag:          *tag,
		})
		emitJSON(stdout, map[string]any{
			"ok":    true,
			"vault": v.Root,
			"count": len(rows),
			"files": rows,
		})
		return exitOK

	case "vault.search":
		if len(cmdArgs) == 0 || strings.TrimSpace(strings.Join(cmdArgs, " ")) == "" {
			return emitError(stdout, exitUsage, "vault.search requires a query string")
		}
		if err := idx.Refresh(); err != nil {
			return emitError(stdout, exitNotFound, err.Error())
		}
		q := strings.TrimSpace(strings.Join(cmdArgs, " "))
		hits := idx.SearchFullText(q, 50)
		emitJSON(stdout, map[string]any{
			"ok":    true,
			"query": q,
			"count": len(hits),
			"hits":  hits,
		})
		return exitOK

	case "vault.today":
		sub := flag.NewFlagSet("vault.today", flag.ContinueOnError)
		sub.SetOutput(stderr)
		nowRaw := sub.String("now", "", "Reference timestamp (RFC3339 or YYYY-MM-DD, defaults to current time)")
		if err := sub.Parse(cmdArgs); err != nil {
			return emitError(stdout, exitUsage, err.Error())
		}
		now := time.Now()
		if trimmed := strings.TrimSpace(*nowRaw); trimmed != "" {
			if parsed, err := time.Parse(time.RFC3339, trimmed); err == nil {
				now = parsed
			} else if parsedDate, err2 := time.ParseInLocation("2006-01-02", trimmed, time.Local); err2 == nil {
				now = time.Date(parsedDate.Year(), parsedDate.Month(), parsedDate.Day(), 12, 0, 0, 0, time.Local)
			} else {
				return emitError(stdout, exitUsage, fmt.Sprintf("invalid --now %q (want RFC3339 or YYYY-MM-DD)", trimmed))
			}
		}
		if err := idx.Refresh(); err != nil {
			return emitError(stdout, exitNotFound, err.Error())
		}
		proj := idx.TodayAgenda(now)
		emitJSON(stdout, map[string]any{
			"ok":     true,
			"vault":  v.Root,
			"now":    now.Format(time.RFC3339),
			"agenda": proj,
		})
		return exitOK

	case "vault.resource_refs":
		sub := flag.NewFlagSet("vault.resource_refs", flag.ContinueOnError)
		sub.SetOutput(stderr)
		pantryCode := sub.String("pantry", "", "Pantry reagent label/ID code (e.g. VAN-01)")
		cageCode := sub.String("cage", "", "Vivarium cage code (e.g. C-01)")
		if err := sub.Parse(cmdArgs); err != nil {
			return emitError(stdout, exitUsage, err.Error())
		}
		p := strings.TrimSpace(*pantryCode)
		cg := strings.TrimSpace(*cageCode)
		if p == "" && cg == "" {
			return emitError(stdout, exitUsage, "vault.resource_refs requires --pantry <code> and/or --cage <code>")
		}
		if err := idx.Refresh(); err != nil {
			return emitError(stdout, exitNotFound, err.Error())
		}
		seen := map[string]bool{}
		var docs []vault.DocRef
		if p != "" {
			for _, d := range idx.DocsUsingPantry(p) {
				if !seen[d.RelPath] {
					seen[d.RelPath] = true
					docs = append(docs, d)
				}
			}
		}
		if cg != "" {
			for _, d := range idx.DocsUsingCage(cg) {
				if !seen[d.RelPath] {
					seen[d.RelPath] = true
					docs = append(docs, d)
				}
			}
		}
		emitJSON(stdout, map[string]any{
			"ok":     true,
			"vault":  v.Root,
			"pantry": p,
			"cage":   cg,
			"count":  len(docs),
			"docs":   docs,
		})
		return exitOK

	case "asterdoc.read", "asterdoc.objects", "asterdoc.relations", "asterdoc.validate", "asterdoc.assess", "asterdoc.analyze":
		if len(cmdArgs) == 0 || strings.TrimSpace(cmdArgs[0]) == "" {
			return emitError(stdout, exitUsage, cmd+" requires a relative .asterml file path")
		}
		rel, abs := resolveVaultDocPath(v, cmdArgs[0])
		rawBytes, rErr := os.ReadFile(abs)
		if rErr != nil {
			return emitError(stdout, exitNotFound, fmt.Sprintf("read %q: %v", rel, rErr))
		}
		src := string(rawBytes)
		docHash := astercmd.DocumentHash(src)
		fm, _, _ := asterdoc.ScanFrontmatter(src)
		doc, pErr := asterdoc.Parse(src)
		if pErr != nil {
			if cmd == "asterdoc.validate" {
				emitJSON(stdout, map[string]any{
					"ok":       false,
					"relPath":  rel,
					"docHash":  docHash,
					"parseErr": pErr.Error(),
				})
				return exitInvalid
			}
			return emitError(stdout, exitInvalid, fmt.Sprintf("parse %q: %v", rel, pErr))
		}
		switch cmd {
		case "asterdoc.read":
			stepTree := asterdoc.ParseStepTree(src, doc)
			rels := asterdoc.ResolveRelations(doc)
			emitJSON(stdout, map[string]any{
				"ok":            true,
				"relPath":       rel,
				"docHash":       docHash,
				"frontmatter":   fm,
				"steps":         stepTree.Flat,
				"stepTree":      stepTree.Roots,
				"moduleCount":   len(doc.Modules),
				"relationCount": len(rels),
			})
			return exitOK

		case "asterdoc.objects":
			stepTree := asterdoc.ParseStepTree(src, doc)
			objs := make([]map[string]any, 0, len(doc.Modules)+len(stepTree.Flat))
			for _, sn := range stepTree.Flat {
				if sn.SourceKind == "heading" {
					objs = append(objs, map[string]any{
						"id":       sn.ID,
						"kind":     "step",
						"scope":    "heading",
						"number":   sn.Number,
						"depth":    sn.Depth,
						"parentId": sn.ParentID,
						"title":    sn.Title,
					})
				}
			}
			for _, m := range doc.Modules {
				entry := map[string]any{
					"id":    m.ID,
					"kind":  m.Kind,
					"scope": "top_level",
					"title": m.Data["title"],
				}
				objs = append(objs, entry)
				if m.Kind == "step" {
					if blks, ok := m.Data["blocks"].([]any); ok {
						for bi, rawBlk := range blks {
							if bm, ok := rawBlk.(map[string]any); ok {
								objs = append(objs, map[string]any{
									"id":      bm["id"],
									"kind":    bm["kind"],
									"scope":   "step",
									"stepId":  m.ID,
									"index":   bi,
									"title":   bm["title"],
								})
							}
						}
					}
				}
			}
			emitJSON(stdout, map[string]any{
				"ok":      true,
				"relPath": rel,
				"docHash": docHash,
				"groups":  doc.GroupList(),
				"objects": objs,
			})
			return exitOK

		case "asterdoc.relations":
			rels := asterdoc.ResolveRelations(doc)
			var issues []string
			for _, r := range rels {
				issues = append(issues, r.Issues...)
			}
			emitJSON(stdout, map[string]any{
				"ok":        len(issues) == 0,
				"relPath":   rel,
				"docHash":   docHash,
				"count":     len(rels),
				"relations": rels,
				"issues":    issues,
			})
			return exitOK

		case "asterdoc.validate":
			rels := asterdoc.ResolveRelations(doc)
			var issues []string
			for _, r := range rels {
				issues = append(issues, r.Issues...)
			}
			emitJSON(stdout, map[string]any{
				"ok":             len(issues) == 0,
				"relPath":        rel,
				"docHash":        docHash,
				"moduleCount":    len(doc.Modules),
				"relationCount":  len(rels),
				"relationIssues": issues,
			})
			if len(issues) > 0 {
				return exitInvalid
			}
			return exitOK

		case "asterdoc.assess":
			rep := astercore.AssessDocument(doc, nil)
			emitJSON(stdout, map[string]any{
				"ok":         rep.Blocking == 0,
				"relPath":    rel,
				"docHash":    docHash,
				"assessment": rep,
			})
			if rep.Blocking > 0 {
				return exitBlocked
			}
			return exitOK

		default: // asterdoc.analyze
			sums := astercore.AnalyzeDocument(doc, rel)
			emitJSON(stdout, map[string]any{
				"ok":        true,
				"relPath":   rel,
				"docHash":   docHash,
				"count":     len(sums),
				"summaries": sums,
			})
			return exitOK
		}

	case "asterdoc.suggest":
		sub := flag.NewFlagSet("asterdoc.suggest", flag.ContinueOnError)
		sub.SetOutput(stderr)
		textFlag := sub.String("text", "", "Optional single natural-language lab sentence to compile into AsterML module(s)")
		if err := sub.Parse(cmdArgs); err != nil {
			return emitError(stdout, exitUsage, err.Error())
		}
		posArgs := sub.Args()
		sentence := strings.TrimSpace(*textFlag)
		var rel string
		var doc *asterdoc.Document
		var docHash string
		if len(posArgs) > 0 && strings.TrimSpace(posArgs[0]) != "" {
			var abs string
			rel, abs = resolveVaultDocPath(v, posArgs[0])
			rawBytes, rErr := os.ReadFile(abs)
			if rErr != nil {
				return emitError(stdout, exitNotFound, fmt.Sprintf("read %q: %v", rel, rErr))
			}
			src := string(rawBytes)
			docHash = astercmd.DocumentHash(src)
			parsed, pErr := asterdoc.Parse(src)
			if pErr != nil {
				return emitError(stdout, exitInvalid, fmt.Sprintf("parse %q: %v", rel, pErr))
			}
			doc = parsed
		}
		if sentence != "" {
			rep := asterdoc.SuggestSentenceModules(doc, sentence)
			emitJSON(stdout, map[string]any{
				"ok":           true,
				"relPath":      rel,
				"docHash":      docHash,
				"engine":       rep.Engine,
				"scannedLines": rep.ScannedLines,
				"skippedLines": rep.SkippedLines,
				"count":        len(rep.Suggestions),
				"suggestions":  rep.Suggestions,
			})
			return exitOK
		}
		if doc == nil {
			return emitError(stdout, exitUsage, "asterdoc.suggest requires a relative .asterml file path or --text <sentence>")
		}
		rep := asterdoc.SuggestDocumentModules(doc)
		emitJSON(stdout, map[string]any{
			"ok":           true,
			"relPath":      rel,
			"docHash":      docHash,
			"engine":       rep.Engine,
			"scannedLines": rep.ScannedLines,
			"skippedLines": rep.SkippedLines,
			"count":        len(rep.Suggestions),
			"suggestions":  rep.Suggestions,
		})
		return exitOK

	case "asterdoc.preview", "asterdoc.exec":
		sub := flag.NewFlagSet(cmd, flag.ContinueOnError)
		sub.SetOutput(stderr)
		opsJSON := sub.String("ops", "", "JSON BatchRequest payload (or pipe via stdin)")
		if err := sub.Parse(cmdArgs); err != nil {
			return emitError(stdout, exitUsage, err.Error())
		}
		posArgs := sub.Args()
		if len(posArgs) == 0 || strings.TrimSpace(posArgs[0]) == "" {
			return emitError(stdout, exitUsage, cmd+" requires a relative .asterml file path")
		}
		rel, abs := resolveVaultDocPath(v, posArgs[0])
		payload := strings.TrimSpace(*opsJSON)
		if payload == "" && stdin != nil {
			b, _ := io.ReadAll(stdin)
			payload = strings.TrimSpace(string(b))
		}
		// Strip Windows UTF-8 BOM (\xef\xbb\xbf) commonly emitted by PowerShell pipes.
		payload = strings.TrimSpace(strings.TrimPrefix(payload, "\xef\xbb\xbf"))
		if payload == "" {
			return emitError(stdout, exitUsage, cmd+" requires a JSON BatchRequest via --ops or stdin")
		}
		var req astercmd.BatchRequest
		if err := json.Unmarshal([]byte(payload), &req); err != nil {
			return emitError(stdout, exitUsage, "invalid JSON BatchRequest: "+err.Error())
		}
		if cmd == "asterdoc.preview" {
			req.PreviewOnly = true
		}
		journalPath := filepath.Join(v.Root, vault.SystemDirName, "cache", "cmd-journal.json")
		res := astercmd.ExecuteBatchOnFile(abs, journalPath, req)
		if res.OK && !req.PreviewOnly {
			if raw, rErr := os.ReadFile(abs); rErr == nil {
				idx.UpsertSource(rel, string(raw))
			}
		}
		emitJSON(stdout, res)
		if !res.OK {
			if res.Error != nil && res.Error.Code == "CONFLICT" {
				return exitBlocked
			}
			return exitInvalid
		}
		return exitOK

	default:
		return emitError(stdout, exitUsage, fmt.Sprintf("unknown subcommand %q", cmd))
	}
}
