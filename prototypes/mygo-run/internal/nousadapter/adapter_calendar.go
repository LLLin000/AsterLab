package nousadapter

import (
	"context"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"asterlab-mygo-prototype/internal/asterdoc"
	"asterlab-mygo-prototype/internal/schedule"
	"asterlab-mygo-prototype/internal/vault"
	"asterlab-mygo-prototype/internal/vivarium"
	"github.com/LLLin000/AsterNous/pkg/host"
	"github.com/LLLin000/AsterNous/pkg/tx"
)

type calendarAdapter struct {
	a *adapter
}

func (c *calendarAdapter) Scheme() string { return "calendar" }

func (c *calendarAdapter) Actions() []string {
	return []string{
		"calendar.create_event",
		"calendar.reschedule",
		"calendar.cascade_shift",
		"calendar.toggle_done",
	}
}

func (c *calendarAdapter) listAllEvents() []CalendarEntry {
	var out []CalendarEntry
	seen := map[string]bool{}
	add := func(ev CalendarEntry) {
		if ev.ID != "" && seen[ev.ID] {
			return
		}
		if ev.ID != "" {
			seen[ev.ID] = true
		}
		out = append(out, ev)
	}

	if c.a.p.Bridge != nil {
		evs, exps := c.a.p.Bridge.ListCalendarEvents()
		for _, ev := range evs {
			add(CalendarEntry{
				ID:         ev.ID,
				Domain:     string(ev.Domain),
				Kind:       string(ev.Kind),
				DateYMD:    ev.DateYMD,
				Title:      ev.Title,
				Subtitle:   ev.Subtitle,
				Severity:   string(ev.Severity),
				SourceID:   ev.SourceID,
				SourceType: ev.SourceType,
				Done:       ev.Done,
			})
		}
		for _, exp := range exps {
			add(CalendarEntry{
				ID:         exp.ID,
				Domain:     "experiment",
				Kind:       "experiment",
				DateYMD:    exp.Date,
				Title:      exp.Title,
				Subtitle:   exp.Folder,
				SourceID:   exp.FilePath,
				SourceType: "vault",
				Done:       exp.Stage == "completed",
			})
		}
		return out
	}

	if c.a.p.CalendarEvents != nil {
		for _, ev := range c.a.p.CalendarEvents() {
			add(ev)
		}
	}

	// Scan real vault `.md` and `.asterml` files and canonical vivarium milestones (ZERO shadow files).
	root := c.a.p.vaultRoot()
	if v, err := vault.Open(root); err == nil {
		if _, files, err := v.ScanTree(); err == nil {
			for _, f := range files {
				if f.IsTemplate || f.IsAsset || strings.TrimSpace(f.Date) == "" {
					continue
				}
				add(CalendarEntry{
					ID:         f.RelPath,
					Domain:     "experiment",
					Kind:       "experiment",
					DateYMD:    f.Date,
					Title:      firstNonEmptyStr(f.Title, f.Name),
					Subtitle:   f.Folder,
					SourceID:   f.RelPath,
					SourceType: "vault",
					Done:       f.Status == "completed",
				})
			}
		}
	}
	for _, f := range scanVaultNotesOnDisk(root) {
		if strings.TrimSpace(f.Date) == "" {
			continue
		}
		add(CalendarEntry{
			ID:         f.RelPath,
			Domain:     "experiment",
			Kind:       "experiment",
			DateYMD:    f.Date,
			Title:      firstNonEmptyStr(f.Title, strings.TrimSuffix(filepath.Base(f.RelPath), filepath.Ext(f.RelPath))),
			Subtitle:   f.Folder,
			SourceID:   f.RelPath,
			SourceType: "vault",
		})
	}
	if st, err := loadCanonicalPantryStoreReadOnly(root); err == nil && len(st.Vivarium) > 0 {
		ins := make([]vivarium.CageInput, 0, len(st.Vivarium))
		for _, cg := range st.Vivarium {
			ins = append(ins, vivariumCageEngineInput(cg))
		}
		for _, ev := range vivarium.ProjectCalendarEvents(ins, time.Now()) {
			add(CalendarEntry{
				ID:         ev.ID,
				Domain:     string(ev.Domain),
				Kind:       string(ev.Kind),
				DateYMD:    ev.DateYMD,
				Title:      ev.Title,
				Subtitle:   ev.Subtitle,
				Severity:   string(ev.Severity),
				SourceID:   ev.SourceID,
				SourceType: ev.SourceType,
				Done:       ev.Done,
			})
		}
	}
	return out
}

