package frontend

import (
	"bytes"
	"encoding/json"
	"os"
	"reflect"
	"sort"
	"strings"
	"testing"
)

type frontendDataContract struct {
	TitleLinks             frontendTitleLinksContract              `json:"title_links"`
	Credits                frontendCreditsContract                 `json:"credits"`
	ProviderRegistry       []frontendProviderDefinition            `json:"provider_registry"`
	Catalog                applicationCatalog                      `json:"catalog"`
	InstructionScreenshots map[string][]instructionScreenshotAsset `json:"instruction_screenshots"`
	Strings                map[string]frontendLocalizedContract    `json:"strings"`
}

type frontendTitleLinksContract struct {
	IMDb string `json:"imdb"`
}

type frontendCreditsContract struct {
	TMDB frontendTMDBCreditsContract `json:"tmdb"`
}

type frontendTMDBCreditsContract struct {
	Notice  string `json:"notice"`
	Website string `json:"website"`
}

type frontendProviderDefinition struct {
	ID          string `json:"id"`
	Surface     string `json:"surface"`
	CatalogPath string `json:"catalog_path"`
	IconSrc     string `json:"icon_src"`
}

type frontendLocalizedContract struct {
	SiteTitle string                      `json:"site_title"`
	UI        map[string]json.RawMessage  `json:"ui"`
	Catalog   applicationLocalizedCatalog `json:"catalog"`
	Platforms []frontendLocalizedProvider `json:"platforms"`
}

type frontendLocalizedProvider struct {
	ID    string              `json:"id"`
	Nav   string              `json:"nav"`
	Title string              `json:"title"`
	Intro string              `json:"intro"`
	Steps []frontendStep      `json:"steps"`
	Refs  []frontendReference `json:"refs"`
	Note  *string             `json:"note"`
}

type frontendStep struct {
	ID           string `json:"id"`
	Text         string `json:"text"`
	ScreenshotID string `json:"screenshot_id"`
	Alt          string `json:"alt"`
}

type frontendReference struct {
	Label string `json:"label"`
	Href  string `json:"href"`
}

