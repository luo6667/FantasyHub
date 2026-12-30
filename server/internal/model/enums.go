package model

type Purpose string

const (
	PurposeLearn     Purpose = "learn"
	PurposeUse       Purpose = "use"
	PurposeReference Purpose = "reference"
	PurposeInterview Purpose = "interview"
	PurposeInspire   Purpose = "inspire"
	PurposeTool      Purpose = "tool"
)

func (v Purpose) Valid() bool {
	switch v {
	case PurposeLearn, PurposeUse, PurposeReference, PurposeInterview, PurposeInspire, PurposeTool:
		return true
	default:
		return false
	}
}

type DocStatus string

const (
	DocStatusPending DocStatus = "pending"
	DocStatusParsing DocStatus = "parsing"

	DocStatusReady DocStatus = "ready"

	DocStatusFailed DocStatus = "failed"
)

func (v DocStatus) Valid() bool {
	switch v {
	case DocStatusPending, DocStatusParsing, DocStatusReady, DocStatusFailed:
		return true
	default:
		return false
	}
}

type SourceType string

const (
	SourceTypeMarkdown SourceType = "markdown"
	SourceTypePDF      SourceType = "pdf"
)

func (v SourceType) Valid() bool {
	switch v {
	case SourceTypeMarkdown, SourceTypePDF:
		return true
	default:
		return false
	}
}

type ReviewRating string

const (
	ReviewRatingForgot     ReviewRating = "forgot"
	ReviewRatingVague      ReviewRating = "vague"
	ReviewRatingRemembered ReviewRating = "remembered"
)

func (v ReviewRating) Valid() bool {
	switch v {
	case ReviewRatingForgot, ReviewRatingVague, ReviewRatingRemembered:
		return true
	default:
		return false
	}
}

type MasteryState string

const (
	MasteryStateNew      MasteryState = "new"
	MasteryStateLearning MasteryState = "learning"
	MasteryStateFading   MasteryState = "fading"
	MasteryStateMastered MasteryState = "mastered"
)

func (v MasteryState) Valid() bool {
	switch v {
	case MasteryStateNew, MasteryStateLearning, MasteryStateFading, MasteryStateMastered:
		return true
	default:
		return false
	}
}

type BookmarkSource string

const (
	BookmarkSourceWeb       BookmarkSource = "web"
	BookmarkSourceExtension BookmarkSource = "extension"
	BookmarkSourceReport    BookmarkSource = "report"
)

func (v BookmarkSource) Valid() bool {
	switch v {
	case BookmarkSourceWeb, BookmarkSourceExtension, BookmarkSourceReport:
		return true
	default:
		return false
	}
}

type ScrapeStatus string

const (
	ScrapeStatusPending  ScrapeStatus = "pending"
	ScrapeStatusSuccess  ScrapeStatus = "success"
	ScrapeStatusDegraded ScrapeStatus = "degraded"
	ScrapeStatusFailed   ScrapeStatus = "failed"
)

func (v ScrapeStatus) Valid() bool {
	switch v {
	case ScrapeStatusPending, ScrapeStatusSuccess, ScrapeStatusDegraded, ScrapeStatusFailed:
		return true
	default:
		return false
	}
}

type EnrichStatus string

const (
	EnrichStatusPending EnrichStatus = "pending"
	EnrichStatusRunning EnrichStatus = "running"
	EnrichStatusReady   EnrichStatus = "ready"
	EnrichStatusFailed  EnrichStatus = "failed"
)

func (v EnrichStatus) Valid() bool {
	switch v {
	case EnrichStatusPending, EnrichStatusRunning, EnrichStatusReady, EnrichStatusFailed:
		return true
	default:
		return false
	}
}

type ReportStatus string

const (
	ReportStatusGenerating ReportStatus = "generating"
	ReportStatusReady      ReportStatus = "ready"
	ReportStatusFailed     ReportStatus = "failed"
)

func (v ReportStatus) Valid() bool {
	switch v {
	case ReportStatusGenerating, ReportStatusReady, ReportStatusFailed:
		return true
	default:
		return false
	}
}

type Difficulty string

const (
	DifficultyEasy   Difficulty = "easy"
	DifficultyMedium Difficulty = "medium"
	DifficultyHard   Difficulty = "hard"
)

func (v Difficulty) Valid() bool {
	switch v {
	case DifficultyEasy, DifficultyMedium, DifficultyHard:
		return true
	default:
		return false
	}
}

type JobStatus string

const (
	JobStatusQueued    JobStatus = "queued"
	JobStatusRunning   JobStatus = "running"
	JobStatusSucceeded JobStatus = "succeeded"
	JobStatusFailed    JobStatus = "failed"
)

func (v JobStatus) Valid() bool {
	switch v {
	case JobStatusQueued, JobStatusRunning, JobStatusSucceeded, JobStatusFailed:
		return true
	default:
		return false
	}
}
