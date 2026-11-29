package netflix

import (
	"context"
	"errors"
	"io"

	"github.com/MarcoPoloResearchLab/download_your_data/internal/columnmapping"
)

const (
	// ViewingActivityDataset identifies the Netflix viewing activity table.
	ViewingActivityDataset = "viewing_activity"
	mappingTitle           = "title"
	mappingDate            = "date"
	mappingBaseTitle       = "base_title"
)

var viewingActivitySchema = columnmapping.Schema{
	ID: ViewingActivityDataset, Label: "Viewing activity",
	Fields: []columnmapping.Field{
		{ID: mappingTitle, Label: "Full viewed title", Meaning: "The particular program, movie, or episode watched, with any season and episode detail. Prefer a field naming the watched program, even if some rows are blank. A separately named series, collection, or base title belongs to base_title. Choose unmapped if only such a base title is supplied.", Names: []string{"Title"}},
		{ID: mappingDate, Label: "Date watched", Meaning: "Select the date the user watched the title. Release and production dates do not identify viewing activity. Supported values use M/D/YY or YYYY-MM-DD.", Names: []string{"Date"}, Required: true},
		{ID: mappingBaseTitle, Label: "Series or movie title", Meaning: "A separately supplied parent series or base movie title without episode detail. Reserve the full program or episode title for the title role. Choose unmapped when no separate base title exists.", Names: []string{"BaseTitle", "Base Title", "Base_Title"}},
	},
	RequiredGroups: [][]string{{mappingTitle, mappingBaseTitle}},
}

// MappingDataset supplies the canonical Netflix field roles for a staged profile.
func MappingDataset(profile columnmapping.Profile) columnmapping.Dataset {
	return columnmapping.NewDataset(viewingActivitySchema, profile)
}

// ReadCSVMappingProfile profiles source columns without retaining viewing values.
func ReadCSVMappingProfile(ctx context.Context, source io.Reader) (columnmapping.Profile, error) {
	if err := contextError(ctx); err != nil {
		return columnmapping.Profile{}, err
	}
	reader, header, err := openViewingCSV(source)
	if err != nil {
		return columnmapping.Profile{}, err
	}
	if len(header) < viewingActivitySchema.MinColumns() {
		return columnmapping.Profile{}, newCSVError(CSVErrorInvalidHeader, 1, errors.New("too few columns for a viewing date and title"))
	}
	profile, err := columnmapping.SampleCSV(ctx, header, reader)
	if err != nil {
		if canceled := contextError(ctx); canceled != nil {
			return columnmapping.Profile{}, canceled
		}
		var sampleError *columnmapping.SampleError
		if errors.As(err, &sampleError) {
			code := CSVErrorInvalidCSV
			if sampleError.Width {
				code = CSVErrorInvalidRow
			}
			return columnmapping.Profile{}, newCSVError(code, sampleError.Row, err)
		}
		return columnmapping.Profile{}, newCSVError(CSVErrorInvalidHeader, 1, err)
	}
	if profile.SampledRows == 0 {
		return columnmapping.Profile{}, newCSVError(CSVErrorEmpty, 0, errors.New("file contains no viewing activity rows"))
	}
	return profile, nil
}

// ValidateConfirmedMapping checks a persisted Netflix selection at restart.
func ValidateConfirmedMapping(confirmed columnmapping.Confirmed) error {
	if !columnmapping.ValidDigest(confirmed.HeaderSHA256) {
		return errors.New("invalid confirmed Netflix source digest")
	}
	return confirmed.Selection.Validate(viewingActivitySchema, columnmapping.MaxColumns, true)
}

func mappedViewingColumns(header []string, confirmed columnmapping.Confirmed) (viewingActivityColumns, error) {
	if err := confirmed.Check(header); err != nil {
		return viewingActivityColumns{}, newCSVError(CSVErrorInvalidHeader, 1, err)
	}
	if err := confirmed.Selection.Validate(viewingActivitySchema, len(header), true); err != nil {
		return viewingActivityColumns{}, newCSVError(CSVErrorInvalidHeader, 1, err)
	}
	return viewingColumns(confirmed.Selection), nil
}

func viewingColumns(selection columnmapping.Selection) viewingActivityColumns {
	return viewingActivityColumns{
		title:     selection.Index(mappingTitle),
		date:      selection.Index(mappingDate),
		baseTitle: selection.Index(mappingBaseTitle),
	}
}