func TestFrontendProviderWorkspaceContract(testContext *testing.T) {
	content, readError := os.ReadFile("content/application.json")
	if readError != nil {
		testContext.Fatalf("read content/application.json: %v", readError)
	}
	var data frontendDataContract
	decoder := json.NewDecoder(bytes.NewReader(content))
	decoder.DisallowUnknownFields()
	if decodeError := decoder.Decode(&data); decodeError != nil {
		testContext.Fatalf("decode frontend contract: %v", decodeError)
	}

	expectedRegistry := []frontendProviderDefinition{
		{ID: "netflix", Surface: "workspace", CatalogPath: "#guide/netflix", IconSrc: "images/providers/netflix.png"},
		{ID: "openai", Surface: "workspace", CatalogPath: "#guide/openai", IconSrc: "images/providers/openai.png"},
		{ID: "facebook", Surface: "guide", CatalogPath: "#guide/facebook", IconSrc: "images/providers/facebook.png"},
		{ID: "instagram", Surface: "guide", CatalogPath: "#guide/instagram", IconSrc: "images/providers/instagram.png"},
		{ID: "whatsapp", Surface: "guide", CatalogPath: "#guide/whatsapp", IconSrc: "images/providers/whatsapp.png"},
		{ID: "threads", Surface: "guide", CatalogPath: "#guide/threads", IconSrc: "images/providers/threads.png"},
		{ID: "linkedin", Surface: "guide", CatalogPath: "#guide/linkedin", IconSrc: "images/providers/linkedin.png"},
		{ID: "tiktok", Surface: "guide", CatalogPath: "#guide/tiktok", IconSrc: "images/providers/tiktok.png"},
		{ID: "x", Surface: "guide", CatalogPath: "#guide/x", IconSrc: "images/providers/x.png"},
		{ID: "youtube", Surface: "guide", CatalogPath: "#guide/youtube", IconSrc: "images/providers/youtube.png"},
		{ID: "google", Surface: "guide", CatalogPath: "#guide/google", IconSrc: "images/providers/google.png"},
		{ID: "google-authenticator", Surface: "tool", CatalogPath: "/tools/google-authenticator/", IconSrc: "images/providers/google-authenticator.png"},
		{ID: "amazon", Surface: "guide", CatalogPath: "#guide/amazon", IconSrc: "images/providers/amazon.png"},
		{ID: "apple-passwords", Surface: "guide", CatalogPath: "/tools/password-merger/", IconSrc: "images/providers/apple-passwords.png"},
		{ID: "crunchyroll", Surface: "format", CatalogPath: "#guide/crunchyroll", IconSrc: "images/providers/crunchyroll.png"},
	}
	if !reflect.DeepEqual(data.ProviderRegistry, expectedRegistry) {
		testContext.Fatalf("provider registry = %#v; want %#v", data.ProviderRegistry, expectedRegistry)
	}
	if data.TitleLinks.IMDb != "https://www.imdb.com/title/" {
		testContext.Fatal("IMDb links must use the canonical public title URL")
	}
	if data.Credits.TMDB.Notice !=
		"This product uses the TMDB API but is not endorsed or certified by TMDB." ||
		data.Credits.TMDB.Website != "https://www.themoviedb.org" {
		testContext.Fatalf("TMDB credits = %+v; want canonical public attribution", data.Credits.TMDB)
	}

	expectedLocales := []string{"en", "es", "fr", "ru"}
	validateFrontendCatalog(testContext, data, expectedLocales)
	if len(data.Strings) != len(expectedLocales) {
		testContext.Fatalf("locale count = %d; want %d", len(data.Strings), len(expectedLocales))
	}
	var canonicalUIKeys []string
	for _, localeID := range expectedLocales {
		locale, exists := data.Strings[localeID]
		if !exists {
			testContext.Fatalf("localized frontend is missing %q", localeID)
		}
		if strings.TrimSpace(locale.SiteTitle) == "" {
			testContext.Fatalf("locale %q has an empty site title", localeID)
		}
		uiKeys := make([]string, 0, len(locale.UI))
		for key, encoded := range locale.UI {
			uiKeys = append(uiKeys, key)
			if key == "weekdays" {
				var weekdays []string
				if decodeError := json.Unmarshal(encoded, &weekdays); decodeError != nil ||
					len(weekdays) != 7 {
					testContext.Fatalf("locale %q weekdays are invalid: %v", localeID, decodeError)
				}
				continue
			}
			var value string
			if decodeError := json.Unmarshal(encoded, &value); decodeError != nil ||
				strings.TrimSpace(value) == "" {
				testContext.Fatalf("locale %q UI string %q is invalid", localeID, key)
			}
		}
		sort.Strings(uiKeys)
		if canonicalUIKeys == nil {
			canonicalUIKeys = uiKeys
		} else if !reflect.DeepEqual(uiKeys, canonicalUIKeys) {
			testContext.Fatalf("locale %q UI keys differ from English", localeID)
		}
		if len(locale.Platforms) != len(expectedRegistry) {
			testContext.Fatalf(
				"locale %q provider count = %d; want %d",
				localeID,
				len(locale.Platforms),
				len(expectedRegistry),
			)
		}
		for providerIndex, provider := range locale.Platforms {
			if provider.ID != expectedRegistry[providerIndex].ID {
				testContext.Fatalf(
					"locale %q provider %d = %q; want %q",
					localeID,
					providerIndex,
					provider.ID,
					expectedRegistry[providerIndex].ID,
				)
			}
			surface := expectedRegistry[providerIndex].Surface
			if surface == "tool" || surface == "format" {
				if len(provider.Steps) != 0 || len(provider.Refs) != 0 {
					testContext.Fatalf("locale %q provider %q must not contain export instructions", localeID, provider.ID)
				}
				continue
			}
			assets := data.InstructionScreenshots[provider.ID]
			if len(assets) == 0 {
				testContext.Fatalf("locale %q provider %q has no screenshots", localeID, provider.ID)
			}
			assetIDs := make(map[string]struct{}, len(assets))
			for _, asset := range assets {
				if strings.TrimSpace(asset.Href) == "" {
					testContext.Fatalf(
						"locale %q provider %q screenshot %q has no action link",
						localeID,
						provider.ID,
						asset.ID,
					)
				}
				assetIDs[asset.ID] = struct{}{}
			}
			usedAssetIDs := make(map[string]struct{}, len(assets))
			for stepIndex, step := range provider.Steps {
				if strings.TrimSpace(step.Text) == "" ||
					strings.TrimSpace(step.Alt) == "" ||
					strings.TrimSpace(step.ScreenshotID) == "" {
					testContext.Fatalf(
						"locale %q provider %q step %d is incomplete: %+v",
						localeID,
						provider.ID,
						stepIndex,
						step,
					)
				}
				if _, exists := assetIDs[step.ScreenshotID]; !exists {
					testContext.Fatalf(
						"locale %q provider %q step %d references unknown screenshot %q",
						localeID,
						provider.ID,
						stepIndex,
						step.ScreenshotID,
					)
				}
				usedAssetIDs[step.ScreenshotID] = struct{}{}
			}
			if len(usedAssetIDs) != len(assetIDs) {
				testContext.Fatalf(
					"locale %q provider %q leaves screenshots unused",
					localeID,
					provider.ID,
				)
			}
		}
		netflix := locale.Platforms[0]
		if netflix.Title != "Netflix" ||
			strings.TrimSpace(netflix.Intro) == "" ||
			len(netflix.Steps) < 5 ||
			len(netflix.Refs) != 1 ||
			netflix.Refs[0].Href != "https://help.netflix.com/en/node/101917" {
			testContext.Fatalf("locale %q has an incomplete Netflix contract: %+v", localeID, netflix)
		}
		openAI := locale.Platforms[1]
		if openAI.Title != "OpenAI (ChatGPT)" ||
			strings.TrimSpace(openAI.Intro) == "" ||
			len(openAI.Steps) != 7 ||
			len(openAI.Refs) != 1 ||
			openAI.Refs[0].Href !=
				"https://help.openai.com/en/articles/7260999-how-do-i-export-my-chatgpt-history-and-data" ||
			openAI.Note == nil ||
			strings.TrimSpace(*openAI.Note) == "" {
			testContext.Fatalf("locale %q has an incomplete OpenAI guide contract: %+v", localeID, openAI)
		}
		whatsApp := locale.Platforms[4]
		if whatsApp.Title != "WhatsApp" ||
			strings.TrimSpace(whatsApp.Intro) == "" ||
			len(whatsApp.Steps) != 7 ||
			len(whatsApp.Refs) != 2 ||
			whatsApp.Refs[0].Href != "https://faq.whatsapp.com/526463418847093/" ||
			whatsApp.Refs[1].Href != "https://faq.whatsapp.com/1180414079177245/" ||
			whatsApp.Note == nil ||
			strings.TrimSpace(*whatsApp.Note) == "" {
			testContext.Fatalf("locale %q has an incomplete WhatsApp guide contract: %+v", localeID, whatsApp)
		}
		threads := locale.Platforms[5]
		if threads.Title != "Threads" ||
			strings.TrimSpace(threads.Intro) == "" ||
			len(threads.Steps) != 7 ||
			len(threads.Refs) != 1 ||
			threads.Refs[0].Href != "https://www.facebook.com/help/instagram/259803026523198" ||
			threads.Note == nil ||
			strings.TrimSpace(*threads.Note) == "" {
			testContext.Fatalf("locale %q has an incomplete Threads guide contract: %+v", localeID, threads)
		}
		tikTok := locale.Platforms[7]
		if tikTok.Title != "TikTok" ||
			strings.TrimSpace(tikTok.Intro) == "" ||
			len(tikTok.Steps) != 6 ||
			len(tikTok.Refs) != 1 ||
			tikTok.Refs[0].Href != "https://www.tiktok.com/setting/download-your-data" {
			testContext.Fatalf("locale %q has an incomplete TikTok web guide contract: %+v", localeID, tikTok)
		}
		applePasswords := locale.Platforms[13]
		if applePasswords.Title != "Apple Passwords" ||
			strings.TrimSpace(applePasswords.Intro) == "" ||
			len(applePasswords.Steps) != 9 ||
			len(applePasswords.Refs) != 2 ||
			applePasswords.Refs[0].Href !=
				"https://support.apple.com/en-ph/guide/passwords/mchl35b12625/2.0/mac/26" ||
			applePasswords.Refs[1].Href !=
				"https://support.apple.com/en-ph/guide/passwords/mchl2f1a184c/2.0/mac/26" ||
			applePasswords.Note == nil ||
			strings.TrimSpace(*applePasswords.Note) == "" {
			testContext.Fatalf("locale %q has an incomplete Apple Passwords guide contract: %+v", localeID, applePasswords)
		}
	}
	if len(canonicalUIKeys) < 120 {
		testContext.Fatalf("localized UI key count = %d; want at least 120", len(canonicalUIKeys))
	}
}

