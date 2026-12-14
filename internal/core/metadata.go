package core

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
)

// MetadataField identifies one of the fifteen Metadata Fields defined by the
// spec. Core uses these names for display, sorting and preference profiles.
type MetadataField string

// The Metadata Field catalog.
const (
	NameField         MetadataField = "Name"
	TypeField         MetadataField = "Type"
	SizeField         MetadataField = "Size"
	CreatedField      MetadataField = "Created"
	ModifiedField     MetadataField = "Modified"
	OwnerField        MetadataField = "Owner"
	PermissionsField  MetadataField = "Permissions"
	DateTakenField    MetadataField = "Date Taken"
	CameraField       MetadataField = "Camera"
	LensField         MetadataField = "Lens"
	FocalLengthField  MetadataField = "Focal Length"
	ExposureTimeField MetadataField = "Exposure Time"
	ISOField          MetadataField = "ISO"
	ApertureField     MetadataField = "Aperture"
	ResolutionField   MetadataField = "Resolution"
)

// ErrNoPhotoMetadata means a Photo was read but carries no Photo Metadata
// Fields, such as a PNG or a JPEG without EXIF. It is not a read error: the
// blank columns already say it, so it is never reported as a status message.
var ErrNoPhotoMetadata = errors.New("no Photo metadata found")

// AllMetadataFields lists the catalog in the order given by the spec.
var AllMetadataFields = []MetadataField{
	NameField, TypeField, SizeField, CreatedField, ModifiedField, OwnerField,
	PermissionsField, DateTakenField, CameraField, LensField, FocalLengthField,
	ExposureTimeField, ISOField, ApertureField, ResolutionField,
}

// PhotoMetadataFields are the fields supplied by a metadata adapter. The
// common Entry fields are filled by core from the FileSystem port.
var PhotoMetadataFields = []MetadataField{
	DateTakenField, CameraField, LensField, FocalLengthField, ExposureTimeField,
	ISOField, ApertureField, ResolutionField,
}

// Resolution is the full pixel dimensions of a Photo, never the preview size.
type Resolution struct {
	Width  int
	Height int
}

// Metadata holds canonical values for one Entry. Photo fields have their
// natural zero value when no value is available, so a Field with no value is
// displayed as a blank.
type Metadata struct {
	Name        string
	Type        string
	Size        int64
	Created     time.Time
	Modified    time.Time
	Owner       string
	Permissions string
	// FolderSize is set on a child Folder whose size is measured in the
	// background: Size then holds the measured size once it is Ready, and
	// the Size Field has no value until then. A linked Folder is
	// FolderSizeLink and never has one. It is empty for Files, whose Size is
	// the listed size.
	FolderSize FolderSizeState

	DateTaken    time.Time
	Camera       string
	Lens         string
	FocalLength  float64 // millimetres
	ExposureTime float64 // seconds, not the reciprocal
	ISO          int
	Aperture     float64 // f-number
	Resolution   Resolution
}

// HasPhotoValues reports whether any Photo Metadata Field has a value. It is
// the basis for automatic Photo Folder classification.
func (m Metadata) HasPhotoValues() bool {
	return !m.DateTaken.IsZero() || m.Camera != "" || m.Lens != "" ||
		m.FocalLength != 0 || m.ExposureTime != 0 || m.ISO != 0 ||
		m.Aperture != 0 || m.Resolution.Width != 0 || m.Resolution.Height != 0
}