const (
	supportedCalendarFilters    = "window, date, date_ymd, domain, kind, severity, done, from, to, days"
	supportedCalendarSortFields = "date, date_ymd, title, domain"
)

func validateCalendarFiltersAndSort(u host.ParsedURI) error {
	for k := range u.Filters {
		switch strings.ToLower(strings.TrimSpace(k)) {
		case "window", "date", "date_ymd", "domain", "kind", "severity", "done", "from", "to", "days":
		default:
			return fmt.Errorf("[INVALID_FILTER] unsupported calendar filter %q | hint: supported filters are %s", k, supportedCalendarFilters)
		}
	}
	for _, sp := range u.Sort {
		switch strings.ToLower(strings.TrimSpace(sp.Field)) {
		case "", "date", "date_ymd", "title", "domain":
		default:
			return fmt.Errorf("[INVALID_FILTER] unsupported calendar sort field %q | hint: supported sort fields are %s", sp.Field, supportedCalendarSortFields)
		}
	}
	return nil
}

func isBareCalendarRootURI(raw string) bool {
	s := strings.ToLower(strings.TrimSpace(raw))
	if !strings.HasPrefix(s, "calendar://") {
		return false
	}
	rest := s[len("calendar://"):]
	if idx := strings.IndexAny(rest, "?#"); idx >= 0 {
		rest = rest[:idx]
	}
	return strings.Trim(rest, "/") == ""
}

func (c *calendarAdapter) Read(_ context.Context, u host.ParsedURI) (any, error) {
	all := c.listAllEvents()
	today := time.Now().Format("2006-01-02")

	if u.Selector == host.SelectorSingle {
		for _, ev := range all {
			if ev.ID == u.ID || ev.SourceID == u.ID {
				return map[string]any{"engine": "asterlab-live", "event": ev}, nil
			}
		}
		return nil, fmt.Errorf("[NOT_FOUND] calendar event %q not found", u.ID)
	}
	if err := validateCalendarFiltersAndSort(u); err != nil {
		return nil, err
	}

	bareRoot := isBareCalendarRootURI(u.Raw)
	explicitWindowParam := len(u.RawQuery["window"]) > 0

	var filtered []CalendarEntry
	for _, ev := range all {
		if q := strings.ToLower(strings.TrimSpace(u.Query)); q != "" {
			hay := strings.ToLower(ev.ID + " " + ev.Title + " " + ev.Subtitle + " " + ev.Domain + " " + ev.Kind + " " + ev.DateYMD)
			if !strings.Contains(hay, q) {
				continue
			}
		}
		// Legacy alias windows & explicit filters
		matched := true
		for k, expr := range u.Filters {
			switch strings.ToLower(strings.TrimSpace(k)) {
			case "window":
				switch strings.ToLower(strings.TrimSpace(expr.Raw)) {
				case "today":
					// Bare `calendar://` (without explicit `calendar://today` or `?window=today`)
					// returns all scheduled events instead of silently restricting to today only.
					if bareRoot && !explicitWindowParam {
						continue
					}
					if ev.DateYMD != today {
						matched = false
					}
				case "week", "upcoming":
					days := 7
					if rawDays := u.RawQuery["days"]; len(rawDays) > 0 {
						if d, err := strconv.Atoi(rawDays[0]); err == nil && d > 0 {
							days = d
						}
					}
					cutoff := time.Now().AddDate(0, 0, days).Format("2006-01-02")
					if ev.DateYMD < today || ev.DateYMD > cutoff {
						matched = false
					}
				}
			case "date", "date_ymd":
				if !host.MatchStringFilter(ev.DateYMD, expr) {
					matched = false
				}
			case "domain":
				if !host.MatchStringFilter(ev.Domain, expr) {
					matched = false
				}
			case "kind":
				if !host.MatchStringFilter(ev.Kind, expr) {
					matched = false
				}
			case "severity":
				if !host.MatchStringFilter(ev.Severity, expr) {
					matched = false
				}
			case "done":
				if !host.MatchFilter(ev.Done, expr) {
					matched = false
				}
			case "from", "to", "days":
				// Handled via u.RawQuery range bounds below.
			default:
				matched = false
			}
			if !matched {
				break
			}
		}
		if matched {
			if fromVals := u.RawQuery["from"]; len(fromVals) > 0 && fromVals[0] != "" && ev.DateYMD < fromVals[0] {
				matched = false
			}
			if toVals := u.RawQuery["to"]; len(toVals) > 0 && toVals[0] != "" && ev.DateYMD > toVals[0] {
				matched = false
			}
		}
		if matched {
			filtered = append(filtered, ev)
		}
	}

	sortBySpecs(filtered, u.Sort, func(a, b CalendarEntry, field string) int {
		switch field {
		case "title":
			return strings.Compare(a.Title, b.Title)
		case "domain":
			return strings.Compare(a.Domain, b.Domain)
		default:
			return strings.Compare(a.DateYMD, b.DateYMD)
		}
	})
	viewName := u.LegacyAlias
	if bareRoot && !explicitWindowParam {
		viewName = "all"
	}
	if u.CountOnly {
		return map[string]any{"engine": "asterlab-live", "today": today, "total": len(filtered)}, nil
	}
	return map[string]any{
		"engine": "asterlab-live",
		"today":  today,
		"view":   viewName,
		"total":  len(filtered),
		"events": paginateSlice(filtered, u.Offset, u.Limit),
	}, nil
}

