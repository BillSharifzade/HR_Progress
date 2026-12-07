package dashboard

// Overview is the whole dashboard payload. It is deliberately one response:
// the page renders as a unit, and a single round trip keeps every panel
// consistent with the same snapshot of the data.
type Overview struct {
	KPIs             KPIs            `json:"kpis"`
	HeadcountByDept  []Bucket        `json:"headcount_by_department"`
	HeadcountByGrade []Bucket        `json:"headcount_by_grade"`
	CompetencyGaps   []CompetencyGap `json:"competency_gaps"`
	ScoreBuckets     []Bucket        `json:"score_distribution"`
	Campaigns        []CampaignStat  `json:"campaign_progress"`
	HiringTrend      []TrendPoint    `json:"hiring_trend"`
}

// KPIs are the headline numbers shown as stat tiles.
type KPIs struct {
	ActiveWorkers   int `json:"active_workers"`
	Departments     int `json:"departments"`
	Competencies    int `json:"competencies"`
	ActiveCampaigns int `json:"active_campaigns"`
	// AssessedWorkers: active employees with at least one published mark.
	AssessedWorkers int `json:"assessed_workers"`
	// AvgScore is the mean of the current marks; nil until one exists.
	AvgScore *float64 `json:"avg_score"`
	// Current marks for which the person's matrix sets a minimum, and how
	// many of them fall short of it.
	MarksWithRequirement  int `json:"marks_with_requirement"`
	MarksBelowRequirement int `json:"marks_below_requirement"`
	// WorkersBelowRequirement: people with at least one mark below the minimum.
	WorkersBelowRequirement int `json:"workers_below_requirement"`
}

// Bucket is one labelled count — the shape every bar chart consumes.
type Bucket struct {
	Label string `json:"label"`
	Value int    `json:"value"`
}

// CompetencyGap: the current marks of one competency against the minimum each
// assessed person's matrix requires. Delta (the mean of mark − minimum) < 0 is
// a development zone.
type CompetencyGap struct {
	CompetencyID string  `json:"competency_id"`
	Name         string  `json:"name"`
	Kind         string  `json:"kind"`
	AvgScore     float64 `json:"avg_score"`
	RequiredMin  float64 `json:"required_min"`
	Delta        float64 `json:"delta"`
	Assessed     int     `json:"assessed"`
	Below        int     `json:"below"` // people below their minimum
}

// CampaignStat is completion progress for one running campaign: how many
// (person × competency) cells have a final matrix mark out of those expected.
type CampaignStat struct {
	PeriodID  string `json:"period_id"`
	Title     string `json:"title"`
	Status    string `json:"status"`
	Assessees int    `json:"assessees"`
	Criteria  int    `json:"criteria"`
	Done      int    `json:"done"`
	Expected  int    `json:"expected"`
}

// TrendPoint is one month of the hiring trend. Month is "YYYY-MM".
type TrendPoint struct {
	Month string `json:"month"`
	Hired int    `json:"hired"`
	Left  int    `json:"left"`  // cards switched off during the month
	Total int    `json:"total"` // headcount at the end of the month
}
