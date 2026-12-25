package apitest

// Rows of the seed, by the names the tests use. Every expected value in the tests comes
// from database/migrations/seed/2026_09_29_baseline_seed.sql and the documented rules.
const (
	Kelly   = "11111111-1111-1111-1111-111111111111" // owner of GWC, member of Cooking
	Kyle    = "22222222-2222-2222-2222-222222222222" // an admin, and on GWC's e-board
	Shohruz = "33333333-3333-3333-3333-333333333333" // owner of Hunter CS, with David
	Anthony = "44444444-4444-4444-4444-444444444444" // on GWC's e-board, member of Cooking
	Maria   = "55555555-5555-5555-5555-555555555555" // owner of Cooking
	James   = "66666666-6666-6666-6666-666666666666" // on Cooking's e-board
	Li      = "88888888-8888-8888-8888-888888888888" // member of GWC and Hunter CS
	David   = "99999999-9999-9999-9999-999999999999" // owner of Hunter CS, with Shohruz
	Fatima  = "aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa" // an admin, owner of Hiking, member of Math
	Aaron   = "bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb" // owner of Math
	Ryan    = "ffffffff-ffff-ffff-ffff-ffffffffffff" // owner of Music
	Olivia  = "eeeeeeee-eeee-eeee-eeee-eeeeeeeeeeee" // owner of Art

	Newcomer = "00000000-0000-0000-0000-000000000000" // not in the seed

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
