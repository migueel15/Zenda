import QtQuick
import QtQuick.Layouts
import Quickshell
import Quickshell.Hyprland

import qs.common
import qs.common.components.icons
import qs.common.components.controls
import qs.common.components.barextension as BarComponents
import qs.services

// Dory agent in the bar. It appears while a quick prompt reply runs with the
// panel closed: the agent breathes while it works. When the reply ends, the
// bar of the focused monitor unfolds a card with the start of the answer, and
// the agent keeps a dot until the reply is seen. Clicking opens the panel with
// the conversation; hovering unfolds the card again.
Item {
    id: root

    property string screenName: ""
    property bool expanded: false

    readonly property bool working: QuickPrompt.streaming && !QuickPrompt.open
    readonly property bool failed: QuickPrompt.unseen && QuickPrompt.unseenStatus === "failed"
    readonly property color stateColor: root.working ? Theme.colors.primary
        : root.failed ? Theme.colors.error : Theme.colors.success
    readonly property int buttonSize: 24
    readonly property bool onFocusedMonitor: Hyprland.focusedMonitor?.name === root.screenName

    visible: QuickPrompt.noticeVisible
    implicitHeight: buttonSize
    implicitWidth: pill.width

    onVisibleChanged: if (!visible) root.expanded = false

    Connections {
        target: QuickPrompt
        function onReplyFinished() {
            if (root.onFocusedMonitor) root.expanded = true;
        }
    }

    // Nerd Font glyphs are wider than their advance, so centering the text box
    // leaves them off center. The glyph is placed by its drawn bounds.
    component AgentGlyph: Item {
        id: glyphBox
        property color color: Theme.colors.text
        property real pixelSize: Theme.scaled(14)

        Text {
            id: glyph
            text: "󰚩"
            color: glyphBox.color
            font.family: Theme.iconFamily
            font.pixelSize: glyphBox.pixelSize
            x: Math.round((glyphBox.width - ink.tightBoundingRect.width) / 2 - ink.tightBoundingRect.x)
            y: Math.round((glyphBox.height - ink.tightBoundingRect.height) / 2 - ink.tightBoundingRect.y - baselineOffset)
        }
        TextMetrics {
            id: ink
            font: glyph.font
            text: glyph.text
        }
    }

    function itemXInWindow(item, windowContentItem) {
        let x = 0;
        let current = item;
        while (current && current !== windowContentItem) {
            x += current.x;
            current = current.parent;
        }
        return current === windowContentItem ? x : 0;
    }

    function open() {
        root.expanded = false;
        QuickPrompt.showReply(root.screenName);
    }

    Rectangle {
        id: pill

        height: root.buttonSize
        width: pillHover.hovered ? root.buttonSize + label.implicitWidth + Theme.spacing.sm : root.buttonSize
        radius: Theme.rounding.full
        color: Qt.alpha(root.stateColor, 0.16)
        clip: true
        Behavior on width { NumberAnimation { duration: Theme.motion.normal; easing.type: Easing.OutCubic } }
        Behavior on color { ColorAnimation { duration: Theme.motion.normal } }

        ZendaStateLayer { hovered: pillHover.hovered; pressed: pillTap.pressed }

        // Breathing halo while the agent works.
        Rectangle {
            id: halo
            x: 0
            width: root.buttonSize
            height: root.buttonSize
            radius: width / 2
            color: "transparent"
            border.width: 1.5
            border.color: Theme.colors.primary
            visible: root.working
            SequentialAnimation on opacity {
                running: root.working
                loops: Animation.Infinite
                NumberAnimation { from: 0.9; to: 0.15; duration: 900; easing.type: Easing.InOutSine }
                NumberAnimation { from: 0.15; to: 0.9; duration: 900; easing.type: Easing.InOutSine }
            }
        }

        AgentGlyph {
            x: 0
            width: root.buttonSize
            height: root.buttonSize
            color: root.stateColor
        }

        // Unseen dot.
        Rectangle {
            visible: QuickPrompt.unseen
            x: root.buttonSize - width - 1
            y: 1
            width: 7
            height: 7
            radius: 3.5
            color: root.stateColor
            border.width: 1.5
            border.color: Theme.colors.background
        }

        Text {
            id: label
            x: root.buttonSize
            anchors.verticalCenter: parent.verticalCenter
            text: root.working ? "Dory está trabajando…"
                : root.failed ? "Dory no pudo terminar" : "Respuesta lista"
            color: Theme.colors.text
            font: Theme.font.caption
            opacity: pillHover.hovered ? 1 : 0
            Behavior on opacity { NumberAnimation { duration: Theme.motion.fast } }
        }

        HoverHandler {
            id: pillHover
            cursorShape: Qt.PointingHandCursor
            onHoveredChanged: if (hovered && QuickPrompt.unseen) root.expanded = true
        }
        TapHandler {
            id: pillTap
            onTapped: root.open()
        }
    }

    LazyLoader {
        active: root.expanded || (item?.visible ?? false)

        PopupWindow {
            id: card

            anchor.window: root.QsWindow.window
            anchor.rect.x: {
                const window = root.QsWindow.window;
                if (!window) return 0;
                return root.itemXInWindow(root, window.contentItem) + root.width / 2 - card.implicitWidth / 2;
            }
            anchor.rect.y: Theme.barSize
            anchor.rect.width: 1
            anchor.rect.height: 1

            implicitWidth: Theme.scaled(360)
            implicitHeight: Math.max(1, cardContent.expandedHeight, cardContent.height) + cardContent.shadowSpace
            mask: Region { item: cardContent }
            visible: root.expanded || cardContent.height > 0.01
            color: "transparent"

            BarComponents.BarExtension {
                id: cardContent
                y: -collapseLift
                width: card.width
                expanded: root.expanded
                expandedHeight: cardColumn.implicitHeight + 2 * Theme.spacing.md
                conflictGroup: "dory-agent"
                autoHideStartsOnExpand: true
                autoHideDelay: 8000
                autoHidePaused: cardHover.hovered || pillHover.hovered
                onCloseRequested: root.expanded = false

                HoverHandler { id: cardHover }

                ColumnLayout {
                    id: cardColumn
                    anchors.left: parent.left
                    anchors.right: parent.right
                    anchors.top: parent.top
                    anchors.leftMargin: Theme.spacing.lg
                    anchors.rightMargin: Theme.spacing.lg
                    anchors.topMargin: Theme.spacing.md
                    spacing: Theme.spacing.sm

                    RowLayout {
                        Layout.fillWidth: true
                        spacing: Theme.spacing.sm

                        Rectangle {
                            width: Theme.scaled(30)
                            height: Theme.scaled(30)
                            radius: width / 2
                            color: Qt.alpha(root.stateColor, 0.18)
                            AgentGlyph {
                                anchors.fill: parent
                                color: root.stateColor
                                pixelSize: Theme.scaled(16)
                            }
                        }
                        ColumnLayout {
                            Layout.fillWidth: true
                            spacing: 0
                            Text {
                                Layout.fillWidth: true
                                text: root.working ? "Dory está trabajando"
                                    : root.failed ? "Dory no pudo terminar" : "Dory ha terminado"
                                color: Theme.colors.text
                                font: Theme.font.label
                                elide: Text.ElideRight
                            }
                            Text {
                                Layout.fillWidth: true
                                text: QuickPrompt.selectedModelName
                                color: Theme.colors.overlay
                                font: Theme.font.caption
                                elide: Text.ElideRight
                            }
                        }
                        ZendaIconButton {
                            icon: "󰅖"
                            size: Theme.scaled(26)
                            accessibleLabel: "Descartar el aviso"
                            onClicked: {
                                root.expanded = false;
                                QuickPrompt.dismissReply();
                            }
                        }
                    }

                    Text {
                        Layout.fillWidth: true
                        visible: text !== ""
                        text: QuickPrompt.error !== "" && root.failed ? QuickPrompt.error
                            : QuickPrompt.plainPreview(QuickPrompt.lastReply, 220)
                        color: Theme.colors.textMuted
                        font: Theme.font.body
                        wrapMode: Text.Wrap
                        maximumLineCount: 3
                        elide: Text.ElideRight
                        lineHeight: 1.15
                    }

                    RowLayout {
                        Layout.fillWidth: true
                        Layout.bottomMargin: Theme.spacing.xs
                        spacing: Theme.spacing.sm

                        Item { Layout.fillWidth: true }
                        ZendaButton {
                            label: "Abrir en Dory"
                            visible: QuickPrompt.threadUrl !== ""
                            onClicked: {
                                root.expanded = false;
                                QuickPrompt.dismissReply();
                                Qt.openUrlExternally(QuickPrompt.threadUrl);
                            }
                        }
                        ZendaButton {
                            label: "Ver respuesta"
                            primary: true
                            onClicked: root.open()
                        }
                    }
                }
            }
        }
    }
}
