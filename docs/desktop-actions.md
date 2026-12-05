# Acciones de escritorio

La CLI puede enfocar, mover y redimensionar ventanas de Hyprland, y abrir los paneles de la shell de Zenda. `zenda mcp` expone estas mismas acciones como herramientas ([Escritorio por MCP](desktop-mcp.md)).

## Ventanas

```sh
zenda window list            # dirección, clase, título y si flota
zenda window list --json
zenda window focus discord   # primera ventana con esa clase exacta
zenda window focus-address 0x55dabc3d1b40
zenda window move 0x55dabc3d1b40 --monitor DP-3
zenda window move 0x55dabc3d1b40 --workspace 3
zenda window resize 0x55dabc3d1b40 800 600
zenda window place 0x55dabc3d1b40 100 80
```

La dirección puede escribirse con o sin el prefijo `address:`. Las direcciones se obtienen con `zenda window list`; no son estables entre reinicios de la sesión.

`window move` exige exactamente un destino. Al mover a un monitor, la ventana se envía al espacio de trabajo activo de ese monitor y lo sigue. Al mover a un espacio de trabajo, la ventana se envía en silencio y el foco se queda donde estaba.

`window resize` y `window place` trabajan sobre ventanas flotantes. Si la ventana está en mosaico, primero la pasan a flotante; el diseño en mosaico decide el tamaño de sus columnas, así que no se puede redimensionar sin sacarla de él. `place` usa coordenadas locales al monitor de la ventana.

El comando no cierra ventanas ni inicia aplicaciones.

## Paneles

```sh
zenda panel list
zenda panel open launcher
zenda panel open launcher DP-3
zenda panel open settings
zenda panel open settings Dictado
zenda panel open quick-prompt
zenda panel open theme-picker
zenda panel open wallpaper-picker
```

Cada nombre corresponde a un `IpcHandler` que ya existe en la shell:

| Panel | IPC | Argumento |
|---|---|---|
| `launcher` | `launcher toggle` | Monitor donde abrirlo (`toggleOnScreen`) |
| `settings` | `settings open` | Sección por su etiqueta (`openSection`), p. ej. `Dictado` |
| `quick-prompt` | `quickprompt toggle` | Texto inicial del prompt (`open`) |
| `theme-picker` | `theme openPicker` | Ninguno; se abre en el monitor con foco |
| `wallpaper-picker` | `wallpaper openPicker` | Ninguno; se abre en el monitor con foco |

La shell tiene que estar en ejecución; si no lo está, el comando lo indica y sugiere `zenda shell run`. Un panel desconocido devuelve un error que enumera los válidos.

## Implementación

El paquete `core/internal/desktop` contiene funciones puras sobre `hyprctl.Client` y sobre la IPC de la shell. Los comandos construyen el cliente y el llamador de IPC; el paquete genera los dispatchers Lua de Hyprland mediante los ayudantes de `core/internal/hyprland/hyprctl`. Los tests usan un runner falso y comprueban las expresiones enviadas.