func (c *calendarAdapter) resolveRelPath(u host.ParsedURI, params map[string]any) string {
	if p := strField(params, "rel_path", "file_path", "experiment_ref", "path"); p != "" {
		clean := filepath.ToSlash(strings.TrimLeft(strings.TrimPrefix(p, "vault://"), "/"))
		if isVaultNoteRelPath(clean) {
			return clean
		}
		if resolved := c.resolveEventIDToRelPath(clean); resolved != "" {
			return resolved
		}
		return clean
	}
	if u.Scheme == "vault" {
		return filepath.ToSlash(strings.TrimLeft(firstNonEmptyStr(u.Path, u.ID), "/"))
	}
	candID := firstNonEmptyStr(u.ID, strField(params, "event_id", "id"))
	if candID != "" {
		if isVaultNoteRelPath(candID) {
			return filepath.ToSlash(strings.TrimLeft(candID, "/"))
		}
		if resolved := c.resolveEventIDToRelPath(candID); resolved != "" {
			return resolved
		}
	}
	return ""
}

func (c *calendarAdapter) resolveEventIDToRelPath(id string) string {
	want := strings.TrimSpace(id)
	if want == "" {
		return ""
	}
	for _, ev := range c.listAllEvents() {
		if ev.ID == want || ev.SourceID == want || strings.EqualFold(ev.ID, want) {
			if src := strings.TrimSpace(ev.SourceID); src != "" && (ev.SourceType == "vault" || isVaultNoteRelPath(src)) {
				return filepath.ToSlash(strings.TrimLeft(strings.TrimPrefix(src, "vault://"), "/"))
			}
		}
	}
	root := c.a.p.vaultRoot()
	for _, f := range scanVaultNotesOnDisk(root) {
		base := filepath.Base(f.RelPath)
		stem := strings.TrimSuffix(base, filepath.Ext(base))
		if strings.EqualFold(f.RelPath, want) || strings.EqualFold(base, want) || strings.EqualFold(stem, want) || strings.EqualFold(f.Title, want) {
			return filepath.ToSlash(strings.TrimLeft(f.RelPath, "/"))
		}
	}
	return ""
}

