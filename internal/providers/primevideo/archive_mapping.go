package primevideo

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/MarcoPoloResearchLab/download_your_data/internal/columnmapping"
)

var playbackNumericFields = []string{
	"Start Point Seconds", "End Point Seconds", "Seconds Paused", "Pause Count", "Rewind Count", "Fast Forward Count", "Seconds Buffered", "Buffer Count", "Error Count", "Fatal Error Count", "Dropped Frame Count", "Average Bandwidth", "Video Duration in 1080p", "Video Duration in 2K", "Video Duration in 4K", "Video Duration in 720p", "Video Duration in Full-SD", "Video Duration in SD", "Video Duration in Sub-SD",
}
var purchaseTimestampFields = []string{"Grant Time", "Rental Expiry Time", "Rental Playback Start Time"}

func sourceField(id, name, meaning string, required bool) columnmapping.Field {
	return columnmapping.Field{ID: id, Label: name, Meaning: meaning, Names: []string{name}, Required: required}
}
func optionalField(name, meaning string) columnmapping.Field {
	id := strings.NewReplacer(" ", "_", "-", "_", "(", "", ")", "").Replace(strings.ToLower(name))
	return sourceField(id, name, meaning, false)
}

func archiveSchema(name string) columnmapping.Schema {
	_, datasetID := fileKind(name)
	schema := columnmapping.Schema{ID: datasetID, Label: "Prime Video " + strings.ReplaceAll(datasetID, "_", " ")}
	switch name {
	case viewingFile:
		schema.Fields = []columnmapping.Field{
			sourceField("title", "Title", "The viewed source title, preserving episode and series information when supplied.", true),
			sourceField("date", "Playback Start Datetime (UTC)", "The actual playback-start timestamp in RFC3339 UTC format, not a release date.", true),
			optionalField("Seconds Viewed", "The recorded nonnegative playback duration in seconds; an absent value remains unknown."),
			optionalField("Playback End Datetime (UTC)", "The actual playback-end timestamp in RFC3339 UTC format when available."),
			optionalField("Material Type Description", "The exported playback classification such as Full, Feature, Short, Promo, Trailer, or Live."),
			optionalField("Profile Type", "The source adult or child profile category, using ADULT or CHILD when supplied."),
			optionalField("Is Autoplay", "The source Yes or No autoplay flag; an absent flag remains unknown."),
			optionalField("Is Deleted", "The source Yes or No deletion flag; an absent flag remains unknown."),
			optionalField("Device Model", "The source device model associated with this playback."),
			optionalField("Audio Language Code", "The playback audio-language code supplied by the source."),
			optionalField("Subtitle Language Code", "The playback subtitle-language code supplied by the source."),
		}
		for _, name := range playbackNumericFields {
			schema.Fields = append(schema.Fields, optionalField(name, "The exported nonnegative numeric playback counter or measurement identified by this field; preserve its source meaning."))
		}
	case watchFile:
		schema.Fields = []columnmapping.Field{
			sourceField("title", "Title Name", "The watched movie or series title from the supplementary watch record.", true),
			sourceField("date", "Most Recent Watch Date", "The timestamp of the most recent watch, in RFC3339 UTC format.", true),
			optionalField("Seconds Watched", "The nonnegative recorded seconds watched in this supplementary record."),
			optionalField("Title Description", "The source description for the watched title."),
			optionalField("Deleted from Watch History", "The source Yes or No flag recording history deletion."),
		}
	case searchFile:
		schema.Fields = []columnmapping.Field{
			sourceField("title", "Search Query from Customer", "The original search query entered by the customer.", true),
			sourceField("date", "Search Request Date", "The actual search timestamp in RFC3339 UTC format.", true),
		}
	case purchaseFile:
		schema.Fields = []columnmapping.Field{
			sourceField("title", "Title", "The title associated with the rental or purchase.", true),
			sourceField("date", "Origin Time", "The original rental or purchase timestamp in RFC3339 UTC format.", true),
			sourceField("offer_type", "Offer Type", "The source offer classification, exactly RENTAL or PURCHASE.", true),
		}
		for _, name := range purchaseTimestampFields {
			schema.Fields = append(schema.Fields, optionalField(name, "The optional source rental or purchase lifecycle timestamp in RFC3339 UTC format."))
		}
	case trailerFile:
		schema.Fields = []columnmapping.Field{
			sourceField("title", "Promoting Titles or Services", "The source title or service promoted by the viewed trailer.", true),
			sourceField("date", "Trailer Watch Date", "The actual trailer-viewing timestamp in RFC3339 UTC format.", true),
		}
	}
	return schema
}

