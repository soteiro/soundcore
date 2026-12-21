package q30

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sort"
	"strings"
	"sync/atomic"
	"time"

	"github.com/godbus/dbus/v5"
	"golang.org/x/sys/unix"
)

// SPPUUID es el servicio de puerto serie por el que el Q30 expone su protocolo.
const SPPUUID = "00001101-0000-1000-8000-00805f9b34fb"

// Los modelos más nuevos usan un UUID propio con este prefijo.
const vendorUUIDPrefix = "0cf12d31-fac3-4553-bd80-d6832e7"

const (
	bluezService     = "org.bluez"
	ifaceDevice      = "org.bluez.Device1"
	ifaceBattery     = "org.bluez.Battery1"
	ifaceProfile     = "org.bluez.Profile1"
	ifaceProfileMgr  = "org.bluez.ProfileManager1"
	profileMgrPath   = dbus.ObjectPath("/org/bluez")
	profilePathBase  = "/cl/soundcore/profile"
	introspectMethod = "org.freedesktop.DBus.ObjectManager.GetManagedObjects"
)

// BluetoothDevice describe un dispositivo emparejado en BlueZ.
type BluetoothDevice struct {
	Address   string `json:"address"`
	Name      string `json:"name"`
	Connected bool   `json:"connected"`
	Battery   int    `json:"battery"`   // % informado por BlueZ, -1 si no hay
	Supported bool   `json:"supported"` // tiene servicio RFCOMM de Soundcore
	path      dbus.ObjectPath
	uuids     []string
}

// ListDevices devuelve los dispositivos emparejados, con los Soundcore primero.
func ListDevices() ([]BluetoothDevice, error) {
	conn, err := dbus.ConnectSystemBus()
	if err != nil {
		return nil, fmt.Errorf("no se pudo abrir el bus de sistema: %w", err)
	}
	defer conn.Close()
	return listDevices(conn)
}

func listDevices(conn *dbus.Conn) ([]BluetoothDevice, error) {
	var objects map[dbus.ObjectPath]map[string]map[string]dbus.Variant
	if err := conn.Object(bluezService, "/").Call(introspectMethod, 0).Store(&objects); err != nil {
		return nil, fmt.Errorf("BlueZ no responde (¿está activo bluetooth.service?): %w", err)
	}
	var out []BluetoothDevice
	for path, ifaces := range objects {
		props, ok := ifaces[ifaceDevice]
		if !ok || !variantBool(props["Paired"]) {
			continue
		}
		d := BluetoothDevice{
			path:      path,
			Address:   variantString(props["Address"]),
			Name:      variantString(props["Alias"]),
			Connected: variantBool(props["Connected"]),
			Battery:   -1,
		}
		if d.Name == "" {
			d.Name = variantString(props["Name"])
		}
		if v, ok := props["UUIDs"].Value().([]string); ok {
			d.uuids = v
		}
		lname := strings.ToLower(d.Name)
		d.Supported = selectUUID(d.uuids) != "" &&
			(strings.Contains(lname, "soundcore") || strings.Contains(lname, "q30"))
		if b, ok := ifaces[ifaceBattery]; ok {
			if p, ok := b["Percentage"].Value().(byte); ok {
				d.Battery = int(p)
			}
		}
		out = append(out, d)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Supported != out[j].Supported {
			return out[i].Supported
		}
		if out[i].Connected != out[j].Connected {
			return out[i].Connected
		}
		return out[i].Name < out[j].Name
	})
	return out, nil
}

// BatteryPercent lee el porcentaje de batería que BlueZ obtiene vía HFP.
func BatteryPercent(address string) int {
	devs, err := ListDevices()
	if err != nil {
		return -1
	}
	for _, d := range devs {
		if strings.EqualFold(d.Address, address) {
			return d.Battery
		}
	}
	return -1
}

func selectUUID(uuids []string) string {
	for _, u := range uuids {
		if strings.HasPrefix(strings.ToLower(u), vendorUUIDPrefix) {
			return u
		}
	}
	for _, u := range uuids {
		if strings.EqualFold(u, SPPUUID) {
			return SPPUUID
		}
	}
	return ""
}

func variantBool(v dbus.Variant) bool     { b, _ := v.Value().(bool); return b }
func variantString(v dbus.Variant) string { s, _ := v.Value().(string); return s }

// profile implementa org.bluez.Profile1: BlueZ nos entrega aquí el socket
// RFCOMM ya conectado.
type profile struct {
	fds chan int
}

func (p *profile) Release() *dbus.Error { return nil }

func (p *profile) NewConnection(_ dbus.ObjectPath, fd dbus.UnixFD, _ map[string]dbus.Variant) *dbus.Error {
	select {
	case p.fds <- int(fd):
	default:
		unix.Close(int(fd)) // nadie esperando esta conexión
	}
	return nil
}

