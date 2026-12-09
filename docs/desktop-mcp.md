# Escritorio por MCP

`zenda mcp` expone el escritorio a un agente mediante el protocolo
[Model Context Protocol](https://modelcontextprotocol.io) por `stdio`. El
servidor habla JSON-RPC 2.0, un mensaje por línea, e implementa la revisión
`2025-06-18`. No usa red ni añade dependencias: es el propio binario de Zenda.

Las herramientas son de solo lectura. Nada se envía al agente hasta que él
decide llamar a una herramienta, y ninguna llamada cambia el escritorio.

## Registro

En Claude Code:

```sh
claude mcp add zenda -- zenda mcp
```

En cualquier otro cliente MCP, declara un servidor por `stdio` cuyo comando sea
`zenda` con el argumento `mcp`:

```json
{
  "mcpServers": {
    "zenda": {
      "command": "zenda",
      "args": ["mcp"]
    }
  }
}
```

`zenda mcp` es un proceso de larga duración: lee peticiones de la entrada
estándar y escribe respuestas en la salida estándar. No se debe usar como un
comando interactivo normal ni mezclar mensajes propios en su salida.

## Herramientas

| Herramienta | Qué devuelve |
|---|---|
| `desktop_monitors` | Monitores conectados: nombre, descripción, resolución, posición, escala, si tienen el foco y su espacio de trabajo activo. |
| `desktop_windows` | Ventanas abiertas: dirección, clase, título, espacio de trabajo, monitor, posición, tamaño, si son flotantes y si tienen el foco. Admite el filtro `monitor` por nombre o índice. |
| `desktop_active_window` | La ventana enfocada con los mismos datos que `desktop_windows`. |
| `desktop_screenshot` | Una captura PNG de un monitor, una ventana o una región global `{x,y,width,height}`. Devuelve la imagen y su geometría. |
| `desktop_clipboard` | El texto actual del portapapeles y, con `history_limit`, las entradas más recientes del historial. |
| `zenda_settings` | Los valores del archivo de configuración de Zenda, sin secretos. |

Además ofrece acciones, que cambian la pantalla. Sus descripciones piden al agente usarlas solo cuando el usuario lo solicita:

| Herramienta | Qué hace |
|---|---|
| `desktop_focus_window` | Enfoca una ventana por su dirección. |
| `desktop_move_window` | Mueve una ventana a un monitor o a un espacio de trabajo. |
| `desktop_resize_window` | Da un tamaño absoluto a una ventana; si está en mosaico, la pasa a flotante. |
| `desktop_place_window` | Coloca una ventana en una posición de su monitor; si está en mosaico, la pasa a flotante. |
| `zenda_open_panel` | Abre un panel de Zenda (ver [Acciones de escritorio](desktop-actions.md)). |

`desktop_screenshot` elige el monitor enfocado si no se indica otro. Por defecto
reduce la captura con `grim -s` para que el lado largo no supere 1568 px;
`full_resolution: true` conserva la resolución del monitor. Para capturar una
ventana o una región se usa su geometría lógica global.

## Protocolo

El servidor responde a `initialize`, `notifications/initialized`, `ping`,
`tools/list` y `tools/call`. En `initialize` negocia la versión: repite la
revisión pedida si es la que implementa y, si no, anuncia `2025-06-18`.

Los errores de una herramienta vuelven como resultado con `isError: true` para
que el agente lea el mensaje. Los errores de protocolo, como un método
desconocido o una herramienta inexistente, vuelven como error JSON-RPC.

Prueba manual:

```sh
printf '%s\n' \
  '{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18"}}' \
  '{"jsonrpc":"2.0","id":2,"method":"tools/list"}' \
  '{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"desktop_monitors"}}' \
  | zenda mcp
```

## Requisitos

- Una sesión de Hyprland en marcha para consultar monitores y ventanas.
- `grim` para las capturas.
- `wl-paste` para leer el portapapeles.

Si falta alguno de estos programas o no hay sesión, la herramienta afectada
devuelve un error con el motivo; el resto siguen disponibles.
