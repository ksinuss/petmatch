package model

// Допустимые значения полей питомца.
const (
	AdoptionOpen   = "open"   // мэтч сразу после лайка пользователя
	AdoptionStrict = "strict" // мэтч только если владелец тоже лайкнул пользователя
)

type Pet struct {
	ID           int        `json:"id"`
	OwnerID      int        `json:"owner_id"`
	OwnerName    string     `json:"owner_name"`
	OwnerAvatar  string     `json:"owner_avatar"`
	Name         string     `json:"name"`
	Type         string     `json:"type"`
	Breed        string     `json:"breed"`
	Age          int        `json:"age"`
	Description  string     `json:"description"`
	AdoptionMode string     `json:"adoption_mode"`
	Status       string     `json:"status"`
	Photos       []string   `json:"photos"`
	Details      PetDetails `json:"details"`
}

// Preferences — предпочтения пользователя для ранжирования ленты.
type Preferences struct {
	PreferredType     string `json:"preferred_type"`
	MinAge            int    `json:"min_age"`
	MaxAge            int    `json:"max_age"`
	PreferredBreed    string `json:"preferred_breed"`
	PreferredLocation string `json:"preferred_location"`
}

// PetDetails separates known facts from unspecified attributes. Empty means unknown.
type PetDetails struct {
	Sex               string `json:"sex"`
	AgeMonths         int    `json:"age_months"`
	Size              string `json:"size"`
	Weight            string `json:"weight"`
	Color             string `json:"color"`
	Activity          string `json:"activity"`
	Temperament       string `json:"temperament"`
	Vaccinated        string `json:"vaccinated"`
	Sterilized        string `json:"sterilized"`
	Chipped           string `json:"chipped"`
	Health            string `json:"health"`
	Children          string `json:"children"`
	Cats              string `json:"cats"`
	Dogs              string `json:"dogs"`
	Training          string `json:"training"`
	Housing           string `json:"housing"`
	Diet              string `json:"diet"`
	History           string `json:"history"`
	Location          string `json:"location"`
	Requirements      string `json:"requirements"`
	NeuteringDate     string `json:"neutering_date"`
	Coat              string `json:"coat"`
	Origin            string `json:"origin"`
	Toilet            string `json:"toilet"`
	Leash             string `json:"leash"`
	Alone             string `json:"alone"`
	Strangers         string `json:"strangers"`
	Noise             string `json:"noise"`
	Grooming          string `json:"grooming"`
	Walks             string `json:"walks"`
	Play              string `json:"play"`
	Medication        string `json:"medication"`
	VetPassport       string `json:"vet_passport"`
	ParasiteTreatment string `json:"parasite_treatment"`
	SpecialCare       string `json:"special_care"`
	Transport         string `json:"transport"`
	AdoptionFee       string `json:"adoption_fee"`
	TrialPeriod       string `json:"trial_period"`
	IdealFamily       string `json:"ideal_family"`
	Species           string `json:"species"`
	Habitat           string `json:"habitat"`
	Environment       string `json:"environment"`
	SocialNeed        string `json:"social_need"`
}
