// q30cli es una herramienta de diagnóstico para probar el protocolo sin la GUI.
//
//	go run ./cmd/q30cli list
//	go run ./cmd/q30cli status [MAC]
//	go run ./cmd/q30cli anc <nc|transparency|normal> [MAC]
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"time"

	"soundcore/internal/q30"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "uso: q30cli list | status [MAC] | anc <nc|transparency|normal> [MAC]")
		os.Exit(2)
	}
	if err := run(os.Args[1], os.Args[2:]); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func run(cmd string, args []string) error {
	if cmd == "list" {
		devs, err := q30.ListDevices()
		if err != nil {
			return err
		}
		for _, d := range devs {
			fmt.Printf("%s  %-28s conectado=%-5v soportado=%-5v batería=%d%%\n", d.Address, d.Name, d.Connected, d.Supported, d.Battery)
		}
		return nil
	}

	var mode string
	if cmd == "anc" {
		if len(args) == 0 {
			return fmt.Errorf("falta el modo")
		}
		mode, args = args[0], args[1:]
	}
	addr, err := pickAddress(args)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	link, err := q30.Dial(ctx, addr)
	if err != nil {
		return err
	}
	dev, err := q30.Open(ctx, link, nil, os.Getenv("Q30_DEBUG") != "")
	if err != nil {
		return err
	}
	defer dev.Close()

	switch cmd {
	case "status":
	case "anc":
		m := dev.State().SoundModes
		switch mode {
		case "nc":
			m.Ambient = q30.AmbientNoiseCanceling
		case "transparency":
			m.Ambient = q30.AmbientTransparency
		case "normal":
			m.Ambient = q30.AmbientNormal
		default:
			return fmt.Errorf("modo desconocido: %s", mode)
		}
		if err := dev.SetSoundModes(ctx, m); err != nil {
			return err
		}
	default:
		return fmt.Errorf("comando desconocido: %s", cmd)
	}
	out, _ := json.MarshalIndent(dev.State(), "", "  ")
	fmt.Println(string(out))
	return nil
}

func pickAddress(args []string) (string, error) {
	if len(args) > 0 {
		return args[0], nil
	}
	devs, err := q30.ListDevices()
	if err != nil {
		return "", err
	}
	for _, d := range devs {
		if d.Supported && d.Connected {
			return d.Address, nil
		}
	}
	return "", fmt.Errorf("no hay audífonos Soundcore conectados")
}
