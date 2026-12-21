package q30

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"sync"
	"time"
)

// ErrClosed indica que la conexión ya no está activa.
var ErrClosed = errors.New("conexión cerrada")

// Device es una sesión abierta con unos Q30.
type Device struct {
	link io.ReadWriteCloser

	writeMu sync.Mutex

	mu      sync.Mutex
	state   State
	waiters map[Command][]chan Packet

	onChange func(State)
	done     chan struct{}
	err      error
	once     sync.Once
	Debug    bool
}

// Open inicia la sesión sobre un enlace ya conectado y obtiene el estado inicial.
// onChange se llama (desde otra goroutine) cada vez que cambia el estado.
func Open(ctx context.Context, link io.ReadWriteCloser, onChange func(State), debug bool) (*Device, error) {
	d := &Device{
		link:     link,
		waiters:  map[Command][]chan Packet{},
		onChange: onChange,
		done:     make(chan struct{}),
		Debug:    debug,
	}
	go d.readLoop()

	// El dispositivo a veces ignora la primera solicitud: reintentar.
	var lastErr error
	for range 3 {
		if err := d.RefreshState(ctx); err != nil {
			lastErr = err
			if errors.Is(err, ErrClosed) || ctx.Err() != nil {
				break
			}
			continue
		}
		return d, nil
	}
	d.Close()
	if errors.Is(lastErr, ErrClosed) {
		return nil, fmt.Errorf("los audífonos cerraron la conexión de control: %w", lastErr)
	}
	return nil, errors.New("los audífonos no responden. Si también están conectados al celular " +
		"(app Soundcore), desconéctalos de él e intenta de nuevo")
}

// Done se cierra cuando la conexión termina.
func (d *Device) Done() <-chan struct{} { return d.done }

// Err devuelve el motivo del cierre, si lo hubo.
func (d *Device) Err() error {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.err
}

// State devuelve una copia del último estado conocido.
func (d *Device) State() State {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.state
}

// Close termina la sesión.
func (d *Device) Close() error {
	d.shutdown(nil)
	return nil
}

func (d *Device) shutdown(err error) {
	d.once.Do(func() {
		d.mu.Lock()
		d.err = err
		d.mu.Unlock()
		d.link.Close()
		close(d.done)
	})
}

func (d *Device) readLoop() {
	var dec Decoder
	buf := make([]byte, 1024)
	for {
		n, err := d.link.Read(buf)
		if n > 0 {
			for _, p := range dec.Feed(buf[:n]) {
				d.handle(p)
			}
		}
		if err != nil {
			select {
			case <-d.done: // cierre pedido por nosotros
			default:
				d.shutdown(fmt.Errorf("se perdió la conexión: %w", err))
			}
			return
		}
	}
}

func (d *Device) handle(p Packet) {
	if d.Debug {
		log.Printf("q30 <- %s % x", p.Command, p.Body)
	}
	changed := false
	d.mu.Lock()
	switch p.Command {
	case CmdState:
		if s, err := ParseState(p.Body); err == nil {
			d.state, changed = s, true
		} else {
			log.Printf("q30: %v", err)
		}
	case CmdSoundModes:
		if len(p.Body) >= 4 {
			d.state.SoundModes, changed = parseSoundModes(p.Body), true
		}
	case CmdBatteryLevel:
		if len(p.Body) >= 1 {
			d.state.BatteryLevel, changed = int(p.Body[0]), true
		}
	case CmdBatteryCharging:
		if len(p.Body) >= 1 {
			d.state.Charging, changed = p.Body[0] != 0, true
		}
	}
	// Despertar a quien espera este comando (respuesta o ack).
	if ws := d.waiters[p.Command]; len(ws) > 0 {
		ws[0] <- p
		d.waiters[p.Command] = ws[1:]
	}
	state := d.state
	d.mu.Unlock()

	if changed && d.onChange != nil {
		d.onChange(state)
	}
}

// request envía un paquete y espera un paquete entrante con el comando indicado.
func (d *Device) request(ctx context.Context, pkt []byte, expect Command) (Packet, error) {
	ch := make(chan Packet, 1)
	d.mu.Lock()
	d.waiters[expect] = append(d.waiters[expect], ch)
	d.mu.Unlock()
	defer func() { // quitarse de la cola si no llegó respuesta
		d.mu.Lock()
		ws := d.waiters[expect]
		for i, w := range ws {
			if w == ch {
				d.waiters[expect] = append(ws[:i:i], ws[i+1:]...)
				break
			}
		}
		d.mu.Unlock()
	}()

	if d.Debug {
		log.Printf("q30 -> % x", pkt)
	}
	d.writeMu.Lock()
	_, err := d.link.Write(pkt)
	d.writeMu.Unlock()
	if err != nil {
		d.shutdown(fmt.Errorf("error al escribir: %w", err))
		return Packet{}, ErrClosed
	}

	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	select {
	case p := <-ch:
		return p, nil
	case <-d.done:
		return Packet{}, ErrClosed
	case <-ctx.Done():
		return Packet{}, fmt.Errorf("sin respuesta al comando %s", expect)
	}
}

// RefreshState pide el estado completo al dispositivo.
func (d *Device) RefreshState(ctx context.Context) error {
	_, err := d.request(ctx, RequestStatePacket(), CmdState)
	return err
}

func (d *Device) update(fn func(*State)) {
	d.mu.Lock()
	fn(&d.state)
	s := d.state
	d.mu.Unlock()
	if d.onChange != nil {
		d.onChange(s)
	}
}

// SetSoundModes cambia el modo de sonido (cancelación, transparencia, normal).
func (d *Device) SetSoundModes(ctx context.Context, m SoundModes) error {
	if _, err := d.request(ctx, SetSoundModesPacket(m), CmdSetSoundModes); err != nil {
		return err
	}
	d.update(func(s *State) { s.SoundModes = m })
	return nil
}

// SetEqualizer aplica un preset o un ecualizador personalizado.
func (d *Device) SetEqualizer(ctx context.Context, e Equalizer) error {
	if _, err := d.request(ctx, SetEqualizerPacket(e), CmdSetEqualizer); err != nil {
		return err
	}
	d.update(func(s *State) { s.Equalizer = e })
	return nil
}

// SetAutoPowerOff configura el apagado automático.
func (d *Device) SetAutoPowerOff(ctx context.Context, a AutoPowerOff) error {
	if a.Index < 0 || a.Index >= len(AutoPowerOffMinutes) {
		return fmt.Errorf("duración de apagado inválida: %d", a.Index)
	}
	if _, err := d.request(ctx, SetAutoPowerOffPacket(a), CmdSetAutoPowerOff); err != nil {
		return err
	}
	d.update(func(s *State) { s.AutoPowerOff = &a })
	return nil
}
