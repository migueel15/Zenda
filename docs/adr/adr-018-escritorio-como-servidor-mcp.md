# ADR 018: El escritorio como servidor MCP

- Estado: aceptada
- Fecha: 2026-12-05

## Contexto

Los agentes de Dory trabajan en hilos y necesitan conocer el escritorio del
usuario para responder preguntas o preparar una acción: qué monitores hay, qué
ventana está enfocada, qué se acaba de copiar o cómo se ve una pantalla. Dory no
debe adivinar ese estado ni mantener su propia integración con Hyprland, porque
Zenda ya es la aplicación que conoce la sesión, la configuración y el hardware.

Adjuntar el escritorio automáticamente a cada hilo gastaría contexto y expondría
información que el agente no necesita. El usuario mantiene el control de cuándo
se consulta.

## Decisión

Zenda expone el escritorio como un servidor MCP por `stdio` (`zenda mcp`). Dory
lo inyecta en sus hilos como un servidor MCP más y el agente decide cuándo
llamar a cada herramienta. Zenda no se conecta a Dory, no empuja estado y no
adjunta nada por su cuenta.

El servidor implementa JSON-RPC 2.0 con un mensaje por línea, la revisión
`2025-06-18` y las herramientas de lectura de monitores, ventanas, ventana
activa, captura, portapapeles y ajustes. La implementación es propia y mínima,
sin dependencias nuevas. Los ajustes nunca incluyen secretos.

La API interna registra cada herramienta como un `Tool` con nombre, descripción,
esquema de entrada y manejador. Las acciones de escritorio de la siguiente
entrega se registran en el mismo servidor sin cambiar el protocolo.

## Consecuencias

Las herramientas dependen de una sesión de Hyprland, `grim` y `wl-paste`. Si
alguno falta, solo falla la herramienta afectada. El servidor es local y no abre
puertos.

Las descripciones y los esquemas forman parte de la interfaz que ve el agente:
un cambio en ellos cambia cuándo y cómo se usa una herramienta, así que se
revisan como el resto de la API.

Las capturas se reducen por defecto para no llenar el contexto con una imagen
4K. El usuario puede pedir la resolución completa.

Las acciones que modifican ventanas o abren paneles quedan fuera de esta ADR y
se exponen en una entrega posterior.
