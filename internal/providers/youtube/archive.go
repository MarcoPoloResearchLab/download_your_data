// Package youtube imports Google Takeout watch and search history JSON.
package youtube

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"path"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/MarcoPoloResearchLab/download_your_data/internal/columnmapping"
	"github.com/MarcoPoloResearchLab/download_your_data/internal/providers/media"
)

const (
	// MaxUploadBytes bounds a compressed Takeout archive.
	MaxUploadBytes = 64 * 1024 * 1024
	// MaxRows bounds the combined watch and search entries.
	MaxRows = 250000
	// EmptyRevision identifies an absent snapshot.
	EmptyRevision            = "empty"
	maxExpandedBytes         = 128 * 1024 * 1024
	maxArchiveEntries        = 512
	maxRecordBytes           = 64 * 1024
	maxFieldBytes            = 8192
	maxMappingFieldNameBytes = 128
	watchFilename            = "watch-history.json"
	searchFilename           = "search-history.json"
)

var (
	// ErrTooLarge identifies a source size limit.
	ErrTooLarge = errors.New("YouTube import exceeds its size limit")
	// ErrStaleRevision identifies an obsolete mutation precondition.
	ErrStaleRevision = errors.New("YouTube import revision changed")
	// ErrBusy identifies an active provider writer.
	ErrBusy        = errors.New("YouTube provider is busy")
	videoIDPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{11}$`)
)

// InputError identifies an invalid archive or source entry without disclosing input.
type InputError struct {
	Row   int
	cause error
}

func (failure *InputError) Error() string {
	return fmt.Sprintf("validate YouTube history entry %d: %v", failure.Row, failure.cause)
}

// Unwrap exposes the boundary error.
func (failure *InputError) Unwrap() error { return failure.cause }
func invalidInput(row int, message string) error {
	return &InputError{Row: row, cause: errors.New(message)}
}

// Generation summarizes one active private import.
type Generation struct {
	ID          string `json:"id"`
	RecordCount int    `json:"record_count"`
	StartDate   string `json:"start_date"`
	EndDate     string `json:"end_date"`
}

// Snapshot supplies provider metadata and its mutation precondition.
type Snapshot struct {
	Revision         string      `json:"revision"`
	ActiveGeneration *Generation `json:"active_generation"`
}

type sourceRow struct {
	File    string     `json:"file"`
	Row     int        `json:"row"`
	Kind    media.Kind `json:"kind"`
	Title   string     `json:"title"`
	URL     string     `json:"url"`
	Time    string     `json:"time"`
	Channel string     `json:"channel"`
	videoID string
}

type activityJSON struct {
	Header    string   `json:"header"`
	Title     string   `json:"title"`
	TitleURL  string   `json:"titleUrl"`
	Time      string   `json:"time"`
	Products  []string `json:"products"`
	Subtitles []struct {
		Name string `json:"name"`
		URL  string `json:"url"`
	} `json:"subtitles"`
}

// Archive owns validated source entries without retaining the uploaded ZIP.
type Archive struct {
	rows     []sourceRow
	records  []media.Record
	snapshot Snapshot
}

// Snapshot returns detached metadata.
func (archive Archive) Snapshot() Snapshot {
	snapshot := archive.snapshot
	if snapshot.Revision == "" {
		snapshot.Revision = EmptyRevision
	}
	if snapshot.ActiveGeneration != nil {
		generation := *snapshot.ActiveGeneration
		snapshot.ActiveGeneration = &generation
	}
	return snapshot
}

// Records returns detached record storage.
func (archive Archive) Records() []media.Record { return slices.Clone(archive.records) }

// Parse validates bounded JSON history members without extracting the archive.
func Parse(ctx context.Context, input io.Reader) (Archive, error) {
	return ParseMapped(ctx, input, nil)
}

// ParseMapped validates fixed Takeout datasets under independent confirmed field mappings.
func ParseMapped(ctx context.Context, input io.Reader, selections columnmapping.Confirmations) (Archive, error) {
	if err := ctx.Err(); err != nil {
		return Archive{}, err
	}
	encoded, err := io.ReadAll(io.LimitReader(input, MaxUploadBytes+1))
	if err != nil {
		return Archive{}, fmt.Errorf("read YouTube archive: %w", err)
	}
	if len(encoded) > MaxUploadBytes {
		return Archive{}, ErrTooLarge
	}
	reader, err := zip.NewReader(bytes.NewReader(encoded), int64(len(encoded)))
	if err != nil {
		return Archive{}, invalidInput(0, "invalid ZIP archive")
	}
	if len(reader.File) > maxArchiveEntries {
		return Archive{}, ErrTooLarge
	}
	files := []*zip.File{}
	names := map[string]bool{}
	datasets := map[string]bool{}
	var expanded uint64
	for _, file := range reader.File {
		if err := ctx.Err(); err != nil {
			return Archive{}, err
		}
		name := file.Name
		clean := strings.TrimSuffix(name, "/")
		if clean == "" || strings.HasPrefix(name, "/") || strings.ContainsAny(name, "\\\x00") || path.Clean(clean) != clean || strings.Contains(clean, ":") || clean == ".." || strings.HasPrefix(clean, "../") || names[name] {
			return Archive{}, invalidInput(0, "unsafe or duplicate archive path")
		}
		names[name] = true
		if file.UncompressedSize64 > maxExpandedBytes || expanded > maxExpandedBytes-file.UncompressedSize64 {
			return Archive{}, ErrTooLarge
		}
		expanded += file.UncompressedSize64
		if file.UncompressedSize64 > 1024*1024 && (file.CompressedSize64 == 0 || file.UncompressedSize64/file.CompressedSize64 > 1000) {
			return Archive{}, ErrTooLarge
		}
		base := path.Base(name)
		if strings.HasSuffix(name, "/") || (base != watchFilename && base != searchFilename) {
			continue
		}
		if len(name) > maxFieldBytes {
			return Archive{}, invalidInput(0, "history source path exceeds its size bound")
		}
		if datasets[base] {
			return Archive{}, invalidInput(0, "duplicate history dataset")
		}
		datasets[base] = true
		files = append(files, file)
	}
	slices.SortFunc(files, func(left, right *zip.File) int { return strings.Compare(left.Name, right.Name) })
	shapes := []datasetShape{}
	required := []columnmapping.Dataset{}
	count := 0
	for _, file := range files {
		shape, err := inspectDataset(ctx, file, MaxRows-count)
		if err != nil {
			return Archive{}, err
		}
		count += shape.count
		if shape.count == 0 {
			continue
		}
		if selected, ok := selections[shape.schema.ID]; ok {
			if selected.Check(shape.header) != nil || selected.Selection.Validate(shape.schema, len(shape.header), true) != nil {
				return Archive{}, invalidInput(0, "invalid confirmed history fields")
			}
			shape.confirmed = selected
			shape.recognized = true
		}
		if !shape.recognized {
			samples := make([][]string, len(shape.samples))
			for index, sample := range shape.samples {
				samples[index] = make([]string, len(shape.header))
				for column, name := range shape.header {
					samples[index][column] = sample[name]
				}
			}
			profile, err := columnmapping.Sample(shape.header, samples)
			if err != nil {
				return Archive{}, invalidInput(0, "invalid history field profile")
			}
			required = append(required, columnmapping.NewDataset(shape.schema, profile))
		}
		shapes = append(shapes, shape)
	}
	if count == 0 {
		return Archive{}, invalidInput(0, "select History in JSON format and include at least one entry")
	}
	for id := range selections {
		found := false
		for _, shape := range shapes {
			found = found || shape.schema.ID == id
		}
		if !found {
			return Archive{}, invalidInput(0, "unknown history dataset confirmation")
		}
	}
	rows := []sourceRow{}
	for _, shape := range shapes {
		if !shape.recognized {
			continue
		}
		parsed, err := parseMappedDataset(ctx, shape)
		if err != nil {
			return Archive{}, err
		}
		rows = append(rows, parsed...)
	}
	if len(required) > 0 {
		return Archive{}, &columnmapping.Required{Datasets: required}
	}
	return buildArchive(ctx, rows)
}

type datasetShape struct {
	file       *zip.File
	schema     columnmapping.Schema
	header     []string
	samples    []map[string]string
	confirmed  columnmapping.Confirmed
	recognized bool
	count      int
}

func historySchema(file *zip.File) columnmapping.Schema {
	schema := columnmapping.Schema{ID: "watch_history", Label: "YouTube watch history", Fields: []columnmapping.Field{
		{ID: "title", Label: "Title", Meaning: "The original watched video title or source activity title.", Names: []string{"title"}},
		{ID: "time", Label: "Activity timestamp", Meaning: "The actual activity timestamp in RFC3339 format, not a video's release date.", Names: []string{"time"}, Required: true},
		{ID: "title_url", Label: "YouTube URL", Meaning: "The source YouTube link for this activity.", Names: []string{"titleUrl"}},
	}}
	if path.Base(file.Name) == searchFilename {
		schema.ID = "search_history"
		schema.Label = "YouTube search history"
		schema.Fields[0].Required = true
		schema.Fields[0].Meaning = "The original search query or source search-activity title."
	}
	return schema
}

func inspectDataset(ctx context.Context, file *zip.File, remaining int) (datasetShape, error) {
	shape := datasetShape{file: file, schema: historySchema(file)}
	names := map[string]bool{}
	count, err := visitDataset(ctx, file, remaining, func(ordinal int, activity activityJSON, fields map[string]json.RawMessage) error {
		stringsByName := map[string]string{}
		for name, raw := range fields {
			if name == "header" || name == "products" || name == "subtitles" {
				continue
			}
			encoded := bytes.TrimSpace(raw)
			if len(encoded) == 0 || (encoded[0] != '"' && !bytes.Equal(encoded, []byte("null"))) {
				continue
			}
			if len(name) > maxMappingFieldNameBytes || strings.ContainsRune(name, '\x00') {
				return invalidInput(ordinal, "invalid history field name")
			}
			var value string
			if err := json.Unmarshal(encoded, &value); err != nil {
				return invalidInput(ordinal, "invalid history string field")
			}
			if len(value) > maxFieldBytes || strings.ContainsRune(value, '\x00') {
				return invalidInput(ordinal, "history field exceeds its text bound")
			}
			names[name] = true
			if len(names) > columnmapping.MaxColumns {
				return invalidInput(ordinal, "too many history fields")
			}
			stringsByName[name] = value
		}
		if len(shape.samples) < columnmapping.MaxSampleRows {
			shape.samples = append(shape.samples, stringsByName)
		}
		return nil
	})
	if err != nil {
		return datasetShape{}, err
	}
	shape.count = count
	for name := range names {
		shape.header = append(shape.header, name)
	}
	slices.Sort(shape.header)
	if count == 0 {
		return shape, nil
	}
	if len(shape.header) < shape.schema.MinColumns() || columnmapping.ValidateHeader(shape.header) != nil {
		return datasetShape{}, invalidInput(0, "insufficient history string fields")
	}
	matched, recognized := shape.schema.Match(shape.header)
	matchedFields := 0
	for _, field := range shape.schema.Fields {
		if matched.Index(field.ID) >= 0 {
			matchedFields++
		}
	}
	missingRepresentation := matched.Index("title") == -1 || matched.Index("title_url") == -1
	if shape.schema.ID == "watch_history" && missingRepresentation && len(shape.header) > matchedFields {
		recognized = false
	}
	shape.confirmed = columnmapping.Confirmed{Selection: matched}
	shape.recognized = recognized
	return shape, nil
}

func visitDataset(ctx context.Context, file *zip.File, remaining int, visit func(int, activityJSON, map[string]json.RawMessage) error) (int, error) {
	handle, err := file.Open()
	if err != nil {
		return 0, invalidInput(0, "cannot read history dataset")
	}
	defer handle.Close()
	encoded, err := io.ReadAll(io.LimitReader(handle, maxExpandedBytes+1))
	if err != nil {
		return 0, invalidInput(0, "invalid history dataset")
	}
	if len(encoded) > maxExpandedBytes {
		return 0, ErrTooLarge
	}
	if !utf8.Valid(encoded) {
		return 0, invalidInput(0, "invalid UTF-8 history")
	}
	decoder := json.NewDecoder(bytes.NewReader(bytes.TrimPrefix(encoded, []byte("\xef\xbb\xbf"))))
	token, err := decoder.Token()
	if err != nil || token != json.Delim('[') {
		return 0, invalidInput(0, "history must be a JSON array")
	}
	count := 0
	for decoder.More() {
		if err := ctx.Err(); err != nil {
			return 0, err
		}
		if count >= remaining {
			return 0, ErrTooLarge
		}
		ordinal := count + 2
		var raw json.RawMessage
		if err := decoder.Decode(&raw); err != nil {
			return 0, invalidInput(ordinal, "invalid history JSON")
		}
		if len(raw) > maxRecordBytes {
			return 0, ErrTooLarge
		}
		fields, err := activityFields(raw, ordinal)
		if err != nil {
			return 0, err
		}
		var activity activityJSON
		if err := json.Unmarshal(raw, &activity); err != nil {
			return 0, invalidInput(ordinal, "invalid activity fields")
		}
		if activity.Header != "YouTube" && activity.Header != "YouTube Music" && !slices.Contains(activity.Products, "YouTube") && !slices.Contains(activity.Products, "YouTube Music") {
			return 0, invalidInput(ordinal, "activity belongs to another service")
		}
		if len(activity.Subtitles) > 0 && (len(activity.Subtitles[0].Name) > maxFieldBytes || strings.ContainsRune(activity.Subtitles[0].Name, '\x00')) {
			return 0, invalidInput(ordinal, "invalid bounded source channel")
		}
		if err := visit(ordinal, activity, fields); err != nil {
			return 0, err
		}
		count++
	}
	if token, err = decoder.Token(); err != nil || token != json.Delim(']') {
		return 0, invalidInput(0, "unterminated history array")
	}
	var extra any
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		return 0, invalidInput(0, "trailing history data")
	}
	return count, nil
}

func activityFields(raw []byte, ordinal int) (map[string]json.RawMessage, error) {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	token, err := decoder.Token()
	if err != nil || token != json.Delim('{') {
		return nil, invalidInput(ordinal, "history entries must be JSON objects")
	}
	fields := map[string]json.RawMessage{}
	for decoder.More() {
		token, err := decoder.Token()
		if err != nil {
			return nil, invalidInput(ordinal, "invalid history field")
		}
		name, ok := token.(string)
		if !ok {
			return nil, invalidInput(ordinal, "invalid history field name")
		}
		if _, exists := fields[name]; exists {
			return nil, invalidInput(ordinal, "duplicate history field name")
		}
		var value json.RawMessage
		if err := decoder.Decode(&value); err != nil {
			return nil, invalidInput(ordinal, "invalid history field value")
		}
		fields[name] = value
	}
	if _, err := decoder.Token(); err != nil {
		return nil, invalidInput(ordinal, "unterminated history entry")
	}
	return fields, nil
}

func parseMappedDataset(ctx context.Context, shape datasetShape) ([]sourceRow, error) {
	kind := media.ActivityEntry
	if shape.schema.ID == "search_history" {
		kind = media.Search
	}
	rows := []sourceRow{}
	_, err := visitDataset(ctx, shape.file, shape.count, func(ordinal int, activity activityJSON, fields map[string]json.RawMessage) error {
		values := make([]string, len(shape.header))
		for _, field := range shape.schema.Fields {
			index := shape.confirmed.Index(field.ID)
			if index < 0 {
				continue
			}
			raw, exists := fields[shape.header[index]]
			if !exists {
				continue
			}
			encoded := bytes.TrimSpace(raw)
			if len(encoded) == 0 || (encoded[0] != '"' && !bytes.Equal(encoded, []byte("null"))) {
				return invalidInput(ordinal, "mapped history fields must be strings")
			}
			if err := json.Unmarshal(encoded, &values[index]); err != nil {
				return invalidInput(ordinal, "invalid mapped history string")
			}
		}
		row := sourceRow{File: shape.file.Name, Row: ordinal, Kind: kind, Title: shape.confirmed.Value(values, "title"), URL: shape.confirmed.Value(values, "title_url"), Time: shape.confirmed.Value(values, "time")}
		if len(activity.Subtitles) > 0 {
			row.Channel = activity.Subtitles[0].Name
		}
		if err := row.validate(); err != nil {
			return err
		}
		rows = append(rows, row)
		return nil
	})
	return rows, err
}

func (row *sourceRow) validate() error {
	for _, field := range []string{row.File, row.Title, row.URL, row.Time, row.Channel} {
		if len(field) > maxFieldBytes || !utf8.ValidString(field) || strings.ContainsRune(field, '\x00') {
			return invalidInput(row.Row, "invalid bounded source text")
		}
	}
	filename := path.Base(row.File)
	if row.Row < 2 || (row.Kind == media.ActivityEntry && filename != watchFilename) || (row.Kind == media.Search && filename != searchFilename) || (row.Kind != media.ActivityEntry && row.Kind != media.Search) {
		return invalidInput(row.Row, "invalid source dataset")
	}
	if row.Kind == media.Search && strings.TrimSpace(row.Title) == "" {
		return invalidInput(row.Row, "missing search text")
	}
	timestamp, err := time.Parse(time.RFC3339Nano, row.Time)
	if err != nil || timestamp.Year() < 1 || timestamp.Year() > 9999 {
		return invalidInput(row.Row, "invalid activity timestamp")
	}
	timestamp = timestamp.UTC()
	if timestamp.Year() < 1 || timestamp.Year() > 9999 {
		return invalidInput(row.Row, "activity timestamp is outside the supported years")
	}
	row.Time = timestamp.Format(time.RFC3339Nano)
	if row.URL == "" {
		return nil
	}
	target, err := url.Parse(row.URL)
	if err != nil || target.Scheme != "https" || target.User != nil || target.Fragment != "" || target.Port() != "" || !slices.Contains([]string{"www.youtube.com", "youtube.com", "music.youtube.com", "m.youtube.com", "youtu.be"}, target.Host) {
		return invalidInput(row.Row, "invalid YouTube activity URL")
	}
	if row.Kind == media.Search {
		if target.Path != "/results" {
			return invalidInput(row.Row, "invalid YouTube search URL")
		}
		row.URL = ""
		return nil
	}
	switch {
	case target.Path == "/watch":
		identities := target.Query()["v"]
		if len(identities) > 1 {
			return invalidInput(row.Row, "ambiguous YouTube video identity")
		}
		row.videoID = target.Query().Get("v")
	case target.Host == "youtu.be":
		row.videoID = strings.TrimPrefix(target.Path, "/")
	case strings.HasPrefix(target.Path, "/shorts/"):
		row.videoID = strings.TrimPrefix(target.Path, "/shorts/")
	}
	if row.videoID != "" && !videoIDPattern.MatchString(row.videoID) {
		return invalidInput(row.Row, "invalid YouTube video identity")
	}
	row.URL = ""
	if row.videoID != "" {
		row.URL = "https://www.youtube.com/watch?v=" + row.videoID
	}
	return nil
}

// canonicalRevision hashes validated rows incrementally and reserves the complete
// persisted envelope before accepting each bounded row encoding.
func canonicalRevision(ctx context.Context, rows []sourceRow, stateLimit int) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	envelope, err := json.Marshal(libraryState{
		Contract: storeContract, Revision: strings.Repeat("0", sha256.Size*2), Rows: []sourceRow{},
	})
	if err != nil {
		return "", fmt.Errorf("encode YouTube state envelope: %w", err)
	}
	remaining := stateLimit - len(envelope)
	if remaining < 0 {
		return "", fmt.Errorf("bound YouTube state envelope: %w", ErrTooLarge)
	}
	hasher := sha256.New()
	_, _ = io.WriteString(hasher, "[")
	for index, row := range rows {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		encoded, err := json.Marshal(row)
		if err != nil {
			return "", fmt.Errorf("encode YouTube entry %d: %w", row.Row, err)
		}
		separator := ""
		if index > 0 {
			separator = ","
		}
		entryBytes := len(separator) + len(encoded)
		if entryBytes > remaining {
			return "", fmt.Errorf("bound YouTube state at entry %d: %w", row.Row, ErrTooLarge)
		}
		remaining -= entryBytes
		_, _ = io.WriteString(hasher, separator)
		_, _ = hasher.Write(encoded)
	}
	_, _ = io.WriteString(hasher, "]")
	return hex.EncodeToString(hasher.Sum(nil)), nil
}

func buildArchive(ctx context.Context, rows []sourceRow) (Archive, error) {
	revision, err := canonicalRevision(ctx, rows, maxStateBytes)
	if err != nil {
		return Archive{}, err
	}
	generation := Generation{ID: revision, RecordCount: len(rows), StartDate: rows[0].Time[:10], EndDate: rows[0].Time[:10]}
	records := make([]media.Record, 0, len(rows))
	for _, row := range rows {
		if err := ctx.Err(); err != nil {
			return Archive{}, err
		}
		identityInput := string(row.Kind) + "\x00" + row.Title
		if row.Kind == media.ActivityEntry {
			identityInput = "watch\x00" + row.videoID
			if row.videoID == "" {
				identityInput = fmt.Sprintf("entry\x00%s\x00%d\x00%s", row.File, row.Row, row.Time)
			}
		}
		titleDigest := sha256.Sum256([]byte(identityInput))
		value := media.Activity{
			Provider: media.YouTube, Kind: row.Kind, Title: row.Title, RawTitle: row.Title,
			SourceDate: row.Time, Timestamp: row.Time, DatePrecision: media.Timestamp,
			Completion: "unknown", ContentType: "content", ProfileType: "unknown", MatchStatus: "not_enriched",
			TitleIdentity: hex.EncodeToString(titleDigest[:]),
			Source: media.Source{
				File: row.File, Row: row.Row, GenerationID: revision,
				Collection: row.Channel, Format: string(row.Kind), URL: row.URL,
			},
		}
		if row.Kind == media.Search {
			value.ContentType = "unknown"
		}
		record, err := media.NewRecord(value)
		if err != nil {
			return Archive{}, fmt.Errorf("construct YouTube entry %d: %w", row.Row, err)
		}
		records = append(records, record)
		date := row.Time[:10]
		if date < generation.StartDate {
			generation.StartDate = date
		}
		if date > generation.EndDate {
			generation.EndDate = date
		}
	}
	return Archive{rows: rows, records: records, snapshot: Snapshot{Revision: revision, ActiveGeneration: &generation}}, nil
}
