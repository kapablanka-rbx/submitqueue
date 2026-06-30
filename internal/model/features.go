package model

type ChangeFeatures struct {
	NumFiles          int
	NumTargets        int
	TotalLinesChanged int
	AuthorSuccessRate float64
	IsRevert          bool
	HasTestPlan       bool
	NumPriorLands     int
}

func ExtractFeatures(numFiles, numTargets, totalLines int, authorRate float64, isRevert, hasTestPlan bool, priorLands int) *ChangeFeatures {
	return &ChangeFeatures{
		NumFiles:          numFiles,
		NumTargets:        numTargets,
		TotalLinesChanged: totalLines,
		AuthorSuccessRate: authorRate,
		IsRevert:          isRevert,
		HasTestPlan:       hasTestPlan,
		NumPriorLands:     priorLands,
	}
}

func (f *ChangeFeatures) ToMap() map[string]float64 {
	m := map[string]float64{
		"num_files":           float64(f.NumFiles),
		"num_targets":         float64(f.NumTargets),
		"total_lines_changed": float64(f.TotalLinesChanged),
		"author_success_rate": f.AuthorSuccessRate,
		"num_prior_lands":     float64(f.NumPriorLands),
	}
	if f.IsRevert {
		m["is_revert"] = 1
	} else {
		m["is_revert"] = 0
	}
	if f.HasTestPlan {
		m["has_test_plan"] = 1
	} else {
		m["has_test_plan"] = 0
	}
	return m
}
