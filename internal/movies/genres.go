package movies

// Icon ids for the scratch layer. The client has a matching SVG for each.
const (
	IconSciFi     = "scifi"
	IconHorror    = "horror"
	IconComedy    = "comedy"
	IconDrama     = "drama"
	IconThriller  = "thriller"
	IconCrime     = "crime"
	IconAction    = "action"
	IconFantasy   = "fantasy"
	IconAnimation = "animation"
	IconRomance   = "romance"
	IconWar       = "war"
	IconWestern   = "western"
	IconMystery   = "mystery"
	IconGeneric   = "film"
)

// TMDB movie genre ids -> icon.
var genreIcon = map[int]string{
	878:   IconSciFi,
	27:    IconHorror,
	35:    IconComedy,
	18:    IconDrama,
	53:    IconThriller,
	80:    IconCrime,
	28:    IconAction,
	12:    IconAction, // Adventure
	14:    IconFantasy,
	16:    IconAnimation,
	10751: IconAnimation, // Family
	10749: IconRomance,
	10752: IconWar,
	36:    IconWar, // History
	37:    IconWestern,
	9648:  IconMystery,
}

// IconFor returns the icon for a film's primary (first) genre that has one.
func IconFor(genreIDs []int) string {
	for _, g := range genreIDs {
		if ic, ok := genreIcon[g]; ok {
			return ic
		}
	}
	return IconGeneric
}

// Genre is a TMDB movie genre with its Swedish name.
type Genre struct {
	ID   int
	Name string
}

// Genres lists TMDB's movie genres in Swedish, alphabetically.
var Genres = []Genre{
	{28, "Action"}, {16, "Animerat"}, {99, "Dokumentär"}, {18, "Drama"}, {10751, "Familj"},
	{14, "Fantasy"}, {36, "Historia"}, {35, "Komedi"}, {80, "Kriminal"}, {10752, "Krig"},
	{10402, "Musik"}, {9648, "Mysterium"}, {10749, "Romantik"}, {878, "Science fiction"},
	{27, "Skräck"}, {53, "Thriller"}, {10770, "TV-film"}, {37, "Western"}, {12, "Äventyr"},
}

// GenreName returns the Swedish name of a TMDB genre id, or "" if unknown.
func GenreName(id int) string {
	for _, g := range Genres {
		if g.ID == id {
			return g.Name
		}
	}
	return ""
}