func (c *calendarAdapter) resolveExistingExperimentNote(root, ref string) (relPath, absPath string, ok bool) {
	want := strings.TrimSpace(ref)
	if want == "" || strings.TrimSpace(root) == "" {
		return "", "", false
	}
	clean := filepath.ToSlash(strings.TrimLeft(strings.TrimPrefix(strings.TrimPrefix(want, "vault://file/"), "vault://"), "/"))
	candidates := []string{clean}
	if !isVaultNoteRelPath(clean) && filepath.Ext(clean) == "" {
		candidates = append(candidates, clean+".md", clean+".asterml")
	}
	for _, cand := range candidates {
		safe, err := sanitizeVaultRel(cand)
		if err != nil {
			continue
		}
		abs := filepath.Join(root, filepath.FromSlash(safe))
		if fi, err := os.Stat(abs); err == nil && !fi.IsDir() && isVaultNoteRelPath(safe) {
			return safe, abs, true
		}
	}
	if resolved := c.resolveEventIDToRelPath(clean); resolved != "" {
		if safe, err := sanitizeVaultRel(resolved); err == nil {
			abs := filepath.Join(root, filepath.FromSlash(safe))
			if fi, err := os.Stat(abs); err == nil && !fi.IsDir() {
				return safe, abs, true
			}
		}
	}
	return "", "", false
}

func sanitizeCalendarNoteFilename(title string) string {
	s := strings.TrimSpace(title)
	if s == "" {
		return "实验计划"
	}
	repl := strings.NewReplacer(
		"/", "-",
		"\\", "-",
		":", "-",
		"：", "-",
		"*", "",
		"?", "",
		"\"", "",
		"<", "",
		">", "",
		"|", "-",
		"\r", " ",
		"\n", " ",
		"\t", " ",
	)
	s = repl.Replace(s)
	s = strings.Join(strings.Fields(s), " ")
	s = strings.Trim(s, " .-_")
	if s == "" || s == "." || s == ".." {
		return "实验计划"
	}
	runes := []rune(s)
	if len(runes) > 72 {
		s = strings.TrimRight(string(runes[:72]), " .-_")
	}
	if s == "" {
		return "实验计划"
	}
	return s
}

func allocateUniqueCalendarNoteRel(root, folder, title string) (relPath, absPath string, err error) {
	base := sanitizeCalendarNoteFilename(title)
	cleanFolder := ""
	if strings.TrimSpace(folder) != "" {
		f, fErr := sanitizeVaultRel(folder)
		if fErr != nil {
			return "", "", fErr
		}
		cleanFolder = f
	}
	for idx := 1; idx <= 200; idx++ {
		name := base + ".md"
		if idx > 1 {
			name = fmt.Sprintf("%s-%d.md", base, idx)
		}
		rel := name
		if cleanFolder != "" {
			rel = filepath.ToSlash(filepath.Join(cleanFolder, name))
		}
		abs := filepath.Join(root, filepath.FromSlash(rel))
		if _, statErr := os.Stat(abs); os.IsNotExist(statErr) {
			return rel, abs, nil
		}
	}
	return "", "", fmt.Errorf("failed to allocate unique note filename for %q", title)
}