func validateFrontendCatalog(testContext *testing.T, data frontendDataContract, locales []string) {
	testContext.Helper()

	expectedSections := []string{"viewing-history", "social-activity", "orders-purchases", "conversations", "account-data-tools"}
	if !reflect.DeepEqual(data.Catalog.Sections, expectedSections) {
		testContext.Fatalf("catalog sections = %v; want %v", data.Catalog.Sections, expectedSections)
	}
	type catalogExpectation struct {
		provider string
		section  string
		action   string
		topic    *applicationGuideTopic
	}
	expectedTasks := map[string]catalogExpectation{
		"netflix-viewing":             {provider: "netflix", section: "viewing-history", action: "netflix-import"},
		"prime-video-viewing":         {provider: "amazon", section: "viewing-history", action: "prime-video-import", topic: &applicationGuideTopic{ID: "prime-video", StepID: "request-category"}},
		"youtube-history":             {provider: "youtube", section: "viewing-history", action: "youtube-import"},
		"crunchyroll-profile":         {provider: "crunchyroll", section: "viewing-history", action: "crunchyroll-import"},
		"facebook-posts":              {provider: "facebook", section: "social-activity", topic: &applicationGuideTopic{ID: "posts-photos", StepID: "select-information"}},
		"instagram-activity":          {provider: "instagram", section: "social-activity"},
		"threads-activity":            {provider: "threads", section: "social-activity"},
		"linkedin-activity":           {provider: "linkedin", section: "social-activity"},
		"tiktok-activity":             {provider: "tiktok", section: "social-activity"},
		"x-posts":                     {provider: "x", section: "social-activity"},
		"amazon-orders":               {provider: "amazon", section: "orders-purchases", topic: &applicationGuideTopic{ID: "your-orders", StepID: "request-category"}},
		"openai-conversations":        {provider: "openai", section: "conversations", action: "openai"},
		"whatsapp-chats":              {provider: "whatsapp", section: "conversations"},
		"facebook-messages":           {provider: "facebook", section: "conversations", topic: &applicationGuideTopic{ID: "messages", StepID: "select-information"}},
		"google-account":              {provider: "google", section: "account-data-tools"},
		"google-authenticator-export": {provider: "google-authenticator", section: "account-data-tools"},
		"password-merger":             {provider: "apple-passwords", section: "account-data-tools"},
		"whatsapp-account":            {provider: "whatsapp", section: "account-data-tools"},
	}
	if len(data.Catalog.Entries) != len(expectedTasks) {
		testContext.Fatalf("catalog entry count = %d; want %d", len(data.Catalog.Entries), len(expectedTasks))
	}
	taskIDs := make(map[string]bool, len(expectedTasks))
	for _, task := range data.Catalog.Entries {
		expected, exists := expectedTasks[task.ID]
		if !exists || taskIDs[task.ID] || task.Provider != expected.provider ||
			task.Section != expected.section || task.Action != expected.action ||
			!reflect.DeepEqual(task.Topic, expected.topic) {
			testContext.Fatalf("unexpected catalog entry %q: %+v", task.ID, task)
		}
		taskIDs[task.ID] = true
	}

	for _, localeID := range locales {
		locale := data.Strings[localeID]
		copy := locale.Catalog
		if len(copy.SectionNames) != len(expectedSections) || len(copy.Entries) != len(expectedTasks) {
			testContext.Fatalf("locale %q catalog copy does not cover every section and entry", localeID)
		}
		for _, value := range []string{copy.Heading, copy.SearchLabel, copy.CategoriesLabel,
			copy.NoResults, copy.FormatHelp, copy.CSVHeader, copy.CSVDetails} {
			if strings.TrimSpace(value) == "" {
				testContext.Fatalf("locale %q has incomplete catalog copy", localeID)
			}
		}
		for _, section := range expectedSections {
			if strings.TrimSpace(copy.SectionNames[section]) == "" {
				testContext.Fatalf("locale %q has no label for section %q", localeID, section)
			}
		}

		providers := make(map[string]frontendLocalizedProvider, len(locale.Platforms))
		for _, provider := range locale.Platforms {
			providers[provider.ID] = provider
		}
		for taskID, task := range expectedTasks {
			entry := copy.Entries[taskID]
			if strings.TrimSpace(entry.Label) == "" || len(entry.Keywords) == 0 {
				testContext.Fatalf("locale %q has incomplete task copy for %q", localeID, taskID)
			}
			for _, keyword := range entry.Keywords {
				if strings.TrimSpace(keyword) == "" {
					testContext.Fatalf("locale %q task %q has an empty search keyword", localeID, taskID)
				}
			}
			if task.topic != nil {
				matchingSteps := 0
				for _, step := range providers[task.provider].Steps {
					if step.ID == task.topic.StepID {
						matchingSteps++
					}
				}
				if matchingSteps != 1 || strings.TrimSpace(entry.TopicHint) == "" {
					testContext.Fatalf("locale %q task %q must highlight exactly one guide step", localeID, taskID)
				}
			}
		}
	}
}

