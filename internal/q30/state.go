package q30

import (
	"encoding/binary"
	"fmt"
	"strings"
)

// Modos de sonido ambiente.
const (
	AmbientNoiseCanceling = 0
	AmbientTransparency   = 1
	AmbientNormal         = 2
)

// Submodos de cancelación de ruido soportados por el Q30.
const (
	NCTransport = 0
	NCOutdoor   = 1
	NCIndoor    = 2
)

// CustomEqualizerID es el id de perfil que usa el ecualizador personalizado.
const CustomEqualizerID = 0xfefe

// Bands es la cantidad de bandas del ecualizador del Q30.
const Bands = 8

// BandHz son las frecuencias centrales de cada banda.
var BandHz = [Bands]int{100, 200, 400, 800, 1600, 3200, 6400, 12800}

// AutoPowerOffMinutes mapea el índice que guarda el dispositivo a minutos.
var AutoPowerOffMinutes = []int{30, 60, 90, 120}

// Rango de ajuste de cada banda, en décimas de dB (byte = valor + 120).
const (
	MinBand = -120
	MaxBand = 134
)

// SoundModes agrupa los modos de sonido. TransparencyMode y CustomNC no se
// exponen en la interfaz del Q30, pero hay que devolverlos tal cual.
type SoundModes struct {
	Ambient          int `json:"ambient"`
	NoiseCanceling   int `json:"noiseCanceling"`
	TransparencyMode int `json:"transparencyMode"`
	CustomNC         int `json:"customNC"`
}

func (s SoundModes) bytes() []byte {
	return []byte{byte(s.Ambient), byte(s.NoiseCanceling), byte(s.TransparencyMode), byte(s.CustomNC)}
}

func parseSoundModes(b []byte) SoundModes {
	s := SoundModes{
		Ambient:          int(b[0]),
		NoiseCanceling:   int(b[1]),
		TransparencyMode: int(b[2]),
		CustomNC:         int(b[3]),
	}
	// Valores fuera de rango: usar los valores por defecto del dispositivo.
	if s.Ambient > AmbientNormal {
		s.Ambient = AmbientNoiseCanceling
	}
	if s.NoiseCanceling > 3 {
		s.NoiseCanceling = NCTransport
	}
	return s
}

// Equalizer es la configuración del ecualizador. Bands está en décimas de dB.
type Equalizer struct {
	PresetID int        `json:"presetId"`
	Bands    [Bands]int `json:"bands"`
}

func (e Equalizer) bytes() []byte {
	out := binary.LittleEndian.AppendUint16(nil, uint16(e.PresetID))
	for _, v := range e.Bands {
		v = max(MinBand, min(MaxBand, v))
		out = append(out, byte(v-MinBand))
	}
	return out
}

// AutoPowerOff es la configuración de apagado automático.
type AutoPowerOff struct {
	Enabled bool `json:"enabled"`
	Index   int  `json:"index"`
}

// State es el estado completo reportado por los audífonos.
type State struct {
	BatteryLevel    int           `json:"batteryLevel"` // 0–5
	Charging        bool          `json:"charging"`
	Equalizer       Equalizer     `json:"equalizer"`
	SoundModes      SoundModes    `json:"soundModes"`
	Firmware        string        `json:"firmware"`
	Serial          string        `json:"serial"`
	AutoPowerOff    *AutoPowerOff `json:"autoPowerOff"` // nil si el firmware no lo informa
	TouchControl    *bool         `json:"touchControl"`
	DualConnections *bool         `json:"dualConnections"`
}

// Desplazamientos dentro del cuerpo del paquete de estado (comando 01 01).
const (
	offBattery    = 0  // nivel (u8) + cargando (u8)
	offEqualizer  = 2  // id (u16 LE) + 8 bandas
	offGender     = 12 // u8
	offAgeRange   = 13 // u8
	offHearID     = 14 // habilitado (1) + izq (8) + der (8) + tiempo (4)
	offSoundModes = 35 // 4 bytes
	offFirmware   = 39 // 5 bytes ASCII, p. ej. "02.30"
	offSerial     = 44 // 16 bytes ASCII
	offExtra      = 60 // opcional, 7 bytes
	minStateLen   = offExtra
)

// ParseState decodifica el cuerpo de un paquete de estado.
func ParseState(body []byte) (State, error) {
	if len(body) < minStateLen {
		return State{}, fmt.Errorf("paquete de estado demasiado corto: %d bytes", len(body))
	}
	s := State{
		BatteryLevel: int(body[offBattery]),
		Charging:     body[offBattery+1] != 0,
		SoundModes:   parseSoundModes(body[offSoundModes : offSoundModes+4]),
		Firmware:     cleanASCII(body[offFirmware : offFirmware+5]),
		Serial:       cleanASCII(body[offSerial : offSerial+16]),
	}
	s.Equalizer.PresetID = int(binary.LittleEndian.Uint16(body[offEqualizer:]))
	for i := range Bands {
		s.Equalizer.Bands[i] = int(body[offEqualizer+2+i]) + MinBand
	}
	if extra := body[offExtra:]; len(extra) >= 7 {
		touch, dual := extra[1] != 0, extra[2] != 0
		s.TouchControl, s.DualConnections = &touch, &dual
		s.AutoPowerOff = &AutoPowerOff{Enabled: extra[3] != 0, Index: int(extra[4])}
	}
	return s, nil
}

func cleanASCII(b []byte) string {
	return strings.TrimRight(strings.Map(func(r rune) rune {
		if r < 0x20 || r > 0x7e {
			return -1
		}
		return r
	}, string(b)), " ")
}

// Constructores de paquetes salientes.

func RequestStatePacket() []byte { return Encode(CmdState, nil) }

func SetSoundModesPacket(s SoundModes) []byte { return Encode(CmdSetSoundModes, s.bytes()) }

func SetEqualizerPacket(e Equalizer) []byte { return Encode(CmdSetEqualizer, e.bytes()) }

func SetAutoPowerOffPacket(a AutoPowerOff) []byte {
	var en byte
	if a.Enabled {
		en = 1
	}
	return Encode(CmdSetAutoPowerOff, []byte{en, byte(a.Index)})
}