func (p *profile) RequestDisconnection(dbus.ObjectPath) *dbus.Error { return nil }

var profileCounter atomic.Int64

// RFCOMMLink es un socket RFCOMM abierto a través de BlueZ.
type RFCOMMLink struct {
	*os.File
	bus         *dbus.Conn
	device      dbus.BusObject
	uuid        string
	profilePath dbus.ObjectPath
}

// Close cierra el socket y libera el perfil registrado en BlueZ.
func (l *RFCOMMLink) Close() error {
	err := l.File.Close()
	l.device.Call(ifaceDevice+".DisconnectProfile", 0, l.uuid)
	l.bus.Object(bluezService, profileMgrPath).Call(ifaceProfileMgr+".UnregisterProfile", 0, l.profilePath)
	l.bus.Close()
	return err
}

// Dial abre el canal de control RFCOMM con el dispositivo indicado.
func Dial(ctx context.Context, address string) (*RFCOMMLink, error) {
	bus, err := dbus.ConnectSystemBus()
	if err != nil {
		return nil, fmt.Errorf("no se pudo abrir el bus de sistema: %w", err)
	}
	ok := false
	defer func() {
		if !ok {
			bus.Close()
		}
	}()
	if !bus.SupportsUnixFDs() {
		return nil, errors.New("el bus D-Bus no permite pasar descriptores de archivo")
	}

	devs, err := listDevices(bus)
	if err != nil {
		return nil, err
	}
	var dev *BluetoothDevice
	for i := range devs {
		if strings.EqualFold(devs[i].Address, address) {
			dev = &devs[i]
		}
	}
	if dev == nil {
		return nil, fmt.Errorf("el dispositivo %s no está emparejado", address)
	}
	uuid := selectUUID(dev.uuids)
	if uuid == "" {
		return nil, fmt.Errorf("%s no expone el servicio de control de Soundcore", dev.Name)
	}
	device := bus.Object(bluezService, dev.path)
	if !dev.Connected {
		if err := device.CallWithContext(ctx, ifaceDevice+".Connect", 0).Err; err != nil {
			return nil, fmt.Errorf("no se pudo conectar a %s (¿están encendidos?): %w", dev.Name, err)
		}
	}

	prof := &profile{fds: make(chan int, 1)}
	path := dbus.ObjectPath(fmt.Sprintf("%s%d_%d", profilePathBase, os.Getpid(), profileCounter.Add(1)))
	if err := bus.Export(prof, path, ifaceProfile); err != nil {
		return nil, err
	}
	mgr := bus.Object(bluezService, profileMgrPath)
	opts := map[string]dbus.Variant{
		"Name":        dbus.MakeVariant("Soundcore Control"),
		"Role":        dbus.MakeVariant("client"),
		"AutoConnect": dbus.MakeVariant(false),
	}
	if err := mgr.CallWithContext(ctx, ifaceProfileMgr+".RegisterProfile", 0, path, uuid, opts).Err; err != nil {
		if dbusErr, ok := errors.AsType[dbus.Error](err); ok && dbusErr.Name == "org.bluez.Error.AlreadyExists" {
			return nil, errors.New("otra ventana de Soundcore Q30 (u otra app de control) ya está " +
				"usando los audífonos; ciérrala e intenta de nuevo")
		}
		return nil, fmt.Errorf("no se pudo registrar el perfil RFCOMM: %w", err)
	}
	defer func() {
		if !ok {
			mgr.Call(ifaceProfileMgr+".UnregisterProfile", 0, path)
		}
	}()

	// ConnectProfile bloquea hasta que BlueZ termina; NewConnection llega antes.
	callErr := make(chan error, 1)
	go func() { callErr <- device.CallWithContext(ctx, ifaceDevice+".ConnectProfile", 0, uuid).Err }()

	timeout := time.NewTimer(15 * time.Second)
	defer timeout.Stop()
	for {
		select {
		case fd := <-prof.fds:
			if err := unix.SetNonblock(fd, true); err != nil {
				unix.Close(fd)
				return nil, err
			}
			ok = true
			return &RFCOMMLink{
				File:        os.NewFile(uintptr(fd), "rfcomm:"+address),
				bus:         bus,
				device:      device,
				uuid:        uuid,
				profilePath: path,
			}, nil
		case err := <-callErr:
			if err != nil {
				return nil, fmt.Errorf("BlueZ rechazó la conexión RFCOMM: %w", err)
			}
			callErr = nil // terminó bien; esperar NewConnection
		case <-timeout.C:
			return nil, errors.New("tiempo de espera agotado al abrir el canal RFCOMM")
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
}
