package q30

import (
	"bytes"
	"testing"
)

// Capturas reales de un Q30 (tomadas de la documentación pública del protocolo).
var statePacketCustomEQ = []byte{
	0x09, 0xff, 0x00, 0x00, 0x01, 0x01, 0x01, 0x46, 0x00, 0x05, 0x00, 0xfe, 0xfe, 0x3c,
	0xb4, 0x8f, 0xa0, 0x8e, 0xb4, 0x74, 0x88, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00,
	0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00,
	0x00, 0x00, 0x02, 0x00, 0x01, 0x00, 0x30, 0x32, 0x2e, 0x33, 0x30, 0x33, 0x30, 0x32,
	0x39, 0x30, 0x38, 0x36, 0x45, 0x43, 0x38, 0x32, 0x46, 0x31, 0x32, 0x41, 0x43, 0x30,
}

var statePacketWithExtras = []byte{
	9, 255, 0, 0, 1, 1, 1, 77, 0,
	5, 0,
	14, 0, 120, 150, 150, 140, 160, 170, 150, 160,
	0, 0,
	0,                      // hear id habilitado
	0, 0, 0, 0, 0, 0, 0, 0, // hear id izquierdo
	0, 0, 0, 0, 0, 0, 0, 0, // hear id derecho
	0, 0, 0, 0, // hear id tiempo
	0, 0, 0, 0,
	48, 52, 46, 51, 51,
	51, 48, 50, 56, 54, 68, 67, 56, 57, 51, 52, 52, 52, 55, 57, 56,
	0, 0, 1, 1, 1, 1, 1,
	138,
}

func TestDecodeAndParseState(t *testing.T) {
	var d Decoder
	pkts := d.Feed(statePacketCustomEQ)
	if len(pkts) != 1 || pkts[0].Command != CmdState {
		t.Fatalf("se esperaba 1 paquete de estado, llegó %+v", pkts)
	}
	s, err := ParseState(pkts[0].Body)
	if err != nil {
		t.Fatal(err)
	}
	if s.BatteryLevel != 5 || s.Charging {
		t.Errorf("batería: %d cargando=%v", s.BatteryLevel, s.Charging)
	}
	if s.Equalizer.PresetID != CustomEqualizerID {
		t.Errorf("preset id: %#x", s.Equalizer.PresetID)
	}
	if want := [Bands]int{-60, 60, 23, 40, 22, 60, -4, 16}; s.Equalizer.Bands != want {
		t.Errorf("bandas: %v, se esperaba %v", s.Equalizer.Bands, want)
	}
	if s.SoundModes.Ambient != AmbientNormal || s.SoundModes.NoiseCanceling != NCTransport {
		t.Errorf("modos: %+v", s.SoundModes)
	}
	if s.Firmware != "02.30" || s.Serial != "3029086EC82F12AC" {
		t.Errorf("firmware=%q serie=%q", s.Firmware, s.Serial)
	}
	if s.AutoPowerOff != nil {
		t.Errorf("no debería haber campos extra")
	}
}

func TestParseStateWithExtras(t *testing.T) {
	var d Decoder
	pkts := d.Feed(statePacketWithExtras)
	if len(pkts) != 1 {
		t.Fatalf("paquetes: %d", len(pkts))
	}
	s, err := ParseState(pkts[0].Body)
	if err != nil {
		t.Fatal(err)
	}
	if s.AutoPowerOff == nil || !s.AutoPowerOff.Enabled || s.AutoPowerOff.Index != 1 {
		t.Errorf("auto apagado: %+v", s.AutoPowerOff)
	}
	if s.Firmware != "04.33" {
		t.Errorf("firmware=%q", s.Firmware)
	}
}

func TestDecoderFragmentedAndJunk(t *testing.T) {
	var d Decoder
	stream := append([]byte{0xaa, 0x09, 0xff}, statePacketCustomEQ...)
	stream = append(stream, 0x09, 0xff, 0x00, 0x00, 0x01, 0x06, 0x01, 0x0e, 0x00, 0x00, 0x01, 0x01, 0x00, 0x20)
	var got []Packet
	for i := 0; i < len(stream); i += 7 {
		got = append(got, d.Feed(stream[i:min(i+7, len(stream))])...)
	}
	if len(got) != 2 || got[1].Command != CmdSoundModes {
		t.Fatalf("paquetes: %+v", got)
	}
	m := parseSoundModes(got[1].Body)
	if m.Ambient != AmbientNoiseCanceling || m.NoiseCanceling != NCOutdoor {
		t.Errorf("modos: %+v", m)
	}
}

func TestOutboundPackets(t *testing.T) {
	cases := []struct {
		name string
		got  []byte
		want []byte
	}{
		{"modo normal", SetSoundModesPacket(SoundModes{AmbientNormal, NCTransport, 1, 0}),
			[]byte{0x08, 0xee, 0x00, 0x00, 0x00, 0x06, 0x81, 0x0e, 0x00, 0x02, 0x00, 0x01, 0x00, 0x8e}},
		{"cancelación exterior", SetSoundModesPacket(SoundModes{AmbientNoiseCanceling, NCOutdoor, 1, 0}),
			[]byte{0x08, 0xee, 0x00, 0x00, 0x00, 0x06, 0x81, 0x0e, 0x00, 0x00, 0x01, 0x01, 0x00, 0x8d}},
		{"eq personalizado", SetEqualizerPacket(Equalizer{CustomEqualizerID, [Bands]int{-60, 60, 23, 40, 22, 60, -4, 16}}),
			[]byte{0x08, 0xee, 0x00, 0x00, 0x00, 0x02, 0x81, 0x14, 0x00, 0xfe, 0xfe, 0x3c, 0xb4, 0x8f, 0xa0, 0x8e, 0xb4, 0x74, 0x88, 0xe6}},
		{"eq reducir agudos", SetEqualizerPacket(Equalizer{0x15, Presets[0x15].Bands}),
			[]byte{0x08, 0xee, 0x00, 0x00, 0x00, 0x02, 0x81, 0x14, 0x00, 0x15, 0x00, 0x78, 0x78, 0x78, 0x64, 0x5a, 0x50, 0x50, 0x3c, 0xa4}},
	}
	for _, c := range cases {
		if !bytes.Equal(c.got, c.want) {
			t.Errorf("%s:\n got % x\nwant % x", c.name, c.got, c.want)
		}
	}
}
