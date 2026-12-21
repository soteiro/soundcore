# Soundcore Q30

App de escritorio (Wails v3 + Vue) para ver el estado y cambiar la configuración de
unos audífonos **Soundcore Life Q30** (modelo A3028) en Linux.

## Qué hace

- Batería (porcentaje de BlueZ) y estado de carga, firmware y número de serie.
- Modo de sonido: cancelación de ruido (transporte / interior / exterior), normal o transparencia.
  Si lo cambias con el botón físico, la app se actualiza sola.
- Ecualizador: los 22 perfiles integrados o uno personalizado de 8 bandas (±12 dB).
- Apagado automático: activar o desactivar, y elegir 30, 60, 90 o 120 min.

## Uso

```bash
wails3 task build      # genera bin/soundcore
./bin/soundcore
wails3 task dev        # modo desarrollo con recarga en caliente
```

### Instalar en el menú de aplicaciones

```bash
scripts/install-linux.sh              # compila e instala en ~/.local (sin sudo)
scripts/install-linux.sh --no-build   # reinstala el binario ya compilado
scripts/install-linux.sh --uninstall  # desinstala
```

Instala el binario en `~/.local/bin/soundcore-q30`, el ícono y el lanzador
`local.q30control.SoundcoreQ30.desktop`. Después de cambiar el código, vuelve a
ejecutar el script para actualizar la versión instalada.

Los audífonos tienen que estar **emparejados y conectados** a este equipo.
Al abrir la app se conecta sola a los primeros Soundcore que encuentre.

> **Importante:** los Q30 atienden un solo canal de control a la vez. Si también están
> conectados al celular, la app no recibe respuesta: desconéctalos del celular
> (o cierra la app Soundcore allí) y vuelve a intentar.

## Releases

Los releases se generan con [release-please](https://github.com/googleapis/release-please)
a partir de los mensajes de commit, que deben seguir
[Conventional Commits](https://www.conventionalcommits.org/es/):

- `feat: …` → versión menor (nueva funcionalidad)
- `fix: …` → versión de parche (corrección)
- `feat!: …` o `BREAKING CHANGE:` en el cuerpo → cambio incompatible
- `docs:`, `ci:`, `chore:`, `refactor:` → no generan release

En cada push a `main`, el workflow `release` mantiene abierto un PR con el
`CHANGELOG.md` y la próxima versión. Al mergearlo se crea el tag, el release de
GitHub y se adjunta `soundcore-q30-vX.Y.Z-linux-amd64.tar.gz` (con su `.sha256`).

Para instalar desde un release:

```bash
tar xzf soundcore-q30-vX.Y.Z-linux-amd64.tar.gz
cd soundcore-q30-vX.Y.Z-linux-amd64
./scripts/install-linux.sh
```

Para recompilar los binarios de un release existente: Actions → release →
Run workflow, indicando el tag.

## Cómo funciona

El control va por un canal RFCOMM (Serial Port Profile) con un protocolo binario propio de
Soundcore. La app no necesita root: registra un perfil en BlueZ por D-Bus y BlueZ le
entrega el socket ya conectado. El audio no se interrumpe.

- `internal/q30/packet.go`: armado y lectura de paquetes (cabecera, largo, checksum).
- `internal/q30/state.go`: decodificación del estado y comandos de escritura.
- `internal/q30/bluez.go`: búsqueda de dispositivos y apertura del canal RFCOMM.
- `internal/q30/device.go`: sesión: lectura continua, confirmaciones y notificaciones.
- `headphones.go`: servicio Wails que se expone al frontend.
- `frontend/src`: interfaz Vue.

El protocolo se documentó a partir del proyecto open source
[OpenSCQ30](https://github.com/Oppzippy/OpenSCQ30).

## Diagnóstico

```bash
go run ./cmd/q30cli list                 # dispositivos emparejados
Q30_DEBUG=1 go run ./cmd/q30cli status   # estado, con log de paquetes
Q30_DEBUG=1 ./bin/soundcore              # la app, con log de paquetes
go test ./internal/q30/                  # tests del protocolo
```
