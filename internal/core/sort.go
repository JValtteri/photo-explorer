package core

import (
	"math"
	"sort"
	"strings"
	"time"
)

// SortDirection is the direction of a single-field detail sort. SortDefault
// restores the familiar folders-first, case-insensitive Name order.
type SortDirection uint8

const (
	SortDefault SortDirection = iota
	SortAscending
	SortDescending
)

// SortState is the current detail-view sort. Field is ignored when Direction
// is SortDefault.
type SortState struct {
	Field     MetadataField
	Direction SortDirection
}

// SortEntries returns a copy of entries in the requested order. The default
// order groups Folders before Files and sorts each group by Name
// case-insensitively. Explicit sorts keep Folders grouped before Files, use
// canonical values, put missing values last in both directions, and fall back
// to the default order for ties.
func SortEntries(entries []Entry, state SortState) []Entry {
	sorted := append([]Entry(nil), entries...)
	if state.Direction == SortDefault || !IsKnownField(state.Field) {
		sort.SliceStable(sorted, func(i, j int) bool {
			return compareDefault(sorted[i], sorted[j]) < 0
		})
		return sorted
	}
	sort.SliceStable(sorted, func(i, j int) bool {
		return compareFields(sorted[i], sorted[j], state.Field, state.Direction) < 0
	})
	return sorted
}

func compareFields(left, right Entry, field MetadataField, direction SortDirection) int {
	// Folders stay grouped before Files in every sort direction, just as in
	// the default order. The direction applies only within a group.
	if left.Kind != right.Kind {
		return compareDefault(left, right)
	}
	leftValue := left.Metadata.Value(field)
	rightValue := right.Metadata.Value(field)
	if leftValue == nil && rightValue == nil {
		return compareDefault(left, right)
	}
	if leftValue == nil {
		return 1
	}
	if rightValue == nil {
		return -1
	}
	comparison := compareValues(leftValue, rightValue)
	if direction == SortDescending {
		comparison = -comparison
	}
	if comparison != 0 {
		return comparison
	}
	return compareDefault(left, right)
}

func compareValues(left, right any) int {
	if leftNumber, ok := canonicalNumber(left); ok {
		if rightNumber, ok := canonicalNumber(right); ok {
			switch {
			case leftNumber < rightNumber:
				return -1
			case leftNumber > rightNumber:
				return 1
			default:
				return 0
			}
		}
	}
	switch leftValue := left.(type) {
	case string:
		rightValue, ok := right.(string)
		if !ok {
			return 0
		}
		leftLower, rightLower := strings.ToLower(leftValue), strings.ToLower(rightValue)
		if leftLower != rightLower {
			if leftLower < rightLower {
				return -1
			}
			return 1
		}
		if leftValue != rightValue {
			if leftValue < rightValue {
				return -1
			}
			return 1
		}
	case time.Time:
		rightValue, ok := right.(time.Time)
		if !ok {
			return 0
		}
		if leftValue.Before(rightValue) {
			return -1
		}
		if leftValue.After(rightValue) {
			return 1
		}
	case Resolution:
		rightValue, ok := right.(Resolution)
		if !ok {
			return 0
		}
		if leftValue.Width != rightValue.Width {
			if leftValue.Width < rightValue.Width {
				return -1
			}
			return 1
		}
		if leftValue.Height != rightValue.Height {
			if leftValue.Height < rightValue.Height {
				return -1
			}
			return 1
		}
	}
	return 0
}

func canonicalNumber(value any) (float64, bool) {
	switch number := value.(type) {
	case int:
		return float64(number), true
	case int64:
		return float64(number), true
	case float64:
		if math.IsNaN(number) {
			return 0, false
		}
		return number, true
	}
	return 0, false
}

func compareDefault(left, right Entry) int {
	if left.Kind != right.Kind {
		if left.Kind == FolderKind {
			return -1
		}
		return 1
	}
	leftLower, rightLower := strings.ToLower(left.Name), strings.ToLower(right.Name)
	if leftLower != rightLower {
		if leftLower < rightLower {
			return -1
		}
		return 1
	}
	if left.Name != right.Name {
		if left.Name < right.Name {
			return -1
		}
		return 1
	}
	return 0
}
