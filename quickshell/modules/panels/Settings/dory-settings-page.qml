pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Layouts

import qs.common
import qs.common.components.controls
import qs.services

// Dory connection, token, default model and quick prompt shortcut.
Flickable {
    id: root

    contentHeight: column.implicitHeight
    clip: true

    ColumnLayout {
        id: column
        width: root.width
        spacing: Theme.spacing.md

        ZendaGroup {
            ZendaRow {
                separator: false
                label: "URL de Dory"
                description: "API local de Dory. Por defecto, http://127.0.0.1:7700."
                ZendaField {
                    id: urlField
                    Layout.preferredWidth: 280
                    Layout.fillWidth: true
                    text: ZendaSettings.values.ZENDA_DORY_URL || "http://127.0.0.1:7700"
                    placeholder: "http://127.0.0.1:7700"
                    enabled: ZendaSettings.configLoaded
                    onCommitted: {
                        ZendaSettings.save({ ZENDA_DORY_URL: text.trim() }, "URL de Dory guardada");
                        QuickPrompt.refresh(true);
                    }
                }
            }
            ZendaRow {
                label: "Estado"
                description: QuickPrompt.statusMode === "ready"
                    ? `Conectado${QuickPrompt.statusNode ? " · " + QuickPrompt.statusNode : ""}`
                    : QuickPrompt.statusMode === "unconfigured" ? "Sin configurar: falta la URL o el token"
                    : QuickPrompt.statusMode === "unreachable" ? "Sin conexión: " + (QuickPrompt.statusError || "Dory no responde")
                    : "Comprobando…"
                ZendaButton {
                    label: "Comprobar"
                    busy: QuickPrompt.statusMode === ""
                    onClicked: QuickPrompt.refresh(true)
                }
            }
        }

        ZendaGroup {
            ZendaRow {
                separator: false
                label: "Token"
                description: QuickPrompt.statusMode !== "unconfigured"
                    ? "Se guarda en Secret Service. Pega uno nuevo para sustituirlo."
                    : "Crea un token con `dory token create --scopes write` y pégalo aquí."
                ZendaField {
                    id: tokenField
                    Layout.preferredWidth: 220
                    Layout.fillWidth: true
                    secret: true
                    placeholder: "Token de Dory"
                    enabled: ZendaSettings.configLoaded
                }
                ZendaButton {
                    label: "Guardar token"
                    primary: true
                    enabled: tokenField.text.trim() !== ""
                    onClicked: {
                        QuickPrompt.saveToken(tokenField.text);
                        tokenField.text = "";
                    }
                }
            }
            ZendaRow {
                separator: false
                visible: QuickPrompt.tokenNotice !== ""
                label: QuickPrompt.tokenNoticeIsError ? "No se pudo guardar el token" : "Token"
                description: QuickPrompt.tokenNotice
            }
        }

        ZendaGroup {
            ZendaRow {
                separator: false
                label: "Proveedor"
                description: "Solo aparecen los proveedores habilitados y con sesión en Dory."
                ZendaSelect {
                    Layout.preferredWidth: 200
                    placeholder: "Proveedor"
                    options: QuickPrompt.providerLabels
                    value: QuickPrompt.selectedProviderLabel
                    enabled: options.length > 0
                    onChosen: label => QuickPrompt.chooseProvider(label)
                }
            }
            ZendaRow {
                label: "Modelo"
                ZendaSelect {
                    Layout.preferredWidth: 200
                    placeholder: "Modelo"
                    options: QuickPrompt.providerModelLabels
                    value: QuickPrompt.selectedModelName
                    enabled: options.length > 0
                    onChosen: label => QuickPrompt.chooseModelName(label)
                }
            }
            ZendaRow {
                label: "Esfuerzo"
                description: "Solo los modelos que admiten varios niveles lo muestran."
                ZendaSelect {
                    Layout.preferredWidth: 160
                    placeholder: "Por defecto"
                    options: QuickPrompt.effortLabels
                    value: QuickPrompt.selectedEffortLabel
                    enabled: QuickPrompt.effortLabels.length > 1
                    onChosen: label => QuickPrompt.chooseEffort(label)
                }
            }
        }

        ZendaGroup {
            ZendaRow {
                separator: false
                label: "Atajo"
                description: "Abre o cierra el panel. Se aplica a los atajos de Hyprland de Zenda."
                ZendaShortcut {
                    target: "quickprompt"
                    value: ZendaHyprlandSettings.loaded ? ZendaHyprlandSettings.values.quickPromptShortcut : ""
                    defaultValue: ZendaHyprlandSettings.loaded ? ZendaHyprlandSettings.values.defaultQuickPromptShortcut : ""
                }
            }
        }

        ZendaGroup {
            ZendaRow {
                separator: false
                label: "Comandos"
                description: "zenda dory status · models · projects · send · interrupt; zenda quickprompt toggle."
            }
        }
    }
}
