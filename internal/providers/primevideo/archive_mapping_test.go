package primevideo

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"
	"testing"

	"github.com/MarcoPoloResearchLab/download_your_data/internal/columnmapping"
	"github.com/MarcoPoloResearchLab/download_your_data/internal/providers/media"
)

func mappingArchive(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buffer bytes.Buffer
	writer := zip.NewWriter(&buffer)
	for name, contents := range files {
		entry, err := writer.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := entry.Write([]byte(contents)); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	return buffer.Bytes()
}

func TestPrimeNamedFieldsAcceptReorderedAndExtraColumns(t *testing.T) {
	encoded := mappingArchive(t, map[string]string{viewingFile: "Device Model,Title,Playback Start Datetime (UTC),Material Type Description,Seconds Viewed,Is Deleted,Extra\nSynthetic device,Synthetic Film,2026-11-20T10:30:00Z,Full,60,,Unused\n"})
	bundle, err := ParseArchive(context.Background(), encoded)
	if err != nil {
		t.Fatal(err)
	}
	record := bundle.Records()[0].Snapshot()
	if record.Title != "Synthetic Film" || record.Device != "Synthetic device" || record.RecordedSeconds == nil || *record.RecordedSeconds != 60 || record.ContentType != "content" || record.Source.Row != 2 {
		t.Fatalf("named columns changed source evidence: %+v", record)
	}
	if len(bundle.Preview().Datasets) != 2 {
		t.Fatal("playback details lost its shared viewing mapping")
	}
}

func TestPrimeRenamedPlaybackEvidenceRequiresMapping(t *testing.T) {
	const canonical = "Title,Playback Start Datetime (UTC),Material Type Description,Seconds Viewed,Is Deleted"
	for name, replacement := range map[string]string{"Material Type Description": "Playback type", "Seconds Viewed": "Playback seconds", "Is Deleted": "Removed"} {
		t.Run(name, func(t *testing.T) {
			header := strings.Replace(canonical, name, replacement, 1)
			encoded := mappingArchive(t, map[string]string{viewingFile: header + "\nSynthetic Film,2026-11-20T10:30:00Z,Full,60,Yes\n"})
			_, err := ParseArchive(t.Context(), encoded)
			var required *columnmapping.Required
			if !errors.As(err, &required) || len(required.Datasets) != 1 || required.Datasets[0].ID != ViewingDataset {
				t.Fatalf("renamed playback evidence did not enter review: %v", err)
			}
			dataset := required.Datasets[0]
			selection, recognized := archiveSchema(viewingFile).Match(strings.Split(canonical, ","))
			if !recognized {
				t.Fatal("canonical evidence did not match")
			}
			bound, err := dataset.Confirm(selection)
			if err != nil {
				t.Fatal(err)
			}
			bundle, err := ParseMappedArchive(t.Context(), encoded, columnmapping.Confirmations{dataset.ID: bound})
			if err != nil {
				t.Fatal(err)
			}
			record := bundle.Records()[0]
			activity := record.Snapshot()
			if activity.ContentType != "content" || activity.RecordedSeconds == nil || *activity.RecordedSeconds != 60 || !record.IsDeleted() || record.IsConsumption() {
				t.Fatalf("confirmed fields lost playback evidence: %+v", activity)
			}
		})
	}
}

func TestPrimeMappedArchiveBindsEachUnknownDataset(t *testing.T) {
	encoded := mappingArchive(t, map[string]string{
		viewingFile: "Program,Watched on,Device Model,Seconds Viewed,Material Type Description\nSynthetic Film,2026-11-20T10:30:00Z,Synthetic device,60,Full\n",
		searchFile:  "Query,Requested at\nSynthetic query,2026-11-20T10:31:00Z\n",
	})
	_, err := ParseMappedArchive(context.Background(), encoded, nil)
	var required *columnmapping.Required
	if !errors.As(err, &required) || len(required.Datasets) != 2 {
		t.Fatalf("unknown datasets must be reviewed together: %v", err)
	}
	confirmations := columnmapping.Confirmations{}
	for _, dataset := range required.Datasets {
		if err := dataset.Validate(); err != nil {
			t.Fatal(err)
		}
		selection := dataset.Defaults
		for _, column := range dataset.Profile.Columns {
			id := column.ID
			switch column.Name {
			case "Program", "Query":
				selection["title"] = &id
			case "Watched on", "Requested at":
				selection["date"] = &id
			}
		}
		confirmed, err := dataset.Confirm(selection)
		if err != nil {
			t.Fatal(err)
		}
		confirmations[dataset.ID] = confirmed
	}
	bundle, err := ParseMappedArchive(context.Background(), encoded, confirmations)
	if err != nil {
		t.Fatal(err)
	}
	source := sha256.Sum256(encoded)
	if bundle.Preview().SourceHash != hex.EncodeToString(source[:]) || len(bundle.Preview().MappingHash) != 64 || len(bundle.Records()) != 2 {
		t.Fatalf("source or mapping identity lost: %+v", bundle.Preview())
	}
	for _, record := range bundle.Records() {
		value := record.Snapshot()
		if value.Kind == media.Playback && (value.Title != "Synthetic Film" || value.Device != "Synthetic device") {
			t.Fatalf("viewing mapping: %+v", value)
		}
		if value.Kind == media.Search && value.Title != "Synthetic query" {
			t.Fatalf("search mapping: %+v", value)
		}
	}
	repeated, err := ParseMappedArchive(context.Background(), encoded, confirmations)
	if err != nil || repeated.Preview().MappingHash != bundle.Preview().MappingHash {
		t.Fatal("mapping hash is not deterministic")
	}
}

func TestPrimeMappingHashNormalizesAbsentOptionalFields(t *testing.T) {
	encoded := mappingArchive(t, map[string]string{viewingFile: "Program,Alternate,Watched on,Material Type Description\nFirst title,Other title,2026-11-20T10:30:00Z,Full\n"})
	_, err := ParseArchive(context.Background(), encoded)
	var required *columnmapping.Required
	if !errors.As(err, &required) {
		t.Fatal(err)
	}
	dataset := required.Datasets[0]
	title, date := 0, 2
	sparse := columnmapping.Confirmed{HeaderSHA256: dataset.Profile.HeaderSHA256, Selection: columnmapping.Selection{"title": &title, "date": &date}}
	first, err := ParseMappedArchive(context.Background(), encoded, columnmapping.Confirmations{ViewingDataset: sparse})
	if err != nil {
		t.Fatal(err)
	}
	explicit := columnmapping.Confirmed{HeaderSHA256: sparse.HeaderSHA256, Selection: columnmapping.Selection{"title": &title, "date": &date, "device_model": nil}}
	same, err := ParseMappedArchive(context.Background(), encoded, columnmapping.Confirmations{ViewingDataset: explicit})
	if err != nil {
		t.Fatal(err)
	}
	if first.Preview().MappingHash != same.Preview().MappingHash {
		t.Fatal("omitted and nil optional roles produced different mapping identities")
	}
	alternate := 1
	explicit.Selection["title"] = &alternate
	changed, err := ParseMappedArchive(context.Background(), encoded, columnmapping.Confirmations{ViewingDataset: explicit})
	if err != nil {
		t.Fatal(err)
	}
	if changed.Preview().MappingHash == first.Preview().MappingHash || changed.Preview().SourceHash != first.Preview().SourceHash || changed.Records()[0].Snapshot().Title != "Other title" {
		t.Fatal("changed semantic mapping was not distinguished")
	}
}

func TestPrimeMappedFieldsKeepNumericAndPurchaseValidation(t *testing.T) {
	for name, files := range map[string]map[string]string{
		"counter":  {viewingFile: "Title,Playback Start Datetime (UTC),Pause Count\nSynthetic Film,2026-11-20T10:30:00Z,invalid\n"},
		"purchase": {viewingFile: "Title,Playback Start Datetime (UTC)\nSynthetic Film,2026-11-20T10:30:00Z\n", purchaseFile: "Title,Origin Time,Offer Type\nSynthetic Film,2026-11-20T10:31:00Z,unexpected\n"},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := ParseArchive(context.Background(), mappingArchive(t, files))
			var invalid *Error
			if !errors.As(err, &invalid) || invalid.Code != "invalid_row" {
				t.Fatalf("source domain validation was bypassed: %v", err)
			}
		})
	}
}