func TestFrontendAssetsUseCurrentMPRShell(testContext *testing.T) {
	index := readFrontendAsset(testContext, "index.html")
	const sharedStylesheet = "https://cdn.jsdelivr.net/gh/MarcoPoloResearchLab/mpr-ui@latest/mpr-ui.css"
	const sharedConfigScript = "https://cdn.jsdelivr.net/gh/MarcoPoloResearchLab/mpr-ui@latest/mpr-ui-config.js"
	const sharedBundleScript = "https://cdn.jsdelivr.net/gh/MarcoPoloResearchLab/mpr-ui@latest/mpr-ui.js"
	if !strings.Contains(index, `<script type="module" src="application/app.js"></script>`) ||
		!strings.Contains(index, `<script src="application/auth-lifecycle.js"></script>`) ||
		!strings.Contains(index, `<link rel="stylesheet" href="styles/application.css">`) ||
		!strings.Contains(index, `href="`+sharedStylesheet+`"`) ||
		!strings.Contains(index, `src="https://accounts.google.com/gsi/client" async defer`) ||
		!strings.Contains(index, `src="https://cdn.jsdelivr.net/npm/js-yaml@4.1.0/dist/js-yaml.min.js"`) ||
		!strings.Contains(index, `src="`+sharedConfigScript+`"`) ||
		!strings.Contains(index, `data-mpr-ui-bundle-src="`+sharedBundleScript+`"`) ||
		!strings.Contains(index, `<mpr-header`) ||
		!strings.Contains(index, `data-config-url="/config-ui.yaml"`) ||
		!strings.Contains(index, `data-api-origin="`+APIOriginMarker+`"`) ||
		!strings.Contains(index, `content="`+ContentSecurityPolicyMarker+`"`) ||
		!strings.Contains(index, `completionEvent`) ||
		!strings.Contains(index, `<mpr-user`) ||
		!strings.Contains(index, `<mpr-footer`) ||
		!strings.Contains(index, `name="description"`) ||
		!strings.Contains(index, `<link rel="canonical" href="`+PublicOriginMarker+`/">`) ||
		!strings.Contains(index, `<meta property="og:url" content="`+PublicOriginMarker+`/">`) ||
		!strings.Contains(index, `href="/resources/"`) ||
		!strings.Contains(index, `slot="brand"`) ||
		!strings.Contains(index, `slot="nav-left"`) ||
		!strings.Contains(index, `slot="aux"`) ||
		!strings.Contains(index, `slot="legal"`) ||
		strings.Count(index, "mpr-ui@latest") != 3 ||
		strings.Count(index, PublicOriginMarker) != 2 ||
		strings.Contains(index, "mpr-ui@v") ||
		strings.Contains(index, "tauth.js") ||
		strings.Contains(index, "tauth-url=") ||
		strings.Contains(index, "tauth-login-path=") ||
		strings.Contains(index, "tauth-logout-path=") ||
		strings.Contains(index, "tauth-nonce-path=") ||
		strings.Contains(index, `<header class="app-bar"`) ||
		strings.Contains(index, `<footer class="app-footer"`) ||
		strings.Contains(index, "http://") ||
		strings.Contains(strings.ToLower(index), "bootstrap") {
		testContext.Fatalf("index.html is not the canonical authenticated mpr-ui integration")
	}
	if strings.Index(index, `<script type="module" src="application/app.js"></script>`) >
		strings.Index(index, `src="`+sharedConfigScript+`"`) {
		testContext.Fatalf("app lifecycle listeners are registered after mpr-ui startup")
	}
	if strings.Index(index, `<script src="application/auth-lifecycle.js"></script>`) >
		strings.Index(index, `src="`+sharedConfigScript+`"`) {
		testContext.Fatalf("auth lifecycle buffer is registered after mpr-ui startup")
	}
	authLifecycleScript := readFrontendAsset(testContext, "application/auth-lifecycle.js")
	appScript := readFrontendAsset(testContext, "application/app.js")
	apiScript := readFrontendAsset(testContext, "application/api.js")
	chartsScript := readFrontendAsset(testContext, "application/charts.js")
	domScript := readFrontendAsset(testContext, "application/dom.js")
	providerLinksScript := readFrontendAsset(testContext, "application/provider-links.js")
	routingScript := readFrontendAsset(testContext, "application/routing.js")
	styles := readFrontendAsset(testContext, "styles/application.css")
	for path, content := range map[string]string{
		"application/auth-lifecycle.js": authLifecycleScript,
		"application/app.js":            appScript,
		"application/api.js":            apiScript,
		"application/charts.js":         chartsScript,
		"application/dom.js":            domScript,
		"application/provider-links.js": providerLinksScript,
		"application/routing.js":        routingScript,
		"styles/application.css":        styles,
	} {
		if strings.Contains(content, "http://") ||
			strings.Contains(content, "https://") ||
			strings.Contains(content, "innerHTML") ||
			strings.Contains(content, "style=") {
			testContext.Fatalf("%s contains a forbidden external or unchecked application boundary", path)
		}
		if strings.HasSuffix(path, ".js") &&
			!strings.HasPrefix(content, "// @ts-check\n") {
			testContext.Fatalf("%s is missing the checked-JavaScript contract", path)
		}
	}
	if !strings.Contains(appScript, "from './api.js'") ||
		!strings.Contains(appScript, "from './media-workspace.js'") ||
		!strings.Contains(appScript, "from './dom.js'") ||
		!strings.Contains(appScript, "from './provider-links.js'") ||
		!strings.Contains(appScript, "from './routing.js'") ||
		!strings.Contains(authLifecycleScript, "mpr-ui:auth:authenticated") ||
		!strings.Contains(authLifecycleScript, "mpr-ui:auth:unauthenticated") ||
		strings.Contains(authLifecycleScript, "document.cookie") ||
		strings.Contains(authLifecycleScript, "localStorage") ||
		!strings.Contains(appScript, "mpr-ui:auth:authenticated") ||
		!strings.Contains(appScript, "mpr-ui:auth:unauthenticated") ||
		!strings.Contains(appScript, "whenAutoOrchestrationReady") ||
		!strings.Contains(appScript, "download-your-data:app-ready") ||
		strings.Contains(appScript, "resolveAuthProfileSnapshot") ||
		strings.Contains(appScript, "document.cookie") ||
		strings.Contains(appScript, "localStorage.getItem('token") ||
		!strings.Contains(apiScript, "credentials: 'include'") ||
		!strings.Contains(apiScript, "data-api-origin") ||
		strings.Contains(apiScript, "window.location.origin") ||
		strings.Contains(styles, "gradient(") ||
		strings.Contains(styles, "@import") {
		testContext.Fatalf("frontend module or MPR style contract is incomplete")
	}
}

