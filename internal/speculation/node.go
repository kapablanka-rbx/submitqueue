package speculation

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sort"
	"strings"
)

type BuildOutcome int

const (
	OutcomePending BuildOutcome = iota
	OutcomeSuccess
	OutcomeFailure
)

type BuildSpec struct {
	ID        string
	ChangeIDs []string
	BaseSHA   string
	Value     float64
	PNeeded   float64
	Outcome   BuildOutcome
}

type Node struct {
	Spec     *BuildSpec
	PassEdge *Node
	FailEdge *Node
	PPass    float64
	PFail    float64
}

func ComputeSpecID(changeIDs []string, baseSHA string) string {
	sorted := make([]string, len(changeIDs))
	copy(sorted, changeIDs)
	sort.Strings(sorted)

	input := fmt.Sprintf("%s:%s", strings.Join(sorted, ","), baseSHA)
	hash := sha256.Sum256([]byte(input))
	return hex.EncodeToString(hash[:16])
}
