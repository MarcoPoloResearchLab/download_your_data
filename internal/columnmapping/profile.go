// Package columnmapping describes an import's fields and bounded source evidence.
package columnmapping

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

const (
	MaxColumns     = 128
	MaxSampleRows  = 128
	maxHeaderBytes = 160
)

// Column contains type counts for a numbered source field, without its values.
type Column struct {
	ID         int    `json:"id"`
	Name       string `json:"name"`
	NonEmpty   int    `json:"non_empty"`
	Text       int    `json:"text"`
	Numeric    int    `json:"numeric"`
	MDYDates   int    `json:"mdy_dates"`
	ISODates   int    `json:"iso_dates"`
	Timestamps int    `json:"timestamps"`
}

// Profile contains only bounded evidence about a dataset's named fields.
type Profile struct {
	Columns      []Column `json:"columns"`
	SampledRows  int      `json:"sampled_rows"`
	HeaderSHA256 string   `json:"header_sha256"`
}

// SampleError describes a malformed sampled record without including its values.
type SampleError struct {
	Row   int
	Width bool
	cause error
}

func (failure *SampleError) Error() string { return fmt.Sprintf("invalid sample row %d", failure.Row) }
func (failure *SampleError) Unwrap() error { return failure.cause }

// OpenCSV reads the BOM and names once and leaves the reader at the first row.
func OpenCSV(source io.Reader) (*csv.Reader, []string, error) {
	if source == nil {
		return nil, nil, errors.New("CSV source is required")
	}
	buffer := bufio.NewReader(source)
	if prefix, _ := buffer.Peek(3); string(prefix) == "\ufeff" {
		_, _ = buffer.Discard(3)
	}
	reader := csv.NewReader(buffer)
	reader.FieldsPerRecord = -1
	reader.ReuseRecord = true
	header, err := reader.Read()
	if err != nil {
		return nil, nil, err
	}
	return reader, slices.Clone(header), nil
}

// SampleCSV profiles the first bounded set of rows in a CSV with a known header.
func SampleCSV(ctx context.Context, header []string, reader *csv.Reader) (Profile, error) {
	profile, err := newProfile(header)
	if err != nil {
		return Profile{}, err
	}
	for profile.SampledRows < MaxSampleRows {
		if err := ctx.Err(); err != nil {
			return Profile{}, err
		}
		row, err := reader.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return Profile{}, &SampleError{Row: profile.SampledRows + 2, cause: err}
		}
		if err := profile.count(row); err != nil {
			return Profile{}, err
		}
	}
	return profile, profile.Validate()
}

// Sample profiles scalar fields from a provider's structured records.
func Sample(header []string, rows [][]string) (Profile, error) {
	profile, err := newProfile(header)
	if err != nil {
		return Profile{}, err
	}
	for _, row := range rows[:min(MaxSampleRows, len(rows))] {
		if err := profile.count(row); err != nil {
			return Profile{}, err
		}
	}
	return profile, profile.Validate()
}

func newProfile(header []string) (Profile, error) {
	if err := ValidateHeader(header); err != nil {
		return Profile{}, err
	}
	profile := Profile{Columns: make([]Column, len(header)), HeaderSHA256: HeaderSHA256(header)}
	for index, name := range header {
		profile.Columns[index] = Column{ID: index, Name: name}
	}
	return profile, nil
}

// ValidateHeader checks the name and width limits for a review profile.
func ValidateHeader(header []string) error {
	if len(header) == 0 || len(header) > MaxColumns {
		return errors.New("unsupported number of source columns")
	}
	for index, name := range header {
		if !boundedName(name, maxHeaderBytes) {
			return fmt.Errorf("invalid source column name at position %d", index+1)
		}
	}
	return nil
}

func (profile *Profile) count(row []string) error {
	if len(row) != len(profile.Columns) {
		return &SampleError{Row: profile.SampledRows + 2, Width: true}
	}
	profile.SampledRows++
	for index, value := range row {
		profile.Columns[index].countValue(value)
	}
	return nil
}

func (column *Column) countValue(value string) {
	if strings.TrimSpace(value) == "" {
		return
	}
	column.NonEmpty++
	switch {
	case len(value) >= 6 && len(value) <= 8 && strings.Count(value, "/") == 2 && isCalendarValue("1/2/06", value):
		column.MDYDates++
	case len(value) == len(time.DateOnly) && isCalendarValue(time.DateOnly, value):
		column.ISODates++
	case len(value) >= len(time.RFC3339)-5 && len(value) <= 35 && isCalendarValue(time.RFC3339Nano, value):
		column.Timestamps++
	default:
		if number, err := strconv.ParseFloat(value, 64); err == nil && !math.IsNaN(number) && !math.IsInf(number, 0) {
			column.Numeric++
		} else {
			column.Text++
		}
	}
}

func isCalendarValue(layout, value string) bool {
	_, err := time.Parse(layout, value)
	return err == nil
}

// Validate checks the shape and aggregates of stored or outbound evidence.
func (profile Profile) Validate() error {
	if len(profile.Columns) == 0 || len(profile.Columns) > MaxColumns || profile.SampledRows < 0 || profile.SampledRows > MaxSampleRows {
		return errors.New("invalid source column profile")
	}
	for index, column := range profile.Columns {
		if column.ID != index || !boundedName(column.Name, maxHeaderBytes) || column.NonEmpty < 0 || column.NonEmpty > profile.SampledRows {
			return errors.New("invalid profiled column")
		}
		total := 0
		for _, count := range []int{column.Text, column.Numeric, column.MDYDates, column.ISODates, column.Timestamps} {
			if count < 0 || count > column.NonEmpty {
				return errors.New("invalid column type count")
			}
			total += count
		}
		if total != column.NonEmpty {
			return errors.New("column counts do not match")
		}
	}
	if HeaderSHA256(profile.Header()) != profile.HeaderSHA256 {
		return errors.New("column profile header digest does not match")
	}
	return nil
}

// Header returns the ordered source column names independently of the profile.
func (profile Profile) Header() []string {
	names := make([]string, len(profile.Columns))
	for index, column := range profile.Columns {
		names[index] = column.Name
	}
	return names
}

// Clone returns an independent profile.
func (profile Profile) Clone() Profile {
	profile.Columns = slices.Clone(profile.Columns)
	return profile
}

// HeaderSHA256 fingerprints the ordered column names without delimiter ambiguities.
func HeaderSHA256(header []string) string {
	hash := sha256.New()
	for _, name := range header {
		_, _ = io.WriteString(hash, strconv.Itoa(len(name))+":")
		_, _ = io.WriteString(hash, name)
	}
	return hex.EncodeToString(hash.Sum(nil))
}

// ValidDigest reports whether a value is a canonical lowercase SHA-256 digest.
func ValidDigest(value string) bool {
	decoded, err := hex.DecodeString(value)
	return err == nil && len(decoded) == sha256.Size && hex.EncodeToString(decoded) == value
}

func boundedName(name string, maximum int) bool {
	return len(name) <= maximum && utf8.ValidString(name) && strings.IndexFunc(name, unicode.IsControl) < 0
}
