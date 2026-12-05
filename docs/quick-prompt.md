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

El panel se abre como un compositor compacto bajo la barra: el campo de texto
y, debajo, la barra de herramientas con el modelo, el proyecto, el micrófono y
el botón de enviar. No muestra ninguna conversación hasta que se envía un
mensaje.

| Atajo | Acción |
|---|---|
| `Enter` | Enviar |
| `Shift + Enter` | Nueva línea |
| `Ctrl + M` | Selector de modelo y razonamiento |
| `Ctrl + P` | Selector de proyecto |
| `Ctrl + D` | Iniciar o terminar el dictado |
| `Ctrl + E` | Desplegar o plegar la conversación |
| `Ctrl + N` | Conversación nueva |
| `Esc` | Cerrar el selector abierto o, si no hay ninguno, el panel |

Tras enviar, el compositor muestra una línea con el estado o el principio de la
respuesta. Esa línea, el botón con la flecha o `Ctrl + E` despliegan la
conversación: el panel crece hacia abajo, el compositor baja y el hilo aparece
encima, con botones para abrirlo en Dory o empezar uno nuevo. Mientras Dory
responde, el botón de enviar pasa a ser «Detener».

El selector de modelo sigue al del compositor de Dory: un buscador sobre tres
columnas (proveedores, sus modelos y los niveles de razonamiento del modelo
elegido). Al escribir se busca en todos los proveedores; las flechas mueven la
selección y `Enter` elige el modelo. El selector de proyecto incluye «Sin
proyecto», que crea el hilo en la carpeta temporal de Dory. Las elecciones se
guardan en las claves `ZENDA_QUICKPROMPT_*` y se reutilizan en la siguiente
apertura.

El micrófono usa el dictado de Zenda. Mientras se habla, el compositor muestra
la transcripción en vivo y el borde se tiñe. Al terminar, el texto se inserta en
el campo, en la posición del cursor: con «Pegar directamente» lo pega Zenda,
porque el panel conserva el foco de teclado, y con «Solo portapapeles» lo
inserta el propio panel.

Las herramientas que usa Dory aparecen como líneas atenuadas sobre la respuesta.
«Nuevo» interrumpe una respuesta en curso y descarta sus eventos. Los mensajes
siguientes continúan el mismo hilo aunque se cierre y se vuelva a abrir el
panel. Cerrar la shell pierde el hilo actual: la conversación sigue en Dory,
pero el panel empieza de cero.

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
