package store

import (
	"regexp"
	"strings"
)

// RPIStage constants
const (
	RPIStageResearch  = "research"
	RPIStagePlan      = "plan"
	RPIStageImplement = "implement"
	RPIStageReview    = "review"
	RPIStageComplete  = "complete"
)

type rpiPattern struct {
	regex  *regexp.Regexp
	weight int // Higher weight = stronger signal
}

var rpiPatterns = map[string][]rpiPattern{
	RPIStageResearch: {
		{regexp.MustCompile(`\b(what is|how does|explain|document|investigate)\b`), 1},
		{regexp.MustCompile(`\bread\s+(file|code|documentation|the)\b`), 1},
		{regexp.MustCompile(`\b(analyze|examine|understand|explore)\b`), 1},
		{regexp.MustCompile(`\b(show me|tell me about|describe)\b`), 1},
	},
	RPIStagePlan: {
		{regexp.MustCompile(`\b(should we|could we|options|approach)\b`), 1},
		{regexp.MustCompile(`\b(design|architecture|phase|task)\b`), 1},
		{regexp.MustCompile(`(PLAN\.md|TODO|implementation plan|ROADMAP)`), 2},
		{regexp.MustCompile(`\bplan\b`), 1},
		{regexp.MustCompile(`\bstep\s+\d`), 2},
	},
	RPIStageImplement: {
		{regexp.MustCompile(`\b(create|build|implement|write)\s+(file|function|component|class|module|endpoint)`), 2},
		{regexp.MustCompile(`\b(git\s+commit|git\s+push|deploy)\b`), 2},
		{regexp.MustCompile(`\b(completed|finished)\s+(task|phase|step)\b`), 2},
		{regexp.MustCompile(`\b(modify|update|fix|refactor)\s+`), 1},
	},
	RPIStageReview: {
		{regexp.MustCompile(`\b(verify|validate|review changes|confirm)\b`), 1},
		{regexp.MustCompile(`\b(does it work|is it correct|run\s+test)\b`), 2},
		{regexp.MustCompile(`\b(check|ensure|test)\b`), 1},
	},
	RPIStageComplete: {
		{regexp.MustCompile(`\b(all tasks|all done|everything.*(complete|done|finished))\b`), 2},
		{regexp.MustCompile(`\b(shipped|delivered|merged)\b`), 2},
		{regexp.MustCompile(`\bsuccessfully\s+(complete|finish|deliver)\b`), 2},
	},
}

// stageOrder defines the natural progression for forward/backward transition logic
var stageOrder = map[string]int{
	RPIStageResearch:  0,
	RPIStagePlan:      1,
	RPIStageImplement: 2,
	RPIStageReview:    3,
	RPIStageComplete:  4,
}

// DetectRPIStage analyzes conversation events and returns the most likely RPI stage.
// Returns "research" as default for sessions with fewer than 5 events.
func DetectRPIStage(events []*ConversationEvent, currentStage string) string {
	// Require minimum conversation length to avoid noise
	if len(events) < 5 {
		return RPIStageResearch
	}

	// Analyze last 10 events for recency
	recentEvents := events
	if len(events) > 10 {
		recentEvents = events[len(events)-10:]
	}

	// Score stages based on pattern matches
	scores := make(map[string]int)
	for _, event := range recentEvents {
		content := strings.ToLower(event.Content)
		if content == "" {
			continue
		}

		for stage, patterns := range rpiPatterns {
			for _, p := range patterns {
				if p.regex.MatchString(content) {
					scores[stage] += p.weight
				}
			}
		}
	}

	// Find highest scoring stage
	maxStage := RPIStageResearch
	maxScore := 0
	for stage, score := range scores {
		if score > maxScore {
			maxStage = stage
			maxScore = score
		}
	}

	// Apply transition threshold: require 1.5x score to change stages
	// This prevents flip-flopping between stages
	if currentStage != "" && currentStage != maxStage {
		currentScore := scores[currentStage]
		threshold := float64(currentScore) * 1.5

		// Backward transitions need even higher threshold (2x)
		if stageOrder[maxStage] < stageOrder[currentStage] {
			threshold = float64(currentScore) * 2.0
		}

		if float64(maxScore) < threshold {
			return currentStage // Stay on current stage
		}
	}

	return maxStage
}