// fieldValue returns the canonical value of a field, or nil when it is blank.
func (m Metadata) fieldValue(field MetadataField) any {
	switch field {
	case NameField:
		if m.Name != "" {
			return m.Name
		}
	case TypeField:
		if m.Type != "" {
			return m.Type
		}
	case SizeField:
		// Zero is a real byte count for an empty File, not a missing value.
		// A Folder still being measured has no value, so it sorts last.
		if m.FolderSize != "" && m.FolderSize != FolderSizeReady {
			return nil
		}
		return m.Size
	case CreatedField:
		if !m.Created.IsZero() {
			return m.Created
		}
	case ModifiedField:
		if !m.Modified.IsZero() {
			return m.Modified
		}
	case OwnerField:
		if m.Owner != "" {
			return m.Owner
		}
	case PermissionsField:
		if m.Permissions != "" {
			return m.Permissions
		}
	case DateTakenField:
		if !m.DateTaken.IsZero() {
			return m.DateTaken
		}
	case CameraField:
		if m.Camera != "" {
			return m.Camera
		}
	case LensField:
		if m.Lens != "" {
			return m.Lens
		}
	case FocalLengthField:
		if m.FocalLength != 0 {
			return m.FocalLength
		}
	case ExposureTimeField:
		if m.ExposureTime != 0 {
			return m.ExposureTime
		}
	case ISOField:
		if m.ISO != 0 {
			return m.ISO
		}
	case ApertureField:
		if m.Aperture != 0 {
			return m.Aperture
		}
	case ResolutionField:
		if m.Resolution != (Resolution{}) {
			return m.Resolution
		}
	}
	return nil
}

// Has reports whether a field has a value.
func (m Metadata) Has(field MetadataField) bool {
	return m.fieldValue(field) != nil
}

// Value returns a field's canonical value (string, int64, int, float64,
// time.Time or Resolution), or nil when it is blank.
func (m Metadata) Value(field MetadataField) any {
	return m.fieldValue(field)
}

// FieldText renders a Metadata Field for display. Exposure Time is shown as
// a fraction of a second while still being held canonically as seconds.
func (m Metadata) FieldText(field MetadataField) string {
	value := m.fieldValue(field)
	switch v := value.(type) {
	case nil:
		if field == SizeField {
			switch m.FolderSize {
			case FolderSizeCalculating:
				return CalculatingText
			case FolderSizeCancelled:
				return CancelledSizeText
			}
		}
		return ""
	case string:
		return v
	case int64:
		return FormatSize(v)
	case int:
		return strconv.Itoa(v)
	case float64:
		switch field {
		case ExposureTimeField:
			return FormatExposure(v)
		case ApertureField:
			return "f/" + formatNumber(v)
		case FocalLengthField:
			return formatNumber(v) + " mm"
		}
		return formatNumber(v)
	case time.Time:
		return v.Format("2006-01-02 15:04:05")
	case Resolution:
		return fmt.Sprintf("%d × %d", v.Width, v.Height)
	}
	return ""
}

func formatNumber(value float64) string {
	return strconv.FormatFloat(value, 'f', -1, 64)
}

// FormatExposure displays a duration in seconds as a fraction of a second
// when a short, familiar fraction exists, and as decimal seconds otherwise.
func FormatExposure(seconds float64) string {
	if seconds <= 0 || math.IsNaN(seconds) || math.IsInf(seconds, 0) {
		return ""
	}
	if seconds >= 1 {
		return strings.TrimSpace(formatNumber(seconds)) + " s"
	}
	numerator, denominator := approximateFraction(seconds, 4096)
	if numerator > 0 && math.Abs(float64(numerator)/float64(denominator)-seconds)/seconds < 1e-4 {
		if numerator == 1 {
			return fmt.Sprintf("1/%d s", denominator)
		}
		return fmt.Sprintf("%d/%d s", numerator, denominator)
	}
	return formatNumber(seconds) + " s"
}

// approximateFraction finds the simplest fraction for a number in (0, 1)
// with a bounded denominator. A denominator scan keeps the result stable and
// avoids the special-case handling of continued fractions below one.
func approximateFraction(value float64, maxDenominator int) (int, int) {
	bestNumerator, bestDenominator := 0, 1
	bestError := math.Inf(1)
	for denominator := 1; denominator <= maxDenominator; denominator++ {
		numerator := int(math.Round(value * float64(denominator)))
		if numerator < 1 {
			continue
		}
		err := math.Abs(float64(numerator)/float64(denominator) - value)
		if err < bestError {
			bestNumerator, bestDenominator, bestError = numerator, denominator, err
		}
		if bestError == 0 {
			break
		}
	}
	return bestNumerator, bestDenominator
}
