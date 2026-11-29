package columnmapping

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// Field defines a target field owned by one import adapter.
type Field struct {
	ID       string   `json:"id"`
	Label    string   `json:"label"`
	Meaning  string   `json:"meaning"`
	Names    []string `json:"-"`
	Required bool     `json:"required"`
}

// Schema declares a dataset's supported target fields and required groups.
type Schema struct {
	ID             string     `json:"id"`
	Label          string     `json:"label"`
	Fields         []Field    `json:"fields"`
	RequiredGroups [][]string `json:"required_groups,omitempty"`
}

// Selection maps target field IDs to source column IDs. Nil leaves a field unassigned.
type Selection map[string]*int

// Advisor suggests selections from schema metadata and a bounded profile.
type Advisor interface {
	Suggest(context.Context, Dataset) (Selection, error)
}

// Dataset combines target roles and the source evidence for a review.
type Dataset struct {
	Schema
	Profile  Profile   `json:"profile"`
	Defaults Selection `json:"defaults"`
}

// Required is returned by a provider when valid source structure needs mapping.
type Required struct{ Datasets []Dataset }

func (*Required) Error() string { return "source field mapping requires review" }

// Confirmed binds a complete selection to its profiled source fields.
type Confirmed struct {
	HeaderSHA256 string    `json:"header_sha256"`
	Selection    Selection `json:"mapping"`
}

// Confirmations maps dataset IDs to confirmed field selections.
type Confirmations map[string]Confirmed

var fieldIdentifier = regexp.MustCompile(`^[a-z][a-z0-9_]{0,63}$`)

// Match returns unambiguous name matches and whether every required role is mapped.
func (schema Schema) Match(header []string) (Selection, bool) {
	positions := make(map[string][]int, len(header))
	for index, name := range header {
		key := strings.ToLower(strings.TrimSpace(name))
		positions[key] = append(positions[key], index)
	}
	selection := make(Selection, len(schema.Fields))
	ambiguous := false
	for _, field := range schema.Fields {
		var matches []int
		for _, name := range field.Names {
			matches = append(matches, positions[strings.ToLower(strings.TrimSpace(name))]...)
		}
		if len(matches) == 1 {
			selection[field.ID] = &matches[0]
		} else if len(matches) > 1 {
			ambiguous = true
		}
	}
	return selection, !ambiguous && selection.Validate(schema, len(header), true) == nil
}

// MinColumns reports the smallest workable number of source columns.
func (schema Schema) MinColumns() int {
	required := make(map[string]bool)
	for _, field := range schema.Fields {
		if field.Required {
			required[field.ID] = true
		}
	}
	count := len(required)
	for _, group := range schema.RequiredGroups {
		if !slices.ContainsFunc(group, func(id string) bool { return required[id] }) {
			count++
		}
	}
	return count
}

// NewDataset presents deterministic name matches as editable selections.
func NewDataset(schema Schema, profile Profile) Dataset {
	defaults, _ := schema.Match(profile.Header())
	return Dataset{Schema: schema, Profile: profile, Defaults: defaults}
}

// Validate checks the complete bounded dataset review before it is used.
func (dataset Dataset) Validate() error {
	if !fieldIdentifier.MatchString(dataset.ID) || dataset.Label == "" || !boundedName(dataset.Label, 160) ||
		len(dataset.Fields) == 0 || len(dataset.Fields) > MaxColumns || len(dataset.Profile.Columns) < dataset.MinColumns() {
		return errors.New("invalid mapping dataset schema")
	}
	fields := make(map[string]bool, len(dataset.Fields))
	for _, field := range dataset.Fields {
		if !fieldIdentifier.MatchString(field.ID) || field.Label == "" || !boundedName(field.Label, 160) ||
			field.Meaning == "" || !boundedName(field.Meaning, 400) || fields[field.ID] {
			return errors.New("invalid target field definition")
		}
		fields[field.ID] = true
	}
	grouped := make(map[string]bool)
	for _, group := range dataset.RequiredGroups {
		if len(group) < 2 {
			return errors.New("invalid required field group")
		}
		for _, field := range group {
			if !fields[field] || grouped[field] {
				return errors.New("invalid required group field")
			}
			grouped[field] = true
		}
	}
	if err := dataset.Profile.Validate(); err != nil {
		return err
	}
	return dataset.Defaults.Validate(dataset.Schema, len(dataset.Profile.Columns), false)
}

