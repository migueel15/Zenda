import QtQuick
import QtQuick.Layouts
import Quickshell
import qs.common
import qs.common.components
import qs.common.components.controls
import qs.services

// Quick prompt for Dory. It unfolds from the bar like the launcher; the thread,
// catalogs, streaming and IPC live in QuickPrompt.
ZendaPanel {
    id: root

    property bool viewReady: false

    name: "quickprompt"
    padding: 16
    targetWidth: Math.min(Theme.scaled(720), parent.width - 24)
    targetHeight: Math.min(Theme.scaled(600), Math.max(0, parent.height - Theme.barSize - 20)) - 2 * padding
    targetX: parent.width / 2 - width / 2

    readonly property bool awaitingText: {
        const last = QuickPrompt.messages[QuickPrompt.messages.length - 1];
        return QuickPrompt.streaming && (!last || last.role !== "assistant" || last.text === "");
    }

    function prepareOpen() {
        if (!root.open) return;
        composer.text = QuickPrompt.initialText;
        QuickPrompt.initialText = "";
        root.scrollToEnd();
        Qt.callLater(() => {
            if (root.open) composer.forceActiveFocus();
        });
    }
    onOpenChanged: prepareOpen()
    Component.onCompleted: {
        root.viewReady = true;
        root.prepareOpen();
    }
    // The IPC can send text while the panel is already open.
    Connections {
        target: QuickPrompt
        function onInitialTextChanged() {
            if (!root.open || QuickPrompt.initialText === "") return;
            composer.text = QuickPrompt.initialText;
            QuickPrompt.initialText = "";
            composer.forceActiveFocus();
        }
    }

    function submit() {
        const text = composer.text.trim();
        if (text === "" || QuickPrompt.streaming) return;
        if (QuickPrompt.send(text)) {
            composer.text = "";
            composer.forceActiveFocus();
        }
    }

    function scrollToEnd() {
        Qt.callLater(() => {
            chat.contentY = Math.max(0, chat.contentHeight - chat.height);
        });
    }
    Connections {
        target: QuickPrompt
        function onMessagesChanged() { if (root.open) root.scrollToEnd(); }
        function onActivityChanged() { if (root.open) root.scrollToEnd(); }
        function onStreamingChanged() { if (root.open) root.scrollToEnd(); }
    }

    ColumnLayout {
        anchors.fill: parent
        spacing: Theme.spacing.sm

        RowLayout {
            Layout.fillWidth: true
            spacing: Theme.spacing.sm

            Text {
                text: "Dory"
                color: Theme.colors.primary
                font: Theme.font.title
            }
            Rectangle {
                width: 8
                height: 8
                radius: Theme.rounding.full
                color: QuickPrompt.statusColor
            }
            Text {
                Layout.fillWidth: true
                text: QuickPrompt.statusLabel
                color: Theme.colors.overlay
                font: Theme.font.caption
                elide: Text.ElideRight
            }
            ZendaIconButton {
                icon: "󰅖"
                accessibleLabel: "Cerrar el prompt rápido"
                onClicked: QuickPrompt.close()
            }
        }

        Rectangle {
            Layout.fillWidth: true
            visible: QuickPrompt.statusNotice !== ""
            implicitHeight: noticeRow.implicitHeight + 2 * Theme.spacing.sm
            radius: Theme.rounding.normal
            color: Qt.alpha(Theme.colors.warning, 0.12)
            border.width: 1
            border.color: Qt.alpha(Theme.colors.warning, 0.4)

            RowLayout {
                id: noticeRow
                anchors.fill: parent
                anchors.margins: Theme.spacing.sm
                spacing: Theme.spacing.sm
                Text {
                    Layout.fillWidth: true
                    text: QuickPrompt.statusNotice
                    color: Theme.colors.text
                    font: Theme.font.body
                    wrapMode: Text.Wrap
                }
                ZendaButton {
                    label: "Ajustes"
                    onClicked: ZendaSettings.openSection("Dory")
                }
            }
        }

        Flickable {
            id: chat
            Layout.fillWidth: true
            Layout.fillHeight: true
            clip: true
            contentWidth: width
            contentHeight: chatColumn.implicitHeight
            boundsBehavior: Flickable.StopAtBounds

            Column {
                id: chatColumn
                width: chat.width
                spacing: Theme.spacing.sm
                onHeightChanged: if (root.open) root.scrollToEnd()

                Repeater {
                    model: QuickPrompt.messages

                    delegate: Item {
                        id: message
                        required property var modelData
                        width: chatColumn.width
                        height: message.modelData.role === "user" ? userBubble.height : assistantText.height

                        Rectangle {
                            id: userBubble
                            visible: message.modelData.role === "user"
                            anchors.right: parent.right
                            width: Math.min(message.width * 0.82, Theme.scaled(520))
                            height: userText.implicitHeight + 2 * Theme.spacing.sm
                            radius: Theme.rounding.normal
                            color: Theme.colors.selection

                            Text {
                                id: userText
                                anchors.fill: parent
                                anchors.margins: Theme.spacing.sm
                                text: message.modelData.text
                                color: Theme.colors.text
                                font: Theme.font.body
                                wrapMode: Text.Wrap
                            }
                        }

                        TextEdit {
                            id: assistantText
                            visible: message.modelData.role === "assistant"
                            width: message.width
                            height: message.modelData.role === "assistant" ? contentHeight : 0
                            text: message.modelData.role === "assistant" ? message.modelData.text : ""
                            textFormat: TextEdit.MarkdownText
                            readOnly: true
                            selectByMouse: true
                            wrapMode: TextEdit.Wrap
                            color: Theme.colors.text
                            font: Theme.font.body
                            activeFocusOnTab: false
                        }
                    }
                }

                Repeater {
                    model: QuickPrompt.activity

                    delegate: Row {
                        required property var modelData
                        width: chatColumn.width
                        spacing: Theme.spacing.xs

                        Text {
                            text: "󰆍"
                            color: Theme.colors.overlay
                            font.family: Theme.iconFamily
                            font.pixelSize: Theme.scaled(11)
                            anchors.verticalCenter: parent.verticalCenter
                        }
                        Text {
                            width: chatColumn.width - Theme.scaled(20)
                            text: (modelData.name ? modelData.name + " · " : "") + (modelData.title || "")
                            color: Theme.colors.overlay
                            font: Theme.font.caption
                            wrapMode: Text.Wrap
                        }
                    }
                }

                Text {
                    width: chatColumn.width
                    visible: root.awaitingText
                    text: "Pensando…"
                    color: Theme.colors.overlay
                    font: Theme.font.caption
                }

                Text {
                    width: chatColumn.width
                    visible: QuickPrompt.messages.length === 0
                    text: "Pregunta a Dory. El hilo continúa con los siguientes mensajes hasta que pulses Nuevo."
                    color: Theme.colors.overlay
                    font: Theme.font.body
                    wrapMode: Text.Wrap
                }
            }
        }

        RowLayout {
            Layout.fillWidth: true
            spacing: Theme.spacing.sm

            ZendaSelect {
                Layout.fillWidth: true
                Layout.minimumWidth: 0
                placeholder: "Modelo"
                options: QuickPrompt.modelLabels
                value: QuickPrompt.selectedModelLabel
                enabled: options.length > 0
                onChosen: label => QuickPrompt.chooseModel(label)
            }
            ZendaSelect {
                visible: QuickPrompt.effortLabels.length > 1
                Layout.preferredWidth: Theme.scaled(120)
                placeholder: "Esfuerzo"
                options: QuickPrompt.effortLabels
                value: QuickPrompt.selectedEffortLabel
                onChosen: label => QuickPrompt.chooseEffort(label)
            }
            ZendaSelect {
                Layout.fillWidth: true
                Layout.minimumWidth: 0
                placeholder: "Proyecto"
                options: QuickPrompt.projectLabels
                value: QuickPrompt.selectedProjectLabel
                onChosen: label => QuickPrompt.chooseProject(label)
            }
        }

        RowLayout {
            Layout.fillWidth: true
            spacing: Theme.spacing.sm

            Text {
                Layout.fillWidth: true
                visible: QuickPrompt.error !== ""
                text: QuickPrompt.error
                color: Theme.colors.error
                font: Theme.font.caption
                elide: Text.ElideRight
            }
            ZendaButton {
                visible: QuickPrompt.streaming
                label: QuickPrompt.stopping ? "Deteniendo…" : "Detener"
                enabled: !QuickPrompt.stopping
                onClicked: QuickPrompt.stop()
            }
            ZendaButton {
                label: "Nuevo"
                onClicked: {
                    QuickPrompt.reset();
                    composer.forceActiveFocus();
                }
            }
            ZendaButton {
                label: "Abrir en Dory"
                enabled: QuickPrompt.threadUrl !== ""
                onClicked: Qt.openUrlExternally(QuickPrompt.threadUrl)
            }
        }

        Rectangle {
            Layout.fillWidth: true
            Layout.preferredHeight: Math.min(Math.max(composerFlick.contentHeight + 2 * Theme.spacing.sm, Theme.scaled(46)), Theme.scaled(110))
            radius: Theme.rounding.control
            color: Theme.colors.surface
            border.width: 1
            border.color: composer.activeFocus ? Theme.colors.focus : Theme.colors.border

            RowLayout {
                anchors.fill: parent
                anchors.margins: Theme.spacing.sm
                spacing: Theme.spacing.sm

                Flickable {
                    id: composerFlick
                    Layout.fillWidth: true
                    Layout.fillHeight: true
                    clip: true
                    contentWidth: width
                    contentHeight: composer.contentHeight
                    boundsBehavior: Flickable.StopAtBounds

                    TextEdit {
                        id: composer
                        width: composerFlick.width
                        height: contentHeight
                        textFormat: TextEdit.PlainText
                        wrapMode: TextEdit.Wrap
                        selectByMouse: true
                        color: Theme.colors.text
                        font: Theme.font.body
                        Keys.onPressed: event => {
                            if (event.key === Qt.Key_Escape) {
                                QuickPrompt.close();
                                event.accepted = true;
                            } else if ((event.key === Qt.Key_Return || event.key === Qt.Key_Enter)
                                    && !(event.modifiers & Qt.ShiftModifier)) {
                                root.submit();
                                event.accepted = true;
                            }
                        }
                    }

                    Text {
                        anchors.fill: parent
                        z: 1
                        visible: composer.text === ""
                        text: "Pregunta a Dory · Enter envía · Shift+Enter salta de línea"
                        color: Theme.colors.overlay
                        font: Theme.font.body
                        elide: Text.ElideRight
                        verticalAlignment: Text.AlignVCenter
                    }
                }

                ZendaIconButton {
                    icon: "󰍬"
                    accessibleLabel: ZendaStt.dictationRequested ? "Terminar el dictado" : "Dictar"
                    active: ZendaStt.dictationRequested
                    onClicked: {
                        ZendaStt.toggle();
                        Qt.callLater(() => composer.forceActiveFocus());
                    }
                }
                ZendaButton {
                    label: "Enviar"
                    primary: true
                    enabled: composer.text.trim() !== "" && !QuickPrompt.streaming
                    onClicked: root.submit()
                }
            }
        }
    }
}
