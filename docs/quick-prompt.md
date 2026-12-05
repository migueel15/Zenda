# Prompt rápido de Dory

El prompt rápido es un panel de la barra para preguntar a Dory sin salir del
escritorio. Envía el texto a `zenda dory send`, muestra la respuesta en
streaming y mantiene el mismo hilo mientras no pulses «Nuevo». Los comandos y
la configuración de la conexión se describen en [Dory desde la shell](dory.md),
que llega con la tarea #90.

## Abrir el panel

- Atajo de Hyprland: `SUPER + SHIFT + space` por defecto. Se genera con el resto
  de atajos de Zenda y se puede cambiar en Ajustes → Dory.
- `zenda quickprompt toggle` abre o cierra el panel mediante la IPC de la shell.
- En el lanzador, la acción «Quick prompt» (palabras clave `dory`, `ia`, `ai`,
  `prompt`, `preguntar`) abre el panel vacío.
- El prefijo `?` del lanzador abre el panel con el texto que escribas detrás.
  Por ejemplo, `?resume el estado del repo` abre el panel con ese prompt ya
  escrito. El prefijo `>` sigue ejecutando comandos de shell.

## Uso

El campo de texto admite varias líneas:

- `Enter` envía el prompt.
- `Shift + Enter` añade una línea.
- `Esc` cierra el panel.

El botón del micrófono inicia o termina un dictado con el servicio de dictado de
Zenda. El panel conserva el foco de teclado, así que el texto final se pega en
el campo, en la posición del cursor. Con el modo de entrega «Solo
portapapeles» el texto queda en el portapapeles y hay que pegarlo a mano; el
modo predeterminado «Pegar directamente» lo inserta en el campo.

Antes de enviar se eligen el modelo y, si el modelo lo admite, el esfuerzo. El
selector de modelo muestra «proveedor › modelo». El selector de proyecto
incluye «Sin proyecto», que crea el hilo en la carpeta temporal de Dory. Las
elecciones se guardan en las claves `ZENDA_QUICKPROMPT_*` y se reutilizan en la
siguiente apertura.

Durante la respuesta:

- El texto del asistente se dibuja con Markdown y crece en streaming.
- Las herramientas que usa Dory aparecen como líneas atenuadas bajo la
  respuesta.
- «Detener» interrumpe el turno con `zenda dory interrupt`.
- «Nuevo» empieza una conversación nueva; si hay una respuesta en curso, la
  interrumpe y descarta sus eventos.
- «Abrir en Dory» abre en el navegador el hilo actual.

Los mensajes siguientes continúan el mismo hilo aunque se cierre y se vuelva a
abrir el panel. Cerrar la shell pierde el hilo actual: la conversación sigue en
Dory, pero el panel empieza de cero.

## Ajustes

Ajustes → Dory reúne:

| Ajuste | Clave o comando |
|---|---|
| URL de la API | `ZENDA_DORY_URL` (por defecto `http://127.0.0.1:7700`) |
| Token | `zenda dory token set`, guardado como `ZENDA_DORY_TOKEN` en Secret Service |
| Proveedor, modelo y esfuerzo por defecto | `ZENDA_QUICKPROMPT_PROVIDER`, `ZENDA_QUICKPROMPT_MODEL`, `ZENDA_QUICKPROMPT_EFFORT` |
| Proyecto | `ZENDA_QUICKPROMPT_PROJECT`; se elige en el panel y «Sin proyecto» crea el hilo en la carpeta temporal |
| Atajo | `ZENDA_QUICKPROMPT_SHORTCUT`, aplicado con `zenda hyprland set --quickprompt-shortcut` |

El catálogo de modelos solo incluye proveedores habilitados y con sesión. El de
proyectos sale de Dory. «Comprobar» vuelve a leer el estado y los catálogos.

Si falta la configuración o Dory no responde, el panel muestra un aviso con un
botón para abrir Ajustes → Dory. El panel no impide escribir: el aviso indica
qué falta y el envío falla con el mensaje de la CLI.

## Implementación

- El estado, los procesos y la IPC viven en el singleton
  `quickshell/services/QuickPrompt.qml`, que existe desde el arranque para que
  `zenda quickprompt toggle` funcione antes de abrir el panel por primera vez.
- El panel se carga bajo demanda con `PanelLoader` y se descarga al cerrarse,
  como el resto de paneles.
- El proceso de envío escribe el prompt por la entrada estándar y lee una línea
  JSON por evento: `thread`, `delta`, `tool`, `done` y `error`.