func (c *calendarAdapter) Prepare(_ context.Context, action string, u host.ParsedURI, params map[string]any) (*host.WorkspaceEditPrepared, error) {
	payload := cloneMap(params)
	if u.Raw != "" {
		payload["_target_uri"] = u.Raw
	}
	if u.ID != "" {
		payload["_target_id"] = u.ID
	}
	if expr, ok := u.Filters["date"]; ok && expr.Raw != "" && strField(payload, "date", "date_ymd") == "" {
		payload["date"] = expr.Raw
	}
	rel := c.resolveRelPath(u, payload)
	if rel != "" {
		payload["_rel_path"] = rel
	}

	var summary string
	autoApprove := false

	switch action {
	case "calendar.create_event":
		title := strField(payload, "title")
		if title == "" {
			return nil, fmt.Errorf("[INVALID_ARGS] calendar.create_event requires title")
		}
		dateYMD := firstNonEmptyStr(strField(payload, "date", "date_ymd"), time.Now().Format("2006-01-02"))
		payload["date"] = dateYMD
		summary = fmt.Sprintf("Schedule experiment %q on %s", title, dateYMD)

	case "calendar.reschedule":
		if rel == "" {
			return nil, fmt.Errorf("[INVALID_ARGS] calendar.reschedule requires calendar://event/<id>, vault://<relpath>, or experiment_ref | hint: read(\"calendar://events\") to find event IDs or rel_paths")
		}
		newDate := strField(payload, "new_date", "date", "date_ymd")
		delta, hasDelta := intField(payload, "delta_days", "days")
		if newDate == "" && !hasDelta {
			return nil, fmt.Errorf("[INVALID_ARGS] calendar.reschedule requires new_date or delta_days")
		}
		if newDate != "" {
			summary = fmt.Sprintf("Reschedule %s -> %s", rel, newDate)
		} else {
			summary = fmt.Sprintf("Reschedule %s by %+dd", rel, delta)
		}

	case "calendar.cascade_shift":
		if rel == "" {
			return nil, fmt.Errorf("[INVALID_ARGS] calendar.cascade_shift requires calendar://event/<id>, vault://<relpath>, or experiment_ref | hint: read(\"calendar://events\") to find event IDs or rel_paths")
		}
		delta, hasDelta := intField(payload, "delta_days", "days")
		newDate := strField(payload, "new_date", "date")
		if !hasDelta && newDate == "" {
			return nil, fmt.Errorf("[INVALID_ARGS] calendar.cascade_shift requires delta_days or new_date")
		}
		if hasDelta {
			summary = fmt.Sprintf("Cascade-shift %s by %+dd", rel, delta)
		} else {
			summary = fmt.Sprintf("Cascade-shift %s -> %s", rel, newDate)
		}

	case "calendar.toggle_done":
		autoApprove = true
		evID := firstNonEmptyStr(u.ID, strField(payload, "event_id", "milestone_id", "id"))
		if evID == "" {
			return nil, fmt.Errorf("[INVALID_ARGS] calendar.toggle_done requires event id")
		}
		payload["_event_id"] = evID
		summary = fmt.Sprintf("Toggle completion for calendar event %s", evID)

	default:
		return nil, fmt.Errorf("[UNKNOWN_ACTION] unsupported calendar action %q", action)
	}

	return &host.WorkspaceEditPrepared{
		Action:      action,
		Target:      u.Raw,
		Summary:     summary,
		DiffPreview: tx.UnifiedDiff("", summary+"\n", firstNonEmptyStr(rel, "vault/.md")),
		AutoApprove: autoApprove,
		Payload:     payload,
	}, nil
}

