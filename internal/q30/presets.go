package q30

// Preset es un perfil de ecualizador predefinido de Soundcore.
type Preset struct {
	ID    int        `json:"id"`
	Name  string     `json:"name"`
	Bands [Bands]int `json:"bands"` // décimas de dB
}

// Presets son los perfiles integrados en el firmware del Q30.
var Presets = []Preset{
	{0x00, "Soundcore Signature", [Bands]int{0, 0, 0, 0, 0, 0, 0, 0}},
	{0x01, "Acústico", [Bands]int{40, 10, 20, 20, 40, 40, 40, 20}},
	{0x02, "Potenciar graves", [Bands]int{40, 30, 10, 0, 0, 0, 0, 0}},
	{0x03, "Reducir graves", [Bands]int{-40, -30, -10, 0, 0, 0, 0, 0}},
	{0x04, "Clásica", [Bands]int{30, 30, -20, -20, 0, 20, 30, 40}},
	{0x05, "Podcast", [Bands]int{-30, 20, 40, 40, 30, 20, 0, -20}},
	{0x06, "Dance", [Bands]int{20, -30, -10, 10, 20, 20, 10, -30}},
	{0x07, "Profundo", [Bands]int{20, 10, 30, 30, 20, -20, -40, -50}},
	{0x08, "Electrónica", [Bands]int{30, 20, -20, 20, 10, 20, 30, 30}},
	{0x09, "Plano", [Bands]int{-20, -20, -10, 0, 0, 0, -20, -20}},
	{0x0a, "Hip-hop", [Bands]int{20, 30, -10, -10, 20, -10, 20, 30}},
	{0x0b, "Jazz", [Bands]int{20, 20, -20, -20, 0, 20, 30, 40}},
	{0x0c, "Latina", [Bands]int{0, 0, -20, -20, -20, 0, 30, 50}},
	{0x0d, "Lounge", [Bands]int{-10, 20, 40, 30, 0, -20, 20, 10}},
	{0x0e, "Piano", [Bands]int{0, 30, 30, 20, 40, 50, 30, 40}},
	{0x0f, "Pop", [Bands]int{-10, 10, 30, 30, 10, -10, -20, -30}},
	{0x10, "R&B", [Bands]int{60, 20, -20, -20, 20, 30, 30, 40}},
	{0x11, "Rock", [Bands]int{30, 20, -10, -10, 10, 30, 30, 30}},
	{0x12, "Parlantes pequeños", [Bands]int{40, 30, 10, 0, -20, -30, -40, -40}},
	{0x13, "Voz hablada", [Bands]int{-30, -20, 10, 20, 20, 10, 0, -30}},
	{0x14, "Potenciar agudos", [Bands]int{-20, -20, -20, -10, 10, 20, 20, 40}},
	{0x15, "Reducir agudos", [Bands]int{0, 0, 0, -20, -30, -40, -40, -60}},
}

// PresetByID busca un preset por id.
func PresetByID(id int) (Preset, bool) {
	for _, p := range Presets {
		if p.ID == id {
			return p, true
		}
	}
	return Preset{}, false
}