// Validate rejects unknown, duplicate, or out-of-range selections. Complete mappings satisfy required roles.
func (selection Selection) Validate(schema Schema, columnCount int, complete bool) error {
	fields := make(map[string]bool, len(schema.Fields))
	for _, field := range schema.Fields {
		fields[field.ID] = true
		if complete && field.Required && selection[field.ID] == nil {
			return errors.New("a required field is unassigned")
		}
	}
	for _, group := range schema.RequiredGroups {
		if complete && !slices.ContainsFunc(group, func(id string) bool { return selection[id] != nil }) {
			return errors.New("a required field group is unassigned")
		}
	}
	used := make(map[int]bool, len(selection))
	for field, column := range selection {
		if !fields[field] {
			return errors.New("unknown target field")
		}
		if column == nil {
			continue
		}
		if *column < 0 || *column >= columnCount || used[*column] {
			return errors.New("unknown or repeated source column")
		}
		used[*column] = true
	}
	return nil
}

// Index returns the selected source column index or -1 for an unassigned role.
func (selection Selection) Index(fieldID string) int {
	if index := selection[fieldID]; index != nil {
		return *index
	}
	return -1
}

// Confirm validates and binds an editable selection to the source profile.
func (dataset Dataset) Confirm(selection Selection) (Confirmed, error) {
	if err := selection.Validate(dataset.Schema, len(dataset.Profile.Columns), true); err != nil {
		return Confirmed{}, err
	}
	bound := make(Selection, len(dataset.Fields))
	for _, field := range dataset.Fields {
		if selected := selection[field.ID]; selected != nil {
			index := *selected
			bound[field.ID] = &index
		} else {
			bound[field.ID] = nil
		}
	}
	return Confirmed{HeaderSHA256: dataset.Profile.HeaderSHA256, Selection: bound}, nil
}

// ConfirmAll requires exactly one valid mapping for each dataset in the review.
func ConfirmAll(datasets []Dataset, selections map[string]Selection) (Confirmations, error) {
	if len(datasets) == 0 || len(datasets) != len(selections) {
		return nil, errors.New("map every dataset in this import")
	}
	confirmed := make(Confirmations, len(datasets))
	for _, dataset := range datasets {
		selection, exists := selections[dataset.ID]
		if !exists {
			return nil, errors.New("a dataset mapping is missing")
		}
		bound, err := dataset.Confirm(selection)
		if err != nil {
			return nil, fmt.Errorf("confirm dataset %s: %w", dataset.ID, err)
		}
		confirmed[dataset.ID] = bound
	}
	return confirmed, nil
}

// Check binds a decoded confirmation to the same ordered source names.
func (confirmed Confirmed) Check(header []string) error {
	if len(header) == 0 || HeaderSHA256(header) != confirmed.HeaderSHA256 {
		return errors.New("source columns differ from the confirmed mapping")
	}
	for _, index := range confirmed.Selection {
		if index != nil && (*index < 0 || *index >= len(header)) {
			return errors.New("confirmed mapping uses an unknown source column")
		}
	}
	return nil
}

// Index returns the confirmed column index or -1 for an unassigned role.
func (confirmed Confirmed) Index(fieldID string) int { return confirmed.Selection.Index(fieldID) }

// Matches checks whether a repeated selection names the same source columns.
func (confirmed Confirmed) Matches(selection Selection) bool {
	for field := range selection {
		if _, exists := confirmed.Selection[field]; !exists || confirmed.Index(field) != selection.Index(field) {
			return false
		}
	}
	for field := range confirmed.Selection {
		if confirmed.Index(field) != selection.Index(field) {
			return false
		}
	}
	return true
}

// Value reads a field from a row already checked against its header.
func (confirmed Confirmed) Value(row []string, fieldID string) string {
	if index := confirmed.Index(fieldID); index >= 0 {
		return row[index]
	}
	return ""
}