func TestPrimePurchasesRequireOfferClassificationMapping(t *testing.T) {
	encoded := mappingArchive(t, map[string]string{
		viewingFile:  "Title,Playback Start Datetime (UTC)\nSynthetic Film,2026-11-20T10:30:00Z\n",
		purchaseFile: "Program,Ordered at,Order kind\nSynthetic Film,2026-11-20T10:31:00Z,RENTAL\n",
	})
	_, err := ParseArchive(context.Background(), encoded)
	var required *columnmapping.Required
	if !errors.As(err, &required) || len(required.Datasets) != 1 || required.Datasets[0].ID != PurchaseDataset {
		t.Fatalf("missing purchase review: %v", err)
	}
	title, date := 0, 1
	if _, err := required.Datasets[0].Confirm(columnmapping.Selection{"title": &title, "date": &date}); err == nil {
		t.Fatal("purchase classification was optional")
	}
}

func TestEveryPrimeReviewDatasetValidates(t *testing.T) {
	encoded := mappingArchive(t, map[string]string{
		viewingFile:  "Program,Watched on\nSynthetic Film,2026-11-20T10:30:00Z\n",
		watchFile:    "Program,Last viewed\nSynthetic Film,2026-11-20T10:30:00Z\n",
		searchFile:   "Query,Requested at\nSynthetic query,2026-11-20T10:30:00Z\n",
		purchaseFile: "Program,Ordered at,Order kind\nSynthetic Film,2026-11-20T10:30:00Z,RENTAL\n",
		trailerFile:  "Program,Promoted at\nSynthetic Film,2026-11-20T10:30:00Z\n",
	})
	_, err := ParseArchive(context.Background(), encoded)
	var required *columnmapping.Required
	if !errors.As(err, &required) || len(required.Datasets) != 5 {
		t.Fatalf("every unknown source dataset must be reviewed: %v", err)
	}
	for _, dataset := range required.Datasets {
		if err := dataset.Validate(); err != nil {
			t.Fatalf("dataset %s cannot enter a valid review: %v", dataset.ID, err)
		}
	}
}
