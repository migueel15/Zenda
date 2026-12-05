# Dory desde la shell

`zenda dory` habla con la API local de Dory para enviar prompts rápidos y
recibir la respuesta en streaming. El panel QML del prompt rápido lo usa; los
mismos comandos sirven desde una terminal.

## Token y configuración

Crea un token con permiso de escritura en el nodo donde corre Dory:

```sh
dory token create --username <usuario> --name zenda-shell --scopes write \
  | zenda dory token set
```

`zenda dory token set` lee el token por la entrada estándar y lo guarda en
Secret Service como `ZENDA_DORY_TOKEN`; nunca lo imprime. Una entrada vacía lo
elimina. Si el keyring no está disponible, se guarda en el archivo de respaldo
privado que describe [Configuración](configuration.md).

La URL de la API se cambia con `ZENDA_DORY_URL`; por defecto es
`http://127.0.0.1:7700`. El panel del prompt rápido usa además estas claves:

| Clave | Uso |
|---|---|
| `ZENDA_QUICKPROMPT_PROVIDER` | Proveedor elegido, por ejemplo `claude`. |
| `ZENDA_QUICKPROMPT_MODEL` | Modelo elegido, por ejemplo `haiku`. |
| `ZENDA_QUICKPROMPT_EFFORT` | Esfuerzo de razonamiento, si el modelo lo admite. |
| `ZENDA_QUICKPROMPT_PROJECT` | ID del proyecto; vacío crea el hilo sin proyecto. |
| `ZENDA_QUICKPROMPT_SHORTCUT` | Atajo de Hyprland; por defecto `SUPER + SHIFT + space`. |

El atajo se genera en el módulo de binds de Hyprland junto al del dictado y
llama a `zenda quickprompt toggle`, que abre o cierra el panel mediante la IPC
de la shell.

## Comandos

```sh
zenda dory status
zenda dory models
zenda dory projects
echo "di hola" | zenda dory send --provider claude --model haiku
echo "y ahora resume" | zenda dory send --thread <id>
zenda dory interrupt <id>
zenda dory token set
```

- `status` imprime `configured`, `reachable`, `url`, `node` y `error`. Un fallo
  de conexión va en `error` y el comando sigue saliendo con código 0, para que
  el panel pueda dibujar el estado.
- `models` devuelve solo los proveedores habilitados y con sesión, con sus
  modelos y esfuerzos.
- `projects` devuelve los proyectos de Dory.
- `send` lee el prompt por la entrada estándar. Sin `--thread` crea un hilo en
  el nodo local y envía el mensaje en la misma petición; con `--thread`
  continúa uno existente. Los valores que falten se toman de las claves
  `ZENDA_QUICKPROMPT_*`.
- `interrupt` detiene el turno que esté corriendo en el hilo.

Un hilo sin proyecto se crea en la carpeta temporal que Dory mantiene para cada
hilo (`scratch/<id>` dentro de su directorio de datos). No requiere repositorio
ni carpeta de trabajo.

## Salida de `send`

`send` escribe una línea JSON por evento en la salida estándar:

```json
{"type":"thread","id":"…","url":"http://127.0.0.1:7700/threads/…"}
{"type":"delta","text":"…"}
{"type":"tool","name":"Bash","title":"go test ./..."}
{"type":"done","status":"completed"}
```

- `thread` es siempre el primer evento y lleva la URL web del hilo.
- `delta` es el texto incremental del asistente. Los textos repetidos por una
  reconexión se recortan para no duplicarlos.
- `tool` resume la actividad de herramientas con su nombre y un título corto.
- `done` cierra el turno con `completed`, `failed` o `interrupted`.
- `error` sustituye a `done` cuando la petición o el stream fallan, y el
  comando sale con un código distinto de cero.

Prueba manual:

```sh
echo "di hola" | zenda dory send --provider claude --model haiku
```
