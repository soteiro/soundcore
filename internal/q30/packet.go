// Package q30 implementa el protocolo RFCOMM propietario de Soundcore
// para los audífonos Life Q30 (modelo A3028).
//
// Formato de un paquete:
//
//	[5 bytes dirección][2 bytes comando][2 bytes largo total LE][cuerpo][1 byte checksum]
//
// El checksum es la suma (u8, con desborde) de todos los bytes anteriores.
package q30

import (
	"bytes"
	"encoding/binary"
	"fmt"
)

var (
	outboundHeader = []byte{0x08, 0xee, 0x00, 0x00, 0x00}
	inboundHeader  = []byte{0x09, 0xff, 0x00, 0x00, 0x01}
)

// Command identifica el tipo de paquete.
type Command [2]byte

func (c Command) String() string { return fmt.Sprintf("%02x%02x", c[0], c[1]) }

// Comandos conocidos para el A3028.
var (
	CmdState           = Command{0x01, 0x01} // solicitar / recibir estado completo
	CmdBatteryLevel    = Command{0x01, 0x03} // notificación de nivel de batería
	CmdBatteryCharging = Command{0x01, 0x04} // notificación de carga
	CmdFirmwareSerial  = Command{0x01, 0x05}
	CmdSoundModes      = Command{0x06, 0x01} // notificación de modo de sonido
	CmdSetSoundModes   = Command{0x06, 0x81}
	CmdSetEqualizer    = Command{0x02, 0x81}
	CmdSetAutoPowerOff = Command{0x01, 0x86}
)

// Packet es un paquete ya decodificado.
type Packet struct {
	Command Command
	Body    []byte
}

const headerLen = 5 + 2 + 2

func checksum(b []byte) byte {
	var sum byte
	for _, v := range b {
		sum += v
	}
	return sum
}

// Encode arma un paquete saliente (host → audífonos).
func Encode(cmd Command, body []byte) []byte {
	length := headerLen + len(body) + 1
	out := make([]byte, 0, length)
	out = append(out, outboundHeader...)
	out = append(out, cmd[0], cmd[1])
	out = binary.LittleEndian.AppendUint16(out, uint16(length))
	out = append(out, body...)
	return append(out, checksum(out))
}

// Decoder reconstruye paquetes entrantes desde un flujo de bytes, que puede
// llegar fragmentado o con varios paquetes juntos.
type Decoder struct {
	buf []byte
}

// Feed agrega bytes recibidos y devuelve los paquetes completos encontrados.
// Los bytes basura o con checksum inválido se descartan.
func (d *Decoder) Feed(data []byte) []Packet {
	d.buf = append(d.buf, data...)
	var packets []Packet
	for {
		idx := bytes.Index(d.buf, inboundHeader)
		if idx < 0 {
			// Conservar una posible cabecera parcial al final.
			if keep := len(inboundHeader) - 1; len(d.buf) > keep {
				d.buf = d.buf[len(d.buf)-keep:]
			}
			return packets
		}
		d.buf = d.buf[idx:]
		if len(d.buf) < headerLen {
			return packets
		}
		length := int(binary.LittleEndian.Uint16(d.buf[7:9]))
		if length < headerLen+1 {
			d.buf = d.buf[1:] // largo absurdo: saltar esta cabecera
			continue
		}
		if len(d.buf) < length {
			return packets // falta el resto del paquete
		}
		raw := d.buf[:length]
		if checksum(raw[:length-1]) != raw[length-1] {
			d.buf = d.buf[1:]
			continue
		}
		body := make([]byte, length-headerLen-1)
		copy(body, raw[headerLen:length-1])
		packets = append(packets, Packet{Command: Command{raw[5], raw[6]}, Body: body})
		d.buf = d.buf[length:]
	}
}
