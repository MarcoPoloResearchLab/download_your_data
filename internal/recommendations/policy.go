package recommendations

// Keep weight and label changes together with the policy version.
type policy struct {
	version string
	signals map[string]float64
	weights map[string]float64
}

var explicitRatings = policy{
	version: "production-credits-v1",
	signals: map[string]float64{"loved": 1, "liked": 0.5, "mixed": 0, "disliked": -1, "watched": 0, "dismissed": 0, "skip": 0},
	weights: map[string]float64{"author": 7, "writer": 7, "director": 6, "producer": 5, "editor": 3, "sound": 1},
}

var roles = map[string]string{
	"Original Story": "author", "Novel": "author", "Comic Book": "author", "Original Concept": "author", "Original Series Creator": "author",
	"Screenplay": "writer", "Writer": "writer", "Series Composition": "writer", "Teleplay": "writer",
	"Director": "director", "Series Director": "director", "Chief Director": "director",
	"Producer": "producer", "Animation Producer": "producer", "Editor": "editor", "Sound Director": "sound",
}
