import QtQuick
import QtQuick.Layouts
import qs.common
import qs.common.components.icons
import qs.services

// Model and reasoning picker, after Dory's composer: a search box over three
// columns (providers, their models and the reasoning levels of the model in
// focus). Typing searches every provider; Enter picks the highlighted model.
Rectangle {
    id: root

    signal closed

    property string providerFilter: ""
    property string search: ""
    property int highlight: -1
    property var focusModel: null

    readonly property string activeProvider: root.providerFilter !== "" ? root.providerFilter
        : QuickPrompt.provider !== "" ? QuickPrompt.provider
        : (QuickPrompt.models[0]?.provider ?? "")
    readonly property var visibleModels: {
        const query = root.search.trim().toLowerCase();
        return QuickPrompt.modelEntries.filter(entry => query === ""
            ? entry.provider === root.activeProvider
            : [entry.name, entry.slug, entry.providerName].some(value => String(value).toLowerCase().indexOf(query) !== -1));
    }
    readonly property var effortModel: root.focusModel && root.visibleModels.some(entry => entry.provider === root.focusModel.provider && entry.slug === root.focusModel.slug)
        ? root.focusModel : null

    function reset() {
        root.providerFilter = "";
        root.search = "";
        root.highlight = -1;
        root.focusModel = QuickPrompt.currentModel;
        searchInput.text = "";
        Qt.callLater(() => {
            searchInput.forceActiveFocus();
            const index = root.visibleModels.findIndex(entry => root.isSelected(entry));
            if (index >= 0) modelList.positionViewAtIndex(index, ListView.Center);
        });
    }

    function isSelected(entry) {
        return entry.provider === QuickPrompt.provider && entry.slug === QuickPrompt.model;
    }

    // A model without reasoning levels closes the picker; otherwise its levels
    // stay open so the user can refine the choice.
    function pick(entry, closeAfter) {
        const keep = root.isSelected(entry) ? QuickPrompt.effort : "";
        QuickPrompt.chooseModelEntry(entry.provider, entry.slug, keep);
        root.focusModel = entry;
        if (closeAfter || entry.efforts.length === 0) root.closed();
    }

    function pickEffort(value) {
        if (!root.effortModel) return;
        QuickPrompt.chooseModelEntry(root.effortModel.provider, root.effortModel.slug, value);
        root.closed();
    }

    function providerMark(provider, label) {
        const marks = { claude: "Cl", codex: "Cx", opencode: "Oc", antigravity: "Ag" };
        if (marks[provider]) return marks[provider];
        const name = String(label || provider);
        return name.charAt(0).toUpperCase() + name.charAt(1).toLowerCase();
    }

    function providerColor(provider) {
        switch (provider) {
        case "claude": return Theme.colors.warning;
        case "codex": return Theme.colors.success;
        case "opencode": return Theme.colors.info;
        default: return Theme.colors.primary;
        }
    }

    component Monogram: Rectangle {
        property string provider: ""
        property string label: ""
        property real size: Theme.scaled(22)
        width: size
        height: size
        radius: Theme.rounding.small
        color: Qt.alpha(root.providerColor(provider), 0.18)
        Text {
            anchors.centerIn: parent
            text: root.providerMark(parent.provider, parent.label)
            color: root.providerColor(parent.provider)
            font.family: Theme.font.label.family
            font.pixelSize: Math.round(parent.size * 0.42)
            font.weight: Font.DemiBold
        }
    }

    component PickerRow: Rectangle {
        id: row
        property bool selected: false
        property bool highlighted: false
        signal activated
        height: Theme.scaled(32)
        radius: Theme.rounding.small
        color: row.selected ? Qt.alpha(Theme.colors.primary, 0.16)
            : (rowHover.hovered || row.highlighted) ? Theme.colors.surfaceVariant : "transparent"
        border.width: row.highlighted ? 1 : 0
        border.color: Qt.alpha(Theme.colors.primary, 0.5)
        Behavior on color { ColorAnimation { duration: Theme.motion.fast } }
        HoverHandler { id: rowHover; cursorShape: Qt.PointingHandCursor }
        TapHandler { onTapped: row.activated() }
    }

    implicitHeight: Theme.scaled(300)
    radius: Theme.rounding.control
    color: Theme.colors.surface
    border.width: 1
    border.color: Theme.colors.border

    ColumnLayout {
        anchors.fill: parent
        anchors.margins: 1
        spacing: 0

        RowLayout {
            Layout.fillWidth: true
            Layout.preferredHeight: Theme.scaled(40)
            Layout.leftMargin: Theme.spacing.md
            Layout.rightMargin: Theme.spacing.md
            spacing: Theme.spacing.sm

            ZendaIcon {
                text: "󰍉"
                color: Theme.colors.overlay
            }
            TextInput {
                id: searchInput
                Layout.fillWidth: true
                color: Theme.colors.text
                font: Theme.font.body
                selectByMouse: true
                clip: true
                onTextChanged: {
                    root.search = text;
                    root.highlight = text.trim() === "" ? -1 : 0;
                }
                Keys.onPressed: event => {
                    const count = root.visibleModels.length;
                    if (event.key === Qt.Key_Escape) {
                        root.closed();
                        event.accepted = true;
                    } else if (event.key === Qt.Key_Down && count > 0) {
                        root.highlight = Math.min(count - 1, root.highlight + 1);
                        modelList.positionViewAtIndex(root.highlight, ListView.Contain);
                        event.accepted = true;
                    } else if (event.key === Qt.Key_Up && count > 0) {
                        root.highlight = root.highlight <= 0 ? 0 : root.highlight - 1;
                        modelList.positionViewAtIndex(root.highlight, ListView.Contain);
                        event.accepted = true;
                    } else if ((event.key === Qt.Key_Return || event.key === Qt.Key_Enter) && root.highlight >= 0 && root.highlight < count) {
                        root.pick(root.visibleModels[root.highlight], !(event.modifiers & Qt.ShiftModifier));
                        event.accepted = true;
                    }
                }

                Text {
                    anchors.fill: parent
                    visible: searchInput.text === ""
                    text: "Buscar modelos…  ↑↓ para moverte, Enter para elegir"
                    color: Theme.colors.overlay
                    font: Theme.font.body
                    elide: Text.ElideRight
                }
            }
        }

        Rectangle {
            Layout.fillWidth: true
            Layout.preferredHeight: 1
            color: Theme.colors.border
        }

        RowLayout {
            Layout.fillWidth: true
            Layout.fillHeight: true
            spacing: 0

            // Providers
            ListView {
                Layout.preferredWidth: Theme.scaled(48)
                Layout.fillHeight: true
                Layout.margins: Theme.spacing.xs
                clip: true
                spacing: Theme.spacing.xxs
                model: QuickPrompt.models
                delegate: Rectangle {
                    id: providerItem
                    required property var modelData
                    readonly property bool current: root.search.trim() === "" && modelData.provider === root.activeProvider
                    width: ListView.view.width
                    height: width
                    radius: Theme.rounding.normal
                    color: providerItem.current ? Theme.colors.surfaceVariant
                        : providerHover.hovered ? Qt.alpha(Theme.colors.surfaceVariant, 0.6) : "transparent"
                    Behavior on color { ColorAnimation { duration: Theme.motion.fast } }

                    Monogram {
                        anchors.centerIn: parent
                        provider: providerItem.modelData.provider
                        label: providerItem.modelData.name
                        size: Theme.scaled(26)
                    }
                    HoverHandler { id: providerHover; cursorShape: Qt.PointingHandCursor }
                    TapHandler {
                        onTapped: {
                            root.providerFilter = providerItem.modelData.provider;
                            searchInput.text = "";
                            searchInput.forceActiveFocus();
                        }
                    }
                }
            }

            Rectangle {
                Layout.fillHeight: true
                Layout.preferredWidth: 1
                color: Theme.colors.border
            }

            // Models
            ColumnLayout {
                Layout.fillWidth: true
                Layout.fillHeight: true
                Layout.margins: Theme.spacing.xs
                spacing: Theme.spacing.xxs

                Text {
                    Layout.fillWidth: true
                    Layout.leftMargin: Theme.spacing.sm
                    Layout.topMargin: Theme.spacing.xxs
                    text: root.search.trim() === ""
                        ? (QuickPrompt.models.find(entry => entry.provider === root.activeProvider)?.name ?? "")
                        : root.visibleModels.length + " resultados"
                    color: Theme.colors.overlay
                    font: Theme.font.caption
                }

                ListView {
                    id: modelList
                    Layout.fillWidth: true
                    Layout.fillHeight: true
                    clip: true
                    spacing: Theme.spacing.xxs
                    model: root.visibleModels
                    boundsBehavior: Flickable.StopAtBounds
                    delegate: PickerRow {
                        id: modelRow
                        required property var modelData
                        required property int index
                        width: ListView.view.width
                        selected: root.isSelected(modelData)
                        highlighted: index === root.highlight
                        onActivated: root.pick(modelData, false)

                        RowLayout {
                            anchors.fill: parent
                            anchors.leftMargin: Theme.spacing.sm
                            anchors.rightMargin: Theme.spacing.sm
                            spacing: Theme.spacing.sm

                            Monogram {
                                visible: root.search.trim() !== ""
                                provider: modelRow.modelData.provider
                                label: modelRow.modelData.providerName
                                size: Theme.scaled(18)
                            }
                            Text {
                                Layout.fillWidth: true
                                text: modelRow.modelData.name
                                color: modelRow.selected ? Theme.colors.white : Theme.colors.text
                                font.family: Theme.font.body.family
                                font.pixelSize: Theme.font.body.pixelSize
                                font.weight: modelRow.selected ? Font.Medium : Font.Normal
                                elide: Text.ElideRight
                            }
                            ZendaIcon {
                                visible: modelRow.selected
                                text: "󰄬"
                                color: Theme.colors.primary
                            }
                        }
                    }

                    Text {
                        anchors.centerIn: parent
                        visible: root.visibleModels.length === 0
                        text: root.search.trim() !== "" ? "Sin resultados" : "Sin modelos disponibles"
                        color: Theme.colors.overlay
                        font: Theme.font.body
                    }
                }
            }

            Rectangle {
                visible: root.effortModel !== null
                Layout.fillHeight: true
                Layout.preferredWidth: 1
                color: Theme.colors.border
            }

            // Reasoning levels of the model in focus
            ColumnLayout {
                visible: root.effortModel !== null && root.effortModel.efforts.length > 0
                Layout.fillWidth: false
                Layout.preferredWidth: Theme.scaled(124)
                Layout.maximumWidth: Theme.scaled(124)
                Layout.fillHeight: true
                Layout.margins: Theme.spacing.xs
                spacing: Theme.spacing.xxs

                Text {
                    Layout.leftMargin: Theme.spacing.sm
                    Layout.topMargin: Theme.spacing.xxs
                    text: "Razonamiento"
                    color: Theme.colors.overlay
                    font: Theme.font.caption
                }

                Repeater {
                    model: root.effortModel ? [""].concat(root.effortModel.efforts) : []
                    delegate: PickerRow {
                        id: effortRow
                        required property var modelData
                        readonly property bool focusedIsSelected: root.effortModel && root.isSelected(root.effortModel)
                        Layout.fillWidth: true
                        selected: focusedIsSelected && QuickPrompt.effort === modelData
                        onActivated: root.pickEffort(modelData)

                        Text {
                            anchors.fill: parent
                            anchors.leftMargin: Theme.spacing.sm
                            anchors.rightMargin: Theme.spacing.sm
                            verticalAlignment: Text.AlignVCenter
                            text: effortRow.modelData === "" ? "Por defecto" : QuickPrompt.effortLabel(effortRow.modelData)
                            color: effortRow.selected ? Theme.colors.white : Theme.colors.text
                            font: Theme.font.body
                            elide: Text.ElideRight
                        }
                    }
                }

                Item { Layout.fillHeight: true }
            }
        }
    }
}
