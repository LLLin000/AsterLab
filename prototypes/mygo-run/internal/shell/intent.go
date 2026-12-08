package shell

// OpenMode specifies the intended landing surface when navigating to an experiment.
type OpenMode string

const (
	OpenModeDefault OpenMode = ""
	OpenModeEdit    OpenMode = "edit"
	OpenModeLab     OpenMode = "lab"
	OpenModeReview     OpenMode = "review"
	OpenModeManuscript OpenMode = "manuscript"
	OpenModeSource     OpenMode = "source"
)

// OpenExperimentIntent carries explicit user intent from Calendar, Timers, Search, or File Tree.
type OpenExperimentIntent struct {
	FilePath string
	Title    string
	StepID   string
	Query    string
	Mode     OpenMode
}

func (s *Shell) dispatchOpenIntent(intent OpenExperimentIntent) {
	s.DayPopoverOpen = false
	if intent.FilePath != "" {
		s.Selected = intent.FilePath
	}
	if s.OnOpenIntent != nil {
		s.OnOpenIntent(intent)
		return
	}
	s.openExperiment(ExperimentItem{
		ID:       intent.FilePath,
		DesignID: intent.FilePath,
		FilePath: intent.FilePath,
		Title:    intent.Title,
	})
}