type mappedCSV struct {
	rows      []map[string]string
	count     int
	confirmed columnmapping.Confirmed
	review    *columnmapping.Dataset
}

func readMappedCSV(ctx context.Context, file *zip.File, schema columnmapping.Schema, standardHeader []string, selections columnmapping.Confirmations) (mappedCSV, error) {
	reader, err := file.Open()
	if err != nil {
		return mappedCSV{}, newError("invalid_archive", 0, err)
	}
	contents, readErr := io.ReadAll(io.LimitReader(reader, int64(MaxExpandedBytes)+1))
	if err := errors.Join(readErr, reader.Close()); err != nil {
		return mappedCSV{}, newError("invalid_archive", 0, err)
	}
	if uint64(len(contents)) > MaxExpandedBytes || uint64(len(contents)) != file.UncompressedSize64 {
		return mappedCSV{}, newError("limit_exceeded", 0, nil)
	}
	parser, header, err := columnmapping.OpenCSV(bytes.NewReader(contents))
	if err != nil || columnmapping.ValidateHeader(header) != nil || len(header) < schema.MinColumns() {
		return mappedCSV{}, newError("invalid_header", 1, err)
	}
	matched, recognized := schema.Match(header)
	if schema.ID == ViewingDataset && needsPlaybackEvidenceReview(header, standardHeader, matched) {
		recognized = false
	}
	confirmed := columnmapping.Confirmed{HeaderSHA256: columnmapping.HeaderSHA256(header), Selection: matched}
	if selected, ok := selections[schema.ID]; ok {
		if selected.Check(header) != nil || selected.Selection.Validate(schema, len(header), true) != nil {
			return mappedCSV{}, newError("invalid_header", 1, nil)
		}
		confirmed = selected
		recognized = true
	}
	result := mappedCSV{rows: []map[string]string{}, confirmed: confirmed}
	samples := [][]string{}
	for {
		if err := ctx.Err(); err != nil {
			return mappedCSV{}, newError("canceled", 0, err)
		}
		fields, err := parser.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		ordinal := result.count + 2
		if err != nil || len(fields) != len(header) {
			return mappedCSV{}, newError("invalid_csv", ordinal, err)
		}
		if result.count >= MaxRows {
			return mappedCSV{}, newError("limit_exceeded", ordinal, nil)
		}
		result.count++
		for _, field := range fields {
			if len(field) > MaxFieldBytes || !utf8.ValidString(field) || strings.ContainsRune(field, 0) {
				return mappedCSV{}, newError("invalid_field", ordinal, nil)
			}
		}
		if !recognized {
			if len(samples) < columnmapping.MaxSampleRows {
				samples = append(samples, append([]string(nil), fields...))
			}
			continue
		}
		row := make(map[string]string, len(schema.Fields))
		for _, field := range schema.Fields {
			row[field.Names[0]] = confirmed.Value(fields, field.ID)
		}
		result.rows = append(result.rows, row)
	}
	if !recognized {
		profile, err := columnmapping.Sample(header, samples)
		if err != nil {
			return mappedCSV{}, newError("invalid_header", 1, err)
		}
		dataset := columnmapping.NewDataset(schema, profile)
		result.review = &dataset
	}
	return result, nil
}

func needsPlaybackEvidenceReview(header, standardHeader []string, selection columnmapping.Selection) bool {
	// These three fields determine whether a playback contributes to the viewing totals.
	if selection.Index("seconds_viewed") >= 0 && selection.Index("material_type_description") >= 0 && selection.Index("is_deleted") >= 0 {
		return false
	}
	for _, entry := range header {
		name := strings.TrimSpace(entry)
		if name != "" && !slices.ContainsFunc(standardHeader, func(known string) bool { return strings.EqualFold(name, known) }) {
			return true
		}
	}
	return false
}

func mappingFingerprint(schemas map[string]columnmapping.Schema, confirmed columnmapping.Confirmations) (string, error) {
	if len(confirmed) == 0 {
		return "", nil
	}
	normalized := make(columnmapping.Confirmations, len(confirmed))
	for dataset, selection := range confirmed {
		fields := make(columnmapping.Selection, len(schemas[dataset].Fields))
		for _, field := range schemas[dataset].Fields {
			if selected := selection.Selection[field.ID]; selected != nil {
				index := *selected
				fields[field.ID] = &index
			} else {
				fields[field.ID] = nil
			}
		}
		normalized[dataset] = columnmapping.Confirmed{HeaderSHA256: selection.HeaderSHA256, Selection: fields}
	}
	encoded, err := json.Marshal(normalized)
	if err != nil {
		return "", err
	}
	digest := sha256.Sum256(encoded)
	return hex.EncodeToString(digest[:]), nil
}