func (c *calendarAdapter) Commit(_ context.Context, prepared *host.WorkspaceEditPrepared) (*host.WorkspaceEditResult, error) {
	params := prepared.Payload
	if params == nil {
		params = map[string]any{}
	}
	root := c.a.p.vaultRoot()

	switch prepared.Action {
	case "calendar.create_event":
		title := strField(params, "title")
		dateYMD := firstNonEmptyStr(asterdoc.NormalizeDateYMD(strField(params, "date", "date_ymd")), strField(params, "date", "date_ymd"), time.Now().Format("2006-01-02"))
		startTime := strField(params, "start_time", "at", "time")
		duration := strField(params, "duration")
		modeRaw := strings.ToLower(strings.TrimSpace(strField(params, "mode", "action")))
		folder := strField(params, "folder")
		domain := firstNonEmptyStr(strField(params, "domain"), "experiment")
		kind := firstNonEmptyStr(strField(params, "kind"), "experiment")
		expRef := strField(params, "experiment_ref", "rel_path", "file_path")
		notes := strField(params, "notes", "note")

		var extraLines []string
		if domain != "" && domain != "experiment" {
			extraLines = append(extraLines, fmt.Sprintf("- 领域：%s", domain))
		}
		if kind != "" && kind != "experiment" {
			extraLines = append(extraLines, fmt.Sprintf("- 类型：%s", kind))
		}
		if notes != "" {
			extraLines = append(extraLines, notes)
		}

		// Branch 1: `experiment_ref` resolves to an existing `.md` or `.asterml` document ->
		// append a clean paired `<step ...>...</step>` block directly inside THAT document
		// (ZERO stray files, ZERO `未命名实验*.asterml`, ZERO forced tab spam!).
		if targetRel, targetAbs, found := c.resolveExistingExperimentNote(root, expRef); found {
			rawBytes, rErr := os.ReadFile(targetAbs)
			if rErr != nil {
				return nil, rErr
			}
			rawStr := string(rawBytes)
			fm, _, _ := asterdoc.ScanFrontmatter(rawStr)
			attrs := asterdoc.StepTagAttrs{}
			baseYMD := asterdoc.NormalizeDateYMD(fm.ScheduledDate)
			normTarget := asterdoc.NormalizeDateYMD(dateYMD)
			if baseYMD != "" && normTarget != "" {
				if tBase, e1 := time.ParseInLocation("2006-01-02", baseYMD, time.Local); e1 == nil {
					if tTarget, e2 := time.ParseInLocation("2006-01-02", normTarget, time.Local); e2 == nil {
						diff := int(math.Round(tTarget.Sub(tBase).Hours() / 24.0))
						if diff >= 0 {
							attrs.Day = &diff
						} else {
							attrs.Date = normTarget
						}
					}
				}
			} else if normTarget != "" {
				attrs.Date = normTarget
			}
			if startTime != "" {
				attrs.At = firstNonEmptyStr(asterdoc.NormalizeStartTimeHHMM(startTime), startTime)
			}
			if duration != "" {
				attrs.Duration = duration
			}
			switch modeRaw {
			case "wait":
				attrs.Mode = asterdoc.ActionWait
			case "hands_on", "active":
				attrs.Mode = asterdoc.ActionHandsOn
			}
			stepBody := strings.Join(extraLines, "\n")
			nextSrc, aErr := asterdoc.AppendStepBlockInSource(rawStr, title, stepBody, attrs)
			if aErr != nil {
				return nil, aErr
			}
			if wErr := asterdoc.WriteFileAtomic(targetAbs, []byte(nextSrc)); wErr != nil {
				return nil, wErr
			}
			c.a.notifyWorkspaceMutated("calendar", targetRel)
			data := map[string]any{
				"rel_path":       targetRel,
				"appended_step":  true,
				"date":           dateYMD,
				"title":          title,
				"domain":         domain,
				"kind":           kind,
				"start_time":     startTime,
				"duration":       duration,
				"folder":         folder,
				"experiment_ref": expRef,
			}
			if notes != "" {
				data["notes"] = notes
			}
			return &host.WorkspaceEditResult{
				OK:          true,
				Action:      prepared.Action,
				Target:      prepared.Target,
				Summary:     fmt.Sprintf("Appended scheduled <step> %q (%s) to %s", title, dateYMD, targetRel),
				AffectedIDs: []string{targetRel},
				Data:        data,
			}, nil
		}

		// Branch 2: Standalone new scheduled event -> create ONE cleanly named `<title>.md`
		// directly on disk without calling Bridge.CreateExperimentOnDate (no `未命名实验`, no forced tabs).
		if expRef != "" {
			extraLines = append([]string{fmt.Sprintf("- 关联实验：%s", expRef)}, extraLines...)
		}
		extraSection := ""
		if len(extraLines) > 0 {
			extraSection = "\n" + strings.Join(extraLines, "\n") + "\n"
		}
		relPath, absPath, aErr := allocateUniqueCalendarNoteRel(root, folder, title)
		if aErr != nil {
			return nil, aErr
		}
		if err := os.MkdirAll(filepath.Dir(absPath), 0o755); err != nil {
			return nil, err
		}
		body := fmt.Sprintf("---\ntitle: %q\ndate: %s\nstage: planned\n---\n\n# %s\n%s", title, dateYMD, title, extraSection)
		if startTime != "" || duration != "" {
			body = asterdoc.PatchFrontmatterSchedule(body, asterdoc.ScheduleFrontmatterPatch{
				SetStartTime: startTime != "",
				StartTime:    startTime,
				SetDuration:  duration != "",
				Duration:     duration,
			})
		}
		if err := asterdoc.WriteFileAtomic(absPath, []byte(body)); err != nil {
			return nil, err
		}
		c.a.notifyWorkspaceMutated("calendar", relPath)
		data := map[string]any{
			"rel_path":   relPath,
			"date":       dateYMD,
			"title":      title,
			"domain":     domain,
			"kind":       kind,
			"start_time": startTime,
			"duration":   duration,
			"folder":     folder,
		}
		if expRef != "" {
			data["experiment_ref"] = expRef
		}
		if notes != "" {
			data["notes"] = notes
		}
		return &host.WorkspaceEditResult{
			OK:          true,
			Action:      prepared.Action,
			Target:      prepared.Target,
			Summary:     fmt.Sprintf("Scheduled %q on %s (%s)", title, dateYMD, relPath),
			AffectedIDs: []string{relPath},
			Data:        data,
		}, nil

	case "calendar.reschedule", "calendar.cascade_shift":
		cascade := prepared.Action == "calendar.cascade_shift"
		rel := strField(params, "_rel_path")
		abs := filepath.Join(root, filepath.FromSlash(rel))
		rawBytes, err := os.ReadFile(abs)
		if err != nil {
			return nil, fmt.Errorf("[NOT_FOUND] experiment %q: %w", rel, err)
		}
		fm, _, _ := asterdoc.ScanFrontmatter(string(rawBytes))
		oldDate := asterdoc.NormalizeDateYMD(fm.ScheduledDate)
		newDate := asterdoc.NormalizeDateYMD(strField(params, "new_date", "date", "date_ymd"))
		deltaDays, hasDelta := intField(params, "delta_days", "days")
		if newDate == "" && hasDelta {
			baseDate := oldDate
			if baseDate == "" {
				baseDate = time.Now().Format("2006-01-02")
			}
			if baseT, pErr := time.ParseInLocation("2006-01-02", baseDate, time.Local); pErr == nil {
				newDate = baseT.AddDate(0, 0, deltaDays).Format("2006-01-02")
			}
		} else if !hasDelta && oldDate != "" && newDate != "" {
			if t1, e1 := time.ParseInLocation("2006-01-02", oldDate, time.Local); e1 == nil {
				if t2, e2 := time.ParseInLocation("2006-01-02", newDate, time.Local); e2 == nil {
					deltaDays = int(math.Round(t2.Sub(t1).Hours() / 24.0))
				}
			}
		}
		if newDate == "" {
			return nil, fmt.Errorf("[INVALID_ARGS] unable to compute target date for %s", rel)
		}
		startTime := strField(params, "start_time", "new_start_time")

		if c.a.p.Bridge != nil {
			if err := c.a.p.Bridge.RescheduleExperiment(rel, newDate, startTime, cascade); err != nil {
				return nil, err
			}
		} else {
			next := asterdoc.SetFrontmatterMetadata(string(rawBytes), "", newDate, "")
			if startTime != "" {
				next = asterdoc.SetFrontmatterStartTime(next, startTime)
			}
			if err := os.WriteFile(abs, []byte(next), 0o644); err != nil {
				return nil, err
			}
			if cascade && deltaDays != 0 {
				// Shift any linked vivarium cage milestones in canonical pantry.jsonl.
				if st, sErr := loadCanonicalPantryStore(root); sErr == nil && len(st.Vivarium) > 0 {
					changedViv := false
					for i := range st.Vivarium {
						ref := strings.TrimSpace(st.Vivarium[i].ExperimentRef)
						if ref != "" && (strings.EqualFold(ref, rel) || strings.EqualFold(ref, fm.Title)) {
							upd, uErr := vivarium.ShiftCageMilestones([]vivarium.CageInput{vivariumCageEngineInput(st.Vivarium[i])}, deltaDays)
							if uErr == nil && len(upd) == 1 {
								st.Vivarium[i].Milestones = upd[0].Milestones
								changedViv = true
							}
						}
					}
					if changedViv {
						_ = saveCanonicalPantryStore(root, st)
					}
				}
			}
		}
		c.a.notifyWorkspaceMutated("calendar", rel)
		return &host.WorkspaceEditResult{
			OK:          true,
			Action:      prepared.Action,
			Target:      prepared.Target,
			Summary:     fmt.Sprintf("Rescheduled %s -> %s (cascade=%v, delta=%+dd)", rel, newDate, cascade, deltaDays),
			AffectedIDs: []string{rel},
			Data:        map[string]any{"rel_path": rel, "new_date": newDate, "delta_days": deltaDays, "cascade": cascade},
		}, nil

	case "calendar.toggle_done":
		evID := strField(params, "_event_id", "event_id", "milestone_id", "id")
		sourceID := strField(params, "source_id", "cage_id")
		msID := strField(params, "milestone_id")
		if msID == "" {
			msID = evID
		}
		if c.a.p.Bridge != nil {
			evs, _ := c.a.p.Bridge.ListCalendarEvents()
			for _, ev := range evs {
				if ev.ID == evID || ev.MilestoneID == evID {
					lbl, done, err := c.a.p.Bridge.ToggleCalendarEventDone(ev)
					if err != nil {
						return nil, err
					}
					c.a.notifyWorkspaceMutated("calendar", ev.ID)
					return &host.WorkspaceEditResult{
						OK:          true,
						Action:      prepared.Action,
						Target:      prepared.Target,
						Summary:     fmt.Sprintf("Toggled %q done=%v", lbl, done),
						AffectedIDs: []string{ev.ID},
						Data:        map[string]any{"title": lbl, "done": done},
					}, nil
				}
			}
			if sourceID != "" && msID != "" {
				lbl, done, err := c.a.p.Bridge.ToggleCalendarEventDone(schedule.Event{
					Domain:      schedule.DomainVivarium,
					SourceID:    sourceID,
					MilestoneID: msID,
				})
				if err != nil {
					return nil, err
				}
				c.a.notifyWorkspaceMutated("calendar", msID)
				return &host.WorkspaceEditResult{
					OK:          true,
					Action:      prepared.Action,
					Target:      prepared.Target,
					Summary:     fmt.Sprintf("Toggled %q done=%v", lbl, done),
					AffectedIDs: []string{msID},
					Data:        map[string]any{"title": lbl, "done": done},
				}, nil
			}
		}
		// Headless: toggle matching vivarium milestone in canonical pantry.jsonl.
		st, err := loadCanonicalPantryStore(root)
		if err != nil {
			return nil, err
		}
		for i := range st.Vivarium {
			if sourceID != "" && st.Vivarium[i].ID != sourceID {
				continue
			}
			for j := range st.Vivarium[i].Milestones {
				ms := &st.Vivarium[i].Milestones[j]
				if ms.ID == msID || ms.ID == evID || strings.HasSuffix(evID, ":"+ms.ID) {
					if explicit, ok := boolField(params, "done"); ok {
						ms.Done = explicit
					} else {
						ms.Done = !ms.Done
					}
					if ms.Done {
						ms.DoneAt = time.Now().Format("2006-01-02")
					} else {
						ms.DoneAt = ""
					}
					if err := saveCanonicalPantryStore(root, st); err != nil {
						return nil, err
					}
					c.a.notifyWorkspaceMutated("calendar", ms.ID)
					return &host.WorkspaceEditResult{
						OK:          true,
						Action:      prepared.Action,
						Target:      prepared.Target,
						Summary:     fmt.Sprintf("Toggled milestone %q done=%v", ms.Title, ms.Done),
						AffectedIDs: []string{ms.ID},
						Data:        map[string]any{"milestone_id": ms.ID, "done": ms.Done},
					}, nil
				}
			}
		}
		return nil, fmt.Errorf("[NOT_FOUND] calendar event %q not found", evID)
	}
	return nil, fmt.Errorf("[UNKNOWN_ACTION] unsupported calendar action %q", prepared.Action)
}