func TestPublicPageSourcesUseCurrentLoopAwareSite(testContext *testing.T) {
	const siteID = "5a6e13d5-7584-451e-b058-36b9ecef8e8d"
	const pixelURL = "https://loopaware.mprlab.com/pixel.js?site_id=" + siteID
	const pixelTag = `<script defer src="` + pixelURL + `"></script>`

	sources := map[string]string{
		"index.html": readFrontendAsset(testContext, "index.html"),
	}
	for _, sourcePath := range []string{
		"templates/resource.html",
		"templates/resources-index.html",
	} {
		source, readError := os.ReadFile(sourcePath)
		if readError != nil {
			testContext.Fatalf("read %s: %v", sourcePath, readError)
		}
		sources[sourcePath] = string(source)
	}

	for sourcePath, source := range sources {
		if strings.Count(source, pixelTag) != 1 || strings.Count(source, "pixel.js?site_id=") != 1 {
			testContext.Fatalf("%s does not contain exactly one current LoopAware pixel", sourcePath)
		}
	}

	for policyName, policy := range map[string]string{
		"response header": ContentSecurityPolicy("https://api.example.com", "https://auth.example.com"),
		"Pages meta tag":  MetaContentSecurityPolicy("https://api.example.com", "https://auth.example.com"),
	} {
		if !strings.Contains(policy, "script-src 'self' https://cdn.jsdelivr.net https://accounts.google.com https://loopaware.mprlab.com") ||
			!strings.Contains(policy, "connect-src 'self' https://api.example.com https://auth.example.com https://accounts.google.com https://loopaware-api.mprlab.com") ||
			!strings.Contains(policy, "img-src 'self' data: https://lh3.googleusercontent.com https://loopaware-api.mprlab.com") {
			testContext.Fatalf("%s does not permit the current LoopAware pixel", policyName)
		}
	}
}

func readFrontendAsset(testContext *testing.T, path string) string {
	testContext.Helper()
	content, readError := os.ReadFile(path)
	if readError != nil {
		testContext.Fatalf("read %s: %v", path, readError)
	}
	return string(content)
}
