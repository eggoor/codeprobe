package scoring

import "fmt"

// QualityStatus records whether a run-quality item could be measured.
type QualityStatus string

const (
	QualityPresent     QualityStatus = "present"
	QualityUnavailable QualityStatus = "unavailable"
	QualityMissing     QualityStatus = "missing"
)

// QualityItem is one run-quality checklist entry. Points is the maximum value
// of the item; an unavailable item earns half credit when a reason and evidence
// are recorded, following the metadata scoring rule.
type QualityItem struct {
	Area     string        `json:"area"`
	Name     string        `json:"name"`
	Points   float64       `json:"points"`
	Status   QualityStatus `json:"status"`
	Reason   string        `json:"reason,omitempty"`
	Evidence string        `json:"evidence,omitempty"`
}

// QualityReport is the computed run-quality score.
type QualityReport struct {
	Score        float64            `json:"score"`
	MaxPoints    float64            `json:"max_points"`
	EarnedPoints float64            `json:"earned_points"`
	ByArea       map[string]float64 `json:"by_area"`
	ByAreaMax    map[string]float64 `json:"by_area_max"`
	Items        []QualityItem      `json:"items"`
}

// RunQuality computes the 0-100 run-quality score from checklist items.
func RunQuality(items []QualityItem) QualityReport {
	report := QualityReport{
		ByArea:    make(map[string]float64),
		ByAreaMax: make(map[string]float64),
		Items:     items,
	}
	for _, item := range items {
		if item.Points <= 0 {
			continue
		}
		area := item.Area
		if area == "" {
			area = "other"
		}
		report.MaxPoints += item.Points
		report.ByAreaMax[area] += item.Points

		earned := 0.0
		switch item.Status {
		case QualityPresent:
			earned = item.Points
		case QualityUnavailable:
			if item.Reason != "" {
				earned = item.Points / 2
			}
		case QualityMissing:
			earned = 0
		default:
			earned = 0
		}
		report.EarnedPoints += earned
		report.ByArea[area] += earned
	}
	report.EarnedPoints = round2(report.EarnedPoints)
	report.MaxPoints = round2(report.MaxPoints)
	for area, points := range report.ByArea {
		report.ByArea[area] = round2(points)
	}
	for area, points := range report.ByAreaMax {
		report.ByAreaMax[area] = round2(points)
	}
	if report.MaxPoints > 0 {
		report.Score = round2(report.EarnedPoints / report.MaxPoints * 100)
	}
	return report
}

// AddQualityItem appends an item and validates its status.
func AddQualityItem(items []QualityItem, item QualityItem) ([]QualityItem, error) {
	switch item.Status {
	case QualityPresent, QualityUnavailable, QualityMissing:
	default:
		return items, fmt.Errorf("invalid quality status %q for %q", item.Status, item.Name)
	}
	return append(items, item), nil
}
