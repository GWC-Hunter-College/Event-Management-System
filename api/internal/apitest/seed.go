package apitest

// Rows of the seed, by the names the tests use. Every expected value in the tests comes
// from database/migrations/seed/2026_09_29_baseline_seed.sql and the documented rules.
const (
	Kelly = "11111111-1111-1111-1111-111111111111" // owner of GWC, member of Cooking

	Cooking, GWC, HunterCS, Math, Drama, Robotics, Art, Music, Hiking = 1, 2, 3, 4, 5, 6, 7, 8, 9

	Kickoff     = 1  // GWC, 20 days ago
	Resume      = 2  // GWC with Hunter CS, in 5 days
	Hackathon   = 3  // Hunter CS with Math and Robotics, in 12 days
	Festival    = 4  // Cooking (unverified) with Drama and Art, in 9 days, cancelled
	GameNight   = 5  // GWC draft with no location
	Speakers    = 6  // GWC draft
	Orientation = 7  // Math, 40 days ago
	Auditions   = 8  // Drama, deleted 45 days ago
	MusicNight  = 9  // Music, deleted 3 days ago
	DemoDay     = 10 // Robotics, 2 days ago
	OfficeHours = 11 // Hunter CS, going on now
)
