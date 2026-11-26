package core

// Metadata Field list helpers live here so the detail profiles, preview
// profiles and UI field editor all validate and order fields the same way.
// The catalog itself is defined with the Metadata type.

// IsKnownField reports whether field belongs to the fifteen-field catalog.
func IsKnownField(field MetadataField) bool {
	for _, candidate := range AllMetadataFields {
		if candidate == field {
			return true
		}
	}
	return false
}

// FieldIndex returns the position of field in fields, or -1 when absent.
func FieldIndex(fields []MetadataField, field MetadataField) int {
	for index, candidate := range fields {
		if candidate == field {
			return index
		}
	}
	return -1
}

// ContainsField reports whether fields already contains field.
func ContainsField(fields []MetadataField, field MetadataField) bool {
	return FieldIndex(fields, field) >= 0
}

// CloneFields returns an independent copy of fields. A nil slice stays nil so
// persisted profiles can distinguish "unset" from "explicitly emptied".
func CloneFields(fields []MetadataField) []MetadataField {
	if fields == nil {
		return nil
	}
	cloned := make([]MetadataField, len(fields))
	copy(cloned, fields)
	return cloned
}

// ValidateFields removes unknown and duplicate fields while preserving order.
// An input with at least one valid field never becomes nil.
func ValidateFields(fields []MetadataField) []MetadataField {
	result := make([]MetadataField, 0, len(fields))
	for _, field := range fields {
		if IsKnownField(field) && !ContainsField(result, field) {
			result = append(result, field)
		}
	}
	return result
}
