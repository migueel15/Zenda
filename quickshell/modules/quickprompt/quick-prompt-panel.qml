import QtQuick
import QtQuick.Layouts
import Quickshell
import qs.common
import qs.common.components
import qs.common.components.icons
import qs.services

// Quick prompt for Dory. It opens as a compact composer under the bar. Once a
// message is sent, a toggle unfolds the conversation: the panel grows, the
// composer slides to the bottom and the thread appears above it. The thread,
// catalogs, streaming and IPC live in QuickPrompt.
ZendaPanel {
    id: root

    // Breathing value for the "responding" dots.
    property real pulse: 1
    SequentialAnimation on pulse {
        running: QuickPrompt.streaming && root.open
        loops: Animation.Infinite
        NumberAnimation { to: 0.3; duration: 600; easing.type: Easing.InOutSine }
        NumberAnimation { to: 1; duration: 600; easing.type: Easing.InOutSine }
    }

    // "" (closed), "model" or "project".
    property string picker: ""
    // True while a dictation started or shown here feeds the composer.
    readonly property bool dictating: ZendaStt.dictationRequested
        || ["starting", "listening", "stopping", "delivering"].indexOf(ZendaStt.phase) !== -1
    // While speaking, the transcript is drawn inside the input at the cursor.
    // It is only a preview: the final text is inserted on delivery.
    readonly property bool livePreview: root.open && ZendaStt.transcript !== ""
        && ["starting", "listening", "stopping"].indexOf(ZendaStt.phase) !== -1
    readonly property bool pasteDirect: String(ZendaSettings.values.ZENDA_STT_PASTE_MODE || "paste") !== "clipboard"
    readonly property bool showChat: QuickPrompt.expanded && QuickPrompt.hasConversation
    readonly property bool awaitingText: QuickPrompt.streaming && QuickPrompt.lastReply === ""

    readonly property real maxHeight: Math.max(0, parent.height - Theme.barSize - 20) - 2 * padding
    readonly property real composerHeight: composerCard.implicitHeight
    readonly property real pickerHeight: root.picker === "" ? 0 : pickerBox.implicitHeight + Theme.spacing.sm

    name: "quickprompt"
    padding: Theme.spacing.md
    targetWidth: Math.min(Theme.scaled(680), parent.width - 24)
    // Unfolded, the panel grows with the conversation up to a cap and then
    // scrolls; folded, it is just the composer and an open picker.
    targetHeight: root.showChat
        ? Math.min(root.maxHeight, Theme.scaled(640), Math.max(Theme.scaled(300),
            chatHeader.implicitHeight + chatColumn.implicitHeight + 3 * Theme.spacing.sm
            + root.composerHeight + root.pickerHeight))
        : Math.min(root.maxHeight, root.composerHeight + root.pickerHeight)
    targetX: parent.width / 2 - width / 2

    function prepareOpen() {
        if (!root.open) {
            root.picker = "";
            return;
        }
        if (QuickPrompt.initialText !== "") {
            composer.text = QuickPrompt.initialText;
            composer.cursorPosition = composer.length;
        }
        QuickPrompt.initialText = "";
        root.scrollToEnd();
        Qt.callLater(() => {
            if (root.open) composer.forceActiveFocus();
        });
    }
    onOpenChanged: prepareOpen()
    Component.onCompleted: root.prepareOpen()

    // The IPC can send text while the panel is already open.
    Connections {
        target: QuickPrompt
        function onInitialTextChanged() {
            if (!root.open || QuickPrompt.initialText === "") return;
            composer.text = QuickPrompt.initialText;
            QuickPrompt.initialText = "";
            composer.forceActiveFocus();
        }
        function onMessagesChanged() { if (root.showChat) root.scrollToEnd(); }
        function onActivityChanged() { if (root.showChat) root.scrollToEnd(); }
        function onExpandedChanged() { if (root.showChat) root.scrollToEnd(); }
    }

    // Dictation: the live transcript shows under the text while speaking. In
    // paste mode Zenda pastes the final text into the focused composer; in
    // clipboard mode the panel inserts it itself.
    Connections {
        target: ZendaStt
        function onPhaseChanged() {
            if (!root.open) return;
            if (ZendaStt.phase === "stopping" || ZendaStt.phase === "delivering")
                composer.forceActiveFocus();
            if (ZendaStt.phase === "delivering" && !root.pasteDirect && ZendaStt.transcript.trim() !== "")
                root.insertText(ZendaStt.transcript.trim());
        }
    }

    function insertText(text) {
        const before = composer.text.slice(0, composer.cursorPosition);
        const glue = before !== "" && !/\s$/.test(before) ? " " : "";
        composer.insert(composer.cursorPosition, glue + text);
    }

    function toggleDictation() {
        root.picker = "";
        ZendaStt.toggle();
        composer.forceActiveFocus();
    }

    function submit() {
        const text = composer.text.trim();
        if (text === "" || QuickPrompt.streaming) return;
        if (QuickPrompt.send(text)) {
            composer.text = "";
            root.picker = "";
            composer.forceActiveFocus();
        }
    }

    function togglePicker(name) {
        root.picker = root.picker === name ? "" : name;
        if (root.picker === "model") modelPicker.reset();
        else if (root.picker === "project") projectPicker.reset();
        else composer.forceActiveFocus();
    }

    function closePicker() {
        root.picker = "";
        composer.forceActiveFocus();
    }

    function newConversation() {
        QuickPrompt.reset();
        root.picker = "";
        composer.forceActiveFocus();
    }

    function scrollToEnd() {
        Qt.callLater(() => {
            chat.contentY = Math.max(0, chat.contentHeight - chat.height);
        });
    }

    // Compact toolbar chip: icon, label and a caret, like Dory's composer.
    component Chip: Rectangle {
        id: chip
        property string icon: ""
        property color iconColor: Theme.colors.overlay
        property string label: ""
        property string detail: ""
        property bool active: false
        signal clicked

        implicitHeight: Theme.scaled(30)
        implicitWidth: chipRow.implicitWidth + 2 * Theme.spacing.sm
        radius: Theme.rounding.small
        color: chip.active ? Theme.colors.surfaceVariant
            : chipHover.hovered ? Qt.alpha(Theme.colors.surfaceVariant, 0.7) : "transparent"
        Behavior on color { ColorAnimation { duration: Theme.motion.fast } }

        RowLayout {
            id: chipRow
            anchors.fill: parent
            anchors.leftMargin: Theme.spacing.sm
            anchors.rightMargin: Theme.spacing.sm
            spacing: Theme.spacing.xs

            ZendaIcon {
                visible: chip.icon !== ""
                text: chip.icon
                color: chip.iconColor
                font.pixelSize: Theme.scaled(14)
            }
            Text {
                Layout.fillWidth: true
                Layout.maximumWidth: Theme.scaled(200)
                text: chip.label
                color: Theme.colors.text
                font: Theme.font.caption
                elide: Text.ElideRight
            }
            Text {
                visible: chip.detail !== ""
                text: "· " + chip.detail
                color: Theme.colors.overlay
                font: Theme.font.caption
            }
            ZendaIcon {
                text: chip.active ? "󰅃" : "󰅀"
                color: Theme.colors.overlay
                font.pixelSize: Theme.scaled(12)
            }
        }
        HoverHandler { id: chipHover; cursorShape: Qt.PointingHandCursor }
        TapHandler { onTapped: chip.clicked() }
    }

    // Round action button of the composer (dictation, send, stop).
    component RoundButton: Rectangle {
        id: button
        property string icon: ""
        property color fill: "transparent"
        property color iconColor: Theme.colors.text
        property string tooltip: ""
        signal clicked

        implicitWidth: Theme.scaled(34)
        implicitHeight: Theme.scaled(34)
        radius: Theme.rounding.full
        color: button.fill
        opacity: button.enabled ? 1 : 0.35
        scale: buttonTap.pressed ? Theme.motion.pressScale : 1
        Behavior on color { ColorAnimation { duration: Theme.motion.fast } }
        Behavior on opacity { NumberAnimation { duration: Theme.motion.fast } }
        Behavior on scale { SpringAnimation { spring: Theme.motion.spring + 1; damping: Theme.motion.damping } }
        Accessible.role: Accessible.Button
        Accessible.name: button.tooltip

        Rectangle {
            anchors.fill: parent
            radius: parent.radius
            color: Theme.colors.text
            opacity: buttonHover.hovered && button.enabled ? 0.08 : 0
            Behavior on opacity { NumberAnimation { duration: Theme.motion.fast } }
        }
        ZendaIcon {
            anchors.centerIn: parent
            text: button.icon
            color: button.iconColor
            font.pixelSize: Theme.scaled(16)
        }
        HoverHandler { id: buttonHover; enabled: button.enabled; cursorShape: Qt.PointingHandCursor }
        TapHandler { id: buttonTap; enabled: button.enabled; onTapped: button.clicked() }
    }

    ColumnLayout {
        anchors.fill: parent
        spacing: Theme.spacing.sm

        // ── Conversation, unfolded above the composer ─────────────────────
        ColumnLayout {
            Layout.fillWidth: true
            Layout.fillHeight: true
            visible: root.showChat
            spacing: Theme.spacing.xs

            RowLayout {
                id: chatHeader
                Layout.fillWidth: true
                spacing: Theme.spacing.sm

                Rectangle {
                    width: 7
                    height: 7
                    radius: Theme.rounding.full
                    color: QuickPrompt.streaming ? Theme.colors.primary : QuickPrompt.statusColor
                    opacity: QuickPrompt.streaming ? root.pulse : 1
                }
                Text {
                    Layout.fillWidth: true
                    text: QuickPrompt.streaming ? "Dory está respondiendo…" : "Conversación con Dory"
                    color: Theme.colors.overlay
                    font: Theme.font.caption
                    elide: Text.ElideRight
                }
                RoundButton {
                    implicitWidth: Theme.scaled(28)
                    implicitHeight: Theme.scaled(28)
                    icon: "󰏌"
                    iconColor: Theme.colors.overlay
                    tooltip: "Abrir el hilo en Dory"
                    enabled: QuickPrompt.threadUrl !== ""
                    onClicked: Qt.openUrlExternally(QuickPrompt.threadUrl)
                }
                RoundButton {
                    implicitWidth: Theme.scaled(28)
                    implicitHeight: Theme.scaled(28)
                    icon: "󰐕"
                    iconColor: Theme.colors.overlay
                    tooltip: "Nueva conversación (Ctrl+N)"
                    onClicked: root.newConversation()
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
                    spacing: Theme.spacing.md
                    onHeightChanged: if (root.showChat) root.scrollToEnd()

                    Repeater {
                        model: QuickPrompt.messages

                        delegate: Item {
                            id: message
                            required property var modelData
                            required property int index
                            readonly property bool user: modelData.role === "user"
                            readonly property bool last: index === QuickPrompt.messages.length - 1
                            width: chatColumn.width
                            height: user ? userBubble.height : assistantColumn.implicitHeight

                            Rectangle {
                                id: userBubble
                                visible: message.user
                                anchors.right: parent.right
                                width: Math.min(userText.implicitWidth + 2 * Theme.spacing.md, message.width * 0.8)
                                height: userText.implicitHeight + 2 * Theme.spacing.sm
                                radius: Theme.rounding.large
                                color: Theme.colors.selection

                                Text {
                                    id: userText
                                    anchors.fill: parent
                                    anchors.leftMargin: Theme.spacing.md
                                    anchors.rightMargin: Theme.spacing.md
                                    anchors.topMargin: Theme.spacing.sm
                                    anchors.bottomMargin: Theme.spacing.sm
                                    text: message.modelData.text
                                    color: Theme.colors.text
                                    font: Theme.font.body
                                    wrapMode: Text.Wrap
                                }
                            }

                            Column {
                                id: assistantColumn
                                visible: !message.user
                                width: message.width
                                spacing: Theme.spacing.xs

                                // Tool activity of the turn in progress.
                                Repeater {
                                    model: message.last ? QuickPrompt.activity : []
                                    delegate: Row {
                                        required property var modelData
                                        spacing: Theme.spacing.xs
                                        ZendaIcon {
                                            text: "󰘦"
                                            color: Theme.colors.overlay
                                            font.pixelSize: Theme.scaled(11)
                                            anchors.verticalCenter: parent.verticalCenter
                                        }
                                        Text {
                                            width: assistantColumn.width - Theme.scaled(20)
                                            text: (modelData.name ? modelData.name + " · " : "") + (modelData.title || "")
                                            color: Theme.colors.overlay
                                            font: Theme.font.caption
                                            elide: Text.ElideRight
                                        }
                                    }
                                }

                                TextEdit {
                                    visible: text !== ""
                                    width: parent.width
                                    text: message.user ? "" : message.modelData.text
                                    textFormat: TextEdit.MarkdownText
                                    readOnly: true
                                    selectByMouse: true
                                    wrapMode: TextEdit.Wrap
                                    color: Theme.colors.text
                                    font: Theme.font.body
                                    activeFocusOnTab: false
                                }

                                Text {
                                    visible: message.last && root.awaitingText
                                    text: "Pensando…"
                                    color: Theme.colors.overlay
                                    font: Theme.font.caption
                                }
                            }
                        }
                    }
                }
            }
        }

        // ── Composer ──────────────────────────────────────────────────────
        Rectangle {
            id: composerCard
            Layout.fillWidth: true
            Layout.preferredHeight: implicitHeight
            implicitHeight: composerColumn.implicitHeight + 2 * Theme.spacing.md
            radius: Theme.rounding.large
            color: Theme.colors.surface
            border.width: 1
            border.color: root.dictating ? Qt.alpha(Theme.colors.error, 0.55)
                : composer.activeFocus ? Qt.alpha(Theme.colors.focus, 0.6) : Theme.colors.border
            Behavior on border.color { ColorAnimation { duration: Theme.motion.normal } }

            ColumnLayout {
                id: composerColumn
                anchors.fill: parent
                anchors.margins: Theme.spacing.md
                spacing: Theme.spacing.sm

                // Setup notice
                RowLayout {
                    Layout.fillWidth: true
                    visible: QuickPrompt.statusNotice !== ""
                    spacing: Theme.spacing.sm
                    ZendaIcon {
                        text: "󰀦"
                        color: Theme.colors.warning
                    }
                    Text {
                        Layout.fillWidth: true
                        text: QuickPrompt.statusNotice
                        color: Theme.colors.textMuted
                        font: Theme.font.caption
                        wrapMode: Text.Wrap
                    }
                    Text {
                        text: "Ajustes"
                        color: Theme.colors.primary
                        font: Theme.font.caption
                        HoverHandler { cursorShape: Qt.PointingHandCursor }
                        TapHandler { onTapped: ZendaSettings.openSection("Dory") }
                    }
                }

                // Folded reply: one line that unfolds the conversation.
                Rectangle {
                    Layout.fillWidth: true
                    visible: QuickPrompt.hasConversation && !QuickPrompt.expanded
                    implicitHeight: Theme.scaled(30)
                    radius: Theme.rounding.small
                    color: previewHover.hovered ? Theme.colors.surfaceVariant : Theme.colors.surfaceRaised
                    Behavior on color { ColorAnimation { duration: Theme.motion.fast } }

                    RowLayout {
                        anchors.fill: parent
                        anchors.leftMargin: Theme.spacing.sm
                        anchors.rightMargin: Theme.spacing.sm
                        spacing: Theme.spacing.sm
                        Rectangle {
                            width: 6
                            height: 6
                            radius: Theme.rounding.full
                            color: QuickPrompt.streaming ? Theme.colors.primary
                                : QuickPrompt.error !== "" ? Theme.colors.error : Theme.colors.success
                            opacity: QuickPrompt.streaming ? root.pulse : 1
                        }
                        Text {
                            Layout.fillWidth: true
                            text: QuickPrompt.error !== "" ? QuickPrompt.error
                                : root.awaitingText ? "Dory está pensando…"
                                : QuickPrompt.lastReply.replace(/\s+/g, " ").trim()
                            color: QuickPrompt.error !== "" ? Theme.colors.error : Theme.colors.textMuted
                            font: Theme.font.caption
                            elide: Text.ElideRight
                        }
                        Text {
                            text: "Ver conversación"
                            color: Theme.colors.primary
                            font: Theme.font.caption
                        }
                    }
                    HoverHandler { id: previewHover; cursorShape: Qt.PointingHandCursor }
                    TapHandler { onTapped: QuickPrompt.expanded = true }
                }

                // Input
                Flickable {
                    id: composerFlick
                    Layout.fillWidth: true
                    Layout.preferredHeight: Math.min(Math.max(composerFlick.contentHeight, Theme.scaled(24)), Theme.scaled(140))
                    clip: true
                    contentWidth: width
                    contentHeight: root.livePreview ? Math.max(composer.contentHeight, livePreviewText.contentHeight) : composer.contentHeight
                    onContentHeightChanged: if (root.livePreview) contentY = Math.max(0, contentHeight - height)
                    boundsBehavior: Flickable.StopAtBounds

                    function ensureVisible(rect) {
                        if (contentY >= rect.y) contentY = rect.y;
                        else if (contentY + height <= rect.y + rect.height) contentY = rect.y + rect.height - height;
                    }

                    TextEdit {
                        id: composer
                        width: composerFlick.width
                        height: Math.max(contentHeight, composerFlick.height)
                        textFormat: TextEdit.PlainText
                        wrapMode: TextEdit.Wrap
                        selectByMouse: true
                        color: root.livePreview ? "transparent" : Theme.colors.text
                        selectionColor: Theme.colors.selection
                        font.family: Theme.font.body.family
                        font.pixelSize: Theme.scaled(15)
                        onCursorRectangleChanged: composerFlick.ensureVisible(cursorRectangle)
                        Keys.onPressed: event => {
                            const ctrl = event.modifiers & Qt.ControlModifier;
                            if (event.key === Qt.Key_Escape) {
                                if (root.picker !== "") root.closePicker();
                                else QuickPrompt.close();
                                event.accepted = true;
                            } else if ((event.key === Qt.Key_Return || event.key === Qt.Key_Enter)
                                    && !(event.modifiers & Qt.ShiftModifier)) {
                                root.submit();
                                event.accepted = true;
                            } else if (ctrl && event.key === Qt.Key_M) {
                                root.togglePicker("model");
                                event.accepted = true;
                            } else if (ctrl && event.key === Qt.Key_P) {
                                root.togglePicker("project");
                                event.accepted = true;
                            } else if (ctrl && event.key === Qt.Key_D) {
                                root.toggleDictation();
                                event.accepted = true;
                            } else if (ctrl && event.key === Qt.Key_N) {
                                root.newConversation();
                                event.accepted = true;
                            } else if (ctrl && event.key === Qt.Key_E && QuickPrompt.hasConversation) {
                                QuickPrompt.expanded = !QuickPrompt.expanded;
                                event.accepted = true;
                            }
                        }
                    }

                    Text {
                        anchors.left: parent.left
                        anchors.right: parent.right
                        anchors.top: parent.top
                        visible: composer.text === "" && !root.livePreview
                        text: root.dictating ? (ZendaStt.phase === "listening" ? "Escuchando…" : "Preparando el micrófono…")
                            : QuickPrompt.hasConversation ? "Responde a Dory…" : "Pregunta a Dory…"
                        color: Theme.colors.overlay
                        font: composer.font
                        elide: Text.ElideRight
                    }

                    // Text before the cursor, the transcript (stable part in
                    // full color, the rest dimmed) and the text after it.
                    Text {
                        id: livePreviewText
                        width: composerFlick.width
                        visible: root.livePreview
                        textFormat: Text.StyledText
                        wrapMode: Text.Wrap
                        color: Theme.colors.text
                        font: composer.font
                        text: {
                            if (!root.livePreview) return "";
                            const escape = value => value.replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/\n/g, "<br>");
                            const before = composer.text.slice(0, composer.cursorPosition);
                            const after = composer.text.slice(composer.cursorPosition);
                            const glue = before !== "" && !/\s$/.test(before) ? " " : "";
                            const full = ZendaStt.transcript;
                            const stable = full.startsWith(ZendaStt.stableTranscript) ? ZendaStt.stableTranscript : "";
                            return escape(before) + glue
                                + "<font color=\"" + Theme.colors.text + "\">" + escape(stable) + "</font>"
                                + "<font color=\"" + Theme.colors.overlay + "\">" + escape(full.slice(stable.length)) + "</font>"
                                + escape(after);
                        }
                    }
                }

                // Toolbar
                RowLayout {
                    Layout.fillWidth: true
                    spacing: Theme.spacing.xs

                    Chip {
                        Layout.minimumWidth: 0
                        icon: "󰚩"
                        iconColor: Theme.colors.primary
                        label: QuickPrompt.selectedModelName || (QuickPrompt.modelsLoaded ? "Elegir modelo" : "Cargando…")
                        detail: QuickPrompt.effort !== "" ? QuickPrompt.effortLabel(QuickPrompt.effort) : ""
                        active: root.picker === "model"
                        enabled: QuickPrompt.modelEntries.length > 0
                        onClicked: root.togglePicker("model")
                    }
                    Chip {
                        Layout.minimumWidth: 0
                        icon: QuickPrompt.projectId === "" ? "󰉖" : "󰉋"
                        label: QuickPrompt.selectedProjectLabel
                        active: root.picker === "project"
                        onClicked: root.togglePicker("project")
                    }

                    Item { Layout.fillWidth: true }

                    Text {
                        visible: QuickPrompt.error !== "" && !QuickPrompt.hasConversation
                        Layout.maximumWidth: Theme.scaled(220)
                        text: QuickPrompt.error
                        color: Theme.colors.error
                        font: Theme.font.caption
                        elide: Text.ElideRight
                    }

                    RoundButton {
                        visible: QuickPrompt.hasConversation
                        icon: QuickPrompt.expanded ? "󰅃" : "󰅀"
                        iconColor: Theme.colors.overlay
                        tooltip: QuickPrompt.expanded ? "Plegar la conversación (Ctrl+E)" : "Ver la conversación (Ctrl+E)"
                        onClicked: QuickPrompt.expanded = !QuickPrompt.expanded
                    }
                    RoundButton {
                        id: micButton
                        icon: root.dictating ? "" : "󰍬"
                        fill: root.dictating ? Qt.alpha(Theme.colors.error, 0.18) : "transparent"
                        iconColor: Theme.colors.overlay
                        tooltip: root.dictating ? "Terminar el dictado (Ctrl+D)" : "Dictar (Ctrl+D)"
                        onClicked: root.toggleDictation()

                        // Voice bars: they move with the microphone level and
                        // rest low while preparing or in silence.
                        Row {
                            anchors.centerIn: parent
                            spacing: 2
                            visible: root.dictating
                            Repeater {
                                model: 4
                                delegate: Rectangle {
                                    required property int index
                                    readonly property bool live: ZendaStt.phase === "listening" && ZendaStt.audioActive
                                    anchors.verticalCenter: parent.verticalCenter
                                    width: 3
                                    radius: 1.5
                                    color: Theme.colors.error
                                    opacity: ZendaStt.phase === "listening" ? 1 : 0.5
                                    height: live ? 5 + 11 * Math.abs(Math.sin((voiceTimer.tick + index * 1.7) / 1.6)) : 4
                                    Behavior on height { NumberAnimation { duration: 110; easing.type: Easing.OutCubic } }
                                }
                            }
                        }
                        Timer {
                            id: voiceTimer
                            property int tick: 0
                            interval: 110
                            repeat: true
                            running: root.dictating && root.open
                            onTriggered: tick++
                        }
                    }
                    RoundButton {
                        readonly property bool stopMode: QuickPrompt.streaming
                        icon: stopMode ? "󰓛" : "󰁝"
                        fill: stopMode ? Qt.alpha(Theme.colors.error, 0.2) : Theme.colors.primary
                        iconColor: stopMode ? Theme.colors.error : Theme.colors.base
                        tooltip: stopMode ? "Detener la respuesta" : "Enviar (Enter)"
                        enabled: stopMode ? !QuickPrompt.stopping : composer.text.trim() !== ""
                        onClicked: stopMode ? QuickPrompt.stop() : root.submit()
                    }
                }
            }
        }

        // ── Pickers, unfolded under the composer ──────────────────────────
        Item {
            id: pickerBox
            Layout.fillWidth: true
            Layout.preferredHeight: root.picker === "" ? 0 : implicitHeight
            visible: root.picker !== ""
            implicitHeight: root.picker === "model" ? modelPicker.implicitHeight : projectPicker.implicitHeight

            QuickPromptModelPicker {
                id: modelPicker
                anchors.fill: parent
                visible: root.picker === "model"
                onClosed: root.closePicker()
            }

            // Project picker: "Sin proyecto" first, then Dory's projects.
            Rectangle {
                id: projectPicker
                anchors.fill: parent
                visible: root.picker === "project"
                implicitHeight: Math.min(Theme.scaled(260), projectSearch.height + projectList.contentHeight + 2 * Theme.spacing.xs + 2)
                radius: Theme.rounding.control
                color: Theme.colors.surface
                border.width: 1
                border.color: Theme.colors.border

                property string query: ""
                property int highlight: 0
                readonly property var entries: QuickPrompt.projectEntries.filter(entry =>
                    entry.label.toLowerCase().indexOf(projectPicker.query.trim().toLowerCase()) !== -1)

                function reset() {
                    projectInput.text = "";
                    projectPicker.highlight = 0;
                    Qt.callLater(() => projectInput.forceActiveFocus());
                }
                function choose(entry) {
                    QuickPrompt.chooseProjectId(entry.value);
                    root.closePicker();
                }

                RowLayout {
                    id: projectSearch
                    anchors.left: parent.left
                    anchors.right: parent.right
                    anchors.top: parent.top
                    anchors.leftMargin: Theme.spacing.md
                    anchors.rightMargin: Theme.spacing.md
                    height: Theme.scaled(40)
                    spacing: Theme.spacing.sm
                    ZendaIcon {
                        text: "󰍉"
                        color: Theme.colors.overlay
                    }
                    TextInput {
                        id: projectInput
                        Layout.fillWidth: true
                        color: Theme.colors.text
                        font: Theme.font.body
                        clip: true
                        onTextChanged: {
                            projectPicker.query = text;
                            projectPicker.highlight = 0;
                        }
                        Keys.onPressed: event => {
                            const count = projectPicker.entries.length;
                            if (event.key === Qt.Key_Escape) {
                                root.closePicker();
                                event.accepted = true;
                            } else if (event.key === Qt.Key_Down && count > 0) {
                                projectPicker.highlight = Math.min(count - 1, projectPicker.highlight + 1);
                                event.accepted = true;
                            } else if (event.key === Qt.Key_Up) {
                                projectPicker.highlight = Math.max(0, projectPicker.highlight - 1);
                                event.accepted = true;
                            } else if ((event.key === Qt.Key_Return || event.key === Qt.Key_Enter) && count > 0) {
                                projectPicker.choose(projectPicker.entries[projectPicker.highlight]);
                                event.accepted = true;
                            }
                        }
                        Text {
                            anchors.fill: parent
                            visible: projectInput.text === ""
                            text: "Buscar proyectos…"
                            color: Theme.colors.overlay
                            font: Theme.font.body
                        }
                    }
                }
                Rectangle {
                    id: projectDivider
                    anchors.top: projectSearch.bottom
                    anchors.left: parent.left
                    anchors.right: parent.right
                    height: 1
                    color: Theme.colors.border
                }
                ListView {
                    id: projectList
                    anchors.top: projectDivider.bottom
                    anchors.left: parent.left
                    anchors.right: parent.right
                    anchors.bottom: parent.bottom
                    anchors.margins: Theme.spacing.xs
                    clip: true
                    spacing: Theme.spacing.xxs
                    model: projectPicker.entries
                    delegate: Rectangle {
                        id: projectRow
                        required property var modelData
                        required property int index
                        readonly property bool selected: modelData.value === QuickPrompt.projectId
                        width: ListView.view.width
                        height: Theme.scaled(32)
                        radius: Theme.rounding.small
                        color: projectRow.selected ? Qt.alpha(Theme.colors.primary, 0.16)
                            : (projectHover.hovered || index === projectPicker.highlight) ? Theme.colors.surfaceVariant : "transparent"
                        RowLayout {
                            anchors.fill: parent
                            anchors.leftMargin: Theme.spacing.sm
                            anchors.rightMargin: Theme.spacing.sm
                            spacing: Theme.spacing.sm
                            ZendaIcon {
                                text: projectRow.modelData.value === "" ? "󰉖" : "󰉋"
                                color: Theme.colors.overlay
                            }
                            Text {
                                Layout.fillWidth: true
                                text: projectRow.modelData.label
                                color: Theme.colors.text
                                font: Theme.font.body
                                elide: Text.ElideRight
                            }
                            ZendaIcon {
                                visible: projectRow.selected
                                text: "󰄬"
                                color: Theme.colors.primary
                            }
                        }
                        HoverHandler { id: projectHover; cursorShape: Qt.PointingHandCursor }
                        TapHandler { onTapped: projectPicker.choose(projectRow.modelData) }
                    }
                }
            }
        }
    }
}
